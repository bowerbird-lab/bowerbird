package nsapp

import (
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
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

func saveDepthParallaxPNG(t *testing.T, img *image.RGBA, name string) {
	t.Helper()
	dumpDir := os.Getenv("DEPTH_PARALLAX_DUMP_DIR")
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

func makeParallaxSceneArtwork(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		ny := float64(y) / float64(max(h-1, 1))
		for x := 0; x < w; x++ {
			nx := float64(x) / float64(max(w-1, 1))
			r := 70.0 + 110.0*(1.0-ny)
			g := 135.0 + 90.0*(1.0-ny)
			b := 210.0 + 35.0*(1.0-ny)
			if ny > 0.56 {
				r, g, b = 110.0+60.0*ny, 130.0+35.0*ny, 95.0+25.0*ny
			}
			if math.Abs(nx-0.5) < 0.22 && ny > 0.26 && ny < 0.85 {
				r, g, b = 198.0, 92.0, 62.0
			}
			if nx < 0.16 || nx > 0.84 {
				r, g, b = 34.0, 38.0, 46.0
			}
			img.SetRGBA(x, y, color.RGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 255})
		}
	}
	return img
}

func TestGPUComputeBridgeRoundTrip(t *testing.T) {
	cx := nsgocore.NewRoot(nsgocore.RootOptions{})
	defer cx.Dispose()

	sw := gpu.NewSoftwareRendererWithConfig(64, 64, gpu.FormatRGBA8Unorm, gpu.FormatDepth24Plus, 1)
	defer sw.Close()
	dev := sw.Device()

	bridge := newPluginGPUBridge(cx, nil, nil, core.Item{})
	bridge.OnReady(dev)
	bridge.OnResize(64, 64)

	caps := bridge.capabilitiesMap()
	if ready, _ := caps["ready"].(bool); !ready {
		t.Fatalf("expected bridge ready=true, got %+v", caps)
	}
	if compute, _ := caps["compute"].(bool); !compute {
		t.Fatalf("expected software renderer compute=true, got %+v", caps)
	}

	compWGSL := `
struct Params {
	gain: f32,
	bias: f32,
	pad0: f32,
	pad1: f32,
}
@group(0) @binding(0) var<uniform> p: Params;
@group(0) @binding(1) var<storage, read> src: array<f32>;
@group(0) @binding(2) var<storage, read_write> dst: array<f32>;
@compute @workgroup_size(1)
fn main() {
	dst[0] = clamp(src[0] * p.gain + p.bias, 0.0, 1.0);
}
`
	rendWGSL := `
@group(0) @binding(0) var<storage, read> val: array<f32>;
struct VOut { @builtin(position) pos: vec4<f32> }
@vertex
fn vs_main(@builtin(vertex_index) vid: u32) -> VOut {
	var p = vec2<f32>(-1.0, -1.0);
	if (vid == 1u) { p = vec2<f32>(3.0, -1.0); }
	else if (vid == 2u) { p = vec2<f32>(-1.0, 3.0); }
	var o: VOut;
	o.pos = vec4<f32>(p, 0.0, 1.0);
	return o;
}
@fragment
fn fs_main(in: VOut) -> @location(0) vec4<f32> {
	let v = val[0];
	return vec4<f32>(v, 0.0, 1.0 - v, 1.0);
}
`
	compSh, err := bridge.createShader(compWGSL)
	if err != nil {
		t.Fatalf("compile compute shader: %v", err)
	}
	rendSh, err := bridge.createShader(rendWGSL)
	if err != nil {
		t.Fatalf("compile render shader: %v", err)
	}

	uBytes := make([]byte, 512)
	binary.LittleEndian.PutUint32(uBytes[0:], math.Float32bits(0.5))
	binary.LittleEndian.PutUint32(uBytes[4:], math.Float32bits(0.25))
	binary.LittleEndian.PutUint32(uBytes[256:], math.Float32bits(2.0))
	binary.LittleEndian.PutUint32(uBytes[260:], math.Float32bits(0.0))

	inBytes := make([]byte, 4)
	binary.LittleEndian.PutUint32(inBytes[0:], math.Float32bits(0.4))

	uBuf := bridge.createBufferRaw(gpu.UsageUniform, 512, uBytes)
	srcBuf := bridge.createBufferRaw(gpu.UsageStorage, 4, inBytes)
	dstBuf := bridge.createBufferRaw(gpu.UsageStorage, 4, nil)

	cPipe, err := bridge.createComputePipelineFromMap(map[string]any{
		"shader": int64(compSh),
		"bindGroups": []any{
			[]any{
				map[string]any{"binding": 0, "type": "uniform", "hasDynamicOffset": true},
				map[string]any{"binding": 1, "type": "storage-read"},
				map[string]any{"binding": 2, "type": "storage"},
			},
		},
	})
	if err != nil {
		t.Fatalf("createComputePipeline: %v", err)
	}
	rPipe, err := bridge.createPipelineFromMap(map[string]any{
		"shader": int64(rendSh),
		"blend":  "opaque",
		"bindGroups": []any{
			[]any{
				map[string]any{"binding": 0, "type": "storage-read", "visibility": "fragment"},
			},
		},
	})
	if err != nil {
		t.Fatalf("createPipeline: %v", err)
	}
	cBG := bridge.createBindGroupFromList(cPipe, 0, []any{
		map[string]any{"binding": 0, "buffer": int64(uBuf), "size": 16},
		map[string]any{"binding": 1, "buffer": int64(srcBuf)},
		map[string]any{"binding": 2, "buffer": int64(dstBuf)},
	})
	cBG2 := bridge.createBindGroupFromList(cPipe, 0, []any{
		map[string]any{"binding": 0, "buffer": int64(uBuf), "size": 16},
		map[string]any{"binding": 1, "buffer": int64(dstBuf)},
		map[string]any{"binding": 2, "buffer": int64(srcBuf)},
	})
	rBG := bridge.createBindGroupFromList(rPipe, 0, []any{
		map[string]any{"binding": 0, "buffer": int64(srcBuf)},
	})

	bridge.enqueueComputeList([]any{
		map[string]any{"op": "computePass"},
		map[string]any{"op": "setComputePipeline", "pipeline": int64(cPipe)},
		map[string]any{"op": "setBindGroup", "index": 0, "group": int64(cBG), "dynamicOffsets": []any{0}},
		map[string]any{"op": "dispatch", "x": 1, "y": 1, "z": 1},
		map[string]any{"op": "computePass"},
		map[string]any{"op": "setComputePipeline", "pipeline": int64(cPipe)},
		map[string]any{"op": "setBindGroup", "index": 0, "group": int64(cBG2), "dynamicOffsets": []any{256}},
		map[string]any{"op": "dispatch", "x": 1, "y": 1, "z": 1},
	})
	bridge.submitCommandList([]any{
		map[string]any{"op": "clear", "color": []any{0, 0, 0, 1}, "depth": false},
		map[string]any{"op": "setPipeline", "pipeline": int64(rPipe)},
		map[string]any{"op": "setBindGroup", "index": 0, "group": int64(rBG)},
		map[string]any{"op": "draw", "vertexCount": 3},
	})

	frame := dev.BeginFrame(time.Now())
	bridge.OnFrame(frame)
	frame.Submit()
	dev.EndFrame(frame)
	sw.WaitIdle()
	if err := sw.LastError(); err != nil {
		t.Fatalf("software renderer error: %v", err)
	}
	px := sw.Image().RGBAAt(32, 32)
	if px.R < 220 || px.B > 35 {
		t.Fatalf("expected compute chain output (0.4*0.5+0.25)*2.0 = 0.90 -> high R/low B, got %+v", px)
	}
}

