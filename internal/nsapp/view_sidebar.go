package nsapp

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/pkg/applogic"
	"bowerbird/pkg/ingest"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

func pinIcon() *icons.Icon    { return icons.Pin() }
func pinOffIcon() *icons.Icon { return icons.PinOff() }

type railActionDef struct {
	id      string
	testID  string
	label   string
	pageNav string
	icon    func() *icons.Icon
	active  func() bool
	run     func()
}

func railActionDefs(host *Host, ws *Workspace, tr *i18n.Bundle) (map[string]railActionDef, []string) {
	defs := map[string]railActionDef{
		RailItemAll: {
			id:     RailItemAll,
			testID: "rail-nav-library",
			label:  tr.T("sidebar.allItems"),
			icon:   icons.LayoutGrid,
			active: func() bool {
				nav := ws.nav.Get()
				return nav != NavTags && !isPluginPageNav(nav)
			},
			run: func() { ws.Navigate(NavAll, "") },
		},
		RailItemTags: {
			id:     RailItemTags,
			testID: "rail-nav-tags",
			label:  tr.T("sidebar.tags"),
			icon:   icons.Tag,
			active: func() bool { return ws.nav.Get() == NavTags },
			run:    func() { ws.Navigate(NavTags, "") },
		},
		RailItemLogs: {
			id:     RailItemLogs,
			testID: "sidebar-logs-btn",
			label:  tr.T("appMenu.logs"),
			icon:   icons.Terminal,
			active: func() bool { return false },
			run:    func() { _ = ws.svc.OpenLogsWindow() },
		},
	}
	if host == nil {
		return defs, nil
	}
	actions := host.RailPluginActions()
	extraIDs := make([]string, 0, len(actions))
	for _, raw := range actions {
		act := raw
		var iconFn func() *icons.Icon
		if act.IconPath != "" && act.Dir != "" {
			if loaded := host.loadPluginSVG(act.Dir, act.IconPath); loaded != nil {
				ic := icons.FromSVG(loaded)
				iconFn = func() *icons.Icon { return ic }
			}
		}
		if iconFn == nil {
			iconFn = icons.Sparkles
		}
		if act.Type == "page" {
			targetNav := pluginPageNav(act.PluginID, act.PageID)
			defs[act.ID] = railActionDef{
				id:      act.ID,
				testID:  "rail-plugin-" + act.PluginID + "-" + act.ActionID,
				label:   act.Title,
				pageNav: targetNav,
				icon:    iconFn,
				active:  func() bool { return ws.nav.Get() == targetNav },
				run: func() {
					ws.Navigate(targetNav, "")
				},
			}
		} else {
			defs[act.ID] = railActionDef{
				id:     act.ID,
				testID: "rail-plugin-" + act.PluginID + "-" + act.ActionID,
				label:  act.Title,
				icon:   iconFn,
				active: func() bool { return false },
				run: func() {
					_ = host.OpenPluginWindow(act.PluginID, act.WindowID, nil)
				},
			}
		}
		extraIDs = append(extraIDs, act.ID)
	}
	return defs, extraIDs
}

