package nsapp

import (
	"fmt"
	"hash/fnv"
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

type pluginUIState struct {
	tabSig        *nsgocore.Signal[string]
	querySig      *nsgocore.Signal[string]
	openMenuID    *nsgocore.Signal[string]
	customOpenSig *nsgocore.Signal[bool]
	customTabSig  *nsgocore.Signal[string]
	customURLSig  *nsgocore.Signal[string]
	customBusySig *nsgocore.Signal[bool]
	customErrSig  *nsgocore.Signal[string]
	toaster       *ui.Toaster
}

func (s *pluginUIState) toast(kind ui.ToastType, msg string) {
	if s == nil || s.toaster == nil || msg == "" {
		return
	}
	s.toaster.Show(ui.ToastContent{Type: kind, Title: msg})
}

func notifyPluginMessage(
	uiState *pluginUIState,
	dropStatus *nsgocore.Signal[pluginDropStatus],
	isError bool,
	msg string,
) {
	if msg == "" {
		return
	}
	if uiState != nil && uiState.toaster != nil {
		kind := ui.ToastSuccess
		if isError {
			kind = ui.ToastError
		}
		uiState.toast(kind, msg)
		return
	}
	if dropStatus != nil {
		dropStatus.Set(pluginDropStatus{isError: isError, message: msg})
	}
}

func newPluginUIState(cx *nsgocore.Scope) *pluginUIState {
	return &pluginUIState{
		tabSig:        nsgocore.NewSignal(cx, "installed"),
		querySig:      nsgocore.NewSignal(cx, ""),
		openMenuID:    nsgocore.NewSignal(cx, ""),
		customOpenSig: nsgocore.NewSignal(cx, false),
		customTabSig:  nsgocore.NewSignal(cx, "local"),
		customURLSig:  nsgocore.NewSignal(cx, ""),
		customBusySig: nsgocore.NewSignal(cx, false),
		customErrSig:  nsgocore.NewSignal(cx, ""),
	}
}

func (s *pluginUIState) openCustomDialog() {
	s.openMenuID.Set("")
	s.customErrSig.Set("")
	s.customOpenSig.Set(true)
}

func (s *pluginUIState) closeCustomDialog() {
	s.customErrSig.Set("")
	s.customOpenSig.Set(false)
}

type pluginIconPalette struct {
	lightBg nsgocore.Color
	lightFg nsgocore.Color
	darkBg  nsgocore.Color
	darkFg  nsgocore.Color
}

var pluginIconPalettes = []pluginIconPalette{
	{lightBg: nsgocore.RGB(0xEFF6FF), lightFg: nsgocore.RGB(0x0078D6), darkBg: nsgocore.RGB(0x0078D6).Faded(0.18), darkFg: nsgocore.RGB(0x5CB3FF)},
	{lightBg: nsgocore.RGB(0xECFDF5), lightFg: nsgocore.RGB(0x16A36A), darkBg: nsgocore.RGB(0x16A36A).Faded(0.18), darkFg: nsgocore.RGB(0x4ADE80)},
	{lightBg: nsgocore.RGB(0xFDF2F8), lightFg: nsgocore.RGB(0xDB2777), darkBg: nsgocore.RGB(0xE13D82).Faded(0.18), darkFg: nsgocore.RGB(0xF472B6)},
	{lightBg: nsgocore.RGB(0xF5F3FF), lightFg: nsgocore.RGB(0x7C3AED), darkBg: nsgocore.RGB(0x7C5CFA).Faded(0.20), darkFg: nsgocore.RGB(0xA78BFA)},
	{lightBg: nsgocore.RGB(0xFFFBEB), lightFg: nsgocore.RGB(0xD97706), darkBg: nsgocore.RGB(0xF08A1A).Faded(0.18), darkFg: nsgocore.RGB(0xFBBF24)},
	{lightBg: nsgocore.RGB(0xF0F9FF), lightFg: nsgocore.RGB(0x0284C7), darkBg: nsgocore.RGB(0x0EA5E9).Faded(0.18), darkFg: nsgocore.RGB(0x38BDF8)},
}

func paletteForPlugin(id string) pluginIconPalette {
	h := fnv.New32a()
	_, _ = h.Write([]byte(id))
	return pluginIconPalettes[int(h.Sum32())%len(pluginIconPalettes)]
}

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
		label := tr.T("settings.plugins.allowNetwork")
		if len(m.Permissions.Network) > 0 {
			return fmt.Sprintf("%s (%s)", label, strings.Join(m.Permissions.Network, ", "))
		}
		return label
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
		settingType := strings.ToLower(strings.TrimSpace(s.Type))
		if settingType == "select" {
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
				Style:       nsgocore.Style{CornerRadius: 999},
				OnChange: func(v string) {
					valSig.Set(v)
					host.pluginHost.SetSetting(pluginID, s.Key, v)
					if stateTick != nil {
						stateTick.Set(stateTick.Get() + 1)
					}
				},
			})
		} else if settingType == "toggle" {
			checked := func() bool {
				v := strings.ToLower(strings.TrimSpace(valSig.Get()))
				return v == "true" || v == "1" || v == "yes" || v == "on"
			}
			control = appui.SwitchNode(cx, appui.SwitchSpec{
				TestID:  "plugin-setting-" + pluginID + "-" + s.Key,
				Label:   label,
				Checked: checked,
				OnChange: func(v bool) {
					str := "false"
					if v {
						str = "true"
					}
					valSig.Set(str)
					host.pluginHost.SetSetting(pluginID, s.Key, str)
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
				Width:       230,
				Style:       nsgocore.Style{CornerRadius: 999},
				OnChange: func(v string) {
					valSig.Set(v)
					host.pluginHost.SetSetting(pluginID, s.Key, v)
				},
			})
		}

		labelNodes := []nsgocore.Node{
			appui.Text(label, 13.5, ui.Medium, colors.Text),
		}
		if s.Help != "" {
			labelNodes = append(labelNodes, appui.Text(s.Help, 12, ui.Regular, colors.Muted))
		}
		children = append(children, nsgocore.View{
			Style: nsgocore.Style{
				Direction:      nsgocore.Row,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifySpaceBetween,
				Gap:            12,
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style:    nsgocore.Style{FlexGrow: 1, FlexShrink: nsgocore.Shrink(1), MinWidth: nsgocore.Pt(0), Gap: 2},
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

func isBuiltinPlugin(_ core.InstalledPlugin, runtimePl *plugin.Plugin) bool {
	return runtimePl != nil && runtimePl.Manifest.Builtin
}

func pluginUsesML(host *Host, pluginID string) bool {
	if host == nil || host.pluginHost == nil {
		return false
	}
	pl, ok := host.pluginHost.Get(pluginID)
	if !ok || pl == nil {
		return false
	}
	if pl.Manifest.Permissions.ML {
		return true
	}
	for _, c := range pl.Manifest.Capabilities {
		if strings.EqualFold(strings.TrimSpace(c), "search") {
			return true
		}
	}
	return false
}

func canUninstallPlugin(_ core.InstalledPlugin, _ *plugin.Plugin) bool {
	return true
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

func loadDisplayPlugins(host *Host, svc *core.Service) []core.InstalledPlugin {
	var out []core.InstalledPlugin
	seen := map[string]bool{}
	if svc != nil {
		if list, err := svc.ListInstalledPlugins(); err == nil {
			for _, p := range list {
				if p.ID == "" || seen[p.ID] {
					continue
				}
				seen[p.ID] = true
				out = append(out, p)
			}
		}
	}
	if host != nil && host.pluginHost != nil {
		for _, pl := range host.pluginHost.Plugins() {
			if pl == nil || seen[pl.Manifest.ID] {
				continue
			}
			seen[pl.Manifest.ID] = true
			out = append(out, core.InstalledPlugin{
				ID:           pl.Manifest.ID,
				Name:         pl.Manifest.Name,
				Version:      pl.Manifest.Version,
				Description:  pl.Manifest.Description,
				Author:       pl.Manifest.Author,
				Kind:         pl.Manifest.Kind,
				Priority:     pl.Manifest.Priority,
				Extensions:   pl.Manifest.Extensions,
				MimePrefixes: pl.Manifest.MimePrefixes,
				SupportsZoom: pl.Manifest.SupportsZoom,
				Enabled:      pl.Enabled,
			})
		}
	}
	return out
}

func rescanPluginsAndSync(
	host *Host,
	svc *core.Service,
	tr *i18n.Bundle,
	pluginsSig *nsgocore.Signal[[]core.InstalledPlugin],
	uiState *pluginUIState,
	dropStatus *nsgocore.Signal[pluginDropStatus],
	stateTick *nsgocore.Signal[int],
) {
	count := 0
	if svc != nil {
		if list, err := svc.ScanLocalPlugins(); err == nil {
			count = len(list)
		}
	}
	if host != nil {
		host.SyncPlugins()
	}
	if pluginsSig != nil {
		pluginsSig.Set(loadDisplayPlugins(host, svc))
	}
	if stateTick != nil {
		stateTick.Set(stateTick.Get() + 1)
	}
	if tr != nil {
		notifyPluginMessage(uiState, dropStatus, false, tr.Tf("settings.plugins.rescanDone", map[string]any{"count": count}))
	}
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
		if err := svc.SetPluginEnabled(pluginID, enabled); err != nil && host != nil && host.pluginHost != nil {
			host.pluginHost.SetEnabled(pluginID, enabled)
		}
		if !enabled && pluginUsesML(host, pluginID) {
			_ = svc.UnloadAIModel()
		}
	} else if host != nil && host.pluginHost != nil {
		host.pluginHost.SetEnabled(pluginID, enabled)
	}
	if host != nil {
		host.SyncPlugins()
	}
	if pluginsSig != nil {
		pluginsSig.Set(loadDisplayPlugins(host, svc))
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
	shouldUnloadAI := pluginUsesML(host, pluginID)
	if svc != nil {
		_ = svc.UninstallPlugin(pluginID)
		if shouldUnloadAI {
			_ = svc.UnloadAIModel()
		}
	}
	if host != nil && host.pluginHost != nil && host.pluginHost.CanUninstall(pluginID) {
		_ = host.pluginHost.Uninstall(pluginID)
	}
	if host != nil {
		host.SyncPlugins()
	}
	if pluginsSig != nil {
		pluginsSig.Set(loadDisplayPlugins(host, svc))
	}
	if selectedPluginID != nil && selectedPluginID.Get() == pluginID {
		selectedPluginID.Set("")
	}
	if stateTick != nil {
		stateTick.Set(stateTick.Get() + 1)
	}
}

func renderPluginIcon(cx *nsgocore.Scope, host *Host, pluginID string, runtimePl *plugin.Plugin, boxSize, iconSize, radius nsgocore.Points) nsgocore.Node {
	var svgFn func() *icons.Icon
	if host != nil && runtimePl != nil && runtimePl.Manifest.Icon != "" && runtimePl.Dir != "" {
		if loaded := host.loadPluginSVG(runtimePl.Dir, runtimePl.Manifest.Icon); loaded != nil {
			ic := icons.FromSVG(loaded)
			svgFn = func() *icons.Icon { return ic }
		}
	}
	if svgFn == nil {
		if runtimePl != nil {
			for _, pref := range runtimePl.Manifest.MimePrefixes {
				if strings.HasPrefix(pref, "video/") {
					svgFn = icons.Film
					break
				}
				if strings.HasPrefix(pref, "audio/") {
					svgFn = icons.Music
					break
				}
			}
		}
		if svgFn == nil {
			svgFn = icons.Sparkles
		}
	}
	pal := paletteForPlugin(pluginID)

	return nsgocore.View{
		Style: nsgocore.Style{
			Width:          nsgocore.Pt(boxSize),
			Height:         nsgocore.Pt(boxSize),
			CornerRadius:   radius,
			BorderCurve:    nsgocore.BorderCurveContinuous,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			FlexShrink:     nsgocore.NoShrink,
		},
		StyleFunc: func() nsgocore.Style {
			if cx != nil && cx.Dark() {
				return nsgocore.Style{Background: pal.darkBg}
			}
			return nsgocore.Style{Background: pal.lightBg}
		},
		Children: []nsgocore.Node{
			icons.Node(svgFn, iconSize, func() nsgocore.Color {
				if cx != nil && cx.Dark() {
					return pal.darkFg
				}
				return pal.lightFg
			}),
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
	installDroppedPluginDirsWithUI(host, svc, tr, uris, pluginsSig, nil, dropStatus, stateTick)
}

func installDroppedPluginDirsWithUI(
	host *Host,
	svc *core.Service,
	tr *i18n.Bundle,
	uris []string,
	pluginsSig *nsgocore.Signal[[]core.InstalledPlugin],
	uiState *pluginUIState,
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
		if tr != nil {
			notifyPluginMessage(uiState, dropStatus, false, tr.Tf("settings.plugins.dropInstallSuccess", map[string]any{
				"name":    lastInstalled.Name,
				"version": lastInstalled.Version,
			}))
		}
		return
	}
	if lastErr != nil && tr != nil {
		notifyPluginMessage(uiState, dropStatus, true, tr.Tf("settings.plugins.dropInstallFailed", map[string]any{
			"error": lastErr.Error(),
		}))
	}
}

func filterPluginsList(host *Host, list []core.InstalledPlugin, tab, query string) []core.InstalledPlugin {
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]core.InstalledPlugin, 0, len(list))
	for _, p := range list {
		if tab == "builtin" {
			if !isBuiltinPlugin(p, lookupRuntimePlugin(host, p.ID)) {
				continue
			}
		}
		if q != "" {
			hay := strings.ToLower(p.Name + " " + p.ID + " " + p.Description + " " + p.Author)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, p)
	}
	return out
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
	uiState := newPluginUIState(cx)
	return nsgocore.View{
		Style: nsgocore.Style{Width: nsgocore.Pct(100)},
		Children: []nsgocore.Node{
			nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
				return renderPluginsSectionWithState(cx, host, svc, tr, pluginsSig, selectedPluginID, uninstallTarget, dropStatus, stateTick, uiState, true)
			}),
			renderCustomPluginDialog(cx, host, svc, tr, uiState, pluginsSig, dropStatus, stateTick),
		},
	}
}

func renderPluginsSectionWithState(
	cx *nsgocore.Scope,
	host *Host,
	svc *core.Service,
	tr *i18n.Bundle,
	pluginsSig *nsgocore.Signal[[]core.InstalledPlugin],
	selectedPluginID *nsgocore.Signal[string],
	uninstallTarget *nsgocore.Signal[*core.InstalledPlugin],
	dropStatus *nsgocore.Signal[pluginDropStatus],
	stateTick *nsgocore.Signal[int],
	uiState *pluginUIState,
	showInlineBack bool,
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	dropBinding := appui.BindDropTarget(cx, func() bool { return svc != nil }, func(uris []string) {
		installDroppedPluginDirsWithUI(host, svc, tr, uris, pluginsSig, uiState, dropStatus, stateTick)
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
		glass := glassFlag(cx, host, nil)
		tabSwitcher := renderPluginsFloatingTabs(cx, glass, tr, uiState)

		searchPill := nsgocore.View{
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Width:        nsgocore.Pt(168),
				Height:       nsgocore.Pt(34),
				Padding:      nsgocore.Symmetric(0, 12),
				Gap:          7,
				CornerRadius: 999,
				BorderWidth:  1,
				FlexShrink:   nsgocore.Shrink(1),
			},
			StyleFunc: func() nsgocore.Style {
				if glass() {
					return appui.GlassCapsuleStyle(cx, 9999, false)
				}
				bg := colors.Background()
				if cx != nil && cx.Dark() {
					bg = ui.Mix(colors.Background(), colors.Text(), 0.04)
				}
				return nsgocore.Style{
					Background:  bg,
					BorderColor: settingsBorderColor(cx),
				}
			},
			Children: []nsgocore.Node{
				icons.Node(icons.Search, 13, colors.Muted),
				base.Input{
					TestID:      "plugins-search",
					Placeholder: tr.T("settings.plugins.searchPlaceholder"),
					Value:       uiState.querySig.Get,
					OnChange:    uiState.querySig.Set,
					Style: nsgocore.Style{
						FlexGrow:    1,
						FlexShrink:  nsgocore.Shrink(1),
						MinWidth:    nsgocore.Pt(0),
						Height:      nsgocore.Pt(30),
						FontSize:    12.5,
						BorderWidth: 0,
						Background:  nsgocore.Transparent,
						Padding:     nsgocore.All(0),
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{
							Color:            colors.Text(),
							PlaceholderColor: colors.Muted(),
							Background:       nsgocore.Transparent,
							BorderColor:      nsgocore.Transparent,
						}
					},
				},
			},
		}

		refreshBtn := nsgocore.View{
			TestID: "settings-rescan-plugins",
			Label:  tr.T("settings.plugins.refresh"),
			Role:   nsgocore.RoleButton,
			OnPress: func(nsgocore.PressEvent) {
				rescanPluginsAndSync(host, svc, tr, pluginsSig, uiState, dropStatus, stateTick)
			},
			Style: nsgocore.Style{
				Width:          nsgocore.Pt(34),
				Height:         nsgocore.Pt(34),
				CornerRadius:   999,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				FlexShrink:     nsgocore.NoShrink,
				Cursor:         nsgocore.CursorPointer,
			},
			StyleFunc: func() nsgocore.Style {
				if glass() {
					return appui.GlassCapsuleStyle(cx, 9999, true)
				}
				return nsgocore.Style{
					Background: ui.Alpha(colors.Text(), 0.065),
					Hover:      &nsgocore.Style{Background: ui.Alpha(colors.Text(), 0.11)},
					Pressed:    &nsgocore.Style{Background: ui.Alpha(colors.Text(), 0.15)},
				}
			},
			Children: []nsgocore.Node{
				icons.Node(icons.RefreshCw, 14, colors.Text),
			},
		}

		customBtn := nsgocore.View{
			TestID: "plugins-custom-btn",
			Label:  tr.T("settings.plugins.customBtn"),
			Role:   nsgocore.RoleButton,
			OnPress: func(nsgocore.PressEvent) {
				uiState.openCustomDialog()
			},
			Style: nsgocore.Style{
				Direction:      nsgocore.Row,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				Height:         nsgocore.Pt(34),
				Padding:        nsgocore.Symmetric(0, 13),
				Gap:            5,
				CornerRadius:   999,
				FlexShrink:     nsgocore.NoShrink,
				Cursor:         nsgocore.CursorPointer,
			},
			StyleFunc: func() nsgocore.Style {
				if glass() {
					return appui.GlassCapsuleStyle(cx, 9999, true)
				}
				return nsgocore.Style{
					Background: ui.Alpha(colors.Text(), 0.065),
					Hover:      &nsgocore.Style{Background: ui.Alpha(colors.Text(), 0.11)},
					Pressed:    &nsgocore.Style{Background: ui.Alpha(colors.Text(), 0.15)},
				}
			},
			Children: []nsgocore.Node{
				icons.Node(icons.Plus, 13, colors.Text),
				appui.Text(tr.T("settings.plugins.customBtn"), 12.5, ui.Medium, colors.Text),
			},
		}

		monitorBtn := nsgocore.View{
			TestID: "plugins-monitor-btn",
			Label:  tr.T("pluginMonitor.title"),
			Role:   nsgocore.RoleButton,
			OnPress: func(nsgocore.PressEvent) {
				if svc != nil {
					_ = svc.OpenPluginMonitorWindow()
				}
			},
			Style: nsgocore.Style{
				Width:          nsgocore.Pt(34),
				Height:         nsgocore.Pt(34),
				CornerRadius:   999,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				FlexShrink:     nsgocore.NoShrink,
				Cursor:         nsgocore.CursorPointer,
			},
			StyleFunc: func() nsgocore.Style {
				if glass() {
					return appui.GlassCapsuleStyle(cx, 9999, true)
				}
				return nsgocore.Style{
					Background: ui.Alpha(colors.Text(), 0.065),
					Hover:      &nsgocore.Style{Background: ui.Alpha(colors.Text(), 0.11)},
					Pressed:    &nsgocore.Style{Background: ui.Alpha(colors.Text(), 0.15)},
				}
			},
			Children: []nsgocore.Node{
				icons.Node(icons.Gauge, 14, colors.Text),
			},
		}

		headerActions := nsgocore.View{
			Style: nsgocore.Style{
				Direction:  nsgocore.Row,
				AlignItems: nsgocore.AlignCenter,
				Gap:        8,
				FlexShrink: nsgocore.NoShrink,
			},
			Children: []nsgocore.Node{
				searchPill,
				ui.Tooltip{
					Text:    tr.T("pluginMonitor.title"),
					Trigger: monitorBtn,
				},
				ui.Tooltip{
					Text:    tr.T("settings.plugins.refresh"),
					Trigger: refreshBtn,
				},
				customBtn,
			},
		}

		heroRow := nsgocore.View{
			Style: nsgocore.Style{
				Direction:      nsgocore.Row,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifySpaceBetween,
				Wrap:           nsgocore.Wrap,
				Gap:            14,
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{Gap: 3, FlexGrow: 1, MinWidth: nsgocore.Pt(180)},
					Children: []nsgocore.Node{
						appui.Text(tr.T("settings.plugins.pageTitle"), 22, ui.Semibold, colors.Text),
						appui.Text(tr.T("settings.plugins.pageSubtitle"), 12.5, ui.Regular, colors.Muted),
					},
				},
				headerActions,
			},
		}

		tabContent := nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
			activeTab := uiState.tabSig.Get()
			query := uiState.querySig.Get()
			if activeTab == "discover" {
				return renderPluginsDiscoverEmpty(cx, tr, uiState)
			}
			filtered := filterPluginsList(host, list, activeTab, query)
			if len(list) == 0 && activeTab == "installed" && strings.TrimSpace(query) == "" {
				return nsgocore.View{
					TestID: "plugins-empty",
					Style: nsgocore.Style{
						Padding:        nsgocore.Symmetric(40, 16),
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
						Gap:            8,
					},
					Children: []nsgocore.Node{
						appui.Text(tr.T("settings.plugins.noPlugins"), 13.5, ui.Medium, colors.Muted),
					},
				}
			}
			if len(filtered) == 0 {
				emptyMsg := tr.T("settings.plugins.noSearchMatch")
				if strings.TrimSpace(query) == "" && activeTab == "builtin" {
					emptyMsg = tr.T("settings.plugins.tabEmptyBuiltin")
				}
				return nsgocore.View{
					TestID: "plugins-empty",
					Style: nsgocore.Style{
						Padding:        nsgocore.Symmetric(36, 16),
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
					},
					Children: []nsgocore.Node{
						appui.Text(emptyMsg, 13, ui.Regular, colors.Muted),
					},
				}
			}
			sectionLabel := tr.T("settings.plugins.tabInstalled")
			if activeTab == "builtin" {
				sectionLabel = tr.T("settings.plugins.tabBuiltin")
			}
			return nsgocore.View{
				Style: nsgocore.Style{Gap: 10, Width: nsgocore.Pct(100)},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style:    nsgocore.Style{Padding: nsgocore.Symmetric(0, 8)},
						Children: []nsgocore.Node{appui.Text(sectionLabel, 12.5, ui.Medium, colors.Muted)},
					},
					renderPluginMinimalGrid(cx, host, svc, tr, filtered, pluginsSig, selectedPluginID, uninstallTarget, stateTick, uiState),
				},
			}
		})

		footerBar := nsgocore.View{
			Style: nsgocore.Style{
				Direction:      nsgocore.Row,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifySpaceBetween,
				Wrap:           nsgocore.Wrap,
				Gap:            12,
				Padding:        nsgocore.Edges{Top: 14},
				Margin:         nsgocore.Edges{Top: 8},
				Borders:        nsgocore.Edges{Top: 1},
			},
			StyleFunc: func() nsgocore.Style {
				border := settingsDividerColor(cx)
				if dropBinding.Highlighted != nil && dropBinding.Highlighted() {
					border = colors.Accent()
				}
				return nsgocore.Style{BorderColors: nsgocore.EdgeColors{Top: border}}
			},
			Children: []nsgocore.Node{
				appui.Text(tr.T("settings.plugins.dropShortHint"), 11.5, ui.Regular, colors.Muted),
				nsgocore.View{
					Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 12},
					Children: []nsgocore.Node{
						nsgocore.View{
							TestID: "settings-open-plugins",
							Label:  tr.T("settings.plugins.openFolder"),
							Role:   nsgocore.RoleButton,
							OnPress: func(nsgocore.PressEvent) {
								if svc != nil {
									_ = svc.OpenPluginsFolder()
								}
							},
							Style: nsgocore.Style{
								Direction:  nsgocore.Row,
								AlignItems: nsgocore.AlignCenter,
								Gap:        5,
								Cursor:     nsgocore.CursorPointer,
							},
							Children: []nsgocore.Node{
								icons.Node(icons.FolderOpen, 13, colors.Muted),
								appui.Text(tr.T("settings.plugins.openFolder"), 11.5, ui.Medium, colors.Muted),
							},
						},
					},
				},
			},
		}

		body = nsgocore.View{
			Style:    nsgocore.Style{Gap: 22, Width: nsgocore.Pct(100)},
			Children: []nsgocore.Node{tabSwitcher, heroRow, tabContent, footerBar},
		}
	}

	var statusNode nsgocore.Node
	if dropStatus != nil && (uiState == nil || uiState.toaster == nil) {
		if st := dropStatus.Get(); st.message != "" {
			statusColor := colors.Accent
			if st.isError {
				statusColor = colors.Danger
			}
			statusNode = nsgocore.View{
				TestID: "plugins-drop-status",
				Style:  nsgocore.Style{Padding: nsgocore.Symmetric(2, 4)},
				Children: []nsgocore.Node{
					appui.Text(st.message, 12, ui.Medium, statusColor),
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
		Style:           nsgocore.Style{Gap: 12, Width: nsgocore.Pct(100)},
		Children:        children,
	}
}

func renderPluginsFloatingTabs(cx *nsgocore.Scope, glass func() bool, tr *i18n.Bundle, uiState *pluginUIState) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	tabBtn := func(id, label string) nsgocore.Node {
		isActive := func() bool { return uiState.tabSig.Get() == id }
		return nsgocore.View{
			TestID: "plugins-tab-" + id,
			Label:  label,
			Role:   nsgocore.RoleButton,
			OnPress: func(nsgocore.PressEvent) {
				uiState.openMenuID.Set("")
				uiState.tabSig.Set(id)
			},
			Style: nsgocore.Style{
				Height:         nsgocore.Pt(30),
				Padding:        nsgocore.Symmetric(0, 16),
				CornerRadius:   999,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				Cursor:         nsgocore.CursorPointer,
			},
			StyleFunc: func() nsgocore.Style {
				if isActive() {
					bg := ui.Alpha(colors.Text(), 0.075)
					if cx != nil && cx.Dark() {
						bg = ui.Alpha(colors.Text(), 0.13)
					}
					return nsgocore.Style{Background: bg}
				}
				return nsgocore.Style{
					Hover: &nsgocore.Style{Background: ui.Alpha(colors.Text(), 0.04)},
				}
			},
			Children: []nsgocore.Node{
				nsgocore.Text{
					Content:  label,
					MaxLines: 1,
					Style:    nsgocore.Style{FontSize: 12.5},
					StyleFunc: func() nsgocore.Style {
						if isActive() {
							return nsgocore.Style{Color: colors.Text(), FontWeight: ui.Semibold}
						}
						return nsgocore.Style{Color: colors.Muted(), FontWeight: ui.Medium}
					},
				},
			},
		}
	}

	return nsgocore.View{
		TestID: "plugins-tab-switcher",
		Style: nsgocore.Style{
			Width:          nsgocore.Pct(100),
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{
					Direction:    nsgocore.Row,
					AlignItems:   nsgocore.AlignCenter,
					Padding:      nsgocore.All(3),
					Gap:          2,
					CornerRadius: 999,
					BorderWidth:  1,
				},
				StyleFunc: func() nsgocore.Style {
					if glass != nil && glass() {
						return appui.GlassCapsuleStyle(cx, 9999, true)
					}
					st := nsgocore.Style{
						Background:  settingsCardBg(cx),
						BorderColor: settingsBorderColor(cx),
					}
					if cx == nil || !cx.Dark() {
						st.Background = colors.Background()
						st.Shadows = []nsgocore.BoxShadow{
							{Offset: nsgocore.Point{Y: 3}, Blur: 14, Color: ui.Black(0.06)},
							{Offset: nsgocore.Point{Y: 1}, Blur: 2, Color: ui.Black(0.04)},
						}
					}
					return st
				},
				Children: []nsgocore.Node{
					tabBtn("discover", tr.T("settings.plugins.tabDiscover")),
					tabBtn("installed", tr.T("settings.plugins.tabInstalled")),
					tabBtn("builtin", tr.T("settings.plugins.tabBuiltin")),
				},
			},
		},
	}
}

