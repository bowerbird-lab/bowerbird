package nsapp

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"testing"
	"time"

	"bowerbird/core"
	"bowerbird/pkg/applogic"

	"github.com/owocc/bowerbird/shared/uikit"
)

func seedScaleLibraryFast(t *testing.T, libPath string, count int) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(libPath, "index.db"))
	if err != nil {
		t.Fatalf("open index.db: %v", err)
	}
	defer db.Close()

	_, _ = db.Exec(`PRAGMA synchronous = OFF`)
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	stmt, err := tx.Prepare(`INSERT INTO items (
		id, hex, name, extension, filename, size, mime_type, width, height,
		has_thumbnail, tags, rating, created_at, imported_at, dominant_color
	) VALUES (?, ?, ?, 'jpg', ?, ?, 'image/jpeg', ?, ?, 1, ?, ?, ?, ?, '#336699')`)
	if err != nil {
		_ = tx.Rollback()
		t.Fatalf("prepare: %v", err)
	}
	widths := [4]int{1920, 1080, 2400, 1280}
	heights := [4]int{1080, 1920, 1600, 1280}
	for i := range count {
		id := fmt.Sprintf("sc-%07d", i)
		hex := fmt.Sprintf("%08x", i+1)
		name := fmt.Sprintf("Scale Asset %07d", i)
		filename := fmt.Sprintf("scale_%07d.jpg", i)
		size := int64(5_242_880)
		tags := ""
		if i%4 == 0 {
			tags = "design,reference"
		}
		ts := int64(1700000000 + i)
		if _, err := stmt.Exec(id, hex, name, filename, size, widths[i&3], heights[i&3], tags, i%6, ts, ts); err != nil {
			_ = stmt.Close()
			_ = tx.Rollback()
			t.Fatalf("insert %d: %v", i, err)
		}
	}
	_ = stmt.Close()
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	_, _ = db.Exec(`PRAGMA synchronous = NORMAL`)
	_, _ = db.Exec(`PRAGMA optimize`)
}

func TestProcessMetricsReportNonZeroMemoryOnDarwinOrLinux(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("RSS metrics require darwin or linux")
	}
	rss, hwm := readProcessMemory()
	if rss == 0 {
		t.Fatalf("expected non-zero RSS on %s, got rss=%d hwm=%d", runtime.GOOS, rss, hwm)
	}
	if hwm < rss {
		t.Fatalf("expected hwm (%d) >= rss (%d)", hwm, rss)
	}
	t.Logf("process memory (%s): rss=%.2f MiB hwm=%.2f MiB",
		runtime.GOOS, float64(rss)/(1<<20), float64(hwm)/(1<<20))
}

func TestLargeLibrary40kWorkspaceMemoryBounds(t *testing.T) {
	_, _, host, app, _, libB := setupMultiWindowTestHost(t)
	seedScaleLibraryFast(t, libB.Path, 40000)

	measureHeap := func() uint64 {
		runtime.GC()
		debug.FreeOSMemory()
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		return ms.HeapAlloc
	}

	baseline := measureHeap()
	var winKey string
	var ws *Workspace
	openStart := time.Now()
	app.Post(func() {
		host.OpenNewMainWindow(libB.Path)
		host.mu.RLock()
		winKey = host.activeWSKey
		ws = host.workspaces[winKey]
		host.mu.RUnlock()
	})
	app.Settle()
	openElapsed := time.Since(openStart)

	if ws == nil || ws.ItemCount() != 40000 {
		t.Fatalf("expected 40000 items in workspace, got ws=%v count=%d", ws != nil, ws.ItemCount())
	}

	midID := ws.ItemIDAt(20000)
	if midID == "" {
		t.Fatal("expected non-empty midpoint ID")
	}
	if idx := ws.ItemIndexOf(midID); idx != 20000 {
		t.Fatalf("ItemIndexOf(%q)=%d want 20000", midID, idx)
	}

	app.Post(func() {
		ws.SelectItem(midID, false)
		ws.OpenPreview(midID)
	})
	app.Settle()
	if !ws.previewOpen.GetUntracked() {
		t.Fatal("expected preview open for midpoint item")
	}

	app.Post(func() {
		ws.ClosePreview()
	})
	app.Settle()

	bgDone := make(chan struct{})
	go func() {
		defer close(bgDone)
		ws.TrimIdleCaches(48)
		ws.ClearEphemeralCaches()
	}()
	<-bgDone

	loadedHeap := measureHeap()
	var delta uint64
	if loadedHeap > baseline {
		delta = loadedHeap - baseline
	}
	t.Logf("40k full workspace open+select+preview+trim: openElapsed=%s heapDelta=%.2f MiB (baseline=%.2f MiB loaded=%.2f MiB)",
		openElapsed, float64(delta)/(1<<20), float64(baseline)/(1<<20), float64(loadedHeap)/(1<<20))
	if delta > 20<<20 {
		t.Fatalf("40k workspace heap delta %.2f MiB exceeded 20 MiB budget", float64(delta)/(1<<20))
	}

	app.Post(func() {
		host.CloseWindow(winKey)
	})
	app.Settle()
}

