package nsapp

import (
	"bowerbird/internal/i18n"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// ============================================================================
// Window, Language & Shell Frames
// ============================================================================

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
// The right inspector is mounted outside ui.SidebarShell so it renders directly
// on the window chrome background without SidebarShell's 80% background tint.
func workspaceFrame(cx *nsgocore.Scope, ws *Workspace, spec workspaceFrameSpec) nsgocore.Node {
	variant := ui.SidebarShellPlain
	if spec.InsetUI {
		variant = ui.SidebarShellInset
	}
	actions := append([]nsgocore.Node(nil), spec.Actions...)
	if len(spec.Right) > 0 {
		actions = append(actions, ui.IconButton{
			Icon:     lucide.PanelRight,
			Label:    spec.RightLabel,
			Size:     32,
			IconSize: 16.25,
			OnPress:  func() { ws.SavePrefs(func(p *Prefs) { p.InspectorOpen = !p.InspectorOpen }) },
		})
	}
	shell := ui.SidebarShell{
		TestID:        spec.TestID,
		Variant:       variant,
		Sidebar:       spec.Sidebar,
		SidebarFooter: spec.SidebarFooter,
		Header:        spec.Header,
		Actions:       actions,
		Content:       spec.Content,
		Open:          func() bool { return ws.prefs.Get().SidebarOpen },
		OnOpenChange:  func(open bool) { ws.SavePrefs(func(p *Prefs) { p.SidebarOpen = open }) },
		ToggleLabel:   spec.ToggleLabel,
		Width:         func() nsgocore.Points { return nsgocore.Points(ws.prefs.Get().SidebarWidth) },
		OnWidthChange: func(w nsgocore.Points) { ws.SavePrefs(func(p *Prefs) { p.SidebarWidth = float64(w) }) },
		DefaultWidth:  defaultSidebarW,
		MinWidth:      minSidebarW,
		MaxWidth:      maxSidebarW,
	}
	if len(spec.Right) == 0 {
		return shell
	}
	return nsgocore.View{
		Style: ui.FillRest.Merge(nsgocore.Style{Direction: nsgocore.Row}),
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{Background: ui.Chrome(cx)}
		},
		Children: []nsgocore.Node{
			nsgocore.View{Style: ui.FillRest, Children: []nsgocore.Node{shell}},
			nsgocore.Show{
				When: func() bool { return ws.prefs.Get().InspectorOpen },
				Then: func(cx *nsgocore.Scope) nsgocore.Node {
					colors := ui.ColorsOf(cx)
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
								FlexShrink: 0,
								Height:     nsgocore.Pt(ui.ShellHeaderHeight(cx) + safe.Top),
							}
						},
					}
					return nsgocore.View{
						TestID: "right-panel",
						StyleFunc: func() nsgocore.Style {
							w := clampFloat(ws.prefs.Get().InspectorWidth, minInspectorW, maxInspectorW, defaultInspectorW)
							return nsgocore.Style{
								Width:      nsgocore.Pt(nsgocore.Points(w)),
								FlexShrink: 0,
								Height:     nsgocore.Pct(100),
								MinHeight:  nsgocore.Pt(0),
								Color:      colors.Text(),
							}
						},
						Children: []nsgocore.Node{
							resizeHandle,
							headerSpacer,
							nsgocore.View{Style: ui.FillRest, Children: spec.Right},
						},
					}
				},
			},
		},
	}
}

// ============================================================================
// Chrome Containers (Bars, Capsules, Surface Cards/Rows, Dividers)
// ============================================================================

// glassCapsuleGroup wraps compact toolbar action clusters (such as back/forward
// or footer buttons) and switches to Liquid Glass capsule chrome on macOS 26+.
func glassCapsuleGroup(cx *nsgocore.Scope, host *Host, ws *Workspace, testID string, gap nsgocore.Points, glassPadding nsgocore.Edges, children ...nsgocore.Node) nsgocore.Node {
	return nsgocore.View{
		TestID: testID,
		Style: nsgocore.Style{
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignCenter,
			Gap:        gap,
		},
		StyleFunc: func() nsgocore.Style {
			if liquidGlassEnabled(cx, host, ws) {
				return glassCapsuleStyle(cx, 12, true).Merge(nsgocore.Style{
					Padding: glassPadding,
				})
			}
			return nsgocore.Style{}
		},
		Children: children,
	}
}

// chromeBarSpec configures a horizontal toolbar/strip frame (filter bar,
// preview toolbar, filmstrip bar) that adapts between Liquid Glass and standard
// bordered chrome.
type chromeBarSpec struct {
	TestID        string
	Style         nsgocore.Style
	GlassRadius   nsgocore.Points
	GlassMargin   nsgocore.Edges
	StandardBg    func() nsgocore.Color
	StandardEdges nsgocore.Edges
	Children      []nsgocore.Node
}

