package gallery

import (
	"fmt"
	"math"
	"runtime"
	"testing"
	"weak"
)

func TestSceneEngineMorphAndDatasetSwitch(t *testing.T) {
	e := newSceneEngine()
	idsA := make([]string, 12)
	ratios := make([]float32, 12)
	for i := range idsA {
		idsA[i] = fmt.Sprintf("a-%d", i)
		ratios[i] = 1.0
	}
	idAtA := func(i int) string { return idsA[i] }
	dimsAt := func(int) (int, int) { return 400, 400 }

	planJust := computePlanState(layoutPrefs{layoutMode: ModeJustified, rowHeight: 160}, ratios, 840, len(idsA), idsA[0])
	switched := e.SyncLayout(sceneSyncParams{
		mode:      ModeJustified,
		plan:      planJust,
		itemCount: len(idsA),
		idAt:      idAtA,
		dimsAt:    dimsAt,
		animate:   false,
	})
	if !switched {
		t.Fatalf("expected initial sync to report datasetSwitched")
	}
	origX := e.byID["a-3"].x.pos
	origY := e.byID["a-3"].y.pos

	planGrid := computePlanState(layoutPrefs{layoutMode: ModeGrid, rowHeight: 3}, ratios, 840, len(idsA), idsA[0])
	switched = e.SyncLayout(sceneSyncParams{
		mode:      ModeGrid,
		plan:      planGrid,
		itemCount: len(idsA),
		idAt:      idAtA,
		dimsAt:    dimsAt,
		animate:   true,
	})
	if switched {
		t.Fatalf("expected same dataset mode switch not to be treated as dataset switch")
	}
	n := e.byID["a-3"]
	if n.x.pos != origX || n.y.pos != origY {
		t.Fatalf("expected spring morph to start from previous position")
	}
	for range 120 {
		if !e.Step(1.0 / 60.0) {
			break
		}
	}
	if math.Abs(n.x.pos-n.x.target) > 0.5 || math.Abs(n.y.pos-n.y.target) > 0.5 {
		t.Fatalf("expected spring morph to converge: pos=(%.2f,%.2f) target=(%.2f,%.2f)", n.x.pos, n.y.pos, n.x.target, n.y.target)
	}

	idsB := make([]string, 12)
	for i := range idsB {
		idsB[i] = fmt.Sprintf("b-%d", i)
	}
	planB := computePlanState(layoutPrefs{layoutMode: ModeGrid, rowHeight: 3}, ratios, 840, len(idsB), idsB[0])
	switched = e.SyncLayout(sceneSyncParams{
		mode:      ModeGrid,
		plan:      planB,
		itemCount: len(idsB),
		idAt:      func(i int) string { return idsB[i] },
		dimsAt:    dimsAt,
		animate:   true,
	})
	if !switched {
		t.Fatalf("expected disjoint dataset to report datasetSwitched")
	}
	if e.byID["b-0"].alpha.pos != 0 {
		t.Fatalf("expected switched dataset items to fade in from alpha 0, got %v", e.byID["b-0"].alpha.pos)
	}
}

func TestSceneEngineFreeformDragAndZOrder(t *testing.T) {
	e := newSceneEngine()
	ids := []string{"x", "y"}
	e.SyncLayout(sceneSyncParams{
		mode:      ModeFreeform,
		itemCount: len(ids),
		idAt:      func(i int) string { return ids[i] },
		dimsAt:    func(int) (int, int) { return 300, 300 },
		animate:   false,
	})
	startX := e.byID["x"].x.pos
	startY := e.byID["x"].y.pos
	prevZ := e.byID["x"].zOrder

	e.BeginFreeformDrag([]string{"x"})
	e.MoveFreeformDrag(120, -80)
	moves := e.EndFreeformDrag()

	if e.byID["x"].zOrder <= prevZ {
		t.Fatalf("expected dragged node to elevate zOrder")
	}
	mv, ok := moves["x"]
	if !ok || math.Abs(mv.X-(startX+120)) > 0.01 || math.Abs(mv.Y-(startY-80)) > 0.01 {
		t.Fatalf("unexpected move result: %+v", moves)
	}

	cam := newCamera2D()
	cam.setViewport(800, 600)
	cam.setMode(cameraModeFreeform)
	sx, sy, sw, sh, ok := e.ScreenRectOf("x", cam)
	if !ok || sw <= 0 || sh <= 0 {
		t.Fatalf("ScreenRectOf failed: (%v,%v,%v,%v,%v)", sx, sy, sw, sh, ok)
	}
}

