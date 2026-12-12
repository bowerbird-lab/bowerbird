package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

// SegmentedOption describes one selectable icon button inside SegmentedControl.
type SegmentedOption struct {
	Value  string
	TestID string
	Label  string
	Icon   func() *nsgocore.SVG
}

// SegmentedSpec configures a single-select segmented control.
type SegmentedSpec struct {
	TestID        string
	Options       []SegmentedOption
	ActiveValue   func() string
	OnChange      func(string)
	Glass         func() bool
	MotionMode    func() MotionMode
	ReducedMotion func() bool
	Style         nsgocore.Style

	// UIStyle selects the unified styled segmented control or the
	// platform-native segmented tabs.
	UIStyle func() UIStyle
}

// SegmentedControlNode renders the segmented control with the app's UIStyle.
func SegmentedControlNode(cx *nsgocore.Scope, spec SegmentedSpec) nsgocore.Node {
	return UIStyleNode(spec.UIStyle, func(cx *nsgocore.Scope) nsgocore.Node {
		return nativeSegmentedControl(cx, spec)
	}, func(cx *nsgocore.Scope) nsgocore.Node {
		return segmentedControlStyled(cx, spec)
	})
}

func nativeSegmentedControl(cx *nsgocore.Scope, spec SegmentedSpec) nsgocore.Node {
	opts := make([]nsui.Option[string], 0, len(spec.Options))
	for _, o := range spec.Options {
		opt := o
		opts = append(opts, nsui.Option[string]{
			Value:  opt.Value,
			Label:  opt.Label,
			Icon:   opt.Icon,
			TestID: opt.TestID,
		})
	}
	return nsui.Tabs[string]{
		Variant:  nsui.TabsSegmented,
		Options:  opts,
		Value:    spec.ActiveValue,
		OnChange: spec.OnChange,
		TestID:   spec.TestID,
		Equal:    true,
		Style:    spec.Style,
	}
}

func segmentedControlStyled(cx *nsgocore.Scope, spec SegmentedSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	options := spec.Options
	activeValue := spec.ActiveValue
	onChange := spec.OnChange
	glass := spec.Glass
	btnW := AdaptivePoints(cx, 26, MobileSegmentedSize)
	btnH := AdaptivePoints(cx, 24, 34)
	iconSize := AdaptivePoints(cx, 13, 16)
	gap := AdaptivePoints(cx, 2, 4)

	buttons := make([]nsgocore.Node, 0, len(options))
	for _, opt := range options {
		o := opt
		isActive := func() bool { return activeValue != nil && activeValue() == o.Value }
		buttons = append(buttons, nsgocore.View{
			TestID:  o.TestID,
			Label:   o.Label,
			Role:    nsgocore.RoleButton,
			OnPress: func(nsgocore.PressEvent) {
				if onChange != nil {
					onChange(o.Value)
				}
			},
			Style: nsgocore.Style{
				Width:          nsgocore.Pt(btnW),
				Height:         nsgocore.Pt(btnH),
				CornerRadius:   AdaptivePoints(cx, 6, 8),
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
			},
			StyleFunc: func() nsgocore.Style {
				if isActive() {
					if glass != nil && glass() {
						return nsgocore.Style{
							Background:  nsui.Alpha(colors.Surface(), 0.72),
							BorderColor: nsgocore.Transparent,
						}
					}
					return nsgocore.Style{
						BorderWidth: 1,
						Background:  colors.Surface(),
						BorderColor: colors.Border(),
					}
				}
				return nsgocore.Style{
					Background:  nsgocore.Transparent,
					BorderColor: nsgocore.Transparent,
					Hover:       UnifiedHover(cx, spec.MotionMode, spec.ReducedMotion, colors.Hover()),
				}
			},
			Children: []nsgocore.Node{
				nsui.Icon(o.Icon, iconSize, func() nsgocore.Color {
					if isActive() {
						return colors.Accent()
					}
					return colors.Muted()
				}),
			},
		})
	}
	return nsgocore.View{
		TestID: spec.TestID,
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			Gap:          gap,
			Padding:      nsgocore.All(AdaptivePoints(cx, 2, 3)),
			CornerRadius: AdaptivePoints(cx, 8, 10),
			BorderWidth:  1,
		}.Merge(spec.Style),
		StyleFunc: func() nsgocore.Style {
			if glass != nil && glass() {
				return GlassCapsuleStyle(cx, 12, true)
			}
			return nsgocore.Style{
				Background:  colors.Inset(),
				BorderColor: colors.Border(),
			}
		},
		Children: buttons,
	}
}

// SegmentedControl renders a compact single-select icon toggle group that
// adapts touch target sizes on mobile and adopts macOS Liquid Glass when glass returns true.
func SegmentedControl(
	cx *nsgocore.Scope,
	glass func() bool,
	testID string,
	options []SegmentedOption,
	activeValue func() string,
	onChange func(string),
) nsgocore.Node {
	return SegmentedControlNode(cx, SegmentedSpec{
		TestID:      testID,
		Options:     options,
		ActiveValue: activeValue,
		OnChange:    onChange,
		Glass:       glass,
	})
}
