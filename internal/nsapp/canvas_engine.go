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
	canvasToolPin    = "pin"
	canvasToolArrow  = "arrow"
	canvasToolText   = "text"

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

var (
	canvasAIAspectRatios      = []string{"auto", "1:1", "16:9", "9:16", "4:3", "3:4", "3:2", "2:3", "21:9"}
	canvasAIResolutions       = []string{"1K", "2K", "4K"}
	canvasAIQualities         = []string{"auto", "low", "medium", "high"}
	canvasAIBackgrounds       = []string{"auto", "transparent", "opaque"}
	canvasAIVideoAspectRatios = []string{"16:9", "9:16", "1:1"}
	canvasAIVideoResolutions  = []string{"720p", "1080p"}
	canvasAIVideoDurations    = []int{4, 8, 12}
)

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

func isOverlayCanvasNode(n core.CanvasNode) bool {
	return n.Kind == core.CanvasNodeKindText ||
		n.Kind == core.CanvasNodeKindSubject ||
		n.Status == core.CanvasNodeStatusGenerating ||
		n.Status == core.CanvasNodeStatusError ||
		n.MediaType == "video" ||
		n.MediaType == "audio"
}

func isLabeledCanvasNode(n core.CanvasNode) bool {
	if n.Status == core.CanvasNodeStatusError {
		return false
	}
	if n.Status == core.CanvasNodeStatusGenerating {
		return true
	}
	return n.Kind == core.CanvasNodeKindItem ||
		n.Kind == core.CanvasNodeKindBoard ||
		n.Kind == core.CanvasNodeKindSubject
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

func canvasNodeResizable(n core.CanvasNode) bool {
	return n.Kind == core.CanvasNodeKindText || n.Kind == core.CanvasNodeKindBoard || n.Kind == core.CanvasNodeKindSubject
}

type canvasMentionCandidate struct {
	NodeID      string
	Kind        string
	DisplayName string
	ItemID      string
	ImageCount  int
	Description string
}

type canvasAIRef struct {
	Key       string
	NodeID    string
	ItemID    string
	MediaType string
	Label     string
}

type CanvasHUD struct {
	Tool                   *nsgocore.Signal[string]
	BrushColor             *nsgocore.Signal[string]
	BrushWidth             *nsgocore.Signal[float64]
	SelectedIDs            *nsgocore.Signal[[]string]
	SelectedEdgeID         *nsgocore.Signal[string]
	EditingTextNodeID      *nsgocore.Signal[string]
	EditingDrawNodeID      *nsgocore.Signal[string]
	EditingLabelNodeID     *nsgocore.Signal[string]
	EditingSubjectDescID   *nsgocore.Signal[string]
	PendingLinkMenu        *nsgocore.Signal[*canvasPendingLinkMenu]
	AIBarOpen              *nsgocore.Signal[bool]
	AIBarExpanded          *nsgocore.Signal[bool]
	AIRefDeckHovered       *nsgocore.Signal[bool]
	AIRefFilter            *nsgocore.Signal[string]
	AICreationSettingsOpen *nsgocore.Signal[bool]
	AIPrompt               *nsgocore.Signal[string]
	AIMediaKind            *nsgocore.Signal[string]
	AISize                 *nsgocore.Signal[string]
	AIAspectRatio          *nsgocore.Signal[string]
	AIResolution           *nsgocore.Signal[string]
	AIQuality              *nsgocore.Signal[string]
	AIBackground           *nsgocore.Signal[string]
	AIModel                *nsgocore.Signal[string]
	AIVideoModel           *nsgocore.Signal[string]
	AIVideoAspect          *nsgocore.Signal[string]
	AIVideoRes             *nsgocore.Signal[string]
	AIVideoDuration        *nsgocore.Signal[int]
	AIVideoAudio           *nsgocore.Signal[bool]
	AIRefs                 *nsgocore.Signal[[]canvasAIRef]
	ArrangeOpen         *nsgocore.Signal[bool]
	SelLayoutOpen       *nsgocore.Signal[bool]
	SelCollageOpen      *nsgocore.Signal[bool]
	SelGroupOpen        *nsgocore.Signal[bool]
	OutpaintMenuOpen    *nsgocore.Signal[bool]
	Empty               *nsgocore.Signal[bool]
	ZoomPercent         *nsgocore.Signal[int]
	Cursor              *nsgocore.Signal[nsgocore.Cursor]
	OverlayNodes        *nsgocore.Signal[[]core.CanvasNode]
	LabelNodes          *nsgocore.Signal[[]core.CanvasNode]
	OverlayTransformRev *nsgocore.Signal[uint64]
	LabelTransformRev   *nsgocore.Signal[uint64]
	StrokesRev          *nsgocore.Signal[uint64]
	GroupsRev           *nsgocore.Signal[uint64]
}

type canvasHistoryEntry struct {
	camera  core.CanvasCamera
	nodes   []core.CanvasNode
	groups  []core.CanvasGroup
	edges   []core.CanvasEdge
	strokes []strokeEntry
}

type CanvasEngine struct {
	ws  *Workspace
	ref *nsgocore.Ref
	hud *CanvasHUD

	camera        core.CanvasCamera
	nodes         []core.CanvasNode
	groups        []core.CanvasGroup
	nodeIndex     map[string]int
	edges         []core.CanvasEdge
	strokes       []strokeEntry
	strokeCounts  map[string]int
	strokesRev    uint64
	strokesAppend bool
	selectedIDs   []string
	selectedEdge  string
	hoverNodeID   string
	hoverPort     canvasPortHit
	hoverHandle   canvasResizeHandle
	marquee       *canvasMarqueeRect
	liveStream      *liveStrokeStream
	liveLink        *canvasLiveLink
	brushLinkFromID string
	brushLinkToID   string
	cursorPt        nsgocore.Point
	hasCursor       bool
	tool            string
	brushColor      string
	brushWidth      float64
	overlayCount  int
	hasEditFloat  bool

	lastCanvasID  string
	lastSyncedRev int
	syncingLocal  bool

	viewportW float64
	viewportH float64

	undoStack []canvasHistoryEntry
	redoStack []canvasHistoryEntry

	mode            canvasInteractionMode
	activeButton    nsgocore.MouseButton
	spaceHeld       bool
	spacePanned     bool
	pinchActive     bool
	pinchBaseZoom   float64
	dragStartScreen nsgocore.Point
	dragStartCam    core.CanvasCamera
	dragNodeOrigins map[string]core.CanvasStrokePoint
	resizeNodeID    string
	resizeHandle    canvasResizeHandle
	resizeStartNode core.CanvasNode
	marqueeBaseSel  []string
	dragMoved       bool
	dragSnapshot    *canvasHistoryEntry
	eraseSnapshot   *canvasHistoryEntry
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

func NewCanvasEngine(cx *nsgocore.Scope, ws *Workspace) *CanvasEngine {
	ensureStylusMonitor()
	cfg := core.DefaultAIImageSettings()
	if ws != nil && ws.svc != nil {
		cfg = core.NormalizeAIImageSettings(ws.svc.GetAIImageSettings())
	}
	hud := &CanvasHUD{
		Tool:                nsgocore.NewSignal(cx, canvasToolSelect),
		BrushColor:          nsgocore.NewSignal(cx, defaultBrushColor),
		BrushWidth:          nsgocore.NewSignal(cx, defaultBrushWidth),
		SelectedIDs:         nsgocore.NewSignalFunc[[]string](cx, nil, slices.Equal[[]string]),
		SelectedEdgeID:      nsgocore.NewSignal(cx, ""),
		EditingTextNodeID:      nsgocore.NewSignal(cx, ""),
		EditingDrawNodeID:      nsgocore.NewSignal(cx, ""),
		EditingLabelNodeID:     nsgocore.NewSignal(cx, ""),
		EditingSubjectDescID:   nsgocore.NewSignal(cx, ""),
		PendingLinkMenu:        nsgocore.NewSignal[*canvasPendingLinkMenu](cx, nil),
		AIBarOpen:              nsgocore.NewSignal(cx, false),
		AIBarExpanded:          nsgocore.NewSignal(cx, false),
		AIRefDeckHovered:       nsgocore.NewSignal(cx, false),
		AIRefFilter:            nsgocore.NewSignal(cx, "all"),
		AICreationSettingsOpen: nsgocore.NewSignal(cx, false),
		AIPrompt:               nsgocore.NewSignal(cx, ""),
		AIMediaKind:            nsgocore.NewSignal(cx, "image"),
		AISize:                 nsgocore.NewSignal(cx, cfg.DefaultSize),
		AIAspectRatio:          nsgocore.NewSignal(cx, "auto"),
		AIResolution:           nsgocore.NewSignal(cx, cfg.DefaultResolution),
		AIQuality:              nsgocore.NewSignal(cx, cfg.Quality),
		AIBackground:           nsgocore.NewSignal(cx, cfg.Background),
		AIModel:                nsgocore.NewSignal(cx, cfg.Model),
		AIVideoModel:           nsgocore.NewSignal(cx, cfg.VideoModel),
		AIVideoAspect:          nsgocore.NewSignal(cx, cfg.VideoAspectRatio),
		AIVideoRes:             nsgocore.NewSignal(cx, cfg.VideoResolution),
		AIVideoDuration:        nsgocore.NewSignal(cx, cfg.VideoDuration),
		AIVideoAudio:           nsgocore.NewSignal(cx, cfg.VideoAudioEnabled()),
		AIRefs:                 nsgocore.NewSignalFunc[[]canvasAIRef](cx, nil, slices.Equal[[]canvasAIRef]),
		ArrangeOpen:         nsgocore.NewSignal(cx, false),
		SelLayoutOpen:       nsgocore.NewSignal(cx, false),
		SelCollageOpen:      nsgocore.NewSignal(cx, false),
		SelGroupOpen:        nsgocore.NewSignal(cx, false),
		OutpaintMenuOpen:    nsgocore.NewSignal(cx, false),
		Empty:               nsgocore.NewSignal(cx, true),
		ZoomPercent:         nsgocore.NewSignal(cx, 100),
		Cursor:              nsgocore.NewSignal(cx, nsgocore.CursorDefault),
		OverlayNodes:        nsgocore.NewSignalFunc[[]core.CanvasNode](cx, nil, nil),
		LabelNodes:          nsgocore.NewSignalFunc[[]core.CanvasNode](cx, nil, nil),
		OverlayTransformRev: nsgocore.NewSignal(cx, uint64(0)),
		LabelTransformRev:   nsgocore.NewSignal(cx, uint64(0)),
		StrokesRev:          nsgocore.NewSignal(cx, uint64(0)),
		GroupsRev:           nsgocore.NewSignal(cx, uint64(0)),
	}
	e := &CanvasEngine{
		ws:           ws,
		ref:          &nsgocore.Ref{},
		hud:          hud,
		camera:       core.CanvasCamera{Zoom: 1},
		nodeIndex:    make(map[string]int),
		strokeCounts: make(map[string]int),
		tool:         canvasToolSelect,
		brushColor:   defaultBrushColor,
		brushWidth:   defaultBrushWidth,
		viewportW:    900,
		viewportH:    640,
	}

	cx.Effect(func() {
		rev := 0
		if ws.canvasRev != nil {
			rev = ws.canvasRev.Get()
		}
		cur := ws.activeCanvas.Get()
		if e.syncingLocal {
			e.lastSyncedRev = rev
			return
		}
		e.SyncFromActiveCanvas(cur, rev)
	})

	return e
}

func (e *CanvasEngine) HUD() *CanvasHUD {
	return e.hud
}

func (e *CanvasEngine) MarkRenderDirty() {
	e.renderGen.Add(1)
}

func (e *CanvasEngine) RenderGen() uint64 {
	return e.renderGen.Load()
}

func (e *CanvasEngine) Camera() core.CanvasCamera {
	return e.camera
}

func (e *CanvasEngine) Nodes() []core.CanvasNode {
	return e.nodes
}

func (e *CanvasEngine) Groups() []core.CanvasGroup {
	return e.groups
}

func (e *CanvasEngine) NodeByID(id string) (core.CanvasNode, bool) {
	if idx, ok := e.nodeIndex[id]; ok && idx >= 0 && idx < len(e.nodes) {
		return e.nodes[idx], true
	}
	return core.CanvasNode{}, false
}

func (e *CanvasEngine) Edges() []core.CanvasEdge {
	return e.edges
}

func (e *CanvasEngine) Strokes() []core.CanvasStroke {
	out := make([]core.CanvasStroke, len(e.strokes))
	for i := range e.strokes {
		out[i] = e.strokes[i].stroke
	}
	return out
}

func (e *CanvasEngine) rebuildNodeIndex() {
	clear(e.nodeIndex)
	overlayCount := 0
	for i := range e.nodes {
		e.nodeIndex[e.nodes[i].ID] = i
		if isOverlayCanvasNode(e.nodes[i]) {
			overlayCount++
		}
	}
	e.overlayCount = overlayCount
}

func (e *CanvasEngine) syncOverlayNodes() {
	if e.overlayCount == 0 {
		if len(e.hud.OverlayNodes.GetUntracked()) != 0 {
			e.hud.OverlayNodes.Set(nil)
		}
	} else {
		out := make([]core.CanvasNode, 0, e.overlayCount)
		for _, n := range e.nodes {
			if isOverlayCanvasNode(n) {
				out = append(out, n)
			}
		}
		e.hud.OverlayNodes.Set(out)
	}
	labels := make([]core.CanvasNode, 0, len(e.nodes))
	for _, n := range e.nodes {
		if isLabeledCanvasNode(n) {
			labels = append(labels, n)
		}
	}
	e.hud.LabelNodes.Set(labels)
}

func (e *CanvasEngine) notifyOverlayTransformIfNeeded() {
	if e.overlayCount > 0 || e.hasEditFloat || e.hud.PendingLinkMenu.GetUntracked() != nil {
		e.hud.OverlayTransformRev.Set(e.hud.OverlayTransformRev.GetUntracked() + 1)
	}
	if len(e.nodes) > 0 {
		e.hud.LabelTransformRev.Set(e.hud.LabelTransformRev.GetUntracked() + 1)
	}
}

func (e *CanvasEngine) setCamera(cam core.CanvasCamera) {
	cam.Zoom = clampZoom(cam.Zoom)
	if cam == e.camera {
		return
	}
	e.camera = cam
	zp := int(math.Round(cam.Zoom * 100))
	if e.hud.ZoomPercent.GetUntracked() != zp {
		e.hud.ZoomPercent.Set(zp)
	}
	e.notifyOverlayTransformIfNeeded()
	e.MarkRenderDirty()
}

func (e *CanvasEngine) setNodes(nodes []core.CanvasNode) {
	e.nodes = nodes
	e.rebuildNodeIndex()
	e.syncOverlayNodes()
	e.refreshFloatingEditFlag()
	e.notifyOverlayTransformIfNeeded()
	e.MarkRenderDirty()
}

func (e *CanvasEngine) setSelectedIDs(ids []string) {
	if slices.Equal(e.selectedIDs, ids) {
		return
	}
	e.selectedIDs = slices.Clone(ids)
	e.hud.SelectedIDs.Set(slices.Clone(ids))
	if e.ws != nil && e.ws.canvasSelectedNodeIDs != nil {
		e.ws.canvasSelectedNodeIDs.Set(slices.Clone(ids))
	}
	e.syncInspectorSelection()
	e.refreshFloatingEditFlag()
	e.MarkRenderDirty()
}

func (e *CanvasEngine) syncInspectorSelection() {
	if e.ws == nil || e.ws.nav == nil || e.ws.nav.GetUntracked() != NavCanvases {
		return
	}
	if len(e.selectedIDs) == 0 {
		e.ws.ClearSelection()
		return
	}
	itemIDs := make([]string, 0, len(e.selectedIDs))
	seen := make(map[string]bool, len(e.selectedIDs))
	for _, id := range e.selectedIDs {
		n, ok := e.NodeByID(id)
		if !ok || n.ItemID == "" || seen[n.ItemID] {
			continue
		}
		seen[n.ItemID] = true
		itemIDs = append(itemIDs, n.ItemID)
	}
	if len(itemIDs) == 0 {
		e.ws.ClearSelection()
		return
	}
	if len(itemIDs) == 1 && len(e.selectedIDs) == 1 {
		e.ws.SelectItem(itemIDs[0], false)
		return
	}
	e.ws.setSelectedIDs(itemIDs)
	e.ws.activeItem.Set(nil)
	e.ws.variantPrimary.Set(nil)
	e.ws.variantItems.Set(nil)
	e.ws.variantGroupID = ""
}

func (e *CanvasEngine) setSelectedEdgeID(id string) {
	if e.selectedEdge == id {
		return
	}
	e.selectedEdge = id
	e.hud.SelectedEdgeID.Set(id)
	e.MarkRenderDirty()
}

func (e *CanvasEngine) refreshFloatingEditFlag() {
	e.hasEditFloat = len(e.selectedIDs) > 0
}

func (e *CanvasEngine) bumpStrokesRev(appendOnly bool) {
	e.strokesRev++
	e.strokesAppend = appendOnly
	e.hud.StrokesRev.Set(e.strokesRev)
	e.MarkRenderDirty()
}

func (e *CanvasEngine) SyncFromActiveCanvas(cur *core.Canvas, rev int) {
	if cur == nil {
		if e.lastCanvasID != "" {
			e.cancelInteraction()
			e.lastCanvasID = ""
			e.lastSyncedRev = rev
			e.undoStack = nil
			e.redoStack = nil
			e.setSelectedIDs(nil)
			e.setSelectedEdgeID("")
			e.hud.EditingTextNodeID.Set("")
			e.hud.EditingDrawNodeID.Set("")
			e.applyToolState(nil)
			e.setCamera(core.CanvasCamera{Zoom: 1})
			e.groups = nil
			e.edges = nil
			e.strokes = nil
			e.rebuildStrokeCounts()
			e.setNodes(nil)
			e.bumpStrokesRev(false)
			e.hud.Empty.Set(true)
		}
		return
	}
	canvasSwitched := e.lastCanvasID != cur.ID
	if canvasSwitched {
		e.cancelInteraction()
		e.lastCanvasID = cur.ID
		e.undoStack = nil
		e.redoStack = nil
		e.setSelectedIDs(nil)
		e.setSelectedEdgeID("")
		e.hud.EditingTextNodeID.Set("")
		e.hud.EditingDrawNodeID.Set("")
		e.hud.AIRefs.Set(nil)
		e.applyToolState(cur.Data.ToolState)
	} else if e.lastSyncedRev == rev {
		return
	}
	e.lastSyncedRev = rev

	e.setCamera(cur.Data.Camera)
	sorted := sortCanvasNodesByZ(cur.Data.Nodes)
	e.groups = slices.Clone(cur.Data.Groups)
	e.hud.GroupsRev.Set(e.hud.GroupsRev.GetUntracked() + 1)
	e.edges = slices.Clone(cur.Data.Edges)

	existingByID := make(map[string]strokeEntry, len(e.strokes))
	for _, ent := range e.strokes {
		existingByID[ent.stroke.ID] = ent
	}
	nextStrokes := make([]strokeEntry, len(cur.Data.Strokes))
	for i, s := range cur.Data.Strokes {
		if prev, ok := existingByID[s.ID]; ok && len(prev.stroke.Points) == len(s.Points) && prev.stroke.Width == s.Width && prev.stroke.Color == s.Color && prev.stroke.TargetItemID == s.TargetItemID {
			nextStrokes[i] = prev
			continue
		}
		sc := s
		sc.Points = slices.Clone(s.Points)
		nextStrokes[i] = newStrokeEntry(sc)
	}
	e.strokes = nextStrokes
	e.rebuildStrokeCounts()
	e.setNodes(sorted)
	e.bumpStrokesRev(false)
	e.hud.Empty.Set(len(sorted) == 0 && len(e.strokes) == 0)

	if !canvasSwitched && len(e.selectedIDs) > 0 {
		kept := make([]string, 0, len(e.selectedIDs))
		for _, id := range e.selectedIDs {
			if _, ok := e.nodeIndex[id]; ok {
				kept = append(kept, id)
			}
		}
		if len(kept) != len(e.selectedIDs) {
			e.setSelectedIDs(kept)
		}
	}
}

func (e *CanvasEngine) rebuildStrokeCounts() {
	clear(e.strokeCounts)
	for _, ent := range e.strokes {
		if ent.stroke.TargetItemID != "" {
			e.strokeCounts[ent.stroke.TargetItemID]++
		}
	}
}

func (e *CanvasEngine) StrokeCountForNode(nodeID string) int {
	return e.strokeCounts[nodeID]
}

func (e *CanvasEngine) snapshotHistory() canvasHistoryEntry {
	return canvasHistoryEntry{
		camera:  e.camera,
		nodes:   slices.Clone(e.nodes),
		groups:  slices.Clone(e.groups),
		edges:   slices.Clone(e.edges),
		strokes: slices.Clone(e.strokes),
	}
}

func (e *CanvasEngine) snapshotData() core.CanvasData {
	nodes := slices.Clone(e.nodes)
	if nodes == nil {
		nodes = []core.CanvasNode{}
	}
	groups := slices.Clone(e.groups)
	if groups == nil {
		groups = []core.CanvasGroup{}
	}
	edges := slices.Clone(e.edges)
	if edges == nil {
		edges = []core.CanvasEdge{}
	}
	strokes := make([]core.CanvasStroke, len(e.strokes))
	for i := range e.strokes {
		strokes[i] = e.strokes[i].stroke
	}
	return core.CanvasData{
		Version:   1,
		Camera:    e.camera,
		ToolState: e.currentToolState(),
		Nodes:     nodes,
		Groups:    groups,
		Edges:     edges,
		Strokes:   strokes,
	}
}

func (e *CanvasEngine) currentToolState() *core.CanvasToolState {
	return &core.CanvasToolState{
		Tool:       e.tool,
		BrushColor: e.brushColor,
		BrushWidth: e.brushWidth,
	}
}

func (e *CanvasEngine) applyToolState(ts *core.CanvasToolState) {
	tool := canvasToolSelect
	col := defaultBrushColor
	width := defaultBrushWidth
	if ts != nil {
		switch ts.Tool {
		case canvasToolSelect, canvasToolPan, canvasToolBrush, canvasToolEraser:
			tool = ts.Tool
		}
		if strings.TrimSpace(ts.BrushColor) != "" {
			col = ts.BrushColor
		}
		if ts.BrushWidth > 0 {
			width = ts.BrushWidth
		}
	}
	e.tool = tool
	e.brushColor = col
	e.brushWidth = width
	e.hud.Tool.Set(tool)
	e.hud.BrushColor.Set(col)
	e.hud.BrushWidth.Set(width)
	if tool != canvasToolBrush && tool != canvasToolEraser {
		e.hasCursor = false
	}
	e.hoverHandle = resizeHandleNone
	e.updateCursor(nsgocore.Point{}, false)
	e.MarkRenderDirty()
}

func (e *CanvasEngine) commitToolState() {
	if e.ws == nil || e.ws.activeCanvas == nil {
		return
	}
	cur := e.ws.activeCanvas.GetUntracked()
	if cur == nil {
		return
	}
	ts := e.currentToolState()
	e.ws.canvasEditMu.Lock()
	cp := *cur
	cp.Data.ToolState = ts
	e.syncingLocal = true
	e.ws.activeCanvas.Set(&cp)
	e.syncingLocal = false
	e.ws.canvasEditMu.Unlock()
	e.ws.ScheduleSaveCanvas(cp.ID, cp.Data)
}

func (e *CanvasEngine) commitToWorkspace(persist bool) {
	if e.ws == nil || e.ws.activeCanvas == nil {
		return
	}
	cur := e.ws.activeCanvas.GetUntracked()
	if cur == nil {
		return
	}
	data := e.snapshotData()
	e.syncingLocal = true
	e.ws.MutateActiveCanvas(func(d *core.CanvasData) {
		*d = data
	}, persist)
	e.syncingLocal = false
	if e.ws.canvasRev != nil {
		e.lastSyncedRev = e.ws.canvasRev.GetUntracked()
	}
	e.hud.Empty.Set(len(data.Nodes) == 0 && len(data.Strokes) == 0)
}

func (e *CanvasEngine) Dispose() {
	e.camTimerMu.Lock()
	e.disposed = true
	if e.camTimer != nil {
		e.camTimer.Stop()
		e.camTimer = nil
	}
	e.camTimerMu.Unlock()
}

func (e *CanvasEngine) scheduleCameraCommit() {
	if e.ws == nil {
		return
	}
	if e.ws.syncLoad {
		e.commitCameraOnly(true)
		return
	}
	e.camTimerMu.Lock()
	if e.disposed {
		e.camTimerMu.Unlock()
		return
	}
	if e.camTimer != nil {
		e.camTimer.Stop()
	}
	e.camTimer = time.AfterFunc(150*time.Millisecond, func() {
		e.ws.postUI(func() {
			e.camTimerMu.Lock()
			disposed := e.disposed
			e.camTimer = nil
			e.camTimerMu.Unlock()
			if disposed || e.ws.isDisposed() {
				return
			}
			e.commitCameraOnly(true)
		})
	})
	e.camTimerMu.Unlock()
}

func (e *CanvasEngine) commitCameraOnly(persist bool) {
	e.camTimerMu.Lock()
	if e.camTimer != nil {
		e.camTimer.Stop()
		e.camTimer = nil
	}
	e.camTimerMu.Unlock()
	if e.ws == nil || e.ws.activeCanvas == nil {
		return
	}
	cur := e.ws.activeCanvas.GetUntracked()
	if cur == nil {
		return
	}
	e.ws.canvasEditMu.Lock()
	cp := *cur
	cp.Data.Camera = e.camera
	e.syncingLocal = true
	e.ws.activeCanvas.Set(&cp)
	e.syncingLocal = false
	e.ws.canvasEditMu.Unlock()
	if persist {
		e.ws.ScheduleSaveCanvas(cp.ID, cp.Data)
	}
}

func (e *CanvasEngine) pushUndo(snap canvasHistoryEntry) {
	e.undoStack = append(e.undoStack, snap)
	if len(e.undoStack) > 50 {
		e.undoStack = e.undoStack[len(e.undoStack)-50:]
	}
	e.redoStack = nil
}

func (e *CanvasEngine) applyHistoryEntry(ent canvasHistoryEntry, persist bool) {
	e.setCamera(ent.camera)
	e.groups = slices.Clone(ent.groups)
	e.hud.GroupsRev.Set(e.hud.GroupsRev.GetUntracked() + 1)
	e.edges = slices.Clone(ent.edges)
	e.strokes = slices.Clone(ent.strokes)
	e.rebuildStrokeCounts()
	e.setNodes(sortCanvasNodesByZ(ent.nodes))
	e.bumpStrokesRev(false)
	e.hud.Empty.Set(len(e.nodes) == 0 && len(e.strokes) == 0)
	e.commitToWorkspace(persist)
}

func (e *CanvasEngine) Undo() {
	e.finishInteraction()
	if len(e.undoStack) == 0 {
		return
	}
	prev := e.undoStack[len(e.undoStack)-1]
	e.undoStack = e.undoStack[:len(e.undoStack)-1]
	e.redoStack = append(e.redoStack, e.snapshotHistory())
	e.applyHistoryEntry(prev, true)
}

func (e *CanvasEngine) Redo() {
	e.finishInteraction()
	if len(e.redoStack) == 0 {
		return
	}
	next := e.redoStack[len(e.redoStack)-1]
	e.redoStack = e.redoStack[:len(e.redoStack)-1]
	e.undoStack = append(e.undoStack, e.snapshotHistory())
	e.applyHistoryEntry(next, true)
}

func (e *CanvasEngine) ClearPendingLinkMenu() {
	if e.hud.PendingLinkMenu.GetUntracked() != nil {
		e.hud.PendingLinkMenu.Set(nil)
		e.MarkRenderDirty()
	}
}

func (e *CanvasEngine) SetTool(t string) {
	e.finishInteraction()
	e.ClearPendingLinkMenu()
	e.hud.EditingTextNodeID.Set("")
	e.tool = t
	e.hud.Tool.Set(t)
	if t != canvasToolBrush && t != canvasToolEraser {
		e.hasCursor = false
	}
	e.hoverHandle = resizeHandleNone
	e.updateCursor(nsgocore.Point{}, false)
	e.MarkRenderDirty()
	e.commitToolState()
}

func (e *CanvasEngine) SetBrushColor(hex string) {
	e.brushColor = hex
	e.hud.BrushColor.Set(hex)
	if e.tool != canvasToolBrush {
		e.SetTool(canvasToolBrush)
		return
	}
	e.MarkRenderDirty()
	e.commitToolState()
}

func (e *CanvasEngine) SetBrushWidth(w float64) {
	e.brushWidth = w
	e.hud.BrushWidth.Set(w)
	e.MarkRenderDirty()
	e.commitToolState()
}

func (e *CanvasEngine) SingleSelectedID() string {
	if len(e.selectedIDs) == 1 {
		return e.selectedIDs[0]
	}
	return ""
}

func (e *CanvasEngine) SingleSelectedIDTracked() string {
	sel := e.hud.SelectedIDs.Get()
	if len(sel) == 1 {
		return sel[0]
	}
	return ""
}

func (e *CanvasEngine) ScreenToWorld(sx, sy float64) (float64, float64) {
	zoom := clampZoom(e.camera.Zoom)
	return sx/zoom + e.camera.X, sy/zoom + e.camera.Y
}

func (e *CanvasEngine) WorldToScreen(wx, wy float64) (float64, float64) {
	zoom := clampZoom(e.camera.Zoom)
	return (wx - e.camera.X) * zoom, (wy - e.camera.Y) * zoom
}

func (e *CanvasEngine) hitTestNode(wx, wy float64) (core.CanvasNode, bool) {
	for i := len(e.nodes) - 1; i >= 0; i-- {
		n := e.nodes[i]
		if wx >= n.X && wx <= n.X+n.W && wy >= n.Y && wy <= n.Y+n.H {
			return n, true
		}
	}
	return core.CanvasNode{}, false
}

func (e *CanvasEngine) nodePortScreenPos(n core.CanvasNode, side canvasPortSide) (float64, float64) {
	if side == portSideLeft {
		return e.WorldToScreen(n.X, n.Y+n.H*0.5)
	}
	return e.WorldToScreen(n.X+n.W, n.Y+n.H*0.5)
}

func (e *CanvasEngine) hitTestPort(sx, sy float64) (core.CanvasNode, canvasPortSide) {
	if e.tool != canvasToolSelect {
		return core.CanvasNode{}, portSideNone
	}
	for i := len(e.nodes) - 1; i >= 0; i-- {
		n := e.nodes[i]
		if n.ID != e.hoverNodeID && !slices.Contains(e.selectedIDs, n.ID) {
			continue
		}
		rx, ry := e.nodePortScreenPos(n, portSideRight)
		if math.Hypot(sx-rx, sy-ry) <= canvasPortHitRadius {
			return n, portSideRight
		}
		lx, ly := e.nodePortScreenPos(n, portSideLeft)
		if math.Hypot(sx-lx, sy-ly) <= canvasPortHitRadius {
			return n, portSideLeft
		}
	}
	return core.CanvasNode{}, portSideNone
}

func (e *CanvasEngine) hitTestEdge(sx, sy float64) (core.CanvasEdge, bool) {
	if len(e.edges) == 0 {
		return core.CanvasEdge{}, false
	}
	for i := len(e.edges) - 1; i >= 0; i-- {
		ed := e.edges[i]
		fromN, ok0 := e.NodeByID(ed.FromNodeID)
		toN, ok1 := e.NodeByID(ed.ToNodeID)
		if !ok0 || !ok1 {
			continue
		}
		x0, y0 := e.nodePortScreenPos(fromN, portSideRight)
		x1, y1 := e.nodePortScreenPos(toN, portSideLeft)
		if hitTestEdgeBezier(sx, sy, x0, y0, x1, y1, canvasEdgeHitRadius) {
			return ed, true
		}
	}
	return core.CanvasEdge{}, false
}

func (e *CanvasEngine) hasEdge(fromID, toID string) bool {
	for _, ed := range e.edges {
		if ed.FromNodeID == fromID && ed.ToNodeID == toID {
			return true
		}
	}
	return false
}

func (e *CanvasEngine) AddEdge(fromID, toID string) bool {
	if fromID == "" || toID == "" || fromID == toID {
		return false
	}
	if e.hasEdge(fromID, toID) {
		return false
	}
	e.pushUndo(e.snapshotHistory())
	e.edges = append(slices.Clone(e.edges), core.CanvasEdge{
		ID:         fmt.Sprintf("edge_%d", time.Now().UnixNano()),
		FromNodeID: fromID,
		ToNodeID:   toID,
		CreatedAt:  time.Now().UnixMilli(),
	})
	e.MarkRenderDirty()
	e.commitToWorkspace(true)
	return true
}

func (e *CanvasEngine) RemoveEdge(edgeID string) {
	if edgeID == "" {
		return
	}
	kept := make([]core.CanvasEdge, 0, len(e.edges))
	removed := false
	for _, ed := range e.edges {
		if ed.ID == edgeID {
			removed = true
			continue
		}
		kept = append(kept, ed)
	}
	if !removed {
		return
	}
	e.pushUndo(e.snapshotHistory())
	e.edges = kept
	if e.selectedEdge == edgeID {
		e.setSelectedEdgeID("")
	}
	e.MarkRenderDirty()
	e.commitToWorkspace(true)
}

func (e *CanvasEngine) ClearNodeEdges(nodeID string) {
	if nodeID == "" {
		return
	}
	kept := make([]core.CanvasEdge, 0, len(e.edges))
	removed := false
	for _, ed := range e.edges {
		if ed.FromNodeID == nodeID || ed.ToNodeID == nodeID {
			removed = true
			continue
		}
		kept = append(kept, ed)
	}
	if !removed {
		return
	}
	e.pushUndo(e.snapshotHistory())
	e.edges = kept
	e.setSelectedEdgeID("")
	e.MarkRenderDirty()
	e.commitToWorkspace(true)
}

func (e *CanvasEngine) NodeHasEdges(nodeID string) bool {
	for _, ed := range e.edges {
		if ed.FromNodeID == nodeID || ed.ToNodeID == nodeID {
			return true
		}
	}
	return false
}

func (e *CanvasEngine) AddBoardNode(defaultLabelPrefix, connectFromNodeID string) core.CanvasNode {
	return e.addBoardNodeInternal(defaultLabelPrefix, connectFromNodeID, portSideRight, nil)
}

func (e *CanvasEngine) AddBoardNodeAt(defaultLabelPrefix, connectNodeID string, connectSide canvasPortSide, wx, wy float64) core.CanvasNode {
	pos := core.CanvasStrokePoint{X: wx, Y: wy}
	return e.addBoardNodeInternal(defaultLabelPrefix, connectNodeID, connectSide, &pos)
}

func (e *CanvasEngine) addBoardNodeInternal(defaultLabelPrefix, connectNodeID string, connectSide canvasPortSide, dropPos *core.CanvasStrokePoint) core.CanvasNode {
	e.finishInteraction()
	e.ClearPendingLinkMenu()
	boardCount := 0
	maxZ := 0
	for _, n := range e.nodes {
		if n.Kind == core.CanvasNodeKindBoard {
			boardCount++
		}
		if n.ZOrder > maxZ {
			maxZ = n.ZOrder
		}
	}
	w, h := 480.0, 480.0
	zoom := clampZoom(e.camera.Zoom)
	posX := e.camera.X + (e.viewportW*0.5)/zoom - w*0.5
	posY := e.camera.Y + (e.viewportH*0.5)/zoom - h*0.5
	if dropPos != nil {
		if connectSide == portSideLeft {
			posX = dropPos.X - w
		} else {
			posX = dropPos.X
		}
		posY = dropPos.Y - h*0.5
	} else if connectNodeID != "" {
		if src, ok := e.NodeByID(connectNodeID); ok {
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
	e.pushUndo(e.snapshotHistory())
	if connectNodeID != "" {
		fromID, toID := connectNodeID, newNode.ID
		if connectSide == portSideLeft {
			fromID, toID = newNode.ID, connectNodeID
		}
		e.edges = append(slices.Clone(e.edges), core.CanvasEdge{
			ID:         fmt.Sprintf("edge_%d", time.Now().UnixNano()),
			FromNodeID: fromID,
			ToNodeID:   toID,
			CreatedAt:  time.Now().UnixMilli(),
		})
	}
	e.setNodes(append(slices.Clone(e.nodes), newNode))
	e.setSelectedIDs([]string{newNode.ID})
	e.setSelectedEdgeID("")
	e.hud.EditingTextNodeID.Set(newNode.ID)
	e.commitToWorkspace(true)
	return newNode
}

func (e *CanvasEngine) AddTextNode(defaultLabelPrefix, text, connectFromNodeID string) core.CanvasNode {
	return e.addTextNodeInternal(defaultLabelPrefix, text, connectFromNodeID, portSideRight, nil)
}

func (e *CanvasEngine) AddTextNodeAt(defaultLabelPrefix, text, connectNodeID string, connectSide canvasPortSide, wx, wy float64) core.CanvasNode {
	pos := core.CanvasStrokePoint{X: wx, Y: wy}
	return e.addTextNodeInternal(defaultLabelPrefix, text, connectNodeID, connectSide, &pos)
}

func (e *CanvasEngine) addTextNodeInternal(defaultLabelPrefix, text, connectNodeID string, connectSide canvasPortSide, dropPos *core.CanvasStrokePoint) core.CanvasNode {
	e.finishInteraction()
	e.ClearPendingLinkMenu()
	textCount := 0
	maxZ := 0
	for _, n := range e.nodes {
		if n.Kind == core.CanvasNodeKindText {
			textCount++
		}
		if n.ZOrder > maxZ {
			maxZ = n.ZOrder
		}
	}
	w, h := 240.0, 220.0
	zoom := clampZoom(e.camera.Zoom)
	posX := e.camera.X + (e.viewportW*0.5)/zoom - w*0.5
	posY := e.camera.Y + (e.viewportH*0.5)/zoom - h*0.5
	if dropPos != nil {
		if connectSide == portSideLeft {
			posX = dropPos.X - w
		} else {
			posX = dropPos.X
		}
		posY = dropPos.Y - h*0.5
	} else if connectNodeID != "" {
		if src, ok := e.NodeByID(connectNodeID); ok {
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
	e.pushUndo(e.snapshotHistory())
	if connectNodeID != "" {
		fromID, toID := connectNodeID, newNode.ID
		if connectSide == portSideLeft {
			fromID, toID = newNode.ID, connectNodeID
		}
		e.edges = append(slices.Clone(e.edges), core.CanvasEdge{
			ID:         fmt.Sprintf("edge_%d", time.Now().UnixNano()),
			FromNodeID: fromID,
			ToNodeID:   toID,
			CreatedAt:  time.Now().UnixMilli(),
		})
	}
	e.setNodes(append(slices.Clone(e.nodes), newNode))
	e.setSelectedIDs([]string{newNode.ID})
	e.setSelectedEdgeID("")
	e.hud.EditingTextNodeID.Set(newNode.ID)
	e.commitToWorkspace(true)
	return newNode
}

func (e *CanvasEngine) UpdateNodeText(nodeID, text string) {
	idx, ok := e.nodeIndex[nodeID]
	if !ok || idx < 0 || idx >= len(e.nodes) || e.nodes[idx].Text == text {
		return
	}
	updated := slices.Clone(e.nodes)
	updated[idx].Text = text
	e.setNodes(updated)
	e.commitToWorkspace(true)
}

func (e *CanvasEngine) NodeDisplayName(n core.CanvasNode) string {
	if lbl := strings.TrimSpace(n.Label); lbl != "" {
		return lbl
	}
	if n.ItemID != "" && e.ws != nil {
		if it, ok := e.ws.CanvasItemByID(n.ItemID); ok && strings.TrimSpace(it.Name) != "" {
			return strings.TrimSpace(it.Name)
		}
	}
	if n.Kind == core.CanvasNodeKindSubject {
		return "Subject"
	}
	if n.Kind == core.CanvasNodeKindBoard {
		return "Board"
	}
	return n.ID
}

func (e *CanvasEngine) SetNodeLabel(nodeID, label string) {
	idx, ok := e.nodeIndex[nodeID]
	if !ok || idx < 0 || idx >= len(e.nodes) {
		return
	}
	trimmed := strings.TrimSpace(label)
	if e.nodes[idx].Label == trimmed {
		return
	}
	e.pushUndo(e.snapshotHistory())
	updated := slices.Clone(e.nodes)
	updated[idx].Label = trimmed
	e.setNodes(updated)
	e.commitToWorkspace(true)
}

func (e *CanvasEngine) AddSubjectNode(defaultLabelPrefix, connectFromNodeID string) core.CanvasNode {
	return e.addSubjectNodeInternal(defaultLabelPrefix, connectFromNodeID, portSideRight, nil)
}

func (e *CanvasEngine) AddSubjectNodeAt(defaultLabelPrefix, connectNodeID string, connectSide canvasPortSide, wx, wy float64) core.CanvasNode {
	pos := core.CanvasStrokePoint{X: wx, Y: wy}
	return e.addSubjectNodeInternal(defaultLabelPrefix, connectNodeID, connectSide, &pos)
}

func (e *CanvasEngine) addSubjectNodeInternal(defaultLabelPrefix, connectNodeID string, connectSide canvasPortSide, dropPos *core.CanvasStrokePoint) core.CanvasNode {
	e.finishInteraction()
	e.ClearPendingLinkMenu()
	subjectCount := 0
	maxZ := 0
	for _, n := range e.nodes {
		if n.Kind == core.CanvasNodeKindSubject {
			subjectCount++
		}
		if n.ZOrder > maxZ {
			maxZ = n.ZOrder
		}
	}
	w, h := 300.0, 340.0
	zoom := clampZoom(e.camera.Zoom)
	posX := e.camera.X + (e.viewportW*0.5)/zoom - w*0.5
	posY := e.camera.Y + (e.viewportH*0.5)/zoom - h*0.5
	if dropPos != nil {
		if connectSide == portSideLeft {
			posX = dropPos.X - w
		} else {
			posX = dropPos.X
		}
		posY = dropPos.Y - h*0.5
	} else if connectNodeID != "" {
		if src, ok := e.NodeByID(connectNodeID); ok {
			posX = src.X + src.W + 84
			posY = src.Y
		}
	}
	prefix := strings.TrimSpace(defaultLabelPrefix)
	if prefix == "" {
		prefix = "Subject"
	}
	label := fmt.Sprintf("%s %d", prefix, subjectCount+1)
	newNode := core.CanvasNode{
		ID:        fmt.Sprintf("sub_%d", time.Now().UnixNano()),
		Kind:      core.CanvasNodeKindSubject,
		MediaType: "subject",
		Label:     label,
		X:         math.Round(posX),
		Y:         math.Round(posY),
		W:         w,
		H:         h,
		ZOrder:    maxZ + 1,
		Status:    core.CanvasNodeStatusDone,
		CreatedAt: time.Now().UnixMilli(),
	}
	e.pushUndo(e.snapshotHistory())
	if connectNodeID != "" {
		fromID, toID := connectNodeID, newNode.ID
		if connectSide == portSideLeft {
			fromID, toID = newNode.ID, connectNodeID
		}
		e.edges = append(slices.Clone(e.edges), core.CanvasEdge{
			ID:         fmt.Sprintf("edge_%d", time.Now().UnixNano()),
			FromNodeID: fromID,
			ToNodeID:   toID,
			CreatedAt:  time.Now().UnixMilli(),
		})
	}
	e.setNodes(append(slices.Clone(e.nodes), newNode))
	e.setSelectedIDs([]string{newNode.ID})
	e.setSelectedEdgeID("")
	e.commitToWorkspace(true)
	return newNode
}

func (e *CanvasEngine) AddItemsToSubject(nodeID string, itemIDs []string) {
	if nodeID == "" || len(itemIDs) == 0 {
		return
	}
	idx, ok := e.nodeIndex[nodeID]
	if !ok || idx < 0 || idx >= len(e.nodes) || e.nodes[idx].Kind != core.CanvasNodeKindSubject {
		return
	}
	existing := make(map[string]bool, len(e.nodes[idx].SubjectItemIDs))
	for _, id := range e.nodes[idx].SubjectItemIDs {
		existing[id] = true
	}
	nextIDs := slices.Clone(e.nodes[idx].SubjectItemIDs)
	added := false
	for _, raw := range itemIDs {
		id := strings.TrimSpace(raw)
		if id == "" || existing[id] {
			continue
		}
		existing[id] = true
		nextIDs = append(nextIDs, id)
		added = true
	}
	if !added {
		return
	}
	e.pushUndo(e.snapshotHistory())
	updated := slices.Clone(e.nodes)
	updated[idx].SubjectItemIDs = nextIDs
	e.setNodes(updated)
	e.commitToWorkspace(true)
}

func (e *CanvasEngine) RemoveItemFromSubject(nodeID, itemID string) {
	if nodeID == "" || itemID == "" {
		return
	}
	idx, ok := e.nodeIndex[nodeID]
	if !ok || idx < 0 || idx >= len(e.nodes) || e.nodes[idx].Kind != core.CanvasNodeKindSubject {
		return
	}
	cur := e.nodes[idx].SubjectItemIDs
	next := make([]string, 0, len(cur))
	removed := false
	for _, id := range cur {
		if id == itemID {
			removed = true
			continue
		}
		next = append(next, id)
	}
	if !removed {
		return
	}
	e.pushUndo(e.snapshotHistory())
	updated := slices.Clone(e.nodes)
	updated[idx].SubjectItemIDs = next
	e.setNodes(updated)
	e.commitToWorkspace(true)
}

func (e *CanvasEngine) hitTestResizeHandle(sx, sy float64) (core.CanvasNode, canvasResizeHandle) {
	if e.tool != canvasToolSelect {
		return core.CanvasNode{}, resizeHandleNone
	}
	selID := e.SingleSelectedID()
	if selID == "" {
		return core.CanvasNode{}, resizeHandleNone
	}
	n, ok := e.NodeByID(selID)
	if !ok || n.Status == core.CanvasNodeStatusGenerating || !canvasNodeResizable(n) {
		return core.CanvasNode{}, resizeHandleNone
	}
	x0, y0 := e.WorldToScreen(n.X, n.Y)
	x1, y1 := e.WorldToScreen(n.X+n.W, n.Y+n.H)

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

func (e *CanvasEngine) setCursorStyle(cur nsgocore.Cursor) {
	if e.hud.Cursor.GetUntracked() != cur {
		e.hud.Cursor.Set(cur)
	}
}

func (e *CanvasEngine) setHoverState(nodeID string, port canvasPortHit, handle canvasResizeHandle) {
	if e.hoverNodeID != nodeID || e.hoverPort != port || e.hoverHandle != handle {
		e.hoverNodeID = nodeID
		e.hoverPort = port
		e.hoverHandle = handle
		e.MarkRenderDirty()
	}
}

func (e *CanvasEngine) updateCursor(pos nsgocore.Point, hasPos bool) {
	if e.mode == canvasModePan {
		e.setCursorStyle(nsgocore.CursorGrabbing)
		return
	}
	if e.mode == canvasModeMoveNodes {
		e.setCursorStyle(nsgocore.CursorMove)
		return
	}
	if e.mode == canvasModeResizeNode {
		if e.resizeHandle == resizeHandleNW || e.resizeHandle == resizeHandleSE {
			e.setCursorStyle(nsgocore.CursorNwseResize)
		} else {
			e.setCursorStyle(nsgocore.CursorNeswResize)
		}
		return
	}
	if e.mode == canvasModeLink {
		e.setCursorStyle(nsgocore.CursorCrosshair)
		return
	}
	if e.spaceHeld || e.tool == canvasToolPan {
		e.setCursorStyle(nsgocore.CursorGrab)
		return
	}
	if e.tool == canvasToolBrush || e.tool == canvasToolEraser {
		e.setCursorStyle(nsgocore.CursorCrosshair)
		return
	}
	if e.tool == canvasToolSelect && currentStylusSnapshot().HasTablet {
		e.setHoverState(e.hoverNodeID, canvasPortHit{}, resizeHandleNone)
		e.setCursorStyle(nsgocore.CursorCrosshair)
		return
	}
	if hasPos && e.tool == canvasToolSelect {
		_, h := e.hitTestResizeHandle(float64(pos.X), float64(pos.Y))
		switch h {
		case resizeHandleNW, resizeHandleSE:
			e.setHoverState(e.hoverNodeID, canvasPortHit{}, h)
			e.setCursorStyle(nsgocore.CursorNwseResize)
			return
		case resizeHandleNE, resizeHandleSW:
			e.setHoverState(e.hoverNodeID, canvasPortHit{}, h)
			e.setCursorStyle(nsgocore.CursorNeswResize)
			return
		}
		if pn, pside := e.hitTestPort(float64(pos.X), float64(pos.Y)); pside != portSideNone {
			e.setHoverState(pn.ID, canvasPortHit{NodeID: pn.ID, Side: pside}, resizeHandleNone)
			e.setCursorStyle(nsgocore.CursorPointer)
			return
		}
		wx, wy := e.ScreenToWorld(float64(pos.X), float64(pos.Y))
		if nd, hit := e.hitTestNode(wx, wy); hit {
			e.setHoverState(nd.ID, canvasPortHit{}, resizeHandleNone)
			e.setCursorStyle(nsgocore.CursorMove)
			return
		}
		e.setHoverState("", canvasPortHit{}, resizeHandleNone)
		if _, edgeHit := e.hitTestEdge(float64(pos.X), float64(pos.Y)); edgeHit {
			e.setCursorStyle(nsgocore.CursorPointer)
			return
		}
	}
	e.setHoverState(e.hoverNodeID, canvasPortHit{}, resizeHandleNone)
	e.setCursorStyle(nsgocore.CursorDefault)
}

func (e *CanvasEngine) ZoomAround(sx, sy, factor float64, persist bool) {
	if factor <= 0 || math.IsNaN(factor) || math.IsInf(factor, 0) {
		return
	}
	oldZoom := clampZoom(e.camera.Zoom)
	newZoom := clampZoom(oldZoom * factor)
	if math.Abs(newZoom-oldZoom) < 1e-4 {
		return
	}
	wx := sx/oldZoom + e.camera.X
	wy := sy/oldZoom + e.camera.Y
	e.setCamera(core.CanvasCamera{
		X:    wx - sx/newZoom,
		Y:    wy - sy/newZoom,
		Zoom: newZoom,
	})
	if persist {
		e.commitCameraOnly(true)
	}
}

func (e *CanvasEngine) FitToView() {
	e.finishInteraction()
	if len(e.nodes) == 0 {
		e.setCamera(core.CanvasCamera{X: 0, Y: 0, Zoom: 1})
		e.commitCameraOnly(true)
		return
	}
	minX, minY := math.MaxFloat64, math.MaxFloat64
	maxX, maxY := -math.MaxFloat64, -math.MaxFloat64
	for _, n := range e.nodes {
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
	vw := max(200.0, e.viewportW-pad*2)
	vh := max(200.0, e.viewportH-pad*2)
	zoom := clampZoom(min(vw/bw, vh/bh))
	if zoom > 1.5 {
		zoom = 1.5
	}
	cx := (minX + maxX) * 0.5
	cy := (minY + maxY) * 0.5
	e.setCamera(core.CanvasCamera{
		X:    cx - (e.viewportW*0.5)/zoom,
		Y:    cy - (e.viewportH*0.5)/zoom,
		Zoom: zoom,
	})
	e.commitCameraOnly(true)
}

func (e *CanvasEngine) Arrange(mode string) {
	e.finishInteraction()
	if len(e.nodes) == 0 {
		return
	}
	nodes := slices.Clone(e.nodes)
	useSel := len(e.selectedIDs) >= 2
	targetIdx := make([]int, 0, len(nodes))
	for i, n := range nodes {
		if !useSel || slices.Contains(e.selectedIDs, n.ID) {
			targetIdx = append(targetIdx, i)
		}
	}
	if len(targetIdx) == 0 {
		return
	}
	e.pushUndo(e.snapshotHistory())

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
	case "columns":
		targetW := 280.0
		curX := minX
		curY := minY
		maxColH := 1000.0
		for _, idx := range targetIdx {
			n := &nodes[idx]
			ratio := 1.0
			if n.W > 0 {
				ratio = n.H / n.W
			}
			n.W = targetW
			n.H = math.Round(targetW * ratio)
			if curY > minY && curY-minY+n.H > maxColH {
				curY = minY
				curX += targetW + gap
			}
			n.X = curX
			n.Y = curY
			curY += n.H + gap
		}
		e.setNodes(nodes)
		e.commitToWorkspace(true)
		if !useSel {
			e.FitToView()
		}
		return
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
		e.setNodes(nodes)
		e.commitToWorkspace(true)
		if !useSel {
			e.FitToView()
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
	e.setNodes(nodes)
	e.commitToWorkspace(true)
	if !useSel {
		e.FitToView()
	}
}

func (e *CanvasEngine) SelectionBoundsWorld() (x, y, w, h float64, ok bool) {
	if len(e.selectedIDs) == 0 {
		return 0, 0, 0, 0, false
	}
	minX, minY := math.MaxFloat64, math.MaxFloat64
	maxX, maxY := -math.MaxFloat64, -math.MaxFloat64
	found := false
	for _, id := range e.selectedIDs {
		n, exists := e.NodeByID(id)
		if !exists {
			continue
		}
		found = true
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
	if !found {
		return 0, 0, 0, 0, false
	}
	return minX, minY, maxX - minX, maxY - minY, true
}

func (e *CanvasEngine) groupMemberIDs(groupID string) []string {
	if groupID == "" {
		return nil
	}
	var ids []string
	for _, n := range e.nodes {
		if n.GroupID == groupID {
			ids = append(ids, n.ID)
		}
	}
	return ids
}

func (e *CanvasEngine) pruneEmptyGroups() {
	if len(e.groups) == 0 {
		return
	}
	counts := make(map[string]int, len(e.groups))
	for _, n := range e.nodes {
		if n.GroupID != "" {
			counts[n.GroupID]++
		}
	}
	kept := make([]core.CanvasGroup, 0, len(e.groups))
	for _, g := range e.groups {
		if counts[g.ID] > 0 {
			kept = append(kept, g)
		}
	}
	e.groups = kept
	e.hud.GroupsRev.Set(e.hud.GroupsRev.GetUntracked() + 1)
}

func (e *CanvasEngine) SelectionHasGroup() bool {
	for _, id := range e.selectedIDs {
		if n, ok := e.NodeByID(id); ok && n.GroupID != "" {
			return true
		}
	}
	return false
}

func (e *CanvasEngine) GroupSelected(label string) string {
	e.finishInteraction()
	if len(e.selectedIDs) < 2 {
		return ""
	}
	selSet := make(map[string]bool, len(e.selectedIDs))
	for _, id := range e.selectedIDs {
		selSet[id] = true
	}
	e.pushUndo(e.snapshotHistory())
	gid := fmt.Sprintf("grp_%d", time.Now().UnixNano())
	if strings.TrimSpace(label) == "" {
		label = fmt.Sprintf("Group %d", len(e.groups)+1)
	}
	e.groups = append(slices.Clone(e.groups), core.CanvasGroup{
		ID:        gid,
		Label:     strings.TrimSpace(label),
		CreatedAt: time.Now().UnixMilli(),
	})
	updated := slices.Clone(e.nodes)
	for i := range updated {
		if selSet[updated[i].ID] {
			updated[i].GroupID = gid
		}
	}
	e.setNodes(updated)
	e.pruneEmptyGroups()
	e.commitToWorkspace(true)
	return gid
}

func (e *CanvasEngine) UngroupSelected() {
	e.finishInteraction()
	if len(e.selectedIDs) == 0 {
		return
	}
	targetGroups := make(map[string]bool)
	for _, id := range e.selectedIDs {
		if n, ok := e.NodeByID(id); ok && n.GroupID != "" {
			targetGroups[n.GroupID] = true
		}
	}
	if len(targetGroups) == 0 {
		return
	}
	e.pushUndo(e.snapshotHistory())
	updated := slices.Clone(e.nodes)
	for i := range updated {
		if targetGroups[updated[i].GroupID] {
			updated[i].GroupID = ""
		}
	}
	e.setNodes(updated)
	e.pruneEmptyGroups()
	e.commitToWorkspace(true)
}

func (e *CanvasEngine) StackSelected() {
	e.finishInteraction()
	if len(e.selectedIDs) < 2 {
		return
	}
	selSet := make(map[string]bool, len(e.selectedIDs))
	for _, id := range e.selectedIDs {
		selSet[id] = true
	}
	targetIdx := make([]int, 0, len(e.selectedIDs))
	anchorX, anchorY := math.MaxFloat64, math.MaxFloat64
	maxZ := 0
	for i, n := range e.nodes {
		if n.ZOrder > maxZ {
			maxZ = n.ZOrder
		}
		if selSet[n.ID] {
			targetIdx = append(targetIdx, i)
			if n.X < anchorX {
				anchorX = n.X
			}
			if n.Y < anchorY {
				anchorY = n.Y
			}
		}
	}
	if len(targetIdx) < 2 {
		return
	}
	e.pushUndo(e.snapshotHistory())
	updated := slices.Clone(e.nodes)
	for k, idx := range targetIdx {
		maxZ++
		updated[idx].X = math.Round(anchorX + float64(k)*16.0)
		updated[idx].Y = math.Round(anchorY + float64(k)*12.0)
		updated[idx].ZOrder = maxZ
	}
	e.setNodes(sortCanvasNodesByZ(updated))
	e.commitToWorkspace(true)
}

func (e *CanvasEngine) SetAIRefs(refs []canvasAIRef) {
	kept := make([]canvasAIRef, 0, len(refs))
	seen := make(map[string]bool, len(refs))
	for _, r := range refs {
		if r.Key == "" || seen[r.Key] {
			continue
		}
		seen[r.Key] = true
		kept = append(kept, r)
	}
	e.hud.AIRefs.Set(kept)
}

func (e *CanvasEngine) canvasRefFromNode(n core.CanvasNode) canvasAIRef {
	cat := canvasNodeRefCategory(n)
	itemID := n.ItemID
	if itemID == "" && n.Kind == core.CanvasNodeKindSubject && len(n.SubjectItemIDs) > 0 {
		itemID = n.SubjectItemIDs[0]
	}
	return canvasAIRef{
		Key:       "node:" + n.ID,
		NodeID:    n.ID,
		ItemID:    itemID,
		MediaType: cat,
		Label:     e.NodeDisplayName(n),
	}
}

func (e *CanvasEngine) AddNodeAsAIRef(nodeID string) {
	n, ok := e.NodeByID(nodeID)
	if !ok || !e.isAIRefCapableNode(n) {
		return
	}
	cur := slices.Clone(e.hud.AIRefs.GetUntracked())
	ref := e.canvasRefFromNode(n)
	for _, existing := range cur {
		if existing.Key == ref.Key {
			e.hud.AIBarOpen.Set(true)
			return
		}
	}
	cur = append(cur, ref)
	e.hud.AIRefs.Set(cur)
	e.hud.AIBarOpen.Set(true)
}

func (e *CanvasEngine) MentionCandidates(query string) []canvasMentionCandidate {
	q := strings.ToLower(strings.TrimSpace(query))
	var subjects []canvasMentionCandidate
	var others []canvasMentionCandidate
	for _, n := range e.nodes {
		if n.Status == core.CanvasNodeStatusGenerating || n.Status == core.CanvasNodeStatusError {
			continue
		}
		if n.Kind == core.CanvasNodeKindSubject {
			name := e.NodeDisplayName(n)
			if q != "" && !strings.Contains(strings.ToLower(name), q) {
				continue
			}
			firstItem := ""
			if len(n.SubjectItemIDs) > 0 {
				firstItem = n.SubjectItemIDs[0]
			}
			subjects = append(subjects, canvasMentionCandidate{
				NodeID:      n.ID,
				Kind:        n.Kind,
				DisplayName: name,
				ItemID:      firstItem,
				ImageCount:  len(n.SubjectItemIDs),
				Description: strings.TrimSpace(n.Text),
			})
			continue
		}
		if n.Kind == core.CanvasNodeKindItem && n.ItemID != "" && (n.MediaType == "" || n.MediaType == "image") {
			name := e.NodeDisplayName(n)
			if q != "" && !strings.Contains(strings.ToLower(name), q) {
				continue
			}
			others = append(others, canvasMentionCandidate{
				NodeID:      n.ID,
				Kind:        n.Kind,
				DisplayName: name,
				ItemID:      n.ItemID,
				ImageCount:  1,
			})
			continue
		}
		if n.Kind == core.CanvasNodeKindBoard && e.StrokeCountForNode(n.ID) > 0 {
			name := e.NodeDisplayName(n)
			if q != "" && !strings.Contains(strings.ToLower(name), q) {
				continue
			}
			others = append(others, canvasMentionCandidate{
				NodeID:      n.ID,
				Kind:        n.Kind,
				DisplayName: name,
				ImageCount:  1,
			})
		}
	}
	return append(subjects, others...)
}

func extractActiveMentionQuery(prompt string, candidates []canvasMentionCandidate) (string, int, bool) {
	atIdx := strings.LastIndex(prompt, "@")
	if atIdx < 0 {
		return "", -1, false
	}
	tail := prompt[atIdx+1:]
	if strings.ContainsAny(tail, "\n\r") {
		return "", -1, false
	}
	if strings.HasSuffix(tail, " ") {
		trimmed := strings.ToLower(strings.TrimSpace(tail))
		for _, c := range candidates {
			if strings.ToLower(strings.TrimSpace(c.DisplayName)) == trimmed {
				return "", -1, false
			}
		}
	}
	return tail, atIdx, true
}

func (e *CanvasEngine) ResolvePromptMentionNodes(prompt string) []core.CanvasNode {
	if !strings.Contains(prompt, "@") {
		return nil
	}
	type namedNode struct {
		node     core.CanvasNode
		lowerTag string
	}
	var pool []namedNode
	for _, n := range e.nodes {
		if !e.isAIRefCapableNode(n) {
			continue
		}
		if n.Kind == core.CanvasNodeKindText {
			continue
		}
		name := strings.TrimSpace(e.NodeDisplayName(n))
		if name == "" {
			continue
		}
		pool = append(pool, namedNode{
			node:     n,
			lowerTag: "@" + strings.ToLower(name),
		})
	}
	slices.SortFunc(pool, func(a, b namedNode) int {
		if len(a.lowerTag) != len(b.lowerTag) {
			return len(b.lowerTag) - len(a.lowerTag)
		}
		return strings.Compare(a.node.ID, b.node.ID)
	})

	lowerPrompt := strings.ToLower(prompt)
	type matched struct {
		pos  int
		node core.CanvasNode
	}
	var hits []matched
	seen := make(map[string]bool)
	for _, entry := range pool {
		pos := strings.Index(lowerPrompt, entry.lowerTag)
		if pos < 0 || seen[entry.node.ID] {
			continue
		}
		seen[entry.node.ID] = true
		hits = append(hits, matched{pos: pos, node: entry.node})
	}
	slices.SortFunc(hits, func(a, b matched) int {
		return a.pos - b.pos
	})
	out := make([]core.CanvasNode, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.node)
	}
	return out
}

func (e *CanvasEngine) canvasRefFromItemID(itemID string) (canvasAIRef, bool) {
	itemID = strings.TrimSpace(itemID)
	if itemID == "" || e.ws == nil {
		return canvasAIRef{}, false
	}
	mediaType := "image"
	label := ""
	if it, ok := e.ws.CanvasItemByID(itemID); ok {
		mt := core.DetectCanvasMediaType(&it)
		switch mt {
		case "video", "audio":
			mediaType = mt
		case "file":
			mediaType = "doc"
		default:
			mediaType = "image"
		}
		label = it.Name
	}
	return canvasAIRef{
		Key:       "item:" + itemID,
		ItemID:    itemID,
		MediaType: mediaType,
		Label:     label,
	}, true
}

func (e *CanvasEngine) AddSelectedAsAIRefs() {
	cur := slices.Clone(e.hud.AIRefs.GetUntracked())
	seen := make(map[string]bool, len(cur))
	for _, r := range cur {
		seen[r.Key] = true
	}
	for _, id := range e.selectedIDs {
		if n, ok := e.NodeByID(id); ok && e.isAIRefCapableNode(n) {
			ref := e.canvasRefFromNode(n)
			if !seen[ref.Key] {
				seen[ref.Key] = true
				cur = append(cur, ref)
			}
		}
	}
	e.hud.AIRefs.Set(cur)
	e.hud.AIBarOpen.Set(true)
}

func (e *CanvasEngine) StitchSelectedNodes(layout string, successToast string) {
	if e == nil || e.ws == nil || e.ws.svc == nil || e.lastCanvasID == "" {
		return
	}
	stitchIDs := make([]string, 0, len(e.selectedIDs))
	minY := math.MaxFloat64
	maxX := -math.MaxFloat64
	maxZ := 0
	for _, n := range e.nodes {
		if n.ZOrder > maxZ {
			maxZ = n.ZOrder
		}
	}
	for _, id := range e.selectedIDs {
		n, ok := e.NodeByID(id)
		if !ok || !e.isAIRefCapableNode(n) {
			continue
		}
		stitchIDs = append(stitchIDs, n.ID)
		if n.X+n.W > maxX {
			maxX = n.X + n.W
		}
		if n.Y < minY {
			minY = n.Y
		}
	}
	if len(stitchIDs) < 2 {
		return
	}

	e.commitToWorkspace(true)
	e.ws.FlushCanvasSave()

	canvasID := e.lastCanvasID
	includeStrokes := true
	placeX := math.Round(maxX + 64)
	placeY := math.Round(minY)
	zOrder := maxZ + 1

	run := func() {
		resp, err := e.ws.svc.CreateCollage(core.CollageRequest{
			CanvasID:       canvasID,
			NodeIDs:        stitchIDs,
			Layout:         layout,
			IncludeStrokes: &includeStrokes,
			SaveToLibrary:  true,
		})
		e.ws.postUI(func() {
			if e.ws.isDisposed() || e.lastCanvasID != canvasID {
				return
			}
			if err != nil {
				e.ws.Toast(ui.ToastError, err.Error())
				return
			}
			if resp == nil || resp.Item == nil {
				return
			}
			item := *resp.Item
			w, h := 360.0, 360.0
			if resp.Width > 0 && resp.Height > 0 {
				aspect := float64(resp.Width) / float64(resp.Height)
				if aspect >= 1 {
					w = 420
					h = math.Max(140, math.Round(w/aspect))
				} else {
					h = 420
					w = math.Max(140, math.Round(h*aspect))
				}
			}
			newNode := core.CanvasNode{
				ID:        fmt.Sprintf("node_%d", time.Now().UnixNano()),
				Kind:      core.CanvasNodeKindItem,
				ItemID:    item.ID,
				MediaType: core.DetectCanvasMediaType(&item),
				Label:     item.Name,
				X:         placeX,
				Y:         placeY,
				W:         w,
				H:         h,
				ZOrder:    zOrder,
				Status:    core.CanvasNodeStatusDone,
				CreatedAt: time.Now().UnixMilli(),
			}
			e.pushUndo(e.snapshotHistory())
			e.setNodes(append(slices.Clone(e.nodes), newNode))
			e.setSelectedIDs([]string{newNode.ID})
			e.setSelectedEdgeID("")
			e.commitToWorkspace(true)
			e.ws.RefreshAll()
			if successToast != "" {
				e.ws.Toast(ui.ToastSuccess, successToast)
			}
		})
	}
	if e.ws.syncLoad {
		run()
		return
	}
	go run()
}

func (e *CanvasEngine) AddItemIDsAsAIRefs(itemIDs []string) {
	if len(itemIDs) == 0 || e.ws == nil {
		return
	}
	cur := slices.Clone(e.hud.AIRefs.GetUntracked())
	seen := make(map[string]bool, len(cur))
	for _, r := range cur {
		seen[r.Key] = true
	}
	for _, rawID := range itemIDs {
		ref, ok := e.canvasRefFromItemID(rawID)
		if !ok || seen[ref.Key] {
			continue
		}
		seen[ref.Key] = true
		cur = append(cur, ref)
	}
	e.hud.AIRefs.Set(cur)
	e.hud.AIBarOpen.Set(true)
}

func (e *CanvasEngine) RemoveAIRefByKey(key string) {
	cur := e.hud.AIRefs.GetUntracked()
	next := make([]canvasAIRef, 0, len(cur))
	for _, r := range cur {
		if r.Key != key {
			next = append(next, r)
		}
	}
	e.hud.AIRefs.Set(next)
}

func (e *CanvasEngine) isAIRefCapableNode(n core.CanvasNode) bool {
	if n.Status == core.CanvasNodeStatusGenerating || n.Status == core.CanvasNodeStatusError {
		return false
	}
	if n.Kind == core.CanvasNodeKindSubject {
		return len(n.SubjectItemIDs) > 0
	}
	if n.ItemID != "" {
		return true
	}
	if n.Kind == core.CanvasNodeKindBoard && e.StrokeCountForNode(n.ID) > 0 {
		return true
	}
	if n.Kind == core.CanvasNodeKindText && strings.TrimSpace(n.Text) != "" {
		return true
	}
	return false
}

func canvasNodeRefCategory(n core.CanvasNode) string {
	if n.Kind == core.CanvasNodeKindText {
		return "doc"
	}
	switch n.MediaType {
	case "video":
		return "video"
	case "audio":
		return "audio"
	case "file":
		return "doc"
	default:
		return "image"
	}
}

func (e *CanvasEngine) filterValidAIRefs(list []canvasAIRef) []canvasAIRef {
	out := make([]canvasAIRef, 0, len(list))
	for _, r := range list {
		if r.NodeID != "" {
			if n, ok := e.NodeByID(r.NodeID); ok && e.isAIRefCapableNode(n) {
				out = append(out, e.canvasRefFromNode(n))
			}
			continue
		}
		if r.ItemID != "" {
			out = append(out, r)
		}
	}
	return out
}

func (e *CanvasEngine) EffectiveAIRefs() []canvasAIRef {
	if explicit := e.filterValidAIRefs(e.hud.AIRefs.GetUntracked()); len(explicit) > 0 {
		return explicit
	}
	var out []canvasAIRef
	for _, id := range e.selectedIDs {
		if n, ok := e.NodeByID(id); ok && e.isAIRefCapableNode(n) {
			out = append(out, e.canvasRefFromNode(n))
		}
	}
	return out
}

func (e *CanvasEngine) EffectiveAIRefsTracked() []canvasAIRef {
	_ = e.hud.StrokesRev.Get()
	if explicit := e.filterValidAIRefs(e.hud.AIRefs.Get()); len(explicit) > 0 {
		return explicit
	}
	sel := e.hud.SelectedIDs.Get()
	var out []canvasAIRef
	for _, id := range sel {
		if n, ok := e.NodeByID(id); ok && e.isAIRefCapableNode(n) {
			out = append(out, e.canvasRefFromNode(n))
		}
	}
	return out
}

func (e *CanvasEngine) RemoveNodes(ids []string) {
	e.finishInteraction()
	if len(ids) == 0 {
		return
	}
	removeSet := make(map[string]bool, len(ids))
	for _, id := range ids {
		removeSet[id] = true
	}
	e.pushUndo(e.snapshotHistory())
	keptNodes := make([]core.CanvasNode, 0, len(e.nodes))
	for _, n := range e.nodes {
		if !removeSet[n.ID] {
			keptNodes = append(keptNodes, n)
		}
	}
	keptEdges := make([]core.CanvasEdge, 0, len(e.edges))
	for _, ed := range e.edges {
		if removeSet[ed.FromNodeID] || removeSet[ed.ToNodeID] {
			continue
		}
		keptEdges = append(keptEdges, ed)
	}
	keptStrokes := make([]strokeEntry, 0, len(e.strokes))
	for _, ent := range e.strokes {
		if ent.stroke.TargetItemID != "" && removeSet[ent.stroke.TargetItemID] {
			continue
		}
		keptStrokes = append(keptStrokes, ent)
	}
	e.edges = keptEdges
	e.strokes = keptStrokes
	e.rebuildStrokeCounts()
	e.setNodes(keptNodes)
	e.pruneEmptyGroups()
	e.bumpStrokesRev(false)
	e.setSelectedIDs(nil)
	e.setSelectedEdgeID("")
	e.commitToWorkspace(true)
}

func (e *CanvasEngine) ClearAllStrokes() {
	e.finishInteraction()
	if len(e.strokes) == 0 {
		return
	}
	e.pushUndo(e.snapshotHistory())
	e.strokes = nil
	e.rebuildStrokeCounts()
	e.bumpStrokesRev(false)
	e.commitToWorkspace(true)
}

func (e *CanvasEngine) CanDrawEditNode(nodeID string) bool {
	if nodeID == "" {
		return false
	}
	nd, ok := e.NodeByID(nodeID)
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

func (e *CanvasEngine) OpenDrawEditor(nodeID string) {
	if !e.CanDrawEditNode(nodeID) {
		return
	}
	e.finishInteraction()
	e.hud.EditingTextNodeID.Set("")
	e.hud.EditingDrawNodeID.Set(nodeID)
	if e.ws != nil {
		e.ws.setCanvasDrawNodeID(nodeID)
	}
}

func (e *CanvasEngine) CloseDrawEditor() {
	if e.hud.EditingDrawNodeID.GetUntracked() != "" {
		e.hud.EditingDrawNodeID.Set("")
		if e.ws != nil {
			e.ws.setCanvasDrawNodeID("")
		}
		e.MarkRenderDirty()
	}
}

func (e *CanvasEngine) ReplaceNodeStrokes(nodeID string, strokes []core.CanvasStroke) {
	if nodeID == "" {
		return
	}
	existing := make(map[string]strokeEntry, len(e.strokes))
	kept := make([]strokeEntry, 0, len(e.strokes)+len(strokes))
	for _, ent := range e.strokes {
		if ent.stroke.TargetItemID != nodeID {
			kept = append(kept, ent)
		} else {
			existing[ent.stroke.ID] = ent
		}
	}
	for _, sk := range strokes {
		if prev, ok := existing[sk.ID]; ok && len(prev.stroke.Points) == len(sk.Points) && prev.stroke.Width == sk.Width && prev.stroke.Color == sk.Color {
			kept = append(kept, prev)
			continue
		}
		sc := sk
		sc.TargetItemID = nodeID
		sc.Points = slices.Clone(sk.Points)
		kept = append(kept, newStrokeEntry(sc))
	}
	e.strokes = kept
	e.rebuildStrokeCounts()
	e.bumpStrokesRev(false)
	e.commitToWorkspace(true)
}

func (e *CanvasEngine) ClearNodeStrokes(nodeID string) {
	e.finishInteraction()
	if nodeID == "" || e.StrokeCountForNode(nodeID) == 0 {
		return
	}
	e.pushUndo(e.snapshotHistory())
	kept := make([]strokeEntry, 0, len(e.strokes))
	for _, ent := range e.strokes {
		if ent.stroke.TargetItemID != nodeID {
			kept = append(kept, ent)
		}
	}
	e.strokes = kept
	e.rebuildStrokeCounts()
	e.bumpStrokesRev(false)
	e.commitToWorkspace(true)
}

func (e *CanvasEngine) ReorderNode(nodeID string, toFront bool) {
	e.finishInteraction()
	if len(e.nodes) == 0 {
		return
	}
	nodes := slices.Clone(e.nodes)
	e.pushUndo(e.snapshotHistory())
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
	e.setNodes(sortCanvasNodesByZ(nodes))
	e.commitToWorkspace(true)
}

func (e *CanvasEngine) eraseSegment(ax, ay, bx, by float64) {
	if len(e.strokes) == 0 {
		return
	}
	zoom := clampZoom(e.camera.Zoom)
	baseRadius := max(12.0, e.brushWidth*0.75)

	wMinX := min(ax, bx)/zoom + e.camera.X
	wMaxX := max(ax, bx)/zoom + e.camera.X
	wMinY := min(ay, by)/zoom + e.camera.Y
	wMaxY := max(ay, by)/zoom + e.camera.Y

	strokeHit := func(ent strokeEntry) bool {
		st := ent.stroke
		if len(st.Points) == 0 {
			return false
		}
		if st.TargetItemID == "" {
			padWorld := baseRadius/zoom + st.Width*0.5
			if !ent.bounds.intersects(wMinX, wMinY, wMaxX, wMaxY, padWorld) {
				return false
			}
			hitRadius := baseRadius + st.Width*zoom*0.5
			if len(st.Points) == 1 {
				px := (st.Points[0].X - e.camera.X) * zoom
				py := (st.Points[0].Y - e.camera.Y) * zoom
				return distPointToSeg(px, py, ax, ay, bx, by) <= hitRadius
			}
			for i := 1; i < len(st.Points); i++ {
				p0x := (st.Points[i-1].X - e.camera.X) * zoom
				p0y := (st.Points[i-1].Y - e.camera.Y) * zoom
				p1x := (st.Points[i].X - e.camera.X) * zoom
				p1y := (st.Points[i].Y - e.camera.Y) * zoom
				if distSegToSeg(ax, ay, bx, by, p0x, p0y, p1x, p1y) <= hitRadius {
					return true
				}
			}
			return false
		}
		n, ok := e.NodeByID(st.TargetItemID)
		if !ok || n.W <= 0 || n.H <= 0 {
			return false
		}
		scale := max(0.4, min(n.W, n.H)/320.0)
		hitRadius := baseRadius + st.Width*scale*zoom*0.5
		nMinX := (n.X - e.camera.X) * zoom
		nMinY := (n.Y - e.camera.Y) * zoom
		nMaxX := nMinX + n.W*zoom
		nMaxY := nMinY + n.H*zoom
		if max(ax, bx)+hitRadius < nMinX || min(ax, bx)-hitRadius > nMaxX ||
			max(ay, by)+hitRadius < nMinY || min(ay, by)-hitRadius > nMaxY {
			return false
		}
		nw := n.W * zoom
		nh := n.H * zoom
		if len(st.Points) == 1 {
			px := nMinX + st.Points[0].X*nw
			py := nMinY + st.Points[0].Y*nh
			return distPointToSeg(px, py, ax, ay, bx, by) <= hitRadius
		}
		for i := 1; i < len(st.Points); i++ {
			p0x := nMinX + st.Points[i-1].X*nw
			p0y := nMinY + st.Points[i-1].Y*nh
			p1x := nMinX + st.Points[i].X*nw
			p1y := nMinY + st.Points[i].Y*nh
			if distSegToSeg(ax, ay, bx, by, p0x, p0y, p1x, p1y) <= hitRadius {
				return true
			}
		}
		return false
	}

	firstHit := -1
	for i := range e.strokes {
		if strokeHit(e.strokes[i]) {
			firstHit = i
			break
		}
	}
	if firstHit < 0 {
		return
	}

	if e.eraseSnapshot == nil {
		snap := e.snapshotHistory()
		e.eraseSnapshot = &snap
	}
	e.eraseChanged = true

	kept := make([]strokeEntry, 0, len(e.strokes)-1)
	kept = append(kept, e.strokes[:firstHit]...)
	for i := firstHit + 1; i < len(e.strokes); i++ {
		if !strokeHit(e.strokes[i]) {
			kept = append(kept, e.strokes[i])
		}
	}
	e.strokes = kept
	e.rebuildStrokeCounts()
	e.bumpStrokesRev(false)
}

func (e *CanvasEngine) HandleLayout(b nsgocore.Bounds) {
	if b.Size.Width > 0 && b.Size.Height > 0 {
		e.viewportW = float64(b.Size.Width)
		e.viewportH = float64(b.Size.Height)
		e.MarkRenderDirty()
	}
}

func (e *CanvasEngine) HandleWheel(ev nsgocore.WheelEvent) {
	if e.ws == nil || e.ws.activeCanvas.GetUntracked() == nil {
		return
	}
	if ev.Modifiers.Control || ev.Modifiers.Platform {
		dy := float64(ev.Delta.Y)
		if dy == 0 && ev.Modifiers.Shift {
			dy = float64(ev.Delta.X)
		}
		if dy == 0 {
			return
		}
		factor := math.Exp(dy * 0.004)
		e.ZoomAround(float64(ev.Position.X), float64(ev.Position.Y), factor, false)
		e.scheduleCameraCommit()
		return
	}
	dx, dy := float64(ev.Delta.X), float64(ev.Delta.Y)
	if ev.Modifiers.Shift && !ev.Touchpad && dx == 0 {
		dx, dy = dy, 0
	}
	cam := e.camera
	zoom := clampZoom(cam.Zoom)
	cam.X -= dx / zoom
	cam.Y -= dy / zoom
	e.setCamera(cam)
	e.scheduleCameraCommit()
}

func (e *CanvasEngine) HandlePinch(ev nsgocore.GestureEvent) {
	if e.ws == nil || e.ws.activeCanvas.GetUntracked() == nil {
		return
	}
	switch ev.Phase {
	case nsgocore.GestureBegan:
		e.pinchActive = true
		e.pinchBaseZoom = clampZoom(e.camera.Zoom)
	case nsgocore.GestureChanged:
		if !e.pinchActive || e.pinchBaseZoom <= 0 {
			e.pinchActive = true
			e.pinchBaseZoom = clampZoom(e.camera.Zoom)
		}
		if ev.Value > 0 {
			curZoom := clampZoom(e.camera.Zoom)
			targetZoom := clampZoom(e.pinchBaseZoom * float64(ev.Value))
			e.ZoomAround(float64(ev.Position.X), float64(ev.Position.Y), targetZoom/curZoom, false)
		}
	case nsgocore.GestureEnded, nsgocore.GestureCancelled:
		e.pinchActive = false
		e.commitCameraOnly(true)
	}
}

func (e *CanvasEngine) HandleEscape() bool {
	if e.hud.PendingLinkMenu.GetUntracked() != nil {
		e.ClearPendingLinkMenu()
		return true
	}
	if e.hud.EditingLabelNodeID.GetUntracked() != "" {
		e.hud.EditingLabelNodeID.Set("")
		return true
	}
	if e.hud.EditingSubjectDescID.GetUntracked() != "" {
		e.hud.EditingSubjectDescID.Set("")
		return true
	}
	if e.hud.EditingTextNodeID.GetUntracked() != "" {
		e.hud.EditingTextNodeID.Set("")
		return true
	}
	if e.mode != canvasModeIdle {
		e.cancelInteraction()
		return true
	}
	if len(e.selectedIDs) > 0 {
		e.setSelectedIDs(nil)
		return true
	}
	return false
}

func (e *CanvasEngine) HandleKeyDown(ev nsgocore.KeyEvent) bool {
	if e.ws != nil && e.ws.previewOpen != nil && e.ws.previewOpen.GetUntracked() {
		return false
	}
	key := strings.ToLower(strings.TrimSpace(ev.Key))
	switch key {
	case "space":
		if !e.spaceHeld {
			e.spaceHeld = true
			e.spacePanned = false
			e.updateCursor(nsgocore.Point{}, false)
		}
		return true
	case "escape":
		return e.HandleEscape()
	}
	return false
}

func (e *CanvasEngine) HandleKeyUp(ev nsgocore.KeyEvent) {
	key := strings.ToLower(strings.TrimSpace(ev.Key))
	if key == "space" && e.spaceHeld {
		didPan := e.spacePanned
		e.spaceHeld = false
		e.spacePanned = false
		if e.mode == canvasModePan && e.activeButton == nsgocore.MouseButtonLeft && e.tool != canvasToolPan {
			e.finishInteraction()
		}
		e.updateCursor(nsgocore.Point{}, false)
		if didPan || ev.Modifiers.Platform || ev.Modifiers.Control || ev.Modifiers.Alt {
			return
		}
		if e.ws != nil && (e.ws.previewOpen == nil || !e.ws.previewOpen.GetUntracked()) && e.hud.EditingDrawNodeID.GetUntracked() == "" && len(e.selectedIDs) > 0 {
			if n, ok := e.NodeByID(e.selectedIDs[0]); ok && n.ItemID != "" {
				if it, found := e.ws.CanvasItemByID(n.ItemID); found {
					e.ws.activeItem.Set(&it)
					e.ws.OpenPreview(n.ItemID)
				}
			}
		}
	}
}

func (e *CanvasEngine) HandleBlur() {
	e.spaceHeld = false
	e.spacePanned = false
	e.finishInteraction()
	if e.hasCursor {
		e.hasCursor = false
		e.MarkRenderDirty()
	}
	e.updateCursor(nsgocore.Point{}, false)
}

func (e *CanvasEngine) HandleMouseDown(ev nsgocore.MouseButtonEvent) {
	if e.ws == nil || e.ws.activeCanvas.GetUntracked() == nil {
		return
	}
	if e.ref != nil {
		e.ref.Focus()
	}
	if e.mode != canvasModeIdle {
		e.finishInteraction()
	}
	e.ClearPendingLinkMenu()

	sx := float64(ev.Position.X)
	sy := float64(ev.Position.Y)

	if ev.Button == nsgocore.MouseButtonMiddle || (ev.Button == nsgocore.MouseButtonLeft && (e.tool == canvasToolPan || e.spaceHeld)) {
		if ev.Button == nsgocore.MouseButtonLeft && e.spaceHeld {
			e.spacePanned = true
		}
		e.mode = canvasModePan
		e.activeButton = ev.Button
		e.dragStartScreen = ev.Position
		e.dragStartCam = e.camera
		e.updateCursor(ev.Position, true)
		return
	}
	if ev.Button != nsgocore.MouseButtonLeft {
		return
	}

	wx, wy := e.ScreenToWorld(sx, sy)

	switch e.tool {
	case canvasToolBrush:
		snap := currentStylusSnapshot()
		if snap.HasTablet && snap.IsEraser {
			e.mode = canvasModeErase
			e.activeButton = ev.Button
			e.eraseSnapshot = nil
			e.eraseChanged = false
			e.lastErasePos = ev.Position
			e.hasLastErasePos = true
			e.eraseSegment(sx, sy, sx, sy)
			e.cursorPt = ev.Position
			e.hasCursor = true
			e.MarkRenderDirty()
			return
		}
		e.startBrushStroke(wx, wy, ev.Button, snap)
	case canvasToolEraser:
		e.mode = canvasModeErase
		e.activeButton = ev.Button
		e.eraseSnapshot = nil
		e.eraseChanged = false
		e.lastErasePos = ev.Position
		e.hasLastErasePos = true
		e.eraseSegment(sx, sy, sx, sy)
		e.cursorPt = ev.Position
		e.hasCursor = true
		e.MarkRenderDirty()
	case canvasToolSelect:
		if snap := currentStylusSnapshot(); snap.HasTablet {
			e.hud.EditingTextNodeID.Set("")
			e.setSelectedEdgeID("")
			if snap.IsEraser {
				e.mode = canvasModeErase
				e.activeButton = ev.Button
				e.eraseSnapshot = nil
				e.eraseChanged = false
				e.lastErasePos = ev.Position
				e.hasLastErasePos = true
				e.eraseSegment(sx, sy, sx, sy)
				e.cursorPt = ev.Position
				e.hasCursor = true
				e.MarkRenderDirty()
				return
			}
			e.cursorPt = ev.Position
			e.hasCursor = true
			e.startBrushStroke(wx, wy, ev.Button, snap)
			return
		}
		if n, handle := e.hitTestResizeHandle(sx, sy); handle != resizeHandleNone {
			snap := e.snapshotHistory()
			e.mode = canvasModeResizeNode
			e.activeButton = ev.Button
			e.resizeNodeID = n.ID
			e.resizeHandle = handle
			e.resizeStartNode = n
			e.dragStartScreen = ev.Position
			e.dragMoved = false
			e.dragSnapshot = &snap
			e.updateCursor(ev.Position, true)
			return
		}

		if pn, pside := e.hitTestPort(sx, sy); pside != portSideNone {
			e.mode = canvasModeLink
			e.activeButton = ev.Button
			e.dragStartScreen = ev.Position
			e.setSelectedEdgeID("")
			e.liveLink = &canvasLiveLink{
				FromNodeID: pn.ID,
				FromSide:   pside,
				CurX:       sx,
				CurY:       sy,
			}
			e.MarkRenderDirty()
			e.updateCursor(ev.Position, true)
			return
		}

		if hitNode, ok := e.hitTestNode(wx, wy); ok {
			e.setSelectedEdgeID("")
			if e.hud.EditingTextNodeID.GetUntracked() != hitNode.ID {
				e.hud.EditingTextNodeID.Set("")
			}
			if ev.Clicks >= 2 && !ev.Modifiers.Shift {
				e.setSelectedIDs([]string{hitNode.ID})
				if hitNode.Kind == core.CanvasNodeKindText {
					e.hud.EditingTextNodeID.Set(hitNode.ID)
					return
				}
				if hitNode.Kind == core.CanvasNodeKindBoard {
					e.OpenDrawEditor(hitNode.ID)
					return
				}
				if hitNode.ItemID != "" {
					if it, found := e.ws.CanvasItemByID(hitNode.ItemID); found {
						e.ws.activeItem.Set(&it)
						e.ws.OpenPreview(hitNode.ItemID)
					}
				}
				return
			}
			if ev.Modifiers.Shift {
				if slices.Contains(e.selectedIDs, hitNode.ID) {
					next := make([]string, 0, len(e.selectedIDs))
					for _, id := range e.selectedIDs {
						if id != hitNode.ID {
							next = append(next, id)
						}
					}
					e.setSelectedIDs(next)
				} else {
					e.setSelectedIDs(append(slices.Clone(e.selectedIDs), hitNode.ID))
				}
				return
			}
			if !slices.Contains(e.selectedIDs, hitNode.ID) {
				if hitNode.GroupID != "" && !ev.Modifiers.Alt {
					e.setSelectedIDs(e.groupMemberIDs(hitNode.GroupID))
				} else {
					e.setSelectedIDs([]string{hitNode.ID})
				}
			}
			origins := make(map[string]core.CanvasStrokePoint, len(e.selectedIDs))
			for _, id := range e.selectedIDs {
				if nd, found := e.NodeByID(id); found {
					origins[id] = core.CanvasStrokePoint{X: nd.X, Y: nd.Y}
				}
			}
			snap := e.snapshotHistory()
			e.mode = canvasModeMoveNodes
			e.activeButton = ev.Button
			e.dragStartScreen = ev.Position
			e.dragNodeOrigins = origins
			e.dragMoved = false
			e.dragSnapshot = &snap
			e.updateCursor(ev.Position, true)
			return
		}

		if edge, ok := e.hitTestEdge(sx, sy); ok {
			e.setSelectedIDs(nil)
			e.setSelectedEdgeID(edge.ID)
			return
		}

		e.setSelectedEdgeID("")
		e.hud.EditingTextNodeID.Set("")
		baseSel := []string(nil)
		if ev.Modifiers.Shift {
			baseSel = slices.Clone(e.selectedIDs)
		} else {
			e.setSelectedIDs(nil)
		}
		e.mode = canvasModeMarquee
		e.activeButton = ev.Button
		e.dragStartScreen = ev.Position
		e.marqueeBaseSel = baseSel
		e.marquee = &canvasMarqueeRect{X0: sx, Y0: sy, X1: sx, Y1: sy}
		e.MarkRenderDirty()
	}
}

func (e *CanvasEngine) brushSettings() core.CanvasBrushSettings {
	if e.ws != nil && e.ws.svc != nil {
		return e.ws.svc.GetCanvasBrushSettings()
	}
	return core.DefaultCanvasBrushSettings()
}

func distPointToRect(px, py, x, y, w, h float64) float64 {
	dx := 0.0
	if px < x {
		dx = x - px
	} else if px > x+w {
		dx = px - (x + w)
	}
	dy := 0.0
	if py < y {
		dy = y - py
	} else if py > y+h {
		dy = py - (y + h)
	}
	return math.Hypot(dx, dy)
}

func rayIntersectsRect(ox, oy, dx, dy, maxDist, rx, ry, rw, rh float64) (float64, bool) {
	tMin := 0.0
	tMax := maxDist
	if math.Abs(dx) < 1e-9 {
		if ox < rx || ox > rx+rw {
			return 0, false
		}
	} else {
		inv := 1.0 / dx
		t1 := (rx - ox) * inv
		t2 := (rx + rw - ox) * inv
		if t1 > t2 {
			t1, t2 = t2, t1
		}
		if t1 > tMin {
			tMin = t1
		}
		if t2 < tMax {
			tMax = t2
		}
		if tMin > tMax {
			return 0, false
		}
	}
	if math.Abs(dy) < 1e-9 {
		if oy < ry || oy > ry+rh {
			return 0, false
		}
	} else {
		inv := 1.0 / dy
		t1 := (ry - oy) * inv
		t2 := (ry + rh - oy) * inv
		if t1 > t2 {
			t1, t2 = t2, t1
		}
		if t1 > tMin {
			tMin = t1
		}
		if t2 < tMax {
			tMax = t2
		}
		if tMin > tMax {
			return 0, false
		}
	}
	return tMin, true
}

func (e *CanvasEngine) hitTestConnectableNode(wx, wy, margin float64, excludeID string) (core.CanvasNode, bool) {
	if margin <= 0 {
		for i := len(e.nodes) - 1; i >= 0; i-- {
			n := e.nodes[i]
			if n.ID == excludeID || n.Status == core.CanvasNodeStatusGenerating {
				continue
			}
			if wx >= n.X && wx <= n.X+n.W && wy >= n.Y && wy <= n.Y+n.H {
				return n, true
			}
		}
		return core.CanvasNode{}, false
	}
	bestDist := margin
	bestIdx := -1
	for i := len(e.nodes) - 1; i >= 0; i-- {
		n := e.nodes[i]
		if n.ID == excludeID || n.Status == core.CanvasNodeStatusGenerating {
			continue
		}
		d := distPointToRect(wx, wy, n.X, n.Y, n.W, n.H)
		if d <= bestDist {
			if bestIdx < 0 || d < bestDist {
				bestDist = d
				bestIdx = i
			}
		}
	}
	if bestIdx >= 0 {
		return e.nodes[bestIdx], true
	}
	return core.CanvasNode{}, false
}

func (e *CanvasEngine) detectBrushLinkCandidate(pts []core.CanvasStrokePoint, tipX, tipY float64, hasTip bool) (string, string) {
	if len(pts) < 2 || len(e.nodes) < 2 {
		return "", ""
	}
	zoom := clampZoom(e.camera.Zoom)
	start := pts[0]
	endX, endY := pts[len(pts)-1].X, pts[len(pts)-1].Y
	if hasTip {
		endX, endY = tipX, tipY
	}
	chord := math.Hypot(endX-start.X, endY-start.Y)
	if chord < 16.0/zoom {
		return "", ""
	}
	pathLen := 0.0
	for i := 1; i < len(pts); i++ {
		pathLen += math.Hypot(pts[i].X-pts[i-1].X, pts[i].Y-pts[i-1].Y)
	}
	if hasTip {
		pathLen += math.Hypot(endX-pts[len(pts)-1].X, endY-pts[len(pts)-1].Y)
	}
	if pathLen <= 1e-6 || chord/pathLen < 0.42 {
		return "", ""
	}

	margin := 24.0 / zoom
	fromNode, ok := e.hitTestConnectableNode(start.X, start.Y, 0, "")
	if !ok {
		fromNode, ok = e.hitTestConnectableNode(start.X, start.Y, margin, "")
	}
	if !ok {
		return "", ""
	}

	toNode, ok := e.hitTestConnectableNode(endX, endY, 0, fromNode.ID)
	if !ok {
		toNode, ok = e.hitTestConnectableNode(endX, endY, margin, fromNode.ID)
	}
	if !ok {
		ref := start
		backMin := 20.0 / zoom
		backMax := 64.0 / zoom
		accum := 0.0
		for i := len(pts) - 1; i >= 1; i-- {
			accum += math.Hypot(pts[i].X-pts[i-1].X, pts[i].Y-pts[i-1].Y)
			if accum >= backMin {
				ref = pts[i-1]
				if accum >= backMax {
					break
				}
			}
		}
		dx := endX - ref.X
		dy := endY - ref.Y
		dLen := math.Hypot(dx, dy)
		if dLen > 1e-6 {
			ux, uy := dx/dLen, dy/dLen
			maxRay := 64.0 / zoom
			bestT := maxRay + 1
			bestIdx := -1
			for i := len(e.nodes) - 1; i >= 0; i-- {
				n := e.nodes[i]
				if n.ID == fromNode.ID || n.Status == core.CanvasNodeStatusGenerating {
					continue
				}
				if t, hit := rayIntersectsRect(endX, endY, ux, uy, maxRay, n.X, n.Y, n.W, n.H); hit && t < bestT {
					bestT = t
					bestIdx = i
				}
			}
			if bestIdx >= 0 {
				toNode = e.nodes[bestIdx]
				ok = true
			}
		}
	}
	if !ok || toNode.ID == fromNode.ID {
		return "", ""
	}
	if e.hasEdge(fromNode.ID, toNode.ID) {
		return "", ""
	}
	return fromNode.ID, toNode.ID
}

func (e *CanvasEngine) startBrushStroke(wx, wy float64, btn nsgocore.MouseButton, snap stylusSnapshot) {
	zoom := clampZoom(e.camera.Zoom)
	e.brushLinkFromID = ""
	e.brushLinkToID = ""
	e.smoother = newStrokeSmootherWithSettings(false, zoom, e.brushSettings())
	e.strokeStartTime = time.Now()
	pt := e.smoother.Sample(wx, wy, snap.Pressure, snap.HasTablet, 0)
	pts := make([]core.CanvasStrokePoint, 1, 64)
	pts[0] = pt
	e.mode = canvasModeBrush
	e.activeButton = btn
	e.liveStream = newLiveStrokeStream(core.CanvasStroke{
		ID:        fmt.Sprintf("st_%d", time.Now().UnixNano()),
		Tool:      core.CanvasStrokeToolBrush,
		Color:     e.brushColor,
		Width:     e.brushWidth,
		Opacity:   1,
		Points:    pts,
		CreatedAt: time.Now().UnixMilli(),
	}, false)
	e.MarkRenderDirty()
}

func (e *CanvasEngine) HandleMouseMove(ev nsgocore.MouseEvent) {
	if e.tool == canvasToolBrush || e.tool == canvasToolEraser || (e.tool == canvasToolSelect && currentStylusSnapshot().HasTablet) {
		e.cursorPt = ev.Position
		e.hasCursor = true
		e.MarkRenderDirty()
	}

	if e.mode != canvasModeIdle && ev.PressedButton != e.activeButton {
		e.finishInteraction()
	}

	if e.mode == canvasModeIdle {
		e.updateCursor(ev.Position, true)
		return
	}

	zoom := clampZoom(e.camera.Zoom)
	dx := float64(ev.Position.X - e.dragStartScreen.X)
	dy := float64(ev.Position.Y - e.dragStartScreen.Y)

	switch e.mode {
	case canvasModePan:
		e.setCamera(core.CanvasCamera{
			X:    e.dragStartCam.X - dx/zoom,
			Y:    e.dragStartCam.Y - dy/zoom,
			Zoom: e.dragStartCam.Zoom,
		})
	case canvasModeMoveNodes:
		if !e.dragMoved {
			if dx*dx+dy*dy < canvasDragDeadzoneSq {
				return
			}
			e.dragMoved = true
		}
		changed := false
		for i := range e.nodes {
			if orig, ok := e.dragNodeOrigins[e.nodes[i].ID]; ok {
				nx := math.Round(orig.X + dx/zoom)
				ny := math.Round(orig.Y + dy/zoom)
				if e.nodes[i].X != nx || e.nodes[i].Y != ny {
					e.nodes[i].X = nx
					e.nodes[i].Y = ny
					changed = true
				}
			}
		}
		if changed {
			e.notifyOverlayTransformIfNeeded()
			e.MarkRenderDirty()
		}
	case canvasModeResizeNode:
		if !e.dragMoved && dx*dx+dy*dy >= 4 {
			e.dragMoved = true
		}
		if !e.dragMoved {
			return
		}
		start := e.resizeStartNode
		if !canvasNodeResizable(start) {
			return
		}
		dwx := dx / zoom
		dwy := dy / zoom

		var newX, newY, newW, newH float64
		switch e.resizeHandle {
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

		if idx, ok := e.nodeIndex[e.resizeNodeID]; ok && idx >= 0 && idx < len(e.nodes) {
			e.nodes[idx].X = math.Round(newX)
			e.nodes[idx].Y = math.Round(newY)
			e.nodes[idx].W = math.Round(newW)
			e.nodes[idx].H = math.Round(newH)
			e.notifyOverlayTransformIfNeeded()
			e.MarkRenderDirty()
		}
	case canvasModeBrush:
		live := e.liveStream
		if live == nil {
			return
		}
		wx, wy := e.ScreenToWorld(float64(ev.Position.X), float64(ev.Position.Y))
		snap := currentStylusSnapshot()
		tSec := time.Since(e.strokeStartTime).Seconds()
		if e.smoother == nil {
			e.smoother = newStrokeSmootherWithSettings(false, zoom, e.brushSettings())
		}
		np := e.smoother.Sample(wx, wy, snap.Pressure, snap.HasTablet, tSec)

		pts := live.stroke.Points
		if n := len(pts); n > 0 {
			last := pts[n-1]
			if math.Hypot(np.X-last.X, np.Y-last.Y) < 0.75/zoom {
				return
			}
		}
		live.AppendPoint(np)
		e.brushLinkFromID, e.brushLinkToID = e.detectBrushLinkCandidate(live.stroke.Points, wx, wy, true)
		e.MarkRenderDirty()
	case canvasModeErase:
		sx := float64(ev.Position.X)
		sy := float64(ev.Position.Y)
		ax, ay := sx, sy
		if e.hasLastErasePos {
			ax = float64(e.lastErasePos.X)
			ay = float64(e.lastErasePos.Y)
		}
		e.lastErasePos = ev.Position
		e.hasLastErasePos = true
		e.eraseSegment(ax, ay, sx, sy)
	case canvasModeMarquee:
		mr := &canvasMarqueeRect{
			X0: float64(e.dragStartScreen.X),
			Y0: float64(e.dragStartScreen.Y),
			X1: float64(ev.Position.X),
			Y1: float64(ev.Position.Y),
		}
		e.marquee = mr

		x0 := min(mr.X0, mr.X1)/zoom + e.camera.X
		y0 := min(mr.Y0, mr.Y1)/zoom + e.camera.Y
		x1 := max(mr.X0, mr.X1)/zoom + e.camera.X
		y1 := max(mr.Y0, mr.Y1)/zoom + e.camera.Y
		hits := slices.Clone(e.marqueeBaseSel)
		for _, nd := range e.nodes {
			if nd.X+nd.W >= x0 && nd.X <= x1 && nd.Y+nd.H >= y0 && nd.Y <= y1 {
				if !slices.Contains(hits, nd.ID) {
					hits = append(hits, nd.ID)
				}
			}
		}
		e.setSelectedIDs(hits)
		e.MarkRenderDirty()
	case canvasModeLink:
		if e.liveLink == nil {
			return
		}
		e.liveLink.CurX = float64(ev.Position.X)
		e.liveLink.CurY = float64(ev.Position.Y)
		wx, wy := e.ScreenToWorld(float64(ev.Position.X), float64(ev.Position.Y))
		snapID := ""
		if nd, ok := e.hitTestNode(wx, wy); ok && nd.ID != e.liveLink.FromNodeID {
			snapID = nd.ID
		}
		e.liveLink.SnapNodeID = snapID
		e.MarkRenderDirty()
	}
}

func (e *CanvasEngine) HandleMouseLeave(ev nsgocore.MouseEvent) {
	if e.hasCursor {
		e.hasCursor = false
		e.MarkRenderDirty()
	}
	if e.mode != canvasModeIdle && ev.PressedButton == nsgocore.MouseButtonNone {
		e.finishInteraction()
	}
}

func (e *CanvasEngine) HandleMouseUp(ev nsgocore.MouseButtonEvent) {
	if e.mode == canvasModeIdle {
		return
	}
	if ev.Button == e.activeButton || ev.Clicks == 0 {
		e.finishInteraction()
		e.updateCursor(ev.Position, true)
	}
}

func (e *CanvasEngine) finishInteraction() {
	mode := e.mode
	e.mode = canvasModeIdle
	e.activeButton = nsgocore.MouseButtonNone
	e.hasLastErasePos = false
	sm := e.smoother
	e.smoother = nil

	switch mode {
	case canvasModePan:
		e.commitCameraOnly(true)
	case canvasModeMoveNodes, canvasModeResizeNode:
		if e.dragMoved {
			if e.dragSnapshot != nil {
				e.pushUndo(*e.dragSnapshot)
			}
			e.syncOverlayNodes()
			e.commitToWorkspace(true)
		}
		e.dragSnapshot = nil
		e.dragNodeOrigins = nil
		e.dragMoved = false
		e.resizeNodeID = ""
		e.resizeHandle = resizeHandleNone
	case canvasModeBrush:
		live := e.liveStream
		e.liveStream = nil
		e.brushLinkFromID = ""
		e.brushLinkToID = ""
		if live != nil && len(live.stroke.Points) > 0 {
			hasTip := false
			var tipX, tipY float64
			if sm != nil {
				if sm.hasLast {
					hasTip = true
					tipX, tipY = sm.lastRawX, sm.lastRawY
				}
				if tailPt, ok := sm.CatchUpPoint(); ok {
					live.AppendPoint(tailPt)
				}
			}
			if fromID, toID := e.detectBrushLinkCandidate(live.stroke.Points, tipX, tipY, hasTip); fromID != "" && toID != "" {
				e.AddEdge(fromID, toID)
				break
			}
			e.pushUndo(e.snapshotHistory())
			finished := live.stroke
			zoom := clampZoom(e.camera.Zoom)
			eps := 0.55 / zoom
			finished.Points = smoothStrokePostProcess(live.stroke.Points, e.brushSettings())
			finished.Points = simplifyStrokePoints(finished.Points, eps)
			entry := newStrokeEntry(finished)
			e.strokes = append(e.strokes, entry)
			e.bumpStrokesRev(true)
			e.commitToWorkspace(true)
		} else {
			e.MarkRenderDirty()
		}
	case canvasModeErase:
		if e.eraseChanged {
			if e.eraseSnapshot != nil {
				e.pushUndo(*e.eraseSnapshot)
			}
			e.commitToWorkspace(true)
		}
		e.eraseSnapshot = nil
		e.eraseChanged = false
	case canvasModeMarquee:
		e.marquee = nil
		e.marqueeBaseSel = nil
		e.MarkRenderDirty()
	case canvasModeLink:
		lk := e.liveLink
		e.liveLink = nil
		e.MarkRenderDirty()
		if lk != nil {
			if lk.SnapNodeID != "" && lk.SnapNodeID != lk.FromNodeID {
				e.ClearPendingLinkMenu()
				if lk.FromSide == portSideLeft {
					e.AddEdge(lk.SnapNodeID, lk.FromNodeID)
				} else {
					e.AddEdge(lk.FromNodeID, lk.SnapNodeID)
				}
			} else if math.Hypot(lk.CurX-float64(e.dragStartScreen.X), lk.CurY-float64(e.dragStartScreen.Y)) >= 12 {
				wx, wy := e.ScreenToWorld(lk.CurX, lk.CurY)
				e.hud.PendingLinkMenu.Set(&canvasPendingLinkMenu{
					FromNodeID: lk.FromNodeID,
					FromSide:   lk.FromSide,
					WorldX:     wx,
					WorldY:     wy,
				})
				e.MarkRenderDirty()
			}
		}
	}
	e.updateCursor(nsgocore.Point{}, false)
}

func (e *CanvasEngine) cancelInteraction() {
	mode := e.mode
	e.mode = canvasModeIdle
	e.activeButton = nsgocore.MouseButtonNone
	e.hasLastErasePos = false
	e.smoother = nil

	switch mode {
	case canvasModePan:
		e.setCamera(e.dragStartCam)
	case canvasModeMoveNodes, canvasModeResizeNode:
		if e.dragSnapshot != nil {
			e.setNodes(sortCanvasNodesByZ(e.dragSnapshot.nodes))
		}
		e.dragSnapshot = nil
		e.dragNodeOrigins = nil
		e.dragMoved = false
		e.resizeNodeID = ""
		e.resizeHandle = resizeHandleNone
	case canvasModeBrush:
		e.liveStream = nil
		e.brushLinkFromID = ""
		e.brushLinkToID = ""
		e.MarkRenderDirty()
	case canvasModeErase:
		if e.eraseChanged && e.eraseSnapshot != nil {
			e.strokes = slices.Clone(e.eraseSnapshot.strokes)
			e.rebuildStrokeCounts()
			e.bumpStrokesRev(false)
		}
		e.eraseSnapshot = nil
		e.eraseChanged = false
	case canvasModeMarquee:
		e.marquee = nil
		e.marqueeBaseSel = nil
		e.MarkRenderDirty()
	case canvasModeLink:
		e.liveLink = nil
		e.MarkRenderDirty()
	}
	e.updateCursor(nsgocore.Point{}, false)
}

func (e *CanvasEngine) buildAIReferencesFromCanvasRefs(canvasRefs []canvasAIRef) []core.AIImageReference {
	var refs []core.AIImageReference
	for _, cr := range canvasRefs {
		if cr.NodeID != "" {
			if refNode, found := e.NodeByID(cr.NodeID); found {
				name := e.NodeDisplayName(refNode)
				if refNode.Kind == core.CanvasNodeKindSubject && len(refNode.SubjectItemIDs) > 0 {
					refs = append(refs, core.AIImageReference{
						Name:        name,
						Description: strings.TrimSpace(refNode.Text),
						ItemIDs:     slices.Clone(refNode.SubjectItemIDs),
					})
				} else if refNode.ItemID != "" && (refNode.MediaType == "" || refNode.MediaType == "image") {
					refs = append(refs, core.AIImageReference{
						Name:    name,
						ItemID:  refNode.ItemID,
						Strokes: e.strokesForNode(refNode.ID),
					})
				} else if refNode.Kind == core.CanvasNodeKindBoard {
					refs = append(refs, core.AIImageReference{
						Name:    name,
						Strokes: e.strokesForNode(refNode.ID),
						Width:   refNode.W,
						Height:  refNode.H,
					})
				}
			}
			continue
		}
		if cr.ItemID != "" && (cr.MediaType == "" || cr.MediaType == "image") {
			refs = append(refs, core.AIImageReference{
				Name:   strings.TrimSpace(cr.Label),
				ItemID: cr.ItemID,
			})
		}
	}
	return refs
}

func (e *CanvasEngine) buildAIReferences(refNodeIDs []string) []core.AIImageReference {
	canvasRefs := make([]canvasAIRef, 0, len(refNodeIDs))
	for _, rid := range refNodeIDs {
		if nd, ok := e.NodeByID(rid); ok {
			canvasRefs = append(canvasRefs, e.canvasRefFromNode(nd))
		}
	}
	return e.buildAIReferencesFromCanvasRefs(canvasRefs)
}

func (e *CanvasEngine) resolveActiveAIModel(cfg core.AIImageSettings, preferred string) string {
	m := strings.TrimSpace(preferred)
	if m == "" {
		m = strings.TrimSpace(e.hud.AIModel.GetUntracked())
	}
	if m == "" {
		m = cfg.Model
	}
	if m == "" && len(cfg.Models) > 0 {
		m = cfg.Models[0]
	}
	return m
}

func (e *CanvasEngine) resolveActiveAIVideoModel(cfg core.AIImageSettings, preferred string) string {
	m := strings.TrimSpace(preferred)
	if m == "" {
		m = strings.TrimSpace(e.hud.AIVideoModel.GetUntracked())
	}
	if m == "" {
		m = cfg.VideoModel
	}
	if m == "" && len(cfg.VideoModels) > 0 {
		m = cfg.VideoModels[0]
	}
	return m
}

func (e *CanvasEngine) TriggerAIGenerate(tr *i18n.Bundle, retryNodeID string) {
	e.finishInteraction()
	if e.ws == nil || e.ws.svc == nil {
		return
	}
	active := e.ws.activeCanvas.GetUntracked()
	if active == nil {
		return
	}
	cfg := core.NormalizeAIImageSettings(e.ws.svc.GetAIImageSettings())

	if retryNodeID != "" {
		n, ok := e.NodeByID(retryNodeID)
		if !ok {
			return
		}
		isVideo := n.Operation == core.AIImageOpVideo || n.MediaType == "video"
		if isVideo {
			if !cfg.VideoConfigured() {
				e.ws.Toast(ui.ToastInfo, tr.T("canvas.aiVideoNotConfigured"))
				_ = e.ws.svc.OpenSettingsWindow()
				return
			}
		} else if !cfg.Configured() {
			e.ws.Toast(ui.ToastInfo, tr.T("canvas.aiNotConfigured"))
			_ = e.ws.svc.OpenSettingsWindow()
			return
		}
		refIDs := slices.Clone(n.RefNodeIDs)
		if len(refIDs) == 0 && n.RefNodeID != "" {
			refIDs = []string{n.RefNodeID}
		}
		refs := e.buildAIReferences(refIDs)
		for _, itemID := range n.RefItemIDs {
			if strings.TrimSpace(itemID) != "" {
				refs = append(refs, core.AIImageReference{ItemID: itemID})
			}
		}
		var model string
		if isVideo {
			model = e.resolveActiveAIVideoModel(cfg, n.Model)
		} else {
			model = e.resolveActiveAIModel(cfg, n.Model)
		}
		updated := slices.Clone(e.nodes)
		for i := range updated {
			if updated[i].ID == retryNodeID {
				updated[i].Status = core.CanvasNodeStatusGenerating
				updated[i].Error = ""
				updated[i].Model = model
				break
			}
		}
		e.setNodes(updated)
		e.commitToWorkspace(true)
		req := core.AIImageGenerateRequest{
			Prompt:     n.Prompt,
			Size:       n.Size,
			Model:      model,
			Operation:  n.Operation,
			References: refs,
		}
		if isVideo {
			req.MediaKind = "video"
			req.AspectRatio = e.hud.AIVideoAspect.GetUntracked()
			req.Resolution = e.hud.AIVideoRes.GetUntracked()
			req.Duration = e.hud.AIVideoDuration.GetUntracked()
			audioOn := e.hud.AIVideoAudio.GetUntracked()
			req.GenerateAudio = &audioOn
		} else {
			req.AspectRatio = e.hud.AIAspectRatio.GetUntracked()
			req.Resolution = e.hud.AIResolution.GetUntracked()
			req.Quality = e.hud.AIQuality.GetUntracked()
			req.Background = e.hud.AIBackground.GetUntracked()
		}
		if len(refs) == 1 {
			req.RefItemID = refs[0].ItemID
			req.RefStrokes = refs[0].Strokes
			req.RefWidth = refs[0].Width
			req.RefHeight = refs[0].Height
		}
		e.ws.RunCanvasAIGeneration(active.ID, retryNodeID, req)
		return
	}

	isVideo := e.hud.AIMediaKind.GetUntracked() == "video"
	if isVideo {
		if !cfg.VideoConfigured() {
			e.ws.Toast(ui.ToastInfo, tr.T("canvas.aiVideoNotConfigured"))
			_ = e.ws.svc.OpenSettingsWindow()
			return
		}
	} else if !cfg.Configured() {
		e.ws.Toast(ui.ToastInfo, tr.T("canvas.aiNotConfigured"))
		_ = e.ws.svc.OpenSettingsWindow()
		return
	}

	prompt := strings.TrimSpace(e.hud.AIPrompt.GetUntracked())
	if prompt == "" {
		return
	}

	activeRefs := e.EffectiveAIRefs()
	if mentioned := e.ResolvePromptMentionNodes(prompt); len(mentioned) > 0 {
		seen := make(map[string]bool, len(activeRefs))
		for _, r := range activeRefs {
			seen[r.Key] = true
		}
		for _, mn := range mentioned {
			ref := e.canvasRefFromNode(mn)
			if !seen[ref.Key] {
				seen[ref.Key] = true
				activeRefs = append(activeRefs, ref)
			}
		}
	}

	var model, aspectRatio, resolution, size string
	var w, h float64
	if isVideo {
		model = e.resolveActiveAIVideoModel(cfg, "")
		aspectRatio = e.hud.AIVideoAspect.GetUntracked()
		if aspectRatio == "" {
			aspectRatio = cfg.VideoAspectRatio
		}
		resolution = e.hud.AIVideoRes.GetUntracked()
		if resolution == "" {
			resolution = cfg.VideoResolution
		}
		ar, vw, vh := core.ResolveVideoDimensions(aspectRatio, resolution)
		aspectRatio = ar
		size = fmt.Sprintf("%dx%d", vw, vh)
		w, h = canvasNodeDimsForAspect(aspectRatio, size)
	} else {
		model = e.resolveActiveAIModel(cfg, "")
		aspectRatio = strings.TrimSpace(e.hud.AIAspectRatio.GetUntracked())
		resolution = e.hud.AIResolution.GetUntracked()
		if resolution == "" {
			resolution = cfg.DefaultResolution
		}
		if aspectRatio == "" || aspectRatio == "auto" {
			if rw, rh := e.firstRefDimensions(activeRefs); rw > 0 && rh > 0 {
				aspectRatio = inferClosestAspectRatio(rw, rh)
			} else {
				aspectRatio = "1:1"
			}
		}
		aspectRatio, size = core.ResolveImageAspectAndSize(aspectRatio, resolution, "", model)
		w, h = canvasNodeDimsForAspect(aspectRatio, size)
	}

	zoom := clampZoom(e.camera.Zoom)
	posX := e.camera.X + (e.viewportW*0.5)/zoom - w*0.5
	posY := e.camera.Y + (e.viewportH*0.5)/zoom - h*0.5

	refs := e.buildAIReferencesFromCanvasRefs(activeRefs)
	var refNodeIDs []string
	var refItemIDs []string
	for _, r := range activeRefs {
		if r.NodeID != "" {
			refNodeIDs = append(refNodeIDs, r.NodeID)
		} else if r.ItemID != "" {
			refItemIDs = append(refItemIDs, r.ItemID)
		}
	}
	var firstRefID string
	if len(refNodeIDs) > 0 {
		firstRefID = refNodeIDs[0]
		maxRight := -math.MaxFloat64
		minY := math.MaxFloat64
		for _, rid := range refNodeIDs {
			if rn, ok := e.NodeByID(rid); ok {
				if rn.X+rn.W > maxRight {
					maxRight = rn.X + rn.W
				}
				if rn.Y < minY {
					minY = rn.Y
				}
			}
		}
		if maxRight > -math.MaxFloat64/2 {
			posX = maxRight + 36
		}
		if minY < math.MaxFloat64/2 {
			posY = minY
		}
	}

	maxZ := 0
	for _, n := range e.nodes {
		if n.ZOrder > maxZ {
			maxZ = n.ZOrder
		}
	}
	nodeID := fmt.Sprintf("ai_%d", time.Now().UnixNano())
	op := core.AIImageOpGenerate
	mediaType := ""
	if isVideo {
		op = core.AIImageOpVideo
		mediaType = "video"
	} else if len(refs) > 0 {
		op = core.AIImageOpEdit
	}
	newNode := core.CanvasNode{
		ID:         nodeID,
		Kind:       core.CanvasNodeKindAI,
		MediaType:  mediaType,
		X:          math.Round(posX),
		Y:          math.Round(posY),
		W:          w,
		H:          h,
		ZOrder:     maxZ + 1,
		Prompt:     prompt,
		Size:       size,
		Model:      model,
		Operation:  op,
		RefNodeID:  firstRefID,
		RefNodeIDs: refNodeIDs,
		RefItemIDs: refItemIDs,
		Status:     core.CanvasNodeStatusGenerating,
		CreatedAt:  time.Now().UnixMilli(),
	}
	e.pushUndo(e.snapshotHistory())
	e.setNodes(append(slices.Clone(e.nodes), newNode))
	e.setSelectedIDs([]string{nodeID})
	e.hud.AIPrompt.Set("")
	e.commitToWorkspace(true)

	req := core.AIImageGenerateRequest{
		MediaKind:   mediaType,
		Prompt:      prompt,
		AspectRatio: aspectRatio,
		Resolution:  resolution,
		Size:        size,
		Model:       model,
		Operation:   op,
		References:  refs,
	}
	if isVideo {
		req.Duration = e.hud.AIVideoDuration.GetUntracked()
		audioOn := e.hud.AIVideoAudio.GetUntracked()
		req.GenerateAudio = &audioOn
	} else {
		req.Quality = e.hud.AIQuality.GetUntracked()
		req.Background = e.hud.AIBackground.GetUntracked()
	}
	if len(refs) == 1 {
		req.RefItemID = refs[0].ItemID
		req.RefStrokes = refs[0].Strokes
		req.RefWidth = refs[0].Width
		req.RefHeight = refs[0].Height
	}
	e.ws.RunCanvasAIGeneration(active.ID, nodeID, req)
}

func (e *CanvasEngine) firstRefDimensions(refs []canvasAIRef) (float64, float64) {
	for _, r := range refs {
		if r.NodeID != "" {
			if nd, ok := e.NodeByID(r.NodeID); ok {
				if nd.W > 0 && nd.H > 0 {
					return nd.W, nd.H
				}
				if nd.ItemID != "" && e.ws != nil {
					if it, found := e.ws.CanvasItemByID(nd.ItemID); found && it.Width > 0 && it.Height > 0 {
						return float64(it.Width), float64(it.Height)
					}
				}
			}
		}
		if r.ItemID != "" && e.ws != nil {
			if it, found := e.ws.CanvasItemByID(r.ItemID); found && it.Width > 0 && it.Height > 0 {
				return float64(it.Width), float64(it.Height)
			}
		}
	}
	return 0, 0
}

func inferClosestAspectRatio(w, h float64) string {
	if w <= 0 || h <= 0 {
		return "1:1"
	}
	ratio := w / h
	type cand struct {
		name string
		val  float64
	}
	cands := []cand{
		{"1:1", 1.0},
		{"16:9", 16.0 / 9.0},
		{"9:16", 9.0 / 16.0},
		{"4:3", 4.0 / 3.0},
		{"3:4", 3.0 / 4.0},
		{"3:2", 3.0 / 2.0},
		{"2:3", 2.0 / 3.0},
		{"21:9", 21.0 / 9.0},
	}
	best := "1:1"
	bestDiff := math.MaxFloat64
	for _, c := range cands {
		if d := math.Abs(ratio - c.val); d < bestDiff {
			bestDiff = d
			best = c.name
		}
	}
	return best
}

func canvasNodeDimsForAspect(aspectRatio, legacySize string) (float64, float64) {
	switch strings.TrimSpace(aspectRatio) {
	case "16:9":
		return 400.0, 225.0
	case "9:16":
		return 225.0, 400.0
	case "4:3":
		return 360.0, 270.0
	case "3:4":
		return 270.0, 360.0
	case "3:2":
		return 390.0, 260.0
	case "2:3":
		return 260.0, 390.0
	case "21:9":
		return 441.0, 189.0
	case "5:4":
		return 350.0, 280.0
	case "4:5":
		return 280.0, 350.0
	case "1:1":
		return 320.0, 320.0
	}
	return canvasNodeDimsForSize(legacySize)
}

func canvasNodeDimsForSize(size string) (float64, float64) {
	switch strings.TrimSpace(size) {
	case "1024x1536":
		return 260.0, 390.0
	case "1536x1024":
		return 390.0, 260.0
	default:
		parts := strings.Split(strings.ToLower(strings.TrimSpace(size)), "x")
		if len(parts) == 2 {
			w, err1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
			h, err2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
			if err1 == nil && err2 == nil && w > 0 && h > 0 {
				scale := 360.0 / math.Max(w, h)
				return math.Round(w * scale), math.Round(h * scale)
			}
		}
		return 320.0, 320.0
	}
}

func (e *CanvasEngine) TriggerAIEditFromModal(tr *i18n.Bundle, nodeID, prompt, model, size string) bool {
	e.finishInteraction()
	if e.ws == nil || e.ws.svc == nil {
		return false
	}
	active := e.ws.activeCanvas.GetUntracked()
	if active == nil {
		return false
	}
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return false
	}
	cfg := e.ws.svc.GetAIImageSettings()
	if !cfg.Configured() {
		e.ws.Toast(ui.ToastInfo, tr.T("canvas.aiNotConfigured"))
		_ = e.ws.svc.OpenSettingsWindow()
		return false
	}
	srcNode, ok := e.NodeByID(nodeID)
	if !ok {
		return false
	}
	useModel := e.resolveActiveAIModel(cfg, model)
	reqRes := e.hud.AIResolution.GetUntracked()
	if reqRes == "" {
		reqRes = cfg.DefaultResolution
	}
	reqAspect := strings.TrimSpace(size)
	if reqAspect == "" || reqAspect == "auto" {
		reqAspect = inferClosestAspectRatio(srcNode.W, srcNode.H)
	}
	ar, resolvedSize := core.ResolveImageAspectAndSize(reqAspect, reqRes, reqAspect, useModel)
	w, h := canvasNodeDimsForAspect(ar, resolvedSize)
	if (strings.TrimSpace(size) == "" || strings.TrimSpace(size) == "auto") && srcNode.W > 0 && srcNode.H > 0 {
		w, h = srcNode.W, srcNode.H
	}
	maxZ := 0
	for _, n := range e.nodes {
		if n.ZOrder > maxZ {
			maxZ = n.ZOrder
		}
	}
	newID := fmt.Sprintf("ai_%d", time.Now().UnixNano())
	newNode := core.CanvasNode{
		ID:         newID,
		Kind:       core.CanvasNodeKindAI,
		X:          math.Round(srcNode.X + srcNode.W + 36),
		Y:          math.Round(srcNode.Y),
		W:          w,
		H:          h,
		ZOrder:     maxZ + 1,
		Prompt:     prompt,
		Size:       resolvedSize,
		Model:      useModel,
		Operation:  core.AIImageOpEdit,
		RefNodeID:  nodeID,
		RefNodeIDs: []string{nodeID},
		Status:     core.CanvasNodeStatusGenerating,
		CreatedAt:  time.Now().UnixMilli(),
	}
	refs := e.buildAIReferences([]string{nodeID})
	e.pushUndo(e.snapshotHistory())
	e.setNodes(append(slices.Clone(e.nodes), newNode))
	e.setSelectedIDs([]string{newID})
	e.CloseDrawEditor()
	e.commitToWorkspace(true)

	req := core.AIImageGenerateRequest{
		Prompt:      prompt,
		AspectRatio: ar,
		Resolution:  reqRes,
		Size:        resolvedSize,
		Quality:     e.hud.AIQuality.GetUntracked(),
		Background:  e.hud.AIBackground.GetUntracked(),
		Model:       useModel,
		Operation:   core.AIImageOpEdit,
		References:  refs,
	}
	if len(refs) == 1 {
		req.RefItemID = refs[0].ItemID
		req.RefStrokes = refs[0].Strokes
		req.RefWidth = refs[0].Width
		req.RefHeight = refs[0].Height
	}
	e.ws.RunCanvasAIGeneration(active.ID, newID, req)
	return true
}

func (e *CanvasEngine) TriggerSingleImageOperation(tr *i18n.Bundle, nodeID, op, outpaintAspect string) bool {
	e.finishInteraction()
	if e.ws == nil || e.ws.svc == nil {
		return false
	}
	active := e.ws.activeCanvas.GetUntracked()
	if active == nil {
		return false
	}
	cfg := e.ws.svc.GetAIImageSettings()
	if !cfg.Configured() {
		e.ws.Toast(ui.ToastInfo, tr.T("canvas.aiNotConfigured"))
		_ = e.ws.svc.OpenSettingsWindow()
		return false
	}
	srcNode, ok := e.NodeByID(nodeID)
	if !ok || srcNode.ItemID == "" {
		return false
	}
	useModel := e.resolveActiveAIModel(cfg, "")
	reqAspect := inferClosestAspectRatio(srcNode.W, srcNode.H)
	reqRes := e.hud.AIResolution.GetUntracked()
	if reqRes == "" {
		reqRes = cfg.DefaultResolution
	}
	w, h := srcNode.W, srcNode.H
	if w <= 0 || h <= 0 {
		w, h = 320, 320
	}
	if op == core.AIImageOpUpscale {
		if reqRes == "1K" {
			reqRes = "2K"
		}
	} else if op == core.AIImageOpOutpaint {
		switch outpaintAspect {
		case "16:9", "9:16", "1:1", "4:3", "3:4":
			reqAspect = outpaintAspect
			w, h = canvasNodeDimsForAspect(outpaintAspect, "")
		}
	}
	ar, size := core.ResolveImageAspectAndSize(reqAspect, reqRes, "", useModel)
	label := tr.T("canvas.opEdit")
	switch op {
	case core.AIImageOpOutpaint:
		label = tr.T("canvas.opOutpaint")
	case core.AIImageOpUpscale:
		label = tr.T("canvas.opUpscale")
	case core.AIImageOpCutout:
		label = tr.T("canvas.opCutout")
	}

	maxZ := 0
	for _, n := range e.nodes {
		if n.ZOrder > maxZ {
			maxZ = n.ZOrder
		}
	}
	newID := fmt.Sprintf("ai_%d", time.Now().UnixNano())
	newNode := core.CanvasNode{
		ID:         newID,
		Kind:       core.CanvasNodeKindAI,
		X:          math.Round(srcNode.X + srcNode.W + 36),
		Y:          math.Round(srcNode.Y),
		W:          w,
		H:          h,
		ZOrder:     maxZ + 1,
		Label:      label,
		Prompt:     label,
		Size:       size,
		Model:      useModel,
		Operation:  op,
		RefNodeID:  nodeID,
		RefNodeIDs: []string{nodeID},
		Status:     core.CanvasNodeStatusGenerating,
		CreatedAt:  time.Now().UnixMilli(),
	}
	e.pushUndo(e.snapshotHistory())
	e.setNodes(append(slices.Clone(e.nodes), newNode))
	e.setSelectedIDs([]string{newID})
	e.commitToWorkspace(true)

	e.ws.RunCanvasAIGeneration(active.ID, newID, core.AIImageGenerateRequest{
		AspectRatio:    ar,
		Resolution:     reqRes,
		Size:           size,
		Model:          useModel,
		Operation:      op,
		OutpaintScale:  1.5,
		OutpaintAspect: outpaintAspect,
		RefItemID:      srcNode.ItemID,
		References: []core.AIImageReference{
			{ItemID: srcNode.ItemID},
		},
	})
	return true
}

func (e *CanvasEngine) strokesForNode(nodeID string) []core.CanvasStroke {
	if nodeID == "" {
		return nil
	}
	var out []core.CanvasStroke
	for _, ent := range e.strokes {
		if ent.stroke.TargetItemID == nodeID {
			out = append(out, ent.stroke)
		}
	}
	return out
}
