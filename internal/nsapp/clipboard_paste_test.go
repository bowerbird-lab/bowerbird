package nsapp

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"bowerbird/core"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func encodeClipboardTestUTF16(s string, order binary.ByteOrder, bom bool) []byte {
	units := utf16.Encode([]rune(s))
	var out []byte
	if bom {
		if order == binary.LittleEndian {
			out = append(out, 0xFF, 0xFE)
		} else {
			out = append(out, 0xFE, 0xFF)
		}
	}
	buf := make([]byte, 2)
	for _, u := range units {
		order.PutUint16(buf, u)
		out = append(out, buf...)
	}
	return out
}

func makeClipboardTestPNG(t *testing.T, c color.RGBA) []byte {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 12, 12))
	for y := range 12 {
		for x := range 12 {
			img.Set(x, y, c)
		}
	}
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestClipboardPasteParsers(t *testing.T) {
	urls := extractClipboardURLs("check https://example.com/a.png,\nhttp://cdn.example.com/b.webp)\ndata:image/png;base64,AAAA\nmain.go\n3.14\nhello world")
	wantURLs := []string{
		"https://example.com/a.png",
		"http://cdn.example.com/b.webp",
		"data:image/png;base64,AAAA",
	}
	if !slices.Equal(urls, wantURLs) {
		t.Fatalf("extractClipboardURLs = %v, want %v", urls, wantURLs)
	}

	if got, src := decodeClipboardHTMLBytes([]byte(`<img src="https://cdn.example.com/u.png">`)); string(got) != `<img src="https://cdn.example.com/u.png">` || src != "" {
		t.Fatalf("decodeClipboardHTMLBytes UTF-8 = (%q, %q)", string(got), src)
	}
	htmlUTF16 := encodeClipboardTestUTF16(`<img src="https://cdn.example.com/w.png">`, binary.LittleEndian, true)
	if got, src := decodeClipboardHTMLBytes(htmlUTF16); string(got) != `<img src="https://cdn.example.com/w.png">` || src != "" {
		t.Fatalf("decodeClipboardHTMLBytes UTF-16LE = (%q, %q)", string(got), src)
	}
	cfHTML := "Version:0.9\r\nStartHTML:00000097\r\nEndHTML:00000200\r\nSourceURL:https://example.com/post/42\r\n<html><body><img src=\"https://cdn.example.com/cf.png\"></body></html>"
	if got, src := decodeClipboardHTMLBytes([]byte(cfHTML)); !strings.Contains(string(got), "cf.png") || src != "https://example.com/post/42" {
		t.Fatalf("decodeClipboardHTMLBytes CF_HTML = (%q, %q)", string(got), src)
	}

	macPayload, macFiles := buildClipboardItemsPayload([]nsgocore.ClipboardItem{{
		Representations: []nsgocore.ClipboardRepresentation{
			{Type: "public.url", Data: []byte("https://example.com/mac")},
			{Type: "public.url-name", Data: []byte("Mac Shot")},
			{Type: "public.html", Data: []byte(`<img src="https://cdn.example.com/mac.png">`)},
			{Type: "public.png", Data: []byte{0x89, 'P', 'N', 'G'}},
		},
	}})
	if len(macFiles) != 0 || !slices.Equal(macPayload.URLs, []string{"https://example.com/mac"}) || macPayload.Title != "Mac Shot" || macPayload.ImageExt != "png" || !strings.Contains(string(macPayload.HTML), "mac.png") {
		t.Fatalf("unexpected mac payload: %+v files=%v", macPayload, macFiles)
	}

	winPayload, _ := buildClipboardItemsPayload([]nsgocore.ClipboardItem{{
		Representations: []nsgocore.ClipboardRepresentation{
			{Type: "HTML Format", Data: []byte(cfHTML)},
			{Type: "CF_UNICODETEXT", Data: encodeClipboardTestUTF16("note text", binary.LittleEndian, false)},
		},
	}})
	if !slices.Equal(winPayload.URLs, []string{"https://example.com/post/42"}) || !strings.Contains(string(winPayload.HTML), "cf.png") || winPayload.Text != "note text" {
		t.Fatalf("unexpected win payload: %+v", winPayload)
	}

	linuxPayload, linuxFiles := buildClipboardItemsPayload([]nsgocore.ClipboardItem{{
		Representations: []nsgocore.ClipboardRepresentation{
			{Type: "text/x-moz-url", Data: encodeClipboardTestUTF16("https://example.com/linux\nLinux Title", binary.LittleEndian, false)},
			{Type: "text/uri-list", Data: []byte("# comment\r\nfile:///tmp/demo.png\r\nhttps://example.com/extra.png\r\n")},
		},
	}})
	if !slices.Equal(linuxPayload.URLs, []string{"https://example.com/linux", "https://example.com/extra.png"}) || linuxPayload.Title != "Linux Title" || !slices.Equal(linuxFiles, []string{"file:///tmp/demo.png"}) {
		t.Fatalf("unexpected linux payload: %+v files=%v", linuxPayload, linuxFiles)
	}

	dir := t.TempDir()
	realFile := writeTestPNG(t, dir, "local.png", 8, 8, color.RGBA{R: 100, G: 150, B: 200, A: 255})
	missingFile := filepath.Join(dir, "missing.png")
	paths := extractExistingClipboardPaths(`"` + realFile + `"` + "\nfile://" + realFile + "\n" + missingFile)
	if !slices.Equal(paths, []string{realFile}) {
		t.Fatalf("extractExistingClipboardPaths = %v, want [%s]", paths, realFile)
	}
}

