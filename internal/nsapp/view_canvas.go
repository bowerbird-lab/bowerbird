package nsapp

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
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
)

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

func drawSmoothStroke(d *nsgocore.Drawing, pts []nsgocore.Point, color nsgocore.Color, width float32) {
	if len(pts) == 0 {
		return
	}
	if width < 0.75 {
		width = 0.75
	}
	d.SetStrokeColor(color)
	d.SetFillColor(color)
	d.SetLineWidth(width)
	d.SetLineCap(nsgocore.CapRound)
	d.SetLineJoin(nsgocore.JoinRound)
	if len(pts) == 1 {
		d.BeginPath()
		d.Ellipse(float32(pts[0].X), float32(pts[0].Y), width*0.5, width*0.5)
		d.Fill()
		return
	}
	d.BeginPath()
	d.MoveTo(float32(pts[0].X), float32(pts[0].Y))
	if len(pts) == 2 {
		d.LineTo(float32(pts[1].X), float32(pts[1].Y))
		d.Stroke()
		return
	}
	for i := 1; i < len(pts)-1; i++ {
		mx := float32((pts[i].X + pts[i+1].X) * 0.5)
		my := float32((pts[i].Y + pts[i+1].Y) * 0.5)
		d.QuadTo(float32(pts[i].X), float32(pts[i].Y), mx, my)
	}
	last := pts[len(pts)-1]
	d.LineTo(float32(last.X), float32(last.Y))
	d.Stroke()
}

type canvasEditorState struct {
	tool        *nsgocore.Signal[string]
	brushTarget *nsgocore.Signal[string]
	brushColor  *nsgocore.Signal[string]
	brushWidth  *nsgocore.Signal[float64]
	selectedIDs *nsgocore.Signal[[]string]
	aiBarOpen   *nsgocore.Signal[bool]
	aiPrompt    *nsgocore.Signal[string]
	aiSize      *nsgocore.Signal[string]
	liveStroke  *nsgocore.Signal[*core.CanvasStroke]
	marquee     *nsgocore.Signal[*canvasMarqueeRect]
	cursorPos   *nsgocore.Signal[*nsgocore.Point]
	arrangeOpen *nsgocore.Signal[bool]
	viewportW   float64
	viewportH   float64

	lastCanvasID string
	undoStack    []core.CanvasData
	redoStack    []core.CanvasData

	dragMode       string
	dragNodeID     string
	dragStartMouse nsgocore.Point
	dragStartCam   core.CanvasCamera
	dragNodeOrigin map[string]core.CanvasStrokePoint
	dragStartW     float64
	dragStartH     float64
	dragAspect     float64
	dragMoved      bool
	dragSnapshot   *core.CanvasData
	eraseSnapshot  *core.CanvasData
	eraseChanged   bool
	lastClickID    string
	lastClickAt    time.Time
}

type canvasMarqueeRect struct {
	X0 float64
	Y0 float64
	X1 float64
	Y1 float64
}

func newCanvasEditorState(cx *nsgocore.Scope, ws *Workspace) *canvasEditorState {
	defaultSize := "1024x1024"
	if ws != nil && ws.svc != nil {
		if cfg := ws.svc.GetAIImageSettings(); cfg.DefaultSize != "" {
			defaultSize = cfg.DefaultSize
		}
	}
	return &canvasEditorState{
		tool:        nsgocore.NewSignal(cx, canvasToolSelect),
		brushTarget: nsgocore.NewSignal(cx, brushTargetCanvas),
		brushColor:  nsgocore.NewSignal(cx, "#EF4444"),
		brushWidth:  nsgocore.NewSignal(cx, 6.0),
		selectedIDs: nsgocore.NewSignalFunc[[]string](cx, nil, nil),
		aiBarOpen:   nsgocore.NewSignal(cx, false),
		aiPrompt:    nsgocore.NewSignal(cx, ""),
		aiSize:      nsgocore.NewSignal(cx, defaultSize),
		liveStroke:  nsgocore.NewSignal[*core.CanvasStroke](cx, nil),
		marquee:     nsgocore.NewSignal[*canvasMarqueeRect](cx, nil),
		cursorPos:   nsgocore.NewSignal[*nsgocore.Point](cx, nil),
		arrangeOpen: nsgocore.NewSignal(cx, false),
		viewportW:   900,
		viewportH:   640,
	}
}

func (s *canvasEditorState) resetForCanvas(id string) {
	if s.lastCanvasID == id {
		return
	}
	s.lastCanvasID = id
	s.undoStack = nil
	s.redoStack = nil
	s.selectedIDs.Set(nil)
	s.liveStroke.Set(nil)
	s.marquee.Set(nil)
	s.dragMode = ""
}

func (s *canvasEditorState) pushUndo(snapshot core.CanvasData) {
	s.undoStack = append(s.undoStack, cloneCanvasData(snapshot))
	if len(s.undoStack) > 40 {
		s.undoStack = s.undoStack[len(s.undoStack)-40:]
	}
	s.redoStack = nil
}

func (s *canvasEditorState) undo(ws *Workspace) {
	if len(s.undoStack) == 0 {
		return
	}
	cur := ws.activeCanvas.Get()
	if cur == nil {
		return
	}
	prev := s.undoStack[len(s.undoStack)-1]
	s.undoStack = s.undoStack[:len(s.undoStack)-1]
	s.redoStack = append(s.redoStack, cloneCanvasData(cur.Data))
	ws.MutateActiveCanvas(func(d *core.CanvasData) {
		*d = cloneCanvasData(prev)
	}, true)
}

func (s *canvasEditorState) redo(ws *Workspace) {
	if len(s.redoStack) == 0 {
		return
	}
	cur := ws.activeCanvas.Get()
	if cur == nil {
		return
	}
	next := s.redoStack[len(s.redoStack)-1]
	s.redoStack = s.redoStack[:len(s.redoStack)-1]
	s.undoStack = append(s.undoStack, cloneCanvasData(cur.Data))
	ws.MutateActiveCanvas(func(d *core.CanvasData) {
		*d = cloneCanvasData(next)
	}, true)
}

func (s *canvasEditorState) isSelected(id string) bool {
	return slices.Contains(s.selectedIDs.Get(), id)
}

func (s *canvasEditorState) singleSelectedID() string {
	sel := s.selectedIDs.Get()
	if len(sel) == 1 {
		return sel[0]
	}
	return ""
}

