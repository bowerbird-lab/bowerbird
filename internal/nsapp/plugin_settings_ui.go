package nsapp

import (
	"fmt"
	"slices"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/internal/plugin"
	"bowerbird/pkg/ingest"
	appui "bowerbird/pkg/ui"
	"github.com/owocc/bowerbird/shared/icons"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func pluginDeclaredGrants(m core.PluginManifest) []string {
	var grants []string
	if len(m.Permissions.Network) > 0 {
		grants = append(grants, "network")
	}
	if slices.Contains(m.Permissions.Assets, "read") {
		grants = append(grants, "assets.read")
	}
	if slices.Contains(m.Permissions.Assets, "write") {
		grants = append(grants, "assets.write")
	}
	return grants
}

func pluginGrantLabel(tr *i18n.Bundle, m core.PluginManifest, capability string) string {
	switch capability {
	case "network":
		base := tr.T("settings.plugins.allowNetwork")
		if len(m.Permissions.Network) > 0 {
			return fmt.Sprintf("%s (%s)", base, strings.Join(m.Permissions.Network, ", "))
		}
		return base
	case "assets.read":
		return tr.T("settings.plugins.allowAssetRead")
	case "assets.write":
		return tr.T("settings.plugins.allowAssetWrite")
	default:
		return capability
	}
}

func pluginSettingControls(
	cx *nsgocore.Scope,
	host *Host,
	pl *plugin.Plugin,
	stateTick *nsgocore.Signal[int],
) []nsgocore.Node {
	if host == nil || host.pluginHost == nil || pl == nil || len(pl.Manifest.Settings) == 0 {
		return nil
	}
	colors := ui.ColorsOf(cx)
	pluginID := pl.Manifest.ID
	children := make([]nsgocore.Node, 0, len(pl.Manifest.Settings))

	for _, setting := range pl.Manifest.Settings {
		s := setting
		label := s.Label
		if label == "" {
			label = s.Key
		}
		valSig := nsgocore.NewSignal(cx, host.pluginHost.GetSetting(pluginID, s.Key))

		var control nsgocore.Node
		if strings.EqualFold(strings.TrimSpace(s.Type), "select") {
			rawOpts := s.Options
			if len(rawOpts) == 0 && s.OptionsHook != "" {
				if dynamicOpts, err := host.pluginHost.SettingOptions(pluginID, s.Key); err == nil {
					rawOpts = dynamicOpts
				}
			}
			opts := make([]ui.Option[string], 0, len(rawOpts))
			for _, opt := range rawOpts {
				lbl := opt.Label
				if lbl == "" {
					lbl = opt.Value
				}
				opts = append(opts, ui.Option[string]{Value: opt.Value, Label: lbl})
			}
			control = appui.StyledSelect(cx, appui.SelectSpec[string]{
				TestID:      "plugin-setting-" + pluginID + "-" + s.Key,
				Placeholder: s.Placeholder,
				Value:       valSig.Get,
				Options:     opts,
				Width:       220,
				OnChange: func(v string) {
					valSig.Set(v)
					host.pluginHost.SetSetting(pluginID, s.Key, v)
					if stateTick != nil {
						stateTick.Set(stateTick.Get() + 1)
					}
				},
			})
		} else {
			control = appui.Input(appui.InputSpec{
				TestID:      "plugin-setting-" + pluginID + "-" + s.Key,
				Placeholder: s.Placeholder,
				Value:       valSig.Get,
				Width:       240,
				OnChange: func(v string) {
					valSig.Set(v)
					host.pluginHost.SetSetting(pluginID, s.Key, v)
				},
			})
		}

		labelNodes := []nsgocore.Node{
			ui.Text(label, 12, ui.Medium, colors.Text),
		}
		if s.Help != "" {
			labelNodes = append(labelNodes, ui.Text(s.Help, 11, ui.Regular, colors.Muted))
		}
		children = append(children, nsgocore.View{
			Style: nsgocore.Style{
				Direction:      nsgocore.Row,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifySpaceBetween,
				Gap:            8,
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style:    nsgocore.Style{FlexGrow: 1, Gap: 2},
					Children: labelNodes,
				},
				control,
			},
		})
	}
	return children
}

