package gallery

import (
	"cmp"
	"math"
	"slices"

	"github.com/owocc/bowerbird/shared/uikit"
)

const (
	cardGeomStiffness = 280.0
	cardGeomDamping   = 28.0
	cardMicroStiff    = 340.0
	cardMicroDamp     = 30.0

	freeformBaseHeight = 220.0
	freeformGap        = 56.0
	freeformSpreadGap  = 96.0
	freeformCompactGap = 18.0

	virtualVerticalThreshold = 512
	virtualNodeSoftCap       = 512
	virtualFreePoolCap       = 256
)

type springVal struct {
	pos    float64
	vel    float64
	target float64
}

func (s *springVal) snap(v float64) {
	s.pos = v
	s.vel = 0
	s.target = v
}

func (s *springVal) step(dt, stiffness, damping, eps float64) bool {
	if math.Abs(s.pos-s.target) <= eps && math.Abs(s.vel) <= eps*10 {
		s.pos = s.target
		s.vel = 0
		return false
	}
	steps := 1
	if dt > 1.0/60.0 {
		steps = int(math.Ceil(dt * 60.0))
		if steps > 4 {
			steps = 4
		}
	}
	h := dt / float64(steps)
	for range steps {
		force := -stiffness*(s.pos-s.target) - damping*s.vel
		s.vel += force * h
		s.pos += s.vel * h
	}
	if math.Abs(s.pos-s.target) <= eps && math.Abs(s.vel) <= eps*10 {
		s.pos = s.target
		s.vel = 0
		return false
	}
	return true
}

type cardSceneNode struct {
	id     string
	index  int
	zOrder int

	x         springVal
	y         springVal
	w         springVal
	h         springVal
	alpha     springVal
	dropScale springVal
	hoverLift springVal
	texAlpha    float64
	settled     bool
	inAnim      bool
	layoutEpoch uint64
	atlasGen    uint64
	atlasLoSlot int32
	atlasHiSlot int32

	fullH float64

	imgPath      string
	hasThumbnail bool
	hasDomColor  bool
	domChecked   bool
	domR         float32
	domG         float32
	domB         float32
	imgRatio     float32
	metaRev      int
	variantCount int
	collagePaths [3]string
	collageCount int
	rating       int
	name         string
	ext          string
	mediaKind    string

	hovered  bool
	selected bool
	dropOver bool
	dragging bool
}

func (n *cardSceneNode) hitRect() worldRect {
	return worldRect{
		x: float32(n.x.target),
		y: float32(n.y.target),
		w: float32(n.w.target),
		h: float32(max(n.h.target, n.fullH)),
	}
}

type dragItemStart struct {
	node   *cardSceneNode
	x      float64
	y      float64
	zOrder int
}

type sceneSyncParams struct {
	mode             string
	plan             planState
	itemCount        int
	idAt             func(int) string
	dimsAt           func(int) (int, int)
	freeformScope    string
	savedFreeform    map[string]CanvasPoint
	animate          bool
	canvasHeaderH    float64
	hasVisibleBounds bool
	visMinX          float64
	visMinY          float64
	visMaxX          float64
	visMaxY          float64
	sameDataset      bool
	camDeltaY        float64
}

type scoredNodeIdx struct {
	idx  int
	dist float64
}

type sceneEngine struct {
	mode            string
	freeformScope   string
	nodes           []*cardSceneNode
	byID            map[string]*cardSceneNode
	animating       []*cardSceneNode
	exiting         []*cardSceneNode
	spatial         spatialGrid
	freeformPos     map[string]CanvasPoint
	freeformNextZ   int
	layoutEpoch     uint64
	zOrderRev       uint64
	selectionRev    uint64
	verticalPlan    planState
	verticalHeaderH float64
	dimsAt          func(int) (int, int)

	virtualVertical bool
	virtualCount    int
	virtualFirstID  string
	virtualLastID   string
	idAt            func(int) string
	activeNodes     map[int]*cardSceneNode
	freePool        []*cardSceneNode

	hoveredID   string
	selectedSet map[string]bool
	dropID      string
	dragStarts  []dragItemStart
	dragging    bool

	rectsScratch      []worldRect
	scoredScratch     []scoredNodeIdx
	closestScratch    []int
	unhydratedScratch []int
}

func newSceneEngine() *sceneEngine {
	return &sceneEngine{
		mode:        ModeJustified,
		byID:        make(map[string]*cardSceneNode, 128),
		spatial:     newSpatialGrid(),
		freeformPos: make(map[string]CanvasPoint, 128),
		selectedSet: make(map[string]bool, 32),
	}
}

func (e *sceneEngine) Reset() {
	if e == nil {
		return
	}
	e.freeformScope = ""
	e.nodes = nil
	e.byID = nil
	e.animating = nil
	e.exiting = nil
	e.spatial = spatialGrid{}
	e.freeformPos = nil
	e.verticalPlan = planState{}
	e.dimsAt = nil
	e.virtualVertical = false
	e.virtualCount = 0
	e.virtualFirstID = ""
	e.virtualLastID = ""
	e.idAt = nil
	e.activeNodes = nil
	e.freePool = nil
	e.hoveredID = ""
	e.selectedSet = nil
	e.dropID = ""
	e.dragStarts = nil
	e.dragging = false
	e.rectsScratch = nil
	e.scoredScratch = nil
	e.closestScratch = nil
	e.unhydratedScratch = nil
}

func (e *sceneEngine) NodeCount() int {
	if e == nil {
		return 0
	}
	if e.virtualVertical {
		return e.virtualCount
	}
	return len(e.nodes)
}

func (e *sceneEngine) NodeAt(idx int) *cardSceneNode {
	if e == nil || idx < 0 {
		return nil
	}
	if e.virtualVertical {
		if idx >= e.virtualCount {
			return nil
		}
		return e.activeNodes[idx]
	}
	if idx >= len(e.nodes) {
		return nil
	}
	return e.nodes[idx]
}

func (e *sceneEngine) IDAt(idx int) string {
	if e == nil || idx < 0 {
		return ""
	}
	if e.virtualVertical {
		if idx >= e.virtualCount {
			return ""
		}
		if n := e.activeNodes[idx]; n != nil {
			return n.id
		}
		if e.idAt != nil {
			return e.idAt(idx)
		}
		return ""
	}
	if idx >= len(e.nodes) || e.nodes[idx] == nil {
		return ""
	}
	return e.nodes[idx].id
}

func (e *sceneEngine) acquireVirtualNode() *cardSceneNode {
	if n := len(e.freePool); n > 0 {
		node := e.freePool[n-1]
		e.freePool[n-1] = nil
		e.freePool = e.freePool[:n-1]
		return node
	}
	return &cardSceneNode{}
}

func (e *sceneEngine) releaseVirtualNode(n *cardSceneNode) {
	if n == nil {
		return
	}
	*n = cardSceneNode{}
	if len(e.freePool) < virtualFreePoolCap {
		e.freePool = append(e.freePool, n)
	}
}

