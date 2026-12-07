package layout

import (
	"runtime"
	"time"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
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

// FrameSpec configures the main three-pane desktop/mobile workspace shell.
type FrameSpec struct {
	TestID               string
	InsetUI              bool
	Sidebar              []nsgocore.Node
	SidebarFooter        []nsgocore.Node
	Header               HeaderSlot
	Content              []nsgocore.Node
	Right                []nsgocore.Node
	IsMobile             bool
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
}

// WorkspaceFrame builds the main three-pane workspace shell with a replaceable
// header slot and preserved base sidebar/inspector toggles.
func WorkspaceFrame(cx *nsgocore.Scope, spec FrameSpec) nsgocore.Node {
	variant := ui.SidebarShellPlain
	if spec.InsetUI {
		variant = ui.SidebarShellInset
	}

	header, actions := ComposeHeader(HeaderSpec{
		ToggleLabel:       spec.ToggleLabel,
		OnToggleSidebar:   spec.OnToggleSidebar,
		RightLabel:        spec.RightLabel,
		HasRightPanel:     len(spec.Right) > 0,
		OnToggleInspector: spec.OnToggleInspector,
		Slot:              spec.Header,
	})

	var shell nsgocore.Node = CompactSidebarShell{
		Shell: ui.SidebarShell{
			TestID:        spec.TestID,
			Variant:       variant,
			Sidebar:       spec.Sidebar,
			SidebarFooter: spec.SidebarFooter,
			Header:        header,
			Actions:       actions,
			Content:       spec.Content,
			Open:          spec.SidebarOpen,
			Width:         spec.SidebarWidth,
			OnWidthChange: spec.OnSidebarWidthChange,
			DefaultWidth:  spec.DefaultSidebarWidth,
			MinWidth:      spec.MinSidebarWidth,
			MaxWidth:      spec.MaxSidebarWidth,
			ChromeStyle: func() nsgocore.Style {
				return nsgocore.Style{Background: SidebarChrome(cx)}
			},
		},
	}

	if len(spec.Right) == 0 {
		return shell
	}

	if spec.IsMobile {
		return renderMobileInspectorOverlay(cx, shell, spec)
	}

	return nsgocore.View{
		Style: ui.FillRest.Merge(nsgocore.Style{Direction: nsgocore.Row}),
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{Background: SidebarChrome(cx)}
		},
		Children: []nsgocore.Node{
			nsgocore.View{Style: ui.FillRest, Children: []nsgocore.Node{shell}},
			nsgocore.Func(func(cx *nsgocore.Scope) nsgocore.Node {
				return renderDesktopInspectorSlot(cx, spec)
			}),
		},
	}
}

func renderMobileInspectorOverlay(cx *nsgocore.Scope, shell nsgocore.Node, spec FrameSpec) nsgocore.Node {
	return nsgocore.View{
		Style: ui.FillRest,
		Children: []nsgocore.Node{
			shell,
			nsgocore.Show{
				When: spec.InspectorOpen,
				Then: func(cx *nsgocore.Scope) nsgocore.Node {
					colors := ui.ColorsOf(cx)
					safe := nsgocore.Insets(cx)
					return nsgocore.View{
						Style: nsgocore.Style{
							Position: nsgocore.Absolute,
							Top:      nsgocore.Pt(0),
							Left:     nsgocore.Pt(0),
							Right:    nsgocore.Pt(0),
							Bottom:   nsgocore.Pt(0),
							ZIndex:   30,
						},
						Children: []nsgocore.Node{
							nsgocore.View{
								TestID:  "mobile-inspector-backdrop",
								Style:   ui.FillRest.Merge(nsgocore.Style{Background: nsgocore.RGBA(0x000000, 0.35)}),
								OnPress: func(nsgocore.PressEvent) { spec.OnToggleInspector() },
							},
							nsgocore.View{
								TestID: "mobile-inspector-overlay",
								Style: nsgocore.Style{
									Position:   nsgocore.Absolute,
									Top:        nsgocore.Pt(0),
									Right:      nsgocore.Pt(0),
									Bottom:     nsgocore.Pt(0),
									Width:      nsgocore.Pct(85),
									Padding:    nsgocore.Edges{Top: safe.Top, Bottom: safe.Bottom},
									Background: colors.Surface(),
								},
								Children: spec.Right,
							},
						},
					}
				},
			},
		},
	}
}

