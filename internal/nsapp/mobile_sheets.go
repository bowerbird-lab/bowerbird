package nsapp

import (
	"fmt"
	"strings"

	"bowerbird/internal/i18n"
	"bowerbird/pkg/applogic"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type mobileSurfacePalette struct {
	dark           bool
	bg             nsgocore.Color
	cardBg         nsgocore.Color
	pillBg         nsgocore.Color
	surf2          nsgocore.Color
	fg1            nsgocore.Color
	fg2            nsgocore.Color
	fg3            nsgocore.Color
	borderSubtle   nsgocore.Color
	borderStrong   nsgocore.Color
	btnPrimaryBg   nsgocore.Color
	btnPrimaryFg   nsgocore.Color
	btnSecondaryBg nsgocore.Color
	btnSecondaryFg nsgocore.Color
	accent         nsgocore.Color
	accentTint     nsgocore.Color
	accentText     nsgocore.Color
	danger         nsgocore.Color
	liveGreen      nsgocore.Color
	liveGreenHalo  nsgocore.Color
	liveGreenBg    nsgocore.Color
	liveGreenText  nsgocore.Color
	cardMint       nsgocore.Color
	cardLavender   nsgocore.Color
	cardSand       nsgocore.Color
	scrim          nsgocore.Color
}

func resolveMobilePalette(colors ui.Colors) mobileSurfacePalette {
	bg := colors.Background()
	r, g, b, _ := bg.Components()
	dark := (0.2126*r + 0.7152*g + 0.0722*b) < 0.5

	p := mobileSurfacePalette{
		dark:          dark,
		bg:            bg,
		cardMint:      nsgocore.RGB(0xB8F3B0),
		cardLavender:  nsgocore.RGB(0xD6CEF6),
		cardSand:      nsgocore.RGB(0xEBDBC4),
		liveGreen:     nsgocore.RGB(0x22C55E),
		liveGreenHalo: nsgocore.RGBA(0x22C55E, 0.16),
		danger:        colors.Danger(),
		borderSubtle:  colors.Border(),
		fg1:           colors.Text(),
		fg3:           colors.Muted(),
		scrim:         nsgocore.RGBA(0x000000, 0.36),
	}

	if dark {
		p.cardBg = colors.Surface()
		p.pillBg = ui.Alpha(colors.Surface(), 0.94)
		p.surf2 = nsgocore.RGBA(0xFFFFFF, 0.08)
		p.fg2 = ui.Mix(colors.Text(), colors.Muted(), 0.3)
		p.borderStrong = nsgocore.RGBA(0xFFFFFF, 0.14)
		p.btnPrimaryBg = nsgocore.RGB(0xFFFFFF)
		p.btnPrimaryFg = nsgocore.RGB(0x111111)
		p.btnSecondaryBg = colors.Inset()
		p.btnSecondaryFg = colors.Text()
		p.accent = nsgocore.RGB(0x0A84FF)
		p.accentTint = nsgocore.RGBA(0x0A84FF, 0.20)
		p.accentText = nsgocore.RGB(0x64B5FF)
		p.liveGreenBg = nsgocore.RGBA(0x22C55E, 0.20)
		p.liveGreenText = nsgocore.RGB(0x86EFAC)
		p.scrim = nsgocore.RGBA(0x000000, 0.52)
	} else {
		p.cardBg = nsgocore.RGB(0xF4F5F7)
		p.pillBg = ui.Alpha(colors.Surface(), 0.94)
		p.surf2 = nsgocore.RGBA(0x000000, 0.068)
		p.fg2 = nsgocore.RGB(0x393939)
		p.borderStrong = nsgocore.RGBA(0x000000, 0.16)
		p.btnPrimaryBg = nsgocore.RGB(0x111111)
		p.btnPrimaryFg = nsgocore.RGB(0xFFFFFF)
		p.btnSecondaryBg = nsgocore.RGB(0xF2F3F5)
		p.btnSecondaryFg = nsgocore.RGB(0x1B1B1B)
		p.accent = nsgocore.RGB(0x0078D6)
		p.accentTint = nsgocore.RGBA(0x0078D6, 0.10)
		p.accentText = nsgocore.RGB(0x0067B8)
		p.liveGreenBg = nsgocore.RGBA(0x22C55E, 0.14)
		p.liveGreenText = nsgocore.RGB(0x15803D)
	}
	return p
}

func formatMobileCount(n int) string {
	if n < 0 {
		n = 0
	}
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var out strings.Builder
	rem := len(s) % 3
	if rem > 0 {
		out.WriteString(s[:rem])
		if len(s) > rem {
			out.WriteByte(',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		if i > rem {
			out.WriteByte(',')
		}
		out.WriteString(s[i : i+3])
	}
	return out.String()
}

func renderMobileLibrarySwitcherSheet(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	return nsgocore.Show{
		When: func() bool {
			return host != nil && host.IsMobile() && ws != nil && ws.IsMobileLibrarySheetOpen()
		},
		Then: func(cx *nsgocore.Scope) nsgocore.Node {
			back := appui.BindBack(cx, appui.BackHandlerSpec{
				Takes: func() bool {
					return ws != nil && ws.IsMobileLibrarySheetOpen()
				},
				OnBack: func() bool {
					ws.SetMobileLibrarySheetOpen(false)
					return true
				},
			})

			return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
				p := resolveMobilePalette(ui.ColorsOf(cx))
				closeSheet := func() { ws.SetMobileLibrarySheetOpen(false) }

				activeLib := ws.library.Get()
				allRefs := ws.OrderedLibraryRefs()
				remotePeer := ws.RemotePeer()
				isRemote := ws.IsRemote()
				if ws.peerRev != nil {
					_ = ws.peerRev.Get()
				}
				peerLibsMap := ws.PeerLibrariesSnapshot()
				peers := ws.collectKnownPeers()
				activeRemoteLibID := ws.ActiveRemoteLibraryID()
				activeRemoteLibPath := ws.ActiveRemoteLibraryPath()

				var rows []nsgocore.Node
				iconColors := []nsgocore.Color{p.cardMint, p.cardLavender, p.cardSand, p.btnSecondaryBg}

				var activePeerKey string
				if isRemote && remotePeer != nil {
					activePeerKey = peerKeyForRecord(*remotePeer)
				}

				for pIdx, peer := range peers {
					rec := peer
					pKey := peerKeyForRecord(rec)
					isActivePeer := isRemote && activePeerKey != "" && activePeerKey == pKey
					st, hasState := peerLibsMap[pKey]

					compName := strings.TrimSpace(st.HostName)
					if compName == "" {
						compName = strings.TrimSpace(rec.Name)
					}
					hostAddr := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(rec.BaseURL), "http://"), "https://")
					if compName == "" {
						compName = hostAddr
					}
					if compName == "" {
						compName = tr.T("sidebar.noLibrary")
					}

					online := isActivePeer || (hasState && st.Online)
					loading := hasState && st.Loading && len(st.Libraries) == 0
					statusBadge := tr.T("mobile.libraryOffline")
					statusBg := p.surf2
					statusFg := p.fg3
					if loading {
						statusBadge = tr.T("mobile.libraryLoading")
					} else if online {
						statusBadge = tr.T("mobile.libraryLanOnline")
						statusBg = p.liveGreenBg
						statusFg = p.liveGreenText
					}

					libCountText := ""
					if len(st.Libraries) > 0 {
						libCountText = tr.Tf("mobile.libraryComputerCount", map[string]any{"count": len(st.Libraries)})
					}
					headerSubParts := make([]string, 0, 2)
					if hostAddr != "" && hostAddr != compName {
						headerSubParts = append(headerSubParts, hostAddr)
					}
					if libCountText != "" {
						headerSubParts = append(headerSubParts, libCountText)
					}

					groupChildren := []nsgocore.Node{
						mobileLibraryComputerHeader(
							"mobile-lib-peer-group-"+pKey,
							compName,
							strings.Join(headerSubParts, " · "),
							statusBadge,
							statusBg,
							statusFg,
							online,
							p,
						),
					}

					if len(st.Libraries) > 0 {
						for lIdx, libItem := range st.Libraries {
							lib := libItem
							libName := strings.TrimSpace(lib.Name)
							if libName == "" {
								libName = tr.T("sidebar.noLibrary")
							}
							isActiveLib := false
							if isActivePeer {
								if activeRemoteLibID != "" || activeRemoteLibPath != "" {
									isActiveLib = sameRemoteLibrary(lib, activeRemoteLibID, activeRemoteLibPath)
								} else if activeLib != nil && lib.IsActive {
									isActiveLib = true
								} else if activeLib != nil && strings.TrimSpace(activeLib.Name) == libName {
									isActiveLib = true
								}
							}
							var subParts []string
							if lib.ItemCount > 0 {
								subParts = append(subParts, tr.Tf("mobile.libraryCount", map[string]any{"count": formatMobileCount(int(lib.ItemCount))}))
							} else if isActiveLib {
								if wsSt := ws.stats.Get(); wsSt != nil {
									subParts = append(subParts, tr.Tf("mobile.libraryCount", map[string]any{"count": formatMobileCount(wsSt.Total)}))
								}
							}
							if len(subParts) == 0 {
								subParts = append(subParts, compName)
							}
							libKey := strings.TrimSpace(lib.ID)
							if libKey == "" {
								libKey = fmt.Sprintf("%d", lIdx)
							}
							tint := iconColors[(pIdx+lIdx)%len(iconColors)]
							groupChildren = append(groupChildren, mobileLibrarySheetRow(
								fmt.Sprintf("mobile-lib-sheet-peer-%s-%s", pKey, libKey),
								libName,
								strings.Join(subParts, " · "),
								icons.FolderOpen,
								tint,
								isActiveLib,
								true,
								online,
								"",
								p,
								func() {
									closeSheet()
									if isActiveLib {
										return
									}
									ws.SwitchRemoteLibrary(rec, lib)
								},
							))
						}
					} else if loading {
						groupChildren = append(groupChildren, nsgocore.View{
							TestID: "mobile-lib-peer-loading-" + pKey,
							Style:  nsgocore.Style{Padding: nsgocore.Symmetric(10, 12)},
							Children: []nsgocore.Node{
								nsgocore.Text{
									Content: tr.T("mobile.libraryLoading"),
									Style:   nsgocore.Style{FontSize: 12.5, Color: p.fg3},
								},
							},
						})
					} else {
						fallbackName := strings.TrimSpace(rec.LibraryName)
						if fallbackName == "" && isActivePeer && activeLib != nil {
							fallbackName = strings.TrimSpace(activeLib.Name)
						}
						if fallbackName == "" {
							fallbackName = compName
						}
						fallbackSub := tr.T("mobile.libraryOfflineHint")
						if isActivePeer {
							if wsSt := ws.stats.Get(); wsSt != nil && wsSt.Total > 0 {
								fallbackSub = tr.Tf("mobile.libraryCount", map[string]any{"count": formatMobileCount(wsSt.Total)})
							} else {
								fallbackSub = hostAddr
							}
						}
						rowID := "mobile-lib-sheet-peer-" + pKey
						if isActivePeer {
							rowID = "mobile-lib-sheet-remote"
						}
						groupChildren = append(groupChildren, mobileLibrarySheetRow(
							rowID,
							fallbackName,
							fallbackSub,
							icons.Monitor,
							p.cardLavender,
							isActivePeer,
							true,
							online,
							"",
							p,
							func() {
								closeSheet()
								if isActivePeer {
									return
								}
								ws.ConnectRemotePeer(rec)
							},
						))
					}

					rows = append(rows, nsgocore.View{
						Style:    nsgocore.Style{Gap: 4, Margin: nsgocore.Edges{Bottom: 8}},
						Children: groupChildren,
					})
				}

				if len(allRefs) > 0 {
					localChildren := make([]nsgocore.Node, 0, len(allRefs)+1)
					if len(peers) > 0 {
						localChildren = append(localChildren, nsgocore.View{
							TestID: "mobile-lib-local-group",
							Style: nsgocore.Style{
								Direction:  nsgocore.Row,
								AlignItems: nsgocore.AlignCenter,
								Gap:        6,
								Padding:    nsgocore.Edges{Top: 2, Left: 6, Right: 6, Bottom: 4},
							},
							Children: []nsgocore.Node{
								icons.Static(icons.HardDrive(), 13, p.fg3),
								nsgocore.Text{
									Content: tr.T("mobile.libraryLocalDevice"),
									Style:   nsgocore.Style{FontSize: 12, FontWeight: ui.Semibold, Color: p.fg3},
								},
							},
						})
					}
					for i, ref := range allRefs {
						r := ref
						isActive := !isRemote && activeLib != nil && (activeLib.ID == r.ID || activeLib.Path == r.Path)
						title := applogic.LibraryRefName(r)
						var subParts []string
						if isActive {
							if st := ws.stats.Get(); st != nil {
								subParts = append(subParts, tr.Tf("mobile.libraryCount", map[string]any{"count": formatMobileCount(st.Total)}))
								if st.TotalSize > 0 {
									subParts = append(subParts, appui.FormatBytes(st.TotalSize))
								}
							}
						}
						subParts = append(subParts, tr.T("mobile.libraryLocal"))
						tint := iconColors[i%len(iconColors)]
						localChildren = append(localChildren, mobileLibrarySheetRow(
							"mobile-lib-sheet-"+r.ID,
							title,
							strings.Join(subParts, " · "),
							icons.LibraryIcon(r.Icon),
							tint,
							isActive,
							false,
							false,
							"",
							p,
							func() {
								closeSheet()
								ws.SwitchLibrary(r.Path)
							},
						))
					}
					rows = append(rows, nsgocore.View{
						Style:    nsgocore.Style{Gap: 4},
						Children: localChildren,
					})
				}

				if len(rows) == 0 {
					rows = append(rows, nsgocore.View{
						Style: nsgocore.Style{Padding: nsgocore.Symmetric(16, 12), AlignItems: nsgocore.AlignCenter},
						Children: []nsgocore.Node{
							nsgocore.Text{
								Content: tr.T("sidebar.noLibrariesFound"),
								Style:   nsgocore.Style{FontSize: 13, Color: p.fg3},
							},
						},
					})
				}

				var headerActions []nsgocore.Node
				if len(peers) > 0 {
					headerActions = append(headerActions, appui.BottomSheetIconButton(
						cx,
						"mobile-library-sheet-refresh",
						tr.T("mobile.libraryRefresh"),
						icons.RefreshCw,
						14,
						func() { ws.RefreshAllPeerLibraries() },
					))
				}

				footer := nsgocore.View{
					Children: []nsgocore.Node{
						nsgocore.View{
							Style: nsgocore.Style{
								Direction: nsgocore.Row,
								Padding:   nsgocore.Edges{Left: 16, Right: 16, Bottom: 6},
								Gap:       8,
							},
							Children: []nsgocore.Node{
								nsgocore.View{
									TestID: "mobile-lib-sheet-pair",
									Role:   nsgocore.RoleButton,
									Style: nsgocore.Style{
										FlexGrow:       1,
										FlexBasis:      nsgocore.Pt(0),
										Height:         nsgocore.Pt(44),
										CornerRadius:   999,
										Background:     p.btnPrimaryBg,
										Direction:      nsgocore.Row,
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifyCenter,
										Gap:            6,
										Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.84)},
									},
									OnPress: func(nsgocore.PressEvent) {
										closeSheet()
										ws.CloseMobileSidebar()
										if ws.peersOpen != nil {
											ws.peersOpen.Set(true)
										}
									},
									Children: []nsgocore.Node{
										icons.Static(icons.ScanQrCode(), 16, p.btnPrimaryFg),
										nsgocore.Text{
											Content: tr.T("mobile.pairComputerLibrary"),
											Style:   nsgocore.Style{FontSize: 13.5, FontWeight: ui.Semibold, Color: p.btnPrimaryFg},
										},
									},
								},
								nsgocore.View{
									TestID: "mobile-lib-sheet-create",
									Role:   nsgocore.RoleButton,
									Style: nsgocore.Style{
										FlexGrow:       1,
										FlexBasis:      nsgocore.Pt(0),
										Height:         nsgocore.Pt(44),
										CornerRadius:   999,
										Background:     p.btnSecondaryBg,
										Direction:      nsgocore.Row,
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifyCenter,
										Gap:            6,
										Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.75)},
									},
									OnPress: func(nsgocore.PressEvent) {
										closeSheet()
										ws.CloseMobileSidebar()
										ws.createLibOpen.Set(true)
									},
									Children: []nsgocore.Node{
										icons.Static(icons.Plus(), 16, p.btnSecondaryFg),
										nsgocore.Text{
											Content: tr.T("mobile.newLocalLibrary"),
											Style:   nsgocore.Style{FontSize: 13.5, FontWeight: ui.Semibold, Color: p.btnSecondaryFg},
										},
									},
								},
							},
						},
						nsgocore.View{
							TestID: "mobile-lib-sheet-manage",
							Role:   nsgocore.RoleButton,
							Style: nsgocore.Style{
								Height:         nsgocore.Pt(38),
								AlignItems:     nsgocore.AlignCenter,
								JustifyContent: nsgocore.JustifyCenter,
								Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.6)},
							},
							OnPress: func(nsgocore.PressEvent) {
								closeSheet()
								if ws.scope == nil {
									return
								}
								ws.scope.PickDirectories(nsgocore.PickDirectoriesOptions{Title: tr.T("sidebar.openLibrary")}, func(dirs []nsgocore.Directory, err error) {
									if err != nil || len(dirs) == 0 || dirs[0].Path == "" {
										return
									}
									ws.SwitchLibrary(dirs[0].Path)
								})
							},
							Children: []nsgocore.Node{
								nsgocore.Text{
									Content: tr.T("mobile.manageLibraries"),
									Style:   nsgocore.Style{FontSize: 13, FontWeight: ui.Medium, Color: p.fg3},
								},
							},
						},
					},
				}

				return appui.BottomSheet(cx, appui.BottomSheetSpec{
					LayerTestID:    "mobile-library-sheet-layer",
					BackdropTestID: "mobile-library-sheet-backdrop",
					SheetTestID:    "mobile-library-sheet",
					CloseTestID:    "mobile-library-sheet-close",
					Title:          tr.T("mobile.librarySwitchTitle"),
					HeaderActions:  headerActions,
					ShowClose:      true,
					CloseLabel:     tr.T("common.close"),
					ZIndex:         45,
					CornerRadius:   34,
					MaxHeightPct:   82,
					BodyMaxHeight:  420,
					BodyPadding:    nsgocore.Edges{Top: 2, Left: 16, Right: 16, Bottom: 12},
					BodyGap:        6,
					Footer:         footer,
					ShowFooterRule: true,
					Back:           &back,
					OnClose:        closeSheet,
					Children:       rows,
				})
			})
		},
	}
}

