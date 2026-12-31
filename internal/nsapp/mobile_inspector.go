package nsapp

import (
	"fmt"
	"slices"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/pkg/thumb"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderMobileInspector(cx *nsgocore.Scope, host *Host, ws *Workspace) []nsgocore.Node {
	colors := ui.ColorsOf(cx)
	noteSig := nsgocore.NewSignal(cx, "")
	urlSig := nsgocore.NewSignal(cx, "")
	newTagSig := nsgocore.NewSignal(cx, "")
	addingTag := nsgocore.NewSignal(cx, false)
	var saved core.Item
	lastItemID := ""

	persistMobileDetails := func(note, rawURL string, rating int, prompt string, syncActive bool) {
		if ws.svc == nil || saved.ID == "" {
			return
		}
		cleanURL := strings.TrimSpace(rawURL)
		if note == saved.Note && cleanURL == saved.URL && rating == saved.Rating && prompt == saved.Prompt {
			return
		}
		updated, err := ws.svc.UpdateItemDetails(saved.ID, note, rawURL, rating, prompt)
		if err != nil {
			ws.Toast(ui.ToastError, err.Error())
			return
		}
		if updated != nil {
			saved = *updated
			if syncActive {
				ws.activeItem.Set(updated)
			}
			ws.ApplyItemMetadataUpdate(updated)
		} else {
			saved.Note = note
			saved.URL = cleanURL
			saved.Rating = rating
			saved.Prompt = prompt
		}
	}

	header := langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
		if host != nil && host.themeVer != nil {
			_ = host.themeVer.Get()
		}
		p := resolveMobilePalette(colors)
		sel := ws.selectedIDs.Get()
		item := ws.activeItem.Get()
		single := len(sel) == 1 && item != nil
		var isFav bool
		if single {
			isFav = slices.Contains(item.Tags, core.FavoriteTagName)
		}

		segTab := func(testID, value, label string) nsgocore.Node {
			active := ws.InspectorTab() == value
			bg := nsgocore.Transparent
			fg := p.fg3
			var shadows []nsgocore.BoxShadow
			if active {
				bg = colors.Surface()
				if !p.dark {
					bg = nsgocore.RGB(0xFFFFFF)
				}
				fg = p.fg1
				shadows = []nsgocore.BoxShadow{{Offset: nsgocore.Point{Y: 1}, Blur: 2, Color: nsgocore.RGBA(0, 0.10)}}
			}
			return nsgocore.View{
				TestID: testID,
				Role:   nsgocore.RoleButton,
				Style: nsgocore.Style{
					Height:         nsgocore.Pt(28),
					Padding:        nsgocore.Symmetric(0, 16),
					CornerRadius:   7,
					Background:     bg,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
					Shadows:        shadows,
				},
				OnPress: func(nsgocore.PressEvent) { ws.SetInspectorTab(value) },
				Children: []nsgocore.Node{
					nsgocore.Text{Content: label, Style: nsgocore.Style{FontSize: 13, FontWeight: ui.Medium, Color: fg}},
				},
			}
		}

		var left nsgocore.Node
		if single {
			tabs := []nsgocore.Node{
				segTab("inspector-tab-details", "details", tr.T("inspector.tabDetails")),
				segTab("inspector-tab-pages", "pages", tr.T("inspector.tabPages")),
			}
			if ws.IsPreviewOpen() {
				if slot := ws.PreviewPluginUI(); slot != nil && slot.Host != nil && slot.Host.HasContent() {
					tabs = append(tabs, segTab("inspector-tab-plugin", "plugin", slot.TabTitle()))
				}
			}
			left = nsgocore.View{
				TestID: "inspector-tabs",
				Style: nsgocore.Style{
					Direction:    nsgocore.Row,
					AlignItems:   nsgocore.AlignCenter,
					Height:       nsgocore.Pt(32),
					Padding:      nsgocore.All(2),
					CornerRadius: 9,
					Background:   p.surf2,
					Gap:          2,
				},
				Children: tabs,
			}
		} else if len(sel) > 1 {
			left = nsgocore.Text{
				Content: tr.Tf("inspector.selectedCount", map[string]any{"count": len(sel)}),
				Style:   nsgocore.Style{FontSize: 14, FontWeight: ui.Semibold, Color: p.fg1},
			}
		} else {
			left = nsgocore.Text{
				Content: tr.T("inspector.title"),
				Style:   nsgocore.Style{FontSize: 14, FontWeight: ui.Semibold, Color: p.fg1},
			}
		}

		rightKids := make([]nsgocore.Node, 0, 2)
		if single {
			curItem := *item
			favTint := p.fg3
			if isFav {
				favTint = nsgocore.RGB(0xE62431)
			}
			rightKids = append(rightKids, nsgocore.View{
				TestID: "inspector-favorite",
				Role:   nsgocore.RoleButton,
				Label:  tr.T("mobile.previewFavorite"),
				Style: nsgocore.Style{
					Width:          nsgocore.Pt(32),
					Height:         nsgocore.Pt(32),
					CornerRadius:   999,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
					Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.65)},
				},
				OnPress: func(nsgocore.PressEvent) {
					if ws.svc == nil {
						return
					}
					_, _ = ws.svc.ToggleFavorite(curItem.ID)
					if loaded, err := ws.svc.GetItem(curItem.ID); err == nil && loaded != nil {
						ws.activeItem.Set(loaded)
					}
					ws.RefreshAll()
				},
				Children: []nsgocore.Node{
					icons.Static(icons.Heart(), 17, favTint),
				},
			})
		}
		rightKids = append(rightKids, nsgocore.View{
			TestID: "mobile-inspector-close",
			Role:   nsgocore.RoleButton,
			Label:  tr.T("common.close"),
			Style: nsgocore.Style{
				Width:          nsgocore.Pt(32),
				Height:         nsgocore.Pt(32),
				CornerRadius:   999,
				Background:     p.surf2,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.7)},
			},
			OnPress: func(nsgocore.PressEvent) { ws.ToggleInspector() },
			Children: []nsgocore.Node{
				icons.Static(icons.X(), 16, p.fg1),
			},
		})

		return nsgocore.View{
			TestID: "mobile-inspector-header",
			Style: nsgocore.Style{
				Direction:      nsgocore.Row,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifySpaceBetween,
				Height:         nsgocore.Pt(48),
				Padding:        nsgocore.Edges{Left: 16, Right: 14},
				Borders:        nsgocore.Edges{Bottom: 0.5},
				FlexShrink:     nsgocore.NoShrink,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{BorderColor: resolveMobilePalette(colors).borderSubtle}
			},
			Children: []nsgocore.Node{
				left,
				nsgocore.View{
					Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
					Children: rightKids,
				},
			},
		}
	})

	body := ui.ScrollView{
		Style:        ui.FillRest,
		ContentStyle: nsgocore.Style{Padding: nsgocore.Edges{Top: 10, Left: 16, Right: 16, Bottom: 12}, Gap: 11},
		Children: []nsgocore.Node{
			langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
				if host != nil && host.themeVer != nil {
					_ = host.themeVer.Get()
				}
				p := resolveMobilePalette(colors)
				sel := ws.selectedIDs.Get()
				if len(sel) == 0 {
					if fid := ws.selectedFolderID.Get(); fid != "" {
						_ = ws.folders.Get()
						if folder, ok := ws.FolderIndex().ByID[fid]; ok {
							return renderInspectorFolder(cx, ws, tr, folder)
						}
					}
					return renderInspectorEmpty(cx, host, ws, tr)
				}
				if len(sel) > 1 {
					selCountMemo := nsgocore.NewMemo(cx, func() int { return len(ws.selectedIDs.Get()) })
					return renderInspectorMulti(cx, host, ws, tr, selCountMemo)
				}
				item := ws.activeItem.Get()
				if item == nil {
					return renderInspectorEmpty(cx, host, ws, tr)
				}
				if ws.InspectorTab() == "plugin" && ws.IsPreviewOpen() {
					if slot := ws.PreviewPluginUI(); slot != nil && slot.Host != nil && slot.Host.HasContent() {
						return slot.Host.RenderEmbedded(cx)
					}
				}
				if ws.InspectorTab() == "pages" {
					return renderInspectorPagesTab(cx, host, ws, tr, item)
				}
				if item.ID != lastItemID {
					lastItemID = item.ID
					saved = *item
					noteSig.Set(item.Note)
					urlSig.Set(item.URL)
					newTagSig.Set("")
					addingTag.Set(false)
				}

				curItem := *item
				ext := strings.ToUpper(strings.TrimPrefix(curItem.Extension, "."))
				if ext == "" {
					ext = "-"
				}
				dim := "-"
				if curItem.Width > 0 && curItem.Height > 0 {
					dim = fmt.Sprintf("%d × %d", curItem.Width, curItem.Height)
				}
				metaSub := fmt.Sprintf("%s · %s · %s", ext, dim, appui.FormatBytes(curItem.Size))

				cardBg := colors.Surface()
				if !p.dark {
					cardBg = nsgocore.RGB(0xFFFFFF)
				}
				heroBg := nsgocore.RGB(0xF7F7F8)
				if p.dark {
					heroBg = colors.Inset()
				}

				secBox := func(title string, action nsgocore.Node, content nsgocore.Node) nsgocore.Node {
					headKids := []nsgocore.Node{
						nsgocore.Text{Content: title, Style: nsgocore.Style{FontSize: 12, FontWeight: ui.Semibold, Color: p.fg3}},
					}
					if action != nil {
						headKids = append(headKids, action)
					}
					return nsgocore.View{
						Style: nsgocore.Style{Gap: 5},
						Children: []nsgocore.Node{
							nsgocore.View{
								Style: nsgocore.Style{
									Direction:      nsgocore.Row,
									AlignItems:     nsgocore.AlignCenter,
									JustifyContent: nsgocore.JustifySpaceBetween,
									Padding:        nsgocore.Symmetric(0, 2),
								},
								Children: headKids,
							},
							content,
						},
					}
				}

				kvLine := func(k string, v nsgocore.Node) nsgocore.Node {
					return nsgocore.View{
						Style: nsgocore.Style{
							Direction:      nsgocore.Row,
							AlignItems:     nsgocore.AlignCenter,
							JustifyContent: nsgocore.JustifySpaceBetween,
							MinHeight:      nsgocore.Pt(22),
							Gap:            8,
						},
						Children: []nsgocore.Node{
							nsgocore.Text{Content: k, Style: nsgocore.Style{FontSize: 12.5, Color: p.fg3}},
							v,
						},
					}
				}

				hero := nsgocore.View{
					TestID: "inspector-hero",
					Style: nsgocore.Style{
						Direction:    nsgocore.Row,
						AlignItems:   nsgocore.AlignCenter,
						Gap:          12,
						Padding:      nsgocore.Symmetric(8, 10),
						CornerRadius: 12,
						Background:   heroBg,
						BorderWidth:  0.5,
						BorderColor:  p.borderSubtle,
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							Style: nsgocore.Style{
								Width:        nsgocore.Pt(52),
								Height:       nsgocore.Pt(44),
								CornerRadius: 7,
								Overflow:     nsgocore.Hidden,
								FlexShrink:   nsgocore.NoShrink,
								Background:   colors.Inset(),
							},
							Children: []nsgocore.Node{
								thumb.Render(cx, thumb.Spec{
									ImagePath:       ws.ItemImagePathCached(curItem),
									Ext:             curItem.Extension,
									MediaKind:       MediaKind(curItem),
									BlurFn:          func() bool { return ws.prefs.Get().PrivacyMode },
									DocSize:         22,
									ResolveFileIcon: host.ResolveFileIcon,
								}),
							},
						},
						nsgocore.View{
							Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0), Gap: 2},
							Children: []nsgocore.Node{
								nsgocore.Text{Content: curItem.Name, MaxLines: 1, Style: nsgocore.Style{FontSize: 14, FontWeight: ui.Semibold, Color: p.fg1}},
								nsgocore.Text{Content: metaSub, MaxLines: 1, Style: nsgocore.Style{FontSize: 11.5, FontFamily: ui.Mono, Color: p.fg3}},
							},
						},
					},
				}

				tagNodes := make([]nsgocore.Node, 0, len(curItem.Tags)+1)
				for _, t := range curItem.Tags {
					tagName := t
					tagNodes = append(tagNodes, nsgocore.View{
						TestID: "inspector-tag-" + tagName,
						Style: nsgocore.Style{
							Height:       nsgocore.Pt(26),
							Padding:      nsgocore.Symmetric(0, 10),
							CornerRadius: 7,
							Background:   p.surf2,
							Direction:    nsgocore.Row,
							AlignItems:   nsgocore.AlignCenter,
							Gap:          4,
						},
						OnPress: func(nsgocore.PressEvent) { ws.OpenTagFilter(tagName) },
						Children: []nsgocore.Node{
							nsgocore.Text{Content: tagName, Style: nsgocore.Style{FontSize: 12.5, Color: p.fg2}},
						},
					})
				}
				tagNodes = append(tagNodes, nsgocore.View{
					TestID: "inspector-add-tag-trigger",
					Role:   nsgocore.RoleButton,
					Style: nsgocore.Style{
						Height:       nsgocore.Pt(26),
						Padding:      nsgocore.Symmetric(0, 10),
						CornerRadius: 7,
						BorderWidth:  0.5,
						BorderColor:  ui.Alpha(p.accent, 0.45),
						Direction:    nsgocore.Row,
						AlignItems:   nsgocore.AlignCenter,
						Gap:          3,
					},
					OnPress: func(nsgocore.PressEvent) { addingTag.Set(!addingTag.Get()) },
					Children: []nsgocore.Node{
						icons.Static(icons.Plus(), 11, p.accent),
						nsgocore.Text{Content: tr.T("mobile.previewAdd"), Style: nsgocore.Style{FontSize: 12.5, Color: p.accent}},
					},
				})

				tagSectionKids := []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{
							Direction:    nsgocore.Row,
							Wrap:         nsgocore.Wrap,
							Gap:          6,
							Padding:      nsgocore.Symmetric(8, 10),
							CornerRadius: 10,
							BorderWidth:  0.5,
							BorderColor:  p.borderSubtle,
							Background:   cardBg,
						},
						Children: tagNodes,
					},
				}
				if addingTag.Get() {
					tagSectionKids = append(tagSectionKids, appui.Input(appui.InputSpec{
						TestID:      "inspector-add-tag",
						Placeholder: tr.T("inspector.addTag"),
						Value:       newTagSig.Get,
						OnChange:    newTagSig.Set,
						FullWidth:   true,
						OnSubmit: func(v string) {
							trimmed := strings.TrimSpace(v)
							if trimmed == "" || ws.svc == nil {
								return
							}
							_ = ws.svc.AddTagToItem(curItem.ID, trimmed)
							newTagSig.Set("")
							addingTag.Set(false)
							ws.RefreshAll()
						},
					}))
				}

				sections := []nsgocore.Node{
					hero,
				}

				if curItem.IsLinked {
					linkedCopy := curItem
					isBroken := linkedCopy.LinkStatus != "" && linkedCopy.LinkStatus != core.LinkStatusOK
					iconFn := icons.ExternalLink
					accentFg := colors.Accent()
					if isBroken {
						iconFn = icons.Unlink
						accentFg = colors.Danger()
					}
					curSyncMode := linkedCopy.LinkSyncMode
					if curSyncMode == "" && ws.svc != nil {
						curSyncMode = ws.svc.GetCrossLibrarySettings().DefaultLinkSync
					}
					syncChip := func(testID, mode, label string) nsgocore.Node {
						active := curSyncMode == mode
						bg := p.surf2
						fg := p.fg2
						if active {
							bg = p.btnPrimaryBg
							fg = p.btnPrimaryFg
						}
						return nsgocore.View{
							TestID: testID,
							Role:   nsgocore.RoleButton,
							Style: nsgocore.Style{
								FlexGrow:       1,
								Height:         nsgocore.Pt(30),
								CornerRadius:   8,
								Background:     bg,
								AlignItems:     nsgocore.AlignCenter,
								JustifyContent: nsgocore.JustifyCenter,
								Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.75)},
							},
							OnPress: func(nsgocore.PressEvent) {
								if ws.svc == nil {
									return
								}
								if updated, err := ws.svc.SetItemLinkSyncMode(linkedCopy.ID, mode); err == nil && updated != nil {
									ws.activeItem.Set(updated)
									ws.RefreshAll()
									ws.Toast(ui.ToastSuccess, tr.T("crossLibrary.syncModeUpdated"))
								}
							},
							Children: []nsgocore.Node{
								nsgocore.Text{Content: label, Style: nsgocore.Style{FontSize: 12, FontWeight: ui.Medium, Color: fg}},
							},
						}
					}
					sections = append(sections, nsgocore.View{
						TestID: "mobile-inspector-cross-library-card",
						Style: nsgocore.Style{
							Gap:          8,
							Padding:      nsgocore.All(10),
							CornerRadius: 10,
							BorderWidth:  0.5,
							BorderColor:  p.borderSubtle,
							Background:   cardBg,
						},
						Children: []nsgocore.Node{
							nsgocore.View{
								Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
								Children: []nsgocore.Node{
									icons.Static(iconFn(), 14, accentFg),
									nsgocore.Text{Content: formatCrossLibraryLinkStatus(tr, linkedCopy), Style: nsgocore.Style{FontSize: 12.5, FontWeight: ui.Medium, Color: accentFg}},
								},
							},
							nsgocore.View{
								Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 6},
								Children: []nsgocore.Node{
									syncChip("mobile-inspector-link-sync-bidirectional", core.LinkSyncModeBidirectional, tr.T("crossLibrary.syncBidirectional")),
									syncChip("mobile-inspector-link-sync-local", core.LinkSyncModeLocal, tr.T("crossLibrary.syncLocal")),
								},
							},
							nsgocore.View{
								Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 8},
								Children: []nsgocore.Node{
									appui.OutlineButton("mobile-inspector-link-jump", tr.T("crossLibrary.jumpToSource"), nil, func() {
										ws.ToggleInspector()
										ws.JumpToLinkedSource(linkedCopy)
									}),
									appui.SecondaryButton("mobile-inspector-link-materialize", tr.T("crossLibrary.materialize"), nil, func() {
										if ws.svc == nil {
											return
										}
										updated, err := ws.svc.MaterializeLinkedItem(linkedCopy.ID)
										if err != nil {
											ws.Toast(ui.ToastError, err.Error())
											return
										}
										if updated != nil {
											ws.activeItem.Set(updated)
										}
										ws.Toast(ui.ToastSuccess, tr.T("crossLibrary.materializedToast"))
										ws.RefreshAll()
									}),
								},
							},
						},
					})
				}

				sections = append(sections,
					secBox(tr.T("inspector.note"), nil, nsgocore.View{
						Style: nsgocore.Style{
							Padding:      nsgocore.Symmetric(6, 10),
							CornerRadius: 10,
							BorderWidth:  0.5,
							BorderColor:  p.borderSubtle,
							Background:   cardBg,
						},
						Children: []nsgocore.Node{
							appui.Input(appui.InputSpec{
								TestID:      "inspector-note",
								Multiline:   true,
								Placeholder: tr.T("inspector.notePlaceholder"),
								Value:       noteSig.Get,
								OnChange: func(v string) {
									noteSig.Set(v)
									persistMobileDetails(v, urlSig.GetUntracked(), saved.Rating, saved.Prompt, false)
								},
								FullWidth: true,
								Style:     nsgocore.Style{BorderWidth: 0, Background: nsgocore.Transparent, Padding: nsgocore.All(0)},
							}),
						},
					}),
					secBox(tr.T("inspector.tags"), nil, nsgocore.View{Style: nsgocore.Style{Gap: 6}, Children: tagSectionKids}),
				)

				if len(curItem.Palette) > 0 {
					paletteHex := strings.Join(curItem.Palette, ", ")
					limit := min(5, len(curItem.Palette))
					swatches := make([]nsgocore.Node, 0, limit)
					for _, hx := range curItem.Palette[:limit] {
						col := parseHexColorOrFallback(hx)
						label := strings.ToUpper(strings.TrimSpace(hx))
						swatches = append(swatches, nsgocore.View{
							Style: nsgocore.Style{FlexGrow: 1, FlexBasis: nsgocore.Pt(0), AlignItems: nsgocore.AlignCenter, Gap: 4},
							OnPress: func(nsgocore.PressEvent) {
								ws.ToggleColorFilter(hx)
							},
							Children: []nsgocore.Node{
								nsgocore.View{
									Style: nsgocore.Style{
										Width:        nsgocore.Pct(100),
										Height:       nsgocore.Pt(22),
										CornerRadius: 6,
										Background:   col,
										BorderWidth:  0.5,
										BorderColor:  p.borderSubtle,
									},
								},
								nsgocore.Text{Content: label, MaxLines: 1, Style: nsgocore.Style{FontSize: 10, FontFamily: ui.Mono, Color: p.fg3}},
							},
						})
					}
					sections = append(sections, secBox(
						tr.T("inspector.colorPalette"),
						appui.GhostIconButton("inspector-palette-copy", icons.Copy, tr.T("inspector.copied"), 22, func() {
							if ws.svc != nil {
								_ = ws.svc.WriteClipboardText(paletteHex)
							}
							ws.Toast(ui.ToastInfo, tr.T("inspector.copied"))
						}),
						nsgocore.View{
							Style: nsgocore.Style{
								Direction:    nsgocore.Row,
								Gap:          8,
								Padding:      nsgocore.All(10),
								CornerRadius: 10,
								BorderWidth:  0.5,
								BorderColor:  p.borderSubtle,
								Background:   cardBg,
							},
							Children: swatches,
						},
					))
				}

				sections = append(sections, secBox(
					tr.T("inspector.metadata"),
					nil,
					nsgocore.View{
						Style: nsgocore.Style{
							Gap:          6,
							Padding:      nsgocore.Symmetric(9, 12),
							CornerRadius: 10,
							BorderWidth:  0.5,
							BorderColor:  p.borderSubtle,
							Background:   cardBg,
						},
						Children: []nsgocore.Node{
							kvLine(tr.T("inspector.rating"), appui.RatingStars(cx, func() int {
								if act := ws.activeItem.Get(); act != nil && act.ID == curItem.ID {
									return act.Rating
								}
								return curItem.Rating
							}, func(r int) {
								persistMobileDetails(noteSig.GetUntracked(), urlSig.GetUntracked(), r, saved.Prompt, true)
							}, 5, "inspector-rating")),
							kvLine(tr.T("inspector.format"), nsgocore.Text{Content: ext, Style: nsgocore.Style{FontSize: 12.5, FontFamily: ui.Mono, Color: p.fg1}}),
							kvLine(tr.T("inspector.dimensions"), nsgocore.Text{Content: dim, Style: nsgocore.Style{FontSize: 12.5, FontFamily: ui.Mono, Color: p.fg1}}),
							kvLine(tr.T("inspector.size"), nsgocore.Text{Content: appui.FormatBytes(curItem.Size), Style: nsgocore.Style{FontSize: 12.5, FontFamily: ui.Mono, Color: p.fg1}}),
							kvLine(tr.T("inspector.importedAt"), nsgocore.Text{Content: formatUnixDate(curItem.CreatedAt), Style: nsgocore.Style{FontSize: 12.5, FontFamily: ui.Mono, Color: p.fg1}}),
						},
					},
				))

				importedFrom := tr.T("mobile.previewSourceLocal")
				if ws.IsRemote() {
					if rp := ws.RemotePeer(); rp != nil && rp.Name != "" {
						importedFrom = rp.Name
					}
				}
				sections = append(sections, secBox(
					tr.T("mobile.previewSource"),
					nil,
					nsgocore.View{
						Style: nsgocore.Style{
							Gap:          6,
							Padding:      nsgocore.Symmetric(9, 12),
							CornerRadius: 10,
							BorderWidth:  0.5,
							BorderColor:  p.borderSubtle,
							Background:   cardBg,
						},
						Children: []nsgocore.Node{
							kvLine(tr.T("mobile.previewImportedFrom"), nsgocore.Text{Content: importedFrom, Style: nsgocore.Style{FontSize: 12.5, Color: p.fg1}}),
							kvLine(tr.T("mobile.previewSourceLink"), nsgocore.View{
								Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0), AlignItems: nsgocore.AlignEnd},
								Children: []nsgocore.Node{
									appui.Input(appui.InputSpec{
										TestID:      "inspector-url",
										Placeholder: tr.T("inspector.urlPlaceholder"),
										Value:       urlSig.Get,
										OnChange: func(v string) {
											urlSig.Set(v)
											persistMobileDetails(noteSig.GetUntracked(), v, saved.Rating, saved.Prompt, false)
										},
										FullWidth: true,
										Style:     nsgocore.Style{BorderWidth: 0, Background: nsgocore.Transparent, Padding: nsgocore.All(0), TextAlign: nsgocore.TextAlignEnd, FontSize: 12.5},
									}),
								},
							}),
						},
					},
				))

				return nsgocore.View{
					TestID:   "inspector-detail",
					Style:    nsgocore.Style{Gap: 10},
					Children: sections,
				}
			}),
		},
	}

	footer := langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
		if host != nil && host.themeVer != nil {
			_ = host.themeVer.Get()
		}
		p := resolveMobilePalette(colors)
		sel := ws.selectedIDs.Get()
		item := ws.activeItem.Get()
		if len(sel) != 1 || item == nil || ws.InspectorTab() == "pages" {
			return nil
		}
		curItem := *item
		primaryTestID := "inspector-open-original"
		primaryLabel := tr.T("mobile.previewOpenOriginal")
		primaryIcon := icons.Download
		primaryAction := func() {
			if ws.svc != nil && curItem.ID != "" {
				_ = ws.svc.OpenWithDefaultApp(curItem.ID)
			}
		}

		shareRef := &nsgocore.Ref{}
		return nsgocore.View{
			TestID: "mobile-inspector-footer",
			Style: nsgocore.Style{
				Direction:  nsgocore.Row,
				Gap:        10,
				Padding:    nsgocore.Edges{Top: 9, Left: 16, Right: 16, Bottom: 8},
				Borders:    nsgocore.Edges{Top: 0.5},
				FlexShrink: nsgocore.NoShrink,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{BorderColor: resolveMobilePalette(colors).borderSubtle, Background: colors.Surface()}
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					TestID: "inspector-share",
					Ref:    shareRef,
					Role:   nsgocore.RoleButton,
					Style: nsgocore.Style{
						FlexGrow:       1,
						FlexBasis:      nsgocore.Pt(0),
						Height:         nsgocore.Pt(40),
						CornerRadius:   999,
						Background:     p.btnSecondaryBg,
						Direction:      nsgocore.Row,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
						Gap:            6,
						Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.75)},
					},
					OnPress: func(nsgocore.PressEvent) { ws.ShareItems([]string{curItem.ID}, tr, shareRef) },
					Children: []nsgocore.Node{
						icons.Static(icons.Share2(), 15, p.btnSecondaryFg),
						nsgocore.Text{Content: tr.T("mobile.previewShare"), Style: nsgocore.Style{FontSize: 14, FontWeight: ui.Medium, Color: p.btnSecondaryFg}},
					},
				},
				nsgocore.View{
					TestID: primaryTestID,
					Role:   nsgocore.RoleButton,
					Style: nsgocore.Style{
						FlexGrow:       1,
						FlexBasis:      nsgocore.Pt(0),
						Height:         nsgocore.Pt(40),
						CornerRadius:   999,
						Background:     p.btnPrimaryBg,
						Direction:      nsgocore.Row,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
						Gap:            6,
						Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.84)},
					},
					OnPress: func(nsgocore.PressEvent) { primaryAction() },
					Children: []nsgocore.Node{
						icons.Static(primaryIcon(), 15, p.btnPrimaryFg),
						nsgocore.Text{Content: primaryLabel, Style: nsgocore.Style{FontSize: 14, FontWeight: ui.Medium, Color: p.btnPrimaryFg}},
					},
				},
			},
		}
	})

	return []nsgocore.Node{header, body, footer}
}

func parseHexColorOrFallback(raw string) nsgocore.Color {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return nsgocore.RGB(0x888888)
	}
	var rgb uint32
	for i := 0; i < 6; i++ {
		c := s[i]
		var v uint32
		switch {
		case c >= '0' && c <= '9':
			v = uint32(c - '0')
		case c >= 'a' && c <= 'f':
			v = uint32(c - 'a' + 10)
		case c >= 'A' && c <= 'F':
			v = uint32(c - 'A' + 10)
		default:
			return nsgocore.RGB(0x888888)
		}
		rgb = (rgb << 4) | v
	}
	return nsgocore.RGB(rgb)
}
