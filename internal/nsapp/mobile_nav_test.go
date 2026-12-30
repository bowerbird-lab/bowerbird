package nsapp

import (
	"image/color"
	"testing"

	"bowerbird/core"
	"bowerbird/pkg/connect"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func setupMobileAppWithSample(t *testing.T) (*Host, *Workspace, *nsgotest.App, core.Item) {
	t.Helper()
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "MobileNavLab"); err != nil {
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
	host.mainWS = ws
	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(390, 844))
	ws.RefreshAll()
	app.Settle()
	items := ws.ItemsSnapshot()
	if len(items) == 0 {
		t.Fatal("expected at least 1 imported item")
	}
	return host, ws, app, items[0]
}

func TestMobilePreviewPredictiveBackCancelAndFinish(t *testing.T) {
	_, ws, app, item := setupMobileAppWithSample(t)

	ws.OpenPreview(item.ID)
	app.Settle()
	app.Find("id:preview-overlay")

	g := app.StartBack(nsgocore.BackEdgeLeft, 0.45)
	if app.BackPreview().Moving != 0 {
		t.Fatalf("expected custom OnProgress preview to own gesture, got %+v", app.BackPreview())
	}
	overlay := app.Find("id:preview-overlay")
	if overlay.Style.Transform.TranslateX <= 0 || overlay.Style.Transform.Scale >= 1 || overlay.Style.CornerRadius <= 0 {
		t.Fatalf("expected preview-overlay predictive back transform, got %+v", overlay.Style)
	}

	g.Cancel()
	if !ws.previewOpen.Get() || !app.Exists("id:preview-overlay") {
		t.Fatal("expected cancelling predictive back to keep preview open")
	}
	overlay = app.Find("id:preview-overlay")
	if overlay.Style.Transform.TranslateX != 0 || overlay.Style.CornerRadius != 0 {
		t.Fatalf("expected cancelled preview-overlay to reset style, got %+v", overlay.Style)
	}

	g2 := app.StartBack(nsgocore.BackEdgeRight, 0.6)
	overlay = app.Find("id:preview-overlay")
	if overlay.Style.Transform.TranslateX >= 0 {
		t.Fatalf("expected right-edge predictive back to shift left, got %+v", overlay.Style)
	}
	g2.Finish()
	if ws.previewOpen.Get() || app.Exists("id:preview-overlay") {
		t.Fatal("expected finishing predictive back to close preview")
	}
}

func TestMobileBackPriorityInspectorOverPreviewAndSidebar(t *testing.T) {
	_, ws, app, item := setupMobileAppWithSample(t)

	ws.OpenPreview(item.ID)
	app.Settle()
	ws.ToggleInspector()
	app.Settle()
	if !ws.IsInspectorOpen() || !ws.previewOpen.Get() {
		t.Fatal("expected both preview and inspector open")
	}

	g := app.StartBack(nsgocore.BackEdgeLeft, 0.5)
	g.Finish()
	if ws.IsInspectorOpen() {
		t.Fatal("expected first back to close inspector")
	}
	if !ws.previewOpen.Get() {
		t.Fatal("expected preview to stay open after closing inspector")
	}

	app.Back()
	if ws.previewOpen.Get() {
		t.Fatal("expected second back to close preview")
	}

	ws.ToggleSidebar()
	app.Settle()
	if !ws.IsSidebarOpen() {
		t.Fatal("expected sidebar open")
	}
	g2 := app.StartBack(nsgocore.BackEdgeLeft, 0.4)
	g2.Cancel()
	if !ws.IsSidebarOpen() {
		t.Fatal("expected cancelling predictive back to keep sidebar open")
	}
	g3 := app.StartBack(nsgocore.BackEdgeLeft, 0.7)
	midTX := app.Find("id:mobile-sidebar-overlay").Style.Transform.TranslateX
	if midTX >= 0 {
		t.Fatalf("expected sidebar shifted left during predictive back, got TranslateX=%v", midTX)
	}
	g3.Finish()
	if ws.IsSidebarOpen() {
		t.Fatal("expected finishing predictive back to close sidebar")
	}
	afterTX := app.Find("id:mobile-sidebar-overlay").Style.Transform.TranslateX
	if afterTX > midTX {
		t.Fatalf("expected sidebar not to bounce back toward 0 on finish: midTX=%v afterTX=%v", midTX, afterTX)
	}
}

