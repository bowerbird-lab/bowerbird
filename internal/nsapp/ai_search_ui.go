package nsapp

import (
	"fmt"
	"strconv"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/pkg/aisearch"
	appui "bowerbird/pkg/ui"
	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func formatAISizeMB(bytes int64) string {
	if bytes <= 0 {
		return "0 MB"
	}
	mb := float64(bytes) / (1024 * 1024)
	if mb < 1 {
		return fmt.Sprintf("%.0f KB", float64(bytes)/1024)
	}
	return fmt.Sprintf("%.1f MB", mb)
}

func formatAISpeed(bps int64) string {
	if bps <= 0 {
		return ""
	}
	if bps >= 1024*1024 {
		return fmt.Sprintf("%.1f MB/s", float64(bps)/(1024*1024))
	}
	return fmt.Sprintf("%.0f KB/s", float64(bps)/1024)
}

func renderAISearchPluginCard(
	cx *nsgocore.Scope,
	host *Host,
	svc *core.Service,
	tr *i18n.Bundle,
) nsgocore.Node {
	if svc == nil {
		return nil
	}
	colors := ui.ColorsOf(cx)
	statusSig := nsgocore.NewSignalFunc(cx, svc.GetAISearchStatus(), nil)
	initialMirror := aisearch.DefaultMirrorBaseURL
	if host != nil && host.pluginHost != nil {
		if saved := strings.TrimSpace(host.pluginHost.GetSetting(core.AISearchPluginID, "mirror")); saved != "" {
			initialMirror = aisearch.NormalizeMirrorBaseURL(saved)
		}
	}
	mirrorSig := nsgocore.NewSignal(cx, initialMirror)
	netSig := nsgocore.NewSignalFunc(cx, svc.GetNetworkSettings(), nil)

	if host != nil {
		unsub := host.Subscribe(func(name string, payload any) {
			switch name {
			case core.AISearchStatusChangedEvent:
				if st, ok := payload.(core.AISearchStatus); ok {
					host.Post(func() { statusSig.Set(st) })
					return
				}
				host.Post(func() { statusSig.Set(svc.GetAISearchStatus()) })
			case core.NetworkSettingsChangedEvent:
				host.Post(func() {
					netSig.Set(svc.GetNetworkSettings())
					statusSig.Set(svc.GetAISearchStatus())
				})
			}
		})
		cx.Cleanup(unsub)
	}

	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		st := statusSig.Get()

		statusText := tr.T("aiSearch.statusNotDownloaded")
		badgeVariant := ui.BadgeNeutral
		switch {
		case st.Downloading:
			statusText = tr.Tf("aiSearch.statusDownloading", map[string]any{
				"percent": int(st.DownloadProgress * 100),
			})
			badgeVariant = ui.BadgeAccent
		case st.Loading:
			statusText = tr.T("aiSearch.statusLoading")
			badgeVariant = ui.BadgeAccent
		case st.Loaded:
			statusText = tr.T("aiSearch.statusLoaded")
			badgeVariant = ui.BadgeAccent
		case st.Downloaded:
			statusText = tr.T("aiSearch.statusDownloaded")
			badgeVariant = ui.BadgeNeutral
		}

		modelActions := make([]nsgocore.Node, 0, 3)
		switch {
		case st.Downloading:
			modelActions = append(modelActions, appui.SmallButton(
				ui.ButtonOutline,
				"ai-model-cancel-download",
				tr.T("common.cancel"),
				icons.X,
				func() {
					svc.CancelAIModelDownload()
					statusSig.Set(svc.GetAISearchStatus())
				},
			))
		case !st.Downloaded:
			modelActions = append(modelActions, appui.SmallButton(
				ui.ButtonPrimary,
				"ai-model-download",
				tr.Tf("aiSearch.downloadModelBtn", map[string]any{"size": formatAISizeMB(st.ExpectedBytes)}),
				icons.Download,
				func() {
					_ = svc.DownloadAIModel(mirrorSig.Get())
					statusSig.Set(svc.GetAISearchStatus())
				},
			))
		case st.Loading:
			modelActions = append(modelActions, appui.SmallButton(
				ui.ButtonOutline,
				"ai-model-loading",
				tr.T("aiSearch.statusLoading"),
				icons.RefreshCw,
				nil,
			))
		case st.Loaded:
			modelActions = append(modelActions,
				appui.SmallButton(
					ui.ButtonOutline,
					"ai-model-unload",
					tr.T("aiSearch.unloadModelBtn"),
					icons.X,
					func() {
						_ = svc.UnloadAIModel()
						statusSig.Set(svc.GetAISearchStatus())
					},
				),
				appui.SmallButton(
					ui.ButtonGhost,
					"ai-model-delete",
					tr.T("aiSearch.deleteModelBtn"),
					icons.Trash,
					func() {
						_ = svc.DeleteAIModel()
						statusSig.Set(svc.GetAISearchStatus())
					},
				),
			)
		default:
			modelActions = append(modelActions,
				appui.SmallButton(
					ui.ButtonPrimary,
					"ai-model-load",
					tr.T("aiSearch.loadModelBtn"),
					icons.Sparkles,
					func() {
						go func() {
							_ = svc.LoadAIModel()
							if host != nil {
								host.Post(func() { statusSig.Set(svc.GetAISearchStatus()) })
							}
						}()
					},
				),
				appui.SmallButton(
					ui.ButtonGhost,
					"ai-model-delete",
					tr.T("aiSearch.deleteModelBtn"),
					icons.Trash,
					func() {
						_ = svc.DeleteAIModel()
						statusSig.Set(svc.GetAISearchStatus())
					},
				),
			)
		}

		modelRows := make([]nsgocore.Node, 0, 8)
		if len(st.AvailableModels) > 0 {
			modelOpts := make([]ui.Option[string], 0, len(st.AvailableModels))
			for _, opt := range st.AvailableModels {
				lbl := fmt.Sprintf("%s (%dd · %s)", opt.Name, opt.Dim, formatAISizeMB(opt.ExpectedBytes))
				modelOpts = append(modelOpts, ui.Option[string]{Value: opt.ID, Label: lbl})
			}
			modelRows = append(modelRows, nsgocore.View{
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
					MinHeight:      nsgocore.Pt(44),
					Padding:        nsgocore.Symmetric(8, 4),
					Gap:            12,
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{FlexGrow: 1, FlexShrink: nsgocore.Shrink(1), MinWidth: nsgocore.Pt(0), Gap: 2},
						Children: []nsgocore.Node{
							ui.Text(tr.T("aiSearch.selectModelTitle"), 13, ui.Medium, colors.Text),
							ui.Text(tr.T("aiSearch.selectModelHelp"), 12, ui.Regular, colors.Muted),
						},
					},
					appui.StyledSelect(cx, appui.SelectSpec[string]{
						TestID:  "ai-model-select",
						Value:   func() string { return st.ModelID },
						Options: modelOpts,
						Width:   250,
						Style:   nsgocore.Style{CornerRadius: 999},
						OnChange: func(v string) {
							if v == st.ModelID || st.Downloading || st.Loading {
								return
							}
							_ = svc.SetAIModel(v)
							statusSig.Set(svc.GetAISearchStatus())
						},
					}),
				},
			})
		}
		modelRows = append(modelRows,
			nsgocore.View{
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
					MinHeight:      nsgocore.Pt(44),
					Padding:        nsgocore.Symmetric(8, 4),
					Gap:            12,
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{FlexGrow: 1, FlexShrink: nsgocore.Shrink(1), MinWidth: nsgocore.Pt(0), Gap: 2},
						Children: []nsgocore.Node{
							nsgocore.View{
								Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
								Children: []nsgocore.Node{
									ui.Text(st.ModelID, 13.5, ui.Semibold, colors.Text),
									appui.Badge(statusText, badgeVariant),
								},
							},
							ui.Text(tr.T("aiSearch.modelSubtitle"), 12, ui.Regular, colors.Muted),
						},
					},
					nsgocore.View{
						Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8, FlexShrink: nsgocore.NoShrink},
						Children: modelActions,
					},
				},
			},
			nsgocore.View{
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
					MinHeight:      nsgocore.Pt(44),
					Padding:        nsgocore.Symmetric(8, 4),
					Gap:            12,
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{FlexGrow: 1, FlexShrink: nsgocore.Shrink(1), MinWidth: nsgocore.Pt(0), Gap: 2},
						Children: []nsgocore.Node{
							ui.Text(tr.T("aiSearch.mirrorTitle"), 13, ui.Medium, colors.Text),
							ui.Text(tr.T("aiSearch.mirrorHelp"), 12, ui.Regular, colors.Muted),
						},
					},
					appui.StyledSelect(cx, appui.SelectSpec[string]{
						TestID: "ai-model-mirror-select",
						Value:  mirrorSig.Get,
						Options: []ui.Option[string]{
							{Value: aisearch.DefaultMirrorBaseURL, Label: "HuggingFace (huggingface.co)"},
							{Value: aisearch.HFChinaMirrorBaseURL, Label: "HF-Mirror (hf-mirror.com)"},
						},
						Width: 230,
						Style: nsgocore.Style{CornerRadius: 999},
						OnChange: func(v string) {
							mirrorSig.Set(v)
							if host != nil && host.pluginHost != nil {
								host.pluginHost.SetSetting(core.AISearchPluginID, "mirror", v)
							}
							statusSig.Set(svc.GetAISearchStatus())
						},
					}),
				},
			},
			func() nsgocore.Node {
				ns := netSig.Get()
				useProxy := strings.ToLower(strings.TrimSpace(ns.ProxyMode)) != core.ProxyModeDirect
				activeProxy := svc.ResolveActiveProxyForURL(mirrorSig.Get())
				proxyDesc := tr.Tf("aiSearch.proxyActiveHint", map[string]any{"proxy": activeProxy})
				if activeProxy == "direct" {
					proxyDesc = tr.T("aiSearch.proxyDirectHint")
				}
				return nsgocore.View{
					Style: nsgocore.Style{
						Direction:      nsgocore.Row,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifySpaceBetween,
						MinHeight:      nsgocore.Pt(44),
						Padding:        nsgocore.Symmetric(8, 4),
						Gap:            12,
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							Style: nsgocore.Style{FlexGrow: 1, FlexShrink: nsgocore.Shrink(1), MinWidth: nsgocore.Pt(0), Gap: 2},
							Children: []nsgocore.Node{
								ui.Text(tr.T("aiSearch.useProxyTitle"), 13, ui.Medium, colors.Text),
								ui.Text(proxyDesc, 12, ui.Regular, colors.Muted),
							},
						},
						appSwitch(cx, host, nil, "ai-model-proxy-toggle", func() bool { return useProxy }, func(enabled bool) {
							next := netSig.Get()
							if enabled {
								if strings.TrimSpace(next.CustomProxy) != "" && next.ProxyMode == core.ProxyModeCustom {
									next.ProxyMode = core.ProxyModeCustom
								} else {
									next.ProxyMode = core.ProxyModeSystem
								}
							} else {
								next.ProxyMode = core.ProxyModeDirect
							}
							_ = svc.SetNetworkSettings(next)
							netSig.Set(svc.GetNetworkSettings())
							statusSig.Set(svc.GetAISearchStatus())
						}),
					},
				}
			}(),
			nsgocore.View{
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
					MinHeight:      nsgocore.Pt(44),
					Padding:        nsgocore.Symmetric(8, 4),
					Gap:            12,
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{FlexGrow: 1, FlexShrink: nsgocore.Shrink(1), MinWidth: nsgocore.Pt(0), Gap: 2},
						Children: []nsgocore.Node{
							ui.Text(tr.T("aiSearch.modelDirTitle"), 13, ui.Medium, colors.Text),
							nsgocore.Text{
								Content:   st.ModelDir,
								MaxLines:  2,
								Style:     nsgocore.Style{FontSize: 11.5, FontFamily: ui.Mono},
								StyleFunc: ui.Colored(colors.Muted),
							},
						},
					},
					nsgocore.View{
						Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6, FlexShrink: nsgocore.NoShrink},
						Children: func() []nsgocore.Node {
							busy := st.Downloading || st.Loading
							btns := []nsgocore.Node{
								appui.Button(appui.ButtonSpec{
									TestID:   "ai-model-dir-pick",
									Text:     tr.T("aiSearch.chooseDirBtn"),
									Icon:     icons.FolderOpen,
									Variant:  ui.ButtonOutline,
									Size:     ui.SizeSmall,
									Disabled: func() bool { return busy },
									OnPress: func() {
										cx.PickDirectories(nsgocore.PickDirectoriesOptions{
											Title: tr.T("aiSearch.chooseDirTitle"),
										}, func(dirs []nsgocore.Directory, err error) {
											if err != nil || len(dirs) == 0 || strings.TrimSpace(dirs[0].Path) == "" {
												return
											}
											if setErr := svc.SetAIModelDir(dirs[0].Path); setErr != nil {
												statusSig.Set(svc.GetAISearchStatus())
												return
											}
											statusSig.Set(svc.GetAISearchStatus())
										})
									},
								}),
							}
							if st.CustomModelDir {
								btns = append(btns, appui.Button(appui.ButtonSpec{
									TestID:   "ai-model-dir-reset",
									Text:     tr.T("aiSearch.resetDirBtn"),
									Icon:     icons.RotateCcw,
									Variant:  ui.ButtonGhost,
									Size:     ui.SizeSmall,
									Disabled: func() bool { return busy },
									OnPress: func() {
										_ = svc.SetAIModelDir("")
										statusSig.Set(svc.GetAISearchStatus())
									},
								}))
							}
							return btns
						}(),
					},
				},
			},
		)

		if st.Downloading {
			dlVal := float32(st.DownloadProgress)
			dlLabel := fmt.Sprintf("%s — %s / %s", st.DownloadFile, formatAISizeMB(st.DownloadBytes), formatAISizeMB(st.DownloadTotal))
			if spd := formatAISpeed(st.DownloadSpeedBPS); spd != "" {
				dlLabel += " (" + spd + ")"
			}
			if st.ActiveProxy != "" {
				dlLabel += " · " + st.ActiveProxy
			}
			modelRows = append(modelRows, nsgocore.View{
				TestID: "ai-model-download-progress",
				Style:  nsgocore.Style{Padding: nsgocore.Symmetric(8, 4), Gap: 6},
				Children: []nsgocore.Node{
					ui.Text(dlLabel, 12, ui.Regular, colors.Muted),
					appui.Progress(cx, appui.ProgressSpec{
						TestID: "ai-model-download-bar",
						Value:  func() float32 { return dlVal },
					}),
				},
			})
		}

		if st.Downloaded && !st.Downloading {
			modelRows = append(modelRows, nsgocore.View{
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
					Padding:        nsgocore.Symmetric(8, 4),
					Gap:            12,
				},
				Children: []nsgocore.Node{
					ui.Text(tr.T("aiSearch.localModelSize"), 12.5, ui.Regular, colors.Muted),
					nsgocore.Text{
						Content:   formatAISizeMB(st.ModelSizeBytes),
						Style:     nsgocore.Style{FontSize: 12, FontFamily: ui.Mono},
						StyleFunc: ui.Colored(colors.Muted),
					},
				},
			})
		}

		if st.LastError != "" {
			modelRows = append(modelRows, nsgocore.View{
				Style: nsgocore.Style{Padding: nsgocore.Symmetric(6, 4)},
				Children: []nsgocore.Node{
					ui.Text(st.LastError, 12, ui.Regular, colors.Danger),
				},
			})
		}

		indexActions := make([]nsgocore.Node, 0, 2)
		if st.Indexing {
			indexActions = append(indexActions, appui.SmallButton(
				ui.ButtonOutline,
				"ai-index-cancel",
				tr.T("aiSearch.stopIndexBtn"),
				icons.X,
				func() {
					svc.CancelLibraryAIIndex()
					statusSig.Set(svc.GetAISearchStatus())
				},
			))
		} else if st.IndexModelMismatch {
			indexActions = append(indexActions, appui.Button(appui.ButtonSpec{
				TestID:   "ai-index-rebuild",
				Text:     tr.T("aiSearch.rebuildIndexBtn"),
				Icon:     icons.RefreshCw,
				Variant:  ui.ButtonPrimary,
				Size:     ui.SizeSmall,
				Disabled: func() bool { return !st.Loaded },
				OnPress: func() {
					_ = svc.RebuildLibraryAIIndex()
					statusSig.Set(svc.GetAISearchStatus())
				},
			}))
			indexActions = append(indexActions, appui.SmallButton(
				ui.ButtonGhost,
				"ai-index-clear",
				tr.T("aiSearch.clearIndexBtn"),
				icons.Trash,
				func() {
					_ = svc.ClearLibraryAIIndex()
					statusSig.Set(svc.GetAISearchStatus())
				},
			))
		} else {
			btnLabel := tr.T("aiSearch.buildIndexBtn")
			if st.IndexedCount > 0 && st.IndexedCount < st.TotalImages {
				btnLabel = tr.T("aiSearch.updateIndexBtn")
			}
			indexActions = append(indexActions, appui.Button(appui.ButtonSpec{
				TestID:   "ai-index-start",
				Text:     btnLabel,
				Icon:     icons.RefreshCw,
				Variant:  ui.ButtonOutline,
				Size:     ui.SizeSmall,
				Disabled: func() bool { return !st.Loaded },
				OnPress: func() {
					_ = svc.StartLibraryAIIndex()
					statusSig.Set(svc.GetAISearchStatus())
				},
			}))
			if st.IndexedCount > 0 {
				indexActions = append(indexActions, appui.SmallButton(
					ui.ButtonGhost,
					"ai-index-clear",
					tr.T("aiSearch.clearIndexBtn"),
					icons.Trash,
					func() {
						_ = svc.ClearLibraryAIIndex()
						statusSig.Set(svc.GetAISearchStatus())
					},
				))
			}
		}

		indexSummaryNodes := []nsgocore.Node{
			ui.Text(tr.Tf("aiSearch.indexedCount", map[string]any{
				"indexed": st.IndexedCount,
				"total":   st.TotalImages,
			}), 13.5, ui.Medium, colors.Text),
		}
		if st.IndexModelID != "" {
			indexSummaryNodes = append(indexSummaryNodes, ui.Text(tr.Tf("aiSearch.boundModelInfo", map[string]any{
				"model": st.IndexModelID,
				"dim":   st.IndexModelDim,
			}), 12, ui.Regular, colors.Muted))
		}
		if st.IndexModelMismatch {
			indexSummaryNodes = append(indexSummaryNodes, ui.Text(tr.Tf("aiSearch.modelMismatchWarning", map[string]any{
				"indexModel":  st.IndexModelID,
				"activeModel": st.ModelID,
			}), 12, ui.Medium, colors.Danger))
		} else {
			indexSummaryNodes = append(indexSummaryNodes, ui.Text(tr.T("aiSearch.indexHelp"), 12, ui.Regular, colors.Muted))
		}

		indexRows := []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
					MinHeight:      nsgocore.Pt(44),
					Padding:        nsgocore.Symmetric(8, 4),
					Gap:            12,
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style:    nsgocore.Style{FlexGrow: 1, FlexShrink: nsgocore.Shrink(1), MinWidth: nsgocore.Pt(0), Gap: 2},
						Children: indexSummaryNodes,
					},
					nsgocore.View{
						Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8, FlexShrink: nsgocore.NoShrink},
						Children: indexActions,
					},
				},
			},
			func() nsgocore.Node {
				maxC := st.MaxIndexConcurrency
				if maxC < 1 {
					maxC = core.MaxAIIndexConcurrency()
				}
				defaultC := core.DefaultAIIndexConcurrency()
				concOpts := []ui.Option[string]{
					{
						Value: "0",
						Label: tr.Tf("aiSearch.concurrencyAuto", map[string]any{"n": defaultC}),
					},
				}
				for _, n := range []int{1, 2, 3, 4, 6, 8, 12, 16} {
					if n > maxC {
						continue
					}
					concOpts = append(concOpts, ui.Option[string]{
						Value: strconv.Itoa(n),
						Label: tr.Tf("aiSearch.concurrencyN", map[string]any{"n": n}),
					})
				}
				return nsgocore.View{
					Style: nsgocore.Style{
						Direction:      nsgocore.Row,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifySpaceBetween,
						MinHeight:      nsgocore.Pt(44),
						Padding:        nsgocore.Symmetric(8, 4),
						Gap:            12,
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							Style: nsgocore.Style{FlexGrow: 1, FlexShrink: nsgocore.Shrink(1), MinWidth: nsgocore.Pt(0), Gap: 2},
							Children: []nsgocore.Node{
								ui.Text(tr.T("aiSearch.concurrencyTitle"), 13, ui.Medium, colors.Text),
								ui.Text(tr.Tf("aiSearch.concurrencyHelp", map[string]any{"max": maxC}), 12, ui.Regular, colors.Muted),
							},
						},
						appui.StyledSelect(cx, appui.SelectSpec[string]{
							TestID:  "ai-index-concurrency-select",
							Value:   func() string { return strconv.Itoa(st.IndexConcurrency) },
							Options: concOpts,
							Width:   180,
							Style:   nsgocore.Style{CornerRadius: 999},
							OnChange: func(v string) {
								if parsed, err := strconv.Atoi(v); err == nil {
									_ = svc.SetAIIndexConcurrency(parsed)
									statusSig.Set(svc.GetAISearchStatus())
								}
							},
						}),
					},
				}
			}(),
		}

		if st.Indexing {
			var idxProgress float32
			if st.IndexTotal > 0 {
				idxProgress = float32(st.IndexProcessed) / float32(st.IndexTotal)
			}
			indexRows = append(indexRows, nsgocore.View{
				TestID: "ai-index-progress",
				Style:  nsgocore.Style{Padding: nsgocore.Symmetric(8, 4), Gap: 6},
				Children: []nsgocore.Node{
					ui.Text(tr.Tf("aiSearch.indexingProgress", map[string]any{
						"done":  st.IndexProcessed,
						"total": st.IndexTotal,
					}), 12, ui.Regular, colors.Muted),
					appui.Progress(cx, appui.ProgressSpec{
						TestID: "ai-index-progress-bar",
						Value:  func() float32 { return idxProgress },
					}),
				},
			})
		}

		return nsgocore.View{
			TestID: "ai-search-plugin-panel",
			Style:  nsgocore.Style{Gap: 20, Width: nsgocore.Pct(100)},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{Gap: 8},
					Children: []nsgocore.Node{
						ui.Text(tr.T("aiSearch.modelSectionTitle"), 13, ui.Semibold, colors.Text),
						renderPluginBorderlessList(cx, modelRows),
					},
				},
				nsgocore.View{
					Style: nsgocore.Style{Gap: 8},
					Children: []nsgocore.Node{
						ui.Text(tr.T("aiSearch.indexSectionTitle"), 13, ui.Semibold, colors.Text),
						renderPluginBorderlessList(cx, indexRows),
					},
				},
			},
		}
	})
}