func pluginPermissionControls(
	host *Host,
	tr *i18n.Bundle,
	pl *plugin.Plugin,
	stateTick *nsgocore.Signal[int],
) []nsgocore.Node {
	if host == nil || host.pluginHost == nil || pl == nil {
		return nil
	}
	grants := pluginDeclaredGrants(pl.Manifest)
	if len(grants) == 0 {
		return nil
	}
	pluginID := pl.Manifest.ID
	children := make([]nsgocore.Node, 0, len(grants))
	for _, capability := range grants {
		capName := capability
		children = append(children, appui.Checkbox(
			"plugin-grant-"+pluginID+"-"+capName,
			pluginGrantLabel(tr, pl.Manifest, capName),
			func() bool {
				if stateTick != nil {
					_ = stateTick.Get()
				}
				return host.pluginHost.HasUIGrant(pluginID, capName)
			},
			func(allowed bool) {
				host.pluginHost.SetUIGrant(pluginID, capName, allowed)
				if stateTick != nil {
					stateTick.Set(stateTick.Get() + 1)
				}
			},
		))
	}
	return children
}

func renderPluginConfigPanel(
	cx *nsgocore.Scope,
	host *Host,
	tr *i18n.Bundle,
	pl *plugin.Plugin,
	stateTick *nsgocore.Signal[int],
) nsgocore.Node {
	if host == nil || host.pluginHost == nil || pl == nil {
		return nil
	}
	settingsNodes := pluginSettingControls(cx, host, pl, stateTick)
	grantNodes := pluginPermissionControls(host, tr, pl, stateTick)
	if len(settingsNodes) == 0 && len(grantNodes) == 0 {
		return nil
	}

	children := make([]nsgocore.Node, 0, len(settingsNodes)+len(grantNodes))
	children = append(children, settingsNodes...)
	children = append(children, grantNodes...)

	return nsgocore.View{
		TestID: "plugin-config-" + pl.Manifest.ID,
		Style: nsgocore.Style{
			Padding: nsgocore.Edges{Top: 6, Right: 8, Bottom: 8, Left: 12},
			Gap:     6,
		},
		Children: children,
	}
}

func isBuiltinPlugin(p core.InstalledPlugin, runtimePl *plugin.Plugin) bool {
	if strings.HasPrefix(p.ID, "builtin.") || p.ID == "official.audio-player" {
		return true
	}
	return runtimePl != nil && runtimePl.Manifest.Builtin
}

func canUninstallPlugin(p core.InstalledPlugin, runtimePl *plugin.Plugin) bool {
	return !isBuiltinPlugin(p, runtimePl)
}

func pluginStatusBadge(tr *i18n.Bundle, p core.InstalledPlugin, runtimePl *plugin.Plugin) (string, ui.BadgeVariant) {
	if isBuiltinPlugin(p, runtimePl) {
		return tr.T("settings.plugins.builtin"), ui.BadgeAccent
	}
	if p.Enabled {
		return tr.T("settings.plugins.enabled"), ui.BadgeAccent
	}
	return tr.T("settings.plugins.disabled"), ui.BadgeNeutral
}

func lookupRuntimePlugin(host *Host, pluginID string) *plugin.Plugin {
	if host == nil || host.pluginHost == nil {
		return nil
	}
	if found, ok := host.pluginHost.Get(pluginID); ok {
		return found
	}
	return nil
}

func togglePluginEnabled(
	host *Host,
	svc *core.Service,
	pluginID string,
	enabled bool,
	pluginsSig *nsgocore.Signal[[]core.InstalledPlugin],
	stateTick *nsgocore.Signal[int],
) {
	if svc != nil {
		_ = svc.SetPluginEnabled(pluginID, enabled)
	} else if host != nil && host.pluginHost != nil {
		host.pluginHost.SetEnabled(pluginID, enabled)
	}
	if host != nil {
		host.SyncPlugins()
	}
	if svc != nil && pluginsSig != nil {
		if next, err := svc.ListInstalledPlugins(); err == nil {
			pluginsSig.Set(next)
		}
	}
	if stateTick != nil {
		stateTick.Set(stateTick.Get() + 1)
	}
}

