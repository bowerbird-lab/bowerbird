package preview

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func approxEq(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

func writeTestPNG(t *testing.T, dir, name string, w, h int, c color.RGBA) string {
	t.Helper()
	path := filepath.Join(dir, name)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create png: %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatalf("encode png: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close png: %v", err)
	}
	return path
}

func TestControllerHeadlessFocalZoomAndCoordinateMapping(t *testing.T) {
	ctrl := NewController(nil, Options{
		StagePadding: 16,
		FreePan:      true,
	})
	ctrl.SetStageSize(832, 632)
	ctrl.ConfigureForItem(true, 1600, 1200)

	st := ctrl.StateUntracked()
	if !approxEq(st.BaseWidth, 800, 0.5) || !approxEq(st.BaseHeight, 600, 0.5) {
		t.Fatalf("expected base size 800x600, got %vx%v", st.BaseWidth, st.BaseHeight)
	}
	if !approxEq(st.FitScale, 0.5, 1e-4) {
		t.Fatalf("expected fit scale 0.5, got %v", st.FitScale)
	}

	anchorX, anchorY := 540.0, 210.0
	cxBefore, cyBefore := st.StageToContent(anchorX, anchorY)

	ctrl.ZoomAt(2.5, anchorX, anchorY)
	stZoomed := ctrl.StateUntracked()
	if !approxEq(stZoomed.Zoom, 2.5, 1e-4) {
		t.Fatalf("expected zoom 2.5, got %v", stZoomed.Zoom)
	}
	cxAfter, cyAfter := stZoomed.StageToContent(anchorX, anchorY)
	if !approxEq(cxBefore, cxAfter, 1e-3) || !approxEq(cyBefore, cyAfter, 1e-3) {
		t.Fatalf("focal zoom shifted content point under anchor: before=(%v,%v) after=(%v,%v)", cxBefore, cyBefore, cxAfter, cyAfter)
	}

	sx, sy := stZoomed.ContentToStage(cxAfter, cyAfter)
	if !approxEq(sx, anchorX, 1e-3) || !approxEq(sy, anchorY, 1e-3) {
		t.Fatalf("ContentToStage roundtrip mismatch: got (%v,%v), want (%v,%v)", sx, sy, anchorX, anchorY)
	}

	ctrl.ZoomToActual()
	stActual := ctrl.StateUntracked()
	if !approxEq(stActual.EffectiveScale, 1.0, 1e-3) || !approxEq(stActual.Zoom, 2.0, 1e-3) {
		t.Fatalf("ZoomToActual got effective=%v zoom=%v, want 1.0 and 2.0", stActual.EffectiveScale, stActual.Zoom)
	}

	ctrl.SetZoom(12.0)
	if stMax := ctrl.StateUntracked(); !approxEq(stMax.Zoom, 8.0, 1e-4) {
		t.Fatalf("expected max zoom 8.0 (800%%), got %v", stMax.Zoom)
	}
}

