package layout

import (
	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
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

// SidebarToggle returns the base left-side toggle button for collapsing or
// expanding the navigation sidebar.
func SidebarToggle(label string, onPress func()) nsgocore.Node {
	return ui.IconButton{
		TestID:   "sidebar-toggle",
		Icon:     icons.SidebarOutline,
		Label:    label,
		Size:     32,
		IconSize: 16.25,
		OnPress:  onPress,
	}
}

// InspectorToggle returns the base right-side toggle button for expanding or
// collapsing the inspector/detail panel.
func InspectorToggle(label string, onPress func()) nsgocore.Node {
	return ui.IconButton{
		TestID:   "inspector-toggle",
		Icon:     icons.PanelRight,
		Label:    label,
		Size:     32,
		IconSize: 16.25,
		OnPress:  onPress,
	}
}

// ComposeHeader combines the base sidebar/inspector toggles with the
// replaceable HeaderSlot, returning the Header and Actions slices expected by
// ui.SidebarShell.
func ComposeHeader(spec HeaderSpec) (header []nsgocore.Node, actions []nsgocore.Node) {
	header = make([]nsgocore.Node, 0, 1+len(spec.Slot.Content))
	header = append(header, SidebarToggle(spec.ToggleLabel, spec.OnToggleSidebar))
	header = append(header, spec.Slot.Content...)

	actions = make([]nsgocore.Node, 0, len(spec.Slot.Actions)+1)
	actions = append(actions, spec.Slot.Actions...)
	if spec.HasRightPanel {
		actions = append(actions, InspectorToggle(spec.RightLabel, spec.OnToggleInspector))
	}
	return header, actions
}
