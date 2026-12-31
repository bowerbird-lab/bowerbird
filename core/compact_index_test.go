package core

import (
	"context"
	"database/sql"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
	"time"
)

func seedCompactScaleLibrary(tb testing.TB, count int) *LibraryManager {
	tb.Helper()
	mgr := diskWorkspaceSeed(tb, 0)
	mgr.mu.RLock()
	db := mgr.db
	mgr.mu.RUnlock()

	_, _ = db.Exec(`PRAGMA synchronous = OFF`)
	tx, err := db.Begin()
	if err != nil {
		tb.Fatalf("begin tx: %v", err)
	}
	stmt, err := tx.Prepare(`INSERT INTO items (
		id, hex, name, extension, filename, size, mime_type, width, height,
		has_thumbnail, tags, rating, created_at, imported_at, dominant_color
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?, ?)`)
	if err != nil {
		_ = tx.Rollback()
		tb.Fatalf("prepare: %v", err)
	}
	exts := [4]string{"jpg", "png", "webp", "mp4"}
	mimes := [4]string{"image/jpeg", "image/png", "image/webp", "video/mp4"}
	colors := [6]string{"#EF4444", "#3B82F6", "#22C55E", "#F59E0B", "#8B5CF6", "#14B8A6"}
	widths := [4]int{1920, 1080, 2400, 1280}
	heights := [4]int{1080, 1920, 1600, 1280}

	for i := range count {
		id := fmt.Sprintf("it-%07d", i)
		hex := fmt.Sprintf("%08x", i+1)
		name := fmt.Sprintf("Asset %07d", i)
		ext := exts[i&3]
		mime := mimes[i&3]
		filename := fmt.Sprintf("asset_%07d.%s", i, ext)
		size := int64(5_000_000 + (i%1024)*1024)
		tags := ""
		if i%3 == 0 {
			tags = "art,concept"
		}
		rating := i % 6
		ts := int64(1700000000 + i)
		if _, err := stmt.Exec(
			id, hex, name, ext, filename, size, mime,
			widths[i&3], heights[i&3], tags, rating, ts, ts, colors[i%len(colors)],
		); err != nil {
			_ = stmt.Close()
			_ = tx.Rollback()
			tb.Fatalf("insert %d: %v", i, err)
		}
	}
	_ = stmt.Close()
	if err := tx.Commit(); err != nil {
		tb.Fatalf("commit: %v", err)
	}
	_, _ = db.Exec(`PRAGMA synchronous = NORMAL`)
	_, _ = db.Exec(`PRAGMA optimize`)
	return mgr
}

