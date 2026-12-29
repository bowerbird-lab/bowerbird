package nsapp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sort"

	"bowerbird/pkg/applogic"

	"github.com/nsgo-dev/nsgo/core"
	sharedtheme "github.com/owocc/bowerbird/shared/theme"
)

const (
	nativePrefsFileName = "native-ui.json"
	defaultSidebarW     = 224.0
	defaultInspectorW   = 304.0
	defaultRowHeight    = 190.0
	minSidebarW         = 180.0
	maxSidebarW         = 380.0
	minInspectorW       = 240.0
	maxInspectorW       = 460.0
	minGalleryRowHeight = 90.0
	maxGalleryRowHeight = 420.0

	FolderDisplayStrip  = "strip"
	FolderDisplayCanvas = "canvas"
	FolderDisplayHidden = "hidden"

	FolderStyleSimple  = "simple"
	FolderStyleRefined = "refined"

	VariantStyleCover   = "cover"
	VariantStyleCollage = "collage"

	UIStyleDefault = "default"
	UIStyleNative  = "native"

	MotionDefault = "default"
	MotionEnabled = "enabled"
	MotionReduced = "reduced"

	ShellLayoutPlain  = "plain"
	ShellLayoutInset  = "inset"
	ShellLayoutFramed = "framed"

	RailItemAll  = "all"
	RailItemTags = "tags"
	RailItemLogs = "logs"
)

var (
	DefaultRailOrder  = []string{RailItemAll, RailItemTags, RailItemLogs}
	DefaultRailPinned = []string{RailItemAll, RailItemTags}
)

func isRailPluginID(id string) bool {
	return strings.HasPrefix(id, "plugin:")
}