func renderSideRail(cx *nsgocore.Scope, host *Host, ws *Workspace) []nsgocore.Node {
	if host != nil && host.IsMobile() {
		return nil
	}
	return []nsgocore.Node{
		langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
			colors := ui.ColorsOf(cx)
			moreOpen := nsgocore.NewSignal(cx, false)
			dragFromIdx := nsgocore.NewSignal(cx, -1)
			dragDy := nsgocore.NewSignal(cx, 0.0)
			dragTargetIdx := nsgocore.NewSignal(cx, -1)

			const (
				railRowH    = 34.0
				railRowGap  = 2.0
				railRowStep = railRowH + railRowGap
			)

			resetDrag := func() {
				dragFromIdx.Set(-1)
				dragDy.Set(0)
				dragTargetIdx.Set(-1)
			}

			railBtn := func(def railActionDef) nsgocore.Node {
				return nsgocore.View{
					TestID: def.testID,
					Label:  def.label,
					Role:   nsgocore.RoleButton,
					OnPress: func(nsgocore.PressEvent) {
						if def.run != nil {
							def.run()
						}
					},
					Style: nsgocore.Style{
						Width:          nsgocore.Pt(32),
						Height:         nsgocore.Pt(32),
						CornerRadius:   8,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
						BorderWidth:    1,
					},
					StyleFunc: func() nsgocore.Style {
						if def.active != nil && def.active() {
							return nsgocore.Style{
								Background:  colors.Surface(),
								BorderColor: colors.Border(),
							}
						}
						return nsgocore.Style{
							Background:  nsgocore.Transparent,
							BorderColor: nsgocore.Transparent,
							Hover:       &nsgocore.Style{Background: colors.Hover()},
						}
					},
					Children: []nsgocore.Node{
						icons.Node(def.icon, 16, func() nsgocore.Color {
							if def.active != nil && def.active() {
								return colors.Text()
							}
							return colors.Muted()
						}),
					},
				}
			}

			pinnedList := nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
				_ = host.PluginVersion()
				nav := ws.nav.Get()
				defs, extraIDs := railActionDefs(host, ws, tr)
				p := ws.prefs.Get()
				order := resolveRailOrder(p.RailOrder, extraIDs)
				pinned := resolveRailPinned(p.RailOrder, p.RailPinned, extraIDs)
				var btns []nsgocore.Node
				shownActivePage := false
				for _, id := range order {
					if !slices.Contains(pinned, id) {
						continue
					}
					if def, ok := defs[id]; ok {
						if def.pageNav != "" && def.pageNav == nav {
							shownActivePage = true
						}
						btns = append(btns, railBtn(def))
					}
				}
				if !shownActivePage {
					if pl, entry, ok := activePluginPageEntry(host, ws); ok && strings.TrimSpace(entry.NativeEntry) != "" {
						var matched *railActionDef
						for _, id := range order {
							if def, exists := defs[id]; exists && def.pageNav == nav {
								d := def
								matched = &d
								break
							}
						}
						if matched != nil {
							btns = append(btns, railBtn(*matched))
						} else {
							iconFn := icons.Sparkles
							if iconPath := strings.TrimSpace(pl.Manifest.Icon); iconPath != "" && pl.Dir != "" {
								if loaded := host.loadPluginSVG(pl.Dir, iconPath); loaded != nil {
									ic := icons.FromSVG(loaded)
									iconFn = func() *icons.Icon { return ic }
								}
							}
							label := strings.TrimSpace(entry.Title)
							if label == "" {
								label = strings.TrimSpace(pl.Manifest.Name)
							}
							if label == "" {
								label = entry.ID
							}
							targetNav := nav
							btns = append(btns, railBtn(railActionDef{
								id:      "plugin-active:" + pl.Manifest.ID + ":" + entry.ID,
								testID:  "rail-plugin-active-" + pl.Manifest.ID + "-" + entry.ID,
								label:   label,
								pageNav: targetNav,
								icon:    iconFn,
								active:  func() bool { return ws.nav.Get() == targetNav },
								run:     func() { ws.Navigate(targetNav, "") },
							}))
						}
					}
				}
				return nsgocore.View{
					Style:    nsgocore.Style{AlignItems: nsgocore.AlignCenter, Gap: 6},
					Children: btns,
				}
			})

			moreTr, moreOrigin, moreStart, moreEnd := overlayPopupMotion(cx, host, ws, nsgocore.PlaceRight, nsgocore.AlignStart)
			morePopover := base.Popover{
				TestID:    "rail-more-menu",
				Open:      moreOpen.Get,
				Placement: nsgocore.PlaceRight,
				Align:     nsgocore.AlignStart,
				Offset:    8,
				Margin:    8,
				OnOpenChange: func(v bool, _ base.Reason) {
					moreOpen.Set(v)
					if !v {
						resetDrag()
					}
				},
				Style: nsgocore.Style{
					Width:          nsgocore.Pt(32),
					Height:         nsgocore.Pt(32),
					CornerRadius:   8,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
				},
				StyleFunc: func() nsgocore.Style {
					if moreOpen.Get() {
						return nsgocore.Style{Background: colors.Pressed()}
					}
					return nsgocore.Style{
						Background: nsgocore.Transparent,
						Hover:      &nsgocore.Style{Background: colors.Hover()},
					}
				},
				PopupStyle: nsgocore.Style{
					Width:           nsgocore.Pt(236),
					Padding:         nsgocore.All(6),
					CornerRadius:    10,
					BorderWidth:     1,
					Gap:             4,
					TransformOrigin: moreOrigin,
					Transition:      moreTr,
				},
				PopupStyleFunc: func() nsgocore.Style {
					t, o, _, _ := overlayPopupMotion(cx, host, ws, nsgocore.PlaceRight, nsgocore.AlignStart)
					st := overlayPopupStyle(cx, host, ws, 10)
					st.TransformOrigin = o
					st.Transition = t
					return st
				},
				StartingStyle: moreStart,
				EndingStyle:   moreEnd,
				Trigger: nsgocore.View{
					TestID:   "rail-more-btn",
					Label:    tr.T("sidebar.more"),
					Style:    nsgocore.Style{Width: nsgocore.Pt(32), Height: nsgocore.Pt(32), AlignItems: nsgocore.AlignCenter, JustifyContent: nsgocore.JustifyCenter},
					Children: []nsgocore.Node{icons.Node(icons.Ellipsis, 16, colors.Muted)},
				},
				Children: []nsgocore.Node{
					nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
						_ = host.PluginVersion()
						defs, extraIDs := railActionDefs(host, ws, tr)
						p := ws.prefs.Get()
						order := resolveRailOrder(p.RailOrder, extraIDs)
						pinned := resolveRailPinned(p.RailOrder, p.RailPinned, extraIDs)
						rowCount := len(order)
						rows := make([]nsgocore.Node, 0, rowCount)

						for i, rawID := range order {
							rowIdx := i
							id := rawID
							def, ok := defs[id]
							if !ok {
								continue
							}
							isPinned := slices.Contains(pinned, id)
							pinLabel := tr.T("sidebar.pinToRail")
							pinSVG := pinIcon
							pinColor := colors.Faint
							if isPinned {
								pinLabel = tr.T("sidebar.unpinFromRail")
								pinSVG = pinOffIcon
								pinColor = colors.Text
							}

							rowNode := nsgocore.View{
								TestID: "rail-item-" + id,
								Label:  def.label,
								Role:   nsgocore.RoleButton,
								Style: nsgocore.Style{
									Direction:    nsgocore.Row,
									AlignItems:   nsgocore.AlignCenter,
									Height:       nsgocore.Pt(railRowH),
									Padding:      nsgocore.Symmetric(0, 6),
									CornerRadius: 7,
									Gap:          6,
								},
								StyleFunc: func() nsgocore.Style {
									baseStyle := nsgocore.Style{
										Background: nsgocore.Transparent,
										Hover:      &nsgocore.Style{Background: colors.Hover()},
										Cursor:     nsgocore.CursorGrab,
									}
									if def.active != nil && def.active() {
										baseStyle.Background = colors.Pressed()
									}
									from := dragFromIdx.Get()
									if from < 0 {
										return baseStyle
									}
									target := dragTargetIdx.Get()
									if rowIdx == from {
										return nsgocore.Style{
											ZIndex:      10,
											Background:  colors.Surface(),
											BorderWidth: 1,
											BorderColor: colors.Border(),
											Cursor:      nsgocore.CursorGrabbing,
											Transform:   nsgocore.Transform{TranslateY: nsgocore.Points(dragDy.Get())},
											Shadows:     []nsgocore.BoxShadow{{Offset: nsgocore.Point{Y: 4}, Blur: 12, Color: nsgocore.RGBA(0, 0.16)}},
										}
									}
									if from < target && rowIdx > from && rowIdx <= target {
										baseStyle.Transform = nsgocore.Transform{TranslateY: -railRowStep}
									} else if from > target && rowIdx >= target && rowIdx < from {
										baseStyle.Transform = nsgocore.Transform{TranslateY: railRowStep}
									}
									return baseStyle
								},
								PanActivation: nsgocore.PanActivation{ActiveOffsetY: 5},
								OnPan: func(ev nsgocore.PanEvent) {
									dy := float64(ev.Translation.Y)
									switch ev.Phase {
									case nsgocore.GestureBegan:
										dragFromIdx.Set(rowIdx)
										dragDy.Set(dy)
										dragTargetIdx.Set(rowIdx)
									case nsgocore.GestureChanged:
										dragDy.Set(dy)
										target := max(0, min(rowCount-1, rowIdx+int(math.Round(dy/railRowStep))))
										dragTargetIdx.Set(target)
									case nsgocore.GestureEnded:
										from := dragFromIdx.Get()
										if from < 0 {
											from = rowIdx
										}
										target := max(0, min(rowCount-1, from+int(math.Round(dy/railRowStep))))
										resetDrag()
										if from >= 0 && target != from {
											next := slices.Clone(order)
											moved := next[from]
											next = append(next[:from], next[from+1:]...)
											next = append(next[:target], append([]string{moved}, next[target:]...)...)
											ws.SavePrefs(func(pf *Prefs) { pf.RailOrder = next })
										}
									case nsgocore.GestureCancelled:
										resetDrag()
									}
								},
								OnPress: func(nsgocore.PressEvent) {
									moreOpen.Set(false)
									resetDrag()
									if def.run != nil {
										def.run()
									}
								},
								Children: []nsgocore.Node{
									nsgocore.View{
										TestID: "rail-drag-" + id,
										Style: nsgocore.Style{
											Width:          nsgocore.Pt(14),
											Height:         nsgocore.Pt(24),
											AlignItems:     nsgocore.AlignCenter,
											JustifyContent: nsgocore.JustifyCenter,
											Cursor:         nsgocore.CursorGrab,
										},
										Children: []nsgocore.Node{icons.Node(icons.GripVertical, 12, colors.Muted)},
									},
									icons.Node(def.icon, 15, func() nsgocore.Color {
										if def.active != nil && def.active() {
											return colors.Text()
										}
										return colors.Muted()
									}),
									nsgocore.Text{
										Content:   def.label,
										MaxLines:  1,
										Style:     nsgocore.Style{FontSize: 12, FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
										StyleFunc: appui.Colored(colors.Text),
									},
									nsgocore.View{
										TestID: "rail-pin-" + id,
										Label:  pinLabel,
										Role:   nsgocore.RoleButton,
										Style: nsgocore.Style{
											Width:          nsgocore.Pt(24),
											Height:         nsgocore.Pt(24),
											CornerRadius:   6,
											AlignItems:     nsgocore.AlignCenter,
											JustifyContent: nsgocore.JustifyCenter,
										},
										StyleFunc: func() nsgocore.Style {
											return nsgocore.Style{
												Background: nsgocore.Transparent,
												Hover:      &nsgocore.Style{Background: colors.Hover()},
											}
										},
										OnPress: func(nsgocore.PressEvent) {
											curPrefs := ws.prefs.Get()
											curOrder := resolveRailOrder(curPrefs.RailOrder, extraIDs)
											cur := resolveRailPinned(curPrefs.RailOrder, curPrefs.RailPinned, extraIDs)
											if slices.Contains(cur, id) {
												next := make([]string, 0, len(cur))
												for _, x := range cur {
													if x != id {
														next = append(next, x)
													}
												}
												ws.SavePrefs(func(pf *Prefs) {
													pf.RailOrder = curOrder
													pf.RailPinned = next
												})
											} else {
												next := append(slices.Clone(cur), id)
												ws.SavePrefs(func(pf *Prefs) {
													pf.RailOrder = curOrder
													pf.RailPinned = next
												})
											}
										},
										Children: []nsgocore.Node{icons.Node(pinSVG, 13, pinColor)},
									},
								},
							}
							rows = append(rows, rowNode)
						}
						return nsgocore.View{Style: nsgocore.Style{Gap: railRowGap}, Children: rows}
					}),
				},
			}

			return nsgocore.View{
				Style: nsgocore.Style{
					Width:      nsgocore.Pct(100),
					Height:     nsgocore.Pct(100),
					AlignItems: nsgocore.AlignCenter,
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{
							Width:          nsgocore.Pct(100),
							Height:         nsgocore.Pt(appui.PanelHeaderHeight - 1),
							FlexShrink:     nsgocore.NoShrink,
							AlignItems:     nsgocore.AlignCenter,
							JustifyContent: nsgocore.JustifyCenter,
						},
						Children: []nsgocore.Node{
							renderLibrarySwitcher(cx, host, ws, tr, true),
						},
					},
					nsgocore.View{
						Style: nsgocore.Style{
							Width:      nsgocore.Pt(24),
							Height:     nsgocore.Pt(1),
							FlexShrink: nsgocore.NoShrink,
						},
						StyleFunc: appui.Filled(colors.Border),
					},
					nsgocore.View{
						Style: nsgocore.Style{
							FlexGrow:   1,
							Width:      nsgocore.Pct(100),
							AlignItems: nsgocore.AlignCenter,
							Padding:    nsgocore.Edges{Top: 8},
							Gap:        6,
						},
						Children: []nsgocore.Node{
							pinnedList,
							morePopover,
							nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}},
							railBtn(railActionDef{
								id:     "settings",
								testID: "sidebar-settings-btn",
								label:  tr.T("appMenu.settings"),
								icon:   icons.Settings,
								run:    func() { _ = ws.svc.OpenSettingsWindow() },
							}),
						},
					},
				},
			}
		}),
	}
}