func renderPluginsDiscoverEmpty(cx *nsgocore.Scope, tr *i18n.Bundle, uiState *pluginUIState) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return nsgocore.View{
		TestID: "plugins-discover-empty",
		Style: nsgocore.Style{
			Width:          nsgocore.Pct(100),
			Padding:        nsgocore.Symmetric(56, 24),
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			Gap:            10,
		},
		Children: []nsgocore.Node{
			settingsIconBox(cx, icons.Sparkles, settingsCategoryColor("plugins"), 48, 22, 14),
			appui.Text(tr.T("settings.plugins.discoverEmptyTitle"), 15, ui.Semibold, colors.Text),
			nsgocore.Text{
				Content: tr.T("settings.plugins.discoverEmptyDesc"),
				Style: nsgocore.Style{
					FontSize:   12.5,
					LineHeight: 18,
					TextAlign:  nsgocore.TextAlignCenter,
					MaxWidth:   nsgocore.Pt(360),
				},
				StyleFunc: appui.Colored(colors.Muted),
			},
			nsgocore.View{
				TestID: "plugins-discover-custom-btn",
				Label:  tr.T("settings.plugins.customBtn"),
				Role:   nsgocore.RoleButton,
				OnPress: func(nsgocore.PressEvent) {
					uiState.openCustomDialog()
				},
				Style: nsgocore.Style{
					Direction:    nsgocore.Row,
					AlignItems:   nsgocore.AlignCenter,
					Gap:          5,
					Height:       nsgocore.Pt(32),
					Padding:      nsgocore.Symmetric(0, 14),
					CornerRadius: 999,
					Margin:       nsgocore.Edges{Top: 6},
					Cursor:       nsgocore.CursorPointer,
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{
						Background: ui.Alpha(colors.Text(), 0.07),
						Hover:      &nsgocore.Style{Background: ui.Alpha(colors.Text(), 0.12)},
					}
				},
				Children: []nsgocore.Node{
					icons.Node(icons.Plus, 13, colors.Text),
					appui.Text(tr.T("settings.plugins.customBtn"), 12.5, ui.Medium, colors.Text),
				},
			},
		},
	}
}

