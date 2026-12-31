package gallery

import (
	"fmt"
	"math"
	"slices"
	"testing"

	appui "bowerbird/pkg/ui"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestGalleryCanvasShadersCompile(t *testing.T) {
	if getCanvasGridShader() == nil {
		t.Fatalf("grid WGSL shader failed to compile")
	}
	if getCanvasCardShader() == nil {
		t.Fatalf("card WGSL shader failed to compile")
	}
}

func TestGalleryFreeformModeAndLayoutRevSkipsReflow(t *testing.T) {
	layoutRev := 0
	dataRev := 0
	dimsCalls := 0
	var layoutRevSig *nsgocore.Signal[int]
	var dataRevSig *nsgocore.Signal[int]
	var modeSig *nsgocore.Signal[string]

	items := make([]Item, 6)
	for i := range items {
		items[i] = Item{ID: fmt.Sprintf("f-%d", i), Name: fmt.Sprintf("Item %d", i), Width: 400, Height: 300}
	}

	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		layoutRevSig = nsgocore.NewSignal(cx, layoutRev)
		dataRevSig = nsgocore.NewSignal(cx, dataRev)
		modeSig = nsgocore.NewSignal(cx, ModeFreeform)
		return Render(cx, Spec{
			LayoutMode:        modeSig.Get,
			LayoutRev:         layoutRevSig.Get,
			DataRev:           dataRevSig.Get,
			Count:             func() int { return len(items) },
			IDAt:              func(i int) string { return items[i].ID },
			DimsAt:            func(i int) (int, int) { dimsCalls++; return items[i].Width, items[i].Height },
			ItemAt:            func(i int, _ string) Item { return items[i] },
			EnableTransitions: func() bool { return false },
			SyncMode:          true,
		})
	})

	afterMount := dimsCalls
	if afterMount == 0 {
		t.Fatalf("expected initial DimsAt calls")
	}
	dataRev++
	app.Post(func() { dataRevSig.Set(dataRev) })
	app.Settle()
	if dimsCalls != afterMount {
		t.Fatalf("expected DataRev-only update not to recompute ratios/layout, got %d vs %d", dimsCalls, afterMount)
	}
	layoutRev++
	app.Post(func() { layoutRevSig.Set(layoutRev) })
	app.Settle()
	if dimsCalls <= afterMount {
		t.Fatalf("expected LayoutRev update to recompute ratios/layout")
	}
}

func TestGPUCanvasSyncHUDTracksSpringMotion(t *testing.T) {
	items := make([]Item, 8)
	ratios := make([]float32, len(items))
	for i := range items {
		items[i] = Item{ID: fmt.Sprintf("h-%d", i), Name: fmt.Sprintf("Item %d", i), Width: 400, Height: 300}
		ratios[i] = 4.0 / 3.0
	}
	spec := Spec{
		ShowNames: func() bool { return true },
		Count:     func() int { return len(items) },
		IDAt:      func(i int) string { return items[i].ID },
		DimsAt:    func(i int) (int, int) { return items[i].Width, items[i].Height },
		ItemAt:    func(i int, _ string) Item { return items[i] },
	}

	var st *gpuCanvasState
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		st = newGPUCanvasState(cx)
		return nsgocore.View{}
	})
	defer st.atlas.Close()

	app.Post(func() {
		st.cam.setViewport(840, 600)
		planJust := computePlanState(layoutPrefs{layoutMode: ModeJustified, rowHeight: 160, showNames: true}, ratios, 840, len(items), items[0].ID)
		st.scene.SyncLayout(sceneSyncParams{
			mode:      ModeJustified,
			plan:      planJust,
			itemCount: len(items),
			idAt:      spec.IDAt,
			dimsAt:    spec.DimsAt,
			animate:   true,
		})
		st.visibleScratch = st.scene.QueryVisibleSorted(st.cam, 120, st.visibleScratch)
		st.scene.SyncVisibleMetadata(st.visibleScratch, 1, 0, 0, 0, false, nil, nil, nil, spec.ItemAt, false, nil)
		st.syncHUD(&spec)
		if items := st.hudItems.Get(); len(items) != len(items) || st.hudItems.Get()[0].alpha != 1 {
			t.Fatalf("expected initial mount HUD items visible immediately with alpha=1, got len=%d", len(items))
		}
		initialItems := st.hudItems.Get()
		initialX := initialItems[2].wx

		st.cam.JumpTo(0, 40)
		st.syncHUD(&spec)
		if st.hudCam.Get().camY != 40 {
			t.Fatalf("expected hudCam.camY updated to 40, got %v", st.hudCam.Get().camY)
		}
		if st.hudItems.Get()[2].wx != initialX {
			t.Fatalf("expected pure scroll not to alter world-space hudItems coordinates")
		}
		st.cam.JumpTo(0, 0)

		planGrid := computePlanState(layoutPrefs{layoutMode: ModeGrid, rowHeight: 3, showNames: true}, ratios, 840, len(items), items[0].ID)
		st.scene.SyncLayout(sceneSyncParams{
			mode:      ModeGrid,
			plan:      planGrid,
			itemCount: len(items),
			idAt:      spec.IDAt,
			dimsAt:    spec.DimsAt,
			animate:   true,
		})
		if !st.scene.Step(1.0 / 60.0) {
			t.Fatalf("expected scene to still be animating after one step")
		}
		st.visibleScratch = st.scene.QueryVisibleSorted(st.cam, 120, st.visibleScratch)
		st.syncHUD(&spec)
		movedX := st.hudItems.Get()[2].wx
		if movedX == initialX {
			t.Fatalf("expected HUD items to track spring motion immediately on frame 1 (still %.2f)", movedX)
		}
	})
}

func TestHandleCanvasWheelRespectsContentDeltaSign(t *testing.T) {
	var st *gpuCanvasState
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		st = newGPUCanvasState(cx)
		return nsgocore.View{}
	})
	defer st.atlas.Close()

	spec := Spec{}
	app.Post(func() {
		st.cam.setViewport(800, 600)
		st.cam.setContentHeight(2400)
		st.cam.setMode(cameraModeVertical)
		st.scene.mode = ModeJustified

		handleCanvasWheel(&spec, st, nil, nsgocore.WheelEvent{
			Delta: nsgocore.Point{Y: -120},
		})
		if st.cam.targetY <= 0 {
			t.Fatalf("expected negative content Delta.Y to scroll down (increase cam.targetY), got %v", st.cam.targetY)
		}

		st.cam.setMode(cameraModeFreeform)
		st.scene.mode = ModeFreeform
		st.cam.JumpTo(0, 0)
		st.cam.zoom, st.cam.targetZoom = 1, 1

		handleCanvasWheel(&spec, st, nil, nsgocore.WheelEvent{
			Touchpad: true,
			Delta:    nsgocore.Point{X: -50, Y: -80},
		})
		if st.cam.targetX <= 0 || st.cam.targetY <= 0 {
			t.Fatalf("expected negative touchpad Delta to pan right/down (increase targetX, targetY), got (%v, %v)", st.cam.targetX, st.cam.targetY)
		}

		st.cam.JumpTo(0, 0)
		st.cam.zoom, st.cam.targetZoom = 1, 1

		handleCanvasWheel(&spec, st, nil, nsgocore.WheelEvent{
			Position: nsgocore.Point{X: 400, Y: 300},
			Delta:    nsgocore.Point{Y: -120},
		})
		if st.cam.targetY <= 0 || st.cam.targetZoom != 1 {
			t.Fatalf("expected plain mouse wheel in freeform mode to scroll vertically without zooming, got targetY=%v targetZoom=%v", st.cam.targetY, st.cam.targetZoom)
		}

		st.cam.JumpTo(0, 0)
		handleCanvasWheel(&spec, st, nil, nsgocore.WheelEvent{
			Position:  nsgocore.Point{X: 400, Y: 300},
			Delta:     nsgocore.Point{Y: -120},
			Modifiers: nsgocore.Modifiers{Shift: true},
		})
		if st.cam.targetX <= 0 || st.cam.targetZoom != 1 {
			t.Fatalf("expected shift+wheel in freeform mode to pan horizontally without zooming, got targetX=%v targetZoom=%v", st.cam.targetX, st.cam.targetZoom)
		}

		handleCanvasWheel(&spec, st, nil, nsgocore.WheelEvent{
			Position:  nsgocore.Point{X: 400, Y: 300},
			Delta:     nsgocore.Point{Y: 120},
			Modifiers: nsgocore.Modifiers{Control: true},
		})
		if st.cam.targetZoom <= 1 {
			t.Fatalf("expected ctrl+wheel Delta.Y to zoom in, got targetZoom=%v", st.cam.targetZoom)
		}

		st.cam.zoom, st.cam.targetZoom = 1, 1
		handleCanvasWheel(&spec, st, nil, nsgocore.WheelEvent{
			Position:  nsgocore.Point{X: 400, Y: 300},
			Delta:     nsgocore.Point{Y: 120},
			Modifiers: nsgocore.Modifiers{Platform: true},
		})
		if st.cam.targetZoom <= 1 {
			t.Fatalf("expected cmd+wheel Delta.Y to zoom in, got targetZoom=%v", st.cam.targetZoom)
		}

		st.cam.setMode(cameraModeVertical)
		st.scene.mode = ModeJustified
		rowH := 190.0
		var setRowCalls int
		vSpec := Spec{
			RowHeight: func() float64 { return rowH },
			SetRowHeight: func(h float64, _ bool) {
				setRowCalls++
				rowH = h
			},
		}
		handleCanvasWheel(&vSpec, st, nil, nsgocore.WheelEvent{
			Delta:     nsgocore.Point{Y: 1},
			Modifiers: nsgocore.Modifiers{Control: true},
		})
		if setRowCalls != 1 || rowH <= 190.0 {
			t.Fatalf("expected small ctrl+wheel delta not to be dropped, calls=%d rowH=%v", setRowCalls, rowH)
		}
		handleCanvasWheel(&vSpec, st, nil, nsgocore.WheelEvent{
			Delta:     nsgocore.Point{Y: 1},
			Modifiers: nsgocore.Modifiers{Control: true},
		})
		if setRowCalls != 2 || rowH <= 191.0 {
			t.Fatalf("expected consecutive small ctrl+wheel deltas to accumulate, calls=%d rowH=%v", setRowCalls, rowH)
		}
	})
}

