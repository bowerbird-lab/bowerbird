package gallery

import (
	"math"
	"time"

	"github.com/owocc/bowerbird/shared/uikit"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

const (
	widthDebounce      = 120 * time.Millisecond
	scrollCoalesceWait = 32 * time.Millisecond
	defaultViewportH   = 760.0
	minOverscan        = 420.0
)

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
}

type scrollBand struct {
	startY float64
	endY   float64
}

func layoutAnimation() nsgocore.LayoutAnimation {
	return nsgocore.LayoutAnimation{
		Create: &nsgocore.LayoutTransition{
			Curve:    nsgocore.LayoutEaseInEaseOut,
			Property: nsgocore.LayoutOpacity,
			Duration: 180 * time.Millisecond,
		},
		Update: &nsgocore.LayoutTransition{
			Curve:    nsgocore.LayoutEaseInEaseOut,
			Duration: 220 * time.Millisecond,
		},
		Delete: &nsgocore.LayoutTransition{
			Curve:    nsgocore.LayoutEaseInEaseOut,
			Property: nsgocore.LayoutOpacity,
			Duration: 140 * time.Millisecond,
		},
	}
}

func computePlanState(lp layoutPrefs, ratios []float32, cw float32, count int, firstID string) planState {
	if count == 0 {
		return planState{
			lp:      lp,
			cw:      cw,
			padX:    12,
			padY:    12,
			firstID: "",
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
			plan:      uikit.BuildListPlan(count, w, rowH, gap),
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
		cols := max(int(w/(float32(lp.rowHeight)+gap)), 2)
		return planState{
			plan:      uikit.BuildGridPlan(count, w, gap, cols, lp.showNames, captionH),
			lp:        lp,
			cw:        cw,
			padX:      padX,
			padY:      padY,
			cols:      cols,
			firstID:   firstID,
			itemCount: count,
		}
	}
	return planState{
		plan:      uikit.BuildJustifiedPlan(ratios, w, float32(lp.rowHeight), gap, lp.showNames, captionH),
		lp:        lp,
		cw:        cw,
		padX:      padX,
		padY:      padY,
		firstID:   firstID,
		itemCount: count,
	}
}

// computeFocalAnchorScrollY preserves the visual focal row position across
// zoom and container-width transitions while keeping scrollY=0 pinned at top.
func computeFocalAnchorScrollY(prev, cur planState, scrollY, vpH, focusY, canvasHeaderH float64) (nextScrollY, nextMaxScroll float64, changed bool) {
	if scrollY <= 2 || len(prev.plan.Slots) == 0 || len(cur.plan.Slots) != len(prev.plan.Slots) {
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
			first = len(prev.plan.Slots) - 1
			ok = first >= 0
		}
	}
	if !ok {
		return scrollY, 0, false
	}
	oldSlot := prev.plan.Slots[first]
	idx := oldSlot.Index
	if idx < 0 || idx >= len(cur.plan.Slots) {
		return scrollY, 0, false
	}
	frac := clampFloat((prevAnchorY-float64(oldSlot.Y))/max(float64(oldSlot.FullH), 1), 0, 1, 0.5)
	newSlot := cur.plan.Slots[idx]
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
