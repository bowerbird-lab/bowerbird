package nsapp

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/pkg/mcpserver"
	appui "bowerbird/pkg/ui"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/owocc/bowerbird/shared/icons"
)

type mcpAgentSpec struct {
	ID            string
	Name          string
	NameKey       string
	DescKey       string
	Icon          func() *icons.Icon
	SkillTargetID string
}

var mcpCodingAgents = []mcpAgentSpec{
	{ID: "claude-code", Name: "Claude Code", DescKey: "settings.mcp.agentDescClaude", Icon: icons.Sparkles, SkillTargetID: "claude"},
	{ID: "codex", Name: "Codex", DescKey: "settings.mcp.agentDescCodex", Icon: icons.Terminal, SkillTargetID: "agents"},
	{ID: "opencode", Name: "OpenCode", DescKey: "settings.mcp.agentDescOpenCode", Icon: icons.Terminal, SkillTargetID: "agents"},
	{ID: "antigravity", Name: "Antigravity", DescKey: "settings.mcp.agentDescAntigravity", Icon: icons.Sparkles, SkillTargetID: "gemini"},
	{ID: "other", NameKey: "settings.mcp.otherAgents", DescKey: "settings.mcp.agentDescOther", Icon: icons.PuzzlePiece},
}

type mcpSettingsState struct {
	revSig            *nsgocore.Signal[int]
	statusMsgSig      *nsgocore.Signal[string]
	selectedAgent     *nsgocore.Signal[string]
	selectedPluginID  *nsgocore.Signal[string]
	snippetMode       *nsgocore.Signal[string]
	expandedSnippets  *nsgocore.Signal[map[string]bool]
	copiedKey         *nsgocore.Signal[string]
	portDraft         *nsgocore.Signal[string]
	trashConfirmOpen  *nsgocore.Signal[bool]
	portConflictOpen  *nsgocore.Signal[bool]
	portConflictInfo  *nsgocore.Signal[core.MCPPortConflictInfo]
	portConflictDraft *nsgocore.Signal[string]
	portConflictErr   *nsgocore.Signal[string]
	copyTimer         *time.Timer
}

func newMCPSettingsState(cx *nsgocore.Scope, svc *core.Service) *mcpSettingsState {
	initialPort := strconv.Itoa(mcpserver.DefaultMCPPort)
	if svc != nil {
		if p := svc.GetMCPStatus().Port; p > 0 {
			initialPort = strconv.Itoa(p)
		}
	}
	st := &mcpSettingsState{
		revSig:            nsgocore.NewSignal(cx, 1),
		statusMsgSig:      nsgocore.NewSignal(cx, ""),
		selectedAgent:     nsgocore.NewSignal(cx, ""),
		selectedPluginID:  nsgocore.NewSignal(cx, ""),
		snippetMode:       nsgocore.NewSignal(cx, "http"),
		expandedSnippets:  nsgocore.NewSignalFunc(cx, map[string]bool{}, nil),
		copiedKey:         nsgocore.NewSignal(cx, ""),
		portDraft:         nsgocore.NewSignal(cx, initialPort),
		trashConfirmOpen:  nsgocore.NewSignal(cx, false),
		portConflictOpen:  nsgocore.NewSignal(cx, false),
		portConflictInfo:  nsgocore.NewSignalFunc(cx, core.MCPPortConflictInfo{}, nil),
		portConflictDraft: nsgocore.NewSignal(cx, ""),
		portConflictErr:   nsgocore.NewSignal(cx, ""),
	}
	cx.Cleanup(func() {
		if st.copyTimer != nil {
			st.copyTimer.Stop()
			st.copyTimer = nil
		}
	})
	return st
}

func (s *mcpSettingsState) openPortConflict(svc *core.Service, port int) {
	if svc == nil {
		return
	}
	info := svc.InspectMCPPort(port)
	s.portConflictInfo.Set(info)
	if info.SuggestedPort > 0 {
		s.portConflictDraft.Set(strconv.Itoa(info.SuggestedPort))
	} else {
		s.portConflictDraft.Set(strconv.Itoa(core.SuggestAvailableMCPPort(info.Port)))
	}
	s.portConflictErr.Set("")
	s.portConflictOpen.Set(true)
}

func (s *mcpSettingsState) bump() {
	s.revSig.Set(s.revSig.Get() + 1)
}

func (s *mcpSettingsState) isSnippetExpanded(key string) bool {
	if s == nil || s.expandedSnippets == nil {
		return false
	}
	return s.expandedSnippets.Get()[key]
}

func (s *mcpSettingsState) toggleSnippet(key string) {
	if s == nil || s.expandedSnippets == nil {
		return
	}
	cur := s.expandedSnippets.Get()
	next := make(map[string]bool, len(cur)+1)
	for k, v := range cur {
		next[k] = v
	}
	next[key] = !cur[key]
	s.expandedSnippets.Set(next)
}

func (s *mcpSettingsState) copyWithFeedback(host *Host, tr *i18n.Bundle, key, text string) {
	if host != nil {
		_ = host.WriteTextToClipboard(text)
	}
	s.copiedKey.Set(key)
	s.statusMsgSig.Set(tr.T("settings.mcp.copied"))
	if s.copyTimer != nil {
		s.copyTimer.Stop()
	}
	if host != nil && !host.syncLoad {
		s.copyTimer = time.AfterFunc(1500*time.Millisecond, func() {
			host.Post(func() {
				if s.copiedKey.Get() == key {
					s.copiedKey.Set("")
				}
			})
		})
	}
}

func (s *mcpSettingsState) activeAgentTitle(tr *i18n.Bundle) string {
	id := s.selectedAgent.Get()
	for _, a := range mcpCodingAgents {
		if a.ID == id {
			return agentDisplayName(a, tr)
		}
	}
	return tr.T("settings.nav.mcp")
}

func (s *mcpSettingsState) activePluginTitle(tr *i18n.Bundle, plugins []core.InstalledPlugin) string {
	id := s.selectedPluginID.Get()
	if id == "" {
		return tr.T("settings.nav.mcp")
	}
	for _, pl := range plugins {
		if pl.ID == id && strings.TrimSpace(pl.Name) != "" {
			return pl.Name
		}
	}
	return id
}

func agentDisplayName(a mcpAgentSpec, tr *i18n.Bundle) string {
	if a.NameKey != "" {
		return tr.T(a.NameKey)
	}
	return a.Name
}

func findMCPAgent(id string) (mcpAgentSpec, bool) {
	for _, a := range mcpCodingAgents {
		if a.ID == id {
			return a, true
		}
	}
	return mcpAgentSpec{}, false
}

func renderMCPCopyIconButton(cx *nsgocore.Scope, host *Host, tr *i18n.Bundle, state *mcpSettingsState, key, label, text string) nsgocore.Node {
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		copied := state.copiedKey.Get() == key
		iconFn := icons.Copy
		if copied {
			iconFn = icons.Check
		}
		return appui.IconButtonNode(appui.IconButtonSpec{
			TestID:  "settings-mcp-copy-" + key,
			Icon:    iconFn,
			Label:   label,
			Variant: ui.IconButtonGhost,
			Size:    28,
			Selected: func() bool {
				return copied
			},
			OnPress: func() {
				state.copyWithFeedback(host, tr, key, text)
			},
			UIStyle: func() appui.UIStyle {
				if host != nil {
					return host.UIStyle()
				}
				return appui.UIStyleDefault
			},
			MotionMode: func() appui.MotionMode {
				if host != nil {
					return host.MotionMode()
				}
				return appui.MotionDefault
			},
		})
	})
}

func renderMCPInsetCard(cx *nsgocore.Scope, rows []nsgocore.Node) nsgocore.Node {
	return settingsCardRows(cx, rows)
}