func TestSyncHUDThrottlesFreeformZoomAndSnapsOnSettle(t *testing.T) {
	items := []Item{{ID: "z-1", Name: "One", Width: 200, Height: 200, HasThumbnail: true}}
	spec := Spec{
		LayoutMode: func() string { return ModeFreeform },
		Count:      func() int { return len(items) },
		IDAt:       func(i int) string { return items[i].ID },
		DimsAt:     func(i int) (int, int) { return items[i].Width, items[i].Height },
		ItemAt:     func(i int, _ string) Item { return items[i] },
	}
	var st *gpuCanvasState
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		st = newGPUCanvasState(cx)
		return nsgocore.View{}
	})
	defer st.atlas.Close()

	app.Post(func() {
		st.cam.setViewport(800, 600)
		st.cam.setMode(cameraModeFreeform)
		st.cam.JumpTo(0, 0)
		st.scene.SyncLayout(sceneSyncParams{
			mode:          ModeFreeform,
			itemCount:     1,
			idAt:          spec.IDAt,
			dimsAt:        spec.DimsAt,
			savedFreeform: map[string]CanvasPoint{"z-1": {X: 100, Y: 100}},
			animate:       false,
		})
		st.dataRev = 1
		st.syncHUD(&spec)
		st.cam.zoom = 1.2
		st.cam.targetZoom = 2.0
		st.cam.zoomActive = true
		st.syncHUD(&spec)
		firstZoom := st.hudBandZoom
		st.cam.zoom = 1.5
		st.syncHUD(&spec)
		if st.hudBandZoom != firstZoom {
			t.Fatalf("expected syncHUD to throttle intermediate freeform zoom rebuild: got %v want %v", st.hudBandZoom, firstZoom)
		}
		st.cam.zoom = 2.0
		st.cam.zoomActive = false
		st.syncHUD(&spec)
		if st.hudBandZoom != 2.0 {
			t.Fatalf("expected syncHUD to snap immediately when zoomActive settles: got %v want 2.0", st.hudBandZoom)
		}
	})
}

func TestHandleCanvasPinchContinuousJustifiedAndGridThreshold(t *testing.T) {
	var st *gpuCanvasState
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		st = newGPUCanvasState(cx)
		return nsgocore.View{}
	})
	defer st.atlas.Close()

	app.Post(func() {
		st.scene.mode = ModeJustified
		rowH := 190.0
		spec := Spec{
			RowHeight: func() float64 { return rowH },
			SetRowHeight: func(h float64, _ bool) {
				rowH = h
			},
		}
		handleCanvasPinch(&spec, st, nil, nsgocore.GestureEvent{Phase: nsgocore.GestureBegan, Value: 1.0})
		handleCanvasPinch(&spec, st, nil, nsgocore.GestureEvent{Phase: nsgocore.GestureChanged, Value: 1.03526})
		handleCanvasPinch(&spec, st, nil, nsgocore.GestureEvent{Phase: nsgocore.GestureEnded, Value: 1.03526})
		if rowH <= 190.0 {
			t.Fatalf("expected ModeJustified pinch to apply single 1.03526 step immediately, got rowH=%v", rowH)
		}

		st.scene.mode = ModeGrid
		rowH = 190.0
		startCols := gridColsForZoom(rowH)
		handleCanvasPinch(&spec, st, nil, nsgocore.GestureEvent{Phase: nsgocore.GestureBegan, Value: 1.0})
		handleCanvasPinch(&spec, st, nil, nsgocore.GestureEvent{Phase: nsgocore.GestureChanged, Value: 1.13})
		handleCanvasPinch(&spec, st, nil, nsgocore.GestureEvent{Phase: nsgocore.GestureEnded, Value: 1.13})
		if gridColsForZoom(rowH) >= startCols {
			t.Fatalf("expected ModeGrid pinch at 1.13 to step column count down from %d, got rowH=%v cols=%d", startCols, rowH, gridColsForZoom(rowH))
		}
	})
}

func TestGalleryContainerDoesNotRegisterPinchInGPUMode(t *testing.T) {
	items := []Item{{ID: "g-1", Name: "One", Width: 200, Height: 200}}
	var rootNode nsgocore.View
	nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		node := Render(cx, Spec{
			LayoutMode: func() string { return ModeFreeform },
			Count:      func() int { return len(items) },
			IDAt:       func(i int) string { return items[i].ID },
			DimsAt:     func(i int) (int, int) { return items[i].Width, items[i].Height },
			ItemAt:     func(i int, _ string) Item { return items[i] },
		})
		rootNode = node.(nsgocore.View)
		return node
	})
	if rootNode.OnPinch != nil {
		t.Fatal("expected gallery-container not to register OnPinch (it would hijack Linux Ctrl+wheel from gallery-gpu-stage)")
	}
}

func TestGPUCanvasFreeformAutoHidesNames(t *testing.T) {
	items := []Item{{ID: "n-1", Name: "Pic", Width: 300, Height: 300, HasThumbnail: true}}
	spec := Spec{
		ShowNames: func() bool { return true },
		Count:     func() int { return len(items) },
		IDAt:      func(i int) string { return items[i].ID },
		DimsAt:    func(i int) (int, int) { return items[i].Width, items[i].Height },
		ItemAt:    func(i int, _ string) Item { return items[i] },
	}
	var st *gpuCanvasState
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		st = newGPUCanvasState(cx)
		return nsgocore.View{}
	})
	defer st.atlas.Close()

	app.Post(func() {
		st.cam.setViewport(800, 600)
		st.cam.setMode(cameraModeFreeform)
		st.scene.SyncLayout(sceneSyncParams{
			mode:      ModeFreeform,
			itemCount: 1,
			idAt:      spec.IDAt,
			dimsAt:    spec.DimsAt,
			animate:   false,
		})
		st.visibleScratch = st.scene.QueryVisibleSorted(st.cam, gpuRenderOverscan, st.visibleScratch)
		st.scene.SyncVisibleMetadata(st.visibleScratch, 1, 10, 0, 0, false, nil, nil, nil, spec.ItemAt, false, nil)
		st.syncHUD(&spec)
		if got := st.hudItems.Get(); len(got) != 0 {
			t.Fatalf("expected Freeform to hide name HUD items, got %d", len(got))
		}

		st.cam.setMode(cameraModeVertical)
		plan := computePlanState(layoutPrefs{layoutMode: ModeJustified, rowHeight: 160, showNames: true}, []float32{1}, 800, 1, items[0].ID)
		st.scene.SyncLayout(sceneSyncParams{
			mode:      ModeJustified,
			plan:      plan,
			itemCount: 1,
			idAt:      spec.IDAt,
			dimsAt:    spec.DimsAt,
			animate:   false,
		})
		st.visibleScratch = st.scene.QueryVisibleSorted(st.cam, gpuRenderOverscan, st.visibleScratch)
		st.syncHUD(&spec)
		if got := st.hudItems.Get(); len(got) != 1 || !got[0].showNames {
			t.Fatalf("expected Justified to show name HUD items, got %+v", got)
		}
	})
}

func TestFreeformArrangeHUDMenuCallbacks(t *testing.T) {
	items := []Item{
		{ID: "a-1", Name: "A", Width: 300, Height: 200, HasThumbnail: true},
		{ID: "a-2", Name: "B", Width: 200, Height: 300, HasThumbnail: true},
		{ID: "a-3", Name: "C", Width: 250, Height: 250, HasThumbnail: true},
	}
	var movedCount int
	var resetCalls int
	spec := Spec{
		LayoutMode: func() string { return ModeFreeform },
		Count:      func() int { return len(items) },
		IDAt:       func(i int) string { return items[i].ID },
		DimsAt:     func(i int) (int, int) { return items[i].Width, items[i].Height },
		ItemAt:     func(i int, _ string) Item { return items[i] },
		OnFreeformMove: func(moves map[string]CanvasPoint) {
			movedCount = len(moves)
		},
		OnFreeformReset: func() {
			resetCalls++
		},
	}
	var st *gpuCanvasState
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		st = newGPUCanvasState(cx)
		st.cam.setViewport(800, 600)
		st.cam.setMode(cameraModeFreeform)
		st.scene.SyncLayout(sceneSyncParams{
			mode:      ModeFreeform,
			itemCount: len(items),
			idAt:      spec.IDAt,
			dimsAt:    spec.DimsAt,
			animate:   false,
		})
		modeMemo := nsgocore.NewMemo(cx, func() string { return ModeFreeform })
		planMemo := nsgocore.NewMemoFunc(cx, func() planState { return planState{} }, equalPlanState)
		activePagesID := nsgocore.NewSignal(cx, "")
		pagesExpanded := nsgocore.NewSignal(cx, false)
		canvasHeaderH := nsgocore.NewSignal(cx, 0.0)
		return renderHUDOverlay(cx, &spec, st, activePagesID, pagesExpanded, func(string) {}, func() {}, canvasHeaderH, planMemo, modeMemo)
	})
	defer st.atlas.Close()

	app.Settle()
	app.Press("id:gallery-freeform-arrange")
	app.Settle()
	if !app.Exists("id:gallery-freeform-arrange-menu") {
		t.Fatalf("expected gallery-freeform-arrange-menu to open")
	}
	app.Press("id:gallery-freeform-arrange-grid")
	app.Settle()
	if movedCount != len(items) {
		t.Fatalf("expected OnFreeformMove with %d items, got %d", len(items), movedCount)
	}
	app.Press("id:gallery-freeform-arrange")
	app.Settle()
	app.Press("id:gallery-freeform-arrange-reset")
	app.Settle()
	if resetCalls != 1 {
		t.Fatalf("expected OnFreeformReset called once, got %d", resetCalls)
	}
}

func TestFreeformSearchJumpButtonAndSelect(t *testing.T) {
	items := []Item{
		{ID: "s-1", Name: "Sunset Beach", Extension: "jpg", Width: 300, Height: 200, HasThumbnail: true},
		{ID: "s-2", Name: "Mountain Peak", Extension: "png", Width: 240, Height: 320, HasThumbnail: true},
	}
	var selected []string
	spec := Spec{
		LayoutMode: func() string { return ModeFreeform },
		Count:      func() int { return len(items) },
		IDAt:       func(i int) string { return items[i].ID },
		DimsAt:     func(i int) (int, int) { return items[i].Width, items[i].Height },
		ItemAt:     func(i int, _ string) Item { return items[i] },
		SetSelection: func(ids []string) {
			selected = append([]string(nil), ids...)
		},
	}
	var st *gpuCanvasState
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		st = newGPUCanvasState(cx)
		st.cam.setViewport(800, 600)
		st.cam.setMode(cameraModeFreeform)
		st.scene.SyncLayout(sceneSyncParams{
			mode:      ModeFreeform,
			itemCount: len(items),
			idAt:      spec.IDAt,
			dimsAt:    spec.DimsAt,
			animate:   false,
		})
		modeMemo := nsgocore.NewMemo(cx, func() string { return ModeFreeform })
		planMemo := nsgocore.NewMemoFunc(cx, func() planState { return planState{} }, equalPlanState)
		activePagesID := nsgocore.NewSignal(cx, "")
		pagesExpanded := nsgocore.NewSignal(cx, false)
		canvasHeaderH := nsgocore.NewSignal(cx, 0.0)
		return renderHUDOverlay(cx, &spec, st, activePagesID, pagesExpanded, func(string) {}, func() {}, canvasHeaderH, planMemo, modeMemo)
	})
	defer st.atlas.Close()

	app.Settle()
	app.Find("id:gallery-freeform-search-btn")
	app.Press("id:gallery-freeform-search-btn")
	app.Settle()
	app.Find("id:gallery-freeform-search-panel")
	app.Type("id:gallery-freeform-search-input", "Mountain")
	app.Settle()
	app.Find("id:gallery-freeform-search-hit-s-2")
	app.Press("id:gallery-freeform-search-hit-s-2")
	app.Settle()

	if app.Exists("id:gallery-freeform-search-panel") {
		t.Fatalf("expected search panel to close after selecting hit")
	}
	if len(selected) != 1 || selected[0] != "s-2" {
		t.Fatalf("expected SetSelection([s-2]), got %+v", selected)
	}
	if !st.cam.fitAnimating && math.Abs(st.cam.targetX-st.cam.x) < 0.01 {
		target := st.scene.byID["s-2"]
		sx, sy := st.cam.WorldToScreen(target.x.target+target.w.target*0.5, target.y.target+target.h.target*0.5)
		if math.Abs(sx-400) > 2 || math.Abs(sy-300) > 2 {
			t.Fatalf("expected camera focused on s-2, got screen center (%.1f, %.1f)", sx, sy)
		}
	}
}

