package nsapp

import (
	"context"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bowerbird/core"
	"bowerbird/pkg/connect"
	"bowerbird/pkg/preview"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type testRemotePeerServer struct {
	mgr     *core.LibraryManager
	svc     *core.Service
	baseURL string
	token   string
	libs    []*core.LibraryInfo
}

func startTestRemotePeerServer(t *testing.T, libSpecs []struct {
	name  string
	files []string
}) *testRemotePeerServer {
	t.Helper()
	root := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", filepath.Join(root, "userdata"))
	t.Setenv("BOWERBIRD_API_PORT", "0")
	mgr := core.NewLibraryManager()
	t.Cleanup(func() {
		if srv := mgr.GetMobileServer(); srv != nil {
			_ = srv.Stop()
		}
		_ = mgr.CloseLibrary()
	})
	svc := core.NewService(mgr)
	core.AttachManager(svc, mgr)

	var libs []*core.LibraryInfo
	for _, spec := range libSpecs {
		info, err := mgr.CreateLibrary(root, spec.name)
		if err != nil {
			t.Fatalf("CreateLibrary(%s): %v", spec.name, err)
		}
		if len(spec.files) > 0 {
			if _, err := mgr.ImportFiles(spec.files); err != nil {
				t.Fatalf("ImportFiles(%s): %v", spec.name, err)
			}
		}
		libs = append(libs, info)
	}
	if len(libs) > 1 {
		if _, err := mgr.OpenLibrary(libs[0].Path); err != nil {
			t.Fatalf("OpenLibrary(%s): %v", libs[0].Path, err)
		}
	}
	if err := svc.SetMobileServerEnabled(true); err != nil {
		t.Fatalf("SetMobileServerEnabled: %v", err)
	}
	srv := mgr.GetMobileServer()
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", srv.GetPort())
	c := connect.New(connect.Config{BaseURL: baseURL, DeviceID: "test-phone", DeviceName: "TestPhone", Platform: "ios"})
	pr, err := c.Pair(context.Background(), srv.GetPairingCode())
	if err != nil {
		t.Fatalf("Pair: %v", err)
	}
	return &testRemotePeerServer{
		mgr:     mgr,
		svc:     svc,
		baseURL: baseURL,
		token:   pr.Token,
		libs:    libs,
	}
}

func TestMobileRemoteGalleryScrollLoadMore(t *testing.T) {
	imgDir := t.TempDir()
	files := make([]string, 0, 25)
	for i := 0; i < 25; i++ {
		files = append(files, writeTestPNG(t, imgDir, fmt.Sprintf("item_%02d.png", i), 32, 32, color.RGBA{
			R: uint8(40 + i*7),
			G: uint8(90 + i*3),
			B: 180,
			A: 255,
		}))
	}
	remote := startTestRemotePeerServer(t, []struct {
		name  string
		files []string
	}{{name: "BigRemoteLib", files: files}})

	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	host.pluginHost.SetLocalDirs(filepath.Join("..", "..", "plugins"))
	host.SyncPlugins()
	host.peerEnv = connect.Env{HasHost: true}
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)
	ws.remotePageSize = 10
	ws.DismissWelcome()
	host.mainWS = ws

	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		return nsgocore.View{TestID: "remote-pagination-host"}
	}, nsgotest.Size(390, 844))
	rec := connect.PeerRecord{
		ID:          "peer-big",
		Name:        "StudioMac",
		LibraryName: "BigRemoteLib",
		BaseURL:     remote.baseURL,
		Token:       remote.token,
	}
	ws.ConnectRemotePeer(rec)

	app.WaitUntil(3*time.Second, func() bool {
		return ws.IsRemote() && len(ws.ItemsSnapshot()) == 10 && ws.totalCount.Get() == 25
	})
	layoutRevBefore := ws.layoutRev.Get()

	ws.PrefetchPage(8)
	app.WaitUntil(3*time.Second, func() bool {
		return len(ws.ItemsSnapshot()) == 20
	})
	if got := ws.layoutRev.Get(); got != layoutRevBefore {
		t.Fatalf("expected appending remote page to preserve layoutRev %d, got %d", layoutRevBefore, got)
	}

	ws.PrefetchPage(18)
	app.WaitUntil(3*time.Second, func() bool {
		return len(ws.ItemsSnapshot()) == 25 && ws.remoteExhausted
	})

	seen := make(map[string]bool, 25)
	for _, it := range ws.ItemsSnapshot() {
		if seen[it.ID] {
			t.Fatalf("duplicate remote item ID after pagination: %s", it.ID)
		}
		seen[it.ID] = true
	}
}