func performPluginUninstall(
	host *Host,
	svc *core.Service,
	pluginID string,
	pluginsSig *nsgocore.Signal[[]core.InstalledPlugin],
	selectedPluginID *nsgocore.Signal[string],
	stateTick *nsgocore.Signal[int],
) {
	if svc != nil {
		_ = svc.UninstallPlugin(pluginID)
	}
	if host != nil && host.pluginHost != nil && host.pluginHost.CanUninstall(pluginID) {
		_ = host.pluginHost.Uninstall(pluginID)
	}
	if host != nil {
		host.SyncPlugins()
	}
	if svc != nil && pluginsSig != nil {
		if next, err := svc.ListInstalledPlugins(); err == nil {
			pluginsSig.Set(next)
		}
	}
	if selectedPluginID != nil && selectedPluginID.Get() == pluginID {
		selectedPluginID.Set("")
	}
	if stateTick != nil {
		stateTick.Set(stateTick.Get() + 1)
	}
}

func renderPluginIcon(cx *nsgocore.Scope, host *Host, runtimePl *plugin.Plugin, boxSize, iconSize nsgocore.Points) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	var svgFn func() *nsgocore.SVG
	if host != nil && runtimePl != nil && runtimePl.Manifest.Icon != "" && runtimePl.Dir != "" {
		if loaded := host.loadPluginSVG(runtimePl.Dir, runtimePl.Manifest.Icon); loaded != nil {
			svgFn = func() *nsgocore.SVG { return loaded }
		}
	}
	if svgFn == nil {
		svgFn = icons.Sparkles
	}

	return nsgocore.View{
		Style: nsgocore.Style{
			Width:          nsgocore.Pt(boxSize),
			Height:         nsgocore.Pt(boxSize),
			CornerRadius:   8,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			FlexShrink:     nsgocore.NoShrink,
		},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Background: ui.Alpha(colors.Accent(), 0.12),
			}
		},
		Children: []nsgocore.Node{
			ui.Icon(svgFn, iconSize, colors.Accent),
		},
	}
}

type pluginDropStatus struct {
	isError bool
	message string
}

func installDroppedPluginDirs(
	host *Host,
	svc *core.Service,
	tr *i18n.Bundle,
	uris []string,
	pluginsSig *nsgocore.Signal[[]core.InstalledPlugin],
	dropStatus *nsgocore.Signal[pluginDropStatus],
	stateTick *nsgocore.Signal[int],
) {
	if svc == nil || len(uris) == 0 {
		return
	}
	var lastInstalled *core.InstalledPlugin
	var lastErr error
	for _, raw := range uris {
		dir := ingest.NormalizeDropPath(raw)
		if dir == "" {
			continue
		}
		installed, err := svc.InstallPluginFromDir(dir)
		if err != nil {
			lastErr = err
			continue
		}
		lastInstalled = installed
	}
	if lastInstalled != nil {
		if host != nil {
			host.SyncPlugins()
		}
		if pluginsSig != nil {
			if next, err := svc.ListInstalledPlugins(); err == nil {
				pluginsSig.Set(next)
			}
		}
		if stateTick != nil {
			stateTick.Set(stateTick.Get() + 1)
		}
		if dropStatus != nil {
			dropStatus.Set(pluginDropStatus{
				message: tr.Tf("settings.plugins.dropInstallSuccess", map[string]any{
					"name":    lastInstalled.Name,
					"version": lastInstalled.Version,
				}),
			})
		}
		return
	}
	if lastErr != nil && dropStatus != nil {
		dropStatus.Set(pluginDropStatus{
			isError: true,
			message: tr.Tf("settings.plugins.dropInstallFailed", map[string]any{
				"error": lastErr.Error(),
			}),
		})
	}
}

func renderPluginsSection(
	cx *nsgocore.Scope,
	host *Host,
	svc *core.Service,
	tr *i18n.Bundle,
	pluginsSig *nsgocore.Signal[[]core.InstalledPlugin],
	selectedPluginID *nsgocore.Signal[string],
	uninstallTarget *nsgocore.Signal[*core.InstalledPlugin],
	dropStatus *nsgocore.Signal[pluginDropStatus],
	stateTick *nsgocore.Signal[int],
) nsgocore.Node {
	return renderPluginsSectionMode(cx, host, svc, tr, pluginsSig, selectedPluginID, uninstallTarget, dropStatus, stateTick, true)
}