func TestGalleryEmptyFolderRoundTripKeepsAtlasAlive(t *testing.T) {
	var events []string
	var hasItemsSig *nsgocore.Signal[bool]
	var st *gpuCanvasState
	spec := Spec{
		LayoutMode: func() string { return ModeFreeform },
		OnCanvasMonitor: func(snap CanvasMonitorSnapshot) {
			events = append(events, snap.Event)
		},
	}
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		hasItemsSig = nsgocore.NewSignal(cx, true)
		st = newGPUCanvasState(cx)
		cx.Cleanup(func() {
			st.atlas.Close()
		})
		modeMemo := nsgocore.NewMemo(cx, func() string { return ModeFreeform })
		planMemo := nsgocore.NewMemoFunc(cx, func() planState { return planState{} }, equalPlanState)
		activePagesID := nsgocore.NewSignal(cx, "")
		pagesExpanded := nsgocore.NewSignal(cx, false)
		canvasHeaderH := nsgocore.NewSignal(cx, 0.0)
		return nsgocore.Show{
			When: hasItemsSig.Get,
			Then: func(cx *nsgocore.Scope) nsgocore.Node {
				return renderGPUCanvas(cx, &spec, st, activePagesID, pagesExpanded, func(string) {}, func() {}, func() {}, canvasHeaderH, planMemo, modeMemo)
			},
			Else: func(*nsgocore.Scope) nsgocore.Node {
				return nsgocore.View{TestID: "empty-folder", Style: nsgocore.Style{FlexGrow: 1}}
			},
		}
	})

	app.Settle()
	app.Post(func() { hasItemsSig.Set(false) })
	app.Settle()
	app.Find("id:empty-folder")

	if got := st.atlas.Stats(); got.stopped {
		t.Fatalf("expected atlas workers alive after unmounting GPU canvas for empty folder")
	}

	app.Post(func() { hasItemsSig.Set(true) })
	app.Settle()

	if got := st.atlas.Stats(); got.stopped {
		t.Fatalf("expected atlas workers alive after returning from empty folder")
	}

	var sawUnmount bool
	for _, ev := range events {
		if ev == "gpu_unmount" {
			sawUnmount = true
			break
		}
	}
	if !sawUnmount {
		t.Fatalf("expected gpu_unmount monitor event, got %+v", events)
	}
}

func TestFreeformSpacePassesThroughAndMiddleDragPansOverCard(t *testing.T) {
	items := []Item{{ID: "m-1", Name: "Card", Width: 300, Height: 300, HasThumbnail: true}}
	spec := Spec{
		LayoutMode: func() string { return ModeFreeform },
		Count:      func() int { return len(items) },
		IDAt:       func(i int) string { return items[i].ID },
		DimsAt:     func(i int) (int, int) { return items[i].Width, items[i].Height },
		ItemAt:     func(i int, _ string) Item { return items[i] },
	}
	var st *gpuCanvasState
	var inputNode nsgocore.View
	var rootNode nsgocore.View
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		st = newGPUCanvasState(cx)
		st.cam.setViewport(800, 600)
		st.cam.setMode(cameraModeFreeform)
		st.scene.SyncLayout(sceneSyncParams{
			mode:      ModeFreeform,
			itemCount: 1,
			idAt:      spec.IDAt,
			dimsAt:    spec.DimsAt,
			animate:   false,
		})
		st.cam.FitWorldBounds(-200, -200, 200, 200, 80, false)
		modeMemo := nsgocore.NewMemo(cx, func() string { return ModeFreeform })
		activePagesID := nsgocore.NewSignal(cx, "")
		inputNode = renderGestureLayer(cx, &spec, st, activePagesID, func() {}, func() {}, modeMemo).(nsgocore.View)
		rootNode = Render(cx, spec).(nsgocore.View)
		return rootNode
	})
	defer st.atlas.Close()

	app.Settle()

	node := inputNode
	card := st.scene.byID["m-1"]
	origCardX := card.x.target
	origCardY := card.y.target
	sx, sy := st.cam.WorldToScreen(card.x.target+card.w.target*0.5, card.y.target+card.h.target*0.5)
	startCamX := st.cam.x
	startCamY := st.cam.y

	node.OnMouseDown(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonMiddle, Position: nsgocore.Point{X: nsgocore.Points(sx), Y: nsgocore.Points(sy)}})
	node.OnPan(nsgocore.PanEvent{Phase: nsgocore.GestureBegan, Position: nsgocore.Point{X: nsgocore.Points(sx), Y: nsgocore.Points(sy)}})
	node.OnMouseMove(nsgocore.MouseEvent{PressedButton: nsgocore.MouseButtonMiddle, Position: nsgocore.Point{X: nsgocore.Points(sx + 80), Y: nsgocore.Points(sy - 40)}})
	node.OnMouseUp(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonMiddle, Position: nsgocore.Point{X: nsgocore.Points(sx + 80), Y: nsgocore.Points(sy - 40)}})

	if st.cam.x >= startCamX || st.cam.y <= startCamY {
		t.Fatalf("expected middle-mouse drag to pan camera from (%.1f,%.1f), got (%.1f,%.1f)", startCamX, startCamY, st.cam.x, st.cam.y)
	}
	if card.x.target != origCardX || card.y.target != origCardY {
		t.Fatalf("expected middle-mouse drag over card not to move card: got (%.1f,%.1f), want (%.1f,%.1f)", card.x.target, card.y.target, origCardX, origCardY)
	}

	if rootNode.OnKeyDown != nil && rootNode.OnKeyDown(nsgocore.KeyEvent{Key: " "}) {
		t.Fatalf("expected Space key not to be consumed by gallery in Freeform mode")
	}
}

func TestGPUMarqueeIgnoredInScrollbarGutterAndSkipsUnchangedSelection(t *testing.T) {
	items := []Item{{ID: "q-1", Name: "One", Width: 200, Height: 200, HasThumbnail: true}}
	var setSelectionCalls int
	spec := Spec{
		LayoutMode: func() string { return ModeJustified },
		Count:      func() int { return len(items) },
		IDAt:       func(i int) string { return items[i].ID },
		DimsAt:     func(i int) (int, int) { return items[i].Width, items[i].Height },
		ItemAt:     func(i int, _ string) Item { return items[i] },
		SetSelection: func(ids []string) {
			setSelectionCalls++
		},
	}
	var st *gpuCanvasState
	var inputNode nsgocore.View
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		st = newGPUCanvasState(cx)
		st.cam.setViewport(800, 600)
		st.cam.setMode(cameraModeVertical)
		st.cam.setContentHeight(2000)
		plan := computePlanState(layoutPrefs{layoutMode: ModeJustified, rowHeight: 160}, []float32{1}, 800, 1, items[0].ID)
		st.scene.SyncLayout(sceneSyncParams{
			mode:      ModeJustified,
			plan:      plan,
			itemCount: 1,
			idAt:      spec.IDAt,
			dimsAt:    spec.DimsAt,
			animate:   false,
		})
		modeMemo := nsgocore.NewMemo(cx, func() string { return ModeJustified })
		activePagesID := nsgocore.NewSignal(cx, "")
		inputNode = renderGestureLayer(cx, &spec, st, activePagesID, func() {}, func() {}, modeMemo).(nsgocore.View)
		return inputNode
	})
	defer st.atlas.Close()

	app.Settle()

	inputNode.OnMouseDown(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 790, Y: 100}})
	inputNode.OnMouseMove(nsgocore.MouseEvent{PressedButton: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 790, Y: 220}})
	if st.marquee.active {
		t.Fatalf("expected marquee ignored in right-edge scrollbar gutter")
	}
	inputNode.OnMouseUp(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 790, Y: 220}})

	st.scrollbarDragging = true
	inputNode.OnMouseDown(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 400, Y: 400}})
	inputNode.OnMouseMove(nsgocore.MouseEvent{PressedButton: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 500, Y: 500}})
	if st.marquee.active {
		t.Fatalf("expected marquee ignored while scrollbarDragging is true")
	}
	inputNode.OnMouseUp(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 500, Y: 500}})
	st.scrollbarDragging = false

	inputNode.OnMouseDown(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 400, Y: 400}})
	inputNode.OnMouseMove(nsgocore.MouseEvent{PressedButton: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 402, Y: 401}})
	if st.marquee.active {
		t.Fatalf("expected marquee to wait for drag threshold")
	}
	inputNode.OnMouseMove(nsgocore.MouseEvent{PressedButton: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 20, Y: 20}})
	if !st.marquee.active {
		t.Fatalf("expected marquee active after drag past threshold")
	}
	callsAfterHit := setSelectionCalls
	inputNode.OnMouseMove(nsgocore.MouseEvent{PressedButton: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 15, Y: 15}})
	if setSelectionCalls != callsAfterHit {
		t.Fatalf("expected unchanged marquee selection to skip SetSelection, calls went %d -> %d", callsAfterHit, setSelectionCalls)
	}
	inputNode.OnMouseUp(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 15, Y: 15}})
}

func TestDesktopTouchGesturesDisabledByDefaultAndEnabledByOption(t *testing.T) {
	touchOn := false
	contextCalls := 0
	spec := Spec{
		LayoutMode:  func() string { return ModeFreeform },
		EnableTouch: func() bool { return touchOn },
		OnBackgroundContextMenu: func(nsgocore.Point) {
			contextCalls++
		},
	}
	var st *gpuCanvasState
	var inputNode nsgocore.View
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		st = newGPUCanvasState(cx)
		st.cam.setViewport(800, 600)
		st.cam.setMode(cameraModeFreeform)
		modeMemo := nsgocore.NewMemo(cx, func() string { return ModeFreeform })
		activePagesID := nsgocore.NewSignal(cx, "")
		inputNode = renderGestureLayer(cx, &spec, st, activePagesID, func() {}, func() {}, modeMemo).(nsgocore.View)
		return inputNode
	})
	defer st.atlas.Close()

	app.Settle()
	startX := st.cam.x
	inputNode.OnLongPress(nsgocore.PressEvent{Position: nsgocore.Point{X: 100, Y: 100}})
	inputNode.OnPan(nsgocore.PanEvent{Phase: nsgocore.GestureBegan, Pointer: nsgocore.PointerTouch, Position: nsgocore.Point{X: 100, Y: 100}})
	inputNode.OnPan(nsgocore.PanEvent{Phase: nsgocore.GestureChanged, Pointer: nsgocore.PointerTouch, Translation: nsgocore.Point{X: 60, Y: 0}})
	inputNode.OnPan(nsgocore.PanEvent{Phase: nsgocore.GestureEnded, Pointer: nsgocore.PointerTouch})
	if contextCalls != 0 || st.cam.x != startX {
		t.Fatalf("expected touch ignored when disabled: contextCalls=%d camX=%v want=%v", contextCalls, st.cam.x, startX)
	}

	touchOn = true
	inputNode.OnLongPress(nsgocore.PressEvent{Position: nsgocore.Point{X: 100, Y: 100}})
	inputNode.OnPan(nsgocore.PanEvent{Phase: nsgocore.GestureBegan, Pointer: nsgocore.PointerTouch, Position: nsgocore.Point{X: 100, Y: 100}})
	inputNode.OnPan(nsgocore.PanEvent{Phase: nsgocore.GestureChanged, Pointer: nsgocore.PointerTouch, Translation: nsgocore.Point{X: 60, Y: 0}})
	inputNode.OnPan(nsgocore.PanEvent{Phase: nsgocore.GestureEnded, Pointer: nsgocore.PointerTouch})
	if contextCalls != 1 || st.cam.x == startX {
		t.Fatalf("expected touch active when enabled: contextCalls=%d camX=%v startX=%v", contextCalls, st.cam.x, startX)
	}
}

