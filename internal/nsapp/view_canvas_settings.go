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
		initial = core.NormalizeAIImageSettings(svc.GetAIImageSettings())
	}
	baseURL := nsgocore.NewSignal(cx, initial.BaseURL)
	apiKey := nsgocore.NewSignal(cx, initial.APIKey)
	apiFormat := nsgocore.NewSignal(cx, initial.APIFormat)
	model := nsgocore.NewSignal(cx, initial.Model)
	models := nsgocore.NewSignalFunc(cx, slices.Clone(initial.AvailableModels()), slices.Equal[[]string])
	customModelDraft := nsgocore.NewSignal(cx, "")
	fetchedModels := nsgocore.NewSignalFunc[[]string](cx, nil, slices.Equal[[]string])
	modelFilter := nsgocore.NewSignal(cx, "")
	fetchingModels := nsgocore.NewSignal(cx, false)
	fetchMsg := nsgocore.NewSignal(cx, "")
	defaultRes := nsgocore.NewSignal(cx, initial.DefaultResolution)
	quality := nsgocore.NewSignal(cx, initial.Quality)
	background := nsgocore.NewSignal(cx, initial.Background)
	outputFormat := nsgocore.NewSignal(cx, initial.OutputFormat)
	inputFidelity := nsgocore.NewSignal(cx, initial.InputFidelity)
	moderation := nsgocore.NewSignal(cx, initial.Moderation)
	timeoutSec := nsgocore.NewSignal(cx, float64(initial.TimeoutSeconds))
	useProxy := nsgocore.NewSignal(cx, initial.UseProxy)

	videoBaseURL := nsgocore.NewSignal(cx, initial.VideoBaseURL)
	videoAPIKey := nsgocore.NewSignal(cx, initial.VideoAPIKey)
	videoAPIFormat := nsgocore.NewSignal(cx, initial.VideoAPIFormat)
	videoModel := nsgocore.NewSignal(cx, initial.VideoModel)
	videoModels := nsgocore.NewSignalFunc(cx, slices.Clone(initial.AvailableVideoModels()), slices.Equal[[]string])
	customVideoModelDraft := nsgocore.NewSignal(cx, "")
	videoAspect := nsgocore.NewSignal(cx, initial.VideoAspectRatio)
	videoRes := nsgocore.NewSignal(cx, initial.VideoResolution)
	videoDuration := nsgocore.NewSignal(cx, fmt.Sprintf("%d", initial.VideoDuration))
	videoAudio := nsgocore.NewSignal(cx, initial.VideoAudioEnabled())

	persist := func() {
		if svc == nil {
			return
		}
		durVal := 8
		_, _ = fmt.Sscanf(videoDuration.GetUntracked(), "%d", &durVal)
		audioOn := videoAudio.GetUntracked()
		_, resolvedDefSize := core.ResolveImageAspectAndSize(initial.DefaultAspectRatio, defaultRes.GetUntracked(), "", model.GetUntracked())
		cfg := core.NormalizeAIImageSettings(core.AIImageSettings{
			BaseURL:            baseURL.GetUntracked(),
			APIKey:             apiKey.GetUntracked(),
			APIFormat:          apiFormat.GetUntracked(),
			Model:              model.GetUntracked(),
			Models:             models.GetUntracked(),
			DefaultSize:        resolvedDefSize,
			DefaultAspectRatio: initial.DefaultAspectRatio,
			DefaultResolution:  defaultRes.GetUntracked(),
			Quality:            quality.GetUntracked(),
			Background:         background.GetUntracked(),
			OutputFormat:       outputFormat.GetUntracked(),
			InputFidelity:      inputFidelity.GetUntracked(),
			Moderation:         moderation.GetUntracked(),
			TimeoutSeconds:     int(math.Round(timeoutSec.GetUntracked())),
			UseProxy:           useProxy.GetUntracked(),
			VideoBaseURL:       videoBaseURL.GetUntracked(),
			VideoAPIKey:        videoAPIKey.GetUntracked(),
			VideoAPIFormat:     videoAPIFormat.GetUntracked(),
			VideoModel:         videoModel.GetUntracked(),
			VideoModels:        videoModels.GetUntracked(),
			VideoAspectRatio:   videoAspect.GetUntracked(),
			VideoResolution:    videoRes.GetUntracked(),
			VideoDuration:      durVal,
			VideoGenerateAudio: &audioOn,
		})
		_ = svc.SetAIImageSettings(cfg)
	}

	addVideoModelToList := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		cur := videoModels.GetUntracked()
		if !slices.Contains(cur, id) {
			videoModels.Set(append(slices.Clone(cur), id))
		}
		if strings.TrimSpace(videoModel.GetUntracked()) == "" {
			videoModel.Set(id)
		}
		persist()
	}

	removeVideoModelFromList := func(id string) {
		cur := videoModels.GetUntracked()
		next := make([]string, 0, len(cur))
		for _, m := range cur {
			if m != id {
				next = append(next, m)
			}
		}
		videoModels.Set(next)
		if videoModel.GetUntracked() == id {
			if len(next) > 0 {
				videoModel.Set(next[0])
			} else {
				videoModel.Set("")
			}
		}
		persist()
	}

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
		persist()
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
		persist()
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

	apiFormatOptions := []ui.Option[string]{
		{Value: core.AIAPIFormatAuto, Label: tr.T("canvas.aiFormatAuto")},
		{Value: core.AIAPIFormatOpenAI, Label: tr.T("canvas.aiFormatOpenAI")},
		{Value: core.AIAPIFormatGemini, Label: tr.T("canvas.aiFormatGemini")},
	}
	resOptions := []ui.Option[string]{
		{Value: "1K", Label: "1K"},
		{Value: "2K", Label: "2K"},
		{Value: "4K", Label: "4K"},
	}
	qualityOptions := []ui.Option[string]{
		{Value: "auto", Label: tr.T("canvas.aiOptAuto")},
		{Value: "low", Label: tr.T("canvas.aiQualityLow")},
		{Value: "medium", Label: tr.T("canvas.aiQualityMedium")},
		{Value: "high", Label: tr.T("canvas.aiQualityHigh")},
	}
	backgroundOptions := []ui.Option[string]{
		{Value: "auto", Label: tr.T("canvas.aiOptAuto")},
		{Value: "transparent", Label: tr.T("canvas.aiBgTransparent")},
		{Value: "opaque", Label: tr.T("canvas.aiBgOpaque")},
	}
	outputFormatOptions := []ui.Option[string]{
		{Value: "png", Label: "PNG"},
		{Value: "jpeg", Label: "JPEG"},
		{Value: "webp", Label: "WebP"},
	}
	fidelityOptions := []ui.Option[string]{
		{Value: "auto", Label: tr.T("canvas.aiOptAuto")},
		{Value: "low", Label: tr.T("canvas.aiQualityLow")},
		{Value: "high", Label: tr.T("canvas.aiQualityHigh")},
	}
	moderationOptions := []ui.Option[string]{
		{Value: "auto", Label: tr.T("canvas.aiOptAuto")},
		{Value: "low", Label: tr.T("canvas.aiQualityLow")},
	}
	videoAspectOptions := []ui.Option[string]{
		{Value: "16:9", Label: "16:9"},
		{Value: "9:16", Label: "9:16"},
		{Value: "1:1", Label: "1:1"},
	}
	videoResOptions := []ui.Option[string]{
		{Value: "720p", Label: "720p"},
		{Value: "1080p", Label: "1080p"},
	}
	videoDurOptions := []ui.Option[string]{
		{Value: "4", Label: "4s"},
		{Value: "8", Label: "8s"},
		{Value: "12", Label: "12s"},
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
							OnChange: func(v string) {
								baseURL.Set(v)
								persist()
							},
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
							OnChange: func(v string) {
								apiKey.Set(v)
								persist()
							},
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
													OnChange: func(v string) {
														model.Set(v)
														persist()
													},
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
												persist()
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
						ID:          "ai-image-api-format",
						Title:       tr.T("canvas.aiAPIFormat"),
						Description: tr.T("canvas.aiAPIFormatDesc"),
						Keywords:    []string{"ai", "protocol", "format", "openai", "gemini", "协议", "格式"},
						Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
							TestID:  "settings-ai-image-api-format",
							Value:   apiFormat.Get,
							Options: apiFormatOptions,
							OnChange: func(v string) {
								apiFormat.Set(v)
								persist()
							},
						}),
					},
					{
						ID:       "ai-image-timeout",
						Title:    tr.T("canvas.aiTimeout"),
						Keywords: []string{"ai", "timeout", "超时"},
						Control: nsgocore.View{
							Style: nsgocore.Style{Width: nsgocore.Pt(200)},
							Children: []nsgocore.Node{
								appui.Slider(appui.SliderSpec{
									TestID:    "settings-ai-image-timeout",
									Min:       30,
									Max:       600,
									Step:      30,
									Value:     timeoutSec.Get,
									ShowValue: true,
									FormatValue: func(v float64) string {
										return fmt.Sprintf("%ds", int(math.Round(v)))
									},
									OnChange: func(v float64) {
										timeoutSec.Set(math.Round(v))
										persist()
									},
								}),
							},
						},
					},
					{
						ID:       "ai-image-use-proxy",
						Title:    tr.T("canvas.aiUseProxy"),
						Keywords: []string{"ai", "proxy", "network", "代理", "网络"},
						Control: appSwitch(cx, host, ws, "settings-ai-image-use-proxy", useProxy.Get, func(v bool) {
							useProxy.Set(v)
							persist()
						}),
					},
				},
			},
			{
				ID:    "ai-image-advanced",
				Title: tr.T("canvas.aiImageAdvancedTitle"),
				Items: []ui.SettingsItem{
					{
						ID:       "ai-image-resolution",
						Title:    tr.T("canvas.aiResolution"),
						Keywords: []string{"ai", "image", "resolution", "1k", "2k", "4k", "分辨率"},
						Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
							TestID:  "settings-ai-image-resolution",
							Value:   defaultRes.Get,
							Options: resOptions,
							OnChange: func(v string) {
								defaultRes.Set(v)
								persist()
							},
						}),
					},
					{
						ID:       "ai-image-quality",
						Title:    tr.T("canvas.aiQuality"),
						Keywords: []string{"ai", "image", "quality", "画质", "质量"},
						Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
							TestID:  "settings-ai-image-quality",
							Value:   quality.Get,
							Options: qualityOptions,
							OnChange: func(v string) {
								quality.Set(v)
								persist()
							},
						}),
					},
					{
						ID:       "ai-image-background",
						Title:    tr.T("canvas.aiBackground"),
						Keywords: []string{"ai", "image", "background", "transparent", "背景", "透明"},
						Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
							TestID:  "settings-ai-image-background",
							Value:   background.Get,
							Options: backgroundOptions,
							OnChange: func(v string) {
								background.Set(v)
								persist()
							},
						}),
					},
					{
						ID:       "ai-image-output-format",
						Title:    tr.T("canvas.aiOutputFormat"),
						Keywords: []string{"ai", "image", "format", "png", "jpeg", "webp", "输出格式"},
						Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
							TestID:  "settings-ai-image-output-format",
							Value:   outputFormat.Get,
							Options: outputFormatOptions,
							OnChange: func(v string) {
								outputFormat.Set(v)
								persist()
							},
						}),
					},
					{
						ID:          "ai-image-input-fidelity",
						Title:       tr.T("canvas.aiInputFidelity"),
						Description: tr.T("canvas.aiInputFidelityDesc"),
						Keywords:    []string{"ai", "image", "fidelity", "reference", "忠实度", "参考"},
						Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
							TestID:  "settings-ai-image-input-fidelity",
							Value:   inputFidelity.Get,
							Options: fidelityOptions,
							OnChange: func(v string) {
								inputFidelity.Set(v)
								persist()
							},
						}),
					},
					{
						ID:       "ai-image-moderation",
						Title:    tr.T("canvas.aiModeration"),
						Keywords: []string{"ai", "image", "moderation", "审核"},
						Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
							TestID:  "settings-ai-image-moderation",
							Value:   moderation.Get,
							Options: moderationOptions,
							OnChange: func(v string) {
								moderation.Set(v)
								persist()
							},
						}),
					},
				},
			},
			{
				ID:    "ai-video-settings",
				Title: tr.T("canvas.aiVideoSettingsTitle"),
				Items: []ui.SettingsItem{
					{
						ID:          "ai-video-model",
						Title:       tr.T("canvas.aiVideoModel"),
						Description: tr.T("canvas.aiVideoModelDesc"),
						Keywords:    []string{"ai", "video", "sora", "veo", "model", "视频", "模型"},
						Stacked:     true,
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
													TestID:      "settings-ai-video-model",
													Placeholder: "sora-2 / veo-3.1-generate-preview",
													FullWidth:   true,
													Value:       videoModel.Get,
													OnChange: func(v string) {
														videoModel.Set(v)
														persist()
													},
												}),
											},
										},
										appui.SmallButton(ui.ButtonOutline, "settings-ai-video-add-current-model", tr.T("canvas.aiAddModel"), icons.Plus, func() {
											v := strings.TrimSpace(videoModel.GetUntracked())
											if v != "" {
												addVideoModelToList(v)
											}
										}),
									},
								},
								nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
									colors := ui.ColorsOf(cx)
									list := videoModels.Get()
									if len(list) == 0 {
										return nil
									}
									activeM := videoModel.Get()
									chips := make([]nsgocore.Node, 0, len(list))
									for _, mID := range list {
										mid := mID
										isDef := mid == activeM
										chips = append(chips, nsgocore.View{
											TestID: "settings-ai-video-model-chip-" + mid,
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
												videoModel.Set(mid)
												persist()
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
													TestID: "settings-ai-video-model-remove-" + mid,
													Role:   nsgocore.RoleButton,
													OnPress: func(nsgocore.PressEvent) {
														removeVideoModelFromList(mid)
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
										Style: nsgocore.Style{Direction: nsgocore.Row, Wrap: nsgocore.Wrap, Gap: 6},
										Children: chips,
									}
								}),
								nsgocore.View{
									Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
									Children: []nsgocore.Node{
										nsgocore.View{
											Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
											Children: []nsgocore.Node{
												appui.Input(appui.InputSpec{
													TestID:      "settings-ai-video-custom-model",
													Placeholder: tr.T("canvas.aiAddModelPlaceholder"),
													FullWidth:   true,
													Value:       customVideoModelDraft.Get,
													OnChange:    customVideoModelDraft.Set,
													OnSubmit: func(v string) {
														addVideoModelToList(v)
														customVideoModelDraft.Set("")
													},
												}),
											},
										},
										appui.SmallButton(ui.ButtonOutline, "settings-ai-video-add-model", tr.T("canvas.aiAddModel"), icons.Plus, func() {
											addVideoModelToList(customVideoModelDraft.GetUntracked())
											customVideoModelDraft.Set("")
										}),
									},
								},
							},
						},
					},
					{
						ID:          "ai-video-base-url",
						Title:       tr.T("canvas.aiVideoBaseURL"),
						Description: tr.T("canvas.aiVideoOptionalEndpointDesc"),
						Keywords:    []string{"ai", "video", "url", "endpoint", "视频"},
						Stacked:     true,
						Content: appui.Input(appui.InputSpec{
							TestID:      "settings-ai-video-base-url",
							Placeholder: tr.T("canvas.aiBaseURLPlaceholder"),
							FullWidth:   true,
							Value:       videoBaseURL.Get,
							OnChange: func(v string) {
								videoBaseURL.Set(v)
								persist()
							},
						}),
					},
					{
						ID:       "ai-video-api-key",
						Title:    tr.T("canvas.aiVideoAPIKey"),
						Keywords: []string{"ai", "video", "key", "token", "视频"},
						Stacked:  true,
						Content: appui.Input(appui.InputSpec{
							TestID:      "settings-ai-video-api-key",
							Placeholder: tr.T("canvas.aiAPIKeyPlaceholder"),
							FullWidth:   true,
							Value:       videoAPIKey.Get,
							OnChange: func(v string) {
								videoAPIKey.Set(v)
								persist()
							},
						}),
					},
					{
						ID:       "ai-video-api-format",
						Title:    tr.T("canvas.aiVideoAPIFormat"),
						Keywords: []string{"ai", "video", "protocol", "openai", "gemini", "veo", "sora"},
						Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
							TestID:  "settings-ai-video-api-format",
							Value:   videoAPIFormat.Get,
							Options: apiFormatOptions,
							OnChange: func(v string) {
								videoAPIFormat.Set(v)
								persist()
							},
						}),
					},
					{
						ID:       "ai-video-aspect",
						Title:    tr.T("canvas.aiAspectRatio"),
						Keywords: []string{"ai", "video", "aspect", "ratio", "比例"},
						Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
							TestID:  "settings-ai-video-aspect",
							Value:   videoAspect.Get,
							Options: videoAspectOptions,
							OnChange: func(v string) {
								videoAspect.Set(v)
								persist()
							},
						}),
					},
					{
						ID:       "ai-video-resolution",
						Title:    tr.T("canvas.aiResolution"),
						Keywords: []string{"ai", "video", "resolution", "720p", "1080p", "分辨率"},
						Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
							TestID:  "settings-ai-video-resolution",
							Value:   videoRes.Get,
							Options: videoResOptions,
							OnChange: func(v string) {
								videoRes.Set(v)
								persist()
							},
						}),
					},
					{
						ID:       "ai-video-duration",
						Title:    tr.T("canvas.aiVideoDuration"),
						Keywords: []string{"ai", "video", "duration", "seconds", "时长"},
						Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
							TestID:  "settings-ai-video-duration",
							Value:   videoDuration.Get,
							Options: videoDurOptions,
							OnChange: func(v string) {
								videoDuration.Set(v)
								persist()
							},
						}),
					},
					{
						ID:       "ai-video-audio",
						Title:    tr.T("canvas.aiVideoAudio"),
						Keywords: []string{"ai", "video", "audio", "sound", "音频"},
						Control: appSwitch(cx, host, ws, "settings-ai-video-audio", videoAudio.Get, func(v bool) {
							videoAudio.Set(v)
							persist()
						}),
					},
				},
			},
		},
	}
}
