package nsapp

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bowerbird/core"
	"bowerbird/pkg/applogic"
	"bowerbird/pkg/preview"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/drag"
	"github.com/owocc/bowerbird/shared/uikit"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

func setupIsolatedService(t *testing.T) (*core.LibraryManager, *core.Service, string) {
	t.Helper()
	dataDir := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", dataDir)

	mgr := core.NewLibraryManager()
	t.Cleanup(func() {
		core.SetLogHost(nil)
		_ = mgr.CloseLibrary()
	})
	svc := core.NewService(mgr)
	core.AttachManager(svc, mgr)
	return mgr, svc, dataDir
}

func writeTestPNG(t *testing.T, dir, name string, w, h int, c color.RGBA) string {
	t.Helper()
	path := filepath.Join(dir, name)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create png %s: %v", path, err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatalf("encode png %s: %v", path, err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close png %s: %v", path, err)
	}
	return path
}

func assertNoRawI18nKeys(t *testing.T, screen string, texts []string) {
	t.Helper()
	prefixes := []string{
		"settings.", "sidebar.", "header.", "filters.", "filter.",
		"gallery.", "inspector.", "multiInspector.", "preview.",
		"setup.", "workspace.", "tags.", "logs.", "common.",
		"contextMenu.", "trash.", "shortcuts.", "variants.",
		"versions.", "zoom.", "appMenu.",
	}
	for _, txt := range texts {
		trimmed := strings.TrimSpace(txt)
		for _, p := range prefixes {
			if strings.HasPrefix(trimmed, p) {
				t.Errorf("%s rendered untranslated i18n key %q", screen, trimmed)
			}
		}
	}
}

func TestAcceleratorForNSGo(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"CmdOrCtrl+,", "mod+,"},
		{"CmdOrCtrl+Shift+B", "mod+shift+b"},
		{"Alt+A", "alt+a"},
		{"Space", "space"},
		{"Escape", "escape"},
		{"Delete", "delete"},
		{"Backspace", "backspace"},
		{"Left", "left"},
		{"Right", "right"},
		{"Up", "up"},
		{"Down", "down"},
		{"CmdOrCtrl+=", "mod+="},
		{"CmdOrCtrl+-", "mod+-"},
		{"CmdOrCtrl+0", "mod+0"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := AcceleratorForNSGo(tc.in); got != tc.want {
			t.Fatalf("AcceleratorForNSGo(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestKeyEventToAccelerator(t *testing.T) {
	accel, ok := KeyEventToAccelerator(nsgocore.KeyEvent{
		Key:       "b",
		Modifiers: nsgocore.Modifiers{Platform: true, Shift: true},
	})
	if !ok || accel != "CmdOrCtrl+Shift+B" {
		t.Fatalf("CmdOrCtrl+Shift+B: got (%q, %v)", accel, ok)
	}

	accel, ok = KeyEventToAccelerator(nsgocore.KeyEvent{
		Key:       "a",
		Modifiers: nsgocore.Modifiers{Alt: true},
	})
	if !ok || accel != "Alt+A" {
		t.Fatalf("Alt+A: got (%q, %v)", accel, ok)
	}

	accel, ok = KeyEventToAccelerator(nsgocore.KeyEvent{Key: "escape"})
	if !ok || accel != "Escape" {
		t.Fatalf("Escape: got (%q, %v)", accel, ok)
	}

	if accel, ok = KeyEventToAccelerator(nsgocore.KeyEvent{
		Key:       "shift",
		Modifiers: nsgocore.Modifiers{Shift: true},
	}); ok || accel != "" {
		t.Fatalf("bare Shift should return (\"\", false), got (%q, %v)", accel, ok)
	}
}

func TestPrefsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	want := DefaultPrefs()
	want.UIStyleMode = UIStyleNative
	want.LayoutMode = "grid"
	want.FolderDisplayMode = FolderDisplayCanvas
	want.FolderStyleMode = FolderStyleRefined
	want.SidebarWidth = 260
	want.InspectorWidth = 340
	want.LightTheme = "sand-light"
	want.DarkTheme = "midnight-dark"
	want.ShowNames = false

	if err := SavePrefs(dir, want); err != nil {
		t.Fatalf("SavePrefs: %v", err)
	}
	got := LoadPrefs(dir)
	if got.UIStyleMode != want.UIStyleMode || got.LayoutMode != want.LayoutMode ||
		got.FolderDisplayMode != want.FolderDisplayMode ||
		got.FolderStyleMode != want.FolderStyleMode ||
		got.SidebarWidth != want.SidebarWidth || got.InspectorWidth != want.InspectorWidth ||
		got.LightTheme != want.LightTheme || got.DarkTheme != want.DarkTheme ||
		got.ShowNames != want.ShowNames {
		t.Fatalf("LoadPrefs mismatch:\ngot:  %+v\nwant: %+v", got, want)
	}
	if norm := NormalizePrefs(Prefs{FolderDisplayMode: "bogus"}); norm.FolderDisplayMode != FolderDisplayStrip {
		t.Fatalf("NormalizePrefs bogus FolderDisplayMode = %q, want %q", norm.FolderDisplayMode, FolderDisplayStrip)
	}
	if norm := NormalizePrefs(Prefs{FolderStyleMode: "bogus"}); norm.FolderStyleMode != FolderStyleSimple {
		t.Fatalf("NormalizePrefs bogus FolderStyleMode = %q, want %q", norm.FolderStyleMode, FolderStyleSimple)
	}
	if norm := NormalizePrefs(Prefs{VariantStyleMode: "bogus"}); norm.VariantStyleMode != VariantStyleCover {
		t.Fatalf("NormalizePrefs bogus VariantStyleMode = %q, want %q", norm.VariantStyleMode, VariantStyleCover)
	}
}

func TestSetupView_NoLibrary(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1100, 760))
	app.Find("id:setup-view")
	app.Find("id:setup-create-btn")
	app.Find("id:setup-open-btn")
	assertNoRawI18nKeys(t, "SetupView", app.Texts())
}

func TestWorkspaceMainView_BrowseSelectSearchPreview(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "Studio"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	sampleDir := t.TempDir()
	png1 := writeTestPNG(t, sampleDir, "sunset-study.png", 80, 40, color.RGBA{R: 230, G: 110, B: 40, A: 255})
	png2 := writeTestPNG(t, sampleDir, "mountain-sketch.png", 40, 80, color.RGBA{R: 60, G: 120, B: 210, A: 255})

	imported, err := svc.ImportFiles([]string{png1, png2})
	if err != nil {
		t.Fatalf("ImportFiles: %v", err)
	}
	if len(imported) != 2 {
		t.Fatalf("imported len = %d, want 2", len(imported))
	}
	if _, err := svc.CreateFolder("Concept Art", ""); err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(
		t,
		MainView(host, ws),
		nsgotest.Size(1280, 800),
		nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}),
	)
	app.Find("id:workspace-shell")
	app.Find("id:gallery-list")
	app.Find("text:Concept Art")

	var sunsetID, mountainID string
	for _, it := range imported {
		app.Find("id:gallery-item-" + it.ID)
		if it.Name == "sunset-study" || it.Filename == "sunset-study.png" {
			sunsetID = it.ID
		} else {
			mountainID = it.ID
		}
	}
	if sunsetID == "" || mountainID == "" {
		t.Fatalf("could not identify imported item IDs: %+v", imported)
	}

	app.Press("id:gallery-item-" + sunsetID)
	app.Find("id:inspector-detail")
	app.Press("id:inspector-rating-4")
	if got := ws.activeItem.Get(); got == nil || got.Rating != 4 {
		t.Fatalf("expected active item rating 4, got %+v", got)
	}

	if app.Exists("id:header-import-btn") {
		t.Fatal("expected standalone header-import-btn to be removed")
	}

	if app.Exists("id:header-zoom") {
		t.Fatal("expected header-zoom slider to be removed from desktop topbar")
	}
	if matches := app.Query("id:header-refresh-btn"); len(matches) != 0 {
		t.Fatalf("expected header-refresh-btn to be removed, got %d", len(matches))
	}

	app.Press("id:header-layout-btn")
	app.Press("id:layout-mode-grid")
	if got := ws.prefs.Get().LayoutMode; got != "grid" {
		t.Fatalf("layout mode = %q, want grid", got)
	}
	if persisted := LoadPrefs(dataDir); persisted.LayoutMode != "grid" {
		t.Fatalf("persisted layout mode = %q, want grid", persisted.LayoutMode)
	}
	app.Press("id:header-layout-btn")
	app.Press("id:layout-mode-list")
	if got := ws.prefs.Get().LayoutMode; got != "list" {
		t.Fatalf("layout mode = %q, want list", got)
	}
	app.Find("id:gallery-item-" + sunsetID)
	app.Press("id:header-layout-btn")
	app.Press("id:layout-mode-justified")
	if got := ws.prefs.Get().LayoutMode; got != "justified" {
		t.Fatalf("layout mode = %q, want justified", got)
	}

	app.Type("id:header-search", "sunset")
	app.Find("id:gallery-item-" + sunsetID)
	if app.Exists("id:gallery-item-" + mountainID) {
		t.Fatalf("expected mountain item %s to be filtered out when searching 'sunset'", mountainID)
	}
	app.Press("id:header-clear-search")
	app.Find("id:gallery-item-" + mountainID)

	app.Press("id:inspector-more-btn")
	app.Press("id:inspector-more-preview")
	app.Find("id:preview-overlay")
	app.Press("id:preview-close")
	if app.Exists("id:preview-overlay") {
		t.Fatal("expected preview-overlay to close after pressing preview-close")
	}
}

func TestWorkspace_FiltersTagsHistoryFilmstripAndI18n(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "FilterLab"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	sampleDir := t.TempDir()
	png1 := writeTestPNG(t, sampleDir, "wide-horizon.png", 96, 48, color.RGBA{R: 220, G: 90, B: 50, A: 255})
	png2 := writeTestPNG(t, sampleDir, "tall-tower.png", 48, 96, color.RGBA{R: 40, G: 130, B: 220, A: 255})

	imported, err := svc.ImportFiles([]string{png1, png2})
	if err != nil {
		t.Fatalf("ImportFiles: %v", err)
	}
	var wideID, tallID string
	for _, it := range imported {
		if strings.Contains(it.Filename, "wide") {
			wideID = it.ID
		} else {
			tallID = it.ID
		}
	}

	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1280, 820))
	app.Find("id:filter-bar")
	assertNoRawI18nKeys(t, "MainView-Initial", app.Texts())

	ws.SetFilters(func(f *applogic.Filters) {
		f.SetSingleValue(applogic.FilterOrientation, "landscape")
	})
	app.Settle()
	app.Find("id:gallery-item-" + wideID)
	if app.Exists("id:gallery-item-" + tallID) {
		t.Fatalf("expected tall item %s filtered out under landscape orientation", tallID)
	}
	app.Press("id:filter-manage-btn")
	app.Press("id:filter-reset")
	app.Find("id:gallery-item-" + tallID)

	app.Press("id:nav-tags")
	app.Find("id:tags-view")
	assertNoRawI18nKeys(t, "MainView-Tags", app.Texts())
	app.Press("id:tags-new-btn")
	app.Find("id:create-tag-dialog")
	app.Type("id:create-tag-name", "reference")
	app.Press("id:create-tag-submit")
	app.Find("id:tag-row-reference")

	if err := svc.AddTagToItem(wideID, "reference"); err != nil {
		t.Fatalf("AddTagToItem: %v", err)
	}
	ws.RefreshAll()
	app.Settle()
	app.Press("id:tag-open-reference")
	app.Find("id:gallery-item-" + wideID)
	if !ws.CanGoBack() {
		t.Fatal("expected history stack CanGoBack() == true after opening tag filter")
	}
	app.Press("id:header-back")
	app.Find("id:tags-view")
	if app.Exists("id:header-forward") || app.Exists("id:header-search") || app.Exists("id:header-zoom") {
		t.Fatal("expected minimal header without gallery controls on tags-view")
	}
	if !ws.CanGoForward() {
		t.Fatal("expected history stack CanGoForward() == true after navigating back")
	}
	ws.GoHistory(1)
	app.Settle()
	app.Find("id:header-forward")
	app.Find("id:gallery-item-" + wideID)

	ws.ClearFilters()
	app.Settle()
	app.Find("id:gallery-item-" + wideID)
	ws.OpenPreview(wideID)
	app.Settle()
	app.Find("id:preview-overlay")
	app.Find("id:preview-filmstrip")
	app.Find("id:preview-filmstrip-prev")
	app.Find("id:preview-filmstrip-next")
	app.Press("id:preview-zoom-menu-btn")
	app.Press("id:preview-fit")
	assertNoRawI18nKeys(t, "MainView-Preview", app.Texts())
	app.Press("id:preview-close")

	aboutApp := nsgotest.Start(t, AboutView(host), nsgotest.Size(420, 320))
	assertNoRawI18nKeys(t, "AboutView", aboutApp.Texts())
}

