package nsapp

import (
	"strings"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	sharedtheme "github.com/owocc/bowerbird/shared/theme"
)

func (h *Host) SystemAccentColor(cx *nsgocore.Scope) nsgocore.Color {
	if h == nil {
		return resolveSystemAccent(cx, "")
	}
	return resolveSystemAccent(cx, h.peerEnv.Accent)
}

func resolveSystemAccent(cx *nsgocore.Scope, hostAccent string) nsgocore.Color {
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

	return 0
}

func normalizeAccentColor(c nsgocore.Color) nsgocore.Color {
	if c == 0 {
		return 0
	}
	return c | 0xff
}