func TestCompactWorkspaceIndexMatchesFullWorkspaceIndex(t *testing.T) {
	mgr := diskWorkspaceSeed(t, 24)
	mgr.mu.RLock()
	db := mgr.db
	mgr.mu.RUnlock()

	if _, err := db.Exec(`UPDATE items SET variants_json = '["item-000002","item-000003"]' WHERE id = 'item-000001'`); err != nil {
		t.Fatalf("set cover variants: %v", err)
	}
	if _, err := db.Exec(`UPDATE items SET variant_of = 'item-000001' WHERE id IN ('item-000002','item-000003')`); err != nil {
		t.Fatalf("set variant_of: %v", err)
	}
	if _, err := db.Exec(`UPDATE items SET link_type = ?, source_library_id = 'src-lib', source_library_name = 'SourceLib' WHERE id = 'item-000004'`, LinkTypeLibrary); err != nil {
		t.Fatalf("set link: %v", err)
	}
	if _, err := db.Exec(`UPDATE items SET in_trash = 1, trashed_at = 1700009999 WHERE id IN ('item-000020','item-000021')`); err != nil {
		t.Fatalf("set trash: %v", err)
	}

	cases := []struct {
		name    string
		query   string
		sort    string
		scope   []string
		unrated bool
		trash   bool
	}{
		{name: "all_desc", sort: "desc"},
		{name: "all_asc", sort: "asc"},
		{name: "all_name_asc", sort: "name_asc"},
		{name: "all_name_desc", sort: "name_desc"},
		{name: "unrated", sort: "desc", unrated: true},
		{name: "folder_f1", sort: "desc", scope: []string{"f1"}},
		{name: "tagged_query", query: "tag:reference", sort: "desc"},
		{name: "trash_desc", sort: "desc", trash: true},
		{name: "trash_asc", sort: "asc", trash: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spec, _ := ParseQuery(tc.query)
			full, err := mgr.WorkspaceIndex(spec, tc.sort, tc.scope, tc.unrated, tc.trash)
			if err != nil {
				t.Fatalf("WorkspaceIndex: %v", err)
			}
			compact, err := mgr.WorkspaceCompactIndex(spec, tc.sort, tc.scope, tc.unrated, tc.trash)
			if err != nil {
				t.Fatalf("WorkspaceCompactIndex: %v", err)
			}
			if compact.Len() != len(full.Items) {
				t.Fatalf("len=%d want %d", compact.Len(), len(full.Items))
			}
			if compact.TotalSize() != full.TotalSize {
				t.Fatalf("totalSize=%d want %d", compact.TotalSize(), full.TotalSize)
			}
			for i, want := range full.Items {
				if got := compact.IDAt(i); got != want.ID {
					t.Fatalf("idx %d id=%q want %q", i, got, want.ID)
				}
				w, h := compact.DimsAt(i)
				if w != want.Width || h != want.Height {
					t.Fatalf("idx %d dims=%dx%d want %dx%d", i, w, h, want.Width, want.Height)
				}
				if got := compact.SizeAt(i); got != want.Size {
					t.Fatalf("idx %d size=%d want %d", i, got, want.Size)
				}
				if got := compact.HasThumbnailAt(i); got != want.HasThumbnail {
					t.Fatalf("idx %d hasThumb=%v want %v", i, got, want.HasThumbnail)
				}
				if got := compact.RatingAt(i); got != want.Rating {
					t.Fatalf("idx %d rating=%d want %d", i, got, want.Rating)
				}
				if got := strings.ToUpper(compact.DominantColorHexAt(i)); got != strings.ToUpper(want.DominantColor) {
					t.Fatalf("idx %d dom=%q want %q", i, got, want.DominantColor)
				}
				if got := compact.IndexOf(want.ID); got != i {
					t.Fatalf("IndexOf(%q)=%d want %d", want.ID, got, i)
				}
				stub := compact.SummaryItemAt(i)
				if stub.Extension != want.Extension || stub.MimeType != want.MimeType || stub.IsLinked != want.IsLinked || stub.SourceLibraryName != want.SourceLibraryName {
					t.Fatalf("idx %d stub mismatch got=%+v want=%+v", i, stub, want)
				}
			}
			compact.TrimHashIndex()
			if compact.Len() > 0 && compact.IndexOf(full.Items[0].ID) != 0 {
				t.Fatalf("IndexOf failed after TrimHashIndex")
			}
		})
	}

	collapsed, err := mgr.WorkspaceCompactIndex(QuerySpec{}, "desc", nil, false, false)
	if err != nil {
		t.Fatalf("WorkspaceCompactIndex: %v", err)
	}
	before := collapsed.Len()
	collapsed.ApplyVariantGrouping(nil, "")
	if collapsed.Len() != before-2 {
		t.Fatalf("collapsed variant len=%d want %d", collapsed.Len(), before-2)
	}
	if collapsed.IndexOf("item-000002") != -1 || collapsed.IndexOf("item-000003") != -1 {
		t.Fatalf("expected variant children hidden when collapsed")
	}

	expanded, err := mgr.WorkspaceCompactIndex(QuerySpec{}, "desc", nil, false, false)
	if err != nil {
		t.Fatalf("WorkspaceCompactIndex: %v", err)
	}
	expanded.ApplyVariantGrouping(map[string]bool{"item-000001": true}, "")
	coverIdx := expanded.IndexOf("item-000001")
	if coverIdx < 0 || coverIdx+2 >= expanded.Len() {
		t.Fatalf("unexpected coverIdx=%d len=%d", coverIdx, expanded.Len())
	}
	if expanded.IDAt(coverIdx+1) != "item-000002" || expanded.IDAt(coverIdx+2) != "item-000003" {
		t.Fatalf("expanded variants not placed after cover: %q, %q", expanded.IDAt(coverIdx+1), expanded.IDAt(coverIdx+2))
	}
}

