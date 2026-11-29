package nsapp

import (
	"fmt"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	sharedtheme "github.com/owocc/bowerbird/shared/theme"
	"github.com/owocc/bowerbird/shared/uikit"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// SetupView renders the first-run / no-library welcome screen allowing creation
// or opening of a Bowerbird library.
func SetupView(host *Host, ws *Workspace) func(cx *nsgocore.Scope) nsgocore.Node {
	return func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		host.ApplyThemeToScope(cx)
		cx.Effect(func() { host.ApplyThemeToScope(cx) })

		return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
			if host != nil && host.langVer != nil {
				_ = host.langVer.Get()
			}
			colors := ui.ColorsOf(cx)
			tr := host.Translator()
			recent := ws.recentLibs.Get()
			recentNodes := make([]nsgocore.Node, 0, len(recent))
			for _, ref := range recent {
				r := ref
				label := r.Name
				if label == "" {
					label = r.Path
				}
				recentNodes = append(recentNodes, ui.Button{
					Text:    label,
					Icon:    lucide.Clock,
					Variant: ui.ButtonGhost,
					Style:   nsgocore.Style{Width: nsgocore.Pct(100), JustifyContent: nsgocore.JustifyStart},
					OnPress: func() {
						if _, err := ws.svc.OpenLibrary(r.Path); err != nil {
							ws.Toast(ui.ToastError, err.Error())
							return
						}
						ws.RefreshAll()
					},
				})
			}

			cardChildren := []nsgocore.Node{
				ui.Text("Bowerbird", 22, ui.Bold, colors.Text),
				ui.Text(tr.T("setup.title"), 15, ui.Semibold, colors.Text),
				ui.Text(tr.T("setup.subtitle"), 13, ui.Regular, colors.Muted),
				nsgocore.View{
					Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 10, Margin: nsgocore.Edges{Top: 8}},
					Children: []nsgocore.Node{
						ui.Button{
							TestID:  "setup-create-btn",
							Text:    tr.T("setup.createTitle"),
							Icon:    lucide.Plus,
							Variant: ui.ButtonPrimary,
							OnPress: func() { ws.createLibOpen.Set(true) },
						},
						ui.Button{
							TestID:  "setup-open-btn",
							Text:    tr.T("setup.openTitle"),
							Icon:    lucide.FolderOpen,
							Variant: ui.ButtonOutline,
							OnPress: func() {
								cx.PickDirectories(nsgocore.PickDirectoriesOptions{Title: tr.T("setup.openTitle")}, func(dirs []nsgocore.Directory, err error) {
									if err != nil || len(dirs) == 0 || dirs[0].Path == "" {
										return
									}
									if _, openErr := ws.svc.OpenLibrary(dirs[0].Path); openErr != nil {
										ws.Toast(ui.ToastError, openErr.Error())
										return
									}
									ws.RefreshAll()
								})
							},
						},
					},
				},
			}
			if len(recentNodes) > 0 {
				cardChildren = append(cardChildren,
					uikit.SectionHeader(cx, tr.T("setup.recent.title"), nil),
					nsgocore.View{Style: nsgocore.Style{Gap: 4}, Children: recentNodes},
				)
			}

			return nsgocore.View{
				TestID: "setup-view",
				Style: nsgocore.Style{
					FlexGrow:       1,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
					Padding:        nsgocore.All(24),
				},
				StyleFunc: ui.Filled(colors.Background),
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{
							Width:        nsgocore.Pt(460),
							MaxWidth:     nsgocore.Pct(100),
							Padding:      nsgocore.All(28),
							CornerRadius: 16,
							BorderWidth:  1,
							Gap:          12,
						},
						StyleFunc: func() nsgocore.Style {
							return nsgocore.Style{Background: colors.Surface(), BorderColor: colors.Border()}
						},
						Children: cardChildren,
					},
				},
			}
		})
	}
}

func updateSettingsPrefs(host *Host, ws *Workspace, fn func(*Prefs)) {
	if ws != nil && ws.bound && ws.prefs != nil {
		ws.SavePrefs(fn)
		return
	}
	if host != nil {
		host.UpdatePrefs(fn)
	}
}