func renderMCPLocalAddressRow(cx *nsgocore.Scope, host *Host, tr *i18n.Bundle, state *mcpSettingsState, keyPrefix string, endpoint string) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return nsgocore.View{
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifySpaceBetween,
			Padding:        nsgocore.Symmetric(10, 12),
			Gap:            12,
		},
		Children: []nsgocore.Node{
			appui.Text(tr.T("settings.mcp.localAddress"), 13, ui.Medium, colors.Text),
			nsgocore.View{
				Style: nsgocore.Style{
					Direction:  nsgocore.Row,
					AlignItems: nsgocore.AlignCenter,
					Gap:        6,
				},
				Children: []nsgocore.Node{
					nsgocore.Text{
						Content: endpoint,
						Style: nsgocore.Style{
							FontSize:   12,
							FontFamily: ui.Mono,
						},
						StyleFunc: func() nsgocore.Style {
							return nsgocore.Style{Color: colors.Muted()}
						},
					},
					renderMCPCopyIconButton(cx, host, tr, state, keyPrefix+"-url", tr.T("settings.mcp.copyEndpoint"), endpoint),
				},
			},
		},
	}
}

func renderMCPCopyActionButton(cx *nsgocore.Scope, host *Host, tr *i18n.Bundle, state *mcpSettingsState, key, label, text string) nsgocore.Node {
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		copied := state.copiedKey.Get() == key
		btnText := tr.T("settings.mcp.copy")
		iconFn := icons.Copy
		if copied {
			btnText = tr.T("settings.mcp.copiedShort")
			iconFn = icons.Check
		}
		return appui.Button(appui.ButtonSpec{
			TestID:  "settings-mcp-copy-" + key,
			Text:    btnText,
			Icon:    iconFn,
			Label:   label,
			Variant: ui.ButtonOutline,
			Size:    ui.SizeSmall,
			OnPress: func() {
				state.copyWithFeedback(host, tr, key, text)
			},
			UIStyle: func() appui.UIStyle {
				if host != nil {
					return host.UIStyle()
				}
				return appui.UIStyleDefault
			},
			MotionMode: func() appui.MotionMode {
				if host != nil {
					return host.MotionMode()
				}
				return appui.MotionDefault
			},
		})
	})
}

func renderMCPCollapsibleSnippetRow(cx *nsgocore.Scope, host *Host, tr *i18n.Bundle, state *mcpSettingsState, key, title, copyLabel, snippet string) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		expanded := state.isSnippetExpanded(key)
		chevIcon := icons.ChevronRight
		toggleHint := tr.T("settings.mcp.expand")
		if expanded {
			chevIcon = icons.ChevronDown
			toggleHint = tr.T("settings.mcp.collapse")
		}
		header := nsgocore.View{
			Style: nsgocore.Style{
				Direction:      nsgocore.Row,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifySpaceBetween,
				Padding:        nsgocore.Symmetric(8, 12),
				Gap:            10,
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					TestID: "settings-mcp-snippet-toggle-" + key,
					Role:   nsgocore.RoleButton,
					Label:  title,
					OnPress: func(nsgocore.PressEvent) {
						state.toggleSnippet(key)
					},
					Style: nsgocore.Style{
						Direction:    nsgocore.Row,
						AlignItems:   nsgocore.AlignCenter,
						Gap:          8,
						FlexGrow:     1,
						MinWidth:     nsgocore.Pt(0),
						Padding:      nsgocore.Symmetric(4, 6),
						CornerRadius: 6,
						Cursor:       nsgocore.CursorPointer,
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{
							Hover: &nsgocore.Style{Background: colors.Hover()},
						}
					},
					Children: []nsgocore.Node{
						icons.Node(chevIcon, 14, colors.Muted),
						appui.Text(title, 13, ui.Medium, colors.Text),
						appui.Text(toggleHint, 11.5, ui.Regular, colors.Muted),
					},
				},
				renderMCPCopyActionButton(cx, host, tr, state, key, copyLabel, snippet),
			},
		}
		if !expanded {
			return header
		}
		return nsgocore.View{
			Style: nsgocore.Style{Direction: nsgocore.Column},
			Children: []nsgocore.Node{
				header,
				nsgocore.View{
					Style: nsgocore.Style{
						Padding: nsgocore.Edges{Left: 12, Right: 12, Bottom: 12},
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							TestID: "settings-mcp-snippet-" + key,
							Style: nsgocore.Style{
								Padding:      nsgocore.Symmetric(10, 12),
								CornerRadius: 8,
								BorderWidth:  1,
							},
							StyleFunc: func() nsgocore.Style {
								return nsgocore.Style{
									Background:  settingsInnerBg(cx),
									BorderColor: settingsBorderColor(cx),
								}
							},
							Children: []nsgocore.Node{
								nsgocore.Text{
									Content: snippet,
									Style: nsgocore.Style{
										FontSize:   12,
										FontFamily: ui.Mono,
										LineHeight: 18,
									},
									StyleFunc: func() nsgocore.Style {
										return nsgocore.Style{Color: colors.Text()}
									},
								},
							},
						},
					},
				},
			},
		}
	})
}

func renderMCPPromptRow(cx *nsgocore.Scope, host *Host, tr *i18n.Bundle, state *mcpSettingsState, key, displayText string) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	rawPrompt := strings.Trim(displayText, "“”\"「」")
	return nsgocore.View{
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifySpaceBetween,
			Padding:        nsgocore.Symmetric(10, 12),
			Gap:            12,
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{FlexGrow: 1, FlexShrink: nsgocore.Shrink(1)},
				Children: []nsgocore.Node{
					appui.Text(displayText, 13, ui.Regular, colors.Text),
				},
			},
			renderMCPCopyIconButton(cx, host, tr, state, key, tr.T("settings.mcp.copied"), rawPrompt),
		},
	}
}