func TestSceneEngineLargeLibraryOnlyHydratesVisibleAndAnimatesViewport(t *testing.T) {
	const total = 10000
	e := newSceneEngine()
	ids := make([]string, total)
	ratios := make([]float32, total)
	for i := range total {
		ids[i] = fmt.Sprintf("item-%d", i)
		ratios[i] = 1.0
	}
	idAt := func(i int) string { return ids[i] }
	dimsAt := func(int) (int, int) { return 300, 300 }

	planJust := computePlanState(layoutPrefs{layoutMode: ModeJustified, rowHeight: 180}, ratios, 840, total, ids[0])
	e.SyncLayout(sceneSyncParams{
		mode:             ModeJustified,
		plan:             planJust,
		itemCount:        total,
		idAt:             idAt,
		dimsAt:           dimsAt,
		animate:          false,
		hasVisibleBounds: true,
		visMinX:          -200,
		visMinY:          -200,
		visMaxX:          1040,
		visMaxY:          1000,
	})

	cam := newCamera2D()
	cam.setViewport(840, 600)
	cam.setMode(cameraModeVertical)
	vis := e.QueryVisibleSorted(cam, 120, nil)
	if len(vis) == 0 || len(vis) >= 100 {
		t.Fatalf("expected small visible subset for 10k items, got %d", len(vis))
	}

	itemCalls := 0
	e.SyncVisibleMetadata(vis, 1, 0, 0, 0, false, nil, nil, nil, func(idx int, id string) Item {
		itemCalls++
		return Item{ID: id, Name: id, HasThumbnail: true}
	}, false, nil)
	if itemCalls != len(vis) {
		t.Fatalf("expected ItemAt called only %d times for visible items, got %d", len(vis), itemCalls)
	}

	e.SyncVisibleMetadata(vis, 1, 0, 0, 0, false, nil, nil, nil, func(idx int, id string) Item {
		itemCalls++
		return Item{ID: id, Name: id, HasThumbnail: true}
	}, false, nil)
	if itemCalls != len(vis) {
		t.Fatalf("expected same dataRev to skip redundant ItemAt calls, got %d", itemCalls)
	}

	planGrid := computePlanState(layoutPrefs{layoutMode: ModeGrid, rowHeight: 3}, ratios, 840, total, ids[0])
	e.SyncLayout(sceneSyncParams{
		mode:             ModeGrid,
		plan:             planGrid,
		itemCount:        total,
		idAt:             idAt,
		dimsAt:           dimsAt,
		animate:          true,
		hasVisibleBounds: true,
		visMinX:          -200,
		visMinY:          -200,
		visMaxX:          1040,
		visMaxY:          1000,
	})
	if len(e.animating) == 0 || len(e.animating) >= 200 {
		t.Fatalf("expected only viewport cards animating out of 10k, got %d", len(e.animating))
	}
	if far := e.NodeAt(total - 1); far != nil && (!far.settled || far.x.pos != far.x.target || far.y.pos != far.y.target) {
		t.Fatalf("expected off-screen item to be unallocated or snapped immediately")
	}
	if len(e.activeNodes) >= 512 {
		t.Fatalf("expected virtualized activeNodes bounded, got %d", len(e.activeNodes))
	}
}