func explainPlanLines(t *testing.T, db *sql.DB, query string, args ...any) []string {
	t.Helper()
	rows, err := db.Query("EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		t.Fatalf("explain failed: %v", err)
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatalf("scan explain: %v", err)
		}
		lines = append(lines, detail)
	}
	return lines
}

func TestCompactWorkspaceIndexUsesCoveringIndex(t *testing.T) {
	mgr := diskWorkspaceSeed(t, 200)
	mgr.mu.RLock()
	db := mgr.db
	mgr.mu.RUnlock()

	cols := "i.id, i.width, i.height, i.size, i.has_thumbnail, COALESCE(i.dominant_color,''), i.extension, i.mime_type, COALESCE(i.rating,0), COALESCE(i.variant_of,''), COALESCE(i.variants_json,''), COALESCE(i.link_type,'')"
	for _, sortOrder := range []string{"desc", "asc"} {
		sqlStr := "SELECT " + cols + " FROM items i WHERE COALESCE(i.in_trash,0)=0 ORDER BY " + diskItemOrder(sortOrder, false)
		plan := strings.Join(explainPlanLines(t, db, sqlStr), " | ")
		if !strings.Contains(plan, "COVERING INDEX idx_items_workspace_cover") {
			t.Fatalf("sort=%s expected COVERING INDEX idx_items_workspace_cover, got: %s", sortOrder, plan)
		}
		if strings.Contains(plan, "TEMP B-TREE") {
			t.Fatalf("sort=%s unexpected TEMP B-TREE in plan: %s", sortOrder, plan)
		}
	}

	statsPlan := strings.Join(explainPlanLines(t, db, "SELECT COUNT(*), COALESCE(SUM(size), 0) FROM items WHERE COALESCE(in_trash,0)=0"), " | ")
	if !strings.Contains(statsPlan, "COVERING INDEX") {
		t.Fatalf("expected COVERING INDEX for stats count/sum, got: %s", statsPlan)
	}
	taggedPlan := strings.Join(explainPlanLines(t, db, "SELECT COUNT(*) FROM items WHERE COALESCE(in_trash,0)=0 AND tags != ''"), " | ")
	if !strings.Contains(taggedPlan, "COVERING INDEX idx_items_active_tags") {
		t.Fatalf("expected COVERING INDEX idx_items_active_tags, got: %s", taggedPlan)
	}
}

func TestImportAndRescanKeepFullCacheUnloaded(t *testing.T) {
	base := t.TempDir()
	mgr := NewLibraryManager()
	t.Cleanup(func() {
		_ = mgr.CloseLibrary()
		if mgr.mobileServer != nil {
			_ = mgr.mobileServer.Stop()
		}
	})
	if _, err := mgr.CreateLibrary(base, "NoCacheLib"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	imgPath := filepath.Join(t.TempDir(), "sample.png")
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			img.SetRGBA(x, y, color.RGBA{R: 60, G: 120, B: 200, A: 255})
		}
	}
	f, err := os.Create(imgPath)
	if err != nil {
		t.Fatalf("create sample png: %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatalf("encode sample png: %v", err)
	}
	_ = f.Close()

	if _, err := mgr.ImportFiles([]string{imgPath}); err != nil {
		t.Fatalf("ImportFiles: %v", err)
	}
	mgr.cacheMu.RLock()
	loadedAfterImport := mgr.cacheLoaded
	mgr.cacheMu.RUnlock()
	if loadedAfterImport {
		t.Fatalf("expected cacheLoaded=false after ImportFiles")
	}

	if _, err := mgr.RescanLibrary(); err != nil {
		t.Fatalf("RescanLibrary: %v", err)
	}
	mgr.cacheMu.RLock()
	loadedAfterRescan := mgr.cacheLoaded
	mgr.cacheMu.RUnlock()
	if loadedAfterRescan {
		t.Fatalf("expected cacheLoaded=false after RescanLibrary")
	}
}

