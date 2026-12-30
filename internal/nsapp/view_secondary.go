package nsapp

import (
	"fmt"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"
	"github.com/owocc/bowerbird/shared/icons"
	sharedtheme "github.com/owocc/bowerbird/shared/theme"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func settingsCatIcon(fn func() *icons.Icon) func() *nsgocore.SVG {
	return func() *nsgocore.SVG {
		return icons.SVG(fn, nsgocore.RGB(0xFFFFFF))
	}
}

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

			actionsNode := layoutFor(host).RenderSetupActions(cx, host, ws, tr, openLib)

			cardChildren := []nsgocore.Node{
				appui.Text("Bowerbird", 22, ui.Bold, colors.Text),
				appui.Text(tr.T("setup.title"), 15, ui.Semibold, colors.Text),
				appui.Text(tr.T("setup.subtitle"), 13, ui.Regular, colors.Muted),
				actionsNode,
			}
			if len(recentNodes) > 0 {
				cardChildren = append(cardChildren,
					appui.SectionHeader(cx, tr.T("setup.recent.title"), nil),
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
				StyleFunc: appui.Filled(colors.Background),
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

func SettingsView(host *Host, ws *Workspace) func(cx *nsgocore.Scope) nsgocore.Node {
	return func(cx *nsgocore.Scope) nsgocore.Node {
		bindHostTheme(cx, host)

		svc := host.svc
		initCat, initPlugin := host.ConsumePendingSettingsRoute()
		mobileInitCat := initCat
		if initCat == "" {
			initCat = "appearance"
		}
		categorySig := nsgocore.NewSignal(cx, initCat)
		mobileCatSig := nsgocore.NewSignal(cx, mobileInitCat)
		querySig := nsgocore.NewSignal(cx, "")
		sidebarOpenSig := nsgocore.NewSignal(cx, true)
		historySig := nsgocore.NewSignalFunc(cx, []string{initCat}, nil)
		historyIdxSig := nsgocore.NewSignal(cx, 0)

		selectCategory := func(id string) {
			cur := categorySig.Get()
			if cur == id {
				return
			}
			hist := historySig.Get()
			idx := historyIdxSig.Get()
			if idx < len(hist)-1 {
				hist = append([]string(nil), hist[:idx+1]...)
			} else {
				hist = append([]string(nil), hist...)
			}
			hist = append(hist, id)
			historySig.Set(hist)
			historyIdxSig.Set(len(hist) - 1)
			categorySig.Set(id)
		}
		canGoBack := func() bool { return historyIdxSig.Get() > 0 }
		canGoForward := func() bool { return historyIdxSig.Get() < len(historySig.Get())-1 }
		goHistory := func(delta int) {
			hist := historySig.Get()
			next := historyIdxSig.Get() + delta
			if next < 0 || next >= len(hist) {
				return
			}
			historyIdxSig.Set(next)
			categorySig.Set(hist[next])
			querySig.Set("")
		}

		themeModeSig := nsgocore.NewSignal(cx, defaultIfEmpty(svc.GetTheme(), core.ThemeSystem))
		langSig := nsgocore.NewSignal(cx, defaultIfEmpty(svc.GetLanguage(), "system"))
		importModeSig := nsgocore.NewSignal(cx, defaultIfEmpty(svc.GetImportMode(), core.ImportModeCopy))
		crossLibCfg := svc.GetCrossLibrarySettings()
		crossLibPromptSig := nsgocore.NewSignal(cx, crossLibCfg.AlwaysPrompt == nil || *crossLibCfg.AlwaysPrompt)
		crossLibActionSig := nsgocore.NewSignal(cx, crossLibCfg.DefaultAction)
		crossLibSyncSig := nsgocore.NewSignal(cx, crossLibCfg.DefaultLinkSync)
		crossLibMoveSig := nsgocore.NewSignal(cx, crossLibCfg.MoveSourceBehavior)
		saveCrossLibCfg := func() {
			p := crossLibPromptSig.Get()
			_ = svc.SetCrossLibrarySettings(core.CrossLibrarySettings{
				DefaultAction:      crossLibActionSig.Get(),
				DefaultLinkSync:    crossLibSyncSig.Get(),
				MoveSourceBehavior: crossLibMoveSig.Get(),
				AlwaysPrompt:       &p,
			})
		}
		vibrancySig := nsgocore.NewSignal(cx, svc.GetVibrancyEnabled())
		lightweightSig := nsgocore.NewSignal(cx, svc.GetLightweightModeEnabled())
		restoreLastWindowsSig := nsgocore.NewSignal(cx, svc.GetRestoreLastWindows())
		initialNet := svc.GetNetworkSettings()
		if strings.TrimSpace(initialNet.ProxyMode) == "" {
			initialNet.ProxyMode = core.ProxyModeSystem
		}
		proxyModeSig := nsgocore.NewSignal(cx, initialNet.ProxyMode)
		customProxySig := nsgocore.NewSignal(cx, initialNet.CustomProxy)
		proxyErrSig := nsgocore.NewSignal(cx, "")
		pluginsSig := nsgocore.NewSignalFunc[[]core.InstalledPlugin](cx, loadDisplayPlugins(host, svc), nil)
		pluginStateTick := nsgocore.NewSignal(cx, 0)
		selectedPluginID := nsgocore.NewSignal(cx, initPlugin)
		uninstallTarget := nsgocore.NewSignalFunc[*core.InstalledPlugin](cx, nil, nil)
		dropStatus := nsgocore.NewSignal(cx, pluginDropStatus{})

		initialShortcuts := core.DefaultShortcutSettings()
		if svc != nil {
			initialShortcuts = svc.GetShortcutSettings()
		}
		shortcutsSig := nsgocore.NewSignalFunc(cx, initialShortcuts, nil)
		editShortcutID := nsgocore.NewSignal(cx, "")
		draftAccel := nsgocore.NewSignal(cx, "")
		conflictID := nsgocore.NewSignal(cx, "")
		captureRef := &nsgocore.Ref{}
		themeState := newThemeSettingsState(cx, host)
		aiProvidersState := newAIProvidersSettingsState(cx, svc)
		mcpState := newMCPSettingsState(cx, svc)
		settingsToaster := ui.NewToaster(cx)
		pluginUI := newPluginUIState(cx)
		pluginUI.toaster = settingsToaster

		cx.Effect(func() {
			cat := categorySig.Get()
			if cat != "themes" && themeState.editingPage.Get() {
				themeState.activePicker.Set("")
				themeState.editingPage.Set(false)
			}
			if cat != "ai-providers" && aiProvidersState.selectedProviderID.Get() != "" {
				aiProvidersState.selectedProviderID.Set("")
			}
			if cat != "mcp" && (mcpState.selectedAgent.Get() != "" || mcpState.selectedPluginID.Get() != "") {
				mcpState.selectedAgent.Set("")
				mcpState.selectedPluginID.Set("")
			}
			if cat != "plugins" && selectedPluginID.Get() != "" {
				selectedPluginID.Set("")
			}
			if cat != "plugins" && pluginUI.openMenuID.Get() != "" {
				pluginUI.openMenuID.Set("")
			}
		})

		cx.Effect(func() {
			if editShortcutID.Get() != "" {
				captureRef.Focus()
			}
		})

		activeSubpageBack := func() (func(), bool) {
			switch categorySig.Get() {
			case "themes":
				if themeState.editingPage.Get() {
					return func() {
						themeState.activePicker.Set("")
						themeState.editingPage.Set(false)
					}, true
				}
			case "ai-providers":
				if aiProvidersState.selectedProviderID.Get() != "" {
					return func() { aiProvidersState.selectedProviderID.Set("") }, true
				}
			case "mcp":
				if mcpState.selectedAgent.Get() != "" {
					return func() { mcpState.selectedAgent.Set("") }, true
				}
				if mcpState.selectedPluginID.Get() != "" {
					return func() { mcpState.selectedPluginID.Set("") }, true
				}
			case "plugins":
				if selectedPluginID.Get() != "" {
					return func() { selectedPluginID.Set("") }, true
				}
			}
			return nil, false
		}
		var subpageBack appui.PredictiveBack
		if host != nil && host.IsMobile() {
			popSubpage := func() bool {
				if fn, ok := activeSubpageBack(); ok {
					fn()
					return true
				}
				if mobileCatSig.Get() != "" {
					mobileCatSig.Set("")
					querySig.Set("")
					return true
				}
				return false
			}
			subpageBack = appui.BindBack(cx, appui.BackHandlerSpec{
				Takes: func() bool {
					if _, ok := activeSubpageBack(); ok {
						return true
					}
					return mobileCatSig.Get() != ""
				},
				OnBack: popSubpage,
			})
			if ws != nil {
				unregister := ws.registerMobileSubpageBack(popSubpage)
				cx.Cleanup(unregister)
			}
		}

		unsub := host.Subscribe(func(name string, payload any) {
			if name == core.ShortcutsChangedEvent && svc != nil {
				shortcutsSig.Set(svc.GetShortcutSettings())
			}
			if name == core.NetworkSettingsChangedEvent && svc != nil {
				host.Post(func() {
					ns := svc.GetNetworkSettings()
					if strings.TrimSpace(ns.ProxyMode) == "" {
						ns.ProxyMode = core.ProxyModeSystem
					}
					proxyModeSig.Set(ns.ProxyMode)
					customProxySig.Set(ns.CustomProxy)
				})
			}
			if name == "plugin:changed" && svc != nil {
				host.Post(func() {
					pluginsSig.Set(loadDisplayPlugins(host, svc))
					pluginStateTick.Set(pluginStateTick.Get() + 1)
				})
			}
			if name == "settings:navigate" {
				if route, ok := payload.(map[string]string); ok {
					host.Post(func() {
						if cat := route["category"]; cat != "" {
							selectCategory(cat)
						}
						if pid := route["pluginId"]; pid != "" {
							selectedPluginID.Set(pid)
						}
					})
				}
			}
		})
		cx.Cleanup(unsub)

		return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
			shortcutGroups := buildShortcutSettingsGroups(tr, svc, shortcutsSig, editShortcutID, draftAccel, conflictID)

			appearanceItems := []ui.SettingsItem{
				{
					ID:    "theme-mode",
					Title: tr.T("settings.appearance.themeTitle"),
					Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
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
					ID:          "vibrancy",
					Title:       tr.T("settings.vibrancy.enable"),
					Description: tr.T("settings.vibrancy.enableDescription"),
					Control: appSwitch(cx, host, ws, "settings-vibrancy", vibrancySig.Get, func(v bool) {
						vibrancySig.Set(v)
						_ = svc.SetVibrancyEnabled(v)
					}),
				},
			}
			appearanceItems = append(appearanceItems,
				ui.SettingsItem{
					ID:          "variant-display",
					Title:       tr.T("settings.appearance.variantDisplay"),
					Description: tr.T("settings.appearance.variantDisplayDescription"),
					Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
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
					ID:          "variant-style",
					Title:       tr.T("settings.appearance.variantStyle"),
					Description: tr.T("settings.appearance.variantStyleDescription"),
					Keywords:    []string{"page group", "variant", "collage", "stack", "cover", "animation", "页面组", "样式", "拼图", "叠放", "封面", "动画"},
					Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
						TestID: "settings-variant-style",
						Value:  func() string { return host.prefs.Get().VariantStyleMode },
						Options: []ui.Option[string]{
							{Value: VariantStyleCover, Label: tr.T("settings.appearance.variantStyleCover")},
							{Value: VariantStyleCollage, Label: tr.T("settings.appearance.variantStyleCollage")},
						},
						OnChange: func(v string) {
							updateSettingsPrefs(host, ws, func(p *Prefs) { p.VariantStyleMode = v })
						},
					}),
				},
				ui.SettingsItem{
					ID:          "folder-display",
					Title:       tr.T("settings.appearance.folderDisplay"),
					Description: tr.T("settings.appearance.folderDisplayDescription"),
					Keywords:    []string{"folder", "subfolder", "canvas", "scroll", "strip", "文件夹", "子文件夹", "画布", "滚动"},
					Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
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
					Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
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
					ID:          "ui-style",
					Title:       tr.T("settings.appearance.uiStyle"),
					Description: tr.T("settings.appearance.uiStyleDescription"),
					Keywords:    []string{"ui", "style", "native", "default", "context", "menu", "风格", "样式", "原生", "默认", "控件"},
					Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
						TestID: "settings-ui-style",
						Value:  func() string { return host.prefs.Get().UIStyleMode },
						Options: []ui.Option[string]{
							{Value: UIStyleDefault, Label: tr.T("settings.appearance.uiStyleDefault")},
							{Value: UIStyleNative, Label: tr.T("settings.appearance.uiStyleNative")},
						},
						OnChange: func(v string) {
							updateSettingsPrefs(host, ws, func(p *Prefs) { p.UIStyleMode = v })
						},
					}),
				},
				ui.SettingsItem{
					ID:          "motion-mode",
					Title:       tr.T("settings.appearance.motion"),
					Description: tr.T("settings.appearance.motionDescription"),
					Keywords:    []string{"motion", "animation", "reduce", "effect", "default", "system", "动态", "动画", "减弱", "开启", "默认", "系统"},
					Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
						TestID: "settings-motion-mode",
						Value:  func() string { return host.prefs.Get().MotionMode },
						Options: []ui.Option[string]{
							{Value: MotionDefault, Label: tr.T("settings.appearance.motionDefault")},
							{Value: MotionEnabled, Label: tr.T("settings.appearance.motionEnabled")},
							{Value: MotionReduced, Label: tr.T("settings.appearance.motionReduced")},
						},
						OnChange: func(v string) {
							updateSettingsPrefs(host, ws, func(p *Prefs) { p.MotionMode = v })
						},
					}),
				},
				ui.SettingsItem{
					ID:    "language",
					Title: tr.T("settings.language.title"),
					Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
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
					Icon:  settingsCatIcon(icons.SlidersHorizontal),
					Groups: []ui.SettingsGroup{
						{
							ID:    "layout",
							Title: tr.T("settings.shellLayout.title"),
							Items: []ui.SettingsItem{
								{
									ID:          "shell-layout",
									Title:       tr.T("settings.shellLayout.title"),
									Description: tr.T("settings.shellLayout.description"),
									Keywords:    []string{"layout", "inset", "framed", "plain", "corner", "radius", "pond", "布局", "内嵌", "圆角", "外框", "平铺"},
									Stacked:     true,
									Content:     renderShellLayoutPicker(cx, host, ws, tr),
								},
								{
									ID:          "plugin-panels-floating",
									Title:       tr.T("settings.pluginPanelsFloating.title"),
									Description: tr.T("settings.pluginPanelsFloating.description"),
									Keywords:    []string{"floating", "docked", "panel", "plugin", "canvas", "浮动", "固定", "面板", "插件"},
									Control: appSwitch(cx, host, ws, "settings-plugin-panels-floating", func() bool {
										if pref := host.prefs.Get().PluginPanelsFloating; pref != nil {
											return *pref
										}
										return false
									}, func(v bool) {
										val := v
										updateSettingsPrefs(host, ws, func(p *Prefs) {
											p.PluginPanelsFloating = &val
										})
									}),
								},
								{
									ID:          "preview-show-filmstrip",
									Title:       tr.T("settings.previewShowFilmstrip.title"),
									Description: tr.T("settings.previewShowFilmstrip.description"),
									Keywords:    []string{"preview", "filmstrip", "thumbnail", "strip", "预览", "胶卷", "缩略图"},
									Control: appSwitch(cx, host, ws, "settings-preview-show-filmstrip", func() bool {
										if pref := host.prefs.Get().PreviewShowFilmstrip; pref != nil {
											return *pref
										}
										return true
									}, func(v bool) {
										val := v
										updateSettingsPrefs(host, ws, func(p *Prefs) {
											p.PreviewShowFilmstrip = &val
										})
									}),
								},
							},
						},
						{
							ID:    "theme",
							Title: tr.T("settings.appearance.title"),
							Items: appearanceItems,
						},
					},
				},
				buildThemesSettingsCategory(cx, host, ws, tr, themeState),
				{
					ID:    "general",
					Title: tr.T("settings.nav.general"),
					Icon:  settingsCatIcon(icons.HardDrive),
					Groups: []ui.SettingsGroup{
						{
							ID:    "general-group",
							Title: tr.T("settings.general"),
							Items: []ui.SettingsItem{
								{
									ID:          "import-mode",
									Title:       tr.T("settings.importMode.title"),
									Description: tr.T("settings.importMode.description"),
									Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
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
									Control: appSwitch(cx, host, ws, "settings-show-names", func() bool { return host.prefs.Get().ShowNames }, func(v bool) {
										updateSettingsPrefs(host, ws, func(p *Prefs) { p.ShowNames = v })
									}),
								},
								{
									ID:    "include-subfolders",
									Title: tr.T("workspace.includeSubfolders"),
									Control: appSwitch(cx, host, ws, "settings-include-subfolders", func() bool { return host.prefs.Get().IncludeSubs }, func(v bool) {
										updateSettingsPrefs(host, ws, func(p *Prefs) { p.IncludeSubs = v })
									}),
								},
								{
									ID:          "record-import-url",
									Title:       tr.T("settings.recordURL.title"),
									Description: tr.T("settings.recordURL.description"),
									Control: appSwitch(cx, host, ws, "settings-record-url", func() bool { return host.prefs.Get().RecordImportURL }, func(v bool) {
										updateSettingsPrefs(host, ws, func(p *Prefs) { p.RecordImportURL = v })
									}),
								},
								{
									ID:          "cross-lib-always-prompt",
									Title:       tr.T("crossLibrary.settingsAlwaysPrompt"),
									Description: tr.T("crossLibrary.settingsDesc"),
									Control: appSwitch(cx, host, ws, "settings-cross-lib-prompt", crossLibPromptSig.Get, func(v bool) {
										crossLibPromptSig.Set(v)
										saveCrossLibCfg()
									}),
								},
								{
									ID:    "cross-lib-default-action",
									Title: tr.T("crossLibrary.settingsDefaultAction"),
									Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
										TestID: "settings-cross-lib-action",
										Value:  crossLibActionSig.Get,
										Options: []ui.Option[string]{
											{Value: core.CrossLibraryActionMove, Label: tr.T("crossLibrary.actionMove")},
											{Value: core.CrossLibraryActionCopy, Label: tr.T("crossLibrary.actionCopy")},
											{Value: core.CrossLibraryActionLink, Label: tr.T("crossLibrary.actionLink")},
										},
										OnChange: func(v string) {
											crossLibActionSig.Set(v)
											saveCrossLibCfg()
										},
									}),
								},
								{
									ID:    "cross-lib-default-sync",
									Title: tr.T("crossLibrary.settingsDefaultSync"),
									Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
										TestID: "settings-cross-lib-sync",
										Value:  crossLibSyncSig.Get,
										Options: []ui.Option[string]{
											{Value: core.LinkSyncModeBidirectional, Label: tr.T("crossLibrary.syncBidirectional")},
											{Value: core.LinkSyncModeLocal, Label: tr.T("crossLibrary.syncLocal")},
										},
										OnChange: func(v string) {
											crossLibSyncSig.Set(v)
											saveCrossLibCfg()
										},
									}),
								},
								{
									ID:    "cross-lib-move-source",
									Title: tr.T("crossLibrary.settingsMoveSource"),
									Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
										TestID: "settings-cross-lib-move-source",
										Value:  crossLibMoveSig.Get,
										Options: []ui.Option[string]{
											{Value: core.MoveSourceBehaviorTrash, Label: tr.T("crossLibrary.moveToTrash")},
											{Value: core.MoveSourceBehaviorDelete, Label: tr.T("crossLibrary.moveDeletePermanent")},
										},
										OnChange: func(v string) {
											crossLibMoveSig.Set(v)
											saveCrossLibCfg()
										},
									}),
								},
								{
									ID:          "enable-touch-gestures",
									Title:       tr.T("settings.touchGestures.title"),
									Description: tr.T("settings.touchGestures.description"),
									Keywords:    []string{"touch", "gesture", "finger", "touchscreen", "触摸", "触控", "手势"},
									Control: appSwitch(cx, host, ws, "settings-touch-gestures", func() bool { return host.prefs.Get().EnableTouchGestures }, func(v bool) {
										updateSettingsPrefs(host, ws, func(p *Prefs) { p.EnableTouchGestures = v })
									}),
								},
								{
									ID:          "privacy-mode",
									Title:       tr.T("settings.privacyMode.title"),
									Description: tr.T("settings.privacyMode.description"),
									Keywords:    []string{"privacy", "blur", "mosaic", "record", "screen", "hide", "私密", "隐私", "模糊", "马赛克", "录屏", "遮挡"},
									Control: appSwitch(cx, host, ws, "settings-privacy-mode", func() bool { return host.prefs.Get().PrivacyMode }, func(v bool) {
										updateSettingsPrefs(host, ws, func(p *Prefs) { p.PrivacyMode = v })
									}),
								},
								{
									ID:          "lightweight-mode",
									Title:       tr.T("settings.lightweight.enable"),
									Description: tr.T("settings.lightweight.description"),
									Control: appSwitch(cx, host, ws, "settings-lightweight-mode", lightweightSig.Get, func(v bool) {
										lightweightSig.Set(v)
										_ = svc.SetLightweightModeEnabled(v)
									}),
								},
								{
									ID:          "restore-last-windows",
									Title:       tr.T("settings.restoreWindows.title"),
									Description: tr.T("settings.restoreWindows.description"),
									Control: appSwitch(cx, host, ws, "settings-restore-last-windows", restoreLastWindowsSig.Get, func(v bool) {
										restoreLastWindowsSig.Set(v)
										_ = svc.SetRestoreLastWindows(v)
									}),
								},
							},
						},
						{
							ID:    "network-group",
							Title: tr.T("settings.network.title"),
							Items: []ui.SettingsItem{
								{
									ID:          "proxy-mode",
									Title:       tr.T("settings.network.proxyMode"),
									Description: tr.T("settings.network.proxyModeDesc"),
									Keywords:    []string{"network", "proxy", "system", "direct", "custom", "代理", "网络", "直连", "系统代理"},
									Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
										TestID: "settings-proxy-mode",
										Value:  proxyModeSig.Get,
										Options: []ui.Option[string]{
											{Value: core.ProxyModeSystem, Label: tr.T("settings.network.modeSystem")},
											{Value: core.ProxyModeDirect, Label: tr.T("settings.network.modeDirect")},
											{Value: core.ProxyModeCustom, Label: tr.T("settings.network.modeCustom")},
										},
										OnChange: func(v string) {
											proxyModeSig.Set(v)
											proxyErrSig.Set("")
											if v == core.ProxyModeCustom && strings.TrimSpace(customProxySig.Get()) == "" {
												return
											}
											if err := svc.SetNetworkSettings(core.NetworkSettings{
												ProxyMode:   v,
												CustomProxy: customProxySig.Get(),
											}); err != nil {
												proxyErrSig.Set(err.Error())
											}
										},
									}),
								},
								{
									ID:      "proxy-detail",
									Title:   tr.T("settings.network.customProxyLabel"),
									Stacked: true,
									Content: nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
										colors := ui.ColorsOf(cx)
										mode := proxyModeSig.Get()
										active := svc.ResolveActiveProxyForURL("https://huggingface.co")
										statusLine := fmt.Sprintf("%s: %s", tr.T("settings.network.activeProxy"), active)
										if active == "direct" {
											statusLine = fmt.Sprintf("%s: %s", tr.T("settings.network.activeProxy"), tr.T("settings.network.direct"))
										}
										children := []nsgocore.Node{
											appui.Text(statusLine, 12, ui.Regular, colors.Muted),
										}
										if mode == core.ProxyModeCustom {
											children = append(children, nsgocore.View{
												Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
												Children: []nsgocore.Node{
													appui.Input(appui.InputSpec{
														TestID:      "settings-custom-proxy-input",
														Placeholder: tr.T("settings.network.customProxyPlaceholder"),
														Value:       customProxySig.Get,
														Width:       260,
														OnChange: func(v string) {
															customProxySig.Set(v)
															proxyErrSig.Set("")
														},
													}),
													appui.SmallButton(ui.ButtonPrimary, "settings-custom-proxy-apply", tr.T("settings.mobile.applyPort"), icons.Check, func() {
														if err := svc.SetNetworkSettings(core.NetworkSettings{
															ProxyMode:   core.ProxyModeCustom,
															CustomProxy: customProxySig.Get(),
														}); err != nil {
															proxyErrSig.Set(err.Error())
															return
														}
														proxyErrSig.Set("")
													}),
												},
											})
										}
										if errMsg := proxyErrSig.Get(); errMsg != "" {
											children = append(children, appui.Text(errMsg, 12, ui.Regular, colors.Danger))
										}
										return nsgocore.View{
											Style:    nsgocore.Style{Gap: 6},
											Children: children,
										}
									}),
								},
							},
						},
					},
				},
				{
					ID:    "performance",
					Title: tr.T("settings.performance"),
					Icon:  settingsCatIcon(icons.Gauge),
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
									Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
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
									Control: appSwitch(cx, host, ws, "settings-perf-transitions", func() bool { return host.prefs.Get().EnableTransitions }, func(v bool) {
										updateSettingsPrefs(host, ws, func(p *Prefs) {
											p.EnableTransitions = v
											p.PerfProfile = detectPerfProfile(*p)
										})
									}),
								},
								{
									ID:          "perf-scroll-placeholder",
									Title:       tr.T("settings.perfScrollPlaceholder.title"),
									Description: tr.T("settings.perfScrollPlaceholder.description"),
									Keywords:    []string{"scroll", "fast", "placeholder", "color", "throttle", "滚动", "色块", "占位", "优化"},
									Control: appSwitch(cx, host, ws, "settings-perf-scroll-placeholder", func() bool { return host.prefs.Get().PerfScrollPlaceholder }, func(v bool) {
										updateSettingsPrefs(host, ws, func(p *Prefs) {
											p.PerfScrollPlaceholder = v
											p.PerfProfile = detectPerfProfile(*p)
										})
									}),
								},
								{
									ID:          "perf-scroll-placeholder-style",
									Title:       tr.T("settings.perfScrollPlaceholderStyle.title"),
									Description: tr.T("settings.perfScrollPlaceholderStyle.description"),
									Keywords:    []string{"placeholder", "color", "dominant", "skeleton", "主色", "骨架", "色块"},
									Control: appui.StyledSelect(cx, appui.SelectSpec[string]{
										TestID: "settings-perf-scroll-placeholder-style",
										Value:  func() string { return host.prefs.Get().PerfScrollPlaceholderStyle },
										Options: []ui.Option[string]{
											{Value: ScrollPlaceholderDominant, Label: tr.T("settings.perfScrollPlaceholderStyle.dominant")},
											{Value: ScrollPlaceholderSkeleton, Label: tr.T("settings.perfScrollPlaceholderStyle.skeleton")},
										},
										OnChange: func(v string) {
											updateSettingsPrefs(host, ws, func(p *Prefs) {
												p.PerfScrollPlaceholderStyle = v
											})
										},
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
									Control: appSwitch(cx, host, ws, "settings-perf-release-pixels", func() bool { return host.prefs.Get().PerfReleasePixels }, func(v bool) {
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
									Control: appSwitch(cx, host, ws, "settings-perf-idle-cache-trim", func() bool { return host.prefs.Get().PerfIdleCacheTrim }, func(v bool) {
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
									Control: appui.StyledSelect(cx, appui.SelectSpec[int]{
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
									Control: appui.StyledSelect(cx, appui.SelectSpec[int]{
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
									Control: appSwitch(cx, host, ws, "settings-perf-memory-reclaim", func() bool { return host.prefs.Get().PerfMemoryReclaim }, func(v bool) {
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
									Control: appui.StyledSelect(cx, appui.SelectSpec[int]{
										TestID: "settings-perf-memory-limit-mb",
										Value:  func() int { return host.prefs.Get().PerfMemoryLimitMB },
										Options: []ui.Option[int]{
											{Value: 256, Label: "256 MB"},
											{Value: 384, Label: "384 MB"},
											{Value: 512, Label: "512 MB"},
											{Value: 1024, Label: "1 GB"},
											{Value: 2048, Label: "2 GB"},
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
					Icon:   settingsCatIcon(icons.Keyboard),
					Groups: shortcutGroups,
				},
				{
					ID:    "plugins",
					Title: tr.T("settings.nav.plugins"),
					Icon:  settingsCatIcon(icons.Sparkles),
					Groups: []ui.SettingsGroup{
						{
							ID: "plugin-list",
							Items: []ui.SettingsItem{
								{
									ID:          "plugins-installed",
									Title:       tr.T("settings.plugins.title"),
									Description: tr.T("settings.plugins.description"),
									Keywords:    []string{"plugin", "plugins", "extension", "install", "插件", "安装", "自定义", "刷新"},
									Stacked:     true,
									Content: nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
										return renderPluginsSectionWithState(cx, host, svc, tr, pluginsSig, selectedPluginID, uninstallTarget, dropStatus, pluginStateTick, pluginUI, false)
									}),
								},
							},
						},
					},
				},
				renderMobileSettingsCategory(cx, host, ws, tr),
				renderAIProvidersSettingsCategory(cx, host, ws, tr, aiProvidersState),
				renderMCPSettingsCategory(cx, host, ws, tr, mcpState, pluginsSig),
				{
					ID:    "data",
					Title: tr.T("settings.nav.data"),
					Icon:  settingsCatIcon(icons.Terminal),
					Groups: []ui.SettingsGroup{
						{
							ID:    "data-storage",
							Title: tr.T("settings.data.title"),
							Items: []ui.SettingsItem{
								{
									ID:       "open-user-data",
									Title:    tr.T("settings.data.appDataFolderTitle"),
									Keywords: []string{"data", "storage", "folder", "app", "数据", "目录"},
									Content: settingsActionRow(
										cx,
										tr.T("settings.data.appDataFolderTitle"),
										tr.T("settings.data.appDataFolderDesc"),
										svc.GetUserDataDir(),
										appui.OutlineButton("settings-open-userdata", tr.T("settings.data.openAppDataFolder"), icons.FolderOpen, func() { _ = svc.OpenUserDataFolder() }),
									),
								},
								{
									ID:       "open-plugins-data",
									Title:    tr.T("settings.data.pluginsFolderTitle"),
									Keywords: []string{"plugins", "folder", "storage", "插件", "目录"},
									Content: settingsActionRow(
										cx,
										tr.T("settings.data.pluginsFolderTitle"),
										tr.T("settings.data.pluginsFolderDesc"),
										svc.GetPluginsDir(),
										appui.OutlineButton("settings-open-plugins-data", tr.T("settings.data.openPluginsFolder"), icons.FolderOpen, func() { _ = svc.OpenPluginsFolder() }),
									),
								},
								{
									ID:      "open-logs-window",
									Title:   tr.T("logs.title"),
									Control: appui.OutlineButton("settings-open-logs", tr.T("settings.storage.open"), icons.Terminal, func() { _ = svc.OpenLogsWindow() }),
								},
								{
									ID:       "open-plugin-monitor-window",
									Title:    tr.T("pluginMonitor.title"),
									Keywords: []string{"plugin", "monitor", "memory", "devtools", "wasm", "插件", "监控", "内存", "调试"},
									Control:  appui.OutlineButton("settings-open-plugin-monitor", tr.T("settings.storage.open"), icons.Gauge, func() { _ = svc.OpenPluginMonitorWindow() }),
								},
							},
						},
					},
				},
			}

			recorderDialog := renderShortcutRecorderDialog(cx, host, ws, tr, svc, shortcutsSig, editShortcutID, draftAccel, conflictID, captureRef)
			uninstallDialog := renderPluginUninstallDialog(cx, host, svc, tr, pluginsSig, selectedPluginID, uninstallTarget, pluginStateTick)
			customPluginDialog := renderCustomPluginDialog(cx, host, svc, tr, pluginUI, pluginsSig, dropStatus, pluginStateTick)
			mcpTrashConfirmDialog := renderMCPTrashConfirmDialog(cx, host, tr, svc, mcpState)
			mcpPortConflictDialog := renderMCPPortConflictDialog(cx, host, ws, tr, svc, mcpState)

			var subpage *settingsSubpage
			if categorySig.Get() == "themes" && themeState.editingPage.Get() {
				subpage = &settingsSubpage{
					ParentTitle: tr.T("settings.nav.themes"),
					Title:       tr.T("settings.themes.editTheme"),
					BackTestID:  "settings-theme-editor-back",
					BackLabel:   tr.T("common.back"),
					OnBack: func() {
						themeState.activePicker.Set("")
						themeState.editingPage.Set(false)
					},
				}
			} else if categorySig.Get() == "ai-providers" && aiProvidersState.selectedProviderID.Get() != "" {
				subpage = &settingsSubpage{
					ParentTitle: tr.T("settings.nav.aiProviders"),
					Title:       aiProvidersState.activeProviderTitle(tr),
					BackTestID:  "settings-ai-provider-back",
					BackLabel:   tr.T("common.back"),
					OnBack: func() {
						aiProvidersState.selectedProviderID.Set("")
					},
				}
			} else if categorySig.Get() == "mcp" && mcpState.selectedAgent.Get() != "" {
				subpage = &settingsSubpage{
					ParentTitle: tr.T("settings.nav.mcp"),
					Title:       mcpState.activeAgentTitle(tr),
					BackTestID:  "settings-mcp-agent-back",
					BackLabel:   tr.T("common.back"),
					OnBack: func() {
						mcpState.selectedAgent.Set("")
					},
				}
			} else if categorySig.Get() == "mcp" && mcpState.selectedPluginID.Get() != "" {
				subpage = &settingsSubpage{
					ParentTitle: tr.T("settings.nav.mcp"),
					Title:       mcpState.activePluginTitle(tr, pluginsSig.Get()),
					BackTestID:  "settings-mcp-plugin-back",
					BackLabel:   tr.T("common.back"),
					OnBack: func() {
						mcpState.selectedPluginID.Set("")
					},
				}
			} else if categorySig.Get() == "plugins" && selectedPluginID.Get() != "" {
				title := selectedPluginID.Get()
				for _, pl := range pluginsSig.Get() {
					if pl.ID == title && pl.Name != "" {
						title = pl.Name
						break
					}
				}
				subpage = &settingsSubpage{
					ParentTitle: tr.T("settings.nav.plugins"),
					Title:       title,
					BackTestID:  "plugin-detail-back",
					BackLabel:   tr.T("settings.plugins.backToList"),
					OnBack: func() {
						selectedPluginID.Set("")
					},
				}
			}

			var headerTrailing nsgocore.Node
			if categorySig.Get() == "mcp" && strings.TrimSpace(querySig.Get()) == "" && mcpState.selectedAgent.Get() == "" && mcpState.selectedPluginID.Get() == "" && svc != nil {
				headerTrailing = nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
					_ = mcpState.revSig.Get()
					st := svc.GetMCPStatus()
					if !st.Enabled {
						return settingsStatusPill(cx, tr.T("settings.mcp.statusStopped"), false)
					}
					if !st.Running {
						conflictPort := st.Port
						return settingsDangerActionPill(cx, "settings-mcp-port-conflict-pill", tr.Tf("settings.mcp.statusPortConflict", map[string]any{"port": conflictPort}), func() {
							mcpState.openPortConflict(svc, conflictPort)
						})
					}
					return settingsStatusPill(cx, tr.Tf("settings.mcp.statusRunning", map[string]any{"port": st.Port}), true)
				})
			}

			return layoutFor(host).RenderSettingsView(cx, host, ws, tr, settingsShellParams{
				Categories:     categories,
				Category:       categorySig,
				MobileCategory: mobileCatSig,
				ThemeMode:      themeModeSig,
				Lang:           langSig,
				PluginCount:    func() int { return len(pluginsSig.Get()) },
				Query:          querySig,
				SidebarOpen:    sidebarOpenSig,
				Subpage:        subpage,
				SubpageBack:    subpageBack,
				HeaderTrailing: headerTrailing,
				CanGoBack:      canGoBack,
				CanGoForward:   canGoForward,
				OnGoBack:       func() { goHistory(-1) },
				OnGoForward:    func() { goHistory(1) },
				OnSelectNav:    selectCategory,
				MCPRunning: func() bool {
					_ = mcpState.revSig.Get()
					if svc == nil {
						return false
					}
					st := svc.GetMCPStatus()
					return st.Enabled && st.Running
				},
				Dialogs: []nsgocore.Node{recorderDialog, uninstallDialog, customPluginDialog, mcpTrashConfirmDialog, mcpPortConflictDialog, ui.Toasts{Toaster: settingsToaster, Placement: ui.ToastBottomEnd}},
			})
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
			appui.Textf(func() string {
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
							return appui.Text(tr.T("settings.shortcuts.recording"), 13, ui.Regular, colors.Muted)
						}
						return appui.Text(disp, 15, ui.Semibold, colors.Text)
					}),
				},
			},
			appui.Text(tr.T("settings.shortcuts.editHint"), 11, ui.Regular, colors.Muted),
			nsgocore.Show{
				When: func() bool { return conflictID.Get() != "" },
				Then: func(*nsgocore.Scope) nsgocore.Node {
					return appui.Textf(func() string {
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
					return settingsKeycapBadge(cx, disp)
				}
				return settingsKeycapButton(cx, "shortcut-edit-"+d.ID, disp, func() bool {
					return editID.Get() == d.ID
				}, func() {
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
				StyleFunc: appui.Filled(colors.Background),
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
							appui.StyledSelect(cx, appui.SelectSpec[string]{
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
									appui.SmallButton(ui.ButtonOutline, "logs-plugin-monitor", tr.T("pluginMonitor.title"), icons.Gauge, func() {
										if svc != nil {
											_ = svc.OpenPluginMonitorWindow()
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
						Empty: appui.EmptyState(cx, icons.Terminal, tr.T("logs.empty"), "", "", nil, "logs-empty"),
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
												appui.Text(e.Category, 11, ui.Semibold, colors.Accent),
												appui.Text(e.Timestamp, 11, ui.Regular, colors.Muted),
											},
										},
										appui.Text(e.Message, 13, ui.Medium, colors.Text),
										nsgocore.Show{
											When: func() bool { return e.Detail != "" },
											Then: func(*nsgocore.Scope) nsgocore.Node {
												return appui.Text(e.Detail, 11, ui.Regular, colors.Muted)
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
				StyleFunc: appui.Filled(colors.Background),
				Children: []nsgocore.Node{
					icons.Node(icons.Sparkles, 32, colors.Accent),
					appui.Text("Bowerbird", 20, ui.Bold, colors.Text),
					appui.Text(tr.T("settings.aboutText"), 13, ui.Regular, colors.Muted),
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
