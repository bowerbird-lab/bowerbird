package nsapp

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"bowerbird/core"
	"bowerbird/internal/i18n"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	canvasToolSelect = "select"
	canvasToolPan    = "pan"
	canvasToolBrush  = "brush"
	canvasToolEraser = "eraser"

	brushTargetCanvas = "canvas"
	brushTargetImage  = "image"

	canvasMinZoom = 0.1
	canvasMaxZoom = 4.0

	canvasMinNodeW = 64.0
	canvasMinNodeH = 48.0

	canvasHandleHitRadius = 12.0
	canvasPortHitRadius   = 13.0
	canvasEdgeHitRadius   = 9.0
	canvasDragDeadzoneSq  = 9.0

	defaultBrushColor = "#EF4444"
	defaultBrushWidth = 6.0
)

type canvasInteractionMode uint8

const (
	canvasModeIdle canvasInteractionMode = iota
	canvasModePan
	canvasModeMoveNodes
	canvasModeResizeNode
	canvasModeMarquee
	canvasModeBrush
	canvasModeErase
	canvasModeLink
)

type canvasPortSide uint8

const (
	portSideNone canvasPortSide = iota
	portSideLeft
	portSideRight
)

type canvasPortHit struct {
	NodeID string
	Side   canvasPortSide
}

type canvasLiveLink struct {
	FromNodeID string
	FromSide   canvasPortSide
	CurX       float64
	CurY       float64
	SnapNodeID string
}

type canvasPendingLinkMenu struct {
	FromNodeID string
	FromSide   canvasPortSide
	WorldX     float64
	WorldY     float64
}

type canvasResizeHandle uint8

const (
	resizeHandleNone canvasResizeHandle = iota
	resizeHandleNW
	resizeHandleNE
	resizeHandleSW
	resizeHandleSE
)

type canvasMarqueeRect struct {
	X0 float64
	Y0 float64
	X1 float64
	Y1 float64
}

var canvasBrushColors = []string{
	"#EF4444",
	"#F97316",
	"#EAB308",
	"#22C55E",
	"#3B82F6",
	"#A855F7",
	"#FFFFFF",
	"#111827",
}

var canvasBrushWidths = []float64{2, 4, 8, 16, 28}

var canvasAISizes = []string{"1024x1024", "1024x1536", "1536x1024"}

func parseCanvasColor(hexStr string, opacity float64) nsgocore.Color {
	s := strings.TrimPrefix(strings.TrimSpace(hexStr), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	var r, g, b uint8 = 239, 68, 68
	if len(s) == 6 {
		if v, err := strconv.ParseUint(s, 16, 32); err == nil {
			r = uint8(v >> 16)
			g = uint8(v >> 8)
			b = uint8(v)
		}
	}
	a := 1.0
	if opacity > 0 && opacity < 1 {
		a = opacity
	}
	return nsgocore.Color((uint32(r) << 24) | (uint32(g) << 16) | (uint32(b) << 8) | uint32(math.Round(a*255)))
}

func clampZoom(z float64) float64 {
	if math.IsNaN(z) || math.IsInf(z, 0) || z <= 0 {
		return 1.0
	}
	if z < canvasMinZoom {
		return canvasMinZoom
	}
	if z > canvasMaxZoom {
		return canvasMaxZoom
	}
	return z
}

func findCanvasNode(nodes []core.CanvasNode, id string) (core.CanvasNode, int, bool) {
	for i, n := range nodes {
		if n.ID == id {
			return n, i, true
		}
	}
	return core.CanvasNode{}, -1, false
}

func nodeStrokes(strokes []core.CanvasStroke, nodeID string) []core.CanvasStroke {
	if nodeID == "" {
		return nil
	}
	var out []core.CanvasStroke
	for _, s := range strokes {
		if s.TargetItemID == nodeID {
			out = append(out, s)
		}
	}
	return out
}

func sortCanvasNodesByZ(nodes []core.CanvasNode) []core.CanvasNode {
	out := slices.Clone(nodes)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].ZOrder < out[j].ZOrder
	})
	return out
}

func distPointToSeg(px, py, ax, ay, bx, by float64) float64 {
	dx := bx - ax
	dy := by - ay
	l2 := dx*dx + dy*dy
	if l2 <= 1e-6 {
		return math.Hypot(px-ax, py-ay)
	}
	t := ((px-ax)*dx + (py-ay)*dy) / l2
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return math.Hypot(px-(ax+t*dx), py-(ay+t*dy))
}

func orient2D(ax, ay, bx, by, cx, cy float64) float64 {
	return (bx-ax)*(cy-ay) - (by-ay)*(cx-ax)
}

func onSeg(ax, ay, bx, by, px, py float64) bool {
	return px >= min(ax, bx)-1e-6 && px <= max(ax, bx)+1e-6 &&
		py >= min(ay, by)-1e-6 && py <= max(ay, by)+1e-6
}

func segsIntersect(ax, ay, bx, by, cx, cy, dx, dy float64) bool {
	o1 := orient2D(ax, ay, bx, by, cx, cy)
	o2 := orient2D(ax, ay, bx, by, dx, dy)
	o3 := orient2D(cx, cy, dx, dy, ax, ay)
	o4 := orient2D(cx, cy, dx, dy, bx, by)
	if (o1 > 0 && o2 < 0 || o1 < 0 && o2 > 0) && (o3 > 0 && o4 < 0 || o3 < 0 && o4 > 0) {
		return true
	}
	if math.Abs(o1) <= 1e-6 && onSeg(ax, ay, bx, by, cx, cy) {
		return true
	}
	if math.Abs(o2) <= 1e-6 && onSeg(ax, ay, bx, by, dx, dy) {
		return true
	}
	if math.Abs(o3) <= 1e-6 && onSeg(cx, cy, dx, dy, ax, ay) {
		return true
	}
	if math.Abs(o4) <= 1e-6 && onSeg(cx, cy, dx, dy, bx, by) {
		return true
	}
	return false
}

func distSegToSeg(ax, ay, bx, by, cx, cy, dx, dy float64) float64 {
	if segsIntersect(ax, ay, bx, by, cx, cy, dx, dy) {
		return 0
	}
	d1 := distPointToSeg(ax, ay, cx, cy, dx, dy)
	d2 := distPointToSeg(bx, by, cx, cy, dx, dy)
	d3 := distPointToSeg(cx, cy, ax, ay, bx, by)
	d4 := distPointToSeg(dx, dy, ax, ay, bx, by)
	return min(min(d1, d2), min(d3, d4))
}

type canvasController struct {
	ws  *Workspace
	ref *nsgocore.Ref

	tool        *nsgocore.Signal[string]
	brushTarget *nsgocore.Signal[string]
	brushColor  *nsgocore.Signal[string]
	brushWidth  *nsgocore.Signal[float64]
	selectedIDs *nsgocore.Signal[[]string]
	aiBarOpen   *nsgocore.Signal[bool]
	aiPrompt    *nsgocore.Signal[string]
	aiSize      *nsgocore.Signal[string]
	arrangeOpen *nsgocore.Signal[bool]

	cameraSig         *nsgocore.Signal[core.CanvasCamera]
	nodesSig          *nsgocore.Signal[[]core.CanvasNode]
	edgesSig          *nsgocore.Signal[[]core.CanvasEdge]
	selectedEdgeID    *nsgocore.Signal[string]
	editingTextNodeID *nsgocore.Signal[string]
	editingDrawNodeID *nsgocore.Signal[string]
	pendingLinkMenu   *nsgocore.Signal[*canvasPendingLinkMenu]
	hoverNodeID       *nsgocore.Signal[string]
	hoverPortSig      *nsgocore.Signal[canvasPortHit]
	strokesRev        *nsgocore.Signal[int]
	marqueeSig        *nsgocore.Signal[*canvasMarqueeRect]
	cursorStyleSig    *nsgocore.Signal[nsgocore.Cursor]
	hoverHandleSig    *nsgocore.Signal[canvasResizeHandle]
	emptySig          *nsgocore.Signal[bool]

	cursorPt      nsgocore.Point
	hasCursor     bool
	strokes       []core.CanvasStroke
	strokeCounts  map[string]int
	liveStroke    *core.CanvasStroke
	liveLink      *canvasLiveLink
	lastCanvasID  string
	lastSyncedRev int
	syncingLocal  bool

	viewportW float64
	viewportH float64

	undoStack []core.CanvasData
	redoStack []core.CanvasData

	mode            canvasInteractionMode
	activeButton    nsgocore.MouseButton
	spaceHeld       bool
	pinchActive     bool
	pinchBaseZoom   float64
	dragStartScreen nsgocore.Point
	dragStartCam    core.CanvasCamera
	dragNodeOrigins map[string]core.CanvasStrokePoint
	resizeNodeID    string
	resizeHandle    canvasResizeHandle
	resizeStartNode core.CanvasNode
	resizeAspect    float64
	marqueeBaseSel  []string
	dragMoved       bool
	dragSnapshot    *core.CanvasData
	eraseSnapshot   *core.CanvasData
	eraseChanged    bool
	lastErasePos    nsgocore.Point
	hasLastErasePos bool
	smoother        *strokeSmoother
	strokeStartTime time.Time

	renderGen atomic.Uint64

	camTimerMu sync.Mutex
	camTimer   *time.Timer
	disposed   bool
}

func (c *canvasController) markRenderDirty() {
	c.renderGen.Add(1)
}

