package nsapp

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// isMacOS reports whether cx runs natively on macOS (not simulated on web/another host).
func isMacOS(cx *nsgocore.Scope) bool {
	return cx != nil && cx.Env().OS() == nsgocore.OSMacOS && !cx.Env().Simulated()
}

// liquidGlassEnabled reports whether the macOS 26+ Liquid Glass appearance option
// is active for the current scope.
func liquidGlassEnabled(cx *nsgocore.Scope, host *Host, ws *Workspace) bool {
	if !isMacOS(cx) {
		return false
	}
	if host != nil && host.prefs != nil {
		return host.prefs.Get().LiquidGlass
	}
	if ws != nil && ws.prefs != nil {
		return ws.prefs.Get().LiquidGlass
	}
	if host != nil {
		return host.PrefsSnapshot().LiquidGlass
	}
	return false
}

// glassCapsuleStyle styles compact floating chrome (toolbar groups, search pills,
// switcher triggers) with Apple's macOS 26+ Liquid Glass and a blur fallback.
func glassCapsuleStyle(cx *nsgocore.Scope, radius nsgocore.Points, interactive bool) nsgocore.Style {
	colors := ui.ColorsOf(cx)
	alpha := float32(0.28)
	if cx != nil && cx.Dark() {
		alpha = 0.24
	}
	return nsgocore.Style{
		Background:       ui.Alpha(colors.Surface(), alpha),
		CornerRadius:     radius,
		BorderColor:      nsgocore.Transparent,
		BackdropFilters:  []nsgocore.Filter{nsgocore.Blur(18)},
		GlassEffect:      nsgocore.GlassRegular,
		GlassInteractive: interactive,
	}
}

// glassPanelStyle styles wider floating bars (filter bar, preview toolbar/filmstrip).
func glassPanelStyle(cx *nsgocore.Scope, radius nsgocore.Points) nsgocore.Style {
	colors := ui.ColorsOf(cx)
	alpha := float32(0.32)
	if cx != nil && cx.Dark() {
		alpha = 0.28
	}
	return nsgocore.Style{
		Background:      ui.Alpha(colors.Surface(), alpha),
		CornerRadius:    radius,
		BorderColor:     nsgocore.Transparent,
		BackdropFilters: []nsgocore.Filter{nsgocore.Blur(22)},
		GlassEffect:     nsgocore.GlassRegular,
	}
}

// glassPopoverStyle styles popovers, dialogs, and toast cards over Liquid Glass.
func glassPopoverStyle(cx *nsgocore.Scope, radius nsgocore.Points) nsgocore.Style {
	colors := ui.ColorsOf(cx)
	alpha := float32(0.42)
	if cx != nil && cx.Dark() {
		alpha = 0.36
	}
	return nsgocore.Style{
		Background:      ui.Alpha(colors.Background(), alpha),
		CornerRadius:    radius,
		BorderColor:     nsgocore.Transparent,
		Shadows:         ui.FinOf(cx).Menu().Shadows,
		Color:           colors.Text(),
		BackdropFilters: []nsgocore.Filter{nsgocore.Blur(24)},
		GlassEffect:     nsgocore.GlassRegular,
	}
}
