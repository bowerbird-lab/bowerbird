package gallery

import (
	"math"
	"time"

	"bowerbird/pkg/thumb"
	appui "bowerbird/pkg/ui"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type fanPagePlacement struct {
	x   float64
	y   float64
	w   float64
	h   float64
	rot float32
}

func layoutFanPages(coverSlot visibleSlotItem, cardWidths []float64, cardH, canvasW, minX, gap float64) []fanPagePlacement {
	n := len(cardWidths)
	out := make([]fanPagePlacement, n)
	if n == 0 {
		return out
	}

	const maxPerRow = 3
	coverX := float64(coverSlot.x)
	coverY := float64(coverSlot.y)
	coverW := float64(coverSlot.w)
	if coverSlot.listMode {
		coverY = float64(coverSlot.y) + float64(coverSlot.fullH) + gap
		coverX = float64(coverSlot.x) + 16
		coverW = 0
	}

	maxX := canvasW - minX
	rightStart := coverX + coverW + gap
	leftEnd := coverX - gap
	rightSpace := maxX - rightStart
	leftSpace := leftEnd - minX

	useLeft := !coverSlot.listMode && rightSpace < cardWidths[0] && leftSpace > rightSpace
	if !coverSlot.listMode && leftSpace > rightSpace && rightSpace < min(cardWidths[0]*1.6, cardH*1.5) {
		useLeft = true
	}

	if useLeft {
		x := leftEnd
		y := coverY
		rowCount := 0
		for i, w := range cardWidths {
			if rowCount >= maxPerRow || (rowCount > 0 && x-w < minX) {
				x = leftEnd
				y += cardH + gap
				rowCount = 0
			}
			x -= w
			out[i] = fanPagePlacement{x: x, y: y, w: w, h: cardH}
			x -= gap
			rowCount++
		}
	} else {
		startX := rightStart
		if coverSlot.listMode {
			startX = coverX
		}
		x := startX
		y := coverY
		rowCount := 0
		for i, w := range cardWidths {
			if rowCount >= maxPerRow || (rowCount > 0 && x+w > maxX) {
				x = startX
				y += cardH + gap
				rowCount = 0
			}
			out[i] = fanPagePlacement{x: x, y: y, w: w, h: cardH}
			x += w + gap
			rowCount++
		}
	}

	coverCenterX := float64(coverSlot.x) + float64(coverSlot.w)/2
	for i := range out {
		dx := (out[i].x + out[i].w/2) - coverCenterX
		rot := float32(dx / max(cardH*1.8, 120) * 1.4)
		if rot > 2.5 {
			rot = 2.5
		} else if rot < -2.5 {
			rot = -2.5
		}
		out[i].rot = rot
	}
	return out
}

func renderPagesOverlay(
	cx *nsgocore.Scope,
	spec *Spec,
	activePagesID *nsgocore.Signal[string],
	pagesExpanded *nsgocore.Signal[bool],
	closePagesOverlay func(),
	focusGallery func(),
	visibleSlots func() []visibleSlotItem,
	canvasW float64,
	padX float32,
) nsgocore.Node {
	if spec == nil || spec.VariantPagesAt == nil || activePagesID == nil || pagesExpanded == nil {
		return nil
	}
	coverID := activePagesID.Get()
	if coverID == "" {
		return nil
	}

	var coverSlot visibleSlotItem
	var found bool
	for _, s := range visibleSlots() {
		if s.id == coverID {
			coverSlot = s
			found = true
			break
		}
	}
	if !found {
		return nil
	}

	allPages := spec.VariantPagesAt(coverID)
	var coverItem *Item
	childPages := make([]Item, 0, len(allPages))
	for i := range allPages {
		p := allPages[i]
		if p.ID == coverID {
			coverItem = &p
		} else if p.ID != "" {
			childPages = append(childPages, p)
		}
	}
	if len(childPages) == 0 {
		return nil
	}

	const cardGap = 10.0
	cardH := float64(coverSlot.h)
	if coverSlot.listMode || cardH <= 0 {
		cardH = 110
	}
	defaultW := float64(coverSlot.w)
	if coverSlot.listMode || defaultW <= 0 {
		defaultW = 90
	}

	cardWidths := make([]float64, len(childPages))
	for i, p := range childPages {
		cw := defaultW
		if p.Width > 0 && p.Height > 0 {
			cw = clampFloat(cardH*float64(p.Width)/float64(p.Height), cardH*0.55, cardH*1.6, defaultW)
		}
		cardWidths[i] = math.Round(cw)
	}

	minX := float64(padX)
	if canvasW <= 0 {
		canvasW = float64(spec.DefaultWidth)
	}
	placements := layoutFanPages(coverSlot, cardWidths, cardH, canvasW, minX, cardGap)

	transitionsEnabled := spec.EnableTransitions == nil || spec.EnableTransitions()
	colors := ui.ColorsOf(cx)
	children := make([]nsgocore.Node, 0, len(childPages)+2)

	children = append(children, nsgocore.View{
		TestID:  "gallery-pages-backdrop",
		NoFocus: true,
		StyleFunc: func() nsgocore.Style {
			st := nsgocore.Style{
				Position:   nsgocore.Absolute,
				Top:        nsgocore.Pt(0),
				Left:       nsgocore.Pt(0),
				Right:      nsgocore.Pt(0),
				Bottom:     nsgocore.Pt(0),
				Background: colors.Background().Faded(0.78),
			}
			if transitionsEnabled {
				st.Transition = nsgocore.Transition{
					Duration:   180 * time.Millisecond,
					Easing:     nsgocore.Curve{X1: 0.22, Y1: 1, X2: 0.36, Y2: 1},
					Properties: nsgocore.TransitionOpacity,
				}
			}
			if !pagesExpanded.Get() {
				st.Opacity = nsgocore.Alpha(0)
			} else {
				st.Opacity = nsgocore.Alpha(1)
			}
			return st
		},
		OnPress: func(nsgocore.PressEvent) {
			if focusGallery != nil {
				focusGallery()
			}
			if closePagesOverlay != nil {
				closePagesOverlay()
			}
		},
	})

	for i, page := range childPages {
		children = append(children, renderFanPageCard(
			cx, spec, page, i, coverSlot, placements[i], pagesExpanded.Get, transitionsEnabled, focusGallery,
		))
	}

	if coverItem != nil && !coverSlot.listMode {
		children = append(children, renderOverlayCoverCard(cx, spec, *coverItem, coverSlot, closePagesOverlay, focusGallery, transitionsEnabled))
	}

	return nsgocore.View{
		TestID: "gallery-pages-overlay-" + coverID,
		Style: nsgocore.Style{
			Position: nsgocore.Absolute,
			Top:      nsgocore.Pt(0),
			Left:     nsgocore.Pt(0),
			Right:    nsgocore.Pt(0),
			Bottom:   nsgocore.Pt(0),
		},
		Children: children,
	}
}

func renderOverlayCoverCard(
	cx *nsgocore.Scope,
	spec *Spec,
	cover Item,
	slot visibleSlotItem,
	closePagesOverlay func(),
	focusGallery func(),
	transitionsEnabled bool,
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	selFn := func() bool {
		return spec.IsSelected != nil && spec.IsSelected(cover.ID)
	}
	thumbInner := thumb.Render(cx, thumb.Spec{
		ImagePath:       cover.ImagePath,
		Ext:             cover.Extension,
		MediaKind:       cover.MediaKind,
		DocSize:         nsgocore.Points(max(36.0, min(slot.w, slot.h)*0.44)),
		ResolveFileIcon: spec.ResolveFileIcon,
	})
	label := ""
	if spec.VariantToggleLabel != nil {
		label = spec.VariantToggleLabel(true)
	}
	topLeft := cover.MediaKind != "video" && cover.MediaKind != "audio"
	return nsgocore.View{
		TestID:  "gallery-pages-cover-" + cover.ID,
		Label:   cover.Name,
		NoFocus: true,
		StyleFunc: func() nsgocore.Style {
			bg := colors.Surface()
			if cover.ImagePath == "" {
				bg = nsgocore.Transparent
			}
			return nsgocore.Style{
				Position:     nsgocore.Absolute,
				Left:         nsgocore.Pt(nsgocore.Points(slot.x)),
				Top:          nsgocore.Pt(nsgocore.Points(slot.y)),
				Width:        nsgocore.Pt(nsgocore.Points(slot.w)),
				Height:       nsgocore.Pt(nsgocore.Points(slot.h)),
				CornerRadius: 8,
				Overflow:     nsgocore.Hidden,
				Background:   bg,
			}
		},
		OnPress: func(ev nsgocore.PressEvent) {
			if focusGallery != nil {
				focusGallery()
			}
			isRange := ev.Modifiers.Shift
			additive := ev.Modifiers.Control || ev.Modifiers.Platform
			if spec.SelectItem != nil {
				spec.SelectItem(cover.ID, additive, isRange)
			}
			if spec.OnActivate != nil && (ev.Clicks >= 2 || (spec.SingleClickActivate && !additive && !isRange)) {
				spec.OnActivate(cover.ID)
			}
		},
		Children: []nsgocore.Node{
			thumbInner,
			appui.PagesTogglePill(cx, appui.PagesTogglePillSpec{
				TestID:            "gallery-pages-cover-toggle-" + cover.ID,
				ItemID:            cover.ID,
				Count:             cover.VariantCount + 1,
				Label:             label,
				Overlay:           true,
				TopLeft:           topLeft,
				Expanded:          true,
				EnableTransitions: transitionsEnabled,
				OnToggle: func() {
					if closePagesOverlay != nil {
						closePagesOverlay()
					}
				},
			}),
			appui.SelectionRingOverlay(cx, cover.ID, 8, selFn, nil),
		},
	}
}

func renderFanPageCard(
	cx *nsgocore.Scope,
	spec *Spec,
	page Item,
	index int,
	coverSlot visibleSlotItem,
	pos fanPagePlacement,
	isExpanded func() bool,
	transitionsEnabled bool,
	focusGallery func(),
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	pageID := page.ID
	selFn := func() bool {
		return spec.IsSelected != nil && spec.IsSelected(pageID)
	}

	thumbInner := thumb.Render(cx, thumb.Spec{
		ImagePath:       page.ImagePath,
		Ext:             page.Extension,
		MediaKind:       page.MediaKind,
		DocSize:         nsgocore.Points(max(32.0, min(pos.w, pos.h)*0.44)),
		ResolveFileIcon: spec.ResolveFileIcon,
	})

	startDX := float64(coverSlot.x) - pos.x
	startDY := float64(coverSlot.y) - pos.y
	dur := time.Duration(190+min(index, 5)*22) * time.Millisecond

	return nsgocore.View{
		TestID:  "gallery-item-" + pageID,
		Label:   page.Name,
		NoFocus: true,
		Style: nsgocore.Style{
			Position:     nsgocore.Absolute,
			Left:         nsgocore.Pt(nsgocore.Points(pos.x)),
			Top:          nsgocore.Pt(nsgocore.Points(pos.y)),
			Width:        nsgocore.Pt(nsgocore.Points(pos.w)),
			Height:       nsgocore.Pt(nsgocore.Points(pos.h)),
			CornerRadius: 8,
			Overflow:     nsgocore.Hidden,
		},
		StyleFunc: func() nsgocore.Style {
			bg := colors.Surface()
			if page.ImagePath == "" {
				bg = nsgocore.Transparent
			}
			st := nsgocore.Style{
				Background: bg,
				Hover: &nsgocore.Style{
					Transform: nsgocore.Transform{Scale: 1.04, TranslateY: -3},
				},
			}
			if transitionsEnabled {
				st.Transition = nsgocore.Transition{
					Duration:   dur,
					Easing:     nsgocore.Curve{X1: 0.22, Y1: 1, X2: 0.36, Y2: 1},
					Properties: nsgocore.TransitionOpacity | nsgocore.TransitionTransform,
				}
			}
			if !isExpanded() {
				st.Opacity = nsgocore.Alpha(0)
				st.Transform = nsgocore.Transform{
					TranslateX: nsgocore.Points(startDX),
					TranslateY: nsgocore.Points(startDY),
					Scale:      0.88,
				}
			} else {
				st.Opacity = nsgocore.Alpha(1)
				st.Transform = nsgocore.Transform{
					Rotate: pos.rot,
					Scale:  1,
				}
			}
			return st
		},
		OnPress: func(ev nsgocore.PressEvent) {
			if focusGallery != nil {
				focusGallery()
			}
			isRange := ev.Modifiers.Shift
			additive := ev.Modifiers.Control || ev.Modifiers.Platform
			if spec.SelectItem != nil {
				spec.SelectItem(pageID, additive, isRange)
			}
			if spec.OnActivate != nil && (ev.Clicks >= 2 || (spec.SingleClickActivate && !additive && !isRange)) {
				spec.OnActivate(pageID)
			}
		},
		OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
			if spec.IsSelected != nil && !spec.IsSelected(pageID) && spec.SelectItem != nil {
				spec.SelectItem(pageID, false, false)
			}
			if spec.OnItemContextMenu != nil {
				spec.OnItemContextMenu(page, ev.PagePosition)
			}
		},
		Children: []nsgocore.Node{
			thumbInner,
			appui.SelectionRingOverlay(cx, pageID, 8, selFn, nil),
		},
	}
}