func (e *sceneEngine) materializeVerticalNode(idx int) *cardSceneNode {
	if !e.virtualVertical {
		if idx >= 0 && idx < len(e.nodes) {
			n := e.nodes[idx]
			e.ensureNodeGeometry(n)
			return n
		}
		return nil
	}
	if idx < 0 || idx >= e.virtualCount || e.idAt == nil {
		return nil
	}
	if n := e.activeNodes[idx]; n != nil {
		e.ensureNodeGeometry(n)
		return n
	}
	id := e.idAt(idx)
	if id == "" {
		return nil
	}
	n := e.acquireVirtualNode()
	*n = cardSceneNode{
		id:          id,
		index:       idx,
		zOrder:      idx,
		metaRev:     -1,
		atlasLoSlot: -1,
		atlasHiSlot: -1,
		selected:    e.selectedSet[id],
		hovered:     e.hoveredID == id,
		dropOver:    e.dropID == id,
		alpha:       springVal{pos: 1, target: 1},
		dropScale:   springVal{pos: 1, target: 1},
		hoverLift:   springVal{pos: 0, target: 0},
		settled:     true,
	}
	e.ensureNodeGeometry(n)
	if e.activeNodes == nil {
		e.activeNodes = make(map[int]*cardSceneNode, 256)
	}
	if e.byID == nil {
		e.byID = make(map[string]*cardSceneNode, 256)
	}
	e.activeNodes[idx] = n
	e.byID[id] = n
	return n
}

func (e *sceneEngine) pruneVirtualNodes(keepFirst, keepLast int) {
	if !e.virtualVertical || len(e.activeNodes) <= virtualNodeSoftCap {
		return
	}
	lo := keepFirst - 64
	hi := keepLast + 64
	for idx, n := range e.activeNodes {
		if idx >= lo && idx < hi {
			continue
		}
		if n == nil {
			delete(e.activeNodes, idx)
			continue
		}
		if n.inAnim || n.hovered || n.dropOver {
			continue
		}
		delete(e.activeNodes, idx)
		delete(e.byID, n.id)
		e.releaseVirtualNode(n)
	}
}

func freeformCardWidth(ratio float32) float64 {
	w := math.Round(freeformBaseHeight * float64(ratio))
	if w < 64 {
		w = 64
	}
	return w
}

func computeFreeformLayout(ids []string, widths []float64, mode string, anchorX, anchorY float64, centerY bool) map[string]CanvasPoint {
	n := len(ids)
	if n == 0 {
		return nil
	}
	out := make(map[string]CanvasPoint, n)
	if mode == FreeformArrangeGrid {
		cols := max(1, int(math.Ceil(math.Sqrt(float64(n)*1.25))))
		var colW float64
		for _, w := range widths {
			if w > colW {
				colW = w
			}
		}
		gap := freeformGap
		rowH := freeformBaseHeight
		rows := (n + cols - 1) / cols
		totalW := float64(cols)*colW + float64(cols-1)*gap
		totalH := float64(rows)*rowH + float64(rows-1)*gap
		startX := anchorX - totalW*0.5
		startY := anchorY
		if centerY {
			startY = anchorY - totalH*0.5
		}
		for i, id := range ids {
			r := i / cols
			c := i % cols
			x := startX + float64(c)*(colW+gap) + (colW-widths[i])*0.5
			y := startY + float64(r)*(rowH+gap)
			out[id] = CanvasPoint{X: math.Round(x), Y: math.Round(y)}
		}
		return out
	}

	var gap, wrapScale, minWrapW float64
	switch mode {
	case FreeformArrangeSpread:
		gap = freeformSpreadGap
		wrapScale = 440.0
		minWrapW = 1600.0
	case FreeformArrangeCompact:
		gap = freeformCompactGap
		wrapScale = 300.0
		minWrapW = 1200.0
	default:
		gap = freeformGap
		wrapScale = 380.0
		minWrapW = 1360.0
	}
	wrapW := max(minWrapW, math.Sqrt(float64(n))*wrapScale)

	type rowSpan struct {
		start int
		end   int
		width float64
	}
	var rows []rowSpan
	rowStart := 0
	curW := 0.0
	for i := range n {
		w := widths[i]
		if curW > 0 && curW+gap+w > wrapW {
			rows = append(rows, rowSpan{start: rowStart, end: i, width: curW})
			rowStart = i
			curW = w
		} else {
			if curW > 0 {
				curW += gap
			}
			curW += w
		}
	}
	rows = append(rows, rowSpan{start: rowStart, end: n, width: curW})

	totalH := float64(len(rows))*freeformBaseHeight + float64(len(rows)-1)*gap
	startY := anchorY
	if centerY {
		startY = anchorY - totalH*0.5
	}
	for r, row := range rows {
		x := anchorX - row.width*0.5
		y := startY + float64(r)*(freeformBaseHeight+gap)
		for i := row.start; i < row.end; i++ {
			out[ids[i]] = CanvasPoint{X: math.Round(x), Y: math.Round(y)}
			x += widths[i] + gap
		}
	}
	return out
}

func (e *sceneEngine) ensureFreeformLayout(itemCount int, idAt func(int) string, dimsAt func(int) (int, int), saved map[string]CanvasPoint) {
	if itemCount <= 0 || idAt == nil {
		return
	}
	for id, pt := range saved {
		e.freeformPos[id] = pt
	}
	var (
		unsavedIDs    []string
		unsavedWidths []float64
		hasExisting   bool
		exMinX        = math.MaxFloat64
		exMaxX        = -math.MaxFloat64
		exMaxY        = -math.MaxFloat64
	)
	for i := range itemCount {
		id := idAt(i)
		if id == "" {
			continue
		}
		var w, h int
		if dimsAt != nil {
			w, h = dimsAt(i)
		}
		cardW := freeformCardWidth(uikit.ItemAspectRatio(w, h))
		if pt, ok := e.freeformPos[id]; ok {
			hasExisting = true
			if pt.X < exMinX {
				exMinX = pt.X
			}
			if pt.X+cardW > exMaxX {
				exMaxX = pt.X + cardW
			}
			if pt.Y+freeformBaseHeight > exMaxY {
				exMaxY = pt.Y + freeformBaseHeight
			}
			continue
		}
		unsavedIDs = append(unsavedIDs, id)
		unsavedWidths = append(unsavedWidths, cardW)
	}
	if len(unsavedIDs) == 0 {
		return
	}
	var placed map[string]CanvasPoint
	if !hasExisting {
		placed = computeFreeformLayout(unsavedIDs, unsavedWidths, FreeformArrangeRows, 0, 0, true)
	} else {
		anchorX := (exMinX + exMaxX) * 0.5
		anchorY := exMaxY + freeformGap*2
		placed = computeFreeformLayout(unsavedIDs, unsavedWidths, FreeformArrangeRows, anchorX, anchorY, false)
	}
	for id, pt := range placed {
		e.freeformPos[id] = pt
	}
}

func (e *sceneEngine) enqueueAnim(n *cardSceneNode) {
	if n == nil {
		return
	}
	n.settled = false
	if !n.inAnim {
		n.inAnim = true
		e.animating = append(e.animating, n)
	}
}

func rectsOverlapBounds(x, y, w, h, minX, minY, maxX, maxY float64) bool {
	return !(x+w < minX || x > maxX || y+h < minY || y > maxY)
}

func (e *sceneEngine) useVerticalIndex() bool {
	count := e.NodeCount()
	return e.mode != ModeFreeform && count > 0 && e.verticalPlan.plan.SlotCount() == count
}

