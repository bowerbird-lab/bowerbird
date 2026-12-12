package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

// KbdSpec configures a keyboard key hint.
type KbdSpec struct {
	TestID string
	Text   string
	Style  nsgocore.Style

	// UIStyle selects the unified keycap or plain platform-native text.
	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

// Kbd renders a keyboard key hint with the app's UIStyle.
func Kbd(cx *nsgocore.Scope, spec KbdSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	fontSize := AdaptivePoints(cx, 11, 12)
	if IsNativeUIStyle(spec.UIStyle) {
		return nsgocore.Text{
			TestID:  spec.TestID,
			Content: spec.Text,
			Style: nsgocore.Style{
				FontSize:   fontSize,
				FontFamily: nsui.Mono,
				Color:      colors.Muted(),
			}.Merge(spec.Style),
		}
	}
	return nsgocore.View{
		TestID: spec.TestID,
		Label:  spec.Text,
		Style: nsgocore.Style{
			MinWidth:       nsgocore.Pt(20),
			Height:         nsgocore.Pt(20),
			Padding:        nsgocore.Symmetric(0, 5),
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			CornerRadius:   5,
			BorderWidth:    1,
			BorderColor:    colors.Border(),
			Background:     colors.Surface(),
			Shadows:        []nsgocore.BoxShadow{nsui.Inner(0, -1, 0, nsui.Alpha(colors.Text(), 0.06))},
		}.Merge(spec.Style),
		Children: []nsgocore.Node{
			nsgocore.Text{
				Content:  spec.Text,
				MaxLines: 1,
				Style: nsgocore.Style{
					FontSize:   fontSize,
					FontFamily: nsui.Mono,
					FontWeight: nsui.Medium,
					Color:      colors.Text(),
				},
			},
		},
	}
}
