package nsapp

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
	"github.com/nsgo-dev/nsgo/ui"
)

type drawPendingText struct {
	NormX float64
	NormY float64
}

type DrawModalEngine struct {
	ws     *Workspace
	parent *CanvasEngine
	nodeID string
	ref    *nsgocore.Ref

	toolSig        *nsgocore.Signal[string]
	brushColorSig  *nsgocore.Signal[string]
	brushWidthSig  *nsgocore.Signal[float64]
	cursorSig      *nsgocore.Signal[nsgocore.Cursor]
	overlayRevSig  *nsgocore.Signal[uint64]
	pendingTextSig *nsgocore.Signal[*drawPendingText]
	textDraftSig   *nsgocore.Signal[string]

	tool       string
	brushColor string
	brushWidth float64

	camera    core.CanvasCamera
	viewportW float64
	viewportH float64
	fitted    bool

	strokes       []strokeEntry
	strokesRev    uint64
	liveStream    *liveStrokeStream
	arrowStart    *core.CanvasStrokePoint
	undoStack     [][]strokeEntry
	redoStack     [][]strokeEntry
	eraseSnapshot []strokeEntry
	eraseChanged  bool

	mode            canvasInteractionMode
	activeButton    nsgocore.MouseButton
	spaceHeld       bool
	pinchActive     bool
	pinchBaseZoom   float64
	dragStartScreen nsgocore.Point
	dragStartCamX   float64
	dragStartCamY   float64
	lastErasePos    nsgocore.Point
	hasLastErasePos bool
	smoother        *strokeSmoother
	strokeStartTime time.Time
	cursorPt        nsgocore.Point
	hasCursor       bool

	renderGen atomic.Uint64
}

func NewDrawModalEngine(cx *nsgocore.Scope, ws *Workspace, parent *CanvasEngine, nodeID string) *DrawModalEngine {
	ensureStylusMonitor()
	initialColor := parent.brushColor
	if initialColor == "" {
		initialColor = defaultBrushColor
	}
	initialWidth := parent.brushWidth
	if initialWidth <= 0 {
		initialWidth = defaultBrushWidth
	}
	var initialStrokes []strokeEntry
	for _, ent := range parent.strokes {
		if ent.stroke.TargetItemID == nodeID {
			initialStrokes = append(initialStrokes, ent)
		}
	}
	s := &DrawModalEngine{
		ws:             ws,
		parent:         parent,
		nodeID:         nodeID,
		ref:            &nsgocore.Ref{},
		toolSig:        nsgocore.NewSignal(cx, canvasToolBrush),
		brushColorSig:  nsgocore.NewSignal(cx, initialColor),
		brushWidthSig:  nsgocore.NewSignal(cx, initialWidth),
		cursorSig:      nsgocore.NewSignal(cx, nsgocore.CursorCrosshair),
		overlayRevSig:  nsgocore.NewSignal(cx, uint64(1)),
		pendingTextSig: nsgocore.NewSignal[*drawPendingText](cx, nil),
		textDraftSig:   nsgocore.NewSignal(cx, ""),
		tool:           canvasToolBrush,
		brushColor:     initialColor,
		brushWidth:     initialWidth,
		camera:         core.CanvasCamera{Zoom: 1.0},
		viewportW:      900,
		viewportH:      640,
		strokes:        initialStrokes,
		strokesRev:     1,
	}
	s.renderGen.Add(1)
	return s
}

func (s *DrawModalEngine) RenderMode() CanvasRenderMode { return CanvasRenderModeFocusedDraw }
func (s *DrawModalEngine) RenderGen() uint64            { return s.renderGen.Load() }
func (s *DrawModalEngine) ViewportSize() (float64, float64) {
	return s.viewportW, s.viewportH
}
func (s *DrawModalEngine) Camera() core.CanvasCamera  { return s.camera }
func (s *DrawModalEngine) Nodes() []core.CanvasNode   { return nil }
func (s *DrawModalEngine) Groups() []core.CanvasGroup { return nil }
func (s *DrawModalEngine) NodeByID(string) (core.CanvasNode, bool) {
	return s.FocusedNode()
}
func (s *DrawModalEngine) Edges() []core.CanvasEdge      { return nil }
func (s *DrawModalEngine) StrokeEntries() []strokeEntry  { return s.strokes }
func (s *DrawModalEngine) StrokesState() (uint64, bool)  { return s.strokesRev, false }
func (s *DrawModalEngine) LiveStream() *liveStrokeStream { return s.liveStream }
func (s *DrawModalEngine) SelectionState() ([]string, string) {
	return nil, ""
}
func (s *DrawModalEngine) OverlayInteractionState() (string, string, canvasPortHit, canvasResizeHandle, *canvasMarqueeRect, *canvasLiveLink, *canvasPendingLinkMenu) {
	return s.tool, "", canvasPortHit{}, resizeHandleNone, nil, nil, nil
}
func (s *DrawModalEngine) BrushLinkTarget() (string, string) {
	return "", ""
}
func (s *DrawModalEngine) BrushCursorState() (bool, nsgocore.Point, string, float64, string) {
	return s.hasCursor, s.cursorPt, s.brushColor, s.brushWidth, s.tool
}
func (s *DrawModalEngine) FocusedNode() (core.CanvasNode, bool) {
	return s.parent.NodeByID(s.nodeID)
}

func (s *DrawModalEngine) bumpOverlay() {
	s.overlayRevSig.Set(s.overlayRevSig.GetUntracked() + 1)
}

func (s *DrawModalEngine) nextPinIndex() int {
	maxIdx := 0
	for _, ent := range s.strokes {
		if ent.stroke.Tool == core.CanvasStrokeToolPin && ent.stroke.Index > maxIdx {
			maxIdx = ent.stroke.Index
		}
	}
	return maxIdx + 1
}

func (s *DrawModalEngine) fitToViewport() {
	n, ok := s.FocusedNode()
	if !ok || n.W <= 0 || n.H <= 0 || s.viewportW < 40 || s.viewportH < 40 {
		return
	}
	padX := 80.0
	topReserve := 64.0
	bottomReserve := 168.0
	availW := max(120.0, s.viewportW-padX*2)
	availH := max(120.0, s.viewportH-topReserve-bottomReserve)
	z := min(availW/n.W, availH/n.H)
	z = max(0.15, min(6.0, z))
	centerY := topReserve + availH*0.5
	s.camera = core.CanvasCamera{
		X:    n.W*0.5 - (s.viewportW*0.5)/z,
		Y:    n.H*0.5 - centerY/z,
		Zoom: z,
	}
	s.fitted = true
	s.renderGen.Add(1)
	s.bumpOverlay()
}

