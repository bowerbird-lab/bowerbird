package nsapp

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type aiProviderPreset struct {
	ID       string
	Name     string
	Protocol string
	BaseURL  string
	Models   []core.AIModelConfig
}

var aiProviderPresets = []aiProviderPreset{
	{
		ID:       "openai",
		Name:     "OpenAI",
		Protocol: core.AIProtocolOpenAI,
		BaseURL:  "https://api.openai.com/v1",
		Models: []core.AIModelConfig{
			{ID: "gpt-4o", Name: "GPT-4o", Capabilities: []string{core.AICapChat, core.AICapVision}, Enabled: true},
			{ID: "gpt-image-1", Name: "GPT Image 1", Capabilities: []string{core.AICapImage}, Enabled: true},
		},
	},
	{
		ID:       "gemini",
		Name:     "Google Gemini",
		Protocol: core.AIProtocolGemini,
		BaseURL:  "https://generativelanguage.googleapis.com/v1beta",
		Models: []core.AIModelConfig{
			{ID: "gemini-2.5-flash", Name: "Gemini 2.5 Flash", Capabilities: []string{core.AICapChat, core.AICapVision}, Enabled: true},
			{ID: "gemini-2.5-flash-image-preview", Name: "Gemini 2.5 Flash Image", Capabilities: []string{core.AICapImage, core.AICapChat}, Enabled: true},
			{ID: "veo-3.0-generate-preview", Name: "Veo 3.0", Capabilities: []string{core.AICapVideo}, Enabled: true},
		},
	},
	{
		ID:       "anthropic",
		Name:     "Anthropic",
		Protocol: core.AIProtocolAnthropic,
		BaseURL:  "https://api.anthropic.com/v1",
		Models: []core.AIModelConfig{
			{ID: "claude-sonnet-4-20250514", Name: "Claude Sonnet 4", Capabilities: []string{core.AICapChat, core.AICapVision}, Enabled: true},
		},
	},
	{
		ID:       "openrouter",
		Name:     "OpenRouter",
		Protocol: core.AIProtocolOpenAI,
		BaseURL:  "https://openrouter.ai/api/v1",
		Models: []core.AIModelConfig{
			{ID: "openai/gpt-4o", Name: "GPT-4o", Capabilities: []string{core.AICapChat, core.AICapVision}, Enabled: true},
		},
	},
	{
		ID:       "custom",
		Name:     "Custom Provider",
		Protocol: core.AIProtocolOpenAI,
		BaseURL:  "http://localhost:11434/v1",
		Models:   []core.AIModelConfig{},
	},
}

type aiProvidersSettingsState struct {
	regSig             *nsgocore.Signal[core.AIProviderRegistry]
	selectedProviderID *nsgocore.Signal[string]
	newModelDraft      *nsgocore.Signal[string]
	newModelCap        *nsgocore.Signal[string]
	fetchedModels      *nsgocore.Signal[[]core.AIModelConfig]
	modelFilter        *nsgocore.Signal[string]
	fetching           *nsgocore.Signal[bool]
	fetchMsg           *nsgocore.Signal[string]
}

func newAIProvidersSettingsState(cx *nsgocore.Scope, svc *core.Service) *aiProvidersSettingsState {
	initial := core.DefaultAIProviderRegistry()
	if svc != nil {
		initial = svc.GetAIProviderRegistry()
	}
	return &aiProvidersSettingsState{
		regSig:             nsgocore.NewSignalFunc(cx, initial, nil),
		selectedProviderID: nsgocore.NewSignal(cx, ""),
		newModelDraft:      nsgocore.NewSignal(cx, ""),
		newModelCap:        nsgocore.NewSignal(cx, "auto"),
		fetchedModels:      nsgocore.NewSignalFunc[[]core.AIModelConfig](cx, nil, nil),
		modelFilter:        nsgocore.NewSignal(cx, ""),
		fetching:           nsgocore.NewSignal(cx, false),
		fetchMsg:           nsgocore.NewSignal(cx, ""),
	}
}

