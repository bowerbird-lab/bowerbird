package nsapp

import (
	"bytes"
	"encoding/binary"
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

	scene := &core.GLTFScene{
		MeshCount:     1,
		VertexCount:   3,
		TriangleCount: 1,
		BoundsMin:     [3]float32{-1, 0, -1},
		BoundsMax:     [3]float32{1, 2, 1},
		Primitives: []core.GLTFPrimitive{{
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

func TestRenderGLTFThumbnailAndPluginHook(t *testing.T) {
	dir := t.TempDir()
	glbPath := filepath.Join(dir, "sample.glb")
	if err := os.WriteFile(glbPath, buildTestTriangleGLB(t), 0o644); err != nil {
		t.Fatalf("write glb: %v", err)
	}

	img, err := RenderGLTFThumbnail(glbPath, plugin.Render3DThumbnailOptions{
		Width:      128,
		Height:     128,
		Background: "#262930",
	})
	if err != nil {
		t.Fatalf("RenderGLTFThumbnail: %v", err)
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

	pluginsDir := filepath.Join(dir, "plugins")
	plDir := filepath.Join(pluginsDir, "test.glb-thumb")
	if err := os.MkdirAll(plDir, 0o755); err != nil {
		t.Fatalf("mkdir plugin: %v", err)
	}
	manifest := `{"id":"test.glb-thumb","name":"GLB Thumb","version":"1.0.0","kind":"preview","main":"index.js","hooks":["thumbnail"],"extensions":["glb"],"permissions":{"assets":["read"]}}`
	if err := os.WriteFile(filepath.Join(plDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	script := `export async function thumbnail(ctx) { return host.scene3d.renderThumbnail(ctx.filePath, { width: 96, height: 96 }); }`
	if err := os.WriteFile(filepath.Join(plDir, "index.js"), []byte(script), 0o644); err != nil {
		t.Fatalf("write index.js: %v", err)
	}

	ph := plugin.NewHost(pluginsDir)
	ph.SetRender3DThumbnailFunc(RenderGLTFThumbnail)
	if !ph.CanGenerateThumbnail("glb", "model/gltf-binary") {
		t.Fatal("expected CanGenerateThumbnail to return true for glb")
	}
	out, err := ph.Thumbnail(glbPath, "glb", "model/gltf-binary")
	if err != nil {
		t.Fatalf("Host.Thumbnail: %v", err)
	}
	imgPath, _ := out["imagePath"].(string)
	if imgPath == "" {
		t.Fatalf("expected non-empty imagePath, got %+v", out)
	}
	defer os.Remove(imgPath)
	raw, err := os.ReadFile(imgPath)
	if err != nil {
		t.Fatalf("read generated thumbnail: %v", err)
	}
	decoded, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode png thumbnail: %v", err)
	}
	if decoded.Bounds().Dx() != 96 || decoded.Bounds().Dy() != 96 {
		t.Fatalf("unexpected decoded png bounds: %v", decoded.Bounds())
	}
}
