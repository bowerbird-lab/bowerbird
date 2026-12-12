package ui

import (
	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

// TabsSpec configures a single-select tab bar.
type TabsSpec[T comparable] struct {
	TestID    string
	Label     string
	Options   []nsui.Option[T]
	Value     func() T
	OnChange  func(T)
	Equal     bool
	Size      nsui.Size
	Style     nsgocore.Style
	TabStyle  nsgocore.Style
	Indicator nsgocore.Style

	// UIStyle selects the unified styled tabs or the platform-native tabs.
	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

// Tabs renders a tab bar with the app's UIStyle.
func Tabs[T comparable](cx *nsgocore.Scope, spec TabsSpec[T]) nsgocore.Node {
	return UIStyleNode(spec.UIStyle, func(cx *nsgocore.Scope) nsgocore.Node {
		return nativeTabs(cx, spec)
	}, func(cx *nsgocore.Scope) nsgocore.Node {
		return styledTabs(cx, spec)
	})
}

func nativeTabs[T comparable](cx *nsgocore.Scope, spec TabsSpec[T]) nsgocore.Node {
	return nsui.Tabs[T]{
		Variant:        nsui.TabsUnderline,
		Options:        spec.Options,
		Value:          spec.Value,
		OnChange:       spec.OnChange,
		Equal:          spec.Equal,
		Size:           spec.Size,
		Label:          spec.Label,
		TestID:         spec.TestID,
		Style:          spec.Style,
		TabStyle:       spec.TabStyle,
		IndicatorStyle: spec.Indicator,
	}
}

func styledTabs[T comparable](cx *nsgocore.Scope, spec TabsSpec[T]) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	isSelected := func(v T) func() bool {
		return func() bool { return spec.Value != nil && spec.Value() == v }
	}
	height := AdaptivePoints(cx, 30, 38)
	fontSize := AdaptivePoints(cx, 13, 15)
	tabs := make([]nsgocore.Node, 0, len(spec.Options))
	for _, opt := range spec.Options {
		o := opt
		selected := isSelected(o.Value)
		label := o.Label
		if o.LabelFunc != nil {
			label = o.LabelFunc()
		}
		var content []nsgocore.Node
		if o.Icon != nil {
			content = append(content, nsui.Icon(o.Icon, AdaptivePoints(cx, 13, 15), func() nsgocore.Color {
				if selected() {
					return colors.Text()
				}
				return colors.Muted()
			}))
		}
		content = append(content, nsgocore.Text{
			ContentFunc: func() string { return label },
			MaxLines:    1,
			Style:       nsgocore.Style{FontSize: fontSize, FontWeight: nsui.Medium},
			StyleFunc: func() nsgocore.Style {
				if selected() {
					return nsgocore.Style{Color: colors.Text()}
				}
				return nsgocore.Style{Color: colors.Muted()}
			},
		})
		indicator := nsgocore.View{
			PointerEvents: nsgocore.PointerEventsNone,
			Style: nsgocore.Style{
				Position:     nsgocore.Absolute,
				Left:         nsgocore.Pt(8),
				Right:        nsgocore.Pt(8),
				Bottom:       nsgocore.Pt(0),
				Height:       nsgocore.Pt(2),
				CornerRadius: 1,
			},
			StyleFunc: func() nsgocore.Style {
				opacity := nsgocore.Alpha(0)
				if selected() {
					opacity = nsgocore.Alpha(1)
				}
				return nsgocore.Style{
					Background: colors.AccentFill(),
					Opacity:    opacity,
					Transition: MotionTransition(cx, spec.MotionMode, spec.ReducedMotion, UnifiedHoverTransition),
				}
			},
		}
		content = append(content, indicator)
		var flex float32
		if spec.Equal {
			flex = 1
		}
		tabs = append(tabs, base.Button{
			TestID:   o.TestID,
			Label:    label,
			Selected: selected,
			Disabled: o.Disabled,
			OnPress: func(nsgocore.PressEvent) {
				if spec.OnChange != nil {
					spec.OnChange(o.Value)
				}
			},
			Style: nsgocore.Style{
				Direction:      nsgocore.Row,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				Gap:            6,
				MinHeight:      nsgocore.Pt(height),
				Padding:        nsgocore.Symmetric(0, 12),
				CornerRadius:   UnifiedCornerRadius,
				FlexGrow:       flex,
				Position:       nsgocore.Relative,
			}.Merge(spec.TabStyle),
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{
					Hover: UnifiedHover(cx, spec.MotionMode, spec.ReducedMotion, colors.Hover()),
				}
			},
			Children: content,
		})
	}
	return nsgocore.View{
		TestID: spec.TestID,
		Label:  spec.Label,
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignStretch,
			Gap:          2,
			BorderWidth:  1,
			BorderColor:  colors.Line(),
			CornerRadius: UnifiedCornerRadius,
		}.Merge(spec.Style),
		Children: tabs,
	}
}
