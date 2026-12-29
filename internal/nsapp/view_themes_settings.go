package nsapp

import (
	"fmt"
	"strconv"
	"strings"

	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"
	"github.com/owocc/bowerbird/shared/icons"
	sharedtheme "github.com/owocc/bowerbird/shared/theme"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type themeColorToken struct {
	Key string
	Get func(*sharedtheme.Colors) string
	Set func(*sharedtheme.Colors, string)
}

var themeColorTokens = []themeColorToken{
	{Key: "window", Get: func(c *sharedtheme.Colors) string { return c.Window }, Set: func(c *sharedtheme.Colors, v string) { c.Window = v }},
	{Key: "background", Get: func(c *sharedtheme.Colors) string { return c.Background }, Set: func(c *sharedtheme.Colors, v string) { c.Background = v }},
	{Key: "sidebar", Get: func(c *sharedtheme.Colors) string { return c.Sidebar }, Set: func(c *sharedtheme.Colors, v string) { c.Sidebar = v }},
	{Key: "surface", Get: func(c *sharedtheme.Colors) string { return c.Surface }, Set: func(c *sharedtheme.Colors, v string) { c.Surface = v }},
	{Key: "surfaceAlt", Get: func(c *sharedtheme.Colors) string { return c.SurfaceAlt }, Set: func(c *sharedtheme.Colors, v string) { c.SurfaceAlt = v }},
	{Key: "text", Get: func(c *sharedtheme.Colors) string { return c.Text }, Set: func(c *sharedtheme.Colors, v string) { c.Text = v }},
	{Key: "textMuted", Get: func(c *sharedtheme.Colors) string { return c.TextMuted }, Set: func(c *sharedtheme.Colors, v string) { c.TextMuted = v }},
	{Key: "textFaint", Get: func(c *sharedtheme.Colors) string { return c.TextFaint }, Set: func(c *sharedtheme.Colors, v string) { c.TextFaint = v }},
	{Key: "border", Get: func(c *sharedtheme.Colors) string { return c.Border }, Set: func(c *sharedtheme.Colors, v string) { c.Border = v }},
	{Key: "hover", Get: func(c *sharedtheme.Colors) string { return c.Hover }, Set: func(c *sharedtheme.Colors, v string) { c.Hover = v }},
	{Key: "pressed", Get: func(c *sharedtheme.Colors) string { return c.Pressed }, Set: func(c *sharedtheme.Colors, v string) { c.Pressed = v }},
	{Key: "accent", Get: func(c *sharedtheme.Colors) string { return c.Accent }, Set: func(c *sharedtheme.Colors, v string) { c.Accent = v }},
	{Key: "onAccent", Get: func(c *sharedtheme.Colors) string { return c.OnAccent }, Set: func(c *sharedtheme.Colors, v string) { c.OnAccent = v }},
	{Key: "danger", Get: func(c *sharedtheme.Colors) string { return c.Danger }, Set: func(c *sharedtheme.Colors, v string) { c.Danger = v }},
	{Key: "warning", Get: func(c *sharedtheme.Colors) string { return c.Warning }, Set: func(c *sharedtheme.Colors, v string) { c.Warning = v }},
	{Key: "info", Get: func(c *sharedtheme.Colors) string { return c.Info }, Set: func(c *sharedtheme.Colors, v string) { c.Info = v }},
	{Key: "star", Get: func(c *sharedtheme.Colors) string { return c.Star }, Set: func(c *sharedtheme.Colors, v string) { c.Star = v }},
	{Key: "starStrong", Get: func(c *sharedtheme.Colors) string { return c.StarStrong }, Set: func(c *sharedtheme.Colors, v string) { c.StarStrong = v }},
	{Key: "shadow", Get: func(c *sharedtheme.Colors) string { return c.Shadow }, Set: func(c *sharedtheme.Colors, v string) { c.Shadow = v }},
	{Key: "overlay", Get: func(c *sharedtheme.Colors) string { return c.Overlay }, Set: func(c *sharedtheme.Colors, v string) { c.Overlay = v }},
	{Key: "preview", Get: func(c *sharedtheme.Colors) string { return c.Preview }, Set: func(c *sharedtheme.Colors, v string) { c.Preview = v }},
	{Key: "badge", Get: func(c *sharedtheme.Colors) string { return c.Badge }, Set: func(c *sharedtheme.Colors, v string) { c.Badge = v }},
	{Key: "onBadge", Get: func(c *sharedtheme.Colors) string { return c.OnBadge }, Set: func(c *sharedtheme.Colors, v string) { c.OnBadge = v }},
	{Key: "success", Get: func(c *sharedtheme.Colors) string { return c.Success }, Set: func(c *sharedtheme.Colors, v string) { c.Success = v }},
}

type themeSettingsState struct {
	editID       *nsgocore.Signal[string]
	draft        *nsgocore.Signal[*sharedtheme.Theme]
	dirty        *nsgocore.Signal[bool]
	statusMsg    *nsgocore.Signal[string]
	activePicker *nsgocore.Signal[string]
	editTick     *nsgocore.Signal[int]
	tokenVer     *nsgocore.Signal[int]
	editingPage  *nsgocore.Signal[bool]
}

func newThemeSettingsState(cx *nsgocore.Scope, host *Host) *themeSettingsState {
	initialID := sharedtheme.DefaultLight
	if host != nil {
		if p := host.prefs.Get(); p.LightTheme != "" {
			initialID = p.LightTheme
		}
	}
	var initialDraft *sharedtheme.Theme
	if host != nil && host.themes != nil {
		if t := host.themes.ByID[initialID]; t != nil {
			initialDraft = t.Clone()
		}
	}
	return &themeSettingsState{
		editID:       nsgocore.NewSignal(cx, initialID),
		draft:        nsgocore.NewSignalFunc(cx, initialDraft, nil),
		dirty:        nsgocore.NewSignal(cx, false),
		statusMsg:    nsgocore.NewSignal(cx, ""),
		activePicker: nsgocore.NewSignal(cx, ""),
		editTick:     nsgocore.NewSignal(cx, 0),
		tokenVer:     nsgocore.NewSignal(cx, 0),
		editingPage:  nsgocore.NewSignal(cx, false),
	}
}

func (s *themeSettingsState) selectTheme(host *Host, id string) {
	s.editID.Set(id)
	s.dirty.Set(false)
	s.activePicker.Set("")
	s.statusMsg.Set("")
	if host != nil && host.themes != nil {
		if t := host.themes.ByID[id]; t != nil {
			s.draft.Set(t.Clone())
		} else {
			s.draft.Set(nil)
		}
	}
	s.editTick.Set(s.editTick.Get() + 1)
}

func themeInfoTooltip(cx *nsgocore.Scope, testID, text string) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return ui.Tooltip{
		TestID: testID,
		Text:   text,
		Trigger: nsgocore.View{
			Style: nsgocore.Style{
				Padding:        nsgocore.Edges{Top: 3, Right: 3, Bottom: 3, Left: 3},
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
			},
			Children: []nsgocore.Node{
				icons.Node(icons.Info, 14, colors.Muted),
			},
		},
	}
}

