package nsapp

import (
	"fmt"
	"math"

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
	defaultSize := nsgocore.NewSignal(cx, initial.DefaultSize)
	useProxy := nsgocore.NewSignal(cx, initial.UseProxy)
	statusMsg := nsgocore.NewSignal(cx, "")

	save := func() {
		if svc == nil {
			return
		}
		cfg := core.NormalizeAIImageSettings(core.AIImageSettings{
			BaseURL:     baseURL.Get(),
			APIKey:      apiKey.Get(),
			Model:       model.Get(),
			DefaultSize: defaultSize.Get(),
			UseProxy:    useProxy.Get(),
		})
		if err := svc.SetAIImageSettings(cfg); err != nil {
			statusMsg.Set(err.Error())
			return
		}
		statusMsg.Set(tr.T("canvas.aiSettingsSaved"))
	}

	sizeOptions := []ui.Option[string]{
		{Value: "1024x1024", Label: "1024×1024 (1:1)"},
		{Value: "1024x1536", Label: "1024×1536 (2:3)"},
		{Value: "1536x1024", Label: "1536×1024 (3:2)"},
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
						Stacked:  true,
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
						Keywords: []string{"ai", "image", "canvas", "model", "模型", "生图"},
						Stacked:  true,
						Content: appui.Input(appui.InputSpec{
							TestID:      "settings-ai-image-model",
							Placeholder: tr.T("canvas.aiModelPlaceholder"),
							FullWidth:   true,
							Value:       model.Get,
							OnChange:    model.Set,
						}),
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