func (s *DrawModalEngine) screenToNodeLocal(sx, sy float64) (float64, float64) {
	return sx/s.camera.Zoom + s.camera.X, sy/s.camera.Zoom + s.camera.Y
}

func (s *DrawModalEngine) NodeRectOnScreen(n core.CanvasNode) (x, y, w, h float64) {
	return (0 - s.camera.X) * s.camera.Zoom, (0 - s.camera.Y) * s.camera.Zoom, n.W * s.camera.Zoom, n.H * s.camera.Zoom
}

func (s *DrawModalEngine) syncBackToCanvas() {
	out := make([]core.CanvasStroke, len(s.strokes))
	for i := range s.strokes {
		out[i] = s.strokes[i].stroke
	}
	s.parent.ReplaceNodeStrokes(s.nodeID, out)
}

func (s *DrawModalEngine) pushUndo(snap []strokeEntry) {
	s.undoStack = append(s.undoStack, slices.Clone(snap))
	if len(s.undoStack) > 50 {
		s.undoStack = s.undoStack[len(s.undoStack)-50:]
	}
	s.redoStack = nil
}

func (s *DrawModalEngine) Undo() {
	s.finishInteraction()
	if len(s.undoStack) == 0 {
		return
	}
	prev := s.undoStack[len(s.undoStack)-1]
	s.undoStack = s.undoStack[:len(s.undoStack)-1]
	s.redoStack = append(s.redoStack, slices.Clone(s.strokes))
	s.strokes = prev
	s.strokesRev++
	s.renderGen.Add(1)
	s.bumpOverlay()
	s.syncBackToCanvas()
}

func (s *DrawModalEngine) Redo() {
	s.finishInteraction()
	if len(s.redoStack) == 0 {
		return
	}
	next := s.redoStack[len(s.redoStack)-1]
	s.redoStack = s.redoStack[:len(s.redoStack)-1]
	s.undoStack = append(s.undoStack, slices.Clone(s.strokes))
	s.strokes = next
	s.strokesRev++
	s.renderGen.Add(1)
	s.bumpOverlay()
	s.syncBackToCanvas()
}

func (s *DrawModalEngine) ClearAll() {
	s.finishInteraction()
	s.pendingTextSig.Set(nil)
	s.textDraftSig.Set("")
	if len(s.strokes) == 0 {
		return
	}
	s.pushUndo(s.strokes)
	s.strokes = nil
	s.strokesRev++
	s.renderGen.Add(1)
	s.bumpOverlay()
	s.syncBackToCanvas()
}

func (s *DrawModalEngine) CommitPendingText() {
	pt := s.pendingTextSig.GetUntracked()
	txt := strings.TrimSpace(s.textDraftSig.GetUntracked())
	s.pendingTextSig.Set(nil)
	s.textDraftSig.Set("")
	if pt == nil || txt == "" {
		return
	}
	s.pushUndo(s.strokes)
	sk := core.CanvasStroke{
		ID:           fmt.Sprintf("txt_%d", time.Now().UnixNano()),
		Tool:         core.CanvasStrokeToolText,
		Color:        s.brushColor,
		Width:        s.brushWidth,
		Opacity:      1,
		TargetItemID: s.nodeID,
		Text:         txt,
		Points:       []core.CanvasStrokePoint{{X: pt.NormX, Y: pt.NormY}},
		CreatedAt:    time.Now().UnixMilli(),
	}
	s.strokes = append(s.strokes, newStrokeEntry(sk))
	s.strokesRev++
	s.renderGen.Add(1)
	s.bumpOverlay()
	s.syncBackToCanvas()
}

func (s *DrawModalEngine) SetTool(t string) {
	s.finishInteraction()
	if t != canvasToolText {
		s.pendingTextSig.Set(nil)
		s.textDraftSig.Set("")
	}
	s.tool = t
	s.toolSig.Set(t)
	if t != canvasToolBrush && t != canvasToolEraser {
		s.hasCursor = false
	}
	s.updateCursor()
	s.renderGen.Add(1)
}

func (s *DrawModalEngine) SetColor(hex string) {
	s.brushColor = hex
	s.brushColorSig.Set(hex)
	s.parent.SetBrushColor(hex)
	if s.tool == canvasToolEraser || s.tool == canvasToolPan {
		s.SetTool(canvasToolBrush)
		return
	}
	s.renderGen.Add(1)
}

func (s *DrawModalEngine) SetWidth(w float64) {
	s.brushWidth = w
	s.brushWidthSig.Set(w)
	s.parent.SetBrushWidth(w)
	s.renderGen.Add(1)
}

func (s *DrawModalEngine) updateCursor() {
	var cur nsgocore.Cursor
	if s.mode == canvasModePan {
		cur = nsgocore.CursorGrabbing
	} else if s.spaceHeld || s.tool == canvasToolPan {
		cur = nsgocore.CursorGrab
	} else if s.tool == canvasToolText {
		cur = nsgocore.CursorText
	} else {
		cur = nsgocore.CursorCrosshair
	}
	if s.cursorSig.GetUntracked() != cur {
		s.cursorSig.Set(cur)
	}
}

func (s *DrawModalEngine) zoomAround(sx, sy, factor float64) {
	if factor <= 0 || math.IsNaN(factor) || math.IsInf(factor, 0) {
		return
	}
	oldZoom := s.camera.Zoom
	newZoom := max(0.15, min(8.0, oldZoom*factor))
	if math.Abs(newZoom-oldZoom) < 1e-4 {
		return
	}
	wx := sx/oldZoom + s.camera.X
	wy := sy/oldZoom + s.camera.Y
	s.camera = core.CanvasCamera{
		X:    wx - sx/newZoom,
		Y:    wy - sy/newZoom,
		Zoom: newZoom,
	}
	s.renderGen.Add(1)
	s.bumpOverlay()
}

func (s *DrawModalEngine) HandleLayout(b nsgocore.Bounds) {
	if b.Size.Width > 0 && b.Size.Height > 0 {
		s.viewportW = float64(b.Size.Width)
		s.viewportH = float64(b.Size.Height)
		if !s.fitted {
			s.fitToViewport()
		} else {
			s.renderGen.Add(1)
			s.bumpOverlay()
		}
	}
}