func themeMiniSwatches(cx *nsgocore.Scope, host *Host, themeID func() string) nsgocore.Node {
	return nsgocore.Dynamic(func(_ *nsgocore.Scope) nsgocore.Node {
		if host == nil || host.themes == nil {
			return nil
		}
		_ = host.themeVer.Get()
		t := host.themes.ByID[themeID()]
		if t == nil {
			return nil
		}
		dot := func(raw string, fallback nsgocore.Color) nsgocore.Node {
			c := fallback
			if parsed, err := sharedtheme.ParseColor(raw); err == nil {
				c = parsed
			}
			return nsgocore.View{
				Style: nsgocore.Style{
					Width:        nsgocore.Pt(10),
					Height:       nsgocore.Pt(10),
					CornerRadius: 3,
					BorderWidth:  1,
					Background:   c,
					BorderColor:  settingsBorderColor(cx),
				},
			}
		}
		return nsgocore.View{
			Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 3},
			Children: []nsgocore.Node{
				dot(t.Colors.Background, nsgocore.RGB(0xFFFFFF)),
				dot(t.Colors.Sidebar, nsgocore.RGB(0xF5F5F7)),
				dot(t.Colors.Accent, nsgocore.RGB(0x0078D6)),
			},
		}
	})
}

func themeSettingRow(cx *nsgocore.Scope, label string, infoNode, control nsgocore.Node) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return nsgocore.View{
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifySpaceBetween,
			Gap:            12,
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{
					Direction:  nsgocore.Row,
					AlignItems: nsgocore.AlignCenter,
					Gap:        6,
					FlexGrow:   1,
					FlexShrink: nsgocore.Shrink(1),
					MinWidth:   nsgocore.Pt(0),
				},
				Children: []nsgocore.Node{
					appui.Text(label, 13, ui.Regular, colors.Text),
					infoNode,
				},
			},
			nsgocore.View{
				Style:    nsgocore.Style{FlexShrink: nsgocore.NoShrink},
				Children: []nsgocore.Node{control},
			},
		},
	}
}