func TestMobilePageStackAndPredictiveBack(t *testing.T) {
	host, ws, app, _ := setupMobileAppWithSample(t)

	if err := host.OpenWindow(core.WindowSpec{Name: "settings"}); err != nil {
		t.Fatalf("open settings: %v", err)
	}
	app.Settle()
	if ws.CurrentMobilePage() != "settings" || ws.MobilePageDepth() != 1 {
		t.Fatalf("expected settings stack depth 1, got page=%q depth=%d", ws.CurrentMobilePage(), ws.MobilePageDepth())
	}
	app.Find("id:mobile-page-overlay")

	if err := host.OpenWindow(core.WindowSpec{Name: "logs"}); err != nil {
		t.Fatalf("open logs: %v", err)
	}
	app.Settle()
	if ws.CurrentMobilePage() != "logs" || ws.MobilePageDepth() != 2 {
		t.Fatalf("expected logs stack depth 2, got page=%q depth=%d", ws.CurrentMobilePage(), ws.MobilePageDepth())
	}

	g := app.StartBack(nsgocore.BackEdgeLeft, 0.5)
	overlay := app.Find("id:mobile-page-overlay")
	if overlay.Style.Transform.TranslateX <= 0 || overlay.Style.CornerRadius <= 0 {
		t.Fatalf("expected mobile-page-overlay predictive back transform, got %+v", overlay.Style)
	}
	g.Cancel()
	if ws.CurrentMobilePage() != "logs" {
		t.Fatalf("expected cancel to keep logs open, got %q", ws.CurrentMobilePage())
	}

	g2 := app.StartBack(nsgocore.BackEdgeLeft, 0.6)
	g2.Finish()
	if ws.CurrentMobilePage() != "settings" || ws.MobilePageDepth() != 1 {
		t.Fatalf("expected back from logs to return to settings, got page=%q depth=%d", ws.CurrentMobilePage(), ws.MobilePageDepth())
	}

	app.Press("id:mobile-page-back")
	app.Settle()
	if ws.CurrentMobilePage() != "" || app.Exists("id:mobile-page-overlay") {
		t.Fatalf("expected mobile-page-back to close settings, got %q", ws.CurrentMobilePage())
	}
}

func TestMobileFiltersAndFolderHistoryBack(t *testing.T) {
	_, ws, app, _ := setupMobileAppWithSample(t)

	folder, err := ws.svc.CreateFolder("Refs", "")
	if err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}
	ws.RefreshAll()
	ws.Navigate(NavFolder, folder.ID)
	app.Settle()
	if ws.nav.Get() != NavFolder || !ws.CanGoBack() {
		t.Fatalf("expected folder nav with back history, got nav=%q canBack=%v", ws.nav.Get(), ws.CanGoBack())
	}

	ws.ToggleMobileFilters()
	app.Settle()
	if !ws.IsMobileFiltersOpen() {
		t.Fatal("expected filters open")
	}

	app.Back()
	if ws.IsMobileFiltersOpen() {
		t.Fatal("expected first back to close filters")
	}
	if ws.nav.Get() != NavFolder {
		t.Fatalf("expected folder nav preserved after closing filters, got %q", ws.nav.Get())
	}

	g := app.StartBack(nsgocore.BackEdgeLeft, 0.5)
	g.Finish()
	if ws.nav.Get() != NavAll {
		t.Fatalf("expected back from folder to return to NavAll, got %q", ws.nav.Get())
	}
}

func TestMobileWelcomeModeStackPredictiveBack(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	host.peerEnv = connect.Env{HasHost: true}
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(390, 844))
	app.Find("id:welcome-launch-screen")

	app.Press("id:welcome-start-btn")
	app.Settle()
	app.Find("id:welcome-connect-screen")

	app.Press("id:welcome-source-btn")
	app.Settle()
	app.Find("id:welcome-source-screen")

	g := app.StartBack(nsgocore.BackEdgeLeft, 0.45)
	wv := app.Find("id:welcome-view")
	if wv.Style.Transform.TranslateX <= 0 || wv.Style.CornerRadius <= 0 {
		t.Fatalf("expected welcome-view predictive back transform, got %+v", wv.Style)
	}
	g.Cancel()
	app.Find("id:welcome-source-screen")

	app.Back()
	app.Find("id:welcome-connect-screen")

	app.Press("id:welcome-manual-btn")
	app.Settle()
	app.Find("id:welcome-manual-panel")

	app.Back()
	app.Find("id:welcome-connect-screen")

	app.Back()
	app.Find("id:welcome-launch-screen")
}
