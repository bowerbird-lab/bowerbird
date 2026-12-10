// Package theme loads and validates Bowerbird JSON colour themes for both
// desktop and mobile NSGo clients.
package theme

import (
	"embed"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
)

// Appearance is the light or dark mode a theme describes.
type Appearance string

const (
	Light Appearance = "light"
	Dark  Appearance = "dark"
)

// BuiltinIDs are reserved for the embedded defaults. User files with these IDs
// are ignored so the shipped palette can never be replaced or damaged.
var BuiltinIDs = map[string]bool{
	"default-light": true,
	"default-dark":  true,
	"sand-light":    true,
	"midnight-dark": true,
}

// DefaultIDs are the embedded defaults for each appearance.
const (
	DefaultLight = "default-light"
	DefaultDark  = "default-dark"
)

// DefaultButtonRadius is the default button corner radius when unset in mobile contexts.
const DefaultButtonRadius float32 = 999

// Colors holds every colour token the app paints with. Values are CSS-like
// #rgb, #rrggbb and #rrggbbaa strings.
type Colors struct {
	Window     string `json:"window"`
	Background string `json:"background"`
	Sidebar    string `json:"sidebar"`
	Surface    string `json:"surface"`
	SurfaceAlt string `json:"surfaceAlt"`
	Text       string `json:"text"`
	TextMuted  string `json:"textMuted"`
	TextFaint  string `json:"textFaint"`
	Border     string `json:"border"`
	Hover      string `json:"hover"`
	Pressed    string `json:"pressed"`
	Accent     string `json:"accent"`
	OnAccent   string `json:"onAccent"`
	Danger     string `json:"danger"`
	Warning    string `json:"warning"`
	Info       string `json:"info"`
	Star       string `json:"star"`
	StarStrong string `json:"starStrong"`
	Shadow     string `json:"shadow"`
	Overlay    string `json:"overlay"`
	Preview    string `json:"preview"`
	Badge      string `json:"badge"`
	OnBadge    string `json:"onBadge"`
	Success    string `json:"success"`
}

// Material holds the parameters of the system blur material and optional radius tokens.
type Material struct {
	SidebarOpacity float32  `json:"sidebarOpacity"`
	HeaderTint     string   `json:"headerTint"`
	HeaderBlur     float32  `json:"headerBlurRadius"`
	PillRadius     float32  `json:"pillRadius,omitempty"`
	ButtonRadius   *float32 `json:"buttonRadius,omitempty"`
	MenuRadius     float32  `json:"menuRadius,omitempty"`
}

// Theme is one colour variant, loaded from one JSON file.
type Theme struct {
	ID         string     `json:"-"`
	Appearance Appearance `json:"-"`
	Builtin    bool       `json:"-"`
	Colors     Colors     `json:"colors"`
	Material   Material   `json:"material"`
}

// ButtonRadius returns the configured button corner radius, falling back to
// DefaultButtonRadius (full-round) when unset.
func (t *Theme) ButtonRadius() float32 {
	if t != nil && t.Material.ButtonRadius != nil && *t.Material.ButtonRadius >= 0 {
		return *t.Material.ButtonRadius
	}
	return DefaultButtonRadius
}

// FormatButtonRadius formats r as a token string for core.Theme.Tokens.
func FormatButtonRadius(r float32) string {
	return strconv.FormatFloat(float64(r), 'f', -1, 32)
}

//go:embed presets/*.json
var presets embed.FS

// IDFor returns the file stem used as a theme's ID, without the .json suffix.
func IDFor(path string) string {
	return strings.TrimSuffix(filepath.Base(path), ".json")
}

// AppearanceFor derives the appearance from an ID's -light / -dark suffix.
func AppearanceFor(id string) (Appearance, error) {
	switch {
	case strings.HasSuffix(id, "-light"):
		return Light, nil
	case strings.HasSuffix(id, "-dark"):
		return Dark, nil
	default:
		return "", fmt.Errorf("theme %q: file name must end with -light or -dark", id)
	}
}

// DefaultID returns the embedded default for appearance.
func DefaultID(appearance Appearance) string {
	if appearance == Dark {
		return DefaultDark
	}
	return DefaultLight
}

// Default returns the embedded theme for appearance, used as a last-resort
// palette when the theme index is empty.
func Default(appearance Appearance) *Theme {
	id := DefaultID(appearance)
	raw, err := presets.ReadFile("presets/" + id + ".json")
	if err != nil {
		return &Theme{ID: id, Appearance: appearance, Builtin: true}
	}
	t, err := Parse(id, raw)
	if err != nil {
		return &Theme{ID: id, Appearance: appearance, Builtin: true}
	}
	t.Builtin = true
	return t
}