func renderPluginsSectionMode(
	cx *nsgocore.Scope,
	host *Host,
	svc *core.Service,
	tr *i18n.Bundle,
	pluginsSig *nsgocore.Signal[[]core.InstalledPlugin],
	selectedPluginID *nsgocore.Signal[string],
	uninstallTarget *nsgocore.Signal[*core.InstalledPlugin],
	dropStatus *nsgocore.Signal[pluginDropStatus],
	stateTick *nsgocore.Signal[int],
	showInlineBack bool,
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	dropBinding := appui.BindDropTarget(cx, func() bool { return svc != nil }, func(uris []string) {
		installDroppedPluginDirs(host, svc, tr, uris, pluginsSig, dropStatus, stateTick)
	})

	if stateTick != nil {
		_ = stateTick.Get()
	}
	list := pluginsSig.Get()

	var body nsgocore.Node
	if selectedID := selectedPluginID.Get(); selectedID != "" {
		for _, pl := range list {
			if pl.ID == selectedID {
				p := pl
				body = renderPluginDetail(cx, host, svc, tr, p, pluginsSig, selectedPluginID, uninstallTarget, stateTick, showInlineBack)
				break
			}
		}
	}
	if body == nil {
		dropHint := appui.SurfaceBox(cx, appui.SurfaceBoxSpec{
			TestID: "plugins-drop-hint",
			Drop:   &dropBinding,
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Padding:      nsgocore.Symmetric(11, 14),
				CornerRadius: settingsCardRadius,
				Gap:          10,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{
					Background:  settingsCardBg(cx),
					BorderColor: colors.Accent().Faded(0.35),
				}
			},
			Children: []nsgocore.Node{
				ui.Icon(icons.FolderOpen, 15, colors.Accent),
				ui.Text(tr.T("settings.plugins.dropToInstallHint"), 12, ui.Regular, colors.Muted),
			},
		})
		grid := renderPluginGrid(cx, host, svc, tr, list, pluginsSig, selectedPluginID, uninstallTarget, stateTick)
		body = nsgocore.View{
			Style:    nsgocore.Style{Gap: 14, Width: nsgocore.Pct(100)},
			Children: []nsgocore.Node{dropHint, grid},
		}
	}

	var statusNode nsgocore.Node
	if dropStatus != nil {
		if st := dropStatus.Get(); st.message != "" {
			statusColor := colors.Accent
			if st.isError {
				statusColor = colors.Danger
			}
			statusNode = nsgocore.View{
				TestID: "plugins-drop-status",
				Style:  nsgocore.Style{Padding: nsgocore.Symmetric(2, 2)},
				Children: []nsgocore.Node{
					ui.Text(st.message, 12, ui.Medium, statusColor),
				},
			}
		}
	}

	children := make([]nsgocore.Node, 0, 2)
	if statusNode != nil {
		children = append(children, statusNode)
	}
	children = append(children, body)

	return nsgocore.View{
		TestID:          "plugins-drop-zone",
		OnFileDragEnter: dropBinding.OnFileDragEnter,
		OnFileDragLeave: dropBinding.OnFileDragLeave,
		OnFileDrop:      dropBinding.OnFileDrop,
		Style:           nsgocore.Style{Gap: 10, Width: nsgocore.Pct(100)},
		Children:        children,
	}
}

func renderPluginGrid(
	cx *nsgocore.Scope,
	host *Host,
	svc *core.Service,
	tr *i18n.Bundle,
	list []core.InstalledPlugin,
	pluginsSig *nsgocore.Signal[[]core.InstalledPlugin],
	selectedPluginID *nsgocore.Signal[string],
	uninstallTarget *nsgocore.Signal[*core.InstalledPlugin],
	stateTick *nsgocore.Signal[int],
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	if len(list) == 0 {
		return nsgocore.View{
			TestID: "plugins-empty",
			Style:  nsgocore.Style{Padding: nsgocore.Symmetric(12, 0)},
			Children: []nsgocore.Node{
				ui.Text(tr.T("settings.plugins.noPlugins"), 12, ui.Regular, colors.Muted),
			},
		}
	}

	cards := make([]nsgocore.Node, 0, len(list))
	for _, pl := range list {
		p := pl
		cards = append(cards, renderPluginGridCard(cx, host, svc, tr, p, pluginsSig, selectedPluginID, uninstallTarget, stateTick))
	}

	return nsgocore.View{
		TestID: "plugins-grid",
		Style: nsgocore.Style{
			Direction: nsgocore.Row,
			Wrap:      nsgocore.Wrap,
			Gap:       10,
			Width:     nsgocore.Pct(100),
		},
		Children: cards,
	}
}

