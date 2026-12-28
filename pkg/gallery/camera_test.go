package gallery

import (
	"math"
	"testing"
)

func TestCamera2DRoundtripAndCursorAnchorZoom(t *testing.T) {
	cam := newCamera2D()
	cam.setViewport(1000, 800)
	cam.setMode(cameraModeFreeform)
	cam.JumpTo(-250, -120)
	cam.zoom = 1.25

	wx, wy := cam.ScreenToWorld(340, 220)
	sx, sy := cam.WorldToScreen(wx, wy)
	if math.Abs(sx-340) > 1e-6 || math.Abs(sy-220) > 1e-6 {
		t.Fatalf("roundtrip mismatch: got (%.4f, %.4f), want (340, 220)", sx, sy)
	}

	cam.ZoomAroundScreen(2.0, 340, 220, true)
	wx2, wy2 := cam.ScreenToWorld(340, 220)
	if math.Abs(wx2-wx) > 1e-4 || math.Abs(wy2-wy) > 1e-4 {
		t.Fatalf("immediate zoom drifted anchor: got (%.4f, %.4f), want (%.4f, %.4f)", wx2, wy2, wx, wy)
	}

	cam.ZoomAroundScreen(0.5, 340, 220, false)
	prevZoom := cam.zoom
	for range 120 {
		still := cam.step(1.0 / 60.0)
		if cam.zoom > prevZoom+1e-6 || cam.zoom < cam.targetZoom-1e-6 {
			t.Fatalf("expected monotonic exponential zoom out without overshoot: prev=%v cur=%v target=%v", prevZoom, cam.zoom, cam.targetZoom)
		}
		prevZoom = cam.zoom
		if !still {
			break
		}
	}
	wx3, wy3 := cam.ScreenToWorld(340, 220)
	if math.Abs(wx3-wx) > 1e-2 || math.Abs(wy3-wy) > 1e-2 {
		t.Fatalf("smooth zoom drifted anchor: got (%.4f, %.4f), want (%.4f, %.4f)", wx3, wy3, wx, wy)
	}

	cam.zoom = 1.0
	cam.targetZoom = 1.0
	cam.ZoomAroundScreen(2.0, 340, 220, false)
	if !cam.step(0.05) || cam.zoom <= 1.0 || cam.zoom > 2.0 {
		t.Fatalf("expected stable large-dt zoom step in (1, 2], got zoom=%v active=%v", cam.zoom, cam.zoomActive)
	}
}

func TestCamera2DVerticalRubberBandAndSpringBack(t *testing.T) {
	cam := newCamera2D()
	cam.setViewport(800, 600)
	cam.setContentHeight(2000)
	cam.setMode(cameraModeVertical)

	cam.PanByScreenDelta(0, 240, true)
	if cam.y >= 0 || cam.y <= -240 {
		t.Fatalf("expected rubber-band overscroll between -240 and 0, got %v", cam.y)
	}
	cam.SetDragging(false)
	for range 120 {
		if !cam.step(1.0 / 60.0) {
			break
		}
	}
	if math.Abs(cam.y) > 0.5 {
		t.Fatalf("expected spring back to 0, got %v", cam.y)
	}
}

func TestCamera2DFreeformFlingAndNegativePan(t *testing.T) {
	cam := newCamera2D()
	cam.setViewport(800, 600)
	cam.setMode(cameraModeFreeform)

	cam.PanByScreenDelta(300, 200, true)
	if cam.x >= 0 || cam.y >= 0 {
		t.Fatalf("expected negative world coordinates, got (%.2f, %.2f)", cam.x, cam.y)
	}
	prevX, prevY := cam.x, cam.y
	cam.StartFling(600, 300)
	moved := false
	for range 120 {
		if cam.step(1.0 / 60.0) {
			moved = true
		} else {
			break
		}
	}
	if !moved || cam.x >= prevX || cam.y >= prevY {
		t.Fatalf("expected fling to continue panning negatively: prev=(%.2f,%.2f) cur=(%.2f,%.2f)", prevX, prevY, cam.x, cam.y)
	}
}