func TestControllerMouseTouchpadAndKeyboardEvents(t *testing.T) {
	var navDeltas []int
	ctrl := NewController(nil, Options{
		StagePadding:   16,
		EnableSpacePan: true,
		AllowRotate:    true,
		OnNavigate:     func(d int) { navDeltas = append(navDeltas, d) },
	})
	ctrl.SetStageSize(832, 632)
	ctrl.ConfigureForItem(true, 1600, 1200)

	if !ctrl.HandleKeyDown(nsgocore.KeyEvent{Key: "right"}) {
		t.Fatal("expected right arrow to navigate when OnNavigate is provided")
	}
	if len(navDeltas) != 1 || navDeltas[0] != 1 {
		t.Fatalf("navDeltas = %v, want [1]", navDeltas)
	}

	if !ctrl.HandleKeyDown(nsgocore.KeyEvent{Key: "space"}) {
		t.Fatal("expected Space keydown consumed with EnableSpacePan=true")
	}
	if st := ctrl.StateUntracked(); !st.SpaceHeld || st.Cursor != nsgocore.CursorGrab {
		t.Fatalf("expected SpaceHeld=true and CursorGrab, got %+v", st)
	}
	ctrl.HandleKeyUp(nsgocore.KeyEvent{Key: "space"})
	if st := ctrl.StateUntracked(); st.SpaceHeld || st.Cursor != nsgocore.CursorDefault {
		t.Fatalf("expected SpaceHeld cleared on KeyUp, got %+v", st)
	}

	ctrl.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Clicks:   2,
		Position: nsgocore.Point{X: 416, Y: 316},
	})
	if st := ctrl.StateUntracked(); !approxEq(st.Zoom, 2.0, 1e-3) || !st.CanPan || st.Cursor != nsgocore.CursorGrab {
		t.Fatalf("after double click: zoom=%v canPan=%v cursor=%v", st.Zoom, st.CanPan, st.Cursor)
	}

	ctrl.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Clicks:   1,
		Position: nsgocore.Point{X: 400, Y: 300},
	})
	if !ctrl.StateUntracked().Dragging || ctrl.StateUntracked().Cursor != nsgocore.CursorGrabbing {
		t.Fatal("expected Dragging=true and CursorGrabbing on mouse down")
	}
	ctrl.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: 460, Y: 340},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	if st := ctrl.StateUntracked(); !approxEq(st.OffsetX, 60, 1e-3) || !approxEq(st.OffsetY, 40, 1e-3) {
		t.Fatalf("after mouse drag: offset=(%v,%v), want (60,40)", st.OffsetX, st.OffsetY)
	}
	ctrl.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Clicks:   1,
		Position: nsgocore.Point{X: 460, Y: 340},
	})
	if ctrl.StateUntracked().Dragging {
		t.Fatal("expected Dragging=false on mouse up")
	}

	ctrl.HandleWheel(nsgocore.WheelEvent{
		Touchpad: true,
		Phase:    nsgocore.GestureChanged,
		Position: nsgocore.Point{X: 416, Y: 316},
		Delta:    nsgocore.Point{X: -25, Y: 15},
	})
	if st := ctrl.StateUntracked(); !approxEq(st.OffsetX, 35, 1e-3) || !approxEq(st.OffsetY, 55, 1e-3) {
		t.Fatalf("after touchpad pan: offset=(%v,%v), want (35,55)", st.OffsetX, st.OffsetY)
	}

	zoomBeforeWheel := ctrl.StateUntracked().Zoom
	ctrl.HandleWheel(nsgocore.WheelEvent{
		Touchpad: false,
		Phase:    nsgocore.GestureChanged,
		Position: nsgocore.Point{X: 416, Y: 316},
		Delta:    nsgocore.Point{Y: 40},
	})
	if ctrl.StateUntracked().Zoom <= zoomBeforeWheel {
		t.Fatalf("expected mouse wheel up to zoom in: before=%v after=%v", zoomBeforeWheel, ctrl.StateUntracked().Zoom)
	}

	baseZoom := ctrl.StateUntracked().Zoom
	ctrl.HandlePinch(nsgocore.GestureEvent{Phase: nsgocore.GestureBegan, Value: 1, Position: nsgocore.Point{X: 416, Y: 316}})
	ctrl.HandlePinch(nsgocore.GestureEvent{Phase: nsgocore.GestureChanged, Value: 1.5, Position: nsgocore.Point{X: 416, Y: 316}})
	if !ctrl.StateUntracked().Pinching || !approxEq(ctrl.StateUntracked().Zoom, math.Min(DefaultMaxZoom, baseZoom*1.5), 1e-3) {
		t.Fatalf("unexpected pinch state: %+v (base=%v)", ctrl.StateUntracked(), baseZoom)
	}
	ctrl.HandlePinch(nsgocore.GestureEvent{Phase: nsgocore.GestureEnded, Value: 1.5, Position: nsgocore.Point{X: 416, Y: 316}})
	if ctrl.StateUntracked().Pinching {
		t.Fatal("expected Pinching=false on GestureEnded")
	}

	ctrl.HandleRotation(nsgocore.GestureEvent{Phase: nsgocore.GestureBegan, Value: 0})
	ctrl.HandleRotation(nsgocore.GestureEvent{Phase: nsgocore.GestureChanged, Value: 0.5})
	if !approxEq(ctrl.StateUntracked().Rotation, 0.5, 1e-4) {
		t.Fatalf("expected rotation 0.5 rad, got %v", ctrl.StateUntracked().Rotation)
	}

	navBefore := len(navDeltas)
	beforePanX := ctrl.StateUntracked().OffsetX
	if !ctrl.HandleKeyDown(nsgocore.KeyEvent{Key: "left"}) {
		t.Fatal("expected left arrow consumed for panning while zoomed")
	}
	if len(navDeltas) != navBefore || ctrl.StateUntracked().OffsetX <= beforePanX {
		t.Fatalf("expected left arrow to pan right without navigating: nav=%v offsetX=%v->%v", navDeltas, beforePanX, ctrl.StateUntracked().OffsetX)
	}

	if !ctrl.HandleKeyDown(nsgocore.KeyEvent{Key: "0"}) {
		t.Fatal("expected '0' key consumed to reset")
	}
	if st := ctrl.StateUntracked(); !approxEq(st.Zoom, 1.0, 1e-4) || st.OffsetX != 0 || st.OffsetY != 0 || st.Rotation != 0 {
		t.Fatalf("expected full reset after '0', got %+v", st)
	}
}