func renderPluginGridCard(
	cx *nsgocore.Scope,
	host *Host,
	svc *core.Service,
	tr *i18n.Bundle,
	p core.InstalledPlugin,
	pluginsSig *nsgocore.Signal[[]core.InstalledPlugin],
	selectedPluginID *nsgocore.Signal[string],
	uninstallTarget *nsgocore.Signal[*core.InstalledPlugin],
	stateTick *nsgocore.Signal[int],
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	runtimePl := lookupRuntimePlugin(host, p.ID)
	badgeText, badgeVariant := pluginStatusBadge(tr, p, runtimePl)
	canUninstall := canUninstallPlugin(p, runtimePl)

	cardStyle := nsgocore.Style{
		FlexGrow:       1,
		FlexBasis:      nsgocore.Pt(240),
		MinWidth:       nsgocore.Pt(220),
		Padding:        nsgocore.All(14),
		CornerRadius:   settingsCardRadius,
		BorderCurve:    nsgocore.BorderCurveContinuous,
		Gap:            10,
		JustifyContent: nsgocore.JustifySpaceBetween,
	}
	if appui.IsMobileScope(cx) {
		cardStyle.FlexBasis = nsgocore.Pct(100)
		cardStyle.MinWidth = nsgocore.Pct(100)
	}

	topRow := nsgocore.View{
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifySpaceBetween,
			Gap:            8,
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
					renderPluginIcon(cx, host, runtimePl, 34, 17),
					nsgocore.View{
						Style: nsgocore.Style{FlexGrow: 1, Gap: 2},
						Children: []nsgocore.Node{
							ui.Text(p.Name, 13, ui.Semibold, colors.Text),
							ui.Text("v"+p.Version, 11, ui.Regular, colors.Muted),
						},
					},
				},
			},
			appSwitch(cx, host, nil, "plugin-toggle-"+p.ID, func() bool { return p.Enabled }, func(v bool) {
				togglePluginEnabled(host, svc, p.ID, v, pluginsSig, stateTick)
			}),
		},
	}

	var descNode nsgocore.Node
	if strings.TrimSpace(p.Description) != "" {
		descNode = ui.Text(p.Description, 12, ui.Regular, colors.Muted)
	}

	footerRight := make([]nsgocore.Node, 0, 1)
	if canUninstall && uninstallTarget != nil {
		target := p
		footerRight = append(footerRight, appui.GhostIconButton(
			"plugin-card-uninstall-"+p.ID,
			icons.Trash,
			tr.T("settings.plugins.uninstall"),
			26,
			func() { uninstallTarget.Set(&target) },
		))
	}

	footerRow := nsgocore.View{
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifySpaceBetween,
			Gap:            8,
		},
		Children: []nsgocore.Node{
			appui.Badge(badgeText, badgeVariant),
			nsgocore.View{
				Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4},
				Children: footerRight,
			},
		},
	}

	children := []nsgocore.Node{topRow}
	if descNode != nil {
		children = append(children, descNode)
	}
	children = append(children, footerRow)

	return appui.SurfaceBox(cx, appui.SurfaceBoxSpec{
		TestID:    "plugin-card-" + p.ID,
		Label:     p.Name,
		Hoverable: true,
		OnPress:   func(nsgocore.PressEvent) { selectedPluginID.Set(p.ID) },
		Style:     cardStyle,
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Background:  settingsCardBg(cx),
				BorderColor: settingsBorderColor(cx),
			}
		},
		Children: children,
	})
}

