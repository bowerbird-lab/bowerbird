package nsapp

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	sharedtheme "github.com/owocc/bowerbird/shared/theme"
)

func (h *Host) SystemAccentColor(cx *nsgocore.Scope) nsgocore.Color {
	if h == nil {
		return resolveSystemAccent(cx, "", nil)
	}
	return resolveSystemAccent(cx, h.peerEnv.Accent, h.systemAccentReader)
}

func resolveSystemAccent(cx *nsgocore.Scope, hostAccent string, platformReader func() nsgocore.Color) nsgocore.Color {
	if cx != nil {
		if c := cx.Env().AccentColor(); c != 0 {
			return normalizeAccentColor(c)
		}
		if dc, ok := cx.Env().DynamicColors(); ok {
			if cx.Env().Dark() && dc.Dark.Primary != 0 {
				return normalizeAccentColor(dc.Dark.Primary)
			}
			if dc.Light.Primary != 0 {
				return normalizeAccentColor(dc.Light.Primary)
			}
		}
	}

	raw := strings.TrimSpace(hostAccent)
	if raw == "" && cx != nil {
		if v, ok := cx.HostParams()["systemAccent"].(string); ok {
			raw = strings.TrimSpace(v)
		}
	}
	if raw != "" {
		if parsed, err := sharedtheme.ParseColor(raw); err == nil && parsed != 0 {
			return normalizeAccentColor(parsed)
		}
	}

	if platformReader != nil && (cx == nil || !cx.Env().Simulated()) {
		if c := platformReader(); c != 0 {
			return normalizeAccentColor(c)
		}
	}

	return 0
}

func normalizeAccentColor(c nsgocore.Color) nsgocore.Color {
	if c == 0 {
		return 0
	}
	return c | 0xff
}

func packAccentSRGB(r, g, b float64) nsgocore.Color {
	valid := func(v float64) bool {
		return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0 && v <= 1
	}
	if !valid(r) || !valid(g) || !valid(b) {
		return 0
	}
	part := func(v float64) uint32 {
		return uint32(v*255 + 0.5)
	}
	return nsgocore.Color(part(r)<<24 | part(g)<<16 | part(b)<<8 | 0xff)
}

func macOSAccentColorForCode(code int) nsgocore.Color {
	switch code {
	case -1:
		return nsgocore.RGB(0x8e8e93)
	case 0:
		return nsgocore.RGB(0xff3b30)
	case 1:
		return nsgocore.RGB(0xff9500)
	case 2:
		return nsgocore.RGB(0xffcc00)
	case 3:
		return nsgocore.RGB(0x28cd41)
	case 4:
		return nsgocore.RGB(0x007aff)
	case 5:
		return nsgocore.RGB(0xaf52de)
	case 6:
		return nsgocore.RGB(0xff2d55)
	default:
		return 0
	}
}

func parseWindowsABGR(v uint32) nsgocore.Color {
	r := v & 0xff
	g := (v >> 8) & 0xff
	b := (v >> 16) & 0xff
	return nsgocore.RGB(r<<16 | g<<8 | b)
}

func parseWindowsARGB(v uint32) nsgocore.Color {
	return nsgocore.RGB(v & 0x00ffffff)
}

func parseKDEAccentColor(content string) (nsgocore.Color, nsgocore.Color) {
	var explicit, selection nsgocore.Color
	section := ""
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSpace(line[1 : len(line)-1])
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		switch {
		case section == "General" && key == "AccentColor":
			if c, ok := parseKDEColorValue(val); ok {
				explicit = c
			}
		case section == "Colors:Selection" && key == "BackgroundNormal":
			if c, ok := parseKDEColorValue(val); ok {
				selection = c
			}
		}
	}
	return explicit, selection
}

func parseKDEColorValue(raw string) (nsgocore.Color, bool) {
	if strings.HasPrefix(raw, "#") {
		c, err := sharedtheme.ParseColor(raw)
		if err != nil || c == 0 {
			return 0, false
		}
		return normalizeAccentColor(c), true
	}
	return parseCSVRGB(raw)
}

