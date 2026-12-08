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
	settingsApp.Press("text:Mobile Connection")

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

	// Verify mobile inspector overlay is collapsed by default and toggles cleanly.
	if app.Exists("id:mobile-inspector-overlay") {
		t.Fatal("expected mobile-inspector-overlay to be collapsed by default on mobile")
	}
	app.Press("id:inspector-toggle")
	if app.WaitFor("id:mobile-inspector-overlay", time.Second) == nil {
		t.Fatal("expected mobile-inspector-overlay after pressing inspector-toggle")
	}
	app.Press("id:mobile-inspector-backdrop")
	app.WaitUntil(time.Second, func() bool {
		return !app.Exists("id:mobile-inspector-overlay")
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
