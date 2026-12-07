package nsapp

import (
	"image/color"
	"testing"

	"bowerbird/core"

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
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)
	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1280, 820))
	ws.RefreshAll()
	app.Settle()

	items := ws.items.Get()
	if len(items) != 1 {
		t.Fatalf("expected 1 imported item, got %d", len(items))
	}

	// 1. Gallery browsing mode: base toggles + gallery controls, no preview controls.
	app.Find("id:sidebar-toggle")
	app.Find("id:inspector-toggle")
	app.Find("id:header-back")
	app.Find("id:header-forward")
	app.Find("id:header-zoom")
	app.Find("id:header-search")
	if app.Exists("id:preview-close") || app.Exists("id:preview-title") {
		t.Fatal("expected no preview header controls in gallery mode")
	}

	// 2. Minimal mode (NavTags): only base toggles remain; gallery controls are hidden.
	ws.Navigate(NavTags, "")
	app.Settle()
	app.Find("id:tags-view")
	app.Find("id:sidebar-toggle")
	app.Find("id:inspector-toggle")
	if app.Exists("id:header-back") || app.Exists("id:header-forward") || app.Exists("id:header-zoom") || app.Exists("id:header-search") {
		t.Fatal("expected minimal header without gallery controls in NavTags")
	}

	// 3. Switch back to gallery and open preview: main header switches to preview controls,
	// preserves base toggles, and does not render a second preview-toolbar inside preview-overlay.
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
	app.Find("id:preview-fit")
	app.Find("id:preview-zoom-in")
	app.Find("id:preview-close")
	if app.Exists("id:preview-toolbar") {
		t.Fatal("expected no separate preview-toolbar inside preview-overlay")
	}
	if app.Exists("id:header-back") || app.Exists("id:header-zoom") || app.Exists("id:header-search") {
		t.Fatal("expected gallery header controls to be replaced during preview mode")
	}

	// 4. Closing preview restores gallery header controls.
	app.Press("id:preview-close")
	app.Settle()
	if app.Exists("id:preview-overlay") || app.Exists("id:preview-close") {
		t.Fatal("expected preview-overlay and preview header controls to close")
	}
	app.Find("id:header-back")
	app.Find("id:header-zoom")
	app.Find("id:header-search")
}
