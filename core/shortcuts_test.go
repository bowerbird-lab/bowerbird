package core

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestNormalizeAccelerator(t *testing.T) {
	if got := NormalizeAccelerator("option+a"); got != "Alt+A" {
		t.Fatalf("got %q", got)
	}
	if got := NormalizeAccelerator("Cmd+Shift+r"); got != "CmdOrCtrl+Shift+R" {
		t.Fatalf("got %q", got)
	}
}

func TestShortcutConflict(t *testing.T) {
	s := DefaultShortcutSettings()
	s.Bindings[ShortcutCaptureArea] = "Alt+S"
	if err := ValidateShortcutSettings(s); err == nil {
		t.Fatal("expected conflict")
	}
}

func TestShortcutScope(t *testing.T) {
	if got := ShortcutScopeFor(ShortcutCaptureArea); got != ShortcutScopeGlobal {
		t.Fatalf("capture should be global, got %q", got)
	}
	if got := ShortcutScopeFor(ShortcutToggleMainWindow); got != ShortcutScopeGlobal {
		t.Fatalf("toggle main should be global, got %q", got)
	}
	if got := ShortcutScopeFor(ShortcutOpenSettings); got != ShortcutScopeApp {
		t.Fatalf("settings should be app, got %q", got)
	}
	if IsGlobalShortcut(ShortcutZoomIn) {
		t.Fatal("zoom should not be global")
	}
}

func TestShortcutUnset(t *testing.T) {
	s := DefaultShortcutSettings()
	s.Bindings[ShortcutCaptureArea] = ""
	norm := NormalizeShortcutSettings(s)
	if got := norm.Bindings[ShortcutCaptureArea]; got != "" {
		t.Fatalf("expected empty binding, got %q", got)
	}
	if got := norm.Accelerator(ShortcutCaptureArea); got != "" {
		t.Fatalf("expected empty accelerator, got %q", got)
	}
	if err := ValidateShortcutSettings(s); err != nil {
		t.Fatalf("unset should not conflict: %v", err)
	}
	if got := norm.Bindings[ShortcutCaptureFullscreen]; got != "Alt+S" {
		t.Fatalf("other bindings should stay default, got %q", got)
	}
}

func TestScreenshotDisplayName(t *testing.T) {
	now := time.Date(2026, 4, 8, 12, 0, 0, 0, time.UTC)
	settings := DefaultScreenshotSettings()
	name := screenshotDisplayName(settings, ScreenshotArea, now, "en")
	if !strings.HasSuffix(name, ".png") || !strings.Contains(name, "2026") {
		t.Fatalf("unexpected name %q", name)
	}
	settings.Format = ScreenshotFormatJPEG
	settings.IncludeApp = true
	name = screenshotDisplayName(settings, ScreenshotArea, now, "zh")
	if !strings.HasSuffix(name, ".jpg") || !strings.Contains(name, "截图") {
		t.Fatalf("unexpected name %q", name)
	}
}

func TestScreenshotSettingsRoundTrip(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	store, err := NewUserDataStore()
	if err != nil {
		t.Fatal(err)
	}
	in := ScreenshotSettings{
		Format:      ScreenshotFormatJPEG,
		Quality:     70,
		Naming:      ScreenshotNameDateApp,
		IncludeDate: true,
		IncludeApp:  true,
		AutoTag:     false,
		FolderID:    "folder_1",
	}
	if err := store.SetScreenshotSettings(in); err != nil {
		t.Fatal(err)
	}
	got := store.GetScreenshotSettings()
	if got.Format != ScreenshotFormatJPEG || got.Quality != 70 || got.AutoTag || got.FolderID != "folder_1" {
		t.Fatalf("got %+v", got)
	}
}

