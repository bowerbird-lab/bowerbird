package nsapp

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/owocc/bowerbird/shared/icons"
)

type mcpAgentSpec struct {
	ID            string
	Name          string
	NameKey       string
	DescKey       string
	Icon          func() *nsgocore.SVG
	SkillTargetID string
}

var mcpCodingAgents = []mcpAgentSpec{
	{ID: "claude-code", Name: "Claude Code", DescKey: "settings.mcp.agentDescClaude", Icon: icons.Sparkles, SkillTargetID: "claude"},
	{ID: "codex", Name: "Codex", DescKey: "settings.mcp.agentDescCodex", Icon: icons.Terminal, SkillTargetID: "agents"},
	{ID: "cursor", Name: "Cursor", DescKey: "settings.mcp.agentDescCursor", Icon: icons.Layers, SkillTargetID: "cursor"},
	{ID: "opencode", Name: "OpenCode", DescKey: "settings.mcp.agentDescOpenCode", Icon: icons.Terminal, SkillTargetID: "agents"},
	{ID: "antigravity", Name: "Antigravity", DescKey: "settings.mcp.agentDescAntigravity", Icon: icons.Sparkles, SkillTargetID: "gemini"},
	{ID: "vscode", Name: "VS Code / Copilot", DescKey: "settings.mcp.agentDescVSCode", Icon: icons.Monitor},
	{ID: "other", NameKey: "settings.mcp.otherAgents", DescKey: "settings.mcp.agentDescOther", Icon: icons.PuzzlePiece},
}

type mcpSettingsState struct {
	revSig        *nsgocore.Signal[int]
	statusMsgSig  *nsgocore.Signal[string]
	selectedAgent *nsgocore.Signal[string]
	snippetMode   *nsgocore.Signal[string]
	copiedKey     *nsgocore.Signal[string]
	copyTimer     *time.Timer
}

func newMCPSettingsState(cx *nsgocore.Scope) *mcpSettingsState {
	st := &mcpSettingsState{
		revSig:        nsgocore.NewSignal(cx, 1),
		statusMsgSig:  nsgocore.NewSignal(cx, ""),
		selectedAgent: nsgocore.NewSignal(cx, ""),
		snippetMode:   nsgocore.NewSignal(cx, "http"),
		copiedKey:     nsgocore.NewSignal(cx, ""),
	}
	cx.Cleanup(func() {
		if st.copyTimer != nil {
			st.copyTimer.Stop()
			st.copyTimer = nil
		}
	})
	return st
}

func (s *mcpSettingsState) bump() {
	s.revSig.Set(s.revSig.Get() + 1)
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
	colors := ui.ColorsOf(cx)
	children := make([]nsgocore.Node, 0, len(rows)*2)
	for i, row := range rows {
		if i > 0 {
			children = append(children, nsgocore.View{
				Style: nsgocore.Style{
					Height:     nsgocore.Pt(1),
					Background: colors.Border(),
				},
			})
		}
		children = append(children, row)
	}
	return nsgocore.View{
		Style: nsgocore.Style{
			CornerRadius: 10,
			BorderWidth:  1,
		},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Background:  colors.Inset(),
				BorderColor: colors.Border(),
			}
		},
		Children: children,
	}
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
			ui.Text(tr.T("settings.mcp.localAddress"), 13, ui.Medium, colors.Text),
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

func renderMCPCodeSnippetRow(cx *nsgocore.Scope, host *Host, tr *i18n.Bundle, state *mcpSettingsState, key, label, snippet string) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return nsgocore.View{
		TestID: "settings-mcp-snippet-" + key,
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignStart,
			JustifyContent: nsgocore.JustifySpaceBetween,
			Padding:        nsgocore.Symmetric(12, 12),
			Gap:            12,
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{FlexGrow: 1, FlexShrink: nsgocore.Shrink(1)},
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
			renderMCPCopyIconButton(cx, host, tr, state, key, label, snippet),
		},
	}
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
					ui.Text(displayText, 13, ui.Regular, colors.Text),
				},
			},
			renderMCPCopyIconButton(cx, host, tr, state, key, tr.T("settings.mcp.copied"), rawPrompt),
		},
	}
}

