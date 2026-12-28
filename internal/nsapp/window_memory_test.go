package nsapp

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"testing"
	"time"
	"weak"

	"bowerbird/core"
	"bowerbird/pkg/gallery"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
	_ "modernc.org/sqlite"
)

func seedTestLibraryItems(t *testing.T, libPath string, count int) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(libPath, "index.db"))
	if err != nil {
		t.Fatalf("open index.db: %v", err)
	}
	defer db.Close()

	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	stmt, err := tx.Prepare(`INSERT INTO items (id, hex, name, extension, filename, size, mime_type, width, height, has_thumbnail, tags, created_at, imported_at, note, prompt, dominant_color) VALUES (?, ?, ?, 'jpg', ?, 123456, 'image/jpeg', 1920, 1080, 1, 'art,concept,landscape', ?, ?, ?, ?, '#336699')`)
	if err != nil {
		_ = tx.Rollback()
		t.Fatalf("prepare insert: %v", err)
	}
	for i := range count {
		id := fmt.Sprintf("item-%06d", i)
		hex := fmt.Sprintf("%08x", i+1)
		name := fmt.Sprintf("Gallery Asset %06d", i)
		filename := fmt.Sprintf("asset_%06d.jpg", i)
		ts := int64(1700000000 + i)
		note := fmt.Sprintf("Note content for asset %06d", i)
		prompt := fmt.Sprintf("prompt text for asset %06d wide shot", i)
		if _, err := stmt.Exec(id, hex, name, filename, ts, ts, note, prompt); err != nil {
			_ = stmt.Close()
			_ = tx.Rollback()
			t.Fatalf("insert item %d: %v", i, err)
		}
	}
	_ = stmt.Close()
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit tx: %v", err)
	}
}

func setupMultiWindowTestHost(t *testing.T) (*core.LibraryManager, *core.Service, *Host, *nsgotest.App, *core.LibraryInfo, *core.LibraryInfo) {
	t.Helper()
	if nsgotest.Target() != "" {
		t.Skip("uses headless window model")
	}
	dataDir := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", dataDir)
	t.Setenv("BOWERBIRD_API_PORT", "0")
	t.Setenv("HOME", dataDir)

	mgr := core.NewLibraryManager()
	t.Cleanup(func() {
		_ = mgr.CloseLibrary()
	})
	svc := core.NewService(mgr)
	core.AttachManager(svc, mgr)

	libRoot := filepath.Join(dataDir, "libs")
	libA, err := mgr.CreateLibrary(libRoot, "SmallLib")
	if err != nil {
		t.Fatalf("CreateLibrary SmallLib: %v", err)
	}
	libB, err := mgr.CreateLibrary(libRoot, "LargeLib")
	if err != nil {
		t.Fatalf("CreateLibrary LargeLib: %v", err)
	}
	if _, err := mgr.OpenLibrary(libA.Path); err != nil {
		t.Fatalf("OpenLibrary SmallLib: %v", err)
	}
	mgr.Pool().RegisterInitial(mgr)

	var host *Host
	app := nsgotest.StartApp(
		t,
		func(cx *nsgocore.Scope) {
			host = newHostBase(mgr, svc, dataDir, HostAssets{}, true)
			host.app = cx
			host.engineGID.Store(currentGID())
			host.BindScope(cx)
			core.AttachHost(svc, host)
			host.OpenMainWindow()
		},
		nsgotest.Size(1280, 800),
		nsgotest.Environment(nsgocore.Environment{
			OS:    nsgocore.OSMacOS,
			Idiom: nsgocore.IdiomDesktop,
		}),
	)
	return mgr, svc, host, app, libA, libB
}