func TestDepthParallaxInspectorMoreMenuFlow(t *testing.T) {
	pluginDir := filepath.Join("..", "..", "plugins", "depth-parallax")
	if _, err := os.Stat(filepath.Join(pluginDir, "plugin.wasm")); err != nil {
		t.Skipf("depth-parallax plugin.wasm not built: %v", err)
	}

	mgr, svc, dataDir := setupIsolatedService(t)
	if _, err := mgr.CreateLibrary(filepath.Join(dataDir, "lib"), "DepthTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	artPath := filepath.Join(dataDir, "scene.png")
	f, err := os.Create(artPath)
	if err != nil {
		t.Fatalf("create art: %v", err)
	}
	if err := png.Encode(f, makeParallaxSceneArtwork(320, 256)); err != nil {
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
	host.pluginHost.SetEnabled("official.depth-parallax", true)
	host.BumpPluginVersion()

	if defNative := host.MatchPreviewNative(item); defNative != nil && defNative.Manifest.ID == "official.depth-parallax" {
		t.Fatalf("depth-parallax action plugin must not hijack default preview")
	}

	actions := host.InspectorPluginActions(item)
	found := false
	for _, a := range actions {
		if a.PluginID == "official.depth-parallax" && a.Type == "preview" && a.Placement == "more" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected official.depth-parallax in inspector more menu actions, got %+v", actions)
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
	app.Find("id:inspector-more-plugin-official.depth-parallax-depth-parallax-mode")

	app.Post(func() {
		ws.TogglePreviewPlugin(item.ID, "official.depth-parallax")
	})
	app.Settle()

	if !ws.IsPreviewOpen() {
		t.Fatal("expected preview to open when enabling depth-parallax override")
	}
	if got := ws.PreviewPluginOverride(); got != "official.depth-parallax" {
		t.Fatalf("PreviewPluginOverride() = %q, want official.depth-parallax", got)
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
		t.Fatal("expected depth-parallax to render controls in the inspector sidebar")
	}

	app.Press("id:preview-override-exit")
	app.Settle()
	if got := ws.PreviewPluginOverride(); got != "" {
		t.Fatalf("PreviewPluginOverride() after exit = %q, want empty", got)
	}
}

func TestDepthParallaxWasmWGSLRender(t *testing.T) {
	pluginDir := filepath.Join("..", "..", "plugins", "depth-parallax")
	if _, err := os.Stat(filepath.Join(pluginDir, "plugin.wasm")); err != nil {
		t.Skipf("depth-parallax plugin.wasm not built: %v", err)
	}

	renderW, renderH := 640, 480
	hw, hwErr := gpu.NewHardwareRenderer(renderW, renderH, gpu.FormatDepth24Plus)
	if errors.Is(hwErr, gpu.ErrUnsupported) || hwErr != nil || !hw.Device().SupportsCompute() {
		if hw != nil {
			hw.Close()
		}
		if os.Getenv("DEPTH_PARALLAX_DUMP_DIR") == "" {
			t.Skip("no hardware GPU with compute support available for full FastDepth inference test")
		}
		t.Fatalf("hardware compute GPU required for dump test: err=%v", hwErr)
	}
	defer hw.Close()
	dev := hw.Device()

	tmp := t.TempDir()
	artPath := filepath.Join(tmp, "photo.jpg")
	if customPhoto := os.Getenv("DEPTH_PARALLAX_PHOTO"); customPhoto != "" {
		raw, err := os.ReadFile(customPhoto)
		if err != nil {
			t.Fatalf("read custom photo: %v", err)
		}
		if err := os.WriteFile(artPath, raw, 0o644); err != nil {
			t.Fatalf("copy custom photo: %v", err)
		}
	} else {
		f, err := os.Create(artPath)
		if err != nil {
			t.Fatalf("create artwork: %v", err)
		}
		if err := jpeg.Encode(f, makeParallaxSceneArtwork(640, 480), &jpeg.Options{Quality: 92}); err != nil {
			_ = f.Close()
			t.Fatalf("encode artwork: %v", err)
		}
		_ = f.Close()
	}

	f, err := os.Open(artPath)
	if err != nil {
		t.Fatalf("open photo: %v", err)
	}
	cfg, _, err := image.DecodeConfig(f)
	_ = f.Close()
	if err != nil {
		t.Fatalf("decode config: %v", err)
	}

	ph := plugin.NewHost(tmp)
	ph.SetLocalDirs(filepath.Join("..", "..", "plugins"))
	pl, ok := ph.Get("official.depth-parallax")
	if !ok {
		t.Fatal("official.depth-parallax not found")
	}
	ph.SetEnabled("official.depth-parallax", true)

	item := core.Item{
		ID:        "dp-item-1",
		Name:      "Depth Parallax Sample",
		Filename:  "photo.jpg",
		Extension: "jpg",
		MimeType:  "image/jpeg",
		Width:     cfg.Width,
		Height:    cfg.Height,
		FilePath:  artPath,
	}

	cx := nsgocore.NewRoot(nsgocore.RootOptions{})
	defer cx.Dispose()

	ctrl := preview.NewController(cx, preview.Options{})
	ctrl.SetStageSize(float64(renderW), float64(renderH))
	bridge := newPluginGPUBridge(cx, ctrl, func(fn func()) {
		if fn != nil {
			fn()
		}
	}, item)
	bridge.setLogicalSize(float64(renderW), float64(renderH))
	statusText := nsgocore.NewSignal(cx, "")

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

	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		bridge.mu.Lock()
		nComp := len(bridge.pendingCompute)
		nCmds := len(bridge.commands)
		bridge.mu.Unlock()
		if nComp > 0 && nCmds > 0 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if lastErr != nil {
		t.Fatalf("wasm error during mount: %v", lastErr)
	}
	if !bridge.isCustomInteractive() {
		t.Fatal("expected depth-parallax to enable custom interactive input")
	}

	renderSnap := func(steps int, dt float32) *image.RGBA {
		var out *image.RGBA
		for i := 0; i < steps; i++ {
			wsess.DispatchFrame(dt, uint32(renderW), uint32(renderH))
			time.Sleep(15 * time.Millisecond)
			frame := dev.BeginFrame(time.Now())
			bridge.OnFrame(frame)
			frame.Submit()
			dev.EndFrame(frame)
			hw.WaitIdle()
			if err := hw.LastError(); err != nil {
				t.Fatalf("hardware renderer error: %v", err)
			}
		}
		img, err := hw.Image()
		if err != nil {
			t.Fatalf("hw.Image: %v", err)
		}
		out = image.NewRGBA(img.Bounds())
		copy(out.Pix, img.Pix)
		return out
	}

	t0 := time.Now()
	imgInit := renderSnap(6, 0.05)
	t.Logf("FastDepth GPU + post-process + 6 frames took %v", time.Since(t0))
	saveDepthParallaxPNG(t, imgInit, "00_init.png")

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "dp.idle", "value": "none"})
	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "dp.depthView", "value": true})
	imgDepthAuto := renderSnap(4, 0.05)
	saveDepthParallaxPNG(t, imgDepthAuto, "01_depth_auto.png")

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "dp.normMode", "value": "metric"})
	imgDepthMetric := renderSnap(4, 0.05)
	saveDepthParallaxPNG(t, imgDepthMetric, "01b_depth_metric.png")
	t.Logf("auto vs metric depth diff = %.3f", meanAbsPixelDiff(imgDepthAuto, imgDepthMetric))

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "dp.normMode", "value": "auto"})
	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "dp.depthView", "value": false})
	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "dp.strength", "value": "0.09"})
	wsess.DispatchPointer(1, 3, 0, float32(renderW)*0.30, float32(renderH)*0.5, 0)
	imgLeft := renderSnap(10, 0.08)
	saveDepthParallaxPNG(t, imgLeft, "02_parallax_left.png")

	wsess.DispatchPointer(1, 3, 0, float32(renderW)*0.70, float32(renderH)*0.5, 0)
	imgRight := renderSnap(10, 0.08)
	saveDepthParallaxPNG(t, imgRight, "03_parallax_right.png")
	shiftDiff := meanAbsPixelDiff(imgLeft, imgRight)
	t.Logf("parallax left/right shift diff = %.3f", shiftDiff)
	if shiftDiff < 1.0 {
		t.Fatalf("expected parallax left/right shift diff > 1.0, got %.3f", shiftDiff)
	}

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "dp.layer", "value": "foreground"})
	imgFG := renderSnap(4, 0.05)
	saveDepthParallaxPNG(t, imgFG, "04_layer_foreground.png")

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "dp.layer", "value": "background"})
	imgBG := renderSnap(6, 0.05)
	saveDepthParallaxPNG(t, imgBG, "05_layer_background.png")
	fgBgDiff := meanAbsPixelDiff(imgFG, imgBG)
	t.Logf("foreground vs background diff = %.3f", fgBgDiff)
	if fgBgDiff < 2.0 {
		t.Fatalf("expected foreground vs background diff > 2.0, got %.3f", fgBgDiff)
	}

	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "dp.layer", "value": "image"})
	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "dp.focusBlur", "value": "1.00"})
	wsess.DispatchEvent(map[string]any{"type": "action", "actionId": "dp.focusDepth", "value": "0.15"})
	imgDoF := renderSnap(6, 0.08)
	saveDepthParallaxPNG(t, imgDoF, "06_dof_bokeh.png")

	if diff := meanAbsPixelDiff(imgDepthAuto, imgDepthMetric); diff < 1.0 {
		t.Fatalf("expected auto vs metric depth diff > 1.0, got %.3f", diff)
	}

	if !bridge.uiHost.HasContent() {
		t.Fatal("expected depth-parallax to render inspector sidebar UI")
	}
	if lastErr != nil {
		t.Fatalf("unexpected wasm error: %v", lastErr)
	}
}