func renderPluginMinimalGrid(
	cx *nsgocore.Scope,
	host *Host,
	svc *core.Service,
	tr *i18n.Bundle,
	list []core.InstalledPlugin,
	pluginsSig *nsgocore.Signal[[]core.InstalledPlugin],
	selectedPluginID *nsgocore.Signal[string],
	uninstallTarget *nsgocore.Signal[*core.InstalledPlugin],
	stateTick *nsgocore.Signal[int],
	uiState *pluginUIState,
) nsgocore.Node {
	if appui.IsMobileScope(cx) {
		items := make([]nsgocore.Node, 0, len(list))
		for _, pl := range list {
			items = append(items, renderPluginMinimalRow(cx, host, svc, tr, pl, pluginsSig, selectedPluginID, uninstallTarget, stateTick, uiState))
		}
		return nsgocore.View{
			TestID:   "plugins-grid",
			Style:    nsgocore.Style{Gap: 4, Width: nsgocore.Pct(100)},
			Children: items,
		}
	}

	rows := make([]nsgocore.Node, 0, (len(list)+1)/2)
	for i := 0; i < len(list); i += 2 {
		left := nsgocore.View{
			Style:    nsgocore.Style{FlexGrow: 1, FlexBasis: nsgocore.Pt(0), MinWidth: nsgocore.Pt(0)},
			Children: []nsgocore.Node{renderPluginMinimalRow(cx, host, svc, tr, list[i], pluginsSig, selectedPluginID, uninstallTarget, stateTick, uiState)},
		}
		var right nsgocore.Node
		if i+1 < len(list) {
			right = nsgocore.View{
				Style:    nsgocore.Style{FlexGrow: 1, FlexBasis: nsgocore.Pt(0), MinWidth: nsgocore.Pt(0)},
				Children: []nsgocore.Node{renderPluginMinimalRow(cx, host, svc, tr, list[i+1], pluginsSig, selectedPluginID, uninstallTarget, stateTick, uiState)},
			}
		} else {
			right = nsgocore.View{Style: nsgocore.Style{FlexGrow: 1, FlexBasis: nsgocore.Pt(0), MinWidth: nsgocore.Pt(0)}}
		}
		rows = append(rows, nsgocore.View{
			Style:    nsgocore.Style{Direction: nsgocore.Row, Gap: 12, Width: nsgocore.Pct(100)},
			Children: []nsgocore.Node{left, right},
		})
	}
	return nsgocore.View{
		TestID:   "plugins-grid",
		Style:    nsgocore.Style{Gap: 6, Width: nsgocore.Pct(100)},
		Children: rows,
	}
}

