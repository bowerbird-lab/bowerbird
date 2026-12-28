package applogic

import (
	"slices"
	"strings"
	"testing"

	"bowerbird/core"
)

func TestFolderIndex_ScopesHierarchyAndCycles(t *testing.T) {
	folders := []core.Folder{
		{
			ID: "root", Name: "Root",
			Children: []core.Folder{
				{
					ID: "sub1", Name: "Sub1", ParentID: "root",
					Children: []core.Folder{
						{ID: "leaf", Name: "Leaf", ParentID: "sub1"},
					},
				},
			},
		},
		{ID: "other", Name: "Other"},
	}
	idx := NewFolderIndex(folders)
	if len(idx.Roots) != 2 {
		t.Fatalf("roots = %d, want 2", len(idx.Roots))
	}
	if got := idx.PathOf("leaf"); got != "Root / Sub1 / Leaf" {
		t.Fatalf("PathOf(leaf) = %q, want Root / Sub1 / Leaf", got)
	}
	scope := idx.ScopeIDs("root", true)
	if !slices.Equal(scope, []string{"root", "sub1", "leaf"}) {
		t.Fatalf("ScopeIDs(root, true) = %v, want [root sub1 leaf]", scope)
	}
	if !slices.Equal(idx.ScopeIDs("root", false), []string{"root"}) {
		t.Fatalf("ScopeIDs(root, false) mismatch")
	}
	if idx.CanNest("root", "leaf") {
		t.Fatal("CanNest(root, leaf) should prevent cycle")
	}
	if !idx.CanNest("leaf", "other") {
		t.Fatal("CanNest(leaf, other) should succeed")
	}
}

func TestPlanFolderDelete(t *testing.T) {
	items := []core.Item{
		{ID: "only-a", Folders: []string{"a"}},
		{ID: "a-and-b", Folders: []string{"a", "b"}},
		{ID: "outside", Folders: []string{"c"}},
	}
	plan := PlanFolderDelete(items, []string{"a"})
	if !slices.Equal(plan.TrashIDs, []string{"only-a"}) {
		t.Fatalf("TrashIDs = %v, want [only-a]", plan.TrashIDs)
	}
	if !slices.Equal(plan.UnlinkIDs, []string{"a-and-b"}) {
		t.Fatalf("UnlinkIDs = %v, want [a-and-b]", plan.UnlinkIDs)
	}
}

func TestFiltersAndBuildQueryString(t *testing.T) {
	var f Filters
	f.SetSingleValue(FilterType, "image")
	f.SetSingleValue(FilterColor, "#FF0000")
	f.SetRating(4, false)
	f.SetPresence("note", "has")

	q := BuildQueryString("tag:concept art", "sunset", f)
	if q != `sunset tag:"concept art" type:image color:#FF0000 rating:4 has:note` {
		t.Fatalf("BuildQueryString = %q", q)
	}
	if !HasActiveFilters(f) {
		t.Fatal("HasActiveFilters should be true")
	}
	vis := VisibleFilterCriteria(DefaultPinnedFilterCriteria, f)
	if !slices.Contains(vis, FilterRating) || !slices.Contains(vis, FilterNotes) {
		t.Fatalf("unpinned active criteria missing from visible: %v", vis)
	}
}

func TestApplyVariantGroupingAndPageCache(t *testing.T) {
	items := []core.Item{
		{ID: "p1", Size: 100, Variants: []string{"v1"}},
		{ID: "v1", VariantOf: "p1", Size: 50},
		{ID: "p2", Size: 200},
	}
	collapsed, size := ApplyVariantGrouping(items, nil, "stacked")
	if len(collapsed) != 2 || size != 300 {
		t.Fatalf("collapsed = %d size=%d, want 2 / 300", len(collapsed), size)
	}
	expanded, size := ApplyVariantGrouping(items, map[string]bool{"p1": true}, "stacked")
	if len(expanded) != 3 || size != 350 {
		t.Fatalf("expanded = %d size=%d, want 3 / 350", len(expanded), size)
	}

	pc := NewPageCache()
	pc.Reset(false)
	longItems := make([]core.Item, WorkspacePageSize*2)
	for i := range longItems {
		longItems[i] = core.Item{ID: string(rune('a' + i%26))}
	}
	cards := []core.Item{{ID: longItems[WorkspacePageSize].ID, FilePath: "/tmp/file.png"}}
	pc.StorePage(1, longItems, cards)
	if !pc.HasPage(1) {
		t.Fatal("expected page 1 to be cached")
	}
	if longItems[WorkspacePageSize].FilePath != "/tmp/file.png" {
		t.Fatal("expected StorePage to hydrate page 1 card")
	}
}