func renderPluginDetail(
	cx *nsgocore.Scope,
	host *Host,
	svc *core.Service,
	tr *i18n.Bundle,
	p core.InstalledPlugin,
	pluginsSig *nsgocore.Signal[[]core.InstalledPlugin],
	selectedPluginID *nsgocore.Signal[string],
	uninstallTarget *nsgocore.Signal[*core.InstalledPlugin],
	stateTick *nsgocore.Signal[int],
	showInlineBack bool,
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	runtimePl := lookupRuntimePlugin(host, p.ID)
	badgeText, badgeVariant := pluginStatusBadge(tr, p, runtimePl)
	canUninstall := canUninstallPlugin(p, runtimePl)

	actionNodes := []nsgocore.Node{
		appSwitch(cx, host, nil, "plugin-detail-toggle-"+p.ID, func() bool { return p.Enabled }, func(v bool) {
			togglePluginEnabled(host, svc, p.ID, v, pluginsSig, stateTick)
		}),
	}
	if p.Enabled && runtimePl != nil && len(runtimePl.Manifest.UI.Windows) > 0 {
		win := runtimePl.Manifest.UI.Windows[0]
		btnLabel := win.Title
		if btnLabel == "" {
			btnLabel = tr.T("settings.plugins.openPluginWindow")
		}
		actionNodes = append(actionNodes, appui.SmallButton(ui.ButtonOutline, "settings-plugin-open-"+p.ID, btnLabel, icons.ExternalLink, func() {
			_ = host.OpenPluginWindow(p.ID, win.ID, nil)
		}))
	}
	if canUninstall && uninstallTarget != nil {
		target := p
		actionNodes = append(actionNodes, appui.SmallButton(ui.ButtonDanger, "plugin-detail-uninstall-"+p.ID, tr.T("settings.plugins.uninstall"), icons.Trash, func() {
			uninstallTarget.Set(&target)
		}))
	}

	subtitleParts := []string{p.ID}
	if strings.TrimSpace(p.Author) != "" {
		subtitleParts = append([]string{p.Author}, subtitleParts...)
	}

	heroHeader := nsgocore.View{
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifySpaceBetween,
			Wrap:           nsgocore.Wrap,
			Gap:            10,
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{
					Direction:  nsgocore.Row,
					AlignItems: nsgocore.AlignCenter,
					Gap:        12,
					FlexGrow:   1,
				},
				Children: []nsgocore.Node{
					renderPluginIcon(cx, host, runtimePl, 44, 22),
					nsgocore.View{
						Style: nsgocore.Style{FlexGrow: 1, Gap: 3},
						Children: []nsgocore.Node{
							nsgocore.View{
								Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Wrap: nsgocore.Wrap, Gap: 6},
								Children: []nsgocore.Node{
									ui.Text(p.Name, 15, ui.Semibold, colors.Text),
									appui.Badge("v"+p.Version, ui.BadgeNeutral),
									appui.Badge(badgeText, badgeVariant),
								},
							},
							ui.Text(strings.Join(subtitleParts, " · "), 11, ui.Regular, colors.Muted),
						},
					},
				},
			},
			nsgocore.View{
				Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Wrap: nsgocore.Wrap, Gap: 8},
				Children: actionNodes,
			},
		},
	}

	heroChildren := []nsgocore.Node{heroHeader}
	if strings.TrimSpace(p.Description) != "" {
		heroChildren = append(heroChildren, ui.Text(p.Description, 12, ui.Regular, colors.Muted))
	}
	if !canUninstall {
		heroChildren = append(heroChildren, ui.Text(tr.T("settings.plugins.bundledHint"), 11, ui.Regular, colors.Muted))
	}

	heroCard := nsgocore.View{
		TestID: "plugin-detail-" + p.ID,
		Style: nsgocore.Style{
			Padding:      nsgocore.All(16),
			CornerRadius: settingsCardRadius,
			BorderWidth:  1,
			BorderCurve:  nsgocore.BorderCurveContinuous,
			Gap:          12,
		},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Background:  settingsCardBg(cx),
				BorderColor: settingsBorderColor(cx),
			}
		},
		Children: heroChildren,
	}

	overviewCard := renderPluginDetailOverviewCard(cx, host, tr, p, runtimePl)
	permissionsCard := renderPluginDetailPermissionsCard(cx, host, tr, p, runtimePl, stateTick)

	sections := make([]nsgocore.Node, 0, 5)
	if showInlineBack {
		sections = append(sections, nsgocore.View{
			Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter},
			Children: []nsgocore.Node{
				appui.SmallButton(ui.ButtonGhost, "plugin-detail-back", tr.T("settings.plugins.backToList"), icons.ArrowLeft, func() {
					selectedPluginID.Set("")
				}),
			},
		})
	}
	sections = append(sections, heroCard, overviewCard, permissionsCard)

	if settingsCard := renderPluginDetailSettingsCard(cx, host, tr, p, runtimePl, stateTick); settingsCard != nil {
		sections = append(sections, settingsCard)
	}

	return nsgocore.View{
		TestID:   "plugin-detail-view",
		Style:    nsgocore.Style{Gap: 18, Width: nsgocore.Pct(100)},
		Children: sections,
	}
}

