package nsapp

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"bowerbird/core"
	"bowerbird/internal/plugin"
	"bowerbird/pkg/preview"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

func enableLocalTestPlugins(t *testing.T, host *Host, dirs ...string) {
	t.Helper()
	if host == nil || host.pluginHost == nil {
		return
	}
	root := filepath.Join("..", "..", "plugins")
	if len(dirs) == 0 {
		host.pluginHost.SetLocalDirs(root)
		host.SyncPlugins()
		return
	}
	stage := t.TempDir()
	for _, name := range dirs {
		src := absPath(t, filepath.Join(root, name))
		dst := filepath.Join(stage, name)
		if err := os.CopyFS(dst, os.DirFS(src)); err != nil {
			t.Fatalf("copy plugin %s: %v", name, err)
		}
	}
	host.pluginHost.SetLocalDirs(stage)
	host.SyncPlugins()
}

func absPath(t *testing.T, p string) string {
	t.Helper()
	out, err := filepath.Abs(p)
	if err != nil {
		t.Fatalf("abs %s: %v", p, err)
	}
	return out
}

func TestMicrokernel_AllCapabilitiesArePluginDrivenAndUninstallable(t *testing.T) {
	if len(plugin.OfficialManifests()) != 0 {
		t.Fatalf("expected zero hardcoded built-in manifests, got %d", len(plugin.OfficialManifests()))
	}

	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "MicrokernelLib"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	tmpDir := t.TempDir()
	pngPath := writeTestPNG(t, tmpDir, "sample.png", 64, 64, color.RGBA{R: 120, G: 180, B: 240, A: 255})
	mdPath := filepath.Join(tmpDir, "notes.md")
	_ = os.WriteFile(mdPath, []byte("# Microkernel\nAll features are plugins."), 0o644)

	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	formats := []core.Item{
		{ID: "i1", Name: "sample.png", Extension: "png", MimeType: "image/png", FilePath: pngPath},
		{ID: "i2", Name: "clip.mp4", Extension: "mp4", MimeType: "video/mp4", FilePath: filepath.Join(tmpDir, "clip.mp4")},
		{ID: "i3", Name: "track.mp3", Extension: "mp3", MimeType: "audio/mpeg", FilePath: filepath.Join(tmpDir, "track.mp3")},
		{ID: "i4", Name: "notes.md", Extension: "md", MimeType: "text/markdown", FilePath: mdPath},
		{ID: "i5", Name: "art.psd", Extension: "psd", MimeType: "image/vnd.adobe.photoshop", FilePath: filepath.Join(tmpDir, "art.psd")},
		{ID: "i6", Name: "mesh.glb", Extension: "glb", MimeType: "model/gltf-binary", FilePath: filepath.Join(tmpDir, "mesh.glb")},
		{ID: "i7", Name: "icon.svg", Extension: "svg", MimeType: "image/svg+xml", FilePath: filepath.Join(tmpDir, "icon.svg")},
		{ID: "i8", Name: "draw.hsj", Extension: "hsj", MimeType: "application/x-hsj", FilePath: filepath.Join(tmpDir, "draw.hsj")},
		{ID: "i9", Name: "paint.ipv", Extension: "ipv", MimeType: "application/x-ipv", FilePath: filepath.Join(tmpDir, "paint.ipv")},
		{ID: "i10", Name: "sketch.pntr", Extension: "pntr", MimeType: "application/x-pntr", FilePath: filepath.Join(tmpDir, "sketch.pntr")},
	}

	for _, it := range formats {
		built := buildPreviewItem(host, ws, nil, it, MediaKind(it))
		if built.Kind != preview.KindFallback {
			t.Fatalf("with zero plugins, %s expected KindFallback, got %q", it.Extension, built.Kind)
		}
	}
	if ws.AISearchAvailable() {
		t.Fatal("expected AISearchAvailable() == false with zero plugins")
	}

	enableLocalTestPlugins(t, host)

	allPlugins := host.pluginHost.Plugins()
	if len(allPlugins) < 12 {
		t.Fatalf("expected all bundled plugins loaded, got %d", len(allPlugins))
	}
	for _, pl := range allPlugins {
		if pl.Manifest.Builtin {
			t.Fatalf("plugin %s must not be marked builtin=true", pl.Manifest.ID)
		}
		if !host.pluginHost.CanUninstall(pl.Manifest.ID) {
			t.Fatalf("plugin %s must be uninstallable", pl.Manifest.ID)
		}
	}

	for _, it := range formats {
		built := buildPreviewItem(host, ws, nil, it, MediaKind(it))
		if built.Kind != preview.KindCustom {
			t.Fatalf("with plugins enabled, %s expected KindCustom, got %q", it.Extension, built.Kind)
		}
	}
	if !ws.AISearchAvailable() {
		t.Fatal("expected AISearchAvailable() == true with search provider plugin enabled")
	}

	host.pluginHost.SetEnabled("official.image-preview", false)
	host.SyncPlugins()
	if got := buildPreviewItem(host, ws, nil, formats[0], "image").Kind; got != preview.KindFallback {
		t.Fatalf("disabling image-preview should revert PNG to KindFallback, got %q", got)
	}

	if err := host.pluginHost.Uninstall("official.ai-search"); err != nil {
		t.Fatalf("Uninstall(official.ai-search): %v", err)
	}
	host.SyncPlugins()
	if ws.AISearchAvailable() {
		t.Fatal("uninstalling ai-search must disable AISearchAvailable()")
	}
	if _, exists := host.pluginHost.Get("official.ai-search"); exists {
		t.Fatal("uninstalled plugin must not remain registered")
	}

	host.pluginHost.SetEnabled("official.image-preview", true)
	host.SyncPlugins()
	imported, err := svc.ImportFiles([]string{pngPath, mdPath})
	if err != nil || len(imported) != 2 {
		t.Fatalf("ImportFiles: len=%d err=%v", len(imported), err)
	}
	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1100, 760))
	ws.RefreshAll()
	app.Settle()

	var pngID, mdID string
	for _, it := range imported {
		if it.Extension == "png" {
			pngID = it.ID
		} else if it.Extension == "md" {
			mdID = it.ID
		}
	}
	ws.OpenPreview(pngID)
	app.WaitUntil(3*time.Second, func() bool {
		return app.Exists("id:preview-image")
	})
	ws.OpenPreview(mdID)
	app.WaitUntil(3*time.Second, func() bool {
		return app.Exists("id:preview-document")
	})
}
