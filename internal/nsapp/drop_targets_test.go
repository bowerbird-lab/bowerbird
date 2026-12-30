package nsapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"bowerbird/core"
	"bowerbird/pkg/ingest"
	appui "bowerbird/pkg/ui"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestWorkspace_DropIntoOpenFolderAndSubfolders(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "FolderDropLab"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	parentFolder, err := svc.CreateFolder("Parent", "")
	if err != nil {
		t.Fatalf("CreateFolder Parent: %v", err)
	}
	subFolder, err := svc.CreateFolder("Child", parentFolder.ID)
	if err != nil {
		t.Fatalf("CreateFolder Child: %v", err)
	}

	ws.RegisterIngestMiddleware(ingest.NewItemMiddleware("test-tagger", func(_ context.Context, it *ingest.ParsedItem) error {
		it.Meta.Tags = append(it.Meta.Tags, "auto-parsed")
		return nil
	}))

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1100, 740))

	imgDir := t.TempDir()
	pInOpenFolder := writeTestPNG(t, imgDir, "in-open-folder.png", 24, 24, color.RGBA{220, 80, 60, 255})
	pInSidebar := writeTestPNG(t, imgDir, "in-sidebar.png", 24, 24, color.RGBA{60, 180, 90, 255})
	pInSubCard := writeTestPNG(t, imgDir, "in-subcard.png", 24, 24, color.RGBA{80, 120, 230, 255})
	pInTrash := writeTestPNG(t, imgDir, "ignored-trash.png", 24, 24, color.RGBA{90, 90, 90, 255})

	app.Press("id:nav-folder-" + parentFolder.ID)
	app.DropFiles("id:workspace-content", "file://"+pInOpenFolder)

	items := ws.ItemsSnapshot()
	if len(items) != 1 {
		t.Fatalf("open folder items after drop = %d, want 1", len(items))
	}
	full, err := svc.GetItem(items[0].ID)
	if err != nil || full == nil {
		t.Fatalf("GetItem(%s): %v", items[0].ID, err)
	}
	if !slices.Contains(full.Folders, parentFolder.ID) {
		t.Fatalf("dropped item folders = %v, want to include %s", full.Folders, parentFolder.ID)
	}
	if !slices.Contains(full.Tags, "auto-parsed") {
		t.Fatalf("dropped item tags = %v, want middleware tag auto-parsed", full.Tags)
	}

	app.DropFiles("id:subfolder-card-"+subFolder.ID, pInSubCard)
	app.Press("id:subfolder-card-" + subFolder.ID)
	if got := ws.selectedFolderID.Get(); got != subFolder.ID {
		t.Fatalf("single click selectedFolderID = %q, want %q", got, subFolder.ID)
	}
	if got := ws.folderID.Get(); got == subFolder.ID {
		t.Fatalf("single click must not open folder")
	}
	app.DoublePress("id:subfolder-card-" + subFolder.ID)
	subItems := ws.ItemsSnapshot()
	if len(subItems) != 1 || subItems[0].Name != "in-subcard" {
		t.Fatalf("subfolder card drop items = %+v, want [in-subcard]", subItems)
	}

	app.DropFiles("id:folder-"+parentFolder.ID, pInSidebar)
	app.Press("id:nav-folder-" + parentFolder.ID)
	parentItems := ws.ItemsSnapshot()
	if len(parentItems) != 2 {
		t.Fatalf("parent folder items after sidebar drop = %d, want 2", len(parentItems))
	}

	app.Press("id:nav-trash")
	app.DropFiles("id:workspace-content", pInTrash)
	app.Press("id:nav-all")
	allItems := ws.ItemsSnapshot()
	if len(allItems) != 3 {
		t.Fatalf("all items = %d, want 3 (trash drop must not import)", len(allItems))
	}

	app.DropValue("id:nav-trash", appui.DragTypeItems, appui.EncodeItemDragPayload([]string{allItems[0].ID}))
	if got := ws.trashCount.Get(); got != 1 {
		t.Fatalf("trashCount after dropping onto nav-trash = %d, want 1", got)
	}
}