func (e *sceneEngine) ensureNodeGeometry(n *cardSceneNode) {
	if n == nil || e.mode == ModeFreeform || n.layoutEpoch == e.layoutEpoch {
		return
	}
	if n.imgRatio <= 0 {
		if e.dimsAt != nil {
			w, h := e.dimsAt(n.index)
			n.imgRatio = uikit.ItemAspectRatio(w, h)
		} else {
			n.imgRatio = 1.0
		}
	}
	if n.index >= 0 && n.index < e.verticalPlan.plan.SlotCount() {
		s := e.verticalPlan.plan.SlotAt(n.index)
		n.x.snap(float64(e.verticalPlan.padX + s.X))
		n.y.snap(e.verticalHeaderH + float64(e.verticalPlan.padY+s.Y))
		n.w.snap(float64(s.W))
		n.h.snap(float64(s.H))
		n.fullH = float64(s.FullH)
		n.alpha.snap(1)
		n.settled = true
		n.inAnim = false
	}
	n.layoutEpoch = e.layoutEpoch
}

func (e *sceneEngine) QueryWorldRect(minX, minY, maxX, maxY float32, dst []int) []int {
	if e.useVerticalIndex() {
		topY := float32(max(0.0, float64(minY)-e.verticalHeaderH-float64(e.verticalPlan.padY)))
		botY := float32(max(0.0, float64(maxY)-e.verticalHeaderH-float64(e.verticalPlan.padY)))
		first, last, ok := e.verticalPlan.plan.VisibleSlotRange(topY, botY)
		if !ok {
			return dst
		}
		if e.virtualVertical {
			padX := e.verticalPlan.padX
			for i := first; i < last; i++ {
				s := e.verticalPlan.plan.SlotAt(i)
				sx := padX + s.X
				if sx+s.W < minX || sx > maxX {
					continue
				}
				dst = append(dst, i)
			}
			return dst
		}
		for i := first; i < last; i++ {
			n := e.nodes[i]
			e.ensureNodeGeometry(n)
			if float32(n.x.target)+float32(n.w.target) < minX || float32(n.x.target) > maxX {
				continue
			}
			dst = append(dst, i)
		}
		return dst
	}
	return e.spatial.QueryRect(minX, minY, maxX, maxY, dst)
}

func (e *sceneEngine) syncVirtualVerticalLayout(p sceneSyncParams) bool {
	firstID := p.idAt(0)
	lastID := p.idAt(p.itemCount - 1)
	canFastVirtual := e.virtualVertical &&
		e.useVerticalIndex() &&
		p.sameDataset &&
		e.virtualCount == p.itemCount &&
		e.virtualFirstID == firstID &&
		e.virtualLastID == lastID

	if canFastVirtual {
		oldPlan := e.verticalPlan
		oldHeaderH := e.verticalHeaderH
		prevEpoch := e.layoutEpoch
		e.mode = p.mode
		e.verticalPlan = p.plan
		e.verticalHeaderH = p.canvasHeaderH
		e.idAt = p.idAt
		e.layoutEpoch++
		epoch := e.layoutEpoch
		clear(e.animating)
		e.animating = e.animating[:0]
		e.exiting = nil

		oldFirst, oldLast := 0, min(p.itemCount, 256)
		newFirst, newLast := 0, min(p.itemCount, 256)
		if p.hasVisibleBounds {
			oldTop := float32(max(0.0, p.visMinY-p.camDeltaY-oldHeaderH-float64(oldPlan.padY)))
			oldBot := float32(max(0.0, p.visMaxY-p.camDeltaY-oldHeaderH-float64(oldPlan.padY)))
			var okOld bool
			oldFirst, oldLast, okOld = oldPlan.plan.VisibleSlotRange(oldTop, oldBot)
			if !okOld {
				oldFirst, oldLast = 0, 0
			}
			newTop := float32(max(0.0, p.visMinY-p.canvasHeaderH-float64(p.plan.padY)))
			newBot := float32(max(0.0, p.visMaxY-p.canvasHeaderH-float64(p.plan.padY)))
			var okNew bool
			newFirst, newLast, okNew = p.plan.plan.VisibleSlotRange(newTop, newBot)
			if !okNew {
				newFirst, newLast = 0, 0
			}
		}

		for i := newFirst; i < newLast; i++ {
			n := e.materializeVerticalNode(i)
			if n == nil {
				continue
			}
			s := p.plan.plan.SlotAt(i)
			tx := float64(p.plan.padX + s.X)
			ty := p.canvasHeaderH + float64(p.plan.padY+s.Y)
			tw := float64(s.W)
			th := float64(s.H)
			fullH := float64(s.FullH)
			wasVis := i >= oldFirst && i < oldLast

			n.zOrder = i
			n.fullH = fullH
			n.selected = e.selectedSet[n.id]
			n.hovered = e.hoveredID == n.id
			n.dropOver = e.dropID == n.id
			n.inAnim = false

			if p.animate && wasVis {
				if n.layoutEpoch != prevEpoch && i < oldPlan.plan.SlotCount() {
					os := oldPlan.plan.SlotAt(i)
					n.x.snap(float64(oldPlan.padX + os.X))
					n.y.snap(oldHeaderH + float64(oldPlan.padY+os.Y))
					n.w.snap(float64(os.W))
					n.h.snap(float64(os.H))
				}
				n.y.pos += p.camDeltaY
				n.x.target = tx
				n.y.target = ty
				n.w.target = tw
				n.h.target = th
				n.alpha.target = 1
				n.layoutEpoch = epoch
				e.enqueueAnim(n)
			} else if p.animate && !wasVis {
				n.x.snap(tx)
				n.y.snap(ty)
				n.w.snap(tw)
				n.h.snap(th)
				n.alpha.pos = 0
				n.alpha.vel = 0
				n.alpha.target = 1
				n.layoutEpoch = epoch
				e.enqueueAnim(n)
			} else {
				n.x.snap(tx)
				n.y.snap(ty)
				n.w.snap(tw)
				n.h.snap(th)
				n.alpha.snap(1)
				n.settled = true
				n.layoutEpoch = epoch
			}
		}
		e.pruneVirtualNodes(newFirst, newLast)
		return false
	}

	prevCount := e.NodeCount()
	prevFirst := e.virtualFirstID
	if !e.virtualVertical && len(e.nodes) > 0 && e.nodes[0] != nil {
		prevFirst = e.nodes[0].id
	}
	datasetSwitched := prevCount == 0 || !p.sameDataset || prevFirst != firstID

	for idx, n := range e.activeNodes {
		delete(e.activeNodes, idx)
		e.releaseVirtualNode(n)
	}
	if len(e.activeNodes) > 512 || e.activeNodes == nil {
		e.activeNodes = make(map[int]*cardSceneNode, 256)
	}
	e.byID = make(map[string]*cardSceneNode, 256)
	e.nodes = nil
	e.freeformPos = nil
	e.freeformNextZ = 0
	e.freeformScope = p.freeformScope
	e.rectsScratch = nil
	e.spatial.Rebuild(nil)
	clear(e.animating)
	e.animating = e.animating[:0]
	e.exiting = nil

	e.virtualVertical = true
	e.virtualCount = p.itemCount
	e.virtualFirstID = firstID
	e.virtualLastID = lastID
	e.idAt = p.idAt
	e.mode = p.mode
	e.verticalPlan = p.plan
	e.verticalHeaderH = p.canvasHeaderH
	e.layoutEpoch++
	e.zOrderRev++

	visFirst, visLast := 0, min(p.itemCount, 128)
	if p.hasVisibleBounds {
		topY := float32(max(0.0, p.visMinY-p.canvasHeaderH-float64(p.plan.padY)))
		botY := float32(max(0.0, p.visMaxY-p.canvasHeaderH-float64(p.plan.padY)))
		var okVis bool
		visFirst, visLast, okVis = p.plan.plan.VisibleSlotRange(topY, botY)
		if !okVis {
			visFirst, visLast = 0, 0
		}
	}
	for i := visFirst; i < visLast; i++ {
		n := e.materializeVerticalNode(i)
		if n != nil && p.animate && prevCount > 0 && datasetSwitched {
			n.alpha.pos = 0
			n.alpha.vel = 0
			n.alpha.target = 1
			e.enqueueAnim(n)
		}
	}
	return datasetSwitched
}