func buildThemesSettingsCategory(
	cx *nsgocore.Scope,
	host *Host,
	ws *Workspace,
	tr *i18n.Bundle,
	state *themeSettingsState,
) ui.SettingsCategory {
	lightOpts := func() []ui.Option[string] {
		if host == nil || host.themes == nil {
			return nil
		}
		_ = host.themeVer.Get()
		return themeOptions(host.themes.OptionsFor(sharedtheme.Light))
	}
	darkOpts := func() []ui.Option[string] {
		if host == nil || host.themes == nil {
			return nil
		}
		_ = host.themeVer.Get()
		return themeOptions(host.themes.OptionsFor(sharedtheme.Dark))
	}

	if state.editingPage.Get() {
		return ui.SettingsCategory{
			ID:    "themes",
			Title: tr.T("settings.nav.themes"),
			Icon:  settingsCatIcon(icons.Palette),
			Groups: []ui.SettingsGroup{
				{
					ID: "theme-editor-page",
					Items: []ui.SettingsItem{
						{
							ID:          "theme-editor-panel",
							Title:       tr.T("settings.themes.editTheme"),
							Description: tr.T("settings.themes.editHint"),
							Keywords:    []string{"color", "edit", "customize", "accent", "material", "颜色", "编辑", "自定义"},
							Stacked:     true,
							Content: nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
								return renderThemeEditor(cx, host, ws, tr, state)
							}),
						},
					},
				},
			},
		}
	}

	return ui.SettingsCategory{
		ID:    "themes",
		Title: tr.T("settings.nav.themes"),
		Icon:  settingsCatIcon(icons.Palette),
		Groups: []ui.SettingsGroup{
			{
				ID:    "theme-selection",
				Title: tr.T("settings.themes.selection"),
				Actions: []nsgocore.Node{
					themeInfoTooltip(cx, "settings-themes-selection-info", tr.T("settings.themes.followHint")),
				},
				Items: []ui.SettingsItem{
					{
						ID:       "light-theme",
						Title:    tr.T("settings.themes.light"),
						Keywords: []string{"theme", "light", "palette", "主题", "浅色"},
						Control: nsgocore.View{
							Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
							Children: []nsgocore.Node{
								themeMiniSwatches(cx, host, func() string { return host.prefs.Get().LightTheme }),
								nsgocore.Dynamic(func(_ *nsgocore.Scope) nsgocore.Node {
									return appui.StyledSelect(cx, appui.SelectSpec[string]{
										TestID:  "settings-light-theme",
										Options: lightOpts(),
										Value:   func() string { return host.prefs.Get().LightTheme },
										OnChange: func(v string) {
											updateSettingsPrefs(host, ws, func(p *Prefs) { p.LightTheme = v })
										},
									})
								}),
							},
						},
					},
					{
						ID:       "dark-theme",
						Title:    tr.T("settings.themes.dark"),
						Keywords: []string{"theme", "dark", "palette", "主题", "深色"},
						Control: nsgocore.View{
							Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
							Children: []nsgocore.Node{
								themeMiniSwatches(cx, host, func() string { return host.prefs.Get().DarkTheme }),
								nsgocore.Dynamic(func(_ *nsgocore.Scope) nsgocore.Node {
									return appui.StyledSelect(cx, appui.SelectSpec[string]{
										TestID:  "settings-dark-theme",
										Options: darkOpts(),
										Value:   func() string { return host.prefs.Get().DarkTheme },
										OnChange: func(v string) {
											updateSettingsPrefs(host, ws, func(p *Prefs) { p.DarkTheme = v })
										},
									})
								}),
							},
						},
					},
					{
						ID:       "system-accent",
						Title:    tr.T("settings.themes.systemAccent"),
						Keywords: []string{"accent", "system", "color", "强调色", "系统主色", tr.T("settings.themes.systemAccentDescription")},
						Content: themeSettingRow(
							cx,
							tr.T("settings.themes.systemAccent"),
							themeInfoTooltip(cx, "settings-system-accent-info", tr.T("settings.themes.systemAccentDescription")),
							appSwitch(cx, host, ws, "settings-system-accent", func() bool { return host.prefs.Get().SystemAccent }, func(v bool) {
								updateSettingsPrefs(host, ws, func(p *Prefs) { p.SystemAccent = v })
							}),
						),
					},
				},
			},
			{
				ID:    "theme-files",
				Title: tr.T("settings.themes.files"),
				Items: []ui.SettingsItem{
					{
						ID:       "theme-files-actions",
						Title:    tr.T("settings.themes.files"),
						Keywords: []string{"json", "folder", "reload", "theme", "主题", "文件", "文件夹", tr.T("settings.themes.filesHint")},
						Content: settingsActionRow(
							cx,
							tr.T("settings.themes.files"),
							"",
							func() string {
								if host != nil {
									return host.ThemesDir()
								}
								return ""
							}(),
							nsgocore.View{
								Style: nsgocore.Style{
									Direction:  nsgocore.Row,
									AlignItems: nsgocore.AlignCenter,
									Gap:        6,
								},
								Children: []nsgocore.Node{
									appui.SmallButton(ui.ButtonOutline, "settings-themes-open-folder", tr.T("settings.themes.openFolder"), icons.FolderOpen, func() {
										if host != nil {
											_ = host.OpenThemesFolder()
										}
									}),
									appui.SmallButton(ui.ButtonGhost, "settings-themes-reload", tr.T("settings.themes.reload"), icons.RefreshCw, func() {
										if host != nil {
											host.ReloadThemes()
											state.selectTheme(host, state.editID.Get())
											state.statusMsg.Set(tr.T("settings.themes.reloaded"))
										}
									}),
								},
							},
						),
					},
				},
			},
			{
				ID:    "theme-editor",
				Title: tr.T("settings.themes.edit"),
				Items: []ui.SettingsItem{
					{
						ID:       "theme-editor-entry",
						Title:    tr.T("settings.themes.editTheme"),
						Keywords: []string{"color", "edit", "customize", "accent", "material", "颜色", "编辑", "自定义", tr.T("settings.themes.editHint")},
						Content: nsgocore.View{
							Style: nsgocore.Style{
								Direction:      nsgocore.Row,
								AlignItems:     nsgocore.AlignCenter,
								JustifyContent: nsgocore.JustifySpaceBetween,
								Gap:            12,
							},
							Children: []nsgocore.Node{
								nsgocore.View{
									Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 12, FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
									Children: []nsgocore.Node{
										settingsIconBox(cx, icons.Palette, settingsCategoryColor("themes"), 34, 17, 9),
										nsgocore.View{
											Style: nsgocore.Style{FlexGrow: 1, FlexShrink: nsgocore.Shrink(1), MinWidth: nsgocore.Pt(0), Gap: 2},
											Children: []nsgocore.Node{
												nsgocore.View{
													Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
													Children: []nsgocore.Node{
														appui.Text(tr.T("settings.themes.editTheme"), 13.5, ui.Medium, ui.ColorsOf(cx).Text),
														themeInfoTooltip(cx, "settings-theme-editor-info", tr.T("settings.themes.editHint")),
													},
												},
												appui.Text(tr.T("settings.themes.editHint"), 11.5, ui.Regular, ui.ColorsOf(cx).Muted),
											},
										},
									},
								},
								nsgocore.View{
									Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8, FlexShrink: nsgocore.NoShrink},
									Children: []nsgocore.Node{
										appui.OutlineButton("settings-theme-open-editor", tr.T("settings.themes.editTheme"), nil, func() {
											state.editingPage.Set(true)
										}),
										icons.Node(icons.ChevronRight, 14, ui.ColorsOf(cx).Muted),
									},
								},
							},
						},
					},
				},
			},
		},
	}
}

