package theme

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestBuiltinsAreProtectedAndValid(t *testing.T) {
	builtins, err := Builtins()
	if err != nil {
		t.Fatal(err)
	}
	if len(builtins) != 4 {
		t.Fatalf("builtins = %d, want 4", len(builtins))
	}
	appearances := map[Appearance]int{}
	for _, th := range builtins {
		appearances[th.Appearance]++
		if !th.Builtin {
			t.Fatalf("%s is not marked built-in", th.ID)
		}
		if err := th.Validate(); err != nil {
			t.Fatal(err)
		}
		if th.Colors.Success == "" {
			t.Fatalf("%s missing success token", th.ID)
		}
	}
	if appearances[Light] == 0 || appearances[Dark] == 0 {
		t.Fatalf("builtins lack a light or dark variant: %v", appearances)
	}
}

func TestAppearanceComesFromTheID(t *testing.T) {
	cases := map[string]Appearance{
		"nord-light":    Light,
		"nord-dark":     Dark,
		"default-light": Light,
	}
	for id, want := range cases {
		got, err := AppearanceFor(id)
		if err != nil || got != want {
			t.Fatalf("AppearanceFor(%q) = %q, %v; want %q", id, got, err, want)
		}
	}
	if _, err := AppearanceFor("nord"); err == nil {
		t.Fatal("an ID without a suffix was accepted")
	}
}

func TestUserThemesMergeAndProtectedIDsAreIgnored(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "mine-dark.json"), []byte(`{"colors":{"accent":"#ff0000"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "default-dark.json"), []byte(`{"colors":{"background":"#000000"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken-light.json"), []byte(`{"colors":{"accent":"nope"}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	themes := Load(dir)
	var mine, def *Theme
	for _, th := range themes {
		switch th.ID {
		case "mine-dark":
			mine = th
		case "default-dark":
			def = th
		}
	}
	if mine == nil {
		t.Fatal("valid user theme was not loaded")
	}
	if mine.Colors.Accent != "#ff0000" {
		t.Fatalf("accent = %q, want #ff0000", mine.Colors.Accent)
	}
	if mine.Colors.Background != "#141416" {
		t.Fatalf("missing token did not fall back: background = %q", mine.Colors.Background)
	}
	if mine.Colors.Success == "" {
		t.Fatal("missing success token did not fall back")
	}
	if def == nil || def.Colors.Background != "#141416" {
		t.Fatal("a user file replaced protected default-dark")
	}
	for _, th := range themes {
		if th.ID == "broken-light" {
			t.Fatal("invalid user theme was kept")
		}
	}
}

func TestColorFormatRoundTrips(t *testing.T) {
	for _, raw := range []string{"#ffffff", "#00000059", "#6ea8ff", "#1234"} {
		col, err := ParseColor(raw)
		if err != nil {
			t.Fatalf("ParseColor(%q): %v", raw, err)
		}
		got := FormatColor(col)
		back, err := ParseColor(got)
		if err != nil || back != col {
			t.Fatalf("round trip %q -> %q -> %v", raw, got, err)
		}
	}
	if _, err := ParseColor("red"); err == nil {
		t.Fatal("invalid colour was accepted")
	}
}

func TestBuildCoreThemeMapsRolesAndAccent(t *testing.T) {
	light := Default(Light)
	dark := Default(Dark)
	customAccent := core.RGB(0x10b981)

	ct := BuildCoreTheme(light, dark, customAccent)
	if ct.Light.Accent != customAccent || ct.Dark.Accent != customAccent {
		t.Fatalf("custom accent not applied: light=%v dark=%v", ct.Light.Accent, ct.Dark.Accent)
	}
	if _, ok := ct.Light.Color("sidebar"); !ok {
		t.Fatal("missing custom role 'sidebar'")
	}
	if _, ok := ct.Dark.Color("starStrong"); !ok {
		t.Fatal("missing custom role 'starStrong'")
	}
	if _, ok := ct.Light.Color("inset"); !ok {
		t.Fatal("missing ui role 'inset'")
	}
}

func TestSaveCloneAndNextCopyID(t *testing.T) {
	dir := t.TempDir()
	def := Default(Light)
	cp := def.Clone()
	if cp == def {
		t.Fatal("Clone returned same pointer")
	}
	cp.Colors.Accent = "#123456"
	if def.Colors.Accent == "#123456" {
		t.Fatal("mutating clone affected source")
	}

	// Builtin ID must be rejected.
	if err := Save(dir, cp); err == nil {
		t.Fatal("Save accepted builtin ID")
	}

	existing := map[string]*Theme{
		"default-light":      def,
		"default-copy-light": {},
	}
	nextID := NextCopyID("default-light", existing)
	if nextID != "default-copy-2-light" {
		t.Fatalf("NextCopyID = %q, want default-copy-2-light", nextID)
	}

	cp.ID = nextID
	cp.Builtin = false
	if err := Save(dir, cp); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	loaded := Load(dir)
	var found *Theme
	for _, th := range loaded {
		if th.ID == nextID {
			found = th
			break
		}
	}
	if found == nil {
		t.Fatalf("saved theme %q not loaded", nextID)
	}
	if found.Colors.Accent != "#123456" {
		t.Fatalf("saved accent = %q, want #123456", found.Colors.Accent)
	}
}
