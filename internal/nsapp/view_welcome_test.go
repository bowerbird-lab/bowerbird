package nsapp

import (
	"fmt"
	"testing"
	"time"

	"bowerbird/core"
	"bowerbird/pkg/connect"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestFormatAutoIP(t *testing.T) {
	cases := []struct {
		prev, next, want string
	}{
		{"", "192", "192."},
		{"192.", "1921", "192.1"},
		{"", "19216811", "192.168.11"},
		{"", "192..168", "192.168."},
		{"", "192.168.1.1", "192.168.1.1"},
		{"192.168.1", "192.168.", "192.168."},
		{"192.168.1", "192.168", "192.168"},
		{"", "1.2.3.4.5", "1.2.3.4"},
		{"", "http://192.168.1.8:17878", "http://192.168.1.8:17878"},
		{"", "https://host", "https://host"},
	}
	for _, tc := range cases {
		if got := formatAutoIP(tc.prev, tc.next); got != tc.want {
			t.Errorf("formatAutoIP(%q, %q) = %q, want %q", tc.prev, tc.next, got, tc.want)
		}
	}
}

func TestBuildAddressFromIPPort(t *testing.T) {
	cases := []struct {
		ip, port, want string
	}{
		{"192.168.1.8", "", "192.168.1.8:17878"},
		{"192.168.1.8", "9000", "192.168.1.8:9000"},
		{" 192 . 168 . 1 . 8 ", "", "192.168.1.8:17878"},
		{"192.168.1.8:9000", "1234", "192.168.1.8:9000"},
		{"http://192.168.1.8:17878", "", "http://192.168.1.8:17878"},
		{"", "", ""},
	}
	for _, tc := range cases {
		if got := buildAddressFromIPPort(tc.ip, tc.port); got != tc.want {
			t.Errorf("buildAddressFromIPPort(%q, %q) = %q, want %q", tc.ip, tc.port, got, tc.want)
		}
	}
}

// TestWelcomeViewMobileNoPeers renders the mobile onboarding screen on a host
// with no paired peer and checks the three entries are present.
func TestWelcomeViewMobileNoPeers(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	host.peerEnv = connect.Env{HasHost: true, Device: connect.Device{Name: "TestPhone"}}
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(390, 844))

	if !mobileWelcomeVisible(host, ws) {
		t.Fatal("expected welcome to be visible on mobile with no paired peer")
	}
	app.Find("id:welcome-view")
	app.Find("id:welcome-scan-btn")
	app.Find("id:welcome-discover-btn")
	app.Find("id:welcome-manual-btn")
}

// TestWelcomeViewNilCapabilitiesDegrade checks that a mobile host with no
// scanner and no discovery reports a hint instead of panicking.
func TestWelcomeViewNilCapabilitiesDegrade(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	host.peerEnv = connect.Env{HasHost: true}
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(390, 844))

	app.Press("id:welcome-scan-btn")
	app.Find("text:QR scanning is unavailable on this device")

	app.Press("id:welcome-discover-btn")
	app.Find("text:LAN discovery unavailable on this device")
}

// TestWelcomeHiddenOnDesktop checks the desktop path never renders welcome.
func TestWelcomeHiddenOnDesktop(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1100, 760))

	if mobileWelcomeVisible(host, ws) {
		t.Fatal("expected welcome to stay hidden on desktop")
	}
	if app.Exists("id:welcome-view") {
		t.Fatal("expected no welcome-view on desktop")
	}
	app.Find("id:setup-view")
}

// TestWelcomeSkippedWithPairedPeer checks a mobile install that already paired
// a peer goes straight to the workspace.
func TestWelcomeSkippedWithPairedPeer(t *testing.T) {
	mgr, svc, dataDir := setupIsolatedService(t)
	if _, err := mgr.CreateLibrary(dataDir, "LocalLib"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	host.peerEnv = connect.Env{HasHost: true}
	core.AttachHost(svc, host)
	if err := host.PeerStore().Upsert(connect.PeerRecord{ID: "peer-1", BaseURL: "http://127.0.0.1:1", Name: "Desk"}); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(390, 844))

	if mobileWelcomeVisible(host, ws) {
		t.Fatal("expected welcome to be skipped when a peer is already paired")
	}
	if app.Exists("id:welcome-view") {
		t.Fatal("expected no welcome-view when a peer is already paired")
	}
}

// TestWelcomeDismissLeavesToWorkspace checks the skip action leaves welcome.
func TestWelcomeDismissLeavesToWorkspace(t *testing.T) {
	mgr, svc, dataDir := setupIsolatedService(t)
	if _, err := mgr.CreateLibrary(dataDir, "LocalLib"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	host.peerEnv = connect.Env{HasHost: true}
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(390, 844))
	app.Find("id:welcome-view")

	app.Press("id:welcome-skip-btn")
	app.WaitForGone("id:welcome-view", 2*time.Second)
	app.Find("id:workspace-shell")
}

// TestWelcomeScanConnectsAndLeaves checks that scanning a pairing QR code
// pairs the peer and the workspace leaves the welcome screen.
func TestWelcomeScanConnectsAndLeaves(t *testing.T) {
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
	host.peerEnv = connect.Env{HasHost: true, Scanner: scanner, Device: connect.Device{Name: "TestPhone"}}
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(390, 844))
	app.Find("id:welcome-view")

	app.Press("id:welcome-scan-btn")
	if !scanner.called {
		t.Fatal("expected Scanner.Scan to be invoked from welcome")
	}

	app.WaitUntil(5*time.Second, func() bool { return len(host.PeerStore().List()) > 0 })
	app.WaitForGone("id:welcome-view", 5*time.Second)
	app.Find("id:workspace-shell")
	if !ws.IsRemote() {
		t.Fatal("expected workspace to be in remote peer mode after scanning")
	}
}
