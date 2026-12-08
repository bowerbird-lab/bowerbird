package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

// InputSpec configures a text input control.
type InputSpec struct {
	TestID      string
	Ref         *nsgocore.Ref
	Placeholder string
	Value       func() string
	OnChange    func(string)
	OnSubmit    func(string)
	Multiline   bool
	FullWidth   bool
	Width       nsgocore.Points
	FlexShrink  nsgocore.FlexShrink
	Style       nsgocore.Style
	StyleFunc   func() nsgocore.Style
}

// Input builds an nsui.Input with automatic mobile touch-target height and
// readable text sizing when running on Android or iOS.
func Input(spec InputSpec) nsui.Input {
	st := spec.Style
	if spec.FullWidth {
		st.Width = nsgocore.Pct(100)
	} else if spec.Width > 0 {
		st.Width = nsgocore.Pt(spec.Width)
	}
	if spec.FlexShrink.IsSet() {
		st.FlexShrink = spec.FlexShrink
	}
	if IsMobile() {
		var zeroLen nsgocore.Length
		if !spec.Multiline && st.MinHeight == zeroLen && st.Height == zeroLen {
			st.MinHeight = nsgocore.Pt(MobileInputMinHeight)
		}
		if st.FontSize <= 0 {
			st.FontSize = 15
		}
	}
	return nsui.Input{
		TestID:      spec.TestID,
		Ref:         spec.Ref,
		Placeholder: spec.Placeholder,
		Value:       spec.Value,
		OnChange:    spec.OnChange,
		OnSubmit:    spec.OnSubmit,
		Multiline:   spec.Multiline,
		Style:       st,
		StyleFunc:   spec.StyleFunc,
	}
}

// GlassSearchInput renders a search text input with optional macOS Liquid Glass
// capsule chrome when glass is active.
func GlassSearchInput(cx *nsgocore.Scope, glass func() bool, spec InputSpec) nsui.Input {
	spec.StyleFunc = func() nsgocore.Style {
		if glass != nil && glass() {
			return GlassCapsuleStyle(cx, 14, false)
		}
		return nsgocore.Style{}
	}
	return Input(spec)
}
