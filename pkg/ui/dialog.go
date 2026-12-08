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
}

// Dialog builds a modal dialog with responsive mobile viewport margins and
// Liquid Glass chrome when glass returns true.
func Dialog(cx *nsgocore.Scope, glass func() bool, spec DialogSpec) nsui.Dialog {
	mobile := IsMobileScope(cx)
	return nsui.Dialog{
		TestID:       spec.TestID,
		Title:        spec.Title,
		Open:         spec.Open,
		OnOpenChange: spec.OnOpenChange,
		OnConfirm:    spec.OnConfirm,
		StyleFunc: func() nsgocore.Style {
			var st nsgocore.Style
			if glass != nil && glass() {
				st = GlassPopoverStyle(cx, 16)
			}
			if mobile {
				st.MaxWidth = nsgocore.Pct(92)
				st.Margin = nsgocore.Symmetric(0, 12)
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
}

// AlertDialog builds an nsui.AlertDialog with mobile-safe viewport bounds.
func AlertDialog(spec AlertDialogSpec) nsui.AlertDialog {
	var st nsgocore.Style
	if IsMobile() {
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