func TestWorkspace_FolderDeletePlanAndVariants(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "FoldersAndVariants"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	f1, err := svc.CreateFolder("FolderOne", "")
	if err != nil {
		t.Fatalf("CreateFolder F1: %v", err)
	}
	f2, err := svc.CreateFolder("FolderTwo", "")
	if err != nil {
		t.Fatalf("CreateFolder F2: %v", err)
	}

	sampleDir := t.TempDir()
	pA := writeTestPNG(t, sampleDir, "only-f1.png", 64, 64, color.RGBA{R: 200, G: 50, B: 50, A: 255})
	pB := writeTestPNG(t, sampleDir, "shared-f1-f2.png", 64, 64, color.RGBA{R: 50, G: 200, B: 50, A: 255})
	pC := writeTestPNG(t, sampleDir, "cover-page.png", 64, 64, color.RGBA{R: 50, G: 50, B: 200, A: 255})
	pD := writeTestPNG(t, sampleDir, "second-page.png", 64, 64, color.RGBA{R: 200, G: 200, B: 50, A: 255})
	imported, err := svc.ImportFiles([]string{pA, pB, pC, pD})
	if err != nil {
		t.Fatalf("ImportFiles: %v", err)
	}
	idByName := make(map[string]string, len(imported))
	for _, it := range imported {
		idByName[it.Filename] = it.ID
	}
	aID := idByName["only-f1.png"]
	bID := idByName["shared-f1-f2.png"]
	cID := idByName["cover-page.png"]
	dID := idByName["second-page.png"]

	if err := svc.AddItemToFolder(aID, f1.ID); err != nil {
		t.Fatalf("Add A->F1: %v", err)
	}
	if err := svc.AddItemToFolder(bID, f1.ID); err != nil {
		t.Fatalf("Add B->F1: %v", err)
	}
	if err := svc.AddItemToFolder(bID, f2.ID); err != nil {
		t.Fatalf("Add B->F2: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(
		t,
		MainView(host, ws),
		nsgotest.Size(1280, 800),
		nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}),
	)

	app.Press("id:nav-folder-" + f1.ID)
	app.Find("id:gallery-item-" + aID)
	app.Find("id:gallery-item-" + bID)
	ws.SelectItem(aID, false)
	ws.SelectItem(bID, true)
	app.Settle()
	app.Find("id:inspector-multi")
	ws.RequestDeleteSelected()
	app.Settle()

	app.Find("id:folder-delete-dialog")
	app.Find("id:folder-delete-unlink-only")
	app.Press("id:folder-delete-unlink-only")

	if app.Exists("id:gallery-item-" + bID) {
		t.Fatalf("expected multi-folder item %s unlinked from F1", bID)
	}
	app.Find("id:gallery-item-" + aID)
	if cnt, _ := svc.GetTrashCount(); cnt != 0 {
		t.Fatalf("expected trash count 0 after unlink-only, got %d", cnt)
	}

	ws.SelectItem(aID, false)
	app.Settle()
	ws.RequestDeleteSelected()
	app.Settle()
	app.Find("id:folder-delete-dialog")
	app.Press("id:folder-delete-confirm")
	if cnt, _ := svc.GetTrashCount(); cnt != 1 {
		t.Fatalf("expected trash count 1 after confirming last-folder delete, got %d", cnt)
	}

	app.Press("id:nav-all")
	ws.SelectItem(cID, false)
	ws.SelectItem(dID, true)
	app.Settle()
	app.Press("id:inspector-group-variants")

	app.Find("id:gallery-variant-toggle-" + cID)
	if app.Exists("id:gallery-item-" + dID) {
		t.Fatalf("expected variant %s hidden under collapsed cover %s", dID, cID)
	}
	ws.SavePrefs(func(p *Prefs) { p.InspectorOpen = false })
	app.Settle()
	app.Press("id:gallery-variant-toggle-" + cID)
	if ws.IsInspectorOpen() {
		t.Fatal("expected inspector to stay closed when opening floating gallery pages overlay")
	}
	app.Find("id:gallery-pages-overlay-" + cID)
	app.Find("id:gallery-item-" + dID)
	if !app.Find("id:gallery-list").Scroll.Behavior.NoScroll {
		t.Fatal("expected gallery scroll to be locked while pages overlay is open")
	}
	app.Press("id:gallery-pages-backdrop")
	if app.Exists("id:gallery-pages-overlay-" + cID) {
		t.Fatal("expected floating gallery pages overlay to close on backdrop click")
	}
	if app.Find("id:gallery-list").Scroll.Behavior.NoScroll {
		t.Fatal("expected gallery scroll to unlock after closing pages overlay")
	}

	ws.OpenInspectorPages(cID)
	app.Settle()
	if !ws.IsInspectorOpen() {
		t.Fatal("expected inspector to open when calling OpenInspectorPages")
	}
	app.Find("id:inspector-pages-tab")
	app.Find("id:inspector-variant-" + dID)
	if app.Exists("id:inspector-variant-add-btn") {
		t.Fatal("expected duplicate header add-page button to be removed")
	}
	app.Find("id:inspector-pages-drop")
}

func TestWorkspace_ContextMenusAndLibrarySwitcher(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "MenuLab"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	folder, err := svc.CreateFolder("Shots", "")
	if err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(
		t,
		MainView(host, ws),
		nsgotest.Size(1280, 800),
		nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}),
	)
	app.Find("id:gallery-container")

	if got := ws.prefs.Get().UIStyleMode; got != UIStyleDefault {
		t.Fatalf("default UIStyleMode = %q, want %q", got, UIStyleDefault)
	}
	if got := ws.prefs.Get().MotionMode; got != MotionDefault {
		t.Fatalf("default MotionMode = %q, want %q", got, MotionDefault)
	}
	app.RightClick("id:gallery-container")
	app.Settle()
	app.Find("role:menu")
	app.Press("Refresh")
	app.Settle()

	ws.SavePrefs(func(p *Prefs) { p.UIStyleMode = UIStyleNative })
	app.Settle()

	app.RightClick("id:gallery-container")
	app.ChoosePopup("Layout", "List")
	if got := ws.prefs.Get().LayoutMode; got != "list" {
		t.Fatalf("layout mode after empty-gallery popup = %q, want list", got)
	}

	sampleDir := t.TempDir()
	pngPath := writeTestPNG(t, sampleDir, "menu-sample.png", 64, 48, color.RGBA{R: 100, G: 180, B: 240, A: 255})
	imported, err := svc.ImportFiles([]string{pngPath})
	if err != nil || len(imported) != 1 {
		t.Fatalf("ImportFiles: len=%d err=%v", len(imported), err)
	}
	itemID := imported[0].ID
	ws.RefreshAll()
	app.Settle()

	app.Find("id:gallery-item-" + itemID)
	app.RightClick("id:gallery-item-" + itemID)
	app.ChoosePopup("Layout", "Grid")
	if got := ws.prefs.Get().LayoutMode; got != "grid" {
		t.Fatalf("layout mode after item popup = %q, want grid", got)
	}

	app.RightClick("id:gallery-item-" + itemID)
	app.ChoosePopup("Move to trash")
	if cnt, _ := svc.GetTrashCount(); cnt != 1 {
		t.Fatalf("trash count after item context menu = %d, want 1", cnt)
	}

	app.RightClick("id:folder-" + folder.ID)
	app.ChoosePopup("Rename...")
	app.Find("id:rename-folder-dialog")
	app.Press("text:Cancel")
	if app.Exists("id:rename-folder-dialog") {
		t.Fatal("expected rename-folder-dialog to close on Cancel")
	}

	app.Press("id:sidebar-library-switcher")
	app.Find("id:switcher-search")
	app.Find("id:switcher-create-new")
	app.Find("id:switcher-open-existing")
	assertNoRawI18nKeys(t, "LibrarySwitcher", app.Texts())
}

func TestSettingsAndLogsViews(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	initialVib := svc.GetVibrancyEnabled()
	settingsApp := nsgotest.Start(t, SettingsView(host, ws), nsgotest.Size(960, 680))
	settingsApp.Find("id:settings-view")
	settingsApp.Find("id:settings-surface")
	assertNoRawI18nKeys(t, "SettingsView", settingsApp.Texts())
	settingsApp.Press("id:settings-vibrancy")
	if svc.GetVibrancyEnabled() == initialVib {
		t.Fatalf("expected vibrancy switch press to toggle GetVibrancyEnabled (stayed %v)", initialVib)
	}

	settingsApp.Press("text:Shortcuts")
	settingsApp.Find("id:settings-shortcuts-reset")
	assertNoRawI18nKeys(t, "SettingsView-Shortcuts", settingsApp.Texts())
	settingsApp.Press("id:shortcut-edit-" + core.ShortcutCaptureArea)
	settingsApp.Find("id:shortcut-recorder-dialog")
	settingsApp.Find("id:shortcut-capture")
	settingsApp.Press("text:Cancel")
	if settingsApp.Exists("id:shortcut-recorder-dialog") {
		t.Fatal("expected shortcut-recorder-dialog to close on Cancel")
	}

	core.RecordLog("info", "ui", "NSGo logs verification", "detail-ok", 0)
	logsApp := nsgotest.Start(t, LogsView(host, svc), nsgotest.Size(920, 640))
	logsApp.Find("id:logs-view")
	logsApp.Find("id:logs-list")
	logsApp.Find("text:NSGo logs verification")
	assertNoRawI18nKeys(t, "LogsView", logsApp.Texts())
}

func TestPreviewSizingSelectionAndPluginWebView(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "PreviewLab"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	pluginDir := filepath.Join(dataDir, "plugins", "test.svg-preview")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatalf("MkdirAll plugin: %v", err)
	}
	manifestJSON := `{
  "id": "test.svg-preview",
  "name": "Test SVG Preview",
  "version": "1.0.0",
  "kind": "preview",
  "priority": 90,
  "extensions": ["svg"],
  "mimePrefixes": ["image/svg+xml"],
  "supportsZoom": true,
  "capabilities": ["preview"],
  "permissions": {"assets": ["read"]},
  "preview": {"renderer": "webview", "entry": "view.html"}
}`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifestJSON), 0o644); err != nil {
		t.Fatalf("WriteFile plugin.json: %v", err)
	}
	viewHTML := `<!doctype html><html><body><div id="svg-host">plugin-ok</div></body></html>`
	if err := os.WriteFile(filepath.Join(pluginDir, "view.html"), []byte(viewHTML), 0o644); err != nil {
		t.Fatalf("WriteFile view.html: %v", err)
	}

	sampleDir := t.TempDir()
	pngPath := writeTestPNG(t, sampleDir, "photo.png", 320, 180, color.RGBA{R: 20, G: 160, B: 220, A: 255})
	mdPath := filepath.Join(sampleDir, "readme.md")
	mdContent := "# Preview Title\nBody line from markdown asset"
	if err := os.WriteFile(mdPath, []byte(mdContent), 0o644); err != nil {
		t.Fatalf("WriteFile md: %v", err)
	}
	svgPath := filepath.Join(sampleDir, "vector.svg")
	svgContent := `<svg xmlns="http://www.w3.org/2000/svg" width="120" height="80"><rect width="120" height="80" fill="#ff5500"/></svg>`
	if err := os.WriteFile(svgPath, []byte(svgContent), 0o644); err != nil {
		t.Fatalf("WriteFile svg: %v", err)
	}

	imported, err := svc.ImportFiles([]string{pngPath, mdPath, svgPath})
	if err != nil {
		t.Fatalf("ImportFiles: %v", err)
	}
	idsByExt := make(map[string]string, len(imported))
	for _, it := range imported {
		idsByExt[strings.ToLower(strings.TrimPrefix(it.Extension, "."))] = it.ID
	}
	pngID := idsByExt["png"]
	mdID := idsByExt["md"]
	svgID := idsByExt["svg"]
	if pngID == "" || mdID == "" || svgID == "" {
		t.Fatalf("missing imported test assets: %+v", idsByExt)
	}

	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview", "markdown-preview")
	host.pluginHost.SetEnabled("test.svg-preview", true)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(
		t,
		MainView(host, ws),
		nsgotest.Size(1280, 820),
		nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}),
	)

	app.Press("id:gallery-item-" + pngID)
	outerItem := app.Find("id:gallery-item-" + pngID)
	if outerItem.Style.BorderWidth != 0 {
		t.Fatalf("expected outer gallery item borderWidth 0, got %v", outerItem.Style.BorderWidth)
	}
	thumbRing := app.Find("id:gallery-thumb-ring-" + pngID)
	if thumbRing.Style.BorderWidth != 2 || thumbRing.Style.BorderColor == 0 || thumbRing.Style.BorderColor == nsgocore.Transparent {
		t.Fatalf("expected selected thumbnail border highlight, got width=%v color=%v", thumbRing.Style.BorderWidth, thumbRing.Style.BorderColor)
	}
	otherRing := app.Find("id:gallery-thumb-ring-" + mdID)
	if otherRing.Style.BorderWidth != 0 || otherRing.Style.BorderColor != nsgocore.Transparent {
		t.Fatalf("expected unselected thumbnail ring borderless & transparent, got width=%v color=%v", otherRing.Style.BorderWidth, otherRing.Style.BorderColor)
	}
	labelPill := app.Find("id:gallery-label-" + pngID)
	if labelPill.Style.Background != nsgocore.Transparent {
		t.Fatalf("expected selected filename pill background Transparent, got %v", labelPill.Style.Background)
	}
	otherLabel := app.Find("id:gallery-label-" + mdID)
	if otherLabel.Style.Background != nsgocore.Transparent {
		t.Fatalf("expected unselected filename pill background Transparent, got %v", otherLabel.Style.Background)
	}

	app.Post(func() { ws.SavePrefs(func(p *Prefs) { p.LayoutMode = "list" }) })
	app.Settle()
	listOuter := app.Find("id:gallery-item-" + pngID)
	if listOuter.Style.BorderWidth != 0 || listOuter.Style.Background == 0 || listOuter.Style.Background == nsgocore.Transparent {
		t.Fatalf("expected selected list row outer box hover-style background without border, got border=%v bg=%v", listOuter.Style.BorderWidth, listOuter.Style.Background)
	}
	otherListOuter := app.Find("id:gallery-item-" + mdID)
	if otherListOuter.Style.BorderWidth != 0 || (otherListOuter.Style.Background != 0 && otherListOuter.Style.Background != nsgocore.Transparent) {
		t.Fatalf("expected unselected list row outer box unhighlighted, got border=%v bg=%v", otherListOuter.Style.BorderWidth, otherListOuter.Style.Background)
	}
	listRing := app.Find("id:gallery-thumb-ring-" + pngID)
	if listRing.Style.BorderWidth != 0 || listRing.Style.BorderColor != nsgocore.Transparent {
		t.Fatalf("expected selected list thumbnail ring borderless & transparent, got width=%v color=%v", listRing.Style.BorderWidth, listRing.Style.BorderColor)
	}
	otherListRing := app.Find("id:gallery-thumb-ring-" + mdID)
	if otherListRing.Style.BorderWidth != 0 || otherListRing.Style.BorderColor != nsgocore.Transparent {
		t.Fatalf("expected unselected list thumbnail ring borderless & transparent, got width=%v color=%v", otherListRing.Style.BorderWidth, otherListRing.Style.BorderColor)
	}
	listLabel := app.Find("id:gallery-label-" + pngID)
	if listLabel.Style.Background != nsgocore.Transparent {
		t.Fatalf("expected selected list filename pill background Transparent, got %v", listLabel.Style.Background)
	}

	ws.OpenPreview(pngID)
	app.WaitUntil(3*time.Second, func() bool {
		return app.Exists("id:preview-image")
	})
	stage := app.Find("id:preview-stage")
	stageSize := stage.Bounds().Size
	if stageSize.Width <= 100 || stageSize.Height <= 100 {
		t.Fatalf("expected non-collapsed preview-stage bounds, got %+v", stageSize)
	}
	imgView := app.Find("id:preview-image")
	baseImgSize := imgView.Bounds().Size
	if baseImgSize.Width <= 0 || baseImgSize.Height <= 0 {
		t.Fatalf("expected positive preview-image bounds, got %+v", baseImgSize)
	}
	app.Press("id:preview-zoom-in")
	zoomedImgSize := app.Find("id:preview-image").Bounds().Size
	if zoomedImgSize.Width <= baseImgSize.Width || zoomedImgSize.Height <= baseImgSize.Height {
		t.Fatalf("expected zoom-in to enlarge preview-image bounds: base=%+v zoomed=%+v", baseImgSize, zoomedImgSize)
	}
	if ctrl := ws.previewController(); ctrl == nil {
		t.Fatal("expected active preview controller")
	} else {
		ctrl.SetZoom(10.0)
		app.Settle()
		if got := ws.previewZoom.Get(); got != 8.0 {
			t.Fatalf("expected preview zoom clamped to 8.0 (800%%), got %v", got)
		}
		app.Find("text:800%")
		app.Press("id:preview-zoom-menu-btn")
		app.Find("id:preview-zoom-preset-20")
		app.Find("id:preview-zoom-preset-800")
		app.Press("id:preview-zoom-preset-20")
		if got := ws.previewZoom.Get(); math.Abs(got-0.20) > 1e-4 {
			t.Fatalf("expected preview zoom set to 0.20 (20%%), got %v", got)
		}
		app.Press("id:preview-zoom-menu-btn")
		app.Press("id:preview-fit")
	}

	ws.OpenPreview(mdID)
	app.WaitUntil(3*time.Second, func() bool {
		return app.Exists("id:preview-document")
	})
	docView := app.Find("id:preview-document")
	if docView.Bounds().Size.Width <= 100 || docView.Bounds().Size.Height <= 100 {
		t.Fatalf("expected non-collapsed preview-document bounds, got %+v", docView.Bounds().Size)
	}
	app.Find("text:Preview Title")

	ws.OpenPreview(svgID)
	app.Settle()
	webView := app.Find("id:preview-plugin-webview")
	if webView.Bounds().Size.Width <= 100 || webView.Bounds().Size.Height <= 100 {
		t.Fatalf("expected non-collapsed preview-plugin-webview bounds, got %+v", webView.Bounds().Size)
	}
	handler := webView.Web.SchemeHandlers["bowerplugin"]
	if handler == nil {
		t.Fatal("expected bowerplugin scheme handler registered on preview-plugin-webview")
	}
	htmlResp := handler(&nsgocore.WebSchemeRequest{URL: "bowerplugin://localhost/view.html", Method: "GET"})
	if htmlResp == nil || htmlResp.Status != 200 || !strings.Contains(string(htmlResp.Body), "plugin-ok") {
		t.Fatalf("unexpected bowerplugin view.html response: %+v", htmlResp)
	}
	assetResp := handler(&nsgocore.WebSchemeRequest{URL: "bowerplugin://localhost/_api/asset/raw", Method: "GET"})
	if assetResp == nil || assetResp.Status != 200 || !strings.Contains(string(assetResp.Body), "<svg") {
		t.Fatalf("unexpected bowerplugin /_api/asset/raw response: %+v", assetResp)
	}
}