func renderMobileLibraryTrigger(cx *nsgocore.Scope, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	p := resolveMobilePalette(ui.ColorsOf(cx))
	return nsgocore.View{
		Style: nsgocore.Style{
			Padding:    nsgocore.Edges{Top: 10, Left: 16, Right: 14, Bottom: 10},
			FlexShrink: nsgocore.NoShrink,
		},
		Children: []nsgocore.Node{
			nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
				activeLib := ws.library.Get()
				name := tr.T("sidebar.noLibrary")
				if activeLib != nil && activeLib.Name != "" {
					name = activeLib.Name
				}
				var subParts []string
				if st := ws.stats.Get(); st != nil {
					subParts = append(subParts, tr.Tf("mobile.libraryCount", map[string]any{"count": formatMobileCount(st.Total)}))
				}
				if ws.IsRemote() {
					if peer := ws.RemotePeer(); peer != nil && peer.Name != "" && peer.Name != name {
						subParts = append(subParts, peer.Name)
					} else {
						subParts = append(subParts, tr.T("mobile.libraryLanOnline"))
					}
				} else {
					subParts = append(subParts, tr.T("mobile.libraryLocal"))
				}
				return nsgocore.View{
					TestID: "sidebar-library-switcher",
					Label:  name,
					Role:   nsgocore.RoleButton,
					Style: nsgocore.Style{
						Direction:    nsgocore.Row,
						AlignItems:   nsgocore.AlignCenter,
						Gap:          10,
						Padding:      nsgocore.Symmetric(9, 10),
						CornerRadius: 12,
						Background:   p.cardBg,
						Pressed:      &nsgocore.Style{Opacity: nsgocore.Alpha(0.75)},
					},
					OnPress: func(nsgocore.PressEvent) {
						ws.SetMobileLibrarySheetOpen(true)
					},
					Children: []nsgocore.Node{
						renderLibraryAvatar(cx, activeLib, 32),
						nsgocore.View{
							Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0), Gap: 2},
							Children: []nsgocore.Node{
								nsgocore.Text{
									Content:  name,
									MaxLines: 1,
									Style: nsgocore.Style{
										FontSize:      15,
										FontWeight:    ui.Semibold,
										LetterSpacing: -0.2,
										Color:         p.fg1,
									},
								},
								nsgocore.Text{
									Content:  strings.Join(subParts, " · "),
									MaxLines: 1,
									Style:    nsgocore.Style{FontSize: 11, Color: p.fg3},
								},
							},
						},
						nsgocore.Icon{
							SVG:   icons.ChevronsUpDown().SVG(p.fg3),
							Style: nsgocore.Style{Width: nsgocore.Pt(14), Height: nsgocore.Pt(14), FlexShrink: nsgocore.NoShrink},
						},
					},
				}
			}),
		},
	}
}

func renderMobilePeerStatusPill(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	p := resolveMobilePalette(ui.ColorsOf(cx))
	return nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
		if ws.peerRev != nil {
			_ = ws.peerRev.Get()
		}
		connected := ws.IsRemote()
		title := tr.T("welcome.connectTitle")
		title = strings.ReplaceAll(title, "\n", " ")
		sub := tr.T("mobile.peerDisconnected")
		dotColor := p.fg3
		dotShadow := []nsgocore.BoxShadow(nil)
		if peer := ws.RemotePeer(); peer != nil {
			title = peer.Name
			if title == "" {
				title = peer.BaseURL
			}
			sub = tr.T("mobile.peerConnected")
			dotColor = p.liveGreen
			dotShadow = []nsgocore.BoxShadow{nsgocore.Ring(2.5, p.liveGreenHalo)}
		} else if host != nil {
			if store := host.PeerStore(); store != nil {
				if peers := store.List(); len(peers) > 0 {
					title = peers[0].Name
					if title == "" {
						title = peers[0].BaseURL
					}
					if connected {
						sub = tr.T("mobile.peerConnected")
						dotColor = p.liveGreen
						dotShadow = []nsgocore.BoxShadow{nsgocore.Ring(2.5, p.liveGreenHalo)}
					}
				}
			}
		}
		return nsgocore.View{
			TestID: "mobile-sidebar-peer-pill",
			Role:   nsgocore.RoleButton,
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Gap:          9,
				Padding:      nsgocore.Symmetric(9, 11),
				CornerRadius: 12,
				Background:   p.cardBg,
				Margin:       nsgocore.Edges{Top: 8, Left: 12, Right: 12, Bottom: 4},
				FlexShrink:   nsgocore.NoShrink,
				Pressed:      &nsgocore.Style{Opacity: nsgocore.Alpha(0.75)},
			},
			OnPress: func(nsgocore.PressEvent) {
				ws.CloseMobileSidebar()
				if ws.peersOpen != nil {
					ws.peersOpen.Set(true)
				}
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{
						Width:        nsgocore.Pt(7.5),
						Height:       nsgocore.Pt(7.5),
						CornerRadius: 999,
						Background:   dotColor,
						Shadows:      dotShadow,
						FlexShrink:   nsgocore.NoShrink,
					},
				},
				nsgocore.View{
					Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0), Gap: 1},
					Children: []nsgocore.Node{
						nsgocore.Text{
							Content:  title,
							MaxLines: 1,
							Style:    nsgocore.Style{FontSize: 12.5, FontWeight: ui.Semibold, Color: p.fg1},
						},
						nsgocore.Text{
							Content:  sub,
							MaxLines: 1,
							Style:    nsgocore.Style{FontSize: 11, Color: p.fg3},
						},
					},
				},
				nsgocore.Icon{
					SVG:   icons.ChevronRight().SVG(p.fg3),
					Style: nsgocore.Style{Width: nsgocore.Pt(14), Height: nsgocore.Pt(14), FlexShrink: nsgocore.NoShrink},
				},
			},
		}
	})
}

