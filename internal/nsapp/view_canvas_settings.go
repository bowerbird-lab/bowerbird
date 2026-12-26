package nsapp

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderCanvasSettingsCategory(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle) ui.SettingsCategory {
	var svc *core.Service
	if host != nil {
		svc = host.svc
	}
	if svc == nil && ws != nil {
		svc = ws.svc
	}
	initial := core.DefaultCanvasBrushSettings()
	if svc != nil {
		initial = svc.GetCanvasBrushSettings()
	}
	stabEnabled := nsgocore.NewSignal(cx, initial.StabilizationEnabled)
	stabStrength := nsgocore.NewSignal(cx, float64(initial.StabilizationStrength))
	preserveCorners := nsgocore.NewSignal(cx, initial.PreserveCorners)

	persist := func() {
		if svc == nil {
			return
		}
		_ = svc.SetCanvasBrushSettings(core.CanvasBrushSettings{
			StabilizationEnabled:  stabEnabled.GetUntracked(),
			StabilizationStrength: int(math.Round(stabStrength.GetUntracked())),
			PreserveCorners:       preserveCorners.GetUntracked(),
		})
	}

	return ui.SettingsCategory{
		ID:    "canvas",
		Title: tr.T("settings.nav.canvas"),
		Icon:  settingsCatIcon(icons.Infinity),
		Groups: []ui.SettingsGroup{
			{
				ID:    "canvas-brush",
				Title: tr.T("canvas.brushSettingsTitle"),
				Items: []ui.SettingsItem{
					{
						ID:          "canvas-stabilization-enabled",
						Title:       tr.T("canvas.stabilizationEnabled"),
						Description: tr.T("canvas.stabilizationEnabledDesc"),
						Keywords:    []string{"canvas", "brush", "stabilization", "smoothing", "jitter", "streamline", "画布", "画笔", "防抖", "平滑"},
						Control: appSwitch(cx, host, ws, "settings-canvas-stabilization-enabled", stabEnabled.Get, func(v bool) {
							stabEnabled.Set(v)
							persist()
						}),
					},
					{
						ID:          "canvas-stabilization-strength",
						Title:       tr.T("canvas.stabilizationStrength"),
						Description: tr.T("canvas.stabilizationStrengthDesc"),
						Keywords:    []string{"canvas", "brush", "stabilization", "strength", "smoothing", "画布", "画笔", "防抖", "强度"},
						Control: nsgocore.View{
							Style: nsgocore.Style{
								Direction:  nsgocore.Row,
								AlignItems: nsgocore.AlignCenter,
								Gap:        10,
								Width:      nsgocore.Pt(220),
							},
							Children: []nsgocore.Node{
								nsgocore.View{
									Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(120)},
									Children: []nsgocore.Node{
										appui.Slider(appui.SliderSpec{
											TestID:    "settings-canvas-stabilization-strength",
											Min:       0,
											Max:       100,
											Step:      5,
											Value:     stabStrength.Get,
											Disabled:  func() bool { return !stabEnabled.Get() },
											ShowValue: true,
											FormatValue: func(v float64) string {
												return fmt.Sprintf("%d%%", int(math.Round(v)))
											},
											OnChange: func(v float64) {
												stabStrength.Set(math.Round(v))
												persist()
											},
										}),
									},
								},
							},
						},
					},
					{
						ID:          "canvas-preserve-corners",
						Title:       tr.T("canvas.preserveCorners"),
						Description: tr.T("canvas.preserveCornersDesc"),
						Keywords:    []string{"canvas", "brush", "corner", "sharp", "stabilization", "画布", "画笔", "拐点", "锐角", "防抖"},
						Control: appSwitch(cx, host, ws, "settings-canvas-preserve-corners", preserveCorners.Get, func(v bool) {
							preserveCorners.Set(v)
							persist()
						}),
					},
				},
			},
		},
	}
}