func (s *aiProvidersSettingsState) reload(svc *core.Service) {
	if svc == nil {
		return
	}
	s.regSig.Set(svc.GetAIProviderRegistry())
}

func (s *aiProvidersSettingsState) save(svc *core.Service, mutate func(*core.AIProviderRegistry)) {
	cur := s.regSig.GetUntracked()
	next := core.AIProviderRegistry{
		Defaults:  cur.Defaults,
		Providers: make([]core.AIProviderConfig, len(cur.Providers)),
	}
	for i, p := range cur.Providers {
		cp := p
		cp.Models = slices.Clone(p.Models)
		for j := range cp.Models {
			cp.Models[j].Capabilities = slices.Clone(cp.Models[j].Capabilities)
		}
		if len(p.Headers) > 0 {
			cp.Headers = make(map[string]string, len(p.Headers))
			for k, v := range p.Headers {
				cp.Headers[k] = v
			}
		}
		next.Providers[i] = cp
	}
	mutate(&next)
	norm := core.NormalizeAIProviderRegistry(next)
	s.regSig.Set(norm)
	if svc != nil {
		_ = svc.SetAIProviderRegistry(norm)
	}
}

func (s *aiProvidersSettingsState) activeProviderTitle(tr *i18n.Bundle) string {
	pid := s.selectedProviderID.Get()
	for _, p := range s.regSig.Get().Providers {
		if p.ID == pid {
			if strings.TrimSpace(p.Name) != "" {
				return p.Name
			}
			return p.ID
		}
	}
	return tr.T("settings.nav.aiProviders")
}

func (s *aiProvidersSettingsState) openProvider(id string) {
	s.fetchedModels.Set(nil)
	s.modelFilter.Set("")
	s.fetchMsg.Set("")
	s.newModelDraft.Set("")
	s.newModelCap.Set("auto")
	s.selectedProviderID.Set(id)
}

func protocolBadgeLabel(proto string) string {
	switch proto {
	case core.AIProtocolGemini:
		return "Gemini"
	case core.AIProtocolAnthropic:
		return "Anthropic"
	default:
		return "OpenAI"
	}
}

