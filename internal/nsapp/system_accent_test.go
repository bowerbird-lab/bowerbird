package nsapp

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"bowerbird/core"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	sharedtheme "github.com/owocc/bowerbird/shared/theme"
)

func TestSystemAccentAppliesAndFollowsLiveChanges(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", dataDir)
	mgr := core.NewLibraryManager()
	t.Cleanup(mgr.Shutdown)
	svc := core.NewService(mgr)
	core.AttachManager(svc, mgr)
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)

	defaultLight := sharedtheme.Default(sharedtheme.Light)
	themeAccent := sharedtheme.MustColor(defaultLight.Colors.Accent)

	var gotAccent, gotText nsgocore.Color
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		host.ApplyThemeToScope(cx)
		cx.Effect(func() {
			host.ApplyThemeToScope(cx)
		})
		cx.Effect(func() {
			p := cx.Palette()
			gotAccent = p.Accent
			gotText = p.AccentText
		})
		return nsgocore.View{}
	}, nsgotest.Size(320, 240))

	if gotAccent != themeAccent {
		t.Fatalf("initial accent = %#08x, want theme accent %#08x", gotAccent, themeAccent)
	}

	magenta := nsgocore.RGB(0xd946ef)
	app.SetAccentColor(magenta)
	if gotAccent != magenta {
		t.Fatalf("after SetAccentColor(magenta): accent = %#08x, want %#08x", gotAccent, magenta)
	}
	if gotText != sharedtheme.AccentText(magenta) {
		t.Fatalf("after SetAccentColor(magenta): accentText = %#08x, want %#08x", gotText, sharedtheme.AccentText(magenta))
	}

	brightYellow := nsgocore.RGB(0xfef08a)
	app.SetAccentColor(brightYellow)
	if gotAccent != brightYellow {
		t.Fatalf("after SetAccentColor(yellow): accent = %#08x, want %#08x", gotAccent, brightYellow)
	}
	if gotText != nsgocore.RGB(0x000000) {
		t.Fatalf("after SetAccentColor(yellow): accentText = %#08x, want black", gotText)
	}

	host.UpdatePrefs(func(p *Prefs) { p.SystemAccent = false })
	app.SetAccentColor(brightYellow)
	if gotAccent != themeAccent {
		t.Fatalf("with SystemAccent=false: accent = %#08x, want theme accent %#08x", gotAccent, themeAccent)
	}

	host.UpdatePrefs(func(p *Prefs) { p.SystemAccent = true })
	app.SetAccentColor(brightYellow)
	if gotAccent != brightYellow {
		t.Fatalf("with SystemAccent=true again: accent = %#08x, want %#08x", gotAccent, brightYellow)
	}
}

func TestSystemAccentHostParamAndPlatformFallback(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", dataDir)
	mgr := core.NewLibraryManager()
	t.Cleanup(mgr.Shutdown)
	svc := core.NewService(mgr)
	core.AttachManager(svc, mgr)
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)

	envAccent := nsgocore.RGB(0x3584e4)
	host.peerEnv.Accent = "#10b981"
	host.systemAccentReader = func() nsgocore.Color {
		return nsgocore.Color(0xef444400)
	}

	var gotAccent nsgocore.Color
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		host.ApplyThemeToScope(cx)
		cx.Effect(func() {
			host.ApplyThemeToScope(cx)
			gotAccent = cx.Palette().Accent
		})
		return nsgocore.View{}
	}, nsgotest.Size(200, 120))

	if gotAccent != nsgocore.RGB(0x10b981) {
		t.Fatalf("peerEnv fallback accent = %#08x, want %#08x", gotAccent, nsgocore.RGB(0x10b981))
	}

	app.SetAccentColor(envAccent)
	if gotAccent != envAccent {
		t.Fatalf("env accent = %#08x, want %#08x", gotAccent, envAccent)
	}

	host.peerEnv.Accent = ""
	app.SetAccentColor(0)
	if gotAccent != nsgocore.RGB(0xef4444) {
		t.Fatalf("platform fallback normalized accent = %#08x, want %#08x", gotAccent, nsgocore.RGB(0xef4444))
	}

	host.UpdatePrefs(func(p *Prefs) { p.SystemAccent = false })
	app.SetAccentColor(0)
	wantTheme := sharedtheme.MustColor(sharedtheme.Default(sharedtheme.Light).Colors.Accent)
	if gotAccent != wantTheme {
		t.Fatalf("SystemAccent=false suppressed check failed: got %#08x, want %#08x", gotAccent, wantTheme)
	}

	if got := resolveSystemAccent(nil, "", func() nsgocore.Color { return nsgocore.Color(0x3584e400) }); got != nsgocore.RGB(0x3584e4) {
		t.Fatalf("resolveSystemAccent(nil) normalized = %#08x, want %#08x", got, nsgocore.RGB(0x3584e4))
	}
}