func newCanvasController(cx *nsgocore.Scope, ws *Workspace) *canvasController {
	ensureStylusMonitor()
	defaultSize := "1024x1024"
	if ws != nil && ws.svc != nil {
		if cfg := ws.svc.GetAIImageSettings(); cfg.DefaultSize != "" {
			defaultSize = cfg.DefaultSize
		}
	}
	c := &canvasController{
		ws:  ws,
		ref: &nsgocore.Ref{},

		tool:        nsgocore.NewSignal(cx, canvasToolSelect),
		brushTarget: nsgocore.NewSignal(cx, brushTargetCanvas),
		brushColor:  nsgocore.NewSignal(cx, defaultBrushColor),
		brushWidth:  nsgocore.NewSignal(cx, defaultBrushWidth),
		selectedIDs: nsgocore.NewSignalFunc[[]string](cx, nil, slices.Equal[[]string]),
		aiBarOpen:   nsgocore.NewSignal(cx, false),
		aiPrompt:    nsgocore.NewSignal(cx, ""),
		aiSize:      nsgocore.NewSignal(cx, defaultSize),
		arrangeOpen: nsgocore.NewSignal(cx, false),

		cameraSig: nsgocore.NewSignalFunc(cx, core.CanvasCamera{Zoom: 1}, func(a, b core.CanvasCamera) bool {
			return a.X == b.X && a.Y == b.Y && a.Zoom == b.Zoom
		}),
		nodesSig:          nsgocore.NewSignalFunc[[]core.CanvasNode](cx, nil, nil),
		edgesSig:          nsgocore.NewSignalFunc[[]core.CanvasEdge](cx, nil, nil),
		selectedEdgeID:    nsgocore.NewSignal(cx, ""),
		editingTextNodeID: nsgocore.NewSignal(cx, ""),
		editingDrawNodeID: nsgocore.NewSignal(cx, ""),
		pendingLinkMenu:   nsgocore.NewSignal[*canvasPendingLinkMenu](cx, nil),
		hoverNodeID:       nsgocore.NewSignal(cx, ""),
		hoverPortSig:      nsgocore.NewSignal(cx, canvasPortHit{}),
		strokesRev:        nsgocore.NewSignal(cx, 0),
		marqueeSig:        nsgocore.NewSignal[*canvasMarqueeRect](cx, nil),
		cursorStyleSig:    nsgocore.NewSignal(cx, nsgocore.CursorDefault),
		hoverHandleSig: nsgocore.NewSignal(cx, resizeHandleNone),
		emptySig:       nsgocore.NewSignal(cx, true),

		strokeCounts: make(map[string]int),
		viewportW:    900,
		viewportH:    640,
	}

	cx.Effect(func() {
		if ws.canvasSelectedNodeIDs != nil {
			ws.canvasSelectedNodeIDs.Set(slices.Clone(c.selectedIDs.Get()))
		}
		c.markRenderDirty()
	})

	cx.Effect(func() {
		_ = c.brushColor.Get()
		_ = c.brushWidth.Get()
		_ = c.tool.Get()
		_ = c.cameraSig.Get()
		_ = c.nodesSig.Get()
		_ = c.edgesSig.Get()
		_ = c.selectedEdgeID.Get()
		_ = c.hoverNodeID.Get()
		_ = c.hoverPortSig.Get()
		_ = c.strokesRev.Get()
		_ = c.marqueeSig.Get()
		_ = c.hoverHandleSig.Get()
		c.markRenderDirty()
	})

	cx.Effect(func() {
		rev := 0
		if ws.canvasRev != nil {
			rev = ws.canvasRev.Get()
		}
		cur := ws.activeCanvas.Get()
		if c.syncingLocal {
			c.lastSyncedRev = rev
			return
		}
		c.syncFromActiveCanvas(cur, rev)
	})

	return c
}

func (c *canvasController) syncFromActiveCanvas(cur *core.Canvas, rev int) {
	if cur == nil {
		if c.lastCanvasID != "" {
			c.cancelInteraction()
			c.lastCanvasID = ""
			c.lastSyncedRev = rev
			c.undoStack = nil
			c.redoStack = nil
			c.selectedIDs.Set(nil)
			c.selectedEdgeID.Set("")
			c.editingTextNodeID.Set("")
			c.editingDrawNodeID.Set("")
			c.applyToolState(nil)
			c.cameraSig.Set(core.CanvasCamera{Zoom: 1})
			c.nodesSig.Set(nil)
			c.edgesSig.Set(nil)
			c.strokes = nil
			c.rebuildStrokeCounts()
			c.strokesRev.Set(c.strokesRev.GetUntracked() + 1)
			c.emptySig.Set(true)
		}
		return
	}
	canvasSwitched := c.lastCanvasID != cur.ID
	if canvasSwitched {
		c.cancelInteraction()
		c.lastCanvasID = cur.ID
		c.undoStack = nil
		c.redoStack = nil
		c.selectedIDs.Set(nil)
		c.selectedEdgeID.Set("")
		c.editingTextNodeID.Set("")
		c.editingDrawNodeID.Set("")
		c.applyToolState(cur.Data.ToolState)
	} else if c.lastSyncedRev == rev {
		return
	}
	c.lastSyncedRev = rev

	cam := cur.Data.Camera
	cam.Zoom = clampZoom(cam.Zoom)
	c.cameraSig.Set(cam)

	sorted := sortCanvasNodesByZ(cur.Data.Nodes)
	c.nodesSig.Set(sorted)
	c.edgesSig.Set(slices.Clone(cur.Data.Edges))

	c.strokes = make([]core.CanvasStroke, len(cur.Data.Strokes))
	for i, s := range cur.Data.Strokes {
		sc := s
		sc.Points = slices.Clone(s.Points)
		c.strokes[i] = sc
	}
	c.rebuildStrokeCounts()
	c.strokesRev.Set(c.strokesRev.GetUntracked() + 1)
	c.emptySig.Set(len(sorted) == 0 && len(c.strokes) == 0)

	if !canvasSwitched {
		sel := c.selectedIDs.GetUntracked()
		if len(sel) > 0 {
			existing := make(map[string]bool, len(sorted))
			for _, n := range sorted {
				existing[n.ID] = true
			}
			kept := make([]string, 0, len(sel))
			for _, id := range sel {
				if existing[id] {
					kept = append(kept, id)
				}
			}
			if len(kept) != len(sel) {
				c.selectedIDs.Set(kept)
			}
		}
	}
}

func (c *canvasController) rebuildStrokeCounts() {
	clear(c.strokeCounts)
	for _, sk := range c.strokes {
		if sk.TargetItemID != "" {
			c.strokeCounts[sk.TargetItemID]++
		}
	}
}

func (c *canvasController) strokeCountForNode(nodeID string) int {
	return c.strokeCounts[nodeID]
}

func (c *canvasController) snapshotData() core.CanvasData {
	nodes := slices.Clone(c.nodesSig.GetUntracked())
	if nodes == nil {
		nodes = []core.CanvasNode{}
	}
	edges := slices.Clone(c.edgesSig.GetUntracked())
	if edges == nil {
		edges = []core.CanvasEdge{}
	}
	strokes := make([]core.CanvasStroke, len(c.strokes))
	for i, s := range c.strokes {
		sc := s
		sc.Points = slices.Clone(s.Points)
		strokes[i] = sc
	}
	return core.CanvasData{
		Version:   1,
		Camera:    c.cameraSig.GetUntracked(),
		ToolState: c.currentToolState(),
		Nodes:     nodes,
		Edges:     edges,
		Strokes:   strokes,
	}
}

func (c *canvasController) currentToolState() *core.CanvasToolState {
	return &core.CanvasToolState{
		Tool:        c.tool.GetUntracked(),
		BrushTarget: c.brushTarget.GetUntracked(),
		BrushColor:  c.brushColor.GetUntracked(),
		BrushWidth:  c.brushWidth.GetUntracked(),
	}
}

func (c *canvasController) applyToolState(ts *core.CanvasToolState) {
	tool := canvasToolSelect
	target := brushTargetCanvas
	col := defaultBrushColor
	width := defaultBrushWidth
	if ts != nil {
		switch ts.Tool {
		case canvasToolSelect, canvasToolPan, canvasToolBrush, canvasToolEraser:
			tool = ts.Tool
		}
		if ts.BrushTarget == brushTargetCanvas || ts.BrushTarget == brushTargetImage {
			target = ts.BrushTarget
		}
		if strings.TrimSpace(ts.BrushColor) != "" {
			col = ts.BrushColor
		}
		if ts.BrushWidth > 0 {
			width = ts.BrushWidth
		}
	}
	c.tool.Set(tool)
	c.brushTarget.Set(target)
	c.brushColor.Set(col)
	c.brushWidth.Set(width)
	if tool != canvasToolBrush && tool != canvasToolEraser {
		c.hasCursor = false
		c.markRenderDirty()
	}
	c.hoverHandleSig.Set(resizeHandleNone)
	c.updateCursor(nsgocore.Point{}, false)
}

func (c *canvasController) commitToolState() {
	if c.ws == nil || c.ws.activeCanvas == nil {
		return
	}
	cur := c.ws.activeCanvas.GetUntracked()
	if cur == nil {
		return
	}
	ts := c.currentToolState()
	c.ws.canvasEditMu.Lock()
	cp := *cur
	cp.Data.ToolState = ts
	c.syncingLocal = true
	c.ws.activeCanvas.Set(&cp)
	c.syncingLocal = false
	c.ws.canvasEditMu.Unlock()
	c.ws.ScheduleSaveCanvas(cp.ID, cp.Data)
}

func (c *canvasController) commitToWorkspace(persist bool) {
	if c.ws == nil || c.ws.activeCanvas == nil {
		return
	}
	cur := c.ws.activeCanvas.GetUntracked()
	if cur == nil {
		return
	}
	data := c.snapshotData()
	c.syncingLocal = true
	c.ws.MutateActiveCanvas(func(d *core.CanvasData) {
		*d = data
	}, persist)
	c.syncingLocal = false
	if c.ws.canvasRev != nil {
		c.lastSyncedRev = c.ws.canvasRev.GetUntracked()
	}
	c.emptySig.Set(len(data.Nodes) == 0 && len(data.Strokes) == 0)
}

func (c *canvasController) Dispose() {
	c.camTimerMu.Lock()
	c.disposed = true
	if c.camTimer != nil {
		c.camTimer.Stop()
		c.camTimer = nil
	}
	c.camTimerMu.Unlock()
}

func (c *canvasController) scheduleCameraCommit() {
	if c.ws == nil {
		return
	}
	if c.ws.syncLoad {
		c.commitCameraOnly(true)
		return
	}
	c.camTimerMu.Lock()
	if c.disposed {
		c.camTimerMu.Unlock()
		return
	}
	if c.camTimer != nil {
		c.camTimer.Stop()
	}
	c.camTimer = time.AfterFunc(150*time.Millisecond, func() {
		c.ws.postUI(func() {
			c.camTimerMu.Lock()
			disposed := c.disposed
			c.camTimer = nil
			c.camTimerMu.Unlock()
			if disposed || c.ws.isDisposed() {
				return
			}
			c.commitCameraOnly(true)
		})
	})
	c.camTimerMu.Unlock()
}

func (c *canvasController) commitCameraOnly(persist bool) {
	c.camTimerMu.Lock()
	if c.camTimer != nil {
		c.camTimer.Stop()
		c.camTimer = nil
	}
	c.camTimerMu.Unlock()
	if c.ws == nil || c.ws.activeCanvas == nil {
		return
	}
	cur := c.ws.activeCanvas.GetUntracked()
	if cur == nil {
		return
	}
	cam := c.cameraSig.GetUntracked()
	c.ws.canvasEditMu.Lock()
	cp := *cur
	cp.Data.Camera = cam
	c.syncingLocal = true
	c.ws.activeCanvas.Set(&cp)
	c.syncingLocal = false
	c.ws.canvasEditMu.Unlock()
	if persist {
		c.ws.ScheduleSaveCanvas(cp.ID, cp.Data)
	}
}

