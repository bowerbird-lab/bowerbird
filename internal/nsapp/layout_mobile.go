package nsapp

import (
	"fmt"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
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
			renderMobileLibrarySwitcherSheet(cx, host, ws),
			renderMobileBatchActionSheet(cx, host, ws),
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

func (mobileLayout) RenderGalleryHeaderContent(cx *nsgocore.Scope, _ *Host, ws *Workspace, tr *i18n.Bundle, _ func(float64)) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return nsgocore.Show{
		When: ws.IsMobileSelectMode,
		Then: func(*nsgocore.Scope) nsgocore.Node {
			return nsgocore.View{
				TestID: "mobile-select-header",
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
					FlexGrow:       1,
					Height:         nsgocore.Pt(40),
					MinWidth:       nsgocore.Pt(0),
					PointerEvents:  nsgocore.PointerEventsBoxNone,
				},
				Children: []nsgocore.Node{
					mobileHeaderTextPill(colors, "mobile-select-cancel", tr.T("common.cancel"), false, ws.ExitMobileSelectMode),
					nsgocore.Text{
						ContentFunc: func() string {
							return tr.Tf("mobile.selectedCount", map[string]any{"count": len(ws.selectedIDs.Get())})
						},
						Style: nsgocore.Style{FontSize: 15.5, FontWeight: ui.Semibold},
						StyleFunc: func() nsgocore.Style {
							return nsgocore.Style{Color: resolveMobilePalette(colors).fg1}
						},
					},
					nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
						total := len(ws.items.Get())
						sel := len(ws.selectedIDs.Get())
						allSelected := total > 0 && sel >= total
						label := tr.T("mobile.selectAll")
						if allSelected {
							label = tr.T("mobile.deselectAll")
						}
						return mobileHeaderTextPill(colors, "mobile-select-all", label, true, func() {
							if allSelected {
								ws.ClearSelection()
							} else {
								ws.SelectAll()
							}
						})
					}),
				},
			}
		},
		Else: func(*nsgocore.Scope) nsgocore.Node {
			return nsgocore.View{
				TestID: "gallery-header-content",
				Style: nsgocore.Style{
					Direction:     nsgocore.Row,
					AlignItems:    nsgocore.AlignCenter,
					FlexGrow:      1,
					Height:        nsgocore.Pt(40),
					MinWidth:      nsgocore.Pt(0),
					Padding:       nsgocore.Edges{Left: 2, Right: 4},
					PointerEvents: nsgocore.PointerEventsNone,
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{
							Direction:  nsgocore.Row,
							AlignItems: nsgocore.AlignBaseline,
							Gap:        6,
							MinWidth:   nsgocore.Pt(0),
							FlexShrink: nsgocore.Shrink(1),
						},
						Children: []nsgocore.Node{
							nsgocore.Text{
								TestID:   "mobile-header-title",
								MaxLines: 1,
								ContentFunc: func() string {
									return mobileNavTitle(ws, tr)
								},
								Style: nsgocore.Style{
									FontSize:      17,
									FontWeight:    ui.Semibold,
									LetterSpacing: -0.35,
									FlexShrink:    nsgocore.Shrink(1),
								},
								StyleFunc: func() nsgocore.Style {
									return nsgocore.Style{Color: resolveMobilePalette(colors).fg1}
								},
							},
							nsgocore.Text{
								TestID: "mobile-header-count",
								ContentFunc: func() string {
									return formatMobileCount(mobileNavCount(ws))
								},
								Style: nsgocore.Style{
									FontSize:   12,
									FlexShrink: nsgocore.NoShrink,
								},
								StyleFunc: func() nsgocore.Style {
									return nsgocore.Style{Color: resolveMobilePalette(colors).fg3}
								},
							},
						},
					},
				},
			}
		},
	}
}

func mobileHeaderTextPill(colors ui.Colors, testID, text string, accent bool, onPress func()) nsgocore.Node {
	return nsgocore.View{
		TestID: testID,
		Label:  text,
		Role:   nsgocore.RoleButton,
		Style: nsgocore.Style{
			Height:         nsgocore.Pt(40),
			Padding:        nsgocore.Symmetric(0, 14),
			CornerRadius:   999,
			BorderWidth:    0.5,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			PointerEvents:  nsgocore.PointerEventsAuto,
			Shadows:        []nsgocore.BoxShadow{{Offset: nsgocore.Point{Y: 2}, Blur: 8, Color: nsgocore.RGBA(0, 0.08)}},
			Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.7)},
		},
		StyleFunc: func() nsgocore.Style {
			p := resolveMobilePalette(colors)
			return nsgocore.Style{
				Background:  p.pillBg,
				BorderColor: p.borderSubtle,
			}
		},
		OnPress: func(nsgocore.PressEvent) {
			if onPress != nil {
				onPress()
			}
		},
		Children: []nsgocore.Node{
			nsgocore.Text{
				Content: text,
				Style:   nsgocore.Style{FontSize: 13.5, FontWeight: ui.Medium},
				StyleFunc: func() nsgocore.Style {
					p := resolveMobilePalette(colors)
					fg := p.fg1
					if accent {
						fg = p.accentText
					}
					return nsgocore.Style{Color: fg}
				},
			},
		},
	}
}