func (s *canvasEditorState) fitToView(ws *Workspace) {
	c := ws.activeCanvas.Get()
	if c == nil || len(c.Data.Nodes) == 0 {
		ws.MutateActiveCanvas(func(d *core.CanvasData) {
			d.Camera = core.CanvasCamera{X: 0, Y: 0, Zoom: 1}
		}, true)
		return
	}
	minX, minY := math.MaxFloat64, math.MaxFloat64
	maxX, maxY := -math.MaxFloat64, -math.MaxFloat64
	for _, n := range c.Data.Nodes {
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
	vw := max(200.0, s.viewportW-pad*2)
	vh := max(200.0, s.viewportH-pad*2)
	zoom := clampZoom(min(vw/bw, vh/bh))
	if zoom > 1.5 {
		zoom = 1.5
	}
	cx := (minX + maxX) * 0.5
	cy := (minY + maxY) * 0.5
	ws.MutateActiveCanvas(func(d *core.CanvasData) {
		d.Camera = core.CanvasCamera{
			X:    cx - (s.viewportW*0.5)/zoom,
			Y:    cy - (s.viewportH*0.5)/zoom,
			Zoom: zoom,
		}
	}, true)
}

func (s *canvasEditorState) zoomAround(ws *Workspace, sx, sy, factor float64) {
	c := ws.activeCanvas.Get()
	if c == nil {
		return
	}
	oldCam := c.Data.Camera
	oldZoom := clampZoom(oldCam.Zoom)
	newZoom := clampZoom(oldZoom * factor)
	if math.Abs(newZoom-oldZoom) < 1e-4 {
		return
	}
	wx := sx/oldZoom + oldCam.X
	wy := sy/oldZoom + oldCam.Y
	ws.MutateActiveCanvas(func(d *core.CanvasData) {
		d.Camera = core.CanvasCamera{
			X:    wx - sx/newZoom,
			Y:    wy - sy/newZoom,
			Zoom: newZoom,
		}
	}, true)
}

func (s *canvasEditorState) arrange(ws *Workspace, mode string) {
	c := ws.activeCanvas.Get()
	if c == nil || len(c.Data.Nodes) == 0 {
		return
	}
	sel := s.selectedIDs.Get()
	useSel := len(sel) >= 2
	targetIdx := make([]int, 0, len(c.Data.Nodes))
	for i, n := range c.Data.Nodes {
		if !useSel || slices.Contains(sel, n.ID) {
			targetIdx = append(targetIdx, i)
		}
	}
	if len(targetIdx) == 0 {
		return
	}
	s.pushUndo(c.Data)
	ws.MutateActiveCanvas(func(d *core.CanvasData) {
		minX, minY := math.MaxFloat64, math.MaxFloat64
		for _, idx := range targetIdx {
			if d.Nodes[idx].X < minX {
				minX = d.Nodes[idx].X
			}
			if d.Nodes[idx].Y < minY {
				minY = d.Nodes[idx].Y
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
				n := &d.Nodes[idx]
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
			return
		}
		curX := minX
		curY := minY
		rowMaxH := 0.0
		for k, idx := range targetIdx {
			n := &d.Nodes[idx]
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
	}, true)
	if !useSel {
		s.fitToView(ws)
	}
}

func (s *canvasEditorState) removeNodes(ws *Workspace, ids []string) {
	if len(ids) == 0 {
		return
	}
	c := ws.activeCanvas.Get()
	if c == nil {
		return
	}
	removeSet := make(map[string]bool, len(ids))
	for _, id := range ids {
		removeSet[id] = true
	}
	s.pushUndo(c.Data)
	ws.MutateActiveCanvas(func(d *core.CanvasData) {
		kept := make([]core.CanvasNode, 0, len(d.Nodes))
		for _, n := range d.Nodes {
			if !removeSet[n.ID] {
				kept = append(kept, n)
			}
		}
		keptStrokes := make([]core.CanvasStroke, 0, len(d.Strokes))
		for _, st := range d.Strokes {
			if st.TargetItemID != "" && removeSet[st.TargetItemID] {
				continue
			}
			keptStrokes = append(keptStrokes, st)
		}
		d.Nodes = kept
		d.Strokes = keptStrokes
	}, true)
	s.selectedIDs.Set(nil)
}

func (s *canvasEditorState) eraseAt(ws *Workspace, sx, sy float64) {
	c := ws.activeCanvas.Get()
	if c == nil || len(c.Data.Strokes) == 0 {
		return
	}
	cam := c.Data.Camera
	zoom := clampZoom(cam.Zoom)
	hitRadius := max(10.0, s.brushWidth.Get()*0.75)

	nodeMap := make(map[string]core.CanvasNode, len(c.Data.Nodes))
	for _, n := range c.Data.Nodes {
		nodeMap[n.ID] = n
	}

	hit := false
	for _, st := range c.Data.Strokes {
		if len(st.Points) == 0 {
			continue
		}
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
		if len(st.Points) == 1 {
			ax, ay, ok := toScreen(st.Points[0])
			if ok && math.Hypot(sx-ax, sy-ay) <= hitRadius {
				hit = true
				break
			}
			continue
		}
		for i := 1; i < len(st.Points); i++ {
			ax, ay, ok0 := toScreen(st.Points[i-1])
			bx, by, ok1 := toScreen(st.Points[i])
			if ok0 && ok1 && distPointToSeg(sx, sy, ax, ay, bx, by) <= hitRadius {
				hit = true
				break
			}
		}
		if hit {
			break
		}
	}
	if !hit {
		return
	}
	if s.eraseSnapshot == nil {
		snap := cloneCanvasData(c.Data)
		s.eraseSnapshot = &snap
	}
	s.eraseChanged = true
	ws.MutateActiveCanvas(func(d *core.CanvasData) {
		kept := make([]core.CanvasStroke, 0, len(d.Strokes))
		for _, st := range d.Strokes {
			if len(st.Points) == 0 {
				continue
			}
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
			touched := false
			if len(st.Points) == 1 {
				ax, ay, ok := toScreen(st.Points[0])
				touched = ok && math.Hypot(sx-ax, sy-ay) <= hitRadius
			} else {
				for i := 1; i < len(st.Points); i++ {
					ax, ay, ok0 := toScreen(st.Points[i-1])
					bx, by, ok1 := toScreen(st.Points[i])
					if ok0 && ok1 && distPointToSeg(sx, sy, ax, ay, bx, by) <= hitRadius {
						touched = true
						break
					}
				}
			}
			if !touched {
				kept = append(kept, st)
			}
		}
		d.Strokes = kept
	}, true)
}

func (s *canvasEditorState) triggerAIGenerate(ws *Workspace, tr *i18n.Bundle, retryNodeID string) {
	c := ws.activeCanvas.Get()
	if c == nil {
		return
	}
	cfg := ws.svc.GetAIImageSettings()
	if !cfg.Configured() {
		ws.Toast(ui.ToastInfo, tr.T("canvas.aiNotConfigured"))
		_ = ws.svc.OpenSettingsWindow()
		return
	}

	if retryNodeID != "" {
		n, _, ok := findCanvasNode(c.Data.Nodes, retryNodeID)
		if !ok {
			return
		}
		var refItemID string
		var refStrokes []core.CanvasStroke
		if n.RefNodeID != "" {
			if refNode, _, found := findCanvasNode(c.Data.Nodes, n.RefNodeID); found && refNode.ItemID != "" {
				refItemID = refNode.ItemID
				refStrokes = nodeStrokes(c.Data.Strokes, refNode.ID)
			}
		}
		ws.MutateActiveCanvas(func(d *core.CanvasData) {
			for i := range d.Nodes {
				if d.Nodes[i].ID == retryNodeID {
					d.Nodes[i].Status = core.CanvasNodeStatusGenerating
					d.Nodes[i].Error = ""
					break
				}
			}
		}, true)
		ws.RunCanvasAIGeneration(c.ID, retryNodeID, core.AIImageGenerateRequest{
			Prompt:     n.Prompt,
			Size:       n.Size,
			Model:      cfg.Model,
			RefItemID:  refItemID,
			RefStrokes: refStrokes,
		})
		return
	}

	prompt := strings.TrimSpace(s.aiPrompt.Get())
	if prompt == "" {
		return
	}
	size := s.aiSize.Get()
	if size == "" {
		size = cfg.DefaultSize
	}
	w, h := 320.0, 320.0
	if size == "1024x1536" {
		w, h = 280.0, 420.0
	} else if size == "1536x1024" {
		w, h = 420.0, 280.0
	}

	cam := c.Data.Camera
	zoom := clampZoom(cam.Zoom)
	posX := cam.X + (s.viewportW*0.5)/zoom - w*0.5
	posY := cam.Y + (s.viewportH*0.5)/zoom - h*0.5

	var refNodeID, refItemID string
	var refStrokes []core.CanvasStroke
	if selID := s.singleSelectedID(); selID != "" {
		if refNode, _, ok := findCanvasNode(c.Data.Nodes, selID); ok && refNode.ItemID != "" {
			refNodeID = refNode.ID
			refItemID = refNode.ItemID
			refStrokes = nodeStrokes(c.Data.Strokes, refNode.ID)
			posX = refNode.X + refNode.W + 36
			posY = refNode.Y
		}
	}

	maxZ := 0
	for _, n := range c.Data.Nodes {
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
	ws.MutateActiveCanvas(func(d *core.CanvasData) {
		d.Nodes = append(d.Nodes, newNode)
	}, true)
	s.selectedIDs.Set([]string{newNode.ID})
	s.aiPrompt.Set("")

	ws.RunCanvasAIGeneration(c.ID, newNode.ID, core.AIImageGenerateRequest{
		Prompt:     prompt,
		Size:       size,
		Model:      cfg.Model,
		RefItemID:  refItemID,
		RefStrokes: refStrokes,
	})
}

func renderCanvasHeaderContent(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return nsgocore.View{
		TestID: "canvas-header-content",
		Style: nsgocore.Style{
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignCenter,
			Gap:        8,
			FlexGrow:   1,
			MinWidth:   nsgocore.Pt(0),
		},
		Children: []nsgocore.Node{
			glassCapsuleGroup(cx, host, ws, "header-nav-group", 0, nsgocore.Symmetric(1, 2),
				appui.IconButton(appui.IconButtonSpec{
					TestID:   "header-back",
					Icon:     icons.ChevronLeft,
					Label:    tr.T("common.back"),
					Variant:  ui.IconButtonGhost,
					IconSize: 16,
					Disabled: func() bool { return !ws.CanGoBack() },
					OnPress:  func() { ws.GoHistory(-1) },
				}),
				appui.IconButton(appui.IconButtonSpec{
					TestID:   "header-forward",
					Icon:     icons.ChevronRight,
					Label:    tr.T("common.forward"),
					Variant:  ui.IconButtonGhost,
					IconSize: 16,
					Disabled: func() bool { return !ws.CanGoForward() },
					OnPress:  func() { ws.GoHistory(1) },
				}),
			),
			nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
				c := ws.activeCanvas.Get()
				if c == nil {
					return ui.Text(tr.T("canvas.sidebarTitle"), 13, ui.Semibold, colors.Text)
				}
				return nsgocore.View{
					Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
					Children: []nsgocore.Node{
						icons.Node(icons.Infinity, 14, colors.Accent),
						nsgocore.View{
							TestID: "canvas-header-title",
							Role:   nsgocore.RoleButton,
							OnPress: func(nsgocore.PressEvent) {
								ws.renameCanvasID.Set(c.ID)
								ws.canvasNameDraft.Set(c.Name)
								ws.renameCanvasOpen.Set(true)
							},
							Style: nsgocore.Style{
								Padding:      nsgocore.Symmetric(3, 6),
								CornerRadius: 6,
							},
							StyleFunc: func() nsgocore.Style {
								return nsgocore.Style{
									Background: nsgocore.Transparent,
									Hover:      &nsgocore.Style{Background: colors.Hover()},
								}
							},
							Children: []nsgocore.Node{
								ui.Text(c.Name, 13, ui.Semibold, colors.Text),
							},
						},
						ui.Text(tr.Tf("canvas.itemCount", map[string]any{"count": len(c.Data.Nodes)}), 11, ui.Regular, colors.Faint),
					},
				}
			}),
			nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}},
		},
	}
}

func renderCanvasHeaderActions(cx *nsgocore.Scope, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	return nsgocore.View{
		Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
		Children: []nsgocore.Node{
			appui.SmallButton(ui.ButtonPrimary, "canvas-header-new", tr.T("canvas.newCanvas"), icons.Plus, func() {
				ws.createCanvasItemIDs.Set(nil)
				ws.canvasNameDraft.Set("")
				ws.createCanvasOpen.Set(true)
			}),
		},
	}
}

