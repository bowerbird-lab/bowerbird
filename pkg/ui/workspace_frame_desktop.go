package ui

import (
	"runtime"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

const windowShellInset nsgocore.Points = 5

// windowControlsStart returns the leading X coordinate where header controls
// should begin to stay comfortably clear of the macOS traffic lights, without
// calling SetWindowControls (which would disturb the host window titlebar).
func windowControlsStart(cx *nsgocore.Scope) nsgocore.Points {
	left := desktop.TitleBar(cx).Left
	end := left + nsgocore.Insets(cx).Left
	if left > 0 {
		return end + 10
	}
	if !shouldOmitSidebarHeader() {
		return end + 92
	}
	return end + 12
}

type DesktopShellSpec struct {
	TestID               string
	InsetUI              bool
	ShellLayout          ShellLayout
	Rail                 []nsgocore.Node
	Sidebar              []nsgocore.Node
	SidebarActions       []nsgocore.Node
	SidebarFooter        []nsgocore.Node
	Header               HeaderSlot
	Content              []nsgocore.Node
	Right                []nsgocore.Node
	SidebarOpen          func() bool
	HideSidebarToggle    func() bool
	OnToggleSidebar      func()
	SidebarWidth         func() nsgocore.Points
	OnSidebarWidthChange func(nsgocore.Points)
	DefaultSidebarWidth  nsgocore.Points
	MinSidebarWidth      nsgocore.Points
	MaxSidebarWidth      nsgocore.Points
	FixedSidebar         bool
	ToggleLabel          string
	RightLabel           string
	InspectorOpen        func() bool
	OnToggleInspector    func()
	InspectorWidth       func() nsgocore.Points
	OnInspectorWidthDrag func(deltaX float64, phase nsgocore.GesturePhase)
	FloatingPanels       func() bool
	Glass                func() bool
	MotionMode           func() MotionMode
	ReducedMotion        func() bool
}

func floatingPanelBackground(cx *nsgocore.Scope, colors ui.Colors) nsgocore.Color {
	if bg := SidebarChrome(cx); bg != 0 {
		return bg
	}
	return colors.Surface()
}

func floatingPanelShadow(_ *nsgocore.Scope) []nsgocore.BoxShadow {
	return nil
}

func DesktopWindowLayout(cx *nsgocore.Scope, spec DesktopShellSpec) nsgocore.Node {
	layout := ResolveShellLayout(spec.ShellLayout, spec.InsetUI)
	spec.ShellLayout = layout
	spec.InsetUI = layout == ShellLayoutInset

	if len(spec.Rail) > 0 {
		return renderDesktopShellWithRail(cx, spec)
	}

	if layout == ShellLayoutFramed {
		return renderFramedDesktopLayout(cx, spec)
	}

	variant := ui.SidebarShellPlain
	if spec.InsetUI {
		variant = ui.SidebarShellInset
	}

	header, actions := ComposeHeader(HeaderSpec{
		Scope:             cx,
		Glass:             spec.Glass,
		ToggleLabel:       spec.ToggleLabel,
		HideSidebarToggle: spec.HideSidebarToggle,
		OnToggleSidebar:   spec.OnToggleSidebar,
		RightLabel:        spec.RightLabel,
		HasRightPanel:     len(spec.Right) > 0,
		OnToggleInspector: spec.OnToggleInspector,
		Slot:              spec.Header,
	})

	const shellInset = windowShellInset
	var leftReveal, rightReveal func() nsgocore.Points
	var leftShown, rightShown *nsgocore.Signal[bool]
	var insetReveal func() nsgocore.Points
	sidebarOpen := spec.SidebarOpen
	if sidebarOpen == nil {
		sidebarOpen = func() bool { return true }
	}
	if len(spec.Right) > 0 {
		inspectorOpen := spec.InspectorOpen
		if inspectorOpen == nil {
			inspectorOpen = func() bool { return false }
		}
		leftShown, leftReveal = slideReveal(cx, sidebarOpen, spec.MotionMode, spec.ReducedMotion)
		rightShown, rightReveal = slideReveal(cx, inspectorOpen, spec.MotionMode, spec.ReducedMotion)
		insetReveal = func() nsgocore.Points {
			return max(leftReveal(), rightReveal())
		}
	} else if spec.MotionMode != nil || spec.ReducedMotion != nil {
		leftShown, leftReveal = slideReveal(cx, sidebarOpen, spec.MotionMode, spec.ReducedMotion)
		if spec.InsetUI {
			insetReveal = leftReveal
		}
	}

	var shell nsgocore.Node = CompactSidebarShell{
		Shell: ui.SidebarShell{
			TestID:         spec.TestID,
			Variant:        variant,
			Sidebar:        spec.Sidebar,
			SidebarActions: spec.SidebarActions,
			SidebarFooter:  spec.SidebarFooter,
			Header:         header,
			Actions:        actions,
			Content:        spec.Content,
			Open:           spec.SidebarOpen,
			Width:          spec.SidebarWidth,
			OnWidthChange:  spec.OnSidebarWidthChange,
			DefaultWidth:   spec.DefaultSidebarWidth,
			MinWidth:       spec.MinSidebarWidth,
			MaxWidth:       spec.MaxSidebarWidth,
			Fixed:          spec.FixedSidebar,
			ChromeStyle: func() nsgocore.Style {
				return nsgocore.Style{Background: SidebarChrome(cx)}
			},
		},
		InsetReveal:   insetReveal,
		LeftReveal:    leftReveal,
		LeftShown:     leftShown,
		MotionMode:    spec.MotionMode,
		ReducedMotion: spec.ReducedMotion,
	}

	if len(spec.Right) == 0 {
		return shell
	}

	rightMargin := func() nsgocore.Points {
		if !spec.InsetUI {
			return 0
		}
		return shellInset * rightReveal()
	}

	shellWrap := nsgocore.View{
		TestID: "desktop-shell-wrap",
		Style:  ui.FillRest,
		StyleFunc: func() nsgocore.Style {
			if !spec.InsetUI {
				return nsgocore.Style{}
			}
			extra := max(rightMargin()-shellInset*leftReveal(), 0)
			return nsgocore.Style{Padding: nsgocore.All(extra)}
		},
		Children: []nsgocore.Node{shell},
	}

	return nsgocore.View{
		Style: ui.FillRest.Merge(nsgocore.Style{Direction: nsgocore.Row}),
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{Background: SidebarChrome(cx)}
		},
		Children: []nsgocore.Node{
			shellWrap,
			nsgocore.Func(func(cx *nsgocore.Scope) nsgocore.Node {
				return renderDesktopInspectorSlot(cx, spec, rightShown, rightReveal, rightMargin)
			}),
		},
	}
}

