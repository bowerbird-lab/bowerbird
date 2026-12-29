package nsapp

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/internal/plugin"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

type PluginMonitorEntry struct {
	plugin.PluginRuntimeStats
	OpenWindows []string
	ActivePages []string
}

type PluginMonitorSnapshot struct {
	CapturedAt          time.Time
	HeapAllocBytes      uint64
	HeapInuseBytes      uint64
	SysBytes            uint64
	NumGC               uint32
	NumGoroutine        int
	TotalPlugins        int
	EnabledPlugins      int
	RunningPlugins      int
	StalePlugins        int
	TotalJSSessions     int
	TotalWasmSessions   int
	TotalInFlightHooks  int
	TotalWasmLinear     uint64
	TotalJSAllocated    int64
	TotalCachedWasm     int
	TotalCachedWasmSize int64
	TotalCachedJS       int
	TotalSQLiteDBs      int
	TotalOpenWindows    int
	TotalActivePages    int
	Plugins             []PluginMonitorEntry
}

func (h *Host) PluginMonitorSnapshot() PluginMonitorSnapshot {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)

	snap := PluginMonitorSnapshot{
		CapturedAt:     time.Now(),
		HeapAllocBytes: ms.HeapAlloc,
		HeapInuseBytes: ms.HeapInuse,
		SysBytes:       ms.Sys,
		NumGC:          ms.NumGC,
		NumGoroutine:   runtime.NumGoroutine(),
	}
	if h == nil || h.pluginHost == nil {
		return snap
	}

	openWinsByPlugin := map[string][]string{}
	activePagesByPlugin := map[string][]string{}

	h.mu.RLock()
	for k, w := range h.keyedWins {
		if w == nil || w.Closed() {
			continue
		}
		rest, ok := strings.CutPrefix(k, "plugin:")
		if !ok {
			continue
		}
		pid, winID, _ := strings.Cut(rest, ":")
		if pid == "" {
			continue
		}
		label := winID
		if label == "" {
			label = k
		}
		openWinsByPlugin[pid] = append(openWinsByPlugin[pid], label)
	}
	seenWS := map[*Workspace]struct{}{}
	collectWS := func(key string, ws *Workspace) {
		if ws == nil || ws.nav == nil {
			return
		}
		if _, seen := seenWS[ws]; seen {
			return
		}
		seenWS[ws] = struct{}{}
		nav := ws.nav.GetUntracked()
		if pid, pageID, ok := parsePluginPageNav(nav); ok {
			activePagesByPlugin[pid] = append(activePagesByPlugin[pid], fmt.Sprintf("%s:%s", key, pageID))
		}
	}
	if h.mainWS != nil {
		collectWS("main", h.mainWS)
	}
	for k, ws := range h.workspaces {
		collectWS(k, ws)
	}
	h.mu.RUnlock()

	hostSnap := h.pluginHost.RuntimeSnapshot()
	snap.TotalPlugins = hostSnap.TotalPlugins
	snap.EnabledPlugins = hostSnap.EnabledPlugins
	snap.TotalJSSessions = hostSnap.TotalJSSessions
	snap.TotalWasmSessions = hostSnap.TotalWasmSessions
	snap.TotalInFlightHooks = hostSnap.TotalInFlightHooks
	snap.TotalWasmLinear = hostSnap.TotalWasmLinear
	snap.TotalJSAllocated = hostSnap.TotalJSAllocated
	snap.TotalCachedWasm = hostSnap.TotalCachedWasm
	snap.TotalCachedWasmSize = hostSnap.TotalCachedWasmSize
	snap.TotalCachedJS = hostSnap.TotalCachedJS
	snap.TotalSQLiteDBs = hostSnap.TotalSQLiteDBs

	entries := make([]PluginMonitorEntry, 0, len(hostSnap.Plugins))
	for _, st := range hostSnap.Plugins {
		wins := openWinsByPlugin[st.ID]
		pages := activePagesByPlugin[st.ID]
		sort.Strings(wins)
		sort.Strings(pages)
		entry := PluginMonitorEntry{
			PluginRuntimeStats: st,
			OpenWindows:        wins,
			ActivePages:        pages,
		}
		if len(wins) > 0 || len(pages) > 0 {
			entry.Running = true
		}
		hasRuntime := entry.Running || entry.CachedWasmModules > 0 || entry.CachedJSModules > 0 || len(entry.OpenSQLiteDBs) > 0
		entry.Stale = !entry.Enabled && hasRuntime
		if entry.Running {
			snap.RunningPlugins++
		}
		if entry.Stale {
			snap.StalePlugins++
		}
		snap.TotalOpenWindows += len(wins)
		snap.TotalActivePages += len(pages)
		entries = append(entries, entry)
	}

	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].Stale != entries[j].Stale {
			return entries[i].Stale
		}
		if entries[i].Running != entries[j].Running {
			return entries[i].Running
		}
		if entries[i].Enabled != entries[j].Enabled {
			return entries[i].Enabled
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
	snap.Plugins = entries
	return snap
}