func renderCanvasView(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	st := newCanvasEditorState(cx, ws)
	picker := newCanvasPickerState(cx)
	cx.Effect(func() {
		if ws.canvasSelectedNodeIDs != nil {
			ws.canvasSelectedNodeIDs.Set(slices.Clone(st.selectedIDs.Get()))
		}
	})
	cx.OnKey("v", func() { st.tool.Set(canvasToolSelect) })
	cx.OnKey("h", func() { st.tool.Set(canvasToolPan) })
	cx.OnKey("b", func() { st.tool.Set(canvasToolBrush) })
	cx.OnKey("e", func() { st.tool.Set(canvasToolEraser) })
	cx.OnKey("mod+z", func() { st.undo(ws) })
	cx.OnKey("mod+shift+z", func() { st.redo(ws) })
	cx.OnKey("delete", func() {
		if sel := st.selectedIDs.Get(); len(sel) > 0 {
			st.removeNodes(ws, sel)
		}
	})
	cx.OnKey("backspace", func() {
		if sel := st.selectedIDs.Get(); len(sel) > 0 {
			st.removeNodes(ws, sel)
		}
	})

	return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
		colors := ui.ColorsOf(cx)
		activeID := ws.canvasID.Get()
		if activeID == "" {
			return nsgocore.View{
				TestID: "canvas-empty-selection",
				Style: ui.FillRest.Merge(nsgocore.Style{
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
					Padding:        nsgocore.All(32),
					Gap:            12,
				}),
				StyleFunc: ui.Filled(colors.Background),
				Children: []nsgocore.Node{
					icons.Node(icons.Infinity, 44, colors.Faint),
					ui.Text(tr.T("canvas.selectCanvasTitle"), 16, ui.Semibold, colors.Text),
					nsgocore.Text{
						Content:   tr.T("canvas.selectCanvasHint"),
						Style:     nsgocore.Style{FontSize: 12.5, MaxWidth: nsgocore.Pt(420), TextAlign: nsgocore.TextAlignCenter},
						StyleFunc: ui.Colored(colors.Muted),
					},
					nsgocore.View{
						Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 8, Margin: nsgocore.Edges{Top: 6}},
						Children: []nsgocore.Node{
							appui.PrimaryButton("canvas-empty-create", tr.T("canvas.newCanvas"), icons.Plus, func() {
								ws.createCanvasItemIDs.Set(nil)
								ws.canvasNameDraft.Set("")
								ws.createCanvasOpen.Set(true)
							}),
						},
					},
				},
			}
		}
		st.resetForCanvas(activeID)

		canvasDropOver := nsgocore.NewSignal(cx, false)
		handleCanvasItemDrop := func(ev nsgocore.ValueDropEvent) {
			canvasDropOver.Set(false)
			ids := appui.DecodeItemDragEvent(ev)
			if len(ids) == 0 {
				return
			}
			cur := ws.activeCanvas.Get()
			if cur == nil {
				return
			}
			cam := cur.Data.Camera
			zoom := clampZoom(cam.Zoom)
			wx := float64(ev.Position.X)/zoom + cam.X
			wy := float64(ev.Position.Y)/zoom + cam.Y
			ws.AddItemsToCanvasAt(activeID, ids, wx, wy)
		}
		handleCanvasFileDrop := func(uris []string) {
			canvasDropOver.Set(false)
			if len(uris) == 0 {
				return
			}
			ws.HandleDrop(uris, nil, ws.CurrentDropDestination(), func(res core.CommitIngestResult) {
				ids := make([]string, 0, len(res.ImportedItems))
				for _, it := range res.ImportedItems {
					if it.ID != "" {
						ids = append(ids, it.ID)
					}
				}
				if len(ids) > 0 {
					cur := ws.activeCanvas.Get()
					wx, wy := 240.0, 220.0
					if cur != nil {
						zoom := clampZoom(cur.Data.Camera.Zoom)
						wx = cur.Data.Camera.X + (st.viewportW*0.5)/zoom
						wy = cur.Data.Camera.Y + (st.viewportH*0.5)/zoom
					}
					ws.AddItemsToCanvasAt(activeID, ids, wx, wy)
				}
			})
		}

		nodeContextMenu := func(n core.CanvasNode) []desktop.MenuItem {
			items := []desktop.MenuItem{}
			if n.ItemID != "" {
				items = append(items, desktop.MenuItem{
					Label: tr.T("contextMenu.fullPreview"),
					OnSelect: func() {
						if it, ok := ws.CanvasItemByID(n.ItemID); ok {
							ws.activeItem.Set(&it)
							ws.OpenPreview(n.ItemID)
						}
					},
				})
				items = append(items, desktop.MenuItem{
					Label: tr.T("canvas.useAsAIRef"),
					OnSelect: func() {
						st.selectedIDs.Set([]string{n.ID})
						st.aiBarOpen.Set(true)
					},
				})
				items = append(items, desktop.MenuItem{Separator: true})
			}
			items = append(items,
				desktop.MenuItem{
					Label: tr.T("canvas.bringToFront"),
					OnSelect: func() {
						ws.MutateActiveCanvas(func(d *core.CanvasData) {
							maxZ := 0
							for _, x := range d.Nodes {
								if x.ZOrder > maxZ {
									maxZ = x.ZOrder
								}
							}
							for i := range d.Nodes {
								if d.Nodes[i].ID == n.ID {
									d.Nodes[i].ZOrder = maxZ + 1
									break
								}
							}
						}, true)
					},
				},
				desktop.MenuItem{
					Label: tr.T("canvas.sendToBack"),
					OnSelect: func() {
						ws.MutateActiveCanvas(func(d *core.CanvasData) {
							minZ := 0
							for _, x := range d.Nodes {
								if x.ZOrder < minZ {
									minZ = x.ZOrder
								}
							}
							for i := range d.Nodes {
								if d.Nodes[i].ID == n.ID {
									d.Nodes[i].ZOrder = minZ - 1
									break
								}
							}
						}, true)
					},
				},
			)
			if cur := ws.activeCanvas.Get(); cur != nil && len(nodeStrokes(cur.Data.Strokes, n.ID)) > 0 {
				items = append(items, desktop.MenuItem{
					Label: tr.T("canvas.clearImageStrokes"),
					OnSelect: func() {
						cur := ws.activeCanvas.Get()
						if cur == nil {
							return
						}
						st.pushUndo(cur.Data)
						ws.MutateActiveCanvas(func(d *core.CanvasData) {
							kept := make([]core.CanvasStroke, 0, len(d.Strokes))
							for _, sk := range d.Strokes {
								if sk.TargetItemID != n.ID {
									kept = append(kept, sk)
								}
							}
							d.Strokes = kept
						}, true)
					},
				})
			}
			items = append(items,
				desktop.MenuItem{Separator: true},
				desktop.MenuItem{
					Label: tr.T("canvas.removeFromCanvas"),
					OnSelect: func() {
						st.removeNodes(ws, []string{n.ID})
					},
				},
			)
			return items
		}

		gridLayer := nsgocore.Canvas{
			Style: nsgocore.Style{
				Position:      nsgocore.Absolute,
				Left:          nsgocore.Pt(0),
				Top:           nsgocore.Pt(0),
				Right:         nsgocore.Pt(0),
				Bottom:        nsgocore.Pt(0),
				PointerEvents: nsgocore.PointerEventsNone,
			},
			Draw: func(d *nsgocore.Drawing, size nsgocore.Size) {
				if ws.canvasRev != nil {
					_ = ws.canvasRev.Get()
				}
				cur := ws.activeCanvas.Get()
				bg := colors.Background()
				d.SetFillColor(bg)
				d.BeginPath()
				d.Rect(0, 0, float32(size.Width), float32(size.Height))
				d.Fill()
				if cur == nil {
					return
				}
				cam := cur.Data.Camera
				zoom := clampZoom(cam.Zoom)
				dotColor := colors.Border()
				if cx.Dark() {
					dotColor = ui.White(0.11)
				} else {
					dotColor = ui.Black(0.12)
				}
				spacing := 40.0
				if zoom < 0.35 {
					spacing = 200.0
				} else if zoom < 0.6 {
					spacing = 80.0
				}
				stepPx := spacing * zoom
				if stepPx < 10 {
					return
				}
				startX := math.Floor(cam.X/spacing) * spacing
				startY := math.Floor(cam.Y/spacing) * spacing
				endX := cam.X + float64(size.Width)/zoom + spacing
				endY := cam.Y + float64(size.Height)/zoom + spacing
				r := float32(1.25)
				if zoom < 0.5 {
					r = 1.0
				}
				d.SetFillColor(dotColor)
				for wx := startX; wx <= endX; wx += spacing {
					sx := float32((wx - cam.X) * zoom)
					for wy := startY; wy <= endY; wy += spacing {
						sy := float32((wy - cam.Y) * zoom)
						d.BeginPath()
						d.Ellipse(sx, sy, r, r)
						d.Fill()
					}
				}
			},
		}

		strokeLayer := nsgocore.Canvas{
			Style: nsgocore.Style{
				Position:      nsgocore.Absolute,
				Left:          nsgocore.Pt(0),
				Top:           nsgocore.Pt(0),
				Right:         nsgocore.Pt(0),
				Bottom:        nsgocore.Pt(0),
				PointerEvents: nsgocore.PointerEventsNone,
			},
			Draw: func(d *nsgocore.Drawing, size nsgocore.Size) {
				if ws.canvasRev != nil {
					_ = ws.canvasRev.Get()
				}
				cur := ws.activeCanvas.Get()
				if cur == nil {
					return
				}
				cam := cur.Data.Camera
				zoom := clampZoom(cam.Zoom)
				nodeMap := make(map[string]core.CanvasNode, len(cur.Data.Nodes))
				for _, n := range cur.Data.Nodes {
					nodeMap[n.ID] = n
				}

				renderOne := func(sk core.CanvasStroke) {
					if len(sk.Points) == 0 {
						return
					}
					pts := make([]nsgocore.Point, 0, len(sk.Points))
					var w float32
					if sk.TargetItemID == "" {
						for _, p := range sk.Points {
							pts = append(pts, nsgocore.Point{
								X: nsgocore.Points((p.X - cam.X) * zoom),
								Y: nsgocore.Points((p.Y - cam.Y) * zoom),
							})
						}
						w = float32(sk.Width * zoom)
					} else {
						n, ok := nodeMap[sk.TargetItemID]
						if !ok {
							return
						}
						d.Save()
						d.BeginPath()
						d.Rect(
							float32((n.X-cam.X)*zoom),
							float32((n.Y-cam.Y)*zoom),
							float32(n.W*zoom),
							float32(n.H*zoom),
						)
						d.Clip()
						for _, p := range sk.Points {
							wx := n.X + p.X*n.W
							wy := n.Y + p.Y*n.H
							pts = append(pts, nsgocore.Point{
								X: nsgocore.Points((wx - cam.X) * zoom),
								Y: nsgocore.Points((wy - cam.Y) * zoom),
							})
						}
						scale := min(n.W, n.H) / 320.0
						if scale < 0.4 {
							scale = 0.4
						}
						w = float32(sk.Width * scale * zoom)
					}
					col := parseCanvasColor(sk.Color, sk.Opacity)
					drawSmoothStroke(d, pts, col, w)
					if sk.TargetItemID != "" {
						d.Restore()
					}
				}

				for _, sk := range cur.Data.Strokes {
					renderOne(sk)
				}
				if live := st.liveStroke.Get(); live != nil {
					renderOne(*live)
				}
				if mr := st.marquee.Get(); mr != nil {
					x := float32(min(mr.X0, mr.X1))
					y := float32(min(mr.Y0, mr.Y1))
					w := float32(math.Abs(mr.X1 - mr.X0))
					h := float32(math.Abs(mr.Y1 - mr.Y0))
					acc := colors.Accent()
					d.SetFillColor(acc.Faded(0.10))
					d.SetStrokeColor(acc.Faded(0.85))
					d.SetLineWidth(1.25)
					d.BeginPath()
					d.Rect(x, y, w, h)
					d.Fill()
					d.Stroke()
				}
				curTool := st.tool.Get()
				if curTool == canvasToolBrush || curTool == canvasToolEraser {
					if cp := st.cursorPos.Get(); cp != nil {
						rad := float32(st.brushWidth.Get() * 0.5)
						if curTool == canvasToolBrush {
							rad = float32(st.brushWidth.Get() * zoom * 0.5)
						}
						if rad < 3 {
							rad = 3
						}
						d.SetStrokeColor(colors.Text().Faded(0.65))
						d.SetLineWidth(1)
						d.BeginPath()
						d.Ellipse(float32(cp.X), float32(cp.Y), rad, rad)
						d.Stroke()
					}
				}
			},
		}

		nodesLayer := nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
			if ws.canvasRev != nil {
				_ = ws.canvasRev.Get()
			}
			cur := ws.activeCanvas.Get()
			if cur == nil {
				return nil
			}
			cam := cur.Data.Camera
			zoom := clampZoom(cam.Zoom)
			sorted := slices.Clone(cur.Data.Nodes)
			sort.SliceStable(sorted, func(i, j int) bool {
				return sorted[i].ZOrder < sorted[j].ZOrder
			})
			selList := st.selectedIDs.Get()
			selSet := make(map[string]bool, len(selList))
			for _, id := range selList {
				selSet[id] = true
			}
			curTool := st.tool.Get()
			interactiveNodes := curTool == canvasToolSelect
			cardNodes := make([]nsgocore.Node, 0, len(sorted))
			for _, item := range sorted {
				n := item
				sx := nsgocore.Points((n.X - cam.X) * zoom)
				sy := nsgocore.Points((n.Y - cam.Y) * zoom)
				sw := nsgocore.Points(max(12.0, n.W*zoom))
				sh := nsgocore.Points(max(12.0, n.H*zoom))
				isSel := selSet[n.ID]
				singleSel := isSel && len(selList) == 1
				strokeCnt := len(nodeStrokes(cur.Data.Strokes, n.ID))

				var inner nsgocore.Node
				if n.Status == core.CanvasNodeStatusGenerating {
					inner = nsgocore.View{
						Style: ui.FillRest.Merge(nsgocore.Style{
							AlignItems:     nsgocore.AlignCenter,
							JustifyContent: nsgocore.JustifyCenter,
							Padding:        nsgocore.All(12),
							Gap:            8,
						}),
						StyleFunc: func() nsgocore.Style {
							return nsgocore.Style{Background: colors.Surface()}
						},
						Children: []nsgocore.Node{
							icons.Node(icons.Sparkles, 24, colors.Accent),
							ui.Text(tr.T("canvas.aiGenerating"), 12, ui.Semibold, colors.Text),
							nsgocore.Text{
								Content:   n.Prompt,
								MaxLines:  3,
								Style:     nsgocore.Style{FontSize: 10.5, TextAlign: nsgocore.TextAlignCenter},
								StyleFunc: ui.Colored(colors.Muted),
							},
						},
					}
				} else if n.Status == core.CanvasNodeStatusError {
					inner = nsgocore.View{
						Style: ui.FillRest.Merge(nsgocore.Style{
							AlignItems:     nsgocore.AlignCenter,
							JustifyContent: nsgocore.JustifyCenter,
							Padding:        nsgocore.All(12),
							Gap:            8,
						}),
						StyleFunc: func() nsgocore.Style {
							return nsgocore.Style{Background: colors.Surface()}
						},
						Children: []nsgocore.Node{
							icons.Node(icons.Info, 22, colors.Danger),
							nsgocore.Text{
								Content:   n.Error,
								MaxLines:  3,
								Style:     nsgocore.Style{FontSize: 10.5, TextAlign: nsgocore.TextAlignCenter},
								StyleFunc: ui.Colored(colors.Danger),
							},
							nsgocore.View{
								Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 6},
								Children: []nsgocore.Node{
									appui.SmallButton(ui.ButtonPrimary, "canvas-ai-retry-"+n.ID, tr.T("canvas.aiRetry"), icons.RefreshCw, func() {
										st.triggerAIGenerate(ws, tr, n.ID)
									}),
									appui.SmallButton(ui.ButtonOutline, "canvas-ai-dismiss-"+n.ID, tr.T("canvas.aiDismiss"), icons.X, func() {
										st.removeNodes(ws, []string{n.ID})
									}),
								},
							},
						},
					}
				} else if n.ItemID != "" {
					if it, ok := ws.CanvasItemByID(n.ItemID); ok {
						imgPath := ws.ItemImagePathCached(it)
						if imgPath != "" {
							inner = nsgocore.Image{
								Source:     nsgocore.Src(imgPath),
								ResizeMode: nsgocore.Cover,
								Style:      nsgocore.Style{Width: nsgocore.Pct(100), Height: nsgocore.Pct(100)},
							}
						} else {
							inner = nsgocore.View{
								Style: ui.FillRest.Merge(nsgocore.Style{
									AlignItems:     nsgocore.AlignCenter,
									JustifyContent: nsgocore.JustifyCenter,
									Gap:            4,
								}),
								StyleFunc: ui.Filled(colors.Inset),
								Children: []nsgocore.Node{
									icons.Node(icons.Image, 22, colors.Faint),
									ui.Text(it.Name, 10.5, ui.Regular, colors.Muted),
								},
							}
						}
					} else {
						inner = nsgocore.View{
							Style: ui.FillRest.Merge(nsgocore.Style{
								AlignItems:     nsgocore.AlignCenter,
								JustifyContent: nsgocore.JustifyCenter,
								Gap:            4,
							}),
							StyleFunc: ui.Filled(colors.Inset),
							Children: []nsgocore.Node{
								icons.Node(icons.Image, 20, colors.Faint),
								ui.Text(n.ItemID, 10, ui.Regular, colors.Faint),
							},
						}
					}
				}

				children := []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{
							Width:        nsgocore.Pct(100),
							Height:       nsgocore.Pct(100),
							CornerRadius: 8,
							Overflow:     nsgocore.Hidden,
						},
						Children: []nsgocore.Node{inner},
					},
				}

				if strokeCnt > 0 && zoom >= 0.45 {
					children = append(children, nsgocore.View{
						PointerEvents: nsgocore.PointerEventsNone,
						Style: nsgocore.Style{
							Position:     nsgocore.Absolute,
							Top:          nsgocore.Pt(6),
							Right:        nsgocore.Pt(6),
							Padding:      nsgocore.Symmetric(2, 6),
							CornerRadius: 999,
							Direction:    nsgocore.Row,
							AlignItems:   nsgocore.AlignCenter,
							Gap:          3,
							Background:   ui.Black(0.60),
						},
						Children: []nsgocore.Node{
							icons.Static(icons.Brush(), 10, nsgocore.Color(0xFFFFFFFF)),
							nsgocore.Text{
								Content: strconv.Itoa(strokeCnt),
								Style:   nsgocore.Style{FontSize: 9.5, Color: nsgocore.Color(0xFFFFFFFF), FontWeight: ui.Medium},
							},
						},
					})
				}

				if singleSel && interactiveNodes && n.Status != core.CanvasNodeStatusGenerating {
					children = append(children, nsgocore.View{
						TestID: "canvas-resize-" + n.ID,
						Style: nsgocore.Style{
							Position:     nsgocore.Absolute,
							Right:        nsgocore.Pt(-5),
							Bottom:       nsgocore.Pt(-5),
							Width:        nsgocore.Pt(12),
							Height:       nsgocore.Pt(12),
							CornerRadius: 6,
							BorderWidth:  2,
							BorderColor:  nsgocore.Color(0xFFFFFFFF),
							Background:   colors.Accent(),
						},
						OnMouseDown: func(ev nsgocore.MouseButtonEvent) {
							if ev.Button != nsgocore.MouseButtonLeft {
								return
							}
							cur := ws.activeCanvas.Get()
							if cur == nil {
								return
							}
							snap := cloneCanvasData(cur.Data)
							st.dragMode = "resize"
							st.dragNodeID = n.ID
							st.dragStartMouse = ev.PagePosition
							st.dragStartW = n.W
							st.dragStartH = n.H
							st.dragAspect = 1
							if n.H > 0 {
								st.dragAspect = n.W / n.H
							}
							st.dragMoved = false
							st.dragSnapshot = &snap
						},
					})
				}

				borderW := nsgocore.Points(1)
				borderCol := colors.Border()
				if isSel {
					borderW = 2
					borderCol = colors.Accent()
				}
				nodeView := nsgocore.View{
					TestID: "canvas-node-" + n.ID,
					Style: nsgocore.Style{
						Position:     nsgocore.Absolute,
						Left:         nsgocore.Pt(sx),
						Top:          nsgocore.Pt(sy),
						Width:        nsgocore.Pt(sw),
						Height:       nsgocore.Pt(sh),
						CornerRadius: 8,
						BorderWidth:  borderW,
						BorderColor:  borderCol,
						Shadows: []nsgocore.BoxShadow{
							{Offset: nsgocore.Point{Y: 2}, Blur: 10, Color: ui.Black(0.14)},
						},
					},
					Children: children,
				}
				if !interactiveNodes {
					nodeView.PointerEvents = nsgocore.PointerEventsNone
				} else {
					nodeView.OnMouseDown = func(ev nsgocore.MouseButtonEvent) {
						if ev.Button != nsgocore.MouseButtonLeft {
							return
						}
						if st.dragMode == "resize" {
							return
						}
						cur := ws.activeCanvas.Get()
						if cur == nil {
							return
						}
						sel := st.selectedIDs.Get()
						if ev.Modifiers.Shift {
							if slices.Contains(sel, n.ID) {
								next := make([]string, 0, len(sel))
								for _, id := range sel {
									if id != n.ID {
										next = append(next, id)
									}
								}
								st.selectedIDs.Set(next)
							} else {
								st.selectedIDs.Set(append(slices.Clone(sel), n.ID))
							}
							return
						}
						if !slices.Contains(sel, n.ID) {
							sel = []string{n.ID}
							st.selectedIDs.Set(sel)
						}
						origins := make(map[string]core.CanvasStrokePoint, len(sel))
						for _, id := range sel {
							if nd, _, ok := findCanvasNode(cur.Data.Nodes, id); ok {
								origins[id] = core.CanvasStrokePoint{X: nd.X, Y: nd.Y}
							}
						}
						now := time.Now()
						if st.lastClickID == n.ID && now.Sub(st.lastClickAt) < 350*time.Millisecond {
							st.lastClickID = ""
							st.dragMode = ""
							if n.ItemID != "" {
								if it, ok := ws.CanvasItemByID(n.ItemID); ok {
									ws.activeItem.Set(&it)
									ws.OpenPreview(n.ItemID)
								}
							}
							return
						}
						st.lastClickID = n.ID
						st.lastClickAt = now
						snap := cloneCanvasData(cur.Data)
						st.dragMode = "move"
						st.dragNodeID = n.ID
						st.dragStartMouse = ev.PagePosition
						st.dragNodeOrigin = origins
						st.dragMoved = false
						st.dragSnapshot = &snap
					}
					nodeView.OnContextMenu = func(ev nsgocore.ContextMenuEvent) {
						if !slices.Contains(st.selectedIDs.Get(), n.ID) {
							st.selectedIDs.Set([]string{n.ID})
						}
						ws.PopupMenu(nodeContextMenu(n), ev.PagePosition)
					}
				}
				cardNodes = append(cardNodes, nodeView)
			}
			return nsgocore.View{
				PointerEvents: nsgocore.PointerEventsBoxNone,
				Style: nsgocore.Style{
					Position: nsgocore.Absolute,
					Left:     nsgocore.Pt(0),
					Top:      nsgocore.Pt(0),
					Right:    nsgocore.Pt(0),
					Bottom:   nsgocore.Pt(0),
				},
				Children: cardNodes,
			}
		})

		emptyHint := nsgocore.Show{
			When: func() bool {
				cur := ws.activeCanvas.Get()
				return cur != nil && len(cur.Data.Nodes) == 0 && len(cur.Data.Strokes) == 0
			},
			Then: func(*nsgocore.Scope) nsgocore.Node {
				return nsgocore.View{
					Style: nsgocore.Style{
						Position:       nsgocore.Absolute,
						Left:           nsgocore.Pt(0),
						Top:            nsgocore.Pt(0),
						Right:          nsgocore.Pt(0),
						Bottom:         nsgocore.Pt(80),
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
						Gap:            8,
						Padding:        nsgocore.All(24),
						PointerEvents:  nsgocore.PointerEventsBoxNone,
					},
					Children: []nsgocore.Node{
						icons.Node(icons.Infinity, 34, colors.Faint),
						ui.Text(tr.T("canvas.emptyTitle"), 14.5, ui.Semibold, colors.Muted),
						nsgocore.Text{
							Content:   tr.T("canvas.emptyHint"),
							Style:     nsgocore.Style{FontSize: 12, MaxWidth: nsgocore.Pt(380), TextAlign: nsgocore.TextAlignCenter},
							StyleFunc: ui.Colored(colors.Faint),
						},
						nsgocore.View{
							Style: nsgocore.Style{Margin: nsgocore.Edges{Top: 6}},
							Children: []nsgocore.Node{
								appui.PrimaryButton("canvas-empty-add-assets", tr.T("canvas.pickerOpen"), icons.ImagePlus, func() {
									picker.show(ws)
								}),
							},
						},
					},
				}
			},
		}

		toolBtn := func(testID, label string, icon func() *icons.Icon, active func() bool, onPress func()) nsgocore.Node {
			return nsgocore.View{
				TestID: testID,
				Label:  label,
				Role:   nsgocore.RoleButton,
				OnPress: func(nsgocore.PressEvent) {
					onPress()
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

		arrangeTr, arrangeOrigin, arrangeStart, arrangeEnd := overlayPopupMotion(cx, host, ws, nsgocore.PlaceTop, nsgocore.AlignCenter)
		arrangeMenuRow := func(testID, label string, onPress func()) nsgocore.Node {
			return nsgocore.View{
				TestID: testID,
				Label:  label,
				Role:   nsgocore.RoleButton,
				OnPress: func(nsgocore.PressEvent) {
					st.arrangeOpen.Set(false)
					onPress()
				},
				Style: nsgocore.Style{
					Height:         nsgocore.Pt(28),
					Padding:        nsgocore.Symmetric(0, 10),
					CornerRadius:   6,
					JustifyContent: nsgocore.JustifyCenter,
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{
						Background: nsgocore.Transparent,
						Hover:      &nsgocore.Style{Background: colors.Hover()},
					}
				},
				Children: []nsgocore.Node{ui.Text(label, 12, ui.Regular, colors.Text)},
			}
		}

		arrangePopover := base.Popover{
			TestID:       "canvas-arrange-popover",
			Open:         st.arrangeOpen.Get,
			Placement:    nsgocore.PlaceTop,
			Align:        nsgocore.AlignCenter,
			Offset:       8,
			Margin:       8,
			OnOpenChange: func(v bool, _ base.Reason) { st.arrangeOpen.Set(v) },
			Style:        nsgocore.Style{CornerRadius: 7},
			PopupStyle: nsgocore.Style{
				Width:           nsgocore.Pt(156),
				Padding:         nsgocore.All(6),
				CornerRadius:    10,
				BorderWidth:     1,
				Gap:             2,
				TransformOrigin: arrangeOrigin,
				Transition:      arrangeTr,
			},
			PopupStyleFunc: func() nsgocore.Style {
				t, o, _, _ := overlayPopupMotion(cx, host, ws, nsgocore.PlaceTop, nsgocore.AlignCenter)
				ps := overlayPopupStyle(cx, host, ws, 10)
				ps.TransformOrigin = o
				ps.Transition = t
				return ps
			},
			StartingStyle: arrangeStart,
			EndingStyle:   arrangeEnd,
			Trigger: nsgocore.View{
				TestID: "canvas-arrange-btn",
				Label:  tr.T("canvas.arrange"),
				Style: nsgocore.Style{
					Height:       nsgocore.Pt(30),
					Padding:      nsgocore.Symmetric(0, 9),
					CornerRadius: 7,
					Direction:    nsgocore.Row,
					AlignItems:   nsgocore.AlignCenter,
					Gap:          5,
				},
				StyleFunc: func() nsgocore.Style {
					if st.arrangeOpen.Get() {
						return nsgocore.Style{Background: colors.Pressed()}
					}
					return nsgocore.Style{
						Background: nsgocore.Transparent,
						Hover:      &nsgocore.Style{Background: colors.Hover()},
					}
				},
				Children: []nsgocore.Node{
					icons.Node(icons.LayoutGrid, 14, colors.Text),
					ui.Text(tr.T("canvas.arrange"), 12, ui.Medium, colors.Text),
				},
			},
			Children: []nsgocore.Node{
				arrangeMenuRow("canvas-arrange-rows", tr.T("canvas.arrangeRows"), func() { st.arrange(ws, "rows") }),
				arrangeMenuRow("canvas-arrange-grid", tr.T("canvas.arrangeGrid"), func() { st.arrange(ws, "grid") }),
				arrangeMenuRow("canvas-arrange-spread", tr.T("canvas.arrangeSpread"), func() { st.arrange(ws, "spread") }),
				arrangeMenuRow("canvas-arrange-compact", tr.T("canvas.arrangeCompact"), func() { st.arrange(ws, "compact") }),
				appui.HairlineDivider(cx, nsgocore.Symmetric(3, 4)),
				arrangeMenuRow("canvas-arrange-fit", tr.T("canvas.fitView"), func() { st.fitToView(ws) }),
			},
		}

		brushSubbar := nsgocore.Show{
			When: func() bool {
				t := st.tool.Get()
				return t == canvasToolBrush || t == canvasToolEraser
			},
			Then: func(cx *nsgocore.Scope) nsgocore.Node {
				targetBtn := func(target, testID, label string) nsgocore.Node {
					isOn := func() bool { return st.brushTarget.Get() == target }
					return nsgocore.View{
						TestID: testID,
						Role:   nsgocore.RoleButton,
						OnPress: func(nsgocore.PressEvent) {
							st.brushTarget.Set(target)
						},
						Style: nsgocore.Style{
							Height:       nsgocore.Pt(24),
							Padding:      nsgocore.Symmetric(0, 8),
							CornerRadius: 6,
							JustifyContent: nsgocore.JustifyCenter,
						},
						StyleFunc: func() nsgocore.Style {
							if isOn() {
								return nsgocore.Style{Background: colors.Accent().Faded(0.18)}
							}
							return nsgocore.Style{
								Background: nsgocore.Transparent,
								Hover:      &nsgocore.Style{Background: colors.Hover()},
							}
						},
						Children: []nsgocore.Node{
							nsgocore.Text{
								Content: label,
								Style:   nsgocore.Style{FontSize: 11, FontWeight: ui.Medium},
								StyleFunc: func() nsgocore.Style {
									if isOn() {
										return nsgocore.Style{Color: colors.Accent()}
									}
									return nsgocore.Style{Color: colors.Muted()}
								},
							},
						},
					}
				}

				swatchNodes := make([]nsgocore.Node, 0, len(canvasBrushColors))
				for _, hex := range canvasBrushColors {
					colHex := hex
					swatchNodes = append(swatchNodes, nsgocore.View{
						TestID: "canvas-color-" + strings.TrimPrefix(colHex, "#"),
						Role:   nsgocore.RoleButton,
						OnPress: func(nsgocore.PressEvent) {
							st.brushColor.Set(colHex)
							st.tool.Set(canvasToolBrush)
						},
						Style: nsgocore.Style{
							Width:          nsgocore.Pt(18),
							Height:         nsgocore.Pt(18),
							CornerRadius:   9,
							Background:     parseCanvasColor(colHex, 1),
							BorderWidth:    1.5,
						},
						StyleFunc: func() nsgocore.Style {
							if st.brushColor.Get() == colHex {
								return nsgocore.Style{BorderColor: colors.Accent()}
							}
							return nsgocore.Style{BorderColor: colors.Border()}
						},
					})
				}

				widthNodes := make([]nsgocore.Node, 0, len(canvasBrushWidths))
				for _, bw := range canvasBrushWidths {
					wVal := bw
					dotSize := nsgocore.Points(max(4.0, min(14.0, wVal*0.6+2)))
					widthNodes = append(widthNodes, nsgocore.View{
						TestID: fmt.Sprintf("canvas-width-%d", int(wVal)),
						Role:   nsgocore.RoleButton,
						OnPress: func(nsgocore.PressEvent) {
							st.brushWidth.Set(wVal)
						},
						Style: nsgocore.Style{
							Width:          nsgocore.Pt(24),
							Height:         nsgocore.Pt(24),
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
					TestID: "canvas-brush-subbar",
					Style: nsgocore.Style{
						Direction:    nsgocore.Row,
						AlignItems:   nsgocore.AlignCenter,
						Gap:          6,
						Padding:      nsgocore.Symmetric(5, 10),
						CornerRadius: 10,
						BorderWidth:  1,
						Shadows: []nsgocore.BoxShadow{
							{Offset: nsgocore.Point{Y: 4}, Blur: 14, Color: ui.Black(0.14)},
						},
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{Background: colors.Surface(), BorderColor: colors.Border()}
					},
					Children: []nsgocore.Node{
						nsgocore.Show{
							When: func() bool { return st.tool.Get() == canvasToolBrush },
							Then: func(*nsgocore.Scope) nsgocore.Node {
								return nsgocore.View{
									Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 3},
									Children: []nsgocore.Node{
										targetBtn(brushTargetCanvas, "canvas-brush-target-free", tr.T("canvas.brushTargetCanvas")),
										targetBtn(brushTargetImage, "canvas-brush-target-image", tr.T("canvas.brushTargetImage")),
										nsgocore.View{
											Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(16), Margin: nsgocore.Symmetric(0, 4)},
											StyleFunc: ui.Filled(colors.Border),
										},
										nsgocore.View{
											Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4},
											Children: swatchNodes,
										},
										nsgocore.View{
											Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(16), Margin: nsgocore.Symmetric(0, 4)},
											StyleFunc: ui.Filled(colors.Border),
										},
									},
								}
							},
						},
						nsgocore.View{
							Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 2},
							Children: widthNodes,
						},
						nsgocore.View{
							Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(16), Margin: nsgocore.Symmetric(0, 4)},
							StyleFunc: ui.Filled(colors.Border),
						},
						appui.GhostIconButton("canvas-clear-strokes", icons.Trash, tr.T("canvas.clearStrokes"), 24, func() {
							cur := ws.activeCanvas.Get()
							if cur == nil || len(cur.Data.Strokes) == 0 {
								return
							}
							st.pushUndo(cur.Data)
							ws.MutateActiveCanvas(func(d *core.CanvasData) {
								d.Strokes = []core.CanvasStroke{}
							}, true)
						}),
					},
				}
			},
		}

		aiBar := nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
			if !st.aiBarOpen.Get() {
				return nil
			}
			sizeBtns := make([]nsgocore.Node, 0, len(canvasAISizes))
				for _, sz := range canvasAISizes {
					sizeVal := sz
					label := "1:1"
					if sz == "1024x1536" {
						label = "2:3"
					} else if sz == "1536x1024" {
						label = "3:2"
					}
					sizeBtns = append(sizeBtns, nsgocore.View{
						TestID: "canvas-ai-size-" + sizeVal,
						Role:   nsgocore.RoleButton,
						OnPress: func(nsgocore.PressEvent) {
							st.aiSize.Set(sizeVal)
						},
						Style: nsgocore.Style{
							Height:         nsgocore.Pt(26),
							Padding:        nsgocore.Symmetric(0, 7),
							CornerRadius:   6,
							JustifyContent: nsgocore.JustifyCenter,
						},
						StyleFunc: func() nsgocore.Style {
							if st.aiSize.Get() == sizeVal {
								return nsgocore.Style{Background: colors.Accent().Faded(0.18)}
							}
							return nsgocore.Style{
								Background: nsgocore.Transparent,
								Hover:      &nsgocore.Style{Background: colors.Hover()},
							}
						},
						Children: []nsgocore.Node{
							nsgocore.Text{
								Content: label,
								Style:   nsgocore.Style{FontSize: 11, FontWeight: ui.Medium},
								StyleFunc: func() nsgocore.Style {
									if st.aiSize.Get() == sizeVal {
										return nsgocore.Style{Color: colors.Accent()}
									}
									return nsgocore.Style{Color: colors.Muted()}
								},
							},
						},
					})
				}

				return nsgocore.View{
					TestID: "canvas-ai-bar",
					Style: nsgocore.Style{
						Width:        nsgocore.Pt(560),
						MaxWidth:     nsgocore.Pct(92),
						Padding:      nsgocore.All(10),
						CornerRadius: 12,
						BorderWidth:  1,
						Gap:          8,
						Shadows: []nsgocore.BoxShadow{
							{Offset: nsgocore.Point{Y: 6}, Blur: 22, Color: ui.Black(0.18)},
						},
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{Background: colors.Surface(), BorderColor: colors.Border()}
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, JustifyContent: nsgocore.JustifySpaceBetween, Gap: 8},
							Children: []nsgocore.Node{
								nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
									modeText := tr.T("canvas.aiModeText")
									cur := ws.activeCanvas.Get()
									if selID := st.singleSelectedID(); selID != "" && cur != nil {
										if refNode, _, ok := findCanvasNode(cur.Data.Nodes, selID); ok && refNode.ItemID != "" {
											if len(nodeStrokes(cur.Data.Strokes, refNode.ID)) > 0 {
												modeText = tr.T("canvas.aiModeRefAnnotated")
											} else {
												modeText = tr.T("canvas.aiModeRef")
											}
										}
									}
									return nsgocore.View{
										Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 5},
										Children: []nsgocore.Node{
											icons.Node(icons.WandSparkles, 13, colors.Accent),
											ui.Text(modeText, 11.5, ui.Semibold, colors.Accent),
										},
									}
								}),
								nsgocore.View{
									Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 3},
									Children: append(sizeBtns,
										nsgocore.View{
											Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(14), Margin: nsgocore.Symmetric(0, 3)},
											StyleFunc: ui.Filled(colors.Border),
										},
										appui.GhostIconButton("canvas-ai-bar-close", icons.X, tr.T("common.close"), 24, func() {
											st.aiBarOpen.Set(false)
										}),
									),
								},
							},
						},
						nsgocore.View{
							Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
							Children: []nsgocore.Node{
								nsgocore.View{
									Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
									Children: []nsgocore.Node{
										appui.Input(appui.InputSpec{
											TestID:      "canvas-ai-prompt",
											Placeholder: tr.T("canvas.aiPromptPlaceholder"),
											Value:       st.aiPrompt.Get,
											OnChange:    st.aiPrompt.Set,
											OnSubmit: func(string) {
												st.triggerAIGenerate(ws, tr, "")
											},
										}),
									},
								},
								appui.PrimaryButton("canvas-ai-generate-btn", tr.T("canvas.aiGenerateBtn"), icons.Send, func() {
									st.triggerAIGenerate(ws, tr, "")
								}),
							},
						},
					},
				}
		})

		toolbar := nsgocore.View{
			TestID: "canvas-toolbar",
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Gap:          3,
				Padding:      nsgocore.Symmetric(5, 8),
				CornerRadius: 12,
				BorderWidth:  1,
				Shadows: []nsgocore.BoxShadow{
					{Offset: nsgocore.Point{Y: 6}, Blur: 20, Color: ui.Black(0.16)},
				},
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{Background: colors.Surface(), BorderColor: colors.Border()}
			},
			Children: []nsgocore.Node{
				toolBtn("canvas-tool-select", tr.T("canvas.toolSelect"), icons.Cursor, func() bool { return st.tool.Get() == canvasToolSelect }, func() { st.tool.Set(canvasToolSelect) }),
				toolBtn("canvas-tool-pan", tr.T("canvas.toolPan"), icons.Hand, func() bool { return st.tool.Get() == canvasToolPan }, func() { st.tool.Set(canvasToolPan) }),
				toolBtn("canvas-tool-brush", tr.T("canvas.toolBrush"), icons.Brush, func() bool { return st.tool.Get() == canvasToolBrush }, func() { st.tool.Set(canvasToolBrush) }),
				toolBtn("canvas-tool-eraser", tr.T("canvas.toolEraser"), icons.Eraser, func() bool { return st.tool.Get() == canvasToolEraser }, func() { st.tool.Set(canvasToolEraser) }),
				nsgocore.View{
					Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(18), Margin: nsgocore.Symmetric(0, 4)},
					StyleFunc: ui.Filled(colors.Border),
				},
				toolBtn("canvas-undo", tr.T("canvas.undo"), icons.Undo, nil, func() { st.undo(ws) }),
				toolBtn("canvas-redo", tr.T("canvas.redo"), icons.Redo, nil, func() { st.redo(ws) }),
				nsgocore.View{
					Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(18), Margin: nsgocore.Symmetric(0, 4)},
					StyleFunc: ui.Filled(colors.Border),
				},
				arrangePopover,
				nsgocore.View{
					Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(18), Margin: nsgocore.Symmetric(0, 4)},
					StyleFunc: ui.Filled(colors.Border),
				},
				toolBtn("canvas-zoom-out", tr.T("zoom.zoomOut"), icons.Minus, nil, func() {
					st.zoomAround(ws, st.viewportW*0.5, st.viewportH*0.5, 0.85)
				}),
				nsgocore.View{
					TestID: "canvas-zoom-reset",
					Role:   nsgocore.RoleButton,
					OnPress: func(nsgocore.PressEvent) {
						st.zoomAround(ws, st.viewportW*0.5, st.viewportH*0.5, 1.0/clampZoom(ws.activeCanvas.Get().Data.Camera.Zoom))
					},
					Style: nsgocore.Style{
						MinWidth:       nsgocore.Pt(44),
						Height:         nsgocore.Pt(28),
						CornerRadius:   6,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{
							Background: nsgocore.Transparent,
							Hover:      &nsgocore.Style{Background: colors.Hover()},
						}
					},
					Children: []nsgocore.Node{
						nsgocore.Text{
							ContentFunc: func() string {
								if ws.canvasRev != nil {
									_ = ws.canvasRev.Get()
								}
								cur := ws.activeCanvas.Get()
								if cur == nil {
									return "100%"
								}
								return fmt.Sprintf("%d%%", int(math.Round(clampZoom(cur.Data.Camera.Zoom)*100)))
							},
							Style:     nsgocore.Style{FontSize: 11.5, FontWeight: ui.Medium},
							StyleFunc: ui.Colored(colors.Text),
						},
					},
				},
				toolBtn("canvas-zoom-in", tr.T("zoom.zoomIn"), icons.Plus, nil, func() {
					st.zoomAround(ws, st.viewportW*0.5, st.viewportH*0.5, 1.18)
				}),
				toolBtn("canvas-fit", tr.T("canvas.fitView"), icons.Maximize, nil, func() {
					st.fitToView(ws)
				}),
				nsgocore.View{
					Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(18), Margin: nsgocore.Symmetric(0, 4)},
					StyleFunc: ui.Filled(colors.Border),
				},
				nsgocore.View{
					TestID: "canvas-picker-toggle",
					Label:  tr.T("canvas.pickerOpen"),
					Role:   nsgocore.RoleButton,
					OnPress: func(nsgocore.PressEvent) {
						picker.toggle(ws)
					},
					Style: nsgocore.Style{
						Height:       nsgocore.Pt(30),
						Padding:      nsgocore.Symmetric(0, 9),
						CornerRadius: 7,
						Direction:    nsgocore.Row,
						AlignItems:   nsgocore.AlignCenter,
						Gap:          5,
					},
					StyleFunc: func() nsgocore.Style {
						if picker.open.Get() {
							return nsgocore.Style{Background: colors.Accent().Faded(0.18)}
						}
						return nsgocore.Style{
							Background: nsgocore.Transparent,
							Hover:      &nsgocore.Style{Background: colors.Hover()},
						}
					},
					Children: []nsgocore.Node{
						icons.Node(icons.ImagePlus, 14, func() nsgocore.Color {
							if picker.open.Get() {
								return colors.Accent()
							}
							return colors.Text()
						}),
						nsgocore.Text{
							Content: tr.T("canvas.pickerOpen"),
							Style:   nsgocore.Style{FontSize: 12, FontWeight: ui.Medium},
							StyleFunc: func() nsgocore.Style {
								if picker.open.Get() {
									return nsgocore.Style{Color: colors.Accent()}
								}
								return nsgocore.Style{Color: colors.Text()}
							},
						},
					},
				},
				nsgocore.View{
					Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(18), Margin: nsgocore.Symmetric(0, 4)},
					StyleFunc: ui.Filled(colors.Border),
				},
				nsgocore.View{
					TestID: "canvas-ai-toggle",
					Role:   nsgocore.RoleButton,
					OnPress: func(nsgocore.PressEvent) {
						st.aiBarOpen.Set(!st.aiBarOpen.Get())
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
						if st.aiBarOpen.Get() {
							return nsgocore.Style{Background: colors.Accent()}
						}
						return nsgocore.Style{
							Background: colors.Accent().Faded(0.14),
							Hover:      &nsgocore.Style{Background: colors.Accent().Faded(0.24)},
						}
					},
					Children: []nsgocore.Node{
						icons.Node(icons.Sparkles, 14, func() nsgocore.Color {
							if st.aiBarOpen.Get() {
								return nsgocore.Color(0xFFFFFFFF)
							}
							return colors.Accent()
						}),
						nsgocore.Text{
							Content: tr.T("canvas.aiGenerate"),
							Style:   nsgocore.Style{FontSize: 12, FontWeight: ui.Semibold},
							StyleFunc: func() nsgocore.Style {
								if st.aiBarOpen.Get() {
									return nsgocore.Style{Color: nsgocore.Color(0xFFFFFFFF)}
								}
								return nsgocore.Style{Color: colors.Accent()}
							},
						},
					},
				},
			},
		}

		hudContainer := nsgocore.View{
			PointerEvents: nsgocore.PointerEventsBoxNone,
			Style: nsgocore.Style{
				Position:       nsgocore.Absolute,
				Left:           nsgocore.Pt(0),
				Right:          nsgocore.Pt(0),
				Bottom:         nsgocore.Pt(16),
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyEnd,
				Gap:            8,
			},
			Children: []nsgocore.Node{aiBar, brushSubbar, toolbar},
		}

		return nsgocore.View{
			TestID: "canvas-stage",
			Style:  ui.FillRest.Merge(nsgocore.Style{Overflow: nsgocore.Hidden}),
			StyleFunc: func() nsgocore.Style {
				if canvasDropOver.Get() {
					return nsgocore.Style{BorderWidth: 2, BorderColor: colors.Accent()}
				}
				return nsgocore.Style{BorderWidth: 0}
			},
			OnFileDragEnter: func() { canvasDropOver.Set(true) },
			OnFileDragLeave: func() { canvasDropOver.Set(false) },
			OnFileDrop:      handleCanvasFileDrop,
			Desktop: nsgocore.DesktopViewProps{
				DropValueTypes:   []string{appui.DragTypeItems},
				DropValueActions: nsgocore.DragActionMove | nsgocore.DragActionCopy | nsgocore.DragActionLink,
				OnValueDragEnter: func(ev nsgocore.ValueDropEvent) {
					canvasDropOver.Set(len(appui.DecodeItemDragEvent(ev)) > 0)
				},
				OnValueDragMove: func(ev nsgocore.ValueDropEvent) {
					canvasDropOver.Set(len(appui.DecodeItemDragEvent(ev)) > 0)
				},
				OnValueDragLeave: func(nsgocore.ValueDropEvent) { canvasDropOver.Set(false) },
				OnValueDrop:      handleCanvasItemDrop,
			},
			OnLayout: func(b nsgocore.Bounds) {
				if b.Size.Width > 0 && b.Size.Height > 0 {
					st.viewportW = float64(b.Size.Width)
					st.viewportH = float64(b.Size.Height)
				}
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					TestID: "canvas-surface",
					Style: nsgocore.Style{
						Position: nsgocore.Absolute,
						Left:     nsgocore.Pt(0),
						Top:      nsgocore.Pt(0),
						Right:    nsgocore.Pt(0),
						Bottom:   nsgocore.Pt(0),
					},
					OnWheel: func(ev nsgocore.WheelEvent) {
						cur := ws.activeCanvas.Get()
						if cur == nil {
							return
						}
						if ev.Modifiers.Control || ev.Modifiers.Platform || !ev.Touchpad {
							factor := math.Exp(-float64(ev.Delta.Y) * 0.008)
							st.zoomAround(ws, float64(ev.Position.X), float64(ev.Position.Y), factor)
							return
						}
						zoom := clampZoom(cur.Data.Camera.Zoom)
						ws.MutateActiveCanvas(func(d *core.CanvasData) {
							d.Camera.X += float64(ev.Delta.X) / zoom
							d.Camera.Y += float64(ev.Delta.Y) / zoom
						}, true)
					},
			OnMouseDown: func(ev nsgocore.MouseButtonEvent) {
				cur := ws.activeCanvas.Get()
				if cur == nil {
					return
				}
				if ev.Button == nsgocore.MouseButtonMiddle || (ev.Button == nsgocore.MouseButtonLeft && st.tool.Get() == canvasToolPan) {
					st.dragMode = "pan"
					st.dragStartMouse = ev.PagePosition
					st.dragStartCam = cur.Data.Camera
					return
				}
				if ev.Button != nsgocore.MouseButtonLeft {
					return
				}
				curTool := st.tool.Get()
				sx := float64(ev.Position.X)
				sy := float64(ev.Position.Y)
				cam := cur.Data.Camera
				zoom := clampZoom(cam.Zoom)
				wx := sx/zoom + cam.X
				wy := sy/zoom + cam.Y

				switch curTool {
				case canvasToolBrush:
					targetNodeID := ""
					pt := core.CanvasStrokePoint{X: wx, Y: wy}
					if st.brushTarget.Get() == brushTargetImage {
						targetID := st.singleSelectedID()
						if targetID == "" {
							for i := len(cur.Data.Nodes) - 1; i >= 0; i-- {
								nd := cur.Data.Nodes[i]
								if wx >= nd.X && wx <= nd.X+nd.W && wy >= nd.Y && wy <= nd.Y+nd.H {
									targetID = nd.ID
									st.selectedIDs.Set([]string{nd.ID})
									break
								}
							}
						}
						if targetID != "" {
							if nd, _, ok := findCanvasNode(cur.Data.Nodes, targetID); ok && nd.W > 0 && nd.H > 0 {
								targetNodeID = nd.ID
								pt = core.CanvasStrokePoint{
									X: max(0.0, min(1.0, (wx-nd.X)/nd.W)),
									Y: max(0.0, min(1.0, (wy-nd.Y)/nd.H)),
								}
							}
						}
					}
					st.dragMode = "brush"
					st.liveStroke.Set(&core.CanvasStroke{
						ID:           fmt.Sprintf("st_%d", time.Now().UnixNano()),
						Tool:         core.CanvasStrokeToolBrush,
						Color:        st.brushColor.Get(),
						Width:        st.brushWidth.Get(),
						Opacity:      1,
						TargetItemID: targetNodeID,
						Points:       []core.CanvasStrokePoint{pt},
						CreatedAt:    time.Now().UnixMilli(),
					})
				case canvasToolEraser:
					st.dragMode = "erase"
					st.eraseSnapshot = nil
					st.eraseChanged = false
					st.eraseAt(ws, sx, sy)
				case canvasToolSelect:
					if st.dragMode == "move" || st.dragMode == "resize" {
						return
					}
					if !ev.Modifiers.Shift {
						st.selectedIDs.Set(nil)
					}
					st.dragMode = "marquee"
					st.dragStartMouse = ev.Position
					st.marquee.Set(&canvasMarqueeRect{X0: sx, Y0: sy, X1: sx, Y1: sy})
				}
			},
			OnMouseMove: func(ev nsgocore.MouseEvent) {
				pt := ev.Position
				st.cursorPos.Set(&pt)
				if st.dragMode == "" {
					return
				}
				cur := ws.activeCanvas.Get()
				if cur == nil {
					return
				}
				cam := cur.Data.Camera
				zoom := clampZoom(cam.Zoom)
				dx := float64(ev.PagePosition.X - st.dragStartMouse.X)
				dy := float64(ev.PagePosition.Y - st.dragStartMouse.Y)

				switch st.dragMode {
				case "pan":
					ws.MutateActiveCanvas(func(d *core.CanvasData) {
						d.Camera.X = st.dragStartCam.X - dx/zoom
						d.Camera.Y = st.dragStartCam.Y - dy/zoom
					}, false)
				case "move":
					if !st.dragMoved && dx*dx+dy*dy > 4 && st.dragSnapshot != nil {
						st.pushUndo(*st.dragSnapshot)
						st.dragMoved = true
					}
					if st.dragMoved {
						ws.MutateActiveCanvas(func(d *core.CanvasData) {
							for i := range d.Nodes {
								if orig, ok := st.dragNodeOrigin[d.Nodes[i].ID]; ok {
									d.Nodes[i].X = math.Round(orig.X + dx/zoom)
									d.Nodes[i].Y = math.Round(orig.Y + dy/zoom)
								}
							}
						}, false)
					}
				case "resize":
					if !st.dragMoved && dx*dx+dy*dy > 4 && st.dragSnapshot != nil {
						st.pushUndo(*st.dragSnapshot)
						st.dragMoved = true
					}
					newW := max(80.0, st.dragStartW+dx/zoom)
					newH := max(60.0, math.Round(newW/max(0.1, st.dragAspect)))
					ws.MutateActiveCanvas(func(d *core.CanvasData) {
						for i := range d.Nodes {
							if d.Nodes[i].ID == st.dragNodeID {
								d.Nodes[i].W = math.Round(newW)
								d.Nodes[i].H = newH
								break
							}
						}
					}, false)
				case "brush":
					live := st.liveStroke.Get()
					if live == nil {
						return
					}
					sx := float64(ev.Position.X)
					sy := float64(ev.Position.Y)
					wx := sx/zoom + cam.X
					wy := sy/zoom + cam.Y
					var np core.CanvasStrokePoint
					if live.TargetItemID == "" {
						np = core.CanvasStrokePoint{X: wx, Y: wy}
					} else if nd, _, ok := findCanvasNode(cur.Data.Nodes, live.TargetItemID); ok && nd.W > 0 && nd.H > 0 {
						np = core.CanvasStrokePoint{
							X: max(0.0, min(1.0, (wx-nd.X)/nd.W)),
							Y: max(0.0, min(1.0, (wy-nd.Y)/nd.H)),
						}
					} else {
						return
					}
					if n := len(live.Points); n > 0 {
						last := live.Points[n-1]
						if live.TargetItemID == "" && math.Hypot(np.X-last.X, np.Y-last.Y) < 1.5/zoom {
							return
						}
						if live.TargetItemID != "" && math.Hypot(np.X-last.X, np.Y-last.Y) < 0.004 {
							return
						}
					}
					cp := *live
					cp.Points = append(slices.Clone(live.Points), np)
					st.liveStroke.Set(&cp)
				case "erase":
					st.eraseAt(ws, float64(ev.Position.X), float64(ev.Position.Y))
				case "marquee":
					mr := st.marquee.Get()
					if mr == nil {
						return
					}
					cp := *mr
					cp.X1 = float64(ev.Position.X)
					cp.Y1 = float64(ev.Position.Y)
					st.marquee.Set(&cp)
				}
			},
			OnMouseLeave: func(nsgocore.MouseEvent) {
				st.cursorPos.Set(nil)
			},
			OnMouseUp: func(nsgocore.MouseButtonEvent) {
				mode := st.dragMode
				st.dragMode = ""
				cur := ws.activeCanvas.Get()
				switch mode {
				case "pan":
					if cur != nil {
						ws.ScheduleSaveCanvas(cur.ID, cur.Data)
					}
				case "move", "resize":
					if cur != nil && st.dragMoved {
						ws.ScheduleSaveCanvas(cur.ID, cur.Data)
					}
					st.dragSnapshot = nil
					st.dragMoved = false
				case "brush":
					live := st.liveStroke.Get()
					st.liveStroke.Set(nil)
					if live != nil && cur != nil && len(live.Points) > 0 {
						st.pushUndo(cur.Data)
						finished := *live
						ws.MutateActiveCanvas(func(d *core.CanvasData) {
							d.Strokes = append(d.Strokes, finished)
						}, true)
					}
				case "erase":
					if st.eraseChanged && st.eraseSnapshot != nil {
						st.pushUndo(*st.eraseSnapshot)
					}
					st.eraseSnapshot = nil
					st.eraseChanged = false
				case "marquee":
					mr := st.marquee.Get()
					st.marquee.Set(nil)
					if mr != nil && cur != nil {
						cam := cur.Data.Camera
						zoom := clampZoom(cam.Zoom)
						x0 := min(mr.X0, mr.X1)/zoom + cam.X
						y0 := min(mr.Y0, mr.Y1)/zoom + cam.Y
						x1 := max(mr.X0, mr.X1)/zoom + cam.X
						y1 := max(mr.Y0, mr.Y1)/zoom + cam.Y
						if x1-x0 > 4 || y1-y0 > 4 {
							var hits []string
							for _, nd := range cur.Data.Nodes {
								if nd.X+nd.W >= x0 && nd.X <= x1 && nd.Y+nd.H >= y0 && nd.Y <= y1 {
									hits = append(hits, nd.ID)
								}
							}
							st.selectedIDs.Set(hits)
						}
					}
				}
			},
			Children: []nsgocore.Node{
				gridLayer,
				nodesLayer,
				strokeLayer,
				emptyHint,
			},
				},
				renderCanvasAssetPicker(cx, host, ws, picker, tr),
				hudContainer,
			},
		}
	})
}
