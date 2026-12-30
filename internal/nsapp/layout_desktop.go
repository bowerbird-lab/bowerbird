package nsapp

import (
	"fmt"
	"math"
	"runtime"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type desktopLayout struct{}

func (desktopLayout) IsMobile() bool { return false }

func (desktopLayout) RenderMainView(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	registerWorkspaceShortcuts(cx, host, ws)

	return nsgocore.View{
		Style: ui.FillRest,
		Children: []nsgocore.Node{
			renderShortcutHost(cx, host, ws),
			nsgocore.Show{
				When: func() bool { return ws.library.Get() == nil },
				Then: func(cx *nsgocore.Scope) nsgocore.Node {
					return SetupView(host, ws)(cx)
				},
				Else: func(cx *nsgocore.Scope) nsgocore.Node {
					return renderWorkspaceShell(cx, host, ws)
				},
			},
			renderWorkspaceModals(cx, host, ws),
			renderFloatingResourcePickerOverlay(cx, host, ws),
			appui.ContextMenuHost(cx, ws.contextMenu, appui.ContextMenuHostOptions{
				Glass:      func() bool { return liquidGlassEnabled(cx, host, ws) },
				MotionMode: ws.MotionMode,
				BackLabel:  func() string { return host.Translator().T("common.back") },
			}),
			ui.Toasts{Toaster: ws.toaster, Placement: ui.ToastBottomEnd},
		},
	}
}

func renderDesktopHeaderLeading(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return nsgocore.View{
		Style: nsgocore.Style{
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignCenter,
			Gap:        0,
		},
		Children: []nsgocore.Node{
			nsgocore.Show{
				When: func() bool {
					if !liquidGlassEnabled(cx, host, ws) {
						return false
					}
					return !isPluginPageNav(ws.nav.Get()) || hasActivePluginLeftSidebar(host, ws)
				},
				Then: func(*nsgocore.Scope) nsgocore.Node {
					return nsgocore.View{
						Style: nsgocore.Style{
							Width:      nsgocore.Pt(1),
							Height:     nsgocore.Pt(16),
							Margin:     nsgocore.Symmetric(0, 2),
							FlexShrink: nsgocore.NoShrink,
						},
						StyleFunc: func() nsgocore.Style {
							return nsgocore.Style{Background: colors.Text().Faded(0.18)}
						},
					}
				},
			},
			nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
				if liquidGlassEnabled(cx, host, ws) {
					return appui.GlassIconButton(cx, "header-back", tr.T("common.back"), icons.ChevronLeft, 28, 16, func() bool { return !ws.CanGoBack() }, func() { ws.GoHistory(-1) })
				}
				return appui.IconButton(appui.IconButtonSpec{
					TestID:   "header-back",
					Icon:     icons.ChevronLeft,
					Label:    tr.T("common.back"),
					Variant:  ui.IconButtonGhost,
					IconSize: 16,
					Disabled: func() bool { return !ws.CanGoBack() },
					OnPress:  func() { ws.GoHistory(-1) },
				})
			}),
			nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
				if liquidGlassEnabled(cx, host, ws) {
					return appui.GlassIconButton(cx, "header-forward", tr.T("common.forward"), icons.ChevronRight, 28, 16, func() bool { return !ws.CanGoForward() }, func() { ws.GoHistory(1) })
				}
				return appui.IconButton(appui.IconButtonSpec{
					TestID:   "header-forward",
					Icon:     icons.ChevronRight,
					Label:    tr.T("common.forward"),
					Variant:  ui.IconButtonGhost,
					IconSize: 16,
					Disabled: func() bool { return !ws.CanGoForward() },
					OnPress:  func() { ws.GoHistory(1) },
				})
			}),
		},
	}
}

func (desktopLayout) RenderGalleryHeaderContent(cx *nsgocore.Scope, _ *Host, ws *Workspace, _ *i18n.Bundle, _ func(float64)) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return nsgocore.View{
		TestID: "gallery-header-content",
		Style: nsgocore.Style{
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignCenter,
			Gap:        6,
			FlexGrow:   1,
		},
		Children: []nsgocore.Node{
			nsgocore.Show{
				When: func() bool { return ws.nav.Get() == NavFolder && ws.folderID.Get() != "" },
				Then: func(*nsgocore.Scope) nsgocore.Node {
					return appui.Textf(func() string {
						if f, ok := ws.FolderIndex().ByID[ws.folderID.Get()]; ok {
							return f.Name
						}
						return ""
					}, 13, ui.Semibold, colors.Text)
				},
			},
			nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}},
		},
	}
}