func TestMobileBuiltInImagePreviewAndOverlays(t *testing.T) {
	imgDir := t.TempDir()
	png1 := writeTestPNG(t, imgDir, "first.png", 120, 80, color.RGBA{R: 220, G: 60, B: 60, A: 255})
	png2 := writeTestPNG(t, imgDir, "second.png", 80, 120, color.RGBA{R: 60, G: 200, B: 90, A: 255})
	svgPath := filepath.Join(imgDir, "vector.svg")
	svgBody := `<svg xmlns="http://www.w3.org/2000/svg" width="64" height="64"><rect width="64" height="64" fill="#3366ff"/></svg>`
	if err := os.WriteFile(svgPath, []byte(svgBody), 0o600); err != nil {
		t.Fatal(err)
	}
	remote := startTestRemotePeerServer(t, []struct {
		name  string
		files []string
	}{{name: "PreviewRemoteLib", files: []string{png1, png2, svgPath}}})

	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	host.pluginHost.SetLocalDirs(filepath.Join("..", "..", "plugins"))
	host.SyncPlugins()
	host.peerEnv = connect.Env{HasHost: true}
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)
	ws.DismissWelcome()
	host.mainWS = ws

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(390, 844))
	overlayOpen := nsgocore.NewSignal(ws.scope, false)
	ws.RegisterPreviewOverlay(testPreviewOverlay{open: overlayOpen})
	ws.ConnectRemotePeer(connect.PeerRecord{
		ID:          "peer-prev",
		Name:        "WorkMac",
		LibraryName: "PreviewRemoteLib",
		BaseURL:     remote.baseURL,
		Token:       remote.token,
	})
	app.WaitUntil(3*time.Second, func() bool {
		return ws.IsRemote() && len(ws.ItemsSnapshot()) == 3
	})

	var pngItem, svgItem core.Item
	for _, it := range ws.ItemsSnapshot() {
		if strings.EqualFold(it.Extension, "svg") {
			svgItem = it
		} else if pngItem.ID == "" {
			pngItem = it
		}
	}
	if pngItem.ID == "" || svgItem.ID == "" {
		t.Fatalf("expected both PNG and SVG remote items, got %+v", ws.ItemsSnapshot())
	}

	built := buildPreviewItem(host, ws, nil, pngItem, MediaKind(pngItem))
	if !strings.Contains(built.ThumbPath, "/api/v1/thumbs/") {
		t.Fatalf("expected remote preview ThumbPath to use remote thumb URL, got %q", built.ThumbPath)
	}
	if !strings.Contains(built.FilePath, "/api/v1/originals/") {
		t.Fatalf("expected remote preview FilePath to use remote original URL, got %q", built.FilePath)
	}

	builtSVG := buildPreviewItem(host, ws, nil, svgItem, MediaKind(svgItem))
	if builtSVG.Kind != preview.KindCustom || !builtSVG.AllowZoom {
		t.Fatalf("expected remote SVG to match svg-preview plugin, got kind=%q allowZoom=%v", builtSVG.Kind, builtSVG.AllowZoom)
	}

	ws.OpenPreview(pngItem.ID)
	app.WaitUntil(3*time.Second, func() bool {
		return app.Exists("id:preview-image")
	})
	app.Find("id:preview-overlay")
	app.Find("id:preview-stage")
	app.Find("id:preview-image")
	app.Find("id:test-overlay-toggle")

	app.Press("id:test-overlay-toggle")
	app.Settle()
	if !overlayOpen.Get() {
		t.Fatal("expected preview overlay header button to be interactive on mobile")
	}
	app.Find("id:test-overlay-panel")

	app.Press("id:preview-zoom-pill")
	app.Settle()
	if z := ws.previewZoom.Get(); z < 1.9 {
		t.Fatalf("expected tapping zoom pill to zoom in to 200%%, got %.2f", z)
	}
	app.Press("id:preview-zoom-pill")
	app.Settle()
	if z := ws.previewZoom.Get(); z > 1.05 {
		t.Fatalf("expected second tap on zoom pill to reset to 100%%, got %.2f", z)
	}

	ws.ToggleMobilePreviewChrome()
	app.Settle()
	if app.Exists("id:mobile-preview-header") {
		t.Fatal("expected ToggleMobilePreviewChrome to hide mobile-preview-header")
	}
	ws.ToggleMobilePreviewChrome()
	app.Settle()
	app.Find("id:mobile-preview-header")
}