func renderSidebar(cx *nsgocore.Scope, host *Host, ws *Workspace) []nsgocore.Node {
	isMobile := host != nil && host.IsMobile()
	return []nsgocore.Node{
		langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
			colors := ui.ColorsOf(cx)
			if isMobile {
				p := resolveMobilePalette(colors)
				return nsgocore.View{
					Style: ui.FillRest,
					Children: []nsgocore.Node{
						renderMobileLibraryTrigger(cx, ws, tr),
						ui.ScrollView{
							TestID:       "sidebar-scroll",
							Style:        ui.FillRest,
							ContentStyle: nsgocore.Style{Gap: 12, Padding: nsgocore.Symmetric(6, 12)},
							Children: []nsgocore.Node{
								nsgocore.View{
									Style: nsgocore.Style{Gap: 2},
									Children: []nsgocore.Node{
										nsgocore.View{
											Style: nsgocore.Style{Padding: nsgocore.Edges{Left: 10, Right: 10, Bottom: 4}},
											Children: []nsgocore.Node{
												nsgocore.Text{
													Content: tr.T("mobile.viewsSection"),
													Style:   nsgocore.Style{FontSize: 11.5, FontWeight: ui.Medium, Color: p.fg3},
												},
											},
										},
										renderSmartNavSection(cx, ws, tr),
									},
								},
								nsgocore.View{
									Style: nsgocore.Style{
										Borders:      nsgocore.Edges{Top: 1},
										BorderColors: nsgocore.EdgeColors{Top: p.borderSubtle},
										Padding:      nsgocore.Edges{Top: 10},
									},
									Children: []nsgocore.Node{
										renderFolderTreeSection(cx, ws, tr),
									},
								},
							},
						},
						renderMobilePeerStatusPill(cx, host, ws, tr),
					},
				}
			}
			if !isMobile && isPluginPageNav(ws.nav.Get()) {
				if hasActivePluginLeftSidebar(host, ws) {
					return renderPluginPageSidebar(cx, host, ws)
				}
				return nil
			}
			topNode := nsgocore.View{
				TestID: "sidebar-lib-header",
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
					Height:         nsgocore.Pt(appui.PanelHeaderHeight),
					Padding:        nsgocore.Symmetric(0, 12),
					FlexShrink:     nsgocore.NoShrink,
				},
				StyleFunc: func() nsgocore.Style {
					if isInsetShell(ws) {
						return nsgocore.Style{}
					}
					return nsgocore.Style{
						Borders:      nsgocore.Edges{Bottom: 1},
						BorderColors: nsgocore.EdgeColors{Bottom: colors.Border()},
					}
				},
				Children: []nsgocore.Node{
					nsgocore.Text{
						ContentFunc: func() string {
							if lib := ws.library.Get(); lib != nil && lib.Name != "" {
								return lib.Name
							}
							return tr.T("sidebar.noLibrary")
						},
						MaxLines:  1,
						Style:     nsgocore.Style{FontSize: 13, FontWeight: ui.Semibold, FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
						StyleFunc: appui.Colored(colors.Text),
					},
				},
			}
			return nsgocore.View{
				Style: ui.FillRest,
				Children: []nsgocore.Node{
					topNode,
					ui.ScrollView{
						TestID: "sidebar-scroll",
						Style:  ui.FillRest,
						EdgeColor: func() nsgocore.Color {
							return appui.SidebarChrome(cx)
						},
						ContentStyle: nsgocore.Style{Gap: 12, Padding: nsgocore.Symmetric(8, 8)},
						Children: []nsgocore.Node{
							renderSmartNavSection(cx, ws, tr),
							renderFolderTreeSection(cx, ws, tr),
						},
					},
				},
			}
		}),
	}
}

func renderSidebarFooter(cx *nsgocore.Scope, host *Host, ws *Workspace) []nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return []nsgocore.Node{
		langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
			p := resolveMobilePalette(colors)
			circleBtn := func(testID, label string, iconFn func() *icons.Icon, onPress func()) nsgocore.Node {
				return nsgocore.View{
					TestID: testID,
					Label:  label,
					Role:   nsgocore.RoleButton,
					Style: nsgocore.Style{
						Width:          nsgocore.Pt(40),
						Height:         nsgocore.Pt(40),
						CornerRadius:   999,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
						FlexShrink:     nsgocore.NoShrink,
						Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.72)},
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{Background: resolveMobilePalette(colors).btnSecondaryBg}
					},
					OnPress: func(nsgocore.PressEvent) {
						if onPress != nil {
							onPress()
						}
					},
					Children: []nsgocore.Node{
						icons.Static(iconFn(), 18, p.fg2),
					},
				}
			}
			return nsgocore.View{
				Style: nsgocore.Style{
					Direction:  nsgocore.Row,
					AlignItems: nsgocore.AlignCenter,
					Width:      nsgocore.Pct(100),
					Gap:        8,
				},
				Children: []nsgocore.Node{
					circleBtn("sidebar-settings-btn", tr.T("appMenu.settings"), icons.Settings, func() {
						_ = ws.svc.OpenSettingsWindow()
					}),
					nsgocore.View{
						TestID: "sidebar-search-pill",
						Label:  tr.T("common.search"),
						Role:   nsgocore.RoleButton,
						Style: nsgocore.Style{
							FlexGrow:     1,
							Height:       nsgocore.Pt(40),
							Padding:      nsgocore.Symmetric(0, 13),
							CornerRadius: 999,
							Direction:    nsgocore.Row,
							AlignItems:   nsgocore.AlignCenter,
							Gap:          7,
							Pressed:      &nsgocore.Style{Opacity: nsgocore.Alpha(0.72)},
						},
						StyleFunc: func() nsgocore.Style {
							return nsgocore.Style{Background: resolveMobilePalette(colors).btnSecondaryBg}
						},
						OnPress: func(nsgocore.PressEvent) {
							ws.CloseMobileSidebar()
							ws.SetMobileSearchExpanded(true)
							if ws.searchRef != nil {
								ws.searchRef.Focus()
							}
						},
						Children: []nsgocore.Node{
							icons.Static(icons.Search(), 15, p.fg3),
							nsgocore.Text{
								Content:   tr.T("common.search"),
								Style:     nsgocore.Style{FontSize: 14},
								StyleFunc: func() nsgocore.Style { return nsgocore.Style{Color: resolveMobilePalette(colors).fg3} },
							},
						},
					},
					circleBtn("sidebar-quick-add-btn", tr.T("mobile.importAction"), icons.Plus, func() {
						ws.CloseMobileSidebar()
						ws.PickAndImportFiles()
					}),
				},
			}
		}),
	}
}

func libraryIconSVG(lib *core.LibraryInfo) func() *icons.Icon {
	if lib == nil {
		return icons.Library
	}
	return icons.LibraryIcon(lib.Icon)
}

func renderLibraryAvatar(cx *nsgocore.Scope, lib *core.LibraryInfo, size nsgocore.Points) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	radius := size * 0.24
	if lib != nil && lib.Icon == core.LibraryIconCustom && lib.Path != "" {
		iconPath := filepath.Join(lib.Path, core.LibraryIconFile)
		if info, err := os.Stat(iconPath); err == nil && !info.IsDir() {
			return nsgocore.View{
				Style: nsgocore.Style{
					Width:        nsgocore.Pt(size),
					Height:       nsgocore.Pt(size),
					CornerRadius: radius,
					Overflow:     nsgocore.Hidden,
				},
				StyleFunc: appui.Filled(colors.Inset),
				Children: []nsgocore.Node{
					nsgocore.Image{
						Source:     nsgocore.Src(iconPath),
						ResizeMode: nsgocore.Cover,
						Style:      nsgocore.Style{Width: nsgocore.Pct(100), Height: nsgocore.Pct(100)},
					},
				},
			}
		}
	}
	return nsgocore.View{
		Style: nsgocore.Style{
			Width:          nsgocore.Pt(size),
			Height:         nsgocore.Pt(size),
			CornerRadius:   radius,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
		},
		StyleFunc: appui.Filled(colors.Inset),
		Children: []nsgocore.Node{
			icons.Node(libraryIconSVG(lib), size*0.54, colors.Text),
		},
	}
}