func chromeBar(cx *nsgocore.Scope, host *Host, ws *Workspace, spec chromeBarSpec) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	radius := spec.GlassRadius
	if radius <= 0 {
		radius = 12
	}
	bgFn := spec.StandardBg
	if bgFn == nil {
		bgFn = colors.Surface
	}
	return nsgocore.View{
		TestID: spec.TestID,
		Style:  spec.Style,
		StyleFunc: func() nsgocore.Style {
			if liquidGlassEnabled(cx, host, ws) {
				return glassPanelStyle(cx, radius).Merge(nsgocore.Style{
					Margin:      spec.GlassMargin,
					BorderColor: nsgocore.Transparent,
				})
			}
			return nsgocore.Style{
				Background:  bgFn(),
				Borders:     spec.StandardEdges,
				BorderColor: colors.Border(),
			}
		},
		Children: spec.Children,
	}
}

// surfaceBoxSpec configures a bordered Surface card or interactive list row.
type surfaceBoxSpec struct {
	TestID          string
	Label           string
	Style           nsgocore.Style
	Hoverable       bool
	Highlighted     func() bool
	OnPress         func(nsgocore.PressEvent)
	OnContextMenu   func(nsgocore.ContextMenuEvent)
	OnFileDragEnter func()
	OnFileDragLeave func()
	OnFileDrop      func([]string)
	Children        []nsgocore.Node
}

// surfaceBox renders a theme-consistent Surface container with Border styling,
// optional hover feedback, and optional accent highlight (for drop targets).
func surfaceBox(cx *nsgocore.Scope, spec surfaceBoxSpec) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	st := spec.Style
	if st.BorderWidth == 0 {
		st.BorderWidth = 1
	}
	return nsgocore.View{
		TestID:          spec.TestID,
		Label:           spec.Label,
		Style:           st,
		OnPress:         spec.OnPress,
		OnContextMenu:   spec.OnContextMenu,
		OnFileDragEnter: spec.OnFileDragEnter,
		OnFileDragLeave: spec.OnFileDragLeave,
		OnFileDrop:      spec.OnFileDrop,
		StyleFunc: func() nsgocore.Style {
			bg := colors.Surface()
			border := colors.Border()
			if spec.Highlighted != nil && spec.Highlighted() {
				bg = colors.Accent().Faded(0.16)
				border = colors.Accent()
			}
			out := nsgocore.Style{
				Background:  bg,
				BorderColor: border,
			}
			if spec.Hoverable {
				out.Hover = &nsgocore.Style{Background: colors.Hover()}
			}
			return out
		},
		Children: spec.Children,
	}
}

// hairlineDivider renders a 1pt horizontal separator using the theme border color.
func hairlineDivider(cx *nsgocore.Scope, margin nsgocore.Edges) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return nsgocore.View{
		Style:     nsgocore.Style{Height: nsgocore.Pt(1), Margin: margin},
		StyleFunc: ui.Filled(colors.Border),
	}
}

// ============================================================================
// Modal Dialogs & Popovers
// ============================================================================

// dialogSpec configures a desktop modal dialog with automatic Liquid Glass
// appearance handling.
type dialogSpec struct {
	TestID       string
	Title        string
	Open         func() bool
	OnOpenChange func(bool, base.Reason)
	OnConfirm    func()
	Children     []nsgocore.Node
	Footer       []nsgocore.Node
}

func appDialog(cx *nsgocore.Scope, host *Host, ws *Workspace, spec dialogSpec) ui.Dialog {
	return ui.Dialog{
		TestID:       spec.TestID,
		Title:        spec.Title,
		Open:         spec.Open,
		OnOpenChange: spec.OnOpenChange,
		OnConfirm:    spec.OnConfirm,
		StyleFunc: func() nsgocore.Style {
			if liquidGlassEnabled(cx, host, ws) {
				return glassPopoverStyle(cx, 16)
			}
			return nsgocore.Style{}
		},
		Children: spec.Children,
		Footer:   spec.Footer,
	}
}

// promptDialogSpec configures a single-input confirmation dialog (create/rename).
type promptDialogSpec struct {
	TestID       string
	InputTestID  string
	SubmitTestID string
	Title        string
	Placeholder  string
	CancelText   string
	SubmitText   string
	Open         func() bool
	OnClose      func()
	Value        func() string
	OnChange     func(string)
	OnSubmit     func()
}

