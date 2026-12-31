package icons

import (
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestAllRegisteredIconsLoadAndRender(t *testing.T) {
	names := Names()
	if len(names) == 0 {
		t.Fatal("Names() returned no icons")
	}
	if !slices.IsSorted(names) {
		t.Fatal("Names() is not sorted")
	}

	for _, name := range names {
		ic := Load(name)
		if ic == nil {
			t.Fatalf("Load(%q) returned nil", name)
		}
		if ic.Line() == nil {
			t.Fatalf("Load(%q).Line() returned nil", name)
		}
		if again := Load(name + ".svg"); again != ic {
			t.Fatalf("Load(%q.svg) did not return same icon instance", name)
		}
		if svg := ic.SVG(core.RGB(0x112233)); svg == nil {
			t.Fatalf("%s.SVG() returned nil", name)
		}
	}
}

func TestTypedAccessorsAndCaching(t *testing.T) {
	accessors := []struct {
		name string
		fn   func() *Icon
	}{
		{"arrow-left", ArrowLeft},
		{"arrow-left-right", ArrowLeftRight},
		{"arrow-right", ArrowRight},
		{"bookmark", Bookmark},
		{"bring-to-front", BringToFront},
		{"brush", Brush},
		{"check", Check},
		{"chevron-down", ChevronDown},
		{"chevron-left", ChevronLeft},
		{"chevron-right", ChevronRight},
		{"chevrons-up-down", ChevronsUpDown},
		{"clock", Clock},
		{"columns-3", Columns3},
		{"copy", Copy},
		{"crown", Crown},
		{"cursor", Cursor},
		{"download", Download},
		{"ellipsis", Ellipsis},
		{"eraser", Eraser},
		{"external-link", ExternalLink},
		{"eye", Eye},
		{"file", File},
		{"file-text", FileText},
		{"film", Film},
		{"folder", Folder},
		{"folder-open", FolderOpen},
		{"folder-plus", FolderPlus},
		{"frame", Frame},
		{"gauge", Gauge},
		{"grip-vertical", GripVertical},
		{"hand", Hand},
		{"hard-drive", HardDrive},
		{"heart", Heart},
		{"image", Image},
		{"image-plus", ImagePlus},
		{"inbox", Inbox},
		{"infinity", Infinity},
		{"info", Info},
		{"key", Key},
		{"keyboard", Keyboard},
		{"layers", Layers},
		{"layout-grid", LayoutGrid},
		{"library", Library},
		{"list", List},
		{"list-filter", ListFilter},
		{"log-out", LogOut},
		{"maximize", Maximize},
		{"menu", Menu},
		{"minus", Minus},
		{"monitor", Monitor},
		{"music", Music},
		{"palette", Palette},
		{"panel-right", PanelRight},
		{"pencil", Pencil},
		{"pin", Pin},
		{"pin-off", PinOff},
		{"pipette", Pipette},
		{"plus", Plus},
		{"puzzle-piece", PuzzlePiece},
		{"redo", Redo},
		{"refresh-cw", RefreshCw},
		{"rotate-ccw", RotateCcw},
		{"scan-qr-code", ScanQrCode},
		{"search", Search},
		{"send", Send},
		{"send-to-back", SendToBack},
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
		{"undo", Undo},
		{"unlink", Unlink},
		{"upload", Upload},
		{"wand-sparkles", WandSparkles},
		{"wifi", Wifi},
		{"x", X},
		{"zoom-in", ZoomIn},
		{"zoom-out", ZoomOut},
	}

	if got, want := len(accessors), len(Names()); got != want {
		t.Fatalf("typed accessor count = %d, registry count = %d", got, want)
	}

	for _, tc := range accessors {
		first := tc.fn()
		if first == nil {
			t.Fatalf("%s() returned nil", tc.name)
		}
		if second := tc.fn(); second != first {
			t.Fatalf("%s() did not return cached *Icon", tc.name)
		}
		red := first.SVG(core.RGB(0xFF0000))
		if red == nil {
			t.Fatalf("%s().SVG(red) returned nil", tc.name)
		}
		if red2 := first.SVG(core.RGB(0xFF0000)); red2 != red {
			t.Fatalf("%s().SVG(red) did not return cached *core.SVG", tc.name)
		}
		if Load(tc.name) != first {
			t.Fatalf("Load(%q) != %s()", tc.name, tc.name)
		}
	}
}

func TestLoadRejectsInvalidAndPathTraversal(t *testing.T) {
	for _, bad := range []string{"", "../theme/presets/default-dark.json", "does-not-exist", "foo/bar"} {
		if Load(bad) != nil {
			t.Errorf("Load(%q) unexpectedly returned non-nil", bad)
		}
	}
}

func TestLoadAliases(t *testing.T) {
	cases := map[string]func() *Icon{
		"columns":         Columns3,
		"eyedropper":      Pipette,
		"filter":          ListFilter,
		"more-horizontal": Ellipsis,
		"puzzle":          PuzzlePiece,
		"rotate-cw":       RefreshCw,
		"scan-qr":         ScanQrCode,
		"sidebar":         SidebarLeft,
		"sliders":         SlidersHorizontal,
		"svg/outline/folder.svg": Folder,
	}
	for alias, want := range cases {
		if Load(alias) != want() {
			t.Errorf("Load(%q) != expected icon", alias)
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
	aliasMap := map[string]func() *Icon{
		"":         Library,
		"unknown":  Library,
		"photo":    Image,
		"color":    Palette,
		"magic":    Sparkles,
		"video":    Film,
		"audio":    Music,
		"bookmark": Bookmark,
	}
	for alias, want := range aliasMap {
		if LibraryIcon(alias)() != want() {
			t.Errorf("LibraryIcon(%q) != expected icon", alias)
		}
	}
}

func TestAllIconsRasterizeInRequestedColor(t *testing.T) {
	red := core.RGB(0xFF0000)
	blue := core.RGB(0x0000FF)
	for _, name := range Names() {
		ic := Load(name)
		if ic == nil {
			t.Fatalf("Load(%q) returned nil", name)
		}
		imgRed, err := core.RasterizeSVG(ic.SVG(red), 24, 24, 0)
		if err != nil {
			t.Fatalf("RasterizeSVG(%q, red): %v", name, err)
		}
		hasRed := false
		for i := 0; i < len(imgRed.Pix); i += 4 {
			r, g, b, a := imgRed.Pix[i], imgRed.Pix[i+1], imgRed.Pix[i+2], imgRed.Pix[i+3]
			if a == 0 {
				continue
			}
			if r > 0 {
				hasRed = true
			}
			if g > 0 || b > 0 || (a > 16 && r == 0) {
				t.Errorf("%s rendered unexpected red pixel rgba(%d,%d,%d,%d)", name, r, g, b, a)
				break
			}
		}
		if !hasRed {
			t.Errorf("%s rendered no red pixels", name)
		}
		imgBlue, err := core.RasterizeSVG(ic.SVG(blue), 24, 24, 0)
		if err != nil {
			t.Fatalf("RasterizeSVG(%q, blue): %v", name, err)
		}
		hasBlue := false
		for i := 0; i < len(imgBlue.Pix); i += 4 {
			r, g, b, a := imgBlue.Pix[i], imgBlue.Pix[i+1], imgBlue.Pix[i+2], imgBlue.Pix[i+3]
			if a == 0 {
				continue
			}
			if b > 0 {
				hasBlue = true
			}
			if r > 0 || g > 0 || (a > 16 && b == 0) {
				t.Errorf("%s rendered unexpected blue pixel rgba(%d,%d,%d,%d)", name, r, g, b, a)
				break
			}
		}
		if !hasBlue {
			t.Errorf("%s rendered no blue pixels", name)
		}
	}
}

func TestCustomSVGIconsPreserveCurrentColor(t *testing.T) {
	svg := core.MustParseSVG([]byte(strings.TrimSpace(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="12" cy="12" r="8" fill="currentColor"/></svg>`)))
	ic := FromSVG(svg)
	if !ic.IsCustomSVG() {
		t.Fatal("expected IsCustomSVG() == true")
	}
	if ic.SVG(core.RGB(0xFF0000)) != svg {
		t.Fatal("expected FromSVG to return original SVG")
	}
}