func renderDesktopLayoutDropdown(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	open := nsgocore.NewSignal(cx, false)

	layoutIcon := func(mode string) func() *icons.Icon {
		switch mode {
		case "grid":
			return icons.LayoutGrid
		case "list":
			return icons.List
		case "freeform":
			return icons.Palette
		default:
			return icons.Columns3
		}
	}

	modeRow := func(mode, label string) nsgocore.Node {
		isActive := func() bool { return ws.prefs.Get().LayoutMode == mode }
		return nsgocore.View{
			TestID: "layout-mode-" + mode,
			Label:  label,
			Role:   nsgocore.RoleButton,
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Height:       nsgocore.Pt(30),
				Padding:      nsgocore.Symmetric(0, 8),
				CornerRadius: 6,
				Gap:          8,
			},
			StyleFunc: func() nsgocore.Style {
				if isActive() {
					return nsgocore.Style{Background: colors.Pressed()}
				}
				return nsgocore.Style{
					Background: nsgocore.Transparent,
					Hover:      &nsgocore.Style{Background: colors.Hover()},
				}
			},
			OnPress: func(nsgocore.PressEvent) {
				open.Set(false)
				ws.SavePrefs(func(p *Prefs) { p.LayoutMode = mode })
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{Width: nsgocore.Pt(14), AlignItems: nsgocore.AlignCenter, JustifyContent: nsgocore.JustifyCenter},
					Children: []nsgocore.Node{
						nsgocore.Show{
							When: isActive,
							Then: func(*nsgocore.Scope) nsgocore.Node {
								return icons.Node(icons.Check, 13, colors.Text)
							},
						},
					},
				},
				icons.Node(layoutIcon(mode), 14, func() nsgocore.Color {
					if isActive() {
						return colors.Text()
					}
					return colors.Muted()
				}),
				nsgocore.Text{
					Content:  label,
					MaxLines: 1,
					Style:    nsgocore.Style{FontSize: 12, FlexGrow: 1},
					StyleFunc: func() nsgocore.Style {
						if isActive() {
							return nsgocore.Style{Color: colors.Text(), FontWeight: ui.Medium}
						}
						return nsgocore.Style{Color: colors.Text(), FontWeight: ui.Regular}
					},
				},
			},
		}
	}

	showNamesActive := func() bool { return ws.prefs.Get().ShowNames }
	toggleRow := nsgocore.View{
		TestID: "layout-toggle-names",
		Label:  tr.T("contextMenu.showName"),
		Role:   nsgocore.RoleButton,
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			Height:       nsgocore.Pt(30),
			Padding:      nsgocore.Symmetric(0, 8),
			CornerRadius: 6,
			Gap:          8,
		},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Background: nsgocore.Transparent,
				Hover:      &nsgocore.Style{Background: colors.Hover()},
			}
		},
		OnPress: func(nsgocore.PressEvent) {
			ws.SavePrefs(func(p *Prefs) { p.ShowNames = !p.ShowNames })
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{Width: nsgocore.Pt(14), AlignItems: nsgocore.AlignCenter, JustifyContent: nsgocore.JustifyCenter},
				Children: []nsgocore.Node{
					nsgocore.Show{
						When: showNamesActive,
						Then: func(*nsgocore.Scope) nsgocore.Node {
							return icons.Node(icons.Check, 13, colors.Text)
						},
					},
				},
			},
			nsgocore.Text{
				Content:   tr.T("contextMenu.showName"),
				MaxLines:  1,
				Style:     nsgocore.Style{FontSize: 12, FlexGrow: 1},
				StyleFunc: appui.Colored(colors.Text),
			},
		},
	}

	trigger := nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		mode := ws.prefs.Get().LayoutMode
		return nsgocore.View{
			Style: nsgocore.Style{
				Width:          nsgocore.Pt(32),
				Height:         nsgocore.Pt(32),
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
			},
			Children: []nsgocore.Node{
				icons.Node(layoutIcon(mode), 16, colors.Text),
			},
		}
	})

	layoutTr, layoutOrigin, layoutStart, layoutEnd := overlayPopupMotion(cx, host, ws, nsgocore.PlaceBottom, nsgocore.AlignEnd)
	return base.Popover{
		TestID:       "header-layout-btn",
		Open:         open.Get,
		Placement:    nsgocore.PlaceBottom,
		Align:        nsgocore.AlignEnd,
		Offset:       4,
		Margin:       8,
		OnOpenChange: func(v bool, _ base.Reason) { open.Set(v) },
		Style: nsgocore.Style{
			Width:          nsgocore.Pt(28),
			Height:         nsgocore.Pt(28),
			CornerRadius:   8,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
		},
		StyleFunc: func() nsgocore.Style {
			if liquidGlassEnabled(cx, host, ws) {
				bg := nsgocore.Transparent
				if open.Get() {
					bg = ui.Alpha(colors.Text(), 0.14)
				}
				return nsgocore.Style{
					Width:        nsgocore.Pt(28),
					Height:       nsgocore.Pt(28),
					CornerRadius: 9999,
					Background:   bg,
					Hover:        &nsgocore.Style{Background: ui.Alpha(colors.Text(), 0.10)},
					Active:       &nsgocore.Style{Background: ui.Alpha(colors.Text(), 0.16)},
				}
			}
			if open.Get() {
				return nsgocore.Style{Width: nsgocore.Pt(32), Height: nsgocore.Pt(32), CornerRadius: 8, Background: colors.Pressed()}
			}
			return nsgocore.Style{
				Width:        nsgocore.Pt(32),
				Height:       nsgocore.Pt(32),
				CornerRadius: 8,
				Background:   nsgocore.Transparent,
				Hover:        &nsgocore.Style{Background: colors.Hover()},
			}
		},
		PopupStyle: nsgocore.Style{
			Width:           nsgocore.Pt(180),
			Padding:         nsgocore.All(6),
			CornerRadius:    10,
			BorderWidth:     1,
			Gap:             2,
			TransformOrigin: layoutOrigin,
			Transition:      layoutTr,
		},
		PopupStyleFunc: func() nsgocore.Style {
			t, o, _, _ := overlayPopupMotion(cx, host, ws, nsgocore.PlaceBottom, nsgocore.AlignEnd)
			st := overlayPopupStyle(cx, host, ws, 10)
			st.TransformOrigin = o
			st.Transition = t
			return st
		},
		StartingStyle: layoutStart,
		EndingStyle:   layoutEnd,
		Trigger: trigger,
		Children: []nsgocore.Node{
			modeRow("justified", tr.T("contextMenu.layoutJustified")),
			modeRow("grid", tr.T("contextMenu.layoutGrid")),
			modeRow("list", tr.T("contextMenu.layoutList")),
			modeRow("freeform", tr.T("contextMenu.layoutFreeform")),
			appui.HairlineDivider(cx, nsgocore.Symmetric(4, 4)),
			toggleRow,
		},
	}
}

