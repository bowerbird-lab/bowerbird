package ui

import (
	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"github.com/owocc/bowerbird/shared/icons"
)

// GlassCapsuleGroup wraps compact toolbar action clusters and switches to
// Liquid Glass capsule chrome when glass returns true.
func GlassCapsuleGroup(cx *nsgocore.Scope, glass func() bool, testID string, gap nsgocore.Points, glassPadding nsgocore.Edges, children ...nsgocore.Node) nsgocore.Node {
	return nsgocore.View{
		TestID: testID,
		Style: nsgocore.Style{
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignCenter,
			Gap:        gap,
		},
		StyleFunc: func() nsgocore.Style {
			if glass != nil && glass() {
				return GlassCapsuleStyle(cx, 12, true).Merge(nsgocore.Style{
					Padding: glassPadding,
				})
			}
			return nsgocore.Style{}
		},
		Children: children,
	}
}

// ChromeBarSpec configures a horizontal toolbar/strip frame that adapts between
// Liquid Glass and standard bordered chrome.
type ChromeBarSpec struct {
	TestID        string
	Style         nsgocore.Style
	GlassRadius   nsgocore.Points
	GlassMargin   nsgocore.Edges
	StandardBg    func() nsgocore.Color
	StandardEdges nsgocore.Edges
	Children      []nsgocore.Node
}

// ChromeBar renders a horizontal toolbar/strip frame.
func ChromeBar(cx *nsgocore.Scope, glass func() bool, spec ChromeBarSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	radius := spec.GlassRadius
	if radius <= 0 {
		radius = 12
	}
	bgFn := spec.StandardBg
	if bgFn == nil {
		bgFn = colors.Surface
	}
	return nsgocore.View{
		TestID: spec.TestID,
		Style:  spec.Style,
		StyleFunc: func() nsgocore.Style {
			if glass != nil && glass() {
				return GlassPanelStyle(cx, radius).Merge(nsgocore.Style{
					Margin:      spec.GlassMargin,
					BorderColor: nsgocore.Transparent,
				})
			}
			return nsgocore.Style{
				Background:  bgFn(),
				Borders:     spec.StandardEdges,
				BorderColor: colors.Border(),
			}
		},
		Children: spec.Children,
	}
}

// SurfaceBoxSpec configures a bordered Surface card or interactive list row.
type SurfaceBoxSpec struct {
	TestID          string
	Label           string
	Style           nsgocore.Style
	StyleFunc       func() nsgocore.Style
	Hoverable       bool
	Highlighted     func() bool
	OnPress         func(nsgocore.PressEvent)
	OnContextMenu   func(nsgocore.ContextMenuEvent)
	Drop            *DropBinding
	OnFileDragEnter func()
	OnFileDragLeave func()
	OnFileDrop      func([]string)
	Children        []nsgocore.Node
}

// SurfaceBox renders a theme-consistent Surface container with Border styling,
// optional hover feedback, and optional accent highlight (for drop targets).
func SurfaceBox(cx *nsgocore.Scope, spec SurfaceBoxSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	st := spec.Style
	if st.BorderWidth == 0 {
		st.BorderWidth = 1
	}
	highlighted := spec.Highlighted
	onDragEnter := spec.OnFileDragEnter
	onDragLeave := spec.OnFileDragLeave
	onDrop := spec.OnFileDrop
	if spec.Drop != nil {
		if highlighted == nil {
			highlighted = spec.Drop.Highlighted
		}
		if onDragEnter == nil {
			onDragEnter = spec.Drop.OnFileDragEnter
		}
		if onDragLeave == nil {
			onDragLeave = spec.Drop.OnFileDragLeave
		}
		if onDrop == nil {
			onDrop = spec.Drop.OnFileDrop
		}
	}
	return nsgocore.View{
		TestID:          spec.TestID,
		Label:           spec.Label,
		Style:           st,
		OnPress:         spec.OnPress,
		OnContextMenu:   spec.OnContextMenu,
		OnFileDragEnter: onDragEnter,
		OnFileDragLeave: onDragLeave,
		OnFileDrop:      onDrop,
		StyleFunc: func() nsgocore.Style {
			bg := colors.Surface()
			border := colors.Border()
			if highlighted != nil && highlighted() {
				bg = colors.Accent().Faded(0.16)
				border = colors.Accent()
			}
			var out nsgocore.Style
			if spec.StyleFunc != nil {
				out = spec.StyleFunc()
			}
			out.Background = bg
			out.BorderColor = border
			if spec.Hoverable {
				out.Hover = &nsgocore.Style{Background: colors.Hover()}
			}
			return out
		},
		Children: spec.Children,
	}
}

