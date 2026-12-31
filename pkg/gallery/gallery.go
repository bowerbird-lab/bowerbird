package gallery

import (
	"math"
	"slices"
	"strings"
	"time"

	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/uikit"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func animationsEnabled(cx *nsgocore.Scope, spec *Spec) bool {
	if spec != nil && spec.EnableTransitions != nil && !spec.EnableTransitions() {
		return false
	}
	var mode func() appui.MotionMode
	if spec != nil {
		mode = spec.MotionMode
	}
	return !appui.ResolveReducedMotion(cx, mode, nil)
}

func Render(cx *nsgocore.Scope, rawSpec Spec) nsgocore.Node {
	spec := rawSpec.withDefaults()

	containerWidth := nsgocore.NewSignal[nsgocore.Points](cx, spec.DefaultWidth)
	var hasLayoutWidth bool
	var disposed bool
	var widthTimer *time.Timer
	var stopListAutoScroll func()
	var listAutoScrollActive bool
	var listAutoScrollLast time.Time
	var listDragActive bool
	var listDragViewportY float64
	var pendingWidth nsgocore.Points
	listThrottledSig := nsgocore.NewSignal(cx, false)
	loadedPaths := newLoadedPathLRU(scrollLoadedCacheCap)
	var listMotion *scrollMotion
	var crossZoomStartTimer *time.Timer
	var crossZoomEndTimer *time.Timer
	var crossZoomGen uint64
	cancelCrossZoom := func() {
		crossZoomGen++
		if crossZoomStartTimer != nil {
			crossZoomStartTimer.Stop()
			crossZoomStartTimer = nil
		}
		if crossZoomEndTimer != nil {
			crossZoomEndTimer.Stop()
			crossZoomEndTimer = nil
		}
	}
	var pagesOpenTimer *time.Timer
	var pagesCloseTimer *time.Timer
	cancelPagesTimers := func() {
		if pagesOpenTimer != nil {
			pagesOpenTimer.Stop()
			pagesOpenTimer = nil
		}
		if pagesCloseTimer != nil {
			pagesCloseTimer.Stop()
			pagesCloseTimer = nil
		}
	}
	var prevPlan planState
	var hasPrevPlan bool
	var prefetchedFirstID string
	prefetchedPaths := make(map[string]struct{}, 256)
	var marqueeBase []string
	cx.Cleanup(func() {
		disposed = true
		if stopListAutoScroll != nil {
			stopListAutoScroll()
			stopListAutoScroll = nil
		}
		listAutoScrollActive = false
		listDragActive = false
		cancelCrossZoom()
		cancelPagesTimers()
		if widthTimer != nil {
			widthTimer.Stop()
			widthTimer = nil
		}
		if listMotion != nil {
			listMotion.Dispose()
			listMotion = nil
		}
		prevPlan = planState{}
		hasPrevPlan = false
		prefetchedFirstID = ""
		clear(prefetchedPaths)
		prefetchedPaths = nil
		loadedPaths.Clear()
		marqueeBase = nil
		if spec.FlushRowHeight != nil {
			spec.FlushRowHeight()
		}
	})

	if spec.ImageCacheLimitMB != nil {
		cx.Effect(func() {
			mb := spec.ImageCacheLimitMB()
			if mb <= 0 {
				mb = 512
			}
			cx.SetImageCacheLimit(int64(mb) << 20)
		})
	}

	layoutPrefsMemo := nsgocore.NewMemo(cx, func() layoutPrefs {
		mode := ModeJustified
		if spec.LayoutMode != nil {
			if m := spec.LayoutMode(); m != "" {
				mode = m
			}
		}
		rowH := spec.ZoomBounds.Default
		if spec.RowHeight != nil {
			rowH = ClampRowHeight(spec.RowHeight(), spec.ZoomBounds)
		}
		if mode == ModeGrid {
			rowH = float64(gridColsForZoom(rowH))
		}
		var showNames bool
		if spec.ShowNames != nil {
			showNames = spec.ShowNames()
		}
		return layoutPrefs{
			layoutMode: mode,
			rowHeight:  rowH,
			showNames:  showNames,
		}
	})

	type ratiosResult struct {
		rev  uint64
		data []float32
	}
	var ratiosRevSeq uint64
	ratiosMemo := nsgocore.NewMemoFunc(cx, func() ratiosResult {
		if spec.LayoutRev != nil {
			_ = spec.LayoutRev()
		} else if spec.DataRev != nil {
			_ = spec.DataRev()
		}
		if spec.Count == nil {
			ratiosRevSeq++
			return ratiosResult{rev: ratiosRevSeq}
		}
		n := spec.Count()
		if n <= 0 {
			ratiosRevSeq++
			return ratiosResult{rev: ratiosRevSeq}
		}
		out := make([]float32, n)
		for i := range n {
			var w, h int
			if spec.DimsAt != nil {
				w, h = spec.DimsAt(i)
			}
			out[i] = uikit.ItemAspectRatio(w, h)
		}
		ratiosRevSeq++
		return ratiosResult{rev: ratiosRevSeq, data: out}
	}, func(a, b ratiosResult) bool {
		return slices.Equal(a.data, b.data)
	})

	modeMemo := nsgocore.NewMemo(cx, func() string {
		return layoutPrefsMemo.Get().layoutMode
	})

	useGPUMemo := nsgocore.NewMemo(cx, func() bool {
		return modeMemo.Get() != ModeList && !spec.SyncMode && cx.Env().SupportsGPU()
	})

	gpuState := newGPUCanvasState(cx)
	gpuState.bindMotionPostUI(spec.PostUI, spec.ScrollPlaceholder, spec.OnScrollMotion)
	var justifiedPlanRing [2]uikit.GalleryPlan
	justifiedRingIdx := 0
	var prevGPUPlan planState
	var hasPrevGPUPlan bool
	cx.Cleanup(func() {
		if gpuState.motion != nil {
			gpuState.motion.Dispose()
		}
		gpuState.atlas.Close()
		gpuState.atlas.ReleaseMemory()
		gpuState.scene.Reset()
		gpuState.visibleScratch = nil
		gpuState.hudQueryScratch = nil
		gpuState.lookAheadScratch = nil
		gpuState.tileScratch = nil
		gpuState.preloadPathsScratch = nil
		gpuState.activePathsScratch = nil
		gpuState.decodeOrderScratch = nil
		gpuState.decodePrioMap = nil
		gpuState.visSet = nil
		gpuState.decodeAllowSet = nil
		gpuState.packScratch = nil
		gpuState.hudScratch = nil
		gpuState.marqueeHitsScratch = nil
		gpuState.marqueeNextScratch = nil
		gpuState.lastHUDItems = nil
		gpuState.valueDragIDs = nil
		gpuState.valueDragSkip = nil
		gpuState.lastLocalSel = nil
		gpuState.finishSpacePan = nil
		gpuState.onMarqueeScroll = nil
		gpuState.onFreeformDragScroll = nil
		gpuState.onValueDragScroll = nil
		gpuState.pagesOverlayActive = nil
		clear(justifiedPlanRing[:])
		prevGPUPlan = planState{}
		hasPrevGPUPlan = false
	})
	planMemo := nsgocore.NewMemoFunc(cx, func() planState {
		lp := layoutPrefsMemo.Get()
		var cw float32
		if lp.layoutMode != ModeFreeform {
			cw = float32(containerWidth.Get())
		}
		var ratios []float32
		var rRev uint64
		var count int
		if lp.layoutMode == ModeJustified || lp.layoutMode == ModeFreeform {
			res := ratiosMemo.Get()
			ratios = res.data
			rRev = res.rev
			count = len(ratios)
		} else {
			if spec.LayoutRev != nil {
				_ = spec.LayoutRev()
			} else if spec.DataRev != nil {
				_ = spec.DataRev()
			}
			if spec.Count != nil {
				count = spec.Count()
			}
		}
		firstID := ""
		if count > 0 && spec.IDAt != nil {
			firstID = spec.IDAt(0)
		}
		var dst *uikit.GalleryPlan
		if lp.layoutMode == ModeJustified {
			dst = &justifiedPlanRing[justifiedRingIdx]
			justifiedRingIdx = (justifiedRingIdx + 1) % len(justifiedPlanRing)
		}
		return computePlanStateInto(dst, lp, ratios, rRev, cw, count, firstID)
	}, equalPlanState)

	type marqueeBoxRect struct {
		X, Y, Width, Height nsgocore.Points
	}
	containerRef := &nsgocore.Ref{}
	focusGallery := func() {
		containerRef.Focus()
	}
	scrollRef := &nsgocore.Ref{}
	activePagesID := nsgocore.NewSignal(cx, "")
	pagesExpanded := nsgocore.NewSignal(cx, false)
	activePagesOrigin := nsgocore.NewSignal(cx, pagesOverlayOrigin{})
	var lastNotifiedPagesID string
	notifyPagesOverlay := func(id string) {
		if spec.OnPagesOverlayChange == nil || id == lastNotifiedPagesID {
			return
		}
		lastNotifiedPagesID = id
		spec.OnPagesOverlayChange(id)
	}
	cx.Effect(func() {
		notifyPagesOverlay(activePagesID.Get())
	})
	cx.Cleanup(func() {
		notifyPagesOverlay("")
	})
	var captureCoverOrigin func(string) pagesOverlayOrigin
	openPagesOverlay := func(id string) {
		cancelPagesTimers()
		focusGallery()
		if captureCoverOrigin != nil {
			activePagesOrigin.Set(captureCoverOrigin(id))
		} else {
			activePagesOrigin.Set(pagesOverlayOrigin{})
		}
		transitionsEnabled := animationsEnabled(cx, &spec)
		if spec.SyncMode || !transitionsEnabled {
			activePagesID.Set(id)
			pagesExpanded.Set(true)
			return
		}
		activePagesID.Set(id)
		pagesExpanded.Set(false)
		pagesOpenTimer = time.AfterFunc(16*time.Millisecond, func() {
			spec.PostUI(func() {
				pagesOpenTimer = nil
				if !disposed && activePagesID.Get() == id {
					pagesExpanded.Set(true)
				}
			})
		})
	}
	closePagesOverlay := func() {
		closingID := activePagesID.Get()
		if closingID == "" {
			return
		}
		cancelPagesTimers()
		transitionsEnabled := animationsEnabled(cx, &spec)
		if spec.SyncMode || !transitionsEnabled {
			pagesExpanded.Set(false)
			activePagesID.Set("")
			return
		}
		pagesExpanded.Set(false)
		pagesCloseTimer = time.AfterFunc(260*time.Millisecond, func() {
			spec.PostUI(func() {
				pagesCloseTimer = nil
				if !disposed && activePagesID.Get() == closingID && !pagesExpanded.Get() {
					activePagesID.Set("")
				}
			})
		})
	}
	togglePagesOverlay := func(id string) {
		if activePagesID.Get() == id && pagesExpanded.Get() {
			closePagesOverlay()
			return
		}
		openPagesOverlay(id)
	}
	marqueeActive := nsgocore.NewSignal(cx, false)
	marqueeRect := nsgocore.NewSignal(cx, marqueeBoxRect{})
	containerHSig := nsgocore.NewSignal(cx, defaultViewportH)
	viewportHSig := nsgocore.NewSignal(cx, defaultViewportH)
	canvasHeaderHSig := nsgocore.NewSignal(cx, 0.0)
	scrollWindowSig := nsgocore.NewSignal(cx, scrollBand{startY: 0, endY: 1600})
	crossZoomGhost := nsgocore.NewSignal[*crossZoomGhost](cx, nil)
	crossZoomPhase := nsgocore.NewSignal(cx, crossZoomIdle)
	pinchLiveScale := nsgocore.NewSignal(cx, 1.0)
	pinchSnapBack := nsgocore.NewSignal(cx, false)
	liveWidthScale := nsgocore.NewSignal(cx, 1.0)
	listScrollAnimSig := nsgocore.NewSignal(cx, listScrollState{})
	listDragThrottledSig := nsgocore.NewSignal(cx, false)
	var listDragging bool

	var scrollY float64
	var maxScrollY float64
	var headerH float64
	var containerH float64
	var lastScrollAt time.Time
	var lastScrollY float64

	var pinchActive bool
	var pinchBaseRowH float64
	var pinchBaseScale float64 = 1.0
	var pinchFocusY float64

	var marqueeStartX float64
	var marqueeStartContentY float64
	var marqueeCurX float64
	var marqueeCurY float64
	var marqueeAdditive bool

	currentViewportH := func() float64 {
		if containerH-headerH > 120 {
			return containerH - headerH
		}
		return defaultViewportH
	}

	syncBandNow := func(y float64) {
		vpH := currentViewportH()
		overscan := max(vpH*0.75, minOverscan)
		startY := max(0.0, y-overscan)
		endY := y + vpH + overscan
		cur := scrollWindowSig.Get()
		if math.Abs(cur.startY-startY) > 1 || math.Abs(cur.endY-endY) > 1 {
			scrollWindowSig.Set(scrollBand{startY: startY, endY: endY})
		}
	}

	scrollPlaceholderEnabled := func() bool {
		return spec.ScrollPlaceholder == nil || spec.ScrollPlaceholder()
	}
	scrollDominantEnabled := func() bool {
		return scrollPlaceholderEnabled() && (spec.ScrollPlaceholderStyle == nil || spec.ScrollPlaceholderStyle() != ScrollPlaceholderSkeleton)
	}

	nonGPUThrottleEnabled := func() bool {
		return scrollPlaceholderEnabled() && modeMemo.Get() != ModeList
	}

	var notifyListViewportSettled func()
	var finishListDrag func()
	listMotion = newScrollMotion(spec.PostUI, func(uint64) {
		if disposed {
			return
		}
		listThrottledSig.Set(false)
		syncBandNow(scrollY)
		if notifyListViewportSettled != nil {
			notifyListViewportSettled()
		}
	})

	cx.Effect(func() {
		globalEnabled := scrollPlaceholderEnabled()
		listThrottleOn := nonGPUThrottleEnabled()
		cx.Untrack(func() {
			if !listThrottleOn && listMotion != nil && (listMotion.ForceSettle() || listThrottledSig.GetUntracked()) {
				listThrottledSig.Set(false)
				syncBandNow(scrollY)
				if notifyListViewportSettled != nil {
					notifyListViewportSettled()
				}
			}
			if !globalEnabled && (listDragging || listDragThrottledSig.GetUntracked()) {
				finishListDrag()
			}
			if !globalEnabled && gpuState != nil && gpuState.motion != nil && (gpuState.motion.ForceSettle() || gpuState.lastMotionThrottled) {
				gpuState.lastMotionThrottled = false
				gpuState.pendingSettleFlush = true
				gpuState.hudBandValid = false
				gpuState.markDirty()
			}
		})
	})

	listImageHooks := thumbImageHooks{
		throttledFn:          listThrottledSig.Get,
		placeholderEnabledFn: scrollDominantEnabled,
		isLoaded:             loadedPaths.Has,
		markLoaded:           loadedPaths.Add,
	}
	listModeImageHooks := thumbImageHooks{
		throttledFn:          listDragThrottledSig.Get,
		placeholderEnabledFn: scrollDominantEnabled,
		isLoaded:             loadedPaths.Has,
		markLoaded:           loadedPaths.Add,
	}

	syncListScrollAnim := func(y float64) {
		if layoutPrefsMemo.Get().layoutMode == ModeList && !spec.SyncMode && animationsEnabled(cx, &spec) {
			vpH := currentViewportH()
			next := listScrollState{
				scrollY:       y,
				vpH:           vpH,
				canvasHeaderH: canvasHeaderHSig.Get(),
				active:        vpH > 0,
			}
			if listScrollAnimSig.Get() != next {
				listScrollAnimSig.Set(next)
			}
		} else if listScrollAnimSig.Get().active {
			listScrollAnimSig.Set(listScrollState{})
		}
	}

	updateScrollWindowForScroll := func(y float64, dtSec float64, deltaY float64) {
		vpH := currentViewportH()
		if !spec.SyncMode && nonGPUThrottleEnabled() {
			entered := listMotion.Observe(deltaY, dtSec, vpH, time.Now())
			if entered {
				listThrottledSig.Set(true)
				if spec.OnScrollMotion != nil {
					spec.OnScrollMotion(true, nil)
				}
			}
		}

		overscan := max(vpH*0.75, minOverscan)
		keepMargin := overscan * 0.35
		cur := scrollWindowSig.Get()

		needTop := y < cur.startY+keepMargin && cur.startY > 0
		needBottom := y+vpH > cur.endY-keepMargin
		if !needTop && !needBottom {
			return
		}

		syncBandNow(y)
	}

	cx.Effect(func() {
		mode := layoutPrefsMemo.Get().layoutMode
		_ = viewportHSig.Get()
		_ = canvasHeaderHSig.Get()
		_ = animationsEnabled(cx, &spec)
		cx.Untrack(func() {
			if mode != ModeList && (listDragging || listDragThrottledSig.GetUntracked()) {
				finishListDrag()
			}
			syncListScrollAnim(scrollY)
		})
	})

	cx.Effect(func() {
		cur := planMemo.Get()
		cx.Untrack(func() {
			if !hasPrevPlan {
				prevPlan = cur
				hasPrevPlan = true
				return
			}

			sameDataset := cur.itemCount == prevPlan.itemCount && cur.firstID == prevPlan.firstID
			geometryChanged := cur.lp.rowHeight != prevPlan.lp.rowHeight ||
				(cur.lp.layoutMode != ModeFreeform && cur.cw != prevPlan.cw) ||
				cur.lp.layoutMode != prevPlan.lp.layoutMode ||
				cur.lp.showNames != prevPlan.lp.showNames

			if !sameDataset || !geometryChanged || cur.itemCount == 0 {
				if !sameDataset {
					cancelCrossZoom()
					crossZoomGhost.Set(nil)
					crossZoomPhase.Set(crossZoomIdle)
					if cur.itemCount == 0 {
						clear(prefetchedPaths)
						prefetchedFirstID = ""
					} else {
						prefetchedFirstID = cur.firstID
					}
					if cur.itemCount == 0 || cur.firstID != prevPlan.firstID {
						cancelPagesTimers()
						pagesExpanded.Set(false)
						activePagesID.Set("")
					}
					if cur.itemCount == 0 {
						listDragging = false
						listDragThrottledSig.Set(false)
						scrollY = 0
						maxScrollY = 0
						syncBandNow(0)
						syncListScrollAnim(0)
						scrollRef.ScrollTo(nsgocore.Point{Y: 0}, false)
					} else {
						nextTotalH := canvasHeaderHSig.Get() + float64(cur.padY*2+cur.plan.TotalHeight)
						nextMax := max(0.0, nextTotalH-currentViewportH())
						maxScrollY = nextMax
						if scrollY > nextMax {
							scrollY = nextMax
							syncBandNow(scrollY)
							syncListScrollAnim(scrollY)
							scrollRef.ScrollTo(nsgocore.Point{Y: nsgocore.Points(scrollY)}, false)
						} else if cur.itemCount > prevPlan.itemCount && cur.firstID == prevPlan.firstID {
							syncBandNow(scrollY)
							syncListScrollAnim(scrollY)
						} else {
							syncListScrollAnim(scrollY)
						}
					}
				}
				prevPlan = cur
				return
			}

			if spec.ConsumeZoomAnimate != nil {
				_ = spec.ConsumeZoomAnimate()
			}
			modeOrNamesChanged := cur.lp.layoutMode != prevPlan.lp.layoutMode || cur.lp.showNames != prevPlan.lp.showNames
			gridZoomChanged := cur.lp.layoutMode == ModeGrid && prevPlan.lp.layoutMode == ModeGrid &&
				math.Abs(cur.lp.rowHeight-prevPlan.lp.rowHeight) >= 1 && cur.cols != prevPlan.cols
			justifiedZoomChanged := cur.lp.layoutMode == ModeJustified && prevPlan.lp.layoutMode == ModeJustified &&
				math.Abs(cur.lp.rowHeight-prevPlan.lp.rowHeight) >= 8
			transitionsEnabled := animationsEnabled(cx, &spec)

			vpH := currentViewportH()
			focusY := vpH * 0.35
			if pinchActive && pinchFocusY >= headerH {
				focusY = clampFloat(pinchFocusY-headerH, 0, vpH, focusY)
			}
			prevScrollY := scrollY
			nextY, nextMax, scrollChanged := computeFocalAnchorScrollY(prevPlan, cur, scrollY, vpH, focusY, canvasHeaderHSig.Get())
			if scrollChanged {
				maxScrollY = nextMax
				scrollY = nextY
				syncBandNow(nextY)
				syncListScrollAnim(nextY)
				scrollRef.ScrollTo(nsgocore.Point{Y: nsgocore.Points(nextY)}, false)
			}

			var crossZoomRatio float64
			if gridZoomChanged && prevPlan.cols > 0 && cur.cols > 0 {
				crossZoomRatio = float64(prevPlan.cols) / float64(cur.cols)
			} else if justifiedZoomChanged && prevPlan.lp.rowHeight > 0 && cur.lp.rowHeight > 0 {
				crossZoomRatio = cur.lp.rowHeight / prevPlan.lp.rowHeight
			}

			if crossZoomRatio > 0 && transitionsEnabled && !spec.SyncMode && !useGPUMemo.Get() {
				cancelCrossZoom()
				if ghost := buildCrossZoomGhost(prevPlan, prevScrollY, scrollY, vpH, focusY, canvasHeaderHSig.Get(), crossZoomRatio, 1.0, spec.ImagePathAt); ghost != nil {
					gen := crossZoomGen
					crossZoomGhost.Set(ghost)
					crossZoomPhase.Set(crossZoomStart)
					crossZoomStartTimer = time.AfterFunc(8*time.Millisecond, func() {
						spec.PostUI(func() {
							if !disposed && gen == crossZoomGen {
								crossZoomStartTimer = nil
								crossZoomPhase.Set(crossZoomEnd)
							}
						})
					})
					crossZoomEndTimer = time.AfterFunc(crossZoomDuration+48*time.Millisecond, func() {
						spec.PostUI(func() {
							if !disposed && gen == crossZoomGen {
								crossZoomEndTimer = nil
								crossZoomGhost.Set(nil)
								crossZoomPhase.Set(crossZoomIdle)
							}
						})
					})
				} else {
					crossZoomGhost.Set(nil)
					crossZoomPhase.Set(crossZoomIdle)
				}
			} else if modeOrNamesChanged {
				cancelCrossZoom()
				crossZoomGhost.Set(nil)
				crossZoomPhase.Set(crossZoomIdle)
			}

			prevPlan = cur
		})
	})

	visibleSlotsMemo := nsgocore.NewMemoFunc(cx, func() []visibleSlotItem {
		ps := planMemo.Get()
		if ps.itemCount == 0 || ps.plan.SlotCount() == 0 || spec.IDAt == nil {
			return nil
		}
		ch := canvasHeaderHSig.Get()
		band := scrollWindowSig.Get()
		topY := float32(max(0.0, band.startY-ch-float64(ps.padY)))
		botY := float32(max(0.0, band.endY-ch-float64(ps.padY)))
		firstSlot, lastSlot, ok := ps.plan.VisibleSlotRange(topY, botY)
		if !ok {
			return nil
		}
		listMode := ps.lp.layoutMode == ModeList
		out := make([]visibleSlotItem, 0, lastSlot-firstSlot)
		for i := firstSlot; i < lastSlot; i++ {
			s := ps.plan.SlotAt(i)
			if s.Index < 0 || s.Index >= ps.itemCount {
				continue
			}
			id := spec.IDAt(s.Index)
			if id == "" {
				continue
			}
			out = append(out, visibleSlotItem{
				index:     s.Index,
				id:        id,
				listMode:  listMode,
				showNames: ps.lp.showNames,
				rowHeight: ps.lp.rowHeight,
				x:         ps.padX + s.X,
				y:         ps.padY + s.Y,
				w:         s.W,
				h:         s.H,
				fullH:     s.FullH,
			})
		}
		return out
	}, slices.Equal)

	captureCoverOrigin = func(id string) pagesOverlayOrigin {
		if useGPUMemo.Get() {
			if sx, sy, sw, sh, ok := gpuState.scene.ScreenRectOf(id, gpuState.cam); ok {
				return pagesOverlayOrigin{
					valid: true,
					x:     sx,
					y:     headerH + sy,
					w:     sw,
					h:     sh,
				}
			}
		}
		for _, s := range visibleSlotsMemo.Get() {
			if s.id == id {
				return pagesOverlayOrigin{
					valid: true,
					x:     float64(s.x),
					y:     headerH + canvasHeaderHSig.Get() + float64(s.y) - scrollY,
					w:     float64(s.w),
					h:     float64(s.h),
				}
			}
		}
		return pagesOverlayOrigin{}
	}

	var gpuHadFreeformInit bool
	var prevGPULayoutRev int
	cx.Effect(func() {
		if !useGPUMemo.Get() {
			return
		}
		ps := planMemo.Get()
		mode := modeMemo.Get()
		chH := canvasHeaderHSig.Get()
		curLayoutRev := 0
		if spec.LayoutRev != nil {
			curLayoutRev = spec.LayoutRev()
		}
		var saved map[string]CanvasPoint
		if mode == ModeFreeform && spec.FreeformPositions != nil {
			saved = spec.FreeformPositions()
		}
		scopeKey := ""
		if spec.FreeformScope != nil {
			scopeKey = spec.FreeformScope()
		}
		cx.Untrack(func() {
			camMode := cameraModeVertical
			if mode == ModeFreeform {
				camMode = cameraModeFreeform
			}
			prevCamMode := gpuState.cam.mode
			gpuState.cam.setMode(camMode)
			sameDataset := hasPrevGPUPlan && prevGPUPlan.itemCount == ps.itemCount && prevGPUPlan.firstID == ps.firstID && prevGPULayoutRev == curLayoutRev
			oldCamY := gpuState.cam.y
			var camDeltaY float64
			if mode != ModeFreeform {
				if gpuState.spaceHeld || gpuState.spacePanned {
					gpuState.spaceHeld = false
					gpuState.spacePanned = false
					if gpuState.finishSpacePan != nil {
						gpuState.finishSpacePan()
					}
					gpuState.updateFreeformCursor(false)
				}
				extraBottom := 0.0
				if spec.ContentPaddingBottom != nil {
					extraBottom = float64(spec.ContentPaddingBottom())
				}
				gpuState.cam.setContentHeight(chH + float64(ps.padY*2+ps.plan.TotalHeight) + extraBottom)
				if sameDataset && prevCamMode == cameraModeVertical {
					focusY := min(24.0, gpuState.cam.vpH*0.1)
					if nextY, _, changed := computeFocalAnchorScrollY(prevGPUPlan, ps, oldCamY, gpuState.cam.vpH, focusY, chH); changed {
						gpuState.cam.JumpTo(0, nextY)
					} else {
						gpuState.cam.ClampVerticalBounds()
					}
					camDeltaY = gpuState.cam.y - oldCamY
				} else {
					gpuState.cam.ClampVerticalBounds()
				}
			}
			animate := animationsEnabled(cx, &spec)
			vMinX, vMinY, vMaxX, vMaxY := gpuState.cam.VisibleWorldRect(120.0)
			switched := gpuState.scene.SyncLayout(sceneSyncParams{
				mode:             mode,
				plan:             ps,
				itemCount:        ps.itemCount,
				idAt:             spec.IDAt,
				dimsAt:           spec.DimsAt,
				freeformScope:    scopeKey,
				savedFreeform:    saved,
				animate:          animate,
				canvasHeaderH:    chH,
				hasVisibleBounds: true,
				visMinX:          vMinX,
				visMinY:          vMinY,
				visMaxX:          vMaxX,
				visMaxY:          vMaxY,
				sameDataset:      sameDataset,
				camDeltaY:        camDeltaY,
			})
			prevGPUPlan = ps
			hasPrevGPUPlan = true
			prevGPULayoutRev = curLayoutRev
			if mode != ModeJustified {
				clear(justifiedPlanRing[:])
			}
			if switched {
				gpuState.lastPrefetchPage = -1
				gpuState.lastPrefetchCount = -1
				gpuState.lastPrefetchTailCount = -1
				gpuState.lastSlowMotionFirst = -1
				gpuState.lastSlowMotionLast = -1
				gpuState.lastSlowMotionCount = -1
				gpuState.lastAtlasPathCount = -1
			}
			if switched || prevCamMode != camMode || !sameDataset {
				gpuState.dataRev++
			}
			collage := spec.VariantStyle != nil && spec.VariantStyle() == VariantStyleCollage
			if mode == ModeFreeform && (!gpuHadFreeformInit || prevCamMode != cameraModeFreeform || switched) {
				gpuHadFreeformInit = true
				if minX, minY, maxX, maxY, ok := gpuState.scene.WorldBounds(); ok {
					gpuState.cam.FitWorldBounds(minX, minY, maxX, maxY, 80, false)
				}
			} else if switched && mode != ModeFreeform {
				gpuState.cam.JumpTo(0, 0)
			}
			gpuState.visibleScratch = gpuState.scene.QueryVisibleSorted(gpuState.cam, gpuRenderOverscan, gpuState.visibleScratch)
			z := gpuState.cam.safeZoom()
			cWX := gpuState.cam.x + gpuState.cam.vpW/(2*z)
			cWY := gpuState.cam.y + gpuState.cam.vpH/(2*z)
			gpuState.scene.SyncVisibleMetadata(gpuState.visibleScratch, gpuState.dataRev, gpuMaxHydrateBudget, cWX, cWY, false, spec.ImagePathAt, spec.CachedImagePathAt, spec.DominantColorAt, spec.ItemAt, collage, spec.VariantPagesAt)
			gpuState.visCacheValid = false
			gpuState.syncHUD(&spec)
			if switched || prevCamMode != camMode {
				gpuState.lastSwitchAt = time.Now()
				gpuState.emitMonitor(&spec, "layout_switch")
			}
			gpuState.markDirty()
		})
	})

	var wasGPUPaused bool
	cx.Effect(func() {
		if !useGPUMemo.Get() || spec.Paused == nil {
			return
		}
		paused := spec.Paused()
		cx.Untrack(func() {
			if wasGPUPaused && !paused {
				gpuState.markDirty()
			}
			wasGPUPaused = paused
		})
	})

	cx.Effect(func() {
		if !useGPUMemo.Get() {
			return
		}
		animOn := animationsEnabled(cx, &spec)
		cx.Untrack(func() {
			gpuState.cam.smoothEnabled = animOn
			if !animOn {
				gpuState.cam.Snap()
				gpuState.scene.SnapAnimations()
				gpuState.scrollEnergy = 0
			}
			gpuState.markDirty()
		})
	})

	cx.Effect(func() {
		if !useGPUMemo.Get() || (spec.Paused != nil && spec.Paused()) {
			return
		}
		if spec.DataRev != nil {
			_ = spec.DataRev()
		}
		if spec.VariantStyle != nil {
			_ = spec.VariantStyle()
		}
		if spec.ShowNames != nil {
			_ = spec.ShowNames()
		}
		if spec.PrivacyMode != nil {
			_ = spec.PrivacyMode()
		}
		cx.Untrack(func() {
			gpuState.dataRev++
			collage := spec.VariantStyle != nil && spec.VariantStyle() == VariantStyleCollage
			gpuState.visibleScratch = gpuState.scene.QueryVisibleSorted(gpuState.cam, gpuRenderOverscan, gpuState.visibleScratch)
			z := gpuState.cam.safeZoom()
			cWX := gpuState.cam.x + gpuState.cam.vpW/(2*z)
			cWY := gpuState.cam.y + gpuState.cam.vpH/(2*z)
			gpuState.scene.SyncVisibleMetadata(gpuState.visibleScratch, gpuState.dataRev, gpuMaxHydrateBudget, cWX, cWY, false, spec.ImagePathAt, spec.CachedImagePathAt, spec.DominantColorAt, spec.ItemAt, collage, spec.VariantPagesAt)
			gpuState.visCacheValid = false
			gpuState.syncHUD(&spec)
			gpuState.markDirty()
		})
	})

	cx.Effect(func() {
		if !useGPUMemo.Get() || spec.SelectedIDs == nil {
			return
		}
		ids := spec.SelectedIDs()
		cx.Untrack(func() {
			if gpuState.hasLocalSel {
				local := gpuState.lastLocalSel
				gpuState.hasLocalSel = false
				gpuState.lastLocalSel = nil
				if len(local) == len(ids) && (len(local) == 0 || &local[0] == &ids[0]) {
					return
				}
			}
			if gpuState.scene.SyncSelection(ids) {
				gpuState.visibleScratch = gpuState.scene.QueryVisibleSorted(gpuState.cam, 120, gpuState.visibleScratch)
				gpuState.syncHUD(&spec)
				gpuState.markDirty()
			}
		})
	})

	notifyListViewportSettled = func() {
		if disposed || useGPUMemo.Get() || spec.OnScrollMotion == nil {
			return
		}
		ps := planMemo.Get()
		if ps.itemCount == 0 || ps.plan.SlotCount() == 0 {
			spec.OnScrollMotion(false, nil)
			return
		}
		ch := canvasHeaderHSig.Get()
		vpH := currentViewportH()
		topY := float32(max(0.0, scrollY-ch-float64(ps.padY)))
		botY := float32(max(0.0, scrollY+vpH-ch-float64(ps.padY)))
		firstSlot, lastSlot, ok := ps.plan.VisibleSlotRange(topY, botY)
		if !ok || lastSlot <= firstSlot {
			spec.OnScrollMotion(false, nil)
			return
		}
		centerY := (topY + botY) * 0.5
		type rankedIdx struct {
			idx  int
			dist float32
		}
		ranked := make([]rankedIdx, 0, lastSlot-firstSlot)
		for i := firstSlot; i < lastSlot; i++ {
			s := ps.plan.SlotAt(i)
			if s.Index < 0 || s.Index >= ps.itemCount {
				continue
			}
			d := (s.Y + s.FullH*0.5) - centerY
			ranked = append(ranked, rankedIdx{idx: s.Index, dist: d * d})
		}
		slices.SortFunc(ranked, func(a, b rankedIdx) int {
			if a.dist < b.dist {
				return -1
			}
			if a.dist > b.dist {
				return 1
			}
			return 0
		})
		out := make([]int, len(ranked))
		for i, r := range ranked {
			out[i] = r.idx
		}
		spec.OnScrollMotion(false, out)
	}

	cx.Effect(func() {
		if disposed || useGPUMemo.Get() {
			return
		}
		if !spec.SyncMode && listThrottledSig.Get() {
			return
		}
		if listDragThrottledSig.Get() {
			return
		}
		ps := planMemo.Get()
		if ps.itemCount == 0 || ps.plan.SlotCount() == 0 {
			return
		}
		ch := canvasHeaderHSig.Get()
		band := scrollWindowSig.Get()
		topY := float32(max(0.0, band.startY-ch-float64(ps.padY)))
		botY := float32(max(0.0, band.endY-ch-float64(ps.padY)))
		firstSlot, lastSlot, ok := ps.plan.VisibleSlotRange(topY, botY)
		if !ok {
			return
		}
		if ps.firstID != prefetchedFirstID {
			prefetchedFirstID = ps.firstID
		}
		if spec.OnPrefetchRange != nil {
			if endIdx := itemsPrefetchEnd(ps.itemCount, lastSlot); endIdx >= 0 {
				spec.OnPrefetchRange(endIdx)
			}
		}
		if spec.SyncMode || spec.ImagePathAt == nil {
			return
		}
		prefetchPath := func(i int) {
			p := spec.ImagePathAt(i)
			if p == "" {
				return
			}
			if _, seen := prefetchedPaths[p]; seen {
				return
			}
			if len(prefetchedPaths) > 4096 {
				clear(prefetchedPaths)
			}
			prefetchedPaths[p] = struct{}{}
			cx.PrefetchImage(nsgocore.Src(p), func(ok bool) {
				if ok && !disposed {
					loadedPaths.Add(p)
				}
			})
		}
		for i := max(0, firstSlot); i < min(ps.itemCount, lastSlot); i++ {
			prefetchPath(i)
		}
		prefetchLim := min(ps.itemCount-1, lastSlot+24)
		for i := max(0, lastSlot); i <= prefetchLim; i++ {
			prefetchPath(i)
		}
	})

	itemAtPoint := func(x, y float64) int {
		adjY := y - headerH + scrollY - canvasHeaderHSig.Get()
		if adjY < 0 {
			return -1
		}
		ps := planMemo.Get()
		if ps.itemCount == 0 {
			return -1
		}
		return ps.plan.IndexAtPoint(float32(x)-ps.padX, float32(adjY)-ps.padY)
	}

	updateMarquee := func() {
		y0 := marqueeStartContentY - scrollY + headerH
		y1 := marqueeCurY
		bx := math.Min(marqueeStartX, marqueeCurX)
		by := math.Min(y0, y1)
		bw := math.Abs(marqueeCurX - marqueeStartX)
		bh := math.Abs(y1 - y0)
		marqueeRect.Set(marqueeBoxRect{
			X:      nsgocore.Points(bx),
			Y:      nsgocore.Points(by),
			Width:  nsgocore.Points(bw),
			Height: nsgocore.Points(bh),
		})

		ch := canvasHeaderHSig.Get()
		cLeft := math.Min(marqueeStartX, marqueeCurX)
		cRight := math.Max(marqueeStartX, marqueeCurX)
		cTop := math.Min(marqueeStartContentY, marqueeCurY-headerH+scrollY) - ch
		cBottom := math.Max(marqueeStartContentY, marqueeCurY-headerH+scrollY) - ch

		ps := planMemo.Get()
		if ps.itemCount == 0 || spec.IDAt == nil || spec.SetSelection == nil {
			return
		}
		hitIndices := ps.plan.AppendItemsInRect(nil, float32(cLeft)-ps.padX, float32(cTop)-ps.padY, float32(cRight)-ps.padX, float32(cBottom)-ps.padY)
		next := make([]string, 0, len(marqueeBase)+len(hitIndices))
		seen := make(map[string]bool, len(marqueeBase)+len(hitIndices))
		if marqueeAdditive {
			for _, id := range marqueeBase {
				if id != "" && !seen[id] {
					seen[id] = true
					next = append(next, id)
				}
			}
		}
		for _, idx := range hitIndices {
			if idx >= 0 && idx < ps.itemCount {
				id := spec.IDAt(idx)
				if id != "" && !seen[id] {
					seen[id] = true
					next = append(next, id)
				}
			}
		}
		spec.SetSelection(next)
	}

	haltListAutoScroll := func() {
		if stopListAutoScroll != nil {
			stopListAutoScroll()
			stopListAutoScroll = nil
		}
		listAutoScrollActive = false
		listAutoScrollLast = time.Time{}
	}

	activeListAutoScrollVP := func() (float64, bool) {
		if disposed || useGPUMemo.Get() || activePagesID.Get() != "" || (spec.Paused != nil && spec.Paused()) {
			return 0, false
		}
		if marqueeActive.Get() {
			return marqueeCurY - headerH, true
		}
		if listDragActive {
			return listDragViewportY, true
		}
		return 0, false
	}

	var tickListAutoScroll func(at time.Time)
	tickListAutoScroll = func(at time.Time) {
		vpY, ok := activeListAutoScrollVP()
		if !ok {
			haltListAutoScroll()
			return
		}
		vy := edgeScrollVelocity(vpY, currentViewportH())
		if math.Abs(vy) < 0.01 {
			haltListAutoScroll()
			return
		}
		dt := 1.0 / 60.0
		if !listAutoScrollLast.IsZero() && at.After(listAutoScrollLast) {
			dt = at.Sub(listAutoScrollLast).Seconds()
			if dt > 0.05 {
				dt = 0.05
			}
		}
		listAutoScrollLast = at
		nextY := clampFloat(scrollY+vy*dt, 0, maxScrollY, 0)
		if math.Abs(nextY-scrollY) < 0.01 {
			haltListAutoScroll()
			return
		}
		scrollY = nextY
		syncBandNow(nextY)
		scrollRef.ScrollTo(nsgocore.Point{Y: nsgocore.Points(nextY)}, false)
		if marqueeActive.Get() {
			updateMarquee()
		}
		stopListAutoScroll = cx.RequestAnimationFrame(tickListAutoScroll)
	}

	syncListAutoScroll := func() {
		if spec.SyncMode {
			haltListAutoScroll()
			return
		}
		vpY, ok := activeListAutoScrollVP()
		if !ok || math.Abs(edgeScrollVelocity(vpY, currentViewportH())) < 0.01 {
			haltListAutoScroll()
			return
		}
		if listAutoScrollActive {
			return
		}
		listAutoScrollActive = true
		listAutoScrollLast = time.Time{}
		stopListAutoScroll = cx.RequestAnimationFrame(tickListAutoScroll)
	}

	onListDragHover := func(slotY, localY float64) {
		listDragActive = true
		listDragViewportY = canvasHeaderHSig.Get() + slotY + localY - scrollY
		syncListAutoScroll()
	}

	onListDragLeave := func() {
		listDragActive = false
		if !marqueeActive.Get() {
			haltListAutoScroll()
		}
	}

	finishListDrag = func() {
		listDragging = false
		if listDragThrottledSig.GetUntracked() {
			listDragThrottledSig.Set(false)
		}
	}

	onScroll := func(ev nsgocore.ScrollEvent) {
		if ev.Stale {
			return
		}
		now := time.Now()
		newY := float64(ev.Offset.Y)
		if ev.ContentSize.Height > ev.Size.Height {
			maxScrollY = float64(ev.ContentSize.Height - ev.Size.Height)
		} else {
			maxScrollY = 0
		}
		if ev.Size.Height > 0 {
			containerH = float64(ev.Size.Height) + headerH
		}

		dy := math.Abs(newY - lastScrollY)
		dt := 0.0
		if !lastScrollAt.IsZero() {
			dt = now.Sub(lastScrollAt).Seconds()
		}
		lastScrollAt = now
		lastScrollY = newY
		scrollY = newY
		if listDragging && dy > 0.5 && modeMemo.Get() == ModeList && !spec.SyncMode && scrollPlaceholderEnabled() && !listDragThrottledSig.GetUntracked() {
			listDragThrottledSig.Set(true)
		}
		updateScrollWindowForScroll(newY, dt, dy)
		syncListScrollAnim(newY)
	}

	hasItems := func() bool {
		return spec.Count != nil && spec.Count() > 0
	}

	scrollChildren := make([]nsgocore.Node, 0, 2)
	if spec.CanvasHeader != nil {
		scrollChildren = append(scrollChildren, nsgocore.View{
			TestID: "gallery-canvas-header",
			OnLayout: func(b nsgocore.Bounds) {
				h := float64(b.Size.Height)
				if math.Abs(canvasHeaderHSig.Get()-h) >= 1 {
					canvasHeaderHSig.Set(h)
					syncBandNow(scrollY)
				}
			},
			Children: []nsgocore.Node{spec.CanvasHeader(cx)},
		})
	}
	scrollChildren = append(scrollChildren, nsgocore.Show{
		When: func() bool { return !hasItems() },
		Then: func(cx *nsgocore.Scope) nsgocore.Node {
			var inner nsgocore.Node
			if spec.Empty != nil {
				inner = spec.Empty(cx)
			}
			return nsgocore.View{
				StyleFunc: func() nsgocore.Style {
					ch := canvasHeaderHSig.Get()
					minH := max(viewportHSig.Get(), 320.0)
					if ch > 0 {
						minH = max(viewportHSig.Get()-ch, 220.0)
					}
					return nsgocore.Style{
						Width:          nsgocore.Pct(100),
						MinHeight:      nsgocore.Pt(nsgocore.Points(minH)),
						JustifyContent: nsgocore.JustifyCenter,
						AlignItems:     nsgocore.AlignCenter,
					}
				},
				Children: []nsgocore.Node{inner},
			}
		},
		Else: func(cx *nsgocore.Scope) nsgocore.Node {
			colors := ui.ColorsOf(cx)
			return nsgocore.View{
				Style: nsgocore.Style{Width: nsgocore.Pct(100)},
				Children: []nsgocore.Node{
					nsgocore.View{
						TestID: "gallery-canvas",
						StyleFunc: func() nsgocore.Style {
							ps := planMemo.Get()
							totalH := float64(ps.padY*2 + ps.plan.TotalHeight)
							if spec.ContentPaddingBottom != nil {
								totalH += float64(spec.ContentPaddingBottom())
							}
							st := nsgocore.Style{
								Width:  nsgocore.Pct(100),
								Height: nsgocore.Pt(nsgocore.Points(totalH)),
							}
							phase := crossZoomPhase.Get()
							if ghost := crossZoomGhost.Get(); phase != crossZoomIdle && ghost != nil {
								origin := nsgocore.ObjectPosition{
									X: nsgocore.PositionAxis{Offset: nsgocore.Pct(50)},
									Y: nsgocore.PositionAxis{Offset: nsgocore.Pt(nsgocore.Points(ghost.newOriginY))},
								}
								if phase == crossZoomStart {
									st.Opacity = nsgocore.Alpha(0)
									st.Transform = nsgocore.Transform{Scale: float32(ghost.newStartScale)}
									st.TransformOrigin = origin
								} else {
									st.Opacity = nsgocore.Alpha(1)
									st.Transform = nsgocore.Transform{Scale: 1}
									st.TransformOrigin = origin
									st.Transition = nsgocore.Transition{
										Duration:   crossZoomDuration,
										Easing:     nsgocore.Curve{X1: 0.22, Y1: 1, X2: 0.36, Y2: 1},
										Properties: nsgocore.TransitionTransform | nsgocore.TransitionOpacity,
									}
								}
							} else if ws := liveWidthScale.Get(); ws != 1.0 {
								originY := max(0.0, scrollY-canvasHeaderHSig.Get())
								st.Transform = nsgocore.Transform{Scale: float32(ws)}
								st.TransformOrigin = nsgocore.ObjectPosition{
									X: nsgocore.PositionAxis{Offset: nsgocore.Pct(0)},
									Y: nsgocore.PositionAxis{Offset: nsgocore.Pt(nsgocore.Points(originY))},
								}
							} else if scale := pinchLiveScale.Get(); scale != 1.0 || pinchSnapBack.Get() {
								originY := max(0.0, scrollY+pinchFocusY-headerH-canvasHeaderHSig.Get())
								st.Transform = nsgocore.Transform{Scale: float32(scale)}
								st.TransformOrigin = nsgocore.ObjectPosition{
									X: nsgocore.PositionAxis{Offset: nsgocore.Pct(50)},
									Y: nsgocore.PositionAxis{Offset: nsgocore.Pt(nsgocore.Points(originY))},
								}
								if pinchSnapBack.Get() && scale == 1.0 {
									st.Transition = nsgocore.Transition{
										Duration:   160 * time.Millisecond,
										Easing:     nsgocore.Curve{X1: 0.22, Y1: 1, X2: 0.36, Y2: 1},
										Properties: nsgocore.TransitionTransform,
									}
								}
							}
							return st
						},
						Children: []nsgocore.Node{
							nsgocore.Show{
								When: func() bool { return modeMemo.Get() == ModeList },
								Then: func(cx *nsgocore.Scope) nsgocore.Node {
									return pooledEach(
										cx,
										visibleSlotsMemo.Get,
										func(s visibleSlotItem) string { return s.id },
										96,
										func(cx *nsgocore.Scope, slotFn func() pooledSlot[visibleSlotItem]) nsgocore.Node {
											return renderPooledListRow(cx, &spec, slotFn, listScrollAnimSig.Get, listModeImageHooks, activePagesID, pagesExpanded, togglePagesOverlay, closePagesOverlay, focusGallery, onListDragHover, onListDragLeave)
										},
									)
								},
								Else: func(cx *nsgocore.Scope) nsgocore.Node {
									return eagerEach(
										cx,
										visibleSlotsMemo.Get,
										func(s visibleSlotItem) string { return s.id },
										func(cx *nsgocore.Scope, slotFn func() visibleSlotItem) nsgocore.Node {
											return renderVirtualSlot(cx, &spec, slotFn, listImageHooks, activePagesID, pagesExpanded, togglePagesOverlay, closePagesOverlay, focusGallery, onListDragHover, onListDragLeave)
										},
									)
								},
							},
						},
					},
					nsgocore.Show{
						When: func() bool { return crossZoomGhost.Get() != nil },
						Then: func(cx *nsgocore.Scope) nsgocore.Node {
							return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
								ghost := crossZoomGhost.Get()
								if ghost == nil {
									return nil
								}
								children := make([]nsgocore.Node, 0, len(ghost.slots))
								for _, s := range ghost.slots {
									var inner nsgocore.Node
									if s.imgPath != "" {
										inner = nsgocore.Image{
											Source:     nsgocore.Src(s.imgPath),
											ResizeMode: nsgocore.Cover,
											Style:      nsgocore.Style{Width: nsgocore.Pct(100), Height: nsgocore.Pct(100)},
										}
									}
									children = append(children, nsgocore.View{
										Style: nsgocore.Style{
											Position:     nsgocore.Absolute,
											Left:         nsgocore.Pt(nsgocore.Points(s.x)),
											Top:          nsgocore.Pt(nsgocore.Points(s.y)),
											Width:        nsgocore.Pt(nsgocore.Points(s.w)),
											Height:       nsgocore.Pt(nsgocore.Points(s.h)),
											CornerRadius: 8,
											Overflow:     nsgocore.Hidden,
										},
										StyleFunc: appui.Filled(colors.Surface),
										Children:  []nsgocore.Node{inner},
									})
								}
								return nsgocore.View{
									TestID:        "gallery-crosszoom-ghost",
									PointerEvents: nsgocore.PointerEventsNone,
									StyleFunc: func() nsgocore.Style {
										phase := crossZoomPhase.Get()
										st := nsgocore.Style{
											Position: nsgocore.Absolute,
											Left:     nsgocore.Pt(0),
											Top:      nsgocore.Pt(nsgocore.Points(ghost.offsetY)),
											Width:    nsgocore.Pct(100),
											Height:   nsgocore.Pt(nsgocore.Points(ghost.totalH)),
											TransformOrigin: nsgocore.ObjectPosition{
												X: nsgocore.PositionAxis{Offset: nsgocore.Pct(ghost.originXPct)},
												Y: nsgocore.PositionAxis{Offset: nsgocore.Pt(nsgocore.Points(ghost.oldOriginY))},
											},
										}
										if phase == crossZoomEnd {
											st.Opacity = nsgocore.Alpha(0)
											st.Transform = nsgocore.Transform{Scale: float32(ghost.oldEndScale)}
											st.Transition = nsgocore.Transition{
												Duration:   crossZoomDuration,
												Easing:     nsgocore.Curve{X1: 0.22, Y1: 1, X2: 0.36, Y2: 1},
												Properties: nsgocore.TransitionTransform | nsgocore.TransitionOpacity,
											}
										} else {
											st.Opacity = nsgocore.Alpha(1)
											st.Transform = nsgocore.Transform{Scale: float32(ghost.oldStartScale)}
										}
										return st
									},
									Children: children,
								}
							})
						},
					},
				},
			}
		},
	})

	scrollNode := nsgocore.Scroll{
		TestID: "gallery-list",
		Ref:    scrollRef,
		Style:  ui.FillRest,
		BehaviorFunc: func() nsgocore.ScrollBehavior {
			return nsgocore.ScrollBehavior{NoScroll: activePagesID.Get() != ""}
		},
		OnScroll: onScroll,
		OnScrollDragStart: func(nsgocore.ScrollEvent) {
			if modeMemo.Get() == ModeList && !spec.SyncMode && scrollPlaceholderEnabled() {
				listDragging = true
			}
		},
		OnScrollDragEnd: func(nsgocore.ScrollEvent) {
			finishListDrag()
		},
		OnScrollEnd: func(nsgocore.ScrollEvent) {
			finishListDrag()
			if listMotion != nil && listMotion.Throttled() {
				listMotion.armSettle()
			}
		},
		Children: scrollChildren,
	}

	listPinchHandler := func(ev nsgocore.GestureEvent) {
		if !hasItems() || activePagesID.Get() != "" || spec.RowHeight == nil || spec.SetRowHeight == nil {
			return
		}
		isGrid := layoutPrefsMemo.Get().layoutMode == ModeGrid
		switch ev.Phase {
		case nsgocore.GestureBegan:
			pinchActive = true
			pinchBaseRowH = spec.RowHeight()
			pinchBaseScale = 1.0
			pinchFocusY = float64(ev.Position.Y)
			pinchSnapBack.Set(false)
			pinchLiveScale.Set(1.0)
		case nsgocore.GestureChanged:
			if !pinchActive || pinchBaseRowH <= 0 {
				pinchActive = true
				pinchBaseRowH = spec.RowHeight()
				pinchBaseScale = 1.0
			}
			pinchFocusY = float64(ev.Position.Y)
			if ev.Value <= 0 {
				return
			}
			if pinchBaseScale <= 0 {
				pinchBaseScale = 1.0
			}
			relScale := float64(ev.Value) / pinchBaseScale
			curRowH := spec.RowHeight()
			if isGrid {
				const (
					zoomInThreshold  = 1.12
					zoomOutThreshold = 0.89
				)
				if relScale >= zoomInThreshold || relScale <= zoomOutThreshold {
					deltaCols := 1
					if relScale >= zoomInThreshold {
						deltaCols = -1
					}
					if nextRowH, changed := stepRowHeightForGridCols(curRowH, deltaCols, spec.ZoomBounds); changed {
						pinchBaseScale = float64(ev.Value)
						pinchSnapBack.Set(false)
						pinchLiveScale.Set(1.0)
						spec.SetRowHeight(nextRowH, false)
						return
					}
				}
				clampedScale := clampFloat(relScale, 0.65, 1.42, 1.0)
				pinchSnapBack.Set(false)
				pinchLiveScale.Set(clampedScale)
				return
			}
			nextRowH := ClampRowHeight(curRowH*relScale, spec.ZoomBounds)
			if math.Abs(nextRowH-curRowH) >= 0.01 {
				pinchBaseScale = float64(ev.Value)
				pinchSnapBack.Set(false)
				pinchLiveScale.Set(1.0)
				spec.SetRowHeight(nextRowH, false)
			}
		case nsgocore.GestureEnded, nsgocore.GestureCancelled:
			pinchActive = false
			pinchBaseScale = 1.0
			if pinchLiveScale.Get() != 1.0 {
				pinchSnapBack.Set(true)
				pinchLiveScale.Set(1.0)
			}
			if spec.FlushRowHeight != nil {
				spec.FlushRowHeight()
			}
		}
	}

	mainContentNode := nsgocore.Show{
		When: useGPUMemo.Get,
		Then: func(cx *nsgocore.Scope) nsgocore.Node {
			return nsgocore.Show{
				When: func() bool { return !hasItems() },
				Then: func(cx *nsgocore.Scope) nsgocore.Node {
					var inner nsgocore.Node
					if spec.Empty != nil {
						inner = spec.Empty(cx)
					}
					return nsgocore.View{
						Style: nsgocore.Style{
							FlexGrow:       1,
							JustifyContent: nsgocore.JustifyCenter,
							AlignItems:     nsgocore.AlignCenter,
						},
						Children: []nsgocore.Node{inner},
					}
				},
				Else: func(cx *nsgocore.Scope) nsgocore.Node {
					return renderGPUCanvas(cx, &spec, gpuState, activePagesID, pagesExpanded, togglePagesOverlay, closePagesOverlay, focusGallery, canvasHeaderHSig, planMemo, modeMemo)
				},
			}
		},
		Else: func(*nsgocore.Scope) nsgocore.Node {
			return nsgocore.View{
				Style:    ui.FillRest,
				OnPinch:  listPinchHandler,
				Children: []nsgocore.Node{scrollNode},
			}
		},
	}

	children := make([]nsgocore.Node, 0, 3)
	if spec.Header != nil {
		children = append(children, nsgocore.View{
			OnLayout: func(b nsgocore.Bounds) {
				headerH = float64(b.Size.Height)
				if vpH := currentViewportH(); math.Abs(viewportHSig.Get()-vpH) >= 1 {
					viewportHSig.Set(vpH)
					syncBandNow(scrollY)
				}
			},
			Children: []nsgocore.Node{spec.Header(cx)},
		})
	}
	children = append(children,
		mainContentNode,
		nsgocore.Show{
			When: marqueeActive.Get,
			Then: func(cx *nsgocore.Scope) nsgocore.Node {
				colors := ui.ColorsOf(cx)
				return nsgocore.View{
					TestID:        "gallery-marquee-box",
					PointerEvents: nsgocore.PointerEventsNone,
					StyleFunc: func() nsgocore.Style {
						r := marqueeRect.Get()
						if r.Width < 2 && r.Height < 2 {
							return nsgocore.Style{Position: nsgocore.Absolute, Width: nsgocore.Pt(0), Height: nsgocore.Pt(0)}
						}
						return nsgocore.Style{
							Position:     nsgocore.Absolute,
							Left:         nsgocore.Pt(r.X),
							Top:          nsgocore.Pt(r.Y),
							Width:        nsgocore.Pt(r.Width),
							Height:       nsgocore.Pt(r.Height),
							CornerRadius: 3,
							BorderWidth:  1,
							BorderColor:  colors.Accent().Faded(0.85),
							Background:   colors.Accent().Faded(0.10),
						}
					},
				}
			},
		},
		nsgocore.Show{
			When: func() bool { return activePagesID.Get() != "" },
			Then: func(cx *nsgocore.Scope) nsgocore.Node {
				return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
					ps := planMemo.Get()
					return renderPagesOverlay(
						cx,
						&spec,
						activePagesID,
						pagesExpanded,
						activePagesOrigin.Get(),
						closePagesOverlay,
						focusGallery,
						float64(containerWidth.Get()),
						containerHSig.Get(),
						ps.padX,
					)
				})
			},
		},
	)

	var navHasPreferredX bool
	var navPreferredX float64
	var navLastID string
	var navLastIdx = -1

	ensureSlotVisible := func(ps planState, idx int) {
		if idx < 0 || idx >= ps.plan.SlotCount() {
			return
		}
		slot := ps.plan.SlotAt(idx)
		ch := canvasHeaderHSig.Get()
		itemTop := ch + float64(ps.padY+slot.Y)
		itemBot := itemTop + float64(slot.FullH)
		const margin = 16.0
		if useGPUMemo.Get() {
			prevY := gpuState.cam.y
			if gpuState.cam.EnsureVerticalVisible(itemTop, itemBot, margin, animationsEnabled(cx, &spec)) {
				if !spec.SyncMode && gpuState.motion != nil && gpuState.motion.IsAPIJumpDelta(math.Abs(gpuState.cam.targetY-prevY), gpuState.cam.vpH) {
					gpuState.notifyJump(true)
				}
				gpuState.visCacheValid = false
				gpuState.markDirty()
			}
			return
		}
		vpH := currentViewportH()
		nextTotalH := ch + float64(ps.padY*2+ps.plan.TotalHeight)
		nextMax := max(0.0, nextTotalH-vpH)
		nextY := scrollY
		if itemTop < nextY+margin {
			nextY = max(0.0, itemTop-margin)
		} else if itemBot > nextY+vpH-margin {
			nextY = min(nextMax, itemBot-vpH+margin)
		}
		if math.Abs(nextY-scrollY) >= 0.5 {
			dy := math.Abs(nextY - scrollY)
			maxScrollY = nextMax
			scrollY = nextY
			if !spec.SyncMode && nonGPUThrottleEnabled() && listMotion != nil && listMotion.IsAPIJumpDelta(dy, vpH) {
				if listMotion.NotifyJump(true) {
					listThrottledSig.Set(true)
					if spec.OnScrollMotion != nil {
						spec.OnScrollMotion(true, nil)
					}
				}
			}
			syncBandNow(nextY)
			syncListScrollAnim(nextY)
			scrollRef.ScrollTo(nsgocore.Point{Y: nsgocore.Points(nextY)}, false)
		}
	}

	moveSelection := func(dir Direction) bool {
		if disposed || spec.SelectItem == nil || spec.Count == nil || spec.IDAt == nil {
			return false
		}
		if coverID := activePagesID.Get(); coverID != "" {
			switch dir {
			case DirLeft, DirUp:
				return stepPagesOverlaySelection(&spec, coverID, -1)
			case DirRight, DirDown:
				return stepPagesOverlaySelection(&spec, coverID, 1)
			}
			return false
		}
		count := spec.Count()
		if count <= 0 {
			return false
		}
		var curID string
		if spec.SelectedIDs != nil {
			if sel := spec.SelectedIDs(); len(sel) > 0 {
				curID = sel[0]
			}
		}
		mode := modeMemo.Get()
		ps := planMemo.Get()
		if curID == "" {
			id0 := spec.IDAt(0)
			if id0 == "" {
				return false
			}
			navHasPreferredX = false
			navLastID = id0
			navLastIdx = 0
			spec.SelectItem(id0, false, false)
			if mode == ModeFreeform && useGPUMemo.Get() {
				if n := gpuState.scene.byID[id0]; n != nil {
					if gpuState.cam.EnsureFreeformVisible(n.x.target, n.y.target, n.w.target, max(n.h.target, n.fullH), 48, animationsEnabled(cx, &spec)) {
						gpuState.visCacheValid = false
						gpuState.markDirty()
					}
				}
			} else {
				ensureSlotVisible(ps, 0)
			}
			return true
		}

		if mode == ModeFreeform && useGPUMemo.Get() {
			navHasPreferredX = false
			nextNode := gpuState.scene.FindNextFreeform(curID, dir)
			if nextNode == nil {
				return true
			}
			navLastID = nextNode.id
			navLastIdx = nextNode.index
			if nextNode.id != curID {
				spec.SelectItem(nextNode.id, false, false)
			}
			if gpuState.cam.EnsureFreeformVisible(nextNode.x.target, nextNode.y.target, nextNode.w.target, max(nextNode.h.target, nextNode.fullH), 48, animationsEnabled(cx, &spec)) {
				gpuState.visCacheValid = false
				gpuState.markDirty()
			}
			return true
		}

		curIdx := -1
		if navLastIdx >= 0 && navLastIdx < count && spec.IDAt(navLastIdx) == curID {
			curIdx = navLastIdx
		} else if spec.IndexOfID != nil {
			curIdx = spec.IndexOfID(curID)
		} else {
			for i := 0; i < count; i++ {
				if spec.IDAt(i) == curID {
					curIdx = i
					break
				}
			}
		}
		if curIdx < 0 {
			curIdx = 0
		}

		nextIdx := curIdx
		if mode == ModeList || ps.plan.SlotCount() != count {
			navHasPreferredX = false
			switch dir {
			case DirLeft, DirUp:
				nextIdx = max(0, curIdx-1)
			case DirRight, DirDown:
				nextIdx = min(count-1, curIdx+1)
			}
		} else {
			switch dir {
			case DirLeft:
				navHasPreferredX = false
				nextIdx = max(0, curIdx-1)
			case DirRight:
				navHasPreferredX = false
				nextIdx = min(count-1, curIdx+1)
			case DirUp, DirDown:
				curSlot := ps.plan.SlotAt(curIdx)
				targetRow := curSlot.Row - 1
				if dir == DirDown {
					targetRow = curSlot.Row + 1
				}
				if targetRow >= 0 && targetRow < ps.plan.RowCount() {
					if !navHasPreferredX || navLastID != curID {
						navPreferredX = float64(curSlot.X) + float64(curSlot.W)*0.5
						navHasPreferredX = true
					}
					row := ps.plan.RowAt(targetRow)
					bestIdx := row.Start
					bestDist := math.MaxFloat64
					for i := row.Start; i < row.End; i++ {
						s := ps.plan.SlotAt(i)
						d := math.Abs((float64(s.X) + float64(s.W)*0.5) - navPreferredX)
						if d < bestDist {
							bestDist = d
							bestIdx = i
						}
					}
					nextIdx = bestIdx
				}
			}
		}

		nextID := spec.IDAt(nextIdx)
		navLastIdx = nextIdx
		navLastID = nextID
		if nextID != "" && nextID != curID {
			spec.SelectItem(nextID, false, false)
		}
		ensureSlotVisible(ps, nextIdx)
		return true
	}

	zoomFreeform := func(factor float64) bool {
		if !useGPUMemo.Get() || modeMemo.Get() != ModeFreeform || activePagesID.Get() != "" {
			return false
		}
		gpuState.cam.ZoomAroundScreen(factor, gpuState.cam.vpW*0.5, gpuState.cam.vpH*0.5, !animationsEnabled(cx, &spec))
		gpuState.markDirty()
		return true
	}

	resetFreeformView := func() bool {
		if !useGPUMemo.Get() || modeMemo.Get() != ModeFreeform || activePagesID.Get() != "" {
			return false
		}
		if minX, minY, maxX, maxY, ok := gpuState.scene.WorldBounds(); ok {
			gpuState.cam.FitWorldBounds(minX, minY, maxX, maxY, 80, animationsEnabled(cx, &spec))
		} else {
			gpuState.cam.FitWorldBounds(0, 0, 0, 0, 80, animationsEnabled(cx, &spec))
		}
		gpuState.markDirty()
		return true
	}

	if spec.Controller != nil {
		ctrl := spec.Controller
		ctrl.moveSelection = moveSelection
		ctrl.zoomFreeform = zoomFreeform
		ctrl.resetFreeformView = resetFreeformView
		ctrl.closePagesOverlay = func() bool {
			if activePagesID.GetUntracked() == "" {
				return false
			}
			closePagesOverlay()
			return true
		}
		ctrl.trimIdleCache = func(keepHi, keepLo int) (int, int) {
			if gpuState == nil || gpuState.atlas == nil {
				return 0, 0
			}
			return gpuState.atlas.TrimIdle(keepHi, keepLo)
		}
		cx.Cleanup(func() {
			ctrl.moveSelection = nil
			ctrl.zoomFreeform = nil
			ctrl.resetFreeformView = nil
			ctrl.closePagesOverlay = nil
			ctrl.trimIdleCache = nil
		})
	}

	return nsgocore.View{
		TestID:    "gallery-container",
		Ref:       containerRef,
		Focusable: func() bool { return true },
		Style:     ui.FillRest,
		OnBlur: func() {
			if gpuState.spaceHeld || gpuState.spacePanned {
				gpuState.spaceHeld = false
				gpuState.spacePanned = false
				if gpuState.finishSpacePan != nil {
					gpuState.finishSpacePan()
				}
				gpuState.updateFreeformCursor(false)
			}
		},
		OnKeyDown: func(ev nsgocore.KeyEvent) bool {
			if spec.CanDismissOverlay != nil && !spec.CanDismissOverlay() {
				return false
			}
			coverID := activePagesID.Get()
			if coverID == "" {
				if modeMemo.Get() == ModeFreeform {
					key := strings.ToLower(strings.TrimSpace(ev.Key))
					switch key {
					case "space":
						if !ev.Modifiers.Platform && !ev.Modifiers.Control && !ev.Modifiers.Alt {
							if !gpuState.spaceHeld {
								gpuState.spaceHeld = true
								gpuState.spacePanned = false
								if useGPUMemo.Get() {
									gpuState.updateFreeformCursor(false)
								}
							}
							return true
						}
					case "0":
						if useGPUMemo.Get() && (ev.Modifiers.Platform || ev.Modifiers.Control) {
							if minX, minY, maxX, maxY, ok := gpuState.scene.WorldBounds(); ok {
								gpuState.cam.FitWorldBounds(minX, minY, maxX, maxY, 80, animationsEnabled(cx, &spec))
								gpuState.markDirty()
							}
							return true
						}
					}
				}
				return false
			}
			if spec.CanDismissOverlay != nil && !spec.CanDismissOverlay() {
				return false
			}
			switch ev.Key {
			case "escape", "Escape":
				closePagesOverlay()
				return true
			case "left", "Left", "ArrowLeft", "up", "Up", "ArrowUp":
				if !ev.Modifiers.Platform && !ev.Modifiers.Control && !ev.Modifiers.Alt && !ev.Modifiers.Shift {
					return stepPagesOverlaySelection(&spec, coverID, -1)
				}
			case "right", "Right", "ArrowRight", "down", "Down", "ArrowDown":
				if !ev.Modifiers.Platform && !ev.Modifiers.Control && !ev.Modifiers.Alt && !ev.Modifiers.Shift {
					return stepPagesOverlaySelection(&spec, coverID, 1)
				}
			}
			return false
		},
		OnKeyUp: func(ev nsgocore.KeyEvent) {
			if strings.ToLower(strings.TrimSpace(ev.Key)) != "space" || !gpuState.spaceHeld {
				return
			}
			didPan := gpuState.spacePanned
			gpuState.spaceHeld = false
			gpuState.spacePanned = false
			if gpuState.finishSpacePan != nil {
				gpuState.finishSpacePan()
			}
			gpuState.updateFreeformCursor(false)
			if didPan || activePagesID.Get() != "" || (spec.CanDismissOverlay != nil && !spec.CanDismissOverlay()) || ev.Modifiers.Platform || ev.Modifiers.Control || ev.Modifiers.Alt {
				return
			}
			if modeMemo.Get() == ModeFreeform && spec.SelectedIDs != nil && spec.OnActivate != nil {
				if sel := spec.SelectedIDs(); len(sel) > 0 && sel[0] != "" {
					spec.OnActivate(sel[0])
				}
			}
		},
		OnLayout: func(b nsgocore.Bounds) {
			containerH = float64(b.Size.Height)
			if containerH > 0 && math.Abs(containerHSig.Get()-containerH) >= 1 {
				containerHSig.Set(containerH)
			}
			if vpH := currentViewportH(); math.Abs(viewportHSig.Get()-vpH) >= 1 {
				viewportHSig.Set(vpH)
				syncBandNow(scrollY)
			}
			w := b.Size.Width
			if w <= 0 {
				return
			}
			if !hasLayoutWidth {
				hasLayoutWidth = true
				containerWidth.Set(w)
				return
			}
			if math.Abs(float64(w-containerWidth.Get())) < 1 {
				if widthTimer != nil {
					widthTimer.Stop()
					widthTimer = nil
				}
				if liveWidthScale.Get() != 1.0 {
					liveWidthScale.Set(1.0)
				}
				return
			}
			if spec.SyncMode || layoutPrefsMemo.Get().layoutMode == ModeGrid || useGPUMemo.Get() {
				if widthTimer != nil {
					widthTimer.Stop()
					widthTimer = nil
				}
				if liveWidthScale.Get() != 1.0 {
					liveWidthScale.Set(1.0)
				}
				containerWidth.Set(w)
				return
			}
			if cw := float64(containerWidth.Get()); cw > 0 {
				liveWidthScale.Set(float64(w) / cw)
			}
			pendingWidth = w
			if widthTimer != nil {
				widthTimer.Stop()
			}
			widthTimer = time.AfterFunc(widthDebounce, func() {
				spec.PostUI(func() {
					if !disposed && pendingWidth > 0 && math.Abs(float64(pendingWidth-containerWidth.Get())) >= 1 {
						liveWidthScale.Set(1.0)
						containerWidth.Set(pendingWidth)
					}
				})
			})
		},
		OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
			if activePagesID.Get() == "" && spec.OnBackgroundContextMenu != nil {
				spec.OnBackgroundContextMenu(ev.PagePosition)
			}
		},
		OnMouseDown: func(ev nsgocore.MouseButtonEvent) {
			if useGPUMemo.Get() || ev.Button != nsgocore.MouseButtonLeft {
				return
			}
			px, py := float64(ev.Position.X), float64(ev.Position.Y)
			if cw := float64(containerWidth.Get()); cw > 40 && px >= cw-20 {
				return
			}
			if py < headerH || (py-headerH+scrollY) < canvasHeaderHSig.Get() {
				return
			}
			focusGallery()
			if !hasItems() || activePagesID.Get() != "" || itemAtPoint(px, py) >= 0 {
				return
			}
			marqueeActive.Set(true)
			marqueeStartX = px
			marqueeStartContentY = py - headerH + scrollY
			marqueeCurX = px
			marqueeCurY = py
			additive := ev.Modifiers.Platform || ev.Modifiers.Control || ev.Modifiers.Shift
			marqueeAdditive = additive
			if additive && spec.SelectedIDs != nil {
				marqueeBase = slices.Clone(spec.SelectedIDs())
			} else {
				marqueeBase = nil
				closePagesOverlay()
				if spec.ClearSelect != nil {
					spec.ClearSelect()
				}
			}
			updateMarquee()
		},
		OnMouseMove: func(ev nsgocore.MouseEvent) {
			if useGPUMemo.Get() || !marqueeActive.Get() {
				return
			}
			marqueeCurX = float64(ev.Position.X)
			marqueeCurY = float64(ev.Position.Y)
			if spec.SyncMode {
				if containerH > 120 && marqueeCurY > containerH-40 && maxScrollY > 0 {
					nextY := math.Min(maxScrollY, scrollY+(marqueeCurY-(containerH-40))*0.25)
					if nextY != scrollY {
						scrollY = nextY
						syncBandNow(nextY)
						scrollRef.ScrollTo(nsgocore.Point{Y: nsgocore.Points(nextY)}, false)
					}
				} else if marqueeCurY < headerH+40 && scrollY > 0 {
					nextY := math.Max(0, scrollY-((headerH+40)-marqueeCurY)*0.25)
					if nextY != scrollY {
						scrollY = nextY
						syncBandNow(nextY)
						scrollRef.ScrollTo(nsgocore.Point{Y: nsgocore.Points(nextY)}, false)
					}
				}
			} else {
				syncListAutoScroll()
			}
			updateMarquee()
		},
		OnMouseUp: func(ev nsgocore.MouseButtonEvent) {
			if useGPUMemo.Get() || !marqueeActive.Get() {
				return
			}
			startY := marqueeStartContentY - scrollY + headerH
			dx := marqueeCurX - marqueeStartX
			dy := marqueeCurY - startY
			if dx*dx+dy*dy < 16 && !marqueeAdditive {
				if idx := itemAtPoint(float64(ev.Position.X), float64(ev.Position.Y)); idx >= 0 && spec.IDAt != nil {
					if id := spec.IDAt(idx); id != "" && spec.SelectItem != nil {
						spec.SelectItem(id, false, false)
					}
				} else {
					closePagesOverlay()
					if spec.ClearSelect != nil {
						spec.ClearSelect()
					}
				}
			}
			marqueeActive.Set(false)
			marqueeBase = nil
			if !listDragActive {
				haltListAutoScroll()
			}
		},
		Children: children,
	}
}