func TestLibrarySwitcher_StableOrderAndDragReorder(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libRoot := t.TempDir()
	alpha, err := svc.CreateLibrary(filepath.Join(libRoot, "one"), "Alpha")
	if err != nil {
		t.Fatalf("CreateLibrary Alpha: %v", err)
	}
	beta, err := svc.CreateLibrary(filepath.Join(libRoot, "two"), "Beta")
	if err != nil {
		t.Fatalf("CreateLibrary Beta: %v", err)
	}
	gamma, err := svc.CreateLibrary(filepath.Join(libRoot, "three"), "Gamma")
	if err != nil {
		t.Fatalf("CreateLibrary Gamma: %v", err)
	}
	_ = alpha
	_ = beta
	_ = gamma

	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(
		t,
		MainView(host, ws),
		nsgotest.Size(1280, 800),
		nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}),
	)

	initial := ws.OrderedLibraryRefs()
	if len(initial) != 3 {
		t.Fatalf("expected 3 ordered libraries, got %d (%+v)", len(initial), initial)
	}
	beforeIDs := []string{initial[0].ID, initial[1].ID, initial[2].ID}

	app.Press("id:sidebar-library-switcher")
	for _, id := range beforeIDs {
		app.Find("id:switcher-lib-" + id)
		app.Find("id:switcher-lib-drag-" + id)
	}

	pickID := beforeIDs[len(beforeIDs)-1]
	if cur := ws.library.Get(); cur != nil && cur.ID == pickID {
		pickID = beforeIDs[0]
	}
	app.Press("id:switcher-lib-" + pickID)
	if cur := ws.library.Get(); cur == nil || cur.ID != pickID {
		t.Fatalf("expected active library switched to %q, got %+v", pickID, cur)
	}
	afterSwitch := ws.OrderedLibraryRefs()
	afterSwitchIDs := []string{afterSwitch[0].ID, afterSwitch[1].ID, afterSwitch[2].ID}
	if strings.Join(afterSwitchIDs, ",") != strings.Join(beforeIDs, ",") {
		t.Fatalf("switching libraries reshuffled order: got %v, want %v", afterSwitchIDs, beforeIDs)
	}

	app.Press("id:sidebar-library-switcher")
	app.Find("id:switcher-lib-" + beforeIDs[0])
	app.Pan("id:switcher-lib-"+beforeIDs[0], nsgocore.Point{Y: 16}, nsgocore.Point{Y: 80})

	reordered := ws.OrderedLibraryRefs()
	gotOrder := []string{reordered[0].ID, reordered[1].ID, reordered[2].ID}
	wantOrder := []string{beforeIDs[1], beforeIDs[2], beforeIDs[0]}
	if strings.Join(gotOrder, ",") != strings.Join(wantOrder, ",") {
		t.Fatalf("drag reorder got %v, want %v", gotOrder, wantOrder)
	}
	if persisted := LoadPrefs(dataDir).LibraryOrder; strings.Join(persisted, ",") != strings.Join(wantOrder, ",") {
		t.Fatalf("persisted LibraryOrder = %v, want %v", persisted, wantOrder)
	}

	app.Type("id:switcher-search", "Beta")
	if app.Exists("id:switcher-lib-drag-" + pickID) {
		t.Fatal("expected drag handle hidden while filtering switcher search")
	}
	app.Find("id:switcher-lib-" + pickID)
	app.Find("id:switcher-lib-" + beta.ID)
	if app.Exists("id:switcher-lib-" + gamma.ID) {
		t.Fatal("expected non-matching inactive library Gamma filtered out of switcher search")
	}
}

func TestSettings_MacOSLiquidGlassFollowsNativeUIStyle(t *testing.T) {
	{
		_, svc, dataDir := setupIsolatedService(t)
		host := NewTestHost(svc, dataDir)
		core.AttachHost(svc, host)
		ws := NewWorkspace(host, svc)

		app := nsgotest.Start(
			t,
			SettingsView(host, ws),
			nsgotest.Size(960, 680),
			nsgotest.Environment(nsgocore.Environment{
				OS:        nsgocore.OSMacOS,
				Idiom:     nsgocore.IdiomDesktop,
				OSVersion: nsgocore.OSVersion{Major: 26, Minor: 0},
			}),
		)
		if app.Exists("id:settings-liquid-glass") {
			t.Fatal("did not expect standalone settings-liquid-glass toggle")
		}
		app.Find("id:settings-ui-style")
		assertNoRawI18nKeys(t, "SettingsView-MacOSGlass", app.Texts())
	}

	for _, tc := range []struct {
		name string
		os   nsgocore.OS
	}{
		{"windows", nsgocore.OSWindows},
		{"linux", nsgocore.OSLinux},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, svc, dataDir := setupIsolatedService(t)
			libParent := t.TempDir()
			if _, err := svc.CreateLibrary(libParent, "NonMacGlassLab"); err != nil {
				t.Fatalf("CreateLibrary: %v", err)
			}
			host := NewTestHost(svc, dataDir)
			host.UpdatePrefs(func(p *Prefs) { p.UIStyleMode = UIStyleNative })
			core.AttachHost(svc, host)
			ws := NewWorkspace(host, svc)

			app := nsgotest.Start(
				t,
				MainView(host, ws),
				nsgotest.Size(1280, 800),
				nsgotest.Environment(nsgocore.Environment{
					OS:    tc.os,
					Idiom: nsgocore.IdiomDesktop,
				}),
			)
			if v := app.Find("id:header-search"); v.Style.Glass != nsgocore.GlassNone {
				t.Fatalf("non-macOS (%s) header-search Glass = %v, want GlassNone", tc.name, v.Style.Glass)
			}
		})
	}

	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "GlassLab"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	mainApp := nsgotest.Start(
		t,
		MainView(host, ws),
		nsgotest.Size(1280, 800),
		nsgotest.Environment(nsgocore.Environment{
			OS:        nsgocore.OSMacOS,
			Idiom:     nsgocore.IdiomDesktop,
			OSVersion: nsgocore.OSVersion{Major: 26, Minor: 0},
		}),
	)

	if v := mainApp.Find("id:header-leading-group"); v.Style.Glass != nsgocore.GlassNone {
		t.Fatalf("initial header-leading-group Glass = %v, want GlassNone", v.Style.Glass)
	}
	if v := mainApp.Find("id:header-actions-group"); v.Style.Glass != nsgocore.GlassNone {
		t.Fatalf("initial header-actions-group Glass = %v, want GlassNone", v.Style.Glass)
	}
	if v := mainApp.Find("id:header-search"); v.Style.Glass != nsgocore.GlassNone {
		t.Fatalf("initial header-search Glass = %v, want GlassNone", v.Style.Glass)
	}
	if v := mainApp.Find("id:filter-bar"); v.Style.Glass != nsgocore.GlassNone {
		t.Fatalf("initial filter-bar Glass = %v, want GlassNone", v.Style.Glass)
	}

	mainApp.Post(func() {
		ws.SavePrefs(func(p *Prefs) { p.UIStyleMode = UIStyleNative })
	})
	mainApp.Settle()

	if v := mainApp.Find("id:header-leading-group"); v.Style.Glass != nsgocore.GlassRegular {
		t.Fatalf("native UIStyleMode header-leading-group Glass = %v, want GlassRegular", v.Style.Glass)
	} else if v.Style.CornerRadius < 999 {
		t.Fatalf("native UIStyleMode header-leading-group CornerRadius = %v, want full pill radius", v.Style.CornerRadius)
	}
	if v := mainApp.Find("id:header-actions-group"); v.Style.Glass != nsgocore.GlassRegular {
		t.Fatalf("native UIStyleMode header-actions-group Glass = %v, want GlassRegular", v.Style.Glass)
	} else if v.Style.CornerRadius < 999 {
		t.Fatalf("native UIStyleMode header-actions-group CornerRadius = %v, want full pill radius", v.Style.CornerRadius)
	}
	if v := mainApp.Find("id:header-layout-btn"); v.Style.Glass != nsgocore.GlassNone {
		t.Fatalf("native UIStyleMode header-layout-btn Glass = %v, want GlassNone", v.Style.Glass)
	}
	if v := mainApp.Find("id:header-search"); v.Style.Glass != nsgocore.GlassNone {
		t.Fatalf("native UIStyleMode header-search Glass = %v, want GlassNone", v.Style.Glass)
	}
	if v := mainApp.Find("id:filter-bar"); v.Style.Glass != nsgocore.GlassNone {
		t.Fatalf("native UIStyleMode filter-bar Glass = %v, want GlassNone", v.Style.Glass)
	}
	if v := mainApp.Find("id:filter-manage"); v.Style.Glass != nsgocore.GlassRegular {
		t.Fatalf("native UIStyleMode filter-manage Glass = %v, want GlassRegular", v.Style.Glass)
	} else if v.Style.CornerRadius < 999 {
		t.Fatalf("native UIStyleMode filter-manage CornerRadius = %v, want full pill radius", v.Style.CornerRadius)
	}
	mainApp.Press("id:sidebar-library-switcher")
	if v := mainApp.Find("id:sidebar-library-switcher"); v.Style.Glass != nsgocore.GlassNone {
		t.Fatalf("native UIStyleMode sidebar-library-switcher Glass = %v, want GlassNone", v.Style.Glass)
	}

	mainApp.Post(func() {
		ws.SavePrefs(func(p *Prefs) { p.UIStyleMode = UIStyleDefault })
	})
	mainApp.Settle()

	if v := mainApp.Find("id:header-leading-group"); v.Style.Glass != nsgocore.GlassNone {
		t.Fatalf("default UIStyleMode header-leading-group Glass = %v, want GlassNone", v.Style.Glass)
	}
	if v := mainApp.Find("id:header-actions-group"); v.Style.Glass != nsgocore.GlassNone {
		t.Fatalf("default UIStyleMode header-actions-group Glass = %v, want GlassNone", v.Style.Glass)
	}
	if v := mainApp.Find("id:header-search"); v.Style.Glass != nsgocore.GlassNone {
		t.Fatalf("default UIStyleMode header-search Glass = %v, want GlassNone", v.Style.Glass)
	}
	if v := mainApp.Find("id:filter-bar"); v.Style.Glass != nsgocore.GlassNone {
		t.Fatalf("default UIStyleMode filter-bar Glass = %v, want GlassNone", v.Style.Glass)
	}
}

func TestHostWindowMaterialScopeAndLiquidGlassIsolation(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)

	nsgotest.Start(
		t,
		func(cx *nsgocore.Scope) nsgocore.Node {
			host.BindScope(cx)
			return nsgocore.View{}
		},
		nsgotest.Size(400, 300),
		nsgotest.Environment(nsgocore.Environment{
			OS:        nsgocore.OSMacOS,
			Idiom:     nsgocore.IdiomDesktop,
			OSVersion: nsgocore.OSVersion{Major: 26, Minor: 0},
		}),
	)

	_ = svc.SetVibrancyEnabled(false)
	host.ApplyVibrancy(false)
	host.UpdatePrefs(func(p *Prefs) { p.UIStyleMode = UIStyleNative })
	for _, key := range []string{"main", "main-1", "settings", "logs", "setup", "about"} {
		if got := host.windowMaterialFor(key); got != desktop.WindowMaterialNone {
			t.Fatalf("vibrancy=off, uiStyle=native: windowMaterialFor(%q) = %v, want WindowMaterialNone", key, got)
		}
	}

	host.ApplyVibrancy(true)
	for _, key := range []string{"logs", "setup", "about"} {
		if got := host.windowMaterialFor(key); got != desktop.WindowMaterialNone {
			t.Fatalf("vibrancy=on: secondary windowMaterialFor(%q) = %v, want WindowMaterialNone", key, got)
		}
	}
	for _, key := range []string{"main", "main-1", "main-2", "settings"} {
		if got := host.windowMaterialFor(key); got != desktop.WindowMaterialSidebar {
			t.Fatalf("vibrancy=on: windowMaterialFor(%q) = %v, want WindowMaterialSidebar", key, got)
		}
	}
}

