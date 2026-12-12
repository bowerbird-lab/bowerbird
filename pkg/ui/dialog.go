package ui

import (
	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

// DialogSpec configures a modal dialog with optional Liquid Glass appearance handling.
type DialogSpec struct {
	TestID       string
	Title        string
	Open         func() bool
	OnOpenChange func(bool, base.Reason)
	OnConfirm    func()
	Children     []nsgocore.Node
	Footer       []nsgocore.Node
	Style        nsgocore.Style
	StyleFunc    func() nsgocore.Style

	// UIStyle selects the unified styled dialog (glass, motion, responsive
	// margins) or the platform-native dialog surface. Use DialogNode to
	// apply it; Dialog keeps returning nsui.Dialog.
	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

// DialogNode renders the dialog with the app's UIStyle.
func DialogNode(cx *nsgocore.Scope, glass func() bool, spec DialogSpec) nsgocore.Node {
	if IsNativeUIStyle(spec.UIStyle) {
		return nsui.Dialog{
			TestID:       spec.TestID,
			Title:        spec.Title,
			Open:         spec.Open,
			OnOpenChange: spec.OnOpenChange,
			OnConfirm:    spec.OnConfirm,
			Children:     spec.Children,
			Footer:       spec.Footer,
			Style:        spec.Style,
			StyleFunc:    spec.StyleFunc,
		}
	}
	d := Dialog(cx, glass, spec)
	styled := spec.Style
	styled.CornerRadius = UnifiedDialogRadius
	d.Style = styled.Merge(d.Style)
	prev := d.StyleFunc
	d.StyleFunc = func() nsgocore.Style {
		st := nsgocore.Style{
			Transition: MotionTransition(cx, spec.MotionMode, spec.ReducedMotion, UnifiedRevealTransition),
		}
		if prev != nil {
			st = prev().Merge(st)
		}
		if spec.StyleFunc != nil {
			st = st.Merge(spec.StyleFunc())
		}
		return st
	}
	return d
}

// Dialog builds a modal dialog with responsive mobile viewport margins and
// Liquid Glass chrome when glass returns true.
func Dialog(cx *nsgocore.Scope, glass func() bool, spec DialogSpec) nsui.Dialog {
	native := IsNativeUIStyle(spec.UIStyle)
	mobile := IsMobileScope(cx) && !native
	return nsui.Dialog{
		TestID:       spec.TestID,
		Title:        spec.Title,
		Open:         spec.Open,
		OnOpenChange: spec.OnOpenChange,
		OnConfirm:    spec.OnConfirm,
		Style:        spec.Style,
		StyleFunc: func() nsgocore.Style {
			var st nsgocore.Style
			if !native && glass != nil && glass() {
				st = GlassPopoverStyle(cx, 16)
			}
			if mobile {
				st.MaxWidth = nsgocore.Pct(92)
				st.Margin = nsgocore.Symmetric(0, 12)
			}
			if spec.StyleFunc != nil {
				st = st.Merge(spec.StyleFunc())
			}
			return st
		},
		Children: spec.Children,
		Footer:   spec.Footer,
	}
}

// PromptDialogSpec configures a single-input confirmation dialog (create/rename).
type PromptDialogSpec struct {
	TestID       string
	InputTestID  string
	SubmitTestID string
	Title        string
	Placeholder  string
	CancelText   string
	SubmitText   string
	Open         func() bool
	OnClose      func()
	Value        func() string
	OnChange     func(string)
	OnSubmit     func()

	UIStyle func() UIStyle
}

// PromptDialog renders a standardized modal containing a single text input and
// Cancel / Primary action buttons.
func PromptDialog(cx *nsgocore.Scope, glass func() bool, spec PromptDialogSpec) nsui.Dialog {
	return Dialog(cx, glass, DialogSpec{
		TestID: spec.TestID,
		Title:  spec.Title,
		Open:   spec.Open,
		OnOpenChange: func(v bool, _ base.Reason) {
			if !v && spec.OnClose != nil {
				spec.OnClose()
			}
		},
		OnConfirm: spec.OnSubmit,
		UIStyle:   spec.UIStyle,
		Children: []nsgocore.Node{
			Input(InputSpec{
				TestID:      spec.InputTestID,
				Placeholder: spec.Placeholder,
				Value:       spec.Value,
				FullWidth:   IsMobileScope(cx),
				OnChange:    spec.OnChange,
				OnSubmit:    func(string) { spec.OnSubmit() },
			}),
		},
		Footer: []nsgocore.Node{
			OutlineButton("", spec.CancelText, nil, spec.OnClose),
			PrimaryButton(spec.SubmitTestID, spec.SubmitText, nil, spec.OnSubmit),
		},
	})
}

// PromptDialogNode renders PromptDialog with the app's UIStyle.
func PromptDialogNode(cx *nsgocore.Scope, glass func() bool, spec PromptDialogSpec) nsgocore.Node {
	return DialogNode(cx, glass, DialogSpec{
		TestID: spec.TestID,
		Title:  spec.Title,
		Open:   spec.Open,
		OnOpenChange: func(v bool, _ base.Reason) {
			if !v && spec.OnClose != nil {
				spec.OnClose()
			}
		},
		OnConfirm: spec.OnSubmit,
		UIStyle:   spec.UIStyle,
		Children: []nsgocore.Node{
			Input(InputSpec{
				TestID:      spec.InputTestID,
				Placeholder: spec.Placeholder,
				Value:       spec.Value,
				FullWidth:   IsMobileScope(cx),
				OnChange:    spec.OnChange,
				OnSubmit:    func(string) { spec.OnSubmit() },
			}),
		},
		Footer: []nsgocore.Node{
			OutlineButton("", spec.CancelText, nil, spec.OnClose),
			PrimaryButton(spec.SubmitTestID, spec.SubmitText, nil, spec.OnSubmit),
		},
	})
}

// AlertDialogSpec configures a confirmation alert dialog.
type AlertDialogSpec struct {
	TestID          string
	Title           string
	DescriptionFunc func() string
	Open            func() bool
	OnOpenChange    func(bool, base.Reason)
	Actions         []nsui.AlertAction
	Style           nsgocore.Style
	StyleFunc       func() nsgocore.Style

	// UIStyle selects the unified styled alert or the platform-native one.
	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

// AlertDialogNode renders the alert with the app's UIStyle.
func AlertDialogNode(cx *nsgocore.Scope, spec AlertDialogSpec) nsgocore.Node {
	if IsNativeUIStyle(spec.UIStyle) {
		return nsui.AlertDialog{
			TestID:          spec.TestID,
			Title:           spec.Title,
			DescriptionFunc: spec.DescriptionFunc,
			Open:            spec.Open,
			OnOpenChange:    spec.OnOpenChange,
			Actions:         spec.Actions,
			Style:           spec.Style,
			StyleFunc:       spec.StyleFunc,
		}
	}
	d := AlertDialog(spec)
	d.Style = spec.Style.Merge(d.Style)
	d.StyleFunc = func() nsgocore.Style {
		st := nsgocore.Style{
			CornerRadius: UnifiedDialogRadius,
			Transition:   MotionTransition(cx, spec.MotionMode, spec.ReducedMotion, UnifiedRevealTransition),
		}
		if spec.StyleFunc != nil {
			st = st.Merge(spec.StyleFunc())
		}
		return st
	}
	return d
}

// AlertDialog builds an nsui.AlertDialog with mobile-safe viewport bounds.
func AlertDialog(spec AlertDialogSpec) nsui.AlertDialog {
	var st nsgocore.Style
	if IsMobile() && !IsNativeUIStyle(spec.UIStyle) {
		st.MaxWidth = nsgocore.Pct(92)
		st.Margin = nsgocore.Symmetric(0, 12)
	}
	return nsui.AlertDialog{
		TestID:          spec.TestID,
		Title:           spec.Title,
		DescriptionFunc: spec.DescriptionFunc,
		Open:            spec.Open,
		OnOpenChange:    spec.OnOpenChange,
		Actions:         spec.Actions,
		Style:           st,
	}
}
