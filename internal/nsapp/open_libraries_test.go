package nsapp

import (
	"path/filepath"
	"reflect"
	"testing"

	"bowerbird/core"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestRecordOpenLibrariesMultipleAndManualCloseIgnored(t *testing.T) {
	mgr, _, host, app, libA, libB := setupMultiWindowTestHost(t)
	libC, err := mgr.CreateLibrary(filepath.Dir(libA.Path), "ThirdLib")
	if err != nil {
		t.Fatalf("CreateLibrary ThirdLib: %v", err)
	}
	if _, err := mgr.OpenLibrary(libA.Path); err != nil {
		t.Fatalf("reopen SmallLib: %v", err)
	}
	mgr.Pool().RegisterInitial(mgr)

	var keyB, keyC string
	app.Post(func() {
		host.OpenNewMainWindow(libB.Path)
		host.mu.RLock()
		keyB = host.activeWSKey
		host.mu.RUnlock()

		host.OpenNewMainWindow(libC.Path)
		host.mu.RLock()
		keyC = host.activeWSKey
		host.mu.RUnlock()
	})
	app.Settle()

	if keyB == "" || keyC == "" {
		t.Fatalf("expected secondary window keys, got keyB=%q keyC=%q", keyB, keyC)
	}

	app.Post(func() {
		host.CloseWindow(keyB)
	})
	app.Settle()

	app.Post(func() {
		host.recordOpenLibraries()
	})
	app.Settle()

	want := []string{filepath.Clean(libC.Path), filepath.Clean(libA.Path)}
	if got := mgr.GetUserDataStore().GetOpenLibraries(); !reflect.DeepEqual(got, want) {
		t.Fatalf("GetOpenLibraries = %v, want %v", got, want)
	}

	app.Post(func() {
		host.CloseWindow(keyC)
		host.recordOpenLibraries()
	})
	app.Settle()

	if got := mgr.GetUserDataStore().GetOpenLibraries(); !reflect.DeepEqual(got, want) {
		t.Fatalf("GetOpenLibraries mutated after second recordOpenLibraries = %v, want %v", got, want)
	}
}

func TestRecordOpenLibrariesHiddenMainWindowHandling(t *testing.T) {
	mgr, _, host, app, libA, libB := setupMultiWindowTestHost(t)

	app.Post(func() {
		host.OpenNewMainWindow(libB.Path)
		host.mu.RLock()
		mainWin := host.mainWin
		host.mu.RUnlock()
		if mainWin == nil {
			t.Fatal("expected mainWin")
		}
		mainWin.Hide()
		host.recordOpenLibraries()
	})
	app.Settle()

	wantOnlyB := []string{filepath.Clean(libB.Path)}
	if got := mgr.GetUserDataStore().GetOpenLibraries(); !reflect.DeepEqual(got, wantOnlyB) {
		t.Fatalf("GetOpenLibraries with hidden main and open secondary = %v, want %v", got, wantOnlyB)
	}

	mgr2, _, host2, app2, libA2, _ := setupMultiWindowTestHost(t)
	app2.Post(func() {
		host2.mu.RLock()
		mainWin := host2.mainWin
		host2.mu.RUnlock()
		if mainWin == nil {
			t.Fatal("expected mainWin")
		}
		mainWin.Hide()
		host2.recordOpenLibraries()
	})
	app2.Settle()

	wantOnlyA2 := []string{filepath.Clean(libA2.Path)}
	if got := mgr2.GetUserDataStore().GetOpenLibraries(); !reflect.DeepEqual(got, wantOnlyA2) {
		t.Fatalf("GetOpenLibraries with only hidden main = %v, want %v", got, wantOnlyA2)
	}

	_ = libA
}

func TestRestoreSecondaryLibraryWindowsOpensRemainingValidLibraries(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("uses headless window model")
	}
	dataDir := t.TempDir()
	libRoot := filepath.Join(dataDir, "libs")
	t.Setenv("BOWERBIRD_USER_DATA_DIR", dataDir)
	t.Setenv("BOWERBIRD_API_PORT", "0")
	t.Setenv("HOME", dataDir)

	mgr := core.NewLibraryManager()
	t.Cleanup(func() { mgr.Shutdown() })
	libA, err := mgr.CreateLibrary(libRoot, "Alpha")
	if err != nil {
		t.Fatalf("CreateLibrary Alpha: %v", err)
	}
	libB, err := mgr.CreateLibrary(libRoot, "Beta")
	if err != nil {
		t.Fatalf("CreateLibrary Beta: %v", err)
	}
	libC, err := mgr.CreateLibrary(libRoot, "Gamma")
	if err != nil {
		t.Fatalf("CreateLibrary Gamma: %v", err)
	}
	if _, err := mgr.OpenLibrary(libA.Path); err != nil {
		t.Fatalf("OpenLibrary Alpha: %v", err)
	}
	mgr.Pool().RegisterInitial(mgr)
	missing := filepath.Join(libRoot, "Missing.library")
	if err := mgr.GetUserDataStore().SetRestoreLastWindows(true); err != nil {
		t.Fatalf("SetRestoreLastWindows: %v", err)
	}
	if err := mgr.GetUserDataStore().SetOpenLibraries([]string{libA.Path, missing, libB.Path, libC.Path, libB.Path}); err != nil {
		t.Fatalf("SetOpenLibraries: %v", err)
	}

	svc := core.NewService(mgr)
	core.AttachManager(svc, mgr)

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
			host.restoreSecondaryLibraryWindows()
		},
		nsgotest.Size(1280, 800),
		nsgotest.Environment(nsgocore.Environment{
			OS:    nsgocore.OSMacOS,
			Idiom: nsgocore.IdiomDesktop,
		}),
	)
	app.Settle()

	got := host.collectOpenLibraryPaths()
	want := []string{
		filepath.Clean(libA.Path),
		filepath.Clean(libB.Path),
		filepath.Clean(libC.Path),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("restored open libraries = %v, want %v", got, want)
	}
}