func renderPluginMinimalRow(
	cx *nsgocore.Scope,
	host *Host,
	svc *core.Service,
	tr *i18n.Bundle,
	p core.InstalledPlugin,
	pluginsSig *nsgocore.Signal[[]core.InstalledPlugin],
	selectedPluginID *nsgocore.Signal[string],
	uninstallTarget *nsgocore.Signal[*core.InstalledPlugin],
	stateTick *nsgocore.Signal[int],
	uiState *pluginUIState,
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	runtimePl := lookupRuntimePlugin(host, p.ID)
	canUninstall := canUninstallPlugin(p, runtimePl)
	hasWindow := p.Enabled && runtimePl != nil && len(runtimePl.Manifest.UI.Windows) > 0

	nameLine := []nsgocore.Node{
		nsgocore.Text{
			Content:   p.Name,
			MaxLines:  1,
			Style:     nsgocore.Style{FontSize: 14, FontWeight: ui.Medium, FlexShrink: nsgocore.Shrink(1), MinWidth: nsgocore.Pt(0)},
			StyleFunc: appui.Colored(colors.Text),
		},
	}
	if runtimePl != nil && len(runtimePl.Manifest.UI.Windows) > 0 {
		nameLine = append(nameLine, icons.Node(icons.Monitor, 12, colors.Muted))
	}

	descText := strings.TrimSpace(p.Description)
	if !p.Enabled {
		prefix := tr.T("settings.plugins.disabled")
		if descText != "" {
			descText = prefix + " · " + descText
		} else {
			descText = prefix
		}
	}

	textChildren := []nsgocore.Node{
		nsgocore.View{
			Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 5, MinWidth: nsgocore.Pt(0)},
			Children: nameLine,
		},
	}
	if descText != "" {
		textChildren = append(textChildren, nsgocore.Text{
			Content:   descText,
			MaxLines:  1,
			Style:     nsgocore.Style{FontSize: 12},
			StyleFunc: appui.Colored(colors.Muted),
		})
	}

	menuRow := func(testID, label string, icon func() *icons.Icon, danger bool, onSelect func()) nsgocore.Node {
		fg := colors.Text
		if danger {
			fg = colors.Danger
		}
		return nsgocore.View{
			TestID: testID,
			Label:  label,
			Role:   nsgocore.RoleButton,
			OnPress: func(nsgocore.PressEvent) {
				uiState.openMenuID.Set("")
				if onSelect != nil {
					onSelect()
				}
			},
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Height:       nsgocore.Pt(31),
				Padding:      nsgocore.Symmetric(0, 9),
				CornerRadius: 7,
				Gap:          8,
				Cursor:       nsgocore.CursorPointer,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{
					Hover: &nsgocore.Style{Background: colors.Hover()},
				}
			},
			Children: []nsgocore.Node{
				icons.Node(icon, 14, fg),
				nsgocore.Text{
					Content:   label,
					MaxLines:  1,
					Style:     nsgocore.Style{FontSize: 12.5, FlexGrow: 1},
					StyleFunc: appui.Colored(fg),
				},
			},
		}
	}

	menuItems := []nsgocore.Node{
		menuRow("plugin-card-detail-"+p.ID, tr.T("settings.plugins.settingsAndPermissions"), icons.Settings, false, func() {
			selectedPluginID.Set(p.ID)
		}),
	}
	if hasWindow && host != nil {
		win := runtimePl.Manifest.UI.Windows[0]
		menuItems = append(menuItems, menuRow("plugin-card-open-"+p.ID, tr.T("settings.plugins.openPluginWindow"), icons.ExternalLink, false, func() {
			_ = host.OpenPluginWindow(p.ID, win.ID, nil)
		}))
	}
	toggleLabel := tr.T("settings.plugins.enable")
	if p.Enabled {
		toggleLabel = tr.T("settings.plugins.disable")
	}
	menuItems = append(menuItems, menuRow("plugin-card-toggle-"+p.ID, toggleLabel, icons.SlidersHorizontal, false, func() {
		togglePluginEnabled(host, svc, p.ID, !p.Enabled, pluginsSig, stateTick)
	}))
	if canUninstall && uninstallTarget != nil {
		target := p
		menuItems = append(menuItems,
			appui.HairlineDivider(cx, nsgocore.Symmetric(4, 6)),
			menuRow("plugin-card-uninstall-"+p.ID, tr.T("settings.plugins.uninstall"), icons.Trash, true, func() {
				uninstallTarget.Set(&target)
			}),
		)
	}

	menuTr, menuOrigin, menuStart, menuEnd := overlayPopupMotion(cx, host, nil, nsgocore.PlaceBottom, nsgocore.AlignEnd)
	isMenuOpen := func() bool { return uiState.openMenuID.Get() == p.ID }

	morePopover := base.Popover{
		TestID:    "plugin-card-more-" + p.ID,
		Open:      isMenuOpen,
		Placement: nsgocore.PlaceBottom,
		Align:     nsgocore.AlignEnd,
		Offset:    4,
		Margin:    8,
		OnOpenChange: func(v bool, _ base.Reason) {
			if v {
				uiState.openMenuID.Set(p.ID)
			} else if uiState.openMenuID.Get() == p.ID {
				uiState.openMenuID.Set("")
			}
		},
		Style: nsgocore.Style{
			Width:          nsgocore.Pt(28),
			Height:         nsgocore.Pt(28),
			CornerRadius:   999,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			FlexShrink:     nsgocore.NoShrink,
			Cursor:         nsgocore.CursorPointer,
		},
		StyleFunc: func() nsgocore.Style {
			if isMenuOpen() {
				return nsgocore.Style{Background: ui.Alpha(colors.Text(), 0.08)}
			}
			return nsgocore.Style{
				Hover: &nsgocore.Style{Background: ui.Alpha(colors.Text(), 0.07)},
			}
		},
		PopupStyle: nsgocore.Style{
			Width:           nsgocore.Pt(176),
			Padding:         nsgocore.All(5),
			CornerRadius:    12,
			BorderWidth:     1,
			Gap:             1,
			TransformOrigin: menuOrigin,
			Transition:      menuTr,
		},
		PopupStyleFunc: func() nsgocore.Style {
			t, o, _, _ := overlayPopupMotion(cx, host, nil, nsgocore.PlaceBottom, nsgocore.AlignEnd)
			st := overlayPopupStyle(cx, host, nil, 12)
			st.TransformOrigin = o
			st.Transition = t
			return st
		},
		StartingStyle: menuStart,
		EndingStyle:   menuEnd,
		Trigger: nsgocore.View{
			Label: tr.T("settings.plugins.moreActions"),
			Style: nsgocore.Style{
				Width:          nsgocore.Pt(28),
				Height:         nsgocore.Pt(28),
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
			},
			Children: []nsgocore.Node{
				icons.Node(icons.Ellipsis, 16, colors.Muted),
			},
		},
		Children: menuItems,
	}

	return nsgocore.View{
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			Gap:          6,
			Padding:      nsgocore.Edges{Top: 9, Right: 6, Bottom: 9, Left: 8},
			CornerRadius: 12,
			BorderCurve:  nsgocore.BorderCurveContinuous,
		},
		StyleFunc: func() nsgocore.Style {
			st := nsgocore.Style{
				Hover: &nsgocore.Style{Background: ui.Alpha(colors.Text(), 0.042)},
			}
			if isMenuOpen() {
				st.Background = ui.Alpha(colors.Text(), 0.048)
			}
			if !p.Enabled {
				st.Opacity = nsgocore.Alpha(0.56)
			}
			return st
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				TestID: "plugin-card-" + p.ID,
				Label:  p.Name,
				Role:   nsgocore.RoleButton,
				OnPress: func(nsgocore.PressEvent) {
					uiState.openMenuID.Set("")
					selectedPluginID.Set(p.ID)
				},
				Style: nsgocore.Style{
					Direction:  nsgocore.Row,
					AlignItems: nsgocore.AlignCenter,
					Gap:        12,
					FlexGrow:   1,
					FlexShrink: nsgocore.Shrink(1),
					MinWidth:   nsgocore.Pt(0),
					Cursor:     nsgocore.CursorPointer,
				},
				Children: []nsgocore.Node{
					renderPluginIcon(cx, host, p.ID, runtimePl, 40, 19, 11),
					nsgocore.View{
						Style:    nsgocore.Style{FlexGrow: 1, FlexShrink: nsgocore.Shrink(1), MinWidth: nsgocore.Pt(0), Gap: 2},
						Children: textChildren,
					},
				},
			},
			morePopover,
		},
	}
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
	canUninstall := canUninstallPlugin(p, runtimePl)

	actionNodes := []nsgocore.Node{
		appSwitch(cx, host, nil, "plugin-detail-toggle-"+p.ID, func() bool { return p.Enabled }, func(v bool) {
			togglePluginEnabled(host, svc, p.ID, v, pluginsSig, stateTick)
		}),
	}
	if p.Enabled && runtimePl != nil && len(runtimePl.Manifest.UI.Windows) > 0 && host != nil {
		win := runtimePl.Manifest.UI.Windows[0]
		btnLabel := win.Title
		if btnLabel == "" {
			btnLabel = tr.T("settings.plugins.openPluginWindow")
		}
		actionNodes = append(actionNodes, nsgocore.View{
			TestID: "settings-plugin-open-" + p.ID,
			Label:  btnLabel,
			Role:   nsgocore.RoleButton,
			OnPress: func(nsgocore.PressEvent) {
				_ = host.OpenPluginWindow(p.ID, win.ID, nil)
			},
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Gap:          5,
				Height:       nsgocore.Pt(32),
				Padding:      nsgocore.Symmetric(0, 13),
				CornerRadius: 999,
				Cursor:       nsgocore.CursorPointer,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{
					Background: ui.Alpha(colors.Text(), 0.065),
					Hover:      &nsgocore.Style{Background: ui.Alpha(colors.Text(), 0.11)},
				}
			},
			Children: []nsgocore.Node{
				appui.Text(btnLabel, 12.5, ui.Medium, colors.Text),
			},
		})
	}

	heroSub := strings.TrimSpace(p.Description)
	if heroSub == "" {
		heroSub = p.ID
	}

	heroRow := nsgocore.View{
		TestID: "plugin-detail-" + p.ID,
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifySpaceBetween,
			Wrap:           nsgocore.Wrap,
			Gap:            14,
			Padding:        nsgocore.Edges{Bottom: 22},
			Borders:        nsgocore.Edges{Bottom: 1},
		},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{BorderColors: nsgocore.EdgeColors{Bottom: settingsDividerColor(cx)}}
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{
					Direction:  nsgocore.Row,
					AlignItems: nsgocore.AlignCenter,
					Gap:        14,
					FlexGrow:   1,
					FlexShrink: nsgocore.Shrink(1),
					MinWidth:   nsgocore.Pt(200),
				},
				Children: []nsgocore.Node{
					renderPluginIcon(cx, host, p.ID, runtimePl, 52, 24, 14),
					nsgocore.View{
						Style: nsgocore.Style{FlexGrow: 1, FlexShrink: nsgocore.Shrink(1), MinWidth: nsgocore.Pt(0), Gap: 3},
						Children: []nsgocore.Node{
							nsgocore.View{
								Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
								Children: []nsgocore.Node{
									appui.Text(p.Name, 20, ui.Semibold, colors.Text),
									nsgocore.Text{
										Content:   "v" + p.Version,
										Style:     nsgocore.Style{FontSize: 12, FontFamily: ui.Mono},
										StyleFunc: appui.Colored(colors.Muted),
									},
								},
							},
							appui.Text(heroSub, 12.5, ui.Regular, colors.Muted),
						},
					},
				},
			},
			nsgocore.View{
				Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 10, FlexShrink: nsgocore.NoShrink},
				Children: actionNodes,
			},
		},
	}

	sections := make([]nsgocore.Node, 0, 6)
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
	sections = append(sections, heroRow)
	if runtimePl != nil && runtimePl.Manifest.UI.Settings != nil {
		if nativeSettingsCard := renderNativePluginSettingsCard(cx, host, runtimePl); nativeSettingsCard != nil {
			sections = append(sections, nativeSettingsCard)
		}
	}
	sections = append(sections, renderPluginDetailPermissionsCard(cx, host, tr, p, runtimePl, stateTick))
	if settingsCard := renderPluginDetailSettingsCard(cx, host, tr, p, runtimePl, stateTick); settingsCard != nil {
		sections = append(sections, settingsCard)
	}
	sections = append(sections, renderPluginDetailOverviewCard(cx, host, tr, p, runtimePl))

	if canUninstall && uninstallTarget != nil {
		target := p
		sections = append(sections, nsgocore.View{
			Style: nsgocore.Style{
				Direction:      nsgocore.Row,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifySpaceBetween,
				Gap:            12,
				Padding:        nsgocore.Edges{Top: 16},
				Borders:        nsgocore.Edges{Top: 1},
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{BorderColors: nsgocore.EdgeColors{Top: settingsDividerColor(cx)}}
			},
			Children: []nsgocore.Node{
				appui.Text(tr.T("settings.plugins.uninstallHint"), 12, ui.Regular, colors.Muted),
				nsgocore.View{
					TestID: "plugin-detail-uninstall-" + p.ID,
					Label:  tr.T("settings.plugins.uninstall"),
					Role:   nsgocore.RoleButton,
					OnPress: func(nsgocore.PressEvent) {
						uninstallTarget.Set(&target)
					},
					Style: nsgocore.Style{
						Direction:    nsgocore.Row,
						AlignItems:   nsgocore.AlignCenter,
						Height:       nsgocore.Pt(30),
						Padding:      nsgocore.Symmetric(0, 13),
						CornerRadius: 999,
						Cursor:       nsgocore.CursorPointer,
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{
							Background: colors.Danger().Faded(0.11),
							Hover:      &nsgocore.Style{Background: colors.Danger().Faded(0.18)},
						}
					},
					Children: []nsgocore.Node{
						appui.Text(tr.T("settings.plugins.uninstall"), 12.5, ui.Medium, colors.Danger),
					},
				},
			},
		})
	} else {
		sections = append(sections, appui.Text(tr.T("settings.plugins.bundledHint"), 12, ui.Regular, colors.Muted))
	}

	return nsgocore.View{
		TestID:   "plugin-detail-view",
		Style:    nsgocore.Style{Gap: 24, Width: nsgocore.Pct(100), Padding: nsgocore.Edges{Top: 6, Left: 6, Right: 6, Bottom: 12}},
		Children: sections,
	}
}

