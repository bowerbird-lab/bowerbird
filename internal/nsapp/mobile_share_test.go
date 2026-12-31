package nsapp

import (
	"bytes"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bowerbird/core"
	"bowerbird/pkg/connect"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMobileShareLocalLibraryPreviewInspectorAndBatch(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "LocalShareLib"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	srcDir := t.TempDir()
	png1 := writeTestPNG(t, srcDir, "poster.png", 48, 48, color.RGBA{R: 210, G: 70, B: 60, A: 255})
	png2 := writeTestPNG(t, srcDir, "sketch.png", 64, 48, color.RGBA{R: 50, G: 160, B: 230, A: 255})
	if _, err := svc.ImportFiles([]string{png1, png2}); err != nil {
		t.Fatalf("ImportFiles: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	host.peerEnv = connect.Env{HasHost: true}
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)
	ws.DismissWelcome()
	host.mainWS = ws

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(390, 844))
	app.Settle()

	items := ws.ItemsSnapshot()
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}

	ws.SetMobileSelectMode(true)
	app.Settle()
	app.Press("id:mobile-select-all")
	app.Settle()
	app.Press("id:mobile-batch-share")
	app.Settle()

	if len(app.Shares) != 1 {
		t.Fatalf("expected 1 batch share call, got %d", len(app.Shares))
	}
	batchShare := app.Shares[0]
	if len(batchShare.Files) != 2 {
		t.Fatalf("expected 2 files in batch share, got %+v", batchShare.Files)
	}
	gotNames := map[string]bool{}
	for _, f := range batchShare.Files {
		if f.Path == "" {
			t.Fatalf("shared local file has empty path: %+v", f)
		}
		if _, err := os.Stat(f.Path); err != nil {
			t.Fatalf("shared local file missing on disk (%s): %v", f.Path, err)
		}
		if f.MIME != "image/png" {
			t.Fatalf("shared local file MIME = %q, want image/png", f.MIME)
		}
		gotNames[f.Name] = true
	}
	if !gotNames["poster.png"] || !gotNames["sketch.png"] {
		t.Fatalf("unexpected shared file names: %+v", gotNames)
	}

	ws.ExitMobileSelectMode()
	ws.OpenPreview(items[0].ID)
	app.Settle()

	app.Press("id:mobile-preview-share")
	app.Settle()
	if len(app.Shares) != 2 {
		t.Fatalf("expected 2 share calls after preview share, got %d", len(app.Shares))
	}
	prevShare := app.Shares[1]
	if len(prevShare.Files) != 1 || prevShare.Files[0].Name != items[0].Filename {
		t.Fatalf("unexpected preview share payload: %+v (want %q)", prevShare.Files, items[0].Filename)
	}

	app.Press("id:inspector-toggle")
	app.Settle()
	app.Press("id:inspector-share")
	app.Settle()
	if len(app.Shares) != 3 {
		t.Fatalf("expected 3 share calls after inspector share, got %d", len(app.Shares))
	}
	inspShare := app.Shares[2]
	if len(inspShare.Files) != 1 || inspShare.Files[0].Name != items[0].Filename {
		t.Fatalf("unexpected inspector share payload: %+v (want %q)", inspShare.Files, items[0].Filename)
	}
}

func TestMobileShareConnectedRemoteLibraryFiles(t *testing.T) {
	srcDir := t.TempDir()
	pngPath := writeTestPNG(t, srcDir, "remote_hero.png", 60, 40, color.RGBA{R: 30, G: 190, B: 120, A: 255})
	svgPath := filepath.Join(srcDir, "remote_icon.svg")
	svgBytes := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32"><circle cx="16" cy="16" r="12" fill="#22aa66"/></svg>`)
	if err := os.WriteFile(svgPath, svgBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	pngBytes, err := os.ReadFile(pngPath)
	if err != nil {
		t.Fatal(err)
	}

	remote := startTestRemotePeerServer(t, []struct {
		name  string
		files []string
	}{{name: "RemoteShareLib", files: []string{pngPath, svgPath}}})

	_, svc, dataDir := setupIsolatedService(t)
	cacheDir := t.TempDir()
	host := NewTestHost(svc, dataDir)
	host.peerEnv = connect.Env{HasHost: true, DataDir: dataDir, CacheDir: cacheDir}
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)
	ws.DismissWelcome()
	host.mainWS = ws

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(390, 844))
	ws.ConnectRemotePeer(connect.PeerRecord{
		ID:          "peer-share",
		Name:        "DesktopMac",
		LibraryName: "RemoteShareLib",
		BaseURL:     remote.baseURL,
		Token:       remote.token,
	})
	app.WaitUntil(3*time.Second, func() bool {
		return ws.IsRemote() && len(ws.ItemsSnapshot()) == 2
	})

	var pngItem core.Item
	for _, it := range ws.ItemsSnapshot() {
		if strings.EqualFold(it.Extension, "png") {
			pngItem = it
			break
		}
	}
	if pngItem.ID == "" {
		t.Fatalf("expected PNG item in remote library, got %+v", ws.ItemsSnapshot())
	}

	ws.OpenPreview(pngItem.ID)
	app.Settle()
	app.Press("id:mobile-preview-share")
	app.Settle()

	if len(app.Shares) != 1 {
		t.Fatalf("expected 1 remote preview share call, got %d", len(app.Shares))
	}
	single := app.Shares[0]
	if len(single.Files) != 1 {
		t.Fatalf("expected 1 file in remote preview share, got %+v", single.Files)
	}
	if single.Files[0].Name != "remote_hero.png" {
		t.Fatalf("remote shared file name = %q, want remote_hero.png", single.Files[0].Name)
	}
	if single.Files[0].MIME != "image/png" {
		t.Fatalf("remote shared file MIME = %q, want image/png", single.Files[0].MIME)
	}
	downloadedPNG, err := os.ReadFile(single.Files[0].Path)
	if err != nil {
		t.Fatalf("read downloaded remote file %s: %v", single.Files[0].Path, err)
	}
	if !bytes.Equal(downloadedPNG, pngBytes) {
		t.Fatalf("downloaded PNG bytes mismatch: got %d bytes, want %d bytes", len(downloadedPNG), len(pngBytes))
	}

	app.Press("id:inspector-toggle")
	app.Settle()
	app.Press("id:inspector-share")
	app.Settle()
	if len(app.Shares) != 2 || len(app.Shares[1].Files) != 1 {
		t.Fatalf("expected inspector share for remote item, got %+v", app.Shares)
	}

	app.Press("id:mobile-inspector-close")
	ws.ClosePreview()
	app.Settle()

	ws.SetMobileSelectMode(true)
	app.Settle()
	app.Press("id:mobile-select-all")
	app.Settle()
	app.Press("id:mobile-batch-share")
	app.Settle()

	if len(app.Shares) != 3 {
		t.Fatalf("expected 3 share calls after remote batch share, got %d", len(app.Shares))
	}
	batch := app.Shares[2]
	if len(batch.Files) != 2 {
		t.Fatalf("expected 2 files in remote batch share, got %+v", batch.Files)
	}
	byName := map[string][]byte{}
	for _, f := range batch.Files {
		raw, rerr := os.ReadFile(f.Path)
		if rerr != nil {
			t.Fatalf("read batch shared file %s: %v", f.Path, rerr)
		}
		byName[f.Name] = raw
	}
	if !bytes.Equal(byName["remote_hero.png"], pngBytes) {
		t.Fatalf("batch PNG bytes mismatch")
	}
	if !bytes.Equal(byName["remote_icon.svg"], svgBytes) {
		t.Fatalf("batch SVG bytes mismatch")
	}
}