func TestUpdatePrefsSkipsThemeBumpForLayoutPrefs(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)

	nsgotest.Start(
		t,
		func(cx *nsgocore.Scope) nsgocore.Node {
			host.BindScope(cx)
			return nsgocore.View{}
		},
		nsgotest.Size(400, 300),
	)

	initialVer := host.themeVer.Get()

	host.UpdatePrefs(func(p *Prefs) {
		p.SidebarOpen = false
		p.SidebarWidth = 280
		p.InspectorOpen = true
		p.InspectorWidth = 310
	})
	if got := host.themeVer.Get(); got != initialVer {
		t.Fatalf("themeVer bumped on sidebar/inspector prefs change: got %d, want %d", got, initialVer)
	}

	host.UpdatePrefs(func(p *Prefs) {
		p.UIStyleMode = UIStyleNative
	})
	if got := host.themeVer.Get(); got != initialVer+1 {
		t.Fatalf("themeVer did not bump on UIStyleMode change: got %d, want %d", got, initialVer+1)
	}
}

func TestGalleryRowSnapshotEquality(t *testing.T) {
	base := galleryGridRowSnap{
		langVer:   1,
		showNames: true,
		height:    180,
		tiles: []galleryTileSnap{
			{
				tile:    uikit.GalleryTile{Index: 0, ID: "a", Width: 200, Height: 180},
				item:    core.Item{ID: "a", Name: "alpha"},
				imgPath: "/tmp/a.jpg",
			},
		},
	}
	if !equalGalleryGridRowSnap(base, base) {
		t.Fatalf("identical galleryGridRowSnap should be equal")
	}
	diffImg := base
	diffImg.tiles = append([]galleryTileSnap(nil), base.tiles...)
	diffImg.tiles[0].imgPath = "/tmp/a_thumb.jpg"
	if equalGalleryGridRowSnap(base, diffImg) {
		t.Fatalf("galleryGridRowSnap with changed imgPath should not be equal")
	}
	diffWidth := base
	diffWidth.tiles = append([]galleryTileSnap(nil), base.tiles...)
	diffWidth.tiles[0].tile.Width = 220
	if equalGalleryGridRowSnap(base, diffWidth) {
		t.Fatalf("galleryGridRowSnap with changed tile width should not be equal")
	}
}

func TestPerfPresetsAndTransitions(t *testing.T) {
	p := DefaultPrefs()
	if !p.EnableTransitions {
		t.Fatalf("DefaultPrefs EnableTransitions = false, want true")
	}
	if !p.PerfScrollPlaceholder {
		t.Fatalf("DefaultPrefs PerfScrollPlaceholder = false, want true")
	}
	if p.PerfScrollPlaceholderStyle != ScrollPlaceholderDominant {
		t.Fatalf("DefaultPrefs PerfScrollPlaceholderStyle = %q, want %q", p.PerfScrollPlaceholderStyle, ScrollPlaceholderDominant)
	}
	if got := NormalizePrefs(Prefs{PerfScrollPlaceholderStyle: "bad"}).PerfScrollPlaceholderStyle; got != ScrollPlaceholderDominant {
		t.Fatalf("NormalizePrefs invalid style = %q, want %q", got, ScrollPlaceholderDominant)
	}
	if got := NormalizePrefs(Prefs{PerfScrollPlaceholderStyle: ScrollPlaceholderSkeleton}).PerfScrollPlaceholderStyle; got != ScrollPlaceholderSkeleton {
		t.Fatalf("NormalizePrefs skeleton style = %q, want %q", got, ScrollPlaceholderSkeleton)
	}
	if got := detectPerfProfile(p); got != "balanced" {
		t.Fatalf("detectPerfProfile(DefaultPrefs) = %q, want balanced", got)
	}

	applyPerfPreset(&p, "low-memory")
	if got := detectPerfProfile(p); got != "low-memory" {
		t.Fatalf("detectPerfProfile(low-memory) = %q, want low-memory", got)
	}
	if p.EnableTransitions {
		t.Fatalf("low-memory preset should disable EnableTransitions")
	}
	if !p.PerfScrollPlaceholder {
		t.Fatalf("low-memory preset should enable PerfScrollPlaceholder")
	}

	applyPerfPreset(&p, "high-performance")
	if got := detectPerfProfile(p); got != "high-performance" {
		t.Fatalf("detectPerfProfile(high-performance) = %q, want high-performance", got)
	}
	if !p.EnableTransitions {
		t.Fatalf("high-performance preset should enable EnableTransitions")
	}
	if p.PerfScrollPlaceholder {
		t.Fatalf("high-performance preset should disable PerfScrollPlaceholder")
	}

	p.PerfScrollPlaceholder = true
	if got := detectPerfProfile(p); got != "custom" {
		t.Fatalf("detectPerfProfile after toggling PerfScrollPlaceholder = %q, want custom", got)
	}
	p.PerfScrollPlaceholder = false
	p.EnableTransitions = false
	if got := detectPerfProfile(p); got != "custom" {
		t.Fatalf("detectPerfProfile after toggling EnableTransitions = %q, want custom", got)
	}
}

func TestEffectiveMemoryLimitBytesAndNormalizePrefs(t *testing.T) {
	def := DefaultPrefs()
	if !def.PerfMemoryReclaim {
		t.Fatalf("DefaultPrefs PerfMemoryReclaim = false, want true")
	}
	if def.PerfMemoryLimitMB != 128 {
		t.Fatalf("DefaultPrefs PerfMemoryLimitMB = %d, want 128", def.PerfMemoryLimitMB)
	}

	low := NormalizePrefs(Prefs{PerfMemoryLimitMB: 64})
	if low.PerfMemoryLimitMB != minPerfMemoryLimitMB {
		t.Fatalf("NormalizePrefs(64) = %d, want %d", low.PerfMemoryLimitMB, minPerfMemoryLimitMB)
	}
	if got := NormalizePrefs(Prefs{PerfMemoryLimitMB: 96}).PerfMemoryLimitMB; got != 96 {
		t.Fatalf("NormalizePrefs(96) = %d, want 96", got)
	}
	if got := NormalizePrefs(Prefs{PerfMemoryLimitMB: 0}).PerfMemoryLimitMB; got != 0 {
		t.Fatalf("NormalizePrefs(0) = %d, want 0", got)
	}
	if got := NormalizePrefs(Prefs{PerfMemoryLimitMB: 1024}).PerfMemoryLimitMB; got != 1024 {
		t.Fatalf("NormalizePrefs(1024) = %d, want 1024", got)
	}

	if got := effectiveMemoryLimitBytes(0, 100<<20, 20<<20); got != math.MaxInt64 {
		t.Fatalf("effectiveMemoryLimitBytes(0) = %d, want MaxInt64", got)
	}
	if got := effectiveMemoryLimitBytes(128, 30<<20, 20<<20); got != 128<<20 {
		t.Fatalf("effectiveMemoryLimitBytes(128, 30M, 20M) = %d, want %d", got, 128<<20)
	}
	if got := effectiveMemoryLimitBytes(128, 120<<20, 40<<20); got != 236<<20 {
		t.Fatalf("effectiveMemoryLimitBytes(128, 120M, 40M) = %d, want %d", got, 236<<20)
	}
	if got := effectiveMemoryLimitBytes(256, math.MaxUint64, 0); got != math.MaxInt64 {
		t.Fatalf("effectiveMemoryLimitBytes overflow = %d, want MaxInt64", got)
	}
}

func TestWorkspace_DragItemIDsFollowSelection(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(900, 600))
	_ = app

	ws.setItemsResult([]core.Item{
		{ID: "a", Name: "a.jpg"},
		{ID: "b", Name: "b.png"},
		{ID: "c", Name: "c.mp3"},
	}, 3, 0)
	ws.SetSelection([]string{"a"})
	if got := fmt.Sprint(ws.DragItemIDs("a")); got != "[a]" {
		t.Fatalf("single drag IDs = %s, want [a]", got)
	}

	ws.SetSelection([]string{"b", "a"})
	if got := fmt.Sprint(ws.DragItemIDs("b")); got != "[a b]" {
		t.Fatalf("multi drag IDs = %s, want [a b]", got)
	}

	if got := fmt.Sprint(ws.DragItemIDs("c")); got != "[c]" {
		t.Fatalf("outside drag IDs = %s, want [c]", got)
	}
}

func TestBuildDragPreview_SingleAndStacked(t *testing.T) {
	makeSolid := func(w, h int, c color.NRGBA) image.Image {
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				img.SetNRGBA(x, y, c)
			}
		}
		return img
	}
	load := func(it core.Item) image.Image {
		switch it.ID {
		case "1":
			return makeSolid(320, 200, color.NRGBA{220, 60, 60, 255})
		case "2":
			return makeSolid(200, 320, color.NRGBA{60, 180, 90, 255})
		default:
			return makeSolid(160, 160, color.NRGBA{60, 120, 220, 255})
		}
	}

	single := drag.BuildPreview(1, func(int) image.Image { return load(core.Item{ID: "1"}) })
	if single == nil || len(single.PNG) == 0 {
		t.Fatal("expected single drag preview PNG")
	}
	decodedSingle, _, err := image.Decode(bytes.NewReader(single.PNG))
	if err != nil {
		t.Fatalf("decode single preview: %v", err)
	}
	if decodedSingle.Bounds().Dx() != drag.PreviewSingleEdge {
		t.Fatalf("single preview width = %d, want %d", decodedSingle.Bounds().Dx(), drag.PreviewSingleEdge)
	}

	items := []core.Item{{ID: "1"}, {ID: "2"}, {ID: "3"}}
	stacked := drag.BuildPreview(len(items), func(i int) image.Image { return load(items[i]) })
	if stacked == nil || len(stacked.PNG) == 0 {
		t.Fatal("expected stacked drag preview PNG")
	}
	decodedStacked, _, err := image.Decode(bytes.NewReader(stacked.PNG))
	if err != nil {
		t.Fatalf("decode stacked preview: %v", err)
	}
	if decodedStacked.Bounds().Dx() != drag.PreviewStackCanvas || decodedStacked.Bounds().Dy() != drag.PreviewStackCanvas {
		t.Fatalf("stacked preview size = %v, want %dx%d", decodedStacked.Bounds().Size(), drag.PreviewStackCanvas, drag.PreviewStackCanvas)
	}
}

func TestWorkspace_DragPreviewFallbackAndPrivacy(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	ws := NewWorkspace(host, svc)
	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(900, 600))
	_ = app

	tmpDir := t.TempDir()
	glbPath := filepath.Join(tmpDir, "model.glb")
	if err := os.WriteFile(glbPath, []byte("glb"), 0o600); err != nil {
		t.Fatal(err)
	}
	imgPath := writeTestPNG(t, tmpDir, "photo.png", 200, 120, color.RGBA{200, 40, 40, 255})

	glbItem := core.Item{
		ID:           "glb-1",
		Filename:     "model.glb",
		Extension:    "glb",
		FilePath:     glbPath,
		HasThumbnail: false,
	}
	preview := ws.dragPreviewFor([]core.Item{glbItem}, false)
	imgSrc, hotspot := dragPreviewImageSource(preview)
	if preview == nil || imgSrc.Empty() || imgSrc.Pixels == nil {
		t.Fatal("expected non-empty fallback drag preview for glb without thumbnail")
	}
	b := imgSrc.Pixels.Bounds()
	if b.Dx() != drag.FileIconPreviewWidth || b.Dy() != drag.FileIconPreviewHeight {
		t.Fatalf("fallback preview size = %dx%d, want %dx%d", b.Dx(), b.Dy(), drag.FileIconPreviewWidth, drag.FileIconPreviewHeight)
	}
	if int(hotspot.X) != b.Dx()/2 || int(hotspot.Y) != b.Dy()/2 {
		t.Fatalf("hotspot = %+v, want (%d,%d)", hotspot, b.Dx()/2, b.Dy()/2)
	}

	five := make([]core.Item, 5)
	for i := range five {
		it := glbItem
		it.ID = fmt.Sprintf("glb-%d", i+1)
		five[i] = it
	}
	six := append(append([]core.Item(nil), five...), core.Item{
		ID:        "glb-6",
		Filename:  "extra.glb",
		Extension: "glb",
		FilePath:  glbPath,
	})
	p5 := ws.dragPreviewFor(five, true)
	p6 := ws.dragPreviewFor(six, true)
	if p5 == nil || p6 == nil || p5 == p6 {
		t.Fatal("expected distinct cached previews for different total counts")
	}
	if p6.Image.Bounds().Dx() != drag.PreviewStackCanvas || p6.Image.Bounds().Dy() != drag.PreviewStackCanvas {
		t.Fatalf("stacked preview size = %v, want %dx%d", p6.Image.Bounds().Size(), drag.PreviewStackCanvas, drag.PreviewStackCanvas)
	}

	photoItem := core.Item{
		ID:           "img-1",
		Filename:     "photo.png",
		Extension:    "png",
		MimeType:     "image/png",
		FilePath:     imgPath,
		HasThumbnail: false,
	}
	normal := ws.dragPreviewFor([]core.Item{photoItem}, false)
	if normal == nil || normal.Image.Bounds().Dx() != drag.PreviewSingleEdge {
		t.Fatalf("expected normal image preview width %d, got %v", drag.PreviewSingleEdge, normal)
	}

	p := ws.prefs.Get()
	p.PrivacyMode = true
	ws.prefs.Set(p)
	privatePreview := ws.dragPreviewFor([]core.Item{photoItem}, false)
	if privatePreview == nil {
		t.Fatal("expected non-nil privacy fallback preview")
	}
	pb := privatePreview.Image.Bounds()
	if pb.Dx() != drag.FileIconPreviewWidth || pb.Dy() != drag.FileIconPreviewHeight {
		t.Fatalf("privacy preview size = %dx%d, want file icon %dx%d", pb.Dx(), pb.Dy(), drag.FileIconPreviewWidth, drag.FileIconPreviewHeight)
	}
}

