package nsapp

import (
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/pkg/applogic"
	"bowerbird/pkg/gallery"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type mobileLayout struct{}

func (mobileLayout) IsMobile() bool { return true }

func (mobileLayout) RenderMainView(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	return nsgocore.View{
		Style: ui.FillRest,
		Children: []nsgocore.Node{
			nsgocore.Show{
				When: func() bool { return mobileWelcomeVisible(host, ws) },
				Then: func(cx *nsgocore.Scope) nsgocore.Node {
					return WelcomeView(host, ws)(cx)
				},
				Else: func(cx *nsgocore.Scope) nsgocore.Node {
					return nsgocore.Show{
						When: func() bool {
							if ws.peerRev != nil {
								_ = ws.peerRev.Get()
							}
							if ws.IsRemote() {
								return false
							}
							if store := host.PeerStore(); store != nil && store.ActiveID() != "" {
								return false
							}
							return ws.library.Get() == nil
						},
						Then: func(cx *nsgocore.Scope) nsgocore.Node {
							return SetupView(host, ws)(cx)
						},
						Else: func(cx *nsgocore.Scope) nsgocore.Node {
							return renderWorkspaceShell(cx, host, ws)
						},
					}
				},
			},
			renderMobilePageOverlay(cx, host, ws),
			renderWorkspaceModals(cx, host, ws),
			appui.ContextMenuHost(cx, ws.contextMenu, appui.ContextMenuHostOptions{
				Glass:      func() bool { return liquidGlassEnabled(cx, host, ws) },
				MotionMode: ws.MotionMode,
				BackLabel:  func() string { return host.Translator().T("common.back") },
			}),
			ui.Toasts{Toaster: ws.toaster, Placement: ui.ToastBottomEnd},
		},
	}
}

func (mobileLayout) RenderGalleryHeaderContent(cx *nsgocore.Scope, _ *Host, ws *Workspace, _ *i18n.Bundle, _ func(float64)) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return nsgocore.View{
		TestID: "gallery-header-content",
		Style: nsgocore.Style{
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignCenter,
			FlexGrow:   1,
			MinWidth:   nsgocore.Pt(0),
		},
		Children: []nsgocore.Node{
			nsgocore.Show{
				When: func() bool { return ws.nav.Get() == NavFolder && ws.folderID.Get() != "" },
				Then: func(*nsgocore.Scope) nsgocore.Node {
					return nsgocore.Text{
						MaxLines: 1,
						ContentFunc: func() string {
							if f, ok := ws.FolderIndex().ByID[ws.folderID.Get()]; ok {
								return f.Name
							}
							return ""
						},
						Style:     nsgocore.Style{FontSize: 15, FontWeight: ui.Semibold, FlexShrink: nsgocore.Shrink(1)},
						StyleFunc: ui.Colored(colors.Text),
					}
				},
			},
			nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}},
		},
	}
}

func (mobileLayout) RenderGalleryHeaderActions(_ *nsgocore.Scope, _ *Host, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	return nsgocore.View{
		Style: nsgocore.Style{
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignCenter,
			Gap:        6,
		},
		Children: []nsgocore.Node{
			renderGalleryHeaderActions(ws, tr),
			nsgocore.Show{
				When: func() bool { return ws.prefs.Get().LayoutMode != gallery.ModeFreeform },
				Then: func(*nsgocore.Scope) nsgocore.Node {
					return appui.IconButton(appui.IconButtonSpec{
						TestID:   "mobile-filters-toggle",
						Icon:     icons.SlidersHorizontal,
						Label:    tr.T("filters.title"),
						Variant:  ui.IconButtonGhost,
						Selected: func() bool { return ws.IsMobileFiltersOpen() || applogic.HasActiveFilters(ws.filters.Get()) },
						OnPress:  ws.ToggleMobileFilters,
					})
				},
			},
		},
	}
}

func (mobileLayout) ShowFilterBar(ws *Workspace) bool {
	return ws.IsMobileFiltersOpen()
}

