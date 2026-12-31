package uikit

import "testing"

func TestComputeJustifiedRows(t *testing.T) {
	if rows := ComputeJustifiedRows(nil, 800, 180, 12, false, 0); len(rows) != 0 {
		t.Fatalf("empty input returned %d rows, want 0", len(rows))
	}

	items := []LayoutItem{
		{Index: 0, ID: "a", Width: 1600, Height: 900},
		{Index: 1, ID: "b", Width: 900, Height: 1600},
		{Index: 2, ID: "c", Width: 1200, Height: 800},
		{Index: 3, ID: "d", Width: 2000, Height: 1000},
		{Index: 4, ID: "e", Width: 5000, Height: 100},
	}
	rows := ComputeJustifiedRows(items, 720, 180, 10, true, 24)
	if len(rows) < 2 {
		t.Fatalf("expected >=2 justified rows, got %d", len(rows))
	}
	totalTiles := 0
	for i, row := range rows {
		if row.Key == "" {
			t.Fatalf("row %d has empty key", i)
		}
		if row.Height < 64+24 {
			t.Fatalf("row %d height %v unexpectedly small with caption", i, row.Height)
		}
		for _, tile := range row.Tiles {
			totalTiles++
			if tile.Width < 36 || tile.Height < 64 {
				t.Fatalf("tile %q dimensions too small: %vx%v", tile.ID, tile.Width, tile.Height)
			}
		}
	}
	if totalTiles != len(items) {
		t.Fatalf("total tiles = %d, want %d", totalTiles, len(items))
	}
}

func TestComputeGridRows(t *testing.T) {
	items := []LayoutItem{
		{Index: 0, ID: "1"},
		{Index: 1, ID: "2"},
		{Index: 2, ID: "3"},
		{Index: 3, ID: "4"},
		{Index: 4, ID: "5"},
	}
	rows := ComputeGridRows(items, 620, 10, 3, true, 20)
	if len(rows) != 2 {
		t.Fatalf("grid rows = %d, want 2", len(rows))
	}
	if len(rows[0].Tiles) != 3 || len(rows[1].Tiles) != 2 {
		t.Fatalf("unexpected row tile counts: %d, %d", len(rows[0].Tiles), len(rows[1].Tiles))
	}
	if rows[0].Tiles[0].Width != 200 || rows[0].Tiles[0].Height != 200 {
		t.Fatalf("tile size = %vx%v, want 200x200", rows[0].Tiles[0].Width, rows[0].Tiles[0].Height)
	}
	if rows[0].Height != 220 {
		t.Fatalf("row height = %v, want 220", rows[0].Height)
	}
}