func TestWorkspace_DragDropFoldersAndVariants(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "DragLib"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	imgDir := t.TempDir()
	p1 := writeTestPNG(t, imgDir, "one.png", 32, 32, color.RGBA{220, 60, 60, 255})
	p2 := writeTestPNG(t, imgDir, "two.png", 32, 32, color.RGBA{60, 120, 220, 255})

	fA, err := svc.CreateFolder("Alpha", "")
	if err != nil {
		t.Fatalf("CreateFolder Alpha: %v", err)
	}
	fB, err := svc.CreateFolder("Beta", "")
	if err != nil {
		t.Fatalf("CreateFolder Beta: %v", err)
	}

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1100, 720))
	_ = app

	ws.ImportPathsToFolder([]string{p1, p2}, fA.ID)
	items := ws.ItemsSnapshot()
	if len(items) != 2 {
		t.Fatalf("expected 2 imported items, got %d", len(items))
	}

	ws.Navigate(NavFolder, fA.ID)
	ws.MoveItemsToFolder([]string{items[0].ID, items[1].ID}, fB.ID)
	ws.Navigate(NavFolder, fB.ID)
	if got := len(ws.ItemsSnapshot()); got != 2 {
		t.Fatalf("Beta folder items = %d, want 2", got)
	}

	ws.ReorderFolder(fB.ID, fA.ID, false)
	roots := ws.FolderIndex().Roots
	if len(roots) < 2 || roots[0].ID != fB.ID {
		t.Fatalf("expected Beta reordered before Alpha, got %+v", roots)
	}
	ws.MoveFolderToParent(fB.ID, fA.ID)
	if children := ws.FolderIndex().Children[fA.ID]; len(children) != 1 || children[0].ID != fB.ID {
		t.Fatalf("expected Beta nested under Alpha, got %+v", children)
	}
	ws.MoveFolderToParent(fB.ID, "")
	if len(ws.FolderIndex().Roots) != 2 {
		t.Fatalf("expected 2 root folders after moving Beta back to root, got %d", len(ws.FolderIndex().Roots))
	}

	ws.Navigate(NavAll, "")
	all := ws.ItemsSnapshot()
	ws.LinkItemsAsVariants(all[0].ID, []string{all[1].ID})
	if got := len(ws.ItemsSnapshot()); got != 1 {
		t.Fatalf("expected 1 primary item after linking variant, got %d", got)
	}
}

func TestWorkspace_SidebarToggleButtonTogglesSidebarOpen(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)

	libParent := filepath.Join(t.TempDir(), "Libs")
	if _, err := svc.CreateLibrary(libParent, "SidebarLab"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	ws := NewWorkspace(host, svc)
	ws.RefreshAll()

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1100, 720))
	if !ws.prefs.Get().SidebarOpen {
		t.Fatal("expected SidebarOpen to default to true")
	}

	app.Press("id:sidebar-toggle")
	if ws.prefs.Get().SidebarOpen {
		t.Fatal("expected SidebarOpen=false after pressing sidebar-toggle")
	}

	app.Press("id:sidebar-toggle")
	if !ws.prefs.Get().SidebarOpen {
		t.Fatal("expected SidebarOpen=true after pressing sidebar-toggle again")
	}
}

func TestWorkspace_GalleryVirtualizationAndLiveZoom(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)

	libParent := filepath.Join(t.TempDir(), "Libs")
	if _, err := svc.CreateLibrary(libParent, "PerfLab"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	ws := NewWorkspace(host, svc)

	const total = 400
	items := make([]core.Item, total)
	itemDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(itemDir, "thumbnail.jpg"), []byte("jpg"), 0o644); err != nil {
		t.Fatalf("write thumb: %v", err)
	}
	for i := range items {
		items[i] = core.Item{
			ID:           fmt.Sprintf("virt-%04d", i),
			Name:         fmt.Sprintf("Photo %04d", i),
			Filename:     fmt.Sprintf("photo_%04d.jpg", i),
			Extension:    "jpg",
			Width:        1600,
			Height:       1000,
			HasThumbnail: i == 0,
			ItemPath:     itemDir,
		}
	}

	app := nsgotest.Start(
		t,
		MainView(host, ws),
		nsgotest.Size(1100, 720),
		nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}),
	)
	ws.setItemsResult(items, total, int64(total))
	app.Settle()

	app.Find("id:gallery-canvas")
	app.Find("id:gallery-item-virt-0000")
	if app.Exists("id:gallery-item-virt-0399") {
		t.Fatal("expected tail item virt-0399 outside virtualized viewport to remain unmounted")
	}

	ws.SelectItem("virt-0000", false)
	if !ws.IsSelected("virt-0000") || ws.IsSelected("virt-0001") {
		t.Fatalf("unexpected O(1) selection state for virt-0000/virt-0001")
	}
	ws.SelectItem("virt-0001", true)
	if !ws.IsSelected("virt-0000") || !ws.IsSelected("virt-0001") {
		t.Fatalf("expected additive selection for virt-0000 and virt-0001")
	}
	ws.ClearSelection()
	if ws.IsSelected("virt-0000") {
		t.Fatal("expected ClearSelection to clear O(1) lookup")
	}

	ws.syncLoad = false
	ws.SetRowHeight(300, false)
	if ws.RowHeight() != 300 {
		t.Fatalf("live RowHeight = %v, want 300", ws.RowHeight())
	}
	if ws.prefs.Get().RowHeight == 300 {
		t.Fatalf("expected disk prefs RowHeight not to update synchronously during live drag")
	}
	ws.FlushRowHeightPrefs()
	if ws.prefs.Get().RowHeight != 300 {
		t.Fatalf("prefs RowHeight after FlushRowHeightPrefs = %v, want 300", ws.prefs.Get().RowHeight)
	}
	ws.syncLoad = true

	cachedPath := ws.ItemImagePathCached(items[0])
	wantThumb := filepath.Join(itemDir, "thumbnail.jpg")
	if cachedPath != wantThumb {
		t.Fatalf("ItemImagePathCached = %q, want %q", cachedPath, wantThumb)
	}
	if again := ws.ItemImagePathCached(items[0]); again != wantThumb {
		t.Fatalf("cached second read = %q, want %q", again, wantThumb)
	}
}

func TestSidebarScrollEdgeFadeMatchesSidebarChrome(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)

	libParent := filepath.Join(t.TempDir(), "Libs")
	if _, err := svc.CreateLibrary(libParent, "SidebarFadeLab"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	for i := range 24 {
		if _, err := svc.CreateFolder(fmt.Sprintf("Folder %02d", i), ""); err != nil {
			t.Fatalf("CreateFolder %d: %v", i, err)
		}
	}

	ws := NewWorkspace(host, svc)
	ws.RefreshAll()

	var rootScope *nsgocore.Scope
	app := nsgotest.Start(
		t,
		func(cx *nsgocore.Scope) nsgocore.Node {
			rootScope = cx
			return MainView(host, ws)(cx)
		},
		nsgotest.Size(1100, 420),
		nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}),
	)

	app.Post(func() {
		host.UpdatePrefs(func(p *Prefs) {
			p.LightTheme = "sand-light"
			p.ExperimentalInsetUI = true
		})
	})
	app.Settle()

	shellBg := app.Find("id:workspace-shell").Style.Background
	if shellBg == 0 {
		t.Fatalf("expected non-zero opaque sidebar chrome background, got %v", shellBg)
	}
	if bg := rootScope.Palette().Background; shellBg == bg {
		t.Fatalf("expected sand-light chrome (%#08x) to differ from background (%#08x)", uint32(shellBg), uint32(bg))
	}

	frame := app.Find("id:sidebar-scroll").Parent
	if len(frame.Children) < 3 {
		t.Fatalf("sidebar-scroll frame children = %d, want >= 3 (scroll + top/bottom fades)", len(frame.Children))
	}
	for _, idx := range []int{1, 2} {
		fade := frame.Children[idx]
		if fade.Style.Effects == nil || len(fade.Style.Effects.Gradients) == 0 || len(fade.Style.Effects.Gradients[0].Stops) == 0 {
			t.Fatalf("fade child %d missing gradient stops: %+v", idx, fade.Style)
		}
		got := fade.Style.Effects.Gradients[0].Stops[0].Color
		if uint32(got) != uint32(shellBg) {
			t.Fatalf("fade child %d EdgeColor = %#08x, want sidebar chrome %#08x", idx, uint32(got), uint32(shellBg))
		}
	}

	app.SetEnvironment(nsgocore.Environment{
		OS:             nsgocore.OSMacOS,
		Idiom:          nsgocore.IdiomDesktop,
		WindowMaterial: nsgocore.WindowMaterialSidebar,
	})
	frame = app.Find("id:sidebar-scroll").Parent
	for _, idx := range []int{1, 2} {
		fade := frame.Children[idx]
		if fade.Style.Effects == nil || len(fade.Style.Effects.Gradients) == 0 || len(fade.Style.Effects.Gradients[0].Stops) == 0 {
			t.Fatalf("vibrancy fade child %d missing gradient stops: %+v", idx, fade.Style)
		}
		got := fade.Style.Effects.Gradients[0].Stops[0].Color
		if got != 0 {
			t.Fatalf("vibrancy fade child %d EdgeColor = %#08x, want 0 (transparent)", idx, uint32(got))
		}
	}

	app.SetEnvironment(nsgocore.Environment{
		OS:    nsgocore.OSMacOS,
		Idiom: nsgocore.IdiomDesktop,
	})
	app.Post(func() {
		_ = svc.SetTheme(core.ThemeDark)
		host.ApplyVibrancy(false)
	})
	app.Settle()
	if got := app.Find("id:workspace-shell").Style.Background; uint32(got) != uint32(nsgocore.RGB(0x252526)) {
		t.Fatalf("default-dark opaque sidebar chrome = %#08x, want %#08x", uint32(got), uint32(nsgocore.RGB(0x252526)))
	}
}

func TestSettingsWindow_UnifiedInsetLayout(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	host.UpdatePrefs(func(p *Prefs) {
		p.LightTheme = "sand-light"
		p.ExperimentalInsetUI = false
	})

	app := nsgotest.Start(
		t,
		SettingsView(host, ws),
		nsgotest.Size(960, 680),
		nsgotest.Environment(nsgocore.Environment{
			OS:    nsgocore.OSMacOS,
			Idiom: nsgocore.IdiomDesktop,
		}),
	)

	app.Find("id:settings-view")
	app.Find("id:settings-surface")
	app.Find("id:sidebar-toggle")

	if radius := app.Find("id:content").Style.CornerRadius; radius != 0 {
		t.Fatalf("plain settings content CornerRadius = %v, want 0", radius)
	}

	app.Find("id:settings-shell-layout-picker")
	app.Press("id:settings-shell-layout-inset")
	app.Settle()
	if !host.prefs.Get().ExperimentalInsetUI {
		t.Fatal("expected ExperimentalInsetUI to become true after selecting inset layout")
	}
	if got := host.prefs.Get().ShellLayout; got != ShellLayoutInset {
		t.Fatalf("ShellLayout = %q, want %q", got, ShellLayoutInset)
	}
	if radius := app.Find("id:content").Style.CornerRadius; radius <= 0 {
		t.Fatalf("inset settings content CornerRadius = %v, want > 0", radius)
	}
	if bg := app.Find("id:settings-surface").Style.Background; bg == 0 {
		t.Fatalf("expected non-zero opaque sidebar chrome background on settings-surface, got %v", bg)
	}

	app.Press("id:settings-shell-layout-framed")
	app.Settle()
	if got := host.prefs.Get().ShellLayout; got != ShellLayoutFramed {
		t.Fatalf("ShellLayout = %q, want %q", got, ShellLayoutFramed)
	}
	if host.prefs.Get().ExperimentalInsetUI {
		t.Fatal("expected ExperimentalInsetUI to become false after selecting framed layout")
	}
	if radius := app.Find("id:framed-sheet").Style.CornerRadius; radius <= 0 {
		t.Fatalf("framed-sheet CornerRadius = %v, want > 0", radius)
	}

	app.Press("id:settings-shell-layout-plain")
	app.Settle()
	if got := host.prefs.Get().ShellLayout; got != ShellLayoutPlain {
		t.Fatalf("ShellLayout = %q, want %q", got, ShellLayoutPlain)
	}
	if radius := app.Find("id:content").Style.CornerRadius; radius != 0 {
		t.Fatalf("plain settings content CornerRadius = %v, want 0", radius)
	}

	app.Type("id:settings-search", "Shortcuts")
	app.Settle()
	app.Find("id:settings-shortcuts-reset")
}

type testPreviewOverlay struct {
	open *nsgocore.Signal[bool]
}

func (o testPreviewOverlay) ID() string { return "test.custom-overlay" }

func (o testPreviewOverlay) Visible(PreviewOverlayContext) bool { return true }

func (o testPreviewOverlay) HeaderButton(_ *nsgocore.Scope, _ PreviewOverlayContext) nsgocore.Node {
	return appui.GhostIconButton("test-overlay-toggle", nil, "Toggle Test Overlay", 0, func() {
		o.open.Set(!o.open.Get())
	})
}

func (o testPreviewOverlay) OverlayLayer(_ *nsgocore.Scope, _ PreviewOverlayContext, vp func() preview.ViewportState) nsgocore.Node {
	return nsgocore.Show{
		When: o.open.Get,
		Then: func(*nsgocore.Scope) nsgocore.Node {
			return nsgocore.View{
				TestID: "test-overlay-panel",
				StyleFunc: func() nsgocore.Style {
					st := vp()
					return nsgocore.Style{
						Position: nsgocore.Absolute,
						Top:      nsgocore.Pt(12),
						Left:     nsgocore.Pt(12),
						Width:    nsgocore.Pt(nsgocore.Points(min(140, st.StageWidth))),
						Height:   nsgocore.Pt(40),
					}
				},
			}
		},
	}
}