// SettingsView builds the multi-category Settings window using ui.Settings and
// includes an interactive keyboard shortcut recorder dialog.
func SettingsView(host *Host, ws *Workspace) func(cx *nsgocore.Scope) nsgocore.Node {
	return func(cx *nsgocore.Scope) nsgocore.Node {
		host.BindScope(cx)
		host.ApplyThemeToScope(cx)
		cx.Effect(func() { host.ApplyThemeToScope(cx) })

		svc := host.svc
		categorySig := nsgocore.NewSignal(cx, "appearance")
		querySig := nsgocore.NewSignal(cx, "")

		themeModeSig := nsgocore.NewSignal(cx, defaultIfEmpty(svc.GetTheme(), core.ThemeSystem))
		langSig := nsgocore.NewSignal(cx, defaultIfEmpty(svc.GetLanguage(), "system"))
		importModeSig := nsgocore.NewSignal(cx, defaultIfEmpty(svc.GetImportMode(), core.ImportModeCopy))
		vibrancySig := nsgocore.NewSignal(cx, svc.GetVibrancyEnabled())
		lightweightSig := nsgocore.NewSignal(cx, svc.GetLightweightModeEnabled())
		pluginsSig := nsgocore.NewSignalFunc[[]core.InstalledPlugin](cx, nil, nil)
		if list, err := svc.ListInstalledPlugins(); err == nil {
			pluginsSig.Set(list)
		}

		initialShortcuts := core.DefaultShortcutSettings()
		if svc != nil {
			initialShortcuts = svc.GetShortcutSettings()
		}
		shortcutsSig := nsgocore.NewSignalFunc(cx, initialShortcuts, nil)
		editShortcutID := nsgocore.NewSignal(cx, "")
		draftAccel := nsgocore.NewSignal(cx, "")
		conflictID := nsgocore.NewSignal(cx, "")
		captureRef := &nsgocore.Ref{}

		cx.Effect(func() {
			if editShortcutID.Get() != "" {
				captureRef.Focus()
			}
		})

		unsub := host.Subscribe(func(name string, _ any) {
			if name == core.ShortcutsChangedEvent && svc != nil {
				shortcutsSig.Set(svc.GetShortcutSettings())
			}
		})
		cx.Cleanup(unsub)

		lightOpts := themeOptions(host.themes.OptionsFor(sharedtheme.Light))
		darkOpts := themeOptions(host.themes.OptionsFor(sharedtheme.Dark))

		return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
			if host != nil && host.langVer != nil {
				_ = host.langVer.Get()
			}
			tr := host.Translator()
			colors := ui.ColorsOf(cx)

			shortcutGroups := buildShortcutSettingsGroups(tr, svc, shortcutsSig, editShortcutID, draftAccel, conflictID)

			appearanceItems := []ui.SettingsItem{
				{
					ID:    "theme-mode",
					Title: tr.T("settings.appearance.themeTitle"),
					Control: ui.Select[string]{
						TestID: "settings-theme-mode",
						Value:  themeModeSig.Get,
						Options: []ui.Option[string]{
							{Value: core.ThemeSystem, Label: tr.T("settings.themeSystem")},
							{Value: core.ThemeLight, Label: tr.T("settings.themeLight")},
							{Value: core.ThemeDark, Label: tr.T("settings.themeDark")},
						},
						OnChange: func(v string) {
							themeModeSig.Set(v)
							_ = svc.SetTheme(v)
						},
					},
				},
				{
					ID:    "light-theme",
					Title: tr.T("settings.themes.light"),
					Control: ui.Select[string]{
						TestID:  "settings-light-theme",
						Options: lightOpts,
						Value:   func() string { return host.prefs.Get().LightTheme },
						OnChange: func(v string) {
							updateSettingsPrefs(host, ws, func(p *Prefs) { p.LightTheme = v })
						},
					},
				},
				{
					ID:    "dark-theme",
					Title: tr.T("settings.themes.dark"),
					Control: ui.Select[string]{
						TestID:  "settings-dark-theme",
						Options: darkOpts,
						Value:   func() string { return host.prefs.Get().DarkTheme },
						OnChange: func(v string) {
							updateSettingsPrefs(host, ws, func(p *Prefs) { p.DarkTheme = v })
						},
					},
				},
				{
					ID:    "system-accent",
					Title: tr.T("settings.themes.systemAccent"),
					Control: ui.Switch{
						TestID:  "settings-system-accent",
						Checked: func() bool { return host.prefs.Get().SystemAccent },
						OnChange: func(v bool) {
							updateSettingsPrefs(host, ws, func(p *Prefs) { p.SystemAccent = v })
						},
					},
				},
				{
					ID:    "vibrancy",
					Title: tr.T("settings.vibrancy.enable"),
					Control: ui.Switch{
						TestID:  "settings-vibrancy",
						Checked: vibrancySig.Get,
						OnChange: func(v bool) {
							vibrancySig.Set(v)
							_ = svc.SetVibrancyEnabled(v)
						},
					},
				},
			}
			if isMacOS(cx) {
				appearanceItems = append(appearanceItems, ui.SettingsItem{
					ID:          "liquid-glass",
					Title:       tr.T("settings.liquidGlass.enable"),
					Description: tr.T("settings.liquidGlass.description"),
					Keywords:    []string{"liquid", "glass", "macos", "tahoe", "26", "液态玻璃"},
					Control: ui.Switch{
						TestID:  "settings-liquid-glass",
						Checked: func() bool { return host.prefs.Get().LiquidGlass },
						OnChange: func(v bool) {
							updateSettingsPrefs(host, ws, func(p *Prefs) { p.LiquidGlass = v })
						},
					},
				})
			}
			appearanceItems = append(appearanceItems,
				ui.SettingsItem{
					ID:    "inset-ui",
					Title: tr.T("settings.experimental.insetUI"),
					Control: ui.Switch{
						TestID:  "settings-inset-ui",
						Checked: func() bool { return host.prefs.Get().ExperimentalInsetUI },
						OnChange: func(v bool) {
							updateSettingsPrefs(host, ws, func(p *Prefs) { p.ExperimentalInsetUI = v })
						},
					},
				},
				ui.SettingsItem{
					ID:    "variant-display",
					Title: tr.T("settings.appearance.variantDisplay"),
					Control: ui.Select[string]{
						TestID: "settings-variant-display",
						Value:  func() string { return host.prefs.Get().VariantDisplayMode },
						Options: []ui.Option[string]{
							{Value: "stacked", Label: tr.T("settings.appearance.variantStacked")},
							{Value: "flat", Label: tr.T("settings.appearance.variantFlat")},
						},
						OnChange: func(v string) {
							updateSettingsPrefs(host, ws, func(p *Prefs) { p.VariantDisplayMode = v })
						},
					},
				},
				ui.SettingsItem{
					ID:    "language",
					Title: tr.T("settings.language.title"),
					Control: ui.Select[string]{
						TestID: "settings-language",
						Value:  langSig.Get,
						Options: []ui.Option[string]{
							{Value: "system", Label: tr.T("settings.languageSystem")},
							{Value: "en", Label: tr.T("settings.language.en")},
							{Value: "zh-CN", Label: tr.T("settings.language.zh")},
						},
						OnChange: func(v string) {
							langSig.Set(v)
							_ = svc.SetLanguage(v)
						},
					},
				},
			)

			categories := []ui.SettingsCategory{
				{
					ID:    "appearance",
					Title: tr.T("settings.nav.appearance"),
					Icon:  lucide.Palette,
					Groups: []ui.SettingsGroup{
						{
							ID:    "theme",
							Title: tr.T("settings.appearance.title"),
							Items: appearanceItems,
						},
					},
				},
				{
					ID:    "general",
					Title: tr.T("settings.nav.general"),
					Icon:  lucide.HardDrive,
					Groups: []ui.SettingsGroup{
						{
							ID:    "general-group",
							Title: tr.T("settings.general"),
							Items: []ui.SettingsItem{
								{
									ID:    "import-mode",
									Title: tr.T("settings.importMode.title"),
									Control: ui.Select[string]{
										TestID: "settings-import-mode",
										Value:  importModeSig.Get,
										Options: []ui.Option[string]{
											{Value: core.ImportModeCopy, Label: tr.T("settings.importMode.copy")},
											{Value: core.ImportModeMove, Label: tr.T("settings.importMode.move")},
										},
										OnChange: func(v string) {
											importModeSig.Set(v)
											_ = svc.SetImportMode(v)
										},
									},
								},
								{
									ID:    "show-names",
									Title: tr.T("contextMenu.showName"),
									Control: ui.Switch{
										TestID:  "settings-show-names",
										Checked: func() bool { return host.prefs.Get().ShowNames },
										OnChange: func(v bool) {
											updateSettingsPrefs(host, ws, func(p *Prefs) { p.ShowNames = v })
										},
									},
								},
								{
									ID:    "include-subfolders",
									Title: tr.T("workspace.includeSubfolders"),
									Control: ui.Switch{
										TestID:  "settings-include-subfolders",
										Checked: func() bool { return host.prefs.Get().IncludeSubs },
										OnChange: func(v bool) {
											updateSettingsPrefs(host, ws, func(p *Prefs) { p.IncludeSubs = v })
										},
									},
								},
								{
									ID:    "record-import-url",
									Title: tr.T("settings.recordURL.title"),
									Control: ui.Switch{
										TestID:  "settings-record-url",
										Checked: func() bool { return host.prefs.Get().RecordImportURL },
										OnChange: func(v bool) {
											updateSettingsPrefs(host, ws, func(p *Prefs) { p.RecordImportURL = v })
										},
									},
								},
								{
									ID:    "lightweight-mode",
									Title: tr.T("settings.lightweight.enable"),
									Control: ui.Switch{
										TestID:  "settings-lightweight-mode",
										Checked: lightweightSig.Get,
										OnChange: func(v bool) {
											lightweightSig.Set(v)
											_ = svc.SetLightweightModeEnabled(v)
										},
									},
								},
							},
						},
					},
				},
				{
					ID:    "performance",
					Title: tr.T("settings.performance"),
					Icon:  lucide.Gauge,
					Groups: []ui.SettingsGroup{
						{
							ID:    "perf-preset",
							Title: tr.T("settings.perfProfile.title"),
							Items: []ui.SettingsItem{
								{
									ID:          "perf-profile",
									Title:       tr.T("settings.perfProfile.title"),
									Description: tr.T("settings.perfProfile.description"),
									Keywords:    []string{"performance", "memory", "cache", "preset", "性能", "内存", "缓存"},
									Control: ui.Select[string]{
										TestID: "settings-perf-profile",
										Value:  func() string { return detectPerfProfile(host.prefs.Get()) },
										Options: []ui.Option[string]{
											{Value: "low-memory", Label: tr.T("settings.perfProfile.lowMemory")},
											{Value: "balanced", Label: tr.T("settings.perfProfile.balanced")},
											{Value: "high-performance", Label: tr.T("settings.perfProfile.highPerformance")},
											{Value: "custom", Label: tr.T("settings.perfProfile.custom")},
										},
										OnChange: func(v string) {
											if v == "custom" {
												return
											}
											updateSettingsPrefs(host, ws, func(p *Prefs) { applyPerfPreset(p, v) })
										},
									},
								},
								{
									ID:          "perf-transitions",
									Title:       tr.T("settings.perfTransitions.title"),
									Description: tr.T("settings.perfTransitions.description"),
									Keywords:    []string{"animation", "transition", "smooth", "动画", "过渡"},
									Control: ui.Switch{
										TestID:  "settings-perf-transitions",
										Checked: func() bool { return host.prefs.Get().EnableTransitions },
										OnChange: func(v bool) {
											updateSettingsPrefs(host, ws, func(p *Prefs) {
												p.EnableTransitions = v
												p.PerfProfile = detectPerfProfile(*p)
											})
										},
									},
								},
							},
						},
						{
							ID:    "perf-advanced",
							Title: tr.T("settings.perfAdvanced"),
							Items: []ui.SettingsItem{
								{
									ID:          "perf-release-pixels",
									Title:       tr.T("settings.perfReleasePixels.title"),
									Description: tr.T("settings.perfReleasePixels.description"),
									Control: ui.Switch{
										TestID:  "settings-perf-release-pixels",
										Checked: func() bool { return host.prefs.Get().PerfReleasePixels },
										OnChange: func(v bool) {
											updateSettingsPrefs(host, ws, func(p *Prefs) {
												p.PerfReleasePixels = v
												p.PerfProfile = detectPerfProfile(*p)
											})
										},
									},
								},
								{
									ID:          "perf-idle-cache-trim",
									Title:       tr.T("settings.perfIdleCacheTrim.title"),
									Description: tr.T("settings.perfIdleCacheTrim.description"),
									Control: ui.Switch{
										TestID:  "settings-perf-idle-cache-trim",
										Checked: func() bool { return host.prefs.Get().PerfIdleCacheTrim },
										OnChange: func(v bool) {
											updateSettingsPrefs(host, ws, func(p *Prefs) {
												p.PerfIdleCacheTrim = v
												p.PerfProfile = detectPerfProfile(*p)
											})
										},
									},
								},
								{
									ID:          "perf-idle-thumb-keep",
									Title:       tr.T("settings.perfIdleThumbKeep.title"),
									Description: tr.T("settings.perfIdleThumbKeep.description"),
									Control: ui.Select[int]{
										TestID: "settings-perf-idle-thumb-keep",
										Value:  func() int { return host.prefs.Get().PerfIdleThumbKeep },
										Options: []ui.Option[int]{
											{Value: 32, Label: "32"},
											{Value: 64, Label: "64"},
											{Value: 128, Label: "128"},
											{Value: 240, Label: "240"},
										},
										OnChange: func(v int) {
											updateSettingsPrefs(host, ws, func(p *Prefs) {
												p.PerfIdleThumbKeep = v
												p.PerfProfile = detectPerfProfile(*p)
											})
										},
									},
								},
								{
									ID:          "perf-thumb-cache-mb",
									Title:       tr.T("settings.perfThumbCacheLimit.title"),
									Description: tr.T("settings.perfThumbCacheLimit.description"),
									Control: ui.Select[int]{
										TestID: "settings-perf-thumb-cache-mb",
										Value:  func() int { return host.prefs.Get().PerfThumbCacheMB },
										Options: []ui.Option[int]{
											{Value: 64, Label: "64 MB"},
											{Value: 128, Label: "128 MB"},
											{Value: 256, Label: "256 MB"},
											{Value: 512, Label: "512 MB"},
										},
										OnChange: func(v int) {
											updateSettingsPrefs(host, ws, func(p *Prefs) {
												p.PerfThumbCacheMB = v
												p.PerfProfile = detectPerfProfile(*p)
											})
										},
									},
								},
								{
									ID:          "perf-memory-reclaim",
									Title:       tr.T("settings.perfMemoryReclaim.title"),
									Description: tr.T("settings.perfMemoryReclaim.description"),
									Control: ui.Switch{
										TestID:  "settings-perf-memory-reclaim",
										Checked: func() bool { return host.prefs.Get().PerfMemoryReclaim },
										OnChange: func(v bool) {
											updateSettingsPrefs(host, ws, func(p *Prefs) {
												p.PerfMemoryReclaim = v
												p.PerfProfile = detectPerfProfile(*p)
											})
										},
									},
								},
								{
									ID:          "perf-memory-limit-mb",
									Title:       tr.T("settings.perfMemoryLimit.title"),
									Description: tr.T("settings.perfMemoryLimit.description"),
									Control: ui.Select[int]{
										TestID: "settings-perf-memory-limit-mb",
										Value:  func() int { return host.prefs.Get().PerfMemoryLimitMB },
										Options: []ui.Option[int]{
											{Value: 96, Label: "96 MB"},
											{Value: 160, Label: "160 MB"},
											{Value: 256, Label: "256 MB"},
											{Value: 384, Label: "384 MB"},
											{Value: 512, Label: "512 MB"},
										},
										OnChange: func(v int) {
											updateSettingsPrefs(host, ws, func(p *Prefs) {
												p.PerfMemoryLimitMB = v
												p.PerfProfile = detectPerfProfile(*p)
											})
										},
									},
								},
							},
						},
					},
				},
				{
					ID:     "shortcuts",
					Title:  tr.T("settings.nav.shortcuts"),
					Icon:   lucide.Keyboard,
					Groups: shortcutGroups,
				},
				{
					ID:    "plugins",
					Title: tr.T("settings.nav.plugins"),
					Icon:  lucide.Sparkles,
					Groups: []ui.SettingsGroup{
						{
							ID:    "plugin-list",
							Title: tr.T("settings.plugins.title"),
							Actions: []nsgocore.Node{
								ui.Button{
									TestID:  "settings-open-plugins",
									Text:    tr.T("settings.plugins.openFolder"),
									Icon:    lucide.FolderOpen,
									Variant: ui.ButtonOutline,
									Size:    ui.SizeSmall,
									OnPress: func() { _ = svc.OpenPluginsFolder() },
								},
								ui.Button{
									TestID:  "settings-rescan-plugins",
									Text:    tr.T("settings.plugins.refresh"),
									Icon:    lucide.RefreshCw,
									Variant: ui.ButtonGhost,
									Size:    ui.SizeSmall,
									OnPress: func() {
										if host != nil && host.pluginHost != nil {
											host.pluginHost.Scan()
										}
										if list, err := svc.ScanLocalPlugins(); err == nil {
											pluginsSig.Set(list)
										}
									},
								},
							},
							Items: []ui.SettingsItem{
								{
									ID:          "plugins-installed",
									Title:       tr.T("settings.plugins.title"),
									Description: tr.T("settings.plugins.description"),
									Stacked:     true,
									Content: nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
										list := pluginsSig.Get()
										if len(list) == 0 {
											return ui.Text(tr.T("contextMenu.noResults"), 12, ui.Regular, colors.Muted)
										}
										rows := make([]nsgocore.Node, 0, len(list))
										for _, pl := range list {
											p := pl
											badgeText := tr.T("settings.plugins.disabled")
											badgeVariant := ui.BadgeNeutral
											if strings.HasPrefix(p.ID, "builtin.") {
												badgeText = tr.T("settings.plugins.builtin")
												badgeVariant = ui.BadgeAccent
											} else if p.Enabled {
												badgeText = tr.T("settings.plugins.enabled")
												badgeVariant = ui.BadgeAccent
											}
											rows = append(rows, nsgocore.View{
												Style: nsgocore.Style{
													Direction:      nsgocore.Row,
													AlignItems:     nsgocore.AlignCenter,
													JustifyContent: nsgocore.JustifySpaceBetween,
													Padding:        nsgocore.Symmetric(6, 0),
													Gap:            8,
												},
												Children: []nsgocore.Node{
													nsgocore.View{
														Style: nsgocore.Style{FlexGrow: 1, FlexShrink: 1},
														Children: []nsgocore.Node{
															ui.Text(fmt.Sprintf("%s (%s)", p.Name, p.Version), 13, ui.Medium, colors.Text),
															ui.Text(p.Description, 11, ui.Regular, colors.Muted),
														},
													},
													ui.Badge{Text: badgeText, Variant: badgeVariant},
													ui.Switch{
														Checked: func() bool { return p.Enabled },
														OnChange: func(v bool) {
															_ = svc.SetPluginEnabled(p.ID, v)
															if host != nil && host.pluginHost != nil {
																host.pluginHost.SetEnabled(p.ID, v)
															}
															if next, err := svc.ListInstalledPlugins(); err == nil {
																pluginsSig.Set(next)
															}
														},
													},
												},
											})
										}
										return nsgocore.View{Style: nsgocore.Style{Gap: 4}, Children: rows}
									}),
								},
							},
						},
					},
				},
				{
					ID:    "data",
					Title: tr.T("settings.nav.data"),
					Icon:  lucide.Terminal,
					Groups: []ui.SettingsGroup{
						{
							ID:    "data-storage",
							Title: tr.T("settings.data.title"),
							Items: []ui.SettingsItem{
								{
									ID:    "open-user-data",
									Title: tr.T("settings.data.appDataFolderTitle"),
									Control: ui.Button{
										TestID:  "settings-open-userdata",
										Text:    tr.T("settings.data.openAppDataFolder"),
										Icon:    lucide.FolderOpen,
										Variant: ui.ButtonOutline,
										OnPress: func() { _ = svc.OpenUserDataFolder() },
									},
								},
								{
									ID:    "open-plugins-data",
									Title: tr.T("settings.data.pluginsFolderTitle"),
									Control: ui.Button{
										TestID:  "settings-open-plugins-data",
										Text:    tr.T("settings.data.openPluginsFolder"),
										Icon:    lucide.FolderOpen,
										Variant: ui.ButtonOutline,
										OnPress: func() { _ = svc.OpenPluginsFolder() },
									},
								},
								{
									ID:    "open-logs-window",
									Title: tr.T("logs.title"),
									Control: ui.Button{
										TestID:  "settings-open-logs",
										Text:    tr.T("settings.storage.open"),
										Icon:    lucide.Terminal,
										Variant: ui.ButtonOutline,
										OnPress: func() { _ = svc.OpenLogsWindow() },
									},
								},
							},
						},
					},
				},
			}

			recorderDialog := renderShortcutRecorderDialog(cx, host, ws, tr, svc, shortcutsSig, editShortcutID, draftAccel, conflictID, captureRef)

			return nsgocore.View{
				TestID:    "settings-view",
				Style:     ui.FillRest,
				StyleFunc: ui.Filled(colors.Background),
				Children: []nsgocore.Node{
					ui.Settings{
						TestID:            "settings-surface",
						Title:             tr.T("settings.title"),
						SearchLabel:       tr.T("common.search"),
						SearchPlaceholder: tr.T("settings.search"),
						ResultsTitle:      tr.T("common.search"),
						EmptyText:         tr.T("contextMenu.noResults"),
						Categories:        categories,
						Category:          categorySig,
						Query:             querySig,
					},
					recorderDialog,
				},
			}
		})
	}
}

