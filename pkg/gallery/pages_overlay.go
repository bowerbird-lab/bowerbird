package gallery

import (
	"fmt"
	"math"
	"slices"
	"time"

	"bowerbird/pkg/thumb"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	pagesOverlayCardGap      = 12.0
	pagesOverlayCardHeight   = 160.0
	pagesOverlayDefaultWidth = 136.0
	pagesOverlayHeaderTop    = 12.0
	pagesOverlayTopPad       = 56.0
	pagesOverlayBottomPad    = 24.0
)

type pagesOverlayOrigin struct {
	valid bool
	x     float64
	y     float64
	w     float64
	h     float64
}

type pagesCanvasPlacement struct {
	x float64
	y float64
	w float64
	h float64
}

func pagesOverlayCardWidths(pages []Item) []float64 {
	widths := make([]float64, len(pages))
	for i, p := range pages {
		cw := pagesOverlayDefaultWidth
		if p.Width > 0 && p.Height > 0 {
			cw = clampFloat(pagesOverlayCardHeight*float64(p.Width)/float64(p.Height), pagesOverlayCardHeight*0.55, pagesOverlayCardHeight*1.5, pagesOverlayDefaultWidth)
		}
		widths[i] = math.Round(cw)
	}
	return widths
}

func layoutPagesCanvas(cardWidths []float64, cardH, canvasW, padX, topPad, bottomPad, gap float64) ([]pagesCanvasPlacement, float64) {
	n := len(cardWidths)
	out := make([]pagesCanvasPlacement, n)
	if n == 0 {
		return out, topPad + bottomPad
	}
	if padX < 16 {
		padX = 16
	}
	maxX := max(padX+cardWidths[0], canvasW-padX)
	x := padX
	y := topPad
	col := 0
	for i, w := range cardWidths {
		if col > 0 && x+w > maxX {
			x = padX
			y += cardH + gap
			col = 0
		}
		out[i] = pagesCanvasPlacement{x: x, y: y, w: w, h: cardH}
		x += w + gap
		col++
	}
	return out, y + cardH + bottomPad
}

func orderedOverlayPages(spec *Spec, coverID string) (*Item, []Item) {
	if spec == nil || spec.VariantPagesAt == nil || coverID == "" {
		return nil, nil
	}
	allPages := spec.VariantPagesAt(coverID)
	var coverItem *Item
	orderedPages := make([]Item, 0, len(allPages))
	for i := range allPages {
		if allPages[i].ID == coverID {
			cp := allPages[i]
			coverItem = &cp
			orderedPages = append(orderedPages, cp)
			break
		}
	}
	for i := range allPages {
		if allPages[i].ID != "" && allPages[i].ID != coverID {
			orderedPages = append(orderedPages, allPages[i])
		}
	}
	if len(orderedPages) == 0 || (coverItem != nil && len(orderedPages) <= 1) {
		return nil, nil
	}
	return coverItem, orderedPages
}

func stepPagesOverlaySelection(spec *Spec, coverID string, delta int) bool {
	if spec == nil || spec.SelectItem == nil || coverID == "" {
		return false
	}
	_, ordered := orderedOverlayPages(spec, coverID)
	if len(ordered) <= 1 {
		return false
	}
	var sel []string
	if spec.SelectedIDs != nil {
		sel = spec.SelectedIDs()
	}
	curIdx := -1
	for i := range ordered {
		if slices.Contains(sel, ordered[i].ID) {
			curIdx = i
			break
		}
	}
	if curIdx < 0 && spec.IsSelected != nil {
		for i := range ordered {
			if spec.IsSelected(ordered[i].ID) {
				curIdx = i
				break
			}
		}
	}
	next := 0
	if curIdx >= 0 {
		next = (curIdx + delta) % len(ordered)
		if next < 0 {
			next += len(ordered)
		}
	}
	spec.SelectItem(ordered[next].ID, false, false)
	return true
}