func TestPreviewPageGroupOverlayAndNavigation(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "PreviewPagesLab"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	sampleDir := t.TempDir()
	pCover := writeTestPNG(t, sampleDir, "01-cover.png", 96, 64, color.RGBA{R: 220, G: 60, B: 60, A: 255})
	pTwo := writeTestPNG(t, sampleDir, "02-second.png", 96, 64, color.RGBA{R: 60, G: 200, B: 60, A: 255})
	pThree := writeTestPNG(t, sampleDir, "03-third.png", 96, 64, color.RGBA{R: 60, G: 60, B: 220, A: 255})
	pSingle := writeTestPNG(t, sampleDir, "04-single.png", 96, 64, color.RGBA{R: 220, G: 180, B: 40, A: 255})

	imported, err := svc.ImportFiles([]string{pCover, pTwo, pThree, pSingle})
	if err != nil || len(imported) != 4 {
		t.Fatalf("ImportFiles: len=%d err=%v", len(imported), err)
	}
	idByFile := make(map[string]string, len(imported))
	for _, it := range imported {
		idByFile[it.Filename] = it.ID
	}
	coverID := idByFile["01-cover.png"]
	twoID := idByFile["02-second.png"]
	threeID := idByFile["03-third.png"]
	singleID := idByFile["04-single.png"]

	if _, err := svc.LinkVariants(coverID, []string{twoID, threeID}); err != nil {
		t.Fatalf("LinkVariants: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	var rootScope *nsgocore.Scope
	app := nsgotest.Start(
		t,
		func(cx *nsgocore.Scope) nsgocore.Node {
			rootScope = cx
			return MainView(host, ws)(cx)
		},
		nsgotest.Size(1280, 820),
		nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}),
	)

	customOpen := nsgocore.NewSignal(rootScope, false)
	ws.RegisterPreviewOverlay(testPreviewOverlay{open: customOpen})

	ws.OpenPreview(coverID)
	app.Settle()

	app.Find("id:preview-overlay")
	if app.Exists("id:preview-variants-toggle") || app.Exists("id:preview-pages-panel") {
		t.Fatal("expected floating preview pages panel and toggle to be removed")
	}

	app.Find("id:test-overlay-toggle")
	if app.Exists("id:test-overlay-panel") {
		t.Fatal("expected test-overlay-panel hidden initially")
	}
	app.Press("id:test-overlay-toggle")
	app.Find("id:test-overlay-panel")
	app.Press("id:test-overlay-toggle")
	if app.Exists("id:test-overlay-panel") {
		t.Fatal("expected test-overlay-panel hidden after second toggle")
	}

	app.Press("id:inspector-tab-pages")
	if app.Exists("id:inspector-variant-add-file") || app.Exists("id:inspector-variant-add-btn") {
		t.Fatal("expected no duplicate add-page buttons in inspector pages header")
	}
	app.Find("id:inspector-pages-drop")
	app.Press("id:inspector-variant-" + twoID)
	if got := ws.CurrentPreviewItem().ID; got != twoID {
		t.Fatalf("after picking page 2: CurrentPreviewItem().ID = %q, want %q", got, twoID)
	}

	app.Key("down")
	app.Settle()
	if got := ws.CurrentPreviewItem().ID; got != threeID {
		t.Fatalf("after Down: CurrentPreviewItem().ID = %q, want %q", got, threeID)
	}
	app.Key("down")
	app.Settle()
	if got := ws.CurrentPreviewItem().ID; got != coverID {
		t.Fatalf("after wrap Down: CurrentPreviewItem().ID = %q, want %q", got, coverID)
	}
	app.Key("up")
	app.Settle()
	if got := ws.CurrentPreviewItem().ID; got != threeID {
		t.Fatalf("after wrap Up: CurrentPreviewItem().ID = %q, want %q", got, threeID)
	}

	app.Press("id:inspector-variant-primary")
	if got := ws.CurrentPreviewItem().ID; got != coverID {
		t.Fatalf("after Inspector click: CurrentPreviewItem().ID = %q, want %q", got, coverID)
	}

	app.Press("id:inspector-variant-sort-menu-btn")
	app.Find("id:inspector-variant-sort-name-desc")
	app.Press("id:inspector-variant-sort-name-desc")
	if vp := ws.variantPrimary.Get(); vp == nil || vp.ID != threeID {
		t.Fatalf("after sort name desc: primary = %+v, want %q", vp, threeID)
	}

	ws.OpenPreview(singleID)
	app.Settle()
	if app.Exists("id:preview-variants-toggle") || app.Exists("id:preview-pages-panel") {
		t.Fatal("expected variants toggle and panel hidden on single-page item")
	}
	app.Key("down")
	app.Settle()
	if got := ws.CurrentPreviewItem().ID; got != singleID {
		t.Fatalf("Down on single-page item switched to %q, want %q", got, singleID)
	}

	app.Press("id:preview-close")
	ws.OpenPreview(twoID)
	app.Settle()
	if got := ws.CurrentPreviewItem().ID; got != twoID {
		t.Fatalf("OpenPreview(variant) CurrentPreviewItem().ID = %q, want %q", got, twoID)
	}
	if app.Exists("id:preview-pages-panel") {
		t.Fatal("expected no floating preview-pages-panel")
	}
	assertNoRawI18nKeys(t, "MainView-PreviewPages", app.Texts())
}

func TestFolderDisplayModes_StripCanvasHiddenAndSettings(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "FolderDisplayLab"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	if err := svc.SetLanguage("en"); err != nil {
		t.Fatalf("SetLanguage: %v", err)
	}

	parentFolder, err := svc.CreateFolder("Parent", "")
	if err != nil {
		t.Fatalf("CreateFolder parent: %v", err)
	}
	childRich, err := svc.CreateFolder("Shots", parentFolder.ID)
	if err != nil {
		t.Fatalf("CreateFolder childRich: %v", err)
	}
	childEmpty, err := svc.CreateFolder("Refs", parentFolder.ID)
	if err != nil {
		t.Fatalf("CreateFolder childEmpty: %v", err)
	}

	sampleDir := t.TempDir()
	p1 := writeTestPNG(t, sampleDir, "parent-item.png", 100, 80, color.RGBA{R: 220, G: 80, B: 80, A: 255})
	p2 := writeTestPNG(t, sampleDir, "shot-1.png", 100, 80, color.RGBA{R: 80, G: 180, B: 80, A: 255})
	p3 := writeTestPNG(t, sampleDir, "shot-2.png", 100, 80, color.RGBA{R: 80, G: 120, B: 220, A: 255})
	imported, err := svc.ImportFiles([]string{p1, p2, p3})
	if err != nil || len(imported) != 3 {
		t.Fatalf("ImportFiles: len=%d err=%v", len(imported), err)
	}
	var parentItemID string
	for _, it := range imported {
		if strings.Contains(it.Filename, "parent-item") {
			parentItemID = it.ID
			if err := svc.AddItemToFolder(it.ID, parentFolder.ID); err != nil {
				t.Fatalf("AddItemToFolder parent: %v", err)
			}
		} else {
			if err := svc.AddItemToFolder(it.ID, childRich.ID); err != nil {
				t.Fatalf("AddItemToFolder childRich: %v", err)
			}
		}
	}

	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	mainApp := nsgotest.Start(
		t,
		MainView(host, ws),
		nsgotest.Size(1280, 800),
		nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}),
	)
	settingsApp := nsgotest.Start(t, SettingsView(host, ws), nsgotest.Size(960, 680))

	mainApp.Press("id:nav-folder-" + parentFolder.ID)
	mainApp.Find("id:gallery-subfolders")
	mainApp.Find("id:subfolder-card-" + childRich.ID)
	mainApp.Find("id:subfolder-card-" + childEmpty.ID)
	if mainApp.Exists("id:gallery-subfolders-grid") {
		t.Fatal("expected strip mode not to render canvas grid")
	}
	stripCanvasY := mainApp.Find("id:gallery-canvas").Bounds().Origin.Y
	stripHeaderY := mainApp.Find("id:gallery-subfolders").Bounds().Origin.Y
	if stripCanvasY <= stripHeaderY {
		t.Fatalf("expected strip gallery-subfolders (%v) above gallery-canvas (%v)", stripHeaderY, stripCanvasY)
	}

	settingsApp.Find("id:settings-folder-display")
	assertNoRawI18nKeys(t, "SettingsView-FolderDisplay", settingsApp.Texts())
	settingsApp.Press("id:settings-folder-display")
	settingsApp.Press("text:" + host.Translator().T("settings.appearance.folderCanvas"))
	mainApp.Settle()

	if got := ws.prefs.Get().FolderDisplayMode; got != FolderDisplayCanvas {
		t.Fatalf("FolderDisplayMode = %q, want %q", got, FolderDisplayCanvas)
	}
	if persisted := LoadPrefs(dataDir); persisted.FolderDisplayMode != FolderDisplayCanvas {
		t.Fatalf("persisted FolderDisplayMode = %q, want %q", persisted.FolderDisplayMode, FolderDisplayCanvas)
	}
	mainApp.Find("id:gallery-subfolders")
	mainApp.Find("id:gallery-subfolders-toggle")
	mainApp.Find("id:gallery-subfolders-grid")
	mainApp.Find("id:subfolder-card-" + childRich.ID)
	mainApp.Find("id:subfolder-card-" + childEmpty.ID)
	mainApp.Find("id:gallery-item-" + parentItemID)
	if h := mainApp.Find("id:gallery-canvas-header").Bounds().Size.Height; h <= 0 {
		t.Fatalf("expected non-zero gallery-canvas-header height in canvas mode, got %v", h)
	}

	mainApp.Press("id:gallery-subfolders-toggle")
	if mainApp.Exists("id:gallery-subfolders-grid") {
		t.Fatal("expected gallery-subfolders-grid to collapse when toggle is pressed")
	}
	mainApp.Press("id:gallery-subfolders-toggle")
	mainApp.Find("id:gallery-subfolders-grid")

	settingsApp.Press("id:settings-folder-display")
	settingsApp.Press("text:" + host.Translator().T("settings.appearance.folderHidden"))
	mainApp.Settle()
	if mainApp.Exists("id:gallery-subfolders") {
		t.Fatal("expected gallery-subfolders to be hidden in hidden mode")
	}
	mainApp.Find("id:gallery-item-" + parentItemID)

	settingsApp.Press("id:settings-folder-display")
	settingsApp.Press("text:" + host.Translator().T("settings.appearance.folderCanvas"))
	settingsApp.Find("id:settings-folder-style")
	settingsApp.Press("id:settings-folder-style")
	settingsApp.Press("text:" + host.Translator().T("settings.appearance.folderStyleRefined"))
	mainApp.Settle()

	if got := ws.prefs.Get().FolderStyleMode; got != FolderStyleRefined {
		t.Fatalf("FolderStyleMode = %q, want %q", got, FolderStyleRefined)
	}
	if persisted := LoadPrefs(dataDir); persisted.FolderStyleMode != FolderStyleRefined {
		t.Fatalf("persisted FolderStyleMode = %q, want %q", persisted.FolderStyleMode, FolderStyleRefined)
	}

	settingsApp.Press("id:settings-variant-style")
	settingsApp.Press("text:" + host.Translator().T("settings.appearance.variantStyleCollage"))
	mainApp.Settle()
	if got := ws.prefs.Get().VariantStyleMode; got != VariantStyleCollage {
		t.Fatalf("VariantStyleMode = %q, want %q", got, VariantStyleCollage)
	}
	if persisted := LoadPrefs(dataDir); persisted.VariantStyleMode != VariantStyleCollage {
		t.Fatalf("persisted VariantStyleMode = %q, want %q", persisted.VariantStyleMode, VariantStyleCollage)
	}
	mainApp.Find("id:subfolder-refined-visual-" + childRich.ID)
	mainApp.Find("id:subfolder-refined-visual-" + childEmpty.ID)

	restCard := mainApp.Find("id:subfolder-card-" + childRich.ID)
	if restCard.Style.Background != nsgocore.Transparent || restCard.Style.BorderColor != nsgocore.Transparent {
		t.Fatalf("expected refined folder card rest state transparent, got bg=%v border=%v", restCard.Style.Background, restCard.Style.BorderColor)
	}
	mainApp.Hover("id:subfolder-card-" + childRich.ID)
	hoverCard := mainApp.Find("id:subfolder-card-" + childRich.ID)
	if hoverCard.Style.Background == nsgocore.Transparent || hoverCard.Style.BorderColor == nsgocore.Transparent {
		t.Fatalf("expected refined folder card hover state to show surface & border, got bg=%v border=%v", hoverCard.Style.Background, hoverCard.Style.BorderColor)
	}

	wBeforeResize := hoverCard.Bounds().Size.Width
	ws.SavePrefs(func(p *Prefs) { p.SidebarOpen = !p.SidebarOpen })
	mainApp.Resize(760, 760)
	afterResizeCard := mainApp.Find("id:subfolder-card-" + childRich.ID)
	if afterResizeCard.Style.Background == nsgocore.Transparent || afterResizeCard.Style.BorderColor == nsgocore.Transparent {
		t.Fatalf("expected folder card to preserve state across sidebar toggle and resize, got bg=%v border=%v", afterResizeCard.Style.Background, afterResizeCard.Style.BorderColor)
	}
	if afterResizeCard.Bounds().Size.Width == wBeforeResize {
		t.Fatalf("expected folder card width to update after resize (remained %v)", wBeforeResize)
	}

	mainApp.DoublePress("id:subfolder-card-" + childRich.ID)
	if got := ws.folderID.Get(); got != childRich.ID {
		t.Fatalf("after clicking canvas folder card, folderID = %q, want %q", got, childRich.ID)
	}
}

func TestSidebarHeaderOmittedOnLinuxAndWindows(t *testing.T) {
	origGOOS := appui.CurrentGOOS
	t.Cleanup(func() { appui.CurrentGOOS = origGOOS })

	for _, tc := range []struct {
		goos       string
		wantHeader bool
	}{
		{goos: "linux", wantHeader: false},
		{goos: "windows", wantHeader: false},
		{goos: "darwin", wantHeader: true},
	} {
		t.Run(tc.goos, func(t *testing.T) {
			appui.CurrentGOOS = tc.goos
			app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
				return appui.CompactSidebarShell{
					Shell: ui.SidebarShell{
						TestID: "test-shell",
						Sidebar: []nsgocore.Node{
							nsgocore.View{
								TestID: "sidebar-top-marker",
								Style:  nsgocore.Style{Height: nsgocore.Pt(20)},
							},
						},
					},
				}
			}, nsgotest.Size(800, 600))

			marker := app.Find("id:sidebar-top-marker")
			if tc.wantHeader {
				app.Find("id:sidebar-header")
				if marker.Bounds().Origin.Y < ui.HeaderHeight {
					t.Fatalf("darwin sidebar-top-marker Y = %v, want >= %v", marker.Bounds().Origin.Y, ui.HeaderHeight)
				}
			} else {
				if matches := app.Query("id:sidebar-header"); len(matches) != 0 {
					t.Fatalf("%s should omit sidebar-header, got %d matches", tc.goos, len(matches))
				}
				if marker.Bounds().Origin.Y != 0 {
					t.Fatalf("%s sidebar-top-marker Y = %v, want 0", tc.goos, marker.Bounds().Origin.Y)
				}
			}
		})
	}
}

