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

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(420, 800))
	app.Press("id:header-peers-btn")

	if app.Find("id:peers-modal") == nil {
		t.Fatal("expected peers-modal to open")
	}
	if app.Find("id:peers-qr-matrix") == nil {
		t.Fatal("expected peers-qr-matrix to render when local PeerServer is running")
	}
	if app.Find("id:peers-scan-btn") == nil {
		t.Fatal("expected peers-scan-btn when host Scanner is available")
	}

	app.Press("id:peers-scan-btn")
	if !scanner.called {
		t.Fatal("expected Scanner.Scan to be invoked")
	}

	app.WaitUntil(3*time.Second, func() bool {
		return len(host.PeerStore().List()) > 0
	})
	peers := host.PeerStore().List()
	if len(peers) != 1 || peers[0].BaseURL != remoteURL {
		t.Fatalf("expected paired peer %q in PeerStore, got %+v", remoteURL, peers)
	}

	// Verify mobile inspector overlay renders cleanly on mobile runtime.
	ws.SavePrefs(func(p *Prefs) { p.InspectorOpen = true })
	if app.WaitFor("id:mobile-inspector-overlay", time.Second) == nil {
		t.Fatal("expected mobile-inspector-overlay when InspectorOpen=true on mobile host")
	}
}
