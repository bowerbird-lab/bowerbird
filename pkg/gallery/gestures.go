package gallery

import (
	"math"
	"slices"
	"time"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

func handleCanvasWheel(spec *Spec, st *gpuCanvasState, activePagesID *nsgocore.Signal[string], ev nsgocore.WheelEvent) {
	if activePagesID != nil && activePagesID.Get() != "" {
		return
	}
	if st.scene.mode == ModeFreeform {
		zoomGesture := ev.Modifiers.Platform || ev.Modifiers.Control
		if zoomGesture {
			factor := math.Exp(float64(ev.Delta.Y) * 0.0045)
			st.cam.ZoomAroundScreen(factor, float64(ev.Position.X), float64(ev.Position.Y), false)
			st.markDirty()
			return
		}
		dx, dy := float64(ev.Delta.X), float64(ev.Delta.Y)
		if ev.Modifiers.Shift && !ev.Touchpad && dx == 0 {
			dx, dy = dy, 0
		}
		st.cam.PanByScreenDelta(dx, dy, false)
		if ev.Phase == nsgocore.GestureEnded && (math.Abs(float64(ev.Velocity.X)) > 10 || math.Abs(float64(ev.Velocity.Y)) > 10) {
			st.cam.StartFling(float64(ev.Velocity.X), float64(ev.Velocity.Y))
		}
		if st.marquee.active && st.onMarqueeScroll != nil {
			st.onMarqueeScroll()
		}
		st.markDirty()
		return
	}

	if (ev.Modifiers.Platform || ev.Modifiers.Control) && spec.RowHeight != nil && spec.SetRowHeight != nil {
		cur := spec.RowHeight()
		var next float64
		if st.scene.mode == ModeGrid {
			deltaCols := 1
			if ev.Delta.Y > 0 {
				deltaCols = -1
			}
			var changed bool
			next, changed = stepRowHeightForGridCols(cur, deltaCols, spec.ZoomBounds)
			if !changed {
				return
			}
		} else {
			base := cur
			if st.wheelZoomRowHActive && math.Abs(st.wheelZoomRowHBase-cur) < 1e-2 {
				base = st.wheelZoomRowHAccum
			}
			factor := math.Exp(float64(ev.Delta.Y) * 0.0045)
			next = ClampRowHeight(base*factor, spec.ZoomBounds)
			st.wheelZoomRowHActive = true
			st.wheelZoomRowHBase = cur
			st.wheelZoomRowHAccum = next
			if math.Abs(next-cur) < 0.01 {
				return
			}
			st.wheelZoomRowHBase = next
		}
		spec.SetRowHeight(next, true)
		st.markDirty()
		return
	}

	st.cam.PanByScreenDelta(0, float64(ev.Delta.Y), false)
	if ev.Phase == nsgocore.GestureEnded && math.Abs(float64(ev.Velocity.Y)) > 20 {
		st.cam.StartFling(0, float64(ev.Velocity.Y))
	}
	if st.marquee.active && st.onMarqueeScroll != nil {
		st.onMarqueeScroll()
	}
	st.markDirty()
}

var (
	canvasPinchBaseScale float64 = 1.0
	canvasPinchActive    bool
)

func handleCanvasPinch(spec *Spec, st *gpuCanvasState, activePagesID *nsgocore.Signal[string], ev nsgocore.GestureEvent) {
	if activePagesID != nil && activePagesID.Get() != "" {
		return
	}
	switch ev.Phase {
	case nsgocore.GestureBegan:
		canvasPinchActive = true
		canvasPinchBaseScale = 1.0
	case nsgocore.GestureChanged:
		if ev.Value <= 0 {
			return
		}
		if !canvasPinchActive || canvasPinchBaseScale <= 0 {
			canvasPinchActive = true
			canvasPinchBaseScale = 1.0
		}
		rel := float64(ev.Value) / canvasPinchBaseScale
		if st.scene.mode == ModeFreeform {
			canvasPinchBaseScale = float64(ev.Value)
			st.cam.ZoomAroundScreen(rel, float64(ev.Position.X), float64(ev.Position.Y), true)
			st.markDirty()
			return
		}
		if spec.RowHeight == nil || spec.SetRowHeight == nil {
			return
		}
		if st.scene.mode == ModeGrid {
			const (
				zoomInThreshold  = 1.12
				zoomOutThreshold = 0.89
			)
			if rel >= zoomInThreshold || rel <= zoomOutThreshold {
				deltaCols := 1
				if rel >= zoomInThreshold {
					deltaCols = -1
				}
				cur := spec.RowHeight()
				if next, changed := stepRowHeightForGridCols(cur, deltaCols, spec.ZoomBounds); changed {
					canvasPinchBaseScale = float64(ev.Value)
					spec.SetRowHeight(next, false)
					st.markDirty()
				}
			}
			return
		}
		cur := spec.RowHeight()
		next := ClampRowHeight(cur*rel, spec.ZoomBounds)
		if math.Abs(next-cur) >= 0.01 {
			canvasPinchBaseScale = float64(ev.Value)
			spec.SetRowHeight(next, false)
			st.markDirty()
		}
	case nsgocore.GestureEnded, nsgocore.GestureCancelled:
		canvasPinchActive = false
		canvasPinchBaseScale = 1.0
		if spec.FlushRowHeight != nil {
			spec.FlushRowHeight()
		}
	}
}

func renderGestureLayer(
	cx *nsgocore.Scope,
	spec *Spec,
	st *gpuCanvasState,
	activePagesID *nsgocore.Signal[string],
	closePagesOverlay func(),
	focusGallery func(),
	modeMemo *nsgocore.Memo[string],
) nsgocore.Node {
	var (
		panKind         int
		lastPanTX       float64
		lastPanTY       float64
		lastMouseX      float64
		lastMouseY      float64
		marqueeActive       bool
		marqueePending      bool
		marqueeClearedEmpty bool
		marqueeStartWX      float64
		marqueeStartWY      float64
		marqueeStartSX      float64
		marqueeStartSY      float64
		marqueeAdditive     bool
		marqueeBase         []string
		marqueeBaseSet      map[string]bool
		freeformDrag    bool
		dragStartWX     float64
		dragStartWY     float64
		pointerDragItem  bool
		freeformDragIDs  []string
		freeformDragSkip map[string]bool
		middlePanActive  bool
		spacePanActive   bool
		viewOriginX      float64
		viewOriginY     float64
		hasViewOrigin   bool
		pressDownX         float64
		pressDownY         float64
		pressDownValid     bool
		pendingMouseClick  bool
		mouseDownX         float64
		mouseDownY         float64
		mouseDownClicks    int
		mouseDownModifiers nsgocore.Modifiers
		suppressNextPress  bool
		suppressPressUntil time.Time
	)

	recordViewOrigin := func(pos, page nsgocore.Point) {
		if page == (nsgocore.Point{}) && pos != (nsgocore.Point{}) {
			return
		}
		viewOriginX = float64(page.X - pos.X)
		viewOriginY = float64(page.Y - pos.Y)
		hasViewOrigin = true
	}

	panLocalPos := func(ev nsgocore.PanEvent) (float64, float64) {
		if hasViewOrigin && (ev.PagePosition != (nsgocore.Point{}) || ev.Position == (nsgocore.Point{})) {
			return float64(ev.PagePosition.X) - viewOriginX, float64(ev.PagePosition.Y) - viewOriginY
		}
		return float64(ev.Position.X), float64(ev.Position.Y)
	}

	const (
		panNone              = 0
		panCanvas            = 1
		panFreeform          = 2
		panExternal          = 3
		scrollbarGutterWidth = 20.0
	)

	inScrollbarGutter := func(px float64) bool {
		return modeMemo.Get() != ModeFreeform && st.cam.MaxScrollY() > 1 && st.cam.vpW > 40 && px >= st.cam.vpW-scrollbarGutterWidth
	}

	motionOn := func() bool {
		return animationsEnabled(cx, spec)
	}

	touchEnabled := func() bool {
		if spec.EnableTouch != nil {
			return spec.EnableTouch()
		}
		return spec.SingleClickActivate
	}

	updateMarqueeSelection := func(curSX, curSY float64) {
		st.marqueePointerX = curSX
		st.marqueePointerY = curSY
		sx0, sy0 := st.cam.WorldToScreen(marqueeStartWX, marqueeStartWY)
		visX0, visY0 := sx0, sy0
		visX1, visY1 := curSX, curSY
		querySX, querySY := curSX, curSY
		if st.cam.vpW > 0 && st.cam.vpH > 0 {
			visX0 = clampFloat(visX0, -4, st.cam.vpW+4, visX0)
			visY0 = clampFloat(visY0, -4, st.cam.vpH+4, visY0)
			visX1 = clampFloat(visX1, -4, st.cam.vpW+4, visX1)
			visY1 = clampFloat(visY1, -4, st.cam.vpH+4, visY1)
			querySX = clampFloat(querySX, 0, st.cam.vpW, querySX)
			querySY = clampFloat(querySY, 0, st.cam.vpH, querySY)
		}
		bx := math.Min(visX0, visX1)
		by := math.Min(visY0, visY1)
		bw := math.Abs(visX1 - visX0)
		bh := math.Abs(visY1 - visY0)
		nextMarquee := marqueeOverlayState{
			active: true,
			x:      bx,
			y:      by,
			w:      bw,
			h:      bh,
		}
		if st.marquee != nextMarquee {
			st.marquee = nextMarquee
			st.markDirty()
		}

		if spec.SetSelection == nil {
			return
		}
		curWX, curWY := st.cam.ScreenToWorld(querySX, querySY)
		minWX := float32(math.Min(marqueeStartWX, curWX))
		minWY := float32(math.Min(marqueeStartWY, curWY))
		maxWX := float32(math.Max(marqueeStartWX, curWX))
		maxWY := float32(math.Max(marqueeStartWY, curWY))
		hits := st.scene.QueryWorldRect(minWX, minWY, maxWX, maxWY, st.marqueeHitsScratch[:0])
		st.marqueeHitsScratch = hits
		next := st.marqueeNextScratch[:0]
		if marqueeAdditive {
			next = append(next, marqueeBase...)
			for _, idx := range hits {
				if idx >= 0 && idx < len(st.scene.nodes) {
					id := st.scene.nodes[idx].id
					if id != "" && !marqueeBaseSet[id] {
						next = append(next, id)
					}
				}
			}
		} else {
			for _, idx := range hits {
				if idx >= 0 && idx < len(st.scene.nodes) {
					id := st.scene.nodes[idx].id
					if id != "" {
						next = append(next, id)
					}
				}
			}
		}
		st.marqueeNextScratch = next
		changed := st.scene.SyncSelection(next)
		if len(next) == 0 && !marqueeAdditive && spec.ClearSelect != nil {
			if changed || !marqueeClearedEmpty {
				marqueeClearedEmpty = true
				spec.ClearSelect()
			}
			return
		}
		if !changed {
			return
		}
		marqueeClearedEmpty = false
		pushed := slices.Clone(next)
		if len(pushed) > 0 {
			st.hasLocalSel = true
			st.lastLocalSel = pushed
		} else {
			st.hasLocalSel = false
			st.lastLocalSel = nil
		}
		spec.SetSelection(pushed)
	}

	canDropTarget := func(targetID string, draggedIDs []string) bool {
		if targetID == "" {
			return false
		}
		if spec.CanDropOnItem != nil && !spec.CanDropOnItem() {
			return false
		}
		if spec.CanDropTarget != nil && !spec.CanDropTarget(targetID, draggedIDs) {
			return false
		}
		return true
	}

	buildFreeformDragSkip := func(ids []string) map[string]bool {
		skip := make(map[string]bool, len(ids))
		for _, id := range ids {
			skip[id] = true
		}
		return skip
	}

	updateFreeformDrag := func(curX, curY float64) {
		st.freeformDragX = curX
		st.freeformDragY = curY
		wx, wy := st.cam.ScreenToWorld(curX, curY)
		st.scene.MoveFreeformDrag(wx-dragStartWX, wy-dragStartWY)
		if spec.OnDropItems != nil {
			targetID := ""
			if hit := st.scene.HitTestExcluding(curX, curY, st.cam, freeformDragSkip); hit != nil && canDropTarget(hit.id, freeformDragIDs) {
				targetID = hit.id
			}
			st.scene.SetDropTarget(targetID, motionOn())
		}
		st.markDirty()
	}

	st.onMarqueeScroll = func() {
		if marqueeActive {
			updateMarqueeSelection(st.marqueePointerX, st.marqueePointerY)
		}
	}
	st.onFreeformDragScroll = func() {
		if freeformDrag {
			updateFreeformDrag(st.freeformDragX, st.freeformDragY)
		}
	}
	st.finishSpacePan = func() {
		if spacePanActive {
			spacePanActive = false
			pendingMouseClick = false
			if panKind == panCanvas {
				panKind = panNone
			}
			st.cam.SetDragging(false)
			suppressNextPress = true
			suppressPressUntil = time.Now().Add(80 * time.Millisecond)
		}
		st.updateFreeformCursor(false)
	}
	cx.Cleanup(func() {
		st.onMarqueeScroll = nil
		st.onFreeformDragScroll = nil
		st.finishSpacePan = nil
		st.freeformDragActive = false
		freeformDragSkip = nil
	})

	handlePress := func(px, py float64, clicks int, mods nsgocore.Modifiers) {
		if focusGallery != nil {
			focusGallery()
		}
		if activePagesID != nil && activePagesID.Get() != "" {
			return
		}
		hit := st.scene.HitTestScreen(px, py, st.cam)
		if hit != nil {
			isRange := mods.Shift
			inMulti := spec.MultiSelect != nil && spec.MultiSelect()
			additive := mods.Control || mods.Platform || inMulti
			if spec.SelectItem != nil {
				spec.SelectItem(hit.id, additive, isRange)
			}
			if !inMulti && spec.OnActivate != nil && (clicks >= 2 || (spec.SingleClickActivate && !additive && !isRange)) {
				spec.OnActivate(hit.id)
			}
			st.markDirty()
			return
		}
		if closePagesOverlay != nil {
			closePagesOverlay()
		}
		if spec.ClearSelect != nil {
			spec.ClearSelect()
		}
		if modeMemo.Get() == ModeFreeform && clicks >= 2 {
			if minX, minY, maxX, maxY, ok := st.scene.WorldBounds(); ok {
				st.cam.FitWorldBounds(minX, minY, maxX, maxY, 60, motionOn())
			}
		}
		st.markDirty()
	}

	return nsgocore.View{
		TestID: "gallery-gpu-input",
		Style: nsgocore.Style{
			Position:   nsgocore.Absolute,
			Top:        nsgocore.Pt(0),
			Left:       nsgocore.Pt(0),
			Right:      nsgocore.Pt(0),
			Bottom:     nsgocore.Pt(0),
			Background: nsgocore.Transparent,
			ZIndex:     1,
		},
		StyleFunc: func() nsgocore.Style {
			if st.cursor == nil || modeMemo.Get() != ModeFreeform {
				return nsgocore.Style{}
			}
			return nsgocore.Style{Cursor: st.cursor.Get()}
		},
		OnPress: func(ev nsgocore.PressEvent) {
			recordViewOrigin(ev.Position, ev.PagePosition)
			pressDownValid = false
			pendingMouseClick = false
			if suppressNextPress {
				suppressNextPress = false
				if suppressPressUntil.IsZero() || time.Now().Before(suppressPressUntil) {
					suppressPressUntil = time.Time{}
					return
				}
				suppressPressUntil = time.Time{}
			}
			if marqueeActive || pointerDragItem || freeformDrag || middlePanActive || spacePanActive || panKind != panNone {
				return
			}
			handlePress(float64(ev.Position.X), float64(ev.Position.Y), ev.Clicks, ev.Modifiers)
		},
		OnLongPress: func(ev nsgocore.PressEvent) {
			recordViewOrigin(ev.Position, ev.PagePosition)
			if !touchEnabled() || (activePagesID != nil && activePagesID.Get() != "") {
				return
			}
			pendingMouseClick = false
			hit := st.scene.HitTestScreen(float64(ev.Position.X), float64(ev.Position.Y), st.cam)
			if hit != nil {
				if spec.IsSelected != nil && !spec.IsSelected(hit.id) && spec.SelectItem != nil {
					spec.SelectItem(hit.id, false, false)
				}
				if spec.OnItemContextMenu != nil {
					var it Item
					if spec.ItemAt != nil {
						it = spec.ItemAt(hit.index, hit.id)
					} else {
						it = Item{ID: hit.id, Name: hit.name}
					}
					spec.OnItemContextMenu(it, ev.PagePosition)
				}
				st.markDirty()
				return
			}
			if spec.OnBackgroundContextMenu != nil {
				spec.OnBackgroundContextMenu(ev.PagePosition)
			}
		},
		OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
			recordViewOrigin(ev.Position, ev.PagePosition)
			if activePagesID != nil && activePagesID.Get() != "" {
				return
			}
			hit := st.scene.HitTestScreen(float64(ev.Position.X), float64(ev.Position.Y), st.cam)
			if hit != nil {
				if spec.IsSelected != nil && !spec.IsSelected(hit.id) && spec.SelectItem != nil {
					spec.SelectItem(hit.id, false, false)
				}
				if spec.OnItemContextMenu != nil {
					var it Item
					if spec.ItemAt != nil {
						it = spec.ItemAt(hit.index, hit.id)
					} else {
						it = Item{ID: hit.id, Name: hit.name}
					}
					spec.OnItemContextMenu(it, ev.PagePosition)
				}
				st.markDirty()
				return
			}
			if spec.OnBackgroundContextMenu != nil {
				spec.OnBackgroundContextMenu(ev.PagePosition)
			}
		},
		OnPan: func(ev nsgocore.PanEvent) {
			if middlePanActive || spacePanActive || (activePagesID != nil && activePagesID.Get() != "") {
				return
			}
			if ev.Pointer == nsgocore.PointerTouch && !touchEnabled() {
				return
			}
			mode := modeMemo.Get()
			isTouch := touchEnabled() && (ev.Pointer == nsgocore.PointerTouch || spec.SingleClickActivate)
			switch ev.Phase {
			case nsgocore.GestureBegan:
				pendingMouseClick = false
				lastPanTX = float64(ev.Translation.X)
				lastPanTY = float64(ev.Translation.Y)
				curX, curY := panLocalPos(ev)
				panKind = panNone
				pointerDragItem = false
				if isTouch {
					if mode == ModeFreeform {
						startX, startY := curX-float64(ev.Translation.X), curY-float64(ev.Translation.Y)
						hit := st.scene.HitTestScreen(startX, startY, st.cam)
						if hit != nil && hit.selected {
							ids := []string{hit.id}
							if spec.SelectedIDs != nil {
								if sel := spec.SelectedIDs(); len(sel) > 0 {
									ids = sel
								}
							}
							dragStartWX, dragStartWY = st.cam.ScreenToWorld(curX, curY)
							freeformDragIDs = ids
							freeformDragSkip = buildFreeformDragSkip(ids)
							st.scene.BeginFreeformDrag(ids)
							panKind = panFreeform
							freeformDrag = true
							st.freeformDragActive = true
							st.freeformDragX = curX
							st.freeformDragY = curY
							st.markDirty()
							return
						}
					}
					panKind = panCanvas
					st.cam.SetDragging(true)
					return
				}

				if marqueePending || marqueeActive {
					pressDownValid = false
					return
				}
				startX, startY := curX-float64(ev.Translation.X), curY-float64(ev.Translation.Y)
				if pressDownValid {
					startX, startY = pressDownX, pressDownY
					pressDownValid = false
				}
				hit := st.scene.HitTestScreen(startX, startY, st.cam)
				if hit != nil {
					if mode == ModeFreeform {
						if !hit.selected && spec.SelectItem != nil {
							spec.SelectItem(hit.id, false, false)
							st.scene.SyncSelection([]string{hit.id})
						}
						ids := []string{hit.id}
						if spec.SelectedIDs != nil {
							if sel := spec.SelectedIDs(); len(sel) > 0 {
								ids = sel
							}
						}
						dragStartWX, dragStartWY = st.cam.ScreenToWorld(curX, curY)
						freeformDragIDs = ids
						freeformDragSkip = buildFreeformDragSkip(ids)
						st.scene.BeginFreeformDrag(ids)
						panKind = panFreeform
						freeformDrag = true
						st.freeformDragActive = true
						st.freeformDragX = curX
						st.freeformDragY = curY
						st.markDirty()
					} else if spec.OnDragStart != nil {
						if spec.OnDragStart(hit.id, func() {
							panKind = panNone
							pointerDragItem = false
							st.clearValueDrag()
						}) {
							panKind = panExternal
							pointerDragItem = true
						}
					}
				}
			case nsgocore.GestureChanged:
				dx := float64(ev.Translation.X) - lastPanTX
				dy := float64(ev.Translation.Y) - lastPanTY
				lastPanTX = float64(ev.Translation.X)
				lastPanTY = float64(ev.Translation.Y)
				if panKind == panCanvas {
					if mode == ModeFreeform {
						st.cam.PanByScreenDelta(dx, dy, true)
					} else {
						st.cam.PanByScreenDelta(0, dy, true)
					}
					st.markDirty()
				} else if panKind == panFreeform && freeformDrag {
					curX, curY := panLocalPos(ev)
					updateFreeformDrag(curX, curY)
				}
			case nsgocore.GestureEnded, nsgocore.GestureCancelled:
				if marqueeActive || panKind != panNone || freeformDrag || pointerDragItem {
					suppressNextPress = true
					suppressPressUntil = time.Now().Add(80 * time.Millisecond)
				}
				marqueePending = false
				pressDownValid = false
				if panKind == panCanvas {
					if mode == ModeFreeform {
						st.cam.StartFling(float64(ev.Velocity.X), float64(ev.Velocity.Y))
					} else {
						st.cam.StartFling(0, float64(ev.Velocity.Y))
					}
					st.markDirty()
				} else if panKind == panFreeform && freeformDrag {
					linkTarget := st.scene.dropID
					dragIDs := slices.Clone(freeformDragIDs)
					freeformDrag = false
					freeformDragIDs = nil
					freeformDragSkip = nil
					st.freeformDragActive = false
					st.scene.SetDropTarget("", motionOn())
					if ev.Phase == nsgocore.GestureEnded && linkTarget != "" && canDropTarget(linkTarget, dragIDs) && spec.OnDropItems != nil {
						st.scene.CancelFreeformDrag(false)
						spec.OnDropItems(linkTarget, dragIDs)
					} else if ev.Phase == nsgocore.GestureCancelled {
						st.scene.CancelFreeformDrag(motionOn())
					} else {
						moves := st.scene.EndFreeformDrag()
						if len(moves) > 0 && spec.OnFreeformMove != nil {
							spec.OnFreeformMove(moves)
						}
					}
					st.markDirty()
				}
				panKind = panNone
				pointerDragItem = false
			}
		},
		OnMouseDown: func(ev nsgocore.MouseButtonEvent) {
			recordViewOrigin(ev.Position, ev.PagePosition)
			pressDownValid = false
			pendingMouseClick = false
			suppressNextPress = false
			suppressPressUntil = time.Time{}
			if freeformDrag {
				st.scene.CancelFreeformDrag(false)
				freeformDrag = false
				freeformDragIDs = nil
				freeformDragSkip = nil
				st.freeformDragActive = false
				st.scene.SetDropTarget("", motionOn())
				st.markDirty()
			}
			st.clearValueDrag()
			if panKind == panCanvas {
				st.cam.SetDragging(false)
			}
			panKind = panNone
			pointerDragItem = false
			if activePagesID != nil && activePagesID.Get() != "" {
				return
			}
			px, py := float64(ev.Position.X), float64(ev.Position.Y)
			lastMouseX, lastMouseY = px, py
			st.lastMouseX, st.lastMouseY = px, py
			marqueePending = false
			marqueeClearedEmpty = false
			if marqueeActive {
				marqueeActive = false
				st.marquee.active = false
				marqueeBase = nil
				marqueeBaseSet = nil
				st.hasLocalSel = false
				st.lastLocalSel = nil
			}
			if modeMemo.Get() == ModeFreeform && (ev.Button == nsgocore.MouseButtonMiddle || (ev.Button == nsgocore.MouseButtonLeft && st.spaceHeld)) {
				if focusGallery != nil {
					focusGallery()
				}
				if ev.Button == nsgocore.MouseButtonLeft {
					spacePanActive = true
					st.spacePanned = true
				} else {
					middlePanActive = true
				}
				panKind = panCanvas
				st.cam.SetDragging(true)
				st.updateFreeformCursor(true)
				return
			}
			if ev.Button != nsgocore.MouseButtonLeft {
				return
			}
			if focusGallery != nil {
				focusGallery()
			}
			if st.scrollbarDragging || inScrollbarGutter(px) {
				return
			}
			pendingMouseClick = true
			mouseDownX, mouseDownY = px, py
			mouseDownClicks = ev.Clicks
			mouseDownModifiers = ev.Modifiers
			hit := st.scene.HitTestScreen(px, py, st.cam)
			if hit != nil {
				pressDownX, pressDownY = px, py
				pressDownValid = true
				return
			}
			marqueePending = true
			marqueeActive = false
			marqueeClearedEmpty = false
			marqueeStartSX, marqueeStartSY = px, py
			marqueeStartWX, marqueeStartWY = st.cam.ScreenToWorld(px, py)
			additive := ev.Modifiers.Platform || ev.Modifiers.Control || ev.Modifiers.Shift
			marqueeAdditive = additive
			if additive && spec.SelectedIDs != nil {
				rawBase := spec.SelectedIDs()
				marqueeBaseSet = make(map[string]bool, len(rawBase))
				marqueeBase = make([]string, 0, len(rawBase))
				for _, id := range rawBase {
					if id != "" && !marqueeBaseSet[id] {
						marqueeBaseSet[id] = true
						marqueeBase = append(marqueeBase, id)
					}
				}
			} else {
				marqueeBase = nil
				marqueeBaseSet = nil
			}
		},
		OnMouseMove: func(ev nsgocore.MouseEvent) {
			recordViewOrigin(ev.Position, ev.PagePosition)
			px, py := float64(ev.Position.X), float64(ev.Position.Y)
			dx, dy := px-lastMouseX, py-lastMouseY
			lastMouseX, lastMouseY = px, py
			st.lastMouseX, st.lastMouseY = px, py
			if st.scrollbarDragging {
				marqueePending = false
				marqueeClearedEmpty = false
				if marqueeActive {
					marqueeActive = false
					st.marquee.active = false
					marqueeBase = nil
					marqueeBaseSet = nil
					st.hasLocalSel = false
					st.lastLocalSel = nil
					suppressNextPress = true
					st.markDirty()
				}
				return
			}
			if middlePanActive || spacePanActive {
				expectedBtn := nsgocore.MouseButtonMiddle
				if spacePanActive {
					expectedBtn = nsgocore.MouseButtonLeft
				}
				if ev.PressedButton != 0 && ev.PressedButton != expectedBtn {
					middlePanActive = false
					spacePanActive = false
					panKind = panNone
					st.cam.SetDragging(false)
					st.updateFreeformCursor(false)
					return
				}
				st.cam.PanByScreenDelta(dx, dy, true)
				st.markDirty()
				return
			}
			if marqueePending && !marqueeActive {
				if math.Hypot(px-marqueeStartSX, py-marqueeStartSY) >= 4.0 {
					pendingMouseClick = false
					marqueeActive = true
					if !marqueeAdditive {
						if closePagesOverlay != nil {
							closePagesOverlay()
						}
					}
					updateMarqueeSelection(px, py)
				}
				return
			}
			if marqueeActive {
				updateMarqueeSelection(px, py)
				return
			}
			hit := st.scene.HitTestScreen(px, py, st.cam)
			hid := ""
			if hit != nil {
				hid = hit.id
			}
			if st.scene.SetHovered(hid, motionOn()) {
				st.markDirty()
			}
		},
		OnMouseUp: func(ev nsgocore.MouseButtonEvent) {
			pressDownValid = false
			if middlePanActive && (ev.Button == nsgocore.MouseButtonMiddle || ev.Button == 0) {
				middlePanActive = false
				pendingMouseClick = false
				panKind = panNone
				suppressNextPress = true
				st.cam.SetDragging(false)
				st.updateFreeformCursor(false)
				return
			}
			if spacePanActive && (ev.Button == nsgocore.MouseButtonLeft || ev.Button == 0) {
				spacePanActive = false
				pendingMouseClick = false
				panKind = panNone
				suppressNextPress = true
				st.cam.SetDragging(false)
				st.updateFreeformCursor(false)
				return
			}
			marqueePending = false
			marqueeClearedEmpty = false
			if marqueeActive {
				marqueeActive = false
				pendingMouseClick = false
				st.marquee.active = false
				marqueeBase = nil
				marqueeBaseSet = nil
				st.hasLocalSel = false
				st.lastLocalSel = nil
				suppressNextPress = true
				st.markDirty()
				return
			}
			if pendingMouseClick && (ev.Button == nsgocore.MouseButtonLeft || ev.Button == 0) {
				pendingMouseClick = false
				if !pointerDragItem && !freeformDrag && panKind == panNone {
					px, py := float64(ev.Position.X), float64(ev.Position.Y)
					if math.Hypot(px-mouseDownX, py-mouseDownY) < 8.0 {
						clicks := ev.Clicks
						if clicks <= 0 {
							clicks = mouseDownClicks
						}
						if clicks <= 0 {
							clicks = 1
						}
						suppressNextPress = true
						handlePress(px, py, clicks, mouseDownModifiers)
					}
				}
			}
		},
	}
}