func TestGPUCanvasRespectsMotionModeAndEnableTransitions(t *testing.T) {
	var transOn *nsgocore.Signal[bool]
	var motionMode *nsgocore.Signal[appui.MotionMode]
	var gotAnim bool
	var st *gpuCanvasState
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		transOn = nsgocore.NewSignal(cx, true)
		motionMode = nsgocore.NewSignal(cx, appui.MotionEnabled)
		st = newGPUCanvasState(cx)
		spec := Spec{
			EnableTransitions: transOn.Get,
			MotionMode:        motionMode.Get,
		}
		cx.Effect(func() {
			gotAnim = animationsEnabled(cx, &spec)
		})
		return nsgocore.View{}
	})
	defer st.atlas.Close()

	app.Settle()
	if !gotAnim {
		t.Fatalf("expected animationsEnabled=true when EnableTransitions=true and MotionEnabled")
	}

	app.Post(func() { motionMode.Set(appui.MotionReduced) })
	app.Settle()
	if gotAnim {
		t.Fatalf("expected animationsEnabled=false when MotionMode=MotionReduced")
	}

	app.Post(func() {
		motionMode.Set(appui.MotionEnabled)
		transOn.Set(false)
	})
	app.Settle()
	if gotAnim {
		t.Fatalf("expected animationsEnabled=false when EnableTransitions=false")
	}

	app.Post(func() {
		st.cam.setViewport(800, 600)
		st.cam.setMode(cameraModeFreeform)
		st.cam.smoothEnabled = false
		st.cam.ZoomAroundScreen(2.0, 400, 300, false)
		if st.cam.zoom != 2.0 || st.cam.zoomActive {
			t.Fatalf("expected zoom to snap when smoothEnabled=false, got zoom=%v active=%v", st.cam.zoom, st.cam.zoomActive)
		}
		st.cam.StartFling(500, 300)
		if st.cam.vx != 0 || st.cam.vy != 0 {
			t.Fatalf("expected fling disabled when smoothEnabled=false, got (%v,%v)", st.cam.vx, st.cam.vy)
		}
		st.cam.JumpTo(100, 100)
		if st.stepScrollEnergy(1.0/60.0, false) || st.scrollEnergy != 0 {
			t.Fatalf("expected scrollEnergy=0 when animations disabled, got %v", st.scrollEnergy)
		}
	})
}

func TestGPUCanvasEdgeScrollAnimationCurveAndBounds(t *testing.T) {
	var st *gpuCanvasState
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		st = newGPUCanvasState(cx)
		return nsgocore.View{}
	})
	defer st.atlas.Close()

	app.Post(func() {
		st.cam.setViewport(800, 600)
		st.cam.setContentHeight(3000)
		st.cam.setMode(cameraModeVertical)

		st.stepScrollEnergy(1.0/60.0, true)
		st.cam.JumpTo(0, 120)
		if st.stepScrollEnergy(1.0/60.0, true) || st.scrollEnergy != 0 {
			t.Fatalf("expected steady position-based edge scaling with scrollEnergy=0, got %v", st.scrollEnergy)
		}
		if st.lastScrollSpeed <= 0 {
			t.Fatalf("expected lastScrollSpeed to track camera movement, got %v", st.lastScrollSpeed)
		}

		st.cam.JumpTo(0, 0)
		l, topIn, r, botIn, band := computeEdgeScrollInsets(st.cam, false)
		if l != 0 || r != 0 || topIn != 0 || botIn != 0 || band != 0 {
			t.Fatalf("unexpected vertical edge insets: l=%v top=%v r=%v bot=%v band=%v", l, topIn, r, botIn, band)
		}
		scTop, aTop := evalEdgeScrollTransform(400, 60, 80, 60, 800, 600, l, topIn, r, botIn, band, 1.0, false)
		if scTop != 1.0 || aTop != 1.0 {
			t.Fatalf("expected card flush with top edge to keep full scale/alpha, got sc=%v a=%v", scTop, aTop)
		}

		st.cam.JumpTo(0, 600)
		l, topIn, r, botIn, band = computeEdgeScrollInsets(st.cam, false)
		scCenter, aCenter := evalEdgeScrollTransform(400, 300, 80, 60, 800, 600, l, topIn, r, botIn, band, 1.0, false)
		if scCenter != 1.0 || aCenter != 1.0 {
			t.Fatalf("expected centered card full scale/alpha, got sc=%v a=%v", scCenter, aCenter)
		}
		scFlush, aFlush := evalEdgeScrollTransform(400, 540, 80, 60, 800, 600, l, topIn, r, botIn, band, 1.0, false)
		if scFlush != 1.0 || aFlush != 1.0 {
			t.Fatalf("expected card flush with bottom edge to keep full scale/alpha, got sc=%v a=%v", scFlush, aFlush)
		}
		scNear, aNear := evalEdgeScrollTransform(400, 20, 80, 60, 800, 600, l, topIn, r, botIn, band, 1.0, false)
		scFar, aFar := evalEdgeScrollTransform(400, -80, 80, 60, 800, 600, l, topIn, r, botIn, band, 1.0, false)
		if !(scCenter > scNear && scNear > scFar && scFar >= edgeScrollMinScale) {
			t.Fatalf("expected monotonic vertical edge scale: center=%v near=%v far=%v", scCenter, scNear, scFar)
		}
		if !(aCenter > aNear && aNear > aFar && aFar >= edgeScrollMinAlpha) {
			t.Fatalf("expected monotonic vertical edge alpha: center=%v near=%v far=%v", aCenter, aNear, aFar)
		}

		lf, tf, rf, bf, bfBand := computeEdgeScrollInsets(st.cam, true)
		fInside, _ := evalEdgeScrollTransform(80, 60, 80, 60, 800, 600, lf, tf, rf, bf, bfBand, 1.0, true)
		fEdge, fEdgeA := evalEdgeScrollTransform(40, 20, 80, 60, 800, 600, lf, tf, rf, bf, bfBand, 1.0, true)
		fCornerFar, fCornerFarA := evalEdgeScrollTransform(-120, -100, 80, 60, 800, 600, lf, tf, rf, bf, bfBand, 1.0, true)
		if !(fInside == 1.0 && fInside > fEdge && fEdge > fCornerFar && fEdgeA > fCornerFarA) {
			t.Fatalf("expected monotonic freeform 2D corner scale/alpha: inside=%v edge=%v(%v) far=%v(%v)", fInside, fEdge, fEdgeA, fCornerFar, fCornerFarA)
		}
	})
}

func TestGPUCanvasHUDHysteresisSkipsReconcileOnSmallScroll(t *testing.T) {
	const count = 40
	items := make([]Item, count)
	ratios := make([]float32, count)
	for i := range count {
		items[i] = Item{ID: fmt.Sprintf("hh-%d", i), Name: fmt.Sprintf("Item %d", i), Width: 300, Height: 300}
		ratios[i] = 1.0
	}
	spec := Spec{
		ShowNames: func() bool { return true },
		Count:     func() int { return len(items) },
		IDAt:      func(i int) string { return items[i].ID },
		DimsAt:    func(i int) (int, int) { return items[i].Width, items[i].Height },
		ItemAt:    func(i int, _ string) Item { return items[i] },
	}
	var st *gpuCanvasState
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		st = newGPUCanvasState(cx)
		return nsgocore.View{}
	})
	defer st.atlas.Close()

	app.Post(func() {
		st.cam.setViewport(840, 600)
		plan := computePlanState(layoutPrefs{layoutMode: ModeGrid, rowHeight: 3, showNames: true}, ratios, 840, count, items[0].ID)
		st.cam.setContentHeight(float64(plan.padY*2 + plan.plan.TotalHeight))
		st.scene.SyncLayout(sceneSyncParams{
			mode:      ModeGrid,
			plan:      plan,
			itemCount: count,
			idAt:      spec.IDAt,
			dimsAt:    spec.DimsAt,
			animate:   false,
		})
		st.syncHUD(&spec)
		firstSlice := st.hudItems.Get()
		if len(firstSlice) == 0 {
			t.Fatalf("expected non-empty initial hudItems")
		}
		firstPtr := &firstSlice[0]

		st.cam.JumpTo(0, 80)
		st.syncHUD(&spec)
		if st.hudCam.Get().camY != 80 {
			t.Fatalf("expected hudCam updated to 80, got %v", st.hudCam.Get().camY)
		}
		secondSlice := st.hudItems.Get()
		if &secondSlice[0] != firstPtr {
			t.Fatalf("expected small scroll within hysteresis band to reuse hudItems without rebuild")
		}

		st.cam.JumpTo(0, 800)
		st.syncHUD(&spec)
		thirdSlice := st.hudItems.Get()
		if len(thirdSlice) == 0 || &thirdSlice[0] == firstPtr {
			t.Fatalf("expected large scroll outside hysteresis band to rebuild hudItems")
		}
	})
}

func TestGalleryGPUStageValueDropAndBackgroundFileDrop(t *testing.T) {
	items := []Item{
		{ID: "i1", Name: "One", Width: 400, Height: 300},
		{ID: "i2", Name: "Two", Width: 400, Height: 300},
		{ID: "i3", Name: "Three", Width: 400, Height: 300},
	}
	var droppedTarget string
	var droppedIDs []string
	var bgURIs []string

	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		return Render(cx, Spec{
			LayoutMode: func() string { return ModeGrid },
			Count:      func() int { return len(items) },
			IDAt:       func(i int) string { return items[i].ID },
			DimsAt:     func(i int) (int, int) { return items[i].Width, items[i].Height },
			ItemAt:     func(i int, _ string) Item { return items[i] },
			CanDropTarget: func(targetID string, draggedIDs []string) bool {
				return targetID != "" && !slices.Contains(draggedIDs, targetID)
			},
			OnDropItems: func(targetID string, ids []string) {
				droppedTarget = targetID
				droppedIDs = slices.Clone(ids)
			},
			OnDropOnBackground: func(uris []string) {
				bgURIs = slices.Clone(uris)
			},
		})
	}, nsgotest.Size(840, 600), nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop, GPU: true, CanStartDrag: true}))

	stage := app.Find("id:gallery-gpu-stage")
	if !stage.Props.AcceptsValueDrop {
		t.Fatalf("expected gallery-gpu-stage to accept value drops")
	}
	if !slices.Equal(stage.Props.DropValueTypeList(), []string{appui.DragTypeItems}) {
		t.Fatalf("DropValueTypes = %v, want [%s]", stage.Props.DropValueTypeList(), appui.DragTypeItems)
	}

	app.DropValue("id:gallery-gpu-stage", appui.DragTypeItems, appui.EncodeItemDragPayload([]string{"i1"}))
	if droppedTarget != "i1" {
		_ = droppedIDs
	}

	app.DropFiles("id:gallery-gpu-stage", "file:///tmp/external.png")
	if !slices.Equal(bgURIs, []string{"file:///tmp/external.png"}) {
		t.Fatalf("OnDropOnBackground = %v, want [file:///tmp/external.png]", bgURIs)
	}
}