func renderPagesOverlay(
	cx *nsgocore.Scope,
	spec *Spec,
	activePagesID *nsgocore.Signal[string],
	pagesExpanded *nsgocore.Signal[bool],
	origin pagesOverlayOrigin,
	closePagesOverlay func(),
	focusGallery func(),
	canvasW float64,
	overlayH float64,
	padX float32,
) nsgocore.Node {
	if spec == nil || spec.VariantPagesAt == nil || activePagesID == nil || pagesExpanded == nil {
		return nil
	}
	coverID := activePagesID.Get()
	if coverID == "" {
		return nil
	}

	coverItem, orderedPages := orderedOverlayPages(spec, coverID)
	if len(orderedPages) == 0 {
		return nil
	}

	if canvasW <= 0 {
		canvasW = float64(spec.DefaultWidth)
	}
	if overlayH <= 0 {
		overlayH = defaultViewportH
	}
	hPad := max(float64(padX), 20.0)
	cardWidths := pagesOverlayCardWidths(orderedPages)
	placements, contentH := layoutPagesCanvas(cardWidths, pagesOverlayCardHeight, canvasW, hPad, pagesOverlayTopPad, pagesOverlayBottomPad, pagesOverlayCardGap)
	canvasH := max(contentH, overlayH)

	if !origin.valid {
		origin = pagesOverlayOrigin{
			valid: true,
			x:     placements[0].x,
			y:     placements[0].y,
			w:     placements[0].w,
			h:     placements[0].h,
		}
	}

	transitionsEnabled := animationsEnabled(cx, spec)
	colors := ui.ColorsOf(cx)

	veil := nsgocore.View{
		TestID:        "gallery-pages-veil",
		NoFocus:       true,
		PointerEvents: nsgocore.PointerEventsNone,
		StyleFunc: func() nsgocore.Style {
			st := nsgocore.Style{
				Position:   nsgocore.Absolute,
				Top:        nsgocore.Pt(0),
				Left:       nsgocore.Pt(0),
				Right:      nsgocore.Pt(0),
				Bottom:     nsgocore.Pt(0),
				Background: colors.Background(),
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
	}

	canvasChildren := make([]nsgocore.Node, 0, len(orderedPages)+1)
	canvasChildren = append(canvasChildren, nsgocore.View{
		TestID:  "gallery-pages-backdrop",
		NoFocus: true,
		Style: nsgocore.Style{
			Position: nsgocore.Absolute,
			Top:      nsgocore.Pt(0),
			Left:     nsgocore.Pt(0),
			Right:    nsgocore.Pt(0),
			Bottom:   nsgocore.Pt(0),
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

	for i, page := range orderedPages {
		if coverItem != nil && page.ID == coverItem.ID {
			canvasChildren = append(canvasChildren, renderOverlayCoverCard(
				cx, spec, page, origin, placements[i], len(orderedPages), pagesExpanded.Get, closePagesOverlay, focusGallery, transitionsEnabled,
			))
		} else {
			canvasChildren = append(canvasChildren, renderOverlayPageCard(
				cx, spec, page, i, origin, placements[i], pagesExpanded.Get, transitionsEnabled, focusGallery,
			))
		}
	}

	scrollArea := nsgocore.Scroll{
		TestID: "gallery-pages-scroll",
		Style:  ui.FillRest,
		Children: []nsgocore.Node{
			nsgocore.View{
				TestID: "gallery-pages-canvas",
				Style: nsgocore.Style{
					Width:  nsgocore.Pct(100),
					Height: nsgocore.Pt(nsgocore.Points(canvasH)),
				},
				Children: canvasChildren,
			},
		},
	}

	title := ""
	if coverItem != nil {
		title = coverItem.Name
	} else if len(orderedPages) > 0 {
		title = orderedPages[0].Name
	}
	closeLabel := ""
	if spec.VariantToggleLabel != nil {
		closeLabel = spec.VariantToggleLabel(true)
	}

	headerBar := nsgocore.View{
		TestID:        "gallery-pages-header",
		PointerEvents: nsgocore.PointerEventsBoxNone,
		Style: nsgocore.Style{
			Position:       nsgocore.Absolute,
			Top:            nsgocore.Pt(pagesOverlayHeaderTop),
			Left:           nsgocore.Pt(nsgocore.Points(hPad)),
			Right:          nsgocore.Pt(nsgocore.Points(hPad)),
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifySpaceBetween,
		},
		StyleFunc: func() nsgocore.Style {
			st := nsgocore.Style{}
			if transitionsEnabled {
				st.Transition = nsgocore.Transition{
					Duration:   180 * time.Millisecond,
					Easing:     nsgocore.Curve{X1: 0.22, Y1: 1, X2: 0.36, Y2: 1},
					Properties: nsgocore.TransitionOpacity | nsgocore.TransitionTransform,
				}
			}
			if !pagesExpanded.Get() {
				st.Opacity = nsgocore.Alpha(0)
				st.Transform = nsgocore.Transform{TranslateY: -8}
			} else {
				st.Opacity = nsgocore.Alpha(1)
				st.Transform = nsgocore.Transform{}
			}
			return st
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				NoFocus: true,
				Style: nsgocore.Style{
					Direction:    nsgocore.Row,
					AlignItems:   nsgocore.AlignCenter,
					Gap:          6,
					Height:       nsgocore.Pt(30),
					Padding:      nsgocore.Symmetric(0, 12),
					CornerRadius: 999,
					BorderWidth:  1,
					MaxWidth:     nsgocore.Pt(360),
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{
						Background:  colors.Surface(),
						BorderColor: colors.Border(),
						Shadows:     []nsgocore.BoxShadow{{Offset: nsgocore.Point{Y: 2}, Blur: 10, Color: nsgocore.RGBA(0, 0.10)}},
					}
				},
				Children: []nsgocore.Node{
					icons.Node(icons.Layers, 13, colors.Muted),
					nsgocore.Text{
						Content:   title,
						MaxLines:  1,
						Style:     nsgocore.Style{FontSize: 12, FontWeight: ui.Medium, FlexShrink: nsgocore.Shrink(1), MinWidth: nsgocore.Pt(0)},
						StyleFunc: appui.Colored(colors.Text),
					},
					nsgocore.Text{
						Content:   fmt.Sprintf("%d", len(orderedPages)),
						MaxLines:  1,
						Style:     nsgocore.Style{FontSize: 11, FontWeight: ui.Semibold, FlexShrink: nsgocore.NoShrink},
						StyleFunc: appui.Colored(colors.Muted),
					},
				},
			},
			nsgocore.View{
				TestID:  "gallery-pages-close",
				Label:   closeLabel,
				Role:    nsgocore.RoleButton,
				NoFocus: true,
				Style: nsgocore.Style{
					Width:          nsgocore.Pt(30),
					Height:         nsgocore.Pt(30),
					CornerRadius:   999,
					BorderWidth:    1,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
					Cursor:         nsgocore.CursorPointer,
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{
						Background:  colors.Surface(),
						BorderColor: colors.Border(),
						Shadows:     []nsgocore.BoxShadow{{Offset: nsgocore.Point{Y: 2}, Blur: 10, Color: nsgocore.RGBA(0, 0.10)}},
						Hover:       &nsgocore.Style{Background: colors.Hover()},
					}
				},
				OnPress: func(nsgocore.PressEvent) {
					if focusGallery != nil {
						focusGallery()
					}
					if closePagesOverlay != nil {
						closePagesOverlay()
					}
				},
				Children: []nsgocore.Node{icons.Node(icons.X, 14, colors.Text)},
			},
		},
	}

	return nsgocore.View{
		TestID: "gallery-pages-overlay-" + coverID,
		Style: nsgocore.Style{
			Position: nsgocore.Absolute,
			Top:      nsgocore.Pt(0),
			Left:     nsgocore.Pt(0),
			Right:    nsgocore.Pt(0),
			Bottom:   nsgocore.Pt(0),
			ZIndex:   20,
			Overflow: nsgocore.Hidden,
		},
		Children: []nsgocore.Node{veil, scrollArea, headerBar},
	}
}

func renderOverlayCoverCard(
	cx *nsgocore.Scope,
	spec *Spec,
	cover Item,
	origin pagesOverlayOrigin,
	pos pagesCanvasPlacement,
	totalCount int,
	isExpanded func() bool,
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
		BlurFn:          spec.PrivacyMode,
		DocSize:         nsgocore.Points(max(36.0, min(pos.w, pos.h)*0.44)),
		ResolveFileIcon: spec.ResolveFileIcon,
	})
	label := ""
	if spec.VariantToggleLabel != nil {
		label = spec.VariantToggleLabel(true)
	}
	topLeft := cover.MediaKind != "video" && cover.MediaKind != "audio"

	startDX := (origin.x + origin.w/2) - (pos.x + pos.w/2)
	startDY := (origin.y + origin.h/2) - (pos.y + pos.h/2)
	startScale := float32(1.0)
	if origin.h > 0 && pos.h > 0 {
		startScale = float32(clampFloat(origin.h/pos.h, 0.55, 1.5, 1.0))
	}

	var dragStarted bool
	return nsgocore.View{
		TestID:  "gallery-pages-cover-" + cover.ID,
		Label:   cover.Name,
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
			if cover.ImagePath == "" {
				bg = nsgocore.Transparent
			}
			st := nsgocore.Style{
				Background: bg,
				Shadows:    []nsgocore.BoxShadow{{Offset: nsgocore.Point{Y: 6}, Blur: 18, Color: nsgocore.RGBA(0, 0.16)}},
				Hover: &nsgocore.Style{
					Transform: nsgocore.Transform{Scale: 1.03, TranslateY: -2},
				},
			}
			if transitionsEnabled {
				st.Transition = nsgocore.Transition{
					Duration:   230 * time.Millisecond,
					Easing:     nsgocore.Curve{X1: 0.22, Y1: 1, X2: 0.36, Y2: 1},
					Properties: nsgocore.TransitionTransform | nsgocore.TransitionOpacity,
				}
			}
			if !isExpanded() {
				st.Transform = nsgocore.Transform{
					TranslateX: nsgocore.Points(startDX),
					TranslateY: nsgocore.Points(startDY),
					Scale:      startScale,
				}
			} else {
				st.Transform = nsgocore.Transform{Scale: 1}
			}
			return st
		},
		OnPan: func(ev nsgocore.PanEvent) {
			if ev.Phase == nsgocore.GestureBegan {
				if spec.OnDragStart != nil {
					dragStarted = spec.OnDragStart(cover.ID, func() {
						dragStarted = false
					})
				}
			} else if ev.Phase == nsgocore.GestureEnded || ev.Phase == nsgocore.GestureCancelled {
				dragStarted = false
			}
		},
		OnPress: func(ev nsgocore.PressEvent) {
			if dragStarted {
				dragStarted = false
				return
			}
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
		OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
			if spec.IsSelected != nil && !spec.IsSelected(cover.ID) && spec.SelectItem != nil {
				spec.SelectItem(cover.ID, false, false)
			}
			if spec.OnItemContextMenu != nil {
				spec.OnItemContextMenu(cover, ev.PagePosition)
			}
		},
		Children: []nsgocore.Node{
			thumbInner,
			appui.PagesTogglePill(cx, appui.PagesTogglePillSpec{
				TestID:            "gallery-pages-cover-toggle-" + cover.ID,
				ItemID:            cover.ID,
				Count:             totalCount,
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

func renderOverlayPageCard(
	cx *nsgocore.Scope,
	spec *Spec,
	page Item,
	index int,
	origin pagesOverlayOrigin,
	pos pagesCanvasPlacement,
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
		BlurFn:          spec.PrivacyMode,
		DocSize:         nsgocore.Points(max(32.0, min(pos.w, pos.h)*0.44)),
		ResolveFileIcon: spec.ResolveFileIcon,
	})

	startDX := clampFloat((origin.x+origin.w/2)-(pos.x+pos.w/2), -360, 360, 0)
	startDY := clampFloat((origin.y+origin.h/2)-(pos.y+pos.h/2), -360, 360, 0)
	dur := time.Duration(200+min(index, 8)*18) * time.Millisecond

	var dragStarted bool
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
					Transform: nsgocore.Transform{Scale: 1.03, TranslateY: -2},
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
					Scale:      0.86,
				}
			} else {
				st.Opacity = nsgocore.Alpha(1)
				st.Transform = nsgocore.Transform{Scale: 1}
			}
			return st
		},
		OnPan: func(ev nsgocore.PanEvent) {
			if ev.Phase == nsgocore.GestureBegan {
				if spec.OnDragStart != nil {
					dragStarted = spec.OnDragStart(pageID, func() {
						dragStarted = false
					})
				}
			} else if ev.Phase == nsgocore.GestureEnded || ev.Phase == nsgocore.GestureCancelled {
				dragStarted = false
			}
		},
		OnPress: func(ev nsgocore.PressEvent) {
			if dragStarted {
				dragStarted = false
				return
			}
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