func renderAIProvidersSettingsCategory(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle, state *aiProvidersSettingsState) ui.SettingsCategory {
	var svc *core.Service
	if host != nil {
		svc = host.svc
	}
	if svc == nil && ws != nil {
		svc = ws.svc
	}

	if pid := state.selectedProviderID.Get(); pid != "" {
		return renderAIProviderEditorSubpage(cx, host, ws, tr, svc, state, pid)
	}

	buildDefaultOptions := func(reg core.AIProviderRegistry, capName string) []ui.Option[string] {
		opts := []ui.Option[string]{
			{Value: "", Label: tr.T("settings.aiProviders.defaultAuto")},
		}
		listed := reg.ListModels(capName, "")
		for _, m := range listed.Models {
			opts = append(opts, ui.Option[string]{
				Value: m.Ref,
				Label: fmt.Sprintf("%s · %s", m.ProviderName, m.Name),
			})
		}
		if len(listed.Models) == 0 {
			all := reg.ListModels("", "")
			for _, m := range all.Models {
				opts = append(opts, ui.Option[string]{
					Value: m.Ref,
					Label: fmt.Sprintf("%s · %s", m.ProviderName, m.Name),
				})
			}
		}
		return opts
	}

	addPreset := func(preset aiProviderPreset) {
		var createdID string
		state.save(svc, func(reg *core.AIProviderRegistry) {
			before := make(map[string]bool, len(reg.Providers))
			for _, p := range reg.Providers {
				before[p.ID] = true
			}
			reg.Providers = append(reg.Providers, core.AIProviderConfig{
				ID:             preset.ID,
				Name:           preset.Name,
				Protocol:       preset.Protocol,
				BaseURL:        preset.BaseURL,
				Enabled:        true,
				TimeoutSeconds: 180,
				Models:         slices.Clone(preset.Models),
			})
			norm := core.NormalizeAIProviderRegistry(*reg)
			*reg = norm
			for _, p := range reg.Providers {
				if !before[p.ID] {
					createdID = p.ID
					break
				}
			}
		})
		if createdID != "" {
			state.openProvider(createdID)
		}
	}

	return ui.SettingsCategory{
		ID:    "ai-providers",
		Title: tr.T("settings.nav.aiProviders"),
		Icon:  settingsCatIcon(icons.Sparkles),
		Groups: []ui.SettingsGroup{
			{
				ID:    "ai-providers-defaults",
				Title: tr.T("settings.aiProviders.defaultsGroup"),
				Items: []ui.SettingsItem{
					{
						ID:          "ai-default-chat",
						Title:       tr.T("settings.aiProviders.defaultChat"),
						Description: tr.T("settings.aiProviders.defaultChatDesc"),
						Keywords:    []string{"ai", "provider", "chat", "llm", "model", "模型", "对话"},
						Control: nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
							reg := state.regSig.Get()
							return appui.StyledSelect(cx, appui.SelectSpec[string]{
								TestID:  "settings-ai-default-chat",
								Value:   func() string { return state.regSig.Get().Defaults.Chat },
								Options: buildDefaultOptions(reg, core.AICapChat),
								Width:   240,
								OnChange: func(v string) {
									state.save(svc, func(r *core.AIProviderRegistry) { r.Defaults.Chat = v })
								},
							})
						}),
					},
					{
						ID:          "ai-default-image",
						Title:       tr.T("settings.aiProviders.defaultImage"),
						Description: tr.T("settings.aiProviders.defaultImageDesc"),
						Keywords:    []string{"ai", "provider", "image", "model", "生图", "模型"},
						Control: nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
							reg := state.regSig.Get()
							return appui.StyledSelect(cx, appui.SelectSpec[string]{
								TestID:  "settings-ai-default-image",
								Value:   func() string { return state.regSig.Get().Defaults.Image },
								Options: buildDefaultOptions(reg, core.AICapImage),
								Width:   240,
								OnChange: func(v string) {
									state.save(svc, func(r *core.AIProviderRegistry) { r.Defaults.Image = v })
								},
							})
						}),
					},
					{
						ID:          "ai-default-video",
						Title:       tr.T("settings.aiProviders.defaultVideo"),
						Description: tr.T("settings.aiProviders.defaultVideoDesc"),
						Keywords:    []string{"ai", "provider", "video", "model", "视频", "模型"},
						Control: nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
							reg := state.regSig.Get()
							return appui.StyledSelect(cx, appui.SelectSpec[string]{
								TestID:  "settings-ai-default-video",
								Value:   func() string { return state.regSig.Get().Defaults.Video },
								Options: buildDefaultOptions(reg, core.AICapVideo),
								Width:   240,
								OnChange: func(v string) {
									state.save(svc, func(r *core.AIProviderRegistry) { r.Defaults.Video = v })
								},
							})
						}),
					},
				},
			},
			{
				ID:    "ai-providers-list",
				Title: tr.T("settings.aiProviders.providersGroup"),
				Items: []ui.SettingsItem{
					{
						ID:          "ai-providers-registry",
						Title:       tr.T("settings.aiProviders.registeredTitle"),
						Description: tr.T("settings.aiProviders.registeredDesc"),
						Keywords:    []string{"ai", "provider", "openai", "gemini", "anthropic", "openrouter", "api", "key", "模型", "服务商"},
						Stacked:     true,
						Content: nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
							colors := ui.ColorsOf(cx)
							reg := state.regSig.Get()

							presetButtons := make([]nsgocore.Node, 0, len(aiProviderPresets))
							for _, pr := range aiProviderPresets {
								preset := pr
								presetButtons = append(presetButtons, appui.SmallButton(ui.ButtonOutline, "settings-ai-add-"+preset.ID, preset.Name, icons.Plus, func() {
									addPreset(preset)
								}))
							}

							children := []nsgocore.Node{
								nsgocore.View{
									Style: nsgocore.Style{
										Direction: nsgocore.Row,
										Wrap:      nsgocore.Wrap,
										Gap:       6,
									},
									Children: presetButtons,
								},
							}

							if len(reg.Providers) == 0 {
								children = append(children, nsgocore.View{
									Style: nsgocore.Style{
										Padding:      nsgocore.All(16),
										CornerRadius: 10,
										BorderWidth:  1,
									},
									StyleFunc: func() nsgocore.Style {
										return nsgocore.Style{
											Background:  colors.Inset(),
											BorderColor: colors.Border(),
										}
									},
									Children: []nsgocore.Node{
										appui.Text(tr.T("settings.aiProviders.emptyHint"), 12.5, ui.Regular, colors.Muted),
									},
								})
							} else {
								rows := make([]nsgocore.Node, 0, len(reg.Providers))
								for _, p := range reg.Providers {
									prov := p
									enabledCount := 0
									for _, m := range prov.Models {
										if m.Enabled {
											enabledCount++
										}
									}
									statusLabel := tr.T("settings.aiProviders.needsKey")
									statusVariant := ui.BadgeNeutral
									if prov.Configured() {
										statusLabel = tr.T("settings.aiProviders.ready")
										statusVariant = ui.BadgeAccent
									}
									rows = append(rows, nsgocore.View{
										TestID: "settings-ai-provider-row-" + prov.ID,
										Style: nsgocore.Style{
											Direction:      nsgocore.Row,
											AlignItems:     nsgocore.AlignCenter,
											JustifyContent: nsgocore.JustifySpaceBetween,
											Padding:        nsgocore.Symmetric(10, 12),
											Gap:            10,
										},
										Children: []nsgocore.Node{
											nsgocore.View{
												Style: nsgocore.Style{
													Direction: nsgocore.Column,
													Gap:       3,
													FlexGrow:  1,
													MinWidth:  nsgocore.Pt(0),
												},
												Children: []nsgocore.Node{
													nsgocore.View{
														Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
														Children: []nsgocore.Node{
															appui.Text(prov.Name, 13, ui.Medium, colors.Text),
															appui.Badge(protocolBadgeLabel(prov.Protocol), ui.BadgeNeutral),
															appui.Badge(statusLabel, statusVariant),
														},
													},
													appui.Text(
														fmt.Sprintf("%s · %s", prov.BaseURL, tr.Tf("settings.aiProviders.modelCount", map[string]any{"count": enabledCount})),
														11.5,
														ui.Regular,
														colors.Muted,
													),
												},
											},
											nsgocore.View{
												Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
												Children: []nsgocore.Node{
													appSwitch(cx, host, ws, "settings-ai-provider-enabled-"+prov.ID, func() bool {
														for _, cur := range state.regSig.Get().Providers {
															if cur.ID == prov.ID {
																return cur.Enabled
															}
														}
														return false
													}, func(v bool) {
														state.save(svc, func(r *core.AIProviderRegistry) {
															for i := range r.Providers {
																if r.Providers[i].ID == prov.ID {
																	r.Providers[i].Enabled = v
																	break
																}
															}
														})
													}),
													appui.SmallButton(ui.ButtonOutline, "settings-ai-provider-edit-"+prov.ID, tr.T("settings.aiProviders.configure"), icons.SlidersHorizontal, func() {
														state.openProvider(prov.ID)
													}),
												},
											},
										},
									})
								}
								children = append(children, settingsCardRows(cx, rows))
							}

							return nsgocore.View{
								Style:    nsgocore.Style{Direction: nsgocore.Column, Gap: 10, Width: nsgocore.Pct(100)},
								Children: children,
							}
						}),
					},
				},
			},
		},
	}
}

