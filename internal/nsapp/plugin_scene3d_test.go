package nsapp

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"bowerbird/core"
	"bowerbird/internal/plugin"
	"bowerbird/pkg/preview"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
)

func TestPluginScene3DUnifiedInputRouting(t *testing.T) {
	cx := nsgocore.NewRoot(nsgocore.RootOptions{})
	defer cx.Dispose()

	ctrl := preview.NewController(cx, preview.Options{})
	bridge := newPluginGPUBridge(cx, ctrl, nil, core.Item{ID: "glb-1", Extension: "glb"})
	bridge.scene3DActive.Set(true)
	unsub := ctrl.SetInputHandler(bridge.buildInputHandler())
	defer unsub()

	initYaw := bridge.scene3d.yaw
	ctrl.HandleMouseDown(nsgocore.MouseButtonEvent{
		Position: nsgocore.Point{X: 100, Y: 100},
		Button:   nsgocore.MouseButtonLeft,
		Clicks:   1,
	})
	ctrl.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: 180, Y: 130},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	ctrl.HandleMouseUp(nsgocore.MouseButtonEvent{
		Position: nsgocore.Point{X: 180, Y: 130},
		Button:   nsgocore.MouseButtonLeft,
	})
	if bridge.scene3d.yaw == initYaw {
		t.Fatal("expected mouse drag via preview.Controller to rotate 3D camera yaw")
	}

	yawBeforeTrackpad := bridge.scene3d.yaw
	ctrl.HandleWheel(nsgocore.WheelEvent{
		Delta:    nsgocore.Point{X: 50, Y: 20},
		Touchpad: true,
	})
	if bridge.scene3d.yaw == yawBeforeTrackpad {
		t.Fatal("expected trackpad two-finger scroll to orbit 3D camera")
	}

	yawBeforeRot := bridge.scene3d.yaw
	ctrl.HandleRotation(nsgocore.GestureEvent{Phase: nsgocore.GestureBegan, Value: 0})
	ctrl.HandleRotation(nsgocore.GestureEvent{Phase: nsgocore.GestureChanged, Value: 0.5})
	if bridge.scene3d.yaw == yawBeforeRot {
		t.Fatal("expected trackpad rotation gesture to rotate 3D camera")
	}
}

func TestPluginScene3DSoftwareRender(t *testing.T) {
	cx := nsgocore.NewRoot(nsgocore.RootOptions{})
	defer cx.Dispose()

	scene := &plugin.Scene3DData{
		MeshCount:     1,
		VertexCount:   3,
		TriangleCount: 1,
		BoundsMin:     [3]float32{-1, 0, -1},
		BoundsMax:     [3]float32{1, 2, 1},
		Primitives: []plugin.Scene3DPrimitive{{
			Vertices: []float32{
				-1, 0, 0, 0, 0, 1, 0, 0,
				1, 0, 0, 0, 0, 1, 1, 0,
				0, 2, 0, 0, 0, 1, 0.5, 1,
			},
			Indices:      []uint32{0, 1, 2},
			BaseColor:    [4]float32{0.8, 0.4, 0.2, 1.0},
			TextureIndex: -1,
		}},
	}

	s3d := newPluginScene3D(cx)
	s3d.SetScene(scene)

	sw := gpu.NewSoftwareRenderer(64, 64, gpu.FormatDepth24Plus)
	dev := sw.Device()
	s3d.OnReady(dev)
	s3d.OnResize(64, 64)

	frame := dev.BeginFrame(time.Now())
	s3d.OnFrame(frame)
	frame.Submit()
	dev.EndFrame(frame)
	sw.WaitIdle()

	wire := true
	s3d.SetOptions(nil, &wire, nil)
	frame2 := dev.BeginFrame(time.Now())
	s3d.OnFrame(frame2)
	frame2.Submit()
	dev.EndFrame(frame2)
	sw.WaitIdle()

	s3d.HandleWheel(nsgocore.WheelEvent{Delta: nsgocore.Point{X: 0, Y: -100}})
	s3d.mu.Lock()
	zoomedDist := s3d.distance
	s3d.mu.Unlock()
	if zoomedDist >= 2.8 {
		t.Fatalf("expected wheel zoom-in to decrease distance below 2.8, got %v", zoomedDist)
	}

	s3d.ResetCamera()
	s3d.mu.Lock()
	resetDist := s3d.distance
	s3d.mu.Unlock()
	if resetDist != 2.8 {
		t.Fatalf("expected ResetCamera to restore distance 2.8, got %v", resetDist)
	}

	s3d.Close()
}

