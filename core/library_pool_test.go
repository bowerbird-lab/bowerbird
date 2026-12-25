package core

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"testing"
)

func TestWindowServiceIndependentLibraries(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", tempDir)
	t.Setenv("BOWERBIRD_API_PORT", "0")
	t.Setenv("HOME", tempDir)
	mgr := NewLibraryManager()
	t.Cleanup(func() {
		if mgr.mobileServer != nil {
			_ = mgr.mobileServer.Stop()
		}
		if mgr.assetServer != nil {
			_ = mgr.assetServer.Stop()
		}
	})

	libA, err := mgr.CreateLibrary(tempDir, "LibA")
	if err != nil {
		t.Fatalf("CreateLibrary LibA: %v", err)
	}
	libB, err := mgr.CreateLibrary(tempDir, "LibB")
	if err != nil {
		t.Fatalf("CreateLibrary LibB: %v", err)
	}
	if _, err := mgr.OpenLibrary(libA.Path); err != nil {
		t.Fatalf("OpenLibrary LibA: %v", err)
	}
	mgr.Pool().RegisterInitial(mgr)

	win1 := NewService(mgr)
	win2 := NewWindowService(mgr, nil)
	if _, err := win2.OpenLibrary(libB.Path); err != nil {
		t.Fatalf("win2.OpenLibrary LibB: %v", err)
	}

	got1, _ := win1.GetActiveLibrary()
	got2, _ := win2.GetActiveLibrary()
	if got1 == nil || got1.Path != libA.Path {
		t.Fatalf("win1 expected %s, got %+v", libA.Path, got1)
	}
	if got2 == nil || got2.Path != libB.Path {
		t.Fatalf("win2 expected %s, got %+v", libB.Path, got2)
	}

	win2.ReleaseWindow()
	got1After, _ := win1.GetActiveLibrary()
	if got1After == nil || got1After.Path != libA.Path {
		t.Fatalf("win1 after win2 release expected %s, got %+v", libA.Path, got1After)
	}
}

func TestLibraryPool_CreateMultipleThenSwitch(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", tempDir)
	t.Setenv("HOME", tempDir)

	mgr := NewLibraryManager()
	t.Cleanup(func() {
		_ = mgr.CloseLibrary()
		if mgr.mobileServer != nil {
			_ = mgr.mobileServer.Stop()
		}
		if mgr.assetServer != nil {
			_ = mgr.assetServer.Stop()
		}
	})

	svc := NewService(mgr)
	AttachManager(svc, mgr)

	alpha, err := svc.CreateLibrary(tempDir, "Alpha")
	if err != nil {
		t.Fatalf("CreateLibrary Alpha: %v", err)
	}
	if _, err := svc.CreateLibrary(tempDir, "Beta"); err != nil {
		t.Fatalf("CreateLibrary Beta: %v", err)
	}
	if _, err := svc.CreateLibrary(tempDir, "Gamma"); err != nil {
		t.Fatalf("CreateLibrary Gamma: %v", err)
	}

	switched, err := svc.OpenLibrary(alpha.Path)
	if err != nil {
		t.Fatalf("OpenLibrary Alpha: %v", err)
	}
	if switched == nil || switched.ID != alpha.ID || switched.Path != alpha.Path {
		t.Fatalf("OpenLibrary Alpha returned %+v, want ID=%q Path=%q", switched, alpha.ID, alpha.Path)
	}
	active, err := svc.GetActiveLibrary()
	if err != nil {
		t.Fatalf("GetActiveLibrary: %v", err)
	}
	if active == nil || active.ID != alpha.ID || active.Path != alpha.Path {
		t.Fatalf("GetActiveLibrary returned %+v, want ID=%q Path=%q", active, alpha.ID, alpha.Path)
	}
}