func TestSecondaryWindowCloseCleansHostAndReclaimsMemory(t *testing.T) {
	mgr, _, host, app, _, libB := setupMultiWindowTestHost(t)
	seedTestLibraryItems(t, libB.Path, 8000)

	measureHeap := func() uint64 {
		runtime.GC()
		debug.FreeOSMemory()
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		return ms.HeapAlloc
	}

	baseline := measureHeap()
	var peakHeap uint64
	weakWS := make([]weak.Pointer[Workspace], 0, 5)
	weakWin := make([]weak.Pointer[desktop.Window], 0, 5)

	openAndClose := func(i int) (weak.Pointer[Workspace], weak.Pointer[desktop.Window]) {
		var winKey string
		var ws *Workspace
		var win *desktop.Window
		app.Post(func() {
			host.OpenNewMainWindow(libB.Path)
			host.mu.RLock()
			winKey = host.activeWSKey
			ws = host.workspaces[winKey]
			win = host.keyedWins[winKey]
			host.mu.RUnlock()
		})
		app.Settle()

		if winKey == "" || winKey == "main" {
			t.Fatalf("iter %d expected secondary winKey, got %q", i, winKey)
		}
		if ws == nil || win == nil {
			t.Fatalf("iter %d expected secondary workspace and window", i)
		}
		wpWS := weak.Make(ws)
		wpWin := weak.Make(win)
		if got := len(ws.items.Get()); got != 8000 {
			t.Fatalf("iter %d secondary workspace items = %d, want 8000", i, got)
		}
		if got := mgr.Pool().RefCount(libB.Path); got != 1 {
			t.Fatalf("iter %d pool refcount for libB = %d, want 1", i, got)
		}
		if i == 0 {
			peakHeap = measureHeap()
		}

		app.Post(func() {
			host.CloseWindow(winKey)
		})
		app.Settle()

		host.mu.RLock()
		_, hasWin := host.keyedWins[winKey]
		_, hasScope := host.winScopes[winKey]
		_, hasWS := host.workspaces[winKey]
		activeKey := host.activeWSKey
		host.mu.RUnlock()

		if hasWin || hasScope || hasWS {
			t.Fatalf("iter %d window %q still retained in host maps (win=%v scope=%v ws=%v)", i, winKey, hasWin, hasScope, hasWS)
		}
		if activeKey != "main" {
			t.Fatalf("iter %d activeWSKey = %q, want main", i, activeKey)
		}
		if !ws.isDisposed() {
			t.Fatalf("iter %d closed workspace was not disposed", i)
		}
		if got := len(ws.items.Get()); got != 0 {
			t.Fatalf("iter %d closed workspace still holds %d items", i, got)
		}
		if got := mgr.Pool().RefCount(libB.Path); got != 0 {
			t.Fatalf("iter %d pool refcount for libB after close = %d, want 0", i, got)
		}
		return wpWS, wpWin
	}

	for i := range 5 {
		wpWS, wpWin := openAndClose(i)
		weakWS = append(weakWS, wpWS)
		weakWin = append(weakWin, wpWin)
	}

	after := measureHeap()
	runtime.GC()
	runtime.GC()
	for i, wp := range weakWS {
		if wp.Value() != nil {
			t.Fatalf("iter %d closed Workspace is still reachable after GC", i)
		}
	}
	for i, wp := range weakWin {
		if wp.Value() != nil {
			t.Fatalf("iter %d closed desktop.Window is still reachable after GC", i)
		}
	}
	t.Logf("memory (8k items x5): baseline=%.2f MiB peak=%.2f MiB after=%.2f MiB",
		float64(baseline)/(1<<20), float64(peakHeap)/(1<<20), float64(after)/(1<<20))
	if peakHeap <= baseline {
		t.Fatalf("expected open 8k secondary window heap (%d) > baseline (%d)", peakHeap, baseline)
	}
	openDelta := peakHeap - baseline
	retained := uint64(0)
	if after > baseline {
		retained = after - baseline
	}
	if retained > openDelta/2 && retained > 8<<20 {
		t.Fatalf("repeated secondary window open/close retained too much heap: baseline=%d peak=%d after=%d retained=%d openDelta=%d",
			baseline, peakHeap, after, retained, openDelta)
	}
}