func mobileLibraryComputerHeader(
	testID, name, sub, badge string,
	badgeBg, badgeFg nsgocore.Color,
	online bool,
	p mobileSurfacePalette,
) nsgocore.Node {
	dotColor := p.fg3
	if online {
		dotColor = p.liveGreen
	}
	titleKids := []nsgocore.Node{
		icons.Static(icons.Monitor(), 13, p.fg2),
		nsgocore.Text{
			Content:  name,
			MaxLines: 1,
			Style:    nsgocore.Style{FontSize: 12.5, FontWeight: ui.Semibold, Color: p.fg2, FlexShrink: nsgocore.Shrink(1)},
		},
	}
	if badge != "" {
		titleKids = append(titleKids, nsgocore.View{
			Style: nsgocore.Style{
				Direction:      nsgocore.Row,
				AlignItems:     nsgocore.AlignCenter,
				Gap:            4,
				Height:         nsgocore.Pt(18),
				Padding:        nsgocore.Symmetric(0, 7),
				CornerRadius:   999,
				Background:     badgeBg,
				FlexShrink:     nsgocore.NoShrink,
			},
			Children: []nsgocore.Node{
				nsgocore.View{Style: nsgocore.Style{Width: nsgocore.Pt(5), Height: nsgocore.Pt(5), CornerRadius: 999, Background: dotColor}},
				nsgocore.Text{Content: badge, Style: nsgocore.Style{FontSize: 10, FontWeight: ui.Semibold, Color: badgeFg}},
			},
		})
	}
	kids := []nsgocore.Node{
		nsgocore.View{
			Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
			Children: titleKids,
		},
	}
	if sub != "" {
		kids = append(kids, nsgocore.Text{
			Content:  sub,
			MaxLines: 1,
			Style:    nsgocore.Style{FontSize: 11, Color: p.fg3, Padding: nsgocore.Edges{Left: 19}},
		})
	}
	return nsgocore.View{
		TestID:   testID,
		Style:    nsgocore.Style{Gap: 2, Padding: nsgocore.Edges{Top: 4, Left: 6, Right: 6, Bottom: 4}},
		Children: kids,
	}
}

