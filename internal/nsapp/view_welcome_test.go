package nsapp

import (
	"fmt"
	"strconv"
	"testing"
	"time"

	"bowerbird/core"
	"bowerbird/pkg/connect"

	nsgocore "github.com/nsgo-dev/nsgo/core"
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

func TestWelcomeIPAndOctetHelpers(t *testing.T) {
	if !isValidIPv4("192.168.1.8") {
		t.Fatal("expected valid IPv4")
	}
	if isValidIPv4("192.168.1") || isValidIPv4("999.1.1.1") || isValidIPv4("") {
		t.Fatal("expected invalid IPv4")
	}
	if !isValidPeerInput("http://192.168.1.8:17878") || !isValidPeerInput("10.0.0.1") {
		t.Fatal("expected valid peer input")
	}
	if got := digitsOnly("a1b2c3d4e5f6g7", 6); got != "123456" {
		t.Fatalf("digitsOnly = %q, want 123456", got)
	}
	octets, port, ok := splitIPv4Octets("192.168.1.8:19000")
	if !ok || octets != [4]string{"192", "168", "1", "8"} || port != "19000" {
		t.Fatalf("splitIPv4Octets unexpected: ok=%v octets=%v port=%q", ok, octets, port)
	}
}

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
	app.Find("id:welcome-launch-screen")
	app.Find("id:welcome-start-btn")

	app.Press("id:welcome-start-btn")
	app.Find("id:welcome-connect-screen")
	app.Find("id:welcome-scan-btn")
	app.Find("id:welcome-discover-btn")
	app.Find("id:welcome-manual-btn")
	app.Find("id:welcome-source-btn")
}

func TestWelcomeViewNilCapabilitiesDegrade(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	host.peerEnv = connect.Env{HasHost: true}
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(390, 844))
	app.Press("id:welcome-start-btn")

	app.Press("id:welcome-scan-btn")
	app.Find("id:welcome-status-banner")

	app.Press("id:welcome-discover-btn")
	app.Find("id:welcome-status-banner")
}

func TestWelcomeSourceChooserAndDetailFlow(t *testing.T) {
	mgr, svc, dataDir := setupIsolatedService(t)
	if _, err := mgr.CreateLibrary(dataDir, "LocalLib"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	host.peerEnv = connect.Env{
		HasHost: true,
		Discovery: &mockDiscovery{
			services: []connect.Service{
				{Name: "MacBook Pro", Hosts: []string{"192.168.1.8"}, Port: 17878, Platform: "macOS", PairingRequired: true},
				{Name: "Studio Mac", Hosts: []string{"192.168.1.14"}, Port: 17878, Platform: "macOS", PairingRequired: true},
			},
		},
		Device: connect.Device{Name: "TestPhone"},
	}
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(390, 844))
	app.Press("id:welcome-start-btn")
	app.Find("id:welcome-service-0")
	app.Find("id:welcome-service-1")

	app.Press("id:welcome-source-btn")
	app.Find("id:welcome-source-screen")
	app.Find("id:welcome-source-active-card")
	app.Find("text:MacBook Pro")

	app.Press("id:welcome-source-dot-1")
	app.Find("text:Studio Mac")

	app.Press("id:welcome-source-local-btn")
	app.Find("id:welcome-source-cta-btn")

	app.Press("id:welcome-source-dot-0")
	app.Press("id:welcome-source-cta-btn")
	app.Find("id:welcome-detail-screen")
	app.Find("text:MacBook Pro")
	app.Find("id:welcome-detail-connect-btn")

	app.Press("id:welcome-detail-connect-btn")
	app.Find("id:welcome-manual-panel")
	app.Find("id:welcome-ip-card")
	app.Find("id:welcome-code-card")
	app.Find("id:welcome-ip-valid-pill")
}

func TestWelcomeSourceLocalDismissLeavesToWorkspace(t *testing.T) {
	mgr, svc, dataDir := setupIsolatedService(t)
	if _, err := mgr.CreateLibrary(dataDir, "LocalLib"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	host.peerEnv = connect.Env{HasHost: true}
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(390, 844))
	app.Press("id:welcome-start-btn")
	app.Press("id:welcome-source-btn")
	app.Find("id:welcome-source-screen")

	app.Press("id:welcome-source-cta-btn")
	app.WaitForGone("id:welcome-view", 2*time.Second)
	app.Find("id:workspace-shell")
}

