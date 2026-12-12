package ui

import (
	"time"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

// Unified design tokens shared by the wrapped components. They keep every
// component on the same grid as the button: one control radius, one row gap and
// one easing so the app reads as a single system.
const (
	// UnifiedCornerRadius is the default corner radius of compact controls.
	UnifiedCornerRadius = nsui.RadiusControl
	// UnifiedCardRadius is the corner radius of cards and grouped rows.
	UnifiedCardRadius = nsui.RadiusCard
	// UnifiedDialogRadius is the corner radius of dialogs and popovers.
	UnifiedDialogRadius = nsui.RadiusDialog
	// UnifiedRowGap separates rows in a form or a settings section.
	UnifiedRowGap nsgocore.Points = 8
	// UnifiedControlGap separates a control from its label.
	UnifiedControlGap nsgocore.Points = 6
)

// UnifiedHoverTransition is the hover/press micro-interaction shared by the
// wrapped controls. It is dropped under reduced motion.
var UnifiedHoverTransition = nsgocore.Transition{
	Duration:   120 * time.Millisecond,
	Easing:     nsgocore.EaseOut,
	Properties: nsgocore.TransitionBackground | nsgocore.TransitionBorder | nsgocore.TransitionOpacity,
}

// UnifiedRevealTransition animates panels, accordions and overlays as they
// appear and go. It is dropped under reduced motion.
var UnifiedRevealTransition = nsgocore.Transition{
	Duration:   160 * time.Millisecond,
	Easing:     nsgocore.EaseOut,
	Properties: nsgocore.TransitionOpacity | nsgocore.TransitionTransform,
}

// UIStyleOf resolves an optional UIStyle callback, defaulting to
// UIStyleDefault when it is nil or unknown.
func UIStyleOf(style func() UIStyle) UIStyle {
	if style == nil {
		return UIStyleDefault
	}
	if style() == UIStyleNative {
		return UIStyleNative
	}
	return UIStyleDefault
}

// IsNativeUIStyle reports whether an optional UIStyle callback asks for the
// native platform look.
func IsNativeUIStyle(style func() UIStyle) bool {
	return UIStyleOf(style) == UIStyleNative
}

// UIStyleNode renders native when style asks for the native platform controls,
// and styled otherwise. The branch is swapped reactively when style changes.
func UIStyleNode(style func() UIStyle, native, styled func(*nsgocore.Scope) nsgocore.Node) nsgocore.Node {
	return nsgocore.Show{
		When: func() bool { return IsNativeUIStyle(style) },
		Then: native,
		Else: styled,
	}
}

// MotionTransition returns t unless reduced motion is active through the app's
// MotionMode setting or the system accessibility setting.
func MotionTransition(cx *nsgocore.Scope, mode func() MotionMode, reduced func() bool, t nsgocore.Transition) nsgocore.Transition {
	if ResolveReducedMotion(cx, mode, reduced) {
		return nsgocore.Transition{}
	}
	return t
}

// UnifiedHover returns the hover style timed by the app's motion settings.
func UnifiedHover(cx *nsgocore.Scope, mode func() MotionMode, reduced func() bool, background nsgocore.Color) *nsgocore.Style {
	return &nsgocore.Style{
		Background: background,
		Transition: MotionTransition(cx, mode, reduced, UnifiedHoverTransition),
	}
}

// UnifiedControlStyle is the shared surface of a compact styled control: the
// control radius, a hairline border and the field background.
func UnifiedControlStyle(cx *nsgocore.Scope) nsgocore.Style {
	colors := nsui.ColorsOf(cx)
	return nsgocore.Style{
		Background:   colors.Field(),
		BorderWidth:  1,
		BorderColor:  colors.FieldBorder(),
		CornerRadius: UnifiedCornerRadius,
	}
}