func renderShortcutRecorderDialog(
	cx *nsgocore.Scope,
	host *Host,
	ws *Workspace,
	tr *i18n.Bundle,
	svc *core.Service,
	shortcutsSig *nsgocore.Signal[core.ShortcutSettings],
	editID *nsgocore.Signal[string],
	draftAccel *nsgocore.Signal[string],
	conflictID *nsgocore.Signal[string],
	captureRef *nsgocore.Ref,
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	closeDialog := func() {
		editID.Set("")
		draftAccel.Set("")
		conflictID.Set("")
	}
	saveBinding := func(accel string) {
		id := editID.Get()
		if id == "" {
			return
		}
		next := core.NormalizeShortcutSettings(shortcutsSig.Get())
		if next.Bindings == nil {
			next.Bindings = make(map[string]string)
		}
		next.Bindings[id] = accel
		if svc != nil {
			if err := svc.SetShortcutSettings(next); err != nil {
				return
			}
		}
		shortcutsSig.Set(next)
		closeDialog()
	}

	return ui.Dialog{
		TestID: "shortcut-recorder-dialog",
		Open:   func() bool { return editID.Get() != "" },
		OnOpenChange: func(v bool, _ base.Reason) {
			if !v {
				closeDialog()
			}
		},
		StyleFunc: func() nsgocore.Style {
			if liquidGlassEnabled(cx, host, ws) {
				return glassPopoverStyle(cx, 16)
			}
			return nsgocore.Style{}
		},
		Title: tr.T("settings.shortcuts.editTitle"),
		Children: []nsgocore.Node{
			ui.Textf(func() string {
				return shortcutLabel(tr, editID.Get())
			}, 13, ui.Medium, colors.Muted),
			nsgocore.View{
				TestID:    "shortcut-capture",
				Ref:       captureRef,
				Focusable: func() bool { return true },
				Label:     tr.T("settings.shortcuts.recording"),
				OnPress:   func(nsgocore.PressEvent) { captureRef.Focus() },
				OnKeyDown: func(ev nsgocore.KeyEvent) bool {
					low := strings.ToLower(strings.TrimSpace(ev.Key))
					if low == "escape" || low == "esc" {
						closeDialog()
						return true
					}
					if accel, ok := KeyEventToAccelerator(ev); ok {
						draftAccel.Set(accel)
						conflictID.Set(core.ShortcutConflict(shortcutsSig.Get(), editID.Get(), accel))
					}
					return true
				},
				Style: nsgocore.Style{
					Height:         nsgocore.Pt(58),
					CornerRadius:   10,
					BorderWidth:    1,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
					Padding:        nsgocore.Symmetric(8, 12),
				},
				StyleFunc: func() nsgocore.Style {
					border := colors.Accent()
					if conflictID.Get() != "" {
						border = colors.Danger()
					}
					return nsgocore.Style{Background: colors.Inset(), BorderColor: border}
				},
				Children: []nsgocore.Node{
					nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
						disp := core.AcceleratorDisplay(draftAccel.Get())
						if disp == "" {
							return ui.Text(tr.T("settings.shortcuts.recording"), 13, ui.Regular, colors.Muted)
						}
						return ui.Text(disp, 15, ui.Semibold, colors.Text)
					}),
				},
			},
			ui.Text(tr.T("settings.shortcuts.editHint"), 11, ui.Regular, colors.Muted),
			nsgocore.Show{
				When: func() bool { return conflictID.Get() != "" },
				Then: func(*nsgocore.Scope) nsgocore.Node {
					return ui.Textf(func() string {
						return tr.Tf("settings.shortcuts.conflict", map[string]any{"action": shortcutLabel(tr, conflictID.Get())})
					}, 12, ui.Medium, colors.Danger)
				},
			},
		},
		Footer: []nsgocore.Node{
			ui.Button{
				TestID:  "shortcut-unset",
				Text:    tr.T("settings.shortcuts.unsetAction"),
				Variant: ui.ButtonOutline,
				OnPress: func() { saveBinding("") },
			},
			ui.Button{
				Text:    tr.T("common.cancel"),
				Variant: ui.ButtonOutline,
				OnPress: closeDialog,
			},
			ui.Button{
				TestID:   "shortcut-save",
				Text:     tr.T("common.save"),
				Variant:  ui.ButtonPrimary,
				Disabled: func() bool { return draftAccel.Get() == "" || conflictID.Get() != "" },
				OnPress:  func() { saveBinding(draftAccel.Get()) },
			},
		},
	}
}