func (mobileLayout) RenderGalleryHeaderActions(cx *nsgocore.Scope, _ *Host, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	cycleLayout := func() {
		cur := ws.prefs.Get().LayoutMode
		next := gallery.ModeJustified
		switch cur {
		case gallery.ModeGrid:
			next = gallery.ModeJustified
		case gallery.ModeJustified:
			next = gallery.ModeList
		default:
			next = gallery.ModeGrid
		}
		ws.SavePrefs(func(pf *Prefs) { pf.LayoutMode = next })
	}
	return nsgocore.Show{
		When: func() bool { return !ws.IsMobileSelectMode() },
		Then: func(*nsgocore.Scope) nsgocore.Node {
			return nsgocore.View{
				Style: nsgocore.Style{
					Direction:  nsgocore.Row,
					AlignItems: nsgocore.AlignCenter,
					Gap:        2,
				},
				Children: []nsgocore.Node{
					renderGalleryHeaderActions(ws, tr),
					nsgocore.Show{
						When: func() bool { return ws.nav.Get() != NavTrash },
						Then: func(*nsgocore.Scope) nsgocore.Node {
							return nsgocore.View{
								TestID: "mobile-layout-toggle",
								Label:  tr.T("contextMenu.layout"),
								Role:   nsgocore.RoleButton,
								Style: nsgocore.Style{
									Width:          nsgocore.Pt(36),
									Height:         nsgocore.Pt(36),
									CornerRadius:   999,
									AlignItems:     nsgocore.AlignCenter,
									JustifyContent: nsgocore.JustifyCenter,
									Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.65)},
								},
								OnPress: func(nsgocore.PressEvent) { cycleLayout() },
								Children: []nsgocore.Node{
									nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
										p := resolveMobilePalette(colors)
										ic := icons.LayoutGrid()
										switch ws.prefs.Get().LayoutMode {
										case gallery.ModeList:
											ic = icons.List()
										case gallery.ModeJustified:
											ic = icons.Columns3()
										}
										return nsgocore.Icon{
											SVG:   ic,
											Style: nsgocore.Style{Width: nsgocore.Pt(17), Height: nsgocore.Pt(17), Color: p.fg1},
										}
									}),
								},
							}
						},
					},
					nsgocore.Show{
						When: func() bool { return ws.prefs.Get().LayoutMode != gallery.ModeFreeform },
						Then: func(*nsgocore.Scope) nsgocore.Node {
							return nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
								p := resolveMobilePalette(colors)
								filtersOpen := ws.IsMobileFiltersOpen()
								activeCnt := activeFilterCount(ws.filters.Get())
								active := filtersOpen || activeCnt > 0
								if !active {
									return nsgocore.View{
										TestID: "mobile-filters-toggle",
										Label:  tr.T("filters.title"),
										Role:   nsgocore.RoleButton,
										Style: nsgocore.Style{
											Width:          nsgocore.Pt(36),
											Height:         nsgocore.Pt(36),
											CornerRadius:   999,
											AlignItems:     nsgocore.AlignCenter,
											JustifyContent: nsgocore.JustifyCenter,
											Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.65)},
										},
										OnPress: func(nsgocore.PressEvent) { ws.ToggleMobileFilters() },
										Children: []nsgocore.Node{
											nsgocore.Icon{
												SVG:   icons.ListFilter(),
												Style: nsgocore.Style{Width: nsgocore.Pt(17), Height: nsgocore.Pt(17), Color: p.fg1},
											},
										},
									}
								}
								white := nsgocore.RGB(0xFFFFFF)
								pillKids := []nsgocore.Node{
									nsgocore.Icon{
										SVG:   icons.ListFilter(),
										Style: nsgocore.Style{Width: nsgocore.Pt(14), Height: nsgocore.Pt(14), Color: white},
									},
									nsgocore.Text{
										Content: tr.T("mobile.filterBtn"),
										Style:   nsgocore.Style{FontSize: 12, FontWeight: ui.Medium, Color: white},
									},
								}
								if activeCnt > 0 {
									pillKids = append(pillKids, nsgocore.View{
										Style: nsgocore.Style{
											MinWidth:       nsgocore.Pt(16),
											Height:         nsgocore.Pt(16),
											Padding:        nsgocore.Symmetric(0, 4),
											CornerRadius:   999,
											Background:     nsgocore.RGBA(0xFFFFFF, 0.24),
											AlignItems:     nsgocore.AlignCenter,
											JustifyContent: nsgocore.JustifyCenter,
										},
										Children: []nsgocore.Node{
											nsgocore.Text{
												Content: fmt.Sprintf("%d", activeCnt),
												Style:   nsgocore.Style{FontSize: 10.5, FontWeight: ui.Semibold, Color: white},
											},
										},
									})
								}
								return nsgocore.View{
									TestID: "mobile-filters-toggle",
									Label:  tr.T("filters.title"),
									Role:   nsgocore.RoleButton,
									Style: nsgocore.Style{
										Direction:      nsgocore.Row,
										AlignItems:     nsgocore.AlignCenter,
										Gap:            5,
										Height:         nsgocore.Pt(36),
										Padding:        nsgocore.Symmetric(0, 11),
										CornerRadius:   999,
										Background:     p.accent,
										Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.84)},
									},
									OnPress: func(nsgocore.PressEvent) { ws.ToggleMobileFilters() },
									Children: pillKids,
								}
							})
						},
					},
				},
			}
		},
	}
}

