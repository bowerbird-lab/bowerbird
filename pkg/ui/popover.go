package ui

import (
	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"github.com/owocc/bowerbird/shared/icons"
)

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

// Popover builds an nsui.Popover with mobile viewport width capping.
func Popover(cx *nsgocore.Scope, glass func() bool, spec PopoverSpec) nsui.Popover {
	var popStyle nsgocore.Style
	if glass != nil && glass() {
		popStyle = GlassPopoverStyle(cx, 14)
	}
	if IsMobileScope(cx) {
		popStyle.MaxWidth = nsgocore.Pct(90)
	}
	content := spec.Children
	if spec.Width > 0 || spec.Gap > 0 {
		st := nsgocore.Style{Gap: spec.Gap}
		if spec.Width > 0 {
			st.Width = nsgocore.Pt(spec.Width)
		}
		if IsMobileScope(cx) {
			st.MaxWidth = nsgocore.Pct(100)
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

// FolderPickerPopover renders the reusable "Add to folder" dropdown popover,
// scaling row touch targets up on mobile.
func FolderPickerPopover(cx *nsgocore.Scope, glass func() bool, spec FolderPickerSpec) nsgocore.Node {
	if len(spec.Options) == 0 {
		return nil
	}
	mobile := IsMobileScope(cx)
	rowSize := nsui.SizeSmall
	if mobile {
		rowSize = nsui.SizeDefault
	}
	rows := make([]nsgocore.Node, 0, len(spec.Options))
	for _, opt := range spec.Options {
		o := opt
		rows = append(rows, Button(ButtonSpec{
			Text:       o.Name,
			Icon:       icons.Folder,
			Variant:    nsui.ButtonGhost,
			Size:       rowSize,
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
		Width:    AdaptivePoints(cx, 210, 240),
		Gap:      AdaptivePoints(cx, 4, 6),
		Children: rows,
	})
}