func (desktopLayout) RenderGalleryHeaderActions(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	return nsgocore.View{
		Style: nsgocore.Style{
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignCenter,
			Gap:        6,
		},
		Children: []nsgocore.Node{
			renderGalleryHeaderActions(ws, tr),
			renderDesktopLayoutDropdown(cx, host, ws, tr),
		},
	}
}

func (desktopLayout) ShowFilterBar(_ *Workspace) bool {
	return true
}

func (desktopLayout) RenderBottomBar(_ *nsgocore.Scope, _ *Host, _ *Workspace) []nsgocore.Node {
	return nil
}

func (desktopLayout) RenderSetupActions(_ *nsgocore.Scope, _ *Host, _ *Workspace, tr *i18n.Bundle, createLib, openLib func()) nsgocore.Node {
	return nsgocore.View{
		Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 10, Margin: nsgocore.Edges{Top: 8}},
		Children: []nsgocore.Node{
			appui.PrimaryButton("setup-create-btn", tr.T("setup.createTitle"), icons.Plus, createLib),
			appui.OutlineButton("setup-open-btn", tr.T("setup.openTitle"), icons.FolderOpen, openLib),
		},
	}
}

func (desktopLayout) RenderPreviewHeaderActions(
	cx *nsgocore.Scope,
	host *Host,
	ws *Workspace,
	tr *i18n.Bundle,
	overlayCtx PreviewOverlayContext,
	cur core.Item,
	kind string,
	_, _ int,
) []nsgocore.Node {
	var actions []nsgocore.Node

	if ws != nil {
		if overrideID := ws.PreviewPluginOverride(); overrideID != "" {
			if nativePl, webPl := host.MatchPreviewOverride(overrideID, cur); nativePl != nil || webPl != nil {
				pl := nativePl
				if pl == nil {
					pl = webPl
				}
				colors := ui.ColorsOf(cx)
				label := pl.Manifest.Name
				actions = append(actions, nsgocore.View{
					TestID: "preview-override-exit",
					Label:  label,
					Role:   nsgocore.RoleButton,
					Style: nsgocore.Style{
						Direction:    nsgocore.Row,
						AlignItems:   nsgocore.AlignCenter,
						Height:       nsgocore.Pt(26),
						Padding:      nsgocore.Symmetric(0, 9),
						CornerRadius: 13,
						BorderWidth:  1,
						Gap:          6,
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{
							Background:  colors.Accent().Faded(0.14),
							BorderColor: colors.Accent().Faded(0.32),
							Hover:       &nsgocore.Style{Background: colors.Accent().Faded(0.22)},
						}
					},
					OnPress: func(nsgocore.PressEvent) {
						ws.SetPreviewPluginOverride("")
					},
					Children: []nsgocore.Node{
						appui.Text(label, 11.5, ui.Medium, colors.Accent),
						icons.Node(icons.X, 12, colors.Accent),
					},
				})
			}
		}
	}

	if previewSupportsZoom(host, ws, cur, kind) {
		actions = append(actions,
			appui.IconButton(appui.IconButtonSpec{TestID: "preview-zoom-out", Icon: icons.ZoomOut, Label: tr.T("workspace.zoomOut"), IconSize: 16, OnPress: ws.PreviewZoomOut}),
			renderPreviewZoomDropdown(cx, host, ws, tr),
			appui.IconButton(appui.IconButtonSpec{TestID: "preview-zoom-in", Icon: icons.ZoomIn, Label: tr.T("workspace.zoomIn"), IconSize: 16, OnPress: ws.PreviewZoomIn}),
		)
	}

	return appendPreviewOverlayAndCloseActions(cx, ws, tr, overlayCtx, actions)
}

