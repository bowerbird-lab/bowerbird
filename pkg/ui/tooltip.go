package ui

import (
	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

// TooltipSpec configures a tooltip around a trigger.
type TooltipSpec struct {
	TestID       string
	Text         string
	TextFunc     func() string
	Trigger      nsgocore.Node
	Placement    nsgocore.Placement
	Open         func() bool
	OnOpenChange func(open bool, reason base.Reason)
	Style        nsgocore.Style

	// UIStyle selects the unified styled tooltip or the platform-native one.
	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

// Tooltip renders the trigger with a tooltip, following the app's UIStyle.
func Tooltip(cx *nsgocore.Scope, spec TooltipSpec) nsgocore.Node {
	return UIStyleNode(spec.UIStyle, func(cx *nsgocore.Scope) nsgocore.Node {
		return nsui.Tooltip{
			TestID:       spec.TestID,
			Text:         spec.Text,
			TextFunc:     spec.TextFunc,
			Trigger:      spec.Trigger,
			Placement:    spec.Placement,
			Open:         spec.Open,
			OnOpenChange: spec.OnOpenChange,
			Style:        spec.Style,
		}
	}, func(cx *nsgocore.Scope) nsgocore.Node {
		st := spec.Style
		if spec.MotionMode != nil || spec.ReducedMotion != nil {
			st.Transition = MotionTransition(cx, spec.MotionMode, spec.ReducedMotion, UnifiedRevealTransition)
		}
		return nsui.Tooltip{
			TestID:       spec.TestID,
			Text:         spec.Text,
			TextFunc:     spec.TextFunc,
			Trigger:      spec.Trigger,
			Placement:    spec.Placement,
			Open:         spec.Open,
			OnOpenChange: spec.OnOpenChange,
			Style:        st,
		}
	})
}
