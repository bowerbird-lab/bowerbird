package nsapp

import (
	"image/color"
	"testing"

	"bowerbird/core"
	"bowerbird/pkg/gallery"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMainHeaderModes_MinimalGalleryAndPreview(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "HeaderModesLab"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	sampleDir := t.TempDir()
	imgPath := writeTestPNG(t, sampleDir, "sample.png", 64, 64, color.RGBA{R: 80, G: 140, B: 220, A: 255})
	if _, err := svc.ImportFiles([]string{imgPath}); err != nil {
		t.Fatalf("ImportFiles: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)
	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1280, 820))
	ws.RefreshAll()
	app.Settle()

	items := ws.ItemsSnapshot()
	if len(items) != 1 {
		t.Fatalf("expected 1 imported item, got %d", len(items))
	}

	app.Find("id:desktop-rail")
	app.Find("id:sidebar-toggle")
	app.Find("id:inspector-toggle")
	app.Find("id:header-back")
	app.Find("id:header-forward")
	app.Find("id:header-layout-btn")
	app.Find("id:header-search")
	app.Find("id:filter-manage-btn")
	if app.Exists("id:header-zoom") {
		t.Fatal("expected header-zoom slider to be removed from desktop topbar")
	}
	if app.Exists("id:preview-close") || app.Exists("id:preview-title") {
		t.Fatal("expected no preview header controls in gallery mode")
	}

	ws.Navigate(NavTags, "")
	app.Settle()
	app.Find("id:tags-view")
	tagsHeaderRect := app.Find("id:tags-header").Bounds()
	sidebarHeaderRect := app.Find("id:sidebar-lib-header").Bounds()
	if tagsHeaderRect.Size.Height != sidebarHeaderRect.Size.Height {
		t.Fatalf("expected tags-header height (%.1f) to match sidebar-lib-header height (%.1f)", tagsHeaderRect.Size.Height, sidebarHeaderRect.Size.Height)
	}
	app.Find("id:sidebar-toggle")
	app.Find("id:inspector-toggle")
	if app.Exists("id:header-back") || app.Exists("id:header-forward") || app.Exists("id:header-layout-btn") || app.Exists("id:header-search") {
		t.Fatal("expected minimal header without gallery controls in NavTags")
	}

	ws.Navigate(NavAll, "")
	app.Settle()
	ws.OpenPreview(items[0].ID)
	app.Settle()

	app.Find("id:preview-overlay")
	app.Find("id:sidebar-toggle")
	app.Find("id:inspector-toggle")
	app.Find("id:preview-title")
	app.Find("id:preview-prev")
	app.Find("id:preview-next")
	app.Find("id:preview-zoom-menu-btn")
	app.Find("id:preview-zoom-in")
	app.Find("id:preview-close")
	if app.Exists("id:preview-toolbar") {
		t.Fatal("expected no separate preview-toolbar inside preview-overlay")
	}
	if app.Exists("id:header-back") || app.Exists("id:header-layout-btn") {
		t.Fatal("expected gallery header controls to be replaced during preview mode")
	}

	app.Press("id:preview-close")
	app.Settle()
	if app.Exists("id:preview-overlay") || app.Exists("id:preview-close") {
		t.Fatal("expected preview-overlay and preview header controls to close")
	}
	app.Find("id:header-back")
	app.Find("id:header-layout-btn")
	app.Find("id:header-search")
}

func TestFreeformModeHidesFilterBarAndSearchesCanvasItems(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "FreeformSearchLab"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	sampleDir := t.TempDir()
	p1 := writeTestPNG(t, sampleDir, "alpha_sunset.png", 64, 64, color.RGBA{R: 200, G: 100, B: 80, A: 255})
	p2 := writeTestPNG(t, sampleDir, "sunset_beach.png", 64, 64, color.RGBA{R: 80, G: 140, B: 220, A: 255})
	p3 := writeTestPNG(t, sampleDir, "mountain.jpg", 64, 64, color.RGBA{R: 90, G: 180, B: 100, A: 255})
	if _, err := svc.ImportFiles([]string{p1, p2, p3}); err != nil {
		t.Fatalf("ImportFiles: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)
	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1280, 820))
	ws.RefreshAll()
	app.Settle()

	app.Find("id:header-search")
	app.Find("id:filter-manage-btn")

	ws.SavePrefs(func(p *Prefs) { p.LayoutMode = gallery.ModeFreeform })
	app.Settle()
	if app.Exists("id:header-search") || app.Exists("id:filter-manage-btn") {
		t.Fatal("expected top search and filter bar hidden in freeform mode")
	}

	hits := ws.SearchCanvasItems("sunset", 2)
	if len(hits) != 2 {
		t.Fatalf("expected 2 hits for sunset, got %d", len(hits))
	}
	if hits[0].Name != "sunset_beach" {
		t.Fatalf("expected prefix match sunset_beach first, got %q", hits[0].Name)
	}
	limited := ws.SearchCanvasItems("sunset", 1)
	if len(limited) != 1 {
		t.Fatalf("expected limit 1 respected, got %d", len(limited))
	}

	ws.SavePrefs(func(p *Prefs) { p.LayoutMode = gallery.ModeJustified })
	app.Settle()
	app.Find("id:header-search")
	app.Find("id:filter-manage-btn")

	items := ws.ItemsSnapshot()
	if len(items) < 2 {
		t.Fatalf("expected at least 2 items, got %d", len(items))
	}
	ws.OpenPreview(items[0].ID)
	app.Settle()
	app.Find("id:preview-filmstrip-0")

	ws.SavePrefs(func(p *Prefs) { p.LayoutMode = gallery.ModeFreeform })
	app.Settle()
	if app.Exists("id:preview-filmstrip-0") {
		t.Fatal("expected preview filmstrip hidden in freeform mode")
	}
}
