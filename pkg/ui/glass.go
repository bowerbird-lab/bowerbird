package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

func IsMacOS(cx *nsgocore.Scope) bool {
	return cx != nil && cx.Env().OS() == nsgocore.OSMacOS && !cx.Env().Simulated()
}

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
