//go:build linux && !android

package nsapp

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"bowerbird/core"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

func encodeUTF16Test(s string, order binary.ByteOrder, bom bool) []byte {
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

func TestLinuxWebDropRuntimeInit(t *testing.T) {
	if !initLinuxWebDropRuntime() {
		t.Fatal("initLinuxWebDropRuntime failed")
	}
	if lwdCBIdleDispatch == 0 || lwdCBAsyncReady == 0 || lwdCBToplevelsChanged == 0 ||
		lwdCBWinDestroy == 0 || lwdCBCaptureAccept == 0 || lwdCBBubbleAccept == 0 ||
		lwdCBDragMotion == 0 || lwdCBDragLeave == 0 || lwdCBDrop == 0 {
		t.Fatal("expected all static purego callbacks to be initialized")
	}
}

func TestLinuxWebDropMIMEClassification(t *testing.T) {
	tests := []struct {
		name       string
		mimes      []string
		wantCap    bool
		wantBubble bool
	}{
		{
			name:    "chrome image drag",
			mimes:   []string{"text/uri-list", "text/html", "text/x-moz-url", "chromium/x-web-custom-data"},
			wantCap: true,
		},
		{
			name:    "chrome link drag",
			mimes:   []string{"text/x-moz-url", "text/uri-list", "text/plain"},
			wantCap: true,
		},
		{
			name:    "chrome omnibox url drag",
			mimes:   []string{"text/x-moz-url", "text/plain;charset=utf-8", "UTF8_STRING"},
			wantCap: true,
		},
		{
			name:    "firefox image drag",
			mimes:   []string{"text/x-moz-url", "application/x-moz-nativeimage", "text/html", "image/png"},
			wantCap: true,
		},
		{
			name:    "image only drag",
			mimes:   []string{"image/webp"},
			wantCap: true,
		},
		{
			name:       "plain text url drag",
			mimes:      []string{"text/plain;charset=utf-8", "UTF8_STRING"},
			wantBubble: true,
		},
		{
			name:       "utf8 string only",
			mimes:      []string{"UTF8_STRING"},
			wantBubble: true,
		},
		{
			name:  "nautilus file drag",
			mimes: []string{"x-special/gnome-copied-files", "text/uri-list", "text/plain"},
		},
		{
			name:  "nautilus clipboard drag with html",
			mimes: []string{"x-special/nautilus-clipboard", "text/uri-list", "text/html"},
		},
		{
			name:  "portal file drag",
			mimes: []string{"application/vnd.portal.files", "text/uri-list"},
		},
		{
			name:  "portal filetransfer drag",
			mimes: []string{"application/vnd.portal.filetransfer", "text/html"},
		},
		{
			name:  "uri list only",
			mimes: []string{"text/uri-list"},
		},
		{
			name:  "nsgo internal value drag",
			mimes: []string{"application/x-nsgo-value-bowerbird.items", "text/html", "text/plain"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldAcceptCaptureMIMEs(tc.mimes); got != tc.wantCap {
				t.Errorf("shouldAcceptCaptureMIMEs(%v) = %v, want %v", tc.mimes, got, tc.wantCap)
			}
			if got := shouldAcceptBubbleMIMEs(tc.mimes); got != tc.wantBubble {
				t.Errorf("shouldAcceptBubbleMIMEs(%v) = %v, want %v", tc.mimes, got, tc.wantBubble)
			}
		})
	}
}

func TestLinuxWebDropDecodersAndPayload(t *testing.T) {
	if u, title := decodeMozURL(encodeUTF16Test("https://example.com/a\nArtwork", binary.LittleEndian, true)); u != "https://example.com/a" || title != "Artwork" {
		t.Fatalf("UTF-16LE BOM moz-url = (%q, %q)", u, title)
	}
	if u, title := decodeMozURL(encodeUTF16Test("https://example.com/b\nSketch", binary.LittleEndian, false)); u != "https://example.com/b" || title != "Sketch" {
		t.Fatalf("UTF-16LE raw moz-url = (%q, %q)", u, title)
	}
	if u, title := decodeMozURL(encodeUTF16Test("https://example.com/c\nPoster", binary.BigEndian, true)); u != "https://example.com/c" || title != "Poster" {
		t.Fatalf("UTF-16BE BOM moz-url = (%q, %q)", u, title)
	}
	if u, title := decodeMozURL([]byte("https://example.com/d\r\nUTF8 Title")); u != "https://example.com/d" || title != "UTF8 Title" {
		t.Fatalf("UTF-8 moz-url = (%q, %q)", u, title)
	}

	uriRaw := []byte("# comment\r\nhttps://example.com/pic.png\r\nfile:///home/user/cat.jpg\r\n\r\ndata:image/png;base64,AAAA\r\n")
	webURLs, files := parseURIList(uriRaw)
	if !slices.Equal(webURLs, []string{"https://example.com/pic.png", "data:image/png;base64,AAAA"}) {
		t.Fatalf("webURLs = %v", webURLs)
	}
	if !slices.Equal(files, []string{"file:///home/user/cat.jpg"}) {
		t.Fatalf("files = %v", files)
	}

	if u, title := parseDownloadURL([]byte("image/png:hero.png:https://cdn.example.com/hero.png")); u != "https://cdn.example.com/hero.png" || title != "hero.png" {
		t.Fatalf("parseDownloadURL = (%q, %q)", u, title)
	}

	htmlUTF16 := encodeUTF16Test(`<img src="https://cdn.example.com/x.png">`, binary.LittleEndian, true)
	if got := string(decodeDropHTML(htmlUTF16)); got != `<img src="https://cdn.example.com/x.png">` {
		t.Fatalf("decodeDropHTML UTF-16LE = %q", got)
	}
	if got := string(decodeDropHTML([]byte(`<img src="https://cdn.example.com/y.png">`))); got != `<img src="https://cdn.example.com/y.png">` {
		t.Fatalf("decodeDropHTML UTF-8 = %q", got)
	}

	offered := []string{"text/html;charset=utf-8", "text/uri-list", "text/x-moz-url", "DownloadURL", "UTF8_STRING", "image/jpeg", "image/png"}
	plan := selectLinuxDropMIMEsToRead(offered)
	wantPlan := []string{"text/x-moz-url", "text/uri-list", "DownloadURL", "text/html;charset=utf-8", "UTF8_STRING", "image/png"}
	if !slices.Equal(plan, wantPlan) {
		t.Fatalf("plan = %v, want %v", plan, wantPlan)
	}

	payload, fileURIs := buildLinuxWebDropPayload(map[string][]byte{
		"text/x-moz-url": encodeUTF16Test("https://example.com/post/1\nHero", binary.LittleEndian, false),
		"text/html":      []byte(`<a href="https://example.com/post/1"><img src="https://cdn.example.com/hero.png"></a>`),
		"image/png":      []byte{0x89, 'P', 'N', 'G'},
	})
	if !isActionableWebDrop(payload) || len(fileURIs) != 0 {
		t.Fatalf("expected actionable browser image payload, files=%v", fileURIs)
	}
	if !slices.Equal(payload.URLs, []string{"https://example.com/post/1"}) || payload.Title != "Hero" || payload.ImageExt != "png" {
		t.Fatalf("unexpected payload: %+v", payload)
	}

	plainURLPayload, _ := buildLinuxWebDropPayload(map[string][]byte{
		"text/plain": []byte("https://example.com/image.webp"),
	})
	if !isActionableWebDrop(plainURLPayload) {
		t.Fatal("expected plain URL text to be actionable")
	}

	plainTextPayload, _ := buildLinuxWebDropPayload(map[string][]byte{
		"text/plain": []byte("just some ordinary note text"),
	})
	if isActionableWebDrop(plainTextPayload) {
		t.Fatal("expected non-URL plain text to be rejected")
	}

	nonMediaHTMLPayload, _ := buildLinuxWebDropPayload(map[string][]byte{
		"text/html": []byte(`<p>plain paragraph without media</p>`),
	})
	if isActionableWebDrop(nonMediaHTMLPayload) {
		t.Fatal("expected non-media HTML to be rejected")
	}

	fileOnlyPayload, onlyFiles := buildLinuxWebDropPayload(map[string][]byte{
		"DownloadURL":   []byte("image/png:local.png:file:///tmp/local.png"),
		"text/uri-list": []byte("file:///tmp/local.png\n"),
	})
	if isActionableWebDrop(fileOnlyPayload) || !slices.Equal(onlyFiles, []string{"file:///tmp/local.png"}) {
		t.Fatalf("expected file-only fallback, payload=%+v files=%v", fileOnlyPayload, onlyFiles)
	}
}

func TestLinuxWebDropHandleWebDropAndLogging(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "LinuxWebDropLab"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(0, 0, color.RGBA{R: 50, G: 120, B: 210, A: 255})
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	pngBytes := buf.Bytes()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/cdn/art.png" {
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBytes)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	payload, files := buildLinuxWebDropPayload(map[string][]byte{
		"text/x-moz-url": encodeUTF16Test(srv.URL+"/post/7\nLinux Drop Art", binary.LittleEndian, false),
		"text/html":      []byte(`<a href="` + srv.URL + `/post/7"><img src="` + srv.URL + `/cdn/art.png"></a>`),
		"image/png":      pngBytes,
	})
	if len(files) != 0 {
		t.Fatalf("unexpected file URIs: %v", files)
	}

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1100, 740))
	ws.HandleWebDrop(payload, ws.CurrentDropDestination())
	app.Settle()

	if got := len(ws.items.Get()); got != 1 {
		t.Fatalf("items after Linux web drop = %d, want 1", got)
	}

	foundLog := false
	for _, entry := range core.GetLogsSnapshot() {
		if entry.Category == "drag" && strings.Contains(entry.Message, "[web-drop]") {
			foundLog = true
			break
		}
	}
	if !foundLog {
		t.Fatal("expected drag web-drop entry in core logs snapshot")
	}
}