var previewZoomPresets = []struct {
	value float64
	label string
	id    string
}{
	{0.20, "20%", "20"},
	{0.25, "25%", "25"},
	{0.50, "50%", "50"},
	{0.75, "75%", "75"},
	{1.00, "100%", "100"},
	{2.00, "200%", "200"},
	{3.00, "300%", "300"},
	{4.00, "400%", "400"},
	{6.00, "600%", "600"},
	{8.00, "800%", "800"},
}

func renderPreviewZoomDropdown(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	open := nsgocore.NewSignal(cx, false)
	zoomTr, zoomOrigin, zoomStart, zoomEnd := overlayPopupMotion(cx, host, ws, nsgocore.PlaceBottom, nsgocore.AlignCenter)

	menuRow := func(testID, label string, active func() bool, onSelect func()) nsgocore.Node {
		return nsgocore.View{
			TestID: testID,
			Label:  label,
			Role:   nsgocore.RoleButton,
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Height:       nsgocore.Pt(28),
				Padding:      nsgocore.Symmetric(0, 8),
				CornerRadius: 6,
				Gap:          8,
			},
			StyleFunc: func() nsgocore.Style {
				if active != nil && active() {
					return nsgocore.Style{Background: colors.Pressed()}
				}
				return nsgocore.Style{
					Background: nsgocore.Transparent,
					Hover:      &nsgocore.Style{Background: colors.Hover()},
				}
			},
			OnPress: func(nsgocore.PressEvent) {
				open.Set(false)
				onSelect()
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{Width: nsgocore.Pt(14), AlignItems: nsgocore.AlignCenter, JustifyContent: nsgocore.JustifyCenter},
					Children: []nsgocore.Node{
						nsgocore.Show{
							When: func() bool { return active != nil && active() },
							Then: func(*nsgocore.Scope) nsgocore.Node {
								return icons.Node(icons.Check, 12, colors.Text)
							},
						},
					},
				},
				nsgocore.Text{
					Content:  label,
					MaxLines: 1,
					Style:    nsgocore.Style{FontSize: 12, FlexGrow: 1},
					StyleFunc: func() nsgocore.Style {
						if active != nil && active() {
							return nsgocore.Style{Color: colors.Text(), FontWeight: ui.Medium}
						}
						return nsgocore.Style{Color: colors.Text(), FontWeight: ui.Regular}
					},
				},
			},
		}
	}

	items := make([]nsgocore.Node, 0, len(previewZoomPresets)+2)
	items = append(items,
		menuRow("preview-fit", tr.T("zoom.fitToWindow"), func() bool {
			return math.Abs(ws.previewZoom.Get()-1.0) < 0.005
		}, ws.PreviewResetZoom),
		appui.HairlineDivider(cx, nsgocore.Symmetric(4, 4)),
	)
	for _, preset := range previewZoomPresets {
		p := preset
		items = append(items, menuRow("preview-zoom-preset-"+p.id, p.label, func() bool {
			return math.Abs(ws.previewZoom.Get()-p.value) < 0.005
		}, func() {
			ws.PreviewSetZoom(p.value)
		}))
	}

	return base.Popover{
		TestID:       "preview-zoom-menu",
		Open:         open.Get,
		Placement:    nsgocore.PlaceBottom,
		Align:        nsgocore.AlignCenter,
		Offset:       4,
		Margin:       8,
		OnOpenChange: func(v bool, _ base.Reason) { open.Set(v) },
		Style: nsgocore.Style{
			Height:         nsgocore.Pt(28),
			MinWidth:       nsgocore.Pt(48),
			Padding:        nsgocore.Symmetric(0, 10),
			CornerRadius:   8,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
		},
		StyleFunc: func() nsgocore.Style {
			if open.Get() {
				return nsgocore.Style{Background: colors.Pressed()}
			}
			return nsgocore.Style{
				Background: nsgocore.Transparent,
				Hover:      &nsgocore.Style{Background: colors.Hover()},
			}
		},
		PopupStyle: nsgocore.Style{
			Width:           nsgocore.Pt(148),
			Padding:         nsgocore.All(6),
			CornerRadius:    10,
			BorderWidth:     1,
			Gap:             2,
			TransformOrigin: zoomOrigin,
			Transition:      zoomTr,
		},
		PopupStyleFunc: func() nsgocore.Style {
			t, o, _, _ := overlayPopupMotion(cx, host, ws, nsgocore.PlaceBottom, nsgocore.AlignCenter)
			st := overlayPopupStyle(cx, host, ws, 10)
			st.TransformOrigin = o
			st.Transition = t
			return st
		},
		StartingStyle: zoomStart,
		EndingStyle:   zoomEnd,
		Trigger: nsgocore.View{
			TestID: "preview-zoom-menu-btn",
			Label:  tr.T("zoom.selectPreset"),
			Style:  nsgocore.Style{AlignItems: nsgocore.AlignCenter, JustifyContent: nsgocore.JustifyCenter},
			Children: []nsgocore.Node{
				nsgocore.Text{
					ContentFunc: func() string { return fmt.Sprintf("%d%%", int(ws.previewZoom.Get()*100+0.5)) },
					MaxLines:    1,
					Style:       nsgocore.Style{FontSize: 12, FontWeight: ui.Medium, TextAlign: nsgocore.TextAlignCenter},
					StyleFunc:   appui.Colored(colors.Text),
				},
			},
		},
		Children: items,
	}
}