func TestSceneEngineVisibleHydrationBudgetCapsAtCenter(t *testing.T) {
	e := newSceneEngine()
	const count = 200
	ids := make([]string, count)
	for i := range count {
		ids[i] = fmt.Sprintf("b-%d", i)
	}
	e.SyncLayout(sceneSyncParams{
		mode:      ModeFreeform,
		itemCount: count,
		idAt:      func(i int) string { return ids[i] },
		dimsAt:    func(int) (int, int) { return 200, 200 },
		animate:   false,
	})
	indices := make([]int, count)
	for i := range count {
		indices[i] = i
	}
	calls := 0
	pathCalls := 0
	e.SyncVisibleMetadata(indices, 1, 20, 0, 0, false, func(idx int) string {
		pathCalls++
		return fmt.Sprintf("/thumb/%d.jpg", idx)
	}, nil, nil, func(idx int, id string) Item {
		calls++
		return Item{ID: id, HasThumbnail: true}
	}, false, nil)
	if calls != 20 {
		t.Fatalf("expected hydration capped at 20 nearest items, got %d", calls)
	}
	if pathCalls != count {
		t.Fatalf("expected all %d visible items to receive imagePath, got %d", count, pathCalls)
	}

	fastPathCalls := 0
	fastItemCalls := 0
	e.SyncVisibleMetadata(indices[:5], 2, 5, 0, 0, true, func(idx int) string {
		fastPathCalls++
		return "/stat.jpg"
	}, func(idx int) string {
		return fmt.Sprintf("/cached/%d.jpg", idx)
	}, func(int) string {
		return "#112233"
	}, func(int, string) Item {
		fastItemCalls++
		return Item{}
	}, false, nil)
	if fastPathCalls != 0 || fastItemCalls != 0 || !e.nodes[0].hasDomColor {
		t.Fatalf("expected fastMode to avoid stat/hydrate and parse dominant color: pathCalls=%d itemCalls=%d hasDom=%v", fastPathCalls, fastItemCalls, e.nodes[0].hasDomColor)
	}
}

func TestSceneEngineFreeformScopeIsolation(t *testing.T) {
	e := newSceneEngine()
	ids := []string{"x", "y"}
	idAt := func(i int) string { return ids[i] }
	dimsAt := func(int) (int, int) { return 200, 200 }

	e.SyncLayout(sceneSyncParams{
		mode:          ModeFreeform,
		freeformScope: "all",
		itemCount:     len(ids),
		idAt:          idAt,
		dimsAt:        dimsAt,
		animate:       false,
	})
	allDefaultX := e.byID["x"].x.pos

	e.BeginFreeformDrag([]string{"x"})
	e.MoveFreeformDrag(300, 150)
	allMoves := e.EndFreeformDrag()
	savedAll := map[string]CanvasPoint{"x": allMoves["x"]}

	switched := e.SyncLayout(sceneSyncParams{
		mode:          ModeFreeform,
		freeformScope: "folder:f1",
		itemCount:     len(ids),
		idAt:          idAt,
		dimsAt:        dimsAt,
		animate:       false,
	})
	if !switched {
		t.Fatalf("expected scope change to report switched")
	}
	if math.Abs(e.byID["x"].x.pos-allDefaultX) > 0.01 {
		t.Fatalf("expected folder scope not to inherit 'all' position: got %v, want %v", e.byID["x"].x.pos, allDefaultX)
	}

	e.SyncLayout(sceneSyncParams{
		mode:          ModeFreeform,
		freeformScope: "all",
		savedFreeform: savedAll,
		itemCount:     len(ids),
		idAt:          idAt,
		dimsAt:        dimsAt,
		animate:       false,
	})
	if math.Abs(e.byID["x"].x.pos-savedAll["x"].X) > 0.01 || e.byID["x"].zOrder != savedAll["x"].ZOrder {
		t.Fatalf("expected 'all' scope to restore saved position and zOrder: got (%.2f, z=%d), want (%.2f, z=%d)",
			e.byID["x"].x.pos, e.byID["x"].zOrder, savedAll["x"].X, savedAll["x"].ZOrder)
	}
}