func renderDesktopWorkspaceFrame(cx *nsgocore.Scope, spec FrameSpec) nsgocore.Node {
	return DesktopWindowLayout(cx, DesktopShellSpec{
		TestID:               spec.TestID,
		InsetUI:              spec.InsetUI,
		ShellLayout:          spec.ShellLayout,
		Rail:                 spec.Rail,
		Sidebar:              spec.Sidebar,
		SidebarFooter:        spec.SidebarFooter,
		Header:               spec.Header,
		Content:              spec.Content,
		Right:                spec.Right,
		SidebarOpen:          spec.SidebarOpen,
		HideSidebarToggle:    spec.HideSidebarToggle,
		OnToggleSidebar:      spec.OnToggleSidebar,
		SidebarWidth:         spec.SidebarWidth,
		OnSidebarWidthChange: spec.OnSidebarWidthChange,
		DefaultSidebarWidth:  spec.DefaultSidebarWidth,
		MinSidebarWidth:      spec.MinSidebarWidth,
		MaxSidebarWidth:      spec.MaxSidebarWidth,
		ToggleLabel:          spec.ToggleLabel,
		RightLabel:           spec.RightLabel,
		InspectorOpen:        spec.InspectorOpen,
		OnToggleInspector:    spec.OnToggleInspector,
		InspectorWidth:       spec.InspectorWidth,
		OnInspectorWidthDrag: spec.OnInspectorWidthDrag,
		FloatingPanels:       spec.FloatingPanels,
		Glass:                spec.Glass,
		MotionMode:           spec.MotionMode,
		ReducedMotion:        spec.ReducedMotion,
	})
}

