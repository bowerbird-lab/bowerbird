package uikit

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/owocc/bowerbird/shared/icons"
	sharedtheme "github.com/owocc/bowerbird/shared/theme"
)

func TestComputeJustifiedRows(t *testing.T) {
	if rows := ComputeJustifiedRows(nil, 800, 180, 12, false, 0); len(rows) != 0 {
		t.Fatalf("empty input returned %d rows, want 0", len(rows))
	}

	items := []LayoutItem{
		{Index: 0, ID: "a", Width: 1600, Height: 900},
		{Index: 1, ID: "b", Width: 900, Height: 1600},
		{Index: 2, ID: "c", Width: 1200, Height: 800},
		{Index: 3, ID: "d", Width: 2000, Height: 1000},
		{Index: 4, ID: "e", Width: 5000, Height: 100}, // ultra-wide gets clamped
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

func TestFormatBytes(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{0, "0 B"},
		{512, "512 B"},
		{1536, "1.5 KB"},
		{2 * 1024 * 1024, "2.0 MB"},
		{3 * 1024 * 1024 * 1024, "3.0 GB"},
	}
	for _, tc := range cases {
		if got := FormatBytes(tc.in); got != tc.want {
			t.Fatalf("FormatBytes(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestWidgets_RenderAndInteract(t *testing.T) {
	var (
		rating       *core.Signal[int]
		selectedHex  *core.Signal[string]
		tagPressed   *core.Signal[bool]
		removedTag   *core.Signal[bool]
		folderHit    *core.Signal[bool]
		emptyClicked *core.Signal[bool]
	)
	theme := sharedtheme.BuildCoreTheme(nil, nil, 0)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		cx.SetTheme(theme)
		rating = core.NewSignal(cx, 2)
		selectedHex = core.NewSignal(cx, "")
		tagPressed = core.NewSignal(cx, false)
		removedTag = core.NewSignal(cx, false)
		folderHit = core.NewSignal(cx, false)
		emptyClicked = core.NewSignal(cx, false)

		return core.View{
			Style: core.Style{Gap: 12, Padding: core.All(16)},
			Children: []core.Node{
				SectionHeader(cx, "Metadata", nil),
				RatingStars(cx, rating.Get, rating.Set, 5, "test-rating"),
				ColorSwatchBar(cx, []string{"#ef4444", "#3b82f6"}, selectedHex.Get, selectedHex.Set, "test-swatches"),
				TagChip(cx, "illustration", tagPressed.Get, func() { tagPressed.Set(!tagPressed.Get()) }, func() { removedTag.Set(true) }, "test-tag"),
				FolderChip(cx, "Design", folderHit.Get, func() { folderHit.Set(true) }, nil, "test-folder"),
				EmptyState(cx, icons.Inbox, "Nothing here", "Import files to start", "Import", func() { emptyClicked.Set(true) }, "test-empty"),
			},
		}
	}, nsgotest.Size(800, 700))

	app.Find("text:Metadata")
	app.Find("text:Nothing here")

	app.Press("test-rating-4")
	if rating.Get() != 4 {
		t.Fatalf("rating = %d, want 4", rating.Get())
	}

	app.Press("test-swatches-1")
	if selectedHex.Get() != "#3b82f6" {
		t.Fatalf("selectedHex = %q, want #3b82f6", selectedHex.Get())
	}

	app.Press("test-tag")
	if !tagPressed.Get() {
		t.Fatal("expected tag chip press to toggle state")
	}

	app.Press("test-tag-remove")
	if !removedTag.Get() {
		t.Fatal("expected tag chip remove callback to fire")
	}

	app.Press("test-folder")
	if !folderHit.Get() {
		t.Fatal("expected folder chip press to fire")
	}

	app.Press("test-empty-action")
	if !emptyClicked.Get() {
		t.Fatal("expected empty state CTA button press to fire")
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
	if len(plan.Rows) != len(legacyRows) || len(plan.Slots) != len(items) {
		t.Fatalf("plan rows=%d slots=%d, want rows=%d slots=%d", len(plan.Rows), len(plan.Slots), len(legacyRows), len(items))
	}
	for r, lr := range legacyRows {
		pr := plan.Rows[r]
		if pr.Height != lr.Height || pr.End-pr.Start != len(lr.Tiles) {
			t.Fatalf("row %d mismatch: plan=%+v legacy=%+v", r, pr, lr)
		}
		for k, lt := range lr.Tiles {
			ps := plan.Slots[pr.Start+k]
			if ps.W != lt.Width || ps.H != lt.Height {
				t.Fatalf("tile %d,%d mismatch: plan=%+v legacy=%+v", r, k, ps, lt)
			}
		}
	}

	// Verify hit testing and visible slot range.
	s2 := plan.Slots[2]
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

	// Grid plan
	grid := BuildGridPlan(5, 620, 10, 3, true, 20)
	if len(grid.Rows) != 2 || grid.Slots[0].W != 200 || grid.Slots[0].FullH != 220 {
		t.Fatalf("unexpected grid plan: rows=%d slot0=%+v", len(grid.Rows), grid.Slots[0])
	}

	// List plan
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