func assertNoPairwiseOverlap(t *testing.T, nodes []*cardSceneNode, minGap float64) {
	t.Helper()
	for i := range nodes {
		a := nodes[i]
		for j := i + 1; j < len(nodes); j++ {
			b := nodes[j]
			overlapX := a.x.target < b.x.target+b.w.target+minGap-0.01 && b.x.target < a.x.target+a.w.target+minGap-0.01
			overlapY := a.y.target < b.y.target+b.h.target+minGap-0.01 && b.y.target < a.y.target+a.h.target+minGap-0.01
			if overlapX && overlapY {
				t.Fatalf("cards %s (%.1f,%.1f %.1fx%.1f) and %s (%.1f,%.1f %.1fx%.1f) closer than %.1f",
					a.id, a.x.target, a.y.target, a.w.target, a.h.target,
					b.id, b.x.target, b.y.target, b.w.target, b.h.target, minGap)
			}
		}
	}
}

func TestSceneEngineFreeformDefaultSpacingAndUnsavedBelowSaved(t *testing.T) {
	e := newSceneEngine()
	ids := []string{"a", "b", "c", "d", "e"}
	dims := [][2]int{{400, 300}, {300, 400}, {500, 250}, {300, 300}, {350, 220}}
	e.SyncLayout(sceneSyncParams{
		mode:          ModeFreeform,
		freeformScope: "folder:f1",
		itemCount:     len(ids),
		idAt:          func(i int) string { return ids[i] },
		dimsAt:        func(i int) (int, int) { return dims[i][0], dims[i][1] },
		animate:       false,
	})
	assertNoPairwiseOverlap(t, e.nodes, freeformGap)

	saved := map[string]CanvasPoint{
		"a": {X: 0, Y: 0},
		"b": {X: 400, Y: 0},
	}
	e.SyncLayout(sceneSyncParams{
		mode:          ModeFreeform,
		freeformScope: "folder:f2",
		savedFreeform: saved,
		itemCount:     len(ids),
		idAt:          func(i int) string { return ids[i] },
		dimsAt:        func(i int) (int, int) { return dims[i][0], dims[i][1] },
		animate:       false,
	})
	assertNoPairwiseOverlap(t, e.nodes, freeformGap)
	for _, id := range []string{"c", "d", "e"} {
		if e.byID[id].y.target < freeformBaseHeight+freeformGap*2-0.01 {
			t.Fatalf("expected unsaved card %s placed below saved row, got y=%.2f", id, e.byID[id].y.target)
		}
	}
}