func (mobileLayout) ShowFilterBar(ws *Workspace) bool {
	return ws.IsMobileFiltersOpen()
}

func (mobileLayout) RenderBottomBar(cx *nsgocore.Scope, host *Host, ws *Workspace) []nsgocore.Node {
	return []nsgocore.Node{
		langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
			p := resolveMobilePalette(ui.ColorsOf(cx))
			return nsgocore.Show{
				When: ws.IsMobileSelectMode,
				Then: func(*nsgocore.Scope) nsgocore.Node {
					batchBtn := func(testID, label string, iconFn func() *nsgocore.SVG, danger bool, onPress func()) nsgocore.Node {
						fg := p.fg2
						if danger {
							fg = p.danger
						}
						return nsgocore.View{
							TestID: testID,
							Label:  label,
							Role:   nsgocore.RoleButton,
							Style: nsgocore.Style{
								AlignItems:     nsgocore.AlignCenter,
								JustifyContent: nsgocore.JustifyCenter,
								Gap:            3,
								FlexGrow:       1,
								FlexBasis:      nsgocore.Pt(0),
								Height:         nsgocore.Pt(48),
								CornerRadius:   10,
								Pressed:        &nsgocore.Style{Background: p.surf2},
							},
							OnPress: func(nsgocore.PressEvent) {
								if onPress != nil {
									onPress()
								}
							},
							Children: []nsgocore.Node{
								nsgocore.Icon{
									SVG:   iconFn(),
									Style: nsgocore.Style{Width: nsgocore.Pt(18), Height: nsgocore.Pt(18), Color: fg},
								},
								nsgocore.Text{
									Content: label,
									Style:   nsgocore.Style{FontSize: 10.5, FontWeight: ui.Medium, Color: fg},
								},
							},
						}
					}

					return nsgocore.View{
						TestID: "mobile-batch-bar",
						Style: nsgocore.Style{
							Width:          nsgocore.Pct(100),
							Height:         nsgocore.Pt(58),
							Padding:        nsgocore.Symmetric(0, 6),
							CornerRadius:   16,
							BorderWidth:    0.5,
							Direction:      nsgocore.Row,
							AlignItems:     nsgocore.AlignCenter,
							JustifyContent: nsgocore.JustifySpaceAround,
							PointerEvents:  nsgocore.PointerEventsAuto,
							Shadows:        []nsgocore.BoxShadow{{Offset: nsgocore.Point{Y: 8}, Blur: 24, Color: nsgocore.RGBA(0, 0.14)}},
						},
						StyleFunc: func() nsgocore.Style {
							return nsgocore.Style{
								Background:  p.pillBg,
								BorderColor: p.borderSubtle,
							}
						},
						Children: []nsgocore.Node{
							batchBtn("mobile-batch-tag", tr.T("mobile.batchTag"), icons.Tag, false, func() {
								if len(ws.selectedIDs.Get()) > 0 {
									ws.SetMobileBatchSheet("tag")
								}
							}),
							batchBtn("mobile-batch-folder", tr.T("mobile.batchFolder"), icons.Folder, false, func() {
								if len(ws.selectedIDs.Get()) > 0 {
									ws.SetMobileBatchSheet("folder")
								}
							}),
							batchBtn("mobile-batch-favorite", tr.T("mobile.batchFavorite"), icons.Heart, false, func() {
								sel := ws.selectedIDs.Get()
								if len(sel) == 0 || ws.svc == nil {
									return
								}
								for _, id := range sel {
									_, _ = ws.svc.ToggleFavorite(id)
								}
								ws.RefreshAll()
								ws.Toast(ui.ToastSuccess, tr.T("mobile.favorited"))
							}),
							batchBtn("mobile-batch-share", tr.T("mobile.batchShare"), icons.Share2, false, func() {
								sel := ws.selectedIDs.Get()
								if len(sel) == 0 {
									return
								}
								ws.CopyItemIDs(sel, tr)
							}),
							batchBtn("mobile-batch-delete", tr.T("mobile.batchDelete"), icons.Trash, true, func() {
								if len(ws.selectedIDs.Get()) > 0 {
									ws.RequestDeleteSelected()
									ws.ExitMobileSelectMode()
								}
							}),
						},
					}
				},
				Else: func(*nsgocore.Scope) nsgocore.Node {
					return nsgocore.Show{
						When: func() bool {
							return ws.IsMobileSearchExpanded() || strings.TrimSpace(ws.searchQuery.Get()) != ""
						},
						Then: func(cx *nsgocore.Scope) nsgocore.Node {
							return nsgocore.View{
								TestID: "mobile-bottom-search",
								Style: nsgocore.Style{
									Width:         nsgocore.Pct(100),
									Height:        nsgocore.Pt(50),
									Padding:       nsgocore.Edges{Left: 14, Right: 6, Top: 5, Bottom: 5},
									CornerRadius:  999,
									BorderWidth:   1.5,
									Direction:     nsgocore.Row,
									AlignItems:    nsgocore.AlignCenter,
									Gap:           8,
									PointerEvents: nsgocore.PointerEventsAuto,
									Shadows:       []nsgocore.BoxShadow{{Offset: nsgocore.Point{Y: 8}, Blur: 24, Color: nsgocore.RGBA(0x0078D6, 0.16)}},
								},
								StyleFunc: func() nsgocore.Style {
									return nsgocore.Style{
										Background:  p.pillBg,
										BorderColor: p.accent,
									}
								},
								Children: []nsgocore.Node{
									nsgocore.Icon{
										SVG:   icons.Search(),
										Style: nsgocore.Style{Width: nsgocore.Pt(17), Height: nsgocore.Pt(17), Color: p.accent, FlexShrink: nsgocore.NoShrink},
									},
									nsgocore.View{
										Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
										Children: []nsgocore.Node{
											glassSearchInput(cx, host, ws, appui.InputSpec{
												TestID:      "header-search",
												Ref:         ws.searchRef,
												Placeholder: tr.T("header.searchPlaceholder"),
												Value:       ws.searchQuery.Get,
												OnChange:    ws.SetSearch,
												OnSubmit:    ws.SetSearch,
												FullWidth:   true,
											}),
										},
									},
									nsgocore.View{
										TestID: "header-clear-search",
										Label:  tr.T("common.close"),
										Role:   nsgocore.RoleButton,
										Style: nsgocore.Style{
											Width:          nsgocore.Pt(38),
											Height:         nsgocore.Pt(38),
											CornerRadius:   999,
											Background:     p.surf2,
											AlignItems:     nsgocore.AlignCenter,
											JustifyContent: nsgocore.JustifyCenter,
											FlexShrink:     nsgocore.NoShrink,
											Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.7)},
										},
										OnPress: func(nsgocore.PressEvent) {
											if strings.TrimSpace(ws.searchQuery.Get()) != "" {
												ws.SetSearch("")
											}
											ws.SetMobileSearchExpanded(false)
										},
										Children: []nsgocore.Node{
											nsgocore.Icon{
												SVG:   icons.X(),
												Style: nsgocore.Style{Width: nsgocore.Pt(15), Height: nsgocore.Pt(15), Color: p.fg2},
											},
										},
									},
								},
							}
						},
						Else: func(*nsgocore.Scope) nsgocore.Node {
							dockTab := func(testID, label string, iconFn func() *nsgocore.SVG, active func() bool, onPress func()) nsgocore.Node {
								return nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
									isActive := active != nil && active()
									fg := p.fg3
									bg := nsgocore.Transparent
									kids := []nsgocore.Node{}
									padH := nsgocore.Points(0)
									width := nsgocore.Pt(40)
									if isActive {
										fg = p.fg1
										bg = p.surf2
										padH = 14
										width = nsgocore.Length{}
										kids = append(kids,
											nsgocore.Icon{SVG: iconFn(), Style: nsgocore.Style{Width: nsgocore.Pt(17), Height: nsgocore.Pt(17), Color: fg}},
											nsgocore.Text{Content: label, Style: nsgocore.Style{FontSize: 12.5, FontWeight: ui.Medium, Color: fg}},
										)
									} else {
										kids = append(kids,
											nsgocore.Icon{SVG: iconFn(), Style: nsgocore.Style{Width: nsgocore.Pt(17), Height: nsgocore.Pt(17), Color: fg}},
										)
									}
									return nsgocore.View{
										TestID: testID,
										Label:  label,
										Role:   nsgocore.RoleButton,
										Style: nsgocore.Style{
											Direction:      nsgocore.Row,
											AlignItems:     nsgocore.AlignCenter,
											JustifyContent: nsgocore.JustifyCenter,
											Gap:            6,
											Width:          width,
											Height:         nsgocore.Pt(40),
											Padding:        nsgocore.Symmetric(0, padH),
											CornerRadius:   999,
											Background:     bg,
											Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.72)},
										},
										OnPress: func(nsgocore.PressEvent) {
											if onPress != nil {
												onPress()
											}
										},
										Children: kids,
									}
								})
							}

							return nsgocore.View{
								Style: nsgocore.Style{
									Direction:     nsgocore.Row,
									AlignItems:    nsgocore.AlignCenter,
									Gap:           10,
									PointerEvents: nsgocore.PointerEventsBoxNone,
								},
								Children: []nsgocore.Node{
									nsgocore.View{
										TestID: "mobile-bottom-pill",
										Style: nsgocore.Style{
											Direction:     nsgocore.Row,
											AlignItems:    nsgocore.AlignCenter,
											Gap:           4,
											Height:        nsgocore.Pt(50),
											Padding:       nsgocore.All(5),
											CornerRadius:  999,
											BorderWidth:   0.5,
											PointerEvents: nsgocore.PointerEventsAuto,
											Shadows: []nsgocore.BoxShadow{
												{Offset: nsgocore.Point{Y: 8}, Blur: 24, Color: nsgocore.RGBA(0, 0.14)},
												{Offset: nsgocore.Point{Y: 2}, Blur: 6, Color: nsgocore.RGBA(0, 0.06)},
											},
										},
										StyleFunc: func() nsgocore.Style {
											return nsgocore.Style{
												Background:  p.pillBg,
												BorderColor: p.borderSubtle,
											}
										},
										Children: []nsgocore.Node{
											dockTab("mobile-dock-library", tr.T("mobile.tabGallery"), icons.LayoutGrid, func() bool {
												return ws.nav.Get() != NavTags
											}, func() {
												ws.Navigate(NavAll, "")
											}),
											dockTab("mobile-dock-tags", tr.T("mobile.tabTags"), icons.Tag, func() bool {
												return ws.nav.Get() == NavTags
											}, func() {
												ws.Navigate(NavTags, "")
											}),
											dockTab("mobile-dock-search", tr.T("common.search"), icons.Search, nil, func() {
												ws.SetMobileSearchExpanded(true)
												if ws.searchRef != nil {
													ws.searchRef.Focus()
												}
											}),
										},
									},
									nsgocore.View{
										TestID: "mobile-dock-import",
										Label:  tr.T("mobile.importAction"),
										Role:   nsgocore.RoleButton,
										Style: nsgocore.Style{
											Width:          nsgocore.Pt(50),
											Height:         nsgocore.Pt(50),
											CornerRadius:   999,
											Background:     p.btnPrimaryBg,
											AlignItems:     nsgocore.AlignCenter,
											JustifyContent: nsgocore.JustifyCenter,
											FlexShrink:     nsgocore.NoShrink,
											PointerEvents:  nsgocore.PointerEventsAuto,
											Shadows:        []nsgocore.BoxShadow{{Offset: nsgocore.Point{Y: 6}, Blur: 18, Color: nsgocore.RGBA(0, 0.16)}},
											Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.84)},
										},
										OnPress: func(nsgocore.PressEvent) {
											ws.PickAndImportFiles()
										},
										Children: []nsgocore.Node{
											nsgocore.Icon{
												SVG:   icons.Plus(),
												Style: nsgocore.Style{Width: nsgocore.Pt(20), Height: nsgocore.Pt(20), Color: p.btnPrimaryFg},
											},
										},
									},
								},
							}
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
	actions = append(actions, appui.GhostIconButton("inspector-toggle", icons.Info, tr.T("inspector.title"), 0, ws.ToggleInspector))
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