func renderAIProviderEditorSubpage(
	cx *nsgocore.Scope,
	host *Host,
	ws *Workspace,
	tr *i18n.Bundle,
	svc *core.Service,
	state *aiProvidersSettingsState,
	providerID string,
) ui.SettingsCategory {
	findProvider := func(reg core.AIProviderRegistry) (core.AIProviderConfig, bool) {
		for _, p := range reg.Providers {
			if p.ID == providerID {
				return p, true
			}
		}
		return core.AIProviderConfig{}, false
	}
	updateProvider := func(fn func(*core.AIProviderConfig)) {
		state.save(svc, func(reg *core.AIProviderRegistry) {
			for i := range reg.Providers {
				if reg.Providers[i].ID == providerID {
					fn(&reg.Providers[i])
					return
				}
			}
		})
	}

	protoOptions := []ui.Option[string]{
		{Value: core.AIProtocolOpenAI, Label: "OpenAI Compatible"},
		{Value: core.AIProtocolGemini, Label: "Google Gemini"},
		{Value: core.AIProtocolAnthropic, Label: "Anthropic"},
	}
	capOptions := []ui.Option[string]{
		{Value: "auto", Label: tr.T("settings.aiProviders.capAuto")},
		{Value: core.AICapChat, Label: "Chat"},
		{Value: core.AICapVision, Label: "Chat + Vision"},
		{Value: core.AICapImage, Label: "Image"},
		{Value: core.AICapVideo, Label: "Video"},
		{Value: core.AICapEmbedding, Label: "Embedding"},
	}

	addModel := func(mid, capChoice string) {
		mid = strings.TrimSpace(mid)
		if mid == "" {
			return
		}
		var caps []string
		switch capChoice {
		case core.AICapChat:
			caps = []string{core.AICapChat}
		case core.AICapVision:
			caps = []string{core.AICapChat, core.AICapVision}
		case core.AICapImage:
			caps = []string{core.AICapImage}
		case core.AICapVideo:
			caps = []string{core.AICapVideo}
		case core.AICapEmbedding:
			caps = []string{core.AICapEmbedding}
		default:
			caps = core.InferModelCapabilities(mid)
		}
		updateProvider(func(p *core.AIProviderConfig) {
			for i := range p.Models {
				if p.Models[i].ID == mid {
					p.Models[i].Enabled = true
					p.Models[i].Capabilities = caps
					return
				}
			}
			p.Models = append(p.Models, core.AIModelConfig{
				ID:           mid,
				Name:         mid,
				Capabilities: caps,
				Enabled:      true,
			})
		})
	}

	removeModel := func(mid string) {
		updateProvider(func(p *core.AIProviderConfig) {
			next := make([]core.AIModelConfig, 0, len(p.Models))
			for _, m := range p.Models {
				if m.ID != mid {
					next = append(next, m)
				}
			}
			p.Models = next
		})
	}

	cycleModelCapability := func(mid string) {
		updateProvider(func(p *core.AIProviderConfig) {
			for i := range p.Models {
				if p.Models[i].ID != mid {
					continue
				}
				cur := p.Models[i].Capabilities
				switch {
				case slices.Contains(cur, core.AICapImage):
					p.Models[i].Capabilities = []string{core.AICapVideo}
				case slices.Contains(cur, core.AICapVideo):
					p.Models[i].Capabilities = []string{core.AICapEmbedding}
				case slices.Contains(cur, core.AICapEmbedding):
					p.Models[i].Capabilities = []string{core.AICapChat, core.AICapVision}
				default:
					p.Models[i].Capabilities = []string{core.AICapImage}
				}
				return
			}
		})
	}

	fetchRemote := func() {
		if svc == nil || state.fetching.GetUntracked() {
			return
		}
		prov, ok := findProvider(state.regSig.GetUntracked())
		if !ok || strings.TrimSpace(prov.BaseURL) == "" {
			state.fetchMsg.Set(tr.T("canvas.aiFetchModelsNeedURL"))
			return
		}
		state.fetching.Set(true)
		state.fetchMsg.Set(tr.T("canvas.aiFetchingModels"))
		run := func() {
			list, err := svc.FetchAIProviderModels(context.Background(), prov.Protocol, prov.BaseURL, prov.APIKey, prov.UseProxy)
			apply := func() {
				state.fetching.Set(false)
				if err != nil {
					state.fetchMsg.Set(err.Error())
					return
				}
				state.fetchedModels.Set(list)
				if len(list) == 0 {
					state.fetchMsg.Set(tr.T("canvas.aiFetchModelsEmpty"))
					return
				}
				state.fetchMsg.Set(tr.Tf("canvas.aiFetchModelsSuccess", map[string]any{"count": len(list)}))
			}
			if ws != nil {
				ws.postUI(apply)
			} else if host != nil {
				host.Post(apply)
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

	return ui.SettingsCategory{
		ID:    "ai-providers",
		Title: tr.T("settings.nav.aiProviders"),
		Icon:  settingsCatIcon(icons.Sparkles),
		Groups: []ui.SettingsGroup{
			{
				ID:    "ai-provider-connection",
				Title: tr.T("settings.aiProviders.connectionGroup"),
				Items: []ui.SettingsItem{
					{
						ID:      "ai-provider-name",
						Title:   tr.T("settings.aiProviders.providerName"),
						Stacked: true,
						Content: appui.Input(appui.InputSpec{
							TestID:      "settings-ai-provider-name",
							FullWidth:   true,
							Placeholder: "OpenAI / Gemini / Custom",
							Value: func() string {
								if p, ok := findProvider(state.regSig.Get()); ok {
									return p.Name
								}
								return ""
							},
							OnChange: func(v string) {
								updateProvider(func(p *core.AIProviderConfig) { p.Name = v })
							},
						}),
					},
					{
						ID:    "ai-provider-protocol",
						Title: tr.T("settings.aiProviders.protocol"),
						Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
							TestID: "settings-ai-provider-protocol",
							Value: func() string {
								if p, ok := findProvider(state.regSig.Get()); ok {
									return p.Protocol
								}
								return core.AIProtocolOpenAI
							},
							Options: protoOptions,
							Width:   210,
							OnChange: func(v string) {
								updateProvider(func(p *core.AIProviderConfig) { p.Protocol = v })
							},
						}),
					},
					{
						ID:      "ai-provider-base-url",
						Title:   tr.T("canvas.aiBaseURL"),
						Stacked: true,
						Content: appui.Input(appui.InputSpec{
							TestID:      "settings-ai-provider-base-url",
							FullWidth:   true,
							Placeholder: "https://api.openai.com/v1",
							Value: func() string {
								if p, ok := findProvider(state.regSig.Get()); ok {
									return p.BaseURL
								}
								return ""
							},
							OnChange: func(v string) {
								updateProvider(func(p *core.AIProviderConfig) { p.BaseURL = v })
							},
						}),
					},
					{
						ID:      "ai-provider-api-key",
						Title:   tr.T("canvas.aiAPIKey"),
						Stacked: true,
						Content: appui.Input(appui.InputSpec{
							TestID:      "settings-ai-provider-api-key",
							FullWidth:   true,
							Placeholder: "sk-... / AIza...",
							Value: func() string {
								if p, ok := findProvider(state.regSig.Get()); ok {
									return p.APIKey
								}
								return ""
							},
							OnChange: func(v string) {
								updateProvider(func(p *core.AIProviderConfig) { p.APIKey = v })
							},
						}),
					},
					{
						ID:          "ai-provider-proxy",
						Title:       tr.T("canvas.aiUseProxy"),
						Description: tr.T("canvas.aiUseProxyDesc"),
						Control: appSwitch(cx, host, ws, "settings-ai-provider-proxy", func() bool {
							if p, ok := findProvider(state.regSig.Get()); ok {
								return p.UseProxy
							}
							return false
						}, func(v bool) {
							updateProvider(func(p *core.AIProviderConfig) { p.UseProxy = v })
						}),
					},
				},
			},
			{
				ID:    "ai-provider-models",
				Title: tr.T("settings.aiProviders.modelsGroup"),
				Items: []ui.SettingsItem{
					{
						ID:          "ai-provider-models-editor",
						Title:       tr.T("settings.aiProviders.modelsTitle"),
						Description: tr.T("settings.aiProviders.modelsDesc"),
						Stacked:     true,
						Content: nsgocore.View{
							Style: nsgocore.Style{Direction: nsgocore.Column, Gap: 10, Width: nsgocore.Pct(100)},
							Children: []nsgocore.Node{
								nsgocore.View{
									Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
									Children: []nsgocore.Node{
										nsgocore.View{
											Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
											Children: []nsgocore.Node{
												appui.Input(appui.InputSpec{
													TestID:      "settings-ai-new-model-id",
													Placeholder: "gpt-4o / gpt-image-1 / gemini-2.5-flash",
													FullWidth:   true,
													Value:       state.newModelDraft.Get,
													OnChange:    state.newModelDraft.Set,
												}),
											},
										},
										appui.StyledSelect(cx, appui.SelectSpec[string]{
											TestID:   "settings-ai-new-model-cap",
											Value:    state.newModelCap.Get,
											Options:  capOptions,
											Width:    130,
											OnChange: state.newModelCap.Set,
										}),
										appui.SmallButton(ui.ButtonOutline, "settings-ai-add-model-btn", tr.T("canvas.aiAddModel"), icons.Plus, func() {
											v := strings.TrimSpace(state.newModelDraft.GetUntracked())
											if v != "" {
												addModel(v, state.newModelCap.GetUntracked())
												state.newModelDraft.Set("")
											}
										}),
										appui.SmallButton(ui.ButtonOutline, "settings-ai-fetch-models-btn", tr.T("canvas.aiFetchModels"), icons.RefreshCw, fetchRemote),
									},
								},
								nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
									msg := state.fetchMsg.Get()
									if msg == "" {
										return nil
									}
									return appui.Text(msg, 11.5, ui.Regular, ui.ColorsOf(cx).Muted)
								}),
								nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
									colors := ui.ColorsOf(cx)
									fetched := state.fetchedModels.Get()
									if len(fetched) == 0 {
										return nil
									}
									prov, _ := findProvider(state.regSig.Get())
									existing := make(map[string]bool, len(prov.Models))
									for _, m := range prov.Models {
										existing[m.ID] = true
									}
									q := strings.ToLower(strings.TrimSpace(state.modelFilter.Get()))
									chips := make([]nsgocore.Node, 0, min(len(fetched), 60))
									for _, fm := range fetched {
										if q != "" && !strings.Contains(strings.ToLower(fm.ID), q) {
											continue
										}
										if len(chips) >= 60 {
											break
										}
										mid := fm.ID
										added := existing[mid]
										chips = append(chips, nsgocore.View{
											Role: nsgocore.RoleButton,
											OnPress: func(nsgocore.PressEvent) {
												if added {
													removeModel(mid)
												} else {
													addModel(mid, "auto")
												}
											},
											Style: nsgocore.Style{
												Direction:    nsgocore.Row,
												AlignItems:   nsgocore.AlignCenter,
												Gap:          4,
												Padding:      nsgocore.Symmetric(4, 8),
												CornerRadius: 999,
												BorderWidth:  1,
											},
											StyleFunc: func() nsgocore.Style {
												if added {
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
											Children: []nsgocore.Node{
												appui.Text(mid, 11, ui.Medium, func() nsgocore.Color {
													if added {
														return colors.Accent()
													}
													return colors.Text()
												}),
											},
										})
									}
									return nsgocore.View{
										Style: nsgocore.Style{Direction: nsgocore.Column, Gap: 6},
										Children: []nsgocore.Node{
											appui.Input(appui.InputSpec{
												TestID:      "settings-ai-fetched-filter",
												Placeholder: tr.T("settings.aiProviders.filterModels"),
												FullWidth:   true,
												Value:       state.modelFilter.Get,
												OnChange:    state.modelFilter.Set,
											}),
											nsgocore.View{
												Style:    nsgocore.Style{Direction: nsgocore.Row, Wrap: nsgocore.Wrap, Gap: 5},
												Children: chips,
											},
										},
									}
								}),
								nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
									colors := ui.ColorsOf(cx)
									prov, ok := findProvider(state.regSig.Get())
									if !ok || len(prov.Models) == 0 {
										return appui.Text(tr.T("settings.aiProviders.noModelsHint"), 12, ui.Regular, colors.Muted)
									}
									rows := make([]nsgocore.Node, 0, len(prov.Models))
									for _, model := range prov.Models {
										m := model
										capLabel := strings.Join(m.Capabilities, ", ")
										rows = append(rows, nsgocore.View{
											Style: nsgocore.Style{
												Direction:      nsgocore.Row,
												AlignItems:     nsgocore.AlignCenter,
												JustifyContent: nsgocore.JustifySpaceBetween,
												Padding:        nsgocore.Symmetric(8, 10),
												Gap:            8,
											},
											Children: []nsgocore.Node{
												nsgocore.View{
													Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8, FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
													Children: []nsgocore.Node{
														appui.Text(m.ID, 12.5, ui.Medium, colors.Text),
														nsgocore.View{
															Role: nsgocore.RoleButton,
															OnPress: func(nsgocore.PressEvent) {
																cycleModelCapability(m.ID)
															},
															Style: nsgocore.Style{
																Padding:      nsgocore.Symmetric(2, 7),
																CornerRadius: 6,
															},
															StyleFunc: func() nsgocore.Style {
																return nsgocore.Style{
																	Background: colors.Inset(),
																	Hover:      &nsgocore.Style{Background: colors.Hover()},
																}
															},
															Children: []nsgocore.Node{
																appui.Text(capLabel, 10.5, ui.Medium, colors.Muted),
															},
														},
													},
												},
												nsgocore.View{
													Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
													Children: []nsgocore.Node{
														appSwitch(cx, host, ws, "settings-ai-model-enabled-"+m.ID, func() bool { return m.Enabled }, func(v bool) {
															updateProvider(func(p *core.AIProviderConfig) {
																for i := range p.Models {
																	if p.Models[i].ID == m.ID {
																		p.Models[i].Enabled = v
																		return
																	}
																}
															})
														}),
														appui.GhostIconButton("settings-ai-model-del-"+m.ID, icons.Trash, tr.T("common.delete"), 24, func() {
															removeModel(m.ID)
														}),
													},
												},
											},
										})
									}
									return settingsCardRows(cx, rows)
								}),
							},
						},
					},
				},
			},
			{
				ID:    "ai-provider-danger",
				Title: tr.T("settings.aiProviders.dangerGroup"),
				Items: []ui.SettingsItem{
					{
						ID:          "ai-provider-delete",
						Title:       tr.T("settings.aiProviders.deleteProvider"),
						Description: tr.T("settings.aiProviders.deleteProviderDesc"),
						Control: appui.OutlineButton("settings-ai-provider-delete", tr.T("common.delete"), icons.Trash, func() {
							state.save(svc, func(r *core.AIProviderRegistry) {
								next := make([]core.AIProviderConfig, 0, len(r.Providers))
								for _, p := range r.Providers {
									if p.ID != providerID {
										next = append(next, p)
									}
								}
								r.Providers = next
							})
							state.selectedProviderID.Set("")
						}),
					},
				},
			},
		},
	}
}