func TestLargeLibrary200kStoreAndLayoutPipelineMemory(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping 200k pipeline test in short mode")
	}
	dataDir := t.TempDir()
	mgr := core.NewLibraryManager()
	t.Cleanup(func() { _ = mgr.CloseLibrary() })
	svc := core.NewService(mgr)
	core.AttachManager(svc, mgr)

	lib, err := mgr.CreateLibrary(filepath.Join(dataDir, "libs"), "Mega200k")
	if err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	seedScaleLibraryFast(t, lib.Path, 200000)

	if _, err := mgr.OpenLibrary(lib.Path); err != nil {
		t.Fatalf("OpenLibrary: %v", err)
	}

	runtime.GC()
	debug.FreeOSMemory()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	start := time.Now()
	st, total, totalSize, _, err := applogic.FetchWorkspaceStore(svc, applogic.WorkspaceRequest{
		Context: context.Background(),
		Sort:    "desc",
	})
	fetchElapsed := time.Since(start)
	if err != nil {
		t.Fatalf("FetchWorkspaceStore: %v", err)
	}
	if total != 200000 || st.Len() != 200000 {
		t.Fatalf("store len=%d total=%d want 200000", st.Len(), total)
	}

	ratios := make([]float32, st.Len())
	for i := range st.Len() {
		w, h := st.DimsAt(i)
		ratios[i] = uikit.ItemAspectRatio(w, h)
	}
	var plan uikit.GalleryPlan
	uikit.BuildJustifiedPlanInto(&plan, ratios, 1440, 190, 8, false, 0)
	if plan.SlotCount() != 200000 {
		t.Fatalf("plan SlotCount=%d want 200000", plan.SlotCount())
	}

	pages := applogic.NewPageCache()
	pages.Reset(true)
	for step := range 8 {
		page := step * 200
		ids := st.PageIDs(page)
		if len(ids) == 0 {
			continue
		}
		hydrated, err := svc.GetWorkspaceCards(ids)
		if err != nil {
			t.Fatalf("GetWorkspaceCards page %d: %v", page, err)
		}
		pages.StorePageInStore(page, st, hydrated)
	}
	if pages.HasPage(0) {
		t.Fatal("expected earliest page 0 to be evicted after 8 page loads with WorkspacePageLimit=6")
	}

	st.TrimEphemeral()
	mgr.ShrinkDBMemory()
	runtime.GC()
	debug.FreeOSMemory()
	var after runtime.MemStats
	runtime.ReadMemStats(&after)

	var delta uint64
	if after.HeapAlloc > before.HeapAlloc {
		delta = after.HeapAlloc - before.HeapAlloc
	}
	t.Logf("200k (~1 TB logical) store+justifiedPlan+8 hydrated pages: fetch=%s totalSize=%.2f GiB heapDelta=%.2f MiB",
		fetchElapsed, float64(totalSize)/(1<<30), float64(delta)/(1<<20))

	if delta > 25<<20 {
		t.Fatalf("200k end-to-end store+layout heap delta %.2f MiB exceeded 25 MiB budget", float64(delta)/(1<<20))
	}
	runtime.KeepAlive(st)
	runtime.KeepAlive(&plan)
	runtime.KeepAlive(ratios)
}