func renderLibrarySwitcher(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle, compact bool) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	open := nsgocore.NewSignal(cx, false)
	searchSig := nsgocore.NewSignal(cx, "")
	dragFromIdx := nsgocore.NewSignal(cx, -1)
	dragDy := nsgocore.NewSignal(cx, 0.0)
	dragTargetIdx := nsgocore.NewSignal(cx, -1)

	const (
		libRowH    = 36.0
		libRowGap  = 2.0
		libRowStep = libRowH + libRowGap
	)

	resetDrag := func() {
		dragFromIdx.Set(-1)
		dragDy.Set(0)
		dragTargetIdx.Set(-1)
	}
	closePopover := func() {
		open.Set(false)
		searchSig.Set("")
		resetDrag()
	}

	triggerFace := nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		activeLib := ws.library.Get()
		if compact {
			return renderLibraryAvatar(cx, activeLib, 30)
		}
		name := tr.T("sidebar.noLibrary")
		if activeLib != nil && activeLib.Name != "" {
			name = activeLib.Name
		}
		return nsgocore.View{
			Style: nsgocore.Style{
				Direction:  nsgocore.Row,
				AlignItems: nsgocore.AlignCenter,
				Gap:        8,
				FlexGrow:   1,
			},
			Children: []nsgocore.Node{
				renderLibraryAvatar(cx, activeLib, 26),
				nsgocore.Text{
					Content:   name,
					MaxLines:  1,
					Style:     nsgocore.Style{FontSize: 12.5, FontWeight: ui.Semibold, FlexGrow: 1},
					StyleFunc: appui.Colored(colors.Text),
				},
				icons.Node(icons.ChevronsUpDown, 13, colors.Muted),
			},
		}
	})

	actionRow := func(testID, label string, icon func() *icons.Icon, onPress func()) nsgocore.Node {
		return appui.MenuActionRow(cx, testID, label, icon, onPress)
	}

	activeIDOf := func() string {
		if cur := ws.library.Get(); cur != nil {
			return cur.ID
		}
		return ""
	}

	filteredRefs := func() []core.LibraryRef {
		all := ws.OrderedLibraryRefs()
		return applogic.FilterLibraryRefs(all, activeIDOf(), searchSig.Get())
	}

	wrapStyle := nsgocore.Style{Padding: nsgocore.Edges{Top: 6, Left: 8, Right: 8, Bottom: 4}}
	popStyle := nsgocore.Style{
		Width:          nsgocore.Pct(100),
		Height:         nsgocore.Pt(38),
		Padding:        nsgocore.Symmetric(0, 8),
		CornerRadius:   8,
		Direction:      nsgocore.Row,
		AlignItems:     nsgocore.AlignCenter,
		JustifyContent: nsgocore.JustifySpaceBetween,
	}
	placement := nsgocore.PlaceBottom
	if compact {
		wrapStyle = nsgocore.Style{AlignItems: nsgocore.AlignCenter}
		popStyle = nsgocore.Style{
			Width:          nsgocore.Pt(32),
			Height:         nsgocore.Pt(32),
			CornerRadius:   8,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
		}
		placement = nsgocore.PlaceRight
	}

	libTr, libOrigin, libStart, libEnd := overlayPopupMotion(cx, host, ws, placement, nsgocore.AlignStart)
	return nsgocore.View{
		Style: wrapStyle,
		Children: []nsgocore.Node{
			base.Popover{
				TestID:    "sidebar-library-switcher",
				Open:      open.Get,
				Placement: placement,
				Align:     nsgocore.AlignStart,
				Offset:    6,
				Margin:    8,
				OnOpenChange: func(v bool, _ base.Reason) {
					open.Set(v)
					if !v {
						searchSig.Set("")
						resetDrag()
					}
				},
				Style: popStyle,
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
					Width:           nsgocore.Pt(268),
					Padding:         nsgocore.All(0),
					CornerRadius:    10,
					BorderWidth:     1,
					Gap:             0,
					Overflow:        nsgocore.Hidden,
					TransformOrigin: libOrigin,
					Transition:      libTr,
				},
				PopupStyleFunc: func() nsgocore.Style {
					t, o, _, _ := overlayPopupMotion(cx, host, ws, placement, nsgocore.AlignStart)
					st := overlayPopupStyle(cx, host, ws, 10)
					st.TransformOrigin = o
					st.Transition = t
					return st
				},
				StartingStyle: libStart,
				EndingStyle:   libEnd,
				Trigger: triggerFace,
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{
							Direction:  nsgocore.Row,
							AlignItems: nsgocore.AlignCenter,
							Width:      nsgocore.Pct(100),
							Height:     nsgocore.Pt(38),
							Padding:    nsgocore.Symmetric(0, 14),
							Gap:        8,
							Borders:    nsgocore.Edges{Bottom: 1},
						},
						StyleFunc: func() nsgocore.Style {
							return nsgocore.Style{BorderColors: nsgocore.EdgeColors{Bottom: colors.Border()}}
						},
						Children: []nsgocore.Node{
							nsgocore.View{
								Style:    nsgocore.Style{FlexShrink: nsgocore.NoShrink},
								Children: []nsgocore.Node{icons.Node(icons.Search, 14, colors.Muted)},
							},
							nsgocore.View{
								Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
								Children: []nsgocore.Node{
									base.Input{
										TestID:      "switcher-search",
										Placeholder: tr.T("sidebar.searchLibraryPlaceholder"),
										Value:       searchSig.Get,
										OnChange:    searchSig.Set,
										OnSubmit: func(string) {
											vis := filteredRefs()
											if len(vis) == 0 {
												return
											}
											closePopover()
											ws.SwitchLibrary(vis[0].Path)
										},
										Style: nsgocore.Style{
											Width:       nsgocore.Pct(100),
											Height:      nsgocore.Pt(30),
											BorderWidth: 0,
											Background:  nsgocore.Transparent,
											Padding:     nsgocore.All(0),
											FontSize:    12,
										},
										StyleFunc: func() nsgocore.Style {
											return nsgocore.Style{
												Color:            colors.Text(),
												Background:       nsgocore.Transparent,
												BorderColor:      nsgocore.Transparent,
												PlaceholderColor: colors.Faint(),
											}
										},
									},
								},
							},
						},
					},
					nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
						all := ws.OrderedLibraryRefs()
						vis := applogic.FilterLibraryRefs(all, activeIDOf(), searchSig.Get())
						if len(vis) == 0 {
							return nsgocore.View{
								Style:    nsgocore.Style{Padding: nsgocore.Symmetric(10, 8), AlignItems: nsgocore.AlignCenter},
								Children: []nsgocore.Node{appui.Text(tr.T("sidebar.noLibrariesFound"), 11.5, ui.Regular, colors.Muted)},
							}
						}
						canReorder := len(all) > 1 && strings.TrimSpace(searchSig.Get()) == ""
						activeLib := ws.library.Get()
						rowCount := len(vis)
						rows := make([]nsgocore.Node, 0, rowCount)
						for i, ref := range vis {
							rowIdx := i
							r := ref
							isActive := activeLib != nil && (activeLib.ID == r.ID || activeLib.Path == r.Path)
							title := applogic.LibraryRefName(r)
							refLib := &core.LibraryInfo{ID: r.ID, Name: title, Path: r.Path, Icon: r.Icon}
							if isActive && activeLib != nil {
								refLib = activeLib
							}

							var gripNode nsgocore.Node
							if canReorder {
								gripNode = nsgocore.View{
									TestID: "switcher-lib-drag-" + r.ID,
									Style: nsgocore.Style{
										Width:          nsgocore.Pt(14),
										Height:         nsgocore.Pt(24),
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifyCenter,
										Cursor:         nsgocore.CursorGrab,
									},
									Children: []nsgocore.Node{icons.Node(icons.GripVertical, 12, colors.Muted)},
								}
							} else {
								gripNode = nsgocore.View{Style: nsgocore.Style{Width: nsgocore.Pt(14), Height: nsgocore.Pt(24)}}
							}

							rowChildren := []nsgocore.Node{
								gripNode,
								renderLibraryAvatar(cx, refLib, 24),
								nsgocore.Text{
									Content:  title,
									MaxLines: 1,
									Style: nsgocore.Style{
										FontSize:   12,
										FontWeight: map[bool]nsgocore.FontWeight{true: ui.Semibold, false: ui.Regular}[isActive],
										FlexGrow:   1,
									},
									StyleFunc: func() nsgocore.Style {
										return nsgocore.Style{Color: colors.Text()}
									},
								},
							}

							rowDrop := appui.BindUnifiedDropTargetWithPayload(cx, nil, nil,
								func(p appui.ItemDragPayload) bool {
									return !isActive && len(p.ItemIDs) > 0
								},
								func(p appui.ItemDragPayload) {
									if isActive || len(p.ItemIDs) == 0 {
										return
									}
									closePopover()
									ws.RequestCrossLibraryTransfer(p, r.Path, title, "")
								},
							)
							rowNode := nsgocore.View{
								TestID:  "switcher-lib-" + r.ID,
								Label:   title,
								Role:    nsgocore.RoleButton,
								Desktop: rowDrop.DesktopProps(),
								Style: nsgocore.Style{
									Direction:    nsgocore.Row,
									AlignItems:   nsgocore.AlignCenter,
									Height:       nsgocore.Pt(libRowH),
									Padding:      nsgocore.Symmetric(0, 6),
									CornerRadius: 7,
									Gap:          6,
								},
								StyleFunc: func() nsgocore.Style {
									baseStyle := nsgocore.Style{
										Background: nsgocore.Transparent,
										Hover:      &nsgocore.Style{Background: colors.Hover()},
									}
									if rowDrop.Highlighted != nil && rowDrop.Highlighted() {
										baseStyle = nsgocore.Style{
											Background:  colors.Hover(),
											BorderWidth: 1,
											BorderColor: colors.Accent(),
										}
									} else if isActive {
										baseStyle = nsgocore.Style{Background: colors.Pressed()}
									}
									if canReorder {
										baseStyle.Cursor = nsgocore.CursorGrab
									}
									from := dragFromIdx.Get()
									if from < 0 {
										return baseStyle
									}
									target := dragTargetIdx.Get()
									if rowIdx == from {
										return nsgocore.Style{
											ZIndex:      10,
											Background:  colors.Surface(),
											BorderWidth: 1,
											BorderColor: colors.Accent(),
											Cursor:      nsgocore.CursorGrabbing,
											Transform:   nsgocore.Transform{TranslateY: nsgocore.Points(dragDy.Get())},
											Shadows:     []nsgocore.BoxShadow{{Offset: nsgocore.Point{Y: 4}, Blur: 12, Color: nsgocore.RGBA(0, 0.16)}},
										}
									}
									if from < target && rowIdx > from && rowIdx <= target {
										baseStyle.Transform = nsgocore.Transform{TranslateY: -libRowStep}
									} else if from > target && rowIdx >= target && rowIdx < from {
										baseStyle.Transform = nsgocore.Transform{TranslateY: libRowStep}
									}
									return baseStyle
								},
								OnPress: func(nsgocore.PressEvent) {
									closePopover()
									ws.SwitchLibrary(r.Path)
								},
								OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
									menuItems := []desktop.MenuItem{
										{
											Label: tr.T("sidebar.openInNewWindow"),
											OnSelect: func() {
												open.Set(false)
												if host != nil {
													host.OpenNewMainWindow(r.Path)
												}
											},
										},
									}
									if isActive {
										menuItems = append(menuItems,
											desktop.MenuItem{Separator: true},
											desktop.MenuItem{
												Label: tr.T("sidebar.rescanLibrary"),
												OnSelect: func() {
													open.Set(false)
													added, err := ws.svc.RescanLibrary()
													if err != nil {
														ws.Toast(ui.ToastError, err.Error())
														return
													}
													ws.RefreshAll()
													if added > 0 {
														ws.Toast(ui.ToastSuccess, tr.Tf("sidebar.rescanLibraryAdded", map[string]any{"count": added}))
													} else {
														ws.Toast(ui.ToastInfo, tr.T("sidebar.rescanLibraryNone"))
													}
												},
											},
											desktop.MenuItem{
												Label: tr.T("crossLibrary.checkLinksMenu"),
												OnSelect: func() {
													open.Set(false)
													ws.OpenBrokenLinksModal()
												},
											},
										)
									}
									menuItems = append(menuItems,
										desktop.MenuItem{Separator: true},
										desktop.MenuItem{
											Label: tr.T("sidebar.removeLibrary"),
											OnSelect: func() {
												if err := ws.svc.RemoveRecentLibrary(r.Path); err != nil {
													ws.Toast(ui.ToastError, err.Error())
													return
												}
												if isActive {
													remaining := ws.svc.GetRecentLibraryRefs()
													ordered, _ := applogic.OrderLibraryRefs(remaining, nil, ws.prefs.Get().LibraryOrder)
													if len(ordered) > 0 {
														ws.SwitchLibrary(ordered[0].Path)
														return
													}
													closePopover()
													_ = ws.svc.CloseLibrary()
												}
												ws.RefreshAll()
											},
										},
									)
									ws.PopupMenu(menuItems, ev.PagePosition)
								},
								Children: rowChildren,
							}
							if canReorder {
								rowNode.PanActivation = nsgocore.PanActivation{ActiveOffsetY: 5}
								rowNode.OnPan = func(ev nsgocore.PanEvent) {
									dy := float64(ev.Translation.Y)
									switch ev.Phase {
									case nsgocore.GestureBegan:
										dragFromIdx.Set(rowIdx)
										dragDy.Set(dy)
										dragTargetIdx.Set(rowIdx)
									case nsgocore.GestureChanged:
										dragDy.Set(dy)
										target := max(0, min(rowCount-1, rowIdx+int(math.Round(dy/libRowStep))))
										dragTargetIdx.Set(target)
									case nsgocore.GestureEnded:
										from := dragFromIdx.Get()
										if from < 0 {
											from = rowIdx
										}
										target := max(0, min(rowCount-1, from+int(math.Round(dy/libRowStep))))
										resetDrag()
										if from >= 0 && target != from {
											to := target
											if target > from {
												to = target + 1
											}
											ws.ReorderLibrary(from, to)
										}
									case nsgocore.GestureCancelled:
										resetDrag()
									}
								}
							}
							rows = append(rows, rowNode)
						}
						listH := float64(rowCount)*libRowH + float64(max(0, rowCount-1))*libRowGap
						if listH > 260 {
							listH = 260
						}
						return nsgocore.View{
							Style: nsgocore.Style{Width: nsgocore.Pct(100), Padding: nsgocore.All(6)},
							Children: []nsgocore.Node{
								ui.ScrollView{
									Style:        nsgocore.Style{Height: nsgocore.Pt(nsgocore.Points(listH))},
									ContentStyle: nsgocore.Style{Gap: libRowGap},
									Children:     rows,
								},
							},
						}
					}),
					nsgocore.View{
						Style:     nsgocore.Style{Width: nsgocore.Pct(100), Height: nsgocore.Pt(1)},
						StyleFunc: appui.Filled(colors.Border),
					},
					nsgocore.View{
						Style: nsgocore.Style{Width: nsgocore.Pct(100), Padding: nsgocore.All(6), Gap: 2},
						Children: []nsgocore.Node{
							actionRow("switcher-create-new", tr.T("sidebar.createLibrary.action"), icons.FolderPlus, func() {
								closePopover()
								ws.createLibOpen.Set(true)
							}),
							actionRow("switcher-open-existing", tr.T("sidebar.openLibrary"), icons.FolderOpen, func() {
								closePopover()
								if ws.scope == nil {
									return
								}
								ws.scope.PickDirectories(nsgocore.PickDirectoriesOptions{Title: tr.T("sidebar.openLibrary")}, func(dirs []nsgocore.Directory, err error) {
									if err != nil || len(dirs) == 0 || dirs[0].Path == "" {
										return
									}
									ws.SwitchLibrary(dirs[0].Path)
								})
							}),
							actionRow("switcher-new-window", tr.T("sidebar.openInNewWindow"), icons.ExternalLink, func() {
								closePopover()
								if host != nil {
									path := ""
									if activeLib := ws.library.Get(); activeLib != nil {
										path = activeLib.Path
									}
									host.OpenNewMainWindow(path)
								}
							}),
							actionRow("switcher-rescan", tr.T("sidebar.rescanLibrary"), icons.RefreshCw, func() {
								closePopover()
								added, err := ws.svc.RescanLibrary()
								if err != nil {
									ws.Toast(ui.ToastError, err.Error())
									return
								}
								ws.RefreshAll()
								if added > 0 {
									ws.Toast(ui.ToastSuccess, tr.Tf("sidebar.rescanLibraryAdded", map[string]any{"count": added}))
								} else {
									ws.Toast(ui.ToastInfo, tr.T("sidebar.rescanLibraryNone"))
								}
							}),
						},
					},
				},
			},
		},
	}
}