func buildTestTriangleGLB(t *testing.T) []byte {
	t.Helper()
	var bin bytes.Buffer
	positions := []float32{
		-1, 0, 0,
		1, 0, 0,
		0, 2, 0,
	}
	for _, v := range positions {
		_ = binary.Write(&bin, binary.LittleEndian, math.Float32bits(v))
	}
	indices := []uint16{0, 1, 2}
	for _, idx := range indices {
		_ = binary.Write(&bin, binary.LittleEndian, idx)
	}
	for bin.Len()%4 != 0 {
		bin.WriteByte(0)
	}
	binBytes := bin.Bytes()

	jsonStr := `{"asset":{"version":"2.0"},"scene":0,"scenes":[{"nodes":[0]}],"nodes":[{"mesh":0}],"meshes":[{"primitives":[{"attributes":{"POSITION":0},"indices":1,"material":0}]}],"materials":[{"pbrMetallicRoughness":{"baseColorFactor":[0.9,0.35,0.2,1.0]}}],"accessors":[{"bufferView":0,"componentType":5126,"count":3,"type":"VEC3"},{"bufferView":1,"componentType":5123,"count":3,"type":"SCALAR"}],"bufferViews":[{"buffer":0,"byteOffset":0,"byteLength":36},{"buffer":0,"byteOffset":36,"byteLength":6}],"buffers":[{"byteLength":44}]}`
	jsonBytes := []byte(jsonStr)
	for len(jsonBytes)%4 != 0 {
		jsonBytes = append(jsonBytes, ' ')
	}

	totalLen := 12 + 8 + len(jsonBytes) + 8 + len(binBytes)
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x46546C67))
	_ = binary.Write(&out, binary.LittleEndian, uint32(2))
	_ = binary.Write(&out, binary.LittleEndian, uint32(totalLen))
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(jsonBytes)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x4E4F534A))
	out.Write(jsonBytes)
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(binBytes)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x004E4942))
	out.Write(binBytes)
	return out.Bytes()
}

func TestRenderScene3DThumbnailAndPluginHook(t *testing.T) {
	scene := &plugin.Scene3DData{
		MeshCount:     1,
		VertexCount:   3,
		TriangleCount: 1,
		BoundsMin:     [3]float32{-1, 0, -1},
		BoundsMax:     [3]float32{1, 2, 1},
		Primitives: []plugin.Scene3DPrimitive{{
			Vertices: []float32{
				-1, 0, 0, 0, 0, 1, 0, 0,
				1, 0, 0, 0, 0, 1, 1, 0,
				0, 2, 0, 0, 0, 1, 0.5, 1,
			},
			Indices:      []uint32{0, 1, 2},
			BaseColor:    [4]float32{0.9, 0.35, 0.2, 1.0},
			TextureIndex: -1,
		}},
	}

	img, err := RenderScene3DThumbnail(scene, plugin.Render3DThumbnailOptions{
		Width:      128,
		Height:     128,
		Background: "#262930",
	})
	if err != nil {
		t.Fatalf("RenderScene3DThumbnail: %v", err)
	}
	if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
		t.Fatalf("unexpected thumbnail size: %v", img.Bounds())
	}
	bg := img.RGBAAt(2, 2)
	if bg.R != 0x26 || bg.G != 0x29 || bg.B != 0x30 || bg.A != 0xff {
		t.Fatalf("unexpected background pixel: %+v", bg)
	}
	nonBg := 0
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			c := img.RGBAAt(x, y)
			if c.R != bg.R || c.G != bg.G || c.B != bg.B {
				nonBg++
			}
		}
	}
	if nonBg < 100 {
		t.Fatalf("expected rendered 3D model pixels, got only %d non-background pixels", nonBg)
	}

	dir := t.TempDir()
	glbPath := filepath.Join(dir, "sample.glb")
	if err := os.WriteFile(glbPath, buildTestTriangleGLB(t), 0o644); err != nil {
		t.Fatalf("write glb: %v", err)
	}
	pluginsDir := filepath.Join(dir, "plugins")
	plDir := filepath.Join(pluginsDir, "test.scene3d-thumb")
	if err := os.MkdirAll(plDir, 0o755); err != nil {
		t.Fatalf("mkdir plugin: %v", err)
	}
	manifest := `{"id":"test.scene3d-thumb","name":"Scene3D Thumb","version":"1.0.0","kind":"preview","main":"index.js","hooks":["thumbnail"],"extensions":["glb"],"permissions":{"assets":["read"]}}`
	if err := os.WriteFile(filepath.Join(plDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	script := `export async function thumbnail() {
		const res = host.render.render3DScene({
			meshCount: 1, vertexCount: 3, triangleCount: 1,
			boundsMin: [-1, 0, -1], boundsMax: [1, 2, 1],
			primitives: [{
				vertices: [-1,0,0, 0,0,1, 0,0, 1,0,0, 0,0,1, 1,0, 0,2,0, 0,0,1, 0.5,1],
				indices: [0, 1, 2],
				baseColor: [0.9, 0.35, 0.2, 1.0],
				textureIndex: -1
			}]
		}, { width: 96, height: 96 });
		return { imageBase64: res.base64, width: res.width, height: res.height };
	}`
	if err := os.WriteFile(filepath.Join(plDir, "index.js"), []byte(script), 0o644); err != nil {
		t.Fatalf("write index.js: %v", err)
	}

	ph := plugin.NewHost(pluginsDir)
	ph.SetRender3DSceneFunc(RenderScene3DThumbnail)
	if !ph.CanGenerateThumbnail("glb", "model/gltf-binary") {
		t.Fatal("expected CanGenerateThumbnail to return true for glb")
	}
	out, err := ph.Thumbnail(glbPath, "glb", "model/gltf-binary")
	if err != nil {
		t.Fatalf("Host.Thumbnail: %v", err)
	}
	b64, _ := out["imageBase64"].(string)
	if b64 == "" {
		t.Fatalf("expected non-empty imageBase64, got %+v", out)
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatalf("decode base64 thumbnail: %v", err)
	}
	decoded, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode png thumbnail: %v", err)
	}
	if decoded.Bounds().Dx() != 96 || decoded.Bounds().Dy() != 96 {
		t.Fatalf("unexpected decoded png bounds: %v", decoded.Bounds())
	}
}

