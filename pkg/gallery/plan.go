package gallery

import (
	"math"
	"time"

	"github.com/owocc/bowerbird/shared/uikit"
)

const (
	widthDebounce      = 80 * time.Millisecond
	scrollCoalesceWait = 32 * time.Millisecond
	defaultViewportH   = 760.0
	minOverscan        = 420.0
	gridReferenceWidth = 840.0
)

func gridColsForZoom(rowHeight float64) int {
	return max(int(math.Round(gridReferenceWidth/(rowHeight+10))), 2)
}

func stepRowHeightForGridCols(curRowH float64, deltaCols int, bounds ZoomBounds) (float64, bool) {
	b := bounds.normalized()
	curCols := gridColsForZoom(curRowH)
	maxCols := gridColsForZoom(b.Min)
	targetCols := curCols + deltaCols
	if targetCols < 2 {
		targetCols = 2
	}
	if targetCols > maxCols {
		targetCols = maxCols
	}
	if targetCols == curCols {
		return curRowH, false
	}
	nextRowH := ClampRowHeight(gridReferenceWidth/float64(targetCols)-10.0, b)
	return nextRowH, gridColsForZoom(nextRowH) != curCols
}

type layoutPrefs struct {
	layoutMode string
	rowHeight  float64
	showNames  bool
}

type visibleSlotItem struct {
	index     int
	id        string
	listMode  bool
	showNames bool
	rowHeight float64
	x, y      float32
	w, h      float32
	fullH     float32
}

type planState struct {
	plan      uikit.GalleryPlan
	lp        layoutPrefs
	cw        float32
	padX      float32
	padY      float32
	cols      int
	firstID   string
	itemCount int
	ratiosRev uint64
}

func equalPlanState(a, b planState) bool {
	if a.lp.layoutMode != b.lp.layoutMode ||
		a.lp.showNames != b.lp.showNames ||
		a.padX != b.padX ||
		a.padY != b.padY ||
		a.cols != b.cols ||
		a.firstID != b.firstID ||
		a.itemCount != b.itemCount ||
		a.ratiosRev != b.ratiosRev ||
		a.plan.TotalHeight != b.plan.TotalHeight ||
		a.plan.SlotCount() != b.plan.SlotCount() {
		return false
	}
	if a.lp.layoutMode != ModeFreeform && a.cw != b.cw {
		return false
	}
	if a.lp.layoutMode != ModeGrid && a.lp.rowHeight != b.lp.rowHeight {
		return false
	}
	return true
}

type scrollBand struct {
	startY float64
	endY   float64
}

const (
	crossZoomDuration = 220 * time.Millisecond
	crossZoomIdle     = 0
	crossZoomStart    = 1
	crossZoomEnd      = 2
)

type crossZoomGhostSlot struct {
	x, y, w, h float32
	imgPath    string
}

type crossZoomGhost struct {
	slots         []crossZoomGhostSlot
	totalH        float32
	offsetY       float64
	originXPct    float32
	oldOriginY    float64
	newOriginY    float64
	oldStartScale float64
	oldEndScale   float64
	newStartScale float64
}

func buildCrossZoomGhost(
	prev planState,
	prevScrollY, nextScrollY, vpH, focusY, canvasHeaderH float64,
	scaleRatio, oldStartScale float64,
	imagePathAt func(int) string,
) *crossZoomGhost {
	if scaleRatio <= 0 || prev.plan.SlotCount() == 0 {
		return nil
	}
	bandTop := float32(max(0.0, prevScrollY-canvasHeaderH-float64(prev.padY)))
	bandBot := float32(max(0.0, prevScrollY+vpH-canvasHeaderH-float64(prev.padY)))
	firstSlot, lastSlot, ok := prev.plan.VisibleSlotRange(bandTop, bandBot)
	if !ok || lastSlot <= firstSlot {
		return nil
	}

	slots := make([]crossZoomGhostSlot, 0, lastSlot-firstSlot)
	for i := firstSlot; i < lastSlot; i++ {
		s := prev.plan.SlotAt(i)
		if s.Index < 0 || s.Index >= prev.itemCount {
			continue
		}
		var imgPath string
		if imagePathAt != nil {
			imgPath = imagePathAt(s.Index)
		}
		slots = append(slots, crossZoomGhostSlot{
			x:       prev.padX + s.X,
			y:       prev.padY + s.Y,
			w:       s.W,
			h:       s.H,
			imgPath: imgPath,
		})
	}
	if len(slots) == 0 {
		return nil
	}

	var oldEndScale, newStartScale float64
	originXPct := float32(50)
	if oldStartScale > 0 && math.Abs(oldStartScale-1.0) >= 0.01 {
		oldEndScale = oldStartScale
		newStartScale = 1.0
		originXPct = 0
	} else {
		oldStartScale = 1.0
		switch {
		case math.Abs(scaleRatio-1.0) < 0.02:
			oldEndScale = 1.0
			newStartScale = 1.0
		case scaleRatio < 1.0:
			oldEndScale = clampFloat(scaleRatio, 0.55, 0.85, 0.72)
			newStartScale = clampFloat(1.0/oldEndScale, 1.15, 1.55, 1.35)
		default:
			oldEndScale = clampFloat(scaleRatio, 1.18, 1.65, 1.38)
			newStartScale = clampFloat(1.0/oldEndScale, 0.60, 0.86, 0.72)
		}
	}

	return &crossZoomGhost{
		slots:         slots,
		totalH:        prev.padY*2 + prev.plan.TotalHeight,
		offsetY:       nextScrollY - prevScrollY,
		originXPct:    originXPct,
		oldOriginY:    max(0.0, prevScrollY+focusY-canvasHeaderH),
		newOriginY:    max(0.0, nextScrollY+focusY-canvasHeaderH),
		oldStartScale: oldStartScale,
		oldEndScale:   oldEndScale,
		newStartScale: newStartScale,
	}
}

