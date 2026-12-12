package ui

import (
	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

// RadioGroupSpec configures a single-choice radio group.
type RadioGroupSpec[T comparable] struct {
	TestID     string
	Label      string
	Value      func() T
	Options    []nsui.Option[T]
	OnChange   func(T)
	Horizontal bool
	Style      nsgocore.Style

	// UIStyle selects the unified styled radios or the platform-native ones.
	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

// RadioGroupNode renders a radio group with the app's UIStyle.
func RadioGroupNode[T comparable](cx *nsgocore.Scope, spec RadioGroupSpec[T]) nsgocore.Node {
	return UIStyleNode(spec.UIStyle, func(cx *nsgocore.Scope) nsgocore.Node {
		return nativeRadioGroup(cx, spec)
	}, func(cx *nsgocore.Scope) nsgocore.Node {
		return styledRadioGroup(cx, spec)
	})
}

func styledRadioGroup[T comparable](cx *nsgocore.Scope, spec RadioGroupSpec[T]) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	selected := func(v T) func() bool {
		return func() bool { return spec.Value != nil && spec.Value() == v }
	}
	children := make([]nsgocore.Node, 0, len(spec.Options))
	for _, opt := range spec.Options {
		o := opt
		checked := selected(o.Value)
		size := AdaptivePoints(cx, 16, 20)
		var mark nsgocore.Node
		if checked() {
			mark = nsgocore.View{
				Style: nsgocore.Style{
					Width:        nsgocore.Pt(size / 2),
					Height:       nsgocore.Pt(size / 2),
					CornerRadius: size / 4,
					Background:   colors.OnAccent(),
				},
			}
		}
		label := o.Label
		if o.LabelFunc != nil {
			label = o.LabelFunc()
		}
		children = append(children, base.Radio{
			TestID:   o.TestID,
			Label:    label,
			Checked:  checked,
			Disabled: o.Disabled,
			OnChange: func(bool) {
				if spec.OnChange != nil {
					spec.OnChange(o.Value)
				}
			},
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Gap:          UnifiedControlGap,
				MinHeight:    nsgocore.Pt(AdaptivePoints(cx, 24, MobileTouchTarget)),
				CornerRadius: UnifiedCornerRadius,
				Padding:      nsgocore.Symmetric(0, 4),
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{
					Hover:    UnifiedHover(cx, spec.MotionMode, spec.ReducedMotion, colors.Hover()),
					Disabled: nsui.Dimmed(),
				}
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{
						Width:          nsgocore.Pt(size),
						Height:         nsgocore.Pt(size),
						CornerRadius:   size / 2,
						BorderWidth:    1,
						BorderColor:    colors.FieldBorder(),
						Background:     colors.Field(),
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
					},
					StyleFunc: func() nsgocore.Style {
						if checked() {
							return nsgocore.Style{Background: colors.AccentFill(), BorderColor: colors.AccentFill()}
						}
						return nsgocore.Style{}
					},
					Children: []nsgocore.Node{mark},
				},
				nsui.Textf(func() string { return label }, AdaptivePoints(cx, 13, 15), nsui.Regular, colors.Text),
			},
		})
	}
	direction := nsgocore.Column
	if spec.Horizontal {
		direction = nsgocore.Row
	}
	return base.RadioGroup{
		TestID: spec.TestID,
		Label:  spec.Label,
		Style: nsgocore.Style{
			Direction: direction,
			Gap:       UnifiedRowGap,
		}.Merge(spec.Style),
		Children: children,
	}
}

func nativeRadioGroup[T comparable](cx *nsgocore.Scope, spec RadioGroupSpec[T]) nsgocore.Node {
	children := make([]nsgocore.Node, 0, len(spec.Options))
	for _, opt := range spec.Options {
		o := opt
		label := o.Label
		if o.LabelFunc != nil {
			label = o.LabelFunc()
		}
		children = append(children, nsui.Radio{
			TestID:   o.TestID,
			Text:     label,
			Checked:  func() bool { return spec.Value != nil && spec.Value() == o.Value },
			Disabled: o.Disabled,
			OnChange: func(bool) {
				if spec.OnChange != nil {
					spec.OnChange(o.Value)
				}
			},
		})
	}
	return nsui.RadioGroup{
		TestID:     spec.TestID,
		Label:      spec.Label,
		Horizontal: spec.Horizontal,
		Style:      spec.Style,
		Children:   children,
	}
}
