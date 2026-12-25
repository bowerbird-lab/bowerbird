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

				var rows []nsgocore.Node
				iconColors := []nsgocore.Color{p.cardMint, p.cardLavender, p.cardSand, p.btnSecondaryBg}

				if isRemote && remotePeer != nil {
					name := remotePeer.Name
					if name == "" && activeLib != nil {
						name = activeLib.Name
					}
					if name == "" {
						name = tr.T("sidebar.noLibrary")
					}
					var subParts []string
					if st := ws.stats.Get(); st != nil && st.Total > 0 {
						subParts = append(subParts, tr.Tf("mobile.libraryCount", map[string]any{"count": formatMobileCount(st.Total)}))
					}
					if remotePeer.Name != "" {
						subParts = append(subParts, remotePeer.Name)
					}
					rows = append(rows, mobileLibrarySheetRow(
						"mobile-lib-sheet-remote",
						name,
						strings.Join(subParts, " · "),
						icons.Monitor,
						p.cardLavender,
						true,
						true,
						true,
						tr.T("mobile.libraryLanOnline"),
						p,
						closeSheet,
					))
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
					rows = append(rows, mobileLibrarySheetRow(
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

				if !isRemote && host != nil {
					if store := host.PeerStore(); store != nil {
						for _, peer := range store.List() {
							rec := peer
							title := rec.Name
							if title == "" {
								title = rec.BaseURL
							}
							rows = append(rows, mobileLibrarySheetRow(
								"mobile-lib-sheet-peer-"+rec.ID,
								title,
								rec.BaseURL,
								icons.Monitor,
								p.cardLavender,
								false,
								true,
								false,
								"",
								p,
								func() {
									closeSheet()
									ws.ConnectRemotePeer(rec)
								},
							))
						}
					}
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

				return nsgocore.View{
					TestID: "mobile-library-sheet-layer",
					Style: nsgocore.Style{
						Position: nsgocore.Absolute,
						Top:      nsgocore.Pt(0),
						Left:     nsgocore.Pt(0),
						Right:    nsgocore.Pt(0),
						Bottom:   nsgocore.Pt(0),
						ZIndex:   45,
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							TestID: "mobile-library-sheet-backdrop",
							StyleFunc: func() nsgocore.Style {
								alpha := float32(0.36)
								if back.IsActive() {
									alpha = back.ScrimOpacity(0.36)
								}
								return nsgocore.Style{
									Position:   nsgocore.Absolute,
									Top:        nsgocore.Pt(0),
									Left:       nsgocore.Pt(0),
									Right:      nsgocore.Pt(0),
									Bottom:     nsgocore.Pt(0),
									Background: nsgocore.RGBA(0x000000, alpha),
								}
							},
							OnPress: func(nsgocore.PressEvent) { closeSheet() },
						},
						nsgocore.View{
							TestID: "mobile-library-sheet",
							StyleFunc: func() nsgocore.Style {
								safe := nsgocore.Insets(cx)
								st := nsgocore.Style{
									Position:           nsgocore.Absolute,
									Left:               nsgocore.Pt(0),
									Right:              nsgocore.Pt(0),
									Bottom:             nsgocore.Pt(0),
									Background:         p.bg,
									CornerRadii:        nsgocore.Corners{TopLeft: 34, TopRight: 34},
									Padding:            nsgocore.Edges{Bottom: safe.Bottom + 10},
									Overflow:           nsgocore.Hidden,
									MaxHeight:          nsgocore.Pct(82),
									Shadows:            []nsgocore.BoxShadow{{Offset: nsgocore.Point{Y: -6}, Blur: 28, Color: nsgocore.RGBA(0, 0.16)}},
								}
								if back.IsActive() {
									st.Transform = nsgocore.Transform{TranslateY: nsgocore.Points(back.ProgressValue() * 240)}
								}
								return st
							},
							Children: []nsgocore.Node{
								nsgocore.View{
									Style: nsgocore.Style{
										Width:        nsgocore.Pt(40),
										Height:       nsgocore.Pt(4.5),
										CornerRadius: 999,
										Background:   p.borderStrong,
										AlignSelf:    nsgocore.AlignCenter,
										Margin:       nsgocore.Edges{Top: 10, Bottom: 6},
									},
								},
								nsgocore.View{
									Style: nsgocore.Style{
										Direction:      nsgocore.Row,
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifySpaceBetween,
										Padding:        nsgocore.Edges{Top: 8, Left: 20, Right: 20, Bottom: 12},
									},
									Children: []nsgocore.Node{
										nsgocore.Text{
											Content: tr.T("mobile.librarySwitchTitle"),
											Style: nsgocore.Style{
												FontSize:      18,
												FontWeight:    ui.Bold,
												LetterSpacing: -0.35,
												Color:         p.fg1,
											},
										},
										nsgocore.View{
											TestID: "mobile-library-sheet-close",
											Label:  tr.T("common.close"),
											Role:   nsgocore.RoleButton,
											Style: nsgocore.Style{
												Width:          nsgocore.Pt(32),
												Height:         nsgocore.Pt(32),
												CornerRadius:   999,
												Background:     p.btnSecondaryBg,
												AlignItems:     nsgocore.AlignCenter,
												JustifyContent: nsgocore.JustifyCenter,
												Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.7)},
											},
											OnPress: func(nsgocore.PressEvent) { closeSheet() },
											Children: []nsgocore.Node{
												nsgocore.Icon{
													SVG:   icons.X(),
													Style: nsgocore.Style{Width: nsgocore.Pt(15), Height: nsgocore.Pt(15), Color: p.btnSecondaryFg},
												},
											},
										},
									},
								},
								nsgocore.Scroll{
									Style: nsgocore.Style{MaxHeight: nsgocore.Pt(340)},
									Children: []nsgocore.Node{
										nsgocore.View{
											Style:    nsgocore.Style{Padding: nsgocore.Edges{Top: 2, Left: 16, Right: 16, Bottom: 12}, Gap: 6},
											Children: rows,
										},
									},
								},
								nsgocore.View{
									Style: nsgocore.Style{
										Height:     nsgocore.Pt(0.5),
										Background: p.borderSubtle,
										Margin:     nsgocore.Edges{Top: 4, Left: 20, Right: 20, Bottom: 12},
									},
								},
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
												nsgocore.Icon{
													SVG:   icons.ScanQrCode(),
													Style: nsgocore.Style{Width: nsgocore.Pt(16), Height: nsgocore.Pt(16), Color: p.btnPrimaryFg},
												},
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
												nsgocore.Icon{
													SVG:   icons.Plus(),
													Style: nsgocore.Style{Width: nsgocore.Pt(16), Height: nsgocore.Pt(16), Color: p.btnSecondaryFg},
												},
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
						},
					},
				}
			})
		},
	}
}

