package ui

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"github.com/owocc/bowerbird/shared/icons"
)

type MenuActionRowSpec struct {
	TestID   string
	Label    string
	Icon     func() *icons.Icon
	OnPress  func()
	Disabled func() bool
	Style    nsgocore.Style

	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

func MenuActionRowNode(cx *nsgocore.Scope, spec MenuActionRowSpec) nsgocore.Node {
	return UIStyleNode(spec.UIStyle, func(cx *nsgocore.Scope) nsgocore.Node {
		return nativeMenuActionRow(cx, spec)
	}, func(cx *nsgocore.Scope) nsgocore.Node {
		return menuActionRowStyled(cx, spec)
	})
}

func menuActionRowStyled(cx *nsgocore.Scope, spec MenuActionRowSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	mobile := IsMobileScope(cx)
	rowHeight := AdaptivePoints(cx, 30, MobileRowMinHeight)
	padH := AdaptivePoints(cx, 8, 12)
	gap := AdaptivePoints(cx, 8, 10)
	iconSize := AdaptivePoints(cx, 14, 16)
	fontSize := AdaptivePoints(cx, 12, 14)

	return nsgocore.View{
		TestID: spec.TestID,
		Label:  spec.Label,
		Role:   nsgocore.RoleButton,
		OnPress: func(nsgocore.PressEvent) {
			if spec.OnPress != nil {
				spec.OnPress()
			}
		},
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			MinHeight:    nsgocore.Pt(rowHeight),
			Padding:      nsgocore.Symmetric(0, padH),
			CornerRadius: AdaptivePoints(cx, 7, 10),
			Gap:          gap,
		}.Merge(spec.Style),
		StyleFunc: func() nsgocore.Style {
			if mobile {
				return nsgocore.Style{Pressed: &nsgocore.Style{Background: colors.Hover()}}
			}
			return nsgocore.Style{
				Hover: UnifiedHover(cx, spec.MotionMode, spec.ReducedMotion, colors.Hover()),
			}
		},
		Children: []nsgocore.Node{
			icons.Node(spec.Icon, iconSize, colors.Muted),
			nsgocore.Text{
				Content:   spec.Label,
				MaxLines:  1,
				Style:     nsgocore.Style{FontSize: fontSize, FlexGrow: 1},
				StyleFunc: nsui.Colored(colors.Text),
			},
		},
	}
}

func nativeMenuActionRow(cx *nsgocore.Scope, spec MenuActionRowSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	rowHeight := AdaptivePoints(cx, 28, MobileRowMinHeight)
	return base.Button{
		TestID:   spec.TestID,
		Label:    spec.Label,
		Disabled: spec.Disabled,
		OnPress: func(nsgocore.PressEvent) {
			if spec.OnPress != nil {
				spec.OnPress()
			}
		},
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			MinHeight:    nsgocore.Pt(rowHeight),
			Padding:      nsgocore.Symmetric(0, 10),
			CornerRadius: 6,
			Gap:          AdaptivePoints(cx, 8, 10),
		}.Merge(spec.Style),
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Hover: &nsgocore.Style{
					Background: colors.AccentFill(),
					Transition: MotionTransition(cx, spec.MotionMode, spec.ReducedMotion, UnifiedHoverTransition),
				},
				Disabled: nsui.Dimmed(),
			}
		},
		Children: []nsgocore.Node{
			icons.Node(spec.Icon, AdaptivePoints(cx, 14, 16), colors.Muted),
			nsui.Text(spec.Label, AdaptivePoints(cx, 12, 14), nsui.Regular, colors.Text),
		},
	}
}

func MenuActionRow(cx *nsgocore.Scope, testID, label string, icon func() *icons.Icon, onPress func()) nsgocore.Node {
	return MenuActionRowNode(cx, MenuActionRowSpec{
		TestID:  testID,
		Label:   label,
		Icon:    icon,
		OnPress: onPress,
	})
}