func renderMCPSettingsCategory(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle, state *mcpSettingsState, pluginsSig *nsgocore.Signal[[]core.InstalledPlugin]) ui.SettingsCategory {
	svc := host.svc

	if agentID := state.selectedAgent.Get(); agentID != "" {
		if agent, ok := findMCPAgent(agentID); ok {
			return renderMCPAgentSubpageCategory(cx, host, tr, state, svc, agent)
		}
	}

	if pluginID := state.selectedPluginID.Get(); pluginID != "" {
		return renderMCPPluginSubpageCategory(cx, host, tr, state, svc, pluginsSig, pluginID)
	}

	return ui.SettingsCategory{
		ID:    "mcp",
		Title: tr.T("settings.nav.mcp"),
		Icon:  settingsCatIcon(icons.PuzzlePiece),
		Groups: []ui.SettingsGroup{
			{
				ID:    "mcp-quick-connect",
				Title: tr.T("settings.mcp.connectGroup"),
				Actions: []nsgocore.Node{
					appui.SegmentedControlNode(cx, appui.SegmentedSpec{
						TestID:      "settings-mcp-snippet-mode",
						ActiveValue: state.snippetMode.Get,
						OnChange:    state.snippetMode.Set,
						Options: []appui.SegmentedOption{
							{Value: "http", TestID: "settings-mcp-tab-http", Label: tr.T("settings.mcp.snippetTabHttp")},
							{Value: "stdio", TestID: "settings-mcp-tab-stdio", Label: tr.T("settings.mcp.snippetTabStdio")},
						},
						UIStyle: func() appui.UIStyle {
							if host != nil {
								return host.UIStyle()
							}
							return appui.UIStyleDefault
						},
					}),
				},
				Items: []ui.SettingsItem{
					{
						ID:       "mcp-quick-json",
						Title:    tr.T("settings.mcp.quickJsonTitle"),
						Keywords: []string{"mcp", "json", "config", "url", "http", "stdio", "copy", "复制", "配置"},
						Stacked:  true,
						Content: nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
							_ = state.revSig.Get()
							colors := ui.ColorsOf(cx)
							if svc == nil {
								return nil
							}
							st := svc.GetMCPStatus()
							mode := state.snippetMode.Get()
							var snippet, snippetTitle, copyLabel, hint, copyKey string
							switch mode {
							case "stdio":
								snippet = buildMCPStdioConfigJSON(st)
								snippetTitle = tr.T("settings.mcp.stdioJsonLabel")
								copyLabel = tr.T("settings.mcp.copyStdioConfig")
								hint = tr.T("settings.mcp.snippetStdioHint")
								copyKey = "main-stdio"
							default:
								snippet = buildMCPHTTPConfigJSON(st)
								snippetTitle = tr.T("settings.mcp.httpJsonLabel")
								copyLabel = tr.T("settings.mcp.copyHttpConfig")
								hint = tr.T("settings.mcp.snippetFullHint")
								copyKey = "main-http"
							}

							children := []nsgocore.Node{
								renderMCPInsetCard(cx, []nsgocore.Node{
									renderMCPLocalAddressRow(cx, host, tr, state, "main", st.EndpointURL),
									renderMCPCollapsibleSnippetRow(cx, host, tr, state, copyKey, snippetTitle, copyLabel, snippet),
								}),
								nsgocore.View{
									Style:    nsgocore.Style{Padding: nsgocore.Symmetric(0, 4)},
									Children: []nsgocore.Node{appui.Text(hint, 11.5, ui.Regular, colors.Muted)},
								},
							}
							if st.Enabled && !st.Running {
								conflictPort := st.Port
								children = append(children, renderMCPInsetCard(cx, []nsgocore.Node{
									nsgocore.View{
										TestID: "settings-mcp-port-error",
										Style: nsgocore.Style{
											Direction:      nsgocore.Row,
											AlignItems:     nsgocore.AlignCenter,
											JustifyContent: nsgocore.JustifySpaceBetween,
											Padding:        nsgocore.Symmetric(10, 12),
											Gap:            12,
										},
										Children: []nsgocore.Node{
											nsgocore.View{
												Style: nsgocore.Style{FlexGrow: 1, FlexShrink: nsgocore.Shrink(1), Gap: 2},
												Children: []nsgocore.Node{
													appui.Text(tr.Tf("settings.mcp.portConflictBanner", map[string]any{"port": conflictPort}), 12.5, ui.Medium, colors.Danger),
													appui.Text(tr.T("settings.mcp.portConflictBannerHint"), 11, ui.Regular, colors.Muted),
												},
											},
											appui.OutlineButton("settings-mcp-open-port-conflict", tr.T("settings.mcp.inspectPortAction"), nil, func() {
												state.openPortConflict(svc, conflictPort)
											}),
										},
									},
								}))
							} else if msg := strings.TrimSpace(state.statusMsgSig.Get()); msg != "" {
								children = append(children, nsgocore.View{
									TestID:   "settings-mcp-status-msg",
									Style:    nsgocore.Style{Padding: nsgocore.Symmetric(0, 4)},
									Children: []nsgocore.Node{appui.Text(msg, 11.5, ui.Regular, colors.Muted)},
								})
							}
							return nsgocore.View{
								Style:    nsgocore.Style{Gap: 8},
								Children: children,
							}
						}),
					},
				},
			},
			{
				ID:    "mcp-agents",
				Title: tr.T("settings.mcp.agentsGroup"),
				Items: []ui.SettingsItem{
					{
						ID:       "mcp-agents-list",
						Title:    tr.T("settings.mcp.agentsGroup"),
						Keywords: []string{"claude", "codex", "opencode", "antigravity", "gemini", "agent", "mcp"},
						Stacked:  true,
						Content: nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
							_ = state.revSig.Get()
							colors := ui.ColorsOf(cx)
							installedMap := map[string]bool{}
							if svc != nil {
								for _, t := range svc.ListSkillInstallTargets() {
									installedMap[t.ID] = t.Installed
								}
							}

							rows := make([]nsgocore.Node, 0, len(mcpCodingAgents))
							for _, agent := range mcpCodingAgents {
								a := agent
								rightChildren := []nsgocore.Node{}
								if a.SkillTargetID != "" && installedMap[a.SkillTargetID] {
									rightChildren = append(rightChildren, appui.Badge("Skill", ui.BadgeAccent))
								}
								rightChildren = append(rightChildren, icons.Node(icons.ChevronRight, 14, colors.Muted))

								rows = append(rows, nsgocore.View{
									TestID: "settings-mcp-agent-" + a.ID,
									Role:   nsgocore.RoleButton,
									Label:  agentDisplayName(a, tr),
									OnPress: func(nsgocore.PressEvent) {
										state.selectedPluginID.Set("")
										state.selectedAgent.Set(a.ID)
									},
									Style: nsgocore.Style{
										Direction:      nsgocore.Row,
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifySpaceBetween,
										Padding:        nsgocore.Symmetric(10, 12),
										Gap:            10,
									},
									StyleFunc: func() nsgocore.Style {
										return nsgocore.Style{
											Hover: &nsgocore.Style{Background: colors.Hover()},
										}
									},
									Children: []nsgocore.Node{
										nsgocore.View{
											Style: nsgocore.Style{
												Direction:  nsgocore.Row,
												AlignItems: nsgocore.AlignCenter,
												Gap:        10,
												FlexGrow:   1,
											},
											Children: []nsgocore.Node{
												nsgocore.View{
													Style: nsgocore.Style{
														Width:          nsgocore.Pt(28),
														Height:         nsgocore.Pt(28),
														CornerRadius:   7,
														BorderWidth:    1,
														AlignItems:     nsgocore.AlignCenter,
														JustifyContent: nsgocore.JustifyCenter,
													},
													StyleFunc: func() nsgocore.Style {
														return nsgocore.Style{
															Background:  settingsInnerBg(cx),
															BorderColor: settingsBorderColor(cx),
														}
													},
													Children: []nsgocore.Node{
														icons.Node(a.Icon, 14, colors.Text),
													},
												},
												nsgocore.View{
													Style: nsgocore.Style{FlexGrow: 1},
													Children: []nsgocore.Node{
														appui.Text(agentDisplayName(a, tr), 13, ui.Medium, colors.Text),
														appui.Text(tr.T(a.DescKey), 11, ui.Regular, colors.Muted),
													},
												},
											},
										},
										nsgocore.View{
											Style: nsgocore.Style{
												Direction:  nsgocore.Row,
												AlignItems: nsgocore.AlignCenter,
												Gap:        8,
											},
											Children: rightChildren,
										},
									},
								})
							}
							return renderMCPInsetCard(cx, rows)
						}),
					},
				},
			},
			{
				ID:    "mcp-server",
				Title: tr.T("settings.mcp.serverGroup"),
				Items: []ui.SettingsItem{
					{
						ID:          "mcp-enabled",
						Title:       tr.T("settings.mcp.enabled"),
						Description: tr.T("settings.mcp.enabledDesc"),
						Keywords:    []string{"mcp", "ai", "agent", "claude", "codex", "skill"},
						Control: appSwitch(cx, host, ws, "settings-mcp-enabled", func() bool {
							_ = state.revSig.Get()
							return svc != nil && svc.GetMCPStatus().Enabled
						}, func(v bool) {
							if svc == nil {
								return
							}
							cfg := svc.GetMCPSettings()
							cfg.Enabled = v
							if err := svc.SetMCPSettings(cfg); err != nil {
								state.statusMsgSig.Set(err.Error())
							}
							state.bump()
						}),
					},
					{
						ID:          "mcp-port",
						Title:       tr.T("settings.mcp.port"),
						Description: tr.T("settings.mcp.portDesc"),
						Keywords:    []string{"mcp", "port", "fixed", "localhost", "端口", "固定"},
						Control: nsgocore.View{
							Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
							Children: []nsgocore.Node{
								ui.Input{
									TestID:      "settings-mcp-port-input",
									Placeholder: strconv.Itoa(mcpserver.DefaultMCPPort),
									Style:       nsgocore.Style{Width: nsgocore.Pt(96)},
									Value:       state.portDraft.Get,
									OnChange:    state.portDraft.Set,
								},
								appui.OutlineButton("settings-mcp-port-apply", tr.T("settings.mcp.applyPort"), nil, func() {
									if svc == nil {
										return
									}
									port, err := strconv.Atoi(strings.TrimSpace(state.portDraft.Get()))
									if err != nil || port < 1 || port > 65535 {
										state.statusMsgSig.Set(tr.T("settings.mcp.portInvalid"))
										return
									}
									if err := svc.SetMCPPort(port); err != nil {
										state.statusMsgSig.Set(err.Error())
										state.openPortConflict(svc, port)
										state.bump()
										return
									}
									state.portDraft.Set(strconv.Itoa(port))
									state.statusMsgSig.Set(tr.Tf("settings.mcp.portChanged", map[string]any{"port": port}))
									state.bump()
								}),
							},
						},
					},
					{
						ID:          "mcp-allow-write",
						Title:       tr.T("settings.mcp.allowWrite"),
						Description: tr.T("settings.mcp.allowWriteDesc"),
						Keywords:    []string{"mcp", "write", "readonly", "organize", "import", "tag", "folder", "写入", "整理", "导入", "只读"},
						Control: appSwitch(cx, host, ws, "settings-mcp-allow-write", func() bool {
							_ = state.revSig.Get()
							return svc != nil && svc.GetMCPStatus().AllowWrite
						}, func(v bool) {
							if svc == nil {
								return
							}
							cfg := svc.GetMCPSettings()
							cfg.AllowWrite = v
							if err := svc.SetMCPSettings(cfg); err != nil {
								state.statusMsgSig.Set(err.Error())
							}
							state.bump()
						}),
					},
					{
						ID:          "mcp-allow-trash",
						Title:       tr.T("settings.mcp.allowTrash"),
						Description: tr.T("settings.mcp.allowTrashDesc"),
						Keywords:    []string{"mcp", "trash", "delete", "remove", "permission", "回收站", "废纸篓", "删除", "权限"},
						Control: appSwitch(cx, host, ws, "settings-mcp-allow-trash", func() bool {
							_ = state.revSig.Get()
							return svc != nil && svc.GetMCPStatus().AllowTrash
						}, func(v bool) {
							if svc == nil {
								return
							}
							if v {
								state.trashConfirmOpen.Set(true)
								return
							}
							cfg := svc.GetMCPSettings()
							cfg.AllowTrash = false
							if err := svc.SetMCPSettings(cfg); err != nil {
								state.statusMsgSig.Set(err.Error())
							}
							state.bump()
						}),
					},
					{
						ID:          "mcp-require-token",
						Title:       tr.T("settings.mcp.requireToken"),
						Description: tr.T("settings.mcp.requireTokenDesc"),
						Keywords:    []string{"mcp", "token", "bearer", "auth", "security", "鉴权", "令牌"},
						Control: appSwitch(cx, host, ws, "settings-mcp-require-token", func() bool {
							_ = state.revSig.Get()
							return svc != nil && svc.GetMCPStatus().RequireToken
						}, func(v bool) {
							if svc == nil {
								return
							}
							cfg := svc.GetMCPSettings()
							if v && strings.TrimSpace(cfg.Token) == "" {
								if _, err := svc.GenerateMCPToken(); err != nil {
									state.statusMsgSig.Set(err.Error())
								} else {
									state.statusMsgSig.Set(tr.T("settings.mcp.tokenGenerated"))
								}
								state.bump()
								return
							}
							cfg.RequireToken = v
							if err := svc.SetMCPSettings(cfg); err != nil {
								state.statusMsgSig.Set(err.Error())
							}
							state.bump()
						}),
					},
					{
						ID:          "mcp-token",
						Title:       tr.T("settings.mcp.tokenTitle"),
						Description: tr.T("settings.mcp.tokenDesc"),
						Stacked:     true,
						Content: nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
							_ = state.revSig.Get()
							colors := ui.ColorsOf(cx)
							if svc == nil {
								return nil
							}
							st := svc.GetMCPStatus()
							tokenDisplay := tr.T("settings.mcp.tokenNone")
							if st.HasToken {
								tokenDisplay = maskMCPToken(st.Token)
							}
							buttons := []nsgocore.Node{
								appui.OutlineButton("settings-mcp-gen-token", func() string {
									if st.HasToken {
										return tr.T("settings.mcp.regenerateToken")
									}
									return tr.T("settings.mcp.generateToken")
								}(), icons.RefreshCw, func() {
									if _, err := svc.GenerateMCPToken(); err != nil {
										state.statusMsgSig.Set(err.Error())
										return
									}
									state.statusMsgSig.Set(tr.T("settings.mcp.tokenGenerated"))
									state.bump()
								}),
							}
							if st.HasToken {
								buttons = append(buttons,
									appui.OutlineButton("settings-mcp-copy-token", tr.T("settings.mcp.copyToken"), icons.Copy, func() {
										state.copyWithFeedback(host, tr, "token", st.Token)
									}),
									appui.OutlineButton("settings-mcp-clear-token", tr.T("settings.mcp.clearToken"), icons.Trash, func() {
										if err := svc.ClearMCPToken(); err != nil {
											state.statusMsgSig.Set(err.Error())
											return
										}
										state.statusMsgSig.Set(tr.T("settings.mcp.tokenCleared"))
										state.bump()
									}),
								)
							}
							return nsgocore.View{
								Style: nsgocore.Style{Gap: 8},
								Children: []nsgocore.Node{
									nsgocore.Text{
										Content: tokenDisplay,
										Style:   nsgocore.Style{FontSize: 12, FontFamily: ui.Mono},
										StyleFunc: func() nsgocore.Style {
											return nsgocore.Style{Color: colors.Muted()}
										},
									},
									nsgocore.View{
										Style:    nsgocore.Style{Direction: nsgocore.Row, Gap: 8},
										Children: buttons,
									},
								},
							}
						}),
					},
				},
			},
			{
				ID:    "mcp-skill",
				Title: tr.T("settings.mcp.skillGroup"),
				Items: []ui.SettingsItem{
					{
						ID:          "mcp-skill-info",
						Title:       tr.T("settings.mcp.skillTitle"),
						Description: tr.T("settings.mcp.skillDesc"),
						Keywords:    []string{"skill", "SKILL.md", "prompt", "guide", "ai", "mcp"},
						Stacked:     true,
						Content: nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
							_ = state.revSig.Get()
							colors := ui.ColorsOf(cx)
							if svc == nil {
								return nil
							}
							st := svc.GetMCPStatus()
							skillRefs := svc.GetSkillReferences()
							infoChildren := []nsgocore.Node{
								nsgocore.Text{
									Content: st.SkillPath,
									Style:   nsgocore.Style{FontSize: 11, FontFamily: ui.Mono},
									StyleFunc: func() nsgocore.Style {
										return nsgocore.Style{Color: colors.Muted()}
									},
								},
							}
							if len(skillRefs) > 0 {
								refSummary := tr.Tf("settings.mcp.skillRefsSummary", map[string]any{"count": len(skillRefs)})
								if len(skillRefs) == 1 {
									refSummary = tr.T("settings.mcp.skillRefsSummaryOne")
								}
								infoChildren = append(infoChildren, appui.Text(refSummary, 11.5, ui.Regular, colors.Muted))
							}
							infoChildren = append(infoChildren, nsgocore.View{
								Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 8},
								Children: []nsgocore.Node{
									appui.OutlineButton("settings-mcp-copy-skill", tr.T("settings.mcp.copySkill"), icons.Copy, func() {
										state.copyWithFeedback(host, tr, "skill-md", svc.GetBundledSkillMarkdown())
									}),
									appui.OutlineButton("settings-mcp-open-skill", tr.T("settings.mcp.openSkillFolder"), icons.FolderOpen, func() {
										_ = svc.OpenSkillsFolder()
									}),
								},
							})
							return nsgocore.View{
								Style:    nsgocore.Style{Gap: 8},
								Children: infoChildren,
							}
						}),
					},
					{
						ID:          "mcp-skill-install",
						Title:       tr.T("settings.mcp.installTitle"),
						Description: tr.T("settings.mcp.installDesc"),
						Stacked:     true,
						Content: nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
							_ = state.revSig.Get()
							colors := ui.ColorsOf(cx)
							if svc == nil {
								return nil
							}
							targets := svc.ListSkillInstallTargets()
							rows := make([]nsgocore.Node, 0, len(targets))
							for _, target := range targets {
								t := target
								btnLabel := tr.T("settings.mcp.install")
								if t.Installed {
									btnLabel = tr.T("settings.mcp.update")
								}
								rowChildren := []nsgocore.Node{
									nsgocore.View{
										Style: nsgocore.Style{FlexGrow: 1},
										Children: []nsgocore.Node{
											appui.Text(t.Name, 13, ui.Medium, colors.Text),
											appui.Text(t.Path, 11, ui.Regular, colors.Muted),
										},
									},
								}
								if t.Installed {
									badgeText := tr.T("settings.mcp.installed")
									if t.Linked {
										badgeText = tr.T("settings.mcp.linked")
									}
									rowChildren = append(rowChildren, appui.Badge(badgeText, ui.BadgeAccent))
								}
								rowChildren = append(rowChildren, appui.OutlineButton("settings-mcp-install-"+t.ID, btnLabel, icons.Download, func() {
									installedPath, err := svc.InstallSkillToTarget(t.ID)
									if err != nil {
										state.statusMsgSig.Set(err.Error())
										return
									}
									state.statusMsgSig.Set(tr.Tf("settings.mcp.skillInstalled", map[string]any{"path": installedPath}))
									state.bump()
								}))
								rows = append(rows, nsgocore.View{
									Style: nsgocore.Style{
										Direction:      nsgocore.Row,
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifySpaceBetween,
										Gap:            8,
									},
									Children: rowChildren,
								})
							}
							return nsgocore.View{
								Style:    nsgocore.Style{Gap: 8},
								Children: rows,
							}
						}),
					},
				},
			},
			{
				ID:    "mcp-plugin-tools",
				Title: tr.T("settings.mcp.pluginToolsGroup"),
				Items: []ui.SettingsItem{
					{
						ID:          "mcp-plugin-tools-list",
						Title:       tr.T("settings.mcp.pluginToolsTitle"),
						Description: tr.T("settings.mcp.pluginToolsDesc"),
						Keywords:    []string{"mcp", "plugin", "tools", "dynamic", "插件", "工具"},
						Stacked:     true,
						Content: nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
							_ = state.revSig.Get()
							if host != nil {
								_ = host.PluginVersion()
							}
							var plugins []core.InstalledPlugin
							if pluginsSig != nil {
								plugins = pluginsSig.Get()
							}
							colors := ui.ColorsOf(cx)
							if svc == nil || svc.MCPServer() == nil {
								return nil
							}
							tools := svc.MCPServer().ListDynamicTools()
							if len(tools) == 0 {
								return renderMCPInsetCard(cx, []nsgocore.Node{
									nsgocore.View{
										Style:    nsgocore.Style{Padding: nsgocore.Symmetric(12, 14)},
										Children: []nsgocore.Node{appui.Text(tr.T("settings.mcp.pluginToolsEmpty"), 12, ui.Regular, colors.Muted)},
									},
								})
							}
							groups := groupMCPDynamicTools(tools, plugins)
							rows := make([]nsgocore.Node, 0, len(groups))
							for _, g := range groups {
								grp := g
								roCount, wrCount := countMCPToolModes(grp.Tools)
								summary := tr.Tf("settings.mcp.pluginToolsSummary", map[string]any{
									"readOnly": roCount,
									"write":    wrCount,
								})
								subtitle := summary
								if grp.Name != grp.PluginID {
									subtitle = grp.PluginID + " · " + summary
								}
								countLabel := formatMCPPluginToolCount(tr, len(grp.Tools))
								rows = append(rows, nsgocore.View{
									TestID: "settings-mcp-plugin-" + grp.PluginID,
									Role:   nsgocore.RoleButton,
									Label:  grp.Name,
									OnPress: func(nsgocore.PressEvent) {
										state.selectedAgent.Set("")
										state.selectedPluginID.Set(grp.PluginID)
									},
									Style: nsgocore.Style{
										Direction:      nsgocore.Row,
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifySpaceBetween,
										Padding:        nsgocore.Symmetric(10, 12),
										Gap:            10,
									},
									StyleFunc: func() nsgocore.Style {
										return nsgocore.Style{
											Hover: &nsgocore.Style{Background: colors.Hover()},
										}
									},
									Children: []nsgocore.Node{
										nsgocore.View{
											Style: nsgocore.Style{
												Direction:  nsgocore.Row,
												AlignItems: nsgocore.AlignCenter,
												Gap:        10,
												FlexGrow:   1,
												MinWidth:   nsgocore.Pt(0),
											},
											Children: []nsgocore.Node{
												nsgocore.View{
													Style: nsgocore.Style{
														Width:          nsgocore.Pt(28),
														Height:         nsgocore.Pt(28),
														CornerRadius:   7,
														BorderWidth:    1,
														AlignItems:     nsgocore.AlignCenter,
														JustifyContent: nsgocore.JustifyCenter,
													},
													StyleFunc: func() nsgocore.Style {
														return nsgocore.Style{
															Background:  settingsInnerBg(cx),
															BorderColor: settingsBorderColor(cx),
														}
													},
													Children: []nsgocore.Node{
														icons.Node(icons.PuzzlePiece, 14, colors.Text),
													},
												},
												nsgocore.View{
													Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
													Children: []nsgocore.Node{
														appui.Text(grp.Name, 13, ui.Medium, colors.Text),
														appui.Text(subtitle, 11, ui.Regular, colors.Muted),
													},
												},
											},
										},
										nsgocore.View{
											Style: nsgocore.Style{
												Direction:  nsgocore.Row,
												AlignItems: nsgocore.AlignCenter,
												Gap:        8,
											},
											Children: []nsgocore.Node{
												appui.Badge(countLabel, ui.BadgeNeutral),
												icons.Node(icons.ChevronRight, 14, colors.Muted),
											},
										},
									},
								})
							}
							return renderMCPInsetCard(cx, rows)
						}),
					},
				},
			},
		},
	}
}