func renderPluginBorderlessList(cx *nsgocore.Scope, rows []nsgocore.Node) nsgocore.Node {
	children := make([]nsgocore.Node, 0, len(rows)*2)
	for i, row := range rows {
		if i > 0 {
			children = append(children, settingsDivider(cx, 4))
		}
		children = append(children, row)
	}
	return nsgocore.View{
		Style:    nsgocore.Style{Direction: nsgocore.Column},
		Children: children,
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
		valStyle := nsgocore.Style{FontSize: 13, FontWeight: ui.Regular}
		if mono {
			valStyle.FontFamily = ui.Mono
			valStyle.FontSize = 12
		}
		return nsgocore.View{
			Style: nsgocore.Style{
				Direction:      nsgocore.Row,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifySpaceBetween,
				MinHeight:      nsgocore.Pt(44),
				Padding:        nsgocore.Symmetric(10, 4),
				Gap:            12,
			},
			Children: []nsgocore.Node{
				appui.Text(label, 12.5, ui.Regular, colors.Muted),
				nsgocore.Text{Content: value, Style: valStyle, StyleFunc: appui.Colored(colors.Text)},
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
					Padding:        nsgocore.Symmetric(8, 4),
					Gap:            8,
				},
				Children: []nsgocore.Node{
					appui.Text(tr.T("settings.plugins.uiWindowsTitle")+" · "+title, 12.5, ui.Regular, colors.Muted),
					openBtn,
				},
			})
		}
	}

	return nsgocore.View{
		TestID: "plugin-detail-overview-" + p.ID,
		Style:  nsgocore.Style{Gap: 6},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style:    nsgocore.Style{Padding: nsgocore.Symmetric(0, 4)},
				Children: []nsgocore.Node{appui.Text(tr.T("settings.plugins.metaSection"), 12.5, ui.Medium, colors.Muted)},
			},
			renderPluginBorderlessList(cx, rows),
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
	var rows []nsgocore.Node
	if host != nil && host.pluginHost != nil && runtimePl != nil {
		grants := pluginDeclaredGrants(runtimePl.Manifest)
		pluginID := runtimePl.Manifest.ID
		for _, capability := range grants {
			capName := capability
			label := pluginGrantLabel(tr, runtimePl.Manifest, capName)
			rows = append(rows, nsgocore.View{
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
					MinHeight:      nsgocore.Pt(46),
					Padding:        nsgocore.Symmetric(10, 4),
					Gap:            16,
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style:    nsgocore.Style{FlexGrow: 1, FlexShrink: nsgocore.Shrink(1), MinWidth: nsgocore.Pt(0), Gap: 2},
						Children: []nsgocore.Node{appui.Text(label, 13.5, ui.Medium, colors.Text)},
					},
					appSwitch(cx, host, nil, "plugin-grant-"+pluginID+"-"+capName, func() bool {
						if stateTick != nil {
							_ = stateTick.Get()
						}
						return host.pluginHost.HasUIGrant(pluginID, capName)
					}, func(allowed bool) {
						host.pluginHost.SetUIGrant(pluginID, capName, allowed)
						if stateTick != nil {
							stateTick.Set(stateTick.Get() + 1)
						}
					}),
				},
			})
		}
	}
	if len(rows) == 0 {
		rows = append(rows, nsgocore.View{
			Style:    nsgocore.Style{Padding: nsgocore.Symmetric(10, 4)},
			Children: []nsgocore.Node{appui.Text(tr.T("settings.plugins.noPermissions"), 12.5, ui.Regular, colors.Muted)},
		})
	}

	return nsgocore.View{
		TestID: "plugin-detail-permissions-" + p.ID,
		Style:  nsgocore.Style{Gap: 6},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style:    nsgocore.Style{Padding: nsgocore.Symmetric(0, 4)},
				Children: []nsgocore.Node{appui.Text(tr.T("settings.plugins.permissionsTitle"), 12.5, ui.Medium, colors.Muted)},
			},
			renderPluginBorderlessList(cx, rows),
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
			Style:    nsgocore.Style{Padding: nsgocore.Symmetric(10, 4)},
			Children: []nsgocore.Node{sn},
		})
	}

	return nsgocore.View{
		TestID: "plugin-detail-settings-" + p.ID,
		Style:  nsgocore.Style{Gap: 6},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style:    nsgocore.Style{Padding: nsgocore.Symmetric(0, 4)},
				Children: []nsgocore.Node{appui.Text(tr.T("settings.plugins.settingsTitle"), 12.5, ui.Medium, colors.Muted)},
			},
			renderPluginBorderlessList(cx, rows),
		},
	}
}