// promptDialog renders a standardized modal containing a single text input and
// Cancel / Primary action buttons.
func promptDialog(cx *nsgocore.Scope, host *Host, ws *Workspace, spec promptDialogSpec) ui.Dialog {
	return appDialog(cx, host, ws, dialogSpec{
		TestID: spec.TestID,
		Title:  spec.Title,
		Open:   spec.Open,
		OnOpenChange: func(v bool, _ base.Reason) {
			if !v && spec.OnClose != nil {
				spec.OnClose()
			}
		},
		OnConfirm: spec.OnSubmit,
		Children: []nsgocore.Node{
			appInput(inputSpec{
				TestID:      spec.InputTestID,
				Placeholder: spec.Placeholder,
				Value:       spec.Value,
				OnChange:    spec.OnChange,
				OnSubmit:    func(string) { spec.OnSubmit() },
			}),
		},
		Footer: []nsgocore.Node{
			outlineButton("", spec.CancelText, nil, spec.OnClose),
			primaryButton(spec.SubmitTestID, spec.SubmitText, nil, spec.OnSubmit),
		},
	})
}

type alertDialogSpec struct {
	TestID          string
	Title           string
	DescriptionFunc func() string
	Open            func() bool
	OnOpenChange    func(bool, base.Reason)
	Actions         []ui.AlertAction
}

func appAlertDialog(spec alertDialogSpec) ui.AlertDialog {
	return ui.AlertDialog{
		TestID:          spec.TestID,
		Title:           spec.Title,
		DescriptionFunc: spec.DescriptionFunc,
		Open:            spec.Open,
		OnOpenChange:    spec.OnOpenChange,
		Actions:         spec.Actions,
	}
}

// popoverSpec configures a desktop popover with automatic Liquid Glass chrome.
type popoverSpec struct {
	TestID       string
	Open         func() bool
	OnOpenChange func(bool, base.Reason)
	Trigger      ui.Button
	Width        nsgocore.Points
	Gap          nsgocore.Points
	Children     []nsgocore.Node
}

func appPopover(cx *nsgocore.Scope, host *Host, ws *Workspace, spec popoverSpec) ui.Popover {
	var popStyle nsgocore.Style
	if liquidGlassEnabled(cx, host, ws) {
		popStyle = glassPopoverStyle(cx, 14)
	}
	content := spec.Children
	if spec.Width > 0 || spec.Gap > 0 {
		st := nsgocore.Style{Gap: spec.Gap}
		if spec.Width > 0 {
			st.Width = nsgocore.Pt(spec.Width)
		}
		content = []nsgocore.Node{
			nsgocore.View{Style: st, Children: spec.Children},
		}
	}
	return ui.Popover{
		TestID:       spec.TestID,
		Open:         spec.Open,
		OnOpenChange: spec.OnOpenChange,
		Style:        popStyle,
		Trigger:      spec.Trigger,
		Children:     content,
	}
}

// folderPickerOption represents one selectable folder entry inside folderPickerPopover.
type folderPickerOption struct {
	ID   string
	Name string
}

type folderPickerSpec struct {
	TestID        string
	TriggerTestID string
	TriggerText   string
	TriggerSize   ui.Size
	Open          *nsgocore.Signal[bool]
	Options       []folderPickerOption
	OnSelect      func(folderID string)
}

// folderPickerPopover renders the reusable "Add to folder" dropdown popover
// shared by both single-item and multi-selection inspectors.
func folderPickerPopover(cx *nsgocore.Scope, host *Host, ws *Workspace, spec folderPickerSpec) nsgocore.Node {
	if len(spec.Options) == 0 {
		return nil
	}
	rows := make([]nsgocore.Node, 0, len(spec.Options))
	for _, opt := range spec.Options {
		o := opt
		rows = append(rows, appButton(buttonSpec{
			Text:       o.Name,
			Icon:       lucide.Folder,
			Variant:    ui.ButtonGhost,
			Size:       ui.SizeSmall,
			FullWidth:  true,
			AlignStart: true,
			OnPress: func() {
				spec.Open.Set(false)
				spec.OnSelect(o.ID)
			},
		}))
	}
	return appPopover(cx, host, ws, popoverSpec{
		TestID:       spec.TestID,
		Open:         spec.Open.Get,
		OnOpenChange: func(v bool, _ base.Reason) { spec.Open.Set(v) },
		Trigger: appButton(buttonSpec{
			TestID:     spec.TriggerTestID,
			Text:       spec.TriggerText,
			Icon:       lucide.FolderPlus,
			Variant:    ui.ButtonOutline,
			Size:       spec.TriggerSize,
			FullWidth:  true,
			AlignStart: true,
		}),
		Width:    210,
		Gap:      4,
		Children: rows,
	})
}