func TestPrepareLocalShareFilesAndroidSandboxAndDedupe(t *testing.T) {
	sandboxRoot := t.TempDir()
	dataDir := filepath.Join(sandboxRoot, "files")
	cacheDir := filepath.Join(sandboxRoot, "cache")
	stageRoot := filepath.Join(cacheDir, shareExportDirName)
	externalDir := t.TempDir()

	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		t.Fatal(err)
	}

	insidePath := filepath.Join(dataDir, "photo.png")
	outsidePath := filepath.Join(externalDir, "photo.png")
	if err := os.WriteFile(insidePath, []byte("inside-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outsidePath, []byte("outside-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}

	staleDir := filepath.Join(stageRoot, "share-stale")
	if err := os.MkdirAll(staleDir, 0o700); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-2 * shareStageTTL)
	_ = os.Chtimes(staleDir, oldTime, oldTime)

	known := map[string]core.Item{
		"in": {
			ID:        "in",
			Name:      "photo",
			Filename:  "photo.png",
			Extension: "png",
			FilePath:  insidePath,
		},
		"out": {
			ID:        "out",
			Name:      "photo",
			Filename:  "photo.png",
			Extension: "png",
			FilePath:  outsidePath,
		},
	}

	files, err := prepareLocalShareFiles(nil, []string{"in", "out"}, known, dataDir, cacheDir, stageRoot, true)
	if err != nil {
		t.Fatalf("prepareLocalShareFiles: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("expected 2 shared files, got %d", len(files))
	}

	if files[0].Path != insidePath || files[0].Name != "photo.png" {
		t.Fatalf("expected inside file zero-copy, got %+v", files[0])
	}
	if files[1].Path == outsidePath {
		t.Fatalf("expected outside file to be staged into cache dir, got original path %s", files[1].Path)
	}
	if !isPathWithinAppStorage(files[1].Path, dataDir, cacheDir) {
		t.Fatalf("expected staged file %s to be within app storage", files[1].Path)
	}
	if files[1].Name != "photo (2).png" {
		t.Fatalf("expected duplicate filename disambiguation, got %q", files[1].Name)
	}
	stagedBytes, err := os.ReadFile(files[1].Path)
	if err != nil || string(stagedBytes) != "outside-bytes" {
		t.Fatalf("staged file contents = %q, err=%v", string(stagedBytes), err)
	}
	if _, err := os.Stat(staleDir); !os.IsNotExist(err) {
		t.Fatalf("expected stale share export directory to be pruned")
	}
}

func TestMobileShareRemoteErrorResetsInFlight(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	host.peerEnv = connect.Env{HasHost: true, DataDir: dataDir, CacheDir: t.TempDir()}
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)
	ws.DismissWelcome()
	host.mainWS = ws

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(390, 844))
	ws.activateRemotePeer(connect.PeerRecord{
		ID:      "peer-dead",
		Name:    "OfflinePC",
		BaseURL: "http://127.0.0.1:1",
		Token:   "bad",
	})
	ws.setItemsResult([]core.Item{{
		ID:        "missing-1",
		Name:      "ghost.png",
		Filename:  "ghost.png",
		Extension: "png",
	}}, 1, 0)
	app.Settle()

	ws.ShareItems([]string{"missing-1"}, host.Translator(), nil)
	app.Settle()

	if len(app.Shares) != 0 {
		t.Fatalf("expected no share sheet on download failure, got %+v", app.Shares)
	}
	ws.shareMu.Lock()
	inFlight := ws.shareInFlight
	ws.shareMu.Unlock()
	if inFlight {
		t.Fatal("expected shareInFlight to reset after error")
	}
}
