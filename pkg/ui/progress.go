package ui

import (
	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

// ProgressSpec configures a linear progress bar.
type ProgressSpec struct {
	TestID        string
	Label         string
	Value         func() float32
	Indeterminate func() bool
	Axis          base.Axis
	Inverted      bool
	Style         nsgocore.Style

	// UIStyle selects the unified styled bar or the platform-native one.
	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

// Progress renders a progress bar with the app's UIStyle.
func Progress(cx *nsgocore.Scope, spec ProgressSpec) nsgocore.Node {
	return UIStyleNode(spec.UIStyle, func(cx *nsgocore.Scope) nsgocore.Node {
		return nativeProgress(cx, spec)
	}, func(cx *nsgocore.Scope) nsgocore.Node {
		return styledProgress(cx, spec)
	})
}

func styledProgress(cx *nsgocore.Scope, spec ProgressSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	height := AdaptivePoints(cx, 6, 8)
	st := nsgocore.Style{
		Width:        nsgocore.Pct(100),
		Height:       nsgocore.Pt(height),
		CornerRadius: height / 2,
		Background:   colors.Inset(),
		BorderColor:  nsgocore.Transparent,
		Overflow:     nsgocore.Hidden,
		Transition:   MotionTransition(cx, spec.MotionMode, spec.ReducedMotion, UnifiedHoverTransition),
	}.Merge(spec.Style)
	return nsui.Progress{
		TestID:        spec.TestID,
		Label:         spec.Label,
		Value:         spec.Value,
		Indeterminate: spec.Indeterminate,
		Axis:          spec.Axis,
		Inverted:      spec.Inverted,
		Style:         st,
	}
}

func nativeProgress(cx *nsgocore.Scope, spec ProgressSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	return base.Progress{
		TestID:        spec.TestID,
		Label:         spec.Label,
		Value:         spec.Value,
		Indeterminate: spec.Indeterminate,
		Axis:          spec.Axis,
		Inverted:      spec.Inverted,
		Style: nsgocore.Style{
			Width:        nsgocore.Pct(100),
			Height:       nsgocore.Pt(4),
			CornerRadius: 0,
		}.Merge(spec.Style),
		TrackStyle: nsgocore.Style{
			Background: colors.Inset(),
			Overflow:   nsgocore.Hidden,
		},
		IndicatorStyle: nsgocore.Style{
			Background: colors.AccentFill(),
		},
	}
}