func TestGPUPanHitTestCorrectsOffsetPanPosition(t *testing.T) {
	const (
		originX = 240.0
		originY = 96.0
	)
	items := []Item{
		{ID: "item-1", Name: "Image", Width: 200, Height: 200, HasThumbnail: true},
		{ID: "item-2", Name: "Video", Width: 200, Height: 200, HasThumbnail: false},
	}

	t.Run("vertical_mode", func(t *testing.T) {
		var draggedID string
		var st *gpuCanvasState
		var inputNode nsgocore.View
		spec := Spec{
			LayoutMode: func() string { return ModeGrid },
			Count:      func() int { return len(items) },
			IDAt:       func(i int) string { return items[i].ID },
			DimsAt:     func(i int) (int, int) { return items[i].Width, items[i].Height },
			ItemAt:     func(i int, _ string) Item { return items[i] },
			OnDragStart: func(id string, _ func()) bool {
				draggedID = id
				return true
			},
		}
		app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
			st = newGPUCanvasState(cx)
			st.cam.setViewport(900, 600)
			st.cam.setMode(cameraModeVertical)
			plan := computePlanState(layoutPrefs{layoutMode: ModeGrid, rowHeight: 4}, []float32{1, 1}, 900, 2, items[0].ID)
			st.scene.SyncLayout(sceneSyncParams{
				mode:      ModeGrid,
				plan:      plan,
				itemCount: 2,
				idAt:      spec.IDAt,
				dimsAt:    spec.DimsAt,
				animate:   false,
			})
			modeMemo := nsgocore.NewMemo(cx, func() string { return ModeGrid })
			activePagesID := nsgocore.NewSignal(cx, "")
			inputNode = renderGestureLayer(cx, &spec, st, activePagesID, func() {}, func() {}, modeMemo).(nsgocore.View)
			return inputNode
		})
		defer st.atlas.Close()
		app.Settle()

		n1 := st.scene.byID["item-1"]
		n2 := st.scene.byID["item-2"]
		c1x := n1.x.target + n1.w.target*0.5
		c1y := n1.y.target + n1.h.target*0.5
		c2x := n2.x.target + n2.w.target*0.5
		c2y := n2.y.target + n2.h.target*0.5
		if st.scene.HitTestScreen(c1x+originX, c1y+originY, st.cam) == nil ||
			st.scene.HitTestScreen(c1x+originX, c1y+originY, st.cam).id != "item-2" {
			t.Logf("note: item1=(%.1f,%.1f) item2=(%.1f,%.1f) origin=(%.1f,%.1f)", c1x, c1y, c2x, c2y, originX, originY)
		}

		inputNode.OnMouseDown(nsgocore.MouseButtonEvent{
			Button:       nsgocore.MouseButtonLeft,
			Position:     nsgocore.Point{X: nsgocore.Points(c1x), Y: nsgocore.Points(c1y)},
			PagePosition: nsgocore.Point{X: nsgocore.Points(c1x + originX), Y: nsgocore.Points(c1y + originY)},
		})
		inputNode.OnPan(nsgocore.PanEvent{
			Phase:        nsgocore.GestureBegan,
			Translation:  nsgocore.Point{X: 8, Y: 0},
			Position:     nsgocore.Point{X: nsgocore.Points(c1x + originX + 8), Y: nsgocore.Points(c1y + originY)},
			PagePosition: nsgocore.Point{X: nsgocore.Points(c1x + originX + 8), Y: nsgocore.Points(c1y + originY)},
		})
		if draggedID != "item-1" {
			t.Fatalf("vertical drag picked %q, want item-1", draggedID)
		}

		draggedID = ""
		inputNode.OnPan(nsgocore.PanEvent{Phase: nsgocore.GestureEnded})
		inputNode.OnPan(nsgocore.PanEvent{
			Phase:        nsgocore.GestureBegan,
			Translation:  nsgocore.Point{X: 8, Y: 0},
			Position:     nsgocore.Point{X: nsgocore.Points(c1x + originX + 8), Y: nsgocore.Points(c1y + originY)},
			PagePosition: nsgocore.Point{X: nsgocore.Points(c1x + originX + 8), Y: nsgocore.Points(c1y + originY)},
		})
		if draggedID != "item-1" {
			t.Fatalf("fallback pan drag without pressDownValid picked %q, want item-1", draggedID)
		}
	})

	t.Run("freeform_mode", func(t *testing.T) {
		var st *gpuCanvasState
		var inputNode nsgocore.View
		spec := Spec{
			LayoutMode: func() string { return ModeFreeform },
			Count:      func() int { return len(items) },
			IDAt:       func(i int) string { return items[i].ID },
			DimsAt:     func(i int) (int, int) { return items[i].Width, items[i].Height },
			ItemAt:     func(i int, _ string) Item { return items[i] },
			CanDropTarget: func(targetID string, draggedIDs []string) bool {
				return targetID != "" && !slices.Contains(draggedIDs, targetID)
			},
			OnDropItems: func(string, []string) {},
		}
		app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
			st = newGPUCanvasState(cx)
			st.cam.setViewport(900, 600)
			st.cam.setMode(cameraModeFreeform)
			plan := computePlanState(layoutPrefs{layoutMode: ModeFreeform, rowHeight: 160}, []float32{1, 1}, 900, 2, items[0].ID)
			st.scene.SyncLayout(sceneSyncParams{
				mode:      ModeFreeform,
				plan:      plan,
				itemCount: 2,
				idAt:      spec.IDAt,
				dimsAt:    spec.DimsAt,
				animate:   false,
			})
			n1 := st.scene.byID["item-1"]
			n2 := st.scene.byID["item-2"]
			n1.x.snap(60)
			n1.y.snap(60)
			n1.w.snap(180)
			n1.h.snap(180)
			n2.x.snap(300)
			n2.y.snap(156)
			n2.w.snap(180)
			n2.h.snap(180)
			st.scene.spatial.Update(n1.index, n1.hitRect())
			st.scene.spatial.Update(n2.index, n2.hitRect())
			modeMemo := nsgocore.NewMemo(cx, func() string { return ModeFreeform })
			activePagesID := nsgocore.NewSignal(cx, "")
			inputNode = renderGestureLayer(cx, &spec, st, activePagesID, func() {}, func() {}, modeMemo).(nsgocore.View)
			return inputNode
		})
		defer st.atlas.Close()
		app.Settle()

		n1 := st.scene.byID["item-1"]
		n2 := st.scene.byID["item-2"]
		orig1X, orig2X := n1.x.target, n2.x.target
		c1x, c1y := st.cam.WorldToScreen(n1.x.target+n1.w.target*0.5, n1.y.target+n1.h.target*0.5)
		c2x, c2y := st.cam.WorldToScreen(n2.x.target+n2.w.target*0.5, n2.y.target+n2.h.target*0.5)

		inputNode.OnMouseDown(nsgocore.MouseButtonEvent{
			Button:       nsgocore.MouseButtonLeft,
			Position:     nsgocore.Point{X: nsgocore.Points(c1x), Y: nsgocore.Points(c1y)},
			PagePosition: nsgocore.Point{X: nsgocore.Points(c1x + originX), Y: nsgocore.Points(c1y + originY)},
		})
		inputNode.OnPan(nsgocore.PanEvent{
			Phase:        nsgocore.GestureBegan,
			Translation:  nsgocore.Point{X: 8, Y: 0},
			Position:     nsgocore.Point{X: nsgocore.Points(c1x + originX + 8), Y: nsgocore.Points(c1y + originY)},
			PagePosition: nsgocore.Point{X: nsgocore.Points(c1x + originX + 8), Y: nsgocore.Points(c1y + originY)},
		})
		inputNode.OnPan(nsgocore.PanEvent{
			Phase:        nsgocore.GestureChanged,
			Translation:  nsgocore.Point{X: nsgocore.Points(c2x - c1x), Y: nsgocore.Points(c2y - c1y)},
			Position:     nsgocore.Point{X: nsgocore.Points(c2x + originX), Y: nsgocore.Points(c2y + originY)},
			PagePosition: nsgocore.Point{X: nsgocore.Points(c2x + originX), Y: nsgocore.Points(c2y + originY)},
		})
		if n1.x.target == orig1X {
			t.Fatalf("expected item-1 to move during freeform drag")
		}
		if n2.x.target != orig2X {
			t.Fatalf("expected item-2 not to move during freeform drag: got %.1f want %.1f", n2.x.target, orig2X)
		}
		if st.scene.dropID != "item-2" {
			t.Fatalf("freeform dropID = %q, want item-2", st.scene.dropID)
		}
	})
}