func renderMCPAgentSubpageCategory(
	cx *nsgocore.Scope,
	host *Host,
	tr *i18n.Bundle,
	state *mcpSettingsState,
	svc *core.Service,
	agent mcpAgentSpec,
) ui.SettingsCategory {
	groups := []ui.SettingsGroup{
		{
			ID:    "mcp-agent-connect",
			Title: tr.T("settings.mcp.connectGroup"),
			Items: []ui.SettingsItem{
				{
					ID:      "mcp-agent-connect-card",
					Stacked: true,
					Content: nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
						_ = state.revSig.Get()
						colors := ui.ColorsOf(cx)
						if svc == nil {
							return nil
						}
						st := svc.GetMCPStatus()
						rows := []nsgocore.Node{
							renderMCPLocalAddressRow(cx, host, tr, state, "agent-"+agent.ID, st.EndpointURL),
						}

						var hint string
						switch agent.ID {
						case "claude-code":
							rows = append(rows,
								renderMCPCollapsibleSnippetRow(cx, host, tr, state, "agent-claude-cli", tr.T("settings.mcp.cliCommand"), tr.T("settings.mcp.cliCommand"), buildClaudeCLICommand(st)),
								renderMCPCollapsibleSnippetRow(cx, host, tr, state, "agent-claude-json", tr.T("settings.mcp.httpJsonLabel"), tr.T("settings.mcp.copyJson"), buildMCPHTTPConfigJSON(st)),
							)
							hint = tr.T("settings.mcp.snippetClaudeHint")
						case "codex":
							rows = append(rows,
								renderMCPCollapsibleSnippetRow(cx, host, tr, state, "agent-codex-toml", tr.T("settings.mcp.codexTomlLabel"), tr.T("settings.mcp.codexTomlLabel"), buildCodexTOMLSnippet(st)),
								renderMCPCollapsibleSnippetRow(cx, host, tr, state, "agent-codex-json", tr.T("settings.mcp.httpJsonLabel"), tr.T("settings.mcp.copyJson"), buildMCPHTTPConfigJSON(st)),
							)
							hint = tr.T("settings.mcp.snippetCodexHint")
						case "opencode":
							rows = append(rows,
								renderMCPCollapsibleSnippetRow(cx, host, tr, state, "agent-opencode-json", tr.T("settings.mcp.openCodeJsonLabel"), tr.T("settings.mcp.copyJson"), buildOpenCodeConfigJSON(st)),
							)
							hint = tr.T("settings.mcp.snippetOpenCodeHint")
						default:
							rows = append(rows,
								renderMCPCollapsibleSnippetRow(cx, host, tr, state, "agent-"+agent.ID+"-http", tr.T("settings.mcp.httpJsonLabel"), tr.T("settings.mcp.copyHttpConfig"), buildMCPHTTPConfigJSON(st)),
							)
							hint = tr.T("settings.mcp.snippetFullHint")
						}

						children := []nsgocore.Node{
							renderMCPInsetCard(cx, rows),
							appui.Text(hint, 12, ui.Regular, colors.Muted),
						}

						if agent.ID == "other" || agent.ID == "antigravity" {
							children = append(children,
								renderMCPInsetCard(cx, []nsgocore.Node{
									renderMCPCollapsibleSnippetRow(cx, host, tr, state, "agent-"+agent.ID+"-stdio", tr.T("settings.mcp.stdioJsonLabel"), tr.T("settings.mcp.copyStdioConfig"), buildMCPStdioConfigJSON(st)),
								}),
								appui.Text(tr.T("settings.mcp.snippetStdioHint"), 12, ui.Regular, colors.Muted),
							)
						}

						return nsgocore.View{
							Style:    nsgocore.Style{Gap: 10},
							Children: children,
						}
					}),
				},
			},
		},
	}

	if agent.SkillTargetID != "" && svc != nil {
		groups = append(groups, ui.SettingsGroup{
			ID:    "mcp-agent-skill",
			Title: tr.T("settings.mcp.skillGroup"),
			Items: []ui.SettingsItem{
				{
					ID:      "mcp-agent-skill-row",
					Stacked: true,
					Content: nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
						_ = state.revSig.Get()
						colors := ui.ColorsOf(cx)
						var target *core.SkillInstallTarget
						for _, t := range svc.ListSkillInstallTargets() {
							if t.ID == agent.SkillTargetID {
								cp := t
								target = &cp
								break
							}
						}
						if target == nil {
							return nil
						}
						btnLabel := tr.T("settings.mcp.install")
						if target.Installed {
							btnLabel = tr.T("settings.mcp.update")
						}
						rowChildren := []nsgocore.Node{
							nsgocore.View{
								Style: nsgocore.Style{FlexGrow: 1},
								Children: []nsgocore.Node{
									appui.Text(target.Name, 13, ui.Medium, colors.Text),
									appui.Text(target.Path, 11, ui.Regular, colors.Muted),
								},
							},
						}
						if target.Installed {
							badgeText := tr.T("settings.mcp.installed")
							if target.Linked {
								badgeText = tr.T("settings.mcp.linked")
							}
							rowChildren = append(rowChildren, appui.Badge(badgeText, ui.BadgeAccent))
						}
						rowChildren = append(rowChildren, appui.OutlineButton("settings-mcp-sub-install-"+target.ID, btnLabel, icons.Download, func() {
							installedPath, err := svc.InstallSkillToTarget(target.ID)
							if err != nil {
								state.statusMsgSig.Set(err.Error())
								return
							}
							state.statusMsgSig.Set(tr.Tf("settings.mcp.skillInstalled", map[string]any{"path": installedPath}))
							state.bump()
						}))
						return renderMCPInsetCard(cx, []nsgocore.Node{
							nsgocore.View{
								Style: nsgocore.Style{
									Direction:      nsgocore.Row,
									AlignItems:     nsgocore.AlignCenter,
									JustifyContent: nsgocore.JustifySpaceBetween,
									Padding:        nsgocore.Symmetric(10, 12),
									Gap:            8,
								},
								Children: rowChildren,
							},
						})
					}),
				},
			},
		})
	}

	groups = append(groups, ui.SettingsGroup{
		ID:    "mcp-try-asking",
		Title: tr.T("settings.mcp.tryAskingGroup"),
		Items: []ui.SettingsItem{
			{
				ID:      "mcp-try-asking-list",
				Stacked: true,
				Content: nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
					return renderMCPInsetCard(cx, []nsgocore.Node{
						renderMCPPromptRow(cx, host, tr, state, "prompt-1", tr.T("settings.mcp.prompt1")),
						renderMCPPromptRow(cx, host, tr, state, "prompt-2", tr.T("settings.mcp.prompt2")),
						renderMCPPromptRow(cx, host, tr, state, "prompt-3", tr.T("settings.mcp.prompt3")),
						renderMCPPromptRow(cx, host, tr, state, "prompt-4", tr.T("settings.mcp.prompt4")),
						renderMCPPromptRow(cx, host, tr, state, "prompt-5", tr.T("settings.mcp.prompt5")),
					})
				}),
			},
		},
	})

	return ui.SettingsCategory{
		ID:     "mcp",
		Title:  tr.T("settings.nav.mcp"),
		Icon:   settingsCatIcon(icons.PuzzlePiece),
		Groups: groups,
	}
}