func (e *sceneEngine) SyncLayout(p sceneSyncParams) (datasetSwitched bool) {
	e.dimsAt = p.dimsAt
	if p.mode != ModeFreeform && p.itemCount > virtualVerticalThreshold && p.plan.plan.SlotCount() == p.itemCount && p.idAt != nil {
		return e.syncVirtualVerticalLayout(p)
	}
	if e.virtualVertical {
		e.virtualVertical = false
		e.virtualCount = 0
		e.virtualFirstID = ""
		e.virtualLastID = ""
		e.idAt = nil
		e.activeNodes = nil
		e.freePool = nil
		e.byID = make(map[string]*cardSceneNode, max(128, p.itemCount))
	}
	canFastVertical := p.mode != ModeFreeform &&
		e.useVerticalIndex() &&
		p.sameDataset &&
		p.itemCount > 0 &&
		len(e.nodes) == p.itemCount &&
		p.plan.plan.SlotCount() == p.itemCount &&
		(p.idAt == nil || (e.nodes[0].id == p.idAt(0) && e.nodes[p.itemCount-1].id == p.idAt(p.itemCount-1)))
	if canFastVertical {
		oldPlan := e.verticalPlan
		oldHeaderH := e.verticalHeaderH
		prevEpoch := e.layoutEpoch
		e.mode = p.mode
		e.verticalPlan = p.plan
		e.verticalHeaderH = p.canvasHeaderH
		e.layoutEpoch++
		epoch := e.layoutEpoch
		clear(e.animating)
		e.animating = e.animating[:0]
		e.exiting = nil

		oldFirst, oldLast := 0, p.itemCount
		newFirst, newLast := 0, p.itemCount
		if p.hasVisibleBounds {
			oldTop := float32(max(0.0, p.visMinY-p.camDeltaY-oldHeaderH-float64(oldPlan.padY)))
			oldBot := float32(max(0.0, p.visMaxY-p.camDeltaY-oldHeaderH-float64(oldPlan.padY)))
			var okOld bool
			oldFirst, oldLast, okOld = oldPlan.plan.VisibleSlotRange(oldTop, oldBot)
			if !okOld {
				oldFirst, oldLast = 0, 0
			}
			newTop := float32(max(0.0, p.visMinY-p.canvasHeaderH-float64(p.plan.padY)))
			newBot := float32(max(0.0, p.visMaxY-p.canvasHeaderH-float64(p.plan.padY)))
			var okNew bool
			newFirst, newLast, okNew = p.plan.plan.VisibleSlotRange(newTop, newBot)
			if !okNew {
				newFirst, newLast = 0, 0
			}
		}

		for i := oldFirst; i < oldLast; i++ {
			if i < newFirst || i >= newLast {
				e.ensureNodeGeometry(e.nodes[i])
			}
		}
		for i := newFirst; i < newLast; i++ {
			n := e.nodes[i]
			s := p.plan.plan.SlotAt(i)
			tx := float64(p.plan.padX + s.X)
			ty := p.canvasHeaderH + float64(p.plan.padY+s.Y)
			tw := float64(s.W)
			th := float64(s.H)
			fullH := float64(s.FullH)
			wasVis := i >= oldFirst && i < oldLast

			n.zOrder = i
			n.fullH = fullH
			n.selected = e.selectedSet[n.id]
			n.hovered = e.hoveredID == n.id
			n.dropOver = e.dropID == n.id
			n.inAnim = false

			if p.animate && wasVis {
				if n.layoutEpoch != prevEpoch && i < oldPlan.plan.SlotCount() {
					os := oldPlan.plan.SlotAt(i)
					n.x.snap(float64(oldPlan.padX + os.X))
					n.y.snap(oldHeaderH + float64(oldPlan.padY+os.Y))
					n.w.snap(float64(os.W))
					n.h.snap(float64(os.H))
				}
				n.y.pos += p.camDeltaY
				n.x.target = tx
				n.y.target = ty
				n.w.target = tw
				n.h.target = th
				n.alpha.target = 1
				n.layoutEpoch = epoch
				e.enqueueAnim(n)
			} else if p.animate && !wasVis {
				n.x.snap(tx)
				n.y.snap(ty)
				n.w.snap(tw)
				n.h.snap(th)
				n.alpha.pos = 0
				n.alpha.vel = 0
				n.alpha.target = 1
				n.layoutEpoch = epoch
				e.enqueueAnim(n)
			} else {
				n.x.snap(tx)
				n.y.snap(ty)
				n.w.snap(tw)
				n.h.snap(th)
				n.alpha.snap(1)
				n.settled = true
				n.layoutEpoch = epoch
			}
		}
		return false
	}

	e.mode = p.mode
	e.layoutEpoch++
	e.zOrderRev++
	epoch := e.layoutEpoch
	if p.mode != ModeFreeform {
		e.verticalPlan = p.plan
		e.verticalHeaderH = p.canvasHeaderH
	} else {
		e.verticalPlan = planState{}
		e.verticalHeaderH = 0
	}
	scopeChanged := p.freeformScope != e.freeformScope
	if p.mode != ModeFreeform {
		e.freeformPos = nil
		e.freeformNextZ = 0
		e.freeformScope = p.freeformScope
		e.rectsScratch = nil
		e.spatial.Rebuild(nil)
	} else if scopeChanged {
		if len(e.freeformPos) > 1024 || p.itemCount*4 < len(e.freeformPos) {
			e.freeformPos = make(map[string]CanvasPoint, max(p.itemCount, len(p.savedFreeform)))
		} else {
			clear(e.freeformPos)
		}
		e.freeformNextZ = 0
		e.freeformScope = p.freeformScope
	} else if e.freeformPos == nil {
		e.freeformPos = make(map[string]CanvasPoint, max(p.itemCount, len(p.savedFreeform)))
	}
	prevByID := e.byID
	prevCount := len(prevByID)

	var nextNodes []*cardSceneNode
	var nextByID map[string]*cardSceneNode
	if p.itemCount > 0 {
		nextNodes = make([]*cardSceneNode, 0, p.itemCount)
		nextByID = make(map[string]*cardSceneNode, p.itemCount)
	}
	clear(e.animating)
	e.animating = e.animating[:0]
	if p.itemCount == 0 || p.mode != ModeFreeform {
		e.rectsScratch = nil
	} else if cap(e.rectsScratch) < p.itemCount || cap(e.rectsScratch) > max(4096, p.itemCount*4) {
		e.rectsScratch = make([]worldRect, p.itemCount)
	}
	rects := e.rectsScratch[:0]

	overlap := 0
	minCount := min(prevCount, p.itemCount)
	overlapThreshold := int(math.Ceil(float64(minCount) * 0.20))
	for i := range p.itemCount {
		if p.idAt == nil {
			break
		}
		id := p.idAt(i)
		if id == "" {
			continue
		}
		if _, ok := prevByID[id]; ok {
			overlap++
			if minCount > 0 && overlap >= overlapThreshold {
				break
			}
		}
	}
	datasetSwitched = prevCount == 0 || (minCount > 0 && overlap < overlapThreshold) || (p.mode == ModeFreeform && scopeChanged)

	if p.mode == ModeFreeform {
		if datasetSwitched && !scopeChanged {
			if len(e.freeformPos) > 1024 || p.itemCount*4 < len(e.freeformPos) {
				e.freeformPos = make(map[string]CanvasPoint, max(p.itemCount, len(p.savedFreeform)))
			} else {
				clear(e.freeformPos)
			}
			e.freeformNextZ = 0
		}
		e.ensureFreeformLayout(p.itemCount, p.idAt, p.dimsAt, p.savedFreeform)
	}

	var seen map[string]struct{}
	if !datasetSwitched && p.animate {
		seen = make(map[string]struct{}, p.itemCount)
	}
	lazyVertical := p.mode != ModeFreeform && p.hasVisibleBounds && p.plan.plan.SlotCount() == p.itemCount
	visFirst, visLast := 0, p.itemCount
	if lazyVertical {
		topY := float32(max(0.0, p.visMinY-p.canvasHeaderH-float64(p.plan.padY)))
		botY := float32(max(0.0, p.visMaxY-p.canvasHeaderH-float64(p.plan.padY)))
		var okVis bool
		visFirst, visLast, okVis = p.plan.plan.VisibleSlotRange(topY, botY)
		if !okVis {
			visFirst, visLast = 0, 0
		}
	}
	shrinkSlab := prevCount > 1024 && p.itemCount*4 < prevCount
	var nodeSlab []cardSceneNode
	slabIdx := 0
	if p.itemCount > 0 {
		if prevCount == 0 || datasetSwitched || shrinkSlab {
			nodeSlab = make([]cardSceneNode, p.itemCount)
		}
	}
	allocNode := func() *cardSceneNode {
		if slabIdx < len(nodeSlab) {
			n := &nodeSlab[slabIdx]
			slabIdx++
			return n
		}
		return &cardSceneNode{}
	}
	for i := range p.itemCount {
		if p.idAt == nil {
			break
		}
		id := p.idAt(i)
		if id == "" {
			continue
		}
		if seen != nil {
			seen[id] = struct{}{}
		}

		n, exists := prevByID[id]
		if exists && shrinkSlab && n != nil {
			cp := *n
			n = allocNode()
			*n = cp
		}
		if lazyVertical && (!exists || datasetSwitched) && (i < visFirst || i >= visLast) {
			if !exists {
				n = allocNode()
				*n = cardSceneNode{
					id:          id,
					index:       i,
					zOrder:      i,
					metaRev:     -1,
					atlasLoSlot: -1,
					atlasHiSlot: -1,
					selected:    e.selectedSet[id],
					hovered:     e.hoveredID == id,
					dropOver:    e.dropID == id,
					alpha:       springVal{pos: 1, target: 1},
					dropScale:   springVal{pos: 1, target: 1},
					hoverLift:   springVal{pos: 0, target: 0},
					settled:     true,
				}
			} else {
				n.index = i
				n.zOrder = i
				n.selected = e.selectedSet[id]
				n.hovered = e.hoveredID == id
				n.dropOver = e.dropID == id
				n.inAnim = false
				n.alpha.snap(1)
				n.settled = true
				n.layoutEpoch = 0
			}
			nextNodes = append(nextNodes, n)
			nextByID[id] = n
			continue
		}

		var tx, ty, tw, th, fullH float64
		var ratio float32 = 1.0
		if p.dimsAt != nil {
			w, h := p.dimsAt(i)
			ratio = uikit.ItemAspectRatio(w, h)
		}
		if p.mode == ModeFreeform {
			pos := e.freeformPos[id]
			tx = pos.X
			ty = pos.Y
			th = freeformBaseHeight
			tw = freeformCardWidth(ratio)
			fullH = th
		} else if i < p.plan.plan.SlotCount() {
			s := p.plan.plan.SlotAt(i)
			tx = float64(p.plan.padX + s.X)
			ty = p.canvasHeaderH + float64(p.plan.padY+s.Y)
			tw = float64(s.W)
			th = float64(s.H)
			fullH = float64(s.FullH)
		}

		inVis := !p.hasVisibleBounds || rectsOverlapBounds(tx, ty, tw, max(th, fullH), p.visMinX, p.visMinY, p.visMaxX, p.visMaxY)

		if !exists {
			n = allocNode()
			*n = cardSceneNode{
				id:          id,
				index:       i,
				zOrder:      i,
				imgRatio:    ratio,
				metaRev:     -1,
				atlasLoSlot: -1,
				atlasHiSlot: -1,
				fullH:       fullH,
				selected:    e.selectedSet[id],
				hovered:     e.hoveredID == id,
				dropOver:    e.dropID == id,
				dropScale:   springVal{pos: 1, target: 1},
				hoverLift:   springVal{pos: 0, target: 0},
			}
			n.x.snap(tx)
			n.y.snap(ty)
			n.w.snap(tw)
			n.h.snap(th)
			n.inAnim = false
			if p.animate && prevCount > 0 && inVis {
				n.alpha.pos = 0
				n.alpha.vel = 0
				n.alpha.target = 1
				e.enqueueAnim(n)
			} else {
				n.alpha.snap(1)
				n.settled = true
			}
			if p.mode == ModeFreeform {
				if savedPos, ok := p.savedFreeform[id]; ok && savedPos.ZOrder > 0 {
					n.zOrder = savedPos.ZOrder
					if e.freeformNextZ <= savedPos.ZOrder {
						e.freeformNextZ = savedPos.ZOrder + 1
					}
				} else if e.freeformNextZ <= i {
					e.freeformNextZ = i + 1
				}
			}
		} else {
			oldInVis := !p.hasVisibleBounds || (n.layoutEpoch != 0 && rectsOverlapBounds(n.x.pos, n.y.pos, n.w.pos, max(n.h.pos, n.fullH), p.visMinX, p.visMinY, p.visMaxX, p.visMaxY))
			shouldAnim := p.animate && (inVis || oldInVis)
			n.index = i
			n.imgRatio = ratio
			n.fullH = fullH
			n.selected = e.selectedSet[id]
			n.hovered = e.hoveredID == id
			n.dropOver = e.dropID == id
			n.inAnim = false
			if p.mode != ModeFreeform {
				n.zOrder = i
			} else if savedPos, ok := p.savedFreeform[id]; ok && savedPos.ZOrder > 0 {
				n.zOrder = savedPos.ZOrder
				if e.freeformNextZ <= savedPos.ZOrder {
					e.freeformNextZ = savedPos.ZOrder + 1
				}
			}
			if !shouldAnim || datasetSwitched {
				n.x.snap(tx)
				n.y.snap(ty)
				n.w.snap(tw)
				n.h.snap(th)
				if datasetSwitched && p.animate && prevCount > 0 && inVis {
					n.alpha.pos = 0
					n.alpha.vel = 0
					n.alpha.target = 1
					e.enqueueAnim(n)
				} else {
					n.alpha.snap(1)
					n.settled = true
				}
			} else {
				if p.mode != ModeFreeform && !datasetSwitched && p.camDeltaY != 0 && oldInVis {
					n.y.pos += p.camDeltaY
				}
				n.x.target = tx
				n.y.target = ty
				n.w.target = tw
				n.h.target = th
				n.alpha.target = 1
				e.enqueueAnim(n)
			}
		}
		n.layoutEpoch = epoch

		nextNodes = append(nextNodes, n)
		nextByID[id] = n
		if p.mode == ModeFreeform {
			rects = append(rects, worldRect{
				x: float32(tx),
				y: float32(ty),
				w: float32(tw),
				h: float32(max(th, fullH)),
			})
		}
	}

	if !datasetSwitched && p.animate {
		if shrinkSlab {
			e.exiting = nil
		}
		for id, old := range prevByID {
			if _, ok := seen[id]; !ok {
				inVis := !p.hasVisibleBounds || rectsOverlapBounds(old.x.pos, old.y.pos, old.w.pos, max(old.h.pos, old.fullH), p.visMinX, p.visMinY, p.visMaxX, p.visMaxY)
				if inVis {
					target := old
					if shrinkSlab && old != nil {
						cp := *old
						target = &cp
					}
					target.alpha.target = 0
					target.settled = false
					e.exiting = append(e.exiting, target)
				}
			}
		}
	} else {
		e.exiting = nil
	}

	e.nodes = nextNodes
	e.byID = nextByID
	if p.itemCount == 0 {
		e.animating = nil
		e.exiting = nil
	}
	if p.mode == ModeFreeform {
		e.rectsScratch = rects
		e.spatial.Rebuild(rects)
	}
	return datasetSwitched
}