func renderSmartNavSection(cx *nsgocore.Scope, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	itemRow := func(navID, testID, label string, icon func() *icons.Icon, countFn func() int, drop ...appui.DropBinding) nsgocore.Node {
		return appui.SidebarNavButton(
			cx,
			testID,
			label,
			icon,
			func() bool { return ws.nav.Get() == navID },
			countFn,
			func() { ws.Navigate(navID, "") },
			drop...,
		)
	}
	allDrop := ws.DeclareDropTarget(cx, DropTargetSpec{
		Destination: func() ingest.Destination { return ingest.RootDestination() },
	})
	trashDrop := ws.DeclareDropTarget(cx, DropTargetSpec{
		Destination: func() ingest.Destination { return ingest.TrashDestination() },
	})

	return nsgocore.View{
		Style: nsgocore.Style{Gap: 2},
		Children: []nsgocore.Node{
			itemRow(NavAll, "nav-all", tr.T("sidebar.allItems"), icons.LayoutGrid, func() int {
				if st := ws.stats.Get(); st != nil {
					return st.Total
				}
				return 0
			}, allDrop),
			itemRow(NavRecent, "nav-recent", tr.T("sidebar.recent"), icons.Clock, ws.recentCount.Get),
			itemRow(NavUntagged, "nav-untagged", tr.T("sidebar.untagged"), icons.Inbox, func() int {
				if st := ws.stats.Get(); st != nil {
					return st.UntaggedCount
				}
				return 0
			}),
			itemRow(NavUncategorized, "nav-uncategorized", tr.T("sidebar.uncategorized"), icons.FolderOpen, func() int {
				if st := ws.stats.Get(); st != nil {
					return st.UncategorizedCount
				}
				return 0
			}),
			itemRow(NavTags, "nav-tags", tr.T("sidebar.tags"), icons.Tag, func() int { return len(ws.tags.Get()) }),
			itemRow(NavTrash, "nav-trash", tr.T("sidebar.trash"), icons.Trash, ws.trashCount.Get, trashDrop),
		},
	}
}