func buildShortcutSettingsGroups(
	tr *i18n.Bundle,
	svc *core.Service,
	shortcutsSig *nsgocore.Signal[core.ShortcutSettings],
	editID *nsgocore.Signal[string],
	draftAccel *nsgocore.Signal[string],
	conflictID *nsgocore.Signal[string],
) []ui.SettingsGroup {
	sections := core.ShortcutSections()
	groups := make([]ui.SettingsGroup, 0, len(sections))
	for i, sec := range sections {
		items := make([]ui.SettingsItem, 0, len(sec.Defs))
		for _, def := range sec.Defs {
			d := def
			var ctrl nsgocore.Node = nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
				cur := shortcutsSig.Get()
				accel := cur.Accelerator(d.ID)
				disp := core.AcceleratorDisplay(accel)
				if disp == "" {
					disp = tr.T("settings.shortcuts.unset")
				}
				if d.Fixed {
					return ui.Badge{Text: disp, Variant: ui.BadgeNeutral}
				}
				return ui.Button{
					TestID:  "shortcut-edit-" + d.ID,
					Text:    disp,
					Variant: ui.ButtonOutline,
					Size:    ui.SizeSmall,
					OnPress: func() {
						curAccel := shortcutsSig.Get().Accelerator(d.ID)
						draftAccel.Set(curAccel)
						conflictID.Set("")
						editID.Set(d.ID)
					},
				}
			})
			items = append(items, ui.SettingsItem{
				ID:      "shortcut-" + d.ID,
				Title:   shortcutLabel(tr, d.ID),
				Control: ctrl,
			})
		}

		var actions []nsgocore.Node
		if i == 0 {
			actions = []nsgocore.Node{
				ui.Button{
					TestID:  "settings-shortcuts-reset",
					Text:    tr.T("settings.shortcutsReset"),
					Variant: ui.ButtonOutline,
					Size:    ui.SizeSmall,
					OnPress: func() {
						def := core.DefaultShortcutSettings()
						if svc != nil {
							_ = svc.SetShortcutSettings(def)
						}
						shortcutsSig.Set(def)
					},
				},
			}
		}

		groups = append(groups, ui.SettingsGroup{
			ID:      "shortcuts-" + sec.Key,
			Title:   tr.T("settings.shortcuts." + sec.Key + "Group"),
			Actions: actions,
			Items:   items,
		})
	}
	return groups
}