func TestPluginThemePayloadRespectsSystemAccent(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", dataDir)
	mgr := core.NewLibraryManager()
	t.Cleanup(mgr.Shutdown)
	svc := core.NewService(mgr)
	core.AttachManager(svc, mgr)
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)

	origLightAccent := host.themes.ByID[sharedtheme.DefaultLight].Colors.Accent
	origDarkAccent := host.themes.ByID[sharedtheme.DefaultDark].Colors.Accent

	accent := nsgocore.RGB(0xffcc00)
	host.lastSystemAccent.Store(uint32(accent))

	_, light, dark := resolvePluginThemePayload(host)
	wantHex := sharedtheme.FormatColor(accent)
	wantOnHex := sharedtheme.FormatColor(sharedtheme.AccentText(accent))
	if light.Colors.Accent != wantHex || light.Colors.OnAccent != wantOnHex {
		t.Fatalf("light plugin theme = (%s, %s), want (%s, %s)", light.Colors.Accent, light.Colors.OnAccent, wantHex, wantOnHex)
	}
	if dark.Colors.Accent != wantHex || dark.Colors.OnAccent != wantOnHex {
		t.Fatalf("dark plugin theme = (%s, %s), want (%s, %s)", dark.Colors.Accent, dark.Colors.OnAccent, wantHex, wantOnHex)
	}
	if host.themes.ByID[sharedtheme.DefaultLight].Colors.Accent != origLightAccent {
		t.Fatalf("catalog light theme was mutated: got %s, want %s", host.themes.ByID[sharedtheme.DefaultLight].Colors.Accent, origLightAccent)
	}
	if host.themes.ByID[sharedtheme.DefaultDark].Colors.Accent != origDarkAccent {
		t.Fatalf("catalog dark theme was mutated: got %s, want %s", host.themes.ByID[sharedtheme.DefaultDark].Colors.Accent, origDarkAccent)
	}

	host.UpdatePrefs(func(p *Prefs) { p.SystemAccent = false })
	_, light, dark = resolvePluginThemePayload(host)
	if light.Colors.Accent != origLightAccent || dark.Colors.Accent != origDarkAccent {
		t.Fatalf("SystemAccent=false plugin theme = (%s, %s), want (%s, %s)", light.Colors.Accent, dark.Colors.Accent, origLightAccent, origDarkAccent)
	}
}

