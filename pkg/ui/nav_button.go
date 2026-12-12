package ui

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"github.com/owocc/bowerbird/shared/icons"
)

// MenuActionRowSpec configures a full-width hoverable/touchable menu action
// row (icon + label) used inside popovers and action sheets.
type MenuActionRowSpec struct {
	TestID   string
	Label    string
	Icon     func() *nsgocore.SVG
	OnPress  func()
	Disabled func() bool
	Style    nsgocore.Style

	// UIStyle selects the unified styled row or a platform-native pressable.
	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

// MenuActionRowNode renders a menu action row with the app's UIStyle.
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
			nsui.Icon(spec.Icon, iconSize, colors.Muted),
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
			nsui.Icon(spec.Icon, AdaptivePoints(cx, 14, 16), colors.Muted),
			nsui.Text(spec.Label, AdaptivePoints(cx, 12, 14), nsui.Regular, colors.Text),
		},
	}
}

// MenuActionRow renders a full-width hoverable/touchable menu action row (icon + label)
// used inside popovers and action sheets.
func MenuActionRow(cx *nsgocore.Scope, testID, label string, icon func() *nsgocore.SVG, onPress func()) nsgocore.Node {
	return MenuActionRowNode(cx, MenuActionRowSpec{
		TestID:  testID,
		Label:   label,
		Icon:    icon,
		OnPress: onPress,
	})
}

// SidebarItemButtonSpec configures a flex-growing sidebar row button.
type SidebarItemButtonSpec struct {
	TestID   string
	Label    string
	Icon     func() *nsgocore.SVG
	Selected func() bool
	CountFn  func() int
	OnPress  func()
	Style    nsgocore.Style

	// UIStyle selects the unified styled row or a platform-native pressable.
	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

// SidebarItemButtonNode renders a sidebar row with the app's UIStyle.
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
		children = append(children, nsui.Icon(spec.Icon, iconSize, colors.Muted))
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
		children = append(children, nsui.Icon(spec.Icon, AdaptivePoints(cx, 16, 18), colors.Muted))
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

// SidebarItemButton renders a flex-growing sidebar row button (icon, label,
// and optional trailing count) with mobile touch-row sizing.
func SidebarItemButton(cx *nsgocore.Scope, testID, label string, icon func() *nsgocore.SVG, selected func() bool, countFn func() int, onPress func()) nsgocore.Node {
	return SidebarItemButtonNode(cx, SidebarItemButtonSpec{
		TestID:   testID,
		Label:    label,
		Icon:     icon,
		Selected: selected,
		CountFn:  countFn,
		OnPress:  onPress,
	})
}

// SidebarNavButtonSpec configures a sidebar navigation row with optional file
// drop bindings.
type SidebarNavButtonSpec struct {
	TestID   string
	Label    string
	Icon     func() *nsgocore.SVG
	Selected func() bool
	CountFn  func() int
	OnPress  func()
	Drop     *DropBinding
	Style    nsgocore.Style

	// UIStyle selects the unified styled row or a platform-native pressable.
	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

// SidebarNavButtonNode wraps a sidebar row in a row container with optional
// file drop bindings and the app's UIStyle.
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
		row.StyleFunc = func() nsgocore.Style {
			if d.Highlighted != nil && d.Highlighted() {
				return nsgocore.Style{Background: colors.Accent().Faded(0.16)}
			}
			return nsgocore.Style{Background: nsgocore.Transparent}
		}
	}
	return row
}

// SidebarNavButton wraps SidebarItemButton inside a row container with optional
// file drop bindings.
func SidebarNavButton(cx *nsgocore.Scope, testID, label string, icon func() *nsgocore.SVG, selected func() bool, countFn func() int, onPress func(), drop ...DropBinding) nsgocore.Node {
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

// SidebarToggle returns the base left-side toggle button for collapsing or
// expanding the navigation sidebar (or opening the mobile drawer).
func SidebarToggle(label string, onPress func()) nsgocore.Node {
	size := nsgocore.Points(32)
	iconSize := nsgocore.Points(18)
	if IsMobile() {
		size = MobileIconButtonMinSize
		iconSize = 18
	}
	return nsui.IconButton{
		TestID:   "sidebar-toggle",
		Icon:     icons.SidebarLeft,
		Label:    label,
		Size:     size,
		IconSize: iconSize,
		OnPress:  onPress,
	}
}

// InspectorToggle returns the base right-side toggle button for expanding or
// collapsing the inspector/detail panel.
func InspectorToggle(label string, onPress func()) nsgocore.Node {
	size := nsgocore.Points(32)
	iconSize := nsgocore.Points(18)
	if IsMobile() {
		size = MobileIconButtonMinSize
		iconSize = 18
	}
	return nsui.IconButton{
		TestID:   "inspector-toggle",
		Icon:     icons.SidebarRight,
		Label:    label,
		Size:     size,
		IconSize: iconSize,
		OnPress:  onPress,
	}
}