func TestGalleryPlan_JustifiedGridListAndSpatialQueries(t *testing.T) {
	items := []LayoutItem{
		{Index: 0, ID: "a", Width: 1600, Height: 900},
		{Index: 1, ID: "b", Width: 900, Height: 1600},
		{Index: 2, ID: "c", Width: 1200, Height: 800},
		{Index: 3, ID: "d", Width: 2000, Height: 1000},
		{Index: 4, ID: "e", Width: 800, Height: 800},
	}
	ratios := make([]float32, len(items))
	for i, it := range items {
		ratios[i] = ItemAspectRatio(it.Width, it.Height)
	}

	legacyRows := ComputeJustifiedRows(items, 720, 180, 10, true, 24)
	plan := BuildJustifiedPlan(ratios, 720, 180, 10, true, 24)
	if len(plan.Rows) != len(legacyRows) || plan.SlotCount() != len(items) {
		t.Fatalf("plan rows=%d slots=%d, want rows=%d slots=%d", len(plan.Rows), plan.SlotCount(), len(legacyRows), len(items))
	}
	for r, lr := range legacyRows {
		pr := plan.Rows[r]
		if pr.Height != lr.Height || pr.End-pr.Start != len(lr.Tiles) {
			t.Fatalf("row %d mismatch: plan=%+v legacy=%+v", r, pr, lr)
		}
		for k, lt := range lr.Tiles {
			ps := plan.SlotAt(pr.Start + k)
			if ps.W != lt.Width || ps.H != lt.Height {
				t.Fatalf("tile %d,%d mismatch: plan=%+v legacy=%+v", r, k, ps, lt)
			}
		}
	}

	s2 := plan.SlotAt(2)
	if got := plan.IndexAtPoint(s2.X+s2.W*0.5, s2.Y+s2.FullH*0.5); got != 2 {
		t.Fatalf("IndexAtPoint(slot 2 center) = %d, want 2", got)
	}
	first, last, ok := plan.VisibleSlotRange(plan.Rows[1].Y+1, plan.Rows[1].Y+plan.Rows[1].Height-1)
	if !ok || first != plan.Rows[1].Start || last != plan.Rows[1].End {
		t.Fatalf("VisibleSlotRange row 1 = (%d,%d,%v), want (%d,%d,true)", first, last, ok, plan.Rows[1].Start, plan.Rows[1].End)
	}
	hits := plan.AppendItemsInRect(nil, s2.X+1, s2.Y+1, s2.X+s2.W-1, s2.Y+s2.H-1)
	if len(hits) != 1 || hits[0] != 2 {
		t.Fatalf("AppendItemsInRect = %v, want [2]", hits)
	}

	grid := BuildGridPlan(5, 620, 10, 3, true, 20)
	if len(grid.Rows) != 2 || grid.Slots[0].W != 200 || grid.Slots[0].FullH != 220 {
		t.Fatalf("unexpected grid plan: rows=%d slot0=%+v", len(grid.Rows), grid.Slots[0])
	}

	list := BuildListPlan(4, 500, 48, 2)
	if len(list.Rows) != 4 || list.TotalHeight != 4*48+3*2 {
		t.Fatalf("unexpected list plan: rows=%d totalH=%v", len(list.Rows), list.TotalHeight)
	}
	if got := list.IndexAtPoint(100, 52); got != 1 {
		t.Fatalf("list IndexAtPoint(100, 52) = %d, want 1", got)
	}
}

func BenchmarkBuildJustifiedPlan_50k(b *testing.B) {
	ratios := make([]float32, 50000)
	for i := range ratios {
		ratios[i] = ItemAspectRatio(600+(i*37)%3000, 400+(i*53)%2000)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p := BuildJustifiedPlan(ratios, 1200, 190, 10, true, 24)
		_, _, _ = p.VisibleSlotRange(20000, 21000)
	}
}