type mcpPluginToolsGroup struct {
	PluginID string
	Name     string
	Tools    []mcpserver.DynamicToolSummary
}

func groupMCPDynamicTools(tools []mcpserver.DynamicToolSummary, plugins []core.InstalledPlugin) []mcpPluginToolsGroup {
	nameByID := make(map[string]string, len(plugins))
	for _, pl := range plugins {
		if strings.TrimSpace(pl.Name) != "" {
			nameByID[pl.ID] = pl.Name
		}
	}
	groups := make([]mcpPluginToolsGroup, 0)
	indexByID := make(map[string]int)
	for _, dt := range tools {
		idx, ok := indexByID[dt.PluginID]
		if !ok {
			displayName := nameByID[dt.PluginID]
			if displayName == "" {
				displayName = dt.PluginID
			}
			idx = len(groups)
			indexByID[dt.PluginID] = idx
			groups = append(groups, mcpPluginToolsGroup{
				PluginID: dt.PluginID,
				Name:     displayName,
			})
		}
		groups[idx].Tools = append(groups[idx].Tools, dt)
	}
	return groups
}

func countMCPToolModes(tools []mcpserver.DynamicToolSummary) (readOnly, write int) {
	for _, dt := range tools {
		if dt.ReadOnly {
			readOnly++
		} else {
			write++
		}
	}
	return readOnly, write
}