func TestSceneEngineArrangeFreeformModesAndSelected(t *testing.T) {
	e := newSceneEngine()
	const total = 12
	ids := make([]string, total)
	for i := range total {
		ids[i] = fmt.Sprintf("c-%d", i)
	}
	e.SyncLayout(sceneSyncParams{
		mode:          ModeFreeform,
		freeformScope: "folder:arr",
		itemCount:     total,
		idAt:          func(i int) string { return ids[i] },
		dimsAt: func(i int) (int, int) {
			if i%3 == 0 {
				return 480, 270
			}
			if i%3 == 1 {
				return 270, 400
			}
			return 320, 320
		},
		animate: false,
	})

	boundsArea := func() float64 {
		minX, minY, maxX, maxY, ok := e.WorldBounds()
		if !ok {
			return 0
		}
		return (maxX - minX) * (maxY - minY)
	}

	movesCompact, all := e.ArrangeFreeform(FreeformArrangeCompact, false, false, false, 0, 0, 0, 0)
	if !all || len(movesCompact) != total {
		t.Fatalf("expected all %d compact moves, got all=%v len=%d", total, all, len(movesCompact))
	}
	assertNoPairwiseOverlap(t, e.nodes, freeformCompactGap)
	areaCompact := boundsArea()

	movesRows, all := e.ArrangeFreeform(FreeformArrangeRows, false, false, false, 0, 0, 0, 0)
	if !all || len(movesRows) != total {
		t.Fatalf("expected all %d row moves, got all=%v len=%d", total, all, len(movesRows))
	}
	assertNoPairwiseOverlap(t, e.nodes, freeformGap)
	areaRows := boundsArea()

	movesSpread, all := e.ArrangeFreeform(FreeformArrangeSpread, false, false, false, 0, 0, 0, 0)
	if !all || len(movesSpread) != total {
		t.Fatalf("expected all %d spread moves, got all=%v len=%d", total, all, len(movesSpread))
	}
	assertNoPairwiseOverlap(t, e.nodes, freeformSpreadGap)
	areaSpread := boundsArea()

	if !(areaCompact < areaRows && areaRows < areaSpread) {
		t.Fatalf("expected area compact < rows < spread, got %.0f / %.0f / %.0f", areaCompact, areaRows, areaSpread)
	}

	movesGrid, all := e.ArrangeFreeform(FreeformArrangeGrid, false, false, false, 0, 0, 0, 0)
	if !all || len(movesGrid) != total {
		t.Fatalf("expected all %d grid moves, got all=%v len=%d", total, all, len(movesGrid))
	}
	assertNoPairwiseOverlap(t, e.nodes, freeformGap)
	firstColCenter := e.nodes[0].x.target + e.nodes[0].w.target*0.5
	cols := max(1, int(math.Ceil(math.Sqrt(float64(total)*1.25))))
	belowFirstCenter := e.nodes[cols].x.target + e.nodes[cols].w.target*0.5
	if math.Abs(firstColCenter-belowFirstCenter) > 1.0 {
		t.Fatalf("expected grid column centers aligned: row0=%.1f row1=%.1f", firstColCenter, belowFirstCenter)
	}

	unselectedID := ids[total-1]
	origUnselectedX := e.byID[unselectedID].x.target
	origUnselectedY := e.byID[unselectedID].y.target
	e.SyncSelection([]string{ids[0], ids[1], ids[2]})
	movesSel, arrangedAll := e.ArrangeFreeform(FreeformArrangeSpread, true, false, false, 0, 0, 0, 0)
	if arrangedAll {
		t.Fatalf("expected arrangedAll=false when arranging 3 selected items")
	}
	if len(movesSel) != 3 {
		t.Fatalf("expected 3 selected moves, got %d", len(movesSel))
	}
	if e.byID[unselectedID].x.target != origUnselectedX || e.byID[unselectedID].y.target != origUnselectedY {
		t.Fatalf("expected unselected card to remain unmoved")
	}

	e.ResetFreeformLayout(false, false, 0, 0, 0, 0)
	assertNoPairwiseOverlap(t, e.nodes, freeformGap)
}

func TestSceneEngineArrangeFreeformAnimatesOnlyVisible(t *testing.T) {
	e := newSceneEngine()
	const total = 1000
	ids := make([]string, total)
	for i := range total {
		ids[i] = fmt.Sprintf("v-%d", i)
	}
	e.SyncLayout(sceneSyncParams{
		mode:      ModeFreeform,
		itemCount: total,
		idAt:      func(i int) string { return ids[i] },
		dimsAt:    func(int) (int, int) { return 240, 240 },
		animate:   false,
	})
	e.ArrangeFreeform(FreeformArrangeGrid, false, true, true, -400, -400, 400, 400)
	if len(e.animating) == 0 || len(e.animating) >= total {
		t.Fatalf("expected only viewport nodes animating out of %d, got %d", total, len(e.animating))
	}
}