func (s *DrawModalEngine) HandleWheel(ev nsgocore.WheelEvent) {
	if ev.Modifiers.Control || ev.Modifiers.Platform {
		dy := float64(ev.Delta.Y)
		if dy == 0 && ev.Modifiers.Shift {
			dy = float64(ev.Delta.X)
		}
		if dy != 0 {
			s.zoomAround(float64(ev.Position.X), float64(ev.Position.Y), math.Exp(dy*0.004))
		}
		return
	}
	dx, dy := float64(ev.Delta.X), float64(ev.Delta.Y)
	if ev.Modifiers.Shift && !ev.Touchpad && dx == 0 {
		dx, dy = dy, 0
	}
	s.camera.X -= dx / s.camera.Zoom
	s.camera.Y -= dy / s.camera.Zoom
	s.renderGen.Add(1)
	s.bumpOverlay()
}

func (s *DrawModalEngine) HandlePinch(ev nsgocore.GestureEvent) {
	switch ev.Phase {
	case nsgocore.GestureBegan:
		s.pinchActive = true
		s.pinchBaseZoom = s.camera.Zoom
	case nsgocore.GestureChanged:
		if !s.pinchActive || s.pinchBaseZoom <= 0 {
			s.pinchActive = true
			s.pinchBaseZoom = s.camera.Zoom
		}
		if ev.Value > 0 {
			target := max(0.15, min(8.0, s.pinchBaseZoom*float64(ev.Value)))
			s.zoomAround(float64(ev.Position.X), float64(ev.Position.Y), target/s.camera.Zoom)
		}
	case nsgocore.GestureEnded, nsgocore.GestureCancelled:
		s.pinchActive = false
	}
}

func (s *DrawModalEngine) HandleEscape() bool {
	if s.pendingTextSig.GetUntracked() != nil {
		s.pendingTextSig.Set(nil)
		s.textDraftSig.Set("")
		return true
	}
	if s.mode != canvasModeIdle {
		s.finishInteraction()
		return true
	}
	s.parent.CloseDrawEditor()
	return true
}

func (s *DrawModalEngine) HandleKeyDown(ev nsgocore.KeyEvent) bool {
	key := strings.ToLower(strings.TrimSpace(ev.Key))
	switch key {
	case "space":
		if !s.spaceHeld {
			s.spaceHeld = true
			s.updateCursor()
		}
		return true
	case "escape":
		return s.HandleEscape()
	}
	return false
}

func (s *DrawModalEngine) HandleKeyUp(ev nsgocore.KeyEvent) {
	if strings.ToLower(strings.TrimSpace(ev.Key)) == "space" && s.spaceHeld {
		s.spaceHeld = false
		if s.mode == canvasModePan && s.activeButton == nsgocore.MouseButtonLeft && s.tool != canvasToolPan {
			s.finishInteraction()
		}
		s.updateCursor()
	}
}

func (s *DrawModalEngine) eraseSegment(ax, ay, bx, by float64) {
	if len(s.strokes) == 0 {
		return
	}
	n, ok := s.FocusedNode()
	if !ok || n.W <= 0 || n.H <= 0 {
		return
	}
	nx, ny, nw, nh := s.NodeRectOnScreen(n)
	baseRadius := max(14.0, s.brushWidth*0.75)
	scale := max(0.4, min(n.W, n.H)/320.0)

	minNX := (min(ax, bx) - nx) / max(1.0, nw)
	maxNX := (max(ax, bx) - nx) / max(1.0, nw)
	minNY := (min(ay, by) - ny) / max(1.0, nh)
	maxNY := (max(ay, by) - ny) / max(1.0, nh)

	strokeHit := func(ent strokeEntry) bool {
		st := ent.stroke
		if len(st.Points) == 0 {
			return false
		}
		if st.Tool == core.CanvasStrokeToolPin || st.Tool == core.CanvasStrokeToolText {
			px := nx + st.Points[0].X*nw
			py := ny + st.Points[0].Y*nh
			return distPointToSeg(px, py, ax, ay, bx, by) <= max(baseRadius, 22.0)
		}
		hitRadius := baseRadius + st.Width*scale*s.camera.Zoom*0.5
		padNorm := hitRadius / max(1.0, min(nw, nh))
		if !ent.bounds.intersects(minNX, minNY, maxNX, maxNY, padNorm) {
			return false
		}
		if len(st.Points) == 1 {
			px := nx + st.Points[0].X*nw
			py := ny + st.Points[0].Y*nh
			return distPointToSeg(px, py, ax, ay, bx, by) <= hitRadius
		}
		for i := 1; i < len(st.Points); i++ {
			p0x := nx + st.Points[i-1].X*nw
			p0y := ny + st.Points[i-1].Y*nh
			p1x := nx + st.Points[i].X*nw
			p1y := ny + st.Points[i].Y*nh
			if distSegToSeg(ax, ay, bx, by, p0x, p0y, p1x, p1y) <= hitRadius {
				return true
			}
		}
		return false
	}

	firstHit := -1
	for i := range s.strokes {
		if strokeHit(s.strokes[i]) {
			firstHit = i
			break
		}
	}
	if firstHit < 0 {
		return
	}
	if !s.eraseChanged {
		s.eraseSnapshot = slices.Clone(s.strokes)
		s.eraseChanged = true
	}
	kept := make([]strokeEntry, 0, len(s.strokes)-1)
	kept = append(kept, s.strokes[:firstHit]...)
	for i := firstHit + 1; i < len(s.strokes); i++ {
		if !strokeHit(s.strokes[i]) {
			kept = append(kept, s.strokes[i])
		}
	}
	s.strokes = kept
	s.strokesRev++
	s.renderGen.Add(1)
	s.bumpOverlay()
}

func (s *DrawModalEngine) brushSettings() core.CanvasBrushSettings {
	if s.ws != nil && s.ws.svc != nil {
		return s.ws.svc.GetCanvasBrushSettings()
	}
	return core.DefaultCanvasBrushSettings()
}