func (desktopLayout) PreviewContainerStyle(_ *nsgocore.Scope, colors ui.Colors) nsgocore.Style {
	return nsgocore.Style{Background: colors.Background()}
}

func (desktopLayout) SettingsOptions(_ *Host) (func() bool, bool) {
	return func() bool { return false }, false
}

func (desktopLayout) RenderSettingsView(cx *nsgocore.Scope, host *Host, _ *Workspace, tr *i18n.Bundle, params settingsShellParams) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	shellLayout := appui.ShellLayoutPlain
	if host != nil && host.prefs != nil {
		p := host.prefs.Get()
		shellLayout = appui.ResolveShellLayout(appui.ShellLayout(p.ShellLayout), p.ExperimentalInsetUI)
	}
	insetUI := shellLayout == appui.ShellLayoutInset

	searchPadTop := nsgocore.Points(4)
	if runtime.GOOS == "linux" || runtime.GOOS == "windows" {
		searchPadTop = 8
	}
	searchBox := nsgocore.View{
		Style: nsgocore.Style{Padding: nsgocore.Edges{Top: searchPadTop, Right: 10, Bottom: 8, Left: 10}},
		Children: []nsgocore.Node{
			settingsNavSearch(cx, glassFlag(cx, host, nil), "settings-search", tr.T("settings.search"), params.Query.Get, params.Query.Set),
		},
	}

	settingsSidebar := buildSettingsSidebar(cx, params.Categories, params.Category, params.Query, params.OnSelectNav, params.MCPRunning)
	sidebarFooter := []nsgocore.Node{buildSettingsSidebarFooter(cx, host)}

	backTestID := "settings-nav-back"
	backLabel := tr.T("common.back")
	canBack := params.CanGoBack
	onBack := params.OnGoBack
	if params.Subpage != nil {
		if params.Subpage.BackTestID != "" {
			backTestID = params.Subpage.BackTestID
		}
		if params.Subpage.BackLabel != "" {
			backLabel = params.Subpage.BackLabel
		}
		canBack = func() bool { return true }
		onBack = params.Subpage.OnBack
	}

	glass := glassFlag(cx, host, nil)
	headerLeading := nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		if glass() {
			return nsgocore.View{
				Style: nsgocore.Style{
					Direction:  nsgocore.Row,
					AlignItems: nsgocore.AlignCenter,
					Gap:        0,
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{
							Width:      nsgocore.Pt(1),
							Height:     nsgocore.Pt(16),
							Margin:     nsgocore.Symmetric(0, 2),
							FlexShrink: nsgocore.NoShrink,
						},
						StyleFunc: func() nsgocore.Style {
							return nsgocore.Style{Background: colors.Text().Faded(0.18)}
						},
					},
					appui.GlassIconButton(cx, backTestID, backLabel, icons.ChevronLeft, 28, 16, func() bool { return canBack != nil && !canBack() }, onBack),
					appui.GlassIconButton(cx, "settings-nav-forward", tr.T("common.forward"), icons.ChevronRight, 28, 16, func() bool { return params.CanGoForward != nil && !params.CanGoForward() }, params.OnGoForward),
				},
			}
		}
		return settingsHistoryPill(cx, canBack, params.CanGoForward, backTestID, backLabel, tr.T("common.forward"), onBack, params.OnGoForward)
	})

	headerTitle := appui.Textf(func() string {
		if strings.TrimSpace(params.Query.Get()) != "" {
			return tr.T("common.search")
		}
		if params.Subpage != nil {
			return params.Subpage.Title
		}
		if idx := selectedSettingsCategoryIndex(params.Categories, params.Category.Get()); idx >= 0 {
			return params.Categories[idx].Title
		}
		return tr.T("settings.title")
	}, 16, ui.Semibold, colors.Text)

	var headerContent []nsgocore.Node
	if params.Subpage != nil && params.Subpage.ParentTitle != "" && strings.TrimSpace(params.Query.Get()) == "" {
		headerContent = append(headerContent, appui.Text(params.Subpage.ParentTitle+" /", 12.5, ui.Medium, colors.Muted))
	}
	headerContent = append(headerContent, headerTitle)

	var headerActions []nsgocore.Node
	if params.HeaderTrailing != nil {
		headerActions = append(headerActions, params.HeaderTrailing)
	}

	contentNode := renderDesktopSettingsContent(cx, params.Categories, params.Category, params.Query, tr.T("contextMenu.noResults"))

	shell := appui.DesktopWindowLayout(cx, appui.DesktopShellSpec{
		TestID:              "settings-surface",
		InsetUI:             insetUI,
		ShellLayout:         shellLayout,
		Sidebar:             []nsgocore.Node{searchBox, settingsSidebar},
		SidebarFooter:       sidebarFooter,
		Header:              appui.HeaderSlot{Leading: []nsgocore.Node{headerLeading}, Content: headerContent, Actions: headerActions},
		Content:             []nsgocore.Node{contentNode},
		SidebarOpen:         params.SidebarOpen.Get,
		OnToggleSidebar:     func() { params.SidebarOpen.Set(!params.SidebarOpen.Get()) },
		DefaultSidebarWidth: defaultSidebarW,
		MinSidebarWidth:     minSidebarW,
		MaxSidebarWidth:     maxSidebarW,
		ToggleLabel:         tr.T("common.toggleSidebar"),
		Glass:               glass,
		MotionMode: func() appui.MotionMode {
			if host == nil || host.prefs == nil {
				return appui.MotionDefault
			}
			return appui.MotionMode(host.prefs.Get().MotionMode)
		},
	})

	children := make([]nsgocore.Node, 0, 1+len(params.Dialogs))
	children = append(children, shell)
	children = append(children, params.Dialogs...)
	return nsgocore.View{
		TestID:   "settings-view",
		Style:    ui.FillRest,
		Children: children,
	}
}