func TestRenderlessLayerDrivesRenderingAndSiblingOverlays(t *testing.T) {
	dir := t.TempDir()
	pngPath := writeTestPNG(t, dir, "sample.png", 400, 200, color.RGBA{R: 80, G: 160, B: 240, A: 255})

	var ctrl *Controller
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		ctrl = NewController(cx, Options{
			EnableSpacePan: true,
			AutoFocus:      true,
		})
		return Render(cx, Spec{
			TestID:     "preview-stage",
			Controller: ctrl,
			SyncMode:   true,
			Item: Item{
				ID:       "img-1",
				Name:     "sample.png",
				Kind:     KindImage,
				FilePath: pngPath,
				Width:    400,
				Height:   200,
			},
			OverlayLayers: func(_ *nsgocore.Scope, vp func() ViewportState) []nsgocore.Node {
				return []nsgocore.Node{
					nsgocore.View{
						TestID:        "layer-hud",
						PointerEvents: nsgocore.PointerEventsNone,
						StyleFunc: func() nsgocore.Style {
							r := vp().ImageRect()
							return nsgocore.Style{
								Position: nsgocore.Absolute,
								Left:     nsgocore.Pt(r.Origin.X),
								Top:      nsgocore.Pt(r.Origin.Y),
								Width:    nsgocore.Pt(r.Size.Width),
								Height:   nsgocore.Pt(r.Size.Height),
							}
						},
					},
				}
			},
		})
	}, nsgotest.Size(832, 632), nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}))

	imgBefore := app.Find("id:preview-image").Bounds()
	hudBefore := app.Find("id:layer-hud").Bounds()
	if imgBefore != hudBefore {
		t.Fatalf("expected sibling overlay layer to match image bounds: img=%+v hud=%+v", imgBefore, hudBefore)
	}

	app.Pinch("id:preview-stage", 1.0, 2.0)
	app.Settle()
	imgPinched := app.Find("id:preview-image").Bounds()
	hudPinched := app.Find("id:layer-hud").Bounds()
	if imgPinched.Size.Width <= imgBefore.Size.Width {
		t.Fatalf("expected pinch to enlarge preview-image: before=%+v after=%+v", imgBefore, imgPinched)
	}
	if imgPinched != hudPinched {
		t.Fatalf("expected sibling overlay layer to track pinched bounds: img=%+v hud=%+v", imgPinched, hudPinched)
	}

	app.TouchpadScroll("id:preview-stage", nsgocore.Point{}, nsgocore.Point{X: 30, Y: -20})
	app.Settle()
	imgPanned := app.Find("id:preview-image").Bounds()
	if !approxEq(float64(imgPanned.Origin.X-imgPinched.Origin.X), 30, 1.0) ||
		!approxEq(float64(imgPanned.Origin.Y-imgPinched.Origin.Y), -20, 1.0) {
		t.Fatalf("expected touchpad scroll to pan image by (30,-20): before=%+v after=%+v", imgPinched.Origin, imgPanned.Origin)
	}

	zoomBeforeWheel := ctrl.StateUntracked().Zoom
	app.Wheel("id:preview-stage", nsgocore.Point{Y: 40}, nsgocore.Modifiers{})
	app.Settle()
	if ctrl.StateUntracked().Zoom <= zoomBeforeWheel {
		t.Fatalf("expected mouse wheel to zoom in: before=%v after=%v", zoomBeforeWheel, ctrl.StateUntracked().Zoom)
	}

	beforeDragOrigin := app.Find("id:preview-image").Bounds().Origin
	app.Drag("id:preview-stage", nsgocore.Point{X: -40, Y: 25})
	app.Settle()
	afterDragOrigin := app.Find("id:preview-image").Bounds().Origin
	if !approxEq(float64(afterDragOrigin.X-beforeDragOrigin.X), -40, 2.0) ||
		!approxEq(float64(afterDragOrigin.Y-beforeDragOrigin.Y), 25, 2.0) {
		t.Fatalf("expected drag to pan image by (-40,25): before=%+v after=%+v", beforeDragOrigin, afterDragOrigin)
	}

	app.Focus("id:preview-stage")
	app.KeyDown("0")
	app.Settle()
	if !approxEq(ctrl.StateUntracked().Zoom, 1.0, 1e-3) || ctrl.StateUntracked().OffsetX != 0 {
		t.Fatalf("expected '0' key to reset viewport: %+v", ctrl.StateUntracked())
	}
}