func TestMobileLibrarySwitcherGroupsByComputerAndSwitchesAllLibs(t *testing.T) {
	imgDir := t.TempDir()
	imgA1 := writeTestPNG(t, imgDir, "alpha_one.png", 32, 32, color.RGBA{R: 200, G: 40, B: 40, A: 255})
	imgA2 := writeTestPNG(t, imgDir, "alpha_two.png", 32, 32, color.RGBA{R: 40, G: 200, B: 40, A: 255})
	imgB1 := writeTestPNG(t, imgDir, "beta_one.png", 32, 32, color.RGBA{R: 40, G: 40, B: 200, A: 255})
	imgB2 := writeTestPNG(t, imgDir, "beta_two.png", 32, 32, color.RGBA{R: 200, G: 200, B: 40, A: 255})
	imgLocal := writeTestPNG(t, imgDir, "local_phone.png", 32, 32, color.RGBA{R: 160, G: 80, B: 200, A: 255})

	compA := startTestRemotePeerServer(t, []struct {
		name  string
		files []string
	}{
		{name: "AlphaOne", files: []string{imgA1}},
		{name: "AlphaTwo", files: []string{imgA2}},
	})
	compB := startTestRemotePeerServer(t, []struct {
		name  string
		files []string
	}{
		{name: "BetaOne", files: []string{imgB1}},
		{name: "BetaTwo", files: []string{imgB2}},
	})

	_, svc, dataDir := setupIsolatedService(t)
	localParent := t.TempDir()
	if _, err := svc.CreateLibrary(localParent, "LocalPhoneLib"); err != nil {
		t.Fatalf("CreateLibrary local: %v", err)
	}
	if _, err := svc.ImportFiles([]string{imgLocal}); err != nil {
		t.Fatalf("ImportFiles local: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	host.pluginHost.SetLocalDirs(filepath.Join("..", "..", "plugins"))
	host.SyncPlugins()
	host.peerEnv = connect.Env{HasHost: true}
	core.AttachHost(svc, host)
	recA := connect.PeerRecord{
		ID:          "peer-comp-a",
		Name:        "StudioMac",
		LibraryName: "AlphaOne",
		BaseURL:     compA.baseURL,
		Token:       compA.token,
	}
	recB := connect.PeerRecord{
		ID:          "peer-comp-b",
		Name:        "OfficePC",
		LibraryName: "BetaOne",
		BaseURL:     compB.baseURL,
		Token:       compB.token,
	}
	_ = host.PeerStore().Upsert(recA)
	_ = host.PeerStore().Upsert(recB)

	ws := NewWorkspace(host, svc)
	ws.DismissWelcome()
	host.mainWS = ws

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(390, 844))
	ws.ConnectRemotePeer(recA)
	app.WaitUntil(3*time.Second, func() bool {
		items := ws.ItemsSnapshot()
		return ws.IsRemote() && len(items) == 1 && items[0].Filename == "alpha_one.png"
	})

	ws.SetMobileLibrarySheetOpen(true)
	app.Settle()

	alphaTwoID := "mobile-lib-sheet-peer-" + peerKeyForRecord(recA) + "-" + compA.libs[1].ID
	betaTwoID := "mobile-lib-sheet-peer-" + peerKeyForRecord(recB) + "-" + compB.libs[1].ID

	app.WaitUntil(3*time.Second, func() bool {
		return app.Exists("id:mobile-lib-peer-group-"+peerKeyForRecord(recA)) &&
			app.Exists("id:mobile-lib-peer-group-"+peerKeyForRecord(recB)) &&
			app.Exists("id:"+alphaTwoID) &&
			app.Exists("id:"+betaTwoID) &&
			app.Exists("id:mobile-lib-local-group")
	})

	app.Press("id:" + alphaTwoID)
	app.WaitUntil(3*time.Second, func() bool {
		items := ws.ItemsSnapshot()
		return ws.IsRemote() && len(items) == 1 && items[0].Filename == "alpha_two.png"
	})

	ws.SetMobileLibrarySheetOpen(true)
	app.WaitFor("id:"+betaTwoID, 3*time.Second)
	app.Press("id:" + betaTwoID)
	app.WaitUntil(3*time.Second, func() bool {
		items := ws.ItemsSnapshot()
		peer := ws.RemotePeer()
		return ws.IsRemote() && peer != nil && peer.BaseURL == compB.baseURL && len(items) == 1 && items[0].Filename == "beta_two.png"
	})

	ws.SetMobileLibrarySheetOpen(true)
	app.WaitFor("id:mobile-lib-local-group", 3*time.Second)
	app.Press("text:LocalPhoneLib")
	app.WaitUntil(3*time.Second, func() bool {
		items := ws.ItemsSnapshot()
		return !ws.IsRemote() && len(items) == 1 && items[0].Filename == "local_phone.png"
	})
}