func (s *DrawModalEngine) HandleMouseDown(ev nsgocore.MouseButtonEvent) {
	if s.ref != nil {
		s.ref.Focus()
	}
	if s.mode != canvasModeIdle {
		s.finishInteraction()
	}
	if ev.Button == nsgocore.MouseButtonMiddle || (ev.Button == nsgocore.MouseButtonLeft && (s.tool == canvasToolPan || s.spaceHeld)) {
		s.mode = canvasModePan
		s.activeButton = ev.Button
		s.dragStartScreen = ev.Position
		s.dragStartCamX = s.camera.X
		s.dragStartCamY = s.camera.Y
		s.updateCursor()
		return
	}
	if ev.Button != nsgocore.MouseButtonLeft {
		return
	}
	n, ok := s.FocusedNode()
	if !ok || n.W <= 0 || n.H <= 0 {
		return
	}
	sx := float64(ev.Position.X)
	sy := float64(ev.Position.Y)
	s.cursorPt = ev.Position
	s.hasCursor = true

	snap := currentStylusSnapshot()
	if s.tool == canvasToolEraser || (snap.HasTablet && snap.IsEraser) {
		s.mode = canvasModeErase
		s.activeButton = ev.Button
		s.eraseSnapshot = nil
		s.eraseChanged = false
		s.lastErasePos = ev.Position
		s.hasLastErasePos = true
		s.eraseSegment(sx, sy, sx, sy)
		s.renderGen.Add(1)
		return
	}

	lx, ly := s.screenToNodeLocal(sx, sy)
	if lx < 0 || lx > n.W || ly < 0 || ly > n.H {
		return
	}
	rawX := max(0.0, min(1.0, lx/n.W))
	rawY := max(0.0, min(1.0, ly/n.H))

	switch s.tool {
	case canvasToolPin:
		s.pushUndo(s.strokes)
		sk := core.CanvasStroke{
			ID:           fmt.Sprintf("pin_%d", time.Now().UnixNano()),
			Tool:         core.CanvasStrokeToolPin,
			Color:        s.brushColor,
			Width:        s.brushWidth,
			Opacity:      1,
			TargetItemID: s.nodeID,
			Index:        s.nextPinIndex(),
			Points:       []core.CanvasStrokePoint{{X: rawX, Y: rawY}},
			CreatedAt:    time.Now().UnixMilli(),
		}
		s.strokes = append(s.strokes, newStrokeEntry(sk))
		s.strokesRev++
		s.renderGen.Add(1)
		s.bumpOverlay()
		s.syncBackToCanvas()
		return
	case canvasToolText:
		s.pendingTextSig.Set(&drawPendingText{NormX: rawX, NormY: rawY})
		s.textDraftSig.Set("")
		s.bumpOverlay()
		return
	case canvasToolArrow:
		startPt := core.CanvasStrokePoint{X: rawX, Y: rawY}
		s.arrowStart = &startPt
		s.mode = canvasModeBrush
		s.activeButton = ev.Button
		s.liveStream = newLiveStrokeStream(core.CanvasStroke{
			ID:           fmt.Sprintf("arr_%d", time.Now().UnixNano()),
			Tool:         core.CanvasStrokeToolArrow,
			Color:        s.brushColor,
			Width:        s.brushWidth,
			Opacity:      1,
			TargetItemID: s.nodeID,
			Points:       []core.CanvasStrokePoint{startPt, startPt},
			CreatedAt:    time.Now().UnixMilli(),
		}, true)
		s.renderGen.Add(1)
		return
	}

	ppu := max(1.0, min(n.W, n.H)*s.camera.Zoom)
	s.smoother = newStrokeSmootherWithSettings(true, ppu, s.brushSettings())
	s.strokeStartTime = time.Now()
	pt := s.smoother.Sample(rawX, rawY, snap.Pressure, snap.HasTablet, 0)
	pt.X = max(0.0, min(1.0, pt.X))
	pt.Y = max(0.0, min(1.0, pt.Y))
	pts := make([]core.CanvasStrokePoint, 1, 64)
	pts[0] = pt
	s.mode = canvasModeBrush
	s.activeButton = ev.Button
	s.liveStream = newLiveStrokeStream(core.CanvasStroke{
		ID:           fmt.Sprintf("st_%d", time.Now().UnixNano()),
		Tool:         core.CanvasStrokeToolBrush,
		Color:        s.brushColor,
		Width:        s.brushWidth,
		Opacity:      1,
		TargetItemID: s.nodeID,
		Points:       pts,
		CreatedAt:    time.Now().UnixMilli(),
	}, true)
	s.renderGen.Add(1)
}

func (s *DrawModalEngine) HandleMouseMove(ev nsgocore.MouseEvent) {
	if s.tool == canvasToolBrush || s.tool == canvasToolEraser {
		s.cursorPt = ev.Position
		s.hasCursor = true
		s.renderGen.Add(1)
	}
	if s.mode != canvasModeIdle && ev.PressedButton != s.activeButton {
		s.finishInteraction()
		return
	}
	switch s.mode {
	case canvasModePan:
		dx := float64(ev.Position.X - s.dragStartScreen.X)
		dy := float64(ev.Position.Y - s.dragStartScreen.Y)
		s.camera.X = s.dragStartCamX - dx/s.camera.Zoom
		s.camera.Y = s.dragStartCamY - dy/s.camera.Zoom
		s.renderGen.Add(1)
		s.bumpOverlay()
	case canvasModeBrush:
		live := s.liveStream
		if live == nil {
			return
		}
		n, ok := s.FocusedNode()
		if !ok || n.W <= 0 || n.H <= 0 {
			return
		}
		lx, ly := s.screenToNodeLocal(float64(ev.Position.X), float64(ev.Position.Y))
		rawX := max(0.0, min(1.0, lx/n.W))
		rawY := max(0.0, min(1.0, ly/n.H))
		if live.stroke.Tool == core.CanvasStrokeToolArrow && s.arrowStart != nil {
			endPt := core.CanvasStrokePoint{X: rawX, Y: rawY}
			live.stroke.Points = []core.CanvasStrokePoint{*s.arrowStart, endPt}
			live.bakedBytes = live.bakedBytes[:0]
			live.bakedSpanCnt = 0
			live.tailBytes = live.tailBytes[:0]
			encodeArrowCapsules(&live.tailBytes, live.stroke.Points, live.baseRadius, true, live.rgba)
			live.tailDirty = true
			live.generation++
			s.renderGen.Add(1)
			return
		}
		snap := currentStylusSnapshot()
		tSec := time.Since(s.strokeStartTime).Seconds()
		if s.smoother == nil {
			ppu := max(1.0, min(n.W, n.H)*s.camera.Zoom)
			s.smoother = newStrokeSmootherWithSettings(true, ppu, s.brushSettings())
		}
		np := s.smoother.Sample(rawX, rawY, snap.Pressure, snap.HasTablet, tSec)
		np.X = max(0.0, min(1.0, np.X))
		np.Y = max(0.0, min(1.0, np.Y))
		if cnt := len(live.stroke.Points); cnt > 0 {
			last := live.stroke.Points[cnt-1]
			if math.Hypot(np.X-last.X, np.Y-last.Y) < 0.0015 {
				return
			}
		}
		live.AppendPoint(np)
		s.renderGen.Add(1)
	case canvasModeErase:
		sx := float64(ev.Position.X)
		sy := float64(ev.Position.Y)
		ax, ay := sx, sy
		if s.hasLastErasePos {
			ax = float64(s.lastErasePos.X)
			ay = float64(s.lastErasePos.Y)
		}
		s.lastErasePos = ev.Position
		s.hasLastErasePos = true
		s.eraseSegment(ax, ay, sx, sy)
	}
}