func (e *sceneEngine) Step(dt float64) bool {
	if dt <= 0 {
		return false
	}
	if dt > 0.05 {
		dt = 0.05
	}
	moving := false
	wIdx := 0
	for _, n := range e.animating {
		a := n.x.step(dt, cardGeomStiffness, cardGeomDamping, 0.25)
		b := n.y.step(dt, cardGeomStiffness, cardGeomDamping, 0.25)
		c := n.w.step(dt, cardGeomStiffness, cardGeomDamping, 0.25)
		d := n.h.step(dt, cardGeomStiffness, cardGeomDamping, 0.25)
		al := n.alpha.step(dt, cardMicroStiff, cardMicroDamp, 0.01)
		ds := n.dropScale.step(dt, cardMicroStiff, cardMicroDamp, 0.002)
		hl := n.hoverLift.step(dt, cardMicroStiff, cardMicroDamp, 0.005)
		if a || b || c || d || al || ds || hl {
			e.animating[wIdx] = n
			wIdx++
			moving = true
		} else {
			n.settled = true
			n.inAnim = false
		}
	}
	clear(e.animating[wIdx:])
	e.animating = e.animating[:wIdx]
	if len(e.exiting) > 0 {
		w := 0
		for _, n := range e.exiting {
			al := n.alpha.step(dt, cardMicroStiff, cardMicroDamp, 0.01)
			if al && n.alpha.pos > 0.01 {
				e.exiting[w] = n
				w++
				moving = true
			}
		}
		clear(e.exiting[w:])
		e.exiting = e.exiting[:w]
	}
	return moving
}