func TestSystemAccentParsers(t *testing.T) {
	if got := parseWindowsABGR(0xffb85f00); got != nsgocore.RGB(0x005fb8) {
		t.Fatalf("parseWindowsABGR(0xffb85f00) = %#08x, want %#08x", got, nsgocore.RGB(0x005fb8))
	}
	if got := parseWindowsARGB(0xc40078d7); got != nsgocore.RGB(0x0078d7) {
		t.Fatalf("parseWindowsARGB(0xc40078d7) = %#08x, want %#08x", got, nsgocore.RGB(0x0078d7))
	}

	if got := macOSAccentColorForCode(4); got != nsgocore.RGB(0x007aff) {
		t.Fatalf("macOSAccentColorForCode(4) = %#08x, want %#08x", got, nsgocore.RGB(0x007aff))
	}
	if got := macOSAccentColorForCode(99); got != 0 {
		t.Fatalf("macOSAccentColorForCode(99) = %#08x, want 0", got)
	}

	if got := packAccentSRGB(1, 0, 0.5); got != nsgocore.RGB(0xff0080) {
		t.Fatalf("packAccentSRGB(1, 0, 0.5) = %#08x, want %#08x", got, nsgocore.RGB(0xff0080))
	}
	for _, bad := range [][3]float64{
		{math.NaN(), 0, 0},
		{math.Inf(1), 0, 0},
		{-0.1, 0, 0},
		{1.1, 0, 0},
	} {
		if got := packAccentSRGB(bad[0], bad[1], bad[2]); got != 0 {
			t.Fatalf("packAccentSRGB(%v) = %#08x, want 0", bad, got)
		}
	}

	kde := `
# comment
[General]
AccentColor=233,84,32
[Colors:Selection]
BackgroundNormal=#3daee9
`
	exp, sel := parseKDEAccentColor(kde)
	if exp != nsgocore.RGB(0xe95420) || sel != nsgocore.RGB(0x3daee9) {
		t.Fatalf("parseKDEAccentColor = (%#08x, %#08x), want (%#08x, %#08x)", exp, sel, nsgocore.RGB(0xe95420), nsgocore.RGB(0x3daee9))
	}

	exp, sel = parseKDEAccentColor("[General]\nAccentColor=invalid\n[Colors:Selection]\nBackgroundNormal=999,1,2\n")
	if exp != 0 || sel != 0 {
		t.Fatalf("parseKDEAccentColor invalid = (%#08x, %#08x), want (0, 0)", exp, sel)
	}

	css := `
@define-color brand #e95420;
@define-color accent_color @brand;
@define-color theme_selected_bg_color rgb(53, 132, 228);
`
	if got := parseGTKCSSAccentColor(css); got != nsgocore.RGB(0xe95420) {
		t.Fatalf("parseGTKCSSAccentColor(alias) = %#08x, want %#08x", got, nsgocore.RGB(0xe95420))
	}
	cssPriority := `
@define-color accent_bg_color rgba(16, 185, 129, 0.85);
@define-color accent_color #f00;
`
	if got := parseGTKCSSAccentColor(cssPriority); got != nsgocore.RGB(0x10b981) {
		t.Fatalf("parseGTKCSSAccentColor(priority) = %#08x, want %#08x", got, nsgocore.RGB(0x10b981))
	}
	cssCycle := `
@define-color accent_bg_color @a;
@define-color a @b;
@define-color b @a;
@define-color theme_selected_bg_color #3a8;
`
	if got := parseGTKCSSAccentColor(cssCycle); got != nsgocore.RGB(0x33aa88) {
		t.Fatalf("parseGTKCSSAccentColor(cycle fallback) = %#08x, want %#08x", got, nsgocore.RGB(0x33aa88))
	}
}

func TestLinuxSystemAccentFromConfigDir(t *testing.T) {
	dir := t.TempDir()
	if got := linuxSystemAccentFromConfigDir(dir); got != 0 {
		t.Fatalf("empty dir accent = %#08x, want 0", got)
	}

	if err := os.WriteFile(filepath.Join(dir, "kdeglobals"), []byte("[Colors:Selection]\nBackgroundNormal=61,174,233\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := linuxSystemAccentFromConfigDir(dir); got != nsgocore.RGB(0x3daee9) {
		t.Fatalf("kde selection fallback = %#08x, want %#08x", got, nsgocore.RGB(0x3daee9))
	}

	gtk3Dir := filepath.Join(dir, "gtk-3.0")
	if err := os.MkdirAll(gtk3Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gtk3Dir, "gtk.css"), []byte("@define-color theme_selected_bg_color #2190a4;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := linuxSystemAccentFromConfigDir(dir); got != nsgocore.RGB(0x2190a4) {
		t.Fatalf("gtk3 over kde selection = %#08x, want %#08x", got, nsgocore.RGB(0x2190a4))
	}

	gtk4Dir := filepath.Join(dir, "gtk-4.0")
	if err := os.MkdirAll(gtk4Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gtk4Dir, "gtk.css"), []byte("@define-color accent_bg_color #3a944a;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := linuxSystemAccentFromConfigDir(dir); got != nsgocore.RGB(0x3a944a) {
		t.Fatalf("gtk4 over gtk3 = %#08x, want %#08x", got, nsgocore.RGB(0x3a944a))
	}

	if err := os.WriteFile(filepath.Join(dir, "kdeglobals"), []byte("[General]\nAccentColor=237,91,0\n[Colors:Selection]\nBackgroundNormal=61,174,233\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := linuxSystemAccentFromConfigDir(dir); got != nsgocore.RGB(0xed5b00) {
		t.Fatalf("kde explicit over gtk4 = %#08x, want %#08x", got, nsgocore.RGB(0xed5b00))
	}
}
