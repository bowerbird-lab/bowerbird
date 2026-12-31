package ui

import (
	"time"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	sharedtheme "github.com/owocc/bowerbird/shared/theme"
)

func SidebarChrome(cx *nsgocore.Scope) nsgocore.Color {
	if desktop.ShowsMaterial(cx) {
		return 0
	}
	return sharedtheme.RoleColor(cx, "sidebar")
}

const PanelSlideDuration = 220 * time.Millisecond

const PanelHeaderHeight nsgocore.Points = 44

const FloatingPanelMargin nsgocore.Points = 8

type ShellLayout string

const (
	ShellLayoutPlain  ShellLayout = "plain"
	ShellLayoutInset  ShellLayout = "inset"
	ShellLayoutFramed ShellLayout = "framed"
)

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

type FrameSpec struct {
	TestID               string
	InsetUI              bool
	ShellLayout          ShellLayout
	IsMobile             bool
	Rail                 []nsgocore.Node
	Sidebar              []nsgocore.Node
	SidebarFooter        []nsgocore.Node
	Header               HeaderSlot
	Content              []nsgocore.Node
	Right                []nsgocore.Node
	BottomBar            []nsgocore.Node
	BottomBarBare        func() bool
	ShowBottomBar        func() bool
	HideHeader           func() bool
	HideInspectorHeader  func() bool
	HideSidebarToggle    func() bool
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
	FloatingPanels       func() bool
	Glass                func() bool
	MotionMode           func() MotionMode
	ReducedMotion        func() bool
}

func WorkspaceFrame(cx *nsgocore.Scope, spec FrameSpec) nsgocore.Node {
	if spec.IsMobile {
		return renderMobileWorkspaceFrame(cx, spec)
	}
	return renderDesktopWorkspaceFrame(cx, spec)
}

func SlideReveal(cx *nsgocore.Scope, open func() bool, motion func() MotionMode, reducedMotion func() bool) (*nsgocore.Signal[bool], func() nsgocore.Points) {
	return slideReveal(cx, open, motion, reducedMotion)
}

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