func computePlanState(lp layoutPrefs, ratios []float32, cw float32, count int, firstID string) planState {
	return computePlanStateInto(nil, lp, ratios, 0, cw, count, firstID)
}

func computePlanStateInto(dst *uikit.GalleryPlan, lp layoutPrefs, ratios []float32, ratiosRev uint64, cw float32, count int, firstID string) planState {
	if count == 0 {
		return planState{
			lp:        lp,
			cw:        cw,
			padX:      12,
			padY:      12,
			firstID:   "",
			ratiosRev: ratiosRev,
		}
	}
	if lp.layoutMode == ModeFreeform {
		return planState{
			lp:        lp,
			cw:        cw,
			padX:      12,
			padY:      12,
			firstID:   firstID,
			itemCount: count,
			ratiosRev: ratiosRev,
		}
	}
	if lp.layoutMode == ModeList {
		const padX float32 = 10
		const padY float32 = 10
		const gap float32 = 2
		w := cw - padX*2
		if w < 220 {
			w = 800
		}
		rowH := float32(clampFloat(lp.rowHeight/3.5, 42, 64, 48))
		return planState{
			plan:      uikit.BuildFastListPlan(count, w, rowH, gap),
			lp:        lp,
			cw:        cw,
			padX:      padX,
			padY:      padY,
			firstID:   firstID,
			itemCount: count,
		}
	}
	const padX float32 = 12
	const padY float32 = 12
	const gap float32 = 10
	w := cw - padX*2
	if w < 220 {
		w = 800
	}
	var captionH float32
	if lp.showNames {
		captionH = 24
	}
	if lp.layoutMode == ModeGrid {
		cols := max(int(lp.rowHeight), 2)
		return planState{
			plan:      uikit.BuildFastGridPlan(count, w, gap, cols, lp.showNames, captionH),
			lp:        lp,
			cw:        cw,
			padX:      padX,
			padY:      padY,
			cols:      cols,
			firstID:   firstID,
			itemCount: count,
		}
	}
	var plan uikit.GalleryPlan
	if dst != nil {
		uikit.BuildJustifiedPlanInto(dst, ratios, w, float32(lp.rowHeight), gap, lp.showNames, captionH)
		plan = *dst
	} else {
		plan = uikit.BuildJustifiedPlan(ratios, w, float32(lp.rowHeight), gap, lp.showNames, captionH)
	}
	return planState{
		plan:      plan,
		lp:        lp,
		cw:        cw,
		padX:      padX,
		padY:      padY,
		firstID:   firstID,
		itemCount: count,
		ratiosRev: ratiosRev,
	}
}

func computeFocalAnchorScrollY(prev, cur planState, scrollY, vpH, focusY, canvasHeaderH float64) (nextScrollY, nextMaxScroll float64, changed bool) {
	prevCount := prev.plan.SlotCount()
	curCount := cur.plan.SlotCount()
	if scrollY <= 2 || prevCount == 0 || curCount != prevCount {
		return scrollY, 0, false
	}
	prevAnchorY := scrollY + focusY - canvasHeaderH - float64(prev.padY)
	if prevAnchorY <= 0 {
		return scrollY, 0, false
	}
	first, _, ok := prev.plan.VisibleSlotRange(float32(prevAnchorY), float32(prevAnchorY)+1)
	if !ok {
		if prevAnchorY < 0 {
			first = 0
			ok = true
		} else {
			first = prevCount - 1
			ok = first >= 0
		}
	}
	if !ok {
		return scrollY, 0, false
	}
	oldSlot := prev.plan.SlotAt(first)
	idx := oldSlot.Index
	if idx < 0 || idx >= curCount {
		return scrollY, 0, false
	}
	frac := clampFloat((prevAnchorY-float64(oldSlot.Y))/max(float64(oldSlot.FullH), 1), 0, 1, 0.5)
	newSlot := cur.plan.SlotAt(idx)
	nextAnchorY := float64(newSlot.Y) + frac*float64(newSlot.FullH)
	nextTotalH := canvasHeaderH + float64(cur.padY*2+cur.plan.TotalHeight)
	nextMaxScroll = max(0.0, nextTotalH-vpH)
	nextScrollY = clampFloat(nextAnchorY+canvasHeaderH+float64(cur.padY)-focusY, 0, nextMaxScroll, 0)
	return nextScrollY, nextMaxScroll, math.Abs(nextScrollY-scrollY) >= 1
}

func itemsPrefetchEnd(totalItems, lastSlot int) int {
	if totalItems <= 0 {
		return -1
	}
	return min(totalItems-1, lastSlot+32)
}

func clampFloat(v, lo, hi, fallback float64) float64 {
	if v == 0 {
		return fallback
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
