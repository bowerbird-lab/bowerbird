package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
)

// HeaderSlot represents the replaceable content and trailing actions of the
// main workspace header. The layout frame preserves base chrome controls
// (such as sidebar and inspector toggles) around this slot.
type HeaderSlot struct {
	Content []nsgocore.Node
	Actions []nsgocore.Node
}

// HeaderSpec configures how the main workspace header is composed from base
// toggle controls and a replaceable header slot.
type HeaderSpec struct {
	ToggleLabel       string
	OnToggleSidebar   func()
	RightLabel        string
	HasRightPanel     bool
	OnToggleInspector func()
	Slot              HeaderSlot
}

// ComposeHeader combines the base sidebar/inspector toggles with the
// replaceable HeaderSlot, returning the Header and Actions slices expected by
// ui.SidebarShell.
func ComposeHeader(spec HeaderSpec) (header []nsgocore.Node, actions []nsgocore.Node) {
	header = make([]nsgocore.Node, 0, 1+len(spec.Slot.Content))
	if spec.OnToggleSidebar != nil {
		header = append(header, SidebarToggle(spec.ToggleLabel, spec.OnToggleSidebar))
	}
	header = append(header, spec.Slot.Content...)

	actions = make([]nsgocore.Node, 0, len(spec.Slot.Actions)+1)
	actions = append(actions, spec.Slot.Actions...)
	if spec.HasRightPanel {
		actions = append(actions, InspectorToggle(spec.RightLabel, spec.OnToggleInspector))
	}
	return header, actions
}
