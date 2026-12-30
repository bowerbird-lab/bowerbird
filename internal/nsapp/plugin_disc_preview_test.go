package nsapp

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"bowerbird/core"
	"bowerbird/internal/plugin"
	"bowerbird/pkg/preview"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func makeDiscTestArtwork(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		ny := float64(y) / float64(max(h-1, 1))
		for x := 0; x < w; x++ {
			nx := float64(x) / float64(max(w-1, 1))
			dx := nx - 0.5
			dy := ny - 0.5
			dist := math.Hypot(dx, dy)
			ang := math.Atan2(dy, dx)

			r := 25.0 + 215.0*math.Pow(1.0-ny, 1.2) + 45.0*math.Sin(ang*3.0+dist*10.0)
			g := 55.0 + 170.0*nx + 55.0*math.Cos(dist*14.0-nx*4.0)
			b := 95.0 + 150.0*ny + 50.0*math.Sin(nx*8.0+ny*6.0)

			if math.Abs(dist-0.31) < 0.018 {
				r, g, b = 250, 232, 165
			}
			if math.Hypot(nx-0.34, ny-0.34) < 0.11 {
				r, g, b = 248, 92, 62
			}
			if math.Hypot(nx-0.67, ny-0.60) < 0.13 {
				r, g, b = 46, 212, 224
			}
			clampU8 := func(v float64) uint8 {
				if v < 0 {
					return 0
				}
				if v > 255 {
					return 255
				}
				return uint8(v)
			}
			img.SetRGBA(x, y, color.RGBA{
				R: clampU8(r),
				G: clampU8(g),
				B: clampU8(b),
				A: 255,
			})
		}
	}
	return img
}

