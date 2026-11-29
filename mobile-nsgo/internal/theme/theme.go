// Package theme delegates to github.com/owocc/bowerbird/shared/theme so desktop
// and mobile clients share a single JSON theme loader, preset bundle and token
// mapping without changing existing mobile imports.
package theme

import (
	"github.com/nsgo-dev/nsgo/core"
	sharedtheme "github.com/owocc/bowerbird/shared/theme"
)

// Appearance is the light or dark mode a theme describes.
type Appearance = sharedtheme.Appearance

const (
	Light Appearance = sharedtheme.Light
	Dark  Appearance = sharedtheme.Dark
)

// Colors holds every colour token the app paints with.
type Colors = sharedtheme.Colors

// DefaultButtonRadius is the default corner radius for mobile buttons (full pill/circle).
const DefaultButtonRadius float32 = sharedtheme.DefaultButtonRadius

// Material holds blur parameters and optional radius tokens.
type Material = sharedtheme.Material

// Theme is one colour variant, loaded from one JSON file.
type Theme = sharedtheme.Theme

// FormatButtonRadius formats r as a token string for core.Theme.Tokens.
func FormatButtonRadius(r float32) string { return sharedtheme.FormatButtonRadius(r) }

// IDFor returns the file stem used as a theme's ID, without the .json suffix.
func IDFor(path string) string { return sharedtheme.IDFor(path) }

// AppearanceFor derives the appearance from an ID's -light / -dark suffix.
func AppearanceFor(id string) (Appearance, error) { return sharedtheme.AppearanceFor(id) }

// BuiltinIDs are reserved for the embedded defaults.
var BuiltinIDs = sharedtheme.BuiltinIDs

// DefaultIDs are the embedded defaults for each appearance.
const (
	DefaultLight = sharedtheme.DefaultLight
	DefaultDark  = sharedtheme.DefaultDark
)

// DefaultID returns the embedded default for appearance.
func DefaultID(appearance Appearance) string { return sharedtheme.DefaultID(appearance) }

// Default returns the embedded theme for appearance.
func Default(appearance Appearance) *Theme { return sharedtheme.Default(appearance) }

// Builtins returns the embedded default themes.
func Builtins() ([]*Theme, error) { return sharedtheme.Builtins() }

// Parse reads one theme file.
func Parse(id string, raw []byte) (*Theme, error) { return sharedtheme.Parse(id, raw) }

// Load returns the built-in themes followed by the valid user themes in dir.
func Load(dir string) []*Theme { return sharedtheme.Load(dir) }

// Merge fills tokens missing from t with the values of base.
func Merge(base, t *Theme) *Theme { return sharedtheme.Merge(base, t) }

// ParseColor parses a theme colour token, accepting #rgb, #rrggbb and #rrggbbaa.
func ParseColor(s string) (core.Color, error) { return sharedtheme.ParseColor(s) }

// FormatColor writes a colour as #rrggbb, or #rrggbbaa when translucent.
func FormatColor(c core.Color) string { return sharedtheme.FormatColor(c) }