func renderPluginDetailOverviewCard(
	cx *nsgocore.Scope,
	host *Host,
	tr *i18n.Bundle,
	p core.InstalledPlugin,
	runtimePl *plugin.Plugin,
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	metaRow := func(label, value string, mono bool) nsgocore.Node {
		valStyle := nsgocore.Style{FontSize: 12.5, FontWeight: ui.Medium}
		if mono {
			valStyle.FontFamily = ui.Mono
		}
		return nsgocore.View{
			Style: nsgocore.Style{
				Direction:      nsgocore.Row,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifySpaceBetween,
				MinHeight:      nsgocore.Pt(44),
				Padding:        nsgocore.Symmetric(10, settingsRowPadX),
				Gap:            12,
			},
			Children: []nsgocore.Node{
				ui.Text(label, 12.5, ui.Regular, colors.Muted),
				nsgocore.Text{Content: value, Style: valStyle, StyleFunc: ui.Colored(colors.Text)},
			},
		}
	}

	rows := []nsgocore.Node{
		metaRow(tr.T("settings.plugins.pluginId"), p.ID, true),
		metaRow(tr.T("settings.plugins.version"), p.Version, true),
	}
	if strings.TrimSpace(p.Author) != "" {
		rows = append(rows, metaRow(tr.T("settings.plugins.author"), p.Author, false))
	}
	if strings.TrimSpace(p.Kind) != "" {
		rows = append(rows, metaRow(tr.T("settings.plugins.kind"), p.Kind, false))
	}
	if len(p.Extensions) > 0 {
		rows = append(rows, metaRow(tr.T("settings.plugins.supportedFormats"), strings.Join(p.Extensions, ", "), true))
	}
	if runtimePl != nil && len(runtimePl.Manifest.UI.Windows) > 0 {
		for _, w := range runtimePl.Manifest.UI.Windows {
			win := w
			title := win.Title
			if title == "" {
				title = win.ID
			}
			var openBtn nsgocore.Node
			if p.Enabled && host != nil {
				openBtn = appui.SmallButton(ui.ButtonOutline, "plugin-detail-window-"+p.ID+"-"+win.ID, tr.T("settings.plugins.openPluginWindow"), icons.ExternalLink, func() {
					_ = host.OpenPluginWindow(p.ID, win.ID, nil)
				})
			}
			rows = append(rows, nsgocore.View{
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
					MinHeight:      nsgocore.Pt(44),
					Padding:        nsgocore.Symmetric(8, settingsRowPadX),
					Gap:            8,
				},
				Children: []nsgocore.Node{
					ui.Text(tr.T("settings.plugins.uiWindowsTitle")+" · "+title, 12.5, ui.Regular, colors.Muted),
					openBtn,
				},
			})
		}
	}

	return nsgocore.View{
		TestID: "plugin-detail-overview-" + p.ID,
		Style:  nsgocore.Style{Gap: 8},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style:    nsgocore.Style{Padding: nsgocore.Symmetric(0, 4)},
				Children: []nsgocore.Node{ui.Text(tr.T("settings.plugins.overview"), 13, ui.Semibold, colors.Text)},
			},
			settingsCardRows(cx, rows),
		},
	}
}