func formatMCPPluginToolCount(tr *i18n.Bundle, count int) string {
	if count == 1 {
		return tr.T("settings.mcp.pluginToolCountOne")
	}
	return tr.Tf("settings.mcp.pluginToolCount", map[string]any{"count": count})
}

func renderMCPPluginSubpageCategory(
	cx *nsgocore.Scope,
	host *Host,
	tr *i18n.Bundle,
	state *mcpSettingsState,
	svc *core.Service,
	pluginsSig *nsgocore.Signal[[]core.InstalledPlugin],
	pluginID string,
) ui.SettingsCategory {
	var plugins []core.InstalledPlugin
	if pluginsSig != nil {
		plugins = pluginsSig.Get()
	}
	pluginTitle := state.activePluginTitle(tr, plugins)
	itemDesc := tr.T("settings.mcp.pluginToolsDesc")
	if pluginTitle != pluginID {
		itemDesc = pluginID
	}

	return ui.SettingsCategory{
		ID:    "mcp",
		Title: tr.T("settings.nav.mcp"),
		Icon:  settingsCatIcon(icons.PuzzlePiece),
		Groups: []ui.SettingsGroup{
			{
				ID:    "mcp-plugin-detail",
				Title: tr.T("settings.mcp.pluginToolsTitle"),
				Items: []ui.SettingsItem{
					{
						ID:          "mcp-plugin-detail-tools",
						Title:       pluginTitle,
						Description: itemDesc,
						Stacked:     true,
						Content: nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
							_ = state.revSig.Get()
							if host != nil {
								_ = host.PluginVersion()
							}
							colors := ui.ColorsOf(cx)
							if svc == nil || svc.MCPServer() == nil {
								return nil
							}
							allTools := svc.MCPServer().ListDynamicTools()
							pluginTools := make([]mcpserver.DynamicToolSummary, 0)
							for _, dt := range allTools {
								if dt.PluginID == pluginID {
									pluginTools = append(pluginTools, dt)
								}
							}
							if len(pluginTools) == 0 {
								return renderMCPInsetCard(cx, []nsgocore.Node{
									nsgocore.View{
										Style:    nsgocore.Style{Padding: nsgocore.Symmetric(12, 14)},
										Children: []nsgocore.Node{appui.Text(tr.T("settings.mcp.pluginToolsEmpty"), 12, ui.Regular, colors.Muted)},
									},
								})
							}
							rows := make([]nsgocore.Node, 0, len(pluginTools))
							for _, dt := range pluginTools {
								badge := tr.T("settings.mcp.toolWrite")
								badgeVariant := ui.BadgeAccent
								if dt.ReadOnly {
									badge = tr.T("settings.mcp.toolReadOnly")
									badgeVariant = ui.BadgeNeutral
								}
								leftChildren := []nsgocore.Node{
									nsgocore.View{
										Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
										Children: []nsgocore.Node{
											nsgocore.Text{
												Content:   dt.Name,
												Style:     nsgocore.Style{FontSize: 12.5, FontFamily: ui.Mono, FontWeight: ui.Medium},
												StyleFunc: appui.Colored(colors.Text),
											},
										},
									},
								}
								if strings.TrimSpace(dt.Title) != "" && dt.Title != dt.Name {
									leftChildren[0] = nsgocore.View{
										Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
										Children: []nsgocore.Node{
											nsgocore.Text{
												Content:   dt.Name,
												Style:     nsgocore.Style{FontSize: 12.5, FontFamily: ui.Mono, FontWeight: ui.Medium},
												StyleFunc: appui.Colored(colors.Text),
											},
											appui.Text(dt.Title, 11.5, ui.Regular, colors.Muted),
										},
									}
								}
								if strings.TrimSpace(dt.Description) != "" {
									leftChildren = append(leftChildren, appui.Text(dt.Description, 11.5, ui.Regular, colors.Muted))
								}
								rows = append(rows, nsgocore.View{
									TestID: "settings-mcp-plugin-tool-" + dt.Name,
									Style: nsgocore.Style{
										Direction:      nsgocore.Row,
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifySpaceBetween,
										Padding:        nsgocore.Symmetric(10, 12),
										Gap:            10,
									},
									Children: []nsgocore.Node{
										nsgocore.View{
											Style:    nsgocore.Style{Direction: nsgocore.Column, Gap: 2, FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
											Children: leftChildren,
										},
										appui.Badge(badge, badgeVariant),
									},
								})
							}
							roCount, wrCount := countMCPToolModes(pluginTools)
							summary := tr.Tf("settings.mcp.pluginToolsSummary", map[string]any{
								"readOnly": roCount,
								"write":    wrCount,
							})
							return nsgocore.View{
								Style: nsgocore.Style{Gap: 8},
								Children: []nsgocore.Node{
									renderMCPInsetCard(cx, rows),
									nsgocore.View{
										Style:    nsgocore.Style{Padding: nsgocore.Symmetric(0, 4)},
										Children: []nsgocore.Node{appui.Text(formatMCPPluginToolCount(tr, len(pluginTools))+" · "+summary, 11.5, ui.Regular, colors.Muted)},
									},
								},
							}
						}),
					},
				},
			},
		},
	}
}

