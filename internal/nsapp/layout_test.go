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

	desktopHost := NewTestHost(svc, dataDir)
	core.AttachHost(svc, desktopHost)
	desktopWS := NewWorkspace(desktopHost, svc)
	desktopApp := nsgotest.Start(t, MainView(desktopHost, desktopWS), nsgotest.Size(1100, 760))
	desktopApp.Find("id:setup-create-btn")
	desktopApp.Find("id:setup-open-btn")
	if desktopApp.Exists("id:setup-pair-btn") {
		t.Fatal("expected no setup-pair-btn on desktop setup")
	}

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

	app.Find("id:mobile-header")
	app.Find("id:mobile-header-blur")
	app.Find("id:mobile-header-title")
	app.Find("id:mobile-header-count")
	leftPill := app.Find("id:mobile-header-left-pill")
	if leftPill.Bounds().Size.Width != leftPill.Bounds().Size.Height {
		t.Fatalf("expected circular mobile-header-left-pill, got %+v", leftPill.Bounds().Size)
	}
	rightPill := app.Find("id:mobile-header-right-pill")
	if rightPill.Bounds().Size.Height != leftPill.Bounds().Size.Height {
		t.Fatalf("expected right pill height (%v) to match left circle height (%v)", rightPill.Bounds().Size.Height, leftPill.Bounds().Size.Height)
	}
	sbBtn := app.Find("id:sidebar-toggle")
	if sbBtn.Bounds().Size.Width != sbBtn.Bounds().Size.Height {
		t.Fatalf("expected circular sidebar-toggle, got %+v", sbBtn.Bounds().Size)
	}
	app.Find("id:mobile-layout-toggle")
	app.Find("id:mobile-filters-toggle")
	app.Find("id:mobile-bottom-dock")
	app.Find("id:mobile-bottom-blur")
	app.Find("id:mobile-bottom-pill")
	dockLib := app.Find("id:mobile-dock-library")
	if dockLib.Bounds().Size.Height != sbBtn.Bounds().Size.Height {
		t.Fatalf("expected bottom dock tab height (%v) to match top button height (%v)", dockLib.Bounds().Size.Height, sbBtn.Bounds().Size.Height)
	}
	app.Find("id:mobile-dock-tags")
	app.Find("id:mobile-dock-search")
	app.Find("id:mobile-dock-import")
	if app.Exists("id:filter-bar") {
		t.Fatal("expected filter-bar to be collapsed by default on mobile")
	}
	if app.Exists("id:header-back") || app.Exists("id:header-forward") || app.Exists("id:header-zoom") || app.Exists("id:header-search") {
		t.Fatal("expected mobile gallery header to omit desktop nav/zoom/search controls")
	}

	prevLayout := ws.prefs.Get().LayoutMode
	app.Press("id:mobile-layout-toggle")
	app.Settle()
	if ws.prefs.Get().LayoutMode == prevLayout {
		t.Fatalf("expected mobile-layout-toggle to cycle layout mode from %q", prevLayout)
	}

	app.Press("id:mobile-filters-toggle")
	app.Settle()
	app.Find("id:filter-bar")
	app.Press("id:mobile-filters-toggle")
	app.Settle()
	if app.Exists("id:filter-bar") {
		t.Fatal("expected filter-bar to collapse after pressing mobile-filters-toggle again")
	}

	app.Press("id:mobile-dock-search")
	app.Settle()
	app.Find("id:mobile-bottom-search")
	app.Find("id:header-search")
	app.Press("id:header-clear-search")
	app.Settle()
	if app.Exists("id:mobile-bottom-search") {
		t.Fatal("expected mobile-bottom-search to collapse after pressing close")
	}

	app.Press("id:mobile-dock-tags")
	app.Settle()
	app.Find("id:tags-view")
	app.Press("id:mobile-dock-library")
	app.Settle()

	ws.SetMobileSelectMode(true)
	app.Settle()
	app.Find("id:mobile-select-header")
	app.Find("id:mobile-batch-bar")
	app.Find("id:mobile-batch-tag")
	app.Find("id:mobile-batch-folder")
	app.Find("id:mobile-batch-favorite")
	app.Find("id:mobile-batch-share")
	app.Find("id:mobile-batch-delete")
	app.Press("id:mobile-select-all")
	app.Settle()
	if len(ws.selectedIDs.Get()) != 1 {
		t.Fatalf("expected select-all to select 1 item, got %d", len(ws.selectedIDs.Get()))
	}
	app.Press("id:mobile-batch-tag")
	app.Settle()
	app.Find("id:mobile-batch-sheet")
	app.Back()
	app.Settle()
	if app.Exists("id:mobile-batch-sheet") {
		t.Fatal("expected back to close mobile-batch-sheet")
	}
	app.Press("id:mobile-select-cancel")
	app.Settle()
	if ws.IsMobileSelectMode() || app.Exists("id:mobile-batch-bar") {
		t.Fatal("expected cancel to exit multi-select mode")
	}

	items := ws.ItemsSnapshot()
	if len(items) != 1 {
		t.Fatalf("expected 1 imported item, got %d", len(items))
	}
	ws.OpenPreview(items[0].ID)
	app.Settle()

	if app.Exists("id:mobile-bottom-dock") {
		t.Fatal("expected mobile-bottom-dock to be hidden during preview")
	}
	if app.Exists("id:mobile-header") {
		t.Fatal("expected workspace mobile-header to be hidden during preview")
	}

	app.Find("id:mobile-preview-header")
	app.Find("id:preview-close")
	app.Find("id:inspector-toggle")
	app.Find("id:mobile-preview-more")
	app.Find("id:preview-zoom-pill")
	app.Find("id:mobile-preview-action-bar")
	app.Find("id:mobile-preview-favorite")
	app.Find("id:mobile-preview-tag")
	app.Find("id:mobile-preview-share")
	app.Find("id:mobile-preview-delete")
	if app.Exists("id:preview-zoom-in") || app.Exists("id:preview-fit") || app.Exists("id:preview-open-external") {
		t.Fatal("expected mobile preview header to omit desktop zoom and external-open controls")
	}

	app.Press("id:inspector-toggle")
	app.Settle()
	app.Find("id:mobile-inspector-header")
	app.Find("id:inspector-tab-details")
	app.Find("id:inspector-tab-pages")
	app.Find("id:inspector-favorite")
	app.Find("id:inspector-share")
	app.Find("id:inspector-open-original")
	app.Press("id:mobile-inspector-close")
	app.Settle()
	if ws.IsInspectorOpen() {
		t.Fatal("expected inspector sheet to close")
	}

	ws.ToggleMobilePreviewChrome()
	app.Settle()
	if app.Exists("id:mobile-preview-header") || app.Exists("id:mobile-preview-action-bar") {
		t.Fatal("expected clean preview mode to hide top header and bottom action bar")
	}
	ws.ToggleMobilePreviewChrome()
	app.Settle()
	app.Find("id:mobile-preview-header")

	ws.ClosePreview()
	app.Settle()
	parent, err := svc.CreateFolder("Parent", "")
	if err != nil {
		t.Fatalf("CreateFolder parent: %v", err)
	}
	if _, err := svc.CreateFolder("Child", parent.ID); err != nil {
		t.Fatalf("CreateFolder child: %v", err)
	}
	ws.RefreshAll()
	ws.Navigate(NavFolder, parent.ID)
	app.Settle()
	app.Find("id:gallery-subfolders")
	header := app.Find("id:mobile-header")
	headerBottom := header.Bounds().Origin.Y + header.Bounds().Size.Height
	childText := app.Find("text:Child")
	if childText.Bounds().Origin.Y < headerBottom {
		t.Fatalf("expected subfolder card text Y (%v) to sit below mobile-header bottom (%v)", childText.Bounds().Origin.Y, headerBottom)
	}
	if app.Exists("id:mobile-gallery-top-spacer") {
		t.Fatal("expected mobile-gallery-top-spacer to be omitted when subfolder strip is visible")
	}
}