func folderContextMenu(ws *Workspace, tr *i18n.Bundle, folder core.Folder) []desktop.MenuItem {
	return []desktop.MenuItem{
		{
			Label: tr.T("sidebar.renameMenu"),
			OnSelect: func() {
				ws.renameFolderID.Set(folder.ID)
				ws.folderNameDraft.Set(folder.Name)
				ws.renameFolderOpen.Set(true)
			},
		},
		{
			Label: tr.T("sidebar.newSubfolderMenu"),
			OnSelect: func() {
				ws.createFolderParent.Set(folder.ID)
				ws.folderNameDraft.Set("")
				ws.createFolderOpen.Set(true)
			},
		},
		{Separator: true},
		{
			Label: tr.T("sidebar.deleteFolderMenu"),
			OnSelect: func() {
				if err := ws.svc.DeleteFolder(folder.ID); err != nil {
					ws.Toast(ui.ToastError, err.Error())
					return
				}
				if ws.nav.Get() == NavFolder && ws.folderID.Get() == folder.ID {
					ws.Navigate(NavAll, "")
				}
				ws.RefreshAll()
			},
		},
	}
}

const (
	folderDropInto   = 0
	folderDropBefore = -1
	folderDropAfter  = 1
	folderRowH       = 30.0
)

func classifyFolderDropZone(y float32) int {
	switch {
	case y < folderRowH*0.25:
		return folderDropBefore
	case y > folderRowH*0.75:
		return folderDropAfter
	default:
		return folderDropInto
	}
}