func renderDesktopShellWithRail(cx *nsgocore.Scope, spec DesktopShellSpec) nsgocore.Node {
	if desktop.IsAvailable(cx) {
		desktop.SetTitleBar(cx, desktop.TitleBarHidden, ui.HeaderHeight)
	}
	colors := ui.ColorsOf(cx)
	header, actions := ComposeHeader(HeaderSpec{
		Scope:             cx,
		Glass:             spec.Glass,
		ToggleLabel:       spec.ToggleLabel,
		HideSidebarToggle: spec.HideSidebarToggle,
		OnToggleSidebar:   spec.OnToggleSidebar,
		RightLabel:        spec.RightLabel,
		HasRightPanel:     len(spec.Right) > 0,
		OnToggleInspector: spec.OnToggleInspector,
		Slot:              spec.Header,
	})

	sidebarOpen := spec.SidebarOpen
	if sidebarOpen == nil {
		sidebarOpen = func() bool { return true }
	}
	leftShown, leftReveal := slideReveal(cx, sidebarOpen, spec.MotionMode, spec.ReducedMotion)

	sidebarWidth := func() nsgocore.Points {
		if spec.SidebarWidth != nil {
			return spec.SidebarWidth()
		}
		if spec.DefaultSidebarWidth > 0 {
			return spec.DefaultSidebarWidth
		}
		return 240
	}
	minW := spec.MinSidebarWidth
	if minW <= 0 {
		minW = 180
	}
	maxW := spec.MaxSidebarWidth
	if maxW <= 0 {
		maxW = 360
	}

	const framePad = windowShellInset
	const sheetRadius nsgocore.Points = 12
	const railWidth nsgocore.Points = 48
	floating := func() bool {
		return spec.FloatingPanels != nil && spec.FloatingPanels()
	}

	headerChildren := make([]nsgocore.Node, 0, len(header)+1+len(actions))
	headerChildren = append(headerChildren, header...)
	headerChildren = append(headerChildren, nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}})
	headerChildren = append(headerChildren, actions...)

	topBar := nsgocore.View{
		TestID:  "framed-header",
		Desktop: nsgocore.DesktopViewProps{WindowDrag: nsgocore.WindowDragOn},
		StyleFunc: func() nsgocore.Style {
			safe := nsgocore.Insets(cx)
			rightPad := nsgocore.Points(12) + desktop.TitleBar(cx).Right
			st := nsgocore.Style{
				FlexShrink: nsgocore.NoShrink,
				Direction:  nsgocore.Row,
				AlignItems: nsgocore.AlignCenter,
				Gap:        6,
				Height:     nsgocore.Pt(ui.ShellHeaderHeight(cx) + safe.Top),
				Padding:    nsgocore.Edges{Top: safe.Top, Left: windowControlsStart(cx), Right: rightPad},
			}
			if spec.ShellLayout == ShellLayoutPlain {
				st.Borders = nsgocore.Edges{Bottom: 1}
				st.BorderColors = nsgocore.EdgeColors{Bottom: colors.Border()}
			}
			return st
		},
		Children: headerChildren,
	}

	railPanel := nsgocore.View{
		TestID: "desktop-rail",
		StyleFunc: func() nsgocore.Style {
			st := nsgocore.Style{
				Width:      nsgocore.Pt(railWidth),
				FlexShrink: nsgocore.NoShrink,
				Height:     nsgocore.Pct(100),
				AlignItems: nsgocore.AlignCenter,
				Padding:    nsgocore.Edges{Bottom: 8},
			}
			if spec.ShellLayout == ShellLayoutPlain {
				st.Borders = nsgocore.Edges{Right: 1}
				st.BorderColors = nsgocore.EdgeColors{Right: colors.Border()}
			}
			return st
		},
		Children: spec.Rail,
	}

	sidebarChildren := make([]nsgocore.Node, 0, 2+len(spec.Sidebar)+len(spec.SidebarFooter))
	if len(spec.SidebarActions) > 0 {
		sidebarChildren = append(sidebarChildren, nsgocore.View{
			Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Padding: nsgocore.Edges{Top: 8, Left: 10, Right: 10}},
			Children: spec.SidebarActions,
		})
	}
	sidebarChildren = append(sidebarChildren, nsgocore.View{
		Style:    ui.FillRest,
		Children: spec.Sidebar,
	})
	if len(spec.SidebarFooter) > 0 {
		sidebarChildren = append(sidebarChildren, nsgocore.View{
			Style:    nsgocore.Style{FlexShrink: nsgocore.NoShrink},
			Children: spec.SidebarFooter,
		})
	}

	var sidebarDragStart nsgocore.Points
	sidebarResize := nsgocore.View{
		TestID: "sidebar-resize",
		Style: nsgocore.Style{
			Position: nsgocore.Absolute,
			Top:      nsgocore.Pt(0),
			Bottom:   nsgocore.Pt(0),
			Right:    nsgocore.Pt(0),
			Width:    nsgocore.Pt(4),
			ZIndex:   2,
			Cursor:   nsgocore.CursorColResize,
		},
		OnPan: func(ev nsgocore.PanEvent) {
			if spec.OnSidebarWidthChange == nil || spec.FixedSidebar {
				return
			}
			switch ev.Phase {
			case nsgocore.GestureBegan:
				sidebarDragStart = sidebarWidth()
			case nsgocore.GestureChanged, nsgocore.GestureEnded:
				next := sidebarDragStart + ev.Translation.X
				if next < minW {
					next = minW
				}
				if next > maxW {
					next = maxW
				}
				spec.OnSidebarWidthChange(next)
			}
		},
	}

	sidebarPanel := nsgocore.View{
		TestID:   "sidebar-panel",
		Disabled: func() bool { return floating() && !sidebarOpen() },
		StyleFunc: func() nsgocore.Style {
			st := nsgocore.Style{
				Width:      nsgocore.Pt(sidebarWidth()),
				FlexShrink: nsgocore.NoShrink,
				Height:     nsgocore.Pct(100),
				MinHeight:  nsgocore.Pt(0),
			}
			if floating() {
				st.Background = floatingPanelBackground(cx, colors)
				st.CornerRadius = sheetRadius
				st.BorderWidth = 1
				st.BorderColor = colors.Border()
				st.Overflow = nsgocore.Hidden
			} else {
				if spec.ShellLayout != ShellLayoutInset {
					st.Borders = nsgocore.Edges{Right: 1}
					st.BorderColors = nsgocore.EdgeColors{Right: colors.Border()}
				}
				if spec.ShellLayout == ShellLayoutPlain {
					st.Background = SidebarChrome(cx)
				}
			}
			if !leftShown.Get() {
				st.Visibility = nsgocore.VisibilityHidden
			}
			return st
		},
		Children: append(sidebarChildren, sidebarResize),
	}

	sidebarSlot := nsgocore.View{
		TestID: "sidebar-slot",
		StyleFunc: func() nsgocore.Style {
			w := sidebarWidth()
			rev := leftReveal()
			if floating() {
				pe := nsgocore.PointerEventsAuto
				if !leftShown.Get() {
					pe = nsgocore.PointerEventsNone
				}
				return nsgocore.Style{
					Position:      nsgocore.Absolute,
					Top:           nsgocore.Pt(FloatingPanelMargin),
					Bottom:        nsgocore.Pt(FloatingPanelMargin),
					Left:          nsgocore.Pt(FloatingPanelMargin),
					Width:         nsgocore.Pt(w),
					ZIndex:        10,
					CornerRadius:  sheetRadius,
					Opacity:       nsgocore.Alpha(float32(rev)),
					Transform:     nsgocore.Transform{TranslateX: -(w + FloatingPanelMargin*2) * (1 - rev)},
					Shadows:       floatingPanelShadow(cx),
					PointerEvents: pe,
				}
			}
			return nsgocore.Style{
				Width:      nsgocore.Pt(w * rev),
				FlexShrink: nsgocore.NoShrink,
				Height:     nsgocore.Pct(100),
				Overflow:   nsgocore.Hidden,
			}
		},
		Children: []nsgocore.Node{sidebarPanel},
	}

	contentPane := nsgocore.View{
		TestID: "content",
		StyleFunc: func() nsgocore.Style {
			st := ui.FillRest
			if spec.ShellLayout == ShellLayoutInset {
				st.Background = colors.Background()
				st.CornerRadius = sheetRadius
				st.BorderWidth = 1
				st.BorderColor = colors.Border()
				st.Overflow = nsgocore.Hidden
				st.Shadows = []nsgocore.BoxShadow{
					{Offset: nsgocore.Point{Y: 1}, Blur: 2, Color: ui.Black(0.04)},
				}
			} else if spec.ShellLayout == ShellLayoutPlain {
				st.Background = colors.Background()
			}
			return st
		},
		Children: spec.Content,
	}

	var rightSlot nsgocore.Node
	if len(spec.Right) > 0 {
		inspectorOpen := spec.InspectorOpen
		if inspectorOpen == nil {
			inspectorOpen = func() bool { return false }
		}
		rightShown, rightReveal := slideReveal(cx, inspectorOpen, spec.MotionMode, spec.ReducedMotion)
		closed := func() bool { return !inspectorOpen() }

		resizeHandle := nsgocore.View{
			TestID: "right-resize",
			Style: nsgocore.Style{
				Position: nsgocore.Absolute,
				Top:      nsgocore.Pt(0),
				Bottom:   nsgocore.Pt(0),
				Left:     nsgocore.Pt(0),
				Width:    nsgocore.Pt(4),
				ZIndex:   2,
				Cursor:   nsgocore.CursorColResize,
			},
			Children: []nsgocore.Node{
				nsgocore.Show{
					When: func() bool { return spec.ShellLayout != ShellLayoutInset && !floating() },
					Then: func(*nsgocore.Scope) nsgocore.Node {
						return nsgocore.View{
							Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pct(100)},
							StyleFunc: func() nsgocore.Style { return nsgocore.Style{Background: colors.Border()} },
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

		rightPanel := nsgocore.View{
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
				if floating() {
					st.Background = floatingPanelBackground(cx, colors)
					st.CornerRadius = sheetRadius
					st.BorderWidth = 1
					st.BorderColor = colors.Border()
					st.Overflow = nsgocore.Hidden
				} else if spec.ShellLayout == ShellLayoutPlain {
					st.Background = colors.Background()
				}
				if !rightShown.Get() {
					st.Visibility = nsgocore.VisibilityHidden
				}
				return st
			},
			Children: []nsgocore.Node{
				resizeHandle,
				nsgocore.View{Style: ui.FillRest, Children: spec.Right},
			},
		}

		rightSlot = nsgocore.View{
			TestID: "right-slot",
			StyleFunc: func() nsgocore.Style {
				w := spec.InspectorWidth()
				rev := rightReveal()
				if floating() {
					pe := nsgocore.PointerEventsAuto
					if !rightShown.Get() {
						pe = nsgocore.PointerEventsNone
					}
					return nsgocore.Style{
						Position:      nsgocore.Absolute,
						Top:           nsgocore.Pt(FloatingPanelMargin),
						Bottom:        nsgocore.Pt(FloatingPanelMargin),
						Right:         nsgocore.Pt(FloatingPanelMargin),
						Width:         nsgocore.Pt(w),
						ZIndex:        10,
						CornerRadius:  sheetRadius,
						Opacity:       nsgocore.Alpha(float32(rev)),
						Transform:     nsgocore.Transform{TranslateX: (w + FloatingPanelMargin*2) * (1 - rev)},
						Shadows:       floatingPanelShadow(cx),
						PointerEvents: pe,
					}
				}
				return nsgocore.Style{
					Width:      nsgocore.Pt(w * rev),
					FlexShrink: nsgocore.NoShrink,
					Height:     nsgocore.Pct(100),
					Overflow:   nsgocore.Hidden,
				}
			},
			Children: []nsgocore.Node{rightPanel},
		}
	}

	stageChildren := []nsgocore.Node{sidebarSlot, contentPane}
	if rightSlot != nil {
		stageChildren = append(stageChildren, rightSlot)
	}

	var body nsgocore.Node
	switch spec.ShellLayout {
	case ShellLayoutFramed:
		sheet := nsgocore.View{
			TestID: "framed-sheet",
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{
					FlexGrow:     1,
					FlexShrink:   nsgocore.Shrink(1),
					MinWidth:     nsgocore.Pt(0),
					MinHeight:    nsgocore.Pt(0),
					Direction:    nsgocore.Row,
					Background:   colors.Background(),
					CornerRadius: sheetRadius,
					BorderWidth:  1,
					BorderColor:  colors.Border(),
					Overflow:     nsgocore.Hidden,
					Shadows: []nsgocore.BoxShadow{
						{Offset: nsgocore.Point{Y: 1}, Blur: 2, Color: ui.Black(0.04)},
					},
				}
			},
			Children: stageChildren,
		}
		body = nsgocore.View{
			Style: ui.FillRest.Merge(nsgocore.Style{
				Direction: nsgocore.Row,
				Padding:   nsgocore.Edges{Right: framePad, Bottom: framePad},
			}),
			Children: []nsgocore.Node{railPanel, sheet},
		}

	case ShellLayoutInset:
		stage := nsgocore.View{
			TestID: "workspace-stage",
			StyleFunc: func() nsgocore.Style {
				st := ui.FillRest.Merge(nsgocore.Style{
					Direction: nsgocore.Row,
				})
				if floating() {
					st.Overflow = nsgocore.Hidden
				}
				return st
			},
			Children: stageChildren,
		}
		body = nsgocore.View{
			Style: ui.FillRest.Merge(nsgocore.Style{
				Direction: nsgocore.Row,
				Padding:   nsgocore.Edges{Right: framePad, Bottom: framePad},
			}),
			Children: []nsgocore.Node{railPanel, stage},
		}

	default:
		stage := nsgocore.View{
			TestID: "workspace-stage",
			Style: ui.FillRest.Merge(nsgocore.Style{
				Direction: nsgocore.Row,
				Overflow:  nsgocore.Hidden,
			}),
			Children: stageChildren,
		}
		body = nsgocore.View{
			Style:    ui.FillRest.Merge(nsgocore.Style{Direction: nsgocore.Row}),
			Children: []nsgocore.Node{railPanel, stage},
		}
	}

	return nsgocore.View{
		TestID: spec.TestID,
		Style:  ui.FillRest,
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{Background: SidebarChrome(cx)}
		},
		Children: []nsgocore.Node{topBar, body},
	}
}