func renderThemeEditor(
	cx *nsgocore.Scope,
	host *Host,
	ws *Workspace,
	tr *i18n.Bundle,
	state *themeSettingsState,
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	if host != nil && host.themeVer != nil {
		_ = host.themeVer.Get()
	}
	_ = state.editTick.Get()

	var allThemes []*sharedtheme.Theme
	if host != nil && host.themes != nil {
		allThemes = host.themes.AllSorted()
	}
	opts := themeOptions(allThemes)
	draft := state.draft.Get()
	if draft == nil && len(allThemes) > 0 {
		draft = allThemes[0].Clone()
		state.editID.Set(allThemes[0].ID)
		state.draft.Set(draft)
	}
	if draft == nil {
		return appui.Text(tr.T("settings.themes.editHint"), 12, ui.Regular, colors.Muted)
	}

	isBuiltin := draft.Builtin || sharedtheme.BuiltinIDs[draft.ID]
	editable := !isBuiltin

	headerActions := []nsgocore.Node{
		appui.StyledSelect(cx, appui.SelectSpec[string]{
			TestID:  "settings-theme-edit-select",
			Options: opts,
			Value:   state.editID.Get,
			OnChange: func(v string) {
				state.selectTheme(host, v)
			},
		}),
	}
	if isBuiltin {
		headerActions = append(headerActions, appui.SmallButton(
			ui.ButtonOutline,
			"settings-theme-duplicate",
			tr.T("settings.themes.duplicate"),
			icons.Copy,
			func() {
				if host == nil {
					return
				}
				cp, err := host.DuplicateTheme(draft)
				if err != nil {
					state.statusMsg.Set(err.Error())
					return
				}
				state.selectTheme(host, cp.ID)
				state.statusMsg.Set(tr.T("settings.themes.saved"))
			},
		))
	} else {
		headerActions = append(headerActions,
			appui.Button(appui.ButtonSpec{
				TestID:   "settings-theme-revert",
				Text:     tr.T("settings.themes.revert"),
				Variant:  ui.ButtonGhost,
				Size:     ui.SizeSmall,
				Disabled: func() bool { return !state.dirty.Get() },
				OnPress: func() {
					state.selectTheme(host, state.editID.Get())
				},
			}),
			appui.Button(appui.ButtonSpec{
				TestID:  "settings-theme-save",
				Text:    tr.T("settings.themes.save"),
				Variant: ui.ButtonPrimary,
				Size:    ui.SizeSmall,
				Disabled: func() bool {
					_ = state.tokenVer.Get()
					return !state.dirty.Get() || draft.Validate() != nil
				},
				OnPress: func() {
					if host == nil {
						return
					}
					if err := host.SaveTheme(draft.Clone()); err != nil {
						state.statusMsg.Set(err.Error())
						return
					}
					state.dirty.Set(false)
					state.statusMsg.Set(tr.T("settings.themes.saved"))
					state.editTick.Set(state.editTick.Get() + 1)
				},
			}),
		)
	}

	infoTips := []nsgocore.Node{
		themeInfoTooltip(cx, "settings-theme-edit-info", tr.T("settings.themes.editHint")),
	}
	if isBuiltin {
		infoTips = append(infoTips, themeInfoTooltip(cx, "settings-theme-builtin-info", tr.T("settings.themes.builtin")))
	}
	if host != nil && host.prefs.Get().SystemAccent {
		infoTips = append(infoTips, themeInfoTooltip(cx, "settings-theme-accent-info", tr.T("settings.themes.accentOverridden")))
	}
	headerActions = append(headerActions, infoTips...)

	children := []nsgocore.Node{
		nsgocore.View{
			Style: nsgocore.Style{
				Direction:  nsgocore.Row,
				AlignItems: nsgocore.AlignCenter,
				Wrap:       nsgocore.Wrap,
				Gap:        8,
			},
			Children: headerActions,
		},
	}

	if !isBuiltin {
		children = append(children, nsgocore.Show{
			When: state.dirty.Get,
			Then: func(*nsgocore.Scope) nsgocore.Node {
				return appui.Text(tr.T("settings.themes.unsaved"), 12, ui.Medium, colors.Accent)
			},
		})
	}

	previewNode := renderThemePreviewWindow(cx, state, draft)

	swatches := make([]nsgocore.Node, 0, len(themeColorTokens)+1)
	for _, tok := range themeColorTokens {
		tok := tok
		swatches = append(swatches, renderThemeColorSwatch(
			cx, host, ws, state, tok.Key,
			tr.T("settings.themes.colors."+tok.Key),
			func() string { return tok.Get(&draft.Colors) }, editable,
			func(next string) {
				tok.Set(&draft.Colors, next)
				state.dirty.Set(true)
				state.statusMsg.Set("")
				state.tokenVer.Set(state.tokenVer.Get() + 1)
			},
		))
	}
	swatches = append(swatches, renderThemeColorSwatch(
		cx, host, ws, state, "headerTint",
		tr.T("settings.themes.material.headerTint"),
		func() string { return draft.Material.HeaderTint }, editable,
		func(next string) {
			draft.Material.HeaderTint = next
			state.dirty.Set(true)
			state.statusMsg.Set("")
			state.tokenVer.Set(state.tokenVer.Get() + 1)
		},
	))

	materialRows := []nsgocore.Node{
		renderThemeFloatRow(
			cx, host, ws, tr.T("settings.themes.material.sidebarOpacity"),
			"sidebarOpacity",
			func() float64 {
				_ = state.tokenVer.Get()
				return float64(draft.Material.SidebarOpacity)
			},
			0, 1, 0.05, editable,
			func(v float64) {
				draft.Material.SidebarOpacity = float32(v)
				state.dirty.Set(true)
				state.statusMsg.Set("")
				state.tokenVer.Set(state.tokenVer.Get() + 1)
			},
		),
		renderThemeFloatRow(
			cx, host, ws, tr.T("settings.themes.material.headerBlur"),
			"headerBlur",
			func() float64 {
				_ = state.tokenVer.Get()
				return float64(draft.Material.HeaderBlur)
			},
			0, 64, 1, editable,
			func(v float64) {
				draft.Material.HeaderBlur = float32(v)
				state.dirty.Set(true)
				state.statusMsg.Set("")
				state.tokenVer.Set(state.tokenVer.Get() + 1)
			},
		),
	}

	children = append(children,
		previewNode,
		nsgocore.View{
			Style: nsgocore.Style{Gap: 8},
			Children: []nsgocore.Node{
				appui.Text(tr.T("settings.themes.edit"), 13, ui.Semibold, colors.Text),
				settingsCard(cx, nsgocore.View{
					TestID: "settings-theme-swatch-grid",
					Style: nsgocore.Style{
						Direction: nsgocore.Row,
						Wrap:      nsgocore.Wrap,
						Gap:       8,
						Padding:   nsgocore.All(14),
					},
					Children: swatches,
				}),
			},
		},
		settingsCardRows(cx, materialRows),
	)

	return nsgocore.View{
		Style: nsgocore.Style{
			Direction: nsgocore.Column,
			Gap:       10,
		},
		Children: children,
	}
}

