package gallery

import (
	"fmt"
	"math"
	"testing"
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
	e.SyncVisibleMetadata(vis, 1, 0, 0, 0, nil, func(idx int, id string) Item {
		itemCalls++
		return Item{ID: id, Name: id, HasThumbnail: true}
	}, false, nil)
	if itemCalls != len(vis) {
		t.Fatalf("expected ItemAt called only %d times for visible items, got %d", len(vis), itemCalls)
	}

	e.SyncVisibleMetadata(vis, 1, 0, 0, 0, nil, func(idx int, id string) Item {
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
	far := e.nodes[total-1]
	if !far.settled || far.x.pos != far.x.target || far.y.pos != far.y.target {
		t.Fatalf("expected off-screen item to snap immediately")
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
	e.SyncVisibleMetadata(indices, 1, 20, 0, 0, func(idx int) string {
		pathCalls++
		return fmt.Sprintf("/thumb/%d.jpg", idx)
	}, func(idx int, id string) Item {
		calls++
		return Item{ID: id, HasThumbnail: true}
	}, false, nil)
	if calls != 20 {
		t.Fatalf("expected hydration capped at 20 nearest items, got %d", calls)
	}
	if pathCalls != count {
		t.Fatalf("expected all %d visible items to receive imagePath, got %d", count, pathCalls)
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