func (e *sceneEngine) SnapAnimations() {
	for _, n := range e.animating {
		n.x.snap(n.x.target)
		n.y.snap(n.y.target)
		n.w.snap(n.w.target)
		n.h.snap(n.h.target)
		n.alpha.snap(n.alpha.target)
		n.dropScale.snap(n.dropScale.target)
		n.hoverLift.snap(n.hoverLift.target)
		n.settled = true
		n.inAnim = false
	}
	clear(e.animating)
	e.animating = e.animating[:0]
	e.exiting = nil
}

func (e *sceneEngine) SetHovered(id string, animate bool) bool {
	if e.hoveredID == id {
		return false
	}
	if prev, ok := e.byID[e.hoveredID]; ok {
		prev.hovered = false
		if animate {
			prev.hoverLift.target = 0
			e.enqueueAnim(prev)
		} else {
			prev.hoverLift.snap(0)
		}
	}
	e.hoveredID = id
	if cur, ok := e.byID[id]; ok {
		cur.hovered = true
		if animate {
			cur.hoverLift.target = 1
			e.enqueueAnim(cur)
		} else {
			cur.hoverLift.snap(1)
		}
	}
	return true
}

func (e *sceneEngine) SetDropTarget(id string, animate bool) bool {
	if e.dropID == id {
		return false
	}
	if prev, ok := e.byID[e.dropID]; ok {
		prev.dropOver = false
		if animate {
			prev.dropScale.target = 1
			e.enqueueAnim(prev)
		} else {
			prev.dropScale.snap(1)
		}
	}
	e.dropID = id
	if cur, ok := e.byID[id]; ok {
		cur.dropOver = true
		if animate {
			cur.dropScale.target = 0.88
			e.enqueueAnim(cur)
		} else {
			cur.dropScale.snap(0.88)
		}
	}
	return true
}

func (e *sceneEngine) SyncSelection(ids []string) bool {
	changed := len(ids) != len(e.selectedSet)
	if !changed {
		for _, id := range ids {
			if !e.selectedSet[id] {
				changed = true
				break
			}
		}
	}
	if !changed {
		return false
	}
	for id := range e.selectedSet {
		if n, ok := e.byID[id]; ok {
			n.selected = false
		}
	}
	clear(e.selectedSet)
	for _, id := range ids {
		if id == "" {
			continue
		}
		e.selectedSet[id] = true
		if n, ok := e.byID[id]; ok {
			n.selected = true
		}
	}
	e.selectionRev++
	return true
}

func (e *sceneEngine) selectClosestIndices(indices []int, limit int, centerWX, centerWY float64) []int {
	if limit <= 0 || len(indices) <= limit {
		return indices
	}
	list := e.scoredScratch[:0]
	for _, idx := range indices {
		n := e.NodeAt(idx)
		if n == nil {
			continue
		}
		dx := (n.x.pos + n.w.pos*0.5) - centerWX
		dy := (n.y.pos + n.h.pos*0.5) - centerWY
		list = append(list, scoredNodeIdx{idx: idx, dist: dx*dx + dy*dy})
	}
	slices.SortFunc(list, func(a, b scoredNodeIdx) int {
		return cmp.Compare(a.dist, b.dist)
	})
	e.scoredScratch = list
	if len(list) > limit {
		list = list[:limit]
	}
	out := e.closestScratch[:0]
	for _, s := range list {
		out = append(out, s.idx)
	}
	e.closestScratch = out
	return out
}