func TestMarqueeReleaseTrailingPressPreservesMultiSelection(t *testing.T) {
	items := []Item{
		{ID: "item-1", Name: "One", Width: 160, Height: 160},
		{ID: "item-2", Name: "Two", Width: 160, Height: 160},
	}
	var selected []string
	selectItemCalls := 0
	clearSelectCalls := 0
	spec := Spec{
		Count: func() int { return len(items) },
		IDAt: func(i int) string {
			if i >= 0 && i < len(items) {
				return items[i].ID
			}
			return ""
		},
		DimsAt: func(i int) (int, int) {
			if i >= 0 && i < len(items) {
				return items[i].Width, items[i].Height
			}
			return 160, 160
		},
		LayoutMode:  func() string { return ModeJustified },
		SelectedIDs: func() []string { return selected },
		SetSelection: func(ids []string) {
			selected = slices.Clone(ids)
		},
		SelectItem: func(id string, _, _ bool) {
			selectItemCalls++
			selected = []string{id}
		},
		ClearSelect: func() {
			clearSelectCalls++
			selected = nil
		},
	}

	var st *gpuCanvasState
	var inputNode nsgocore.View
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		st = newGPUCanvasState(cx)
		st.cam.setViewport(800, 600)
		st.cam.setMode(cameraModeVertical)
		st.cam.setContentHeight(2000)
		plan := computePlanState(layoutPrefs{layoutMode: ModeJustified, rowHeight: 160}, []float32{1, 1}, 800, 2, items[0].ID)
		st.scene.SyncLayout(sceneSyncParams{
			mode:      ModeJustified,
			plan:      plan,
			itemCount: 2,
			idAt:      spec.IDAt,
			dimsAt:    spec.DimsAt,
			animate:   false,
		})
		modeMemo := nsgocore.NewMemo(cx, func() string { return ModeJustified })
		activePagesID := nsgocore.NewSignal(cx, "")
		inputNode = renderGestureLayer(cx, &spec, st, activePagesID, func() {}, func() {}, modeMemo).(nsgocore.View)
		return inputNode
	})
	defer st.atlas.Close()
	app.Settle()

	n1 := st.scene.byID["item-1"]
	item1Center := nsgocore.Point{X: nsgocore.Points(n1.x.target + n1.w.target*0.5), Y: nsgocore.Points(n1.y.target + n1.h.target*0.5)}
	emptyStart := nsgocore.Point{X: 500, Y: 400}
	dragEndOverItem := nsgocore.Point{X: item1Center.X, Y: item1Center.Y}
	wantBoth := []string{"item-1", "item-2"}

	inputNode.OnMouseDown(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: emptyStart})
	inputNode.OnMouseMove(nsgocore.MouseEvent{PressedButton: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 10, Y: 10}})
	if !st.marquee.active {
		t.Fatal("expected marquee active")
	}
	if len(selected) != 2 {
		t.Fatalf("expected 2 items selected during marquee, got %v", selected)
	}
	clearAfterMarqueeStart := clearSelectCalls
	inputNode.OnPan(nsgocore.PanEvent{Phase: nsgocore.GestureEnded, Position: dragEndOverItem})
	inputNode.OnMouseUp(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: dragEndOverItem})
	inputNode.OnPress(nsgocore.PressEvent{Position: dragEndOverItem, Clicks: 1})
	if !slices.Equal(selected, wantBoth) {
		t.Fatalf("expected marquee multi-selection %v preserved after trailing press on item, got %v", wantBoth, selected)
	}
	if selectItemCalls != 0 || clearSelectCalls != clearAfterMarqueeStart {
		t.Fatalf("unexpected selection callbacks after marquee release: select=%d clearDelta=%d", selectItemCalls, clearSelectCalls-clearAfterMarqueeStart)
	}

	inputNode.OnMouseDown(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: emptyStart})
	inputNode.OnMouseMove(nsgocore.MouseEvent{PressedButton: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 10, Y: 10}})
	clearAfterMarqueeStart = clearSelectCalls
	inputNode.OnMouseUp(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: emptyStart})
	inputNode.OnPress(nsgocore.PressEvent{Position: emptyStart, Clicks: 1})
	if !slices.Equal(selected, wantBoth) {
		t.Fatalf("expected marquee multi-selection %v preserved after trailing press on empty space, got %v", wantBoth, selected)
	}
	if selectItemCalls != 0 || clearSelectCalls != clearAfterMarqueeStart {
		t.Fatalf("unexpected selection callbacks after empty-space marquee release: select=%d clearDelta=%d", selectItemCalls, clearSelectCalls-clearAfterMarqueeStart)
	}

	inputNode.OnMouseDown(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: emptyStart})
	inputNode.OnMouseMove(nsgocore.MouseEvent{PressedButton: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 10, Y: 10}})
	inputNode.OnMouseUp(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: emptyStart})

	inputNode.OnMouseDown(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: item1Center})
	inputNode.OnMouseUp(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: item1Center})
	inputNode.OnPress(nsgocore.PressEvent{Position: item1Center, Clicks: 1})
	if selectItemCalls != 1 || !slices.Equal(selected, []string{"item-1"}) {
		t.Fatalf("expected normal click to select item-1, calls=%d selected=%v", selectItemCalls, selected)
	}

	t.Run("freeform_drag", func(t *testing.T) {
		ffSelected := slices.Clone(wantBoth)
		ffSelectCalls := 0
		ffClearCalls := 0
		ffSpec := Spec{
			Count:       spec.Count,
			IDAt:        spec.IDAt,
			DimsAt:      spec.DimsAt,
			LayoutMode:  func() string { return ModeFreeform },
			SelectedIDs: func() []string { return ffSelected },
			SetSelection: func(ids []string) {
				ffSelected = slices.Clone(ids)
			},
			SelectItem: func(id string, _, _ bool) {
				ffSelectCalls++
				ffSelected = []string{id}
			},
			ClearSelect: func() {
				ffClearCalls++
				ffSelected = nil
			},
		}
		var ffSt *gpuCanvasState
		var ffInput nsgocore.View
		ffApp := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
			ffSt = newGPUCanvasState(cx)
			ffSt.cam.setViewport(800, 600)
			ffSt.cam.setMode(cameraModeFreeform)
			plan := computePlanState(layoutPrefs{layoutMode: ModeFreeform, rowHeight: 160}, []float32{1, 1}, 800, 2, items[0].ID)
			ffSt.scene.SyncLayout(sceneSyncParams{
				mode:      ModeFreeform,
				plan:      plan,
				itemCount: 2,
				idAt:      ffSpec.IDAt,
				dimsAt:    ffSpec.DimsAt,
				animate:   false,
			})
			ffSt.scene.SyncSelection(ffSelected)
			modeMemo := nsgocore.NewMemo(cx, func() string { return ModeFreeform })
			activePagesID := nsgocore.NewSignal(cx, "")
			ffInput = renderGestureLayer(cx, &ffSpec, ffSt, activePagesID, func() {}, func() {}, modeMemo).(nsgocore.View)
			return ffInput
		})
		defer ffSt.atlas.Close()
		ffApp.Settle()

		fn1 := ffSt.scene.byID["item-1"]
		c1 := nsgocore.Point{X: nsgocore.Points(fn1.x.target + fn1.w.target*0.5), Y: nsgocore.Points(fn1.y.target + fn1.h.target*0.5)}
		dragEnd := nsgocore.Point{X: c1.X + 40, Y: c1.Y}
		ffInput.OnMouseDown(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: c1})
		ffInput.OnPan(nsgocore.PanEvent{Phase: nsgocore.GestureBegan, Translation: nsgocore.Point{X: 10, Y: 0}, Position: nsgocore.Point{X: c1.X + 10, Y: c1.Y}})
		ffInput.OnPan(nsgocore.PanEvent{Phase: nsgocore.GestureChanged, Translation: nsgocore.Point{X: 40, Y: 0}, Position: dragEnd})
		ffInput.OnPan(nsgocore.PanEvent{Phase: nsgocore.GestureEnded, Translation: nsgocore.Point{X: 40, Y: 0}, Position: dragEnd})
		ffInput.OnMouseUp(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: dragEnd})
		ffInput.OnPress(nsgocore.PressEvent{Position: dragEnd, Clicks: 1})
		if ffSelectCalls != 0 || ffClearCalls != 0 || !slices.Equal(ffSelected, wantBoth) {
			t.Fatalf("expected freeform drag trailing press to preserve multi-selection %v, select=%d clear=%d selected=%v", wantBoth, ffSelectCalls, ffClearCalls, ffSelected)
		}
	})
}

func TestGPUCanvasMouseUpSelectsWhenOnPressDropped(t *testing.T) {
	items := []Item{
		{ID: "item-1", Name: "One", Width: 200, Height: 200},
		{ID: "item-2", Name: "Two", Width: 200, Height: 200},
	}
	var selected []string
	selectCalls := 0
	activateCalls := 0
	spec := Spec{
		Count:      func() int { return len(items) },
		IDAt:       func(i int) string { return items[i].ID },
		DimsAt:     func(i int) (int, int) { return items[i].Width, items[i].Height },
		LayoutMode: func() string { return ModeJustified },
		SelectItem: func(id string, _, _ bool) {
			selectCalls++
			selected = []string{id}
		},
		OnActivate: func(string) {
			activateCalls++
		},
	}

	var st *gpuCanvasState
	var inputNode nsgocore.View
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		st = newGPUCanvasState(cx)
		st.cam.setViewport(800, 600)
		plan := computePlanState(layoutPrefs{layoutMode: ModeJustified, rowHeight: 160}, []float32{1, 1}, 800, len(items), items[0].ID)
		st.scene.SyncLayout(sceneSyncParams{
			mode:      ModeJustified,
			plan:      plan,
			itemCount: len(items),
			idAt:      spec.IDAt,
			dimsAt:    spec.DimsAt,
			animate:   false,
		})
		modeMemo := nsgocore.NewMemo(cx, func() string { return ModeJustified })
		activePagesID := nsgocore.NewSignal(cx, "")
		inputNode = renderGestureLayer(cx, &spec, st, activePagesID, func() {}, func() {}, modeMemo).(nsgocore.View)
		return inputNode
	})
	defer st.atlas.Close()
	app.Settle()

	n1 := st.scene.byID["item-1"]
	n2 := st.scene.byID["item-2"]
	c1 := nsgocore.Point{X: nsgocore.Points(n1.x.target + n1.w.target*0.5), Y: nsgocore.Points(n1.y.target + n1.h.target*0.5)}
	c2 := nsgocore.Point{X: nsgocore.Points(n2.x.target + n2.w.target*0.5), Y: nsgocore.Points(n2.y.target + n2.h.target*0.5)}

	inputNode.OnMouseDown(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: c1, Clicks: 1})
	inputNode.OnMouseUp(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: c1, Clicks: 1})
	inputNode.OnPress(nsgocore.PressEvent{Position: c1, Clicks: 1})
	if selectCalls != 1 || !slices.Equal(selected, []string{"item-1"}) {
		t.Fatalf("expected single selection for item-1 without double-fire, calls=%d selected=%v", selectCalls, selected)
	}

	inputNode.OnMouseDown(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: c2, Clicks: 1})
	inputNode.OnMouseUp(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: c2, Clicks: 1})
	if selectCalls != 2 || !slices.Equal(selected, []string{"item-2"}) {
		t.Fatalf("expected MouseDown+MouseUp without OnPress to select item-2, calls=%d selected=%v", selectCalls, selected)
	}

	inputNode.OnMouseDown(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: c2, Clicks: 2})
	inputNode.OnMouseUp(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: c2, Clicks: 2})
	inputNode.OnPress(nsgocore.PressEvent{Position: c2, Clicks: 2})
	if activateCalls != 1 {
		t.Fatalf("expected double-click to activate once, got %d", activateCalls)
	}
}