func (h *Host) StopPluginRuntime(pluginID string) plugin.StopPluginResult {
	var res plugin.StopPluginResult
	if h == nil || strings.TrimSpace(pluginID) == "" {
		return res
	}
	if h.pluginHost != nil {
		res = h.pluginHost.StopPlugin(pluginID)
	}
	h.mu.Lock()
	var toClose []*desktop.Window
	for k, w := range h.keyedWins {
		rest, ok := strings.CutPrefix(k, "plugin:")
		if !ok {
			continue
		}
		pid, _, _ := strings.Cut(rest, ":")
		if pid != pluginID {
			continue
		}
		if w != nil && !w.Closed() {
			toClose = append(toClose, w)
		}
		delete(h.keyedWins, k)
		delete(h.winScopes, k)
		delete(h.pluginWins, pid)
	}
	seen := map[*Workspace]struct{}{}
	var workspaces []*Workspace
	if h.mainWS != nil {
		seen[h.mainWS] = struct{}{}
		workspaces = append(workspaces, h.mainWS)
	}
	for _, ws := range h.workspaces {
		if ws != nil {
			if _, ok := seen[ws]; !ok {
				seen[ws] = struct{}{}
				workspaces = append(workspaces, ws)
			}
		}
	}
	h.mu.Unlock()

	h.RunOnMain(func() {
		for _, w := range toClose {
			if w != nil && !w.Closed() {
				w.Close()
			}
		}
		for _, ws := range workspaces {
			if ws == nil || ws.nav == nil {
				continue
			}
			if pid, _, ok := parsePluginPageNav(ws.nav.Get()); ok && pid == pluginID {
				ws.Navigate(NavAll, "")
			}
		}
	})
	h.BumpPluginVersion()
	return res
}