func renderMCPSettingsCategory(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle, state *mcpSettingsState) ui.SettingsCategory {
	svc := host.svc

	if agentID := state.selectedAgent.Get(); agentID != "" {
		if agent, ok := findMCPAgent(agentID); ok {
			return renderMCPAgentSubpageCategory(cx, host, tr, state, svc, agent)
		}
	}

	return ui.SettingsCategory{
		ID:    "mcp",
		Title: tr.T("settings.nav.mcp"),
		Icon:  icons.PuzzlePiece,
		Groups: []ui.SettingsGroup{
			{
				ID:    "mcp-quick-connect",
				Title: tr.T("settings.mcp.connectGroup"),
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
							var snippet, hint, copyKey string
							switch mode {
							case "stdio":
								snippet = buildMCPStdioConfigJSON(st)
								hint = tr.T("settings.mcp.snippetStdioHint")
								copyKey = "main-stdio"
							default:
								snippet = buildMCPHTTPConfigJSON(st)
								hint = tr.T("settings.mcp.snippetFullHint")
								copyKey = "main-http"
							}

							statusBadge := appui.Badge(tr.Tf("settings.mcp.statusRunning", map[string]any{"port": st.Port}), ui.BadgeAccent)
							if !st.Enabled {
								statusBadge = appui.Badge(tr.T("settings.mcp.statusStopped"), ui.BadgeNeutral)
							}

							return nsgocore.View{
								Style: nsgocore.Style{Gap: 10},
								Children: []nsgocore.Node{
									nsgocore.View{
										Style: nsgocore.Style{
											Direction:      nsgocore.Row,
											AlignItems:     nsgocore.AlignCenter,
											JustifyContent: nsgocore.JustifySpaceBetween,
											Gap:            8,
										},
										Children: []nsgocore.Node{
											statusBadge,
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
									},
									renderMCPInsetCard(cx, []nsgocore.Node{
										renderMCPLocalAddressRow(cx, host, tr, state, "main", st.EndpointURL),
										renderMCPCodeSnippetRow(cx, host, tr, state, copyKey, tr.T("settings.mcp.copyJson"), snippet),
									}),
									ui.Text(hint, 12, ui.Regular, colors.Muted),
								},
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
						Keywords: []string{"claude", "codex", "cursor", "opencode", "antigravity", "gemini", "vscode", "copilot", "agent", "mcp"},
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
								rightChildren = append(rightChildren, ui.Icon(icons.ChevronRight, 14, colors.Muted))

								rows = append(rows, nsgocore.View{
									TestID: "settings-mcp-agent-" + a.ID,
									Role:   nsgocore.RoleButton,
									Label:  agentDisplayName(a, tr),
									OnPress: func(nsgocore.PressEvent) {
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
														AlignItems:     nsgocore.AlignCenter,
														JustifyContent: nsgocore.JustifyCenter,
													},
													StyleFunc: func() nsgocore.Style {
														return nsgocore.Style{Background: colors.Surface()}
													},
													Children: []nsgocore.Node{
														ui.Icon(a.Icon, 15, colors.Text),
													},
												},
												nsgocore.View{
													Style: nsgocore.Style{FlexGrow: 1},
													Children: []nsgocore.Node{
														ui.Text(agentDisplayName(a, tr), 13, ui.Medium, colors.Text),
														ui.Text(tr.T(a.DescKey), 11, ui.Regular, colors.Muted),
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
						Keywords:    []string{"mcp", "ai", "agent", "claude", "cursor", "codex", "skill"},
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
						ID:          "mcp-allow-write",
						Title:       tr.T("settings.mcp.allowWrite"),
						Description: tr.T("settings.mcp.allowWriteDesc"),
						Keywords:    []string{"mcp", "write", "readonly", "organize", "tag", "folder", "写入", "整理", "只读"},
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
							return nsgocore.View{
								Style: nsgocore.Style{Gap: 8},
								Children: []nsgocore.Node{
									nsgocore.Text{
										Content: st.SkillPath,
										Style:   nsgocore.Style{FontSize: 11, FontFamily: ui.Mono},
										StyleFunc: func() nsgocore.Style {
											return nsgocore.Style{Color: colors.Muted()}
										},
									},
									nsgocore.View{
										Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 8},
										Children: []nsgocore.Node{
											appui.OutlineButton("settings-mcp-copy-skill", tr.T("settings.mcp.copySkill"), icons.Copy, func() {
												state.copyWithFeedback(host, tr, "skill-md", svc.GetBundledSkillMarkdown())
											}),
											appui.OutlineButton("settings-mcp-open-skill", tr.T("settings.mcp.openSkillFolder"), icons.FolderOpen, func() {
												_ = svc.OpenSkillsFolder()
											}),
										},
									},
								},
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
											ui.Text(t.Name, 13, ui.Medium, colors.Text),
											ui.Text(t.Path, 11, ui.Regular, colors.Muted),
										},
									},
								}
								if t.Installed {
									rowChildren = append(rowChildren, appui.Badge(tr.T("settings.mcp.installed"), ui.BadgeAccent))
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
								renderMCPCodeSnippetRow(cx, host, tr, state, "agent-claude-cli", tr.T("settings.mcp.cliCommand"), buildClaudeCLICommand(st)),
								renderMCPCodeSnippetRow(cx, host, tr, state, "agent-claude-json", tr.T("settings.mcp.copyJson"), buildMCPHTTPConfigJSON(st)),
							)
							hint = tr.T("settings.mcp.snippetClaudeHint")
						case "codex":
							rows = append(rows,
								renderMCPCodeSnippetRow(cx, host, tr, state, "agent-codex-toml", tr.T("settings.mcp.copyJson"), buildCodexTOMLSnippet(st)),
								renderMCPCodeSnippetRow(cx, host, tr, state, "agent-codex-json", tr.T("settings.mcp.copyJson"), buildMCPHTTPConfigJSON(st)),
							)
							hint = tr.T("settings.mcp.snippetCodexHint")
						case "opencode":
							rows = append(rows,
								renderMCPCodeSnippetRow(cx, host, tr, state, "agent-opencode-json", tr.T("settings.mcp.copyJson"), buildOpenCodeConfigJSON(st)),
							)
							hint = tr.T("settings.mcp.snippetOpenCodeHint")
						case "vscode":
							rows = append(rows,
								renderMCPCodeSnippetRow(cx, host, tr, state, "agent-vscode-json", tr.T("settings.mcp.copyJson"), buildVSCodeConfigJSON(st)),
							)
							hint = tr.T("settings.mcp.snippetVSCodeHint")
						default:
							rows = append(rows,
								renderMCPCodeSnippetRow(cx, host, tr, state, "agent-"+agent.ID+"-http", tr.T("settings.mcp.copyHttpConfig"), buildMCPHTTPConfigJSON(st)),
							)
							hint = tr.T("settings.mcp.snippetFullHint")
						}

						children := []nsgocore.Node{
							renderMCPInsetCard(cx, rows),
							ui.Text(hint, 12, ui.Regular, colors.Muted),
						}

						if agent.ID == "other" || agent.ID == "cursor" || agent.ID == "antigravity" {
							children = append(children,
								renderMCPInsetCard(cx, []nsgocore.Node{
									renderMCPCodeSnippetRow(cx, host, tr, state, "agent-"+agent.ID+"-stdio", tr.T("settings.mcp.copyStdioConfig"), buildMCPStdioConfigJSON(st)),
								}),
								ui.Text(tr.T("settings.mcp.snippetStdioHint"), 12, ui.Regular, colors.Muted),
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
									ui.Text(target.Name, 13, ui.Medium, colors.Text),
									ui.Text(target.Path, 11, ui.Regular, colors.Muted),
								},
							},
						}
						if target.Installed {
							rowChildren = append(rowChildren, appui.Badge(tr.T("settings.mcp.installed"), ui.BadgeAccent))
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
					})
				}),
			},
		},
	})

	return ui.SettingsCategory{
		ID:     "mcp",
		Title:  tr.T("settings.nav.mcp"),
		Icon:   icons.PuzzlePiece,
		Groups: groups,
	}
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

func buildVSCodeConfigJSON(st core.MCPStatus) string {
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
		Servers map[string]mcpHTTPServerEntry `json:"servers"`
	}{
		Servers: map[string]mcpHTTPServerEntry{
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
