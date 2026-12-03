package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

// IsMacOS reports whether cx runs natively on macOS (not simulated on web/another host).
func IsMacOS(cx *nsgocore.Scope) bool {
	return cx != nil && cx.Env().OS() == nsgocore.OSMacOS && !cx.Env().Simulated()
}

// GlassCapsuleStyle styles compact floating chrome (toolbar groups, search pills,
// switcher triggers) with Apple's macOS 26+ Liquid Glass and a blur fallback.
func GlassCapsuleStyle(cx *nsgocore.Scope, radius nsgocore.Points, interactive bool) nsgocore.Style {
	colors := nsui.ColorsOf(cx)
	alpha := float32(0.28)
	if cx != nil && cx.Dark() {
		alpha = 0.24
	}
	return nsgocore.Style{
		Background:       nsui.Alpha(colors.Surface(), alpha),
		CornerRadius:     radius,
		BorderColor:      nsgocore.Transparent,
		BackdropFilters:  []nsgocore.Filter{nsgocore.Blur(18)},
		GlassEffect:      nsgocore.GlassRegular,
		GlassInteractive: interactive,
	}
}

// GlassPanelStyle styles wider floating bars (filter bar, preview toolbar/filmstrip).
func GlassPanelStyle(cx *nsgocore.Scope, radius nsgocore.Points) nsgocore.Style {
	colors := nsui.ColorsOf(cx)
	alpha := float32(0.32)
	if cx != nil && cx.Dark() {
		alpha = 0.28
	}
	return nsgocore.Style{
		Background:      nsui.Alpha(colors.Surface(), alpha),
		CornerRadius:    radius,
		BorderColor:     nsgocore.Transparent,
		BackdropFilters: []nsgocore.Filter{nsgocore.Blur(22)},
		GlassEffect:     nsgocore.GlassRegular,
	}
}

// GlassPopoverStyle styles floating popovers and dialogs with Liquid Glass on macOS 26+.
func GlassPopoverStyle(cx *nsgocore.Scope, radius nsgocore.Points) nsgocore.Style {
	colors := nsui.ColorsOf(cx)
	alpha := float32(0.42)
	if cx != nil && cx.Dark() {
		alpha = 0.36
	}
	return nsgocore.Style{
		Background:      nsui.Alpha(colors.Surface(), alpha),
		CornerRadius:    radius,
		BorderColor:     nsgocore.Transparent,
		BackdropFilters: []nsgocore.Filter{nsgocore.Blur(24)},
		GlassEffect:     nsgocore.GlassRegular,
	}
}