func TestInspectorPanelSlideAnimation(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)
	host.UpdatePrefs(func(p *Prefs) {
		p.InspectorOpen = false
		p.InspectorWidth = 280
	})
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		bindHostTheme(cx, host)
		ws.Bind(cx)
		return workspaceFrame(cx, ws, workspaceFrameSpec{
			TestID:      "test-workspace-frame",
			Content:     []nsgocore.Node{nsgocore.View{Style: ui.FillRest}},
			Right:       []nsgocore.Node{nsgocore.View{TestID: "inspector-body", Style: ui.FillRest}},
			ToggleLabel: "Toggle Sidebar",
			RightLabel:  "Toggle Inspector",
		})
	}, nsgotest.Size(1000, 700), nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSLinux, Idiom: nsgocore.IdiomDesktop}))

	if matches := app.Query("id:right-panel"); len(matches) != 0 {
		t.Fatalf("initial right-panel should be hidden, got %d matches", len(matches))
	}

	app.Press("id:inspector-toggle")
	app.Advance(panelSlideDuration / 2)
	midOpen := app.Find("id:right-slot").Bounds().Size.Width
	if midOpen <= 0 || midOpen >= 280 {
		t.Fatalf("mid-open right-slot width = %v, want between 0 and 280", midOpen)
	}
	app.Find("id:right-panel")

	app.Advance(panelSlideDuration/2 + 20*time.Millisecond)
	if w := app.Find("id:right-slot").Bounds().Size.Width; w != 280 {
		t.Fatalf("opened right-slot width = %v, want 280", w)
	}

	app.Press("id:inspector-toggle")
	app.Advance(panelSlideDuration / 2)
	midClose := app.Find("id:right-slot").Bounds().Size.Width
	if midClose <= 0 || midClose >= 280 {
		t.Fatalf("mid-close right-slot width = %v, want between 0 and 280", midClose)
	}
	app.Find("id:right-panel")

	app.Advance(panelSlideDuration/2 + 20*time.Millisecond)
	if matches := app.Query("id:right-panel"); len(matches) != 0 {
		t.Fatalf("closed right-panel should be hidden, got %d matches", len(matches))
	}
}

func TestGalleryContextMenuIncludesRefresh(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		bindHostTheme(cx, host)
		ws.Bind(cx)
		return nsgocore.View{Style: ui.FillRest}
	}, nsgotest.Size(400, 300))
	_ = app

	tr := host.Translator()
	menu := viewContextMenu(ws, tr)
	wantLabel := tr.T("contextMenu.refresh")
	found := false
	for _, item := range menu {
		if item.Label == wantLabel {
			found = true
			if item.OnSelect == nil {
				t.Fatal("contextMenu.refresh OnSelect is nil")
			}
			item.OnSelect()
			break
		}
	}
	if !found {
		t.Fatalf("expected %q in gallery context menu", wantLabel)
	}
}

func TestMobileDrawersAndNavigationUI(t *testing.T) {
	mgr, svc, dataDir := setupIsolatedService(t)
	if _, err := mgr.CreateLibrary(dataDir, "MobileLib"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	host.peerEnv.HasHost = true
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)
	ws.DismissWelcome()

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(390, 844))

	if ws.IsSidebarOpen() {
		t.Fatal("expected mobile sidebar to be closed by default")
	}
	if ws.IsInspectorOpen() {
		t.Fatal("expected mobile inspector to be closed by default")
	}
	if tx := app.Find("id:mobile-sidebar-overlay").Style.Transform.TranslateX; tx >= 0 {
		t.Fatalf("expected mobile-sidebar-overlay to be translated offscreen initially, got TranslateX=%v", tx)
	}
	if ty := app.Find("id:mobile-inspector-overlay").Style.Transform.TranslateY; ty <= 0 {
		t.Fatalf("expected mobile-inspector-overlay to be translated offscreen initially, got TranslateY=%v", ty)
	}

	contentBefore := app.Find("id:workspace-content").Bounds().Size.Width
	if contentBefore < 360 {
		t.Fatalf("expected mobile workspace-content width >= 360, got %v", contentBefore)
	}

	app.Press("id:sidebar-toggle")
	app.Find("id:mobile-sidebar-overlay")
	app.Find("id:mobile-sidebar-backdrop")
	app.Find("id:mobile-sidebar-peer-pill")
	app.Find("id:sidebar-search-pill")
	app.Find("id:sidebar-quick-add-btn")
	app.WaitUntil(time.Second, func() bool {
		return app.Find("id:workspace-shell").Style.CornerRadius > 0
	})
	contentDuringDrawer := app.Find("id:workspace-content").Bounds().Size.Width
	if contentDuringDrawer != contentBefore {
		t.Fatalf("expected overlay sidebar not to shrink content width: got %v, want %v", contentDuringDrawer, contentBefore)
	}

	app.Press("id:sidebar-library-switcher")
	app.Settle()
	app.Find("id:mobile-library-sheet")
	app.Find("id:mobile-lib-sheet-pair")
	app.Find("id:mobile-lib-sheet-create")
	app.Find("id:mobile-lib-sheet-manage")
	app.Press("id:mobile-library-sheet-close")
	app.Settle()
	if app.Exists("id:mobile-library-sheet") {
		t.Fatal("expected library switcher sheet to close")
	}

	app.Press("id:nav-recent")
	if ws.nav.Get() != NavRecent {
		t.Fatalf("expected nav=recent, got %q", ws.nav.Get())
	}
	if ws.IsSidebarOpen() {
		t.Fatal("expected mobile sidebar drawer to auto-close after navigation")
	}

	ws.ToggleInspector()
	app.Settle()
	app.Find("id:mobile-inspector-overlay")
	app.Press("id:mobile-inspector-close")
	if ws.IsInspectorOpen() {
		t.Fatal("expected mobile inspector drawer to close on close button press")
	}

	app.Press("id:sidebar-toggle")
	app.Press("id:sidebar-settings-btn")
	app.Find("id:mobile-page-overlay")
	app.Find("id:settings-surface")
	app.Find("id:mobile-settings-search")
	app.Find("id:mobile-settings-row-appearance")
	app.Find("id:mobile-settings-row-mobile")
	app.Find("id:mobile-settings-row-data")
	if ws.IsSidebarOpen() {
		t.Fatal("expected mobile sidebar drawer to close when opening settings page")
	}
	app.Press("id:mobile-settings-row-appearance")
	app.Settle()
	app.Find("id:settings-theme-mode-dark")
	app.Find("id:settings-cols-2")
	app.Press("id:mobile-settings-back")
	app.Settle()
	app.Find("id:mobile-settings-row-data")
	app.Press("id:mobile-settings-row-data")
	app.Settle()
	app.Find("id:mobile-storage-card")
	app.Find("id:mobile-storage-clear-cache")
	app.Press("id:mobile-settings-back")
	app.Settle()
	app.Press("id:mobile-page-back")
	if len(app.Query("id:mobile-page-overlay")) != 0 {
		t.Fatal("expected mobile-page-overlay to close after pressing back")
	}
}

func TestSettingsThemesMenuAndEditor(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	settingsApp := nsgotest.Start(t, SettingsView(host, ws), nsgotest.Size(960, 720))
	settingsApp.Find("id:settings-surface")

	settingsApp.Press("text:Themes")
	settingsApp.Find("id:settings-light-theme")
	settingsApp.Find("id:settings-dark-theme")
	settingsApp.Find("id:settings-system-accent")
	settingsApp.Find("id:settings-themes-open-folder")
	settingsApp.Find("id:settings-themes-reload")
	settingsApp.Find("id:settings-theme-open-editor")
	if settingsApp.Exists("id:settings-theme-preview") {
		t.Fatal("expected live preview to live in the secondary editor page")
	}
	assertNoRawI18nKeys(t, "SettingsView-Themes", settingsApp.Texts())

	initialAccent := host.prefs.Get().SystemAccent
	settingsApp.Press("id:settings-system-accent")
	if host.prefs.Get().SystemAccent == initialAccent {
		t.Fatalf("expected system accent toggle to change from %v", initialAccent)
	}

	settingsApp.Press("id:settings-theme-open-editor")
	settingsApp.Find("id:settings-theme-editor-back")
	settingsApp.Find("id:settings-theme-edit-select")
	settingsApp.Find("id:settings-theme-preview")
	settingsApp.Find("id:settings-theme-swatch-grid")
	assertNoRawI18nKeys(t, "SettingsView-ThemesEditor", settingsApp.Texts())

	settingsApp.Find("id:settings-theme-duplicate")
	settingsApp.Press("id:settings-theme-duplicate")
	settingsApp.Find("id:settings-theme-save")
	settingsApp.Find("id:settings-theme-revert")

	copyPath := filepath.Join(host.ThemesDir(), "default-copy-light.json")
	if _, err := os.Stat(copyPath); err != nil {
		t.Fatalf("expected duplicated theme file at %s: %v", copyPath, err)
	}

	settingsApp.Press("id:theme-color-popover-accent")
	settingsApp.Clear("id:theme-color-input-accent")
	settingsApp.Type("id:theme-color-input-accent", "#ff5500")
	settingsApp.Key("Escape")
	settingsApp.Press("id:settings-theme-save")

	host.ReloadThemes()
	saved := host.themes.ByID["default-copy-light"]
	if saved == nil {
		t.Fatal("expected default-copy-light in reloaded catalog")
	}
	if saved.Colors.Accent != "#ff5500" {
		t.Fatalf("saved accent = %q, want #ff5500", saved.Colors.Accent)
	}

	settingsApp.Press("id:settings-theme-editor-back")
	settingsApp.Find("id:settings-theme-open-editor")
	if settingsApp.Exists("id:settings-theme-preview") {
		t.Fatal("expected secondary editor page to close after pressing back")
	}
}

func TestWorkspace_PagesOverlayLeftRightAndDragIDs(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "PagesOverlayNav"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	sampleDir := t.TempDir()
	p1 := writeTestPNG(t, sampleDir, "01-cover.png", 64, 64, color.RGBA{R: 200, G: 60, B: 60, A: 255})
	p2 := writeTestPNG(t, sampleDir, "02-page.png", 64, 64, color.RGBA{R: 60, G: 200, B: 60, A: 255})
	p3 := writeTestPNG(t, sampleDir, "03-page.png", 64, 64, color.RGBA{R: 60, G: 60, B: 200, A: 255})
	p4 := writeTestPNG(t, sampleDir, "04-other.png", 64, 64, color.RGBA{R: 200, G: 200, B: 60, A: 255})
	imported, err := svc.ImportFiles([]string{p1, p2, p3, p4})
	if err != nil {
		t.Fatalf("ImportFiles: %v", err)
	}
	idByFile := make(map[string]string, len(imported))
	for _, it := range imported {
		idByFile[it.Filename] = it.ID
	}
	coverID := idByFile["01-cover.png"]
	page2ID := idByFile["02-page.png"]
	page3ID := idByFile["03-page.png"]
	otherID := idByFile["04-other.png"]

	if _, err := svc.LinkVariants(coverID, []string{page2ID, page3ID}); err != nil {
		t.Fatalf("LinkVariants: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(
		t,
		MainView(host, ws),
		nsgotest.Size(1280, 820),
		nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}),
	)

	ws.SelectItem(coverID, false)
	app.Settle()
	app.Press("id:gallery-variant-toggle-" + coverID)
	app.Find("id:gallery-pages-overlay-" + coverID)
	if ws.pagesOverlayCoverID != coverID {
		t.Fatalf("pagesOverlayCoverID = %q, want %q", ws.pagesOverlayCoverID, coverID)
	}

	ws.MoveSelection(1)
	if got := ws.selectedIDs.Get(); len(got) != 1 || got[0] != page2ID {
		t.Fatalf("after MoveSelection(1): selected=%v, want [%s]", got, page2ID)
	}
	ws.MoveSelection(1)
	if got := ws.selectedIDs.Get(); len(got) != 1 || got[0] != page3ID {
		t.Fatalf("after 2nd MoveSelection(1): selected=%v, want [%s]", got, page3ID)
	}
	ws.MoveSelection(1)
	if got := ws.selectedIDs.Get(); len(got) != 1 || got[0] != coverID {
		t.Fatalf("after wrap MoveSelection(1): selected=%v, want [%s]", got, coverID)
	}
	ws.MoveSelection(-1)
	if got := ws.selectedIDs.Get(); len(got) != 1 || got[0] != page3ID {
		t.Fatalf("after wrap MoveSelection(-1): selected=%v, want [%s]", got, page3ID)
	}

	if got := ws.DragItemIDs(page2ID); len(got) != 1 || got[0] != page2ID {
		t.Fatalf("DragItemIDs(page2) = %v, want [%s]", got, page2ID)
	}
	ws.SetSelection([]string{coverID, page2ID})
	if got := ws.DragItemIDs(page2ID); len(got) != 2 || got[0] != coverID || got[1] != page2ID {
		t.Fatalf("multi DragItemIDs(page2) = %v, want [%s %s]", got, coverID, page2ID)
	}

	app.Press("id:gallery-pages-close")
	if ws.pagesOverlayCoverID != "" {
		t.Fatalf("expected pagesOverlayCoverID cleared after close, got %q", ws.pagesOverlayCoverID)
	}
	ws.SelectItem(coverID, false)
	delta := 1
	if items := ws.ItemsSnapshot(); len(items) == 2 && items[1].ID == coverID {
		delta = -1
	}
	ws.MoveSelection(delta)
	if got := ws.selectedIDs.Get(); len(got) != 1 || got[0] != otherID {
		t.Fatalf("after overlay close MoveSelection(%d): selected=%v, want [%s]", delta, got, otherID)
	}
}