func TestWorkspace_DropIntoPagesTargets(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "PagesDropLab"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	imgDir := t.TempDir()
	p1 := writeTestPNG(t, imgDir, "cover.png", 32, 32, color.RGBA{200, 60, 60, 255})
	p2 := writeTestPNG(t, imgDir, "page2.png", 32, 32, color.RGBA{60, 200, 60, 255})
	p3 := writeTestPNG(t, imgDir, "page3.png", 32, 32, color.RGBA{60, 60, 200, 255})
	p4Dir := filepath.Join(imgDir, "MorePages")
	if err := os.MkdirAll(p4Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestPNG(t, p4Dir, "page4.png", 32, 32, color.RGBA{200, 200, 60, 255})

	imported, err := svc.ImportFiles([]string{p1})
	if err != nil || len(imported) != 1 {
		t.Fatalf("ImportFiles: %v", err)
	}
	primaryID := imported[0].ID

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1180, 760))
	app.Press("id:gallery-item-" + primaryID)
	app.Find("id:inspector-detail")

	app.DropFiles("id:inspector-hero", p2)
	_, variants, err := svc.GetVariantGroup(primaryID)
	if err != nil || len(variants) != 1 {
		t.Fatalf("after inspector-hero drop variants = %d, err=%v", len(variants), err)
	}

	app.Press("id:inspector-tab-pages")
	app.Find("id:inspector-pages-drop")
	app.DropFiles("id:inspector-pages-drop", p3)
	_, variants, err = svc.GetVariantGroup(primaryID)
	if err != nil || len(variants) != 2 {
		t.Fatalf("after inspector-pages-drop variants = %d, err=%v", len(variants), err)
	}

	app.DropFiles("id:inspector-pages-drop", p4Dir)

	_, variants, err = svc.GetVariantGroup(primaryID)
	if err != nil || len(variants) != 3 {
		t.Fatalf("after inspector-pages-drop dir variants = %d, err=%v (want 3, dir flattened)", len(variants), err)
	}
}

func TestWorkspace_DropItemOntoSelfDoesNothingAndShowsNoToast(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "SelfDropLab"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	imgDir := t.TempDir()
	p1 := writeTestPNG(t, imgDir, "solo.png", 32, 32, color.RGBA{120, 140, 180, 255})
	imported, err := svc.ImportFiles([]string{p1})
	if err != nil || len(imported) != 1 {
		t.Fatalf("ImportFiles: %v", err)
	}
	itemID := imported[0].ID

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1180, 760))
	app.Press("id:gallery-item-" + itemID)

	dest := ingest.PagesDestination(itemID)
	out := ingest.Output{
		InternalIDs: []string{itemID},
		Destination: dest,
	}
	res, err := svc.CommitIngest(context.Background(), out, core.CommitIngestOptions{})
	if err != nil {
		t.Fatalf("CommitIngest self drop: %v", err)
	}
	if res.InternalHandled != 0 {
		t.Fatalf("InternalHandled = %d, want 0 for self drop", res.InternalHandled)
	}
	ws.finishIngestUI(out, res, err)
	app.Settle()

	if app.Exists("id:toast-1") {
		t.Fatal("expected no toast when dropping item onto itself")
	}
	_, variants, err := svc.GetVariantGroup(itemID)
	if err != nil || len(variants) != 0 {
		t.Fatalf("variants after self drop = %d, err=%v, want 0", len(variants), err)
	}
}