type SidebarItemButtonSpec struct {
	TestID   string
	Label    string
	Icon     func() *icons.Icon
	Selected func() bool
	CountFn  func() int
	OnPress  func()
	Style    nsgocore.Style

	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

func SidebarItemButtonNode(cx *nsgocore.Scope, spec SidebarItemButtonSpec) nsgocore.Node {
	return UIStyleNode(spec.UIStyle, func(cx *nsgocore.Scope) nsgocore.Node {
		return nativeSidebarItemButton(cx, spec)
	}, func(cx *nsgocore.Scope) nsgocore.Node {
		return sidebarItemButtonStyled(cx, spec)
	})
}

func sidebarItemButtonStyled(cx *nsgocore.Scope, spec SidebarItemButtonSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	fontSize := AdaptivePoints(cx, 13, 15)
	countFontSize := AdaptivePoints(cx, 11, 13)
	iconSize := AdaptivePoints(cx, 16, 18)
	rowMinHeight := AdaptivePoints(cx, 32, MobileRowMinHeight)
	padH := AdaptivePoints(cx, 8, 12)
	gap := AdaptivePoints(cx, 8, 10)

	lbl := nsui.Text(spec.Label, fontSize, nsui.Regular, colors.Text)
	lbl.MaxLines = 1
	lbl.Style.FlexGrow = 1
	lbl.Style.FlexShrink = nsgocore.Shrink(1)

	var children []nsgocore.Node
	if spec.Icon != nil {
		children = append(children, icons.Node(spec.Icon, iconSize, colors.Muted))
	}
	children = append(children, lbl)
	if spec.CountFn != nil {
		countText := nsui.Textf(func() string {
			c := spec.CountFn()
			if c <= 0 {
				return ""
			}
			return fmt.Sprintf("%d", c)
		}, countFontSize, nsui.Regular, colors.Muted)
		countText.MaxLines = 1
		countText.Style.FlexShrink = nsgocore.NoShrink
		children = append(children, countText)
	}

	return base.Button{
		TestID:   spec.TestID,
		Label:    spec.Label,
		Selected: spec.Selected,
		OnPress: func(nsgocore.PressEvent) {
			if spec.OnPress != nil {
				spec.OnPress()
			}
		},
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			Gap:          gap,
			MinHeight:    nsgocore.Pt(rowMinHeight),
			MinWidth:     nsgocore.Pt(0),
			FlexGrow:     1,
			FlexShrink:   nsgocore.NoShrink,
			Padding:      nsgocore.Symmetric(0, padH),
			CornerRadius: AdaptivePoints(cx, 8, 10),
			Cursor:       nsgocore.CursorDefault,
		}.Merge(spec.Style),
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Hover:        UnifiedHover(cx, spec.MotionMode, spec.ReducedMotion, colors.Hover()),
				Selected:     &nsgocore.Style{Background: nsui.Alpha(colors.Text(), 0.1)},
				FocusVisible: nsui.FocusRing(cx, -2),
			}
		},
		Children: children,
	}
}

func nativeSidebarItemButton(cx *nsgocore.Scope, spec SidebarItemButtonSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	rowMinHeight := AdaptivePoints(cx, 30, MobileRowMinHeight)
	children := make([]nsgocore.Node, 0, 3)
	if spec.Icon != nil {
		children = append(children, icons.Node(spec.Icon, AdaptivePoints(cx, 16, 18), colors.Muted))
	}
	children = append(children, nsui.Text(spec.Label, AdaptivePoints(cx, 13, 15), nsui.Regular, colors.Text))
	if spec.CountFn != nil {
		children = append(children, nsui.Textf(func() string {
			if c := spec.CountFn(); c > 0 {
				return fmt.Sprintf("%d", c)
			}
			return ""
		}, AdaptivePoints(cx, 11, 13), nsui.Regular, colors.Muted))
	}
	return base.Button{
		TestID:   spec.TestID,
		Label:    spec.Label,
		Selected: spec.Selected,
		OnPress: func(nsgocore.PressEvent) {
			if spec.OnPress != nil {
				spec.OnPress()
			}
		},
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			Gap:          8,
			MinHeight:    nsgocore.Pt(rowMinHeight),
			Padding:      nsgocore.Symmetric(0, 10),
			CornerRadius: 6,
			FlexGrow:     1,
		}.Merge(spec.Style),
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Hover:    &nsgocore.Style{Background: colors.Hover()},
				Selected: &nsgocore.Style{Background: nsui.Alpha(colors.Text(), 0.1)},
			}
		},
		Children: children,
	}
}

func SidebarItemButton(cx *nsgocore.Scope, testID, label string, icon func() *icons.Icon, selected func() bool, countFn func() int, onPress func()) nsgocore.Node {
	return SidebarItemButtonNode(cx, SidebarItemButtonSpec{
		TestID:   testID,
		Label:    label,
		Icon:     icon,
		Selected: selected,
		CountFn:  countFn,
		OnPress:  onPress,
	})
}