func buildSettingsSidebarFooter(cx *nsgocore.Scope, host *Host) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	var iconNode nsgocore.Node
	if host != nil && len(host.assets.AppIcon) > 0 {
		iconNode = nsgocore.Image{
			Source: nsgocore.ImageSource{Data: host.assets.AppIcon},
			Style: nsgocore.Style{
				Width:        nsgocore.Pt(16),
				Height:       nsgocore.Pt(16),
				CornerRadius: 4,
				FlexShrink:   nsgocore.NoShrink,
			},
		}
	} else {
		iconNode = icons.Node(icons.Sparkles, 14, colors.Accent)
	}
	return nsgocore.View{
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifySpaceBetween,
			Padding:        nsgocore.Symmetric(10, 14),
			Borders:        nsgocore.Edges{Top: 1},
		},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{BorderColors: nsgocore.EdgeColors{Top: settingsDividerColor(cx)}}
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
				Children: []nsgocore.Node{
					iconNode,
					appui.Text("Bowerbird", 11.5, ui.Medium, colors.Muted),
				},
			},
			nsgocore.Text{
				Content: settingsAppVersion,
				MaxLines: 1,
				Style:   nsgocore.Style{FontSize: 10.5, FontFamily: ui.Mono},
				StyleFunc: appui.Colored(colors.Faint),
			},
		},
	}
}

func selectedSettingsCategoryIndex(categories []ui.SettingsCategory, id string) int {
	for i, c := range categories {
		if c.ID == id {
			return i
		}
	}
	if len(categories) == 0 {
		return -1
	}
	return 0
}

