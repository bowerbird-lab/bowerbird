package nsapp

import (
	"image/color"
	"slices"
	"testing"
	"time"

	"bowerbird/core"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func setupShortcutTestWorkspace(t *testing.T) (*Host, *Workspace, *core.Service, []core.Item) {
	t.Helper()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "ShortcutLab"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	imgDir := t.TempDir()
	p1 := writeTestPNG(t, imgDir, "one.png", 1600, 1200, color.RGBA{R: 220, G: 80, B: 80, A: 255})
	p2 := writeTestPNG(t, imgDir, "two.png", 1600, 1200, color.RGBA{R: 80, G: 180, B: 120, A: 255})
	imported, err := svc.ImportFiles([]string{p1, p2})
	if err != nil || len(imported) != 2 {
		t.Fatalf("ImportFiles: len=%d err=%v", len(imported), err)
	}

	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)
	return host, ws, svc, imported
}

func TestPreviewSpaceClosesInsteadOfZooming(t *testing.T) {
	host, ws, _, items := setupShortcutTestWorkspace(t)
	app := nsgotest.Start(
		t,
		MainView(host, ws),
		nsgotest.Size(1280, 820),
		nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}),
	)
	ws.RefreshAll()
	app.Settle()

	ws.SelectItem(items[0].ID, false)
	app.Settle()
	app.Focus("id:gallery-container")
	app.Key("space")
	app.Advance(32 * time.Millisecond)
	app.Settle()

	if !ws.previewOpen.GetUntracked() {
		t.Fatal("expected Space in gallery to open preview")
	}
	ctrl := ws.previewController()
	if ctrl == nil {
		t.Fatal("expected preview controller")
	}
	if ctrl.HasOnTap() {
		t.Fatal("expected desktop preview controller not to bind OnTap/OnPress")
	}

	app.Key("space")
	app.Settle()
	if ws.previewOpen.GetUntracked() {
		t.Fatalf("expected second Space press to close preview, zoom=%v", ctrl.StateUntracked().Zoom)
	}
	if got := ctrl.StateUntracked().Zoom; got != 1.0 {
		t.Fatalf("expected preview zoom to remain 1.0, got %v", got)
	}
}

func TestPreviewArrowsPanWhenZoomedAndNavigateWhenFit(t *testing.T) {
	host, ws, _, items := setupShortcutTestWorkspace(t)
	app := nsgotest.Start(
		t,
		MainView(host, ws),
		nsgotest.Size(1280, 820),
		nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}),
	)
	ws.RefreshAll()
	app.Settle()

	ws.OpenPreview(items[0].ID)
	app.Advance(32 * time.Millisecond)
	app.Settle()

	ctrl := ws.previewController()
	if ctrl == nil {
		t.Fatal("expected preview controller")
	}

	app.Key("right")
	app.Settle()
	if got := ws.CurrentPreviewItem().ID; got != items[1].ID {
		t.Fatalf("after right at fit zoom: got %q, want %q", got, items[1].ID)
	}

	app.Key("1")
	app.Settle()
	if st := ctrl.StateUntracked(); !st.CanPan {
		t.Fatalf("expected actual-size zoom to allow panning, got %+v", st)
	}

	app.Key("left")
	app.Settle()
	if got := ws.CurrentPreviewItem().ID; got != items[1].ID {
		t.Fatalf("expected left arrow while zoomed to pan instead of navigating, got %q", got)
	}
	if st := ctrl.StateUntracked(); st.OffsetX <= 0 {
		t.Fatalf("expected left arrow while zoomed to pan right (offsetX > 0), got %v", st.OffsetX)
	}

	app.Key("0")
	app.Settle()
	if got := ctrl.StateUntracked().Zoom; got != 1.0 {
		t.Fatalf("expected 0 key to reset zoom to 1.0, got %v", got)
	}
}

func TestGalleryPagesOverlayEscapeClosesWithoutClearingSelection(t *testing.T) {
	host, ws, svc, items := setupShortcutTestWorkspace(t)
	if _, err := svc.LinkVariants(items[0].ID, []string{items[1].ID}); err != nil {
		t.Fatalf("LinkVariants: %v", err)
	}
	app := nsgotest.Start(
		t,
		MainView(host, ws),
		nsgotest.Size(1280, 820),
		nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}),
	)
	ws.RefreshAll()
	app.Settle()

	app.Press("id:gallery-variant-toggle-" + items[0].ID)
	app.Settle()
	if ws.pagesOverlayCoverID != items[0].ID {
		t.Fatalf("expected pages overlay open for %q, got %q", items[0].ID, ws.pagesOverlayCoverID)
	}

	app.Key("Escape")
	app.Settle()
	if ws.pagesOverlayCoverID != "" {
		t.Fatalf("expected Escape to close pages overlay, got %q", ws.pagesOverlayCoverID)
	}
}