func TestPluginScene3DPreloadTexturesAndByteBudget(t *testing.T) {
	cx := nsgocore.NewRoot(nsgocore.RootOptions{})
	defer cx.Dispose()

	s3d := newPluginScene3D(cx)
	defer s3d.Close()
	s3d.syncTexUpload = true

	var loadCalls atomic.Int32
	s3d.SetItemTextureLoader(func(itemID, kind string) *image.RGBA {
		loadCalls.Add(1)
		img := image.NewRGBA(image.Rect(0, 0, 16, 16))
		for y := 0; y < 16; y++ {
			for x := 0; x < 16; x++ {
				img.SetRGBA(x, y, color.RGBA{R: 120, G: 180, B: 220, A: 255})
			}
		}
		return img
	})

	s3d.SetTextureBudgetBytes(128, 64<<20)
	st := s3d.TextureStats()
	if st.MaxCached != 128 {
		t.Fatalf("expected MaxCached 128, got %d", st.MaxCached)
	}
	if st.MaxBytes != 64<<20 {
		t.Fatalf("expected MaxBytes %d, got %d", 64<<20, st.MaxBytes)
	}

	s3d.SetTextureBudgetBytes(9999, 1<<20)
	st = s3d.TextureStats()
	if st.MaxCached != 512 {
		t.Fatalf("expected MaxCached clamped to 512, got %d", st.MaxCached)
	}
	if st.MaxBytes != minScene3DMaxCachedTexBytes {
		t.Fatalf("expected MaxBytes clamped to %d, got %d", minScene3DMaxCachedTexBytes, st.MaxBytes)
	}
	s3d.SetTextureBudgetBytes(64, 64<<20)

	sw := gpu.NewSoftwareRenderer(32, 32, gpu.FormatDepth24Plus)
	dev := sw.Device()
	s3d.OnReady(dev)
	s3d.OnResize(32, 32)

	q1 := s3d.PreloadItemTextures([]string{"p1", "p2", "p3", "p4"}, "thumbnail")
	if q1 != 4 {
		t.Fatalf("expected 4 queued textures, got %d", q1)
	}
	q2 := s3d.PreloadItemTextures([]string{"p1", "p2"}, "thumbnail")
	if q2 != 0 {
		t.Fatalf("expected duplicate preload to queue 0, got %d", q2)
	}

	st = s3d.TextureStats()
	if st.Queued != 4 || st.Inflight != 4 {
		t.Fatalf("expected queued=4 inflight=4, got queued=%d inflight=%d", st.Queued, st.Inflight)
	}

	s3d.SetScene(&plugin.Scene3DData{
		BoundsMin: [3]float32{-1, -1, -1},
		BoundsMax: [3]float32{1, 1, 1},
		Textures:  []plugin.Scene3DTexture{{ItemID: "p1", Kind: "thumbnail"}},
		Primitives: []plugin.Scene3DPrimitive{{
			Vertices: []float32{
				-1, 0, 0, 0, 0, 1, 0, 0,
				1, 0, 0, 0, 0, 1, 1, 0,
				0, 1, 0, 0, 0, 1, 0.5, 1,
			},
			Indices:      []uint32{0, 1, 2},
			BaseColor:    [4]float32{1, 1, 1, 1},
			TextureIndex: 0,
		}},
	})

	for i := 0; i < 3; i++ {
		frame := dev.BeginFrame(time.Now())
		s3d.OnFrame(frame)
		frame.Submit()
		dev.EndFrame(frame)
		sw.WaitIdle()
	}

	st = s3d.TextureStats()
	if st.CachedCount < 4 {
		t.Fatalf("expected preloaded textures to survive SetScene and populate cache (>=4), got %+v", st)
	}
	if st.Inflight != 0 || st.Queued != 0 {
		t.Fatalf("expected drained preload queue, got inflight=%d queued=%d", st.Inflight, st.Queued)
	}
	if loadCalls.Load() != 4 {
		t.Fatalf("expected exactly 4 texture decodes without duplication, got %d", loadCalls.Load())
	}
}