func TestRestoreSecondaryLibraryWindowsSkippedWhenSettingDisabled(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("uses headless window model")
	}
	dataDir := t.TempDir()
	libRoot := filepath.Join(dataDir, "libs")
	t.Setenv("BOWERBIRD_USER_DATA_DIR", dataDir)
	t.Setenv("BOWERBIRD_API_PORT", "0")
	t.Setenv("HOME", dataDir)

	mgr := core.NewLibraryManager()
	t.Cleanup(func() { mgr.Shutdown() })
	libA, err := mgr.CreateLibrary(libRoot, "Alpha")
	if err != nil {
		t.Fatalf("CreateLibrary Alpha: %v", err)
	}
	libB, err := mgr.CreateLibrary(libRoot, "Beta")
	if err != nil {
		t.Fatalf("CreateLibrary Beta: %v", err)
	}
	if err := mgr.GetUserDataStore().SetOpenLibraries([]string{libB.Path, libA.Path}); err != nil {
		t.Fatalf("SetOpenLibraries: %v", err)
	}
	if _, err := mgr.OpenLibrary(libB.Path); err != nil {
		t.Fatalf("OpenLibrary Beta: %v", err)
	}
	mgr.Pool().RegisterInitial(mgr)

	svc := core.NewService(mgr)
	core.AttachManager(svc, mgr)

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
			host.restoreSecondaryLibraryWindows()
		},
		nsgotest.Size(1280, 800),
		nsgotest.Environment(nsgocore.Environment{
			OS:    nsgocore.OSMacOS,
			Idiom: nsgocore.IdiomDesktop,
		}),
	)
	app.Settle()

	got := host.collectOpenLibraryPaths()
	want := []string{filepath.Clean(libB.Path)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("restored open libraries when disabled = %v, want %v", got, want)
	}
}

