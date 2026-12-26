package nsapp

import (
	"bowerbird/core"
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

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