func (c *canvasController) pushUndo(snapshot core.CanvasData) {
	c.undoStack = append(c.undoStack, cloneCanvasData(snapshot))
	if len(c.undoStack) > 50 {
		c.undoStack = c.undoStack[len(c.undoStack)-50:]
	}
	c.redoStack = nil
}

func (c *canvasController) applyData(data core.CanvasData, persist bool) {
	cam := data.Camera
	cam.Zoom = clampZoom(cam.Zoom)
	c.cameraSig.Set(cam)
	sorted := sortCanvasNodesByZ(data.Nodes)
	c.nodesSig.Set(sorted)
	c.edgesSig.Set(slices.Clone(data.Edges))
	c.strokes = make([]core.CanvasStroke, len(data.Strokes))
	for i, s := range data.Strokes {
		sc := s
		sc.Points = slices.Clone(s.Points)
		c.strokes[i] = sc
	}
	c.rebuildStrokeCounts()
	c.strokesRev.Set(c.strokesRev.GetUntracked() + 1)
	c.emptySig.Set(len(sorted) == 0 && len(c.strokes) == 0)
	c.commitToWorkspace(persist)
}

func (c *canvasController) Undo() {
	c.finishInteraction()
	if len(c.undoStack) == 0 {
		return
	}
	prev := c.undoStack[len(c.undoStack)-1]
	c.undoStack = c.undoStack[:len(c.undoStack)-1]
	c.redoStack = append(c.redoStack, c.snapshotData())
	c.applyData(prev, true)
}

func (c *canvasController) Redo() {
	c.finishInteraction()
	if len(c.redoStack) == 0 {
		return
	}
	next := c.redoStack[len(c.redoStack)-1]
	c.redoStack = c.redoStack[:len(c.redoStack)-1]
	c.undoStack = append(c.undoStack, c.snapshotData())
	c.applyData(next, true)
}

func (c *canvasController) clearPendingLinkMenu() {
	if c.pendingLinkMenu.GetUntracked() != nil {
		c.pendingLinkMenu.Set(nil)
		c.markRenderDirty()
	}
}

func (c *canvasController) SetTool(t string) {
	c.finishInteraction()
	c.clearPendingLinkMenu()
	c.editingTextNodeID.Set("")
	c.tool.Set(t)
	if t != canvasToolBrush && t != canvasToolEraser {
		c.hasCursor = false
		c.markRenderDirty()
	}
	c.hoverHandleSig.Set(resizeHandleNone)
	c.updateCursor(nsgocore.Point{}, false)
	c.commitToolState()
}

func (c *canvasController) SetBrushTarget(target string) {
	c.brushTarget.Set(target)
	c.commitToolState()
}

func (c *canvasController) SetBrushColor(hex string) {
	c.brushColor.Set(hex)
	if c.tool.GetUntracked() != canvasToolBrush {
		c.SetTool(canvasToolBrush)
		return
	}
	c.commitToolState()
}

func (c *canvasController) SetBrushWidth(w float64) {
	c.brushWidth.Set(w)
	c.commitToolState()
}

func (c *canvasController) singleSelectedID() string {
	sel := c.selectedIDs.GetUntracked()
	if len(sel) == 1 {
		return sel[0]
	}
	return ""
}

func (c *canvasController) singleSelectedIDTracked() string {
	sel := c.selectedIDs.Get()
	if len(sel) == 1 {
		return sel[0]
	}
	return ""
}

func (c *canvasController) screenToWorld(sx, sy float64) (float64, float64) {
	cam := c.cameraSig.GetUntracked()
	zoom := clampZoom(cam.Zoom)
	return sx/zoom + cam.X, sy/zoom + cam.Y
}

func (c *canvasController) worldToScreen(wx, wy float64) (float64, float64) {
	cam := c.cameraSig.GetUntracked()
	zoom := clampZoom(cam.Zoom)
	return (wx - cam.X) * zoom, (wy - cam.Y) * zoom
}

func (c *canvasController) hitTestNode(wx, wy float64) (core.CanvasNode, bool) {
	nodes := c.nodesSig.GetUntracked()
	for i := len(nodes) - 1; i >= 0; i-- {
		n := nodes[i]
		if wx >= n.X && wx <= n.X+n.W && wy >= n.Y && wy <= n.Y+n.H {
			return n, true
		}
	}
	return core.CanvasNode{}, false
}

func (c *canvasController) nodePortScreenPos(n core.CanvasNode, side canvasPortSide) (float64, float64) {
	if side == portSideLeft {
		return c.worldToScreen(n.X, n.Y+n.H*0.5)
	}
	return c.worldToScreen(n.X+n.W, n.Y+n.H*0.5)
}

func (c *canvasController) hitTestPort(sx, sy float64) (core.CanvasNode, canvasPortSide) {
	if c.tool.GetUntracked() != canvasToolSelect {
		return core.CanvasNode{}, portSideNone
	}
	nodes := c.nodesSig.GetUntracked()
	sel := c.selectedIDs.GetUntracked()
	hoverID := c.hoverNodeID.GetUntracked()
	for i := len(nodes) - 1; i >= 0; i-- {
		n := nodes[i]
		if n.ID != hoverID && !slices.Contains(sel, n.ID) {
			continue
		}
		rx, ry := c.nodePortScreenPos(n, portSideRight)
		if math.Hypot(sx-rx, sy-ry) <= canvasPortHitRadius {
			return n, portSideRight
		}
		lx, ly := c.nodePortScreenPos(n, portSideLeft)
		if math.Hypot(sx-lx, sy-ly) <= canvasPortHitRadius {
			return n, portSideLeft
		}
	}
	return core.CanvasNode{}, portSideNone
}

func (c *canvasController) hitTestEdge(sx, sy float64) (core.CanvasEdge, bool) {
	edges := c.edgesSig.GetUntracked()
	if len(edges) == 0 {
		return core.CanvasEdge{}, false
	}
	nodes := c.nodesSig.GetUntracked()
	nodeMap := make(map[string]core.CanvasNode, len(nodes))
	for _, n := range nodes {
		nodeMap[n.ID] = n
	}
	for i := len(edges) - 1; i >= 0; i-- {
		e := edges[i]
		fromN, ok0 := nodeMap[e.FromNodeID]
		toN, ok1 := nodeMap[e.ToNodeID]
		if !ok0 || !ok1 {
			continue
		}
		x0, y0 := c.nodePortScreenPos(fromN, portSideRight)
		x1, y1 := c.nodePortScreenPos(toN, portSideLeft)
		if hitTestEdgeBezier(sx, sy, x0, y0, x1, y1, canvasEdgeHitRadius) {
			return e, true
		}
	}
	return core.CanvasEdge{}, false
}

func (c *canvasController) AddEdge(fromID, toID string) bool {
	if fromID == "" || toID == "" || fromID == toID {
		return false
	}
	edges := c.edgesSig.GetUntracked()
	for _, e := range edges {
		if e.FromNodeID == fromID && e.ToNodeID == toID {
			return false
		}
	}
	c.pushUndo(c.snapshotData())
	next := append(slices.Clone(edges), core.CanvasEdge{
		ID:         fmt.Sprintf("edge_%d", time.Now().UnixNano()),
		FromNodeID: fromID,
		ToNodeID:   toID,
		CreatedAt:  time.Now().UnixMilli(),
	})
	c.edgesSig.Set(next)
	c.commitToWorkspace(true)
	return true
}

func (c *canvasController) RemoveEdge(edgeID string) {
	if edgeID == "" {
		return
	}
	edges := c.edgesSig.GetUntracked()
	kept := make([]core.CanvasEdge, 0, len(edges))
	removed := false
	for _, e := range edges {
		if e.ID == edgeID {
			removed = true
			continue
		}
		kept = append(kept, e)
	}
	if !removed {
		return
	}
	c.pushUndo(c.snapshotData())
	c.edgesSig.Set(kept)
	if c.selectedEdgeID.GetUntracked() == edgeID {
		c.selectedEdgeID.Set("")
	}
	c.commitToWorkspace(true)
}

func (c *canvasController) ClearNodeEdges(nodeID string) {
	if nodeID == "" {
		return
	}
	edges := c.edgesSig.GetUntracked()
	kept := make([]core.CanvasEdge, 0, len(edges))
	removed := false
	for _, e := range edges {
		if e.FromNodeID == nodeID || e.ToNodeID == nodeID {
			removed = true
			continue
		}
		kept = append(kept, e)
	}
	if !removed {
		return
	}
	c.pushUndo(c.snapshotData())
	c.edgesSig.Set(kept)
	c.selectedEdgeID.Set("")
	c.commitToWorkspace(true)
}

func (c *canvasController) nodeHasEdges(nodeID string) bool {
	for _, e := range c.edgesSig.GetUntracked() {
		if e.FromNodeID == nodeID || e.ToNodeID == nodeID {
			return true
		}
	}
	return false
}

func (c *canvasController) AddBoardNode(defaultLabelPrefix, connectFromNodeID string) core.CanvasNode {
	var pos *core.CanvasStrokePoint
	return c.addBoardNodeInternal(defaultLabelPrefix, connectFromNodeID, portSideRight, pos)
}

func (c *canvasController) AddBoardNodeAt(defaultLabelPrefix, connectNodeID string, connectSide canvasPortSide, wx, wy float64) core.CanvasNode {
	pos := core.CanvasStrokePoint{X: wx, Y: wy}
	return c.addBoardNodeInternal(defaultLabelPrefix, connectNodeID, connectSide, &pos)
}