func TestRecordOpenLibrariesPrioritizesLastFocusedWindow(t *testing.T) {
	mgr, _, host, app, libA, libB := setupMultiWindowTestHost(t)

	app.Post(func() {
		host.OpenNewMainWindow(libB.Path)
		host.FocusWindow("main")
		host.recordOpenLibraries()
	})
	app.Settle()

	want := []string{filepath.Clean(libA.Path), filepath.Clean(libB.Path)}
	if got := mgr.GetUserDataStore().GetOpenLibraries(); !reflect.DeepEqual(got, want) {
		t.Fatalf("GetOpenLibraries after focusing main = %v, want %v", got, want)
	}
	if got := mgr.GetUserDataStore().GetActiveLibraryPath(); got != filepath.Clean(libA.Path) {
		t.Fatalf("GetActiveLibraryPath after focusing main = %q, want %q", got, filepath.Clean(libA.Path))
	}
}

func TestRestoreSecondaryLibraryWindowsPreservesPrimaryOrder(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("uses headless window model")
	}
	dataDir := t.TempDir()
	libRoot := filepath.Join(dataDir, "libs")
	t.Setenv("BOWERBIRD_USER_DATA_DIR", dataDir)
	t.Setenv("BOWERBIRD_API_PORT", "0")
	t.Setenv("HOME", dataDir)

	mgr := core.NewLibraryManager()
	t.Cleanup(func() { mgr.Shutdown() })
	libA, err := mgr.CreateLibrary(libRoot, "Alpha")
	if err != nil {
		t.Fatalf("CreateLibrary Alpha: %v", err)
	}
	libB, err := mgr.CreateLibrary(libRoot, "Beta")
	if err != nil {
		t.Fatalf("CreateLibrary Beta: %v", err)
	}
	libC, err := mgr.CreateLibrary(libRoot, "Gamma")
	if err != nil {
		t.Fatalf("CreateLibrary Gamma: %v", err)
	}
	if _, err := mgr.OpenLibrary(libA.Path); err != nil {
		t.Fatalf("OpenLibrary Alpha: %v", err)
	}
	mgr.Pool().RegisterInitial(mgr)
	if err := mgr.GetUserDataStore().SetRestoreLastWindows(true); err != nil {
		t.Fatalf("SetRestoreLastWindows: %v", err)
	}
	want := []string{filepath.Clean(libA.Path), filepath.Clean(libB.Path), filepath.Clean(libC.Path)}
	if err := mgr.GetUserDataStore().SetOpenLibraries(want); err != nil {
		t.Fatalf("SetOpenLibraries: %v", err)
	}

	svc := core.NewService(mgr)
	core.AttachManager(svc, mgr)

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
			host.restoreSecondaryLibraryWindows()
		},
		nsgotest.Size(1280, 800),
		nsgotest.Environment(nsgocore.Environment{
			OS:    nsgocore.OSMacOS,
			Idiom: nsgocore.IdiomDesktop,
		}),
	)
	app.Settle()

	if got := mgr.GetUserDataStore().GetActiveLibraryPath(); got != filepath.Clean(libA.Path) {
		t.Fatalf("GetActiveLibraryPath after restore = %q, want %q", got, filepath.Clean(libA.Path))
	}
	if got := mgr.GetUserDataStore().GetOpenLibraries(); !reflect.DeepEqual(got, want) {
		t.Fatalf("GetOpenLibraries after restore = %v, want %v", got, want)
	}
}

func TestEnterLightweightModePreservesOpenLibraries(t *testing.T) {
	mgr, _, host, app, libA, libB := setupMultiWindowTestHost(t)

	app.Post(func() {
		host.OpenNewMainWindow(libB.Path)
	})
	app.Settle()

	app.Post(func() {
		host.EnterLightweightMode()
	})
	app.Settle()

	app.Post(func() {
		host.recordOpenLibraries()
	})
	app.Settle()

	want := []string{filepath.Clean(libB.Path), filepath.Clean(libA.Path)}
	if got := mgr.GetUserDataStore().GetOpenLibraries(); !reflect.DeepEqual(got, want) {
		t.Fatalf("GetOpenLibraries after EnterLightweightMode = %v, want %v", got, want)
	}
	if got := mgr.GetUserDataStore().GetActiveLibraryPath(); got != filepath.Clean(libB.Path) {
		t.Fatalf("GetActiveLibraryPath after EnterLightweightMode = %q, want %q", got, filepath.Clean(libB.Path))
	}
}