func renderFramedDesktopLayout(cx *nsgocore.Scope, spec DesktopShellSpec) nsgocore.Node {
	if desktop.IsAvailable(cx) {
		desktop.SetTitleBar(cx, desktop.TitleBarHidden, ui.HeaderHeight)
	}
	colors := ui.ColorsOf(cx)
	header, actions := ComposeHeader(HeaderSpec{
		Scope:             cx,
		Glass:             spec.Glass,
		ToggleLabel:       spec.ToggleLabel,
		HideSidebarToggle: spec.HideSidebarToggle,
		OnToggleSidebar:   spec.OnToggleSidebar,
		RightLabel:        spec.RightLabel,
		HasRightPanel:     len(spec.Right) > 0,
		OnToggleInspector: spec.OnToggleInspector,
		Slot:              spec.Header,
	})

	sidebarOpen := spec.SidebarOpen
	if sidebarOpen == nil {
		sidebarOpen = func() bool { return true }
	}
	leftShown, leftReveal := slideReveal(cx, sidebarOpen, spec.MotionMode, spec.ReducedMotion)

	sidebarWidth := func() nsgocore.Points {
		if spec.SidebarWidth != nil {
			return spec.SidebarWidth()
		}
		if spec.DefaultSidebarWidth > 0 {
			return spec.DefaultSidebarWidth
		}
		return 240
	}

	const framePad = windowShellInset
	const sheetRadius nsgocore.Points = 12

	headerChildren := make([]nsgocore.Node, 0, len(header)+1+len(actions))
	headerChildren = append(headerChildren, header...)
	headerChildren = append(headerChildren, nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}})
	headerChildren = append(headerChildren, actions...)

	topBar := nsgocore.View{
		TestID:  "framed-header",
		Desktop: nsgocore.DesktopViewProps{WindowDrag: nsgocore.WindowDragOn},
		StyleFunc: func() nsgocore.Style {
			safe := nsgocore.Insets(cx)
			rightPad := nsgocore.Points(12) + desktop.TitleBar(cx).Right
			return nsgocore.Style{
				FlexShrink: nsgocore.NoShrink,
				Direction:  nsgocore.Row,
				AlignItems: nsgocore.AlignCenter,
				Gap:        6,
				Height:     nsgocore.Pt(ui.ShellHeaderHeight(cx) + safe.Top),
				Padding:    nsgocore.Edges{Top: safe.Top, Left: windowControlsStart(cx), Right: rightPad},
			}
		},
		Children: headerChildren,
	}

	sidebarChildren := make([]nsgocore.Node, 0, 2+len(spec.Sidebar)+len(spec.SidebarFooter))
	if len(spec.SidebarActions) > 0 {
		sidebarChildren = append(sidebarChildren, nsgocore.View{
			Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Padding: nsgocore.Edges{Top: 8, Left: 10, Right: 10}},
			Children: spec.SidebarActions,
		})
	}
	sidebarChildren = append(sidebarChildren, nsgocore.View{
		Style:    ui.FillRest.Merge(nsgocore.Style{Padding: nsgocore.Edges{Top: 6}}),
		Children: spec.Sidebar,
	})
	if len(spec.SidebarFooter) > 0 {
		sidebarChildren = append(sidebarChildren, nsgocore.View{
			Style:    nsgocore.Style{FlexShrink: nsgocore.NoShrink},
			Children: spec.SidebarFooter,
		})
	}

	sidebarPanel := nsgocore.View{
		TestID: "sidebar-panel",
		StyleFunc: func() nsgocore.Style {
			st := nsgocore.Style{
				Width:      nsgocore.Pt(sidebarWidth()),
				FlexShrink: nsgocore.NoShrink,
				Height:     nsgocore.Pct(100),
				MinHeight:  nsgocore.Pt(0),
				Borders:    nsgocore.Edges{Right: 1},
				BorderColors: nsgocore.EdgeColors{
					Right: colors.Border(),
				},
			}
			if !leftShown.Get() {
				st.Visibility = nsgocore.VisibilityHidden
			}
			return st
		},
		Children: sidebarChildren,
	}

	sidebarSlot := nsgocore.View{
		TestID: "sidebar-slot",
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Width:      nsgocore.Pt(sidebarWidth() * leftReveal()),
				FlexShrink: nsgocore.NoShrink,
				Height:     nsgocore.Pct(100),
				Overflow:   nsgocore.Hidden,
			}
		},
		Children: []nsgocore.Node{sidebarPanel},
	}

	contentPane := nsgocore.View{
		TestID:   "content",
		Style:    ui.FillRest,
		Children: spec.Content,
	}

	sheetChildren := []nsgocore.Node{sidebarSlot, contentPane}
	if len(spec.Right) > 0 {
		inspectorOpen := spec.InspectorOpen
		if inspectorOpen == nil {
			inspectorOpen = func() bool { return false }
		}
		rightShown, rightReveal := slideReveal(cx, inspectorOpen, spec.MotionMode, spec.ReducedMotion)
		closed := func() bool { return !inspectorOpen() }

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
				nsgocore.View{
					Style: nsgocore.Style{
						Width:  nsgocore.Pt(1),
						Height: nsgocore.Pct(100),
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{Background: colors.Border()}
					},
				},
			},
			OnPan: func(ev nsgocore.PanEvent) {
				if spec.OnInspectorWidthDrag != nil {
					spec.OnInspectorWidthDrag(float64(ev.Translation.X), ev.Phase)
				}
			},
		}

		rightPanel := nsgocore.View{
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
				if !rightShown.Get() {
					st.Visibility = nsgocore.VisibilityHidden
				}
				return st
			},
			Children: []nsgocore.Node{
				resizeHandle,
				nsgocore.View{Style: ui.FillRest, Children: spec.Right},
			},
		}

		sheetChildren = append(sheetChildren, nsgocore.View{
			TestID: "right-slot",
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{
					Width:      nsgocore.Pt(spec.InspectorWidth() * rightReveal()),
					FlexShrink: nsgocore.NoShrink,
					Height:     nsgocore.Pct(100),
					Overflow:   nsgocore.Hidden,
				}
			},
			Children: []nsgocore.Node{rightPanel},
		})
	}

	sheet := nsgocore.View{
		TestID: "framed-sheet",
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				FlexGrow:     1,
				FlexShrink:   nsgocore.Shrink(1),
				MinWidth:     nsgocore.Pt(0),
				MinHeight:    nsgocore.Pt(0),
				Direction:    nsgocore.Row,
				Background:   colors.Background(),
				CornerRadius: sheetRadius,
				BorderWidth:  1,
				BorderColor:  colors.Border(),
				Overflow:     nsgocore.Hidden,
				Shadows: []nsgocore.BoxShadow{
					{Offset: nsgocore.Point{Y: 1}, Blur: 2, Color: ui.Black(0.04)},
				},
			}
		},
		Children: sheetChildren,
	}

	return nsgocore.View{
		TestID: spec.TestID,
		Style:  ui.FillRest,
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{Background: SidebarChrome(cx)}
		},
		Children: []nsgocore.Node{
			topBar,
			nsgocore.View{
				Style: ui.FillRest.Merge(nsgocore.Style{
					Padding: nsgocore.Edges{Left: framePad, Right: framePad, Bottom: framePad},
				}),
				Children: []nsgocore.Node{sheet},
			},
		},
	}
}