func normalizeRailOrder(order []string) []string {
	seen := make(map[string]bool, len(DefaultRailOrder)+len(order))
	out := make([]string, 0, len(DefaultRailOrder)+len(order))
	for _, id := range order {
		if (slices.Contains(DefaultRailOrder, id) || isRailPluginID(id)) && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, id := range DefaultRailOrder {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func normalizeRailPinned(pinned []string) []string {
	if pinned == nil {
		return slices.Clone(DefaultRailPinned)
	}
	seen := make(map[string]bool, len(pinned))
	out := make([]string, 0, len(pinned))
	for _, id := range pinned {
		if (slices.Contains(DefaultRailOrder, id) || isRailPluginID(id)) && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func resolveRailOrder(savedOrder, extraIDs []string) []string {
	allowed := make(map[string]bool, len(DefaultRailOrder)+len(extraIDs))
	for _, id := range DefaultRailOrder {
		allowed[id] = true
	}
	for _, id := range extraIDs {
		allowed[id] = true
	}
	seen := make(map[string]bool, len(allowed))
	out := make([]string, 0, len(allowed))
	for _, id := range savedOrder {
		if allowed[id] && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, id := range DefaultRailOrder {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, id := range extraIDs {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func resolveRailPinned(savedOrder, savedPinned, extraIDs []string) []string {
	allowed := make(map[string]bool, len(DefaultRailOrder)+len(extraIDs))
	for _, id := range DefaultRailOrder {
		allowed[id] = true
	}
	for _, id := range extraIDs {
		allowed[id] = true
	}
	seen := make(map[string]bool, len(allowed))
	out := make([]string, 0, len(allowed))
	basePinned := savedPinned
	if basePinned == nil {
		basePinned = DefaultRailPinned
	}
	for _, id := range basePinned {
		if allowed[id] && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, id := range extraIDs {
		if !seen[id] && !slices.Contains(savedOrder, id) {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

type Prefs struct {
	VibrancySidebar      bool     `json:"vibrancySidebar"`
	VibrancyHeader       bool     `json:"vibrancyHeader"`
	ExperimentalInsetUI  bool     `json:"experimentalInsetUi"`
	ExperimentalInsetGap bool     `json:"experimentalInsetGap"`
	ShellLayout          string   `json:"shellLayout,omitempty"`
	LightTheme           string   `json:"lightTheme"`
	DarkTheme            string   `json:"darkTheme"`
	SystemAccent         bool     `json:"systemAccent"`
	InspectorOpen        bool     `json:"inspectorOpen"`
	SidebarOpen          bool     `json:"sidebarOpen"`
	SidebarWidth         float64  `json:"sidebarWidth"`
	PluginSidebarWidth   float64  `json:"pluginSidebarWidth,omitempty"`
	InspectorWidth       float64  `json:"inspectorWidth"`
	PluginInspectorOpen  bool     `json:"pluginInspectorOpen"`
	PluginPanelsFloating *bool    `json:"pluginPanelsFloating,omitempty"`
	ShowNames            bool     `json:"showNames"`
	ShowExt              bool     `json:"showExt"`
	LayoutMode           string   `json:"layoutMode"`
	VariantDisplayMode   string   `json:"variantDisplayMode"`
	VariantStyleMode     string   `json:"variantStyleMode,omitempty"`
	FolderDisplayMode    string   `json:"folderDisplayMode"`
	FolderStyleMode      string   `json:"folderStyleMode"`
	UIStyleMode          string   `json:"uiStyleMode"`
	MotionMode           string   `json:"motionMode"`
	SortOrder            string   `json:"sortOrder"`
	RowHeight            float64  `json:"rowHeight"`
	IncludeSubs          bool     `json:"includeSubfolders"`
	PinnedFilters        []string `json:"pinnedFilters"`
	RailOrder            []string `json:"railOrder,omitempty"`
	RailPinned           []string `json:"railPinned,omitempty"`
	LibraryOrder         []string `json:"libraryOrder,omitempty"`
	RecordImportURL      bool     `json:"recordImportUrl"`
	EnableTouchGestures  bool     `json:"enableTouchGestures"`
	PrivacyMode          bool     `json:"privacyMode"`
	PerfProfile          string   `json:"perfProfile"`
	PerfReleasePixels    bool     `json:"perfReleasePixels"`
	PerfIdleCacheTrim    bool     `json:"perfIdleCacheTrim"`
	PerfIdleThumbKeep    int      `json:"perfIdleThumbKeep"`
	PerfThumbCacheMB     int      `json:"perfThumbCacheMB"`
	PerfMemoryReclaim    bool     `json:"perfMemoryReclaim"`
	PerfMemoryLimitMB          int      `json:"perfMemoryLimitMB"`
	PerfScrollPlaceholder      bool     `json:"perfScrollPlaceholder"`
	PerfScrollPlaceholderStyle string   `json:"perfScrollPlaceholderStyle"`
	EnableTransitions          bool     `json:"enableTransitions"`
}

const (
	ScrollPlaceholderDominant = "dominant"
	ScrollPlaceholderSkeleton = "skeleton"
)

func DefaultPrefs() Prefs {
	return Prefs{
		VibrancySidebar:      true,
		VibrancyHeader:       true,
		ExperimentalInsetGap: true,
		ShellLayout:          ShellLayoutPlain,
		LightTheme:           sharedtheme.DefaultLight,
		DarkTheme:            sharedtheme.DefaultDark,
		SystemAccent:         true,
		InspectorOpen:        true,
		SidebarOpen:          true,
		SidebarWidth:         defaultSidebarW,
		PluginSidebarWidth:   196,
		InspectorWidth:       defaultInspectorW,
		ShowNames:            true,
		ShowExt:              true,
		LayoutMode:           "justified",
		VariantDisplayMode:   "stacked",
		VariantStyleMode:     VariantStyleCover,
		FolderDisplayMode:    FolderDisplayStrip,
		FolderStyleMode:      FolderStyleSimple,
		UIStyleMode:          UIStyleDefault,
		MotionMode:           MotionDefault,
		SortOrder:            "desc",
		RowHeight:            defaultRowHeight,
		PinnedFilters:        slices.Clone(applogic.DefaultPinnedFilterCriteria),
		RailOrder:            slices.Clone(DefaultRailOrder),
		RailPinned:           slices.Clone(DefaultRailPinned),
		RecordImportURL:      true,
		PerfProfile:          "balanced",
		PerfReleasePixels:    true,
		PerfIdleCacheTrim:    true,
		PerfIdleThumbKeep:    64,
		PerfThumbCacheMB:     128,
		PerfMemoryReclaim:    false,
		PerfMemoryLimitMB:          512,
		PerfScrollPlaceholder:      true,
		PerfScrollPlaceholderStyle: ScrollPlaceholderDominant,
		EnableTransitions:          true,
	}
}

func NormalizePrefs(p Prefs) Prefs {
	if p.LightTheme == "" {
		p.LightTheme = sharedtheme.DefaultLight
	}
	if p.DarkTheme == "" {
		p.DarkTheme = sharedtheme.DefaultDark
	}
	p.SidebarWidth = clampFloat(p.SidebarWidth, minSidebarW, maxSidebarW, defaultSidebarW)
	p.PluginSidebarWidth = clampFloat(p.PluginSidebarWidth, 148, 340, 196)
	p.InspectorWidth = clampFloat(p.InspectorWidth, minInspectorW, maxInspectorW, defaultInspectorW)
	p.RowHeight = clampFloat(p.RowHeight, minGalleryRowHeight, maxGalleryRowHeight, defaultRowHeight)
	if p.LayoutMode != "justified" && p.LayoutMode != "grid" && p.LayoutMode != "list" && p.LayoutMode != "freeform" {
		p.LayoutMode = "justified"
	}
	if p.VariantDisplayMode != "stacked" && p.VariantDisplayMode != "flat" {
		p.VariantDisplayMode = "stacked"
	}
	if p.VariantStyleMode != VariantStyleCover && p.VariantStyleMode != VariantStyleCollage {
		p.VariantStyleMode = VariantStyleCover
	}
	if p.FolderDisplayMode != FolderDisplayStrip && p.FolderDisplayMode != FolderDisplayCanvas && p.FolderDisplayMode != FolderDisplayHidden {
		p.FolderDisplayMode = FolderDisplayStrip
	}
	if p.FolderStyleMode != FolderStyleSimple && p.FolderStyleMode != FolderStyleRefined {
		p.FolderStyleMode = FolderStyleSimple
	}
	if p.UIStyleMode != UIStyleDefault && p.UIStyleMode != UIStyleNative {
		p.UIStyleMode = UIStyleDefault
	}
	if p.MotionMode != MotionDefault && p.MotionMode != MotionEnabled && p.MotionMode != MotionReduced {
		p.MotionMode = MotionDefault
	}
	if p.ShellLayout != ShellLayoutPlain && p.ShellLayout != ShellLayoutInset && p.ShellLayout != ShellLayoutFramed {
		if p.ExperimentalInsetUI {
			p.ShellLayout = ShellLayoutInset
		} else {
			p.ShellLayout = ShellLayoutPlain
		}
	}
	p.ExperimentalInsetUI = p.ShellLayout == ShellLayoutInset
	if p.SortOrder == "" {
		p.SortOrder = "desc"
	}
	if p.PerfProfile == "" {
		p.PerfProfile = "balanced"
	}
	if p.PerfScrollPlaceholderStyle != ScrollPlaceholderDominant && p.PerfScrollPlaceholderStyle != ScrollPlaceholderSkeleton {
		p.PerfScrollPlaceholderStyle = ScrollPlaceholderDominant
	}
	if p.PerfMemoryLimitMB > 0 && p.PerfMemoryLimitMB < minPerfMemoryLimitMB {
		p.PerfMemoryLimitMB = minPerfMemoryLimitMB
	}
	if p.PinnedFilters == nil {
		p.PinnedFilters = slices.Clone(applogic.DefaultPinnedFilterCriteria)
	}
	p.RailOrder = normalizeRailOrder(p.RailOrder)
	p.RailPinned = normalizeRailPinned(p.RailPinned)
	return p
}

const minPerfMemoryLimitMB = 256

func applyPerfPreset(p *Prefs, preset string) {
	if p == nil {
		return
	}
	switch preset {
	case "low-memory":
		p.PerfProfile = "low-memory"
		p.PerfReleasePixels = true
		p.PerfIdleCacheTrim = true
		p.PerfIdleThumbKeep = 32
		p.PerfThumbCacheMB = 64
		p.PerfMemoryReclaim = true
		p.PerfMemoryLimitMB = 256
		p.PerfScrollPlaceholder = true
		p.EnableTransitions = false
	case "high-performance":
		p.PerfProfile = "high-performance"
		p.PerfReleasePixels = false
		p.PerfIdleCacheTrim = false
		p.PerfIdleThumbKeep = 128
		p.PerfThumbCacheMB = 256
		p.PerfMemoryReclaim = false
		p.PerfMemoryLimitMB = 1024
		p.PerfScrollPlaceholder = false
		p.EnableTransitions = true
	default:
		p.PerfProfile = "balanced"
		p.PerfReleasePixels = true
		p.PerfIdleCacheTrim = true
		p.PerfIdleThumbKeep = 64
		p.PerfThumbCacheMB = 128
		p.PerfMemoryReclaim = false
		p.PerfMemoryLimitMB = 512
		p.PerfScrollPlaceholder = true
		p.EnableTransitions = true
	}
}

func detectPerfProfile(p Prefs) string {
	switch {
	case p.PerfReleasePixels && p.PerfIdleCacheTrim && p.PerfIdleThumbKeep == 32 && p.PerfThumbCacheMB == 64 && p.PerfMemoryReclaim && p.PerfMemoryLimitMB == 256 && p.PerfScrollPlaceholder && !p.EnableTransitions:
		return "low-memory"
	case p.PerfReleasePixels && p.PerfIdleCacheTrim && p.PerfIdleThumbKeep == 64 && p.PerfThumbCacheMB == 128 && !p.PerfMemoryReclaim && p.PerfMemoryLimitMB == 512 && p.PerfScrollPlaceholder && p.EnableTransitions:
		return "balanced"
	case !p.PerfReleasePixels && !p.PerfIdleCacheTrim && p.PerfThumbCacheMB == 256 && !p.PerfMemoryReclaim && !p.PerfScrollPlaceholder && p.EnableTransitions:
		return "high-performance"
	default:
		return "custom"
	}
}

func LoadPrefs(userDataDir string) Prefs {
	p := DefaultPrefs()
	if userDataDir == "" {
		return p
	}
	raw, err := os.ReadFile(filepath.Join(userDataDir, nativePrefsFileName))
	if err != nil {
		return NormalizePrefs(p)
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return DefaultPrefs()
	}
	return NormalizePrefs(p)
}

func SavePrefs(userDataDir string, p Prefs) error {
	if userDataDir == "" {
		return nil
	}
	p = NormalizePrefs(p)
	if err := os.MkdirAll(userDataDir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	target := filepath.Join(userDataDir, nativePrefsFileName)
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}

type ThemeCatalog struct {
	Themes []*sharedtheme.Theme
	ByID   map[string]*sharedtheme.Theme
}

func LoadThemeCatalog(userDataDir string) *ThemeCatalog {
	themesDir := ""
	if userDataDir != "" {
		themesDir = filepath.Join(userDataDir, "themes")
	}
	list := sharedtheme.Load(themesDir)
	if len(list) == 0 {
		list, _ = sharedtheme.Builtins()
	}
	byID := make(map[string]*sharedtheme.Theme, len(list))
	for _, t := range list {
		byID[t.ID] = t
	}
	return &ThemeCatalog{Themes: list, ByID: byID}
}

func (c *ThemeCatalog) Resolve(lightID, darkID string, accent core.Color) *core.Theme {
	var light, dark *sharedtheme.Theme
	if c != nil {
		if t := c.ByID[lightID]; t != nil && t.Appearance == sharedtheme.Light {
			light = t
		}
		if t := c.ByID[darkID]; t != nil && t.Appearance == sharedtheme.Dark {
			dark = t
		}
	}
	return sharedtheme.BuildCoreTheme(light, dark, accent)
}

func (c *ThemeCatalog) OptionsFor(appearance sharedtheme.Appearance) []*sharedtheme.Theme {
	if c == nil {
		return nil
	}
	var out []*sharedtheme.Theme
	for _, t := range c.Themes {
		if t.Appearance == appearance {
			out = append(out, t)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Builtin != out[j].Builtin {
			return out[i].Builtin
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (c *ThemeCatalog) AllSorted() []*sharedtheme.Theme {
	if c == nil {
		return nil
	}
	out := append([]*sharedtheme.Theme(nil), c.Themes...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Builtin != out[j].Builtin {
			return out[i].Builtin
		}
		if out[i].Appearance != out[j].Appearance {
			return out[i].Appearance == sharedtheme.Light
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func clampFloat(v, lo, hi, fallback float64) float64 {
	if v == 0 {
		return fallback
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
