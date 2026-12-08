package nsapp

import (
	"image/color"
	"testing"

	"bowerbird/core"
	"bowerbird/pkg/connect"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestLayoutSelection(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)

	desktopHost := NewTestHost(svc, dataDir)
	if l := layoutFor(desktopHost); l.IsMobile() {
		t.Fatal("expected desktopLayout for desktop host")
	}

	mobileHost := NewTestHost(svc, dataDir)
	mobileHost.peerEnv = connect.Env{HasHost: true}
	if l := layoutFor(mobileHost); !l.IsMobile() {
		t.Fatal("expected mobileLayout for mobile host")
	}

	if narrow, hideHeading := layoutFor(desktopHost).SettingsOptions(desktopHost); narrow() || hideHeading {
		t.Fatal("expected desktop settings to use wide layout with heading")
	}
	if narrow, hideHeading := layoutFor(mobileHost).SettingsOptions(mobileHost); !narrow() || !hideHeading {
		t.Fatal("expected mobile settings to use narrow layout without heading")
	}
}

func TestSetupActionsDesktopVsMobile(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)

	// Desktop setup: create + open, no pair button.
	desktopHost := NewTestHost(svc, dataDir)
	core.AttachHost(svc, desktopHost)
	desktopWS := NewWorkspace(desktopHost, svc)
	desktopApp := nsgotest.Start(t, MainView(desktopHost, desktopWS), nsgotest.Size(1100, 760))
	desktopApp.Find("id:setup-create-btn")
	desktopApp.Find("id:setup-open-btn")
	if desktopApp.Exists("id:setup-pair-btn") {
		t.Fatal("expected no setup-pair-btn on desktop setup")
	}

	// Mobile setup (when welcome is dismissed and no library is open): includes pair button.
	mobileHost := NewTestHost(svc, dataDir)
	mobileHost.peerEnv = connect.Env{HasHost: true}
	core.AttachHost(svc, mobileHost)
	mobileWS := NewWorkspace(mobileHost, svc)
	mobileWS.DismissWelcome()
	mobileApp := nsgotest.Start(t, MainView(mobileHost, mobileWS), nsgotest.Size(390, 844))
	mobileApp.Find("id:setup-create-btn")
	mobileApp.Find("id:setup-open-btn")
	mobileApp.Find("id:setup-pair-btn")
}

func TestHeaderAndPreviewDesktopVsMobile(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "LayoutHeaderLab"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	sampleDir := t.TempDir()
	imgPath := writeTestPNG(t, sampleDir, "sample.png", 64, 64, color.RGBA{R: 40, G: 120, B: 200, A: 255})
	if _, err := svc.ImportFiles([]string{imgPath}); err != nil {
		t.Fatalf("ImportFiles: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	host.peerEnv = connect.Env{HasHost: true}
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)
	ws.DismissWelcome()
	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(390, 844))
	ws.RefreshAll()
	app.Settle()

	// Mobile uses minimal top bar (sidebar-toggle only, no desktop nav/zoom/search)
	// and renders the floating bottom capsule dock with library, inspector, and search.
	app.Find("id:mobile-header")
	app.Find("id:mobile-header-blur")
	app.Find("id:sidebar-toggle")
	app.Find("id:mobile-filters-toggle")
	app.Find("id:mobile-bottom-dock")
	app.Find("id:mobile-bottom-blur")
	app.Find("id:mobile-dock-library")
	app.Find("id:inspector-toggle")
	app.Find("id:mobile-dock-search")
	if app.Exists("id:filter-bar") {
		t.Fatal("expected filter-bar to be collapsed by default on mobile")
	}
	if app.Exists("id:header-back") || app.Exists("id:header-forward") || app.Exists("id:header-zoom") || app.Exists("id:header-search") {
		t.Fatal("expected mobile gallery header to omit desktop nav/zoom/search controls")
	}

	// Pressing mobile-filters-toggle expands and collapses filter-bar.
	app.Press("id:mobile-filters-toggle")
	app.Settle()
	app.Find("id:filter-bar")
	app.Press("id:mobile-filters-toggle")
	app.Settle()
	if app.Exists("id:filter-bar") {
		t.Fatal("expected filter-bar to collapse after pressing mobile-filters-toggle again")
	}

	// Pressing mobile-dock-search expands the inline bottom search input.
	app.Press("id:mobile-dock-search")
	app.Settle()
	app.Find("id:mobile-bottom-search")
	app.Find("id:header-search")
	app.Press("id:header-clear-search")
	app.Settle()
	if app.Exists("id:mobile-bottom-search") {
		t.Fatal("expected mobile-bottom-search to collapse after pressing close")
	}

	items := ws.items.Get()
	if len(items) != 1 {
		t.Fatalf("expected 1 imported item, got %d", len(items))
	}
	ws.OpenPreview(items[0].ID)
	app.Settle()

	// Preview hides the bottom dock and keeps prev/next/close in the top bar.
	if app.Exists("id:mobile-bottom-dock") {
		t.Fatal("expected mobile-bottom-dock to be hidden during preview")
	}

	// Mobile preview header keeps prev/next/close but omits desktop zoom/external controls.
	app.Find("id:preview-prev")
	app.Find("id:preview-next")
	app.Find("id:preview-close")
	if app.Exists("id:preview-zoom-in") || app.Exists("id:preview-fit") || app.Exists("id:preview-open-external") {
		t.Fatal("expected mobile preview header to omit desktop zoom and external-open controls")
	}
}