func mobileLibrarySheetRow(
	testID, name, sub string,
	iconFn func() *icons.Icon,
	tileBg nsgocore.Color,
	active, remote, online bool,
	badge string,
	p mobileSurfacePalette,
	onPress func(),
) nsgocore.Node {
	rowBg := nsgocore.Transparent
	if active {
		rowBg = p.surf2
	}
	tileChildren := []nsgocore.Node{
		icons.Static(iconFn(), 18, nsgocore.RGB(0x111111)),
	}
	if remote && online {
		tileChildren = append(tileChildren, nsgocore.View{
			Style: nsgocore.Style{
				Position:     nsgocore.Absolute,
				Right:        nsgocore.Pt(-2),
				Bottom:       nsgocore.Pt(-2),
				Width:        nsgocore.Pt(11),
				Height:       nsgocore.Pt(11),
				CornerRadius: 999,
				Background:   p.liveGreen,
				BorderWidth:  2,
				BorderColor:  p.bg,
			},
		})
	}
	nameRowChildren := []nsgocore.Node{
		nsgocore.Text{
			Content:  name,
			MaxLines: 1,
			Style:    nsgocore.Style{FontSize: 15, FontWeight: ui.Semibold, Color: p.fg1, FlexShrink: nsgocore.Shrink(1)},
		},
	}
	if badge != "" {
		nameRowChildren = append(nameRowChildren, nsgocore.View{
			Style: nsgocore.Style{
				Height:         nsgocore.Pt(19),
				Padding:        nsgocore.Symmetric(0, 7),
				CornerRadius:   999,
				Background:     p.liveGreenBg,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				FlexShrink:     nsgocore.NoShrink,
			},
			Children: []nsgocore.Node{
				nsgocore.Text{
					Content: badge,
					Style:   nsgocore.Style{FontSize: 10.5, FontWeight: ui.Semibold, Color: p.liveGreenText},
				},
			},
		})
	}
	children := []nsgocore.Node{
		nsgocore.View{
			Style: nsgocore.Style{
				Width:          nsgocore.Pt(40),
				Height:         nsgocore.Pt(40),
				CornerRadius:   14,
				Background:     tileBg,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				FlexShrink:     nsgocore.NoShrink,
				Position:       nsgocore.Relative,
			},
			Children: tileChildren,
		},
		nsgocore.View{
			Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0), Gap: 2},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
					Children: nameRowChildren,
				},
				nsgocore.Text{
					Content:  sub,
					MaxLines: 1,
					Style:    nsgocore.Style{FontSize: 12, Color: p.fg3},
				},
			},
		},
	}
	if active {
		children = append(children, nsgocore.View{
			Style: nsgocore.Style{
				Width:          nsgocore.Pt(24),
				Height:         nsgocore.Pt(24),
				CornerRadius:   999,
				Background:     p.btnPrimaryBg,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				FlexShrink:     nsgocore.NoShrink,
			},
			Children: []nsgocore.Node{
				icons.Static(icons.Check(), 13, p.btnPrimaryFg),
			},
		})
	}
	return nsgocore.View{
		TestID: testID,
		Label:  name,
		Role:   nsgocore.RoleButton,
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			Gap:          12,
			Padding:      nsgocore.Symmetric(11, 12),
			CornerRadius: 18,
			Background:   rowBg,
			Pressed:      &nsgocore.Style{Opacity: nsgocore.Alpha(0.76)},
		},
		OnPress: func(nsgocore.PressEvent) {
			if onPress != nil {
				onPress()
			}
		},
		Children: children,
	}
}