type SidebarNavButtonSpec struct {
	TestID   string
	Label    string
	Icon     func() *icons.Icon
	Selected func() bool
	CountFn  func() int
	OnPress  func()
	Drop     *DropBinding
	Style    nsgocore.Style

	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

func SidebarNavButtonNode(cx *nsgocore.Scope, spec SidebarNavButtonSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	row := nsgocore.View{
		Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, CornerRadius: AdaptivePoints(cx, 8, 10)}.Merge(spec.Style),
		Children: []nsgocore.Node{
			SidebarItemButtonNode(cx, SidebarItemButtonSpec{
				TestID:        spec.TestID,
				Label:         spec.Label,
				Icon:          spec.Icon,
				Selected:      spec.Selected,
				CountFn:       spec.CountFn,
				OnPress:       spec.OnPress,
				UIStyle:       spec.UIStyle,
				MotionMode:    spec.MotionMode,
				ReducedMotion: spec.ReducedMotion,
			}),
		},
	}
	if spec.Drop != nil {
		d := *spec.Drop
		row.OnFileDragEnter = d.OnFileDragEnter
		row.OnFileDragLeave = d.OnFileDragLeave
		row.OnFileDrop = d.OnFileDrop
		row.Desktop = d.DesktopProps()
		row.StyleFunc = func() nsgocore.Style {
			if d.Highlighted != nil && d.Highlighted() {
				return nsgocore.Style{Background: colors.Accent().Faded(0.16)}
			}
			return nsgocore.Style{Background: nsgocore.Transparent}
		}
	}
	return row
}

func SidebarNavButton(cx *nsgocore.Scope, testID, label string, icon func() *icons.Icon, selected func() bool, countFn func() int, onPress func(), drop ...DropBinding) nsgocore.Node {
	var binding *DropBinding
	if len(drop) > 0 {
		binding = &drop[0]
	}
	return SidebarNavButtonNode(cx, SidebarNavButtonSpec{
		TestID:   testID,
		Label:    label,
		Icon:     icon,
		Selected: selected,
		CountFn:  countFn,
		OnPress:  onPress,
		Drop:     binding,
	})
}

func GlassIconButton(cx *nsgocore.Scope, testID, label string, iconFn func() *icons.Icon, size, iconSize nsgocore.Points, disabled func() bool, onPress func()) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	if size <= 0 {
		size = 28
	}
	if iconSize <= 0 {
		iconSize = 16
	}
	var press func(nsgocore.PressEvent)
	if onPress != nil {
		press = func(nsgocore.PressEvent) { onPress() }
	}
	return base.Button{
		TestID:   testID,
		Label:    label,
		Disabled: disabled,
		OnPress:  press,
		Desktop:  nsgocore.DesktopViewProps{WindowDrag: nsgocore.WindowDragOff},
		Style: nsgocore.Style{
			Width:          nsgocore.Pt(size),
			Height:         nsgocore.Pt(size),
			CornerRadius:   macOSGlassFullRadius,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			FlexShrink:     nsgocore.NoShrink,
			Disabled:       nsui.Dimmed(),
		},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Background: nsgocore.Transparent,
				Hover:      &nsgocore.Style{Background: nsui.Alpha(colors.Text(), 0.10)},
				Active:     &nsgocore.Style{Background: nsui.Alpha(colors.Text(), 0.16)},
			}
		},
		Children: []nsgocore.Node{
			icons.Node(iconFn, iconSize, colors.Text),
		},
	}
}

func SidebarToggle(label string, onPress func()) nsgocore.Node {
	return SidebarToggleFor(label, nil, onPress)
}

func SidebarToggleFor(label string, glass func() bool, onPress func()) nsgocore.Node {
	size := nsgocore.Points(32)
	iconSize := nsgocore.Points(16)
	if IsMobile() {
		size = MobileIconButtonMinSize
		iconSize = 18
	}
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		if glass != nil && glass() && !IsMobile() {
			return GlassIconButton(cx, "sidebar-toggle", label, icons.SidebarLeft, 28, iconSize, nil, onPress)
		}
		colors := nsui.ColorsOf(cx)
		return nsui.IconButton{
			TestID:   "sidebar-toggle",
			Icon:     func() *nsgocore.SVG { return icons.SVG(icons.SidebarLeft, colors.Text()) },
			Label:    label,
			Size:     size,
			IconSize: iconSize,
			OnPress:  onPress,
		}
	})
}

func InspectorToggle(label string, onPress func()) nsgocore.Node {
	return InspectorToggleFor(label, nil, onPress)
}

func InspectorToggleFor(label string, glass func() bool, onPress func()) nsgocore.Node {
	size := nsgocore.Points(32)
	iconSize := nsgocore.Points(16)
	if IsMobile() {
		size = MobileIconButtonMinSize
		iconSize = 18
	}
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		if glass != nil && glass() && !IsMobile() {
			return GlassIconButton(cx, "inspector-toggle", label, icons.SidebarRight, 28, iconSize, nil, onPress)
		}
		colors := nsui.ColorsOf(cx)
		return nsui.IconButton{
			TestID:   "inspector-toggle",
			Icon:     func() *nsgocore.SVG { return icons.SVG(icons.SidebarRight, colors.Text()) },
			Label:    label,
			Size:     size,
			IconSize: iconSize,
			OnPress:  onPress,
		}
	})
}
