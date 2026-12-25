package icons

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestAllEmbeddedSVGsParse(t *testing.T) {
	names := Names()
	if len(names) == 0 {
		t.Fatal("Names() returned no embedded SVG icons")
	}

	entries, err := fs.ReadDir(FS, "svg/outline")
	if err != nil {
		t.Fatalf("ReadDir(svg/outline): %v", err)
	}
	var svgCount int
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".svg") {
			svgCount++
		}
	}
	if len(names) != svgCount {
		t.Fatalf("Names() len = %d, want %d", len(names), svgCount)
	}

	for _, name := range names {
		raw, ok := Raw(name)
		if !ok || len(raw) == 0 {
			t.Fatalf("Raw(%q) failed", name)
		}
		if _, err := core.ParseSVG(raw); err != nil {
			t.Fatalf("ParseSVG(%q) failed: %v", name, err)
		}
		loaded := Load(name)
		if loaded == nil {
			t.Fatalf("Load(%q) returned nil", name)
		}
		if again := Load(name + ".svg"); again != loaded {
			t.Fatalf("Load(%q) did not return cached *core.SVG", name)
		}
	}
}

func TestTypedAccessorsAndCaching(t *testing.T) {
	accessors := []struct {
		name string
		fn   func() *core.SVG
	}{
		{"arrow-left", ArrowLeft},
		{"arrow-left-right", ArrowLeftRight},
		{"arrow-right", ArrowRight},
		{"bookmark", Bookmark},
		{"check", Check},
		{"chevron-down", ChevronDown},
		{"chevron-left", ChevronLeft},
		{"chevron-right", ChevronRight},
		{"chevrons-up-down", ChevronsUpDown},
		{"clock", Clock},
		{"columns-3", Columns3},
		{"copy", Copy},
		{"crown", Crown},
		{"download", Download},
		{"ellipsis", Ellipsis},
		{"external-link", ExternalLink},
		{"eye", Eye},
		{"file", File},
		{"file-text", FileText},
		{"film", Film},
		{"folder", Folder},
		{"folder-open", FolderOpen},
		{"folder-plus", FolderPlus},
		{"gauge", Gauge},
		{"grip-vertical", GripVertical},
		{"hard-drive", HardDrive},
		{"heart", Heart},
		{"image", Image},
		{"image-plus", ImagePlus},
		{"inbox", Inbox},
		{"info", Info},
		{"keyboard", Keyboard},
		{"layers", Layers},
		{"layout-grid", LayoutGrid},
		{"library", Library},
		{"list", List},
		{"list-filter", ListFilter},
		{"log-out", LogOut},
		{"menu", Menu},
		{"monitor", Monitor},
		{"music", Music},
		{"palette", Palette},
		{"panel-right", PanelRight},
		{"pencil", Pencil},
		{"plus", Plus},
		{"puzzle-piece", PuzzlePiece},
		{"refresh-cw", RefreshCw},
		{"rotate-ccw", RotateCcw},
		{"scan-qr-code", ScanQrCode},
		{"search", Search},
		{"settings", Settings},
		{"share-2", Share2},
		{"sidebar-left", SidebarLeft},
		{"sidebar-outline", SidebarOutline},
		{"sidebar-right", SidebarRight},
		{"sliders-horizontal", SlidersHorizontal},
		{"sparkles", Sparkles},
		{"star", Star},
		{"tag", Tag},
		{"terminal", Terminal},
		{"trash", Trash},
		{"unlink", Unlink},
		{"upload", Upload},
		{"wifi", Wifi},
		{"x", X},
		{"zoom-in", ZoomIn},
		{"zoom-out", ZoomOut},
	}

	if got, want := len(accessors), len(Names()); got != want {
		t.Fatalf("typed accessor count = %d, svg file count = %d", got, want)
	}

	for _, tc := range accessors {
		first := tc.fn()
		if first == nil {
			t.Fatalf("%s() returned nil", tc.name)
		}
		if second := tc.fn(); second != first {
			t.Fatalf("%s() did not return cached *core.SVG", tc.name)
		}
	}
}

func TestLoadRejectsInvalidAndPathTraversal(t *testing.T) {
	for _, bad := range []string{"", "../theme/presets/default-dark.json", "does-not-exist", "foo/bar"} {
		if _, ok := Raw(bad); ok {
			t.Errorf("Raw(%q) unexpectedly succeeded", bad)
		}
		if Load(bad) != nil {
			t.Errorf("Load(%q) unexpectedly returned non-nil", bad)
		}
	}
}

func TestLibraryIconAndChoices(t *testing.T) {
	if len(LibraryChoices) == 0 {
		t.Fatal("LibraryChoices must not be empty")
	}
	for _, c := range LibraryChoices {
		if c.Name == "" || c.Icon == nil || c.Icon() == nil {
			t.Fatalf("invalid LibraryChoices entry: %+v", c)
		}
		if LibraryIcon(c.Name)() != c.Icon() {
			t.Errorf("LibraryIcon(%q) mismatch with LibraryChoices", c.Name)
		}
	}
	aliases := map[string]func() *core.SVG{
		"":         Library,
		"unknown":  Library,
		"photo":    Image,
		"color":    Palette,
		"magic":    Sparkles,
		"video":    Film,
		"audio":    Music,
		"bookmark": Bookmark,
	}
	for alias, want := range aliases {
		if LibraryIcon(alias)() != want() {
			t.Errorf("LibraryIcon(%q) != expected icon", alias)
		}
	}
}

func TestAllEmbeddedSVGsUseCurrentColor(t *testing.T) {
	tint := core.RGB(0xFF0000)
	for _, name := range Names() {
		raw, ok := Raw(name)
		if !ok {
			t.Fatalf("Raw(%q) failed", name)
		}
		src := string(raw)
		if !strings.Contains(src, "currentColor") {
			t.Errorf("%s.svg does not use currentColor", name)
		}
		if strings.Contains(src, `fill="#`) || strings.Contains(src, `stroke="#`) {
			t.Errorf("%s.svg contains hardcoded hex color", name)
		}
		img, err := core.RasterizeSVG(Load(name), 24, 24, tint)
		if err != nil {
			t.Fatalf("RasterizeSVG(%q): %v", name, err)
		}
		tinted := false
		for i := 0; i < len(img.Pix); i += 4 {
			r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
			if a == 0 {
				continue
			}
			if r > 0 {
				tinted = true
			}
			if g > 0 || b > 0 || (a > 16 && r == 0) {
				t.Errorf("%s.svg rendered untinted pixel rgba(%d,%d,%d,%d)", name, r, g, b, a)
				break
			}
		}
		if !tinted {
			t.Errorf("%s.svg rendered no tinted pixels", name)
		}
	}
}