func renderDesktopInspectorSlot(
	cx *nsgocore.Scope,
	spec DesktopShellSpec,
	shown *nsgocore.Signal[bool],
	reveal func() nsgocore.Points,
	rightMargin func() nsgocore.Points,
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	open := spec.InspectorOpen
	if open == nil {
		open = func() bool { return false }
	}
	closed := func() bool { return !open() }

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
			m := rightMargin()
			return nsgocore.Style{
				Width:      nsgocore.Pt(spec.InspectorWidth()*reveal() + m),
				Padding:    nsgocore.Edges{Top: m, Right: m, Bottom: m},
				FlexShrink: nsgocore.NoShrink,
				Height:     nsgocore.Pct(100),
				Overflow:   nsgocore.Hidden,
			}
		},
		Children: []nsgocore.Node{panel},
	}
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
	Shell         ui.SidebarShell
	InsetReveal   func() nsgocore.Points
	LeftReveal    func() nsgocore.Points
	LeftShown     *nsgocore.Signal[bool]
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

func (s CompactSidebarShell) Render(cx *nsgocore.Scope) nsgocore.Node {
	node := s.Shell.Render(cx)
	if s.MotionMode != nil || s.ReducedMotion != nil || (s.Shell.Variant == ui.SidebarShellInset && s.InsetReveal != nil) {
		node = patchSidebarShellMotion(cx, node, s.Shell, s.InsetReveal, s.LeftReveal, s.LeftShown, s.MotionMode, s.ReducedMotion)
	}
	if !shouldOmitSidebarHeader() {
		return node
	}
	stripped, _ := stripSidebarHeader(node)
	return stripped
}