func (c *canvasController) addBoardNodeInternal(defaultLabelPrefix, connectNodeID string, connectSide canvasPortSide, dropPos *core.CanvasStrokePoint) core.CanvasNode {
	c.finishInteraction()
	c.clearPendingLinkMenu()
	nodes := c.nodesSig.GetUntracked()
	boardCount := 0
	maxZ := 0
	for _, n := range nodes {
		if n.Kind == core.CanvasNodeKindBoard {
			boardCount++
		}
		if n.ZOrder > maxZ {
			maxZ = n.ZOrder
		}
	}
	w, h := 480.0, 480.0
	cam := c.cameraSig.GetUntracked()
	zoom := clampZoom(cam.Zoom)
	posX := cam.X + (c.viewportW*0.5)/zoom - w*0.5
	posY := cam.Y + (c.viewportH*0.5)/zoom - h*0.5
	if dropPos != nil {
		if connectSide == portSideLeft {
			posX = dropPos.X - w
		} else {
			posX = dropPos.X
		}
		posY = dropPos.Y - h*0.5
	} else if connectNodeID != "" {
		if src, _, ok := findCanvasNode(nodes, connectNodeID); ok {
			posX = src.X + src.W + 84
			posY = src.Y
		}
	}
	label := fmt.Sprintf("%s %d", defaultLabelPrefix, boardCount+1)
	newNode := core.CanvasNode{
		ID:        fmt.Sprintf("brd_%d", time.Now().UnixNano()),
		Kind:      core.CanvasNodeKindBoard,
		MediaType: "board",
		Label:     label,
		X:         math.Round(posX),
		Y:         math.Round(posY),
		W:         w,
		H:         h,
		ZOrder:    maxZ + 1,
		Status:    core.CanvasNodeStatusDone,
		CreatedAt: time.Now().UnixMilli(),
	}
	c.pushUndo(c.snapshotData())
	c.nodesSig.Set(append(slices.Clone(nodes), newNode))
	if connectNodeID != "" {
		fromID, toID := connectNodeID, newNode.ID
		if connectSide == portSideLeft {
			fromID, toID = newNode.ID, connectNodeID
		}
		edges := c.edgesSig.GetUntracked()
		c.edgesSig.Set(append(slices.Clone(edges), core.CanvasEdge{
			ID:         fmt.Sprintf("edge_%d", time.Now().UnixNano()),
			FromNodeID: fromID,
			ToNodeID:   toID,
			CreatedAt:  time.Now().UnixMilli(),
		}))
	}
	c.selectedIDs.Set([]string{newNode.ID})
	c.selectedEdgeID.Set("")
	c.editingTextNodeID.Set(newNode.ID)
	c.commitToWorkspace(true)
	return newNode
}

func (c *canvasController) AddTextNode(defaultLabelPrefix, text, connectFromNodeID string) core.CanvasNode {
	var pos *core.CanvasStrokePoint
	return c.addTextNodeInternal(defaultLabelPrefix, text, connectFromNodeID, portSideRight, pos)
}

func (c *canvasController) AddTextNodeAt(defaultLabelPrefix, text, connectNodeID string, connectSide canvasPortSide, wx, wy float64) core.CanvasNode {
	pos := core.CanvasStrokePoint{X: wx, Y: wy}
	return c.addTextNodeInternal(defaultLabelPrefix, text, connectNodeID, connectSide, &pos)
}

func (c *canvasController) addTextNodeInternal(defaultLabelPrefix, text, connectNodeID string, connectSide canvasPortSide, dropPos *core.CanvasStrokePoint) core.CanvasNode {
	c.finishInteraction()
	c.clearPendingLinkMenu()
	nodes := c.nodesSig.GetUntracked()
	textCount := 0
	maxZ := 0
	for _, n := range nodes {
		if n.Kind == core.CanvasNodeKindText {
			textCount++
		}
		if n.ZOrder > maxZ {
			maxZ = n.ZOrder
		}
	}
	w, h := 240.0, 220.0
	cam := c.cameraSig.GetUntracked()
	zoom := clampZoom(cam.Zoom)
	posX := cam.X + (c.viewportW*0.5)/zoom - w*0.5
	posY := cam.Y + (c.viewportH*0.5)/zoom - h*0.5
	if dropPos != nil {
		if connectSide == portSideLeft {
			posX = dropPos.X - w
		} else {
			posX = dropPos.X
		}
		posY = dropPos.Y - h*0.5
	} else if connectNodeID != "" {
		if src, _, ok := findCanvasNode(nodes, connectNodeID); ok {
			posX = src.X + src.W + 84
			posY = src.Y
		}
	}
	label := fmt.Sprintf("%s %d", defaultLabelPrefix, textCount+1)
	newNode := core.CanvasNode{
		ID:        fmt.Sprintf("txt_%d", time.Now().UnixNano()),
		Kind:      core.CanvasNodeKindText,
		MediaType: "text",
		Label:     label,
		Text:      text,
		X:         math.Round(posX),
		Y:         math.Round(posY),
		W:         w,
		H:         h,
		ZOrder:    maxZ + 1,
		Status:    core.CanvasNodeStatusDone,
		CreatedAt: time.Now().UnixMilli(),
	}
	c.pushUndo(c.snapshotData())
	c.nodesSig.Set(append(slices.Clone(nodes), newNode))
	if connectNodeID != "" {
		fromID, toID := connectNodeID, newNode.ID
		if connectSide == portSideLeft {
			fromID, toID = newNode.ID, connectNodeID
		}
		edges := c.edgesSig.GetUntracked()
		c.edgesSig.Set(append(slices.Clone(edges), core.CanvasEdge{
			ID:         fmt.Sprintf("edge_%d", time.Now().UnixNano()),
			FromNodeID: fromID,
			ToNodeID:   toID,
			CreatedAt:  time.Now().UnixMilli(),
		}))
	}
	c.selectedIDs.Set([]string{newNode.ID})
	c.selectedEdgeID.Set("")
	c.editingTextNodeID.Set(newNode.ID)
	c.commitToWorkspace(true)
	return newNode
}