func TestRenderRasterDocumentFallbackAndWebView(t *testing.T) {
	dir := t.TempDir()
	docPath := filepath.Join(dir, "notes.md")
	if err := os.WriteFile(docPath, []byte("# Title\nHello preview"), 0o644); err != nil {
		t.Fatalf("write md: %v", err)
	}

	rasterApp := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		return Render(cx, Spec{
			SyncMode: true,
			Item: Item{
				ID:       "psd-1",
				Name:     "layer.psd",
				Kind:     KindRaster,
				FilePath: filepath.Join(dir, "layer.psd"),
			},
			DecodePixels: func(string) (*image.RGBA, int, int, error) {
				return image.NewRGBA(image.Rect(0, 0, 120, 60)), 120, 60, nil
			},
		})
	}, nsgotest.Size(800, 600))
	if sz := rasterApp.Find("id:preview-image").Bounds().Size; sz.Width <= 0 || sz.Height <= 0 {
		t.Fatalf("expected positive raster preview-image bounds, got %+v", sz)
	}

	docApp := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		return Render(cx, Spec{
			SyncMode: true,
			Item: Item{
				ID:       "doc-1",
				Name:     "notes.md",
				Kind:     KindDocument,
				FilePath: docPath,
			},
		})
	}, nsgotest.Size(800, 600))
	docApp.Find("id:preview-document")
	docApp.Find("text:# Title\nHello preview")

	var openedID string
	fbApp := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		return Render(cx, Spec{
			SyncMode: true,
			Item: Item{
				ID:        "bin-1",
				Name:      "archive.bin",
				Extension: "bin",
				Size:      2048,
				Kind:      KindFallback,
			},
			Labels: Labels{OpenWithDefault: "Open External"},
			OnOpenExternal: func(it Item) {
				openedID = it.ID
			},
		})
	}, nsgotest.Size(800, 600))
	fbApp.Find("id:preview-file-fallback")
	fbApp.Press("text:Open External")
	if openedID != "bin-1" {
		t.Fatalf("openedID = %q, want bin-1", openedID)
	}

	wvApp := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		return Render(cx, Spec{
			SyncMode: true,
			Item: Item{
				ID:   "svg-1",
				Name: "vector.svg",
				Kind: KindWebView,
				WebView: &WebViewConfig{
					URL:       "bowerplugin://localhost/view.html",
					Scheme:    "bowerplugin",
					Incognito: true,
					SchemeHandler: func(r *nsgocore.WebSchemeRequest) *nsgocore.WebSchemeResponse {
						if strings.HasSuffix(r.URL, "/view.html") {
							return &nsgocore.WebSchemeResponse{Status: 200, Body: []byte("ok")}
						}
						return &nsgocore.WebSchemeResponse{Status: 404}
					},
				},
			},
		})
	}, nsgotest.Size(800, 600))
	wv := wvApp.Find("id:preview-plugin-webview")
	if wv.Web.SchemeHandlers["bowerplugin"] == nil {
		t.Fatal("expected bowerplugin scheme handler registered")
	}
}

func TestControllerPageNavigationAndZoomPanPrecedence(t *testing.T) {
	var pageDeltas []int
	ctrl := NewController(nil, Options{
		OnPageNavigate: func(delta int) bool {
			pageDeltas = append(pageDeltas, delta)
			return true
		},
	})
	ctrl.SetStageSize(800, 600)
	ctrl.ConfigureForItem(true, 400, 300)

	if !ctrl.HandleKeyDown(nsgocore.KeyEvent{Key: "Down"}) {
		t.Fatal("expected Down to be consumed by OnPageNavigate at 1x zoom")
	}
	if !ctrl.HandleKeyDown(nsgocore.KeyEvent{Key: "Up"}) {
		t.Fatal("expected Up to be consumed by OnPageNavigate at 1x zoom")
	}
	if len(pageDeltas) != 2 || pageDeltas[0] != 1 || pageDeltas[1] != -1 {
		t.Fatalf("pageDeltas = %v, want [1 -1]", pageDeltas)
	}

	ctrl.SetZoom(4.0)
	if !ctrl.HandleKeyDown(nsgocore.KeyEvent{Key: "Down"}) {
		t.Fatal("expected Down to be consumed for panning when zoomed")
	}
	if len(pageDeltas) != 2 {
		t.Fatalf("expected OnPageNavigate not to fire while zoomed, got %v", pageDeltas)
	}
	if ctrl.StateUntracked().OffsetY >= 0 {
		t.Fatalf("expected vertical pan offset < 0 after Down, got %v", ctrl.StateUntracked().OffsetY)
	}
}

