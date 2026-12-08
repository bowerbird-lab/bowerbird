package nsapp

import (
	"context"
	"fmt"
	"testing"
	"time"

	"bowerbird/core"
	"bowerbird/pkg/connect"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

type mockScanner struct {
	payload string
	called  bool
}

func (m *mockScanner) Scan(done func(string, bool, error)) {
	m.called = true
	done(m.payload, false, nil)
}

type mockDiscovery struct {
	services []connect.Service
}

func (m *mockDiscovery) Browse(_ context.Context, done func([]connect.Service, error)) {
	done(m.services, nil)
}
func (m *mockDiscovery) Stop() {}

func TestPeersModalDesktopAndMobileUI(t *testing.T) {
	// Start a remote peer server to scan/pair against.
	remoteDir := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", remoteDir)
	remoteMgr := core.NewLibraryManager()
	t.Cleanup(func() {
		if srv := remoteMgr.GetMobileServer(); srv != nil {
			_ = srv.Stop()
		}
		_ = remoteMgr.CloseLibrary()
	})
	remoteSvc := core.NewService(remoteMgr)
	core.AttachManager(remoteSvc, remoteMgr)
	if _, err := remoteMgr.CreateLibrary(remoteDir, "RemoteLib"); err != nil {
		t.Fatalf("CreateLibrary remote: %v", err)
	}
	if err := remoteSvc.SetMobileServerEnabled(true); err != nil {
		t.Fatalf("SetMobileServerEnabled remote: %v", err)
	}
	remoteSrv := remoteMgr.GetMobileServer()
	remoteURL := fmt.Sprintf("http://127.0.0.1:%d", remoteSrv.GetPort())
	remoteCode := remoteSrv.GetPairingCode()
	qrPayload := fmt.Sprintf(`{"v":1,"name":"RemoteLib","hosts":[%q],"code":%q}`, remoteURL, remoteCode)

	// Local app host & workspace.
	mgr, svc, dataDir := setupIsolatedService(t)
	if _, err := mgr.CreateLibrary(dataDir, "LocalLib"); err != nil {
		t.Fatalf("CreateLibrary local: %v", err)
	}
	_ = svc.SetMobileServerEnabled(true)

	host := NewTestHost(svc, dataDir)
	scanner := &mockScanner{payload: qrPayload}
	host.peerEnv = connect.Env{
		HasHost:   true,
		Scanner:   scanner,
		Discovery: &mockDiscovery{services: []connect.Service{{Name: "RemoteLib", Hosts: []string{"127.0.0.1"}, Port: remoteSrv.GetPort()}}},
		Device:    connect.Device{Name: "TestPhone"},
	}
	ws := NewWorkspace(host, svc)
	// The peers modal lives in Settings; this test asserts on it directly, so
	// leave the mobile welcome screen (which covers MainView with no paired peer).
	ws.DismissWelcome()

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(420, 800))
	if app.Exists("id:header-peers-btn") {
		t.Fatal("expected no header-peers-btn in main workspace header")
	}

	settingsApp := nsgotest.Start(t, SettingsView(host, ws), nsgotest.Size(960, 680))
	settingsApp.Press("text:Connect Other Devices")

	if settingsApp.Find("id:peers-qr-matrix") == nil {
		t.Fatal("expected peers-qr-matrix to render in Mobile Connection settings when local PeerServer is running")
	}
	if settingsApp.Find("id:peers-scan-btn") == nil {
		t.Fatal("expected peers-scan-btn in Mobile Connection settings when host Scanner is available")
	}

	settingsApp.Press("id:peers-scan-btn")
	if !scanner.called {
		t.Fatal("expected Scanner.Scan to be invoked")
	}

	settingsApp.WaitUntil(3*time.Second, func() bool {
		return len(host.PeerStore().List()) > 0
	})
	peers := host.PeerStore().List()
	if len(peers) != 1 || peers[0].BaseURL != remoteURL {
		t.Fatalf("expected paired peer %q in PeerStore, got %+v", remoteURL, peers)
	}

	// Verify mobile inspector overlay is offscreen by default and toggles cleanly.
	if tx := app.Find("id:mobile-inspector-overlay").Style.Transform.TranslateX; tx <= 0 {
		t.Fatalf("expected mobile-inspector-overlay to be offscreen by default, got TranslateX=%v", tx)
	}
	app.Press("id:inspector-toggle")
	app.WaitUntil(time.Second, func() bool {
		return app.Find("id:mobile-inspector-overlay").Style.Transform.TranslateX == 0
	})
	app.Press("id:mobile-inspector-backdrop")
	app.WaitUntil(time.Second, func() bool {
		return app.Find("id:mobile-inspector-overlay").Style.Transform.TranslateX > 0
	})
}