func TestSceneEngineVerticalZoomAnchorsAtViewportTopAndAnimatesOnlyVisible(t *testing.T) {
	const total = 10000
	e := newSceneEngine()
	ids := make([]string, total)
	ratios := make([]float32, total)
	for i := range total {
		ids[i] = fmt.Sprintf("z-%d", i)
		ratios[i] = 1.0
	}
	idAt := func(i int) string { return ids[i] }
	dimsAt := func(int) (int, int) { return 300, 300 }

	planSmall := computePlanState(layoutPrefs{layoutMode: ModeJustified, rowHeight: 160}, ratios, 840, total, ids[0])
	cam := newCamera2D()
	cam.setViewport(840, 600)
	cam.setMode(cameraModeVertical)
	cam.setContentHeight(float64(planSmall.padY*2 + planSmall.plan.TotalHeight))
	cam.JumpTo(0, 4000)
	vMinX, vMinY, vMaxX, vMaxY := cam.VisibleWorldRect(120)
	e.SyncLayout(sceneSyncParams{
		mode:             ModeJustified,
		plan:             planSmall,
		itemCount:        total,
		idAt:             idAt,
		dimsAt:           dimsAt,
		animate:          false,
		hasVisibleBounds: true,
		visMinX:          vMinX,
		visMinY:          vMinY,
		visMaxX:          vMaxX,
		visMaxY:          vMaxY,
	})

	visBefore := e.QueryVisibleSorted(cam, 0, nil)
	if len(visBefore) == 0 {
		t.Fatalf("expected visible cards at scroll y=4000")
	}
	anchorIdx := visBefore[0]
	anchorNode := e.NodeAt(anchorIdx)
	if anchorNode == nil {
		t.Fatalf("expected anchor node materialized for idx %d", anchorIdx)
	}
	oldCamY := cam.y
	oldScreenY := anchorNode.y.pos - oldCamY

	planBig := computePlanState(layoutPrefs{layoutMode: ModeJustified, rowHeight: 320}, ratios, 840, total, ids[0])
	cam.setContentHeight(float64(planBig.padY*2 + planBig.plan.TotalHeight))
	nextY, _, changed := computeFocalAnchorScrollY(planSmall, planBig, oldCamY, cam.vpH, 24.0, 0)
	if !changed {
		t.Fatalf("expected focal anchor scroll y to change on zoom")
	}
	cam.JumpTo(0, nextY)
	camDeltaY := cam.y - oldCamY
	vMinX, vMinY, vMaxX, vMaxY = cam.VisibleWorldRect(120)
	e.SyncLayout(sceneSyncParams{
		mode:             ModeJustified,
		plan:             planBig,
		itemCount:        total,
		idAt:             idAt,
		dimsAt:           dimsAt,
		animate:          true,
		hasVisibleBounds: true,
		visMinX:          vMinX,
		visMinY:          vMinY,
		visMaxX:          vMaxX,
		visMaxY:          vMaxY,
		sameDataset:      true,
		camDeltaY:        camDeltaY,
	})

	if len(e.animating) == 0 || len(e.animating) >= 200 {
		t.Fatalf("expected only visible cards animating out of %d, got %d", total, len(e.animating))
	}
	if n0 := e.NodeAt(0); n0 != nil && n0.inAnim {
		t.Fatalf("expected top off-screen item not animating")
	}
	if nLast := e.NodeAt(total - 1); nLast != nil && nLast.inAnim {
		t.Fatalf("expected bottom off-screen item not animating")
	}
	anchorNode = e.NodeAt(anchorIdx)
	newStartScreenY := anchorNode.y.pos - cam.y
	if math.Abs(newStartScreenY-oldScreenY) > 2.0 {
		t.Fatalf("expected anchored card to start at prior screen Y=%.1f, got %.1f", oldScreenY, newStartScreenY)
	}

	cam.JumpTo(0, cam.MaxScrollY())
	visEnd := e.QueryVisibleSorted(cam, 0, nil)
	if len(visEnd) == 0 {
		t.Fatalf("expected visible cards at bottom")
	}
	lastNode := e.NodeAt(total - 1)
	if lastNode == nil {
		t.Fatalf("expected last node materialized when scrolled to bottom")
	}
	if lastNode.layoutEpoch != e.layoutEpoch {
		t.Fatalf("expected last node lazily synced to epoch %d, got %d", e.layoutEpoch, lastNode.layoutEpoch)
	}
	sx, sy, sw, sh, ok := e.ScreenRectOf(lastNode.id, cam)
	if !ok || sw <= 0 || sh <= 0 {
		t.Fatalf("ScreenRectOf failed for last node")
	}
	hit := e.HitTestScreen(sx+sw*0.5, sy+sh*0.5, cam)
	if hit == nil || hit.id != lastNode.id {
		t.Fatalf("expected HitTestScreen to hit %s, got %+v", lastNode.id, hit)
	}
	hits := e.QueryWorldRect(float32(lastNode.x.target), float32(lastNode.y.target), float32(lastNode.x.target+lastNode.w.target), float32(lastNode.y.target+lastNode.h.target), nil)
	foundLast := false
	for _, idx := range hits {
		if idx == total-1 {
			foundLast = true
			break
		}
	}
	if !foundLast {
		t.Fatalf("expected QueryWorldRect to find last node")
	}
}

