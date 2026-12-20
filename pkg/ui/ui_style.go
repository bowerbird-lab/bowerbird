package ui

import (
	"time"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

const (
	UnifiedCornerRadius                 = nsui.RadiusControl
	UnifiedCardRadius                   = nsui.RadiusCard
	UnifiedDialogRadius                 = nsui.RadiusDialog
	UnifiedRowGap       nsgocore.Points = 8
	UnifiedControlGap   nsgocore.Points = 6
)

var UnifiedHoverTransition = nsgocore.Transition{
	Duration:   120 * time.Millisecond,
	Easing:     nsgocore.EaseOut,
	Properties: nsgocore.TransitionBackground | nsgocore.TransitionBorder | nsgocore.TransitionOpacity,
}

var UnifiedRevealTransition = nsgocore.Transition{
	Duration:   160 * time.Millisecond,
	Easing:     nsgocore.EaseOut,
	Properties: nsgocore.TransitionOpacity | nsgocore.TransitionTransform,
}

func UIStyleOf(style func() UIStyle) UIStyle {
	if style == nil {
		return UIStyleDefault
	}
	if style() == UIStyleNative {
		return UIStyleNative
	}
	return UIStyleDefault
}

func IsNativeUIStyle(style func() UIStyle) bool {
	return UIStyleOf(style) == UIStyleNative
}

func UIStyleNode(style func() UIStyle, native, styled func(*nsgocore.Scope) nsgocore.Node) nsgocore.Node {
	return nsgocore.Show{
		When: func() bool { return IsNativeUIStyle(style) },
		Then: native,
		Else: styled,
	}
}

func MotionTransition(cx *nsgocore.Scope, mode func() MotionMode, reduced func() bool, t nsgocore.Transition) nsgocore.Transition {
	if ResolveReducedMotion(cx, mode, reduced) {
		return nsgocore.Transition{}
	}
	return t
}

func UnifiedHover(cx *nsgocore.Scope, mode func() MotionMode, reduced func() bool, background nsgocore.Color) *nsgocore.Style {
	return &nsgocore.Style{
		Background: background,
		Transition: MotionTransition(cx, mode, reduced, UnifiedHoverTransition),
	}
}

func UnifiedControlStyle(cx *nsgocore.Scope) nsgocore.Style {
	colors := nsui.ColorsOf(cx)
	return nsgocore.Style{
		Background:   colors.Field(),
		BorderWidth:  1,
		BorderColor:  colors.FieldBorder(),
		CornerRadius: UnifiedCornerRadius,
	}
}