func renderThemePreviewWindow(
	_ *nsgocore.Scope,
	state *themeSettingsState,
	draft *sharedtheme.Theme,
) nsgocore.Node {
	return nsgocore.Dynamic(func(_ *nsgocore.Scope) nsgocore.Node {
		_ = state.tokenVer.Get()
		c := draft.Colors
		col := func(raw string, fallback nsgocore.Color) nsgocore.Color {
			if parsed, err := sharedtheme.ParseColor(raw); err == nil {
				return parsed
			}
			return fallback
		}

		winBg := col(c.Window, 0xf3f4f6ff)
		bg := col(c.Background, 0xffffffff)
		sidebarBg := col(c.Sidebar, 0xf8fafcff)
		if draft.Material.SidebarOpacity > 0 && draft.Material.SidebarOpacity < 1 {
			sidebarBg = sidebarBg.Faded(draft.Material.SidebarOpacity)
		}
		surface := col(c.Surface, 0xffffffff)
		surfaceAlt := col(c.SurfaceAlt, 0xf1f5f9ff)
		text := col(c.Text, 0x0f172aff)
		textMuted := col(c.TextMuted, 0x64748bff)
		textFaint := col(c.TextFaint, 0x94a3b8ff)
		border := col(c.Border, 0xe2e8f0ff)
		hover := col(c.Hover, 0xe2e8f0ff)
		pressed := col(c.Pressed, 0xcbd5e1ff)
		accent := col(c.Accent, 0x3b82f6ff)
		onAccent := col(c.OnAccent, 0xffffffff)
		danger := col(c.Danger, 0xef4444ff)
		warning := col(c.Warning, 0xf59e0bff)
		info := col(c.Info, 0x3b82f6ff)
		success := col(c.Success, 0x22c55eff)
		star := col(c.Star, 0xcbd5e1ff)
		starStrong := col(c.StarStrong, 0xf59e0bff)
		shadow := col(c.Shadow, 0x00000026)
		overlay := col(c.Overlay, 0x00000040)
		previewBg := col(c.Preview, 0x0f172aff)
		badge := col(c.Badge, 0x1e293bff)
		onBadge := col(c.OnBadge, 0xffffffff)
		headerTint := col(draft.Material.HeaderTint, surface)

		txt := func(s string, size nsgocore.Points, w nsgocore.FontWeight, c nsgocore.Color) nsgocore.Node {
			return appui.Text(s, size, w, func() nsgocore.Color { return c })
		}

		dot := func(bgColor nsgocore.Color) nsgocore.Node {
			return nsgocore.View{
				Style: nsgocore.Style{
					Width:        nsgocore.Pt(8),
					Height:       nsgocore.Pt(8),
					CornerRadius: 4,
					Background:   bgColor,
				},
			}
		}

		statusChip := func(bgColor nsgocore.Color, label string) nsgocore.Node {
			return nsgocore.View{
				Style: nsgocore.Style{
					Direction:    nsgocore.Row,
					AlignItems:   nsgocore.AlignCenter,
					Gap:          4,
					Padding:      nsgocore.Edges{Top: 3, Right: 7, Bottom: 3, Left: 6},
					CornerRadius: 999,
					Background:   bgColor.Faded(0.16),
					BorderWidth:  1,
					BorderColor:  bgColor.Faded(0.45),
				},
				Children: []nsgocore.Node{
					dot(bgColor),
					txt(label, 10, ui.Medium, bgColor),
				},
			}
		}

		starDot := func(fill nsgocore.Color) nsgocore.Node {
			return nsgocore.View{
				Style: nsgocore.Style{
					Width:        nsgocore.Pt(7),
					Height:       nsgocore.Pt(7),
					CornerRadius: 2,
					Background:   fill,
				},
			}
		}

		return nsgocore.View{
			TestID: "settings-theme-preview",
			Style: nsgocore.Style{
				Width:        nsgocore.Pct(100),
				AspectRatio:  16.0 / 9.0,
				Direction:    nsgocore.Column,
				Padding:      nsgocore.Edges{Top: 10, Right: 10, Bottom: 10, Left: 10},
				CornerRadius: 12,
				Background:   winBg,
				BorderWidth:  1,
				BorderColor:  border,
				ShadowColor:  shadow,
				ShadowOffset: nsgocore.Point{X: 0, Y: 4},
				ShadowRadius: 12,
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{
						FlexGrow:     1,
						Direction:    nsgocore.Row,
						CornerRadius: 8,
						Background:   bg,
						BorderWidth:  1,
						BorderColor:  border,
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							Style: nsgocore.Style{
								Width:       nsgocore.Pt(148),
								Direction:   nsgocore.Column,
								Gap:         5,
								Padding:     nsgocore.Edges{Top: 10, Right: 8, Bottom: 10, Left: 8},
								Background:  sidebarBg,
								BorderWidth: 0,
							},
							Children: []nsgocore.Node{
								nsgocore.View{
									Style: nsgocore.Style{
										Direction:      nsgocore.Row,
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifySpaceBetween,
										Padding:        nsgocore.Edges{Top: 5, Right: 7, Bottom: 5, Left: 8},
										CornerRadius:   6,
										Background:     accent,
									},
									Children: []nsgocore.Node{
										txt("All", 11, ui.Medium, onAccent),
										nsgocore.View{
											Style: nsgocore.Style{
												Padding:      nsgocore.Edges{Top: 1, Right: 5, Bottom: 1, Left: 5},
												CornerRadius: 999,
												Background:   badge,
											},
											Children: []nsgocore.Node{
												txt("24", 9, ui.Medium, onBadge),
											},
										},
									},
								},
								nsgocore.View{
									Style: nsgocore.Style{
										Padding:      nsgocore.Edges{Top: 5, Right: 8, Bottom: 5, Left: 8},
										CornerRadius: 6,
										Background:   hover,
									},
									Children: []nsgocore.Node{
										txt("Hover", 11, ui.Regular, text),
									},
								},
								nsgocore.View{
									Style: nsgocore.Style{
										Padding: nsgocore.Edges{Top: 4, Right: 8, Bottom: 4, Left: 8},
									},
									Children: []nsgocore.Node{
										txt("Folders", 11, ui.Regular, textMuted),
									},
								},
								nsgocore.View{
									Style: nsgocore.Style{
										Padding: nsgocore.Edges{Top: 6, Right: 8, Bottom: 0, Left: 8},
									},
									Children: []nsgocore.Node{
										txt("TAGS", 9, ui.Medium, textFaint),
									},
								},
							},
						},
						nsgocore.View{
							Style: nsgocore.Style{Width: nsgocore.Pt(1), Background: border},
						},
						nsgocore.View{
							Style: nsgocore.Style{
								FlexGrow:  1,
								Direction: nsgocore.Column,
							},
							Children: []nsgocore.Node{
								nsgocore.View{
									Style: nsgocore.Style{
										Direction:      nsgocore.Row,
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifySpaceBetween,
										Gap:            8,
										Padding:        nsgocore.Edges{Top: 7, Right: 10, Bottom: 7, Left: 10},
										Background:     headerTint,
									},
									Children: []nsgocore.Node{
										nsgocore.View{
											Style: nsgocore.Style{
												FlexGrow:     1,
												Padding:      nsgocore.Edges{Top: 4, Right: 8, Bottom: 4, Left: 8},
												CornerRadius: 6,
												Background:   surfaceAlt,
												BorderWidth:  1,
												BorderColor:  border,
											},
											Children: []nsgocore.Node{
												txt("Search…", 10, ui.Regular, textFaint),
											},
										},
										nsgocore.View{
											Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 6},
											Children: []nsgocore.Node{
												nsgocore.View{
													Style: nsgocore.Style{
														Padding:      nsgocore.Edges{Top: 4, Right: 8, Bottom: 4, Left: 8},
														CornerRadius: 6,
														Background:   pressed,
													},
													Children: []nsgocore.Node{
														txt("Pressed", 10, ui.Medium, text),
													},
												},
												nsgocore.View{
													Style: nsgocore.Style{
														Padding:      nsgocore.Edges{Top: 4, Right: 9, Bottom: 4, Left: 9},
														CornerRadius: 6,
														Background:   accent,
													},
													Children: []nsgocore.Node{
														txt("Accent", 10, ui.Medium, onAccent),
													},
												},
											},
										},
									},
								},
								nsgocore.View{
									Style: nsgocore.Style{Height: nsgocore.Pt(1), Background: border},
								},
								nsgocore.View{
									Style: nsgocore.Style{
										FlexGrow:  1,
										Direction: nsgocore.Row,
										Gap:       8,
										Padding:   nsgocore.Edges{Top: 10, Right: 10, Bottom: 10, Left: 10},
									},
									Children: []nsgocore.Node{
										nsgocore.View{
											Style: nsgocore.Style{
												FlexGrow:     1,
												Direction:    nsgocore.Column,
												Gap:          6,
												Padding:      nsgocore.Edges{Top: 8, Right: 8, Bottom: 8, Left: 8},
												CornerRadius: 8,
												Background:   surface,
												BorderWidth:  1,
												BorderColor:  border,
												ShadowColor:  shadow,
												ShadowOffset: nsgocore.Point{X: 0, Y: 2},
												ShadowRadius: 6,
											},
											Children: []nsgocore.Node{
												nsgocore.View{
													Style: nsgocore.Style{
														FlexGrow:       1,
														MinHeight:      nsgocore.Pt(54),
														CornerRadius:   6,
														Background:     previewBg,
														AlignItems:     nsgocore.AlignCenter,
														JustifyContent: nsgocore.JustifyCenter,
													},
													Children: []nsgocore.Node{
														nsgocore.View{
															Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 3},
															Children: []nsgocore.Node{
																starDot(starStrong),
																starDot(starStrong),
																starDot(starStrong),
																starDot(star),
																starDot(star),
															},
														},
													},
												},
												txt("Surface Card", 11, ui.Medium, text),
												txt("Muted description", 10, ui.Regular, textMuted),
												txt("Faint metadata", 9, ui.Regular, textFaint),
											},
										},
										nsgocore.View{
											Style: nsgocore.Style{
												FlexGrow:     1,
												Direction:    nsgocore.Column,
												Gap:          8,
												Padding:      nsgocore.Edges{Top: 8, Right: 8, Bottom: 8, Left: 8},
												CornerRadius: 8,
												Background:   surface,
												BorderWidth:  1,
												BorderColor:  border,
											},
											Children: []nsgocore.Node{
												nsgocore.View{
													Style: nsgocore.Style{
														Direction: nsgocore.Row,
														Wrap:      nsgocore.Wrap,
														Gap:       5,
													},
													Children: []nsgocore.Node{
														statusChip(info, "Info"),
														statusChip(success, "OK"),
														statusChip(warning, "Warn"),
														statusChip(danger, "Err"),
													},
												},
												nsgocore.View{
													Style: nsgocore.Style{
														FlexGrow:       1,
														MinHeight:      nsgocore.Pt(44),
														CornerRadius:   6,
														Background:     overlay,
														AlignItems:     nsgocore.AlignCenter,
														JustifyContent: nsgocore.JustifyCenter,
														Padding:        nsgocore.Edges{Top: 6, Right: 8, Bottom: 6, Left: 8},
													},
													Children: []nsgocore.Node{
														nsgocore.View{
															Style: nsgocore.Style{
																Padding:      nsgocore.Edges{Top: 4, Right: 8, Bottom: 4, Left: 8},
																CornerRadius: 6,
																Background:   surface,
																BorderWidth:  1,
																BorderColor:  border,
																ShadowColor:  shadow,
																ShadowOffset: nsgocore.Point{X: 0, Y: 2},
																ShadowRadius: 6,
															},
															Children: []nsgocore.Node{
																txt("Overlay", 10, ui.Medium, text),
															},
														},
													},
												},
											},
										},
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

func renderThemeColorSwatch(
	cx *nsgocore.Scope,
	host *Host,
	ws *Workspace,
	state *themeSettingsState,
	key string,
	label string,
	getValue func() string,
	editable bool,
	onUpdate func(string),
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	lastValid := nsgocore.Color(0)
	if parsed, err := sharedtheme.ParseColor(getValue()); err == nil {
		lastValid = parsed
	}
	parseCurrent := func() nsgocore.Color {
		_ = state.tokenVer.Get()
		if parsed, err := sharedtheme.ParseColor(getValue()); err == nil {
			lastValid = parsed
		}
		return lastValid
	}

	var swatchControl nsgocore.Node
	if editable {
		popStyle := overlayPopupStyle(cx, host, nil, 10)
		if host != nil && host.UIStyle() == appui.UIStyleNative {
			popStyle = nsgocore.Style{}
		}
		themeTr, themeOrigin, themeStart, themeEnd := overlayPopupMotion(cx, host, nil, nsgocore.PlaceBottom, nsgocore.AlignStart)
		popStyle.TransformOrigin = themeOrigin
		popStyle.Transition = themeTr
		swatchControl = base.Popover{
			TestID:        "theme-color-popover-" + key,
			Open:          func() bool { return state.activePicker.Get() == key },
			OnOpenChange: func(open bool, _ base.Reason) {
				if open {
					state.activePicker.Set(key)
				} else if state.activePicker.Get() == key {
					state.activePicker.Set("")
				}
			},
			PopupStyle:    popStyle,
			StartingStyle: themeStart,
			EndingStyle:   themeEnd,
			Trigger: base.Button{
				TestID: "theme-color-swatch-" + key,
				Label:  label,
				Style: nsgocore.Style{
					Width:        nsgocore.Pt(28),
					Height:       nsgocore.Pt(28),
					MinWidth:     nsgocore.Pt(28),
					MinHeight:    nsgocore.Pt(28),
					CornerRadius: 7,
					BorderWidth:  1,
					BorderColor:  colors.Border(),
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{Background: parseCurrent()}
				},
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{Gap: 8},
					Children: []nsgocore.Node{
						appui.Text(label, 12, ui.Medium, colors.Text),
						ui.ColorPicker{
							TestID: "theme-color-picker-" + key,
							Value:  parseCurrent,
							OnChange: func(_ nsgocore.Color, formatted string) {
								onUpdate(formatted)
							},
						},
						appui.Input(appui.InputSpec{
							TestID:    "theme-color-input-" + key,
							FullWidth: true,
							Value: func() string {
								_ = state.tokenVer.Get()
								return getValue()
							},
							OnChange: func(next string) {
								onUpdate(strings.TrimSpace(next))
							},
						}),
					},
				},
			},
		}
	} else {
		swatchControl = nsgocore.View{
			TestID: "theme-color-swatch-" + key,
			Style: nsgocore.Style{
				Width:        nsgocore.Pt(28),
				Height:       nsgocore.Pt(28),
				CornerRadius: 7,
				Background:   parseCurrent(),
				BorderWidth:  1,
				BorderColor:  colors.Border(),
			},
		}
	}

	return ui.Tooltip{
		TestID: "theme-color-tooltip-" + key,
		TextFunc: func() string {
			_ = state.tokenVer.Get()
			return label + " · " + getValue()
		},
		Trigger: swatchControl,
	}
}

func renderThemeFloatRow(
	cx *nsgocore.Scope,
	host *Host,
	ws *Workspace,
	label string,
	key string,
	getValue func() float64,
	minVal float64,
	maxVal float64,
	step float64,
	editable bool,
	onUpdate func(float64),
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	formatFloat := func(v float64) string {
		if step >= 1 {
			return fmt.Sprintf("%.0f", v)
		}
		return strconv.FormatFloat(v, 'f', 2, 64)
	}

	uiStyle := func() appui.UIStyle {
		if host != nil {
			return host.UIStyle()
		}
		if ws != nil {
			return ws.UIStyle()
		}
		return appui.UIStyleDefault
	}
	motionMode := func() appui.MotionMode {
		if host != nil {
			return host.MotionMode()
		}
		if ws != nil {
			return ws.MotionMode()
		}
		return appui.MotionDefault
	}

	var rightNode nsgocore.Node
	if editable {
		hideLabel := false
		rightNode = nsgocore.View{
			Style: nsgocore.Style{
				Direction:  nsgocore.Row,
				AlignItems: nsgocore.AlignCenter,
				Gap:        8,
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{Width: nsgocore.Pt(160)},
					Children: []nsgocore.Node{
						appui.Slider(appui.SliderSpec{
							TestID:        "theme-material-slider-" + key,
							Label:         label,
							ShowLabel:     &hideLabel,
							Min:           minVal,
							Max:           maxVal,
							Step:          step,
							Value:         getValue,
							OnChange:      onUpdate,
							SnapOnRelease: true,
							UIStyle:       uiStyle,
							MotionMode:    motionMode,
							ShowValue:     true,
							FormatValue:   formatFloat,
						}),
					},
				},
				nsgocore.Show{
					When: func() bool { return uiStyle() == appui.UIStyleNative },
					Then: func(_ *nsgocore.Scope) nsgocore.Node {
						return nsgocore.Dynamic(func(_ *nsgocore.Scope) nsgocore.Node {
							return appui.Text(formatFloat(getValue()), 12, ui.Regular, colors.Muted)
						})
					},
				},
			},
		}
	} else {
		rightNode = appui.Text(formatFloat(getValue()), 12, ui.Regular, colors.Muted)
	}

	return nsgocore.View{
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifySpaceBetween,
			Gap:            12,
			MinHeight:      nsgocore.Pt(46),
			Padding:        nsgocore.Symmetric(10, settingsRowPadX),
		},
		Children: []nsgocore.Node{
			appui.Text(label, 13.5, ui.Medium, colors.Text),
			rightNode,
		},
	}
}