func renderMobileBatchActionSheet(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	tagDraft := nsgocore.NewSignal(cx, "")
	return nsgocore.Show{
		When: func() bool {
			return host != nil && host.IsMobile() && ws != nil && ws.MobileBatchSheet() != ""
		},
		Then: func(cx *nsgocore.Scope) nsgocore.Node {
			back := appui.BindBack(cx, appui.BackHandlerSpec{
				Takes: func() bool { return ws != nil && ws.MobileBatchSheet() != "" },
				OnBack: func() bool {
					ws.SetMobileBatchSheet("")
					return true
				},
			})

			return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
				p := resolveMobilePalette(ui.ColorsOf(cx))
				kind := ws.MobileBatchSheet()
				closeSheet := func() { ws.SetMobileBatchSheet("") }
				sel := ws.selectedIDs.Get()

				title := tr.T("mobile.batchTagsTitle")
				switch kind {
				case "folder":
					title = tr.T("mobile.batchFolderTitle")
				case "library":
					title = tr.T("crossLibrary.sendToLibrary")
				}

				var bodyNodes []nsgocore.Node
				if kind == "tag" {
					applyTag := func(tagName string) {
						t := strings.TrimSpace(tagName)
						if t == "" || len(sel) == 0 || ws.svc == nil {
							return
						}
						for _, id := range sel {
							_ = ws.svc.AddTagToItem(id, t)
						}
						tagDraft.Set("")
						closeSheet()
						ws.RefreshAll()
						ws.Toast(ui.ToastSuccess, tr.Tf("mobile.tagged", map[string]any{"count": len(sel)}))
					}
					bodyNodes = append(bodyNodes, nsgocore.View{
						Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
						Children: []nsgocore.Node{
							nsgocore.View{
								Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
								Children: []nsgocore.Node{
									appui.Input(appui.InputSpec{
										TestID:      "mobile-batch-tag-input",
										Placeholder: tr.T("mobile.newTagPlaceholder"),
										Value:       tagDraft.Get,
										OnChange:    tagDraft.Set,
										OnSubmit:    applyTag,
										FullWidth:   true,
									}),
								},
							},
							appui.PrimaryButton("mobile-batch-tag-apply", tr.T("common.add"), nil, func() {
								applyTag(tagDraft.Get())
							}),
						},
					})
					tags := ws.tags.Get()
					if len(tags) > 0 {
						chipNodes := make([]nsgocore.Node, 0, len(tags))
						for _, tg := range tags {
							name := tg.Name
							chipNodes = append(chipNodes, nsgocore.View{
								TestID: "mobile-batch-tag-" + name,
								Role:   nsgocore.RoleButton,
								Style: nsgocore.Style{
									Height:         nsgocore.Pt(34),
									Padding:        nsgocore.Symmetric(0, 12),
									CornerRadius:   999,
									Background:     p.btnSecondaryBg,
									AlignItems:     nsgocore.AlignCenter,
									JustifyContent: nsgocore.JustifyCenter,
									Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.75)},
								},
								OnPress: func(nsgocore.PressEvent) { applyTag(name) },
								Children: []nsgocore.Node{
									nsgocore.Text{Content: name, Style: nsgocore.Style{FontSize: 13, FontWeight: ui.Medium, Color: p.fg1}},
								},
							})
						}
						bodyNodes = append(bodyNodes, nsgocore.View{
							Style:    nsgocore.Style{Direction: nsgocore.Row, Wrap: nsgocore.Wrap, Gap: 8, Margin: nsgocore.Edges{Top: 6}},
							Children: chipNodes,
						})
					}
				} else if kind == "library" {
					otherLibs := ws.OtherLocalLibraries()
					if len(otherLibs) == 0 {
						bodyNodes = append(bodyNodes, nsgocore.Text{
							Content: tr.T("crossLibrary.sourceLibraryUnavailable"),
							Style:   nsgocore.Style{FontSize: 13, Color: p.fg3},
						})
					} else {
						for _, rawLib := range otherLibs {
							lib := rawLib
							bodyNodes = append(bodyNodes, nsgocore.View{
								TestID: "mobile-batch-library-" + lib.ID,
								Role:   nsgocore.RoleButton,
								Style: nsgocore.Style{
									Direction:    nsgocore.Row,
									AlignItems:   nsgocore.AlignCenter,
									Gap:          10,
									Height:       nsgocore.Pt(44),
									Padding:      nsgocore.Symmetric(0, 12),
									CornerRadius: 12,
									Background:   p.cardBg,
									Pressed:      &nsgocore.Style{Opacity: nsgocore.Alpha(0.75)},
								},
								OnPress: func(nsgocore.PressEvent) {
									if len(sel) == 0 {
										return
									}
									closeSheet()
									ws.SendItemsToLibrary(sel, lib.Path, lib.Name)
								},
								Children: []nsgocore.Node{
									icons.Static(icons.ExternalLink(), 16, p.fg2),
									nsgocore.Text{Content: lib.Name, MaxLines: 1, Style: nsgocore.Style{FontSize: 14, FontWeight: ui.Medium, Color: p.fg1, FlexGrow: 1}},
								},
							})
						}
					}
				} else {
					idx := ws.FolderIndex()
					if len(idx.Options) == 0 {
						bodyNodes = append(bodyNodes, nsgocore.Text{
							Content: tr.T("mobile.noFolders"),
							Style:   nsgocore.Style{FontSize: 13, Color: p.fg3},
						})
					} else {
						for _, opt := range idx.Options {
							fOpt := opt
							bodyNodes = append(bodyNodes, nsgocore.View{
								TestID: "mobile-batch-folder-" + fOpt.ID,
								Role:   nsgocore.RoleButton,
								Style: nsgocore.Style{
									Direction:    nsgocore.Row,
									AlignItems:   nsgocore.AlignCenter,
									Gap:          10,
									Height:       nsgocore.Pt(44),
									Padding:      nsgocore.Symmetric(0, 12),
									CornerRadius: 12,
									Background:   p.cardBg,
									Pressed:      &nsgocore.Style{Opacity: nsgocore.Alpha(0.75)},
								},
								OnPress: func(nsgocore.PressEvent) {
									if len(sel) == 0 || ws.svc == nil {
										return
									}
									for _, id := range sel {
										_ = ws.svc.AddItemToFolder(id, fOpt.ID)
									}
									closeSheet()
									ws.RefreshAll()
									ws.Toast(ui.ToastSuccess, tr.Tf("mobile.movedToFolder", map[string]any{"count": len(sel)}))
								},
								Children: []nsgocore.Node{
									icons.Static(icons.Folder(), 16, p.fg2),
									nsgocore.Text{Content: fOpt.Name, MaxLines: 1, Style: nsgocore.Style{FontSize: 14, FontWeight: ui.Medium, Color: p.fg1, FlexGrow: 1}},
								},
							})
						}
					}
				}

				return appui.BottomSheet(cx, appui.BottomSheetSpec{
					LayerTestID:    "mobile-batch-sheet-layer",
					BackdropTestID: "mobile-batch-sheet-backdrop",
					SheetTestID:    "mobile-batch-sheet",
					Title:          title,
					ShowClose:      true,
					CloseLabel:     tr.T("common.close"),
					ZIndex:         46,
					CornerRadius:   28,
					MaxHeightPct:   72,
					BodyMaxHeight:  320,
					BodyPadding:    nsgocore.Edges{Top: 2, Left: 18, Right: 18, Bottom: 12},
					BodyGap:        8,
					Back:           &back,
					OnClose:        closeSheet,
					Children:       bodyNodes,
				})
			})
		},
	}
}

func mobileNavTitle(ws *Workspace, tr *i18n.Bundle) string {
	switch ws.nav.Get() {
	case NavRecent:
		return tr.T("sidebar.recent")
	case NavUntagged:
		return tr.T("sidebar.untagged")
	case NavUncategorized:
		return tr.T("sidebar.uncategorized")
	case NavTags:
		return tr.T("sidebar.tags")
	case NavTrash:
		return tr.T("sidebar.trash")
	case NavFolder:
		if f, ok := ws.FolderIndex().ByID[ws.folderID.Get()]; ok && f.Name != "" {
			return f.Name
		}
		return tr.T("sidebar.folders")
	default:
		return tr.T("sidebar.allItems")
	}
}

func mobileNavCount(ws *Workspace) int {
	if ws.nav.Get() == NavTags {
		return len(ws.tags.Get())
	}
	if ws.totalCount != nil {
		return ws.totalCount.Get()
	}
	return len(ws.items.Get())
}
