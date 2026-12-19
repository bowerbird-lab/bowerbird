package ui

import (
	"time"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	sharedtheme "github.com/owocc/bowerbird/shared/theme"
)

// SidebarChrome returns the sidebar/window chrome background colour: transparent
// while a window material shows through it, or the theme's "sidebar" colour
// when opaque.
func SidebarChrome(cx *nsgocore.Scope) nsgocore.Color {
	if desktop.ShowsMaterial(cx) {
		return 0
	}
	return sharedtheme.RoleColor(cx, "sidebar")
}

// PanelSlideDuration matches ui.SidebarShell's sidebarSlide transition duration.
const PanelSlideDuration = 220 * time.Millisecond

// ShellLayout selects the desktop window chrome and container framing mode.
type ShellLayout string

const (
	// ShellLayoutPlain renders flat edge-to-edge panes separated by hairlines.
	ShellLayoutPlain ShellLayout = "plain"
	// ShellLayoutInset embeds the main content in a rounded inset card on the chrome.
	ShellLayoutInset ShellLayout = "inset"
	// ShellLayoutFramed wraps all panes inside a single unified rounded sheet
	// surrounded by an outer chrome bar and slim rail frame.
	ShellLayoutFramed ShellLayout = "framed"
)

// ResolveShellLayout returns specLayout if non-empty, otherwise falls back to
// insetUI for backward compatibility.
func ResolveShellLayout(layout ShellLayout, insetUI bool) ShellLayout {
	switch layout {
	case ShellLayoutPlain, ShellLayoutInset, ShellLayoutFramed:
		return layout
	default:
		if insetUI {
			return ShellLayoutInset
		}
		return ShellLayoutPlain
	}
}

// FrameSpec configures the main three-pane desktop/mobile workspace shell.
type FrameSpec struct {
	TestID               string
	InsetUI              bool
	ShellLayout          ShellLayout
	IsMobile             bool
	Sidebar              []nsgocore.Node
	SidebarFooter        []nsgocore.Node
	Header               HeaderSlot
	Content              []nsgocore.Node
	Right                []nsgocore.Node
	BottomBar            []nsgocore.Node
	ShowBottomBar        func() bool
	SidebarOpen          func() bool
	OnToggleSidebar      func()
	SidebarWidth         func() nsgocore.Points
	OnSidebarWidthChange func(nsgocore.Points)
	DefaultSidebarWidth  nsgocore.Points
	MinSidebarWidth      nsgocore.Points
	MaxSidebarWidth      nsgocore.Points
	InspectorOpen        func() bool
	OnToggleInspector    func()
	InspectorWidth       func() nsgocore.Points
	OnInspectorWidthDrag func(deltaX float64, phase nsgocore.GesturePhase)
	ToggleLabel          string
	RightLabel           string
	MotionMode           func() MotionMode
	ReducedMotion        func() bool
}

// WorkspaceFrame builds the main workspace shell, loading the dedicated mobile
// swipe-drawer shell on mobile and the three-pane shell on desktop.
func WorkspaceFrame(cx *nsgocore.Scope, spec FrameSpec) nsgocore.Node {
	if spec.IsMobile {
		return renderMobileWorkspaceFrame(cx, spec)
	}
	return renderDesktopWorkspaceFrame(cx, spec)
}

// slideReveal animates a 0..1 reveal factor and visibility signal for sliding
// panels, matching ui.SidebarShell's slideFrames behavior while respecting app
// and system motion preferences.
func slideReveal(cx *nsgocore.Scope, open func() bool, motion func() MotionMode, reducedMotion func() bool) (*nsgocore.Signal[bool], func() nsgocore.Points) {
	was := nsgocore.Untracked(cx, open)
	shown := nsgocore.NewSignal(cx, was)
	var at nsgocore.Points
	if was {
		at = 1
	}
	reveal := nsgocore.NewSignal(cx, at)
	var stop func()
	cx.Effect(func() {
		o := open()
		if o == was {
			return
		}
		was = o
		cx.Untrack(func() {
			if stop != nil {
				stop()
				stop = nil
			}
			var to nsgocore.Points
			if o {
				to = 1
				shown.Set(true)
			}
			from := reveal.Get()
			if ResolveReducedMotion(cx, motion, reducedMotion) {
				reveal.Set(to)
				shown.Set(o)
				return
			}
			stop = cx.Animate(PanelSlideDuration, nsgocore.EaseInOut, func(p float64) {
				reveal.Set(from + (to-from)*nsgocore.Points(p))
				if p == 1 && !o {
					shown.Set(false)
				}
			})
		})
	})
	return shown, reveal.Get
}
