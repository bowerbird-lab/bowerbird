package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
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
