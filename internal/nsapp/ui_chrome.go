package nsapp

import (
	"runtime"
	"time"

	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// bindHostTheme registers cx with host and keeps its NSGo theme synchronized
// whenever theme preferences change.
func bindHostTheme(cx *nsgocore.Scope, host *Host) {
	if host == nil {
		return
	}
	host.BindScope(cx)
	host.ApplyThemeToScope(cx)
	cx.Effect(func() { host.ApplyThemeToScope(cx) })
}

// langDynamic wraps nsgocore.Dynamic so the subtree automatically subscribes
// to host.langVer and receives the active i18n translator bundle.
func langDynamic(host *Host, render func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node) nsgocore.Node {
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		if host != nil && host.langVer != nil {
			_ = host.langVer.Get()
		}
		var tr *i18n.Bundle
		if host != nil {
			tr = host.Translator()
		}
		return render(cx, tr)
	})
}

func liquidGlassEnabled(cx *nsgocore.Scope, host *Host, ws *Workspace) bool {
	if !appui.IsMacOS(cx) {
		return false
	}
	if host != nil && host.prefs != nil {
		return host.prefs.Get().LiquidGlass
	}
	if ws != nil && ws.prefs != nil {
		return ws.prefs.Get().LiquidGlass
	}
	if host != nil {
		return host.PrefsSnapshot().LiquidGlass
	}
	return false
}

func glassFlag(cx *nsgocore.Scope, host *Host, ws *Workspace) func() bool {
	return func() bool { return liquidGlassEnabled(cx, host, ws) }
}

func glassCapsuleGroup(cx *nsgocore.Scope, host *Host, ws *Workspace, testID string, gap nsgocore.Points, glassPadding nsgocore.Edges, children ...nsgocore.Node) nsgocore.Node {
	return appui.GlassCapsuleGroup(cx, glassFlag(cx, host, ws), testID, gap, glassPadding, children...)
}

func chromeBar(cx *nsgocore.Scope, host *Host, ws *Workspace, spec appui.ChromeBarSpec) nsgocore.Node {
	return appui.ChromeBar(cx, glassFlag(cx, host, ws), spec)
}

func segmentedControl(cx *nsgocore.Scope, host *Host, ws *Workspace, testID string, options []appui.SegmentedOption, activeValue func() string, onChange func(string)) nsgocore.Node {
	return appui.SegmentedControl(cx, glassFlag(cx, host, ws), testID, options, activeValue, onChange)
}

func glassSearchInput(cx *nsgocore.Scope, host *Host, ws *Workspace, spec appui.InputSpec) ui.Input {
	return appui.GlassSearchInput(cx, glassFlag(cx, host, ws), spec)
}

func appDialog(cx *nsgocore.Scope, host *Host, ws *Workspace, spec appui.DialogSpec) ui.Dialog {
	return appui.Dialog(cx, glassFlag(cx, host, ws), spec)
}

func promptDialog(cx *nsgocore.Scope, host *Host, ws *Workspace, spec appui.PromptDialogSpec) ui.Dialog {
	return appui.PromptDialog(cx, glassFlag(cx, host, ws), spec)
}

func appPopover(cx *nsgocore.Scope, host *Host, ws *Workspace, spec appui.PopoverSpec) ui.Popover {
	return appui.Popover(cx, glassFlag(cx, host, ws), spec)
}

func folderPickerPopover(cx *nsgocore.Scope, host *Host, ws *Workspace, spec appui.FolderPickerSpec) nsgocore.Node {
	return appui.FolderPickerPopover(cx, glassFlag(cx, host, ws), spec)
}

// workspaceFrameSpec configures the main three-pane desktop workspace shell.
type workspaceFrameSpec struct {
	TestID        string
	InsetUI       bool
	Sidebar       []nsgocore.Node
	SidebarFooter []nsgocore.Node
	Header        []nsgocore.Node
	Actions       []nsgocore.Node
	Content       []nsgocore.Node
	Right         []nsgocore.Node
	ToggleLabel   string
	RightLabel    string
}

