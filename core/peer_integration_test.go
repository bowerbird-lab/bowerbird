package core

import (
	"context"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"bowerbird/pkg/connect"
)

func setupPeerNode(t *testing.T, libName string) (*LibraryManager, *Service, string) {
	t.Helper()
	root := t.TempDir()
	userDataDir := filepath.Join(root, "userdata")
	t.Setenv("BOWERBIRD_USER_DATA_DIR", userDataDir)

	mgr := NewLibraryManager()
	t.Cleanup(func() {
		if mgr.mobileServer != nil {
			_ = mgr.mobileServer.Stop()
		}
		_ = mgr.CloseLibrary()
	})
	svc := NewService(mgr)
	AttachManager(svc, mgr)

	if _, err := mgr.CreateLibrary(root, libName); err != nil {
		t.Fatalf("CreateLibrary(%s): %v", libName, err)
	}
	if err := svc.SetMobileServerEnabled(true); err != nil {
		t.Fatalf("SetMobileServerEnabled(%s): %v", libName, err)
	}
	srv := mgr.GetMobileServer()
	if srv == nil || !srv.IsRunning() {
		t.Fatalf("peer server for %s failed to start", libName)
	}
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", srv.GetPort())
	return mgr, svc, baseURL
}

func TestMultiClientPeerIntegration(t *testing.T) {
	mgrA, svcA, urlA := setupPeerNode(t, "DesktopLib")
	mgrB, svcB, urlB := setupPeerNode(t, "MobileLib")

	qrURL, err := svcA.GetMobilePairingURL()
	if err != nil {
		t.Fatalf("GetMobilePairingURL: %v", err)
	}
	parsed, err := connect.ParsePairingPayload(qrURL)
	if err != nil {
		t.Fatalf("ParsePairingPayload(%q): %v", qrURL, err)
	}
	if parsed.Code == "" || parsed.Port == 0 {
		t.Fatalf("unexpected pairing payload: %+v", parsed)
	}
	if _, err := connect.ProbePairingCandidates(context.Background(), connect.New(connect.Config{}), []string{"http://127.0.0.1:1", urlA}); err != nil {
		t.Fatalf("ProbePairingCandidates: %v", err)
	}

	pairClient := func(name, devID, plat string) *connect.Client {
		c := connect.New(connect.Config{
			BaseURL:    urlA,
			DeviceID:   devID,
			DeviceName: name,
			Platform:   plat,
		})
		pr, err := c.Pair(context.Background(), parsed.Code)
		if err != nil {
			t.Fatalf("Pair(%s): %v", name, err)
		}
		c.SetSession(urlA, pr.Token)
		return c
	}

	var (
		clientB, clientC, clientD *connect.Client
		wg                        sync.WaitGroup
	)
	wg.Add(3)
	go func() { defer wg.Done(); clientB = pairClient("Phone-B", "dev-b", "android") }()
	go func() { defer wg.Done(); clientC = pairClient("Tablet-C", "dev-c", "ios") }()
	go func() { defer wg.Done(); clientD = pairClient("Laptop-D", "dev-d", "windows") }()
	wg.Wait()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	wsB, err := clientB.DialWS(ctx)
	if err != nil {
		t.Fatalf("DialWS B: %v", err)
	}
	defer wsB.Close()
	wsC, err := clientC.DialWS(ctx)
	if err != nil {
		t.Fatalf("DialWS C: %v", err)
	}
	defer wsC.Close()
	wsD, err := clientD.DialWS(ctx)
	if err != nil {
		t.Fatalf("DialWS D: %v", err)
	}
	defer wsD.Close()

	deadline := time.Now().Add(2 * time.Second)
	var devices []MobileDeviceInfo
	var connectedCount int
	for {
		devices, err = svcA.ListMobileDevices()
		if err != nil {
			t.Fatalf("ListMobileDevices: %v", err)
		}
		if len(devices) != 3 {
			t.Fatalf("expected 3 paired devices, got %d", len(devices))
		}
		connectedCount = 0
		for _, d := range devices {
			if d.Connected {
				connectedCount++
			}
		}
		if connectedCount == 3 || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if connectedCount != 3 {
		t.Fatalf("expected 3 connected devices, got %d", connectedCount)
	}

	pngBytes, _ := hex.DecodeString("89504e470d0a1a0a0000000d49484452000000010000000108060000001f15c4890000000d49444154789c6360606060000000050001a7e48b520000000049454e44ae426082")
	tmpImg := filepath.Join(t.TempDir(), "sync_test.png")
	if err := os.WriteFile(tmpImg, pngBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := mgrA.ImportFiles([]string{tmpImg}); err != nil {
		t.Fatalf("ImportFiles on A: %v", err)
	}

	for name, ws := range map[string]*connect.WSConn{"B": wsB, "C": wsC, "D": wsD} {
		ev, err := ws.Read(ctx)
		if err != nil {
			t.Fatalf("ws %s read: %v", name, err)
		}
		if connect.EventName(ev) != connect.EventItemsUpdated {
			t.Fatalf("ws %s expected %s, got %s", name, connect.EventItemsUpdated, connect.EventName(ev))
		}
	}

	page, err := clientB.List(ctx, connect.QuerySpec{}, connect.SortDesc, 0, 20)
	if err != nil || page.Total != 1 {
		t.Fatalf("clientB.List = %+v, %v", page, err)
	}
	dest := filepath.Join(t.TempDir(), "downloaded.png")
	if n, err := clientB.Download(ctx, page.Items[0].ID, dest, nil); err != nil || n == 0 {
		t.Fatalf("clientB.Download = %d, %v", n, err)
	}

	upRes, err := clientB.Upload(ctx, "from_mobile.txt", strings.NewReader("hello from B"), 12)
	if err != nil || upRes.Count != 1 {
		t.Fatalf("clientB.Upload = %+v, %v", upRes, err)
	}

	codeB, err := svcB.GetMobilePairingCode()
	if err != nil {
		t.Fatalf("GetMobilePairingCode B: %v", err)
	}
	clientAtoB := connect.New(connect.Config{BaseURL: urlB, DeviceName: "Desktop-A", Platform: "darwin"})
	prB, err := clientAtoB.Pair(ctx, codeB)
	if err != nil {
		t.Fatalf("clientAtoB.Pair: %v", err)
	}
	clientAtoB.SetSession(urlB, prB.Token)
	if _, err := mgrB.ImportFiles([]string{tmpImg}); err != nil {
		t.Fatalf("ImportFiles on B: %v", err)
	}
	pageB, err := clientAtoB.List(ctx, connect.QuerySpec{}, connect.SortDesc, 0, 20)
	if err != nil || pageB.Total != 1 {
		t.Fatalf("clientAtoB.List = %+v, %v", pageB, err)
	}

	var cID string
	for _, d := range devices {
		if d.Name == "Tablet-C" {
			cID = d.ID
			break
		}
	}
	if err := svcA.RevokeMobileDevice(cID); err != nil {
		t.Fatalf("RevokeMobileDevice: %v", err)
	}
	revoked := false
	for range 3 {
		ev, rErr := wsC.Read(ctx)
		if rErr != nil {
			break
		}
		if connect.Revoked(ev) {
			revoked = true
			break
		}
	}
	if !revoked {
		t.Fatal("expected Tablet-C to receive pairing_revoked event")
	}
	if _, err := clientC.Stats(ctx); !connect.IsUnauthorized(err) {
		t.Fatalf("expected unauthorized after revocation, got %v", err)
	}
	if _, err := clientB.Stats(ctx); err != nil {
		t.Fatalf("expected clientB to remain authorized, got %v", err)
	}
	if _, err := clientD.Stats(ctx); err != nil {
		t.Fatalf("expected clientD to remain authorized, got %v", err)
	}
}

func TestPeerBackendListsAllLibrariesAndSwitches(t *testing.T) {
	root := t.TempDir()
	userDataDir := filepath.Join(root, "userdata")
	t.Setenv("BOWERBIRD_USER_DATA_DIR", userDataDir)

	mgr := NewLibraryManager()
	t.Cleanup(func() {
		if mgr.mobileServer != nil {
			_ = mgr.mobileServer.Stop()
		}
		_ = mgr.CloseLibrary()
	})
	svc := NewService(mgr)
	AttachManager(svc, mgr)

	libAlpha, err := mgr.CreateLibrary(root, "LibAlpha")
	if err != nil {
		t.Fatalf("CreateLibrary Alpha: %v", err)
	}
	pngBytes, _ := hex.DecodeString("89504e470d0a1a0a0000000d49484452000000010000000108060000001f15c4890000000d49444154789c6360606060000000050001a7e48b520000000049454e44ae426082")
	imgA := filepath.Join(t.TempDir(), "alpha_only.png")
	if err := os.WriteFile(imgA, pngBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.ImportFiles([]string{imgA}); err != nil {
		t.Fatalf("ImportFiles Alpha: %v", err)
	}

	libBeta, err := mgr.CreateLibrary(root, "LibBeta")
	if err != nil {
		t.Fatalf("CreateLibrary Beta: %v", err)
	}
	imgB := filepath.Join(t.TempDir(), "beta_only.png")
	if err := os.WriteFile(imgB, pngBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.ImportFiles([]string{imgB}); err != nil {
		t.Fatalf("ImportFiles Beta: %v", err)
	}

	if err := svc.SetMobileServerEnabled(true); err != nil {
		t.Fatalf("SetMobileServerEnabled: %v", err)
	}
	srv := mgr.GetMobileServer()
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", srv.GetPort())
	ctx := context.Background()
	client := connect.New(connect.Config{BaseURL: baseURL, DeviceID: "phone-1", DeviceName: "Phone", Platform: "ios"})
	pr, err := client.Pair(ctx, srv.GetPairingCode())
	if err != nil {
		t.Fatalf("Pair: %v", err)
	}
	client.SetSession(baseURL, pr.Token)

	st, err := client.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.HostName == "" {
		t.Fatalf("expected Status.HostName to be populated, got %+v", st)
	}
	if st.LibraryPath == "" || st.Name != "LibBeta" {
		t.Fatalf("expected active library LibBeta in Status, got %+v", st)
	}

	libs, err := client.Libraries(ctx)
	if err != nil {
		t.Fatalf("Libraries: %v", err)
	}
	if len(libs) != 2 {
		t.Fatalf("expected 2 libraries from peer backend, got %+v", libs)
	}
	foundAlpha, foundBeta := false, false
	for _, l := range libs {
		if l.Name == "LibAlpha" && filepath.Clean(l.Path) == filepath.Clean(libAlpha.Path) && !l.IsActive {
			foundAlpha = true
		}
		if l.Name == "LibBeta" && filepath.Clean(l.Path) == filepath.Clean(libBeta.Path) && l.IsActive {
			foundBeta = true
		}
	}
	if !foundAlpha || !foundBeta {
		t.Fatalf("unexpected Libraries response: %+v", libs)
	}

	if err := client.SwitchLibrary(ctx, connect.SwitchLibraryRequest{ID: libAlpha.ID}); err != nil {
		t.Fatalf("SwitchLibrary by ID: %v", err)
	}
	page, err := client.List(ctx, connect.QuerySpec{}, connect.SortDesc, 0, 10)
	if err != nil {
		t.Fatalf("List after switch: %v", err)
	}
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].Filename != "alpha_only.png" {
		t.Fatalf("expected alpha_only.png after switching to LibAlpha, got %+v", page)
	}
}