func formatMonitorBytes(n uint64) string {
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case n >= gb:
		return fmt.Sprintf("%.2f GB", float64(n)/float64(gb))
	case n >= mb:
		return fmt.Sprintf("%.1f MB", float64(n)/float64(mb))
	case n >= kb:
		return fmt.Sprintf("%.1f KB", float64(n)/float64(kb))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func formatSignedMonitorBytes(n int64) string {
	if n <= 0 {
		return "0 B"
	}
	return formatMonitorBytes(uint64(n))
}

func formatSessionUptime(started time.Time) string {
	if started.IsZero() {
		return "-"
	}
	d := time.Since(started)
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm%ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh%dm", int(d.Hours()), int(d.Minutes())%60)
}

func PluginMonitorView(host *Host, svc *core.Service) func(cx *nsgocore.Scope) nsgocore.Node {
	return func(cx *nsgocore.Scope) nsgocore.Node {
		bindHostTheme(cx, host)

		snapSig := nsgocore.NewSignalFunc(cx, host.PluginMonitorSnapshot(), nil)
		querySig := nsgocore.NewSignal(cx, "")
		filterSig := nsgocore.NewSignal(cx, "all")
		autoRefreshSig := nsgocore.NewSignal(cx, true)

		refreshNow := func() {
			if host == nil {
				return
			}
			host.Post(func() {
				snapSig.Set(host.PluginMonitorSnapshot())
			})
		}

		if host != nil {
			var autoRefreshEnabled atomic.Bool
			autoRefreshEnabled.Store(true)
			cx.Effect(func() {
				autoRefreshEnabled.Store(autoRefreshSig.Get())
			})
			unsub := host.Subscribe(func(name string, _ any) {
				if name == "plugin:changed" {
					refreshNow()
				}
			})
			cx.Cleanup(unsub)

			stopCh := make(chan struct{})
			go func() {
				ticker := time.NewTicker(time.Second)
				defer ticker.Stop()
				for {
					select {
					case <-stopCh:
						return
					case <-ticker.C:
						if autoRefreshEnabled.Load() {
							host.Post(func() {
								snapSig.Set(host.PluginMonitorSnapshot())
							})
						}
					}
				}
			}()
			cx.Cleanup(func() {
				close(stopCh)
			})
		}

		filteredMemo := nsgocore.NewMemoFunc(cx, func() []PluginMonitorEntry {
			all := snapSig.Get().Plugins
			q := strings.ToLower(strings.TrimSpace(querySig.Get()))
			f := filterSig.Get()
			out := make([]PluginMonitorEntry, 0, len(all))
			for _, p := range all {
				switch f {
				case "running":
					if !p.Running {
						continue
					}
				case "enabled":
					if !p.Enabled {
						continue
					}
				case "disabled":
					if p.Enabled {
						continue
					}
				case "stale":
					if !p.Stale {
						continue
					}
				}
				if q != "" {
					hay := strings.ToLower(p.Name + " " + p.ID + " " + p.Runtime + " " + p.Kind)
					if !strings.Contains(hay, q) {
						continue
					}
				}
				out = append(out, p)
			}
			return out
		}, nil)

		return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
			colors := ui.ColorsOf(cx)

			metricCard := func(label string, value func() string, sub func() string, danger func() bool) nsgocore.Node {
				return appui.SurfaceBox(cx, appui.SurfaceBoxSpec{
					Style: nsgocore.Style{
						FlexGrow:     1,
						MinWidth:     nsgocore.Pt(118),
						Padding:      nsgocore.Symmetric(8, 10),
						CornerRadius: 8,
						Gap:          2,
					},
					Children: []nsgocore.Node{
						appui.Text(label, 11, ui.Medium, colors.Muted),
						nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
							col := colors.Text
							if danger != nil && danger() {
								col = colors.Danger
							}
							return appui.Text(value(), 14, ui.Semibold, col)
						}),
						nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
							if sub == nil {
								return nil
							}
							return appui.Text(sub(), 10.5, ui.Regular, colors.Muted)
						}),
					},
				})
			}

			summaryBar := nsgocore.View{
				TestID: "plugin-monitor-summary",
				Style: nsgocore.Style{
					Direction: nsgocore.Row,
					Wrap:      nsgocore.Wrap,
					Padding:   nsgocore.Edges{Top: 10, Left: 12, Right: 12, Bottom: 4},
					Gap:       8,
				},
				Children: []nsgocore.Node{
					metricCard(
						tr.T("pluginMonitor.metrics.processHeap"),
						func() string {
							s := snapSig.Get()
							return formatMonitorBytes(s.HeapAllocBytes)
						},
						func() string {
							s := snapSig.Get()
							return fmt.Sprintf("inuse %s · sys %s · %d gr", formatMonitorBytes(s.HeapInuseBytes), formatMonitorBytes(s.SysBytes), s.NumGoroutine)
						},
						nil,
					),
					metricCard(
						tr.T("pluginMonitor.metrics.plugins"),
						func() string {
							s := snapSig.Get()
							return fmt.Sprintf("%d / %d", s.EnabledPlugins, s.TotalPlugins)
						},
						func() string {
							s := snapSig.Get()
							return fmt.Sprintf("%s: %d · %s: %d", tr.T("pluginMonitor.status.running"), s.RunningPlugins, tr.T("pluginMonitor.metrics.windows"), s.TotalOpenWindows+s.TotalActivePages)
						},
						nil,
					),
					metricCard(
						tr.T("pluginMonitor.metrics.wasmMem"),
						func() string {
							s := snapSig.Get()
							return formatMonitorBytes(s.TotalWasmLinear)
						},
						func() string {
							s := snapSig.Get()
							return fmt.Sprintf("%d sess · %d cached (%s)", s.TotalWasmSessions, s.TotalCachedWasm, formatSignedMonitorBytes(s.TotalCachedWasmSize))
						},
						nil,
					),
					metricCard(
						tr.T("pluginMonitor.metrics.jsMem"),
						func() string {
							s := snapSig.Get()
							return formatSignedMonitorBytes(s.TotalJSAllocated)
						},
						func() string {
							s := snapSig.Get()
							return fmt.Sprintf("%d sess · %d cached · %d db", s.TotalJSSessions, s.TotalCachedJS, s.TotalSQLiteDBs)
						},
						nil,
					),
					metricCard(
						tr.T("pluginMonitor.metrics.stale"),
						func() string {
							s := snapSig.Get()
							return fmt.Sprintf("%d", s.StalePlugins)
						},
						func() string {
							s := snapSig.Get()
							if s.StalePlugins > 0 {
								return tr.T("pluginMonitor.metrics.staleDetected")
							}
							return tr.T("pluginMonitor.metrics.staleClean")
						},
						func() bool { return snapSig.Get().StalePlugins > 0 },
					),
				},
			}

			return nsgocore.View{
				TestID:    "plugin-monitor-view",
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
							nsgocore.View{
								Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
								Children: []nsgocore.Node{
									appui.Input(appui.InputSpec{
										TestID:      "plugin-monitor-search",
										Placeholder: tr.T("pluginMonitor.searchPlaceholder"),
										Value:       querySig.Get,
										OnChange:    querySig.Set,
										Width:       220,
										FlexShrink:  nsgocore.Shrink(1),
									}),
									appui.StyledSelect(cx, appui.SelectSpec[string]{
										TestID: "plugin-monitor-filter",
										Value:  filterSig.Get,
										Options: []ui.Option[string]{
											{Value: "all", Label: tr.T("pluginMonitor.filters.all")},
											{Value: "running", Label: tr.T("pluginMonitor.filters.running")},
											{Value: "enabled", Label: tr.T("pluginMonitor.filters.enabled")},
											{Value: "disabled", Label: tr.T("pluginMonitor.filters.disabled")},
											{Value: "stale", Label: tr.T("pluginMonitor.filters.stale")},
										},
										OnChange: filterSig.Set,
										Width:    126,
									}),
								},
							},
							nsgocore.View{
								Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
								Children: []nsgocore.Node{
									nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
										live := autoRefreshSig.Get()
										label := tr.T("pluginMonitor.autoPaused")
										variant := ui.ButtonOutline
										if live {
											label = tr.T("pluginMonitor.autoLive")
											variant = ui.ButtonPrimary
										}
										return appui.SmallButton(variant, "plugin-monitor-auto", label, icons.Clock, func() {
											autoRefreshSig.Set(!autoRefreshSig.Get())
										})
									}),
									appui.SmallButton(ui.ButtonOutline, "plugin-monitor-refresh", tr.T("logs.refresh"), icons.RefreshCw, func() {
										snapSig.Set(host.PluginMonitorSnapshot())
									}),
									appui.SmallButton(ui.ButtonOutline, "plugin-monitor-purge", tr.T("pluginMonitor.purgeDisabled"), icons.Trash, func() {
										if host != nil && host.pluginHost != nil {
											host.pluginHost.PurgeDisabled()
											host.closeDisabledPluginWindows()
											host.exitDisabledPluginPages()
										}
										runtime.GC()
										snapSig.Set(host.PluginMonitorSnapshot())
									}),
									appui.SmallButton(ui.ButtonOutline, "plugin-monitor-gc", tr.T("pluginMonitor.forceGC"), icons.Gauge, func() {
										runtime.GC()
										debug.FreeOSMemory()
										snapSig.Set(host.PluginMonitorSnapshot())
									}),
								},
							},
						},
					}),
					summaryBar,
					nsgocore.List{
						TestID:        "plugin-monitor-list",
						Style:         ui.FillRest.Merge(nsgocore.Style{Padding: nsgocore.All(10)}),
						Gap:           8,
						EstimatedSize: 96,
						Count:         func() int { return len(filteredMemo.Get()) },
						Key: func(i int) any {
							rows := filteredMemo.Get()
							if i >= 0 && i < len(rows) {
								return rows[i].ID
							}
							return i
						},
						Empty: appui.EmptyState(cx, icons.PuzzlePiece, tr.T("pluginMonitor.empty"), "", "", nil, "plugin-monitor-empty"),
						Row: func(cx *nsgocore.Scope, row nsgocore.ListRow) nsgocore.Node {
							return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
								rows := filteredMemo.Get()
								idx := row.Index()
								if idx < 0 || idx >= len(rows) {
									return nil
								}
								p := rows[idx]

								badges := []nsgocore.Node{
									appui.Badge(strings.ToUpper(p.Runtime), ui.BadgeNeutral),
								}
								if p.Enabled {
									badges = append(badges, appui.Badge(tr.T("pluginMonitor.status.enabled"), ui.BadgeAccent))
								} else {
									badges = append(badges, appui.Badge(tr.T("pluginMonitor.status.disabled"), ui.BadgeNeutral))
								}
								if p.Running {
									badges = append(badges, appui.Badge(tr.T("pluginMonitor.status.running"), ui.BadgeWarn))
								}
								if p.CachedWasmModules > 0 || p.CachedJSModules > 0 {
									badges = append(badges, appui.Badge(tr.T("pluginMonitor.status.cached"), ui.BadgeNeutral))
								}
								if p.Stale {
									badges = append(badges, appui.Badge(tr.T("pluginMonitor.status.stale"), ui.BadgeDanger))
								}

								toggleLabel := tr.T("pluginMonitor.actions.disable")
								if !p.Enabled {
									toggleLabel = tr.T("pluginMonitor.actions.enable")
								}
								hasResources := p.Running || p.CachedWasmModules > 0 || p.CachedJSModules > 0 || len(p.OpenSQLiteDBs) > 0 || len(p.OpenWindows) > 0 || len(p.ActivePages) > 0
								actionButtons := []nsgocore.Node{
									appui.SmallButton(ui.ButtonOutline, "plugin-monitor-toggle-"+p.ID, toggleLabel, nil, func() {
										target := !p.Enabled
										if svc != nil {
											_ = svc.SetPluginEnabled(p.ID, target)
										}
										if host != nil && host.pluginHost != nil {
											host.pluginHost.SetEnabled(p.ID, target)
											host.SyncPlugins()
										}
										snapSig.Set(host.PluginMonitorSnapshot())
									}),
								}
								if hasResources {
									actionButtons = append(actionButtons, appui.SmallButton(ui.ButtonGhost, "plugin-monitor-stop-"+p.ID, tr.T("pluginMonitor.actions.unload"), icons.X, func() {
										if host != nil {
											host.StopPluginRuntime(p.ID)
										}
										runtime.GC()
										snapSig.Set(host.PluginMonitorSnapshot())
									}))
								}

								var detailParts []string
								detailParts = append(detailParts, fmt.Sprintf("Wasm Mem: %s", formatMonitorBytes(p.WasmLinearBytes)))
								detailParts = append(detailParts, fmt.Sprintf("JS Alloc: %s (%d objs)", formatSignedMonitorBytes(p.JSAllocatedBytes), p.JSObjects))
								if p.CachedWasmModules > 0 || p.CachedJSModules > 0 {
									detailParts = append(detailParts, fmt.Sprintf("Cache: %d wasm (%s), %d js", p.CachedWasmModules, formatSignedMonitorBytes(p.CachedWasmBytes), p.CachedJSModules))
								}
								if len(p.OpenWindows) > 0 || len(p.ActivePages) > 0 {
									detailParts = append(detailParts, fmt.Sprintf("UI: %d win, %d page", len(p.OpenWindows), len(p.ActivePages)))
								}
								if len(p.OpenSQLiteDBs) > 0 {
									detailParts = append(detailParts, fmt.Sprintf("SQLite: %d", len(p.OpenSQLiteDBs)))
								}
								if p.MCPToolCount > 0 {
									detailParts = append(detailParts, fmt.Sprintf("MCP: %d", p.MCPToolCount))
								}
								if p.TotalHookCalls > 0 || p.InFlightHooks > 0 {
									detailParts = append(detailParts, fmt.Sprintf("Hooks: %d active / %d total (last: %s %dms)", p.InFlightHooks, p.TotalHookCalls, p.LastHook, p.LastHookDurationMs))
								}

								cardChildren := []nsgocore.Node{
									nsgocore.View{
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
													Wrap:       nsgocore.Wrap,
													Gap:        6,
													FlexShrink: nsgocore.Shrink(1),
												},
												Children: append([]nsgocore.Node{
													appui.Text(p.Name, 13, ui.Semibold, colors.Text),
													appui.Text(fmt.Sprintf("%s · v%s", p.ID, p.Version), 11, ui.Regular, colors.Muted),
												}, badges...),
											},
											nsgocore.View{
												Style: nsgocore.Style{
													Direction:  nsgocore.Row,
													AlignItems: nsgocore.AlignCenter,
													Gap:        6,
													FlexShrink: nsgocore.NoShrink,
												},
												Children: actionButtons,
											},
										},
									},
									appui.Text(strings.Join(detailParts, "  ·  "), 11.5, ui.Regular, colors.Muted),
								}

								for _, sess := range p.Sessions {
									memDesc := formatSignedMonitorBytes(sess.JSAllocatedBytes)
									if sess.Kind == "wasm" {
										memDesc = formatMonitorBytes(sess.WasmMemoryBytes)
									}
									line := fmt.Sprintf("• [%s] %s · mem=%s · uptime=%s", strings.ToUpper(sess.Kind), sess.Entry, memDesc, formatSessionUptime(sess.StartedAt))
									cardChildren = append(cardChildren, appui.Text(line, 11, ui.Regular, colors.Accent))
								}
								if len(p.OpenWindows) > 0 {
									cardChildren = append(cardChildren, appui.Text("• Windows: "+strings.Join(p.OpenWindows, ", "), 11, ui.Regular, colors.Accent))
								}
								if len(p.ActivePages) > 0 {
									cardChildren = append(cardChildren, appui.Text("• Pages: "+strings.Join(p.ActivePages, ", "), 11, ui.Regular, colors.Accent))
								}

								return appui.SurfaceBox(cx, appui.SurfaceBoxSpec{
									TestID: "plugin-monitor-row-" + p.ID,
									Style: nsgocore.Style{
										Padding:      nsgocore.Symmetric(10, 12),
										CornerRadius: 8,
										Gap:          5,
									},
									Children: cardChildren,
								})
							})
						},
					},
				},
			}
		})
	}
}
