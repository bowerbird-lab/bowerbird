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

func makeKnitTestArtwork(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		ny := float64(y) / float64(max(h-1, 1))
		for x := 0; x < w; x++ {
			nx := float64(x) / float64(max(w-1, 1))
			r, g, b := 36.0, 44.0, 62.0
			if ny > 0.62 {
				r, g, b = 186.0, 74.0, 56.0
			}
			cx, cy := nx-0.5, ny-0.42
			if math.Hypot(cx, cy) < 0.24 {
				r, g, b = 242.0, 198.0, 78.0
			} else if ny < 0.62 && math.Abs(nx-0.5) < (ny-0.14)*0.65 && ny > 0.14 {
				r, g, b = 235.0, 238.0, 240.0
			}
			if ny > 0.62 && ny < 0.72 && int(nx*10)%2 == 0 {
				r, g, b = 238.0, 224.0, 196.0
			}
			img.SetRGBA(x, y, color.RGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 255})
		}
	}
	return img
}

func saveKnitPNGIfRequested(t *testing.T, img *image.RGBA, name string) {
	t.Helper()
	dumpDir := os.Getenv("KNIT_DUMP_DIR")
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

func TestKnitPreviewInspectorMoreMenuFlow(t *testing.T) {
	pluginDir := filepath.Join("..", "..", "plugins", "knit-preview")
	if _, err := os.Stat(filepath.Join(pluginDir, "plugin.wasm")); err != nil {
		t.Skipf("knit-preview plugin.wasm not built: %v", err)
	}

	mgr, svc, dataDir := setupIsolatedService(t)
	if _, err := mgr.CreateLibrary(filepath.Join(dataDir, "lib"), "KnitTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	artPath := filepath.Join(dataDir, "sweater.png")
	f, err := os.Create(artPath)
	if err != nil {
		t.Fatalf("create art: %v", err)
	}
	if err := png.Encode(f, makeKnitTestArtwork(320, 320)); err != nil {
		_ = f.Close()
		t.Fatalf("encode art: %v", err)
	}
	_ = f.Close()

	imported, err := svc.ImportFiles([]string{artPath})
	if err != nil || len(imported) != 1 {
		t.Fatalf("ImportFiles: %v len=%d", err, len(imported))
	}
	item := imported[0]

	host := NewTestHost(svc, dataDir)
	mgr.SetHost(host)
	host.pluginHost.SetLocalDirs(filepath.Join("..", "..", "plugins"))
	host.pluginHost.SetEnabled("official.knit-preview", true)
	host.BumpPluginVersion()

	if defNative := host.MatchPreviewNative(item); defNative != nil && defNative.Manifest.ID == "official.knit-preview" {
		t.Fatalf("knit-preview action plugin must not hijack default preview")
	}

	actions := host.InspectorPluginActions(item)
	found := false
	for _, a := range actions {
		if a.PluginID == "official.knit-preview" && a.Type == "preview" && a.Placement == "more" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected official.knit-preview in inspector more menu actions, got %+v", actions)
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
	app.Find("id:inspector-more-plugin-official.knit-preview-knit-mode")

	app.Post(func() {
		ws.TogglePreviewPlugin(item.ID, "official.knit-preview")
	})
	app.Settle()

	if !ws.IsPreviewOpen() {
		t.Fatal("expected preview to open when enabling knit-preview override")
	}
	if got := ws.PreviewPluginOverride(); got != "official.knit-preview" {
		t.Fatalf("PreviewPluginOverride() = %q, want official.knit-preview", got)
	}
	app.Find("id:preview-override-exit")

	var hasContent bool
	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		app.Post(func() {
			if slot := ws.PreviewPluginUI(); slot != nil && slot.Host != nil {
				hasContent = slot.Host.HasContent()
			}
		})
		app.Settle()
		if hasContent {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !hasContent {
		t.Fatal("expected knit-preview to render controls in the inspector sidebar")
	}

	app.Press("id:preview-override-exit")
	app.Settle()
	if got := ws.PreviewPluginOverride(); got != "" {
		t.Fatalf("PreviewPluginOverride() after exit = %q, want empty", got)
	}
}

func TestKnitPreviewPathModeInspectorNoChurn(t *testing.T) {
	pluginDir := filepath.Join("..", "..", "plugins", "knit-preview")
	if _, err := os.Stat(filepath.Join(pluginDir, "plugin.wasm")); err != nil {
		t.Skipf("knit-preview plugin.wasm not built: %v", err)
	}

	tmp := t.TempDir()
	artPath := filepath.Join(tmp, "sweater.png")
	f, err := os.Create(artPath)
	if err != nil {
		t.Fatalf("create artwork: %v", err)
	}
	if err := png.Encode(f, makeKnitTestArtwork(256, 256)); err != nil {
		_ = f.Close()
		t.Fatalf("encode artwork: %v", err)
	}
	_ = f.Close()

	ph := plugin.NewHost(tmp)
	ph.SetLocalDirs(filepath.Join("..", "..", "plugins"))
	pl, ok := ph.Get("official.knit-preview")
	if !ok {
		t.Fatal("official.knit-preview not found")
	}
	ph.SetEnabled("official.knit-preview", true)

	item := core.Item{
		ID:        "knit-item-churn",
		Name:      "Sweater Churn Test",
		Filename:  "sweater.png",
		Extension: "png",
		MimeType:  "image/png",
		Width:     256,
		Height:    256,
		FilePath:  artPath,
	}

	cx := nsgocore.NewRoot(nsgocore.RootOptions{})
	defer cx.Dispose()

	ctrl := preview.NewController(cx, preview.Options{})
	ctrl.SetStageSize(480, 320)
	bridge := newPluginGPUBridge(cx, ctrl, func(fn func()) {
		if fn != nil {
			fn()
		}
	}, item)
	bridge.setLogicalSize(480, 320)
	statusText := nsgocore.NewSignal(cx, "")

	wsess, err := ph.StartWasmNativeSession(plugin.WasmNativeSessionOptions{
		Plugin: pl,
		Entry:  pl.Manifest.Preview.NativeEntry,
		Item:   item,
		OnGPUCreateBuffer: func(uint32, uint64, []byte) uint32 { return 1 },
		OnGPUWriteBuffer:  func(uint32, uint64, []byte) error { return nil },
		ExtraHostCall: makePreviewWasmHostCall(bridge, item, artPath, statusText, func() map[string]any {
			return map[string]any{"dark": true, "reducedMotion": false}
		}),
	})
	if err != nil {
		t.Fatalf("StartWasmNativeSession: %v", err)
	}
	defer wsess.Close()

	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		if bridge.uiHost.rootSig.GetUntracked() != nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if bridge.uiHost.rootSig.GetUntracked() == nil {
		t.Fatal("expected initial inspector UI")
	}

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.mode", "value": "path"})
	time.Sleep(100 * time.Millisecond)
	pathRoot := bridge.uiHost.rootSig.GetUntracked()
	if pathRoot == nil {
		t.Fatal("expected inspector UI after switching to path mode")
	}
	for i := 0; i < 40; i++ {
		wsess.DispatchFrame(0.016, 480, 320)
	}
	time.Sleep(150 * time.Millisecond)
	if bridge.uiHost.rootSig.GetUntracked() != pathRoot {
		t.Fatal("expected inspector UI root not to churn across idle frames in path mode")
	}

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.mode", "value": "elastic"})
	time.Sleep(100 * time.Millisecond)
	elasticRoot := bridge.uiHost.rootSig.GetUntracked()
	for i := 0; i < 40; i++ {
		wsess.DispatchFrame(0.016, 480, 320)
	}
	time.Sleep(150 * time.Millisecond)
	if bridge.uiHost.rootSig.GetUntracked() != elasticRoot {
		t.Fatal("expected inspector UI root not to churn across idle frames in elastic mode")
	}

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.mode", "value": "shader"})
	time.Sleep(100 * time.Millisecond)
	shaderRoot := bridge.uiHost.rootSig.GetUntracked()
	for i := 0; i < 40; i++ {
		wsess.DispatchFrame(0.016, 480, 320)
	}
	time.Sleep(150 * time.Millisecond)
	if bridge.uiHost.rootSig.GetUntracked() != shaderRoot {
		t.Fatal("expected inspector UI root not to churn across idle frames in shader mode")
	}

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.mode", "value": "path"})
	time.Sleep(100 * time.Millisecond)
	beforeLeave := bridge.uiHost.rootSig.GetUntracked()
	wsess.DispatchPointer(3, 3, 0, 10, 10, 0)
	wsess.DispatchPointer(1, 3, 0, 620, 180, 0)
	for i := 0; i < 10; i++ {
		wsess.DispatchFrame(0.016, 480, 320)
	}
	time.Sleep(100 * time.Millisecond)
	if bridge.uiHost.rootSig.GetUntracked() != beforeLeave {
		t.Fatal("expected out-of-bounds pointer move not to rebuild inspector UI in path mode")
	}
}

func TestKnitPreviewWasmWGSLRender(t *testing.T) {
	pluginDir := filepath.Join("..", "..", "plugins", "knit-preview")
	if _, err := os.Stat(filepath.Join(pluginDir, "plugin.wasm")); err != nil {
		t.Skipf("knit-preview plugin.wasm not built: %v", err)
	}

	tmp := t.TempDir()
	artPath := filepath.Join(tmp, "sweater.png")
	f, err := os.Create(artPath)
	if err != nil {
		t.Fatalf("create artwork: %v", err)
	}
	if err := png.Encode(f, makeKnitTestArtwork(512, 512)); err != nil {
		_ = f.Close()
		t.Fatalf("encode artwork: %v", err)
	}
	_ = f.Close()

	ph := plugin.NewHost(tmp)
	ph.SetLocalDirs(filepath.Join("..", "..", "plugins"))
	pl, ok := ph.Get("official.knit-preview")
	if !ok {
		t.Fatal("official.knit-preview not found")
	}
	ph.SetEnabled("official.knit-preview", true)

	item := core.Item{
		ID:        "knit-item-1",
		Name:      "Sweater Study",
		Filename:  "sweater.png",
		Extension: "png",
		MimeType:  "image/png",
		Width:     512,
		Height:    512,
		FilePath:  artPath,
	}

	cx := nsgocore.NewRoot(nsgocore.RootOptions{})
	defer cx.Dispose()

	renderW, renderH := 200, 140
	sampleCount := 1
	if os.Getenv("KNIT_DUMP_DIR") != "" {
		renderW, renderH = 720, 480
		sampleCount = 1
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
		t.Fatal("expected knit-preview to enable custom interactive input")
	}

	renderSnap := func(steps int, dt float32) *image.RGBA {
		for i := 0; i < steps; i++ {
			wsess.DispatchFrame(dt, uint32(renderW), uint32(renderH))
			time.Sleep(4 * time.Millisecond)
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

	imgIntro := renderSnap(4, 0.04)
	saveKnitPNGIfRequested(t, imgIntro, "01_intro_weaving.png")

	imgSettled := renderSnap(32, 0.05)
	saveKnitPNGIfRequested(t, imgSettled, "02_knit_image_full.png")
	if diff := meanAbsPixelDiff(imgIntro, imgSettled); diff < 1.0 {
		t.Fatalf("expected intro weave animation diff > 1.0, got %.3f", diff)
	}

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.source", "value": "demo"})
	imgDemo := renderSnap(12, 0.05)
	saveKnitPNGIfRequested(t, imgDemo, "03_demo_triangle.png")

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.toggleFold", "value": nil})
	imgFold := renderSnap(24, 0.05)
	saveKnitPNGIfRequested(t, imgFold, "04_folded_purl.png")
	if diff := meanAbsPixelDiff(imgDemo, imgFold); diff < 1.2 {
		t.Fatalf("expected diagonal purl fold diff > 1.2, got %.3f", diff)
	}

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.toggleWire", "value": nil})
	imgFoldWire := renderSnap(20, 0.05)
	saveKnitPNGIfRequested(t, imgFoldWire, "05_folded_wireframe.png")

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.toggleFold", "value": nil})
	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.toggleWire", "value": nil})
	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.source", "value": "image"})
	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.toggleWeave", "value": nil})
	imgUnravel := renderSnap(16, 0.05)
	saveKnitPNGIfRequested(t, imgUnravel, "06_unraveling_coils.png")
	if diff := meanAbsPixelDiff(imgSettled, imgUnravel); diff < 1.5 {
		t.Fatalf("expected unraveling diff > 1.5, got %.3f", diff)
	}
	wsess.DispatchPointer(0, 0, 0, float32(renderW)*0.60, float32(renderH)*0.40, 0)
	wsess.DispatchPointer(1, 0, 0, float32(renderW)*0.82, float32(renderH)*0.34, 0)
	imgMidGrab := renderSnap(12, 0.04)
	saveKnitPNGIfRequested(t, imgMidGrab, "06c_mid_grab_free_tail.png")
	wsess.DispatchPointer(2, 0, 0, float32(renderW)*0.82, float32(renderH)*0.34, 0)

	imgUnravelDrop := renderSnap(30, 0.05)
	saveKnitPNGIfRequested(t, imgUnravelDrop, "06b_unravel_gravity_drop.png")

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.reset", "value": nil})
	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.density", "value": "96"})
	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.toggleWeave", "value": nil})
	imgHiDrop := renderSnap(32, 0.05)
	saveKnitPNGIfRequested(t, imgHiDrop, "06d_high_density_calm_pile.png")

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.reset", "value": nil})
	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.source", "value": "demo"})
	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.mode", "value": "path"})
	imgPath := renderSnap(16, 0.05)
	saveKnitPNGIfRequested(t, imgPath, "07_path_piece_ts.png")

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.mode", "value": "elastic"})
	wsess.DispatchPointer(0, 0, 0, float32(renderW)*0.55, float32(renderH)*0.55, 0)
	wsess.DispatchPointer(1, 0, 0, float32(renderW)*0.78, float32(renderH)*0.60, 0)
	wsess.DispatchPointer(2, 0, 0, float32(renderW)*0.78, float32(renderH)*0.60, 0)
	imgElastic := renderSnap(16, 0.05)
	saveKnitPNGIfRequested(t, imgElastic, "08_elastic_give_ts.png")

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.mode", "value": "anatomy"})
	imgAnatomyFront := renderSnap(14, 0.05)
	saveKnitPNGIfRequested(t, imgAnatomyFront, "09_anatomy_front_v.png")

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.anatomy.back", "value": nil})
	imgAnatomyBack := renderSnap(24, 0.05)
	saveKnitPNGIfRequested(t, imgAnatomyBack, "10_anatomy_back_bumps.png")

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.anatomy.wave", "value": nil})
	imgAnatomyWave := renderSnap(24, 0.05)
	saveKnitPNGIfRequested(t, imgAnatomyWave, "11_anatomy_u_wave.png")

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.mode", "value": "yarn"})
	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.yarnLayer.line", "value": nil})
	imgYarnLine := renderSnap(22, 0.05)
	saveKnitPNGIfRequested(t, imgYarnLine, "12_yarn_line.png")

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.yarnLayer.plies", "value": nil})
	imgYarnPlies := renderSnap(22, 0.05)
	saveKnitPNGIfRequested(t, imgYarnPlies, "13_yarn_plies.png")

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.yarnLayer.hairs", "value": nil})
	imgYarnHairs := renderSnap(22, 0.05)
	saveKnitPNGIfRequested(t, imgYarnHairs, "14_yarn_hairs.png")

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.yarnLayer.fluff", "value": nil})
	imgYarnFluff := renderSnap(22, 0.05)
	saveKnitPNGIfRequested(t, imgYarnFluff, "15_yarn_fluff.png")

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.mode", "value": "shader"})
	wsess.DispatchPointer(1, 3, 0, float32(renderW)*0.62, float32(renderH)*0.25, 0)
	imgShaderWire := renderSnap(20, 0.05)
	saveKnitPNGIfRequested(t, imgShaderWire, "16_shader_lamp_wire.png")

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.toggleShaderSolid", "value": nil})
	imgShaderSolid := renderSnap(26, 0.05)
	saveKnitPNGIfRequested(t, imgShaderSolid, "17_shader_solid_wool.png")
	if diff := meanAbsPixelDiff(imgShaderWire, imgShaderSolid); diff < 1.0 {
		t.Fatalf("expected shader solid dissolve diff > 1.0, got %.3f", diff)
	}

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.reset", "value": nil})
	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.mode", "value": "knit"})
	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.source", "value": "image"})
	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "knit.density", "value": "96"})
	imgFine96 := renderSnap(10, 0.05)
	saveKnitPNGIfRequested(t, imgFine96, "18_knit_96_cols.png")

	wsess.DispatchEvent(map[string]any{"type": "wheel", "x": float64(renderW) * 0.5, "y": float64(renderH) * 0.5, "deltaY": -520.0})
	imgZoomed := renderSnap(24, 0.05)
	saveKnitPNGIfRequested(t, imgZoomed, "19_knit_96_zoomed.png")
	if diff := meanAbsPixelDiff(imgFine96, imgZoomed); diff < 2.0 {
		t.Fatalf("expected mouse wheel zoom diff > 2.0, got %.3f", diff)
	}

	if !bridge.uiHost.HasContent() {
		t.Fatal("expected knit-preview to render inspector sidebar UI")
	}
	if lastErr != nil {
		t.Fatalf("unexpected wasm error: %v", lastErr)
	}
}
