package nsapp

import (
	"testing"
	"time"

	"bowerbird/core"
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