func TestSearchQuickItemsLimitsAndRanksPrefixMatches(t *testing.T) {
	mgr := diskWorkspaceSeed(t, 60)
	mgr.mu.RLock()
	db := mgr.db
	mgr.mu.RUnlock()
	_, _ = db.Exec(`UPDATE items SET name = 'Hero Banner' WHERE id = 'item-000005'`)
	_, _ = db.Exec(`UPDATE items SET name = 'Super Hero Poster' WHERE id = 'item-000006'`)

	res, err := mgr.SearchQuickItems("hero", nil, false, 10)
	if err != nil {
		t.Fatalf("SearchQuickItems: %v", err)
	}
	if len(res) != 2 {
		t.Fatalf("len=%d want 2", len(res))
	}
	if res[0].ID != "item-000005" {
		t.Fatalf("expected prefix match first, got %q", res[0].ID)
	}

	capped, err := mgr.SearchQuickItems("item", nil, false, 5)
	if err != nil {
		t.Fatalf("SearchQuickItems capped: %v", err)
	}
	if len(capped) != 5 {
		t.Fatalf("capped len=%d want 5", len(capped))
	}
	mgr.cacheMu.RLock()
	loaded := mgr.cacheLoaded
	mgr.cacheMu.RUnlock()
	if loaded {
		t.Fatalf("SearchQuickItems should not load full item cache")
	}
}

func TestCompactWorkspaceIndexScaleMemoryAndSpeed(t *testing.T) {
	count := 200000
	if testing.Short() {
		count = 40000
	}
	mgr := seedCompactScaleLibrary(t, count)

	runtime.GC()
	debug.FreeOSMemory()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	start := time.Now()
	idx, err := mgr.WorkspaceCompactIndexContext(context.Background(), QuerySpec{}, "desc", nil, false, false)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("WorkspaceCompactIndexContext(%d): %v", count, err)
	}
	if idx.Len() != count {
		t.Fatalf("len=%d want %d", idx.Len(), count)
	}

	runtime.GC()
	debug.FreeOSMemory()
	var after runtime.MemStats
	runtime.ReadMemStats(&after)

	var delta uint64
	if after.HeapAlloc > before.HeapAlloc {
		delta = after.HeapAlloc - before.HeapAlloc
	}
	t.Logf("compact index (%d items): elapsed=%s heapDelta=%.2f MiB totalSize=%.2f GiB",
		count, elapsed, float64(delta)/(1<<20), float64(idx.TotalSize())/(1<<30))

	maxHeapBytes := uint64(20 << 20)
	if count <= 40000 {
		maxHeapBytes = 6 << 20
	}
	if delta > maxHeapBytes {
		t.Fatalf("compact index heap delta %.2f MiB exceeded budget %.2f MiB",
			float64(delta)/(1<<20), float64(maxHeapBytes)/(1<<20))
	}

	if got := idx.IndexOf(idx.IDAt(count / 2)); got != count/2 {
		t.Fatalf("IndexOf midpoint = %d, want %d", got, count/2)
	}
	idx.TrimHashIndex()
	runtime.KeepAlive(idx)
}

func BenchmarkCompactWorkspaceIndex200k(b *testing.B) {
	mgr := seedCompactScaleLibrary(b, 200000)
	b.ResetTimer()
	b.ReportAllocs()
	for range b.N {
		idx, err := mgr.WorkspaceCompactIndexContext(context.Background(), QuerySpec{}, "desc", nil, false, false)
		if err != nil {
			b.Fatal(err)
		}
		if idx.Len() != 200000 {
			b.Fatalf("len=%d", idx.Len())
		}
	}
}