func renderMCPPortConflictDialog(
	cx *nsgocore.Scope,
	host *Host,
	ws *Workspace,
	tr *i18n.Bundle,
	svc *core.Service,
	state *mcpSettingsState,
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	closeDialog := func() {
		state.portConflictOpen.Set(false)
		state.portConflictErr.Set("")
	}

	return appDialog(cx, host, ws, appui.DialogSpec{
		TestID: "settings-mcp-port-conflict-dialog",
		Open:   state.portConflictOpen.Get,
		OnOpenChange: func(v bool, _ base.Reason) {
			if !v {
				closeDialog()
			}
		},
		Title: tr.T("settings.mcp.portConflictDialogTitle"),
		Children: []nsgocore.Node{
			nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
				info := state.portConflictInfo.Get()
				children := make([]nsgocore.Node, 0, 5)
				if info.Available {
					children = append(children, appui.Text(
						tr.Tf("settings.mcp.portNowAvailable", map[string]any{"port": info.Port}),
						12.5, ui.Medium, func() nsgocore.Color { return settingsSuccessColor(cx) },
					))
				} else {
					children = append(children, appui.Text(
						tr.Tf("settings.mcp.portConflictDialogDesc", map[string]any{"port": info.Port}),
						12.5, ui.Regular, colors.Muted,
					))

					occRows := make([]nsgocore.Node, 0, 3)
					occRows = append(occRows, appui.Text(tr.T("settings.mcp.portOccupiedBy"), 11.5, ui.Semibold, colors.Muted))
					if info.Occupant != nil && (info.Occupant.Process != "" || info.Occupant.PID > 0) {
						procLabel := info.Occupant.Process
						if procLabel == "" {
							procLabel = tr.T("settings.mcp.portOccupantUnknownProcess")
						}
						if info.Occupant.PID > 0 {
							procLabel = fmt.Sprintf("%s (PID %d)", procLabel, info.Occupant.PID)
						}
						occRows = append(occRows, nsgocore.Text{
							TestID:    "settings-mcp-conflict-occupant",
							Content:   procLabel,
							Style:     nsgocore.Style{FontSize: 13, FontWeight: ui.Semibold},
							StyleFunc: appui.Colored(colors.Text),
						})
						detail := strings.TrimSpace(info.Occupant.Command)
						if detail == "" {
							detail = strings.TrimSpace(info.Occupant.Address)
						}
						if detail != "" {
							occRows = append(occRows, nsgocore.Text{
								Content:   detail,
								MaxLines:  2,
								Style:     nsgocore.Style{FontSize: 11, FontFamily: ui.Mono},
								StyleFunc: appui.Colored(colors.Muted),
							})
						}
					} else {
						occRows = append(occRows, nsgocore.Text{
							TestID:    "settings-mcp-conflict-occupant",
							Content:   tr.T("settings.mcp.portOccupantUnavailable"),
							Style:     nsgocore.Style{FontSize: 12},
							StyleFunc: appui.Colored(colors.Muted),
						})
					}

					children = append(children, nsgocore.View{
						Style: nsgocore.Style{
							Padding:      nsgocore.All(10),
							CornerRadius: 8,
							BorderWidth:  1,
							Gap:          4,
						},
						StyleFunc: func() nsgocore.Style {
							return nsgocore.Style{
								Background:  colors.Inset(),
								BorderColor: settingsBorderColor(cx),
							}
						},
						Children: occRows,
					})
				}

				switchChildren := []nsgocore.Node{
					appui.Text(tr.T("settings.mcp.portSwitchLabel"), 12, ui.Medium, colors.Text),
					ui.Input{
						TestID:      "settings-mcp-conflict-port-input",
						Placeholder: strconv.Itoa(mcpserver.DefaultMCPPort),
						Value:       state.portConflictDraft.Get,
						OnChange:    state.portConflictDraft.Set,
					},
				}
				if info.SuggestedPort > 0 {
					switchChildren = append(switchChildren, appui.Text(tr.Tf("settings.mcp.portSwitchHint", map[string]any{"port": info.SuggestedPort}), 11, ui.Regular, colors.Muted))
				}
				children = append(children,
					nsgocore.View{
						Style:    nsgocore.Style{Gap: 6},
						Children: switchChildren,
					},
				)

				if errMsg := strings.TrimSpace(state.portConflictErr.Get()); errMsg != "" {
					children = append(children, appui.Text(errMsg, 11.5, ui.Medium, colors.Danger))
				}

				return nsgocore.View{
					Style:    nsgocore.Style{Gap: 12},
					Children: children,
				}
			}),
		},
		Footer: []nsgocore.Node{
			appui.OutlineButton("settings-mcp-conflict-cancel", tr.T("common.cancel"), nil, closeDialog),
			appui.OutlineButton("settings-mcp-conflict-retry", tr.T("settings.mcp.portConflictRetry"), icons.RefreshCw, func() {
				if svc == nil {
					return
				}
				targetPort := state.portConflictInfo.Get().Port
				if targetPort <= 0 {
					targetPort = svc.GetMCPStatus().Port
				}
				if err := svc.SetMCPPort(targetPort); err != nil {
					refreshed := svc.InspectMCPPort(targetPort)
					state.portConflictInfo.Set(refreshed)
					state.portConflictErr.Set(err.Error())
					state.bump()
					return
				}
				state.portDraft.Set(strconv.Itoa(targetPort))
				state.statusMsgSig.Set(tr.Tf("settings.mcp.portChanged", map[string]any{"port": targetPort}))
				state.bump()
				closeDialog()
			}),
			appui.Button(appui.ButtonSpec{
				TestID:  "settings-mcp-conflict-switch",
				Text:    tr.T("settings.mcp.portConflictSwitch"),
				Variant: ui.ButtonPrimary,
				OnPress: func() {
					if svc == nil {
						return
					}
					newPort, err := strconv.Atoi(strings.TrimSpace(state.portConflictDraft.Get()))
					if err != nil || newPort < 1 || newPort > 65535 {
						state.portConflictErr.Set(tr.T("settings.mcp.portInvalid"))
						return
					}
					if err := svc.SetMCPPort(newPort); err != nil {
						refreshed := svc.InspectMCPPort(newPort)
						state.portConflictInfo.Set(refreshed)
						if refreshed.SuggestedPort > 0 {
							state.portConflictDraft.Set(strconv.Itoa(refreshed.SuggestedPort))
						}
						state.portConflictErr.Set(err.Error())
						state.bump()
						return
					}
					state.portDraft.Set(strconv.Itoa(newPort))
					state.statusMsgSig.Set(tr.Tf("settings.mcp.portChanged", map[string]any{"port": newPort}))
					state.bump()
					closeDialog()
				},
			}),
		},
	})
}