func (s *DrawModalEngine) HandleMouseLeave(ev nsgocore.MouseEvent) {
	if s.hasCursor {
		s.hasCursor = false
		s.renderGen.Add(1)
	}
	if s.mode != canvasModeIdle && ev.PressedButton == nsgocore.MouseButtonNone {
		s.finishInteraction()
	}
}

func (s *DrawModalEngine) HandleMouseUp(ev nsgocore.MouseButtonEvent) {
	if s.mode == canvasModeIdle {
		return
	}
	if ev.Button == s.activeButton || ev.Clicks == 0 {
		s.finishInteraction()
	}
}

func (s *DrawModalEngine) finishInteraction() {
	mode := s.mode
	s.mode = canvasModeIdle
	s.activeButton = nsgocore.MouseButtonNone
	s.hasLastErasePos = false
	sm := s.smoother
	s.smoother = nil
	arrStart := s.arrowStart
	s.arrowStart = nil

	switch mode {
	case canvasModeBrush:
		live := s.liveStream
		s.liveStream = nil
		if live != nil && len(live.stroke.Points) > 0 {
			if live.stroke.Tool == core.CanvasStrokeToolArrow && arrStart != nil {
				endPt := live.stroke.Points[len(live.stroke.Points)-1]
				if math.Hypot(endPt.X-arrStart.X, endPt.Y-arrStart.Y) > 0.01 {
					s.pushUndo(s.strokes)
					finished := live.stroke
					finished.Points = []core.CanvasStrokePoint{*arrStart, endPt}
					s.strokes = append(s.strokes, newStrokeEntry(finished))
					s.strokesRev++
					s.bumpOverlay()
					s.syncBackToCanvas()
				}
				s.renderGen.Add(1)
				break
			}
			if sm != nil {
				if tailPt, ok := sm.CatchUpPoint(); ok {
					tailPt.X = max(0.0, min(1.0, tailPt.X))
					tailPt.Y = max(0.0, min(1.0, tailPt.Y))
					live.AppendPoint(tailPt)
				}
			}
			s.pushUndo(s.strokes)
			finished := live.stroke
			finished.Points = smoothStrokePostProcess(live.stroke.Points, s.brushSettings())
			finished.Points = simplifyStrokePoints(finished.Points, 0.0014)
			s.strokes = append(s.strokes, newStrokeEntry(finished))
			s.strokesRev++
			s.bumpOverlay()
			s.syncBackToCanvas()
		}
		s.renderGen.Add(1)
	case canvasModeErase:
		if s.eraseChanged {
			s.pushUndo(s.eraseSnapshot)
			s.syncBackToCanvas()
		}
		s.eraseSnapshot = nil
		s.eraseChanged = false
		s.renderGen.Add(1)
	}
	s.updateCursor()
}