func renderAIImageSettingsCategory(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle) ui.SettingsCategory {
	var svc *core.Service
	if host != nil {
		svc = host.svc
	}
	if svc == nil && ws != nil {
		svc = ws.svc
	}
	initial := core.DefaultAIImageSettings()
	if svc != nil {
		initial = svc.GetAIImageSettings()
	}
	baseURL := nsgocore.NewSignal(cx, initial.BaseURL)
	apiKey := nsgocore.NewSignal(cx, initial.APIKey)
	model := nsgocore.NewSignal(cx, initial.Model)
	models := nsgocore.NewSignalFunc(cx, slices.Clone(initial.AvailableModels()), slices.Equal[[]string])
	customModelDraft := nsgocore.NewSignal(cx, "")
	fetchedModels := nsgocore.NewSignalFunc[[]string](cx, nil, slices.Equal[[]string])
	modelFilter := nsgocore.NewSignal(cx, "")
	fetchingModels := nsgocore.NewSignal(cx, false)
	fetchMsg := nsgocore.NewSignal(cx, "")
	defaultSize := nsgocore.NewSignal(cx, initial.DefaultSize)
	useProxy := nsgocore.NewSignal(cx, initial.UseProxy)
	statusMsg := nsgocore.NewSignal(cx, "")

	addModelToList := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		cur := models.GetUntracked()
		if !slices.Contains(cur, id) {
			next := append(slices.Clone(cur), id)
			models.Set(next)
		}
		if strings.TrimSpace(model.GetUntracked()) == "" {
			model.Set(id)
		}
	}

	removeModelFromList := func(id string) {
		cur := models.GetUntracked()
		next := make([]string, 0, len(cur))
		for _, m := range cur {
			if m != id {
				next = append(next, m)
			}
		}
		models.Set(next)
		if model.GetUntracked() == id {
			if len(next) > 0 {
				model.Set(next[0])
			} else {
				model.Set("")
			}
		}
	}

	toggleFetchedModel := func(id string) {
		if slices.Contains(models.GetUntracked(), id) {
			removeModelFromList(id)
		} else {
			addModelToList(id)
		}
	}

	fetchRemoteModels := func() {
		if svc == nil || fetchingModels.GetUntracked() {
			return
		}
		urlVal := strings.TrimSpace(baseURL.GetUntracked())
		keyVal := strings.TrimSpace(apiKey.GetUntracked())
		proxyVal := useProxy.GetUntracked()
		if urlVal == "" {
			fetchMsg.Set(tr.T("canvas.aiFetchModelsNeedURL"))
			return
		}
		fetchingModels.Set(true)
		fetchMsg.Set(tr.T("canvas.aiFetchingModels"))
		run := func() {
			list, err := svc.FetchAIImageModels(context.Background(), urlVal, keyVal, proxyVal)
			apply := func() {
				fetchingModels.Set(false)
				if err != nil {
					fetchMsg.Set(err.Error())
					return
				}
				fetchedModels.Set(list)
				if len(list) == 0 {
					fetchMsg.Set(tr.T("canvas.aiFetchModelsEmpty"))
					return
				}
				fetchMsg.Set(tr.Tf("canvas.aiFetchModelsSuccess", map[string]any{"count": len(list)}))
			}
			if ws != nil {
				ws.postUI(apply)
			} else {
				apply()
			}
		}
		if ws != nil && ws.syncLoad {
			run()
			return
		}
		go run()
	}

	save := func() {
		if svc == nil {
			return
		}
		cfg := core.NormalizeAIImageSettings(core.AIImageSettings{
			BaseURL:     baseURL.Get(),
			APIKey:      apiKey.Get(),
			Model:       model.Get(),
			Models:      models.Get(),
			DefaultSize: defaultSize.Get(),
			UseProxy:    useProxy.Get(),
		})
		if err := svc.SetAIImageSettings(cfg); err != nil {
			statusMsg.Set(err.Error())
			return
		}
		model.Set(cfg.Model)
		models.Set(slices.Clone(cfg.Models))
		statusMsg.Set(tr.T("canvas.aiSettingsSaved"))
	}

	sizeOptions := []ui.Option[string]{
		{Value: "1024x1024", Label: "1024×1024 (1:1)"},
		{Value: "1024x1536", Label: "1024×1536 (2:3)"},
		{Value: "1536x1024", Label: "1536×1024 (3:2)"},
		{Value: "1536x1536", Label: "1536×1536 (1.5K)"},
		{Value: "2048x2048", Label: "2048×2048 (2K)"},
	}

	return ui.SettingsCategory{
		ID:    "ai-image",
		Title: tr.T("settings.nav.aiImage"),
		Icon:  settingsCatIcon(icons.Sparkles),
		Groups: []ui.SettingsGroup{
			{
				ID:    "ai-image-api",
				Title: tr.T("canvas.aiSettingsTitle"),
				Items: []ui.SettingsItem{
					{
						ID:          "ai-image-base-url",
						Title:       tr.T("canvas.aiBaseURL"),
						Description: tr.T("canvas.aiSettingsSubtitle"),
						Keywords:    []string{"ai", "image", "canvas", "api", "openai", "base", "url", "生图", "画布"},
						Stacked:     true,
						Content: appui.Input(appui.InputSpec{
							TestID:      "settings-ai-image-base-url",
							Placeholder: tr.T("canvas.aiBaseURLPlaceholder"),
							FullWidth:   true,
							Value:       baseURL.Get,
							OnChange:    baseURL.Set,
						}),
					},
					{
						ID:       "ai-image-api-key",
						Title:    tr.T("canvas.aiAPIKey"),
						Keywords: []string{"ai", "image", "canvas", "api", "key", "token", "密钥", "生图"},
						Stacked:  true,
						Content: appui.Input(appui.InputSpec{
							TestID:      "settings-ai-image-api-key",
							Placeholder: tr.T("canvas.aiAPIKeyPlaceholder"),
							FullWidth:   true,
							Value:       apiKey.Get,
							OnChange:    apiKey.Set,
						}),
					},
					{
						ID:       "ai-image-model",
						Title:    tr.T("canvas.aiModel"),
						Keywords: []string{"ai", "image", "canvas", "model", "models", "模型", "多模型", "生图"},
						Stacked:  true,
						Content: nsgocore.View{
							Style: nsgocore.Style{Direction: nsgocore.Column, Gap: 8, Width: nsgocore.Pct(100)},
							Children: []nsgocore.Node{
								nsgocore.View{
									Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
									Children: []nsgocore.Node{
										nsgocore.View{
											Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
											Children: []nsgocore.Node{
												appui.Input(appui.InputSpec{
													TestID:      "settings-ai-image-model",
													Placeholder: tr.T("canvas.aiModelPlaceholder"),
													FullWidth:   true,
													Value:       model.Get,
													OnChange:    model.Set,
												}),
											},
										},
										appui.SmallButton(ui.ButtonOutline, "settings-ai-image-add-current-model", tr.T("canvas.aiAddModel"), icons.Plus, func() {
											v := strings.TrimSpace(model.GetUntracked())
											if v != "" {
												addModelToList(v)
											}
										}),
										appui.SmallButton(ui.ButtonOutline, "settings-ai-image-fetch-models", tr.T("canvas.aiFetchModels"), icons.RefreshCw, fetchRemoteModels),
									},
								},
								nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
									msg := fetchMsg.Get()
									if msg == "" {
										return nil
									}
									return ui.Text(msg, 11.5, ui.Regular, ui.ColorsOf(cx).Muted)
								}),
								nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
									colors := ui.ColorsOf(cx)
									list := models.Get()
									if len(list) == 0 {
										return nil
									}
									activeModel := model.Get()
									chips := make([]nsgocore.Node, 0, len(list))
									for _, mID := range list {
										mid := mID
										isDef := mid == activeModel
										chips = append(chips, nsgocore.View{
											TestID: "settings-ai-model-chip-" + mid,
											Style: nsgocore.Style{
												Direction:    nsgocore.Row,
												AlignItems:   nsgocore.AlignCenter,
												Gap:          5,
												Padding:      nsgocore.Symmetric(4, 8),
												CornerRadius: 999,
												BorderWidth:  1,
											},
											StyleFunc: func() nsgocore.Style {
												if isDef {
													return nsgocore.Style{
														Background:  colors.Accent().Faded(0.16),
														BorderColor: colors.Accent(),
													}
												}
												return nsgocore.Style{
													Background:  colors.Surface(),
													BorderColor: colors.Border(),
													Hover:       &nsgocore.Style{Background: colors.Hover()},
												}
											},
											OnPress: func(nsgocore.PressEvent) {
												model.Set(mid)
											},
											Children: []nsgocore.Node{
												nsgocore.Text{
													Content: mid,
													Style:   nsgocore.Style{FontSize: 11.5, FontWeight: ui.Medium},
													StyleFunc: func() nsgocore.Style {
														if isDef {
															return nsgocore.Style{Color: colors.Accent()}
														}
														return nsgocore.Style{Color: colors.Text()}
													},
												},
												nsgocore.View{
													TestID: "settings-ai-model-remove-" + mid,
													Role:   nsgocore.RoleButton,
													OnPress: func(nsgocore.PressEvent) {
														removeModelFromList(mid)
													},
													Style: nsgocore.Style{
														Width:          nsgocore.Pt(16),
														Height:         nsgocore.Pt(16),
														CornerRadius:   8,
														AlignItems:     nsgocore.AlignCenter,
														JustifyContent: nsgocore.JustifyCenter,
													},
													Children: []nsgocore.Node{
														icons.Node(icons.X, 11, colors.Muted),
													},
												},
											},
										})
									}
									return nsgocore.View{
										Style: nsgocore.Style{Direction: nsgocore.Column, Gap: 4},
										Children: []nsgocore.Node{
											ui.Text(tr.T("canvas.aiEnabledModelsHint"), 11, ui.Regular, colors.Muted),
											nsgocore.View{
												Style: nsgocore.Style{
													Direction: nsgocore.Row,
													Wrap:      nsgocore.Wrap,
													Gap:       6,
												},
												Children: chips,
											},
										},
									}
								}),
								nsgocore.View{
									Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
									Children: []nsgocore.Node{
										nsgocore.View{
											Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
											Children: []nsgocore.Node{
												appui.Input(appui.InputSpec{
													TestID:      "settings-ai-image-custom-model",
													Placeholder: tr.T("canvas.aiAddModelPlaceholder"),
													FullWidth:   true,
													Value:       customModelDraft.Get,
													OnChange:    customModelDraft.Set,
													OnSubmit: func(v string) {
														addModelToList(v)
														customModelDraft.Set("")
													},
												}),
											},
										},
										appui.SmallButton(ui.ButtonOutline, "settings-ai-image-add-model", tr.T("canvas.aiAddModel"), icons.Plus, func() {
											addModelToList(customModelDraft.GetUntracked())
											customModelDraft.Set("")
										}),
									},
								},
								nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
									remote := fetchedModels.Get()
									if len(remote) == 0 {
										return nil
									}
									colors := ui.ColorsOf(cx)
									q := strings.ToLower(strings.TrimSpace(modelFilter.Get()))
									enabled := models.Get()
									rows := make([]nsgocore.Node, 0, min(len(remote), 40))
									for _, mID := range remote {
										if q != "" && !strings.Contains(strings.ToLower(mID), q) {
											continue
										}
										mid := mID
										checked := slices.Contains(enabled, mid)
										rows = append(rows, nsgocore.View{
											TestID: "settings-ai-remote-model-" + mid,
											Role:   nsgocore.RoleButton,
											OnPress: func(nsgocore.PressEvent) {
												toggleFetchedModel(mid)
											},
											Style: nsgocore.Style{
												Direction:      nsgocore.Row,
												AlignItems:     nsgocore.AlignCenter,
												JustifyContent: nsgocore.JustifySpaceBetween,
												Padding:        nsgocore.Symmetric(5, 8),
												CornerRadius:   6,
											},
											StyleFunc: func() nsgocore.Style {
												if checked {
													return nsgocore.Style{Background: colors.Accent().Faded(0.14)}
												}
												return nsgocore.Style{
													Background: nsgocore.Transparent,
													Hover:      &nsgocore.Style{Background: colors.Hover()},
												}
											},
											Children: []nsgocore.Node{
												ui.Text(mid, 12, ui.Regular, colors.Text),
												nsgocore.Show{
													When: func() bool { return checked },
													Then: func(*nsgocore.Scope) nsgocore.Node {
														return icons.Node(icons.Check, 13, colors.Accent)
													},
												},
											},
										})
										if len(rows) >= 60 {
											break
										}
									}
									return nsgocore.View{
										TestID: "settings-ai-remote-models-box",
										Style: nsgocore.Style{
											Direction:    nsgocore.Column,
											Gap:          6,
											Padding:      nsgocore.All(8),
											CornerRadius: 8,
											BorderWidth:  1,
										},
										StyleFunc: func() nsgocore.Style {
											return nsgocore.Style{Background: colors.Inset(), BorderColor: colors.Border()}
										},
										Children: []nsgocore.Node{
											appui.Input(appui.InputSpec{
												TestID:      "settings-ai-remote-models-filter",
												Placeholder: tr.T("canvas.aiFilterModelsPlaceholder"),
												FullWidth:   true,
												Value:       modelFilter.Get,
												OnChange:    modelFilter.Set,
											}),
											nsgocore.Scroll{
												Style: nsgocore.Style{MaxHeight: nsgocore.Pt(180)},
												Children: []nsgocore.Node{
													nsgocore.View{
														Style:    nsgocore.Style{Direction: nsgocore.Column, Gap: 2},
														Children: rows,
													},
												},
											},
										},
									}
								}),
							},
						},
					},
					{
						ID:       "ai-image-size",
						Title:    tr.T("canvas.aiDefaultSize"),
						Keywords: []string{"ai", "image", "size", "ratio", "尺寸", "比例"},
						Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
							TestID:   "settings-ai-image-size",
							Value:    defaultSize.Get,
							Options:  sizeOptions,
							OnChange: defaultSize.Set,
						}),
					},
					{
						ID:       "ai-image-use-proxy",
						Title:    tr.T("canvas.aiUseProxy"),
						Keywords: []string{"ai", "proxy", "network", "代理", "网络"},
						Control:  appSwitch(cx, host, ws, "settings-ai-image-use-proxy", useProxy.Get, useProxy.Set),
					},
					{
						ID:      "ai-image-save",
						Title:   tr.T("common.save"),
						Stacked: true,
						Content: nsgocore.View{
							Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 10},
							Children: []nsgocore.Node{
								appui.PrimaryButton("settings-ai-image-save", tr.T("common.save"), icons.Check, save),
								nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
									msg := statusMsg.Get()
									if msg == "" {
										return nil
									}
									return ui.Text(msg, 12, ui.Regular, ui.ColorsOf(cx).Muted)
								}),
							},
						},
					},
				},
			},
		},
	}
}