func (c *canvasController) UpdateNodeText(nodeID, text string) {
	nodes := c.nodesSig.GetUntracked()
	idx := -1
	for i := range nodes {
		if nodes[i].ID == nodeID {
			if nodes[i].Text == text {
				return
			}
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	updated := slices.Clone(nodes)
	updated[idx].Text = text
	c.nodesSig.Set(updated)
	c.commitToWorkspace(true)
}

func canvasNodeResizable(n core.CanvasNode) bool {
	return n.Kind == core.CanvasNodeKindText || n.Kind == core.CanvasNodeKindBoard
}

func (c *canvasController) hitTestResizeHandle(sx, sy float64) (core.CanvasNode, canvasResizeHandle) {
	if c.tool.GetUntracked() != canvasToolSelect {
		return core.CanvasNode{}, resizeHandleNone
	}
	selID := c.singleSelectedID()
	if selID == "" {
		return core.CanvasNode{}, resizeHandleNone
	}
	n, _, ok := findCanvasNode(c.nodesSig.GetUntracked(), selID)
	if !ok || n.Status == core.CanvasNodeStatusGenerating || !canvasNodeResizable(n) {
		return core.CanvasNode{}, resizeHandleNone
	}
	x0, y0 := c.worldToScreen(n.X, n.Y)
	x1, y1 := c.worldToScreen(n.X+n.W, n.Y+n.H)

	corners := [4]struct {
		h canvasResizeHandle
		x float64
		y float64
	}{
		{resizeHandleSE, x1, y1},
		{resizeHandleNW, x0, y0},
		{resizeHandleNE, x1, y0},
		{resizeHandleSW, x0, y1},
	}
	for _, corner := range corners {
		if math.Hypot(sx-corner.x, sy-corner.y) <= canvasHandleHitRadius {
			return n, corner.h
		}
	}
	return core.CanvasNode{}, resizeHandleNone
}

func (c *canvasController) updateCursor(pos nsgocore.Point, hasPos bool) {
	if c.mode == canvasModePan {
		c.cursorStyleSig.Set(nsgocore.CursorGrabbing)
		return
	}
	if c.mode == canvasModeMoveNodes {
		c.cursorStyleSig.Set(nsgocore.CursorMove)
		return
	}
	if c.mode == canvasModeResizeNode {
		if c.resizeHandle == resizeHandleNW || c.resizeHandle == resizeHandleSE {
			c.cursorStyleSig.Set(nsgocore.CursorNwseResize)
		} else {
			c.cursorStyleSig.Set(nsgocore.CursorNeswResize)
		}
		return
	}
	if c.mode == canvasModeLink {
		c.cursorStyleSig.Set(nsgocore.CursorCrosshair)
		return
	}
	tool := c.tool.GetUntracked()
	if c.spaceHeld || tool == canvasToolPan {
		c.cursorStyleSig.Set(nsgocore.CursorGrab)
		return
	}
	if tool == canvasToolBrush || tool == canvasToolEraser {
		c.cursorStyleSig.Set(nsgocore.CursorCrosshair)
		return
	}
	if tool == canvasToolSelect && currentStylusSnapshot().HasTablet {
		c.hoverHandleSig.Set(resizeHandleNone)
		c.hoverPortSig.Set(canvasPortHit{})
		c.cursorStyleSig.Set(nsgocore.CursorCrosshair)
		return
	}
	if hasPos && tool == canvasToolSelect {
		_, h := c.hitTestResizeHandle(float64(pos.X), float64(pos.Y))
		c.hoverHandleSig.Set(h)
		switch h {
		case resizeHandleNW, resizeHandleSE:
			c.hoverPortSig.Set(canvasPortHit{})
			c.cursorStyleSig.Set(nsgocore.CursorNwseResize)
			return
		case resizeHandleNE, resizeHandleSW:
			c.hoverPortSig.Set(canvasPortHit{})
			c.cursorStyleSig.Set(nsgocore.CursorNeswResize)
			return
		}
		if pn, pside := c.hitTestPort(float64(pos.X), float64(pos.Y)); pside != portSideNone {
			c.hoverPortSig.Set(canvasPortHit{NodeID: pn.ID, Side: pside})
			c.hoverNodeID.Set(pn.ID)
			c.cursorStyleSig.Set(nsgocore.CursorPointer)
			return
		}
		c.hoverPortSig.Set(canvasPortHit{})
		wx, wy := c.screenToWorld(float64(pos.X), float64(pos.Y))
		if nd, hit := c.hitTestNode(wx, wy); hit {
			c.hoverNodeID.Set(nd.ID)
			c.cursorStyleSig.Set(nsgocore.CursorMove)
			return
		}
		c.hoverNodeID.Set("")
		if _, edgeHit := c.hitTestEdge(float64(pos.X), float64(pos.Y)); edgeHit {
			c.cursorStyleSig.Set(nsgocore.CursorPointer)
			return
		}
	}
	c.hoverHandleSig.Set(resizeHandleNone)
	c.hoverPortSig.Set(canvasPortHit{})
	c.cursorStyleSig.Set(nsgocore.CursorDefault)
}

func (c *canvasController) ZoomAround(sx, sy, factor float64, persist bool) {
	if factor <= 0 || math.IsNaN(factor) || math.IsInf(factor, 0) {
		return
	}
	oldCam := c.cameraSig.GetUntracked()
	oldZoom := clampZoom(oldCam.Zoom)
	newZoom := clampZoom(oldZoom * factor)
	if math.Abs(newZoom-oldZoom) < 1e-4 {
		return
	}
	wx := sx/oldZoom + oldCam.X
	wy := sy/oldZoom + oldCam.Y
	c.cameraSig.Set(core.CanvasCamera{
		X:    wx - sx/newZoom,
		Y:    wy - sy/newZoom,
		Zoom: newZoom,
	})
	c.commitCameraOnly(persist)
}

func (c *canvasController) FitToView() {
	c.finishInteraction()
	nodes := c.nodesSig.GetUntracked()
	if len(nodes) == 0 {
		c.cameraSig.Set(core.CanvasCamera{X: 0, Y: 0, Zoom: 1})
		c.commitCameraOnly(true)
		return
	}
	minX, minY := math.MaxFloat64, math.MaxFloat64
	maxX, maxY := -math.MaxFloat64, -math.MaxFloat64
	for _, n := range nodes {
		if n.X < minX {
			minX = n.X
		}
		if n.Y < minY {
			minY = n.Y
		}
		if n.X+n.W > maxX {
			maxX = n.X + n.W
		}
		if n.Y+n.H > maxY {
			maxY = n.Y + n.H
		}
	}
	bw := max(1.0, maxX-minX)
	bh := max(1.0, maxY-minY)
	pad := 96.0
	vw := max(200.0, c.viewportW-pad*2)
	vh := max(200.0, c.viewportH-pad*2)
	zoom := clampZoom(min(vw/bw, vh/bh))
	if zoom > 1.5 {
		zoom = 1.5
	}
	cx := (minX + maxX) * 0.5
	cy := (minY + maxY) * 0.5
	c.cameraSig.Set(core.CanvasCamera{
		X:    cx - (c.viewportW*0.5)/zoom,
		Y:    cy - (c.viewportH*0.5)/zoom,
		Zoom: zoom,
	})
	c.commitCameraOnly(true)
}

func (c *canvasController) Arrange(mode string) {
	c.finishInteraction()
	nodes := slices.Clone(c.nodesSig.GetUntracked())
	if len(nodes) == 0 {
		return
	}
	sel := c.selectedIDs.GetUntracked()
	useSel := len(sel) >= 2
	targetIdx := make([]int, 0, len(nodes))
	for i, n := range nodes {
		if !useSel || slices.Contains(sel, n.ID) {
			targetIdx = append(targetIdx, i)
		}
	}
	if len(targetIdx) == 0 {
		return
	}
	c.pushUndo(c.snapshotData())

	minX, minY := math.MaxFloat64, math.MaxFloat64
	for _, idx := range targetIdx {
		if nodes[idx].X < minX {
			minX = nodes[idx].X
		}
		if nodes[idx].Y < minY {
			minY = nodes[idx].Y
		}
	}
	gap := 28.0
	cols := int(math.Ceil(math.Sqrt(float64(len(targetIdx)))))
	if cols < 1 {
		cols = 1
	}
	switch mode {
	case "spread":
		gap = 72.0
	case "compact":
		gap = 10.0
	case "rows":
		targetH := 260.0
		curX := minX
		curY := minY
		maxRowW := 1200.0
		for _, idx := range targetIdx {
			n := &nodes[idx]
			ratio := 1.0
			if n.H > 0 {
				ratio = n.W / n.H
			}
			n.H = targetH
			n.W = math.Round(targetH * ratio)
			if curX > minX && curX-minX+n.W > maxRowW {
				curX = minX
				curY += targetH + gap
			}
			n.X = curX
			n.Y = curY
			curX += n.W + gap
		}
		c.nodesSig.Set(nodes)
		c.commitToWorkspace(true)
		if !useSel {
			c.FitToView()
		}
		return
	}

	curX := minX
	curY := minY
	rowMaxH := 0.0
	for k, idx := range targetIdx {
		n := &nodes[idx]
		n.X = curX
		n.Y = curY
		curX += n.W + gap
		if n.H > rowMaxH {
			rowMaxH = n.H
		}
		if (k+1)%cols == 0 {
			curX = minX
			curY += rowMaxH + gap
			rowMaxH = 0
		}
	}
	c.nodesSig.Set(nodes)
	c.commitToWorkspace(true)
	if !useSel {
		c.FitToView()
	}
}

func (c *canvasController) RemoveNodes(ids []string) {
	c.finishInteraction()
	if len(ids) == 0 {
		return
	}
	removeSet := make(map[string]bool, len(ids))
	for _, id := range ids {
		removeSet[id] = true
	}
	c.pushUndo(c.snapshotData())
	nodes := c.nodesSig.GetUntracked()
	keptNodes := make([]core.CanvasNode, 0, len(nodes))
	for _, n := range nodes {
		if !removeSet[n.ID] {
			keptNodes = append(keptNodes, n)
		}
	}
	keptEdges := make([]core.CanvasEdge, 0, len(c.edgesSig.GetUntracked()))
	for _, e := range c.edgesSig.GetUntracked() {
		if removeSet[e.FromNodeID] || removeSet[e.ToNodeID] {
			continue
		}
		keptEdges = append(keptEdges, e)
	}
	keptStrokes := make([]core.CanvasStroke, 0, len(c.strokes))
	for _, sk := range c.strokes {
		if sk.TargetItemID != "" && removeSet[sk.TargetItemID] {
			continue
		}
		keptStrokes = append(keptStrokes, sk)
	}
	c.nodesSig.Set(keptNodes)
	c.edgesSig.Set(keptEdges)
	c.strokes = keptStrokes
	c.rebuildStrokeCounts()
	c.strokesRev.Set(c.strokesRev.GetUntracked() + 1)
	c.selectedIDs.Set(nil)
	c.selectedEdgeID.Set("")
	c.commitToWorkspace(true)
}

func (c *canvasController) ClearAllStrokes() {
	c.finishInteraction()
	if len(c.strokes) == 0 {
		return
	}
	c.pushUndo(c.snapshotData())
	c.strokes = nil
	c.rebuildStrokeCounts()
	c.strokesRev.Set(c.strokesRev.GetUntracked() + 1)
	c.commitToWorkspace(true)
}

func (c *canvasController) CanDrawEditNode(nodeID string) bool {
	if nodeID == "" {
		return false
	}
	nd, _, ok := findCanvasNode(c.nodesSig.GetUntracked(), nodeID)
	if !ok || nd.Status == core.CanvasNodeStatusGenerating || nd.Status == core.CanvasNodeStatusError {
		return false
	}
	if nd.Kind == core.CanvasNodeKindBoard {
		return true
	}
	if nd.Kind == core.CanvasNodeKindItem && nd.ItemID != "" {
		return nd.MediaType == "" || nd.MediaType == "image"
	}
	return false
}

func (c *canvasController) OpenDrawEditor(nodeID string) {
	if !c.CanDrawEditNode(nodeID) {
		return
	}
	c.finishInteraction()
	c.editingTextNodeID.Set("")
	c.editingDrawNodeID.Set(nodeID)
}

func (c *canvasController) CloseDrawEditor() {
	if c.editingDrawNodeID.GetUntracked() != "" {
		c.editingDrawNodeID.Set("")
		c.markRenderDirty()
	}
}

func (c *canvasController) ReplaceNodeStrokes(nodeID string, strokes []core.CanvasStroke) {
	if nodeID == "" {
		return
	}
	kept := make([]core.CanvasStroke, 0, len(c.strokes)+len(strokes))
	for _, sk := range c.strokes {
		if sk.TargetItemID != nodeID {
			kept = append(kept, sk)
		}
	}
	for _, sk := range strokes {
		sc := sk
		sc.TargetItemID = nodeID
		sc.Points = slices.Clone(sk.Points)
		kept = append(kept, sc)
	}
	c.strokes = kept
	c.rebuildStrokeCounts()
	c.strokesRev.Set(c.strokesRev.GetUntracked() + 1)
	c.commitToWorkspace(true)
}

func (c *canvasController) ClearNodeStrokes(nodeID string) {
	c.finishInteraction()
	if nodeID == "" || c.strokeCountForNode(nodeID) == 0 {
		return
	}
	c.pushUndo(c.snapshotData())
	kept := make([]core.CanvasStroke, 0, len(c.strokes))
	for _, sk := range c.strokes {
		if sk.TargetItemID != nodeID {
			kept = append(kept, sk)
		}
	}
	c.strokes = kept
	c.rebuildStrokeCounts()
	c.strokesRev.Set(c.strokesRev.GetUntracked() + 1)
	c.commitToWorkspace(true)
}

func (c *canvasController) ReorderNode(nodeID string, toFront bool) {
	c.finishInteraction()
	nodes := slices.Clone(c.nodesSig.GetUntracked())
	if len(nodes) == 0 {
		return
	}
	c.pushUndo(c.snapshotData())
	if toFront {
		maxZ := nodes[0].ZOrder
		for _, n := range nodes {
			if n.ZOrder > maxZ {
				maxZ = n.ZOrder
			}
		}
		for i := range nodes {
			if nodes[i].ID == nodeID {
				nodes[i].ZOrder = maxZ + 1
				break
			}
		}
	} else {
		minZ := nodes[0].ZOrder
		for _, n := range nodes {
			if n.ZOrder < minZ {
				minZ = n.ZOrder
			}
		}
		for i := range nodes {
			if nodes[i].ID == nodeID {
				nodes[i].ZOrder = minZ - 1
				break
			}
		}
	}
	c.nodesSig.Set(sortCanvasNodesByZ(nodes))
	c.commitToWorkspace(true)
}

func (c *canvasController) eraseSegment(ax, ay, bx, by float64) {
	if len(c.strokes) == 0 {
		return
	}
	cam := c.cameraSig.GetUntracked()
	zoom := clampZoom(cam.Zoom)
	baseRadius := max(12.0, c.brushWidth.GetUntracked()*0.75)

	nodes := c.nodesSig.GetUntracked()
	nodeMap := make(map[string]core.CanvasNode, len(nodes))
	for _, n := range nodes {
		nodeMap[n.ID] = n
	}

	strokeHit := func(st core.CanvasStroke) bool {
		if len(st.Points) == 0 {
			return false
		}
		var strokeScreenW float64
		toScreen := func(p core.CanvasStrokePoint) (float64, float64, bool) {
			if st.TargetItemID == "" {
				return (p.X - cam.X) * zoom, (p.Y - cam.Y) * zoom, true
			}
			n, ok := nodeMap[st.TargetItemID]
			if !ok {
				return 0, 0, false
			}
			wx := n.X + p.X*n.W
			wy := n.Y + p.Y*n.H
			return (wx - cam.X) * zoom, (wy - cam.Y) * zoom, true
		}
		if st.TargetItemID == "" {
			strokeScreenW = st.Width * zoom
		} else if n, ok := nodeMap[st.TargetItemID]; ok {
			scale := max(0.4, min(n.W, n.H)/320.0)
			strokeScreenW = st.Width * scale * zoom
		}
		hitRadius := baseRadius + strokeScreenW*0.5
		if len(st.Points) == 1 {
			px, py, ok := toScreen(st.Points[0])
			return ok && distPointToSeg(px, py, ax, ay, bx, by) <= hitRadius
		}
		for i := 1; i < len(st.Points); i++ {
			p0x, p0y, ok0 := toScreen(st.Points[i-1])
			p1x, p1y, ok1 := toScreen(st.Points[i])
			if ok0 && ok1 && distSegToSeg(ax, ay, bx, by, p0x, p0y, p1x, p1y) <= hitRadius {
				return true
			}
		}
		return false
	}

	anyHit := false
	for _, sk := range c.strokes {
		if strokeHit(sk) {
			anyHit = true
			break
		}
	}
	if !anyHit {
		return
	}

	if c.eraseSnapshot == nil {
		snap := c.snapshotData()
		c.eraseSnapshot = &snap
	}
	c.eraseChanged = true

	kept := make([]core.CanvasStroke, 0, len(c.strokes))
	for _, sk := range c.strokes {
		if !strokeHit(sk) {
			kept = append(kept, sk)
		}
	}
	c.strokes = kept
	c.rebuildStrokeCounts()
	c.strokesRev.Set(c.strokesRev.GetUntracked() + 1)
}

func (c *canvasController) HandleLayout(b nsgocore.Bounds) {
	if b.Size.Width > 0 && b.Size.Height > 0 {
		c.viewportW = float64(b.Size.Width)
		c.viewportH = float64(b.Size.Height)
	}
}

func (c *canvasController) HandleWheel(ev nsgocore.WheelEvent) {
	if c.ws == nil || c.ws.activeCanvas.GetUntracked() == nil {
		return
	}
	if ev.Modifiers.Control || ev.Modifiers.Platform || !ev.Touchpad {
		dy := float64(ev.Delta.Y)
		if dy == 0 && ev.Modifiers.Shift {
			dy = float64(ev.Delta.X)
		}
		if dy == 0 {
			return
		}
		factor := math.Exp(dy * 0.004)
		c.ZoomAround(float64(ev.Position.X), float64(ev.Position.Y), factor, false)
		c.scheduleCameraCommit()
		return
	}
	cam := c.cameraSig.GetUntracked()
	zoom := clampZoom(cam.Zoom)
	cam.X -= float64(ev.Delta.X) / zoom
	cam.Y -= float64(ev.Delta.Y) / zoom
	c.cameraSig.Set(cam)
	c.scheduleCameraCommit()
}

func (c *canvasController) HandlePinch(ev nsgocore.GestureEvent) {
	if c.ws == nil || c.ws.activeCanvas.GetUntracked() == nil {
		return
	}
	switch ev.Phase {
	case nsgocore.GestureBegan:
		c.pinchActive = true
		c.pinchBaseZoom = clampZoom(c.cameraSig.GetUntracked().Zoom)
	case nsgocore.GestureChanged:
		if !c.pinchActive || c.pinchBaseZoom <= 0 {
			c.pinchActive = true
			c.pinchBaseZoom = clampZoom(c.cameraSig.GetUntracked().Zoom)
		}
		if ev.Value > 0 {
			curZoom := clampZoom(c.cameraSig.GetUntracked().Zoom)
			targetZoom := clampZoom(c.pinchBaseZoom * float64(ev.Value))
			c.ZoomAround(float64(ev.Position.X), float64(ev.Position.Y), targetZoom/curZoom, false)
		}
	case nsgocore.GestureEnded, nsgocore.GestureCancelled:
		c.pinchActive = false
		c.commitCameraOnly(true)
	}
}

func (c *canvasController) HandleKeyDown(ev nsgocore.KeyEvent) bool {
	key := strings.ToLower(strings.TrimSpace(ev.Key))
	switch key {
	case "space":
		if !c.spaceHeld {
			c.spaceHeld = true
			c.updateCursor(nsgocore.Point{}, false)
		}
		return true
	case "escape":
		if c.pendingLinkMenu.GetUntracked() != nil {
			c.clearPendingLinkMenu()
			return true
		}
		if c.editingTextNodeID.GetUntracked() != "" {
			c.editingTextNodeID.Set("")
			return true
		}
		if c.mode != canvasModeIdle {
			c.cancelInteraction()
			return true
		}
		if len(c.selectedIDs.GetUntracked()) > 0 {
			c.selectedIDs.Set(nil)
			return true
		}
	}
	return false
}

func (c *canvasController) HandleKeyUp(ev nsgocore.KeyEvent) {
	key := strings.ToLower(strings.TrimSpace(ev.Key))
	if key == "space" && c.spaceHeld {
		c.spaceHeld = false
		if c.mode == canvasModePan && c.activeButton == nsgocore.MouseButtonLeft && c.tool.GetUntracked() != canvasToolPan {
			c.finishInteraction()
		}
		c.updateCursor(nsgocore.Point{}, false)
	}
}

func (c *canvasController) HandleBlur() {
	c.spaceHeld = false
	c.finishInteraction()
	c.hasCursor = false
	c.markRenderDirty()
	c.updateCursor(nsgocore.Point{}, false)
}

func (c *canvasController) HandleMouseDown(ev nsgocore.MouseButtonEvent) {
	if c.ws == nil || c.ws.activeCanvas.GetUntracked() == nil {
		return
	}
	if c.ref != nil {
		c.ref.Focus()
	}
	if c.mode != canvasModeIdle {
		c.finishInteraction()
	}
	c.clearPendingLinkMenu()

	sx := float64(ev.Position.X)
	sy := float64(ev.Position.Y)
	tool := c.tool.GetUntracked()

	if ev.Button == nsgocore.MouseButtonMiddle || (ev.Button == nsgocore.MouseButtonLeft && (tool == canvasToolPan || c.spaceHeld)) {
		c.mode = canvasModePan
		c.activeButton = ev.Button
		c.dragStartScreen = ev.Position
		c.dragStartCam = c.cameraSig.GetUntracked()
		c.updateCursor(ev.Position, true)
		return
	}
	if ev.Button != nsgocore.MouseButtonLeft {
		return
	}

	wx, wy := c.screenToWorld(sx, sy)

	switch tool {
	case canvasToolBrush:
		snap := currentStylusSnapshot()
		if snap.HasTablet && snap.IsEraser {
			c.mode = canvasModeErase
			c.activeButton = ev.Button
			c.eraseSnapshot = nil
			c.eraseChanged = false
			c.lastErasePos = ev.Position
			c.hasLastErasePos = true
			c.eraseSegment(sx, sy, sx, sy)
			c.cursorPt = ev.Position
			c.hasCursor = true
			c.markRenderDirty()
			return
		}
		c.startBrushStroke(wx, wy, ev.Button, snap)
	case canvasToolEraser:
		c.mode = canvasModeErase
		c.activeButton = ev.Button
		c.eraseSnapshot = nil
		c.eraseChanged = false
		c.lastErasePos = ev.Position
		c.hasLastErasePos = true
		c.eraseSegment(sx, sy, sx, sy)
		c.cursorPt = ev.Position
		c.hasCursor = true
		c.markRenderDirty()
	case canvasToolSelect:
		if snap := currentStylusSnapshot(); snap.HasTablet {
			c.editingTextNodeID.Set("")
			c.selectedEdgeID.Set("")
			if snap.IsEraser {
				c.mode = canvasModeErase
				c.activeButton = ev.Button
				c.eraseSnapshot = nil
				c.eraseChanged = false
				c.lastErasePos = ev.Position
				c.hasLastErasePos = true
				c.eraseSegment(sx, sy, sx, sy)
				c.cursorPt = ev.Position
				c.hasCursor = true
				c.markRenderDirty()
				return
			}
			c.cursorPt = ev.Position
			c.hasCursor = true
			c.startBrushStroke(wx, wy, ev.Button, snap)
			return
		}
		if n, handle := c.hitTestResizeHandle(sx, sy); handle != resizeHandleNone {
			snap := c.snapshotData()
			c.mode = canvasModeResizeNode
			c.activeButton = ev.Button
			c.resizeNodeID = n.ID
			c.resizeHandle = handle
			c.resizeStartNode = n
			c.resizeAspect = 1.0
			if n.H > 0 {
				c.resizeAspect = n.W / n.H
			}
			c.dragStartScreen = ev.Position
			c.dragMoved = false
			c.dragSnapshot = &snap
			c.updateCursor(ev.Position, true)
			return
		}

		if pn, pside := c.hitTestPort(sx, sy); pside != portSideNone {
			c.mode = canvasModeLink
			c.activeButton = ev.Button
			c.dragStartScreen = ev.Position
			c.selectedEdgeID.Set("")
			c.liveLink = &canvasLiveLink{
				FromNodeID: pn.ID,
				FromSide:   pside,
				CurX:       sx,
				CurY:       sy,
			}
			c.markRenderDirty()
			c.updateCursor(ev.Position, true)
			return
		}

		if hitNode, ok := c.hitTestNode(wx, wy); ok {
			c.selectedEdgeID.Set("")
			if c.editingTextNodeID.GetUntracked() != hitNode.ID {
				c.editingTextNodeID.Set("")
			}
			if ev.Clicks >= 2 && !ev.Modifiers.Shift {
				c.selectedIDs.Set([]string{hitNode.ID})
				if hitNode.Kind == core.CanvasNodeKindText {
					c.editingTextNodeID.Set(hitNode.ID)
					return
				}
				if hitNode.Kind == core.CanvasNodeKindBoard {
					c.OpenDrawEditor(hitNode.ID)
					return
				}
				if hitNode.ItemID != "" {
					if it, found := c.ws.CanvasItemByID(hitNode.ItemID); found {
						c.ws.activeItem.Set(&it)
						c.ws.OpenPreview(hitNode.ItemID)
					}
				}
				return
			}
			sel := c.selectedIDs.GetUntracked()
			if ev.Modifiers.Shift {
				if slices.Contains(sel, hitNode.ID) {
					next := make([]string, 0, len(sel))
					for _, id := range sel {
						if id != hitNode.ID {
							next = append(next, id)
						}
					}
					c.selectedIDs.Set(next)
				} else {
					c.selectedIDs.Set(append(slices.Clone(sel), hitNode.ID))
				}
				return
			}
			if !slices.Contains(sel, hitNode.ID) {
				sel = []string{hitNode.ID}
				c.selectedIDs.Set(sel)
			}
			nodes := c.nodesSig.GetUntracked()
			origins := make(map[string]core.CanvasStrokePoint, len(sel))
			for _, id := range sel {
				if nd, _, found := findCanvasNode(nodes, id); found {
					origins[id] = core.CanvasStrokePoint{X: nd.X, Y: nd.Y}
				}
			}
			snap := c.snapshotData()
			c.mode = canvasModeMoveNodes
			c.activeButton = ev.Button
			c.dragStartScreen = ev.Position
			c.dragNodeOrigins = origins
			c.dragMoved = false
			c.dragSnapshot = &snap
			c.updateCursor(ev.Position, true)
			return
		}

		if edge, ok := c.hitTestEdge(sx, sy); ok {
			c.selectedIDs.Set(nil)
			c.selectedEdgeID.Set(edge.ID)
			return
		}

		c.selectedEdgeID.Set("")
		c.editingTextNodeID.Set("")
		baseSel := []string(nil)
		if ev.Modifiers.Shift {
			baseSel = slices.Clone(c.selectedIDs.GetUntracked())
		} else {
			c.selectedIDs.Set(nil)
		}
		c.mode = canvasModeMarquee
		c.activeButton = ev.Button
		c.dragStartScreen = ev.Position
		c.marqueeBaseSel = baseSel
		c.marqueeSig.Set(&canvasMarqueeRect{X0: sx, Y0: sy, X1: sx, Y1: sy})
	}
}

func (c *canvasController) startBrushStroke(wx, wy float64, btn nsgocore.MouseButton, snap stylusSnapshot) {
	targetNodeID := ""
	rawX, rawY := wx, wy
	normalized := false

	var targetNode core.CanvasNode
	var found bool

	if hit, ok := c.hitTestNode(wx, wy); ok && hit.Kind == core.CanvasNodeKindBoard && hit.W > 0 && hit.H > 0 {
		targetNode = hit
		found = true
	} else if c.brushTarget.GetUntracked() == brushTargetImage {
		if selID := c.singleSelectedID(); selID != "" {
			if nd, _, ok := findCanvasNode(c.nodesSig.GetUntracked(), selID); ok && nd.W > 0 && nd.H > 0 &&
				(nd.Kind == core.CanvasNodeKindBoard || (nd.Kind == core.CanvasNodeKindItem && nd.ItemID != "")) {
				if wx >= nd.X && wx <= nd.X+nd.W && wy >= nd.Y && wy <= nd.Y+nd.H {
					targetNode = nd
					found = true
				}
			}
		}
		if !found {
			if hit, ok := c.hitTestNode(wx, wy); ok && hit.W > 0 && hit.H > 0 &&
				(hit.Kind == core.CanvasNodeKindBoard || (hit.Kind == core.CanvasNodeKindItem && hit.ItemID != "")) {
				targetNode = hit
				found = true
				if !slices.Contains(c.selectedIDs.GetUntracked(), hit.ID) {
					c.selectedIDs.Set([]string{hit.ID})
				}
			}
		}
	}

	if found {
		targetNodeID = targetNode.ID
		rawX = max(0.0, min(1.0, (wx-targetNode.X)/targetNode.W))
		rawY = max(0.0, min(1.0, (wy-targetNode.Y)/targetNode.H))
		normalized = true
	}
	c.smoother = newStrokeSmoother(normalized)
	c.strokeStartTime = time.Now()
	pt := c.smoother.Sample(rawX, rawY, snap.Pressure, snap.HasTablet, 0)
	if normalized {
		pt.X = max(0.0, min(1.0, pt.X))
		pt.Y = max(0.0, min(1.0, pt.Y))
	}
	pts := make([]core.CanvasStrokePoint, 1, 64)
	pts[0] = pt
	c.mode = canvasModeBrush
	c.activeButton = btn
	c.liveStroke = &core.CanvasStroke{
		ID:           fmt.Sprintf("st_%d", time.Now().UnixNano()),
		Tool:         core.CanvasStrokeToolBrush,
		Color:        c.brushColor.GetUntracked(),
		Width:        c.brushWidth.GetUntracked(),
		Opacity:      1,
		TargetItemID: targetNodeID,
		Points:       pts,
		CreatedAt:    time.Now().UnixMilli(),
	}
	c.markRenderDirty()
}

func (c *canvasController) HandleMouseMove(ev nsgocore.MouseEvent) {
	tool := c.tool.GetUntracked()
	if tool == canvasToolBrush || tool == canvasToolEraser || (tool == canvasToolSelect && currentStylusSnapshot().HasTablet) {
		c.cursorPt = ev.Position
		c.hasCursor = true
		c.markRenderDirty()
	}

	if c.mode != canvasModeIdle && ev.PressedButton != c.activeButton {
		c.finishInteraction()
	}

	if c.mode == canvasModeIdle {
		c.updateCursor(ev.Position, true)
		return
	}

	cam := c.cameraSig.GetUntracked()
	zoom := clampZoom(cam.Zoom)
	dx := float64(ev.Position.X - c.dragStartScreen.X)
	dy := float64(ev.Position.Y - c.dragStartScreen.Y)

	switch c.mode {
	case canvasModePan:
		c.cameraSig.Set(core.CanvasCamera{
			X:    c.dragStartCam.X - dx/zoom,
			Y:    c.dragStartCam.Y - dy/zoom,
			Zoom: c.dragStartCam.Zoom,
		})
	case canvasModeMoveNodes:
		if !c.dragMoved {
			if dx*dx+dy*dy < canvasDragDeadzoneSq {
				return
			}
			c.dragMoved = true
		}
		nodes := slices.Clone(c.nodesSig.GetUntracked())
		changed := false
		for i := range nodes {
			if orig, ok := c.dragNodeOrigins[nodes[i].ID]; ok {
				nx := math.Round(orig.X + dx/zoom)
				ny := math.Round(orig.Y + dy/zoom)
				if nodes[i].X != nx || nodes[i].Y != ny {
					nodes[i].X = nx
					nodes[i].Y = ny
					changed = true
				}
			}
		}
		if changed {
			c.nodesSig.Set(nodes)
		}
	case canvasModeResizeNode:
		if !c.dragMoved && dx*dx+dy*dy >= 4 {
			c.dragMoved = true
		}
		if !c.dragMoved {
			return
		}
		start := c.resizeStartNode
		if !canvasNodeResizable(start) {
			return
		}
		dwx := dx / zoom
		dwy := dy / zoom

		var newX, newY, newW, newH float64
		switch c.resizeHandle {
		case resizeHandleSE:
			newW = max(canvasMinNodeW, start.W+dwx)
			newH = max(canvasMinNodeH, start.H+dwy)
			newX = start.X
			newY = start.Y
		case resizeHandleNE:
			newW = max(canvasMinNodeW, start.W+dwx)
			newH = max(canvasMinNodeH, start.H-dwy)
			newX = start.X
			newY = start.Y + start.H - newH
		case resizeHandleSW:
			newW = max(canvasMinNodeW, start.W-dwx)
			newH = max(canvasMinNodeH, start.H+dwy)
			newX = start.X + start.W - newW
			newY = start.Y
		case resizeHandleNW:
			newW = max(canvasMinNodeW, start.W-dwx)
			newH = max(canvasMinNodeH, start.H-dwy)
			newX = start.X + start.W - newW
			newY = start.Y + start.H - newH
		}

		nodes := slices.Clone(c.nodesSig.GetUntracked())
		for i := range nodes {
			if nodes[i].ID == c.resizeNodeID {
				nodes[i].X = math.Round(newX)
				nodes[i].Y = math.Round(newY)
				nodes[i].W = math.Round(newW)
				nodes[i].H = math.Round(newH)
				break
			}
		}
		c.nodesSig.Set(nodes)
	case canvasModeBrush:
		live := c.liveStroke
		if live == nil {
			return
		}
		wx, wy := c.screenToWorld(float64(ev.Position.X), float64(ev.Position.Y))
		var rawX, rawY float64
		normalized := live.TargetItemID != ""
		if !normalized {
			rawX, rawY = wx, wy
		} else if nd, _, ok := findCanvasNode(c.nodesSig.GetUntracked(), live.TargetItemID); ok && nd.W > 0 && nd.H > 0 {
			rawX = max(0.0, min(1.0, (wx-nd.X)/nd.W))
			rawY = max(0.0, min(1.0, (wy-nd.Y)/nd.H))
		} else {
			return
		}
		snap := currentStylusSnapshot()
		tSec := time.Since(c.strokeStartTime).Seconds()
		if c.smoother == nil {
			c.smoother = newStrokeSmoother(normalized)
		}
		np := c.smoother.Sample(rawX, rawY, snap.Pressure, snap.HasTablet, tSec)
		if normalized {
			np.X = max(0.0, min(1.0, np.X))
			np.Y = max(0.0, min(1.0, np.Y))
		}

		if n := len(live.Points); n > 0 {
			last := live.Points[n-1]
			if !normalized && math.Hypot(np.X-last.X, np.Y-last.Y) < 1.0/zoom {
				return
			}
			if normalized && math.Hypot(np.X-last.X, np.Y-last.Y) < 0.002 {
				return
			}
		}
		live.Points = append(live.Points, np)
		c.markRenderDirty()
	case canvasModeErase:
		sx := float64(ev.Position.X)
		sy := float64(ev.Position.Y)
		ax, ay := sx, sy
		if c.hasLastErasePos {
			ax = float64(c.lastErasePos.X)
			ay = float64(c.lastErasePos.Y)
		}
		c.lastErasePos = ev.Position
		c.hasLastErasePos = true
		c.eraseSegment(ax, ay, sx, sy)
	case canvasModeMarquee:
		mr := &canvasMarqueeRect{
			X0: float64(c.dragStartScreen.X),
			Y0: float64(c.dragStartScreen.Y),
			X1: float64(ev.Position.X),
			Y1: float64(ev.Position.Y),
		}
		c.marqueeSig.Set(mr)

		x0 := min(mr.X0, mr.X1)/zoom + cam.X
		y0 := min(mr.Y0, mr.Y1)/zoom + cam.Y
		x1 := max(mr.X0, mr.X1)/zoom + cam.X
		y1 := max(mr.Y0, mr.Y1)/zoom + cam.Y
		hits := slices.Clone(c.marqueeBaseSel)
		for _, nd := range c.nodesSig.GetUntracked() {
			if nd.X+nd.W >= x0 && nd.X <= x1 && nd.Y+nd.H >= y0 && nd.Y <= y1 {
				if !slices.Contains(hits, nd.ID) {
					hits = append(hits, nd.ID)
				}
			}
		}
		c.selectedIDs.Set(hits)
	case canvasModeLink:
		if c.liveLink == nil {
			return
		}
		c.liveLink.CurX = float64(ev.Position.X)
		c.liveLink.CurY = float64(ev.Position.Y)
		wx, wy := c.screenToWorld(float64(ev.Position.X), float64(ev.Position.Y))
		snapID := ""
		if nd, ok := c.hitTestNode(wx, wy); ok && nd.ID != c.liveLink.FromNodeID {
			snapID = nd.ID
		}
		c.liveLink.SnapNodeID = snapID
		c.markRenderDirty()
	}
}

func (c *canvasController) HandleMouseLeave(ev nsgocore.MouseEvent) {
	if c.hasCursor {
		c.hasCursor = false
		c.markRenderDirty()
	}
	if c.mode != canvasModeIdle && ev.PressedButton == nsgocore.MouseButtonNone {
		c.finishInteraction()
	}
}

func (c *canvasController) HandleMouseUp(ev nsgocore.MouseButtonEvent) {
	if c.mode == canvasModeIdle {
		return
	}
	if ev.Button == c.activeButton || ev.Clicks == 0 {
		c.finishInteraction()
		c.updateCursor(ev.Position, true)
	}
}

func (c *canvasController) finishInteraction() {
	mode := c.mode
	c.mode = canvasModeIdle
	c.activeButton = nsgocore.MouseButtonNone
	c.hasLastErasePos = false
	c.smoother = nil

	switch mode {
	case canvasModePan:
		c.commitCameraOnly(true)
	case canvasModeMoveNodes, canvasModeResizeNode:
		if c.dragMoved {
			if c.dragSnapshot != nil {
				c.pushUndo(*c.dragSnapshot)
			}
			c.commitToWorkspace(true)
		}
		c.dragSnapshot = nil
		c.dragNodeOrigins = nil
		c.dragMoved = false
		c.resizeNodeID = ""
		c.resizeHandle = resizeHandleNone
	case canvasModeBrush:
		live := c.liveStroke
		c.liveStroke = nil
		c.markRenderDirty()
		if live != nil && len(live.Points) > 0 {
			c.pushUndo(c.snapshotData())
			finished := *live
			zoom := clampZoom(c.cameraSig.GetUntracked().Zoom)
			eps := 0.7 / zoom
			if finished.TargetItemID != "" {
				eps = 0.0018
			}
			finished.Points = simplifyStrokePoints(slices.Clone(live.Points), eps)
			c.strokes = append(c.strokes, finished)
			c.rebuildStrokeCounts()
			c.strokesRev.Set(c.strokesRev.GetUntracked() + 1)
			c.commitToWorkspace(true)
		}
	case canvasModeErase:
		if c.eraseChanged {
			if c.eraseSnapshot != nil {
				c.pushUndo(*c.eraseSnapshot)
			}
			c.commitToWorkspace(true)
		}
		c.eraseSnapshot = nil
		c.eraseChanged = false
	case canvasModeMarquee:
		c.marqueeSig.Set(nil)
		c.marqueeBaseSel = nil
	case canvasModeLink:
		lk := c.liveLink
		c.liveLink = nil
		c.markRenderDirty()
		if lk != nil {
			if lk.SnapNodeID != "" && lk.SnapNodeID != lk.FromNodeID {
				c.clearPendingLinkMenu()
				if lk.FromSide == portSideLeft {
					c.AddEdge(lk.SnapNodeID, lk.FromNodeID)
				} else {
					c.AddEdge(lk.FromNodeID, lk.SnapNodeID)
				}
			} else if math.Hypot(lk.CurX-float64(c.dragStartScreen.X), lk.CurY-float64(c.dragStartScreen.Y)) >= 12 {
				wx, wy := c.screenToWorld(lk.CurX, lk.CurY)
				c.pendingLinkMenu.Set(&canvasPendingLinkMenu{
					FromNodeID: lk.FromNodeID,
					FromSide:   lk.FromSide,
					WorldX:     wx,
					WorldY:     wy,
				})
				c.markRenderDirty()
			}
		}
	}
	c.updateCursor(nsgocore.Point{}, false)
}

func (c *canvasController) cancelInteraction() {
	mode := c.mode
	c.mode = canvasModeIdle
	c.activeButton = nsgocore.MouseButtonNone
	c.hasLastErasePos = false
	c.smoother = nil

	switch mode {
	case canvasModePan:
		c.cameraSig.Set(c.dragStartCam)
	case canvasModeMoveNodes, canvasModeResizeNode:
		if c.dragSnapshot != nil {
			c.nodesSig.Set(sortCanvasNodesByZ(c.dragSnapshot.Nodes))
		}
		c.dragSnapshot = nil
		c.dragNodeOrigins = nil
		c.dragMoved = false
		c.resizeNodeID = ""
		c.resizeHandle = resizeHandleNone
	case canvasModeBrush:
		c.liveStroke = nil
		c.markRenderDirty()
	case canvasModeErase:
		if c.eraseChanged && c.eraseSnapshot != nil {
			c.strokes = cloneCanvasData(*c.eraseSnapshot).Strokes
			c.rebuildStrokeCounts()
			c.strokesRev.Set(c.strokesRev.GetUntracked() + 1)
		}
		c.eraseSnapshot = nil
		c.eraseChanged = false
	case canvasModeMarquee:
		c.marqueeSig.Set(nil)
		c.marqueeBaseSel = nil
	case canvasModeLink:
		c.liveLink = nil
		c.markRenderDirty()
	}
	c.updateCursor(nsgocore.Point{}, false)
}

func (c *canvasController) TriggerAIGenerate(tr *i18n.Bundle, retryNodeID string) {
	c.finishInteraction()
	if c.ws == nil || c.ws.svc == nil {
		return
	}
	active := c.ws.activeCanvas.GetUntracked()
	if active == nil {
		return
	}
	cfg := c.ws.svc.GetAIImageSettings()
	if !cfg.Configured() {
		c.ws.Toast(ui.ToastInfo, tr.T("canvas.aiNotConfigured"))
		_ = c.ws.svc.OpenSettingsWindow()
		return
	}

	nodes := c.nodesSig.GetUntracked()
	if retryNodeID != "" {
		n, _, ok := findCanvasNode(nodes, retryNodeID)
		if !ok {
			return
		}
		var refItemID string
		var refStrokes []core.CanvasStroke
		var refW, refH float64
		if n.RefNodeID != "" {
			if refNode, _, found := findCanvasNode(nodes, n.RefNodeID); found {
				if refNode.ItemID != "" {
					refItemID = refNode.ItemID
					refStrokes = nodeStrokes(c.strokes, refNode.ID)
				} else if refNode.Kind == core.CanvasNodeKindBoard {
					refStrokes = nodeStrokes(c.strokes, refNode.ID)
					refW, refH = refNode.W, refNode.H
				}
			}
		}
		updated := slices.Clone(nodes)
		for i := range updated {
			if updated[i].ID == retryNodeID {
				updated[i].Status = core.CanvasNodeStatusGenerating
				updated[i].Error = ""
				break
			}
		}
		c.nodesSig.Set(updated)
		c.commitToWorkspace(true)
		c.ws.RunCanvasAIGeneration(active.ID, retryNodeID, core.AIImageGenerateRequest{
			Prompt:     n.Prompt,
			Size:       n.Size,
			Model:      cfg.Model,
			RefItemID:  refItemID,
			RefStrokes: refStrokes,
			RefWidth:   refW,
			RefHeight:  refH,
		})
		return
	}

	prompt := strings.TrimSpace(c.aiPrompt.GetUntracked())
	if prompt == "" {
		return
	}
	size := c.aiSize.GetUntracked()
	if size == "" {
		size = cfg.DefaultSize
	}
	w, h := 320.0, 320.0
	if size == "1024x1536" {
		w, h = 280.0, 420.0
	} else if size == "1536x1024" {
		w, h = 420.0, 280.0
	}

	cam := c.cameraSig.GetUntracked()
	zoom := clampZoom(cam.Zoom)
	posX := cam.X + (c.viewportW*0.5)/zoom - w*0.5
	posY := cam.Y + (c.viewportH*0.5)/zoom - h*0.5

	var refNodeID, refItemID string
	var refStrokes []core.CanvasStroke
	var refW, refH float64
	if selID := c.singleSelectedID(); selID != "" {
		if refNode, _, ok := findCanvasNode(nodes, selID); ok {
			if refNode.ItemID != "" {
				refNodeID = refNode.ID
				refItemID = refNode.ItemID
				refStrokes = nodeStrokes(c.strokes, refNode.ID)
				posX = refNode.X + refNode.W + 36
				posY = refNode.Y
			} else if refNode.Kind == core.CanvasNodeKindBoard && len(nodeStrokes(c.strokes, refNode.ID)) > 0 {
				refNodeID = refNode.ID
				refStrokes = nodeStrokes(c.strokes, refNode.ID)
				refW, refH = refNode.W, refNode.H
				posX = refNode.X + refNode.W + 36
				posY = refNode.Y
			}
		}
	}

	maxZ := 0
	for _, n := range nodes {
		if n.ZOrder > maxZ {
			maxZ = n.ZOrder
		}
	}
	newNode := core.CanvasNode{
		ID:        fmt.Sprintf("ai_%d", time.Now().UnixNano()),
		Kind:      core.CanvasNodeKindAI,
		X:         math.Round(posX),
		Y:         math.Round(posY),
		W:         w,
		H:         h,
		ZOrder:    maxZ + 1,
		Prompt:    prompt,
		Size:      size,
		Model:     cfg.Model,
		RefNodeID: refNodeID,
		Status:    core.CanvasNodeStatusGenerating,
		CreatedAt: time.Now().UnixMilli(),
	}
	c.nodesSig.Set(append(slices.Clone(nodes), newNode))
	c.selectedIDs.Set([]string{newNode.ID})
	c.aiPrompt.Set("")
	c.commitToWorkspace(true)

	c.ws.RunCanvasAIGeneration(active.ID, newNode.ID, core.AIImageGenerateRequest{
		Prompt:     prompt,
		Size:       size,
		Model:      cfg.Model,
		RefItemID:  refItemID,
		RefStrokes: refStrokes,
		RefWidth:   refW,
		RefHeight:  refH,
	})
}
