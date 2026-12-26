package nsapp

import (
	"image"
	"image/color"
	"testing"
	"time"

	"bowerbird/core"
	"bowerbird/pkg/preview"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
)

func TestPluginGPUBridgeSoftwareRender(t *testing.T) {
	cx := nsgocore.NewRoot(nsgocore.RootOptions{})
	defer cx.Dispose()

	ctrl := preview.NewController(cx, preview.Options{
		MinZoom: 0.2,
		MaxZoom: 8.0,
	})
	ctrl.ConfigureForItem(true, 8, 8)
	ctrl.SetStageSize(64, 64)

	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 220, G: 80, B: 40, A: 255})
		}
	}

	bridge := newPluginGPUBridge(cx, ctrl, nil, core.Item{ID: "gpu-item", Extension: "png"})

	bridge.frameHost.SetRGBA(img)
	if !bridge.frameHost.HasFrame() {
		t.Fatal("expected ImageFrameHost to have frame after SetRGBA")
	}
	ctrl.SetZoom(2.0)
	if got := ctrl.StateUntracked().Zoom; got != 2.0 {
		t.Fatalf("expected controller zoom 2.0, got %v", got)
	}
	bridge.frameHost.SetRGBA(img)
	if got := ctrl.StateUntracked().Zoom; got != 2.0 {
		t.Fatalf("expected recomposited SetRGBA to preserve zoom 2.0, got %v", got)
	}
	bridge.frameHost.Clear()
	if bridge.frameHost.HasFrame() {
		t.Fatal("expected ImageFrameHost to clear frame")
	}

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

	bridge.ResetViewport()
	if got := ctrl.StateUntracked().Zoom; got != 1.0 {
		t.Fatalf("expected ResetViewport to delegate to preview.Controller and restore zoom 1.0, got %v", got)
	}

	bridge.closeResources()
	bridge.mu.Lock()
	texCount := len(bridge.textures)
	bridge.mu.Unlock()
	if texCount != 0 {
		t.Fatalf("expected closeResources to clear texture handles, got %d", texCount)
	}
}
