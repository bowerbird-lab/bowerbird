package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/nsgo/base"
)

// IconButtonSpec configures a standardized square icon-only button.
type IconButtonSpec struct {
	TestID   string
	Icon     func() *nsgocore.SVG
	Label    string
	Variant  nsui.IconButtonVariant
	Size     nsgocore.Points
	Disabled func() bool
	Selected func() bool
	OnPress  func()

	// UIStyle selects the unified styled icon button or a platform-native
	// pressable. Use IconButtonNode to apply it.
	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

// IconButton builds an nsui.IconButton with automatic mobile touch-target
// sizing when running on Android or iOS.
func IconButton(spec IconButtonSpec) nsui.IconButton {
	size := spec.Size
	if IsMobile() {
		size = MinPoints(size, MobileIconButtonMinSize)
	}
	return nsui.IconButton{
		TestID:   spec.TestID,
		Icon:     spec.Icon,
		Label:    spec.Label,
		Variant:  spec.Variant,
		Size:     size,
		Disabled: spec.Disabled,
		Selected: spec.Selected,
		OnPress:  spec.OnPress,
	}
}

// IconButtonNode renders the icon button with the app's UIStyle: the unified
// styled nsui.IconButton by default, or a platform-native pressable when
// spec.UIStyle returns UIStyleNative.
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
	iconSize := size * 0.6
	if spec.Variant != nsui.IconButtonGhost {
		iconSize = size * 0.45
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
			nsui.Icon(spec.Icon, iconSize, func() nsgocore.Color {
				if spec.Selected != nil && spec.Selected() {
					return colors.Text()
				}
				return tint
			}),
		},
	}
}

func GhostIconButton(testID string, icon func() *nsgocore.SVG, label string, size nsgocore.Points, onPress func()) nsui.IconButton {
	return IconButton(IconButtonSpec{
		TestID:  testID,
		Icon:    icon,
		Label:   label,
		Variant: nsui.IconButtonGhost,
		Size:    size,
		OnPress: onPress,
	})
}

func FilledIconButton(testID string, icon func() *nsgocore.SVG, label string, onPress func()) nsui.IconButton {
	return IconButton(IconButtonSpec{
		TestID:  testID,
		Icon:    icon,
		Label:   label,
		Variant: nsui.IconButtonFilled,
		OnPress: onPress,
	})
}
