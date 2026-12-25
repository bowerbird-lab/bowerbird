package core_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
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

func TestSetActiveLibraryPathSyncsOpenLibraries(t *testing.T) {
	dataDir := t.TempDir()
	libRoot := filepath.Join(t.TempDir(), "libs")
	t.Setenv("BOWERBIRD_USER_DATA_DIR", dataDir)
	t.Setenv("BOWERBIRD_API_PORT", "0")

	mgr := core.NewLibraryManager()
	defer mgr.Shutdown()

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
	if err := store.SetOpenLibraries([]string{libA.Path}); err != nil {
		t.Fatalf("SetOpenLibraries single: %v", err)
	}
	if err := store.SetActiveLibraryPath(libB.Path + string(filepath.Separator)); err != nil {
		t.Fatalf("SetActiveLibraryPath single switch: %v", err)
	}
	wantSingle := []string{filepath.Clean(libB.Path)}
	if got := store.GetOpenLibraries(); !reflect.DeepEqual(got, wantSingle) {
		t.Fatalf("single-window openLibraries after SetActiveLibraryPath = %v, want %v", got, wantSingle)
	}

	if err := store.SetOpenLibraries([]string{libA.Path, libB.Path}); err != nil {
		t.Fatalf("SetOpenLibraries multi: %v", err)
	}
	if err := store.SetActiveLibraryPath(libB.Path); err != nil {
		t.Fatalf("SetActiveLibraryPath existing multi: %v", err)
	}
	wantMoved := []string{filepath.Clean(libB.Path), filepath.Clean(libA.Path)}
	if got := store.GetOpenLibraries(); !reflect.DeepEqual(got, wantMoved) {
		t.Fatalf("multi-window openLibraries after moving B = %v, want %v", got, wantMoved)
	}

	if err := store.SetActiveLibraryPath(libC.Path); err != nil {
		t.Fatalf("SetActiveLibraryPath new multi: %v", err)
	}
	wantPrepended := []string{filepath.Clean(libC.Path), filepath.Clean(libB.Path), filepath.Clean(libA.Path)}
	if got := store.GetOpenLibraries(); !reflect.DeepEqual(got, wantPrepended) {
		t.Fatalf("multi-window openLibraries after adding C = %v, want %v", got, wantPrepended)
	}
}

func TestNewLibraryManagerFallsBackToActiveLibraryWhenOpenLibrariesInvalid(t *testing.T) {
	dataDir := t.TempDir()
	libRoot := filepath.Join(t.TempDir(), "libs")
	t.Setenv("BOWERBIRD_USER_DATA_DIR", dataDir)
	t.Setenv("BOWERBIRD_API_PORT", "0")

	mgr := core.NewLibraryManager()
	libA, err := mgr.CreateLibrary(libRoot, "Alpha")
	if err != nil {
		t.Fatalf("CreateLibrary Alpha: %v", err)
	}
	missing := filepath.Join(libRoot, "Missing.library")
	store := mgr.GetUserDataStore()
	if err := store.SetOpenLibraries([]string{missing, libA.Path}); err != nil {
		t.Fatalf("SetOpenLibraries: %v", err)
	}
	if err := store.SetActiveLibraryPath(libA.Path); err != nil {
		t.Fatalf("SetActiveLibraryPath: %v", err)
	}
	if err := os.WriteFile(store.GetFilePath(), []byte(`{"activeLibraryPath":"`+filepath.ToSlash(libA.Path)+`","openLibraries":["`+filepath.ToSlash(missing)+`"],"recentLibraries":["`+filepath.ToSlash(libA.Path)+`"]}`), 0644); err != nil {
		t.Fatalf("write user_data.json: %v", err)
	}
	mgr.Shutdown()

	mgr2 := core.NewLibraryManager()
	defer mgr2.Shutdown()

	active := mgr2.GetActiveLibrary()
	if active == nil || filepath.Clean(active.Path) != filepath.Clean(libA.Path) {
		t.Fatalf("restored active library = %+v, want %q", active, libA.Path)
	}
}