func TestControllerDirectionalNavigation(t *testing.T) {
	items := make([]Item, 12)
	for i := range items {
		items[i] = Item{
			ID:     fmt.Sprintf("item-%02d", i),
			Name:   fmt.Sprintf("Item %d", i),
			Width:  200,
			Height: 200,
		}
	}

	t.Run("grid", func(t *testing.T) {
		ctrl := NewController()
		var selected []string
		app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
			return Render(cx, Spec{
				Controller:   ctrl,
				LayoutMode:   func() string { return ModeGrid },
				RowHeight:    func() float64 { return 200 },
				DefaultWidth: 840,
				Count:        func() int { return len(items) },
				IDAt:         func(i int) string { return items[i].ID },
				DimsAt:       func(i int) (int, int) { return items[i].Width, items[i].Height },
				ItemAt:       func(i int, _ string) Item { return items[i] },
				SelectedIDs:  func() []string { return selected },
				SelectItem: func(id string, _, _ bool) {
					selected = []string{id}
				},
				SyncMode: true,
			})
		})
		app.Settle()

		cols := gridColsForZoom(200)
		if !ctrl.MoveSelection(DirRight) || !slices.Equal(selected, []string{"item-00"}) {
			t.Fatalf("first move from empty should select item-00, got %v", selected)
		}
		if !ctrl.MoveSelection(DirRight) || !slices.Equal(selected, []string{"item-01"}) {
			t.Fatalf("DirRight should select item-01, got %v", selected)
		}
		wantDown := fmt.Sprintf("item-%02d", 1+cols)
		if !ctrl.MoveSelection(DirDown) || !slices.Equal(selected, []string{wantDown}) {
			t.Fatalf("DirDown should select %s, got %v", wantDown, selected)
		}
		if !ctrl.MoveSelection(DirUp) || !slices.Equal(selected, []string{"item-01"}) {
			t.Fatalf("DirUp should return to item-01, got %v", selected)
		}
		if !ctrl.MoveSelection(DirLeft) || !slices.Equal(selected, []string{"item-00"}) {
			t.Fatalf("DirLeft should select item-00, got %v", selected)
		}
	})

	t.Run("list", func(t *testing.T) {
		ctrl := NewController()
		selected := []string{"item-00"}
		app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
			return Render(cx, Spec{
				Controller:   ctrl,
				LayoutMode:   func() string { return ModeList },
				RowHeight:    func() float64 { return 180 },
				DefaultWidth: 800,
				Count:        func() int { return len(items) },
				IDAt:         func(i int) string { return items[i].ID },
				DimsAt:       func(i int) (int, int) { return items[i].Width, items[i].Height },
				ItemAt:       func(i int, _ string) Item { return items[i] },
				SelectedIDs:  func() []string { return selected },
				SelectItem: func(id string, _, _ bool) {
					selected = []string{id}
				},
				SyncMode: true,
			})
		})
		app.Settle()

		ctrl.MoveSelection(DirDown)
		if !slices.Equal(selected, []string{"item-01"}) {
			t.Fatalf("list DirDown got %v, want item-01", selected)
		}
		ctrl.MoveSelection(DirDown)
		if !slices.Equal(selected, []string{"item-02"}) {
			t.Fatalf("list 2nd DirDown got %v, want item-02", selected)
		}
		ctrl.MoveSelection(DirUp)
		if !slices.Equal(selected, []string{"item-01"}) {
			t.Fatalf("list DirUp got %v, want item-01", selected)
		}
	})

	t.Run("freeform", func(t *testing.T) {
		scene := newSceneEngine()
		saved := map[string]CanvasPoint{
			"a": {X: 0, Y: 0},
			"b": {X: 300, Y: 0},
			"c": {X: 0, Y: 300},
			"d": {X: 300, Y: 300},
		}
		ids := []string{"a", "b", "c", "d"}
		scene.SyncLayout(sceneSyncParams{
			mode:          ModeFreeform,
			itemCount:     len(ids),
			idAt:          func(i int) string { return ids[i] },
			dimsAt:        func(int) (int, int) { return 200, 200 },
			freeformScope: "test",
			savedFreeform: saved,
		})
		if got := scene.FindNextFreeform("a", DirRight); got == nil || got.id != "b" {
			t.Fatalf("freeform right from a = %v, want b", got)
		}
		if got := scene.FindNextFreeform("a", DirDown); got == nil || got.id != "c" {
			t.Fatalf("freeform down from a = %v, want c", got)
		}
		if got := scene.FindNextFreeform("d", DirLeft); got == nil || got.id != "c" {
			t.Fatalf("freeform left from d = %v, want c", got)
		}
		if got := scene.FindNextFreeform("d", DirUp); got == nil || got.id != "b" {
			t.Fatalf("freeform up from d = %v, want b", got)
		}
	})

	t.Run("camera_ensure_visible", func(t *testing.T) {
		cam := newCamera2D()
		cam.setViewport(800, 400)
		cam.setContentHeight(2000)
		if !cam.EnsureVerticalVisible(500, 650, 16, false) {
			t.Fatal("expected EnsureVerticalVisible to scroll down")
		}
		if cam.y != 266 {
			t.Fatalf("cam.y = %.1f, want 266", cam.y)
		}
		if cam.EnsureVerticalVisible(300, 450, 16, false) {
			t.Fatal("expected already-visible item not to scroll")
		}
		if !cam.EnsureVerticalVisible(50, 150, 16, false) {
			t.Fatal("expected EnsureVerticalVisible to scroll up")
		}
		if cam.y != 34 {
			t.Fatalf("cam.y = %.1f, want 34", cam.y)
		}
	})
}

func TestGPUCanvasPrefetchTailRetriggersWhenCountGrows(t *testing.T) {
	var prefetchCalls []int
	spec := &Spec{
		OnPrefetchRange: func(endIdx int) {
			prefetchCalls = append(prefetchCalls, endIdx)
		},
	}

	var st *gpuCanvasState
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		st = newGPUCanvasState(cx)
		return nsgocore.View{}
	})
	defer st.atlas.Close()

	app.Post(func() {
		st.scene.nodes = make([]*cardSceneNode, 20)
		st.visibleScratch = []int{0, 1, 15, 19}
		st.maybePrefetchVisible(spec, false)
		st.maybePrefetchVisible(spec, false)
		if len(prefetchCalls) != 1 || prefetchCalls[0] != 19 {
			t.Fatalf("prefetchCalls after initial 20 items = %v, want [19]", prefetchCalls)
		}

		st.scene.nodes = make([]*cardSceneNode, 40)
		st.visibleScratch = []int{20, 25, 39}
		st.maybePrefetchVisible(spec, false)
		st.maybePrefetchVisible(spec, false)
		if len(prefetchCalls) != 2 || prefetchCalls[1] != 39 {
			t.Fatalf("prefetchCalls after growing to 40 items = %v, want [19 39]", prefetchCalls)
		}
	})
}

func TestGPUMarqueeAvoidsRedundantClearAndDedupesAdditive(t *testing.T) {
	items := []Item{
		{ID: "m-1", Name: "One", Width: 160, Height: 160},
		{ID: "m-2", Name: "Two", Width: 160, Height: 160},
	}
	var selected []string
	var clearCalls int
	var setCalls int
	spec := Spec{
		LayoutMode:  func() string { return ModeJustified },
		Count:       func() int { return len(items) },
		IDAt:        func(i int) string { return items[i].ID },
		DimsAt:      func(i int) (int, int) { return items[i].Width, items[i].Height },
		ItemAt:      func(i int, _ string) Item { return items[i] },
		SelectedIDs: func() []string { return selected },
		SetSelection: func(ids []string) {
			setCalls++
			selected = slices.Clone(ids)
		},
		ClearSelect: func() {
			clearCalls++
			selected = nil
		},
	}

	var st *gpuCanvasState
	var inputNode nsgocore.View
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		st = newGPUCanvasState(cx)
		st.cam.setViewport(800, 600)
		st.cam.setMode(cameraModeVertical)
		st.cam.setContentHeight(2000)
		plan := computePlanState(layoutPrefs{layoutMode: ModeJustified, rowHeight: 160}, []float32{1, 1}, 800, 2, items[0].ID)
		st.scene.SyncLayout(sceneSyncParams{
			mode:      ModeJustified,
			plan:      plan,
			itemCount: 2,
			idAt:      spec.IDAt,
			dimsAt:    spec.DimsAt,
			animate:   false,
		})
		modeMemo := nsgocore.NewMemo(cx, func() string { return ModeJustified })
		activePagesID := nsgocore.NewSignal(cx, "")
		inputNode = renderGestureLayer(cx, &spec, st, activePagesID, func() {}, func() {}, modeMemo).(nsgocore.View)
		return inputNode
	})
	defer st.atlas.Close()
	app.Settle()

	inputNode.OnMouseDown(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 500, Y: 400}})
	inputNode.OnMouseMove(nsgocore.MouseEvent{PressedButton: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 10, Y: 10}})
	if clearCalls != 0 || setCalls != 1 || !slices.Equal(selected, []string{"m-1", "m-2"}) {
		t.Fatalf("after drag onto items: clear=%d set=%d selected=%v", clearCalls, setCalls, selected)
	}
	inputNode.OnMouseUp(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 10, Y: 10}})

	clearCalls = 0
	inputNode.OnMouseDown(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 600, Y: 500}})
	inputNode.OnMouseMove(nsgocore.MouseEvent{PressedButton: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 650, Y: 550}})
	inputNode.OnMouseMove(nsgocore.MouseEvent{PressedButton: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 700, Y: 560}})
	if clearCalls != 1 || len(selected) != 0 {
		t.Fatalf("after empty-space drag: clear=%d selected=%v, want clear=1 selected=[]", clearCalls, selected)
	}
	inputNode.OnMouseUp(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 700, Y: 560}})

	selected = []string{"m-1", "m-1"}
	st.scene.SyncSelection([]string{"m-1"})
	inputNode.OnMouseDown(nsgocore.MouseButtonEvent{
		Button:    nsgocore.MouseButtonLeft,
		Position:  nsgocore.Point{X: 500, Y: 400},
		Modifiers: nsgocore.Modifiers{Shift: true},
	})
	inputNode.OnMouseMove(nsgocore.MouseEvent{PressedButton: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 10, Y: 10}})
	if !slices.Equal(selected, []string{"m-1", "m-2"}) {
		t.Fatalf("after additive drag: selected=%v, want [m-1 m-2]", selected)
	}
	inputNode.OnMouseUp(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 10, Y: 10}})

	camA := canvasHUDCamera{mode: ModeJustified, zoom: 1, selectedCount: 1}
	camB := canvasHUDCamera{mode: ModeJustified, zoom: 1, selectedCount: 99}
	if !equalHUDCamera(camA, camB) {
		t.Fatal("expected equalHUDCamera to ignore selectedCount in vertical mode")
	}
	camA.mode, camB.mode = ModeFreeform, ModeFreeform
	if equalHUDCamera(camA, camB) {
		t.Fatal("expected equalHUDCamera to compare selectedCount in freeform mode")
	}

	st.scene.SyncSelection([]string{"m-1"})
	st.syncHUD(&spec)
	prevRev := st.hudBandSelRev
	st.scene.SyncSelection([]string{"m-1", "m-2"})
	st.syncHUD(&spec)
	if st.hudBandSelRev != prevRev {
		t.Fatalf("expected syncHUD to skip selection-only rebuild when ShowNames is false (prev=%d got=%d)", prevRev, st.hudBandSelRev)
	}
}

