package nsapp

import (
	"fmt"
	"net/url"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/plugin"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

// InspectorPluginAction describes an enabled plugin's inspector action button
// for the currently selected item.
type InspectorPluginAction struct {
	PluginID string
	ActionID string
	Title    string
	WindowID string
}

// InspectorPluginActions returns enabled plugin inspector actions whose
// extension/mime filters match item (or all inspector actions when unfiltered).
func (h *Host) InspectorPluginActions(item core.Item) []InspectorPluginAction {
	if h == nil || h.pluginHost == nil {
		return nil
	}
	var out []InspectorPluginAction
	for _, pl := range h.pluginHost.Plugins() {
		if !pl.Enabled || len(pl.Manifest.UI.Inspector) == 0 {
			continue
		}
		if !pluginMatchesItem(pl.Manifest, item) {
			continue
		}
		for _, act := range pl.Manifest.UI.Inspector {
			if act.Type != "window" || act.Window == "" {
				continue
			}
			out = append(out, InspectorPluginAction{
				PluginID: pl.Manifest.ID,
				ActionID: act.ID,
				Title:    act.Title,
				WindowID: act.Window,
			})
		}
	}
	return out
}

func pluginMatchesItem(m core.PluginManifest, item core.Item) bool {
	if len(m.Extensions) == 0 && len(m.MimePrefixes) == 0 {
		return true
	}
	ext := itemExtension(item)
	for _, e := range m.Extensions {
		if strings.EqualFold(strings.TrimPrefix(strings.TrimSpace(e), "."), ext) && ext != "" {
			return true
		}
	}
	mimeType := strings.ToLower(strings.TrimSpace(item.MimeType))
	for _, p := range m.MimePrefixes {
		prefix := strings.ToLower(strings.TrimSpace(p))
		if prefix != "" && mimeType != "" && strings.HasPrefix(mimeType, prefix) {
			return true
		}
	}
	return false
}

func buildPluginEntryURL(entry string) string {
	parts := strings.Split(strings.TrimPrefix(entry, "/"), "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return "bowerplugin://localhost/" + strings.Join(parts, "/")
}

func resolvePluginWindowEntry(pl *plugin.Plugin, windowID string) (core.PluginUIEntry, bool) {
	if pl == nil {
		return core.PluginUIEntry{}, false
	}
	for _, w := range pl.Manifest.UI.Windows {
		if w.ID == windowID {
			return w, true
		}
	}
	return core.PluginUIEntry{}, false
}

// OpenPluginWindow opens or focuses a declared ui.windows WebView window for
// pluginID, optionally bound to item for /_api/asset* and /_api/asset/save.
func (h *Host) OpenPluginWindow(pluginID, windowID string, item *core.Item) error {
	if h == nil || h.pluginHost == nil {
		return fmt.Errorf("plugin host unavailable")
	}
	pl, ok := h.pluginHost.Get(pluginID)
	if !ok || !h.pluginHost.IsEnabled(pluginID) {
		return fmt.Errorf("plugin %s is not enabled", pluginID)
	}
	entry, ok := resolvePluginWindowEntry(pl, windowID)
	if !ok {
		return fmt.Errorf("plugin window %s.%s not found", pluginID, windowID)
	}
	if h.app == nil {
		return nil
	}

	var selected core.Item
	if item != nil {
		selected = *item
	}
	winKey := fmt.Sprintf("plugin:%s:%s", pluginID, windowID)
	title := entry.Title
	if title == "" {
		title = pl.Manifest.Name
	}

	h.RunOnMain(func() {
		if h.FocusWindow(winKey) {
			return
		}
		opts := desktop.WindowOptions{
			Key:    winKey,
			Title:  title,
			Width:  nsgocore.Points(980),
			Height: nsgocore.Points(700),
		}
		content := h.wrapWindow(winKey, func(cx *nsgocore.Scope) nsgocore.Node {
			webRef := &nsgocore.Ref{}
			var source nsgocore.WebSource
			var injected string
			var onMsg func(string)
			var onDownload func(nsgocore.WebDownload)

			if entry.Entry != "" {
				_ = cx.ServeSchemeRequest("bowerplugin", func(r *nsgocore.WebSchemeRequest) *nsgocore.WebSchemeResponse {
					return servePluginSchemeRequest(h, pl, selected, r)
				})
				source = nsgocore.WebSrc(buildPluginEntryURL(entry.Entry))
				injected = pluginAPIFetchShimJS
				onMsg = func(data string) {
					handlePluginAPIBridgeMessage(h, pl, selected, webRef, data)
				}
			} else if entry.URL != "" {
				source = nsgocore.WebSrc(entry.URL)
				if entry.InterceptDownloads {
					onDownload = func(dl nsgocore.WebDownload) {
						if dl.State != nsgocore.WebDownloadFinished || strings.TrimSpace(dl.Path) == "" || h.svc == nil {
							return
						}
						go func(path string) {
							imported, err := h.svc.ImportFiles([]string{path})
							h.Post(func() {
								ws := h.ensureMainWorkspace()
								if ws == nil {
									return
								}
								if err != nil {
									ws.Toast(ui.ToastError, err.Error())
									return
								}
								if len(imported) > 0 {
									ws.RefreshAll()
									ws.Toast(ui.ToastSuccess, imported[0].Name)
								}
							})
						}(dl.Path)
					}
				}
			}

			colors := ui.ColorsOf(cx)
			return nsgocore.WebView{
				TestID:                        "plugin-window-webview",
				Ref:                           webRef,
				Source:                        source,
				Incognito:                     entry.Entry != "",
				InjectedJavaScriptBeforeContent: injected,
				OnMessage:                     onMsg,
				OnDownload:                    onDownload,
				Style:                         ui.FillRest,
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{Background: colors.Background()}
				},
			}
		})
		w := desktop.OpenWindow(h.app, opts, content)
		if w != nil {
			h.mu.Lock()
			h.keyedWins[winKey] = w
			h.mu.Unlock()
			w.OnClosing(h.app, func(*desktop.WindowClosing) {
				h.mu.Lock()
				delete(h.keyedWins, winKey)
				delete(h.winScopes, winKey)
				h.mu.Unlock()
			})
		}
	})
	return nil
}