func TestOpenNewMainWindowEmptyPathAcquiresActiveLibraryRef(t *testing.T) {
	mgr, svc, host, app, _, libB := setupMultiWindowTestHost(t)

	app.Post(func() {
		if _, err := svc.OpenLibrary(libB.Path); err != nil {
			t.Fatalf("main svc OpenLibrary libB: %v", err)
		}
	})
	app.Settle()
	if got := mgr.Pool().RefCount(libB.Path); got != 1 {
		t.Fatalf("RefCount(libB) before new window = %d, want 1", got)
	}

	var winKey string
	app.Post(func() {
		host.OpenNewMainWindow("")
		host.mu.RLock()
		winKey = host.activeWSKey
		host.mu.RUnlock()
	})
	app.Settle()

	if got := mgr.Pool().RefCount(libB.Path); got != 2 {
		t.Fatalf("RefCount(libB) with empty-path new window = %d, want 2", got)
	}

	app.Post(func() {
		host.CloseWindow(winKey)
	})
	app.Settle()
	if got := mgr.Pool().RefCount(libB.Path); got != 1 {
		t.Fatalf("RefCount(libB) after closing new window = %d, want 1", got)
	}
}

func TestSecondaryWindowOpenDoesNotForceUnrelatedMainWindowRefresh(t *testing.T) {
	_, _, host, app, _, libB := setupMultiWindowTestHost(t)

	host.mu.RLock()
	mainWS := host.mainWS
	host.mu.RUnlock()
	if mainWS == nil {
		t.Fatalf("expected mainWS to be initialized")
	}
	beforeSeq := mainWS.loadSeq

	var winKey string
	app.Post(func() {
		host.OpenNewMainWindow(libB.Path)
		host.mu.RLock()
		winKey = host.activeWSKey
		host.mu.RUnlock()
	})
	app.Settle()

	if mainWS.loadSeq != beforeSeq {
		t.Fatalf("mainWS loadSeq incremented from %d to %d when unrelated secondary window opened", beforeSeq, mainWS.loadSeq)
	}

	app.Post(func() {
		host.CloseWindow(winKey)
	})
	app.Settle()
}

func TestEnterLightweightModeReleasesSecondaryWindowLibrariesAndReopensCleanly(t *testing.T) {
	mgr, _, host, app, _, libB := setupMultiWindowTestHost(t)

	app.Post(func() {
		host.OpenNewMainWindow(libB.Path)
	})
	app.Settle()
	if got := mgr.Pool().RefCount(libB.Path); got != 1 {
		t.Fatalf("RefCount(libB) = %d, want 1", got)
	}

	app.Post(func() {
		host.EnterLightweightMode()
	})
	app.Settle()
	if got := mgr.Pool().RefCount(libB.Path); got != 0 {
		t.Fatalf("RefCount(libB) after EnterLightweightMode = %d, want 0", got)
	}

	host.mu.RLock()
	wsCount := len(host.workspaces)
	mainWS := host.mainWS
	host.mu.RUnlock()
	if wsCount != 0 || mainWS != nil {
		t.Fatalf("expected workspaces cleared after EnterLightweightMode, got count=%d mainWS=%v", wsCount, mainWS)
	}

	app.Post(func() {
		host.OpenMainWindow()
	})
	app.Settle()
	host.mu.RLock()
	reopenedWS := host.mainWS
	host.mu.RUnlock()
	if reopenedWS == nil || !reopenedWS.bound || reopenedWS.isDisposed() {
		t.Fatalf("expected freshly bound mainWS after reopening from lightweight mode, got %+v", reopenedWS)
	}
}

