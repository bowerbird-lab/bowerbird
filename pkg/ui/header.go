package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
)

type HeaderSlot struct {
	Leading []nsgocore.Node
	Content []nsgocore.Node
	Actions []nsgocore.Node
}

type HeaderSpec struct {
	Scope             *nsgocore.Scope
	Glass             func() bool
	ToggleLabel       string
	HideSidebarToggle func() bool
	OnToggleSidebar   func()
	RightLabel        string
	HasRightPanel     bool
	OnToggleInspector func()
	Slot              HeaderSlot
}

func ComposeHeader(spec HeaderSpec) (header []nsgocore.Node, actions []nsgocore.Node) {
	leading := make([]nsgocore.Node, 0, 1+len(spec.Slot.Leading))
	if spec.OnToggleSidebar != nil {
		if spec.HideSidebarToggle != nil {
			leading = append(leading, nsgocore.Show{
				When: func() bool { return !spec.HideSidebarToggle() },
				Then: func(*nsgocore.Scope) nsgocore.Node {
					return SidebarToggleFor(spec.ToggleLabel, spec.Glass, spec.OnToggleSidebar)
				},
			})
		} else {
			leading = append(leading, SidebarToggleFor(spec.ToggleLabel, spec.Glass, spec.OnToggleSidebar))
		}
	}
	leading = append(leading, spec.Slot.Leading...)

	header = make([]nsgocore.Node, 0, 1+len(spec.Slot.Content))
	if len(leading) > 0 {
		if spec.Glass != nil && spec.Scope != nil {
			header = append(header, GlassCapsuleGroup(spec.Scope, spec.Glass, "header-leading-group", 2, nsgocore.All(3), leading...))
		} else {
			header = append(header, leading...)
		}
	}
	header = append(header, spec.Slot.Content...)

	actionItems := make([]nsgocore.Node, 0, len(spec.Slot.Actions)+1)
	actionItems = append(actionItems, spec.Slot.Actions...)
	if spec.HasRightPanel {
		actionItems = append(actionItems, InspectorToggleFor(spec.RightLabel, spec.Glass, spec.OnToggleInspector))
	}
	if len(actionItems) > 0 {
		if spec.Glass != nil && spec.Scope != nil {
			actions = []nsgocore.Node{GlassCapsuleGroup(spec.Scope, spec.Glass, "header-actions-group", 2, nsgocore.All(3), actionItems...)}
		} else {
			actions = actionItems
		}
	}
	return header, actions
}