func mobileLibrarySheetRow(
	testID, name, sub string,
	iconFn func() *nsgocore.SVG,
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
		nsgocore.Icon{
			SVG:   iconFn(),
			Style: nsgocore.Style{Width: nsgocore.Pt(18), Height: nsgocore.Pt(18), Color: nsgocore.RGB(0x111111)},
		},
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
				nsgocore.Icon{
					SVG:   icons.Check(),
					Style: nsgocore.Style{Width: nsgocore.Pt(13), Height: nsgocore.Pt(13), Color: p.btnPrimaryFg},
				},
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
				if kind == "folder" {
					title = tr.T("mobile.batchFolderTitle")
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
									nsgocore.Icon{SVG: icons.Folder(), Style: nsgocore.Style{Width: nsgocore.Pt(16), Height: nsgocore.Pt(16), Color: p.fg2}},
									nsgocore.Text{Content: fOpt.Name, MaxLines: 1, Style: nsgocore.Style{FontSize: 14, FontWeight: ui.Medium, Color: p.fg1, FlexGrow: 1}},
								},
							})
						}
					}
				}

				return nsgocore.View{
					TestID: "mobile-batch-sheet-layer",
					Style: nsgocore.Style{
						Position: nsgocore.Absolute,
						Top:      nsgocore.Pt(0),
						Left:     nsgocore.Pt(0),
						Right:    nsgocore.Pt(0),
						Bottom:   nsgocore.Pt(0),
						ZIndex:   46,
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							TestID: "mobile-batch-sheet-backdrop",
							StyleFunc: func() nsgocore.Style {
								alpha := float32(0.36)
								if back.IsActive() {
									alpha = back.ScrimOpacity(0.36)
								}
								return nsgocore.Style{
									Position:   nsgocore.Absolute,
									Top:        nsgocore.Pt(0),
									Left:       nsgocore.Pt(0),
									Right:      nsgocore.Pt(0),
									Bottom:     nsgocore.Pt(0),
									Background: nsgocore.RGBA(0x000000, alpha),
								}
							},
							OnPress: func(nsgocore.PressEvent) { closeSheet() },
						},
						nsgocore.View{
							TestID: "mobile-batch-sheet",
							StyleFunc: func() nsgocore.Style {
								safe := nsgocore.Insets(cx)
								st := nsgocore.Style{
									Position:    nsgocore.Absolute,
									Left:        nsgocore.Pt(0),
									Right:       nsgocore.Pt(0),
									Bottom:      nsgocore.Pt(0),
									Background:  p.bg,
									CornerRadii: nsgocore.Corners{TopLeft: 28, TopRight: 28},
									Padding:     nsgocore.Edges{Top: 10, Left: 18, Right: 18, Bottom: safe.Bottom + 16},
									MaxHeight:   nsgocore.Pct(72),
									Shadows:     []nsgocore.BoxShadow{{Offset: nsgocore.Point{Y: -6}, Blur: 28, Color: nsgocore.RGBA(0, 0.16)}},
								}
								if back.IsActive() {
									st.Transform = nsgocore.Transform{TranslateY: nsgocore.Points(back.ProgressValue() * 240)}
								}
								return st
							},
							Children: []nsgocore.Node{
								nsgocore.View{
									Style: nsgocore.Style{
										Width:        nsgocore.Pt(40),
										Height:       nsgocore.Pt(4.5),
										CornerRadius: 999,
										Background:   p.borderStrong,
										AlignSelf:    nsgocore.AlignCenter,
										Margin:       nsgocore.Edges{Bottom: 10},
									},
								},
								nsgocore.View{
									Style: nsgocore.Style{
										Direction:      nsgocore.Row,
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifySpaceBetween,
										Margin:         nsgocore.Edges{Bottom: 12},
									},
									Children: []nsgocore.Node{
										nsgocore.Text{Content: title, Style: nsgocore.Style{FontSize: 17, FontWeight: ui.Bold, Color: p.fg1}},
										nsgocore.View{
											Role:  nsgocore.RoleButton,
											Label: tr.T("common.close"),
											Style: nsgocore.Style{
												Width:          nsgocore.Pt(30),
												Height:         nsgocore.Pt(30),
												CornerRadius:   999,
												Background:     p.btnSecondaryBg,
												AlignItems:     nsgocore.AlignCenter,
												JustifyContent: nsgocore.JustifyCenter,
											},
											OnPress: func(nsgocore.PressEvent) { closeSheet() },
											Children: []nsgocore.Node{
												nsgocore.Icon{SVG: icons.X(), Style: nsgocore.Style{Width: nsgocore.Pt(14), Height: nsgocore.Pt(14), Color: p.btnSecondaryFg}},
											},
										},
									},
								},
								nsgocore.Scroll{
									Style: nsgocore.Style{MaxHeight: nsgocore.Pt(320)},
									Children: []nsgocore.Node{
										nsgocore.View{Style: nsgocore.Style{Gap: 8}, Children: bodyNodes},
									},
								},
							},
						},
					},
				}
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