func TestWorkspace_PreviewFilmstripScopedToCollection(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "FilmstripCollection"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	sampleDir := t.TempDir()
	p1 := writeTestPNG(t, sampleDir, "01-cover.png", 64, 64, color.RGBA{R: 200, G: 60, B: 60, A: 255})
	p2 := writeTestPNG(t, sampleDir, "02-page.png", 64, 64, color.RGBA{R: 60, G: 200, B: 60, A: 255})
	p3 := writeTestPNG(t, sampleDir, "03-page.png", 64, 64, color.RGBA{R: 60, G: 60, B: 200, A: 255})
	p4 := writeTestPNG(t, sampleDir, "04-single.png", 64, 64, color.RGBA{R: 200, G: 200, B: 60, A: 255})
	imported, err := svc.ImportFiles([]string{p1, p2, p3, p4})
	if err != nil {
		t.Fatalf("ImportFiles: %v", err)
	}
	idByFile := make(map[string]string, len(imported))
	for _, it := range imported {
		idByFile[it.Filename] = it.ID
	}
	coverID := idByFile["01-cover.png"]
	page2ID := idByFile["02-page.png"]
	page3ID := idByFile["03-page.png"]
	singleID := idByFile["04-single.png"]

	if _, err := svc.LinkVariants(coverID, []string{page2ID, page3ID}); err != nil {
		t.Fatalf("LinkVariants: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(
		t,
		MainView(host, ws),
		nsgotest.Size(1280, 820),
		nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}),
	)

	ws.OpenPreview(coverID)
	app.Settle()
	app.Find("id:preview-filmstrip-0")
	app.Find("id:preview-filmstrip-1")
	if app.Exists("id:preview-filmstrip-2") {
		t.Fatal("expected direct preview of cover from main gallery to show all 2 workspace items, not collection pages")
	}
	app.Key("right")
	app.Settle()
	if got := ws.CurrentPreviewItem().ID; got != singleID {
		t.Fatalf("after right key on direct cover preview: current=%q, want %q", got, singleID)
	}
	app.Press("id:preview-close")
	app.Settle()

	app.Press("id:gallery-variant-toggle-" + coverID)
	app.Settle()
	app.Key("space")
	app.Settle()
	app.Find("id:preview-filmstrip-0")
	app.Find("id:preview-filmstrip-1")
	app.Find("id:preview-filmstrip-2")
	if app.Exists("id:preview-filmstrip-3") {
		t.Fatal("expected collection filmstrip to show only 3 pages when opened from pages overlay")
	}
	if got := app.Find("id:preview-filmstrip-0").Props.Label; got != "01-cover" {
		t.Fatalf("filmstrip[0] label = %q, want 01-cover", got)
	}
	if got := app.Find("id:preview-filmstrip-1").Props.Label; got != "02-page" {
		t.Fatalf("filmstrip[1] label = %q, want 02-page", got)
	}
	if got := app.Find("id:preview-filmstrip-2").Props.Label; got != "03-page" {
		t.Fatalf("filmstrip[2] label = %q, want 03-page", got)
	}

	app.Press("id:preview-filmstrip-2")
	if got := ws.CurrentPreviewItem().ID; got != page3ID {
		t.Fatalf("after clicking filmstrip[2]: current=%q, want %q", got, page3ID)
	}
	app.Press("id:preview-filmstrip-next")
	if got := ws.CurrentPreviewItem().ID; got != coverID {
		t.Fatalf("after filmstrip next wrap: current=%q, want %q", got, coverID)
	}
	app.Press("id:preview-filmstrip-prev")
	if got := ws.CurrentPreviewItem().ID; got != page3ID {
		t.Fatalf("after filmstrip prev wrap: current=%q, want %q", got, page3ID)
	}

	app.Key("right")
	app.Settle()
	if got := ws.CurrentPreviewItem().ID; got != coverID {
		t.Fatalf("after right key wrap in collection: current=%q, want %q", got, coverID)
	}
	app.Key("right")
	app.Settle()
	if got := ws.CurrentPreviewItem().ID; got != page2ID {
		t.Fatalf("after right key in collection: current=%q, want %q", got, page2ID)
	}
	app.Key("left")
	app.Settle()
	if got := ws.CurrentPreviewItem().ID; got != coverID {
		t.Fatalf("after left key in collection: current=%q, want %q", got, coverID)
	}
	app.Press("id:preview-prev")
	if got := ws.CurrentPreviewItem().ID; got != page3ID {
		t.Fatalf("after header preview-prev wrap in collection: current=%q, want %q", got, page3ID)
	}
	app.Press("id:preview-next")
	if got := ws.CurrentPreviewItem().ID; got != coverID {
		t.Fatalf("after header preview-next wrap in collection: current=%q, want %q", got, coverID)
	}

	ws.OpenPreview(singleID)
	app.Settle()
	app.Find("id:preview-filmstrip-0")
	app.Find("id:preview-filmstrip-1")
	if app.Exists("id:preview-filmstrip-2") {
		t.Fatal("expected single-item filmstrip to show only 2 workspace items")
	}
	app.Key("right")
	app.Settle()
	if got := ws.CurrentPreviewItem().ID; got != coverID {
		t.Fatalf("after right key on single item: current=%q, want %q", got, coverID)
	}

	ws.OpenPreview(page2ID)
	app.Settle()
	app.Find("id:preview-filmstrip-0")
	app.Find("id:preview-filmstrip-1")
	app.Find("id:preview-filmstrip-2")
	if app.Exists("id:preview-filmstrip-3") {
		t.Fatal("expected variant preview filmstrip to show only 3 pages")
	}
}

func TestFolderOnlyCanvasScrollsToBottom(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "FolderOnlyScroll"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	parent, err := svc.CreateFolder("Parent", "")
	if err != nil {
		t.Fatalf("CreateFolder parent: %v", err)
	}
	for i := range 30 {
		if _, err := svc.CreateFolder(fmt.Sprintf("Sub %02d", i), parent.ID); err != nil {
			t.Fatalf("CreateFolder sub %d: %v", i, err)
		}
	}
	other, err := svc.CreateFolder("Other", "")
	if err != nil {
		t.Fatalf("CreateFolder other: %v", err)
	}
	sampleDir := t.TempDir()
	imgPath := writeTestPNG(t, sampleDir, "sample.png", 200, 200, color.RGBA{R: 120, G: 160, B: 220, A: 255})
	imported, err := svc.ImportFiles([]string{imgPath})
	if err != nil || len(imported) != 1 {
		t.Fatalf("ImportFiles: len=%d err=%v", len(imported), err)
	}
	if err := svc.AddItemToFolder(imported[0].ID, other.ID); err != nil {
		t.Fatalf("AddItemToFolder: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	host.UpdatePrefs(func(p *Prefs) {
		p.FolderDisplayMode = FolderDisplayCanvas
	})
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(
		t,
		MainView(host, ws),
		nsgotest.Size(900, 520),
		nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}),
	)

	ws.Navigate(NavFolder, other.ID)
	app.Settle()

	ws.Navigate(NavFolder, parent.ID)
	app.Settle()

	list := app.Find("id:gallery-list")
	maxY := list.Content.Height - list.Bounds().Size.Height
	if maxY <= 1000 {
		t.Fatalf("expected tall subfolder canvas, got content=%+v bounds=%+v", list.Content, list.Bounds())
	}

	for _, delta := range []nsgocore.Points{800, 800, 1200, 3000} {
		prevY := app.Find("id:gallery-list").Offset.Y
		app.Scroll("id:gallery-list", delta)
		got := app.Find("id:gallery-list").Offset.Y
		if got <= prevY && prevY < maxY-1 {
			t.Fatalf("scroll did not advance: prev=%v after delta=%v got=%v (maxY=%v)", prevY, delta, got, maxY)
		}
	}

	atBottom := app.Find("id:gallery-list")
	if atBottom.Offset.Y < maxY-2 {
		t.Fatalf("expected gallery-list to reach bottom (~%v), got %v", maxY, atBottom.Offset.Y)
	}

	app.Resize(860, 520)
	afterResize := app.Find("id:gallery-list")
	if afterResize.Offset.Y == 0 {
		t.Fatalf("expected resize on folder-only canvas not to bounce scroll back to 0")
	}
}

func TestInspectorHeaderHiddenWhenNoSelection(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "InspectorHeaderLib"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	sampleDir := t.TempDir()
	png := writeTestPNG(t, sampleDir, "sample.png", 64, 64, color.RGBA{R: 120, G: 160, B: 200, A: 255})
	imported, err := svc.ImportFiles([]string{png})
	if err != nil || len(imported) != 1 {
		t.Fatalf("ImportFiles: %v len=%d", err, len(imported))
	}

	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(
		t,
		MainView(host, ws),
		nsgotest.Size(1280, 800),
		nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}),
	)
	app.Find("id:workspace-shell")
	if app.Exists("id:inspector-header") {
		t.Fatal("expected inspector-header to be hidden when no item is selected")
	}

	app.Press("id:gallery-item-" + imported[0].ID)
	app.Find("id:inspector-header")
	app.Find("id:inspector-tab-details")
	app.Find("id:inspector-more-btn")
}

func TestSelectedTotalSizeAndInspectorMultiGating(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "MultiInspectorLib"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(
		t,
		MainView(host, ws),
		nsgotest.Size(1280, 800),
		nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}),
	)

	ws.setItemsResult([]core.Item{
		{ID: "i1", Name: "one", Size: 1024},
		{ID: "i2", Name: "two", Size: 2048},
		{ID: "i3", Name: "three", Size: 4096},
	}, 3, 7168)
	if got := ws.SelectedTotalSize([]string{"i1", "i3", "missing"}); got != 5120 {
		t.Fatalf("SelectedTotalSize = %d, want 5120", got)
	}

	ws.setItemsResult([]core.Item{
		{ID: "i3", Name: "three", Size: 500},
		{ID: "i2", Name: "two", Size: 200},
		{ID: "i1", Name: "one", Size: 100},
	}, 3, 800)
	if got := ws.SelectedTotalSize([]string{"i1", "i3"}); got != 600 {
		t.Fatalf("SelectedTotalSize after reorder = %d, want 600", got)
	}

	ws.SavePrefs(func(p *Prefs) { p.InspectorOpen = false })
	ws.SetSelection([]string{"i1", "i2"})
	app.Settle()
	if app.Exists("id:inspector-multi") {
		t.Fatal("expected inspector-multi not to mount while inspector is closed")
	}

	ws.SavePrefs(func(p *Prefs) { p.InspectorOpen = true })
	app.Settle()
	app.Find("id:inspector-multi")
	ws.SetSelection([]string{"i1", "i2", "i3"})
	app.Settle()
	app.Find("id:inspector-multi")
	if texts := strings.Join(app.Texts(), "\n"); !strings.Contains(texts, "800") {
		t.Fatalf("expected updated total size in inspector-multi, got %q", texts)
	}
}

func TestOpenPreviewStandaloneAndLibraryImportSync(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "StandalonePreviewLib"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	if err := svc.SetLanguage("en"); err != nil {
		t.Fatalf("SetLanguage: %v", err)
	}

	first, err := svc.ImportFromBytesWithOptions("first.png", makeTestPNGBytes(t, 48, 32, color.RGBA{R: 220, G: 60, B: 60, A: 255}), core.ImportItemOptions{Name: "FirstLibraryImage"})
	if err != nil {
		t.Fatalf("ImportFromBytesWithOptions(first): %v", err)
	}
	second, err := svc.ImportFromBytesWithOptions("second.png", makeTestPNGBytes(t, 64, 48, color.RGBA{R: 60, G: 180, B: 90, A: 255}), core.ImportItemOptions{Name: "SecondCanvasImage"})
	if err != nil {
		t.Fatalf("ImportFromBytesWithOptions(second): %v", err)
	}

	onlyFirstFolder, err := svc.CreateFolder("OnlyFirst", "")
	if err != nil {
		t.Fatalf("CreateFolder(OnlyFirst): %v", err)
	}
	if err := svc.AddItemToFolder(first.ID, onlyFirstFolder.ID); err != nil {
		t.Fatalf("AddItemToFolder: %v", err)
	}
	emptyFolder, err := svc.CreateFolder("EmptyFolder", "")
	if err != nil {
		t.Fatalf("CreateFolder(EmptyFolder): %v", err)
	}

	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(
		t,
		MainView(host, ws),
		nsgotest.Size(1280, 800),
		nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}),
	)
	app.Find("id:workspace-shell")

	ws.Navigate(NavFolder, onlyFirstFolder.ID)
	app.Settle()
	if ws.ItemCount() != 1 || ws.ItemIDAt(0) != first.ID {
		t.Fatalf("filtered store = %d (first=%q), want 1 (%q)", ws.ItemCount(), ws.ItemIDAt(0), first.ID)
	}

	ws.OpenPreview(second.ID)
	app.Settle()
	if !ws.IsPreviewOpen() {
		t.Fatal("expected preview to open for item outside filtered store")
	}
	if got := ws.CurrentPreviewItem().ID; got != second.ID {
		t.Fatalf("CurrentPreviewItem().ID = %q, want %q (must not fall back to store[0]=%q)", got, second.ID, first.ID)
	}
	if st := ws.PreviewStandaloneItem(); st == nil || st.ID != second.ID {
		t.Fatalf("PreviewStandaloneItem() = %+v, want %q", st, second.ID)
	}
	app.Find("id:preview-overlay")
	if app.Exists("id:preview-filmstrip") {
		t.Fatal("expected gallery filmstrip hidden during standalone item preview")
	}
	ws.StepPreview(1)
	app.Settle()
	if got := ws.CurrentPreviewItem().ID; got != second.ID {
		t.Fatalf("StepPreview during standalone preview jumped to %q, want %q", got, second.ID)
	}

	ws.ClosePreview()
	app.Settle()

	ws.Navigate(NavFolder, emptyFolder.ID)
	app.Settle()
	if ws.ItemCount() != 0 {
		t.Fatalf("emptyFolder store count = %d, want 0", ws.ItemCount())
	}
	ws.OpenPreview(second.ID)
	app.Settle()
	if !ws.IsPreviewOpen() || ws.CurrentPreviewItem().ID != second.ID {
		t.Fatalf("OpenPreview on empty store: open=%v id=%q, want true %q", ws.IsPreviewOpen(), ws.CurrentPreviewItem().ID, second.ID)
	}

	ws.ClosePreview()
	app.Settle()
	ws.Navigate(NavFolder, onlyFirstFolder.ID)
	app.Settle()
	ws.OpenPreview("nonexistent-item-id")
	app.Settle()
	if ws.IsPreviewOpen() {
		t.Fatalf("OpenPreview(nonexistent) opened preview for %q instead of staying closed", ws.CurrentPreviewItem().ID)
	}

	ws.Navigate(NavAll, "")
	app.Settle()
	generated, err := svc.ImportFromBytesWithOptions("ai_generated.png", makeTestPNGBytes(t, 80, 60, color.RGBA{R: 40, G: 110, B: 230, A: 255}), core.ImportItemOptions{Name: "AIGeneratedResult"})
	if err != nil {
		t.Fatalf("ImportFromBytesWithOptions(generated): %v", err)
	}
	app.Settle()
	if idx := ws.ItemIndexOf(generated.ID); idx < 0 {
		t.Fatalf("expected library-item-imported event to refresh workspace store and include %q", generated.ID)
	}
	ws.OpenPreview(generated.ID)
	app.Settle()
	if !ws.IsPreviewOpen() || ws.CurrentPreviewItem().ID != generated.ID {
		t.Fatalf("OpenPreview(generated): open=%v id=%q, want true %q", ws.IsPreviewOpen(), ws.CurrentPreviewItem().ID, generated.ID)
	}
}