func TestMainWindowCloseReleasesLibraryAndSecondaryDoesNotHijackMain(t *testing.T) {
	mgr, svc, host, app, libA, libB := setupMultiWindowTestHost(t)
	seedTestLibraryItems(t, libB.Path, 2000)

	var mainWS *Workspace
	app.Post(func() {
		host.mu.RLock()
		mainWS = host.mainWS
		host.mu.RUnlock()
		if _, err := svc.OpenLibrary(libB.Path); err != nil {
			t.Errorf("main svc OpenLibrary libB: %v", err)
		}
	})
	app.Settle()
	if got := mgr.Pool().RefCount(libB.Path); got != 1 {
		t.Fatalf("RefCount(libB) with main open = %d, want 1", got)
	}
	if got := len(mainWS.items.Get()); got != 2000 {
		t.Fatalf("mainWS items = %d, want 2000", got)
	}

	var win1Key string
	var ws1 *Workspace
	var win1 *desktop.Window
	app.Post(func() {
		host.OpenNewMainWindow(libA.Path)
		host.mu.RLock()
		win1Key = host.activeWSKey
		ws1 = host.workspaces[win1Key]
		win1 = host.keyedWins[win1Key]
		host.mu.RUnlock()
	})
	app.Settle()

	app.Post(func() {
		host.CloseWindow("main")
	})
	app.Settle()

	host.mu.RLock()
	hasMainWin := host.mainWin != nil
	hasMainWS := host.mainWS != nil
	_, hasMainKey := host.workspaces["main"]
	_, hasMainKeyed := host.keyedWins["main"]
	_, hasMainScope := host.winScopes["main"]
	activeKey := host.activeWSKey
	host.mu.RUnlock()

	if hasMainWin || hasMainWS || hasMainKey || hasMainKeyed || hasMainScope {
		t.Fatalf("main window state retained after close (win=%v ws=%v wsKey=%v keyed=%v scope=%v)", hasMainWin, hasMainWS, hasMainKey, hasMainKeyed, hasMainScope)
	}
	if activeKey != win1Key {
		t.Fatalf("activeWSKey after closing main = %q, want %q", activeKey, win1Key)
	}
	if got := mgr.Pool().RefCount(libB.Path); got != 0 {
		t.Fatalf("RefCount(libB) after closing main = %d, want 0", got)
	}
	if !mainWS.isDisposed() || mainWS.itemsCount.Load() != 0 || len(mainWS.items.Get()) != 0 || len(mainWS.canvasPos) != 0 {
		t.Fatalf("closed mainWS not fully cleared (disposed=%v itemsCount=%d items=%d canvasPos=%d)",
			mainWS.isDisposed(), mainWS.itemsCount.Load(), len(mainWS.items.Get()), len(mainWS.canvasPos))
	}

	wpWS1 := weak.Make(ws1)
	wpWin1 := weak.Make(win1)
	app.Post(func() {
		if _, err := ws1.svc.OpenLibrary(libB.Path); err != nil {
			t.Errorf("ws1 OpenLibrary libB: %v", err)
		}
	})
	app.Settle()

	var win2Key string
	app.Post(func() {
		host.OpenNewMainWindow(libA.Path)
		host.mu.RLock()
		win2Key = host.activeWSKey
		host.mu.RUnlock()
	})
	app.Settle()

	host.mu.RLock()
	hijackedMain := host.mainWS != nil
	_, hijackedKey := host.workspaces["main"]
	host.mu.RUnlock()
	if hijackedMain || hijackedKey {
		t.Fatalf("secondary window hijacked main slot (mainWS=%v hasMainKey=%v)", hijackedMain, hijackedKey)
	}

	app.Post(func() {
		host.CloseWindow(win1Key)
	})
	app.Settle()
	ws1 = nil
	win1 = nil
	runtime.GC()
	runtime.GC()

	if wpWS1.Value() != nil {
		t.Fatalf("closed secondary Workspace ws1 is still reachable after GC")
	}
	if wpWin1.Value() != nil {
		t.Fatalf("closed secondary desktop.Window win1 is still reachable after GC")
	}
	if got := mgr.Pool().RefCount(libB.Path); got != 0 {
		t.Fatalf("RefCount(libB) after closing ws1 = %d, want 0", got)
	}
	host.mu.RLock()
	activeKey = host.activeWSKey
	host.mu.RUnlock()
	if activeKey != win2Key {
		t.Fatalf("activeWSKey after closing ws1 = %q, want %q", activeKey, win2Key)
	}

	app.Post(func() {
		host.OpenMainWindow()
	})
	app.Settle()
	host.mu.RLock()
	reopened := host.mainWS
	host.mu.RUnlock()
	if reopened == nil || !reopened.bound || reopened.isDisposed() {
		t.Fatalf("expected reopened mainWS to be bound and live, got %+v", reopened)
	}
}