func (mobileLayout) RenderBottomBar(cx *nsgocore.Scope, host *Host, ws *Workspace) []nsgocore.Node {
	searchExpanded := nsgocore.NewSignal(cx, strings.TrimSpace(ws.searchQuery.Get()) != "")

	return []nsgocore.Node{
		langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
			return nsgocore.Show{
				When: searchExpanded.Get,
				Then: func(cx *nsgocore.Scope) nsgocore.Node {
					return nsgocore.View{
						TestID: "mobile-bottom-search",
						Style: nsgocore.Style{
							Direction:  nsgocore.Row,
							AlignItems: nsgocore.AlignCenter,
							Gap:        6,
						},
						Children: []nsgocore.Node{
							glassSearchInput(cx, host, ws, appui.InputSpec{
								TestID:      "header-search",
								Ref:         ws.searchRef,
								Placeholder: tr.T("header.searchPlaceholder"),
								Value:       ws.searchQuery.Get,
								OnChange:    ws.SetSearch,
								OnSubmit:    ws.SetSearch,
								Width:       210,
							}),
							appui.GhostIconButton("header-clear-search", icons.X, tr.T("common.close"), 36, func() {
								if strings.TrimSpace(ws.searchQuery.Get()) != "" {
									ws.SetSearch("")
								}
								searchExpanded.Set(false)
							}),
						},
					}
				},
				Else: func(cx *nsgocore.Scope) nsgocore.Node {
					return nsgocore.View{
						Style: nsgocore.Style{
							Direction:  nsgocore.Row,
							AlignItems: nsgocore.AlignCenter,
							Gap:        8,
						},
						Children: []nsgocore.Node{
							appui.IconButton(appui.IconButtonSpec{
								TestID:   "mobile-dock-library",
								Icon:     icons.LayoutGrid,
								Label:    tr.T("nav.all"),
								Variant:  ui.IconButtonGhost,
								Size:     40,
								Selected: func() bool { return ws.nav.Get() == NavAll },
								OnPress: func() {
									ws.Navigate(NavAll, "")
								},
							}),
							appui.InspectorToggle(tr.T("inspector.title"), ws.ToggleInspector),
							appui.IconButton(appui.IconButtonSpec{
								TestID:   "mobile-dock-search",
								Icon:     icons.Search,
								Label:    tr.T("common.search"),
								Variant:  ui.IconButtonGhost,
								Size:     40,
								Selected: func() bool { return true },
								OnPress: func() {
									searchExpanded.Set(true)
									if ws.searchRef != nil {
										ws.searchRef.Focus()
									}
								},
							}),
						},
					}
				},
			}
		}),
	}
}

func (mobileLayout) RenderSetupActions(_ *nsgocore.Scope, _ *Host, ws *Workspace, tr *i18n.Bundle, openLib func()) nsgocore.Node {
	return nsgocore.View{
		Style: nsgocore.Style{Direction: nsgocore.Column, Gap: 10, Margin: nsgocore.Edges{Top: 8}},
		Children: []nsgocore.Node{
			appui.Button(appui.ButtonSpec{
				TestID:    "setup-create-btn",
				Text:      tr.T("setup.createTitle"),
				Icon:      icons.Plus,
				Variant:   ui.ButtonPrimary,
				FullWidth: true,
				OnPress:   func() { ws.createLibOpen.Set(true) },
			}),
			appui.Button(appui.ButtonSpec{
				TestID:    "setup-open-btn",
				Text:      tr.T("setup.openTitle"),
				Icon:      icons.FolderOpen,
				Variant:   ui.ButtonOutline,
				FullWidth: true,
				OnPress:   openLib,
			}),
			appui.Button(appui.ButtonSpec{
				TestID:    "setup-pair-btn",
				Text:      tr.T("setup.pairComputer"),
				Icon:      icons.Monitor,
				Variant:   ui.ButtonSecondary,
				FullWidth: true,
				OnPress: func() {
					if ws.peersOpen != nil {
						ws.peersOpen.Set(true)
					}
				},
			}),
		},
	}
}

func (mobileLayout) RenderPreviewHeaderActions(
	cx *nsgocore.Scope,
	_ *Host,
	ws *Workspace,
	tr *i18n.Bundle,
	overlayCtx PreviewOverlayContext,
	_ core.Item,
	_ string,
	idx, total int,
) []nsgocore.Node {
	actions := previewBaseNavActions(cx, ws, tr, idx, total)
	return appendPreviewOverlayAndCloseActions(cx, ws, tr, overlayCtx, actions)
}

func (mobileLayout) PreviewContainerStyle(cx *nsgocore.Scope, colors ui.Colors) nsgocore.Style {
	safe := nsgocore.Insets(cx)
	return nsgocore.Style{
		Background: colors.Background(),
		Padding:    nsgocore.Edges{Top: safe.Top, Right: safe.Right, Bottom: safe.Bottom, Left: safe.Left},
	}
}

func (mobileLayout) SettingsOptions(_ *Host) (func() bool, bool) {
	return func() bool { return true }, true
}