func (e *sceneEngine) SyncVisibleMetadata(indices []int, dataRev int, maxHydrate int, centerWX, centerWY float64, fastMode bool, imagePathAt func(int) string, cachedImagePathAt func(int) string, dominantColorAt func(int) string, itemAt func(int, string) Item, collage bool, pagesAt func(string) []Item) {
	if dominantColorAt != nil {
		for _, idx := range indices {
			n := e.NodeAt(idx)
			if n == nil {
				continue
			}
			if !n.domChecked {
				n.domChecked = true
				if r, g, b, ok := parseHexColorRGB(dominantColorAt(n.index)); ok {
					n.domR, n.domG, n.domB = r, g, b
					n.hasDomColor = true
				}
			}
		}
	}
	if fastMode {
		if cachedImagePathAt != nil {
			for _, idx := range indices {
				n := e.NodeAt(idx)
				if n == nil {
					continue
				}
				if n.imgPath == "" {
					n.imgPath = cachedImagePathAt(n.index)
				}
			}
		}
		return
	}
	if imagePathAt != nil {
		for _, idx := range indices {
			n := e.NodeAt(idx)
			if n == nil {
				continue
			}
			if n.imgPath == "" {
				n.imgPath = imagePathAt(n.index)
			}
		}
	}
	if itemAt == nil {
		return
	}
	pending := e.unhydratedScratch[:0]
	for _, idx := range indices {
		n := e.NodeAt(idx)
		if n != nil && n.metaRev != dataRev {
			pending = append(pending, idx)
		}
	}
	e.unhydratedScratch = pending
	if len(pending) == 0 {
		return
	}
	targets := pending
	if maxHydrate > 0 && len(pending) > maxHydrate {
		targets = e.selectClosestIndices(pending, maxHydrate, centerWX, centerWY)
	}
	for _, idx := range targets {
		n := e.NodeAt(idx)
		if n == nil {
			continue
		}
		n.metaRev = dataRev
		it := itemAt(n.index, n.id)
		n.imgPath = it.ImagePath
		n.hasThumbnail = it.HasThumbnail
		if it.DominantColor != "" {
			if r, g, b, ok := parseHexColorRGB(it.DominantColor); ok {
				n.domR, n.domG, n.domB = r, g, b
				n.hasDomColor = true
				n.domChecked = true
			}
		}
		n.variantCount = it.VariantCount
		n.rating = it.Rating
		n.name = it.Name
		n.ext = it.Extension
		n.mediaKind = it.MediaKind
		if collage && n.variantCount > 0 && pagesAt != nil {
			pages := collagePreviewItems(pagesAt(n.id))
			n.collageCount = len(pages)
			for i := range 3 {
				if i < len(pages) {
					n.collagePaths[i] = pages[i].ImagePath
				} else {
					n.collagePaths[i] = ""
				}
			}
		} else {
			n.collageCount = 0
		}
	}
}

func (e *sceneEngine) BeginFreeformDrag(ids []string) {
	clear(e.dragStarts)
	e.dragStarts = e.dragStarts[:0]
	for _, id := range ids {
		n, ok := e.byID[id]
		if !ok {
			continue
		}
		origZ := n.zOrder
		e.freeformNextZ++
		n.zOrder = e.freeformNextZ
		n.dragging = true
		e.dragStarts = append(e.dragStarts, dragItemStart{
			node:   n,
			x:      n.x.pos,
			y:      n.y.pos,
			zOrder: origZ,
		})
	}
	e.dragging = len(e.dragStarts) > 0
	if e.dragging {
		e.zOrderRev++
	}
}

func (e *sceneEngine) MoveFreeformDrag(dxWorld, dyWorld float64) {
	if !e.dragging {
		return
	}
	for _, ds := range e.dragStarts {
		nx := ds.x + dxWorld
		ny := ds.y + dyWorld
		ds.node.x.snap(nx)
		ds.node.y.snap(ny)
		e.freeformPos[ds.node.id] = CanvasPoint{X: nx, Y: ny}
		e.spatial.Update(ds.node.index, worldRect{
			x: float32(nx),
			y: float32(ny),
			w: float32(ds.node.w.pos),
			h: float32(max(ds.node.h.pos, ds.node.fullH)),
		})
	}
}

func (e *sceneEngine) ArrangeFreeform(mode string, onlySelected bool, animate bool, hasVisibleBounds bool, visMinX, visMinY, visMaxX, visMaxY float64) (moves map[string]CanvasPoint, arrangedAll bool) {
	if len(e.nodes) == 0 {
		return nil, false
	}
	var targets []*cardSceneNode
	if onlySelected && len(e.selectedSet) >= 2 {
		targets = make([]*cardSceneNode, 0, len(e.selectedSet))
		for _, n := range e.nodes {
			if e.selectedSet[n.id] {
				targets = append(targets, n)
			}
		}
	}
	if len(targets) < 2 {
		targets = e.nodes
		arrangedAll = true
	}

	var anchorX, anchorY float64
	if !arrangedAll {
		minX := math.MaxFloat64
		minY := math.MaxFloat64
		maxX := -math.MaxFloat64
		maxY := -math.MaxFloat64
		for _, n := range targets {
			if n.x.target < minX {
				minX = n.x.target
			}
			if n.y.target < minY {
				minY = n.y.target
			}
			if n.x.target+n.w.target > maxX {
				maxX = n.x.target + n.w.target
			}
			if n.y.target+max(n.h.target, n.fullH) > maxY {
				maxY = n.y.target + max(n.h.target, n.fullH)
			}
		}
		anchorX = (minX + maxX) * 0.5
		anchorY = (minY + maxY) * 0.5
	}

	ids := make([]string, len(targets))
	widths := make([]float64, len(targets))
	for i, n := range targets {
		ids[i] = n.id
		w := n.w.target
		if w <= 0 {
			w = freeformCardWidth(n.imgRatio)
		}
		widths[i] = w
	}

	positions := computeFreeformLayout(ids, widths, mode, anchorX, anchorY, true)
	moves = make(map[string]CanvasPoint, len(targets))
	for i, n := range targets {
		pt := positions[n.id]
		if arrangedAll {
			n.zOrder = i
			pt.ZOrder = i
		} else {
			pt.ZOrder = n.zOrder
		}
		e.freeformPos[n.id] = pt
		moves[n.id] = pt

		inVis := !hasVisibleBounds || rectsOverlapBounds(pt.X, pt.Y, widths[i], max(n.h.target, n.fullH), visMinX, visMinY, visMaxX, visMaxY)
		oldInVis := !hasVisibleBounds || rectsOverlapBounds(n.x.pos, n.y.pos, n.w.pos, max(n.h.pos, n.fullH), visMinX, visMinY, visMaxX, visMaxY)
		if animate && (inVis || oldInVis) {
			n.x.target = pt.X
			n.y.target = pt.Y
			e.enqueueAnim(n)
		} else {
			n.x.snap(pt.X)
			n.y.snap(pt.Y)
		}
	}
	if arrangedAll {
		e.freeformNextZ = len(e.nodes)
	}
	if cap(e.rectsScratch) < len(e.nodes) {
		e.rectsScratch = make([]worldRect, len(e.nodes))
	}
	rects := e.rectsScratch[:0]
	for _, n := range e.nodes {
		rects = append(rects, n.hitRect())
	}
	e.rectsScratch = rects
	e.spatial.Rebuild(rects)
	e.zOrderRev++
	return moves, arrangedAll
}

func (e *sceneEngine) ResetFreeformLayout(animate bool, hasVisibleBounds bool, visMinX, visMinY, visMaxX, visMaxY float64) {
	if len(e.freeformPos) > 1024 {
		e.freeformPos = make(map[string]CanvasPoint, len(e.nodes))
	} else {
		clear(e.freeformPos)
	}
	e.ArrangeFreeform(FreeformArrangeRows, false, animate, hasVisibleBounds, visMinX, visMinY, visMaxX, visMaxY)
}

