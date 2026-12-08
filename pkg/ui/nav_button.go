package ui

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"github.com/owocc/bowerbird/shared/icons"
)

// MenuActionRow renders a full-width hoverable/touchable menu action row (icon + label)
// used inside popovers and action sheets.
func MenuActionRow(cx *nsgocore.Scope, testID, label string, icon func() *nsgocore.SVG, onPress func()) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	mobile := IsMobileScope(cx)
	rowHeight := AdaptivePoints(cx, 30, MobileRowMinHeight)
	padH := AdaptivePoints(cx, 8, 12)
	gap := AdaptivePoints(cx, 8, 10)
	iconSize := AdaptivePoints(cx, 14, 16)
	fontSize := AdaptivePoints(cx, 12, 14)

	return nsgocore.View{
		TestID:  testID,
		Label:   label,
		Role:    nsgocore.RoleButton,
		OnPress: func(nsgocore.PressEvent) { onPress() },
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			MinHeight:    nsgocore.Pt(rowHeight),
			Padding:      nsgocore.Symmetric(0, padH),
			CornerRadius: AdaptivePoints(cx, 7, 10),
			Gap:          gap,
		},
		StyleFunc: func() nsgocore.Style {
			if mobile {
				return nsgocore.Style{Pressed: &nsgocore.Style{Background: colors.Hover()}}
			}
			return nsgocore.Style{Hover: &nsgocore.Style{Background: colors.Hover()}}
		},
		Children: []nsgocore.Node{
			nsui.Icon(icon, iconSize, colors.Muted),
			nsgocore.Text{
				Content:   label,
				MaxLines:  1,
				Style:     nsgocore.Style{FontSize: fontSize, FlexGrow: 1},
				StyleFunc: nsui.Colored(colors.Text),
			},
		},
	}
}

// SidebarItemButton renders a flex-growing sidebar row button (icon, label,
// and optional trailing count) with mobile touch-row sizing.
func SidebarItemButton(cx *nsgocore.Scope, testID, label string, icon func() *nsgocore.SVG, selected func() bool, countFn func() int, onPress func()) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	fontSize := AdaptivePoints(cx, 13, 15)
	countFontSize := AdaptivePoints(cx, 11, 13)
	iconSize := AdaptivePoints(cx, 16, 18)
	rowMinHeight := AdaptivePoints(cx, 32, MobileRowMinHeight)
	padH := AdaptivePoints(cx, 8, 12)
	gap := AdaptivePoints(cx, 8, 10)

	lbl := nsui.Text(label, fontSize, nsui.Regular, colors.Text)
	lbl.MaxLines = 1
	lbl.Style.FlexGrow = 1
	lbl.Style.FlexShrink = nsgocore.Shrink(1)

	var children []nsgocore.Node
	if icon != nil {
		children = append(children, nsui.Icon(icon, iconSize, colors.Muted))
	}
	children = append(children, lbl)
	if countFn != nil {
		countText := nsui.Textf(func() string {
			c := countFn()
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
		TestID:   testID,
		Label:    label,
		Selected: selected,
		OnPress: func(nsgocore.PressEvent) {
			if onPress != nil {
				onPress()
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
		},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Hover:        &nsgocore.Style{Background: colors.Hover()},
				Selected:     &nsgocore.Style{Background: nsui.Alpha(colors.Text(), 0.1)},
				FocusVisible: nsui.FocusRing(cx, -2),
			}
		},
		Children: children,
	}
}

// SidebarNavButton wraps SidebarItemButton inside a row container with optional
// file drop bindings.
func SidebarNavButton(cx *nsgocore.Scope, testID, label string, icon func() *nsgocore.SVG, selected func() bool, countFn func() int, onPress func(), drop ...DropBinding) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	row := nsgocore.View{
		Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, CornerRadius: AdaptivePoints(cx, 8, 10)},
		Children: []nsgocore.Node{
			SidebarItemButton(cx, testID, label, icon, selected, countFn, onPress),
		},
	}
	if len(drop) > 0 {
		d := drop[0]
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

// SidebarToggle returns the base left-side toggle button for collapsing or
// expanding the navigation sidebar (or opening the mobile drawer).
func SidebarToggle(label string, onPress func()) nsgocore.Node {
	size := nsgocore.Points(32)
	iconSize := nsgocore.Points(16.25)
	if IsMobile() {
		size = MobileIconButtonMinSize
		iconSize = 18
	}
	return nsui.IconButton{
		TestID:   "sidebar-toggle",
		Icon:     icons.SidebarOutline,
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
	iconSize := nsgocore.Points(16.25)
	if IsMobile() {
		size = MobileIconButtonMinSize
		iconSize = 18
	}
	return nsui.IconButton{
		TestID:   "inspector-toggle",
		Icon:     icons.PanelRight,
		Label:    label,
		Size:     size,
		IconSize: iconSize,
		OnPress:  onPress,
	}
}
