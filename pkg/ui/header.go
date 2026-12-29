package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
)

type HeaderSlot struct {
	Content []nsgocore.Node
	Actions []nsgocore.Node
}

type HeaderSpec struct {
	ToggleLabel       string
	HideSidebarToggle func() bool
	OnToggleSidebar   func()
	RightLabel        string
	HasRightPanel     bool
	OnToggleInspector func()
	Slot              HeaderSlot
}

func ComposeHeader(spec HeaderSpec) (header []nsgocore.Node, actions []nsgocore.Node) {
	header = make([]nsgocore.Node, 0, 1+len(spec.Slot.Content))
	if spec.OnToggleSidebar != nil {
		if spec.HideSidebarToggle != nil {
			header = append(header, nsgocore.Show{
				When: func() bool { return !spec.HideSidebarToggle() },
				Then: func(*nsgocore.Scope) nsgocore.Node {
					return SidebarToggle(spec.ToggleLabel, spec.OnToggleSidebar)
				},
			})
		} else {
			header = append(header, SidebarToggle(spec.ToggleLabel, spec.OnToggleSidebar))
		}
	}
	header = append(header, spec.Slot.Content...)

	actions = make([]nsgocore.Node, 0, len(spec.Slot.Actions)+1)
	actions = append(actions, spec.Slot.Actions...)
	if spec.HasRightPanel {
		actions = append(actions, InspectorToggle(spec.RightLabel, spec.OnToggleInspector))
	}
	return header, actions
}
