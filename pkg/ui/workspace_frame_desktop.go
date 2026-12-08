package ui

import (
	"runtime"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderDesktopWorkspaceFrame(cx *nsgocore.Scope, spec FrameSpec) nsgocore.Node {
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