func (mobileLayout) RenderSettingsView(cx *nsgocore.Scope, host *Host, _ *Workspace, tr *i18n.Bundle, params settingsShellParams) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	narrowSettings, hideSettingsHeading := (mobileLayout{}).SettingsOptions(host)
	children := make([]nsgocore.Node, 0, 2+len(params.Dialogs))
	if params.Subpage != nil {
		children = append(children, nsgocore.View{
			Style: nsgocore.Style{
				Direction:   nsgocore.Row,
				AlignItems:  nsgocore.AlignCenter,
				Gap:         8,
				Padding:     nsgocore.Edges{Top: 6, Right: 12, Bottom: 6, Left: 8},
				BorderWidth: 0,
			},
			Children: []nsgocore.Node{
				appui.GhostIconButton(
					params.Subpage.BackTestID,
					icons.ChevronLeft,
					params.Subpage.BackLabel,
					0,
					params.Subpage.OnBack,
				),
				ui.Text(params.Subpage.Title, 14, ui.Semibold, colors.Text),
			},
		})
	}
	children = append(children, ui.Settings{
		TestID:            "settings-surface",
		Title:             tr.T("settings.title"),
		SearchLabel:       tr.T("common.search"),
		SearchPlaceholder: tr.T("settings.search"),
		ResultsTitle:      tr.T("common.search"),
		EmptyText:         tr.T("contextMenu.noResults"),
		Categories:        params.Categories,
		Category:          params.Category,
		Query:             params.Query,
		Narrow:            narrowSettings,
		HideHeading:       hideSettingsHeading,
	})
	children = append(children, params.Dialogs...)
	return nsgocore.View{
		TestID: "settings-view",
		Style:  ui.FillRest,
		StyleFunc: func() nsgocore.Style {
			st := nsgocore.Style{Background: colors.Background()}
			if params.Subpage != nil {
				st = st.Merge(params.SubpageBack.PageStyle(cx))
			}
			return st
		},
		Children: children,
	}
}

func renderMobilePageOverlay(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	return nsgocore.Show{
		When: func() bool {
			return host != nil && host.IsMobile() && ws != nil && ws.CurrentMobilePage() != ""
		},
		Then: func(cx *nsgocore.Scope) nsgocore.Node {
			back := appui.BindBack(cx, appui.BackHandlerSpec{
				Takes: func() bool {
					return host != nil && host.IsMobile() && ws != nil && ws.CurrentMobilePage() != ""
				},
				OnBack: func() bool {
					return ws.PopMobilePage()
				},
			})
			return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
				colors := ui.ColorsOf(cx)
				page := ws.CurrentMobilePage()
				var title string
				var body nsgocore.Node
				switch page {
				case "settings":
					title = tr.T("settings.title")
					body = SettingsView(host, ws)(cx)
				case "logs":
					title = tr.T("logs.title")
					body = LogsView(host, ws.svc)(cx)
				case "about":
					title = "About Bowerbird"
					body = AboutView(host)(cx)
				default:
					return nil
				}

				return nsgocore.View{
					Style: nsgocore.Style{
						Position: nsgocore.Absolute,
						Top:      nsgocore.Pt(0),
						Left:     nsgocore.Pt(0),
						Right:    nsgocore.Pt(0),
						Bottom:   nsgocore.Pt(0),
						ZIndex:   40,
					},
					StyleFunc: func() nsgocore.Style {
						if !back.IsActive() {
							return nsgocore.Style{}
						}
						return nsgocore.Style{
							Background: nsgocore.RGBA(0x000000, back.ScrimOpacity(0.18)),
						}
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							TestID: "mobile-page-overlay",
							StyleFunc: func() nsgocore.Style {
								safe := nsgocore.Insets(cx)
								return nsgocore.Style{
									Position:   nsgocore.Absolute,
									Top:        nsgocore.Pt(0),
									Left:       nsgocore.Pt(0),
									Right:      nsgocore.Pt(0),
									Bottom:     nsgocore.Pt(0),
									Padding:    nsgocore.Edges{Top: safe.Top, Bottom: safe.Bottom, Left: safe.Left, Right: safe.Right},
									Background: colors.Background(),
								}.Merge(back.PageStyle(cx))
							},
							Children: []nsgocore.Node{
								nsgocore.View{
									TestID: "mobile-page-header",
									Style: nsgocore.Style{
										Direction:  nsgocore.Row,
										AlignItems: nsgocore.AlignCenter,
										Gap:        8,
										MinHeight:  nsgocore.Pt(44),
										Padding:    nsgocore.Symmetric(4, 10),
										Borders:    nsgocore.Edges{Bottom: 1},
										FlexShrink: nsgocore.NoShrink,
									},
									StyleFunc: func() nsgocore.Style {
										return nsgocore.Style{BorderColor: colors.Border(), Background: colors.Background()}
									},
									Children: []nsgocore.Node{
										appui.GhostIconButton("mobile-page-back", icons.ChevronLeft, tr.T("common.back"), 0, func() {
											ws.PopMobileRoute()
										}),
										ui.Text(title, 15, ui.Semibold, colors.Text),
									},
								},
								nsgocore.View{
									Style:    ui.FillRest,
									Children: []nsgocore.Node{body},
								},
							},
						},
					},
				}
			})
		},
	}
}
