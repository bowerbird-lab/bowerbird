package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

// Switch renders a boolean toggle switch with a larger SizeLarge touch target on mobile.
func Switch(testID string, checked func() bool, onChange func(bool)) nsui.Switch {
	size := nsui.SizeDefault
	if IsMobile() {
		size = nsui.SizeLarge
	}
	return nsui.Switch{
		TestID:   testID,
		Checked:  checked,
		OnChange: onChange,
		Size:     size,
	}
}

// Checkbox renders a labeled checkbox with mobile touch-target height and text sizing.
func Checkbox(testID, text string, checked func() bool, onChange func(bool)) nsui.Checkbox {
	var st nsgocore.Style
	if IsMobile() {
		st.MinHeight = nsgocore.Pt(MobileTouchTarget)
		st.FontSize = 15
	}
	return nsui.Checkbox{
		TestID:   testID,
		Text:     text,
		Checked:  checked,
		OnChange: onChange,
		Style:    st,
	}
}