func TestVideoPreviewFitsAspectWithoutBlackBackground(t *testing.T) {
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		return Render(cx, Spec{
			Item: Item{
				ID:       "vid-1",
				Kind:     KindVideo,
				FilePath: "/tmp/demo.mp4",
				Width:    600,
				Height:   1200,
			},
		})
	}, nsgotest.Size(800, 600))
	v := app.Find("id:preview-video")
	if v.Style.Background != nsgocore.Transparent {
		t.Fatalf("expected transparent video background, got %v", v.Style.Background)
	}
	b := v.Bounds()
	if b.Size.Width >= 700 {
		t.Fatalf("expected portrait video to fit aspect ratio instead of spanning stage width, got %.1fx%.1f", b.Size.Width, b.Size.Height)
	}
}

func TestControllerTouchTapDoubleTapAndSwipeNav(t *testing.T) {
	var taps int
	var navDeltas []int
	ctrl := NewController(nil, Options{
		StagePadding:   -1,
		EnableSwipeNav: true,
		OnTap:          func(nsgocore.PressEvent) { taps++ },
		OnNavigate:     func(delta int) { navDeltas = append(navDeltas, delta) },
	})
	ctrl.SetStageSize(390, 844)
	ctrl.ConfigureForItem(true, 1200, 900)

	ctrl.HandlePress(nsgocore.PressEvent{Position: nsgocore.Point{X: 195, Y: 422}})
	if taps != 1 {
		t.Fatalf("expected first tap to trigger OnTap, got %d", taps)
	}
	ctrl.HandlePress(nsgocore.PressEvent{Position: nsgocore.Point{X: 196, Y: 423}})
	if taps != 1 {
		t.Fatalf("expected quick second tap to zoom instead of calling OnTap again, got taps=%d", taps)
	}
	if st := ctrl.StateUntracked(); !approxEq(st.Zoom, 2.0, 1e-3) {
		t.Fatalf("expected double tap to zoom to 2.0, got %v", st.Zoom)
	}

	ctrl.HandlePan(nsgocore.PanEvent{Phase: nsgocore.GestureBegan, Translation: nsgocore.Point{X: 0, Y: 0}})
	ctrl.HandlePan(nsgocore.PanEvent{Phase: nsgocore.GestureChanged, Translation: nsgocore.Point{X: -90, Y: 5}})
	ctrl.HandlePan(nsgocore.PanEvent{Phase: nsgocore.GestureEnded, Translation: nsgocore.Point{X: -90, Y: 5}})
	if len(navDeltas) != 0 {
		t.Fatalf("expected pan while zoomed not to trigger swipe navigation, got %v", navDeltas)
	}
	if ctrl.StateUntracked().OffsetX >= 0 {
		t.Fatalf("expected pan while zoomed to move OffsetX negative, got %v", ctrl.StateUntracked().OffsetX)
	}

	ctrl.Reset()
	ctrl.HandlePan(nsgocore.PanEvent{Phase: nsgocore.GestureBegan, Translation: nsgocore.Point{X: 0, Y: 0}})
	ctrl.HandlePan(nsgocore.PanEvent{Phase: nsgocore.GestureChanged, Translation: nsgocore.Point{X: -95, Y: 8}})
	ctrl.HandlePan(nsgocore.PanEvent{Phase: nsgocore.GestureEnded, Translation: nsgocore.Point{X: -95, Y: 8}})
	ctrl.HandlePan(nsgocore.PanEvent{Phase: nsgocore.GestureBegan, Translation: nsgocore.Point{X: 0, Y: 0}})
	ctrl.HandlePan(nsgocore.PanEvent{Phase: nsgocore.GestureChanged, Translation: nsgocore.Point{X: 95, Y: 4}})
	ctrl.HandlePan(nsgocore.PanEvent{Phase: nsgocore.GestureEnded, Translation: nsgocore.Point{X: 95, Y: 4}})
	if len(navDeltas) != 2 || navDeltas[0] != 1 || navDeltas[1] != -1 {
		t.Fatalf("expected left/right swipes at 1x zoom to navigate [+1, -1], got %v", navDeltas)
	}
}