func renderDesktopInspectorSlot(cx *nsgocore.Scope, spec FrameSpec) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	open := spec.InspectorOpen
	closed := func() bool { return !open() }
	shown, reveal := slideReveal(cx, open)

	resizeHandle := nsgocore.View{
		TestID: "right-resize",
		Style: nsgocore.Style{
			Position: nsgocore.Absolute,
			Top:      nsgocore.Pt(0),
			Bottom:   nsgocore.Pt(0),
			Left:     nsgocore.Pt(0),
			Width:    nsgocore.Pt(4),
			ZIndex:   2,
		},
		Children: []nsgocore.Node{
			nsgocore.Show{
				When: func() bool { return !spec.InsetUI },
				Then: func(cx *nsgocore.Scope) nsgocore.Node {
					return nsgocore.View{
						Style: nsgocore.Style{
							Width:  nsgocore.Pt(1),
							Height: nsgocore.Pct(100),
						},
						StyleFunc: func() nsgocore.Style {
							return nsgocore.Style{Background: colors.Border()}
						},
					}
				},
			},
		},
		OnPan: func(ev nsgocore.PanEvent) {
			if spec.OnInspectorWidthDrag != nil {
				spec.OnInspectorWidthDrag(float64(ev.Translation.X), ev.Phase)
			}
		},
	}

	headerSpacer := nsgocore.View{
		TestID:  "right-header",
		Desktop: nsgocore.DesktopViewProps{WindowDrag: nsgocore.WindowDragOn},
		StyleFunc: func() nsgocore.Style {
			safe := nsgocore.Insets(cx)
			return nsgocore.Style{
				FlexShrink: nsgocore.NoShrink,
				Height:     nsgocore.Pt(ui.ShellHeaderHeight(cx) + safe.Top),
			}
		},
	}

	panel := nsgocore.View{
		TestID:   "right-panel",
		Disabled: closed,
		StyleFunc: func() nsgocore.Style {
			st := nsgocore.Style{
				Width:      nsgocore.Pt(spec.InspectorWidth()),
				FlexShrink: nsgocore.NoShrink,
				Height:     nsgocore.Pct(100),
				MinHeight:  nsgocore.Pt(0),
				Color:      colors.Text(),
			}
			if !shown.Get() {
				st.Visibility = nsgocore.VisibilityHidden
			}
			return st
		},
		Children: []nsgocore.Node{
			resizeHandle,
			headerSpacer,
			nsgocore.View{Style: ui.FillRest, Children: spec.Right},
		},
	}

	return nsgocore.View{
		TestID: "right-slot",
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Width:      nsgocore.Pt(spec.InspectorWidth() * reveal()),
				FlexShrink: nsgocore.NoShrink,
				Height:     nsgocore.Pct(100),
				Overflow:   nsgocore.Hidden,
			}
		},
		Children: []nsgocore.Node{panel},
	}
}

// slideReveal animates a 0..1 reveal factor and visibility signal for sliding
// panels, matching ui.SidebarShell's slideFrames behavior.
func slideReveal(cx *nsgocore.Scope, open func() bool) (*nsgocore.Signal[bool], func() nsgocore.Points) {
	env := cx.Env()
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
			if env.ReduceMotion() {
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

// CurrentGOOS is overridden in tests to verify platform-specific sidebar header stripping.
var CurrentGOOS = runtime.GOOS

func shouldOmitSidebarHeader() bool {
	return CurrentGOOS == "linux" || CurrentGOOS == "windows"
}

// CompactSidebarShell wraps ui.SidebarShell and omits the empty top
// sidebar-header spacer on Linux and Windows where no traffic lights occupy
// the top-left corner of the sidebar.
type CompactSidebarShell struct {
	Shell ui.SidebarShell
}

func (s CompactSidebarShell) Render(cx *nsgocore.Scope) nsgocore.Node {
	node := s.Shell.Render(cx)
	if !shouldOmitSidebarHeader() {
		return node
	}
	stripped, _ := stripSidebarHeader(node)
	return stripped
}

func stripSidebarHeader(node nsgocore.Node) (nsgocore.Node, bool) {
	v, ok := node.(nsgocore.View)
	if !ok {
		return node, false
	}
	if v.TestID == "sidebar-panel" {
		filtered := make([]nsgocore.Node, 0, len(v.Children))
		removed := false
		for _, ch := range v.Children {
			if cv, ok := ch.(nsgocore.View); ok && cv.TestID == "sidebar-header" {
				removed = true
				continue
			}
			filtered = append(filtered, ch)
		}
		if removed {
			v.Children = filtered
		}
		return v, removed
	}
	for i, ch := range v.Children {
		cv, ok := ch.(nsgocore.View)
		if !ok || cv.TestID == "content" || cv.TestID == "right-panel" || cv.TestID == "backdrop" || cv.TestID == "sidebar-resize" {
			continue
		}
		if updated, removed := stripSidebarHeader(ch); removed {
			children := make([]nsgocore.Node, len(v.Children))
			copy(children, v.Children)
			children[i] = updated
			v.Children = children
			return v, true
		}
	}
	return v, false
}