func TestGalleryPlan_FastUniformGridAndListParity(t *testing.T) {
	gridRef := BuildGridPlan(23, 620, 10, 3, true, 20)
	gridFast := BuildFastGridPlan(23, 620, 10, 3, true, 20)
	if !gridFast.Uniform() || gridFast.SlotCount() != gridRef.SlotCount() || gridFast.RowCount() != gridRef.RowCount() || gridFast.TotalHeight != gridRef.TotalHeight {
		t.Fatalf("grid summary mismatch: fast=%+v ref total=%v rows=%d", gridFast, gridRef.TotalHeight, len(gridRef.Rows))
	}
	for i := range gridRef.SlotCount() {
		if gridFast.SlotAt(i) != gridRef.SlotAt(i) {
			t.Fatalf("grid slot %d mismatch: fast=%+v ref=%+v", i, gridFast.SlotAt(i), gridRef.SlotAt(i))
		}
	}
	for r := range gridRef.RowCount() {
		if gridFast.RowAt(r) != gridRef.RowAt(r) {
			t.Fatalf("grid row %d mismatch: fast=%+v ref=%+v", r, gridFast.RowAt(r), gridRef.RowAt(r))
		}
	}
	for _, top := range []float32{-100, 0, 100, 225, 500, gridRef.TotalHeight + 100} {
		bot := top + 300
		fr1, lr1, ok1 := gridRef.VisibleRowRange(top, bot)
		fr2, lr2, ok2 := gridFast.VisibleRowRange(top, bot)
		if fr1 != fr2 || lr1 != lr2 || ok1 != ok2 {
			t.Fatalf("grid VisibleRowRange(%.0f,%.0f): fast=(%d,%d,%v) ref=(%d,%d,%v)", top, bot, fr2, lr2, ok2, fr1, lr1, ok1)
		}
		fs1, ls1, sok1 := gridRef.VisibleSlotRange(top, bot)
		fs2, ls2, sok2 := gridFast.VisibleSlotRange(top, bot)
		if fs1 != fs2 || ls1 != ls2 || sok1 != sok2 {
			t.Fatalf("grid VisibleSlotRange(%.0f,%.0f): fast=(%d,%d,%v) ref=(%d,%d,%v)", top, bot, fs2, ls2, sok2, fs1, ls1, sok1)
		}
	}
	for _, pt := range [][2]float32{{100, 100}, {205, 100}, {500, 300}, {100, 225}, {600, gridRef.TotalHeight - 10}} {
		if g1, g2 := gridRef.IndexAtPoint(pt[0], pt[1]), gridFast.IndexAtPoint(pt[0], pt[1]); g1 != g2 {
			t.Fatalf("grid IndexAtPoint(%v): fast=%d ref=%d", pt, g2, g1)
		}
	}
	r1 := gridRef.AppendItemsInRect(nil, 50, 50, 450, 500)
	r2 := gridFast.AppendItemsInRect(nil, 50, 50, 450, 500)
	if len(r1) != len(r2) {
		t.Fatalf("grid AppendItemsInRect len mismatch: fast=%v ref=%v", r2, r1)
	}
	for i := range r1 {
		if r1[i] != r2[i] {
			t.Fatalf("grid AppendItemsInRect[%d] mismatch: fast=%v ref=%v", i, r2, r1)
		}
	}

	listRef := BuildListPlan(40, 500, 48, 2)
	listFast := BuildFastListPlan(40, 500, 48, 2)
	if !listFast.Uniform() || listFast.SlotCount() != listRef.SlotCount() || listFast.TotalHeight != listRef.TotalHeight {
		t.Fatalf("list summary mismatch")
	}
	for i := range listRef.SlotCount() {
		if listFast.SlotAt(i) != listRef.SlotAt(i) {
			t.Fatalf("list slot %d mismatch", i)
		}
	}
	for _, top := range []float32{0, 49, 100, 1000, 2500} {
		fs1, ls1, ok1 := listRef.VisibleSlotRange(top, top+400)
		fs2, ls2, ok2 := listFast.VisibleSlotRange(top, top+400)
		if fs1 != fs2 || ls1 != ls2 || ok1 != ok2 {
			t.Fatalf("list VisibleSlotRange(%.0f): fast=(%d,%d,%v) ref=(%d,%d,%v)", top, fs2, ls2, ok2, fs1, ls1, ok1)
		}
	}
	if g1, g2 := listRef.IndexAtPoint(100, 52), listFast.IndexAtPoint(100, 52); g1 != g2 {
		t.Fatalf("list IndexAtPoint mismatch: fast=%d ref=%d", g2, g1)
	}
	if g1, g2 := listRef.IndexAtPoint(100, 49), listFast.IndexAtPoint(100, 49); g1 != g2 {
		t.Fatalf("list gap IndexAtPoint mismatch: fast=%d ref=%d", g2, g1)
	}
}

func BenchmarkBuildFastGridPlan_50k(b *testing.B) {
	b.ReportAllocs()
	for range b.N {
		p := BuildFastGridPlan(50000, 1200, 10, 6, true, 24)
		_, _, _ = p.VisibleSlotRange(20000, 21000)
	}
}

func BenchmarkBuildFastListPlan_50k(b *testing.B) {
	b.ReportAllocs()
	for range b.N {
		p := BuildFastListPlan(50000, 1200, 48, 2)
		_, _, _ = p.VisibleSlotRange(20000, 21000)
	}
}

func BenchmarkBuildJustifiedPlanInto_50k(b *testing.B) {
	ratios := make([]float32, 50000)
	for i := range ratios {
		ratios[i] = ItemAspectRatio(600+(i*37)%3000, 400+(i*53)%2000)
	}
	var p GalleryPlan
	BuildJustifiedPlanInto(&p, ratios, 1200, 190, 10, true, 24)
	b.ResetTimer()
	b.ReportAllocs()
	for range b.N {
		BuildJustifiedPlanInto(&p, ratios, 1200, 190, 10, true, 24)
		_, _, _ = p.VisibleSlotRange(20000, 21000)
	}
}