func TestSceneEngineHitTestExcludingAndCancelFreeformDrag(t *testing.T) {
	e := newSceneEngine()
	ids := []string{"a", "b", "c"}
	ratios := []float32{1, 1, 1}
	idAt := func(i int) string { return ids[i] }
	dimsAt := func(int) (int, int) { return 200, 200 }

	cam := newCamera2D()
	cam.setViewport(840, 600)
	planGrid := computePlanState(layoutPrefs{layoutMode: ModeGrid, rowHeight: 3}, ratios, 840, len(ids), ids[0])
	e.SyncLayout(sceneSyncParams{
		mode:      ModeGrid,
		plan:      planGrid,
		itemCount: len(ids),
		idAt:      idAt,
		dimsAt:    dimsAt,
		animate:   false,
	})
	ax, ay, aw, ah, ok := e.ScreenRectOf("a", cam)
	if !ok {
		t.Fatalf("ScreenRectOf failed for a")
	}
	if hit := e.HitTestExcluding(ax+aw*0.5, ay+ah*0.5, cam, map[string]bool{"a": true}); hit != nil {
		t.Fatalf("expected vertical HitTestExcluding to skip a, got %s", hit.id)
	}
	if hit := e.HitTestExcluding(ax+aw*0.5, ay+ah*0.5, cam, map[string]bool{"b": true}); hit == nil || hit.id != "a" {
		t.Fatalf("expected vertical HitTestExcluding to hit a, got %+v", hit)
	}

	cam.setMode(cameraModeFreeform)
	e.SyncLayout(sceneSyncParams{
		mode:      ModeFreeform,
		itemCount: len(ids),
		idAt:      idAt,
		dimsAt:    dimsAt,
		savedFreeform: map[string]CanvasPoint{
			"a": {X: 0, Y: 0, ZOrder: 1},
			"b": {X: 40, Y: 0, ZOrder: 2},
			"c": {X: 400, Y: 0, ZOrder: 3},
		},
		animate: false,
	})
	cam.JumpTo(-100, -100)
	bx, by, bw, bh, ok := e.ScreenRectOf("b", cam)
	if !ok {
		t.Fatalf("ScreenRectOf failed for b")
	}
	if hit := e.HitTestScreen(bx+10, by+10, cam); hit == nil || hit.id != "b" {
		t.Fatalf("expected top freeform hit b, got %+v", hit)
	}
	if hit := e.HitTestExcluding(bx+10, by+10, cam, map[string]bool{"b": true}); hit == nil || hit.id != "a" {
		t.Fatalf("expected freeform HitTestExcluding(b) to reveal a underneath, got %+v", hit)
	}

	origX := e.byID["a"].x.pos
	origY := e.byID["a"].y.pos
	origZ := e.byID["a"].zOrder
	e.BeginFreeformDrag([]string{"a"})
	e.MoveFreeformDrag(380, 120)
	if math.Abs(e.byID["a"].x.pos-origX) < 100 {
		t.Fatalf("expected drag to move a")
	}
	e.CancelFreeformDrag(false)
	if e.dragging {
		t.Fatalf("expected CancelFreeformDrag to clear dragging")
	}
	if e.byID["a"].x.pos != origX || e.byID["a"].y.pos != origY || e.byID["a"].zOrder != origZ {
		t.Fatalf("expected CancelFreeformDrag to restore pos=(%.1f,%.1f) z=%d, got pos=(%.1f,%.1f) z=%d",
			origX, origY, origZ, e.byID["a"].x.pos, e.byID["a"].y.pos, e.byID["a"].zOrder)
	}
	if hit := e.HitTestScreen(bx+10, by+10, cam); hit == nil || hit.id != "b" {
		t.Fatalf("expected spatial grid updated after cancel so b hits first, got %+v", hit)
	}
	_ = bh
	_ = bw
}