func TestCaptureHonorsScreenshotSettings(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	tempDir := t.TempDir()
	mgr := NewLibraryManager()
	if _, err := mgr.CreateLibrary(tempDir, "CaptureLib"); err != nil {
		t.Fatal(err)
	}
	folder, err := mgr.CreateFolder("Shots", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := mgr.SetScreenshotSettings(ScreenshotSettings{
		Format:      ScreenshotFormatJPEG,
		Quality:     80,
		Naming:      ScreenshotNameDate,
		IncludeDate: true,
		AutoTag:     false,
		FolderID:    folder.ID,
	}); err != nil {
		t.Fatal(err)
	}
	svc := NewService(mgr)
	old := captureExecutor
	defer func() { captureExecutor = old }()
	captureExecutor = func(mode ScreenshotMode, targetPath string) error {
		createTestPNG(t, targetPath)
		return nil
	}
	item, err := svc.CaptureArea()
	if err != nil {
		t.Fatal(err)
	}
	if item == nil {
		t.Fatal("nil item")
	}
	if item.Extension != "jpg" && !strings.HasSuffix(strings.ToLower(item.Filename), ".jpg") {
		t.Fatalf("expected jpeg file, got name=%s ext=%s filename=%s", item.Name, item.Extension, item.Filename)
	}
	if len(item.Tags) != 0 {
		t.Fatalf("expected no auto tags, got %v", item.Tags)
	}
	found := false
	for _, f := range item.Folders {
		if f == folder.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected folder %s, got %v", folder.ID, item.Folders)
	}
}

func TestFixedShortcutsAreListedButNotEditable(t *testing.T) {
	defaults := DefaultShortcutSettings()
	seen := map[string]bool{}
	for _, section := range ShortcutSections() {
		for _, def := range section.Defs {
			if seen[def.ID] {
				t.Fatalf("%q appears in more than one section", def.ID)
			}
			seen[def.ID] = true
			if defaults.Bindings[def.ID] == "" {
				t.Errorf("%q has no default accelerator", def.ID)
			}
		}
	}
	if len(seen) != len(ShortcutCatalog()) {
		t.Fatalf("sections cover %d ids, catalog has %d", len(seen), len(ShortcutCatalog()))
	}

	s := DefaultShortcutSettings()
	s.Bindings[ShortcutSearch] = "CmdOrCtrl+K"
	s.Bindings[ShortcutDismiss] = ""
	norm := NormalizeShortcutSettings(s)
	if got := norm.Bindings[ShortcutSearch]; got != "CmdOrCtrl+F" {
		t.Errorf("fixed search binding = %q, want the default", got)
	}
	if got := norm.Accelerator(ShortcutDismiss); got != "Escape" {
		t.Errorf("fixed dismiss accelerator = %q, want Escape", got)
	}
	if IsFixedShortcut(ShortcutOpenSettings) {
		t.Error("settings must stay rebindable")
	}
}

func TestEditableShortcutsCannotShadowFixedOnes(t *testing.T) {
	s := DefaultShortcutSettings()
	s.Bindings[ShortcutLogs] = "CmdOrCtrl+F"
	if err := ValidateShortcutSettings(s); err == nil {
		t.Fatal("expected a conflict with the fixed search binding")
	}
}

func TestDeleteShortcutsAreFixed(t *testing.T) {
	for _, id := range []string{ShortcutDelete, ShortcutDeleteBackspace} {
		if !IsFixedShortcut(id) {
			t.Errorf("%q must be a fixed shortcut", id)
		}
	}
	defaults := DefaultShortcutSettings()
	if got := defaults.Accelerator(ShortcutDelete); got != "Delete" {
		t.Errorf("delete accelerator = %q, want Delete", got)
	}
	// macOS reports its main delete key as Backspace, so both must be bound.
	if got := defaults.Accelerator(ShortcutDeleteBackspace); got != "Backspace" {
		t.Errorf("backspace accelerator = %q, want Backspace", got)
	}
}

func TestAcceleratorKeys(t *testing.T) {
	mods := []string{"⌘", "⇧"}
	if runtime.GOOS != "darwin" {
		mods = []string{"Ctrl", "Shift"}
	}
	cases := []struct {
		in   string
		want []string
	}{
		{"CmdOrCtrl+Shift+K", append(append([]string{}, mods...), "K")},
		{"Escape", []string{"Esc"}},
		{"Left", []string{"←"}},
		{"F11", []string{"F11"}},
		{"", nil},
	}
	for _, tc := range cases {
		got := AcceleratorKeys(tc.in)
		if len(got) != len(tc.want) {
			t.Errorf("AcceleratorKeys(%q) = %v, want %v", tc.in, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("AcceleratorKeys(%q) = %v, want %v", tc.in, got, tc.want)
				break
			}
		}
	}
	if got := AcceleratorDisplay("CmdOrCtrl+Shift+K"); runtime.GOOS == "darwin" {
		if got != "⌘⇧K" {
			t.Errorf("AcceleratorDisplay on macOS = %q, want the glyphs together", got)
		}
	} else if got != "Ctrl+Shift+K" {
		t.Errorf("AcceleratorDisplay = %q, want Ctrl+Shift+K", got)
	}
}

func TestShortcutConflictLookup(t *testing.T) {
	settings := DefaultShortcutSettings()
	if got := ShortcutConflict(settings, ShortcutOpenSettings, "CmdOrCtrl+L"); got != ShortcutLogs {
		t.Errorf("conflict with logs = %q, want %q", got, ShortcutLogs)
	}
	if got := ShortcutConflict(settings, ShortcutOpenSettings, "CmdOrCtrl+F"); got != ShortcutSearch {
		t.Errorf("conflict with the fixed search key = %q, want %q", got, ShortcutSearch)
	}
	if got := ShortcutConflict(settings, ShortcutOpenSettings, "CmdOrCtrl+K"); got != "" {
		t.Errorf("a free combination must not conflict, got %q", got)
	}
	if got := ShortcutConflict(settings, ShortcutOpenSettings, settings.Accelerator(ShortcutOpenSettings)); got != "" {
		t.Errorf("a binding must not conflict with itself, got %q", got)
	}
	if got := ShortcutConflict(settings, ShortcutOpenSettings, ""); got != "" {
		t.Errorf("an unset combination must not conflict, got %q", got)
	}
	if got := ShortcutConflict(settings, ShortcutTogglePreview, "Space"); got != "" {
		t.Errorf("disjoint context Space bindings must not conflict, got %q", got)
	}
	if got := ShortcutConflict(settings, ShortcutCanvasToolBrush, "B"); got != "" {
		t.Errorf("canvas vs canvas-draw B bindings must not conflict, got %q", got)
	}
	if got := ShortcutConflict(settings, ShortcutLogs, "CmdOrCtrl+Z"); got != ShortcutCanvasUndo {
		t.Errorf("app shortcut colliding with canvas undo = %q, want %q", got, ShortcutCanvasUndo)
	}
}

func TestShortcutContextConflicts(t *testing.T) {
	if err := ValidateShortcutSettings(DefaultShortcutSettings()); err != nil {
		t.Fatalf("default shortcuts must be valid across contexts: %v", err)
	}
	if ShortcutContextsConflict(ShortcutContextGallery, ShortcutContextPreview) {
		t.Fatal("gallery and preview contexts must not conflict")
	}
	if ShortcutContextsConflict(ShortcutContextCanvas, ShortcutContextCanvasDraw) {
		t.Fatal("canvas and canvas-draw contexts must not conflict")
	}
	if ShortcutContextsConflict(ShortcutContextGallery, ShortcutContextGalleryPages) {
		t.Fatal("gallery and gallery-pages contexts must not conflict")
	}
	if !ShortcutContextsConflict(ShortcutContextApp, ShortcutContextCanvas) {
		t.Fatal("app context must conflict with page contexts")
	}
	if !ShortcutContextsConflict(ShortcutContextGlobal, ShortcutContextGallery) {
		t.Fatal("global context must conflict with page contexts")
	}
}