func seedSQLiteLibraryItems(t *testing.T, libPath string, count int) {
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
		name := fmt.Sprintf("Artwork Render Frame %06d", i)
		filename := fmt.Sprintf("render_%06d.jpg", i)
		ts := int64(1700000000 + i)
		note := fmt.Sprintf("Detailed metadata note payload for item %06d", i)
		prompt := fmt.Sprintf("ultra detailed illustration scene %06d dramatic lighting", i)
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

func TestLibraryPool_ReopenSameLibraryDoesNotLeakRefCount(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", tempDir)
	t.Setenv("HOME", tempDir)

	mgr := NewLibraryManager()
	t.Cleanup(func() {
		_ = mgr.CloseLibrary()
		if mgr.mobileServer != nil {
			_ = mgr.mobileServer.Stop()
		}
		if mgr.assetServer != nil {
			_ = mgr.assetServer.Stop()
		}
	})

	libA, err := mgr.CreateLibrary(tempDir, "LibA")
	if err != nil {
		t.Fatalf("CreateLibrary LibA: %v", err)
	}
	libB, err := mgr.CreateLibrary(tempDir, "LibB")
	if err != nil {
		t.Fatalf("CreateLibrary LibB: %v", err)
	}
	if _, err := mgr.OpenLibrary(libA.Path); err != nil {
		t.Fatalf("OpenLibrary LibA: %v", err)
	}
	mgr.Pool().RegisterInitial(mgr)

	mainSvc := NewService(mgr)
	if _, err := mainSvc.OpenLibrary(libA.Path); err != nil {
		t.Fatalf("mainSvc reopen LibA: %v", err)
	}
	if got := mgr.Pool().RefCount(libA.Path); got != 1 {
		t.Fatalf("RefCount(LibA) after main reopen = %d, want 1", got)
	}

	winSvc := NewWindowService(mgr, nil)
	if _, err := winSvc.OpenLibrary(libB.Path); err != nil {
		t.Fatalf("winSvc OpenLibrary LibB: %v", err)
	}
	if _, err := winSvc.OpenLibrary(libB.Path); err != nil {
		t.Fatalf("winSvc reopen LibB: %v", err)
	}
	if got := mgr.Pool().RefCount(libB.Path); got != 1 {
		t.Fatalf("RefCount(LibB) after window reopen = %d, want 1", got)
	}

	winSvc.ReleaseWindow()
	if got := mgr.Pool().RefCount(libB.Path); got != 0 {
		t.Fatalf("RefCount(LibB) after ReleaseWindow = %d, want 0", got)
	}

	if _, err := mainSvc.OpenLibrary(libB.Path); err != nil {
		t.Fatalf("mainSvc switch to LibB: %v", err)
	}
	if got := mgr.Pool().RefCount(libA.Path); got != 0 {
		t.Fatalf("RefCount(LibA) after main switch = %d, want 0", got)
	}
	if got := mgr.Pool().RefCount(libB.Path); got != 1 {
		t.Fatalf("RefCount(LibB) after main switch = %d, want 1", got)
	}
}

func TestLibraryPool_CloseLibraryRespectsSharedRefs(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", tempDir)
	t.Setenv("HOME", tempDir)

	mgr := NewLibraryManager()
	t.Cleanup(func() {
		_ = mgr.CloseLibrary()
		if mgr.mobileServer != nil {
			_ = mgr.mobileServer.Stop()
		}
		if mgr.assetServer != nil {
			_ = mgr.assetServer.Stop()
		}
	})

	libA, err := mgr.CreateLibrary(tempDir, "SharedA")
	if err != nil {
		t.Fatalf("CreateLibrary SharedA: %v", err)
	}
	mgr.Pool().RegisterInitial(mgr)

	mainSvc := NewService(mgr)
	winSvc := NewWindowService(mgr, nil)
	if _, err := winSvc.OpenLibrary(libA.Path); err != nil {
		t.Fatalf("winSvc OpenLibrary SharedA: %v", err)
	}
	if got := mgr.Pool().RefCount(libA.Path); got != 2 {
		t.Fatalf("RefCount(SharedA) = %d, want 2", got)
	}

	if err := mainSvc.CloseLibrary(); err != nil {
		t.Fatalf("mainSvc CloseLibrary: %v", err)
	}
	if got := mgr.Pool().RefCount(libA.Path); got != 1 {
		t.Fatalf("RefCount(SharedA) after main close = %d, want 1", got)
	}
	if active, err := winSvc.GetActiveLibrary(); err != nil || active == nil || active.Path != libA.Path {
		t.Fatalf("winSvc lost active library while still open: active=%+v err=%v", active, err)
	}

	winSvc.ReleaseWindow()
	if got := mgr.Pool().RefCount(libA.Path); got != 0 {
		t.Fatalf("RefCount(SharedA) after window release = %d, want 0", got)
	}
	if got := mgr.Pool().ActiveCount(); got != 0 {
		t.Fatalf("Pool.ActiveCount() = %d, want 0", got)
	}
}

func TestLibraryPool_RepeatedLargeLibraryOpenCloseReclaimsHeap(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", tempDir)
	t.Setenv("HOME", tempDir)

	mgr := NewLibraryManager()
	t.Cleanup(func() {
		_ = mgr.CloseLibrary()
		if mgr.mobileServer != nil {
			_ = mgr.mobileServer.Stop()
		}
		if mgr.assetServer != nil {
			_ = mgr.assetServer.Stop()
		}
	})

	libSmall, err := mgr.CreateLibrary(tempDir, "SmallLib")
	if err != nil {
		t.Fatalf("CreateLibrary SmallLib: %v", err)
	}
	libLarge, err := mgr.CreateLibrary(tempDir, "LargeLib")
	if err != nil {
		t.Fatalf("CreateLibrary LargeLib: %v", err)
	}
	if _, err := mgr.OpenLibrary(libSmall.Path); err != nil {
		t.Fatalf("OpenLibrary SmallLib: %v", err)
	}
	mgr.Pool().RegisterInitial(mgr)
	seedSQLiteLibraryItems(t, libLarge.Path, 10000)

	measureHeap := func() uint64 {
		runtime.GC()
		runtime.GC()
		debug.FreeOSMemory()
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		return ms.HeapAlloc
	}

	baseline := measureHeap()
	var openHeap uint64

	for i := range 5 {
		winSvc := NewWindowService(mgr, nil)
		if _, err := winSvc.OpenLibrary(libLarge.Path); err != nil {
			t.Fatalf("iter %d OpenLibrary LargeLib: %v", i, err)
		}
		page, err := winSvc.QueryWorkspaceIndex("", "desc", nil, false, false)
		if err != nil {
			t.Fatalf("iter %d QueryWorkspaceIndex: %v", i, err)
		}
		if page.Total != 10000 {
			t.Fatalf("iter %d total = %d, want 10000", i, page.Total)
		}
		if i == 0 {
			openHeap = measureHeap()
		}
		runtime.KeepAlive(page)
		winSvc.ReleaseWindow()
		if got := mgr.Pool().RefCount(libLarge.Path); got != 0 {
			t.Fatalf("iter %d RefCount(LargeLib) = %d, want 0", i, got)
		}
	}

	after := measureHeap()
	if openHeap <= baseline {
		t.Fatalf("expected open 10k library heap (%d) to exceed baseline (%d)", openHeap, baseline)
	}
	openDelta := openHeap - baseline
	retained := uint64(0)
	if after > baseline {
		retained = after - baseline
	}
	if retained > openDelta/2 && retained > 8<<20 {
		t.Fatalf("repeated open/close leaked heap: baseline=%d open=%d after=%d retained=%d openDelta=%d",
			baseline, openHeap, after, retained, openDelta)
	}
}