func TestCamera2DFitWorldBounds(t *testing.T) {
	cam := newCamera2D()
	cam.setViewport(1000, 600)
	cam.setMode(cameraModeFreeform)
	cam.FitWorldBounds(-500, -300, 500, 300, 50, false)
	sx0, sy0 := cam.WorldToScreen(-500, -300)
	sx1, sy1 := cam.WorldToScreen(500, 300)
	if sx0 < 0 || sy0 < 0 || sx1 > 1000 || sy1 > 600 {
		t.Fatalf("fitted bounds outside viewport: (%.1f,%.1f)-(%.1f,%.1f)", sx0, sy0, sx1, sy1)
	}

	cam.FitWorldBounds(-25000, -25000, 25000, 25000, 50, false)
	if cam.zoom != cameraMinZoom {
		t.Fatalf("expected huge bounds clamped to cameraMinZoom=%v, got %v", cameraMinZoom, cam.zoom)
	}
	cam.ZoomAroundScreen(0.01, 500, 300, true)
	if cam.zoom != cameraMinZoom {
		t.Fatalf("expected zoom out clamped to cameraMinZoom=%v, got %v", cameraMinZoom, cam.zoom)
	}
}

func TestCamera2DDampedEaseAndLookAhead(t *testing.T) {
	cam := newCamera2D()
	cam.setViewport(800, 600)
	cam.setContentHeight(3000)
	cam.setMode(cameraModeVertical)

	cam.PanByScreenDelta(0, -300, false)
	if cam.y <= 0 || cam.y >= 300 {
		t.Fatalf("expected damped pan to move partially immediately (0 < y < 300), got %v", cam.y)
	}
	_, _, _, laMaxY, active := cam.LookAheadWorldRect(120)
	if !active || laMaxY <= cam.y+cam.vpH {
		t.Fatalf("expected look-ahead active downward, got active=%v laMaxY=%v cam.y=%v", active, laMaxY, cam.y)
	}
	for range 120 {
		if !cam.step(1.0 / 60.0) {
			break
		}
	}
	if math.Abs(cam.y-300) > 0.5 {
		t.Fatalf("expected damped pan to converge to 300, got %v", cam.y)
	}
	if _, _, _, _, activeAfter := cam.LookAheadWorldRect(120); activeAfter {
		t.Fatalf("expected look-ahead inactive once settled")
	}

	cam.setMode(cameraModeFreeform)
	cam.FitWorldBounds(-400, -300, 400, 300, 40, true)
	if !cam.fitAnimating {
		t.Fatalf("expected animated FitWorldBounds to set fitAnimating")
	}
	if !cam.step(1.0 / 60.0) {
		t.Fatalf("expected fit animation to advance")
	}
	cam.PanByScreenDelta(20, 10, true)
	if cam.fitAnimating {
		t.Fatalf("expected user pan to cancel fit animation")
	}
}

func TestCamera2DFocusWorldRect(t *testing.T) {
	cam := newCamera2D()
	cam.setViewport(1000, 800)
	cam.setMode(cameraModeFreeform)
	cam.smoothEnabled = true

	cam.FocusWorldRect(1200, -500, 300, 220, false)
	if cam.zoom < 0.85 || cam.zoom > 1.35 {
		t.Fatalf("expected focus zoom clamped to [0.85, 1.35], got %v", cam.zoom)
	}
	sx, sy := cam.WorldToScreen(1200+150, -500+110)
	if math.Abs(sx-500) > 0.5 || math.Abs(sy-400) > 0.5 {
		t.Fatalf("expected card centered at (500,400), got (%.2f,%.2f)", sx, sy)
	}

	cam.FocusWorldRect(-800, 900, 1200, 900, true)
	if !cam.fitAnimating {
		t.Fatalf("expected animated FocusWorldRect to set fitAnimating")
	}
	for range 120 {
		if !cam.step(1.0 / 60.0) {
			break
		}
	}
	if cam.zoom < 0.85 || cam.zoom > 1.35 {
		t.Fatalf("expected large card focus zoom clamped to >=0.85, got %v", cam.zoom)
	}
	sx, sy = cam.WorldToScreen(-800+600, 900+450)
	if math.Abs(sx-500) > 1.0 || math.Abs(sy-400) > 1.0 {
		t.Fatalf("expected animated focus centered at (500,400), got (%.2f,%.2f)", sx, sy)
	}
}
