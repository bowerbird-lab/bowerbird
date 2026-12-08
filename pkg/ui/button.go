package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

// ButtonSpec configures a standard button rendered via Button.
type ButtonSpec struct {
	TestID     string
	Text       string
	TextFunc   func() string
	Icon       func() *nsgocore.SVG
	Variant    nsui.ButtonVariant
	Size       nsui.Size
	FullWidth  bool
	AlignStart bool
	Disabled   func() bool
	Style      nsgocore.Style
	OnPress    func()
}

// Button builds a standardized nsui.Button with automatic mobile touch-target
// sizing when running on Android or iOS.
func Button(spec ButtonSpec) nsui.Button {
	st := spec.Style
	if spec.FullWidth {
		st.Width = nsgocore.Pct(100)
	}
	if spec.AlignStart {
		st.JustifyContent = nsgocore.JustifyStart
	}
	if IsMobile() {
		floor := MobileButtonMinHeight
		if spec.Size == nsui.SizeSmall {
			floor = MobileSmallButtonHeight
		}
		var zeroLen nsgocore.Length
		if st.MinHeight == zeroLen && st.Height == zeroLen {
			st.MinHeight = nsgocore.Pt(floor)
		}
		if st.FontSize <= 0 {
			if spec.Size == nsui.SizeSmall {
				st.FontSize = 13
			} else {
				st.FontSize = 15
			}
		}
	}
	return nsui.Button{
		TestID:   spec.TestID,
		Text:     spec.Text,
		TextFunc: spec.TextFunc,
		Icon:     spec.Icon,
		Variant:  spec.Variant,
		Size:     spec.Size,
		Disabled: spec.Disabled,
		Style:    st,
		OnPress:  spec.OnPress,
	}
}

func PrimaryButton(testID, text string, icon func() *nsgocore.SVG, onPress func()) nsui.Button {
	return Button(ButtonSpec{
		TestID:  testID,
		Text:    text,
		Icon:    icon,
		Variant: nsui.ButtonPrimary,
		OnPress: onPress,
	})
}

func OutlineButton(testID, text string, icon func() *nsgocore.SVG, onPress func()) nsui.Button {
	return Button(ButtonSpec{
		TestID:  testID,
		Text:    text,
		Icon:    icon,
		Variant: nsui.ButtonOutline,
		OnPress: onPress,
	})
}

func GhostButton(testID, text string, icon func() *nsgocore.SVG, onPress func()) nsui.Button {
	return Button(ButtonSpec{
		TestID:  testID,
		Text:    text,
		Icon:    icon,
		Variant: nsui.ButtonGhost,
		OnPress: onPress,
	})
}

func DangerButton(testID, text string, icon func() *nsgocore.SVG, onPress func()) nsui.Button {
	return Button(ButtonSpec{
		TestID:  testID,
		Text:    text,
		Icon:    icon,
		Variant: nsui.ButtonDanger,
		OnPress: onPress,
	})
}

func SecondaryButton(testID, text string, icon func() *nsgocore.SVG, onPress func()) nsui.Button {
	return Button(ButtonSpec{
		TestID:  testID,
		Text:    text,
		Icon:    icon,
		Variant: nsui.ButtonSecondary,
		OnPress: onPress,
	})
}

func SmallButton(variant nsui.ButtonVariant, testID, text string, icon func() *nsgocore.SVG, onPress func()) nsui.Button {
	return Button(ButtonSpec{
		TestID:  testID,
		Text:    text,
		Icon:    icon,
		Variant: variant,
		Size:    nsui.SizeSmall,
		OnPress: onPress,
	})
}

func FullWidthButton(variant nsui.ButtonVariant, testID, text string, icon func() *nsgocore.SVG, onPress func()) nsui.Button {
	return Button(ButtonSpec{
		TestID:    testID,
		Text:      text,
		Icon:      icon,
		Variant:   variant,
		FullWidth: true,
		OnPress:   onPress,
	})
}