func renderFolderTreeSection(cx *nsgocore.Scope, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	dragFolderID := nsgocore.NewSignal(cx, "")
	dragFolderParentID := nsgocore.NewSignal(cx, "")
	hoverFolderID := nsgocore.NewSignal(cx, "")
	hoverFolderZone := nsgocore.NewSignal(cx, folderDropInto)
	hoverRootHeader := nsgocore.NewSignal(cx, false)
	var folderPointerDown bool
	var folderDragOrigin nsgocore.Point
	var pendingFolderID string
	var pendingParentID string

	resetFolderDrag := func() {
		folderPointerDown = false
		pendingFolderID = ""
		pendingParentID = ""
		dragFolderID.Set("")
		dragFolderParentID.Set("")
		hoverFolderID.Set("")
		hoverFolderZone.Set(folderDropInto)
		hoverRootHeader.Set(false)
	}

	commitFolderDrag := func() {
		dID := dragFolderID.Get()
		dParent := dragFolderParentID.Get()
		if dID == "" {
			resetFolderDrag()
			return
		}
		if hoverRootHeader.Get() && dParent != "" {
			ws.MoveFolderToParent(dID, "")
			resetFolderDrag()
			return
		}
		tID := hoverFolderID.Get()
		zone := hoverFolderZone.Get()
		if tID != "" && tID != dID {
			idx := ws.FolderIndex()
			if target, ok := idx.ByID[tID]; ok {
				if dParent == target.ParentID && zone != folderDropInto {
					ws.ReorderFolder(dID, tID, zone == folderDropAfter)
				} else if ws.FolderCanNest(dID, tID) {
					ws.MoveFolderToParent(dID, tID)
				}
			}
		}
		resetFolderDrag()
	}

	foldersCollapsed := nsgocore.NewSignal(cx, false)
	hoverHeader := nsgocore.NewSignal(cx, false)

	addBtn := nsgocore.View{
		Style: nsgocore.Style{
			Opacity:    nsgocore.Alpha(1),
			FlexShrink: nsgocore.NoShrink,
		},
		StyleFunc: func() nsgocore.Style {
			if hoverHeader.Get() {
				return nsgocore.Style{Opacity: nsgocore.Alpha(1)}
			}
			return nsgocore.Style{Opacity: nsgocore.Alpha(0)}
		},
		Children: []nsgocore.Node{
			appui.GhostIconButton("sidebar-new-folder", icons.FolderPlus, tr.T("sidebar.newFolder"), 22, func() {
				parent := ""
				if ws.nav.Get() == NavFolder {
					parent = ws.folderID.Get()
				}
				ws.createFolderParent.Set(parent)
				ws.folderNameDraft.Set("")
				ws.createFolderOpen.Set(true)
			}),
		},
	}

	return nsgocore.View{
		Style: nsgocore.Style{Gap: 4},
		OnMouseMove: func(ev nsgocore.MouseEvent) {
			if ev.PressedButton != nsgocore.MouseButtonLeft {
				if folderPointerDown || dragFolderID.Get() != "" {
					resetFolderDrag()
				}
				return
			}
			if folderPointerDown && dragFolderID.Get() == "" {
				dx := float64(ev.PagePosition.X - folderDragOrigin.X)
				dy := float64(ev.PagePosition.Y - folderDragOrigin.Y)
				if dx*dx+dy*dy > 16 && pendingFolderID != "" {
					dragFolderID.Set(pendingFolderID)
					dragFolderParentID.Set(pendingParentID)
				}
			}
		},
		OnMouseUp: func(nsgocore.MouseButtonEvent) {
			if dragFolderID.Get() != "" {
				commitFolderDrag()
			} else {
				resetFolderDrag()
			}
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				TestID: "sidebar-folders-header",
				Role:   nsgocore.RoleButton,
				OnPress: func(nsgocore.PressEvent) {
					if dragFolderID.Get() != "" {
						return
					}
					foldersCollapsed.Set(!foldersCollapsed.Get())
				},
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
					Padding:        nsgocore.Edges{Left: 4, Right: 4, Top: 4, Bottom: 4},
					CornerRadius:   6,
					Cursor:         nsgocore.CursorPointer,
				},
				StyleFunc: func() nsgocore.Style {
					colors := ui.ColorsOf(cx)
					if hoverRootHeader.Get() && dragFolderID.Get() != "" && dragFolderParentID.Get() != "" {
						return nsgocore.Style{Background: colors.Accent().Faded(0.16)}
					}
					return nsgocore.Style{
						Background: nsgocore.Transparent,
						Hover:      &nsgocore.Style{Background: colors.Hover()},
					}
				},
				OnMouseEnter: func(nsgocore.MouseEvent) {
					hoverHeader.Set(true)
				},
				OnMouseMove: func(ev nsgocore.MouseEvent) {
					hoverHeader.Set(true)
					if ev.PressedButton != nsgocore.MouseButtonLeft {
						if folderPointerDown || dragFolderID.Get() != "" {
							resetFolderDrag()
						}
						return
					}
					if dragFolderID.Get() != "" && dragFolderParentID.Get() != "" {
						hoverRootHeader.Set(true)
						hoverFolderID.Set("")
					}
				},
				OnMouseLeave: func(nsgocore.MouseEvent) {
					hoverHeader.Set(false)
					hoverRootHeader.Set(false)
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{
							Direction:  nsgocore.Row,
							AlignItems: nsgocore.AlignCenter,
							Gap:        4,
						},
						Children: []nsgocore.Node{
							nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
								colors := ui.ColorsOf(cx)
								ic := icons.ChevronDown
								if foldersCollapsed.Get() {
									ic = icons.ChevronRight
								}
								return icons.Node(ic, 12, colors.Muted)
							}),
							appui.Text(tr.T("sidebar.folders"), 11.5, ui.Semibold, ui.ColorsOf(cx).Muted),
						},
					},
					addBtn,
				},
			},
			nsgocore.Show{
				When: func() bool { return !foldersCollapsed.Get() },
				Then: func(cx *nsgocore.Scope) nsgocore.Node {
					return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
				colors := ui.ColorsOf(cx)
				allFolders := ws.folders.Get()
				if len(allFolders) == 0 {
					return appui.Text(tr.T("sidebar.noFolders"), 12, ui.Regular, colors.Faint)
				}
				idx := ws.FolderIndex()
				expanded := ws.expandedFolders.Get()
				var rows []nsgocore.Node
				var appendFolder func(f core.Folder, depth int)
				appendFolder = func(f core.Folder, depth int) {
					folder := f
					children := idx.Children[folder.ID]
					hasChildren := len(children) > 0
					isExpanded := expanded[folder.ID]
					indent := nsgocore.Points(depth * 14)
					folderDrop := ws.DeclareDropTarget(cx, DropTargetSpec{
						Destination: func() ingest.Destination {
							return ingest.FolderDestination(folder.ID)
						},
					})

					var disclosure nsgocore.Node = nsgocore.View{Style: nsgocore.Style{Width: nsgocore.Pt(18)}}
					if hasChildren {
						chev := icons.ChevronRight
						if isExpanded {
							chev = icons.ChevronDown
						}
						disclosure = appui.GhostIconButton("folder-toggle-"+folder.ID, chev, folder.Name, 18, func() {
							cur := ws.expandedFolders.Get()
							next := make(map[string]bool, len(cur)+1)
							for k, v := range cur {
								next[k] = v
							}
							next[folder.ID] = !cur[folder.ID]
							ws.expandedFolders.Set(next)
						})
					}

					var countFn func() int
					if folder.ItemCount > 0 {
						count := folder.ItemCount
						countFn = func() int { return count }
					}

					reorderIndicator := nsgocore.View{
						PointerEvents: nsgocore.PointerEventsNone,
						StyleFunc: func() nsgocore.Style {
							dID := dragFolderID.Get()
							if dID == "" || dID == folder.ID || hoverFolderID.Get() != folder.ID {
								return nsgocore.Style{Position: nsgocore.Absolute, Height: nsgocore.Pt(0)}
							}
							zone := hoverFolderZone.Get()
							if dragFolderParentID.Get() != folder.ParentID || zone == folderDropInto {
								return nsgocore.Style{Position: nsgocore.Absolute, Height: nsgocore.Pt(0)}
							}
							st := nsgocore.Style{
								Position:     nsgocore.Absolute,
								Left:         nsgocore.Pt(4),
								Right:        nsgocore.Pt(4),
								Height:       nsgocore.Pt(2),
								CornerRadius: 1,
								Background:   colors.Accent(),
							}
							if zone == folderDropAfter {
								st.Bottom = nsgocore.Pt(0)
							} else {
								st.Top = nsgocore.Pt(0)
							}
							return st
						},
					}

					rows = append(rows, nsgocore.View{
						TestID: "folder-" + folder.ID,
						Style: nsgocore.Style{
							Direction:    nsgocore.Row,
							AlignItems:   nsgocore.AlignCenter,
							Padding:      nsgocore.Edges{Left: indent},
							CornerRadius: 7,
							Gap:          2,
						},
						StyleFunc: func() nsgocore.Style {
							if folderDrop.Highlighted() {
								return nsgocore.Style{Background: colors.Accent().Faded(0.16)}
							}
							dID := dragFolderID.Get()
							if dID != "" && dID != folder.ID && hoverFolderID.Get() == folder.ID {
								zone := hoverFolderZone.Get()
								if (zone == folderDropInto || dragFolderParentID.Get() != folder.ParentID) && ws.FolderCanNest(dID, folder.ID) {
									return nsgocore.Style{Background: colors.Accent().Faded(0.16)}
								}
							}
							return nsgocore.Style{Background: nsgocore.Transparent}
						},
						OnMouseDown: func(ev nsgocore.MouseButtonEvent) {
							if ev.Button == nsgocore.MouseButtonLeft {
								folderPointerDown = true
								folderDragOrigin = ev.PagePosition
								pendingFolderID = folder.ID
								pendingParentID = folder.ParentID
							}
						},
						OnMouseMove: func(ev nsgocore.MouseEvent) {
							if ev.PressedButton != nsgocore.MouseButtonLeft {
								if folderPointerDown || dragFolderID.Get() != "" {
									resetFolderDrag()
								}
								return
							}
							dID := dragFolderID.Get()
							if dID != "" && dID != folder.ID {
								hoverRootHeader.Set(false)
								hoverFolderID.Set(folder.ID)
								hoverFolderZone.Set(classifyFolderDropZone(float32(ev.Position.Y)))
							}
						},
						OnPan: func(ev nsgocore.PanEvent) {
							switch ev.Phase {
							case nsgocore.GestureBegan:
								folderPointerDown = false
								pendingFolderID = ""
								pendingParentID = ""
								dragFolderID.Set(folder.ID)
								dragFolderParentID.Set(folder.ParentID)
							case nsgocore.GestureEnded:
								if dragFolderID.Get() != "" {
									commitFolderDrag()
								} else {
									resetFolderDrag()
								}
							case nsgocore.GestureCancelled:
								resetFolderDrag()
							}
						},
						OnFileDragEnter: folderDrop.OnFileDragEnter,
						OnFileDragLeave: folderDrop.OnFileDragLeave,
						OnFileDrop:      folderDrop.OnFileDrop,
						Desktop:         folderDrop.DesktopProps(),
						OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
							ws.PopupMenu(folderContextMenu(ws, tr, folder), ev.PagePosition)
						},
						Children: []nsgocore.Node{
							disclosure,
							appui.SidebarItemButton(
								cx,
								"nav-folder-"+folder.ID,
								strings.TrimSpace(folder.Name),
								icons.Folder,
								func() bool { return ws.nav.Get() == NavFolder && ws.folderID.Get() == folder.ID },
								countFn,
								func() { ws.Navigate(NavFolder, folder.ID) },
							),
							reorderIndicator,
						},
					})

					if hasChildren && isExpanded {
						for _, child := range children {
							appendFolder(child, depth+1)
						}
					}
				}
				for _, root := range idx.Roots {
					appendFolder(root, 0)
				}
				return nsgocore.View{Style: nsgocore.Style{Gap: 2}, Children: rows}
			})
				},
			},
		},
	}
}