func TestLazyCanvasPositionsAndIdleMemoryReclaim(t *testing.T) {
	_, svc, host, app, libA, _ := setupMultiWindowTestHost(t)
	seedTestLibraryItems(t, libA.Path, 20)

	var ws *Workspace
	app.Post(func() {
		host.mu.RLock()
		ws = host.mainWS
		host.mu.RUnlock()
		if _, err := svc.OpenLibrary(libA.Path); err != nil {
			t.Errorf("OpenLibrary libA: %v", err)
			return
		}
		if err := svc.SaveCanvasPositions("all", map[string]core.CanvasItemPosition{
			"item_0": {X: 120, Y: 240, ZOrder: 3},
		}); err != nil {
			t.Errorf("SaveCanvasPositions: %v", err)
			return
		}
		host.UpdatePrefs(func(p *Prefs) {
			p.LayoutMode = gallery.ModeGrid
		})
		ws.RefreshAll()
	})
	app.Settle()

	ws.canvasPosMu.RLock()
	gridPosLen := len(ws.canvasPos)
	ws.canvasPosMu.RUnlock()
	if gridPosLen != 0 {
		t.Fatalf("expected grid mode to skip loading canvasPos, got %d", gridPosLen)
	}

	app.Post(func() {
		host.UpdatePrefs(func(p *Prefs) {
			p.LayoutMode = gallery.ModeFreeform
		})
	})
	app.Settle()
	ws.canvasPosMu.RLock()
	freeformPosLen := len(ws.canvasPos)
	ws.canvasPosMu.RUnlock()
	if freeformPosLen != 1 {
		t.Fatalf("expected freeform mode to load canvasPos, got %d", freeformPosLen)
	}

	app.Post(func() {
		host.UpdatePrefs(func(p *Prefs) {
			p.LayoutMode = gallery.ModeJustified
		})
	})
	app.Settle()
	ws.canvasPosMu.RLock()
	afterLeaveLen := len(ws.canvasPos)
	ws.canvasPosMu.RUnlock()
	if afterLeaveLen != 0 {
		t.Fatalf("expected leaving freeform to release canvasPos, got %d", afterLeaveLen)
	}

	ws.thumbPathMu.Lock()
	ws.thumbPathCache = make(map[string]string, 200)
	for i := range 200 {
		ws.thumbPathCache[fmt.Sprintf("k-%d", i)] = fmt.Sprintf("v-%d", i)
	}
	ws.thumbPathMu.Unlock()
	ws.TrimIdleCaches(32)
	ws.thumbPathMu.RLock()
	trimmedThumbs := len(ws.thumbPathCache)
	ws.thumbPathMu.RUnlock()
	if trimmedThumbs != 0 {
		t.Fatalf("expected TrimIdleCaches to drop oversized thumbPathCache, got %d", trimmedThumbs)
	}

	host.syncLoad = false
	host.lastActivityUnix.Store(time.Now().Add(-idleQuietThreshold - time.Second).UnixNano())
	host.idleReclaimed.Store(false)
	host.MaybeRunIdleMemoryReclaim()
	if !host.idleReclaimed.Load() {
		t.Fatalf("expected MaybeRunIdleMemoryReclaim to mark idleReclaimed after quiet period")
	}
	host.cancelPendingMemoryReclaim()
}
