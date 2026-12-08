package nsapp

import (
	"fmt"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"
	"github.com/owocc/bowerbird/shared/icons"
	sharedtheme "github.com/owocc/bowerbird/shared/theme"
	"github.com/owocc/bowerbird/shared/uikit"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// SetupView renders the first-run / no-library welcome screen allowing creation
// or opening of a Bowerbird library.
func SetupView(host *Host, ws *Workspace) func(cx *nsgocore.Scope) nsgocore.Node {
	return func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		host.ApplyThemeToScope(cx)
		cx.Effect(func() { host.ApplyThemeToScope(cx) })

		return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
			colors := ui.ColorsOf(cx)
			recent := ws.recentLibs.Get()
			recentNodes := make([]nsgocore.Node, 0, len(recent))
			for _, ref := range recent {
				r := ref
				label := r.Name
				if label == "" {
					label = r.Path
				}
				recentNodes = append(recentNodes, appui.Button(appui.ButtonSpec{
					Text:       label,
					Icon:       icons.Clock,
					Variant:    ui.ButtonGhost,
					FullWidth:  true,
					AlignStart: true,
					OnPress: func() {
						if _, err := ws.svc.OpenLibrary(r.Path); err != nil {
							ws.Toast(ui.ToastError, err.Error())
							return
						}
						ws.RefreshAll()
					},
				}))
			}

			isMobile := host != nil && host.IsMobile()
			openLib := func() {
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
			}

			var actionsNode nsgocore.Node
			if isMobile {
				actionsNode = nsgocore.View{
					Style: nsgocore.Style{Direction: nsgocore.Column, Gap: 10, Margin: nsgocore.Edges{Top: 8}},
					Children: []nsgocore.Node{
						appui.Button(appui.ButtonSpec{
							TestID:    "setup-create-btn",
							Text:      tr.T("setup.createTitle"),
							Icon:      icons.Plus,
							Variant:   ui.ButtonPrimary,
							FullWidth: true,
							OnPress:   func() { ws.createLibOpen.Set(true) },
						}),
						appui.Button(appui.ButtonSpec{
							TestID:    "setup-open-btn",
							Text:      tr.T("setup.openTitle"),
							Icon:      icons.FolderOpen,
							Variant:   ui.ButtonOutline,
							FullWidth: true,
							OnPress:   openLib,
						}),
						appui.Button(appui.ButtonSpec{
							TestID:    "setup-pair-btn",
							Text:      tr.T("setup.pairComputer"),
							Icon:      icons.Monitor,
							Variant:   ui.ButtonSecondary,
							FullWidth: true,
							OnPress: func() {
								if ws.peersOpen != nil {
									ws.peersOpen.Set(true)
								}
							},
						}),
					},
				}
			} else {
				actionsNode = nsgocore.View{
					Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 10, Margin: nsgocore.Edges{Top: 8}},
					Children: []nsgocore.Node{
						appui.PrimaryButton("setup-create-btn", tr.T("setup.createTitle"), icons.Plus, func() { ws.createLibOpen.Set(true) }),
						appui.OutlineButton("setup-open-btn", tr.T("setup.openTitle"), icons.FolderOpen, openLib),
					},
				}
			}

			cardChildren := []nsgocore.Node{
				ui.Text("Bowerbird", 22, ui.Bold, colors.Text),
				ui.Text(tr.T("setup.title"), 15, ui.Semibold, colors.Text),
				ui.Text(tr.T("setup.subtitle"), 13, ui.Regular, colors.Muted),
				actionsNode,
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
					appui.SurfaceBox(cx, appui.SurfaceBoxSpec{
						Style: nsgocore.Style{
							Width:        nsgocore.Pt(460),
							MaxWidth:     nsgocore.Pct(100),
							Padding:      nsgocore.All(28),
							CornerRadius: 16,
							Gap:          12,
						},
						Children: cardChildren,
					}),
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
		bindHostTheme(cx, host)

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

		return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
			colors := ui.ColorsOf(cx)

			shortcutGroups := buildShortcutSettingsGroups(tr, svc, shortcutsSig, editShortcutID, draftAccel, conflictID)

			appearanceItems := []ui.SettingsItem{
				{
					ID:    "theme-mode",
					Title: tr.T("settings.appearance.themeTitle"),
					Control: appui.Select(appui.SelectSpec[string]{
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
					}),
				},
				{
					ID:    "light-theme",
					Title: tr.T("settings.themes.light"),
					Control: appui.Select(appui.SelectSpec[string]{
						TestID:  "settings-light-theme",
						Options: lightOpts,
						Value:   func() string { return host.prefs.Get().LightTheme },
						OnChange: func(v string) {
							updateSettingsPrefs(host, ws, func(p *Prefs) { p.LightTheme = v })
						},
					}),
				},
				{
					ID:    "dark-theme",
					Title: tr.T("settings.themes.dark"),
					Control: appui.Select(appui.SelectSpec[string]{
						TestID:  "settings-dark-theme",
						Options: darkOpts,
						Value:   func() string { return host.prefs.Get().DarkTheme },
						OnChange: func(v string) {
							updateSettingsPrefs(host, ws, func(p *Prefs) { p.DarkTheme = v })
						},
					}),
				},
				{
					ID:    "system-accent",
					Title: tr.T("settings.themes.systemAccent"),
					Control: appui.Switch("settings-system-accent", func() bool { return host.prefs.Get().SystemAccent }, func(v bool) {
						updateSettingsPrefs(host, ws, func(p *Prefs) { p.SystemAccent = v })
					}),
				},
				{
					ID:    "vibrancy",
					Title: tr.T("settings.vibrancy.enable"),
					Control: appui.Switch("settings-vibrancy", vibrancySig.Get, func(v bool) {
						vibrancySig.Set(v)
						_ = svc.SetVibrancyEnabled(v)
					}),
				},
			}
			if appui.IsMacOS(cx) {
				appearanceItems = append(appearanceItems, ui.SettingsItem{
					ID:          "liquid-glass",
					Title:       tr.T("settings.liquidGlass.enable"),
					Description: tr.T("settings.liquidGlass.description"),
					Keywords:    []string{"liquid", "glass", "macos", "tahoe", "26", "液态玻璃"},
					Control: appui.Switch("settings-liquid-glass", func() bool { return host.prefs.Get().LiquidGlass }, func(v bool) {
						updateSettingsPrefs(host, ws, func(p *Prefs) { p.LiquidGlass = v })
					}),
				})
			}
			appearanceItems = append(appearanceItems,
				ui.SettingsItem{
					ID:    "inset-ui",
					Title: tr.T("settings.experimental.insetUI"),
					Control: appui.Switch("settings-inset-ui", func() bool { return host.prefs.Get().ExperimentalInsetUI }, func(v bool) {
						updateSettingsPrefs(host, ws, func(p *Prefs) { p.ExperimentalInsetUI = v })
					}),
				},
				ui.SettingsItem{
					ID:          "variant-display",
					Title:       tr.T("settings.appearance.variantDisplay"),
					Description: tr.T("settings.appearance.variantDisplayDescription"),
					Control: appui.Select(appui.SelectSpec[string]{
						TestID: "settings-variant-display",
						Value:  func() string { return host.prefs.Get().VariantDisplayMode },
						Options: []ui.Option[string]{
							{Value: "stacked", Label: tr.T("settings.appearance.variantStacked")},
							{Value: "flat", Label: tr.T("settings.appearance.variantFlat")},
						},
						OnChange: func(v string) {
							updateSettingsPrefs(host, ws, func(p *Prefs) { p.VariantDisplayMode = v })
						},
					}),
				},
				ui.SettingsItem{
					ID:          "folder-display",
					Title:       tr.T("settings.appearance.folderDisplay"),
					Description: tr.T("settings.appearance.folderDisplayDescription"),
					Keywords:    []string{"folder", "subfolder", "canvas", "scroll", "strip", "文件夹", "子文件夹", "画布", "滚动"},
					Control: appui.Select(appui.SelectSpec[string]{
						TestID: "settings-folder-display",
						Value:  func() string { return host.prefs.Get().FolderDisplayMode },
						Options: []ui.Option[string]{
							{Value: FolderDisplayStrip, Label: tr.T("settings.appearance.folderStrip")},
							{Value: FolderDisplayCanvas, Label: tr.T("settings.appearance.folderCanvas")},
							{Value: FolderDisplayHidden, Label: tr.T("settings.appearance.folderHidden")},
						},
						OnChange: func(v string) {
							updateSettingsPrefs(host, ws, func(p *Prefs) { p.FolderDisplayMode = v })
						},
					}),
				},
				ui.SettingsItem{
					ID:          "folder-style",
					Title:       tr.T("settings.appearance.folderStyle"),
					Description: tr.T("settings.appearance.folderStyleDescription"),
					Keywords:    []string{"folder", "style", "simple", "refined", "animation", "preview", "文件夹", "样式", "简约", "精致", "动画"},
					Control: appui.Select(appui.SelectSpec[string]{
						TestID: "settings-folder-style",
						Value:  func() string { return host.prefs.Get().FolderStyleMode },
						Options: []ui.Option[string]{
							{Value: FolderStyleSimple, Label: tr.T("settings.appearance.folderStyleSimple")},
							{Value: FolderStyleRefined, Label: tr.T("settings.appearance.folderStyleRefined")},
						},
						OnChange: func(v string) {
							updateSettingsPrefs(host, ws, func(p *Prefs) { p.FolderStyleMode = v })
						},
					}),
				},
				ui.SettingsItem{
					ID:    "language",
					Title: tr.T("settings.language.title"),
					Control: appui.Select(appui.SelectSpec[string]{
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
					}),
				},
			)

			categories := []ui.SettingsCategory{
				{
					ID:    "appearance",
					Title: tr.T("settings.nav.appearance"),
					Icon:  icons.Palette,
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
					Icon:  icons.HardDrive,
					Groups: []ui.SettingsGroup{
						{
							ID:    "general-group",
							Title: tr.T("settings.general"),
							Items: []ui.SettingsItem{
								{
									ID:    "import-mode",
									Title: tr.T("settings.importMode.title"),
									Control: appui.Select(appui.SelectSpec[string]{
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
									}),
								},
								{
									ID:    "show-names",
									Title: tr.T("contextMenu.showName"),
									Control: appui.Switch("settings-show-names", func() bool { return host.prefs.Get().ShowNames }, func(v bool) {
										updateSettingsPrefs(host, ws, func(p *Prefs) { p.ShowNames = v })
									}),
								},
								{
									ID:    "include-subfolders",
									Title: tr.T("workspace.includeSubfolders"),
									Control: appui.Switch("settings-include-subfolders", func() bool { return host.prefs.Get().IncludeSubs }, func(v bool) {
										updateSettingsPrefs(host, ws, func(p *Prefs) { p.IncludeSubs = v })
									}),
								},
								{
									ID:    "record-import-url",
									Title: tr.T("settings.recordURL.title"),
									Control: appui.Switch("settings-record-url", func() bool { return host.prefs.Get().RecordImportURL }, func(v bool) {
										updateSettingsPrefs(host, ws, func(p *Prefs) { p.RecordImportURL = v })
									}),
								},
								{
									ID:    "lightweight-mode",
									Title: tr.T("settings.lightweight.enable"),
									Control: appui.Switch("settings-lightweight-mode", lightweightSig.Get, func(v bool) {
										lightweightSig.Set(v)
										_ = svc.SetLightweightModeEnabled(v)
									}),
								},
							},
						},
					},
				},
				{
					ID:    "performance",
					Title: tr.T("settings.performance"),
					Icon:  icons.Gauge,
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
									Control: appui.Select(appui.SelectSpec[string]{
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
									}),
								},
								{
									ID:          "perf-transitions",
									Title:       tr.T("settings.perfTransitions.title"),
									Description: tr.T("settings.perfTransitions.description"),
									Keywords:    []string{"animation", "transition", "smooth", "动画", "过渡"},
									Control: appui.Switch("settings-perf-transitions", func() bool { return host.prefs.Get().EnableTransitions }, func(v bool) {
										updateSettingsPrefs(host, ws, func(p *Prefs) {
											p.EnableTransitions = v
											p.PerfProfile = detectPerfProfile(*p)
										})
									}),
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
									Control: appui.Switch("settings-perf-release-pixels", func() bool { return host.prefs.Get().PerfReleasePixels }, func(v bool) {
										updateSettingsPrefs(host, ws, func(p *Prefs) {
											p.PerfReleasePixels = v
											p.PerfProfile = detectPerfProfile(*p)
										})
									}),
								},
								{
									ID:          "perf-idle-cache-trim",
									Title:       tr.T("settings.perfIdleCacheTrim.title"),
									Description: tr.T("settings.perfIdleCacheTrim.description"),
									Control: appui.Switch("settings-perf-idle-cache-trim", func() bool { return host.prefs.Get().PerfIdleCacheTrim }, func(v bool) {
										updateSettingsPrefs(host, ws, func(p *Prefs) {
											p.PerfIdleCacheTrim = v
											p.PerfProfile = detectPerfProfile(*p)
										})
									}),
								},
								{
									ID:          "perf-idle-thumb-keep",
									Title:       tr.T("settings.perfIdleThumbKeep.title"),
									Description: tr.T("settings.perfIdleThumbKeep.description"),
									Control: appui.Select(appui.SelectSpec[int]{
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
									}),
								},
								{
									ID:          "perf-thumb-cache-mb",
									Title:       tr.T("settings.perfThumbCacheLimit.title"),
									Description: tr.T("settings.perfThumbCacheLimit.description"),
									Control: appui.Select(appui.SelectSpec[int]{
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
									}),
								},
								{
									ID:          "perf-memory-reclaim",
									Title:       tr.T("settings.perfMemoryReclaim.title"),
									Description: tr.T("settings.perfMemoryReclaim.description"),
									Control: appui.Switch("settings-perf-memory-reclaim", func() bool { return host.prefs.Get().PerfMemoryReclaim }, func(v bool) {
										updateSettingsPrefs(host, ws, func(p *Prefs) {
											p.PerfMemoryReclaim = v
											p.PerfProfile = detectPerfProfile(*p)
										})
									}),
								},
								{
									ID:          "perf-memory-limit-mb",
									Title:       tr.T("settings.perfMemoryLimit.title"),
									Description: tr.T("settings.perfMemoryLimit.description"),
									Control: appui.Select(appui.SelectSpec[int]{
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
									}),
								},
							},
						},
					},
				},
				{
					ID:     "shortcuts",
					Title:  tr.T("settings.nav.shortcuts"),
					Icon:   icons.Keyboard,
					Groups: shortcutGroups,
				},
				{
					ID:    "plugins",
					Title: tr.T("settings.nav.plugins"),
					Icon:  icons.Sparkles,
					Groups: []ui.SettingsGroup{
						{
							ID:    "plugin-list",
							Title: tr.T("settings.plugins.title"),
							Actions: []nsgocore.Node{
								appui.SmallButton(ui.ButtonOutline, "settings-open-plugins", tr.T("settings.plugins.openFolder"), icons.FolderOpen, func() { _ = svc.OpenPluginsFolder() }),
								appui.SmallButton(ui.ButtonGhost, "settings-rescan-plugins", tr.T("settings.plugins.refresh"), icons.RefreshCw, func() {
									if host != nil && host.pluginHost != nil {
										host.pluginHost.Scan()
									}
									if list, err := svc.ScanLocalPlugins(); err == nil {
										pluginsSig.Set(list)
									}
								}),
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
														Style: nsgocore.Style{FlexGrow: 1},
														Children: []nsgocore.Node{
															ui.Text(fmt.Sprintf("%s (%s)", p.Name, p.Version), 13, ui.Medium, colors.Text),
															ui.Text(p.Description, 11, ui.Regular, colors.Muted),
														},
													},
													appui.Badge(badgeText, badgeVariant),
													func() nsgocore.Node {
														if !p.Enabled || host == nil || host.pluginHost == nil {
															return nil
														}
														pl, ok := host.pluginHost.Get(p.ID)
														if !ok || len(pl.Manifest.UI.Windows) == 0 {
															return nil
														}
														win := pl.Manifest.UI.Windows[0]
														btnLabel := win.Title
														if btnLabel == "" {
															btnLabel = tr.T("common.openPluginWindow")
														}
														return appui.SmallButton(ui.ButtonOutline, "settings-plugin-open-"+p.ID, btnLabel, icons.ExternalLink, func() {
															_ = host.OpenPluginWindow(p.ID, win.ID, nil)
														})
													}(),
													appui.Switch("", func() bool { return p.Enabled }, func(v bool) {
														_ = svc.SetPluginEnabled(p.ID, v)
														if host != nil && host.pluginHost != nil {
															host.pluginHost.SetEnabled(p.ID, v)
														}
														if next, err := svc.ListInstalledPlugins(); err == nil {
															pluginsSig.Set(next)
														}
													}),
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
				renderMobileSettingsCategory(cx, host, ws, tr),
				{
					ID:    "data",
					Title: tr.T("settings.nav.data"),
					Icon:  icons.Terminal,
					Groups: []ui.SettingsGroup{
						{
							ID:    "data-storage",
							Title: tr.T("settings.data.title"),
							Items: []ui.SettingsItem{
								{
									ID:      "open-user-data",
									Title:   tr.T("settings.data.appDataFolderTitle"),
									Control: appui.OutlineButton("settings-open-userdata", tr.T("settings.data.openAppDataFolder"), icons.FolderOpen, func() { _ = svc.OpenUserDataFolder() }),
								},
								{
									ID:      "open-plugins-data",
									Title:   tr.T("settings.data.pluginsFolderTitle"),
									Control: appui.OutlineButton("settings-open-plugins-data", tr.T("settings.data.openPluginsFolder"), icons.FolderOpen, func() { _ = svc.OpenPluginsFolder() }),
								},
								{
									ID:      "open-logs-window",
									Title:   tr.T("logs.title"),
									Control: appui.OutlineButton("settings-open-logs", tr.T("settings.storage.open"), icons.Terminal, func() { _ = svc.OpenLogsWindow() }),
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
						Narrow:            func() bool { return host != nil && host.IsMobile() },
						HideHeading:       host != nil && host.IsMobile(),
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

	return appDialog(cx, host, ws, appui.DialogSpec{
		TestID: "shortcut-recorder-dialog",
		Open:   func() bool { return editID.Get() != "" },
		OnOpenChange: func(v bool, _ base.Reason) {
			if !v {
				closeDialog()
			}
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
			appui.OutlineButton("shortcut-unset", tr.T("settings.shortcuts.unsetAction"), nil, func() { saveBinding("") }),
			appui.OutlineButton("", tr.T("common.cancel"), nil, closeDialog),
			appui.Button(appui.ButtonSpec{
				TestID:   "shortcut-save",
				Text:     tr.T("common.save"),
				Variant:  ui.ButtonPrimary,
				Disabled: func() bool { return draftAccel.Get() == "" || conflictID.Get() != "" },
				OnPress:  func() { saveBinding(draftAccel.Get()) },
			}),
		},
	})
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
					return appui.Badge(disp, ui.BadgeNeutral)
				}
				return appui.SmallButton(ui.ButtonOutline, "shortcut-edit-"+d.ID, disp, nil, func() {
					curAccel := shortcutsSig.Get().Accelerator(d.ID)
					draftAccel.Set(curAccel)
					conflictID.Set("")
					editID.Set(d.ID)
				})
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
				appui.SmallButton(ui.ButtonOutline, "settings-shortcuts-reset", tr.T("settings.shortcutsReset"), nil, func() {
					def := core.DefaultShortcutSettings()
					if svc != nil {
						_ = svc.SetShortcutSettings(def)
					}
					shortcutsSig.Set(def)
				}),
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
		bindHostTheme(cx, host)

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

		return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
			colors := ui.ColorsOf(cx)

			return nsgocore.View{
				TestID:    "logs-view",
				Style:     ui.FillRest,
				StyleFunc: ui.Filled(colors.Background),
				Children: []nsgocore.Node{
					appui.SurfaceBox(cx, appui.SurfaceBoxSpec{
						Style: nsgocore.Style{
							Direction:      nsgocore.Row,
							AlignItems:     nsgocore.AlignCenter,
							JustifyContent: nsgocore.JustifySpaceBetween,
							Padding:        nsgocore.Symmetric(10, 12),
							Gap:            8,
						},
						Children: []nsgocore.Node{
							appui.Input(appui.InputSpec{
								TestID:      "logs-search",
								Placeholder: tr.T("logs.searchPlaceholder"),
								Value:       filterSig.Get,
								OnChange:    filterSig.Set,
								Width:       260,
								FlexShrink:  nsgocore.Shrink(1),
							}),
							appui.Select(appui.SelectSpec[string]{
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
								Width:    110,
							}),
							nsgocore.View{
								Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 6},
								Children: []nsgocore.Node{
									appui.SmallButton(ui.ButtonOutline, "logs-refresh", tr.T("logs.refresh"), icons.RefreshCw, func() {
										entriesSig.Set(core.GetLogsSnapshot())
									}),
									appui.SmallButton(ui.ButtonOutline, "logs-clear", tr.T("logs.clear"), icons.Trash, func() {
										if svc != nil {
											_ = svc.ClearLogs()
										} else {
											core.ClearLogsBuffer()
										}
										entriesSig.Set(core.GetLogsSnapshot())
									}),
									appui.SmallButton(ui.ButtonGhost, "logs-reveal", tr.T("logs.revealFile"), icons.FolderOpen, func() {
										if svc != nil {
											_ = svc.RevealLogFile()
										}
									}),
								},
							},
						},
					}),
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
						Empty: uikit.EmptyState(cx, icons.Terminal, tr.T("logs.empty"), "", "", nil, "logs-empty"),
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
								return appui.SurfaceBox(cx, appui.SurfaceBoxSpec{
									TestID: fmt.Sprintf("log-row-%d", e.ID),
									Style: nsgocore.Style{
										Padding:      nsgocore.Symmetric(8, 10),
										CornerRadius: 8,
										Gap:          4,
									},
									Children: []nsgocore.Node{
										nsgocore.View{
											Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
											Children: []nsgocore.Node{
												appui.Badge(strings.ToUpper(e.Level), badgeVariant),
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
								})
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
		bindHostTheme(cx, host)

		return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
			colors := ui.ColorsOf(cx)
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
					ui.Icon(icons.Sparkles, 32, colors.Accent),
					ui.Text("Bowerbird", 20, ui.Bold, colors.Text),
					ui.Text(tr.T("settings.aboutText"), 13, ui.Regular, colors.Muted),
					appui.OutlineButton("about-close", tr.T("common.close"), nil, func() { host.CloseWindow("about") }),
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