func renderCustomPluginDialog(
	cx *nsgocore.Scope,
	host *Host,
	svc *core.Service,
	tr *i18n.Bundle,
	uiState *pluginUIState,
	pluginsSig *nsgocore.Signal[[]core.InstalledPlugin],
	dropStatus *nsgocore.Signal[pluginDropStatus],
	stateTick *nsgocore.Signal[int],
) nsgocore.Node {
	colors := ui.ColorsOf(cx)

	installFromURL := func() {
		raw := strings.TrimSpace(uiState.customURLSig.Get())
		if raw == "" || svc == nil || uiState.customBusySig.Get() {
			return
		}
		uiState.customBusySig.Set(true)
		uiState.customErrSig.Set("")
		go func() {
			installed, err := svc.InstallPluginFromURL(raw)
			done := func() {
				uiState.customBusySig.Set(false)
				if err != nil {
					uiState.customErrSig.Set(tr.Tf("settings.plugins.installFailed", map[string]any{"error": err.Error()}))
					return
				}
				if host != nil {
					host.SyncPlugins()
				}
				if next, listErr := svc.ListInstalledPlugins(); listErr == nil && pluginsSig != nil {
					pluginsSig.Set(next)
				}
				if stateTick != nil {
					stateTick.Set(stateTick.Get() + 1)
				}
				if installed != nil && tr != nil {
					notifyPluginMessage(uiState, dropStatus, false, tr.Tf("settings.plugins.installSuccess", map[string]any{
						"name":    installed.Name,
						"version": installed.Version,
					}))
				}
				uiState.customURLSig.Set("")
				uiState.closeCustomDialog()
			}
			if host != nil {
				host.Post(done)
			} else {
				done()
			}
		}()
	}

	tabItem := func(id, label string) nsgocore.Node {
		active := func() bool { return uiState.customTabSig.Get() == id }
		return nsgocore.View{
			TestID: "custom-plugin-tab-" + id,
			Label:  label,
			Role:   nsgocore.RoleButton,
			OnPress: func(nsgocore.PressEvent) {
				uiState.customErrSig.Set("")
				uiState.customTabSig.Set(id)
			},
			Style: nsgocore.Style{
				FlexGrow:       1,
				FlexBasis:      nsgocore.Pt(0),
				Height:         nsgocore.Pt(30),
				CornerRadius:   999,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				Cursor:         nsgocore.CursorPointer,
			},
			StyleFunc: func() nsgocore.Style {
				if active() {
					return nsgocore.Style{
						Background: settingsInnerBg(cx),
					}
				}
				return nsgocore.Style{}
			},
			Children: []nsgocore.Node{
				nsgocore.Text{
					Content:  label,
					MaxLines: 1,
					Style:    nsgocore.Style{FontSize: 12.5},
					StyleFunc: func() nsgocore.Style {
						if active() {
							return nsgocore.Style{Color: colors.Text(), FontWeight: ui.Semibold}
						}
						return nsgocore.Style{Color: colors.Muted(), FontWeight: ui.Medium}
					},
				},
			},
		}
	}

	pluginsDir := ""
	if svc != nil {
		pluginsDir = svc.GetPluginsDir()
	}

	return appDialog(cx, host, nil, appui.DialogSpec{
		TestID: "custom-plugin-dialog",
		Open:   uiState.customOpenSig.Get,
		OnOpenChange: func(v bool, _ base.Reason) {
			if !v {
				uiState.closeCustomDialog()
			}
		},
		Title: tr.T("settings.plugins.customDialogTitle"),
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{
					Direction:    nsgocore.Row,
					Padding:      nsgocore.All(3),
					Gap:          2,
					CornerRadius: 999,
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{Background: ui.Alpha(colors.Text(), 0.065)}
				},
				Children: []nsgocore.Node{
					tabItem("local", tr.T("settings.plugins.customTabLocal")),
					tabItem("url", tr.T("settings.plugins.customTabURL")),
				},
			},
			nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
				if uiState.customTabSig.Get() == "url" {
					return nsgocore.View{
						Style: nsgocore.Style{Gap: 8},
						Children: []nsgocore.Node{
							appui.Text("manifest.json URL", 12, ui.Medium, colors.Muted),
							appui.Input(appui.InputSpec{
								TestID:      "custom-plugin-url-input",
								Placeholder: tr.T("settings.plugins.customURLPlaceholder"),
								Value:       uiState.customURLSig.Get,
								OnChange:    uiState.customURLSig.Set,
								OnSubmit:    func(string) { installFromURL() },
								FullWidth:   true,
								Style:       nsgocore.Style{CornerRadius: 10},
							}),
							appui.Text(tr.T("settings.plugins.customURLHelp"), 11.5, ui.Regular, colors.Muted),
							nsgocore.Show{
								When: func() bool { return uiState.customErrSig.Get() != "" },
								Then: func(*nsgocore.Scope) nsgocore.Node {
									return appui.Text(uiState.customErrSig.Get(), 11.5, ui.Medium, colors.Danger)
								},
							},
						},
					}
				}

				return nsgocore.View{
					Style: nsgocore.Style{Gap: 10},
					Children: []nsgocore.Node{
						appui.Text(tr.T("settings.plugins.customLocalTitle"), 12, ui.Medium, colors.Muted),
						nsgocore.View{
							Style: nsgocore.Style{
								MinHeight:      nsgocore.Pt(38),
								Padding:        nsgocore.Symmetric(8, 12),
								CornerRadius:   10,
								BorderWidth:    1,
								JustifyContent: nsgocore.JustifyCenter,
							},
							StyleFunc: func() nsgocore.Style {
								return nsgocore.Style{
									Background:  settingsCardBg(cx),
									BorderColor: settingsBorderColor(cx),
								}
							},
							Children: []nsgocore.Node{
								nsgocore.Text{
									Content:   pluginsDir,
									MaxLines:  2,
									Style:     nsgocore.Style{FontSize: 11.5, FontFamily: ui.Mono},
									StyleFunc: appui.Colored(colors.Text),
								},
							},
						},
						appui.Text(tr.T("settings.plugins.customLocalDesc"), 11.5, ui.Regular, colors.Muted),
						nsgocore.View{
							Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 8, Padding: nsgocore.Edges{Top: 2}},
							Children: []nsgocore.Node{
								nsgocore.View{
									TestID: "custom-plugin-open-dir",
									Label:  tr.T("settings.plugins.openFolder"),
									Role:   nsgocore.RoleButton,
									OnPress: func(nsgocore.PressEvent) {
										if svc != nil {
											_ = svc.OpenPluginsFolder()
										}
									},
									Style: nsgocore.Style{
										Direction:    nsgocore.Row,
										AlignItems:   nsgocore.AlignCenter,
										Gap:          6,
										Height:       nsgocore.Pt(32),
										Padding:      nsgocore.Symmetric(0, 14),
										CornerRadius: 999,
										Cursor:       nsgocore.CursorPointer,
									},
									StyleFunc: func() nsgocore.Style {
										return nsgocore.Style{
											Background: ui.Alpha(colors.Text(), 0.08),
											Hover:      &nsgocore.Style{Background: ui.Alpha(colors.Text(), 0.13)},
										}
									},
									Children: []nsgocore.Node{
										icons.Node(icons.FolderOpen, 13, colors.Text),
										appui.Text(tr.T("settings.plugins.openFolder"), 12.5, ui.Medium, colors.Text),
									},
								},
								nsgocore.View{
									TestID: "custom-plugin-refresh",
									Label:  tr.T("settings.plugins.refresh"),
									Role:   nsgocore.RoleButton,
									OnPress: func(nsgocore.PressEvent) {
										rescanPluginsAndSync(host, svc, tr, pluginsSig, uiState, dropStatus, stateTick)
									},
									Style: nsgocore.Style{
										Direction:    nsgocore.Row,
										AlignItems:   nsgocore.AlignCenter,
										Gap:          6,
										Height:       nsgocore.Pt(32),
										Padding:      nsgocore.Symmetric(0, 14),
										CornerRadius: 999,
										BorderWidth:  1,
										Cursor:       nsgocore.CursorPointer,
									},
									StyleFunc: func() nsgocore.Style {
										return nsgocore.Style{
											BorderColor: settingsBorderColor(cx),
											Hover:       &nsgocore.Style{Background: ui.Alpha(colors.Text(), 0.06)},
										}
									},
									Children: []nsgocore.Node{
										icons.Node(icons.RefreshCw, 13, colors.Text),
										appui.Text(tr.T("settings.plugins.refresh"), 12.5, ui.Medium, colors.Text),
									},
								},
							},
						},
					},
				}
			}),
			nsgocore.View{
				Style: nsgocore.Style{
					Gap:     4,
					Padding: nsgocore.Edges{Top: 12},
					Borders: nsgocore.Edges{Top: 1},
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{BorderColors: nsgocore.EdgeColors{Top: settingsDividerColor(cx)}}
				},
				Children: []nsgocore.Node{
					appui.Text(tr.T("settings.plugins.customAboutTitle"), 12, ui.Semibold, colors.Text),
					appui.Text(tr.T("settings.plugins.customAboutDesc"), 11.5, ui.Regular, colors.Muted),
				},
			},
		},
		Footer: []nsgocore.Node{
			appui.Button(appui.ButtonSpec{
				TestID:  "custom-plugin-close",
				Text:    tr.T("common.close"),
				Variant: ui.ButtonGhost,
				OnPress: uiState.closeCustomDialog,
			}),
			nsgocore.Show{
				When: func() bool { return uiState.customTabSig.Get() == "url" },
				Then: func(*nsgocore.Scope) nsgocore.Node {
					return appui.Button(appui.ButtonSpec{
						TestID: "custom-plugin-install-submit",
						TextFunc: func() string {
							if uiState.customBusySig.Get() {
								return tr.T("settings.plugins.installing")
							}
							return tr.T("settings.plugins.installAction")
						},
						Variant:  ui.ButtonPrimary,
						Disabled: func() bool { return uiState.customBusySig.Get() || strings.TrimSpace(uiState.customURLSig.Get()) == "" },
						OnPress:  installFromURL,
					})
				},
			},
		},
	})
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