func TestWorkspace_PasteShortcutImportsFilesImageURLsHTMLAndRespectsFocus(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "PasteLab"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	folder, err := svc.CreateFolder("Pasted", "")
	if err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}

	imgDir := t.TempDir()
	localFile := writeTestPNG(t, imgDir, "copied-file.png", 16, 16, color.RGBA{R: 200, G: 80, B: 80, A: 255})
	localTextFile := writeTestPNG(t, imgDir, "text-path-file.png", 16, 16, color.RGBA{R: 80, G: 200, B: 80, A: 255})
	clipPNG := makeClipboardTestPNG(t, color.RGBA{R: 40, G: 140, B: 220, A: 255})
	directPNG := makeClipboardTestPNG(t, color.RGBA{R: 220, G: 180, B: 40, A: 255})
	htmlPNG := makeClipboardTestPNG(t, color.RGBA{R: 160, G: 80, B: 220, A: 255})
	dataPNG := makeClipboardTestPNG(t, color.RGBA{R: 60, G: 200, B: 180, A: 255})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/direct.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(directPNG)
		case "/html.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(htmlPNG)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1100, 740))
	clearClipboard := func() {
		app.ClipboardFiles = nil
		app.ClipboardImage = nil
		app.Clipboard = ""
		app.ClipboardItems = nil
	}

	app.Press("id:nav-folder-" + folder.ID)

	clearClipboard()
	app.ClipboardFiles = []string{"file://" + localFile}
	app.Key("mod+v")
	app.Settle()
	if got := len(ws.ItemsSnapshot()); got != 1 {
		t.Fatalf("after file paste items = %d, want 1", got)
	}
	full, err := svc.GetItem(ws.ItemsSnapshot()[0].ID)
	if err != nil || full == nil || !slices.Contains(full.Folders, folder.ID) {
		t.Fatalf("file pasted item folders = %+v, err=%v, want %s", full, err, folder.ID)
	}

	clearClipboard()
	app.ClipboardImage = clipPNG
	app.Key("mod+v")
	app.Settle()
	if got := len(ws.ItemsSnapshot()); got != 2 {
		t.Fatalf("after image paste items = %d, want 2", got)
	}
	foundClipPrefix := false
	for _, it := range ws.ItemsSnapshot() {
		if strings.HasPrefix(it.Name, "clipboard_") {
			foundClipPrefix = true
			break
		}
	}
	if !foundClipPrefix {
		t.Fatalf("expected pasted image name to have clipboard_ prefix, items=%+v", ws.ItemsSnapshot())
	}

	clearClipboard()
	app.Clipboard = srv.URL + "/direct.png"
	app.Key("mod+v")
	app.Settle()
	if got := len(ws.ItemsSnapshot()); got != 3 {
		t.Fatalf("after URL paste items = %d, want 3", got)
	}

	clearClipboard()
	app.Clipboard = "data:image/png;base64," + base64.StdEncoding.EncodeToString(dataPNG)
	app.Key("mod+v")
	app.Settle()
	if got := len(ws.ItemsSnapshot()); got != 4 {
		t.Fatalf("after data URI paste items = %d, want 4", got)
	}

	clearClipboard()
	app.Post(func() {
		ws.scope.WriteClipboardItems([]nsgocore.ClipboardItem{{
			Representations: []nsgocore.ClipboardRepresentation{
				{Type: "text/html", Data: []byte(`<img src="` + srv.URL + `/html.png">`)},
				{Type: "image/png", Data: htmlPNG},
			},
		}})
	})
	app.Settle()
	app.Key("mod+v")
	app.Settle()
	if got := len(ws.ItemsSnapshot()); got != 5 {
		t.Fatalf("after rich HTML paste items = %d, want 5", got)
	}

	clearClipboard()
	app.Clipboard = localTextFile
	app.Key("mod+v")
	app.Settle()
	if got := len(ws.ItemsSnapshot()); got != 6 {
		t.Fatalf("after text path paste items = %d, want 6", got)
	}

	clearClipboard()
	app.Clipboard = "main.go"
	app.Key("mod+v")
	app.Settle()
	app.Clipboard = "hello world"
	app.Key("mod+v")
	app.Settle()
	if got := len(ws.ItemsSnapshot()); got != 6 {
		t.Fatalf("non-URL plain text paste should be ignored, items = %d, want 6", got)
	}

	clearClipboard()
	app.Clipboard = srv.URL + "/direct.png"
	app.Focus("id:header-search")
	app.Key("mod+v")
	app.Settle()
	if got := app.Find("id:header-search").Text; got != srv.URL+"/direct.png" {
		t.Fatalf("focused search input paste text = %q, want %q", got, srv.URL+"/direct.png")
	}
	app.Post(func() { ws.SetSearch("") })
	app.Settle()
	if got := len(ws.ItemsSnapshot()); got != 6 {
		t.Fatalf("paste in focused search input must not import, items = %d, want 6", got)
	}

	app.Press("id:nav-trash")
	clearClipboard()
	app.ClipboardImage = clipPNG
	app.Key("mod+v")
	app.Settle()
	app.Press("id:nav-folder-" + folder.ID)
	if got := len(ws.ItemsSnapshot()); got != 6 {
		t.Fatalf("trash paste must be rejected, items = %d, want 6", got)
	}
	if all, err := svc.GetItems("", ""); err != nil || len(all) != 6 {
		t.Fatalf("service total items = %d, err=%v, want 6", len(all), err)
	}
}
