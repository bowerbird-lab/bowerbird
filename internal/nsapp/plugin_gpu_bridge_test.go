package nsapp

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"

	"bowerbird/core"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
)

func TestPluginGPUBridgeSoftwareRender(t *testing.T) {
	cx := nsgocore.NewRoot(nsgocore.RootOptions{})
	defer cx.Dispose()

	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 220, G: 80, B: 40, A: 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}

	bridge := newPluginGPUBridge(cx, core.Item{ID: "gpu-item", Extension: "png"}, true)
	sw := gpu.NewSoftwareRenderer(64, 64, gpu.FormatUndefined)
	dev := sw.Device()
	bridge.OnReady(dev)
	bridge.OnResize(64, 64)

	texHandle := bridge.queueTextureFromRGBA(img, true)
	bridge.mu.Lock()
	bridge.stage = &pluginGPUStage{
		Width:        8,
		Height:       8,
		Checkerboard: true,
		Layers: []pluginGPUStageLayer{{
			Texture: texHandle,
			X:       0,
			Y:       0,
			Width:   8,
			Height:  8,
			Opacity: 1,
			Visible: true,
			Blend:   "normal",
		}},
	}
	bridge.dirty = true
	bridge.mu.Unlock()

	frame := dev.BeginFrame(time.Now())
	bridge.OnFrame(frame)
	frame.Submit()
	dev.EndFrame(frame)
	sw.WaitIdle()

	bridge.HandleWheel(nsgocore.WheelEvent{
		Delta:     nsgocore.Point{X: 0, Y: -120},
		Modifiers: nsgocore.Modifiers{Control: true},
	})
	bridge.mu.Lock()
	zoomed := bridge.zoom
	bridge.mu.Unlock()
	if zoomed <= 1.0 {
		t.Fatalf("expected wheel zoom to increase zoom above 1.0, got %v", zoomed)
	}

	bridge.ResetViewport()
	bridge.mu.Lock()
	resetZoom := bridge.zoom
	bridge.mu.Unlock()
	if resetZoom != 1.0 {
		t.Fatalf("expected ResetViewport to restore zoom 1.0, got %v", resetZoom)
	}

	bridge.closeResources()
	bridge.mu.Lock()
	texCount := len(bridge.textures)
	bridge.mu.Unlock()
	if texCount != 0 {
		t.Fatalf("expected closeResources to clear texture handles, got %d", texCount)
	}
}