func buildSettingsSidebar(
	cx *nsgocore.Scope,
	categories []ui.SettingsCategory,
	categorySig, querySig *nsgocore.Signal[string],
	onSelect func(string),
	mcpRunning func() bool,
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	items := make([]nsgocore.Node, 0, len(categories))
	for _, c := range categories {
		cat := c
		if cat.Placeholder != nil {
			continue
		}
		isActive := func() bool {
			return selectedSettingsCategoryIndex(categories, categorySig.Get()) >= 0 &&
				categories[selectedSettingsCategoryIndex(categories, categorySig.Get())].ID == cat.ID
		}
		badgeBg := settingsCategoryColor(cat.ID)
		rowChildren := make([]nsgocore.Node, 0, 3)
		if cat.Icon != nil {
			rowChildren = append(rowChildren, nsgocore.View{
				Style: nsgocore.Style{
					Width:          nsgocore.Pt(21),
					Height:         nsgocore.Pt(21),
					CornerRadius:   6,
					BorderCurve:    nsgocore.BorderCurveContinuous,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
					FlexShrink:     nsgocore.NoShrink,
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{Background: badgeBg}
				},
				Children: []nsgocore.Node{
					appui.Icon(cat.Icon, 12, func() nsgocore.Color {
						return nsgocore.RGB(0xFFFFFF)
					}),
				},
			})
		}
		rowChildren = append(rowChildren, nsgocore.Text{
			Content:  cat.Title,
			MaxLines: 1,
			Style:    nsgocore.Style{FontSize: 13, FlexGrow: 1, FlexShrink: nsgocore.Shrink(1), MinWidth: nsgocore.Pt(0)},
			StyleFunc: func() nsgocore.Style {
				if isActive() {
					return nsgocore.Style{Color: colors.Text(), FontWeight: ui.Medium}
				}
				return nsgocore.Style{Color: colors.Text(), FontWeight: ui.Regular}
			},
		})
		if cat.ID == "mcp" && mcpRunning != nil {
			rowChildren = append(rowChildren, nsgocore.Show{
				When: mcpRunning,
				Then: func(*nsgocore.Scope) nsgocore.Node {
					return nsgocore.View{
						Style: nsgocore.Style{
							Width:        nsgocore.Pt(6),
							Height:       nsgocore.Pt(6),
							CornerRadius: 3,
							FlexShrink:   nsgocore.NoShrink,
						},
						StyleFunc: func() nsgocore.Style {
							return nsgocore.Style{Background: settingsSuccessColor(cx)}
						},
					}
				},
			})
		}

		items = append(items, nsgocore.View{
			TestID: "settings-nav-" + cat.ID,
			Label:  cat.Title,
			Role:   nsgocore.RoleButton,
			OnPress: func(nsgocore.PressEvent) {
				if onSelect != nil {
					onSelect(cat.ID)
				} else {
					categorySig.Set(cat.ID)
				}
				querySig.Set("")
			},
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Gap:          9,
				Height:       nsgocore.Pt(settingsNavItemHeight),
				Padding:      nsgocore.Symmetric(0, 8),
				CornerRadius: 8,
				BorderCurve:  nsgocore.BorderCurveContinuous,
			},
			StyleFunc: func() nsgocore.Style {
				if isActive() {
					return nsgocore.Style{Background: colors.Hover()}
				}
				return nsgocore.Style{
					Hover: &nsgocore.Style{Background: colors.Hover()},
				}
			},
			Children: rowChildren,
		})
	}
	return nsgocore.Scroll{
		Style: ui.FillRest,
		Children: []nsgocore.Node{
			nsgocore.View{
				Style:    nsgocore.Style{Padding: nsgocore.Edges{Top: 2, Right: 10, Bottom: 10, Left: 10}, Gap: 2},
				Children: items,
			},
		},
	}
}

