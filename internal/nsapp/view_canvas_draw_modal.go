package nsapp

import (
	"fmt"
	"math"
	"slices"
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

type drawModalState struct {
	ws     *Workspace
	ctrl   *canvasController
	nodeID string
	ref    *nsgocore.Ref

	tool       *nsgocore.Signal[string]
	brushColor *nsgocore.Signal[string]
	brushWidth *nsgocore.Signal[float64]
	zoomSig    *nsgocore.Signal[float64]
	cursorSig  *nsgocore.Signal[nsgocore.Cursor]

	camX      float64
	camY      float64
	zoom      float64
	viewportW float64
	viewportH float64
	fitted    bool

	strokes       []core.CanvasStroke
	strokesRev    int
	liveStroke    *core.CanvasStroke
	undoStack     [][]core.CanvasStroke
	redoStack     [][]core.CanvasStroke
	eraseSnapshot []core.CanvasStroke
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

func cloneStrokesSlice(src []core.CanvasStroke) []core.CanvasStroke {
	if len(src) == 0 {
		return nil
	}
	out := make([]core.CanvasStroke, len(src))
	for i, s := range src {
		sc := s
		sc.Points = slices.Clone(s.Points)
		out[i] = sc
	}
	return out
}

func newDrawModalState(cx *nsgocore.Scope, ws *Workspace, ctrl *canvasController, nodeID string) *drawModalState {
	ensureStylusMonitor()
	initialColor := ctrl.brushColor.GetUntracked()
	if initialColor == "" {
		initialColor = defaultBrushColor
	}
	initialWidth := ctrl.brushWidth.GetUntracked()
	if initialWidth <= 0 {
		initialWidth = defaultBrushWidth
	}
	s := &drawModalState{
		ws:         ws,
		ctrl:       ctrl,
		nodeID:     nodeID,
		ref:        &nsgocore.Ref{},
		tool:       nsgocore.NewSignal(cx, canvasToolBrush),
		brushColor: nsgocore.NewSignal(cx, initialColor),
		brushWidth: nsgocore.NewSignal(cx, initialWidth),
		zoomSig:    nsgocore.NewSignal(cx, 1.0),
		cursorSig:  nsgocore.NewSignal(cx, nsgocore.CursorCrosshair),
		zoom:       1.0,
		viewportW:  900,
		viewportH:  640,
		strokes:    cloneStrokesSlice(nodeStrokes(ctrl.strokes, nodeID)),
		strokesRev: 1,
	}
	s.renderGen.Add(1)
	return s
}

func (s *drawModalState) node() (core.CanvasNode, bool) {
	n, _, ok := findCanvasNode(s.ctrl.nodesSig.GetUntracked(), s.nodeID)
	return n, ok
}

func (s *drawModalState) fitToViewport() {
	n, ok := s.node()
	if !ok || n.W <= 0 || n.H <= 0 || s.viewportW < 40 || s.viewportH < 40 {
		return
	}
	padX := 72.0
	padY := 112.0
	availW := max(120.0, s.viewportW-padX*2)
	availH := max(120.0, s.viewportH-padY*2)
	z := min(availW/n.W, availH/n.H)
	z = max(0.15, min(6.0, z))
	s.zoom = z
	s.camX = n.W*0.5 - (s.viewportW*0.5)/z
	s.camY = n.H*0.5 - ((s.viewportH-32)*0.5)/z
	s.zoomSig.Set(z)
	s.fitted = true
	s.renderGen.Add(1)
}

func (s *drawModalState) screenToNodeLocal(sx, sy float64) (float64, float64) {
	return sx/s.zoom + s.camX, sy/s.zoom + s.camY
}

func (s *drawModalState) nodeRectOnScreen(n core.CanvasNode) (x, y, w, h float64) {
	return (0 - s.camX) * s.zoom, (0 - s.camY) * s.zoom, n.W * s.zoom, n.H * s.zoom
}

func (s *drawModalState) syncBackToCanvas() {
	s.ctrl.ReplaceNodeStrokes(s.nodeID, s.strokes)
}

func (s *drawModalState) pushUndo(snap []core.CanvasStroke) {
	s.undoStack = append(s.undoStack, cloneStrokesSlice(snap))
	if len(s.undoStack) > 50 {
		s.undoStack = s.undoStack[len(s.undoStack)-50:]
	}
	s.redoStack = nil
}

func (s *drawModalState) Undo() {
	s.finishInteraction()
	if len(s.undoStack) == 0 {
		return
	}
	prev := s.undoStack[len(s.undoStack)-1]
	s.undoStack = s.undoStack[:len(s.undoStack)-1]
	s.redoStack = append(s.redoStack, cloneStrokesSlice(s.strokes))
	s.strokes = prev
	s.strokesRev++
	s.renderGen.Add(1)
	s.syncBackToCanvas()
}

func (s *drawModalState) Redo() {
	s.finishInteraction()
	if len(s.redoStack) == 0 {
		return
	}
	next := s.redoStack[len(s.redoStack)-1]
	s.redoStack = s.redoStack[:len(s.redoStack)-1]
	s.undoStack = append(s.undoStack, cloneStrokesSlice(s.strokes))
	s.strokes = next
	s.strokesRev++
	s.renderGen.Add(1)
	s.syncBackToCanvas()
}

func (s *drawModalState) ClearAll() {
	s.finishInteraction()
	if len(s.strokes) == 0 {
		return
	}
	s.pushUndo(s.strokes)
	s.strokes = nil
	s.strokesRev++
	s.renderGen.Add(1)
	s.syncBackToCanvas()
}

func (s *drawModalState) SetTool(t string) {
	s.finishInteraction()
	s.tool.Set(t)
	if t != canvasToolBrush && t != canvasToolEraser {
		s.hasCursor = false
	}
	s.updateCursor()
	s.renderGen.Add(1)
}

func (s *drawModalState) SetColor(hex string) {
	s.brushColor.Set(hex)
	s.ctrl.SetBrushColor(hex)
	if s.tool.GetUntracked() != canvasToolBrush {
		s.SetTool(canvasToolBrush)
		return
	}
	s.renderGen.Add(1)
}

func (s *drawModalState) SetWidth(w float64) {
	s.brushWidth.Set(w)
	s.ctrl.SetBrushWidth(w)
	s.renderGen.Add(1)
}

func (s *drawModalState) updateCursor() {
	if s.mode == canvasModePan {
		s.cursorSig.Set(nsgocore.CursorGrabbing)
		return
	}
	t := s.tool.GetUntracked()
	if s.spaceHeld || t == canvasToolPan {
		s.cursorSig.Set(nsgocore.CursorGrab)
		return
	}
	s.cursorSig.Set(nsgocore.CursorCrosshair)
}

func (s *drawModalState) zoomAround(sx, sy, factor float64) {
	if factor <= 0 || math.IsNaN(factor) || math.IsInf(factor, 0) {
		return
	}
	oldZoom := s.zoom
	newZoom := max(0.15, min(8.0, oldZoom*factor))
	if math.Abs(newZoom-oldZoom) < 1e-4 {
		return
	}
	wx := sx/oldZoom + s.camX
	wy := sy/oldZoom + s.camY
	s.zoom = newZoom
	s.camX = wx - sx/newZoom
	s.camY = wy - sy/newZoom
	s.zoomSig.Set(newZoom)
	s.renderGen.Add(1)
}

func (s *drawModalState) HandleLayout(b nsgocore.Bounds) {
	if b.Size.Width > 0 && b.Size.Height > 0 {
		s.viewportW = float64(b.Size.Width)
		s.viewportH = float64(b.Size.Height)
		if !s.fitted {
			s.fitToViewport()
		} else {
			s.renderGen.Add(1)
		}
	}
}

func (s *drawModalState) HandleWheel(ev nsgocore.WheelEvent) {
	if ev.Modifiers.Control || ev.Modifiers.Platform || !ev.Touchpad {
		dy := float64(ev.Delta.Y)
		if dy == 0 && ev.Modifiers.Shift {
			dy = float64(ev.Delta.X)
		}
		if dy != 0 {
			s.zoomAround(float64(ev.Position.X), float64(ev.Position.Y), math.Exp(dy*0.004))
		}
		return
	}
	s.camX -= float64(ev.Delta.X) / s.zoom
	s.camY -= float64(ev.Delta.Y) / s.zoom
	s.renderGen.Add(1)
}

func (s *drawModalState) HandlePinch(ev nsgocore.GestureEvent) {
	switch ev.Phase {
	case nsgocore.GestureBegan:
		s.pinchActive = true
		s.pinchBaseZoom = s.zoom
	case nsgocore.GestureChanged:
		if !s.pinchActive || s.pinchBaseZoom <= 0 {
			s.pinchActive = true
			s.pinchBaseZoom = s.zoom
		}
		if ev.Value > 0 {
			target := max(0.15, min(8.0, s.pinchBaseZoom*float64(ev.Value)))
			s.zoomAround(float64(ev.Position.X), float64(ev.Position.Y), target/s.zoom)
		}
	case nsgocore.GestureEnded, nsgocore.GestureCancelled:
		s.pinchActive = false
	}
}

func (s *drawModalState) HandleKeyDown(ev nsgocore.KeyEvent) bool {
	key := strings.ToLower(strings.TrimSpace(ev.Key))
	switch key {
	case "space":
		if !s.spaceHeld {
			s.spaceHeld = true
			s.updateCursor()
		}
		return true
	case "escape":
		if s.mode != canvasModeIdle {
			s.finishInteraction()
			return true
		}
		s.ctrl.CloseDrawEditor()
		return true
	}
	return false
}

func (s *drawModalState) HandleKeyUp(ev nsgocore.KeyEvent) {
	if strings.ToLower(strings.TrimSpace(ev.Key)) == "space" && s.spaceHeld {
		s.spaceHeld = false
		if s.mode == canvasModePan && s.activeButton == nsgocore.MouseButtonLeft && s.tool.GetUntracked() != canvasToolPan {
			s.finishInteraction()
		}
		s.updateCursor()
	}
}

func (s *drawModalState) eraseSegment(ax, ay, bx, by float64) {
	if len(s.strokes) == 0 {
		return
	}
	n, ok := s.node()
	if !ok || n.W <= 0 || n.H <= 0 {
		return
	}
	nx, ny, nw, nh := s.nodeRectOnScreen(n)
	baseRadius := max(12.0, s.brushWidth.GetUntracked()*0.75)
	scale := max(0.4, min(n.W, n.H)/320.0)

	strokeHit := func(st core.CanvasStroke) bool {
		if len(st.Points) == 0 {
			return false
		}
		hitRadius := baseRadius + st.Width*scale*s.zoom*0.5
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

	anyHit := false
	for _, sk := range s.strokes {
		if strokeHit(sk) {
			anyHit = true
			break
		}
	}
	if !anyHit {
		return
	}
	if !s.eraseChanged {
		s.eraseSnapshot = cloneStrokesSlice(s.strokes)
		s.eraseChanged = true
	}
	kept := make([]core.CanvasStroke, 0, len(s.strokes))
	for _, sk := range s.strokes {
		if !strokeHit(sk) {
			kept = append(kept, sk)
		}
	}
	s.strokes = kept
	s.strokesRev++
	s.renderGen.Add(1)
}

func (s *drawModalState) HandleMouseDown(ev nsgocore.MouseButtonEvent) {
	if s.ref != nil {
		s.ref.Focus()
	}
	if s.mode != canvasModeIdle {
		s.finishInteraction()
	}
	t := s.tool.GetUntracked()
	if ev.Button == nsgocore.MouseButtonMiddle || (ev.Button == nsgocore.MouseButtonLeft && (t == canvasToolPan || s.spaceHeld)) {
		s.mode = canvasModePan
		s.activeButton = ev.Button
		s.dragStartScreen = ev.Position
		s.dragStartCamX = s.camX
		s.dragStartCamY = s.camY
		s.updateCursor()
		return
	}
	if ev.Button != nsgocore.MouseButtonLeft {
		return
	}
	n, ok := s.node()
	if !ok || n.W <= 0 || n.H <= 0 {
		return
	}
	sx := float64(ev.Position.X)
	sy := float64(ev.Position.Y)
	s.cursorPt = ev.Position
	s.hasCursor = true

	snap := currentStylusSnapshot()
	if t == canvasToolEraser || (snap.HasTablet && snap.IsEraser) {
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
	s.smoother = newStrokeSmoother(true)
	s.strokeStartTime = time.Now()
	pt := s.smoother.Sample(rawX, rawY, snap.Pressure, snap.HasTablet, 0)
	pt.X = max(0.0, min(1.0, pt.X))
	pt.Y = max(0.0, min(1.0, pt.Y))
	pts := make([]core.CanvasStrokePoint, 1, 64)
	pts[0] = pt
	s.mode = canvasModeBrush
	s.activeButton = ev.Button
	s.liveStroke = &core.CanvasStroke{
		ID:           fmt.Sprintf("st_%d", time.Now().UnixNano()),
		Tool:         core.CanvasStrokeToolBrush,
		Color:        s.brushColor.GetUntracked(),
		Width:        s.brushWidth.GetUntracked(),
		Opacity:      1,
		TargetItemID: s.nodeID,
		Points:       pts,
		CreatedAt:    time.Now().UnixMilli(),
	}
	s.renderGen.Add(1)
}

func (s *drawModalState) HandleMouseMove(ev nsgocore.MouseEvent) {
	t := s.tool.GetUntracked()
	if t == canvasToolBrush || t == canvasToolEraser {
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
		s.camX = s.dragStartCamX - dx/s.zoom
		s.camY = s.dragStartCamY - dy/s.zoom
		s.renderGen.Add(1)
	case canvasModeBrush:
		live := s.liveStroke
		if live == nil {
			return
		}
		n, ok := s.node()
		if !ok || n.W <= 0 || n.H <= 0 {
			return
		}
		lx, ly := s.screenToNodeLocal(float64(ev.Position.X), float64(ev.Position.Y))
		rawX := max(0.0, min(1.0, lx/n.W))
		rawY := max(0.0, min(1.0, ly/n.H))
		snap := currentStylusSnapshot()
		tSec := time.Since(s.strokeStartTime).Seconds()
		if s.smoother == nil {
			s.smoother = newStrokeSmoother(true)
		}
		np := s.smoother.Sample(rawX, rawY, snap.Pressure, snap.HasTablet, tSec)
		np.X = max(0.0, min(1.0, np.X))
		np.Y = max(0.0, min(1.0, np.Y))
		if cnt := len(live.Points); cnt > 0 {
			last := live.Points[cnt-1]
			if math.Hypot(np.X-last.X, np.Y-last.Y) < 0.002 {
				return
			}
		}
		live.Points = append(live.Points, np)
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

func (s *drawModalState) HandleMouseLeave(ev nsgocore.MouseEvent) {
	if s.hasCursor {
		s.hasCursor = false
		s.renderGen.Add(1)
	}
	if s.mode != canvasModeIdle && ev.PressedButton == nsgocore.MouseButtonNone {
		s.finishInteraction()
	}
}

func (s *drawModalState) HandleMouseUp(ev nsgocore.MouseButtonEvent) {
	if s.mode == canvasModeIdle {
		return
	}
	if ev.Button == s.activeButton || ev.Clicks == 0 {
		s.finishInteraction()
	}
}

func (s *drawModalState) finishInteraction() {
	mode := s.mode
	s.mode = canvasModeIdle
	s.activeButton = nsgocore.MouseButtonNone
	s.hasLastErasePos = false
	s.smoother = nil

	switch mode {
	case canvasModeBrush:
		live := s.liveStroke
		s.liveStroke = nil
		if live != nil && len(live.Points) > 0 {
			s.pushUndo(s.strokes)
			finished := *live
			finished.Points = simplifyStrokePoints(slices.Clone(live.Points), 0.0016)
			s.strokes = append(s.strokes, finished)
			s.strokesRev++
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

type drawModalGPURenderer struct {
	cx     *nsgocore.Scope
	ws     *Workspace
	state  *drawModalState
	colors ui.Colors

	dev         *gpu.Device
	cardPipe    *gpu.Pipeline
	strokePipe  *gpu.Pipeline
	uniformRing *gpu.RingBuffer
	cardDynBG   *gpu.BindGroup
	strokeBG    *gpu.BindGroup
	cardTexBGL  *gpu.BindGroupLayout
	sampler     *gpu.Sampler
	fallbackTex *gpu.Texture
	fallbackBG  *gpu.BindGroup
	texCache    map[string]*gpuTextureEntry

	committedBuf     *gpu.Buffer
	committedBufCap  uint64
	committedBytes   []byte
	cachedStrokesRev int
	committedCount   uint32

	dynBuf     *gpu.Buffer
	dynBufCap  uint64
	scratchVtx []byte

	physW   int
	physH   int
	dirty   bool
	lastGen uint64
}

func newDrawModalGPURenderer(cx *nsgocore.Scope, ws *Workspace, st *drawModalState, colors ui.Colors) *drawModalGPURenderer {
	return &drawModalGPURenderer{
		cx:               cx,
		ws:               ws,
		state:            st,
		colors:           colors,
		texCache:         make(map[string]*gpuTextureEntry),
		cachedStrokesRev: -1,
		dirty:            true,
	}
}

func (r *drawModalGPURenderer) OnResize(w, h int) {
	if w > 0 && h > 0 && (w != r.physW || h != r.physH) {
		r.physW = w
		r.physH = h
		r.dirty = true
	}
}

func (r *drawModalGPURenderer) OnDeviceLost(_ gpu.DeviceLostEvent) {
	r.dev = nil
	r.cardPipe = nil
	r.strokePipe = nil
	r.uniformRing = nil
	r.committedBuf = nil
	r.committedBufCap = 0
	r.cachedStrokesRev = -1
	r.dynBuf = nil
	r.dynBufCap = 0
	clear(r.texCache)
	r.dirty = true
}

func (r *drawModalGPURenderer) OnReady(dev *gpu.Device) {
	r.dev = dev
	r.committedBuf = nil
	r.committedBufCap = 0
	r.cachedStrokesRev = -1
	r.dynBuf = nil
	r.dynBufCap = 0
	clear(r.texCache)
	r.dirty = true

	_, cardMod, strokeMod := canvasGPUShaderModules()
	fmtColor := dev.SurfaceFormat()

	ring, err := dev.CreateRingBuffer(r.cx, gpu.RingBufferDesc{
		Label:    "draw-modal-uniform-ring",
		SlotSize: 64 * 1024,
		Usage:    gpu.UsageUniform,
		Retained: true,
	})
	if err != nil {
		return
	}
	r.uniformRing = ring

	dynUniformBGL, err := dev.CreateBindGroupLayout(r.cx, []gpu.BindGroupLayoutEntry{
		{Binding: 0, Visibility: gpu.StageVertex | gpu.StageFragment, Type: gpu.BindingUniform, HasDynamicOffset: true},
	})
	if err != nil {
		return
	}
	cardTexBGL, err := dev.CreateBindGroupLayout(r.cx, []gpu.BindGroupLayoutEntry{
		{Binding: 0, Visibility: gpu.StageFragment, Type: gpu.BindingTexture},
		{Binding: 1, Visibility: gpu.StageFragment, Type: gpu.BindingSampler},
	})
	if err != nil {
		return
	}
	r.cardTexBGL = cardTexBGL

	r.cardDynBG, err = dev.CreateBindGroup(r.cx, dynUniformBGL, []gpu.BindGroupEntry{
		{Binding: 0, Buffer: ring.Buffer(), Size: 80},
	})
	if err != nil {
		return
	}
	r.strokeBG, err = dev.CreateBindGroup(r.cx, dynUniformBGL, []gpu.BindGroupEntry{
		{Binding: 0, Buffer: ring.Buffer(), Size: 32},
	})
	if err != nil {
		return
	}

	r.sampler, err = dev.CreateSampler(r.cx, gpu.SamplerDesc{
		Label:        "draw-modal-sampler",
		MinFilter:    gpu.FilterLinear,
		MagFilter:    gpu.FilterLinear,
		MipmapFilter: gpu.FilterLinear,
		AddressU:     gpu.AddressClampToEdge,
		AddressV:     gpu.AddressClampToEdge,
		Retained:     true,
	})
	if err != nil {
		return
	}
	r.fallbackTex, err = dev.CreateTexture(r.cx, gpu.TextureDesc{
		Label:    "draw-modal-fallback",
		Width:    1,
		Height:   1,
		Format:   gpu.FormatRGBA8Unorm,
		Usage:    gpu.TextureSampled | gpu.TextureCopyDst,
		Retained: true,
	})
	if err != nil {
		return
	}
	r.fallbackBG, err = dev.CreateBindGroup(r.cx, cardTexBGL, []gpu.BindGroupEntry{
		{Binding: 0, Texture: r.fallbackTex},
		{Binding: 1, Sampler: r.sampler},
	})
	if err != nil {
		return
	}

	r.cardPipe, err = dev.CreatePipeline(r.cx, gpu.PipelineDesc{
		Label:    "draw-modal-card-pipe",
		Vertex:   gpu.ShaderStage{Module: cardMod, EntryPoint: "vs_main"},
		Fragment: gpu.ShaderStage{Module: cardMod, EntryPoint: "fs_main"},
		Layouts:  []*gpu.BindGroupLayout{dynUniformBGL, cardTexBGL},
		Primitive: gpu.PrimitiveState{
			Topology: gpu.TopologyTriangleList,
		},
		Targets: []gpu.ColorTargetState{{
			Format: fmtColor,
			Blend:  gpu.BlendAlpha(),
		}},
	})
	if err != nil {
		return
	}
	r.strokePipe, err = dev.CreatePipeline(r.cx, gpu.PipelineDesc{
		Label:    "draw-modal-stroke-pipe",
		Vertex:   gpu.ShaderStage{Module: strokeMod, EntryPoint: "vs_main"},
		Fragment: gpu.ShaderStage{Module: strokeMod, EntryPoint: "fs_main"},
		Layouts:  []*gpu.BindGroupLayout{dynUniformBGL},
		VertexBuffers: []gpu.VertexBufferLayout{{
			Stride: gpuStrokeVertexStride,
			Attributes: []gpu.VertexAttribute{
				{Location: 0, Offset: 0, Format: gpu.VertexFloat32x2},
				{Location: 1, Offset: 2 * 4, Format: gpu.VertexFloat32x2},
				{Location: 2, Offset: 4 * 4, Format: gpu.VertexFloat32x4},
			},
		}},
		Primitive: gpu.PrimitiveState{
			Topology: gpu.TopologyTriangleList,
		},
		Targets: []gpu.ColorTargetState{{
			Format: fmtColor,
			Blend:  gpu.BlendAlpha(),
		}},
	})
	if err != nil {
		return
	}
}

func (r *drawModalGPURenderer) ensureBuffer(buf **gpu.Buffer, capPtr *uint64, needed uint64, label string) bool {
	if needed == 0 || r.dev == nil {
		return false
	}
	if *buf != nil && *capPtr >= needed {
		return true
	}
	capBytes := max(uint64(128*1024), needed*2)
	b, err := r.dev.CreateBuffer(r.cx, gpu.BufferDesc{
		Label: label,
		Size:  capBytes,
		Usage: gpu.UsageVertex | gpu.UsageCopyDst,
	})
	if err != nil {
		return false
	}
	*buf = b
	*capPtr = capBytes
	return true
}

func (r *drawModalGPURenderer) textureForPath(path string) (*gpu.BindGroup, float32, bool) {
	if path == "" || r.dev == nil || r.cardTexBGL == nil || r.sampler == nil {
		return r.fallbackBG, 1, false
	}
	if ent, ok := r.texCache[path]; ok {
		if ent.bg != nil {
			return ent.bg, ent.aspect, true
		}
		return r.fallbackBG, 1, false
	}
	ent := &gpuTextureEntry{loading: true}
	r.texCache[path] = ent
	dev := r.dev
	run := func() {
		rgba, aspect, ok := decodeFileToRGBA(path, 2048)
		upload := func() {
			if r.cx.Disposed() || r.dev != dev {
				return
			}
			ent.loading = false
			if !ok || rgba == nil {
				ent.failed = true
				return
			}
			tex, err := dev.CreateTexture(r.cx, gpu.TextureDesc{
				Label:    "draw-modal-tex",
				Width:    uint32(rgba.Bounds().Dx()),
				Height:   uint32(rgba.Bounds().Dy()),
				Format:   gpu.FormatRGBA8Unorm,
				Usage:    gpu.TextureSampled | gpu.TextureCopyDst,
				Retained: true,
			})
			if err != nil {
				ent.failed = true
				return
			}
			dev.WriteTextureRGBA(tex, 0, 0, rgba)
			bg, err := dev.CreateBindGroup(r.cx, r.cardTexBGL, []gpu.BindGroupEntry{
				{Binding: 0, Texture: tex},
				{Binding: 1, Sampler: r.sampler},
			})
			if err != nil {
				ent.failed = true
				return
			}
			ent.tex = tex
			ent.bg = bg
			ent.aspect = aspect
			r.dirty = true
		}
		if r.ws != nil && !r.ws.syncLoad {
			r.ws.postUI(upload)
		} else {
			upload()
		}
	}
	if r.ws != nil && r.ws.syncLoad {
		run()
	} else {
		go run()
	}
	if ent.bg != nil {
		return ent.bg, ent.aspect, true
	}
	return r.fallbackBG, 1, false
}

func (r *drawModalGPURenderer) rebuildCommitted() {
	if r.state.strokesRev == r.cachedStrokesRev && (len(r.committedBytes) == 0 || r.committedBuf != nil) {
		return
	}
	r.cachedStrokesRev = r.state.strokesRev
	r.committedBytes = r.committedBytes[:0]
	for _, sk := range r.state.strokes {
		if len(sk.Points) == 0 {
			continue
		}
		cr, cg, cb, ca := colorToRGBAf(parseCanvasColor(sk.Color, sk.Opacity))
		tessellateStroke(&r.committedBytes, sk.Points, sk.Width*0.5, 0.012, cr, cg, cb, ca)
	}
	r.committedCount = uint32(len(r.committedBytes) / gpuStrokeVertexStride)
	if len(r.committedBytes) > 0 && r.ensureBuffer(&r.committedBuf, &r.committedBufCap, uint64(len(r.committedBytes)), "draw-modal-committed") {
		r.dev.WriteBuffer(r.committedBuf, 0, r.committedBytes)
	}
}

func (r *drawModalGPURenderer) OnFrame(frame *gpu.Frame) {
	if r.dev == nil || r.cardPipe == nil || r.strokePipe == nil || r.uniformRing == nil {
		return
	}
	gen := r.state.renderGen.Load()
	if !r.dirty && gen == r.lastGen {
		return
	}
	r.dirty = false
	r.lastGen = gen

	n, ok := r.state.node()
	if !ok {
		return
	}
	vw := float32(max(1.0, r.state.viewportW))
	vh := float32(max(1.0, r.state.viewportH))
	surfW, surfH := r.dev.SurfaceSize()
	if surfW <= 0 || surfH <= 0 {
		surfW, surfH = r.physW, r.physH
	}
	if surfW <= 0 || surfH <= 0 {
		surfW = int(math.Ceil(float64(vw)))
		surfH = int(math.Ceil(float64(vh)))
	}
	scaleX := float64(surfW) / float64(vw)
	scaleY := float64(surfH) / float64(vh)

	nx, ny, nw, nh := r.state.nodeRectOnScreen(n)
	r.rebuildCommitted()

	var imgPath string
	if n.Kind != core.CanvasNodeKindBoard && n.ItemID != "" && r.ws != nil {
		if it, found := r.ws.CanvasItemByID(n.ItemID); found {
			imgPath = r.ws.ItemImagePathCached(it)
		}
	}
	texBG, aspect, hasTex := r.textureForPath(imgPath)
	cardU, cardOff, err := r.uniformRing.Alloc(80)
	if err != nil {
		return
	}
	bR, bG, bB, bA := colorToRGBAf(r.colors.Border())
	hasTexF := float32(0.0)
	fR, fG, fB, fA := float32(1), float32(1), float32(1), float32(1)
	if n.Kind != core.CanvasNodeKindBoard && hasTex {
		hasTexF = 1.0
	} else if n.Kind != core.CanvasNodeKindBoard {
		fR, fG, fB, fA = colorToRGBAf(r.colors.Surface())
	}
	packFloats(cardU.Data,
		vw, vh, 0, 0,
		float32(nx), float32(ny), float32(nw), float32(nh),
		10.0, 1.0, aspect, hasTexF,
		bR, bG, bB, bA,
		fR, fG, fB, fA,
	)

	strokeScale := max(0.4, min(n.W, n.H)/320.0) * r.state.zoom
	committedU, committedOff, err := r.uniformRing.Alloc(32)
	if err != nil {
		return
	}
	packFloats(committedU.Data, vw, vh, float32(nx), float32(ny), float32(nw), float32(nh), float32(strokeScale), 0)

	screenU, screenOff, err := r.uniformRing.Alloc(32)
	if err != nil {
		return
	}
	packFloats(screenU.Data, vw, vh, 0, 0, 1, 1, 1, 0)

	r.scratchVtx = r.scratchVtx[:0]
	var liveCount uint32
	if live := r.state.liveStroke; live != nil && len(live.Points) > 0 {
		cr, cg, cb, ca := colorToRGBAf(parseCanvasColor(live.Color, live.Opacity))
		pts := make([]core.CanvasStrokePoint, len(live.Points))
		for i, p := range live.Points {
			pts[i] = core.CanvasStrokePoint{X: nx + p.X*nw, Y: ny + p.Y*nh, P: p.P}
		}
		tessellateScreenStroke(&r.scratchVtx, pts, live.Width*strokeScale*0.5, cr, cg, cb, ca)
		liveCount = uint32(len(r.scratchVtx) / gpuStrokeVertexStride)
	}
	cursorStart := liveCount
	if r.state.hasCursor {
		t := r.state.tool.GetUntracked()
		if t == canvasToolBrush || t == canvasToolEraser {
			bw := r.state.brushWidth.GetUntracked()
			rad := float32(bw * strokeScale * 0.5)
			if t == canvasToolEraser {
				rad = float32(max(12.0, bw*0.75))
			}
			if rad < 3 {
				rad = 3
			}
			cxPt := float32(r.state.cursorPt.X)
			cyPt := float32(r.state.cursorPt.Y)
			appendRing(&r.scratchVtx, cxPt, cyPt, rad, 2.2, 1, 1, 1, 0.85, 24)
			if t == canvasToolEraser {
				dr, dg, db, _ := colorToRGBAf(r.colors.Danger())
				appendRing(&r.scratchVtx, cxPt, cyPt, rad, 1.2, dr, dg, db, 0.9, 24)
			} else {
				br, bg, bb, _ := colorToRGBAf(parseCanvasColor(r.state.brushColor.GetUntracked(), 1))
				appendRing(&r.scratchVtx, cxPt, cyPt, rad, 1.2, br, bg, bb, 0.95, 24)
			}
		}
	}
	cursorCount := uint32(len(r.scratchVtx)/gpuStrokeVertexStride) - cursorStart
	hasDyn := len(r.scratchVtx) > 0 && r.ensureBuffer(&r.dynBuf, &r.dynBufCap, uint64(len(r.scratchVtx)), "draw-modal-dyn")
	if hasDyn {
		r.dev.WriteBuffer(r.dynBuf, 0, r.scratchVtx)
	}

	scX := max(int32(0), int32(math.Floor(max(0, nx)*scaleX)))
	scY := max(int32(0), int32(math.Floor(max(0, ny)*scaleY)))
	scR := min(int32(surfW), int32(math.Ceil(min(float64(vw), nx+nw)*scaleX)))
	scB := min(int32(surfH), int32(math.Ceil(min(float64(vh), ny+nh)*scaleY)))
	hasValidScissor := scR > scX && scB > scY

	backdrop := nsgocore.Color(0x0E0E12F2)
	if !r.cx.Dark() {
		backdrop = nsgocore.Color(0xF3F4F6F5)
	}

	pass := frame.BeginRenderPass(gpu.RenderPassDesc{})
	pass.ClearColor(backdrop)

	pass.SetPipeline(r.cardPipe)
	pass.SetBindGroup(0, r.cardDynBG, cardOff)
	pass.SetBindGroup(1, texBG)
	pass.Draw(6, 0)

	if hasValidScissor && r.committedBuf != nil && r.committedCount > 0 {
		pass.SetPipeline(r.strokePipe)
		pass.SetScissor(scX, scY, scR-scX, scB-scY)
		pass.SetBindGroup(0, r.strokeBG, committedOff)
		pass.SetVertexBuffer(0, r.committedBuf, 0)
		pass.Draw(r.committedCount, 0)
	}

	if hasDyn {
		pass.SetPipeline(r.strokePipe)
		pass.SetBindGroup(0, r.strokeBG, screenOff)
		pass.SetVertexBuffer(0, r.dynBuf, 0)
		if liveCount > 0 && hasValidScissor {
			pass.SetScissor(scX, scY, scR-scX, scB-scY)
			pass.Draw(liveCount, 0)
		}
		if cursorCount > 0 {
			pass.SetScissor(0, 0, int32(max(1, surfW)), int32(max(1, surfH)))
			pass.Draw(cursorCount, cursorStart)
		}
	}

	pass.End()
	frame.Submit()
}

func renderCanvasDrawModal(cx *nsgocore.Scope, host *Host, ws *Workspace, ctrl *canvasController, tr *i18n.Bundle) nsgocore.Node {
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		nodeID := ctrl.editingDrawNodeID.Get()
		if nodeID == "" {
			return nil
		}
		colors := ui.ColorsOf(cx)
		st := newDrawModalState(cx, ws, ctrl, nodeID)
		renderer := newDrawModalGPURenderer(cx, ws, st, colors)

		cx.OnKey("b", func() { st.SetTool(canvasToolBrush) })
		cx.OnKey("e", func() { st.SetTool(canvasToolEraser) })
		cx.OnKey("h", func() { st.SetTool(canvasToolPan) })
		cx.OnKey("mod+z", func() { st.Undo() })
		cx.OnKey("mod+shift+z", func() { st.Redo() })

		title := tr.T("canvas.editDraw")
		if nd, ok := st.node(); ok && nd.Label != "" {
			title = nd.Label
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
					Width:          nsgocore.Pt(24),
					Height:         nsgocore.Pt(24),
					CornerRadius:   12,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
				},
				StyleFunc: func() nsgocore.Style {
					if st.brushColor.Get() == colHex {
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
							Width:        nsgocore.Pt(16),
							Height:       nsgocore.Pt(16),
							CornerRadius: 8,
							Background:   parseCanvasColor(colHex, 1),
							BorderWidth:  1.5,
						},
						StyleFunc: func() nsgocore.Style {
							if st.brushColor.Get() == colHex {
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
			dotSize := nsgocore.Points(max(4.0, min(14.0, wVal*0.6+2)))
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
					Width:          nsgocore.Pt(26),
					Height:         nsgocore.Pt(26),
					CornerRadius:   6,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
				},
				StyleFunc: func() nsgocore.Style {
					if st.brushWidth.Get() == wVal {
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
					OnPinch:      st.HandlePinch,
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
							ctrl.CloseDrawEditor()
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
								Gap:          6,
								Padding:      nsgocore.Symmetric(6, 12),
								CornerRadius: 12,
								BorderWidth:  1,
								Shadows: []nsgocore.BoxShadow{
									{Offset: nsgocore.Point{Y: 6}, Blur: 20, Color: ui.Black(0.22)},
								},
							},
							StyleFunc: func() nsgocore.Style {
								return nsgocore.Style{Background: colors.Surface(), BorderColor: colors.Border()}
							},
							Children: []nsgocore.Node{
								toolBtn("canvas-draw-tool-brush", tr.T("canvas.toolBrush"), icons.Brush, func() bool { return st.tool.Get() == canvasToolBrush }, func() { st.SetTool(canvasToolBrush) }),
								toolBtn("canvas-draw-tool-eraser", tr.T("canvas.toolEraser"), icons.Eraser, func() bool { return st.tool.Get() == canvasToolEraser }, func() { st.SetTool(canvasToolEraser) }),
								toolBtn("canvas-draw-tool-pan", tr.T("canvas.toolPan"), icons.Hand, func() bool { return st.tool.Get() == canvasToolPan }, func() { st.SetTool(canvasToolPan) }),
								nsgocore.View{
									Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(18), Margin: nsgocore.Symmetric(0, 4)},
									StyleFunc: ui.Filled(colors.Border),
								},
								nsgocore.View{
									Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 3},
									Children: swatchNodes,
								},
								nsgocore.View{
									Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(18), Margin: nsgocore.Symmetric(0, 4)},
									StyleFunc: ui.Filled(colors.Border),
								},
								nsgocore.View{
									Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 2},
									Children: widthNodes,
								},
								nsgocore.View{
									Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(18), Margin: nsgocore.Symmetric(0, 4)},
									StyleFunc: ui.Filled(colors.Border),
								},
								toolBtn("canvas-draw-undo", tr.T("canvas.undo"), icons.Undo, nil, func() { st.Undo() }),
								toolBtn("canvas-draw-redo", tr.T("canvas.redo"), icons.Redo, nil, func() { st.Redo() }),
								toolBtn("canvas-draw-fit", tr.T("canvas.fitView"), icons.Maximize, nil, func() { st.fitToViewport() }),
								appui.GhostIconButton("canvas-clear-strokes", icons.Trash, tr.T("canvas.clearStrokes"), 26, func() { st.ClearAll() }),
							},
						},
					},
				},
			},
		}
	})
}