func TestWorkspace_HandleWebDropURLHTMLDataAndFallback(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "WebDropLab"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	folder, err := svc.CreateFolder("WebShots", "")
	if err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}

	makePNG := func(c color.RGBA) []byte {
		var buf bytes.Buffer
		img := image.NewRGBA(image.Rect(0, 0, 16, 16))
		for y := range 16 {
			for x := range 16 {
				img.Set(x, y, c)
			}
		}
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	directPNG := makePNG(color.RGBA{R: 40, G: 140, B: 220, A: 255})
	linkedPNG := makePNG(color.RGBA{R: 220, G: 80, B: 60, A: 255})
	dataPNG := makePNG(color.RGBA{R: 60, G: 190, B: 100, A: 255})
	fallbackPNG := makePNG(color.RGBA{R: 180, G: 120, B: 230, A: 255})

	var gotReferer string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/direct.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(directPNG)
		case "/cdn/linked":
			gotReferer = r.Header.Get("Referer")
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(linkedPNG)
		case "/post/42":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<html><body>page</body></html>`))
		case "/blocked.png":
			http.Error(w, "forbidden", http.StatusForbidden)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1100, 740))
	app.Press("id:nav-folder-" + folder.ID)

	ws.HandleWebDrop(WebDropPayload{
		URLs: []string{srv.URL + "/direct.png"},
	}, ws.CurrentDropDestination())
	app.Settle()

	if got := len(ws.ItemsSnapshot()); got != 1 {
		t.Fatalf("after direct URL web drop items = %d, want 1", got)
	}

	ws.HandleWebDrop(WebDropPayload{
		URLs: []string{srv.URL + "/post/42"},
		HTML: []byte(`<a href="` + srv.URL + `/post/42"><img src="` + srv.URL + `/cdn/linked?format=png"></a>`),
	}, ws.CurrentDropDestination())
	app.Settle()

	if got := len(ws.ItemsSnapshot()); got != 2 {
		t.Fatalf("after linked HTML web drop items = %d, want 2", got)
	}
	if gotReferer != srv.URL+"/post/42" {
		t.Fatalf("Referer header = %q, want %q", gotReferer, srv.URL+"/post/42")
	}

	dataURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(dataPNG)
	ws.HandleWebDrop(WebDropPayload{
		URLs: []string{dataURI},
	}, ws.CurrentDropDestination())
	app.Settle()

	if got := len(ws.ItemsSnapshot()); got != 3 {
		t.Fatalf("after data URI web drop items = %d, want 3", got)
	}

	ws.HandleWebDrop(WebDropPayload{
		URLs:      []string{srv.URL + "/blocked.png"},
		Title:     "FallbackShot",
		ImageData: fallbackPNG,
		ImageExt:  "png",
	}, ws.CurrentDropDestination())
	app.Settle()

	if got := len(ws.ItemsSnapshot()); got != 4 {
		t.Fatalf("after fallback image web drop items = %d, want 4", got)
	}

	app.Press("id:nav-trash")
	ws.HandleWebDrop(WebDropPayload{
		URLs:      []string{srv.URL + "/direct.png"},
		ImageData: makePNG(color.RGBA{R: 10, G: 20, B: 30, A: 255}),
	}, ws.CurrentDropDestination())
	app.Settle()

	app.Press("id:nav-folder-" + folder.ID)
	if got := len(ws.ItemsSnapshot()); got != 4 {
		t.Fatalf("trash web drop should be rejected, folder items = %d, want 4", got)
	}
}

func TestWorkspace_ImportProgressBarOverlayAndPhases(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "ProgressBarLab"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1100, 740))

	if app.Exists("id:import-progress-bar") {
		t.Fatal("expected import-progress-bar hidden when idle")
	}

	tok := ws.beginImportProgress(ImportProgressState{
		Active:  true,
		Phase:   ImportPhaseResolving,
		Percent: 15,
		Detail:  "pixiv.net",
	})
	app.Settle()

	bar := app.Find("id:import-progress-bar")
	content := app.Find("id:workspace-content")
	if bar.Bounds().Size.Width != content.Bounds().Size.Width {
		t.Fatalf("import-progress-bar width = %v, want full workspace-content width %v", bar.Bounds().Size.Width, content.Bounds().Size.Width)
	}
	if bar.Bounds().Origin.Y+bar.Bounds().Size.Height < content.Bounds().Origin.Y+content.Bounds().Size.Height-2 {
		t.Fatalf("expected import-progress-bar anchored flush at bottom of workspace-content: bar=%+v content=%+v", bar.Bounds(), content.Bounds())
	}
	app.Find("id:import-progress-top-border")
	titleView := app.Find("id:import-progress-title")
	trackView := app.Find("id:import-progress-track")
	countView := app.Find("id:import-progress-count")
	if titleView.Text != "Importing" && titleView.Text != "正在导入" {
		t.Fatalf("title = %q, want Importing / 正在导入", titleView.Text)
	}
	if trackView.Bounds().Origin.X <= titleView.Bounds().Origin.X {
		t.Fatalf("expected single-row layout with track to the right of title: title=%+v track=%+v", titleView.Bounds(), trackView.Bounds())
	}
	if countView.Bounds().Origin.X <= trackView.Bounds().Origin.X {
		t.Fatalf("expected single-row layout with count to the right of track: track=%+v count=%+v", trackView.Bounds(), countView.Bounds())
	}
	if countView.Text != "15%" {
		t.Fatalf("initial resolving count = %q, want 15%%", countView.Text)
	}
	if ws.importProgress.Get().Indeterminate {
		t.Fatal("expected determinate progress bar (no left-right indeterminate sweep)")
	}

	ws.updateImportProgress(tok, ImportProgressState{
		Active:  true,
		Phase:   ImportPhaseDownloading,
		Current: 2,
		Total:   5,
		Percent: 40,
		Detail:  "artwork_2.jpg",
	})
	app.Settle()

	if dlCount := app.Find("id:import-progress-count").Text; dlCount != "2/5 · 40%" {
		t.Fatalf("downloading count = %q, want 2/5 · 40%%", dlCount)
	}

	ws.updateImportProgress(tok, ImportProgressState{
		Active:  true,
		Phase:   ImportPhaseImporting,
		Current: 3,
		Total:   4,
		Percent: 75,
		Detail:  "photo_3.png",
	})
	app.Settle()

	if impCount := app.Find("id:import-progress-count").Text; impCount != "3/4 · 75%" {
		t.Fatalf("importing count = %q, want 3/4 · 75%%", impCount)
	}

	ws.endImportProgress(tok)
	app.Settle()
	if app.Exists("id:import-progress-bar") {
		t.Fatal("expected import-progress-bar hidden after endImportProgress")
	}

	ws.handleHostImportEvent("import-started", map[string]any{"total": 3})
	app.Settle()
	app.Find("id:import-progress-bar")

	ws.handleHostImportEvent("import-progress", map[string]any{
		"current":  2,
		"total":    3,
		"filename": "batch_2.png",
	})
	app.Settle()
	if got := app.Find("id:import-progress-count").Text; got != "2/3 · 67%" {
		t.Fatalf("host import-progress count = %q, want 2/3 · 67%%", got)
	}

	ws.handleHostImportEvent("import-completed", map[string]any{"count": 3})
	app.Settle()
	if app.Exists("id:import-progress-bar") {
		t.Fatal("expected import-progress-bar hidden after host import-completed")
	}

	imgDir := t.TempDir()
	p1 := writeTestPNG(t, imgDir, "m1.png", 16, 16, color.RGBA{R: 200, G: 40, B: 40, A: 255})
	p2 := writeTestPNG(t, imgDir, "m2.png", 16, 16, color.RGBA{R: 40, G: 200, B: 40, A: 255})
	p3 := writeTestPNG(t, imgDir, "m3.png", 16, 16, color.RGBA{R: 40, G: 40, B: 200, A: 255})
	ws.HandleDrop([]string{p1, p2, p3}, nil, ingest.RootDestination())
	app.Settle()
	if app.Exists("id:import-progress-bar") {
		t.Fatal("expected import-progress-bar cleaned up after multi-file HandleDrop completes")
	}
	if len(ws.ItemsSnapshot()) != 3 {
		t.Fatalf("multi-file HandleDrop items = %d, want 3", len(ws.ItemsSnapshot()))
	}
}

func TestWorkspace_StandardizedValueDropAcrossLayoutsAndTargets(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "ValueDropLab"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	folder, err := svc.CreateFolder("TargetFolder", "")
	if err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}

	imgDir := t.TempDir()
	p1 := writeTestPNG(t, imgDir, "a.png", 32, 32, color.RGBA{R: 220, G: 60, B: 60, A: 255})
	p2 := writeTestPNG(t, imgDir, "b.png", 32, 32, color.RGBA{R: 60, G: 220, B: 60, A: 255})
	p3 := writeTestPNG(t, imgDir, "c.png", 32, 32, color.RGBA{R: 60, G: 60, B: 220, A: 255})

	imported, err := svc.ImportFiles([]string{p1, p2, p3})
	if err != nil || len(imported) != 3 {
		t.Fatalf("ImportFiles: %v", err)
	}
	idA, idB, idC := imported[0].ID, imported[1].ID, imported[2].ID

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1180, 760))
	app.Post(func() { ws.SavePrefs(func(p *Prefs) { p.LayoutMode = "list" }) })
	app.Settle()

	app.DropValue("id:gallery-item-"+idA, appui.DragTypeItems, appui.EncodeItemDragPayload([]string{idA, idB}))
	_, variants, err := svc.GetVariantGroup(idA)
	if err != nil || len(variants) != 0 {
		t.Fatalf("multi-select self-drop must be rejected, variants = %d, err=%v", len(variants), err)
	}

	app.DropValue("id:gallery-item-"+idA, appui.DragTypeItems, appui.EncodeItemDragPayload([]string{idB}))
	_, variants, err = svc.GetVariantGroup(idA)
	if err != nil || len(variants) != 1 || variants[0].ID != idB {
		t.Fatalf("list DropValue merge failed: variants = %+v, err=%v", variants, err)
	}

	app.Press("id:gallery-item-" + idA)
	app.DropValue("id:inspector-hero", appui.DragTypeItems, appui.EncodeItemDragPayload([]string{idC}))
	_, variants, err = svc.GetVariantGroup(idA)
	if err != nil || len(variants) != 2 {
		t.Fatalf("inspector-hero DropValue merge failed: variants = %d, err=%v", len(variants), err)
	}

	app.DropValue("id:folder-"+folder.ID, appui.DragTypeItems, appui.EncodeItemDragPayload([]string{idA}))
	fullA, err := svc.GetItem(idA)
	if err != nil || fullA == nil || !slices.Contains(fullA.Folders, folder.ID) {
		t.Fatalf("sidebar folder DropValue move failed: item=%+v err=%v", fullA, err)
	}
}