func renderDesktopSettingsContent(
	cx *nsgocore.Scope,
	categories []ui.SettingsCategory,
	categorySig, querySig *nsgocore.Signal[string],
	emptyText string,
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return nsgocore.Scroll{
		Style: ui.FillRest,
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{
					Width:      nsgocore.Pct(100),
					AlignItems: nsgocore.AlignCenter,
				},
				Children: []nsgocore.Node{
					nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
						query := strings.TrimSpace(querySig.Get())
						searching := query != ""
						results := ui.SearchSettings(categories, query)
						selected := selectedSettingsCategoryIndex(categories, categorySig.Get())

						type groupBucket struct {
							category ui.SettingsCategory
							group    ui.SettingsGroup
							items    []ui.SettingsItem
						}
						var buckets []groupBucket
						for _, r := range results {
							if !searching && r.Category != selected {
								continue
							}
							cat := categories[r.Category]
							grp := cat.Groups[r.Group]
							item := grp.Items[r.Item]
							if len(buckets) == 0 || buckets[len(buckets)-1].category.ID != cat.ID || buckets[len(buckets)-1].group.ID != grp.ID {
								buckets = append(buckets, groupBucket{category: cat, group: grp})
							}
							buckets[len(buckets)-1].items = append(buckets[len(buckets)-1].items, item)
						}

						var sections []nsgocore.Node
						lastCatID := ""
						for _, b := range buckets {
							if b.category.ID != lastCatID {
								if searching && len(categories) > 1 {
									title := appui.Text(b.category.Title, 13.5, ui.Semibold, colors.Muted)
									title.Role = nsgocore.RoleHeader
									title.Style.Padding = nsgocore.Edges{Left: 4, Top: 4}
									sections = append(sections, title)
								}
								if b.category.Description != "" {
									desc := appui.Text(b.category.Description, 12.5, ui.Regular, colors.Muted)
									desc.Style.Padding = nsgocore.Symmetric(0, 4)
									sections = append(sections, desc)
								}
								lastCatID = b.category.ID
							}

							var secChildren []nsgocore.Node
							if b.group.Title != "" || len(b.group.Actions) > 0 {
								title := appui.Text(b.group.Title, 13, ui.Semibold, colors.Text)
								title.Style.FlexGrow = 1
								title.Style.FlexShrink = nsgocore.Shrink(1)
								headRow := nsgocore.View{
									Style: nsgocore.Style{
										Direction:  nsgocore.Row,
										AlignItems: nsgocore.AlignCenter,
										Gap:        8,
										Padding:    nsgocore.Symmetric(0, 4),
									},
									Children: append([]nsgocore.Node{title}, b.group.Actions...),
								}
								secChildren = append(secChildren, headRow)
							}

							compact := b.category.ID == "shortcuts"
							var cardRows []nsgocore.Node
							flushCard := func() {
								if len(cardRows) == 0 {
									return
								}
								secChildren = append(secChildren, settingsCardRows(cx, cardRows))
								cardRows = nil
							}

							for _, item := range b.items {
								testID := "settings-" + b.category.ID + "-" + item.ID
								if item.Content != nil {
									if isBareSettingsItem(b.category.ID, item.ID) {
										flushCard()
										secChildren = append(secChildren, nsgocore.View{TestID: testID, Children: []nsgocore.Node{item.Content}})
									} else {
										wrapped := nsgocore.View{
											TestID: testID,
											Style: nsgocore.Style{
												Padding: nsgocore.Symmetric(settingsRowPadY, settingsRowPadX),
											},
											Children: []nsgocore.Node{item.Content},
										}
										cardRows = append(cardRows, wrapped)
									}
								} else {
									cardRows = append(cardRows, renderDesktopSettingsRow(cx, item, testID, compact))
								}
							}
							flushCard()

							sections = append(sections, nsgocore.View{
								Style:    nsgocore.Style{Gap: 8},
								Children: secChildren,
							})
						}

						if len(sections) == 0 {
							sections = append(sections, nsgocore.View{
								Style:    nsgocore.Style{Padding: nsgocore.All(16), AlignItems: nsgocore.AlignCenter},
								Children: []nsgocore.Node{appui.Text(emptyText, 13, ui.Regular, colors.Muted)},
							})
						}

						return nsgocore.View{
							Style: nsgocore.Style{
								Width:    nsgocore.Pct(100),
								MaxWidth: nsgocore.Pt(settingsContentMaxW),
								Padding:  nsgocore.Edges{Top: 6, Right: 24, Bottom: 28, Left: 24},
								Gap:      20,
							},
							Children: sections,
						}
					}),
				},
			},
		},
	}
}

func renderDesktopSettingsRow(cx *nsgocore.Scope, item ui.SettingsItem, testID string, compact bool) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	titleSize := nsgocore.Points(13.5)
	minH := settingsRowMinHeight
	padY := settingsRowPadY
	if compact {
		titleSize = 13
		minH = settingsRowCompactH
		padY = 8
	}
	var texts []nsgocore.Node
	if item.Title != "" {
		texts = append(texts, appui.Text(item.Title, titleSize, ui.Medium, colors.Text))
	}
	if item.Description != "" {
		desc := appui.Text(item.Description, 11.5, ui.Regular, colors.Muted)
		desc.Style.LineHeight = 16
		texts = append(texts, desc)
	}
	var textNode nsgocore.Node = nsgocore.View{
		Style:    nsgocore.Style{FlexGrow: 1, FlexShrink: nsgocore.Shrink(1), MinWidth: nsgocore.Pt(0), Gap: 2},
		Children: texts,
	}
	if item.Leading != nil {
		textNode = nsgocore.View{
			Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 12, FlexGrow: 1, FlexShrink: nsgocore.Shrink(1), MinWidth: nsgocore.Pt(0)},
			Children: []nsgocore.Node{
				nsgocore.View{Style: nsgocore.Style{FlexShrink: nsgocore.NoShrink}, Children: []nsgocore.Node{item.Leading}},
				textNode,
			},
		}
	}
	children := []nsgocore.Node{textNode}
	if item.Control != nil {
		children = append(children, nsgocore.View{Style: nsgocore.Style{FlexShrink: nsgocore.NoShrink}, Children: []nsgocore.Node{item.Control}})
	}
	style := nsgocore.Style{
		MinHeight: nsgocore.Pt(minH),
		Padding:   nsgocore.Symmetric(padY, settingsRowPadX),
		Gap:       14,
	}
	if !item.Stacked {
		style.Direction = nsgocore.Row
		style.AlignItems = nsgocore.AlignCenter
	}
	return nsgocore.View{TestID: testID, Style: style, Children: children}
}