func TestWelcomeManualPairingConnects(t *testing.T) {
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
	if _, err := remoteMgr.CreateLibrary(remoteDir, "RemoteManualLib"); err != nil {
		t.Fatalf("CreateLibrary remote: %v", err)
	}
	if err := remoteSvc.SetMobileServerEnabled(true); err != nil {
		t.Fatalf("SetMobileServerEnabled remote: %v", err)
	}
	remoteSrv := remoteMgr.GetMobileServer()
	portStr := strconv.Itoa(remoteSrv.GetPort())
	code := remoteSrv.GetPairingCode()

	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	host.peerEnv = connect.Env{HasHost: true, Device: connect.Device{Name: "TestPhone"}}
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(390, 844))
	app.Press("id:welcome-start-btn")
	app.Press("id:welcome-manual-btn")
	app.Find("id:welcome-manual-panel")

	app.Type("id:welcome-ip-octet-0", "127")
	app.Type("id:welcome-ip-octet-1", "0")
	app.Type("id:welcome-ip-octet-2", "0")
	app.Type("id:welcome-ip-octet-3", "1")
	app.Clear("id:welcome-port-input")
	app.Type("id:welcome-port-input", portStr)
	app.Type("id:welcome-code-input", code)

	app.Press("id:welcome-connect-btn")
	app.WaitUntil(5*time.Second, func() bool { return len(host.PeerStore().List()) > 0 })
	app.WaitForGone("id:welcome-view", 5*time.Second)
	app.Find("id:workspace-shell")
	if !ws.IsRemote() {
		t.Fatal("expected workspace to be in remote peer mode after manual pairing")
	}
}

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
	app.Press("id:welcome-start-btn")

	app.Press("id:welcome-skip-btn")
	app.WaitForGone("id:welcome-view", 2*time.Second)
	app.Find("id:workspace-shell")
}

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
	app.Press("id:welcome-start-btn")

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

func TestWelcomeDarkThemePalette(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	host.peerEnv = connect.Env{HasHost: true}
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		cx.SetAppearance(nsgocore.AppearanceDark)
		return MainView(host, ws)(cx)
	}, nsgotest.Size(390, 844))

	app.Find("id:welcome-launch-screen")
	app.Press("id:welcome-start-btn")
	app.Find("id:welcome-connect-screen")
}

func TestWelcomeConnectRemotePeerAsyncNeverShowsSetup(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	host.peerEnv = connect.Env{HasHost: true, Device: connect.Device{Name: "TestPhone"}}
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)
	ws.syncLoad = false

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(390, 844))
	app.Find("id:welcome-view")

	ws.postMain(func() {
		ws.ConnectRemotePeer(connect.PeerRecord{
			ID:          "peer-unreachable",
			BaseURL:     "http://127.0.0.1:1",
			Token:       "tok",
			Name:        "MacBook Pro",
			LibraryName: "Design Library",
		})
	})

	app.WaitForGone("id:welcome-view", 2*time.Second)
	if app.Exists("id:setup-view") {
		t.Fatal("expected remote connect not to fall through to setup-view")
	}
	app.Find("id:workspace-shell")
	if ws.library.Get() == nil || ws.library.Get().Name != "Design Library" {
		t.Fatalf("expected placeholder remote library info, got %+v", ws.library.Get())
	}
}

func TestWelcomeRestoreActivePeerAsyncSkipsSetup(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	host.peerEnv = connect.Env{HasHost: true, Device: connect.Device{Name: "TestPhone"}}
	core.AttachHost(svc, host)
	if err := host.PeerStore().Upsert(connect.PeerRecord{
		ID:          "peer-saved",
		BaseURL:     "http://127.0.0.1:1",
		Token:       "tok",
		Name:        "Studio Mac",
		LibraryName: "Studio Library",
	}); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	if err := host.PeerStore().SetActive("peer-saved"); err != nil {
		t.Fatalf("SetActive: %v", err)
	}
	ws := NewWorkspace(host, svc)
	ws.syncLoad = false

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(390, 844))
	if app.Exists("id:welcome-view") {
		t.Fatal("expected welcome-view to be skipped with active peer")
	}
	if app.Exists("id:setup-view") {
		t.Fatal("expected setup-view to be skipped when restoring active remote peer")
	}
	app.Find("id:workspace-shell")
	if ws.library.Get() == nil || ws.library.Get().Name != "Studio Library" {
		t.Fatalf("expected restored placeholder remote library info, got %+v", ws.library.Get())
	}
}