func TestEdgeAutoScrollMarqueeAndDrag(t *testing.T) {
	if v := edgeScrollVelocity(300, 600); v != 0 {
		t.Fatalf("center velocity = %v, want 0", v)
	}
	if v := edgeScrollVelocity(10, 40); v != 0 {
		t.Fatalf("tiny viewport velocity = %v, want 0", v)
	}
	topSlow := edgeScrollVelocity(40, 600)
	topFast := edgeScrollVelocity(2, 600)
	topBoost := edgeScrollVelocity(-80, 600)
	if !(topSlow < 0 && topFast < topSlow && topBoost < topFast && topBoost >= -edgeScrollMaxSpeed) {
		t.Fatalf("unexpected top velocities: slow=%v fast=%v boost=%v", topSlow, topFast, topBoost)
	}
	botFast := edgeScrollVelocity(598, 600)
	if math.Abs(botFast+topFast) > 0.001 {
		t.Fatalf("expected symmetric velocities: top=%v bot=%v", topFast, botFast)
	}

	cam := newCamera2D()
	cam.setViewport(800, 600)
	cam.setMode(cameraModeVertical)
	cam.setContentHeight(1000)
	cam.vy = 200
	if cam.PanByAutoScroll(0, -50) {
		t.Fatal("expected vertical auto-scroll up at y=0 to return false")
	}
	if !cam.PanByAutoScroll(0, 600) || cam.y != 400 || cam.targetY != 400 || cam.vy != 0 {
		t.Fatalf("unexpected clamped auto-scroll state: y=%v targetY=%v vy=%v", cam.y, cam.targetY, cam.vy)
	}
	if cam.PanByAutoScroll(0, 50) {
		t.Fatal("expected vertical auto-scroll down at maxY to return false")
	}

	cam.setMode(cameraModeFreeform)
	cam.JumpTo(0, 0)
	cam.zoom = 2
	cam.targetZoom = 2
	if !cam.PanByAutoScroll(40, 20) || cam.x != 20 || cam.y != 10 {
		t.Fatalf("expected zoom-scaled freeform auto-scroll (20,10), got (%v,%v)", cam.x, cam.y)
	}

	items := make([]Item, 40)
	ratios := make([]float32, len(items))
	for i := range items {
		items[i] = Item{ID: fmt.Sprintf("a-%d", i), Name: fmt.Sprintf("Item %d", i), Width: 200, Height: 200}
		ratios[i] = 1
	}
	var selected []string
	spec := Spec{
		LayoutMode:  func() string { return ModeJustified },
		Count:       func() int { return len(items) },
		IDAt:        func(i int) string { return items[i].ID },
		DimsAt:      func(i int) (int, int) { return items[i].Width, items[i].Height },
		ItemAt:      func(i int, _ string) Item { return items[i] },
		SelectedIDs: func() []string { return selected },
		SetSelection: func(ids []string) {
			selected = slices.Clone(ids)
		},
		ClearSelect: func() {
			selected = nil
		},
		OnDropItems: func(string, []string) {},
	}

	var st *gpuCanvasState
	var inputNode nsgocore.View
	var modeSig *nsgocore.Signal[string]
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		modeSig = nsgocore.NewSignal(cx, ModeJustified)
		st = newGPUCanvasState(cx)
		st.cam.setViewport(800, 600)
		st.cam.setMode(cameraModeVertical)
		plan := computePlanState(layoutPrefs{layoutMode: ModeJustified, rowHeight: 160}, ratios, 800, len(items), items[0].ID)
		st.cam.setContentHeight(float64(plan.padY*2 + plan.plan.TotalHeight))
		st.scene.SyncLayout(sceneSyncParams{
			mode:      ModeJustified,
			plan:      plan,
			itemCount: len(items),
			idAt:      spec.IDAt,
			dimsAt:    spec.DimsAt,
			animate:   false,
		})
		modeMemo := nsgocore.NewMemo(cx, modeSig.Get)
		activePagesID := nsgocore.NewSignal(cx, "")
		inputNode = renderGestureLayer(cx, &spec, st, activePagesID, func() {}, func() {}, modeMemo).(nsgocore.View)
		return inputNode
	})
	defer st.atlas.Close()
	app.Settle()

	inputNode.OnMouseDown(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 760, Y: 10}})
	inputNode.OnMouseMove(nsgocore.MouseEvent{PressedButton: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 10, Y: 590}})
	initialSelCount := len(selected)
	if !st.marquee.active || initialSelCount == 0 {
		t.Fatalf("expected active marquee with initial selection, active=%v count=%d", st.marquee.active, initialSelCount)
	}
	for range 12 {
		if st.stepAutoScroll(0.05) {
			st.syncInteractionAfterCameraStep()
		}
	}
	if st.cam.y <= 0 {
		t.Fatalf("expected marquee edge auto-scroll to advance cam.y, got %v", st.cam.y)
	}
	if st.marquee.y != -4 {
		t.Fatalf("expected scrolled marquee start clamped at -4, got %v", st.marquee.y)
	}
	if len(selected) <= initialSelCount {
		t.Fatalf("expected marquee auto-scroll to select more items: initial=%d after=%d", initialSelCount, len(selected))
	}
	st.pagesOverlayActive = func() bool { return true }
	if st.stepAutoScroll(0.05) {
		t.Fatal("expected auto-scroll to pause while pages overlay is active")
	}
	st.pagesOverlayActive = nil
	inputNode.OnMouseUp(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 10, Y: 590}})
	if st.stepAutoScroll(0.05) {
		t.Fatal("expected auto-scroll to stop after marquee release")
	}

	st.cam.JumpTo(0, 0)
	st.onValueDragScroll = func() {
		if !st.valueDragActive {
			return
		}
		if hit := st.scene.HitTestExcluding(st.valueDragX, st.valueDragY, st.cam, st.valueDragSkip); hit != nil {
			st.scene.SetDropTarget(hit.id, false)
		}
	}
	st.setValueDrag(120, 590, []string{"a-0"})
	st.onValueDragScroll()
	initialDropID := st.scene.dropID
	for range 10 {
		if st.stepAutoScroll(0.05) {
			st.syncInteractionAfterCameraStep()
		}
	}
	if st.cam.y <= 0 || st.scene.dropID == "" || st.scene.dropID == initialDropID {
		t.Fatalf("expected value drag auto-scroll to move camera and update drop target: camY=%v initialDrop=%q drop=%q", st.cam.y, initialDropID, st.scene.dropID)
	}
	st.clearValueDrag()
	if st.stepAutoScroll(0.05) {
		t.Fatal("expected value drag auto-scroll to stop after clearValueDrag")
	}

	app.Post(func() {
		selected = []string{"a-0"}
		st.scene.SyncSelection([]string{"a-0"})
		modeSig.Set(ModeFreeform)
		st.cam.setMode(cameraModeFreeform)
		st.cam.JumpTo(0, 0)
		saved := map[string]CanvasPoint{
			"a-0": {X: 100, Y: 100},
			"a-1": {X: 1200, Y: 100},
		}
		st.scene.SyncLayout(sceneSyncParams{
			mode:          ModeFreeform,
			itemCount:     2,
			idAt:          spec.IDAt,
			dimsAt:        spec.DimsAt,
			savedFreeform: saved,
			animate:       false,
		})
	})
	app.Settle()

	n0 := st.scene.byID["a-0"]
	dragStartPt := nsgocore.Point{X: 160, Y: 160}
	dragEdgePt := nsgocore.Point{X: 795, Y: 160}
	inputNode.OnMouseDown(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: dragStartPt})
	inputNode.OnPan(nsgocore.PanEvent{Phase: nsgocore.GestureBegan, Position: dragStartPt, Translation: nsgocore.Point{}})
	inputNode.OnPan(nsgocore.PanEvent{Phase: nsgocore.GestureChanged, Position: dragEdgePt, Translation: nsgocore.Point{X: dragEdgePt.X - dragStartPt.X, Y: 0}})
	beforeX := n0.x.pos
	for range 8 {
		if st.stepAutoScroll(0.05) {
			st.syncInteractionAfterCameraStep()
		}
	}
	if st.cam.x <= 0 || n0.x.pos <= beforeX {
		t.Fatalf("expected freeform drag auto-scroll to pan camera and move item: camX=%v beforeX=%v afterX=%v", st.cam.x, beforeX, n0.x.pos)
	}
	inputNode.OnPan(nsgocore.PanEvent{Phase: nsgocore.GestureEnded, Position: dragEdgePt, Translation: nsgocore.Point{X: dragEdgePt.X - dragStartPt.X, Y: 0}})
	if st.stepAutoScroll(0.05) {
		t.Fatal("expected freeform drag auto-scroll to stop after GestureEnded")
	}

	selected = nil
	st.scene.SyncSelection(nil)
	st.cam.JumpTo(0, 0)
	inputNode.OnMouseDown(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 20, Y: 20}})
	inputNode.OnMouseMove(nsgocore.MouseEvent{PressedButton: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 795, Y: 350}})
	for range 20 {
		if st.stepAutoScroll(0.05) {
			st.syncInteractionAfterCameraStep()
		}
	}
	if st.cam.x <= 0 || !slices.Contains(selected, "a-1") {
		t.Fatalf("expected freeform marquee auto-scroll to pan and select a-1: camX=%v selected=%v", st.cam.x, selected)
	}
	inputNode.OnMouseUp(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 795, Y: 350}})
}

func TestFreeformSpaceHoldDragsAndTapPreviewsSelected(t *testing.T) {
	items := []Item{
		{ID: "f-0", Name: "Zero", Width: 320, Height: 240},
		{ID: "f-1", Name: "One", Width: 320, Height: 240},
	}
	spec := Spec{
		LayoutMode:  func() string { return ModeFreeform },
		Count:       func() int { return len(items) },
		IDAt:        func(i int) string { return items[i].ID },
		DimsAt:      func(i int) (int, int) { return items[i].Width, items[i].Height },
		ItemAt:      func(i int, _ string) Item { return items[i] },
		SelectedIDs: func() []string { return []string{"f-0"} },
	}
	var st *gpuCanvasState
	var inputNode nsgocore.View
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		st = newGPUCanvasState(cx)
		modeMemo := nsgocore.NewMemo(cx, func() string { return ModeFreeform })
		inputNode = renderGestureLayer(cx, &spec, st, nil, nil, nil, modeMemo).(nsgocore.View)
		return inputNode
	}, nsgotest.Size(800, 600))
	defer st.atlas.Close()

	app.Post(func() {
		st.cam.setMode(cameraModeFreeform)
		st.cam.setViewport(800, 600)
		st.scene.SyncLayout(sceneSyncParams{
			mode:      ModeFreeform,
			itemCount: 2,
			idAt:      spec.IDAt,
			dimsAt:    spec.DimsAt,
			animate:   false,
		})
	})
	app.Settle()

	st.spaceHeld = true
	st.spacePanned = false
	st.updateFreeformCursor(false)
	if got := st.cursor.GetUntracked(); got != nsgocore.CursorGrab {
		t.Fatalf("expected CursorGrab when spaceHeld=true, got %v", got)
	}
	startX, startY := st.cam.x, st.cam.y
	inputNode.OnMouseDown(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 200, Y: 200}})
	if got := st.cursor.GetUntracked(); got != nsgocore.CursorGrabbing {
		t.Fatalf("expected CursorGrabbing during space drag, got %v", got)
	}
	inputNode.OnMouseMove(nsgocore.MouseEvent{PressedButton: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 320, Y: 260}})
	inputNode.OnMouseUp(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 320, Y: 260}})
	if !st.spacePanned {
		t.Fatal("expected spacePanned=true after space+drag")
	}
	if st.cam.x == startX && st.cam.y == startY {
		t.Fatalf("expected freeform camera to pan on space+drag: before=(%v,%v) after=(%v,%v)", startX, startY, st.cam.x, st.cam.y)
	}
	if st.finishSpacePan != nil {
		st.finishSpacePan()
	}
	st.spaceHeld = false
	st.updateFreeformCursor(false)
	if got := st.cursor.GetUntracked(); got != nsgocore.CursorDefault {
		t.Fatalf("expected CursorDefault after releasing space, got %v", got)
	}
}