// workspaceFrame builds the main three-pane desktop workspace shell.
func workspaceFrame(cx *nsgocore.Scope, ws *Workspace, spec workspaceFrameSpec) nsgocore.Node {
	variant := ui.SidebarShellPlain
	if spec.InsetUI {
		variant = ui.SidebarShellInset
	}
	header := append([]nsgocore.Node{
		ui.IconButton{
			TestID:   "sidebar-toggle",
			Icon:     icons.SidebarOutline,
			Label:    spec.ToggleLabel,
			Size:     32,
			IconSize: 16.25,
			OnPress:  func() { ws.SavePrefs(func(p *Prefs) { p.SidebarOpen = !p.SidebarOpen }) },
		},
	}, spec.Header...)
	actions := append([]nsgocore.Node(nil), spec.Actions...)
	if len(spec.Right) > 0 {
		actions = append(actions, ui.IconButton{
			TestID:   "inspector-toggle",
			Icon:     icons.PanelRight,
			Label:    spec.RightLabel,
			Size:     32,
			IconSize: 16.25,
			OnPress:  func() { ws.SavePrefs(func(p *Prefs) { p.InspectorOpen = !p.InspectorOpen }) },
		})
	}
	var shell nsgocore.Node = compactSidebarShell{
		shell: ui.SidebarShell{
			TestID:        spec.TestID,
			Variant:       variant,
			Sidebar:       spec.Sidebar,
			SidebarFooter: spec.SidebarFooter,
			Header:        header,
			Actions:       actions,
			Content:       spec.Content,
			Open:          func() bool { return ws.prefs.Get().SidebarOpen },
			Width:         func() nsgocore.Points { return nsgocore.Points(ws.prefs.Get().SidebarWidth) },
			OnWidthChange: func(w nsgocore.Points) { ws.SavePrefs(func(p *Prefs) { p.SidebarWidth = float64(w) }) },
			DefaultWidth:  defaultSidebarW,
			MinWidth:      minSidebarW,
			MaxWidth:      maxSidebarW,
		},
	}
	if len(spec.Right) == 0 {
		return shell
	}
	if ws != nil && ws.host != nil && ws.host.IsMobile() {
		return nsgocore.View{
			Style: ui.FillRest,
			Children: []nsgocore.Node{
				shell,
				nsgocore.Show{
					When: func() bool { return ws.prefs.Get().InspectorOpen },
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
									OnPress: func(nsgocore.PressEvent) { ws.SavePrefs(func(p *Prefs) { p.InspectorOpen = false }) },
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
	return nsgocore.View{
		Style: ui.FillRest.Merge(nsgocore.Style{Direction: nsgocore.Row}),
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{Background: ui.Chrome(cx)}
		},
		Children: []nsgocore.Node{
			nsgocore.View{Style: ui.FillRest, Children: []nsgocore.Node{shell}},
			nsgocore.Func(func(cx *nsgocore.Scope) nsgocore.Node {
				colors := ui.ColorsOf(cx)
				open := func() bool { return ws.prefs.Get().InspectorOpen }
				closed := func() bool { return !open() }
				shown, reveal := slideReveal(cx, open)
				panelWidth := func() nsgocore.Points {
					return nsgocore.Points(clampFloat(ws.prefs.Get().InspectorWidth, minInspectorW, maxInspectorW, defaultInspectorW))
				}
				var dragStartW float64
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
						switch ev.Phase {
						case nsgocore.GestureBegan:
							dragStartW = ws.prefs.Get().InspectorWidth
						case nsgocore.GestureChanged, nsgocore.GestureEnded:
							next := clampFloat(dragStartW-float64(ev.Translation.X), minInspectorW, maxInspectorW, defaultInspectorW)
							ws.SavePrefs(func(p *Prefs) { p.InspectorWidth = next })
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
							Width:      nsgocore.Pt(panelWidth()),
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
							Width:      nsgocore.Pt(panelWidth() * reveal()),
							FlexShrink: nsgocore.NoShrink,
							Height:     nsgocore.Pct(100),
							Overflow:   nsgocore.Hidden,
						}
					},
					Children: []nsgocore.Node{panel},
				}
			}),
		},
	}
}

// panelSlideDuration matches ui.SidebarShell's sidebarSlide transition duration.
const panelSlideDuration = 220 * time.Millisecond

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
			stop = cx.Animate(panelSlideDuration, nsgocore.EaseInOut, func(p float64) {
				reveal.Set(from + (to-from)*nsgocore.Points(p))
				if p == 1 && !o {
					shown.Set(false)
				}
			})
		})
	})
	return shown, reveal.Get
}

var currentGOOS = runtime.GOOS

func shouldOmitSidebarHeader() bool {
	return currentGOOS == "linux" || currentGOOS == "windows"
}

// compactSidebarShell wraps ui.SidebarShell and omits the empty top
// sidebar-header spacer on Linux and Windows where no traffic lights occupy
// the top-left corner of the sidebar.
type compactSidebarShell struct {
	shell ui.SidebarShell
}

func (s compactSidebarShell) Render(cx *nsgocore.Scope) nsgocore.Node {
	node := s.shell.Render(cx)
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

// Keep base.Reason referenced for callers passing OnOpenChange.
var _ = base.Reason(0)