// HairlineDivider renders a 1pt horizontal separator using the theme border color.
func HairlineDivider(cx *nsgocore.Scope, margin nsgocore.Edges) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	return nsgocore.View{
		Style:     nsgocore.Style{Height: nsgocore.Pt(1), Margin: margin},
		StyleFunc: nsui.Filled(colors.Border),
	}
}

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

// Dialog builds a modal dialog.
func Dialog(cx *nsgocore.Scope, glass func() bool, spec DialogSpec) nsui.Dialog {
	return nsui.Dialog{
		TestID:       spec.TestID,
		Title:        spec.Title,
		Open:         spec.Open,
		OnOpenChange: spec.OnOpenChange,
		OnConfirm:    spec.OnConfirm,
		StyleFunc: func() nsgocore.Style {
			if glass != nil && glass() {
				return GlassPopoverStyle(cx, 16)
			}
			return nsgocore.Style{}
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

// AlertDialog builds an nsui.AlertDialog.
func AlertDialog(spec AlertDialogSpec) nsui.AlertDialog {
	return nsui.AlertDialog{
		TestID:          spec.TestID,
		Title:           spec.Title,
		DescriptionFunc: spec.DescriptionFunc,
		Open:            spec.Open,
		OnOpenChange:    spec.OnOpenChange,
		Actions:         spec.Actions,
	}
}

// PopoverSpec configures a popover with optional Liquid Glass chrome.
type PopoverSpec struct {
	TestID       string
	Open         func() bool
	OnOpenChange func(bool, base.Reason)
	Trigger      nsui.Button
	Width        nsgocore.Points
	Gap          nsgocore.Points
	Children     []nsgocore.Node
}

// Popover builds an nsui.Popover.
func Popover(cx *nsgocore.Scope, glass func() bool, spec PopoverSpec) nsui.Popover {
	var popStyle nsgocore.Style
	if glass != nil && glass() {
		popStyle = GlassPopoverStyle(cx, 14)
	}
	content := spec.Children
	if spec.Width > 0 || spec.Gap > 0 {
		st := nsgocore.Style{Gap: spec.Gap}
		if spec.Width > 0 {
			st.Width = nsgocore.Pt(spec.Width)
		}
		content = []nsgocore.Node{
			nsgocore.View{Style: st, Children: spec.Children},
		}
	}
	return nsui.Popover{
		TestID:       spec.TestID,
		Open:         spec.Open,
		OnOpenChange: spec.OnOpenChange,
		Style:        popStyle,
		Trigger:      spec.Trigger,
		Children:     content,
	}
}

// FolderPickerOption represents one selectable folder entry inside FolderPickerPopover.
type FolderPickerOption struct {
	ID   string
	Name string
}

// FolderPickerSpec configures a folder picker popover.
type FolderPickerSpec struct {
	TestID        string
	TriggerTestID string
	TriggerText   string
	TriggerSize   nsui.Size
	Open          *nsgocore.Signal[bool]
	Options       []FolderPickerOption
	OnSelect      func(folderID string)
}

// FolderPickerPopover renders the reusable "Add to folder" dropdown popover.
func FolderPickerPopover(cx *nsgocore.Scope, glass func() bool, spec FolderPickerSpec) nsgocore.Node {
	if len(spec.Options) == 0 {
		return nil
	}
	rows := make([]nsgocore.Node, 0, len(spec.Options))
	for _, opt := range spec.Options {
		o := opt
		rows = append(rows, Button(ButtonSpec{
			Text:       o.Name,
			Icon:       icons.Folder,
			Variant:    nsui.ButtonGhost,
			Size:       nsui.SizeSmall,
			FullWidth:  true,
			AlignStart: true,
			OnPress: func() {
				spec.Open.Set(false)
				spec.OnSelect(o.ID)
			},
		}))
	}
	return Popover(cx, glass, PopoverSpec{
		TestID:       spec.TestID,
		Open:         spec.Open.Get,
		OnOpenChange: func(v bool, _ base.Reason) { spec.Open.Set(v) },
		Trigger: Button(ButtonSpec{
			TestID:     spec.TriggerTestID,
			Text:       spec.TriggerText,
			Icon:       icons.FolderPlus,
			Variant:    nsui.ButtonOutline,
			Size:       spec.TriggerSize,
			FullWidth:  true,
			AlignStart: true,
		}),
		Width:    210,
		Gap:      4,
		Children: rows,
	})
}