func patchSidebarShellMotion(
	cx *nsgocore.Scope,
	node nsgocore.Node,
	shell ui.SidebarShell,
	insetReveal func() nsgocore.Points,
	leftReveal func() nsgocore.Points,
	leftShown *nsgocore.Signal[bool],
	motionMode func() MotionMode,
	reducedMotion func() bool,
) nsgocore.Node {
	const shellInset = windowShellInset
	const insetFade nsgocore.Points = 0.25

	inset := shell.Variant == ui.SidebarShellInset
	hasMotionOverride := motionMode != nil || reducedMotion != nil
	sidebarWidth := func() nsgocore.Points {
		if shell.Width != nil {
			return shell.Width()
		}
		if shell.DefaultWidth > 0 {
			return shell.DefaultWidth
		}
		return 240
	}
	colors := ui.ColorsOf(cx)

	var walk func(nsgocore.Node) (nsgocore.Node, bool)
	walk = func(n nsgocore.Node) (nsgocore.Node, bool) {
		v, ok := n.(nsgocore.View)
		if !ok {
			return n, false
		}

		switch v.TestID {
		case "sidebar-panel":
			if !hasMotionOverride || leftShown == nil {
				return n, false
			}
			orig := v.StyleFunc
			v.StyleFunc = func() nsgocore.Style {
				var st nsgocore.Style
				if orig != nil {
					st = orig()
				}
				if leftShown.Get() {
					st.Visibility = nsgocore.VisibilityVisible
				} else {
					st.Visibility = nsgocore.VisibilityHidden
				}
				return st
			}
			return v, true

		case "sidebar-slot":
			if !hasMotionOverride || leftReveal == nil {
				return n, false
			}
			if len(v.Children) > 0 {
				children := make([]nsgocore.Node, len(v.Children))
				copy(children, v.Children)
				for i, ch := range children {
					if updated, changed := walk(ch); changed {
						children[i] = updated
					}
				}
				v.Children = children
			}
			orig := v.StyleFunc
			v.StyleFunc = func() nsgocore.Style {
				var st nsgocore.Style
				if orig != nil {
					st = orig()
				}
				st.Width = nsgocore.Pt(sidebarWidth() * leftReveal())
				return st
			}
			return v, true

		case "sidebar-resize":
			if !hasMotionOverride || leftReveal == nil || leftShown == nil {
				return n, false
			}
			orig := v.StyleFunc
			v.StyleFunc = func() nsgocore.Style {
				var st nsgocore.Style
				if orig != nil {
					st = orig()
				}
				if !leftShown.Get() {
					st.Visibility = nsgocore.VisibilityHidden
				} else {
					st.Visibility = nsgocore.VisibilityVisible
					rev := leftReveal()
					w := sidebarWidth()
					if inset {
						st.Left = nsgocore.Pt(shellInset*rev + w*rev)
					} else {
						st.Left = nsgocore.Pt(w*rev - 2)
					}
				}
				return st
			}
			return v, true

		case "content":
			if !inset {
				return n, false
			}
			orig := v.StyleFunc
			v.StyleFunc = func() nsgocore.Style {
				var st nsgocore.Style
				if orig != nil {
					st = orig()
				}
				if hasMotionOverride && leftReveal != nil {
					st.Margin = nsgocore.Edges{Left: shellInset * leftReveal()}
				}
				if insetReveal != nil {
					if k := float32(min(insetReveal()/insetFade, 1)); k > 0 {
						line := colors.Line()
						st.OutlineWidth = 1
						st.OutlineColor = ui.Mix(ui.Alpha(line, 0), line, k)
						st.Shadows = []nsgocore.BoxShadow{
							{Offset: nsgocore.Point{Y: 1}, Blur: 2, Color: ui.Black(0.05 * k)},
							{Offset: nsgocore.Point{Y: 4}, Blur: 16, Color: ui.Black(0.07 * k)},
						}
					} else {
						st.OutlineWidth = 0
						st.OutlineColor = 0
						st.Shadows = nil
					}
				}
				return st
			}
			return v, true
		}

		hasSidebarSlot := false
		changed := false
		children := make([]nsgocore.Node, len(v.Children))
		copy(children, v.Children)
		for i, ch := range children {
			cv, ok := ch.(nsgocore.View)
			if !ok {
				continue
			}
			if cv.TestID == "sidebar-slot" {
				hasSidebarSlot = true
			}
			if cv.TestID == "right-panel" || cv.TestID == "backdrop" {
				continue
			}
			if updated, chChanged := walk(ch); chChanged {
				children[i] = updated
				changed = true
			}
		}
		if changed {
			v.Children = children
		}
		if hasSidebarSlot && inset && hasMotionOverride && leftReveal != nil {
			orig := v.StyleFunc
			v.StyleFunc = func() nsgocore.Style {
				var st nsgocore.Style
				if orig != nil {
					st = orig()
				}
				st.Margin = nsgocore.All(shellInset * leftReveal())
				return st
			}
			changed = true
		}
		return v, changed
	}

	patched, _ := walk(node)
	return patched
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
