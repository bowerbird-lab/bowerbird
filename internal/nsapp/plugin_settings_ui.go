package nsapp

import (
	"fmt"
	"slices"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/internal/plugin"
	appui "bowerbird/pkg/ui"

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

// renderPluginConfigPanel renders declared manifest.Settings controls and
// manifest.Permissions UI grant toggles for an enabled plugin.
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
	grants := pluginDeclaredGrants(pl.Manifest)
	settings := pl.Manifest.Settings
	if len(grants) == 0 && len(settings) == 0 {
		return nil
	}

	colors := ui.ColorsOf(cx)
	pluginID := pl.Manifest.ID
	var children []nsgocore.Node

	for _, setting := range settings {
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
			control = appui.Select(appui.SelectSpec[string]{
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

	for _, capability := range grants {
		capName := capability
		children = append(children, appui.Checkbox(
			"plugin-grant-"+pluginID+"-"+capName,
			pluginGrantLabel(tr, pl.Manifest, capName),
			func() bool {
				if stateTick != nil {
					_ = stateTick.Get()
				}
				return host.pluginHost.UIGranted(pluginID, capName)
			},
			func(allowed bool) {
				host.pluginHost.SetUIGrant(pluginID, capName, allowed)
				if stateTick != nil {
					stateTick.Set(stateTick.Get() + 1)
				}
			},
		))
	}

	return nsgocore.View{
		TestID: "plugin-config-" + pluginID,
		Style: nsgocore.Style{
			Padding: nsgocore.Edges{Top: 6, Right: 8, Bottom: 8, Left: 12},
			Gap:     6,
		},
		Children: children,
	}
}