func TestRemoveRecentLibraryAlsoUpdatesOpenAndActive(t *testing.T) {
	dataDir := t.TempDir()
	libRoot := filepath.Join(t.TempDir(), "libs")
	t.Setenv("BOWERBIRD_USER_DATA_DIR", dataDir)
	t.Setenv("BOWERBIRD_API_PORT", "0")

	mgr := core.NewLibraryManager()
	defer mgr.Shutdown()

	libA, err := mgr.CreateLibrary(libRoot, "Alpha")
	if err != nil {
		t.Fatalf("CreateLibrary Alpha: %v", err)
	}
	libB, err := mgr.CreateLibrary(libRoot, "Beta")
	if err != nil {
		t.Fatalf("CreateLibrary Beta: %v", err)
	}
	store := mgr.GetUserDataStore()
	if err := store.SetOpenLibraries([]string{libA.Path, libB.Path}); err != nil {
		t.Fatalf("SetOpenLibraries: %v", err)
	}

	if err := store.RemoveRecentLibrary(libA.Path + string(filepath.Separator)); err != nil {
		t.Fatalf("RemoveRecentLibrary A: %v", err)
	}
	wantOpen := []string{filepath.Clean(libB.Path)}
	if got := store.GetOpenLibraries(); !reflect.DeepEqual(got, wantOpen) {
		t.Fatalf("GetOpenLibraries after removing A = %v, want %v", got, wantOpen)
	}
	if got := store.GetActiveLibraryPath(); got != filepath.Clean(libB.Path) {
		t.Fatalf("GetActiveLibraryPath after removing A = %q, want %q", got, filepath.Clean(libB.Path))
	}

	if err := store.RemoveRecentLibrary(libB.Path); err != nil {
		t.Fatalf("RemoveRecentLibrary B: %v", err)
	}
	if got := store.GetOpenLibraries(); len(got) != 0 {
		t.Fatalf("GetOpenLibraries after removing B = %v, want empty", got)
	}
	if got := store.GetActiveLibraryPath(); got != "" {
		t.Fatalf("GetActiveLibraryPath after removing B = %q, want empty", got)
	}
}

func TestUserDataStoreRecoversFromCorruptFile(t *testing.T) {
	dataDir := t.TempDir()
	libRoot := filepath.Join(t.TempDir(), "libs")
	t.Setenv("BOWERBIRD_USER_DATA_DIR", dataDir)
	t.Setenv("BOWERBIRD_API_PORT", "0")

	mgr := core.NewLibraryManager()
	libA, err := mgr.CreateLibrary(libRoot, "Alpha")
	if err != nil {
		t.Fatalf("CreateLibrary Alpha: %v", err)
	}
	store := mgr.GetUserDataStore()
	if err := store.SetOpenLibraries([]string{libA.Path}); err != nil {
		t.Fatalf("SetOpenLibraries: %v", err)
	}
	filePath := store.GetFilePath()
	mgr.Shutdown()

	if err := os.WriteFile(filePath, []byte(`{"activeLibraryPath":`), 0644); err != nil {
		t.Fatalf("corrupt user_data.json: %v", err)
	}

	reloaded, err := core.NewUserDataStore()
	if err != nil {
		t.Fatalf("NewUserDataStore reload: %v", err)
	}
	wantOpen := []string{filepath.Clean(libA.Path)}
	if got := reloaded.GetActiveLibraryPath(); got != filepath.Clean(libA.Path) {
		t.Fatalf("recovered GetActiveLibraryPath = %q, want %q", got, filepath.Clean(libA.Path))
	}
	if got := reloaded.GetOpenLibraries(); !reflect.DeepEqual(got, wantOpen) {
		t.Fatalf("recovered GetOpenLibraries = %v, want %v", got, wantOpen)
	}
	if got := reloaded.GetRecentLibraries(); !reflect.DeepEqual(got, wantOpen) {
		t.Fatalf("recovered GetRecentLibraries = %v, want %v", got, wantOpen)
	}

	entries, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	foundCorrupt := false
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "user_data.json.corrupt.") {
			foundCorrupt = true
			break
		}
	}
	if !foundCorrupt {
		t.Fatal("expected corrupt backup file user_data.json.corrupt.* to be preserved")
	}
}