func shortcutLabel(tr *i18n.Bundle, id string) string {
	if id == "" {
		return ""
	}
	key := "shortcuts." + id
	if tr != nil {
		if val := tr.T(key); val != "" && val != key {
			return val
		}
	}
	return id
}

// LogsView displays a live-updating, searchable, virtualized diagnostic log list.
func LogsView(host *Host, svc *core.Service) func(cx *nsgocore.Scope) nsgocore.Node {
	return func(cx *nsgocore.Scope) nsgocore.Node {
		host.BindScope(cx)
		host.ApplyThemeToScope(cx)
		cx.Effect(func() { host.ApplyThemeToScope(cx) })

		entriesSig := nsgocore.NewSignalFunc(cx, core.GetLogsSnapshot(), nil)
		filterSig := nsgocore.NewSignal(cx, "")
		levelSig := nsgocore.NewSignal(cx, "all")

		if host != nil {
			unsub := host.Subscribe(func(name string, _ any) {
				switch name {
				case core.LogEntryEvent, core.LogsClearedEvent:
					entriesSig.Set(core.GetLogsSnapshot())
				}
			})
			cx.Cleanup(unsub)
		}

		filteredMemo := nsgocore.NewMemoFunc(cx, func() []core.LogEntry {
			all := entriesSig.Get()
			q := strings.ToLower(strings.TrimSpace(filterSig.Get()))
			lvl := levelSig.Get()
			out := make([]core.LogEntry, 0, len(all))
			for i := len(all) - 1; i >= 0; i-- {
				e := all[i]
				if lvl != "all" && e.Level != lvl {
					continue
				}
				if q != "" {
					hay := strings.ToLower(e.Category + " " + e.Message + " " + e.Detail)
					if !strings.Contains(hay, q) {
						continue
					}
				}
				out = append(out, e)
			}
			return out
		}, nil)

		return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
			if host != nil && host.langVer != nil {
				_ = host.langVer.Get()
			}
			tr := host.Translator()
			colors := ui.ColorsOf(cx)

			return nsgocore.View{
				TestID:    "logs-view",
				Style:     ui.FillRest,
				StyleFunc: ui.Filled(colors.Background),
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{
							Direction:      nsgocore.Row,
							AlignItems:     nsgocore.AlignCenter,
							JustifyContent: nsgocore.JustifySpaceBetween,
							Padding:        nsgocore.Symmetric(10, 12),
							BorderWidth:    1,
							Gap:            8,
						},
						StyleFunc: func() nsgocore.Style {
							return nsgocore.Style{Background: colors.Surface(), BorderColor: colors.Border()}
						},
						Children: []nsgocore.Node{
							ui.Input{
								TestID:      "logs-search",
								Placeholder: tr.T("logs.searchPlaceholder"),
								Value:       filterSig.Get,
								OnChange:    filterSig.Set,
								Style:       nsgocore.Style{Width: nsgocore.Pt(260), FlexShrink: 1},
							},
							ui.Select[string]{
								TestID: "logs-level",
								Value:  levelSig.Get,
								Options: []ui.Option[string]{
									{Value: "all", Label: tr.T("logs.levels.all")},
									{Value: "info", Label: tr.T("logs.levels.info")},
									{Value: "warn", Label: tr.T("logs.levels.warn")},
									{Value: "error", Label: tr.T("logs.levels.error")},
									{Value: "perf", Label: tr.T("logs.levels.perf")},
								},
								OnChange: levelSig.Set,
								Style:    nsgocore.Style{Width: nsgocore.Pt(110)},
							},
							nsgocore.View{
								Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 6},
								Children: []nsgocore.Node{
									ui.Button{
										TestID:  "logs-refresh",
										Text:    tr.T("logs.refresh"),
										Icon:    lucide.RefreshCw,
										Variant: ui.ButtonOutline,
										Size:    ui.SizeSmall,
										OnPress: func() { entriesSig.Set(core.GetLogsSnapshot()) },
									},
									ui.Button{
										TestID:  "logs-clear",
										Text:    tr.T("logs.clear"),
										Icon:    lucide.Trash,
										Variant: ui.ButtonOutline,
										Size:    ui.SizeSmall,
										OnPress: func() {
											if svc != nil {
												_ = svc.ClearLogs()
											} else {
												core.ClearLogsBuffer()
											}
											entriesSig.Set(core.GetLogsSnapshot())
										},
									},
									ui.Button{
										TestID:  "logs-reveal",
										Text:    tr.T("logs.revealFile"),
										Icon:    lucide.FolderOpen,
										Variant: ui.ButtonGhost,
										Size:    ui.SizeSmall,
										OnPress: func() {
											if svc != nil {
												_ = svc.RevealLogFile()
											}
										},
									},
								},
							},
						},
					},
					nsgocore.List{
						TestID:        "logs-list",
						Style:         ui.FillRest.Merge(nsgocore.Style{Padding: nsgocore.All(10)}),
						Gap:           6,
						EstimatedSize: 54,
						Count:         func() int { return len(filteredMemo.Get()) },
						Key: func(i int) any {
							rows := filteredMemo.Get()
							if i >= 0 && i < len(rows) {
								return rows[i].ID
							}
							return i
						},
						Empty: uikit.EmptyState(cx, lucide.Terminal, tr.T("logs.empty"), "", "", nil, "logs-empty"),
						Row: func(cx *nsgocore.Scope, row nsgocore.ListRow) nsgocore.Node {
							return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
								rows := filteredMemo.Get()
								idx := row.Index()
								if idx < 0 || idx >= len(rows) {
									return nil
								}
								e := rows[idx]
								badgeVariant := ui.BadgeNeutral
								switch e.Level {
								case "warn":
									badgeVariant = ui.BadgeWarn
								case "error":
									badgeVariant = ui.BadgeDanger
								case "info":
									badgeVariant = ui.BadgeAccent
								}
								return nsgocore.View{
									TestID: fmt.Sprintf("log-row-%d", e.ID),
									Style: nsgocore.Style{
										Padding:      nsgocore.Symmetric(8, 10),
										CornerRadius: 8,
										BorderWidth:  1,
										Gap:          4,
									},
									StyleFunc: func() nsgocore.Style {
										return nsgocore.Style{Background: colors.Surface(), BorderColor: colors.Border()}
									},
									Children: []nsgocore.Node{
										nsgocore.View{
											Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
											Children: []nsgocore.Node{
												ui.Badge{Text: strings.ToUpper(e.Level), Variant: badgeVariant},
												ui.Text(e.Category, 11, ui.Semibold, colors.Accent),
												ui.Text(e.Timestamp, 11, ui.Regular, colors.Muted),
											},
										},
										ui.Text(e.Message, 13, ui.Medium, colors.Text),
										nsgocore.Show{
											When: func() bool { return e.Detail != "" },
											Then: func(*nsgocore.Scope) nsgocore.Node {
												return ui.Text(e.Detail, 11, ui.Regular, colors.Muted)
											},
										},
									},
								}
							})
						},
					},
				},
			}
		})
	}
}

