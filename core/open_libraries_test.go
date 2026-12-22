package core_test

import (
	"path/filepath"
	"reflect"
	"testing"

	"bowerbird/core"
)

func TestUserDataOpenLibrariesAndShutdownPreservation(t *testing.T) {
	dataDir := t.TempDir()
	libRoot := filepath.Join(t.TempDir(), "libs")
	t.Setenv("BOWERBIRD_USER_DATA_DIR", dataDir)
	t.Setenv("BOWERBIRD_API_PORT", "0")

	mgr := core.NewLibraryManager()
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

	store := mgr.GetUserDataStore()
	if store == nil {
		t.Fatal("expected user data store")
	}

	missingPath := filepath.Join(libRoot, "Missing.library")
	if err := store.SetOpenLibraries([]string{
		missingPath,
		libB.Path + string(filepath.Separator),
		libC.Path,
		libB.Path,
		"",
		"  ",
	}); err != nil {
		t.Fatalf("SetOpenLibraries: %v", err)
	}

	want := []string{
		filepath.Clean(missingPath),
		filepath.Clean(libB.Path),
		filepath.Clean(libC.Path),
	}
	if got := store.GetOpenLibraries(); !reflect.DeepEqual(got, want) {
		t.Fatalf("GetOpenLibraries = %v, want %v", got, want)
	}
	if got := store.GetActiveLibraryPath(); got != filepath.Clean(missingPath) {
		t.Fatalf("GetActiveLibraryPath = %q, want %q", got, filepath.Clean(missingPath))
	}

	mgr.Shutdown()

	reloaded, err := core.NewUserDataStore()
	if err != nil {
		t.Fatalf("NewUserDataStore reload: %v", err)
	}
	if got := reloaded.GetOpenLibraries(); !reflect.DeepEqual(got, want) {
		t.Fatalf("reloaded GetOpenLibraries = %v, want %v", got, want)
	}

	mgr2 := core.NewLibraryManager()
	defer mgr2.Shutdown()

	active := mgr2.GetActiveLibrary()
	if active == nil || filepath.Clean(active.Path) != filepath.Clean(libB.Path) {
		t.Fatalf("restored active library = %+v, want %q (skipping missing, ignoring %q)", active, libB.Path, libA.Path)
	}
	if got := mgr2.GetUserDataStore().GetOpenLibraries(); !reflect.DeepEqual(got, want) {
		t.Fatalf("open libraries after restore = %v, want %v", got, want)
	}
}

func TestNewLibraryManagerFallsBackToActiveLibraryPath(t *testing.T) {
	dataDir := t.TempDir()
	libRoot := filepath.Join(t.TempDir(), "libs")
	t.Setenv("BOWERBIRD_USER_DATA_DIR", dataDir)
	t.Setenv("BOWERBIRD_API_PORT", "0")

	mgr := core.NewLibraryManager()
	libA, err := mgr.CreateLibrary(libRoot, "Alpha")
	if err != nil {
		t.Fatalf("CreateLibrary Alpha: %v", err)
	}
	if err := mgr.GetUserDataStore().SetActiveLibraryPath(libA.Path); err != nil {
		t.Fatalf("SetActiveLibraryPath: %v", err)
	}
	mgr.Shutdown()

	mgr2 := core.NewLibraryManager()
	defer mgr2.Shutdown()

	active := mgr2.GetActiveLibrary()
	if active == nil || filepath.Clean(active.Path) != filepath.Clean(libA.Path) {
		t.Fatalf("restored active library = %+v, want %q", active, libA.Path)
	}
}

func TestCloseLibraryClearsOpenLibraries(t *testing.T) {
	dataDir := t.TempDir()
	libRoot := filepath.Join(t.TempDir(), "libs")
	t.Setenv("BOWERBIRD_USER_DATA_DIR", dataDir)
	t.Setenv("BOWERBIRD_API_PORT", "0")

	mgr := core.NewLibraryManager()
	libA, err := mgr.CreateLibrary(libRoot, "Alpha")
	if err != nil {
		t.Fatalf("CreateLibrary Alpha: %v", err)
	}
	if err := mgr.GetUserDataStore().SetOpenLibraries([]string{libA.Path}); err != nil {
		t.Fatalf("SetOpenLibraries: %v", err)
	}
	if err := mgr.CloseLibrary(); err != nil {
		t.Fatalf("CloseLibrary: %v", err)
	}

	reloaded, err := core.NewUserDataStore()
	if err != nil {
		t.Fatalf("NewUserDataStore reload: %v", err)
	}
	if got := reloaded.GetOpenLibraries(); len(got) != 0 {
		t.Fatalf("GetOpenLibraries after CloseLibrary = %v, want empty", got)
	}
	if got := reloaded.GetActiveLibraryPath(); got != "" {
		t.Fatalf("GetActiveLibraryPath after CloseLibrary = %q, want empty", got)
	}
}

func TestRestoreLastWindowsDefaultsFalseAndPersists(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", dataDir)
	t.Setenv("BOWERBIRD_API_PORT", "0")

	mgr := core.NewLibraryManager()
	svc := core.NewService(mgr)
	defer mgr.Shutdown()

	if svc.GetRestoreLastWindows() {
		t.Fatal("expected RestoreLastWindows to default to false")
	}
	if err := svc.SetRestoreLastWindows(true); err != nil {
		t.Fatalf("SetRestoreLastWindows(true): %v", err)
	}
	if !svc.GetRestoreLastWindows() {
		t.Fatal("expected RestoreLastWindows to be true after setting")
	}

	reloaded, err := core.NewUserDataStore()
	if err != nil {
		t.Fatalf("NewUserDataStore reload: %v", err)
	}
	if !reloaded.GetRestoreLastWindows() {
		t.Fatal("expected reloaded RestoreLastWindows to be true")
	}
}