// Builtins returns the embedded default themes.
func Builtins() ([]*Theme, error) {
	entries, err := presets.ReadDir("presets")
	if err != nil {
		return nil, err
	}
	out := make([]*Theme, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		raw, err := presets.ReadFile("presets/" + entry.Name())
		if err != nil {
			return nil, err
		}
		t, err := Parse(IDFor(entry.Name()), raw)
		if err != nil {
			return nil, err
		}
		t.Builtin = true
		out = append(out, t)
	}
	sortThemes(out)
	return out, nil
}

// Parse reads one theme file. The ID decides the appearance and must end with
// -light or -dark.
func Parse(id string, raw []byte) (*Theme, error) {
	appearance, err := AppearanceFor(id)
	if err != nil {
		return nil, err
	}
	var t Theme
	if err := json.Unmarshal(raw, &t); err != nil {
		return nil, fmt.Errorf("theme %q: %w", id, err)
	}
	t.ID, t.Appearance = id, appearance
	return &t, nil
}

// Load returns the built-in themes followed by the valid user themes in dir.
// Missing colour tokens in a user theme fall back to the matching built-in
// variant, and invalid files are skipped rather than taking the UI down.
func Load(dir string) []*Theme {
	builtins, err := Builtins()
	if err != nil {
		return nil
	}
	byID := make(map[string]*Theme, len(builtins))
	for _, t := range builtins {
		byID[t.ID] = t
	}
	out := append([]*Theme(nil), builtins...)
	if strings.TrimSpace(dir) == "" {
		return out
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		id := IDFor(entry.Name())
		if BuiltinIDs[id] {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		t, err := Parse(id, raw)
		if err != nil {
			log.Printf("[Theme] skipping %s: %v", entry.Name(), err)
			continue
		}
		base := byID[DefaultLight]
		if t.Appearance == Dark {
			base = byID[DefaultDark]
		}
		t = Merge(base, t)
		if err := t.Validate(); err != nil {
			log.Printf("[Theme] skipping %s: %v", entry.Name(), err)
			continue
		}
		out = append(out, t)
	}
	sortThemes(out)
	return out
}

// Merge fills tokens missing from t with the values of base, so hand-written
// themes only need the colours they want to change.
func Merge(base, t *Theme) *Theme {
	if base == nil || t == nil {
		return t
	}
	c, b := t.Colors, base.Colors
	c.Window = or(c.Window, b.Window)
	c.Background = or(c.Background, b.Background)
	c.Sidebar = or(c.Sidebar, b.Sidebar)
	c.Surface = or(c.Surface, b.Surface)
	c.SurfaceAlt = or(c.SurfaceAlt, b.SurfaceAlt)
	c.Text = or(c.Text, b.Text)
	c.TextMuted = or(c.TextMuted, b.TextMuted)
	c.TextFaint = or(c.TextFaint, b.TextFaint)
	c.Border = or(c.Border, b.Border)
	c.Hover = or(c.Hover, b.Hover)
	c.Pressed = or(c.Pressed, b.Pressed)
	c.Accent = or(c.Accent, b.Accent)
	c.OnAccent = or(c.OnAccent, b.OnAccent)
	c.Danger = or(c.Danger, b.Danger)
	c.Warning = or(c.Warning, b.Warning)
	c.Info = or(c.Info, b.Info)
	c.Star = or(c.Star, b.Star)
	c.StarStrong = or(c.StarStrong, b.StarStrong)
	c.Shadow = or(c.Shadow, b.Shadow)
	c.Overlay = or(c.Overlay, b.Overlay)
	c.Preview = or(c.Preview, b.Preview)
	c.Badge = or(c.Badge, b.Badge)
	c.OnBadge = or(c.OnBadge, b.OnBadge)
	c.Success = or(c.Success, b.Success)
	t.Colors = c

	if t.Material.SidebarOpacity == 0 && t.Material.HeaderTint == "" && t.Material.HeaderBlur == 0 &&
		t.Material.PillRadius == 0 && t.Material.ButtonRadius == nil && t.Material.MenuRadius == 0 {
		t.Material = base.Material
	} else {
		if t.Material.HeaderTint == "" {
			t.Material.HeaderTint = base.Material.HeaderTint
		}
		if t.Material.ButtonRadius == nil {
			t.Material.ButtonRadius = base.Material.ButtonRadius
		}
	}
	return t
}

func or(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

func sortThemes(themes []*Theme) {
	sort.SliceStable(themes, func(i, j int) bool {
		if themes[i].Builtin != themes[j].Builtin {
			return themes[i].Builtin
		}
		if themes[i].Appearance != themes[j].Appearance {
			return themes[i].Appearance == Light
		}
		return themes[i].ID < themes[j].ID
	})
}

// ParseColor parses a theme colour token, accepting #rgb, #rrggbb and #rrggbbaa.
func ParseColor(s string) (core.Color, error) {
	s = strings.TrimSpace(s)
	switch {
	case len(s) == 4 && s[0] == '#':
		s = "#" + string([]byte{s[1], s[1], s[2], s[2], s[3], s[3]})
	case len(s) == 5 && s[0] == '#':
		s = "#" + string([]byte{s[1], s[1], s[2], s[2], s[3], s[3], s[4], s[4]})
	}
	if (len(s) != 7 && len(s) != 9) || s[0] != '#' {
		return 0, fmt.Errorf("invalid colour %q", s)
	}
	return core.ParseColor(s)
}

// MustColor parses a theme colour token and falls back to 0 when invalid.
func MustColor(s string) core.Color {
	c, err := ParseColor(s)
	if err != nil {
		return 0
	}
	return c
}

// FormatColor writes a colour as #rrggbb, or #rrggbbaa when translucent.
func FormatColor(c core.Color) string {
	r, g, b, a := c.Components()
	if a >= 0.999 {
		return fmt.Sprintf("#%02x%02x%02x", uint8(r*255+0.5), uint8(g*255+0.5), uint8(b*255+0.5))
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", uint8(r*255+0.5), uint8(g*255+0.5), uint8(b*255+0.5), uint8(a*255+0.5))
}

// Validate reports the first colour token that cannot be parsed.
func (t *Theme) Validate() error {
	for name, value := range map[string]string{
		"window": t.Colors.Window, "background": t.Colors.Background,
		"sidebar": t.Colors.Sidebar, "surface": t.Colors.Surface,
		"surfaceAlt": t.Colors.SurfaceAlt, "text": t.Colors.Text,
		"textMuted": t.Colors.TextMuted, "textFaint": t.Colors.TextFaint,
		"border": t.Colors.Border, "hover": t.Colors.Hover,
		"pressed": t.Colors.Pressed, "accent": t.Colors.Accent,
		"onAccent": t.Colors.OnAccent, "danger": t.Colors.Danger,
		"warning": t.Colors.Warning, "info": t.Colors.Info,
		"star": t.Colors.Star, "starStrong": t.Colors.StarStrong,
		"shadow": t.Colors.Shadow, "overlay": t.Colors.Overlay,
		"preview": t.Colors.Preview, "badge": t.Colors.Badge,
		"onBadge": t.Colors.OnBadge, "success": t.Colors.Success,
	} {
		if _, err := ParseColor(value); err != nil {
			return fmt.Errorf("theme %q: %s: %w", t.ID, name, err)
		}
	}
	if _, err := ParseColor(t.Material.HeaderTint); err != nil {
		return fmt.Errorf("theme %q: headerTint: %w", t.ID, err)
	}
	return nil
}

// Clone returns a deep copy of t so callers can edit a draft safely.
func (t *Theme) Clone() *Theme {
	if t == nil {
		return nil
	}
	cp := *t
	if t.Material.ButtonRadius != nil {
		r := *t.Material.ButtonRadius
		cp.Material.ButtonRadius = &r
	}
	return &cp
}

// NextCopyID returns a unique user theme ID derived from baseID, preserving its
// -light or -dark suffix and avoiding built-in or existing IDs.
func NextCopyID(baseID string, existing map[string]*Theme) string {
	appearance, err := AppearanceFor(baseID)
	if err != nil {
		appearance = Light
	}
	suffix := "-" + string(appearance)
	stem := strings.TrimSuffix(baseID, suffix)
	if stem == "" {
		stem = "theme"
	}
	for i := 1; ; i++ {
		candidate := stem + "-copy" + suffix
		if i > 1 {
			candidate = fmt.Sprintf("%s-copy-%d%s", stem, i, suffix)
		}
		if BuiltinIDs[candidate] {
			continue
		}
		if existing == nil || existing[candidate] == nil {
			return candidate
		}
	}
}

// Save validates t and writes it as <dir>/<id>.json. Built-in IDs are rejected.
func Save(dir string, t *Theme) error {
	if t == nil {
		return fmt.Errorf("theme is nil")
	}
	id := strings.TrimSpace(t.ID)
	if id == "" {
		return fmt.Errorf("theme ID is empty")
	}
	if BuiltinIDs[id] {
		return fmt.Errorf("theme %q is built-in and read-only", id)
	}
	appearance, err := AppearanceFor(id)
	if err != nil {
		return err
	}
	t.ID = id
	t.Appearance = appearance
	if err := t.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(dir) == "" {
		return fmt.Errorf("themes directory is empty")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	path := filepath.Join(dir, id+".json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// AccentText returns black or white, whichever reads best on accent.
func AccentText(accent core.Color) core.Color {
	channel := func(v float64) float64 {
		if v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	r, g, b, _ := accent.Components()
	lum := 0.2126*channel(r) + 0.7152*channel(g) + 0.0722*channel(b)
	if lum > 0.5 {
		return core.RGB(0x000000)
	}
	return core.RGB(0xffffff)
}

// PaletteForTheme maps a Bowerbird Theme onto an NSGo core.Palette, keeping
// all semantic roles available to both ui.* components and custom views.
func PaletteForTheme(t *Theme, accent core.Color) core.Palette {
	if t == nil {
		t = Default(Light)
	}
	c := t.Colors
	text := MustColor(c.Text)
	bg := MustColor(c.Background)
	accentColor := MustColor(c.Accent)
	onAccent := MustColor(c.OnAccent)
	if accent != 0 {
		accentColor = accent
		onAccent = AccentText(accent)
	}
	p := core.Palette{
		Background:     bg,
		Surface:        MustColor(c.Surface),
		SurfaceHover:   MustColor(c.Hover),
		SurfacePressed: MustColor(c.Pressed),
		Border:         MustColor(c.Border),
		Text:           text,
		TextMuted:      MustColor(c.TextMuted),
		Accent:         accentColor,
		AccentHover:    accentColor,
		AccentPressed:  accentColor,
		AccentText:     onAccent,
		Danger:         MustColor(c.Danger),
		Warning:        MustColor(c.Warning),
		Success:        MustColor(c.Success),
		Selection:      accentColor.Faded(0.22),
		Focus:          accentColor.Faded(0.55),
		Scrollbar:      MustColor(c.TextFaint),
	}
	p.Colors = map[string]core.Color{
		"window":      MustColor(c.Window),
		"sidebar":     MustColor(c.Sidebar),
		"surfaceAlt":  MustColor(c.SurfaceAlt),
		"inset":       MustColor(c.SurfaceAlt),
		"raised":      MustColor(c.Surface),
		"field":       MustColor(c.SurfaceAlt),
		"fieldBorder": MustColor(c.Border),
		"line":        MustColor(c.Border),
		"faint":       MustColor(c.TextFaint),
		"accentFill":  accentColor,
		"light":       text,
		"onLight":     bg,
		"track":       MustColor(c.Border),
		"knob":        MustColor(c.Surface),
		"code":        text,
		"info":        MustColor(c.Info),
		"down":        MustColor(c.Danger),
		"star":        MustColor(c.Star),
		"starStrong":  MustColor(c.StarStrong),
		"shadow":      MustColor(c.Shadow),
		"overlay":     MustColor(c.Overlay),
		"preview":     MustColor(c.Preview),
		"badge":       MustColor(c.Badge),
		"onBadge":     MustColor(c.OnBadge),
		"success":     MustColor(c.Success),
	}
	if t.Material.HeaderTint != "" {
		p.Colors["headerTint"] = MustColor(t.Material.HeaderTint)
	}
	return p
}

// BuildCoreTheme maps light/dark Bowerbird themes onto an NSGo *core.Theme,
// preserving DefaultTheme fallback tokens for any ui/shadcn roles not explicitly
// overridden.
func BuildCoreTheme(light, dark *Theme, accent core.Color) *core.Theme {
	if light == nil {
		light = Default(Light)
	}
	if dark == nil {
		dark = Default(Dark)
	}
	base := core.DefaultTheme()
	lp := PaletteForTheme(light, accent)
	dp := PaletteForTheme(dark, accent)
	for k, v := range base.Light.Colors {
		if _, exists := lp.Colors[k]; !exists {
			lp.Colors[k] = v
		}
	}
	for k, v := range base.Dark.Colors {
		if _, exists := dp.Colors[k]; !exists {
			dp.Colors[k] = v
		}
	}
	base.Light = lp
	base.Dark = dp
	base.Radius = core.Points(light.ButtonRadius())
	if base.Tokens == nil {
		base.Tokens = make(map[string]string, 2)
	}
	base.Tokens["buttonRadius.light"] = FormatButtonRadius(light.ButtonRadius())
	base.Tokens["buttonRadius.dark"] = FormatButtonRadius(dark.ButtonRadius())
	return base
}

// RoleColor reads a Bowerbird named colour role from cx.Palette(), falling back
// to Background if the role is absent.
func RoleColor(cx *core.Scope, name string) core.Color {
	p := cx.Palette()
	if c, ok := p.Color(name); ok {
		return c
	}
	return p.Background
}
