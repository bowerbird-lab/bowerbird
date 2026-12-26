package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/owocc/bowerbird/shared/icons"
)

type IconButtonSpec struct {
	TestID   string
	Icon     func() *icons.Icon
	Label    string
	Variant  nsui.IconButtonVariant
	Size     nsgocore.Points
	IconSize nsgocore.Points
	Disabled func() bool
	Selected func() bool
	OnPress  func()

	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

func IconButtonFor(cx *nsgocore.Scope, spec IconButtonSpec) nsui.IconButton {
	size := spec.Size
	if IsMobile() || (cx != nil && IsMobileScope(cx)) {
		size = MinPoints(size, MobileIconButtonMinSize)
	}
	var iconFn func() *nsgocore.SVG
	if spec.Icon != nil && cx != nil {
		colors := nsui.ColorsOf(cx)
		fg := colors.Text
		if spec.Variant == nsui.IconButtonPrimary {
			fg = colors.OnAccent
		}
		iconFn = func() *nsgocore.SVG { return icons.SVG(spec.Icon, fg()) }
	} else if spec.Icon != nil {
		iconFn = func() *nsgocore.SVG { return icons.SVG(spec.Icon, 0) }
	}
	return nsui.IconButton{
		TestID:   spec.TestID,
		Icon:     iconFn,
		Label:    spec.Label,
		Variant:  spec.Variant,
		Size:     size,
		IconSize: spec.IconSize,
		Disabled: spec.Disabled,
		Selected: spec.Selected,
		OnPress:  spec.OnPress,
	}
}

func IconButton(spec IconButtonSpec) nsgocore.Node {
	return nsgocore.Func(func(cx *nsgocore.Scope) nsgocore.Node {
		return IconButtonFor(cx, spec)
	})
}

func IconButtonNode(spec IconButtonSpec) nsgocore.Node {
	return UIStyleNode(spec.UIStyle, func(cx *nsgocore.Scope) nsgocore.Node {
		return nativeIconButtonNode(cx, spec)
	}, func(cx *nsgocore.Scope) nsgocore.Node {
		return IconButton(spec)
	})
}

func nativeIconButtonNode(cx *nsgocore.Scope, spec IconButtonSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	size := spec.Size
	if IsMobileScope(cx) {
		size = MinPoints(size, MobileIconButtonMinSize)
	}
	if size <= 0 {
		if spec.Variant == nsui.IconButtonFilled {
			size = 32
		} else {
			size = 28
		}
	}
	iconSize := spec.IconSize
	if iconSize <= 0 {
		iconSize = size * 0.6
		if spec.Variant != nsui.IconButtonGhost {
			iconSize = size * 0.45
		}
	}
	background := nsgocore.Transparent
	border := nsgocore.Transparent
	tint := colors.Muted()
	if spec.Variant == nsui.IconButtonFilled {
		background = colors.Inset()
		tint = colors.Text()
	}
	if spec.Selected != nil && spec.Selected() {
		background = colors.Hover()
		tint = colors.Text()
	}
	return base.Button{
		TestID:   spec.TestID,
		Label:    spec.Label,
		Disabled: spec.Disabled,
		Selected: spec.Selected,
		OnPress: func(nsgocore.PressEvent) {
			if spec.OnPress != nil {
				spec.OnPress()
			}
		},
		Style: nsgocore.Style{
			Width:          nsgocore.Pt(size),
			Height:         nsgocore.Pt(size),
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			CornerRadius:   UnifiedCornerRadius,
			Background:     background,
			BorderWidth:    1,
			BorderColor:    border,
		},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Hover: UnifiedHover(cx, spec.MotionMode, spec.ReducedMotion, colors.Hover()),
			}
		},
		Children: []nsgocore.Node{
			icons.Node(spec.Icon, iconSize, func() nsgocore.Color {
				if spec.Selected != nil && spec.Selected() {
					return colors.Text()
				}
				return tint
			}),
		},
	}
}

func GhostIconButton(testID string, icon func() *icons.Icon, label string, size nsgocore.Points, onPress func()) nsgocore.Node {
	return IconButton(IconButtonSpec{
		TestID:  testID,
		Icon:    icon,
		Label:   label,
		Variant: nsui.IconButtonGhost,
		Size:    size,
		OnPress: onPress,
	})
}

func FilledIconButton(testID string, icon func() *icons.Icon, label string, onPress func()) nsgocore.Node {
	return IconButton(IconButtonSpec{
		TestID:  testID,
		Icon:    icon,
		Label:   label,
		Variant: nsui.IconButtonFilled,
		OnPress: onPress,
	})
}
