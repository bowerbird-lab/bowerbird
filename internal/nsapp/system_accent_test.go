package nsapp

import (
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

func TestSystemAccentHostParamAndEnvPrecedence(t *testing.T) {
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
	wantTheme := sharedtheme.MustColor(sharedtheme.Default(sharedtheme.Light).Colors.Accent)
	if gotAccent != wantTheme {
		t.Fatalf("cleared accent fallback = %#08x, want theme accent %#08x", gotAccent, wantTheme)
	}

	host.UpdatePrefs(func(p *Prefs) { p.SystemAccent = false })
	app.SetAccentColor(envAccent)
	if gotAccent != wantTheme {
		t.Fatalf("SystemAccent=false suppressed check failed: got %#08x, want %#08x", gotAccent, wantTheme)
	}

	if got := resolveSystemAccent(nil, "#3584e4"); got != nsgocore.RGB(0x3584e4) {
		t.Fatalf("resolveSystemAccent(nil) = %#08x, want %#08x", got, nsgocore.RGB(0x3584e4))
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
	host.lastSystemAccent.Store(uint64(accent))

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