func TestTagsViewBlocksGalleryShortcuts(t *testing.T) {
	host, ws, _, items := setupShortcutTestWorkspace(t)
	app := nsgotest.Start(
		t,
		MainView(host, ws),
		nsgotest.Size(1280, 820),
		nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}),
	)
	ws.RefreshAll()
	app.Settle()

	ws.SelectItem(items[0].ID, false)
	app.Settle()
	beforeRowH := ws.RowHeight()

	app.Press("id:rail-nav-tags")
	app.Settle()
	ws.SelectItem(items[0].ID, false)
	app.Settle()

	app.Key("space")
	app.Settle()
	if ws.previewOpen.GetUntracked() {
		t.Fatal("expected Space on Tags page not to open gallery preview")
	}

	app.Key("Escape")
	app.Settle()
	if got := ws.selectedIDs.Get(); !slices.Equal(got, []string{items[0].ID}) {
		t.Fatalf("expected Escape on Tags page not to clear hidden gallery selection, got %v", got)
	}

	app.Key("mod+=")
	app.Settle()
	if got := ws.RowHeight(); got != beforeRowH {
		t.Fatalf("expected zoom shortcut on Tags page not to change rowHeight: got %v want %v", got, beforeRowH)
	}
}

func TestWorkspaceShortcutsReloadLiveOnSettingsChange(t *testing.T) {
	host, ws, svc, _ := setupShortcutTestWorkspace(t)
	app := nsgotest.Start(
		t,
		MainView(host, ws),
		nsgotest.Size(1280, 820),
		nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}),
	)
	ws.RefreshAll()
	app.Settle()

	before := ws.RowHeight()
	next := core.DefaultShortcutSettings()
	next.Bindings[core.ShortcutZoomIn] = "CmdOrCtrl+K"
	if err := svc.SetShortcutSettings(next); err != nil {
		t.Fatalf("SetShortcutSettings: %v", err)
	}
	app.Settle()

	app.Key("mod+k")
	app.Settle()
	if got := ws.RowHeight(); got <= before {
		t.Fatalf("expected rebound mod+k to zoom in gallery: before=%v after=%v", before, got)
	}
}

func TestGalleryUnselectedSpaceDoesNotOpenPreview(t *testing.T) {
	host, ws, _, items := setupShortcutTestWorkspace(t)
	app := nsgotest.Start(
		t,
		MainView(host, ws),
		nsgotest.Size(1280, 820),
		nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}),
	)
	ws.RefreshAll()
	app.Settle()

	ws.ClearSelection()
	app.Settle()
	app.Focus("id:gallery-container")
	app.Key("space")
	app.Settle()
	if ws.previewOpen.GetUntracked() {
		t.Fatal("expected Space with no selection not to open preview")
	}

	ws.SelectItem(items[0].ID, false)
	app.Settle()
	app.Key("space")
	app.Settle()
	if !ws.previewOpen.GetUntracked() {
		t.Fatal("expected Space with an item selected to open preview")
	}
}

func TestFreeformSpaceHoldDragsAndTapPreviewsSelectedItem(t *testing.T) {
	host, ws, _, items := setupShortcutTestWorkspace(t)
	ws.SavePrefs(func(p *Prefs) {
		p.LayoutMode = "freeform"
	})
	app := nsgotest.Start(
		t,
		MainView(host, ws),
		nsgotest.Size(1280, 820),
		nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}),
	)
	ws.RefreshAll()
	app.Settle()

	ws.ClearSelection()
	app.Settle()
	app.Focus("id:gallery-container")

	app.Key("space")
	app.Settle()
	if ws.previewOpen.GetUntracked() {
		t.Fatal("expected Space tap in freeform with no selection not to open preview")
	}

	ws.SelectItem(items[0].ID, false)
	app.Settle()
	app.Key("space")
	app.Settle()
	if !ws.previewOpen.GetUntracked() {
		t.Fatal("expected Space tap in freeform with selected item to open preview")
	}
	app.Key("space")
	app.Settle()
	if ws.previewOpen.GetUntracked() {
		t.Fatal("expected second Space tap to close preview in freeform")
	}
}

