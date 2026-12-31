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

func makeSunflowerStudyArtwork(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	clampU8 := func(v float64) uint8 {
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint8(v)
	}
	type flowerSpec struct {
		cx, cy, rad float64
		petals      float64
		warmth      float64
	}
	flowers := []flowerSpec{
		{0.46, 0.34, 0.115, 14, 1.0},
		{0.60, 0.30, 0.105, 12, 0.8},
		{0.34, 0.43, 0.105, 13, 0.9},
		{0.54, 0.47, 0.118, 15, 1.1},
		{0.67, 0.45, 0.095, 11, 0.75},
		{0.41, 0.54, 0.092, 12, 0.85},
	}

	for y := 0; y < h; y++ {
		ny := float64(y) / float64(max(h-1, 1))
		for x := 0; x < w; x++ {
			nx := float64(x) / float64(max(w-1, 1))

			var r, g, b float64
			if ny < 0.66 {
				sw := math.Sin(nx*10.0+ny*6.0)*6.0 + math.Cos(ny*14.0-nx*5.0)*5.0
				r = 244 + sw
				g = 232 + sw*0.9
				b = 166 + sw*0.7
			} else {
				grain := math.Sin(nx*26.0+ny*12.0)*10.0 + math.Cos(ny*18.0)*8.0
				r = 208 + grain
				g = 152 + grain*0.7
				b = 58 + grain*0.4
			}

			if math.Abs(ny-0.66) < 0.008 {
				r, g, b = 158, 126, 62
			}

			vx := (nx - 0.50) / 0.155
			vy := (ny - 0.74) / 0.145
			vDist := math.Hypot(vx, vy)
			if vDist < 1.0 && ny > 0.61 {
				shade := 0.84 + 0.24*(0.5-vx)
				if ny < 0.735 {
					r, g, b = 218*shade, 162*shade, 48*shade
				} else {
					r, g, b = 206*shade, 212*shade, 220*shade
				}
				if math.Abs(ny-0.735) < 0.012 {
					r, g, b = 116, 86, 42
				}
			}

			for _, stX := range []float64{0.42, 0.48, 0.53, 0.58} {
				if ny > 0.36 && ny < 0.64 {
					curve := stX + math.Sin(ny*8.0+stX*9.0)*0.025
					if math.Abs(nx-curve) < 0.012 {
						r, g, b = 62, 118, 56
					}
				}
			}

			for _, fl := range flowers {
				dx := nx - fl.cx
				dy := ny - fl.cy
				dist := math.Hypot(dx, dy)
				ang := math.Atan2(dy, dx)
				petalEdge := fl.rad * (0.76 + 0.26*math.Abs(math.Sin(ang*fl.petals*0.5)))
				if dist < petalEdge {
					if dist < fl.rad*0.38 {
						seedTex := math.Sin(dx*180.0)*math.Cos(dy*180.0)*18.0
						r = 128 + seedTex
						g = 76 + seedTex*0.6
						b = 26 + seedTex*0.3
					} else {
						t := (dist - fl.rad*0.38) / math.Max(petalEdge-fl.rad*0.38, 0.01)
						r = 246 - 24*t*fl.warmth
						g = 198 - 54*t
						b = 34 + 14*(1.0-t)
					}
				}
			}

			if math.Hypot(nx-0.78, ny-0.20) < 0.065 {
				d := math.Hypot(nx-0.78, ny-0.20) / 0.065
				r = 252 - 12*d
				g = 228 - 46*d
				b = 112 - 58*d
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

func saveImpressionPNGIfRequested(t *testing.T, img *image.RGBA, name string) {
	t.Helper()
	dumpDir := os.Getenv("IMPRESSION_DUMP_DIR")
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

func TestImpressionStrokesInspectorMoreMenuFlow(t *testing.T) {
	pluginDir := filepath.Join("..", "..", "plugins", "impression-strokes")
	if _, err := os.Stat(filepath.Join(pluginDir, "plugin.wasm")); err != nil {
		t.Skipf("impression-strokes plugin.wasm not built: %v", err)
	}

	mgr, svc, dataDir := setupIsolatedService(t)
	if _, err := mgr.CreateLibrary(filepath.Join(dataDir, "lib"), "ImpressionTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	artPath := filepath.Join(dataDir, "sunflowers.png")
	f, err := os.Create(artPath)
	if err != nil {
		t.Fatalf("create art: %v", err)
	}
	if err := png.Encode(f, makeSunflowerStudyArtwork(384, 384)); err != nil {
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
	host.pluginHost.SetEnabled("official.impression-strokes", true)
	host.BumpPluginVersion()

	if defNative := host.MatchPreviewNative(item); defNative != nil && defNative.Manifest.ID == "official.impression-strokes" {
		t.Fatalf("impression-strokes action plugin must not hijack default preview")
	}

	actions := host.InspectorPluginActions(item)
	found := false
	for _, a := range actions {
		if a.PluginID == "official.impression-strokes" && a.Type == "preview" && a.Placement == "more" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected official.impression-strokes in inspector more menu actions, got %+v", actions)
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
	app.Find("id:inspector-more-plugin-official.impression-strokes-impression-mode")

	app.Post(func() {
		ws.TogglePreviewPlugin(item.ID, "official.impression-strokes")
	})
	app.Settle()

	if !ws.IsPreviewOpen() {
		t.Fatal("expected preview to open when enabling impression-strokes override")
	}
	if got := ws.PreviewPluginOverride(); got != "official.impression-strokes" {
		t.Fatalf("PreviewPluginOverride() = %q, want official.impression-strokes", got)
	}
	app.Find("id:preview-override-exit")

	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if slot := ws.PreviewPluginUI(); slot != nil && slot.Host != nil && slot.Host.HasContent() {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	app.Press("id:preview-override-exit")
	app.Settle()
	if got := ws.PreviewPluginOverride(); got != "" {
		t.Fatalf("PreviewPluginOverride() after exit = %q, want empty", got)
	}
}

func TestImpressionStrokesWasmWGSLRender(t *testing.T) {
	pluginDir := filepath.Join("..", "..", "plugins", "impression-strokes")
	if _, err := os.Stat(filepath.Join(pluginDir, "plugin.wasm")); err != nil {
		t.Skipf("impression-strokes plugin.wasm not built: %v", err)
	}

	tmp := t.TempDir()
	artPath := filepath.Join(tmp, "sunflowers.png")
	f, err := os.Create(artPath)
	if err != nil {
		t.Fatalf("create artwork: %v", err)
	}
	if err := png.Encode(f, makeSunflowerStudyArtwork(640, 640)); err != nil {
		_ = f.Close()
		t.Fatalf("encode artwork: %v", err)
	}
	_ = f.Close()

	ph := plugin.NewHost(tmp)
	ph.SetLocalDirs(filepath.Join("..", "..", "plugins"))
	pl, ok := ph.Get("official.impression-strokes")
	if !ok {
		t.Fatal("official.impression-strokes not found")
	}
	ph.SetEnabled("official.impression-strokes", true)

	item := core.Item{
		ID:        "imp-item-1",
		Name:      "Sunflowers Study",
		Filename:  "sunflowers.png",
		Extension: "png",
		MimeType:  "image/png",
		Width:     640,
		Height:    640,
		FilePath:  artPath,
	}

	cx := nsgocore.NewRoot(nsgocore.RootOptions{})
	defer cx.Dispose()

	renderW, renderH := 160, 120
	sampleCount := 1
	if os.Getenv("IMPRESSION_DUMP_DIR") != "" {
		renderW, renderH = 640, 480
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
			return map[string]any{"dark": false, "reducedMotion": false}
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
		t.Fatal("expected impression-strokes to enable custom interactive input")
	}

	renderSnap := func(steps int, dt float32) *image.RGBA {
		for i := 0; i < steps; i++ {
			wsess.DispatchFrame(dt, uint32(renderW), uint32(renderH))
			time.Sleep(6 * time.Millisecond)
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

	imgIntro := renderSnap(6, 0.045)
	saveImpressionPNGIfRequested(t, imgIntro, "01_intro_sweep.png")

	imgSettled := renderSnap(28, 0.05)
	saveImpressionPNGIfRequested(t, imgSettled, "02_settled_impressionist.png")

	if diff := meanAbsPixelDiff(imgIntro, imgSettled); diff < 1.2 {
		t.Fatalf("expected intro brush-sweep animation diff > 1.2, got %.3f", diff)
	}

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "imp.shadows", "value": false})
	imgNoShadow := renderSnap(2, 0.016)
	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "imp.shadows", "value": true})
	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "imp.shadowDepth", "value": "dramatic"})
	imgDramaticShadow := renderSnap(2, 0.016)
	if diff := meanAbsPixelDiff(imgNoShadow, imgDramaticShadow); diff < 0.6 {
		t.Fatalf("expected automatic cast shadows toggle diff > 0.6, got %.3f", diff)
	}

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "imp.shadowDepth", "value": "balanced"})
	lx := float32(renderW) * 0.28
	ly := float32(renderH) * 0.24
	wsess.DispatchPointer(1, 3, 0, lx, ly, 0)
	imgSunLeft := renderSnap(10, 0.033)
	saveImpressionPNGIfRequested(t, imgSunLeft, "03_sun_cursor_left_shadow.png")

	if diff := meanAbsPixelDiff(imgSettled, imgSunLeft); diff < 0.8 {
		t.Fatalf("expected sun light & shadow cursor diff > 0.8, got %.3f", diff)
	}

	wsess.DispatchPointer(0, 0, 0, float32(renderW)*0.48, float32(renderH)*0.46, 0)
	wsess.DispatchPointer(1, 0, 0, float32(renderW)*0.56, float32(renderH)*0.42, 0)
	wsess.DispatchPointer(1, 0, 0, float32(renderW)*0.52, float32(renderH)*0.54, 0)
	imgSwirl := renderSnap(8, 0.033)
	saveImpressionPNGIfRequested(t, imgSwirl, "04_wind_swirl_interaction.png")
	wsess.DispatchPointer(2, 0, 0, float32(renderW)*0.52, float32(renderH)*0.54, 0)
	wsess.DispatchPointer(3, 3, 0, 0, 0, 0)

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "imp.viewMode", "value": "shadow"})
	imgShadowStudy := renderSnap(4, 0.033)
	saveImpressionPNGIfRequested(t, imgShadowStudy, "05_shadow_study.png")

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "imp.viewMode", "value": "paint"})
	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "imp.framing", "value": "full"})
	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "imp.shadowDepth", "value": "dramatic"})
	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "imp.brushScale", "value": "impasto"})
	imgFull := renderSnap(26, 0.05)
	saveImpressionPNGIfRequested(t, imgFull, "06_full_canvas_dramatic.png")

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "imp.viewMode", "value": "original"})
	imgOrig := renderSnap(16, 0.04)
	saveImpressionPNGIfRequested(t, imgOrig, "07_original_compare.png")

	if diff := meanAbsPixelDiff(imgFull, imgOrig); diff < 2.0 {
		t.Fatalf("expected original compare diff > 2.0, got %.3f", diff)
	}
	if !bridge.uiHost.HasContent() {
		t.Fatal("expected impression-strokes to render native inspector controls")
	}
	if lastErr != nil {
		t.Fatalf("unexpected wasm error: %v", lastErr)
	}
}