func renderMCPTrashConfirmDialog(
	_ *nsgocore.Scope,
	_ *Host,
	tr *i18n.Bundle,
	svc *core.Service,
	state *mcpSettingsState,
) nsgocore.Node {
	return appui.AlertDialog(appui.AlertDialogSpec{
		TestID: "settings-mcp-trash-confirm-dialog",
		Open:   state.trashConfirmOpen.Get,
		OnOpenChange: func(v bool, _ base.Reason) {
			if !v {
				state.trashConfirmOpen.Set(false)
			}
		},
		Title: tr.T("settings.mcp.allowTrashConfirmTitle"),
		DescriptionFunc: func() string {
			return tr.T("settings.mcp.allowTrashConfirmMessage")
		},
		Actions: []ui.AlertAction{
			{Text: tr.T("common.cancel"), Variant: ui.ButtonOutline, Role: nsgocore.AlertCancel},
			{
				TestID:  "settings-mcp-trash-confirm-enable",
				Text:    tr.T("settings.mcp.allowTrashConfirmEnable"),
				Variant: ui.ButtonDanger,
				Role:    nsgocore.AlertDestructive,
				OnPress: func() {
					state.trashConfirmOpen.Set(false)
					if svc == nil {
						return
					}
					cfg := svc.GetMCPSettings()
					cfg.AllowTrash = true
					if err := svc.SetMCPSettings(cfg); err != nil {
						state.statusMsgSig.Set(err.Error())
					} else {
						state.statusMsgSig.Set(tr.T("settings.mcp.allowTrashEnabled"))
					}
					state.bump()
				},
			},
		},
	})
}

func maskMCPToken(token string) string {
	t := strings.TrimSpace(token)
	if len(t) <= 12 {
		return strings.Repeat("•", len(t))
	}
	return t[:8] + "••••••••" + t[len(t)-4:]
}

type mcpHTTPServerEntry struct {
	Type    string            `json:"type"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
}

type mcpStdioServerEntry struct {
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env,omitempty"`
}

type mcpOpenCodeServerEntry struct {
	Type    string            `json:"type"`
	URL     string            `json:"url"`
	Enabled bool              `json:"enabled"`
	Headers map[string]string `json:"headers,omitempty"`
}

func buildMCPHTTPConfigJSON(st core.MCPStatus) string {
	entry := mcpHTTPServerEntry{
		Type: "http",
		URL:  st.EndpointURL,
	}
	if st.RequireToken && strings.TrimSpace(st.Token) != "" {
		entry.Headers = map[string]string{
			"Authorization": "Bearer " + st.Token,
		}
	}
	doc := struct {
		MCPServers map[string]mcpHTTPServerEntry `json:"mcpServers"`
	}{
		MCPServers: map[string]mcpHTTPServerEntry{
			"bowerbird": entry,
		},
	}
	b, _ := json.MarshalIndent(doc, "", "  ")
	return string(b)
}

func buildMCPStdioConfigJSON(st core.MCPStatus) string {
	exe, err := os.Executable()
	if err != nil || strings.TrimSpace(exe) == "" {
		exe = "bowerbird"
	}
	entry := mcpStdioServerEntry{
		Command: exe,
		Args:    []string{"--mcp-stdio", "--endpoint", st.EndpointURL},
	}
	if st.RequireToken && strings.TrimSpace(st.Token) != "" {
		entry.Env = map[string]string{
			"BOWERBIRD_MCP_TOKEN": st.Token,
		}
	}
	doc := struct {
		MCPServers map[string]mcpStdioServerEntry `json:"mcpServers"`
	}{
		MCPServers: map[string]mcpStdioServerEntry{
			"bowerbird": entry,
		},
	}
	b, _ := json.MarshalIndent(doc, "", "  ")
	return string(b)
}

func buildOpenCodeConfigJSON(st core.MCPStatus) string {
	entry := mcpOpenCodeServerEntry{
		Type:    "remote",
		URL:     st.EndpointURL,
		Enabled: true,
	}
	if st.RequireToken && strings.TrimSpace(st.Token) != "" {
		entry.Headers = map[string]string{
			"Authorization": "Bearer " + st.Token,
		}
	}
	doc := struct {
		MCP map[string]mcpOpenCodeServerEntry `json:"mcp"`
	}{
		MCP: map[string]mcpOpenCodeServerEntry{
			"bowerbird": entry,
		},
	}
	b, _ := json.MarshalIndent(doc, "", "  ")
	return string(b)
}

func buildClaudeCLICommand(st core.MCPStatus) string {
	if st.RequireToken && strings.TrimSpace(st.Token) != "" {
		return fmt.Sprintf(`claude mcp add --transport http bowerbird %s --header "Authorization: Bearer %s"`, st.EndpointURL, st.Token)
	}
	return fmt.Sprintf("claude mcp add --transport http bowerbird %s", st.EndpointURL)
}

func buildCodexTOMLSnippet(st core.MCPStatus) string {
	var b strings.Builder
	b.WriteString("[mcp_servers.bowerbird]\n")
	fmt.Fprintf(&b, "url = %q", st.EndpointURL)
	if st.RequireToken && strings.TrimSpace(st.Token) != "" {
		fmt.Fprintf(&b, "\nhttp_headers = { Authorization = %q }", "Bearer "+st.Token)
	}
	return b.String()
}