func savePNGIfRequested(t *testing.T, img *image.RGBA, name string) {
	t.Helper()
	dumpDir := os.Getenv("DISC_PREVIEW_DUMP_DIR")
	if dumpDir == "" || img == nil {
		return
	}
	if err := os.MkdirAll(dumpDir, 0o755); err != nil {
		t.Fatalf("MkdirAll dumpDir: %v", err)
	}
	outPath := filepath.Join(dumpDir, name)
	f, err := os.Create(outPath)
	if err != nil {
		t.Fatalf("create %s: %v", outPath, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode %s: %v", outPath, err)
	}
}

func meanAbsPixelDiff(a, b *image.RGBA) float64 {
	if a == nil || b == nil || a.Bounds() != b.Bounds() {
		return 0
	}
	n := len(a.Pix)
	if n == 0 {
		return 0
	}
	var sum float64
	for i := 0; i < n; i += 4 {
		dr := math.Abs(float64(a.Pix[i]) - float64(b.Pix[i]))
		dg := math.Abs(float64(a.Pix[i+1]) - float64(b.Pix[i+1]))
		db := math.Abs(float64(a.Pix[i+2]) - float64(b.Pix[i+2]))
		sum += (dr + dg + db) / 3.0
	}
	return sum / float64(n/4)
}

func TestInspectorMoreMenuPreviewOverrideFlow(t *testing.T) {
	pluginDir := filepath.Join("..", "..", "plugins", "disc-preview")
	if _, err := os.Stat(filepath.Join(pluginDir, "plugin.wasm")); err != nil {
		t.Skipf("disc-preview plugin.wasm not built: %v", err)
	}

	mgr, svc, dataDir := setupIsolatedService(t)
	if _, err := mgr.CreateLibrary(filepath.Join(dataDir, "lib"), "DiscTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	artPath := filepath.Join(dataDir, "sample-art.png")
	f, err := os.Create(artPath)
	if err != nil {
		t.Fatalf("create art: %v", err)
	}
	if err := png.Encode(f, makeDiscTestArtwork(512, 512)); err != nil {
		_ = f.Close()
		t.Fatalf("encode art: %v", err)
	}
	_ = f.Close()

	imported, err := svc.ImportFiles([]string{artPath})
	if err != nil || len(imported) != 1 {
		t.Fatalf("ImportFiles: %v len=%d", err, len(imported))
	}
	item := imported[0]

	stubDir := filepath.Join(dataDir, "stub-plugins")
	stubPluginDir := filepath.Join(stubDir, "more-preview-stub")
	if err := os.MkdirAll(stubPluginDir, 0o755); err != nil {
		t.Fatalf("MkdirAll stubPluginDir: %v", err)
	}
	stubManifest := `{
		"id": "test.more-preview-stub",
		"name": "Stub More Preview",
		"version": "1.0.0",
		"kind": "action",
		"extensions": ["png"],
		"preview": {"mode": "native", "nativeEntry": "native.js"},
		"ui": {
			"inspector": [
				{
					"id": "stub-mode",
					"type": "preview",
					"placement": "more",
					"title": "Stub More Preview",
					"extensions": ["png"]
				}
			]
		}
	}`
	if err := os.WriteFile(filepath.Join(stubPluginDir, "plugin.json"), []byte(stubManifest), 0o644); err != nil {
		t.Fatalf("write stub manifest: %v", err)
	}
	stubJS := `export function mount(ctx) { ctx.setStatus("stub-ready"); return { onUnmount() {} }; }`
	if err := os.WriteFile(filepath.Join(stubPluginDir, "native.js"), []byte(stubJS), 0o644); err != nil {
		t.Fatalf("write stub native.js: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	mgr.SetHost(host)
	host.pluginHost.SetLocalDirs(filepath.Join("..", "..", "plugins"), stubDir)
	host.pluginHost.SetEnabled("official.disc-preview", true)
	host.pluginHost.SetEnabled("test.more-preview-stub", true)
	host.BumpPluginVersion()

	if defNative := host.MatchPreviewNative(item); defNative != nil && (defNative.Manifest.ID == "official.disc-preview" || defNative.Manifest.ID == "test.more-preview-stub") {
		t.Fatalf("action+preview plugins should not hijack default preview, got %s", defNative.Manifest.ID)
	}

	actions := host.InspectorPluginActions(item)
	foundDiscMore := false
	foundStubMore := false
	for _, a := range actions {
		if a.PluginID == "official.disc-preview" && a.Type == "preview" && a.Placement == "more" {
			foundDiscMore = true
		}
		if a.PluginID == "test.more-preview-stub" && a.Type == "preview" && a.Placement == "more" {
			foundStubMore = true
		}
	}
	if !foundDiscMore || !foundStubMore {
		t.Fatalf("expected disc-preview and stub in inspector more actions, got %+v", actions)
	}

	ws := NewWorkspace(host, svc)
	ws.DismissWelcome()

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1280, 800))
	app.Settle()

	app.Post(func() {
		ws.SelectItem(item.ID, false)
	})
	app.Settle()

	app.Press("id:inspector-more-btn")
	app.Settle()
	app.Find("id:inspector-more-plugin-official.disc-preview-disc-mode")
	app.Find("id:inspector-more-plugin-test.more-preview-stub-stub-mode")

	app.Press("id:inspector-more-plugin-test.more-preview-stub-stub-mode")
	app.Settle()

	if !ws.IsPreviewOpen() {
		t.Fatal("expected preview to open after pressing inspector more preview action")
	}
	if got := ws.PreviewPluginOverride(); got != "test.more-preview-stub" {
		t.Fatalf("PreviewPluginOverride() = %q, want test.more-preview-stub", got)
	}
	app.Find("id:preview-override-exit")
	app.Find("id:preview-plugin-native")

	app.Press("id:preview-override-exit")
	app.Settle()
	if got := ws.PreviewPluginOverride(); got != "" {
		t.Fatalf("PreviewPluginOverride() after exit = %q, want empty", got)
	}
	if !ws.IsPreviewOpen() {
		t.Fatal("expected preview to stay open in standard mode after exiting override")
	}

	app.Post(func() {
		ws.TogglePreviewPlugin(item.ID, "test.more-preview-stub")
	})
	app.Settle()
	if got := ws.PreviewPluginOverride(); got != "test.more-preview-stub" {
		t.Fatalf("PreviewPluginOverride() after toggle on = %q, want test.more-preview-stub", got)
	}
	app.Post(func() {
		ws.ClosePreview()
	})
	app.Settle()
	if got := ws.PreviewPluginOverride(); got != "" {
		t.Fatalf("PreviewPluginOverride() after ClosePreview = %q, want empty", got)
	}
}

func TestDiscPreviewWasmCustomWGSLRender(t *testing.T) {
	pluginDir := filepath.Join("..", "..", "plugins", "disc-preview")
	if _, err := os.Stat(filepath.Join(pluginDir, "plugin.wasm")); err != nil {
		t.Skipf("disc-preview plugin.wasm not built: %v", err)
	}

	tmp := t.TempDir()
	artPath := filepath.Join(tmp, "artwork.png")
	f, err := os.Create(artPath)
	if err != nil {
		t.Fatalf("create artwork: %v", err)
	}
	if err := png.Encode(f, makeDiscTestArtwork(768, 768)); err != nil {
		_ = f.Close()
		t.Fatalf("encode artwork: %v", err)
	}
	_ = f.Close()

	ph := plugin.NewHost(tmp)
	ph.SetLocalDirs(filepath.Join("..", "..", "plugins"))
	pl, ok := ph.Get("official.disc-preview")
	if !ok {
		t.Fatal("official.disc-preview not found")
	}
	ph.SetEnabled("official.disc-preview", true)

	item := core.Item{
		ID:            "disc-item-1",
		Name:          "Neon Horizon",
		Filename:      "artwork.png",
		Extension:     "png",
		MimeType:      "image/png",
		Width:         768,
		Height:        768,
		FilePath:      artPath,
		DominantColor: "#FF4A1C",
	}

	cx := nsgocore.NewRoot(nsgocore.RootOptions{})
	defer cx.Dispose()

	renderW, renderH := 240, 160
	sampleCount := 1
	if os.Getenv("DISC_PREVIEW_DUMP_DIR") != "" {
		renderW, renderH = 960, 640
		sampleCount = 4
	}

	ctrl := preview.NewController(cx, preview.Options{})
	ctrl.SetStageSize(float64(renderW), float64(renderH))
	bridge := newPluginGPUBridge(cx, ctrl, func(fn func()) {
		if fn != nil {
			fn()
		}
	}, item)
	bridge.setLogicalSize(float64(renderW), float64(renderH))
	statusText := nsgocore.NewSignal(cx, "")

	sw := gpu.NewSoftwareRendererWithConfig(renderW, renderH, gpu.FormatRGBA8Unorm, gpu.FormatDepth24Plus, sampleCount)
	defer sw.Close()
	dev := sw.Device()
	bridge.OnReady(dev)
	bridge.OnResize(renderW, renderH)

	var lastErr error
	wsess, err := ph.StartWasmNativeSession(plugin.WasmNativeSessionOptions{
		Plugin: pl,
		Entry:  pl.Manifest.Preview.NativeEntry,
		Item:   item,
		OnGPUCreateBuffer: func(usage uint32, size uint64, data []byte) uint32 {
			return bridge.createBufferRaw(parseBufferUsageCode(usage), size, data)
		},
		OnGPUWriteBuffer: func(handle uint32, offset uint64, data []byte) error {
			bridge.writeBufferRaw(handle, offset, data)
			return nil
		},
		ExtraHostCall: makePreviewWasmHostCall(bridge, item, artPath, statusText, func() map[string]any {
			return map[string]any{"dark": true, "reducedMotion": false}
		}),
		OnError: func(e error) {
			lastErr = e
		},
	})
	if err != nil {
		t.Fatalf("StartWasmNativeSession: %v", err)
	}
	defer wsess.Close()
	bridge.setWasmSession(wsess)
	bridge.SetFrameCallback(func(dt float32, w, h uint32) {
		wsess.DispatchFrame(dt, w, h)
	})

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		bridge.mu.Lock()
		nCmds := len(bridge.commands)
		bridge.mu.Unlock()
		if nCmds > 0 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if lastErr != nil {
		t.Fatalf("wasm error during mount: %v", lastErr)
	}
	if !bridge.isCustomInteractive() {
		t.Fatal("expected disc-preview to enable custom interactive input")
	}

	renderSnap := func(steps int, dt float32) *image.RGBA {
		for i := 0; i < steps; i++ {
			wsess.DispatchFrame(dt, uint32(renderW), uint32(renderH))
			time.Sleep(10 * time.Millisecond)
		}
		frame := dev.BeginFrame(time.Now())
		bridge.OnFrame(frame)
		frame.Submit()
		dev.EndFrame(frame)
		sw.WaitIdle()
		if err := sw.LastError(); err != nil {
			t.Fatalf("software renderer error: %v", err)
		}
		src := sw.Image()
		cp := image.NewRGBA(src.Bounds())
		copy(cp.Pix, src.Pix)
		return cp
	}

	imgDefault := renderSnap(6, 0.033)
	savePNGIfRequested(t, imgDefault, "01_default_ridges.png")

	var nonDark int
	for i := 0; i < len(imgDefault.Pix); i += 4 {
		if imgDefault.Pix[i] > 28 || imgDefault.Pix[i+1] > 28 || imgDefault.Pix[i+2] > 28 {
			nonDark++
		}
	}
	minBright := renderW * renderH / 24
	if nonDark < minBright {
		t.Fatalf("expected rendered disc to fill substantial viewport pixels, got only %d bright pixels (min %d)", nonDark, minBright)
	}

	hx := float32(renderW) * 0.58
	hy := float32(renderH) * 0.45
	wsess.DispatchPointer(1, 3, 0, hx, hy, 0)
	imgHover := renderSnap(14, 0.033)
	savePNGIfRequested(t, imgHover, "02_hover_bulge.png")

	if diff := meanAbsPixelDiff(imgDefault, imgHover); diff < 0.8 {
		t.Fatalf("expected hover + animation frame diff > 0.8, got %.3f", diff)
	}

	wsess.DispatchPointer(0, 0, 0, hx, hy, 0)
	wsess.DispatchPointer(2, 0, 0, hx, hy, 0)
	imgRipple := renderSnap(8, 0.033)
	savePNGIfRequested(t, imgRipple, "03_click_ripple.png")

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "disc.surface", "value": "holographic"})
	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "disc.bulge", "value": "dramatic"})
	imgHolo := renderSnap(6, 0.033)
	savePNGIfRequested(t, imgHolo, "04_holographic_dramatic.png")

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "disc.surface", "value": "picture"})
	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "disc.bulge", "value": "medium"})
	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "disc.hub", "value": "full"})
	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "disc.wave", "value": "ripples"})
	imgFull := renderSnap(8, 0.033)
	savePNGIfRequested(t, imgFull, "05_full_disc_ripples.png")

	if !bridge.uiHost.HasContent() {
		t.Fatal("expected disc-preview to render native inspector controls")
	}
	if lastErr != nil {
		t.Fatalf("unexpected wasm error: %v", lastErr)
	}
}
