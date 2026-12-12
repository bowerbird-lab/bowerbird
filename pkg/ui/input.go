package ui

import (
	"github.com/nsgo-dev/nsgo/base"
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

	// UIStyle selects the unified styled field or the platform-native field
	// look. Use InputNode to apply it; Input keeps returning nsui.Input.
	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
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

// InputNode renders the text field with the app's UIStyle: the unified styled
// field by default, or the plain platform-native field when spec.UIStyle
// returns UIStyleNative.
func InputNode(cx *nsgocore.Scope, spec InputSpec) nsgocore.Node {
	if IsNativeUIStyle(spec.UIStyle) {
		return nativeInputNode(cx, spec)
	}
	styled := spec
	baseStyle := UnifiedControlStyle(cx)
	baseStyle.Padding = nsgocore.Symmetric(0, 10)
	styled.Style = baseStyle.Merge(spec.Style)
	styled.StyleFunc = func() nsgocore.Style {
		colors := nsui.ColorsOf(cx)
		st := nsgocore.Style{
			Hover:        UnifiedHover(cx, spec.MotionMode, spec.ReducedMotion, colors.Hover()),
			FocusVisible: nsui.FocusRing(cx, -1),
		}
		if spec.StyleFunc != nil {
			st = st.Merge(spec.StyleFunc())
		}
		return st
	}
	return Input(styled)
}

func nativeInputNode(cx *nsgocore.Scope, spec InputSpec) nsgocore.Node {
	st := spec.Style
	if spec.FullWidth {
		st.Width = nsgocore.Pct(100)
	} else if spec.Width > 0 {
		st.Width = nsgocore.Pt(spec.Width)
	}
	if spec.FlexShrink.IsSet() {
		st.FlexShrink = spec.FlexShrink
	}
	if IsMobileScope(cx) {
		var zeroLen nsgocore.Length
		if !spec.Multiline && st.MinHeight == zeroLen && st.Height == zeroLen {
			st.MinHeight = nsgocore.Pt(MobileInputMinHeight)
		}
		if st.FontSize <= 0 {
			st.FontSize = 15
		}
	}
	return base.Input{
		Ref:         spec.Ref,
		TestID:      spec.TestID,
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