func TestHistoryStack(t *testing.T) {
	h := NewHistoryStack()
	h.Record(HistoryEntry{Nav: "all"})
	h.Record(HistoryEntry{Nav: "folder", FolderID: "f1"})
	if !h.CanBack() || h.CanForward() {
		t.Fatal("unexpected history state")
	}
	e, ok := h.Step(-1)
	if !ok || e.Nav != "all" {
		t.Fatalf("Step(-1) = %+v ok=%v", e, ok)
	}
	if !h.CanForward() {
		t.Fatal("expected CanForward after Step(-1)")
	}
}

func TestLibraryOrderFilterAndReorder(t *testing.T) {
	recent := []core.LibraryRef{
		{ID: "b", Path: "/tmp/Blue.library"},
		{ID: "lib", Path: "/tmp/Alpha.library", Name: "Alpha"},
		{ID: "c", Path: "/tmp/Charcoal.library"},
	}
	active := &core.LibraryInfo{ID: "lib", Path: "/tmp/Alpha.library", Name: "Alpha"}

	ordered, ids := OrderLibraryRefs(recent, active, []string{"c", "b", "lib"})
	if got := strings.Join(ids, ","); got != "c,b,lib" {
		t.Fatalf("OrderLibraryRefs = %q, want c,b,lib", got)
	}

	recentUpdated := append(slices.Clone(recent), core.LibraryRef{ID: "d", Path: "/tmp/Delta.library"})
	ordered2, ids2 := OrderLibraryRefs(recentUpdated, &core.LibraryInfo{ID: "c", Path: "/tmp/Charcoal.library"}, ids)
	if got := strings.Join(ids2, ","); got != "c,b,lib,d" || ordered2[0].ID != "c" {
		t.Fatalf("OrderLibraryRefs after active switch + new lib = %q, want c,b,lib,d", got)
	}

	filtered := FilterLibraryRefs(ordered, "lib", "blue")
	if len(filtered) != 2 || filtered[0].ID != "b" || filtered[1].ID != "lib" {
		t.Fatalf("FilterLibraryRefs = %+v, want b then active lib", filtered)
	}

	movedDown := ReorderLibraryIDs(ids, []int{0}, 3)
	if got := strings.Join(movedDown, ","); got != "b,lib,c" {
		t.Fatalf("ReorderLibraryIDs(0 -> 3) = %q, want b,lib,c", got)
	}

	movedUp := ReorderLibraryIDs(movedDown, []int{2}, 0)
	if got := strings.Join(movedUp, ","); got != "c,b,lib" {
		t.Fatalf("ReorderLibraryIDs(2 -> 0) = %q, want c,b,lib", got)
	}
}

func TestApplyVariantGroupingInPlaceAndExpanded(t *testing.T) {
	items := []core.Item{
		{ID: "p1", Size: 100, Variants: []string{"c1"}},
		{ID: "c1", Size: 50, VariantOf: "p1"},
		{ID: "u1", Size: 200},
	}
	nonMut, nonMutSize := ApplyVariantGrouping(items, nil, "stacked")
	if len(nonMut) != 2 || nonMutSize != 300 || items[1].ID != "c1" || items[2].ID != "u1" {
		t.Fatalf("ApplyVariantGrouping mutated input or returned wrong result: %+v / %+v", nonMut, items)
	}
	grouped, totalSize := applyVariantGrouping(items, nil, "stacked", true)
	if len(grouped) != 2 || totalSize != 300 || grouped[0].ID != "p1" || grouped[1].ID != "u1" {
		t.Fatalf("collapsed grouping = %+v total=%d", grouped, totalSize)
	}
	if &grouped[0] != &items[0] {
		t.Fatalf("expected collapsed grouping to compact in place")
	}

	items2 := []core.Item{
		{ID: "p1", Size: 100, Variants: []string{"c1"}},
		{ID: "c1", Size: 50, VariantOf: "p1"},
		{ID: "u1", Size: 200},
	}
	expanded, expSize := ApplyVariantGrouping(items2, map[string]bool{"p1": true}, "stacked")
	if len(expanded) != 3 || expSize != 350 || expanded[0].ID != "p1" || expanded[1].ID != "c1" || expanded[2].ID != "u1" {
		t.Fatalf("expanded grouping = %+v total=%d", expanded, expSize)
	}
}