func TestSceneEngineShrinkReleasesSlabAndFreeformState(t *testing.T) {
	const bigN = 4096
	ids := make([]string, bigN)
	ratios := make([]float32, bigN)
	saved := make(map[string]CanvasPoint, bigN)
	for i := range bigN {
		id := fmt.Sprintf("item-%d", i)
		ids[i] = id
		ratios[i] = 1.0
		saved[id] = CanvasPoint{X: float64(i%64) * 240, Y: float64(i/64) * 240, ZOrder: i}
	}
	idAt := func(i int) string { return ids[i] }
	dimsAt := func(int) (int, int) { return 400, 400 }

	e := newSceneEngine()
	e.SyncLayout(sceneSyncParams{
		mode:             ModeFreeform,
		itemCount:        bigN,
		idAt:             idAt,
		dimsAt:           dimsAt,
		freeformScope:    "all",
		savedFreeform:    saved,
		animate:          true,
		hasVisibleBounds: true,
		visMinX:          0,
		visMinY:          0,
		visMaxX:          1200,
		visMaxY:          800,
	})
	oldNodeWP := weak.Make(e.byID[ids[bigN-1]])

	e.SyncLayout(sceneSyncParams{
		mode:             ModeJustified,
		plan:             computePlanState(layoutPrefs{layoutMode: ModeJustified, rowHeight: 160}, ratios, 840, bigN, ids[0]),
		itemCount:        bigN,
		idAt:             idAt,
		dimsAt:           dimsAt,
		freeformScope:    "all",
		animate:          true,
		hasVisibleBounds: true,
		visMinX:          0,
		visMinY:          0,
		visMaxX:          1200,
		visMaxY:          800,
		sameDataset:      true,
	})
	if len(e.freeformPos) != 0 || len(e.spatial.cells) != 0 || len(e.rectsScratch) != 0 {
		t.Fatalf("expected leaving freeform to release freeformPos/spatial/rectsScratch, got pos=%d cells=%d rects=%d",
			len(e.freeformPos), len(e.spatial.cells), len(e.rectsScratch))
	}

	e.SyncLayout(sceneSyncParams{
		mode:             ModeJustified,
		plan:             computePlanState(layoutPrefs{layoutMode: ModeJustified, rowHeight: 160}, ratios[:12], 840, 12, ids[0]),
		itemCount:        12,
		idAt:             idAt,
		dimsAt:           dimsAt,
		freeformScope:    "folder:small",
		animate:          true,
		hasVisibleBounds: true,
		visMinX:          0,
		visMinY:          0,
		visMaxX:          1200,
		visMaxY:          800,
	})
	runtime.GC()
	runtime.GC()
	if oldNodeWP.Value() != nil {
		t.Fatalf("expected oversized nodeSlab to be released after shrinking to 12 overlapping items")
	}
	if len(e.nodes) != 12 || len(e.byID) != 12 {
		t.Fatalf("expected 12 nodes/byID after shrink, got nodes=%d byID=%d", len(e.nodes), len(e.byID))
	}
}
