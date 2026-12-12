package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

// EmptySpec configures an empty-state placeholder.
type EmptySpec struct {
	TestID      string
	Icon        func() *nsgocore.SVG
	Title       string
	Description string
	ActionLabel string
	OnAction    func()
	Style       nsgocore.Style

	// UIStyle selects the unified centered empty state or the compact
	// platform-native one.
	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

// Empty renders an empty state with the app's UIStyle.
func Empty(cx *nsgocore.Scope, spec EmptySpec) nsgocore.Node {
	return UIStyleNode(spec.UIStyle, func(cx *nsgocore.Scope) nsgocore.Node {
		return nativeEmpty(cx, spec)
	}, func(cx *nsgocore.Scope) nsgocore.Node {
		return styledEmpty(cx, spec)
	})
}

func styledEmpty(cx *nsgocore.Scope, spec EmptySpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	children := make([]nsgocore.Node, 0, 4)
	if spec.Icon != nil {
		children = append(children, nsgocore.View{
			Style: nsgocore.Style{
				Width:          nsgocore.Pt(AdaptivePoints(cx, 44, 52)),
				Height:         nsgocore.Pt(AdaptivePoints(cx, 44, 52)),
				CornerRadius:   AdaptivePoints(cx, 22, 26),
				Background:     colors.Inset(),
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
			},
			Children: []nsgocore.Node{
				nsui.Icon(spec.Icon, AdaptivePoints(cx, 20, 24), colors.Muted),
			},
		})
	}
	children = append(children, nsui.Text(spec.Title, AdaptivePoints(cx, 14, 16), nsui.Medium, colors.Text))
	if spec.Description != "" {
		desc := nsui.Text(spec.Description, AdaptivePoints(cx, 12, 14), nsui.Regular, colors.Muted)
		desc.MaxLines = 3
		desc.Style.TextAlign = nsgocore.TextAlignCenter
		children = append(children, desc)
	}
	if spec.ActionLabel != "" && spec.OnAction != nil {
		children = append(children, ButtonNode(ButtonSpec{
			TestID:  spec.TestID + "-action",
			Text:    spec.ActionLabel,
			Variant: nsui.ButtonPrimary,
			Size:    nsui.SizeSmall,
			OnPress: spec.OnAction,
		}))
	}
	return nsgocore.View{
		TestID: spec.TestID,
		Style: nsgocore.Style{
			Direction:      nsgocore.Column,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			Gap:            UnifiedRowGap,
			Padding:        nsgocore.All(AdaptivePoints(cx, 20, 28)),
		}.Merge(spec.Style),
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Transition: MotionTransition(cx, spec.MotionMode, spec.ReducedMotion, UnifiedRevealTransition),
			}
		},
		Children: children,
	}
}

func nativeEmpty(cx *nsgocore.Scope, spec EmptySpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	children := make([]nsgocore.Node, 0, 4)
	if spec.Icon != nil {
		children = append(children, nsui.Icon(spec.Icon, 20, colors.Muted))
	}
	children = append(children, nsui.Text(spec.Title, 13, nsui.Regular, colors.Text))
	if spec.Description != "" {
		children = append(children, nsui.Text(spec.Description, 12, nsui.Regular, colors.Muted))
	}
	if spec.ActionLabel != "" && spec.OnAction != nil {
		children = append(children, ButtonNode(ButtonSpec{
			TestID:  spec.TestID + "-action",
			Text:    spec.ActionLabel,
			Variant: nsui.ButtonOutline,
			Size:    nsui.SizeSmall,
			OnPress: spec.OnAction,
		}))
	}
	return nsgocore.View{
		TestID: spec.TestID,
		Style: nsgocore.Style{
			Direction:  nsgocore.Column,
			AlignItems: nsgocore.AlignCenter,
			Gap:        8,
			Padding:    nsgocore.All(16),
		}.Merge(spec.Style),
		Children: children,
	}
}
