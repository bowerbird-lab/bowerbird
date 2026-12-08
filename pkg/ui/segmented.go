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
	colors := nsui.ColorsOf(cx)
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
			OnPress: func(nsgocore.PressEvent) { onChange(o.Value) },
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
					Hover:       &nsgocore.Style{Background: colors.Hover()},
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
		TestID: testID,
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			Gap:          gap,
			Padding:      nsgocore.All(AdaptivePoints(cx, 2, 3)),
			CornerRadius: AdaptivePoints(cx, 8, 10),
			BorderWidth:  1,
		},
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