func TestPluginScene3DSharedMeshReuse(t *testing.T) {
	cx := nsgocore.NewRoot(nsgocore.RootOptions{})
	defer cx.Dispose()

	verts := []float32{
		-1, 0, 0, 0, 0, 1, 0, 0,
		1, 0, 0, 0, 0, 1, 1, 0,
		0, 1, 0, 0, 0, 1, 0.5, 1,
	}
	idxs := []uint32{0, 1, 2}
	vBuf := make([]byte, len(verts)*4)
	for i, v := range verts {
		binary.LittleEndian.PutUint32(vBuf[i*4:], math.Float32bits(v))
	}
	iBuf := make([]byte, len(idxs)*4)
	for i, v := range idxs {
		binary.LittleEndian.PutUint32(iBuf[i*4:], v)
	}

	scene, err := plugin.DecodeScene3DData(map[string]any{
		"meshes": map[string]any{
			"tri": map[string]any{
				"verticesBase64": base64.StdEncoding.EncodeToString(vBuf),
				"indicesBase64":  base64.StdEncoding.EncodeToString(iBuf),
			},
		},
		"primitives": []any{
			map[string]any{"id": "a:0", "meshId": "tri", "baseColor": []any{1.0, 0.2, 0.2, 1.0}, "textureIndex": -1},
			map[string]any{"id": "a:1", "meshId": "tri", "baseColor": []any{0.2, 1.0, 0.2, 1.0}, "textureIndex": -1},
			map[string]any{"id": "a:2", "meshId": "tri", "baseColor": []any{0.2, 0.2, 1.0, 1.0}, "textureIndex": -1},
		},
		"boundsMin": []any{-1.0, -1.0, -1.0},
		"boundsMax": []any{1.0, 1.0, 1.0},
	})
	if err != nil {
		t.Fatalf("DecodeScene3DData: %v", err)
	}
	if len(scene.Meshes) != 1 || len(scene.Primitives) != 3 {
		t.Fatalf("unexpected decoded counts: meshes=%d prims=%d", len(scene.Meshes), len(scene.Primitives))
	}

	s3d := newPluginScene3D(cx)
	defer s3d.Close()
	s3d.SetScene(scene)

	sw := gpu.NewSoftwareRenderer(32, 32, gpu.FormatDepth24Plus)
	dev := sw.Device()
	s3d.OnReady(dev)
	s3d.OnResize(32, 32)
	frame := dev.BeginFrame(time.Now())
	s3d.OnFrame(frame)
	frame.Submit()
	dev.EndFrame(frame)
	sw.WaitIdle()

	s3d.mu.Lock()
	sharedCount := len(s3d.sharedMeshBufs)
	primCount := len(s3d.prims)
	sameVB := primCount == 3 && s3d.prims[0].vb == s3d.prims[1].vb && s3d.prims[1].vb == s3d.prims[2].vb
	s3d.mu.Unlock()
	if sharedCount != 1 || primCount != 3 || !sameVB {
		t.Fatalf("expected 1 shared GPU buffer reused across 3 prims, got shared=%d prims=%d sameVB=%v", sharedCount, primCount, sameVB)
	}
}