func (e *sceneEngine) EndFreeformDrag() map[string]CanvasPoint {
	if !e.dragging {
		return nil
	}
	moves := make(map[string]CanvasPoint, len(e.dragStarts))
	for _, ds := range e.dragStarts {
		ds.node.dragging = false
		moves[ds.node.id] = CanvasPoint{X: ds.node.x.pos, Y: ds.node.y.pos, ZOrder: ds.node.zOrder}
	}
	clear(e.dragStarts)
	e.dragStarts = e.dragStarts[:0]
	e.dragging = false
	return moves
}

func (e *sceneEngine) CancelFreeformDrag(animate bool) {
	if !e.dragging {
		return
	}
	for _, ds := range e.dragStarts {
		n := ds.node
		n.dragging = false
		n.zOrder = ds.zOrder
		e.freeformPos[n.id] = CanvasPoint{X: ds.x, Y: ds.y, ZOrder: ds.zOrder}
		if animate {
			n.x.target = ds.x
			n.y.target = ds.y
			e.enqueueAnim(n)
		} else {
			n.x.snap(ds.x)
			n.y.snap(ds.y)
		}
		e.spatial.Update(n.index, n.hitRect())
	}
	clear(e.dragStarts)
	e.dragStarts = e.dragStarts[:0]
	e.dragging = false
	e.zOrderRev++
}

func (e *sceneEngine) HitTestExcluding(sx, sy float64, cam *camera2D, skip map[string]bool) *cardSceneNode {
	if cam == nil {
		return nil
	}
	wx, wy := cam.ScreenToWorld(sx, sy)
	if e.useVerticalIndex() {
		topY := float32(max(0.0, wy-e.verticalHeaderH-float64(e.verticalPlan.padY)))
		first, last, ok := e.verticalPlan.plan.VisibleSlotRange(topY, topY+1)
		if !ok {
			return nil
		}
		for i := last - 1; i >= first; i-- {
			n := e.materializeVerticalNode(i)
			if n == nil || (skip != nil && skip[n.id]) {
				continue
			}
			r := n.hitRect()
			if float32(wx) >= r.x && float32(wx) <= r.x+r.w && float32(wy) >= r.y && float32(wy) <= r.y+r.h {
				return n
			}
		}
		return nil
	}
	var exclude func(int) bool
	if len(skip) > 0 {
		exclude = func(i int) bool {
			return i >= 0 && i < len(e.nodes) && skip[e.nodes[i].id]
		}
	}
	idx := e.spatial.HitTestExcluding(float32(wx), float32(wy), func(i int) int {
		if i >= 0 && i < len(e.nodes) {
			return e.nodes[i].zOrder
		}
		return i
	}, exclude)
	if idx < 0 || idx >= len(e.nodes) {
		return nil
	}
	return e.nodes[idx]
}

func (e *sceneEngine) FindNextFreeform(curID string, dir Direction) *cardSceneNode {
	if len(e.nodes) == 0 {
		return nil
	}
	cur := e.byID[curID]
	if cur == nil {
		return e.nodes[0]
	}
	var dx, dy float64
	switch dir {
	case DirLeft:
		dx = -1
	case DirRight:
		dx = 1
	case DirUp:
		dy = -1
	case DirDown:
		dy = 1
	default:
		return nil
	}
	curCX := cur.x.target + cur.w.target*0.5
	curCY := cur.y.target + max(cur.h.target, cur.fullH)*0.5
	var best *cardSceneNode
	bestScore := math.MaxFloat64
	for _, n := range e.nodes {
		if n == nil || n == cur {
			continue
		}
		nCX := n.x.target + n.w.target*0.5
		nCY := n.y.target + max(n.h.target, n.fullH)*0.5
		vx := nCX - curCX
		vy := nCY - curCY
		proj := vx*dx + vy*dy
		if proj <= 1.0 {
			continue
		}
		perp := math.Abs(vx*(-dy) + vy*dx)
		score := proj + 2.0*perp
		if score < bestScore {
			bestScore = score
			best = n
		}
	}
	return best
}

func (e *sceneEngine) WorldBounds() (minX, minY, maxX, maxY float64, ok bool) {
	if e.NodeCount() == 0 {
		return 0, 0, 0, 0, false
	}
	if e.useVerticalIndex() {
		return 0, 0, float64(e.verticalPlan.cw), e.verticalHeaderH + float64(e.verticalPlan.padY*2+e.verticalPlan.plan.TotalHeight), true
	}
	minX = math.MaxFloat64
	minY = math.MaxFloat64
	maxX = -math.MaxFloat64
	maxY = -math.MaxFloat64
	for _, n := range e.nodes {
		if n.x.target < minX {
			minX = n.x.target
		}
		if n.y.target < minY {
			minY = n.y.target
		}
		if n.x.target+n.w.target > maxX {
			maxX = n.x.target + n.w.target
		}
		if n.y.target+max(n.h.target, n.fullH) > maxY {
			maxY = n.y.target + max(n.h.target, n.fullH)
		}
	}
	return minX, minY, maxX, maxY, true
}

func (e *sceneEngine) ScreenRectOf(id string, cam *camera2D) (x, y, w, h float64, ok bool) {
	n, exists := e.byID[id]
	if !exists || cam == nil {
		return 0, 0, 0, 0, false
	}
	e.ensureNodeGeometry(n)
	sx, sy := cam.WorldToScreen(n.x.pos, n.y.pos)
	z := cam.safeZoom()
	return sx, sy, n.w.pos * z, n.h.pos * z, true
}

func (e *sceneEngine) HitTestScreen(sx, sy float64, cam *camera2D) *cardSceneNode {
	return e.HitTestExcluding(sx, sy, cam, nil)
}

func (e *sceneEngine) QueryVisibleSorted(cam *camera2D, marginScreenPx float64, dst []int) []int {
	if cam == nil || e.NodeCount() == 0 {
		return dst[:0]
	}
	minX, minY, maxX, maxY := cam.VisibleWorldRect(marginScreenPx)
	if e.useVerticalIndex() {
		out := dst[:0]
		topY := float32(max(0.0, minY-e.verticalHeaderH-float64(e.verticalPlan.padY)))
		botY := float32(max(0.0, maxY-e.verticalHeaderH-float64(e.verticalPlan.padY)))
		first, last, ok := e.verticalPlan.plan.VisibleSlotRange(topY, botY)
		if ok {
			for i := first; i < last; i++ {
				if e.materializeVerticalNode(i) != nil {
					out = append(out, i)
				}
			}
			e.pruneVirtualNodes(first, last)
		} else {
			first, last = 0, 0
		}
		addedExtra := false
		for _, n := range e.animating {
			if n.index >= first && n.index < last {
				continue
			}
			if rectsOverlapBounds(n.x.pos, n.y.pos, n.w.pos, max(n.h.pos, n.fullH), minX, minY, maxX, maxY) {
				out = append(out, n.index)
				addedExtra = true
			}
		}
		if addedExtra {
			slices.Sort(out)
		}
		return out
	}
	out := e.spatial.QueryRect(float32(minX), float32(minY), float32(maxX), float32(maxY), dst[:0])
	slices.SortFunc(out, func(a, b int) int {
		ni := e.nodes[a]
		nj := e.nodes[b]
		if ni.zOrder != nj.zOrder {
			return cmp.Compare(ni.zOrder, nj.zOrder)
		}
		return cmp.Compare(ni.index, nj.index)
	})
	return out
}