func renderPluginDetailPermissionsCard(
	cx *nsgocore.Scope,
	host *Host,
	tr *i18n.Bundle,
	p core.InstalledPlugin,
	runtimePl *plugin.Plugin,
	stateTick *nsgocore.Signal[int],
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	grantNodes := pluginPermissionControls(host, tr, runtimePl, stateTick)
	rows := make([]nsgocore.Node, 0, max(1, len(grantNodes)))
	if len(grantNodes) > 0 {
		for _, g := range grantNodes {
			rows = append(rows, nsgocore.View{
				Style:    nsgocore.Style{Padding: nsgocore.Symmetric(10, settingsRowPadX)},
				Children: []nsgocore.Node{g},
			})
		}
	} else {
		rows = append(rows, nsgocore.View{
			Style:    nsgocore.Style{Padding: nsgocore.Symmetric(12, settingsRowPadX)},
			Children: []nsgocore.Node{ui.Text(tr.T("settings.plugins.noPermissions"), 12.5, ui.Regular, colors.Muted)},
		})
	}

	return nsgocore.View{
		TestID: "plugin-detail-permissions-" + p.ID,
		Style:  nsgocore.Style{Gap: 8},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style:    nsgocore.Style{Padding: nsgocore.Symmetric(0, 4), Gap: 2},
				Children: []nsgocore.Node{ui.Text(tr.T("settings.plugins.permissionsTitle"), 13, ui.Semibold, colors.Text)},
			},
			settingsCardRows(cx, rows),
		},
	}
}

func renderPluginDetailSettingsCard(
	cx *nsgocore.Scope,
	host *Host,
	tr *i18n.Bundle,
	p core.InstalledPlugin,
	runtimePl *plugin.Plugin,
	stateTick *nsgocore.Signal[int],
) nsgocore.Node {
	settingsNodes := pluginSettingControls(cx, host, runtimePl, stateTick)
	if len(settingsNodes) == 0 {
		return nil
	}
	colors := ui.ColorsOf(cx)
	rows := make([]nsgocore.Node, 0, len(settingsNodes))
	for _, sn := range settingsNodes {
		rows = append(rows, nsgocore.View{
			Style:    nsgocore.Style{Padding: nsgocore.Symmetric(10, settingsRowPadX)},
			Children: []nsgocore.Node{sn},
		})
	}

	return nsgocore.View{
		TestID: "plugin-detail-settings-" + p.ID,
		Style:  nsgocore.Style{Gap: 8},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style:    nsgocore.Style{Padding: nsgocore.Symmetric(0, 4)},
				Children: []nsgocore.Node{ui.Text(tr.T("settings.plugins.settingsTitle"), 13, ui.Semibold, colors.Text)},
			},
			settingsCardRows(cx, rows),
		},
	}
}

func renderPluginUninstallDialog(
	cx *nsgocore.Scope,
	host *Host,
	svc *core.Service,
	tr *i18n.Bundle,
	pluginsSig *nsgocore.Signal[[]core.InstalledPlugin],
	selectedPluginID *nsgocore.Signal[string],
	uninstallTarget *nsgocore.Signal[*core.InstalledPlugin],
	stateTick *nsgocore.Signal[int],
) nsgocore.Node {
	return appui.AlertDialog(appui.AlertDialogSpec{
		TestID: "plugin-uninstall-dialog",
		Open:   func() bool { return uninstallTarget.Get() != nil },
		OnOpenChange: func(v bool, _ base.Reason) {
			if !v {
				uninstallTarget.Set(nil)
			}
		},
		Title: tr.T("settings.plugins.uninstallConfirmTitle"),
		DescriptionFunc: func() string {
			target := uninstallTarget.Get()
			if target == nil {
				return ""
			}
			return tr.Tf("settings.plugins.uninstallConfirmMessage", map[string]any{"name": target.Name})
		},
		Actions: []ui.AlertAction{
			{Text: tr.T("common.cancel"), Variant: ui.ButtonOutline, Role: nsgocore.AlertCancel},
			{
				TestID:  "plugin-uninstall-confirm",
				Text:    tr.T("settings.plugins.uninstall"),
				Variant: ui.ButtonDanger,
				Role:    nsgocore.AlertDestructive,
				OnPress: func() {
					target := uninstallTarget.Get()
					uninstallTarget.Set(nil)
					if target == nil {
						return
					}
					performPluginUninstall(host, svc, target.ID, pluginsSig, selectedPluginID, stateTick)
				},
			},
		},
	})
}