// AboutView renders a concise About Bowerbird dialog window.
func AboutView(host *Host) func(cx *nsgocore.Scope) nsgocore.Node {
	return func(cx *nsgocore.Scope) nsgocore.Node {
		host.BindScope(cx)
		host.ApplyThemeToScope(cx)
		cx.Effect(func() { host.ApplyThemeToScope(cx) })

		return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
			if host != nil && host.langVer != nil {
				_ = host.langVer.Get()
			}
			colors := ui.ColorsOf(cx)
			tr := host.Translator()
			return nsgocore.View{
				TestID: "about-view",
				Style: nsgocore.Style{
					FlexGrow:       1,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
					Gap:            8,
					Padding:        nsgocore.All(24),
				},
				StyleFunc: ui.Filled(colors.Background),
				Children: []nsgocore.Node{
					ui.Icon(lucide.Sparkles, 32, colors.Accent),
					ui.Text("Bowerbird", 20, ui.Bold, colors.Text),
					ui.Text(tr.T("settings.aboutText"), 13, ui.Regular, colors.Muted),
					ui.Button{
						TestID:  "about-close",
						Text:    tr.T("common.close"),
						Variant: ui.ButtonOutline,
						OnPress: func() { host.CloseWindow("about") },
					},
				},
			}
		})
	}
}

func themeOptions(themes []*sharedtheme.Theme) []ui.Option[string] {
	opts := make([]ui.Option[string], 0, len(themes))
	for _, t := range themes {
		opts = append(opts, ui.Option[string]{Value: t.ID, Label: t.ID})
	}
	return opts
}

func defaultIfEmpty(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}