func TestMobileSetupPairComputerButton(t *testing.T) {
	remoteDir := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", remoteDir)
	remoteMgr := core.NewLibraryManager()
	t.Cleanup(func() {
		if srv := remoteMgr.GetMobileServer(); srv != nil {
			_ = srv.Stop()
		}
		_ = remoteMgr.CloseLibrary()
	})
	remoteSvc := core.NewService(remoteMgr)
	core.AttachManager(remoteSvc, remoteMgr)
	if _, err := remoteMgr.CreateLibrary(remoteDir, "RemoteLib"); err != nil {
		t.Fatalf("CreateLibrary remote: %v", err)
	}
	if err := remoteSvc.SetMobileServerEnabled(true); err != nil {
		t.Fatalf("SetMobileServerEnabled remote: %v", err)
	}
	remoteSrv := remoteMgr.GetMobileServer()
	remoteURL := fmt.Sprintf("http://127.0.0.1:%d", remoteSrv.GetPort())
	qrPayload := fmt.Sprintf(`{"v":1,"name":"RemoteLib","hosts":[%q],"code":%q}`, remoteURL, remoteSrv.GetPairingCode())

	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	scanner := &mockScanner{payload: qrPayload}
	host.peerEnv = connect.Env{
		HasHost: true,
		Scanner: scanner,
		Device:  connect.Device{Name: "TestPhone"},
	}
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(420, 800))
	// A mobile install with no library and no paired peer shows the connect
	// onboarding screen, which now owns the pairing entry that setup-view used
	// to provide here.
	if app.Find("id:welcome-view") == nil {
		t.Fatal("expected welcome-view on mobile with no library and no paired peer")
	}
	app.Press("id:welcome-scan-btn")
	if app.WaitFor("id:workspace-shell", 3*time.Second) == nil {
		t.Fatal("expected workspace-shell after scanning remote QR code")
	}
	if !ws.IsRemote() {
		t.Fatal("expected workspace to be in remote peer mode")
	}
}

func TestPeers_RemembersConnectedDevicesAcrossRestarts(t *testing.T) {
	remoteDir := t.TempDir()
	remoteMgr := core.NewLibraryManager()
	t.Cleanup(func() { _ = remoteMgr.CloseLibrary() })
	remoteSvc := core.NewService(remoteMgr)
	core.AttachManager(remoteSvc, remoteMgr)
	if _, err := remoteMgr.CreateLibrary(remoteDir, "StudioDesktop"); err != nil {
		t.Fatalf("CreateLibrary remote: %v", err)
	}
	if err := remoteSvc.SetMobileServerEnabled(true); err != nil {
		t.Fatalf("SetMobileServerEnabled remote: %v", err)
	}
	remoteSrv := remoteMgr.GetMobileServer()
	remoteURL := fmt.Sprintf("http://127.0.0.1:%d", remoteSrv.GetPort())
	qrPayload := fmt.Sprintf(`{"v":1,"name":"StudioDesktop","hosts":[%q],"code":%q}`, remoteURL, remoteSrv.GetPairingCode())

	// First session: desktop host pairs and connects to another device.
	_, svc1, dataDir := setupIsolatedService(t)
	host1 := NewTestHost(svc1, dataDir)
	ws1 := NewWorkspace(host1, svc1)
	app1 := nsgotest.Start(t, MainView(host1, ws1), nsgotest.Size(1280, 800))

	ws1.peersOpen.Set(true)
	app1.WaitFor("id:peers-modal", 2*time.Second)
	app1.Type("id:peers-address-input", qrPayload)
	app1.Press("id:peers-connect-btn")
	app1.WaitUntil(5*time.Second, func() bool { return ws1.IsRemote() && len(host1.PeerStore().List()) == 1 })

	saved := host1.PeerStore().List()
	if len(saved) != 1 || saved[0].BaseURL != remoteURL {
		t.Fatalf("PeerStore after connect = %+v, want %q", saved, remoteURL)
	}
	if host1.PeerStore().ActiveID() == "" {
		t.Fatal("expected ActiveID to be persisted after connecting")
	}

	// Second session: new Host + Workspace using the same dataDir restores the remembered device.
	_, svc2, _ := setupIsolatedService(t)
	host2 := NewTestHost(svc2, dataDir)
	ws2 := NewWorkspace(host2, svc2)
	app2 := nsgotest.Start(t, MainView(host2, ws2), nsgotest.Size(1280, 800))

	if !ws2.IsRemote() {
		t.Fatal("expected second session to restore active remote peer on startup")
	}
	if got := ws2.RemotePeer(); got == nil || got.BaseURL != remoteURL {
		t.Fatalf("restored RemotePeer = %+v, want %q", got, remoteURL)
	}

	// Disconnecting clears ActiveID while keeping the device remembered in PeerStore.
	ws2.DisconnectRemotePeer()
	if ws2.IsRemote() {
		t.Fatal("expected DisconnectRemotePeer to leave remote mode")
	}
	if host2.PeerStore().ActiveID() != "" {
		t.Fatalf("expected ActiveID to be cleared on disconnect, got %q", host2.PeerStore().ActiveID())
	}
	if len(host2.PeerStore().List()) != 1 {
		t.Fatalf("expected saved device to remain in PeerStore after disconnect, got %d", len(host2.PeerStore().List()))
	}
	_ = app2
}