func renderCanvasDrawModal(cx *nsgocore.Scope, host *Host, ws *Workspace, parent *CanvasEngine, tr *i18n.Bundle) nsgocore.Node {
	hud := parent.HUD()
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		nodeID := hud.EditingDrawNodeID.Get()
		if nodeID == "" {
			return nil
		}
		colors := ui.ColorsOf(cx)
		st := NewDrawModalEngine(cx, ws, parent, nodeID)
		renderer := NewCanvasRenderer(cx, ws, st, colors)
		cx.Effect(func() {
			_ = cx.Dark()
			renderer.MarkDirty()
		})

		ws.BindShortcutContext(cx, core.ShortcutContextCanvasDraw, map[string]func(){
			core.ShortcutCanvasDrawToolPin:    func() { st.SetTool(canvasToolPin) },
			core.ShortcutCanvasDrawToolBrush:  func() { st.SetTool(canvasToolBrush) },
			core.ShortcutCanvasDrawToolArrow:  func() { st.SetTool(canvasToolArrow) },
			core.ShortcutCanvasDrawToolText:   func() { st.SetTool(canvasToolText) },
			core.ShortcutCanvasDrawToolEraser: func() { st.SetTool(canvasToolEraser) },
			core.ShortcutCanvasDrawToolPan:    func() { st.SetTool(canvasToolPan) },
			core.ShortcutCanvasDrawUndo:       st.Undo,
			core.ShortcutCanvasDrawRedo:       st.Redo,
			core.ShortcutCanvasDrawDismiss:    func() { st.HandleEscape() },
		})

		title := tr.T("canvas.editDraw")
		if nd, ok := st.FocusedNode(); ok && nd.Label != "" {
			title = nd.Label
		}

		editPrompt := nsgocore.NewSignal(cx, "")
		initialModel := hud.AIModel.GetUntracked()
		initialAspect := hud.AIAspectRatio.GetUntracked()
		var availModels []string
		if ws != nil && ws.svc != nil {
			cfg := core.NormalizeAIImageSettings(ws.svc.GetAIImageSettings())
			availModels = cfg.AvailableModels()
			if initialModel == "" {
				initialModel = cfg.Model
			}
			if initialAspect == "" {
				initialAspect = cfg.DefaultAspectRatio
			}
		}
		if initialAspect == "" {
			initialAspect = "auto"
		}
		editModel := nsgocore.NewSignal(cx, initialModel)
		editSize := nsgocore.NewSignal(cx, initialAspect)

		modelOptions := make([]ui.Option[string], 0, len(availModels))
		for _, m := range availModels {
			modelOptions = append(modelOptions, ui.Option[string]{Value: m, Label: m})
		}
		sizeOptions := make([]ui.Option[string], 0, len(canvasAIAspectRatios))
		for _, ar := range canvasAIAspectRatios {
			lbl := ar
			if ar == "auto" {
				lbl = tr.T("canvas.aiOptAuto")
			}
			sizeOptions = append(sizeOptions, ui.Option[string]{Value: ar, Label: lbl})
		}

		submitSmartEdit := func() {
			st.finishInteraction()
			st.CommitPendingText()
			prompt := strings.TrimSpace(editPrompt.GetUntracked())
			if prompt == "" {
				return
			}
			m := editModel.GetUntracked()
			ar := editSize.GetUntracked()
			hud.AIModel.Set(m)
			hud.AIAspectRatio.Set(ar)
			parent.TriggerAIEditFromModal(tr, nodeID, prompt, m, ar)
		}

		toolBtn := func(testID, label string, icon func() *icons.Icon, active func() bool, onPress func()) nsgocore.Node {
			return nsgocore.View{
				TestID:  testID,
				Label:   label,
				Role:    nsgocore.RoleButton,
				HitSlop: nsgocore.All(3),
				OnPress: func(nsgocore.PressEvent) { onPress() },
				OnMouseDown: func(ev nsgocore.MouseButtonEvent) {
					if ev.Button == nsgocore.MouseButtonLeft {
						onPress()
					}
				},
				Style: nsgocore.Style{
					Width:          nsgocore.Pt(30),
					Height:         nsgocore.Pt(30),
					CornerRadius:   7,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
				},
				StyleFunc: func() nsgocore.Style {
					if active != nil && active() {
						return nsgocore.Style{Background: colors.Accent().Faded(0.18)}
					}
					return nsgocore.Style{
						Background: nsgocore.Transparent,
						Hover:      &nsgocore.Style{Background: colors.Hover()},
					}
				},
				Children: []nsgocore.Node{
					icons.Node(icon, 15, func() nsgocore.Color {
						if active != nil && active() {
							return colors.Accent()
						}
						return colors.Text()
					}),
				},
			}
		}

		swatchNodes := make([]nsgocore.Node, 0, len(canvasBrushColors))
		for _, hex := range canvasBrushColors {
			colHex := hex
			swatchNodes = append(swatchNodes, nsgocore.View{
				TestID:  "canvas-color-" + strings.TrimPrefix(colHex, "#"),
				Role:    nsgocore.RoleButton,
				HitSlop: nsgocore.All(4),
				OnPress: func(nsgocore.PressEvent) { st.SetColor(colHex) },
				OnMouseDown: func(ev nsgocore.MouseButtonEvent) {
					if ev.Button == nsgocore.MouseButtonLeft {
						st.SetColor(colHex)
					}
				},
				Style: nsgocore.Style{
					Width:          nsgocore.Pt(22),
					Height:         nsgocore.Pt(22),
					CornerRadius:   11,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
				},
				StyleFunc: func() nsgocore.Style {
					if st.brushColorSig.Get() == colHex {
						return nsgocore.Style{Background: colors.Accent().Faded(0.22)}
					}
					return nsgocore.Style{
						Background: nsgocore.Transparent,
						Hover:      &nsgocore.Style{Background: colors.Hover()},
					}
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						PointerEvents: nsgocore.PointerEventsNone,
						Style: nsgocore.Style{
							Width:        nsgocore.Pt(14),
							Height:       nsgocore.Pt(14),
							CornerRadius: 7,
							Background:   parseCanvasColor(colHex, 1),
							BorderWidth:  1.5,
						},
						StyleFunc: func() nsgocore.Style {
							if st.brushColorSig.Get() == colHex {
								return nsgocore.Style{BorderColor: colors.Accent()}
							}
							return nsgocore.Style{BorderColor: colors.Border()}
						},
					},
				},
			})
		}

		widthNodes := make([]nsgocore.Node, 0, len(canvasBrushWidths))
		for _, bw := range canvasBrushWidths {
			wVal := bw
			dotSize := nsgocore.Points(max(4.0, min(13.0, wVal*0.55+2)))
			widthNodes = append(widthNodes, nsgocore.View{
				TestID:  fmt.Sprintf("canvas-width-%d", int(wVal)),
				Role:    nsgocore.RoleButton,
				HitSlop: nsgocore.All(3),
				OnPress: func(nsgocore.PressEvent) { st.SetWidth(wVal) },
				OnMouseDown: func(ev nsgocore.MouseButtonEvent) {
					if ev.Button == nsgocore.MouseButtonLeft {
						st.SetWidth(wVal)
					}
				},
				Style: nsgocore.Style{
					Width:          nsgocore.Pt(24),
					Height:         nsgocore.Pt(24),
					CornerRadius:   6,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
				},
				StyleFunc: func() nsgocore.Style {
					if st.brushWidthSig.Get() == wVal {
						return nsgocore.Style{Background: colors.Pressed()}
					}
					return nsgocore.Style{
						Background: nsgocore.Transparent,
						Hover:      &nsgocore.Style{Background: colors.Hover()},
					}
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						PointerEvents: nsgocore.PointerEventsNone,
						Style: nsgocore.Style{
							Width:        nsgocore.Pt(dotSize),
							Height:       nsgocore.Pt(dotSize),
							CornerRadius: dotSize * 0.5,
						},
						StyleFunc: ui.Filled(colors.Text),
					},
				},
			})
		}

		annotationsOverlay := nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
			_ = st.overlayRevSig.Get()
			nd, ok := st.FocusedNode()
			if !ok {
				return nil
			}
			nx, ny, nw, nh := st.NodeRectOnScreen(nd)
			var children []nsgocore.Node

			for _, ent := range st.strokes {
				sk := ent.stroke
				if len(sk.Points) == 0 {
					continue
				}
				sx := nx + sk.Points[0].X*nw
				sy := ny + sk.Points[0].Y*nh
				switch sk.Tool {
				case core.CanvasStrokeToolPin:
					label := strconv.Itoa(sk.Index)
					if sk.Index <= 0 {
						label = "•"
					}
					children = append(children, nsgocore.View{
						TestID:        "canvas-pin-badge-" + sk.ID,
						PointerEvents: nsgocore.PointerEventsNone,
						Style: nsgocore.Style{
							Position:       nsgocore.Absolute,
							Left:           nsgocore.Pt(nsgocore.Points(sx - 12)),
							Top:            nsgocore.Pt(nsgocore.Points(sy - 12)),
							Width:          nsgocore.Pt(24),
							Height:         nsgocore.Pt(24),
							CornerRadius:   12,
							Background:     parseCanvasColor(sk.Color, 1),
							BorderWidth:    2,
							BorderColor:    nsgocore.Color(0xFFFFFFFF),
							AlignItems:     nsgocore.AlignCenter,
							JustifyContent: nsgocore.JustifyCenter,
						},
						Children: []nsgocore.Node{
							nsgocore.Text{
								Content: label,
								Style:   nsgocore.Style{FontSize: 11, FontWeight: ui.Bold, Color: nsgocore.Color(0xFFFFFFFF)},
							},
						},
					})
				case core.CanvasStrokeToolText:
					children = append(children, nsgocore.View{
						TestID:        "canvas-text-badge-" + sk.ID,
						PointerEvents: nsgocore.PointerEventsNone,
						Style: nsgocore.Style{
							Position:     nsgocore.Absolute,
							Left:         nsgocore.Pt(nsgocore.Points(sx)),
							Top:          nsgocore.Pt(nsgocore.Points(sy - 12)),
							Padding:      nsgocore.Symmetric(3, 8),
							CornerRadius: 6,
							Background:   ui.Black(0.78),
							BorderWidth:  1,
							BorderColor:  parseCanvasColor(sk.Color, 0.8),
						},
						Children: []nsgocore.Node{
							nsgocore.Text{
								Content: sk.Text,
								Style:   nsgocore.Style{FontSize: 12, FontWeight: ui.Semibold, Color: parseCanvasColor(sk.Color, 1)},
							},
						},
					})
				}
			}

			if pt := st.pendingTextSig.Get(); pt != nil {
				sx := nx + pt.NormX*nw
				sy := ny + pt.NormY*nh
				children = append(children, nsgocore.View{
					TestID: "canvas-draw-text-popover",
					Style: nsgocore.Style{
						Position:     nsgocore.Absolute,
						Left:         nsgocore.Pt(nsgocore.Points(max(16, min(st.viewportW-220, sx)))),
						Top:          nsgocore.Pt(nsgocore.Points(max(60, min(st.viewportH-200, sy-16)))),
						Width:        nsgocore.Pt(200),
						Padding:      nsgocore.All(6),
						CornerRadius: 9,
						BorderWidth:  1,
						Direction:    nsgocore.Row,
						AlignItems:   nsgocore.AlignCenter,
						Gap:          5,
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{Background: colors.Surface(), BorderColor: colors.Accent()}
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
							Children: []nsgocore.Node{
								appui.Input(appui.InputSpec{
									TestID:      "canvas-draw-text-input",
									Placeholder: tr.T("canvas.drawTextPlaceholder"),
									Value:       st.textDraftSig.Get,
									OnChange:    st.textDraftSig.Set,
									OnSubmit: func(string) {
										st.CommitPendingText()
									},
								}),
							},
						},
						appui.GhostIconButton("canvas-draw-text-confirm", icons.Check, tr.T("common.confirm"), 24, func() {
							st.CommitPendingText()
						}),
					},
				})
			}

			return nsgocore.View{
				PointerEvents: nsgocore.PointerEventsBoxNone,
				Style: nsgocore.Style{
					Position: nsgocore.Absolute,
					Left:     nsgocore.Pt(0),
					Top:      nsgocore.Pt(0),
					Right:    nsgocore.Pt(0),
					Bottom:   nsgocore.Pt(0),
					ZIndex:   45,
				},
				Children: children,
			}
		})

		var drawPinch func(nsgocore.GestureEvent)
		if useCanvasPinch(ws) {
			drawPinch = st.HandlePinch
		}
		return nsgocore.View{
			TestID: "canvas-draw-overlay",
			Style: nsgocore.Style{
				Position: nsgocore.Absolute,
				Left:     nsgocore.Pt(0),
				Top:      nsgocore.Pt(0),
				Right:    nsgocore.Pt(0),
				Bottom:   nsgocore.Pt(0),
				ZIndex:   40,
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					TestID: "canvas-draw-surface",
					Ref:    st.ref,
					Focusable: func() bool {
						return true
					},
					Style: nsgocore.Style{
						Position: nsgocore.Absolute,
						Left:     nsgocore.Pt(0),
						Top:      nsgocore.Pt(0),
						Right:    nsgocore.Pt(0),
						Bottom:   nsgocore.Pt(0),
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{Cursor: st.cursorSig.Get()}
					},
					OnLayout:     st.HandleLayout,
					OnWheel:      st.HandleWheel,
					OnPinch:      drawPinch,
					OnMouseDown:  st.HandleMouseDown,
					OnMouseMove:  st.HandleMouseMove,
					OnMouseUp:    st.HandleMouseUp,
					OnMouseLeave: st.HandleMouseLeave,
					OnKeyDown:    st.HandleKeyDown,
					OnKeyUp:      st.HandleKeyUp,
					Children: []nsgocore.Node{
						gpu.View(cx, gpu.ViewProps{
							TestID:          "canvas-draw-gpu",
							RetainResources: true,
							FramesInFlight:  2,
							Style: nsgocore.Style{
								Position:      nsgocore.Absolute,
								Left:          nsgocore.Pt(0),
								Top:           nsgocore.Pt(0),
								Right:         nsgocore.Pt(0),
								Bottom:        nsgocore.Pt(0),
								PointerEvents: nsgocore.PointerEventsNone,
							},
							OnReady:      renderer.OnReady,
							OnResize:     renderer.OnResize,
							OnDeviceLost: renderer.OnDeviceLost,
							OnFrame:      renderer.OnFrame,
						}),
					},
				},
				annotationsOverlay,
				nsgocore.View{
					PointerEvents: nsgocore.PointerEventsBoxNone,
					Style: nsgocore.Style{
						Position:       nsgocore.Absolute,
						Left:           nsgocore.Pt(16),
						Right:          nsgocore.Pt(16),
						Top:            nsgocore.Pt(14),
						ZIndex:         50,
						Direction:      nsgocore.Row,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifySpaceBetween,
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							Style: nsgocore.Style{
								Direction:    nsgocore.Row,
								AlignItems:   nsgocore.AlignCenter,
								Gap:          8,
								Padding:      nsgocore.Symmetric(6, 12),
								CornerRadius: 10,
								BorderWidth:  1,
							},
							StyleFunc: func() nsgocore.Style {
								return nsgocore.Style{Background: colors.Surface(), BorderColor: colors.Border()}
							},
							Children: []nsgocore.Node{
								icons.Node(icons.Brush, 14, colors.Accent),
								ui.Text(title, 13, ui.Semibold, colors.Text),
								ui.Text(tr.T("canvas.drawModalHint"), 11.5, ui.Regular, colors.Muted),
							},
						},
						appui.PrimaryButton("canvas-draw-done", tr.T("canvas.drawDone"), icons.Check, func() {
							st.finishInteraction()
							st.CommitPendingText()
							parent.CloseDrawEditor()
						}),
					},
				},
				nsgocore.View{
					PointerEvents: nsgocore.PointerEventsBoxNone,
					Style: nsgocore.Style{
						Position:       nsgocore.Absolute,
						Left:           nsgocore.Pt(0),
						Right:          nsgocore.Pt(0),
						Bottom:         nsgocore.Pt(18),
						ZIndex:         50,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyEnd,
						Gap:            8,
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							TestID: "canvas-brush-subbar",
							Style: nsgocore.Style{
								Direction:    nsgocore.Row,
								AlignItems:   nsgocore.AlignCenter,
								Gap:          5,
								Padding:      nsgocore.Symmetric(5, 10),
								CornerRadius: 12,
								BorderWidth:  1,
								Shadows: []nsgocore.BoxShadow{
									{Offset: nsgocore.Point{Y: 6}, Blur: 20, Color: ui.Black(0.24)},
								},
							},
							StyleFunc: func() nsgocore.Style {
								return nsgocore.Style{Background: colors.Surface(), BorderColor: colors.Border()}
							},
							Children: []nsgocore.Node{
								nsgocore.View{
									TestID: "canvas-draw-tool-pin",
									Label:  tr.T("canvas.toolPin"),
									Role:   nsgocore.RoleButton,
									OnPress: func(nsgocore.PressEvent) {
										st.SetTool(canvasToolPin)
									},
									Style: nsgocore.Style{
										Height:       nsgocore.Pt(30),
										Padding:      nsgocore.Symmetric(0, 10),
										CornerRadius: 7,
										Direction:    nsgocore.Row,
										AlignItems:   nsgocore.AlignCenter,
										Gap:          5,
									},
									StyleFunc: func() nsgocore.Style {
										if st.toolSig.Get() == canvasToolPin {
											return nsgocore.Style{Background: colors.Accent().Faded(0.18)}
										}
										return nsgocore.Style{
											Background: nsgocore.Transparent,
											Hover:      &nsgocore.Style{Background: colors.Hover()},
										}
									},
									Children: []nsgocore.Node{
										icons.Node(icons.Pin, 14, func() nsgocore.Color {
											if st.toolSig.Get() == canvasToolPin {
												return colors.Accent()
											}
											return colors.Text()
										}),
										nsgocore.Text{
											Content: tr.T("canvas.toolPin"),
											Style:   nsgocore.Style{FontSize: 12, FontWeight: ui.Medium},
											StyleFunc: func() nsgocore.Style {
												if st.toolSig.Get() == canvasToolPin {
													return nsgocore.Style{Color: colors.Accent()}
												}
												return nsgocore.Style{Color: colors.Text()}
											},
										},
									},
								},
								toolBtn("canvas-draw-tool-brush", tr.T("canvas.toolBrush"), icons.Brush, func() bool { return st.toolSig.Get() == canvasToolBrush }, func() { st.SetTool(canvasToolBrush) }),
								toolBtn("canvas-draw-tool-arrow", tr.T("canvas.toolArrow"), icons.ArrowRight, func() bool { return st.toolSig.Get() == canvasToolArrow }, func() { st.SetTool(canvasToolArrow) }),
								toolBtn("canvas-draw-tool-text", tr.T("canvas.toolText"), icons.FileText, func() bool { return st.toolSig.Get() == canvasToolText }, func() { st.SetTool(canvasToolText) }),
								toolBtn("canvas-draw-tool-eraser", tr.T("canvas.toolEraser"), icons.Eraser, func() bool { return st.toolSig.Get() == canvasToolEraser }, func() { st.SetTool(canvasToolEraser) }),
								toolBtn("canvas-draw-tool-pan", tr.T("canvas.toolPan"), icons.Hand, func() bool { return st.toolSig.Get() == canvasToolPan }, func() { st.SetTool(canvasToolPan) }),
								nsgocore.View{
									Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(18), Margin: nsgocore.Symmetric(0, 3)},
									StyleFunc: ui.Filled(colors.Border),
								},
								nsgocore.View{
									Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 2},
									Children: swatchNodes,
								},
								nsgocore.View{
									Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(18), Margin: nsgocore.Symmetric(0, 3)},
									StyleFunc: ui.Filled(colors.Border),
								},
								nsgocore.View{
									Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 2},
									Children: widthNodes,
								},
								nsgocore.View{
									Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(18), Margin: nsgocore.Symmetric(0, 3)},
									StyleFunc: ui.Filled(colors.Border),
								},
								toolBtn("canvas-draw-undo", tr.T("canvas.undo"), icons.Undo, nil, func() { st.Undo() }),
								toolBtn("canvas-draw-redo", tr.T("canvas.redo"), icons.Redo, nil, func() { st.Redo() }),
								toolBtn("canvas-draw-fit", tr.T("canvas.fitView"), icons.Maximize, nil, func() { st.fitToViewport() }),
								appui.GhostIconButton("canvas-clear-strokes", icons.Trash, tr.T("canvas.clearStrokes"), 26, func() { st.ClearAll() }),
							},
						},
						nsgocore.View{
							TestID: "canvas-draw-ai-bar",
							Style: nsgocore.Style{
								Width:        nsgocore.Pt(640),
								MaxWidth:     nsgocore.Pct(92),
								Direction:    nsgocore.Row,
								AlignItems:   nsgocore.AlignCenter,
								Gap:          8,
								Padding:      nsgocore.Symmetric(7, 10),
								CornerRadius: 14,
								BorderWidth:  1,
								Shadows: []nsgocore.BoxShadow{
									{Offset: nsgocore.Point{Y: 8}, Blur: 24, Color: ui.Black(0.28)},
								},
							},
							StyleFunc: func() nsgocore.Style {
								return nsgocore.Style{Background: colors.Surface(), BorderColor: colors.Border()}
							},
							Children: func() []nsgocore.Node {
								barChildren := []nsgocore.Node{
									nsgocore.View{
										Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
										Children: []nsgocore.Node{
											appui.Input(appui.InputSpec{
												TestID:      "canvas-draw-ai-prompt",
												Placeholder: tr.T("canvas.smartEditPromptPlaceholder"),
												Value:       editPrompt.Get,
												OnChange:    editPrompt.Set,
												OnSubmit: func(string) {
													submitSmartEdit()
												},
											}),
										},
									},
								}
								if len(modelOptions) > 0 {
									barChildren = append(barChildren, nsgocore.View{
										Style: nsgocore.Style{Width: nsgocore.Pt(144)},
										Children: []nsgocore.Node{
											appui.StyledSelect(cx, appui.SelectSpec[string]{
												TestID:   "canvas-draw-ai-model",
												Value:    editModel.Get,
												Options:  modelOptions,
												OnChange: editModel.Set,
											}),
										},
									})
								}
								barChildren = append(barChildren,
									nsgocore.View{
										Style: nsgocore.Style{Width: nsgocore.Pt(84)},
										Children: []nsgocore.Node{
											appui.StyledSelect(cx, appui.SelectSpec[string]{
												TestID:   "canvas-draw-ai-size",
												Value:    editSize.Get,
												Options:  sizeOptions,
												OnChange: editSize.Set,
											}),
										},
									},
									appui.PrimaryButton("canvas-draw-ai-submit", tr.T("canvas.aiGenerateBtn"), icons.Send, submitSmartEdit),
								)
								return barChildren
							}(),
						},
					},
				},
			},
		}
	})
}