func parseGTKCSSAccentColor(content string) nsgocore.Color {
	defs := make(map[string]string)
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		for {
			idx := strings.Index(line, "@define-color")
			if idx < 0 {
				break
			}
			rest := strings.TrimSpace(line[idx+len("@define-color"):])
			semi := strings.IndexByte(rest, ';')
			var decl string
			if semi >= 0 {
				decl = strings.TrimSpace(rest[:semi])
				line = strings.TrimSpace(rest[semi+1:])
			} else {
				decl = rest
				line = ""
			}
			fields := strings.Fields(decl)
			if len(fields) < 2 {
				continue
			}
			name := fields[0]
			value := strings.TrimSpace(decl[len(name):])
			if value != "" {
				defs[name] = value
			}
		}
	}

	resolve := func(name string) nsgocore.Color {
		cur := name
		for depth := 0; depth < 8; depth++ {
			val, ok := defs[cur]
			if !ok {
				return 0
			}
			val = strings.TrimSpace(val)
			if strings.HasPrefix(val, "@") {
				next := strings.TrimSpace(val[1:])
				if next == "" {
					return 0
				}
				cur = next
				continue
			}
			if c, ok := parseCSSColorValue(val); ok {
				return c
			}
			return 0
		}
		return 0
	}

	for _, key := range []string{"accent_bg_color", "accent_color", "theme_selected_bg_color"} {
		if c := resolve(key); c != 0 {
			return c
		}
	}
	return 0
}

func parseCSSColorValue(raw string) (nsgocore.Color, bool) {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "#") {
		c, err := sharedtheme.ParseColor(s)
		if err != nil || c == 0 {
			return 0, false
		}
		return normalizeAccentColor(c), true
	}
	lower := strings.ToLower(s)
	var inner string
	switch {
	case strings.HasPrefix(lower, "rgba(") && strings.HasSuffix(lower, ")"):
		inner = s[5 : len(s)-1]
	case strings.HasPrefix(lower, "rgb(") && strings.HasSuffix(lower, ")"):
		inner = s[4 : len(s)-1]
	default:
		return 0, false
	}
	return parseCSVRGB(inner)
}

func parseCSVRGB(raw string) (nsgocore.Color, bool) {
	parts := strings.Split(raw, ",")
	if len(parts) < 3 || len(parts) > 4 {
		return 0, false
	}
	var rgb [3]uint32
	for i := 0; i < 3; i++ {
		token := strings.TrimSpace(parts[i])
		v, err := strconv.Atoi(token)
		if err != nil || v < 0 || v > 255 {
			return 0, false
		}
		rgb[i] = uint32(v)
	}
	if len(parts) == 4 {
		alpha, err := strconv.ParseFloat(strings.TrimSpace(parts[3]), 64)
		if err != nil || math.IsNaN(alpha) || math.IsInf(alpha, 0) || alpha <= 0 || alpha > 1 {
			return 0, false
		}
	}
	return nsgocore.RGB(rgb[0]<<16 | rgb[1]<<8 | rgb[2]), true
}

func linuxSystemAccentFromConfigDir(dir string) nsgocore.Color {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return 0
	}
	var kdeSelection nsgocore.Color
	if raw, err := os.ReadFile(filepath.Join(dir, "kdeglobals")); err == nil {
		explicit, selection := parseKDEAccentColor(string(raw))
		if explicit != 0 {
			return explicit
		}
		kdeSelection = selection
	}
	for _, rel := range []string{filepath.Join("gtk-4.0", "gtk.css"), filepath.Join("gtk-3.0", "gtk.css")} {
		if raw, err := os.ReadFile(filepath.Join(dir, rel)); err == nil {
			if c := parseGTKCSSAccentColor(string(raw)); c != 0 {
				return c
			}
		}
	}
	return kdeSelection
}