func TestGLBPreviewBinaryStreamingAndLazyWireframe(t *testing.T) {
	pluginDir := filepath.Join("..", "..", "plugins", "glb-preview")
	if _, err := os.Stat(filepath.Join(pluginDir, "plugin.wasm")); err != nil {
		t.Skipf("glb-preview plugin.wasm not built: %v", err)
	}
	tmp := t.TempDir()
	glbPath := filepath.Join(tmp, "tri.glb")
	if err := os.WriteFile(glbPath, buildTestTriangleGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	ph := plugin.NewHost(tmp)
	pl := &plugin.Plugin{
		Dir:     pluginDir,
		Enabled: true,
		Manifest: core.PluginManifest{
			ID:          "official.glb-preview",
			Name:        "GLB Preview",
			Version:     "2.0.0",
			Runtime:     "wasm",
			Main:        "plugin.wasm",
			Permissions: core.PluginPermissions{Assets: []string{"read"}},
		},
	}

	cx := nsgocore.NewRoot(nsgocore.RootOptions{})
	defer cx.Dispose()
	s3d := newPluginScene3D(cx)
	defer s3d.Close()

	var (
		streamCalls atomic.Int32
		jsonCalls   atomic.Int32
		gotScene    atomic.Pointer[plugin.Scene3DData]
	)
	sess, err := ph.StartWasmNativeSession(plugin.WasmNativeSessionOptions{
		Plugin: pl,
		Entry:  "plugin.wasm",
		Item: core.Item{
			ID:        "glb-test",
			Filename:  "tri.glb",
			Extension: "glb",
			FilePath:  glbPath,
		},
		OnScene3DScene: func(scene *plugin.Scene3DData) error {
			streamCalls.Add(1)
			gotScene.Store(scene)
			s3d.SetScene(scene)
			return nil
		},
		ExtraHostCall: func(method string, args map[string]any) (any, error) {
			if method == "scene3d.setScene" {
				jsonCalls.Add(1)
			}
			return map[string]any{"ok": true}, nil
		},
	})
	if err != nil {
		t.Fatalf("StartWasmNativeSession: %v", err)
	}
	defer sess.Close()

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) && streamCalls.Load() == 0 {
		time.Sleep(15 * time.Millisecond)
	}
	if streamCalls.Load() != 1 || jsonCalls.Load() != 0 {
		t.Fatalf("expected streaming binary upload only, got stream=%d json=%d", streamCalls.Load(), jsonCalls.Load())
	}
	sc := gotScene.Load()
	if sc == nil || len(sc.Meshes) != 1 || len(sc.Primitives) != 1 {
		t.Fatalf("unexpected streamed scene: %+v", sc)
	}
	for _, m := range sc.Meshes {
		if m.IndexFormat != plugin.Scene3DIndexUint16 {
			t.Fatalf("expected uint16 index format, got %d", m.IndexFormat)
		}
	}
	if !sc.Primitives[0].HasTransform {
		t.Fatal("expected primitive mat4 transform from streaming ABI")
	}

	memMB := float64(sess.MemoryBytes()) / (1024 * 1024)
	t.Logf("glb-preview wasm linear memory after streaming mount: %.2f MB", memMB)

	sw := gpu.NewSoftwareRenderer(32, 32, gpu.FormatDepth24Plus)
	defer sw.Close()
	dev := sw.Device()
	s3d.OnReady(dev)
	s3d.OnResize(32, 32)
	f := dev.BeginFrame(time.Now())
	s3d.OnFrame(f)
	f.Submit()
	dev.EndFrame(f)
	sw.WaitIdle()

	s3d.mu.Lock()
	if len(s3d.prims) != 1 {
		s3d.mu.Unlock()
		t.Fatalf("expected 1 uploaded prim, got %d", len(s3d.prims))
	}
	if s3d.prims[0].indexFmt != gpu.IndexUint16 {
		s3d.mu.Unlock()
		t.Fatalf("expected gpu.IndexUint16, got %v", s3d.prims[0].indexFmt)
	}
	if s3d.prims[0].wireIB != nil {
		s3d.mu.Unlock()
		t.Fatal("expected wireIB to be nil before wireframe is enabled")
	}
	if len(s3d.prims[0].rawIdx) == 0 {
		s3d.mu.Unlock()
		t.Fatal("expected compact rawIdx retained for lazy wireframe generation")
	}
	s3d.mu.Unlock()

	wireOn := true
	s3d.SetOptions(nil, &wireOn, nil)
	f = dev.BeginFrame(time.Now())
	s3d.OnFrame(f)
	f.Submit()
	dev.EndFrame(f)
	sw.WaitIdle()

	s3d.mu.Lock()
	lazyWireOK := s3d.prims[0].wireIB != nil && s3d.prims[0].wireCount == 6 && len(s3d.prims[0].rawIdx) == 0
	s3d.mu.Unlock()
	if !lazyWireOK {
		t.Fatal("expected wireIB lazily built and rawIdx released when wireframe enabled")
	}
}
