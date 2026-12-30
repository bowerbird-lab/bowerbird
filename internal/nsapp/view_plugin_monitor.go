package nsapp

import (
	"fmt"
	"math"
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
	GPU               PluginGPUSnapshot `json:"gpu"`
	OpenWindows       []string          `json:"openWindows,omitempty"`
	ActivePages       []string          `json:"activePages,omitempty"`
	PeakMemBytes      int64             `json:"peakMemBytes"`
	DeltaMemBytes     int64             `json:"deltaMemBytes"`
	TrendBytesPerMin  float64           `json:"trendBytesPerMin"`
	ConsecutiveGrowth int               `json:"consecutiveGrowth"`
	LeakSuspect       bool              `json:"leakSuspect"`
	LeakReason        string            `json:"leakReason,omitempty"`
}

type PluginMonitorSnapshot struct {
	CapturedAt             time.Time              `json:"capturedAt"`
	HeapAllocBytes         uint64                 `json:"heapAllocBytes"`
	HeapInuseBytes         uint64                 `json:"heapInuseBytes"`
	SysBytes               uint64                 `json:"sysBytes"`
	NumGC                  uint32                 `json:"numGC"`
	NumGoroutine           int                    `json:"numGoroutine"`
	PeakHeapBytes          uint64                 `json:"peakHeapBytes"`
	PeakRSSBytes           uint64                 `json:"peakRssBytes"`
	TotalPlugins           int                    `json:"totalPlugins"`
	EnabledPlugins         int                    `json:"enabledPlugins"`
	RunningPlugins         int                    `json:"runningPlugins"`
	StalePlugins           int                    `json:"stalePlugins"`
	LeakSuspectCount       int                    `json:"leakSuspectCount"`
	TotalJSSessions        int                    `json:"totalJsSessions"`
	TotalWasmSessions      int                    `json:"totalWasmSessions"`
	TotalInFlightHooks     int                    `json:"totalInFlightHooks"`
	TotalWasmLinear        uint64                 `json:"totalWasmLinear"`
	TotalJSAllocated       int64                  `json:"totalJsAllocated"`
	TotalJSLive            int64                  `json:"totalJsLive"`
	TotalJSMemoryLimitHits int64                  `json:"totalJsMemoryLimitHits"`
	TotalCachedWasm        int                    `json:"totalCachedWasm"`
	TotalCachedWasmSize    int64                  `json:"totalCachedWasmSize"`
	TotalCachedJS          int                    `json:"totalCachedJs"`
	TotalCachedJSSize      int64                  `json:"totalCachedJsSize"`
	TotalSQLiteDBs         int                    `json:"totalSqliteDbs"`
	TotalOpenWindows       int                    `json:"totalOpenWindows"`
	TotalActivePages       int                    `json:"totalActivePages"`
	TotalGPUBridges        int                    `json:"totalGpuBridges"`
	TotalGPUVRAMBytes      int64                  `json:"totalGpuVramBytes"`
	TotalGPUDrawCalls      int64                  `json:"totalGpuDrawCalls"`
	TotalGPUFrames         int64                  `json:"totalGpuFrames"`
	TotalHookCalls         int64                  `json:"totalHookCalls"`
	TotalHookCPUMs         float64                `json:"totalHookCpuMs"`
	TotalFrameCPUMs        float64                `json:"totalFrameCpuMs"`
	Recording              bool                   `json:"recording"`
	RecordedSamples        int                    `json:"recordedSamples"`
	App                    AppMemoryBreakdown     `json:"app"`
	Plugins                []PluginMonitorEntry   `json:"plugins"`
	History                []TelemetrySample      `json:"history,omitempty"`
	TimelineSpans          []plugin.ExecutionSpan `json:"timelineSpans,omitempty"`
}

func (h *Host) PluginMonitorSnapshot() PluginMonitorSnapshot {
	return h.collectPluginMonitorSnapshot(false)
}

func (h *Host) RecordPluginMonitorSample() PluginMonitorSnapshot {
	return h.collectPluginMonitorSnapshot(true)
}

func (h *Host) collectPluginMonitorSnapshot(record bool) PluginMonitorSnapshot {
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
		snap.App = h.collectAppMemory(&ms, 0, 0, 0)
		if t := h.ensureTelemetry(); t != nil {
			if record {
				t.RecordSnapshot(&snap)
			}
			t.EnrichSnapshot(&snap, nil)
		}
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
		if ws == nil {
			return
		}
		if _, seen := seenWS[ws]; seen {
			return
		}
		seenWS[ws] = struct{}{}
		nav := ws.cachedNav()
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
	gpuByPlugin := h.pluginGPUSnapshots()

	snap.TotalPlugins = hostSnap.TotalPlugins
	snap.EnabledPlugins = hostSnap.EnabledPlugins
	snap.TotalJSSessions = hostSnap.TotalJSSessions
	snap.TotalWasmSessions = hostSnap.TotalWasmSessions
	snap.TotalInFlightHooks = hostSnap.TotalInFlightHooks
	snap.TotalWasmLinear = hostSnap.TotalWasmLinear
	snap.TotalJSAllocated = hostSnap.TotalJSAllocated
	snap.TotalJSLive = hostSnap.TotalJSLive
	snap.TotalJSMemoryLimitHits = hostSnap.TotalJSMemoryLimitHits
	snap.TotalCachedWasm = hostSnap.TotalCachedWasm
	snap.TotalCachedWasmSize = hostSnap.TotalCachedWasmSize
	snap.TotalCachedJS = hostSnap.TotalCachedJS
	snap.TotalCachedJSSize = hostSnap.TotalCachedJSSize
	snap.TotalSQLiteDBs = hostSnap.TotalSQLiteDBs
	snap.TotalHookCalls = hostSnap.TotalHookCalls
	snap.TotalHookCPUMs = hostSnap.TotalHookCPUMs
	snap.TotalFrameCPUMs = hostSnap.TotalFrameCPUMs

	entries := make([]PluginMonitorEntry, 0, len(hostSnap.Plugins))
	for _, st := range hostSnap.Plugins {
		wins := openWinsByPlugin[st.ID]
		pages := activePagesByPlugin[st.ID]
		gpuSnap := gpuByPlugin[st.ID]
		sort.Strings(wins)
		sort.Strings(pages)
		entry := PluginMonitorEntry{
			PluginRuntimeStats: st,
			GPU:                gpuSnap,
			OpenWindows:        wins,
			ActivePages:        pages,
		}
		if len(wins) > 0 || len(pages) > 0 || gpuSnap.ActiveBridges > 0 {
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
		snap.TotalGPUBridges += gpuSnap.ActiveBridges
		snap.TotalGPUVRAMBytes += gpuSnap.TotalVRAMBytes
		snap.TotalGPUDrawCalls += gpuSnap.DrawCalls
		snap.TotalGPUFrames += gpuSnap.Frames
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
	snap.App = h.collectAppMemory(&ms, safeUint64(snap.TotalJSAllocated), snap.TotalWasmLinear, safeUint64(snap.TotalGPUVRAMBytes))
	if t := h.ensureTelemetry(); t != nil {
		if record {
			t.RecordSnapshot(&snap)
		}
		t.EnrichSnapshot(&snap, hostSnap.RecentSpans)
	}
	return snap
}

func (h *Host) closePluginUI(pluginID string) {
	if h == nil || strings.TrimSpace(pluginID) == "" {
		return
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
}

func (h *Host) StopPluginSessionsOnly(pluginID string) plugin.StopPluginResult {
	var res plugin.StopPluginResult
	if h == nil || strings.TrimSpace(pluginID) == "" {
		return res
	}
	if h.pluginHost != nil {
		res = h.pluginHost.StopPluginSessions(pluginID)
	}
	h.closePluginUI(pluginID)
	h.recordTelemetrySpan(plugin.ExecutionSpan{
		PluginID:   pluginID,
		Lane:       pluginID,
		Kind:       "waiting",
		Label:      "stop-only",
		Detail:     fmt.Sprintf("closed js=%d wasm=%d (cache retained)", res.ClosedJSSessions, res.ClosedWasmSessions),
		StartedAt:  time.Now(),
		DurationMs: 2,
	})
	h.BumpPluginVersion()
	return res
}

func (h *Host) StopPluginSession(pluginID, sessionID string) bool {
	if h == nil || h.pluginHost == nil || strings.TrimSpace(sessionID) == "" {
		return false
	}
	stopped := h.pluginHost.StopSession(pluginID, sessionID)
	if stopped {
		h.recordTelemetrySpan(plugin.ExecutionSpan{
			PluginID:   pluginID,
			Lane:       pluginID,
			Kind:       "waiting",
			Label:      "stop-session",
			Detail:     sessionID,
			StartedAt:  time.Now(),
			DurationMs: 1.5,
		})
		h.BumpPluginVersion()
	}
	return stopped
}

func (h *Host) StopPluginRuntime(pluginID string) plugin.StopPluginResult {
	var res plugin.StopPluginResult
	if h == nil || strings.TrimSpace(pluginID) == "" {
		return res
	}
	if h.pluginHost != nil {
		res = h.pluginHost.StopPlugin(pluginID)
	}
	h.closePluginUI(pluginID)
	h.recordTelemetrySpan(plugin.ExecutionSpan{
		PluginID:   pluginID,
		Lane:       pluginID,
		Kind:       "waiting",
		Label:      "unload",
		Detail:     fmt.Sprintf("js=%d wasm=%d cache=%d/%d db=%d", res.ClosedJSSessions, res.ClosedWasmSessions, res.EvictedJSModules, res.EvictedWasmModules, res.ClosedSQLiteDBs),
		StartedAt:  time.Now(),
		DurationMs: 3,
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
	if n == 0 {
		return "0 B"
	}
	if n < 0 {
		return "-" + formatMonitorBytes(uint64(-n))
	}
	return formatMonitorBytes(uint64(n))
}

func formatDeltaBytes(n int64) string {
	if n == 0 {
		return "±0 B"
	}
	if n > 0 {
		return "+" + formatMonitorBytes(uint64(n))
	}
	return "-" + formatMonitorBytes(uint64(-n))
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

type monitorPalette struct {
	dark         bool
	bg           nsgocore.Color
	panel        nsgocore.Color
	panelSub     nsgocore.Color
	chip         nsgocore.Color
	chipActive   nsgocore.Color
	border       nsgocore.Color
	borderStrong nsgocore.Color
	text         nsgocore.Color
	muted        nsgocore.Color
	dim          nsgocore.Color
	blue         nsgocore.Color
	purple       nsgocore.Color
	teal         nsgocore.Color
	pink         nsgocore.Color
	amber        nsgocore.Color
	green        nsgocore.Color
	red          nsgocore.Color
	slate        nsgocore.Color
	cellEmpty    nsgocore.Color
	cellBorder   nsgocore.Color
}

func resolveMonitorPalette(colors ui.Colors) monitorPalette {
	bg := colors.Background()
	r := (uint32(bg) >> 24) & 0xFF
	g := (uint32(bg) >> 16) & 0xFF
	b := (uint32(bg) >> 8) & 0xFF
	dark := (r*299+g*587+b*114)/1000 < 128
	if dark {
		return monitorPalette{
			dark:         true,
			bg:           nsgocore.RGB(0x0C0D10),
			panel:        nsgocore.RGB(0x13151A),
			panelSub:     nsgocore.RGB(0x191C23),
			chip:         nsgocore.RGB(0x20242D),
			chipActive:   nsgocore.RGBA(0x4D8EFF, 0.22),
			border:       nsgocore.RGBA(0xFFFFFF, 0.08),
			borderStrong: nsgocore.RGBA(0xFFFFFF, 0.16),
			text:         nsgocore.RGB(0xF1F3F7),
			muted:        nsgocore.RGB(0x8E95A5),
			dim:          nsgocore.RGB(0x555B6A),
			blue:         nsgocore.RGB(0x4D8EFF),
			purple:       nsgocore.RGB(0x9B8AFF),
			teal:         nsgocore.RGB(0x2DD4BF),
			pink:         nsgocore.RGB(0xF472B6),
			amber:        nsgocore.RGB(0xF59E0B),
			green:        nsgocore.RGB(0x22C55E),
			red:          nsgocore.RGB(0xEF4444),
			slate:        nsgocore.RGB(0x64748B),
			cellEmpty:    nsgocore.RGBA(0xFFFFFF, 0.03),
			cellBorder:   nsgocore.RGBA(0xFFFFFF, 0.08),
		}
	}
	return monitorPalette{
		dark:         false,
		bg:           nsgocore.RGB(0xF3F4F7),
		panel:        nsgocore.RGB(0xFFFFFF),
		panelSub:     nsgocore.RGB(0xF6F7FA),
		chip:         nsgocore.RGB(0xECEEF3),
		chipActive:   nsgocore.RGBA(0x2563EB, 0.12),
		border:       nsgocore.RGBA(0x0F172A, 0.09),
		borderStrong: nsgocore.RGBA(0x0F172A, 0.16),
		text:         nsgocore.RGB(0x111827),
		muted:        nsgocore.RGB(0x5B6474),
		dim:          nsgocore.RGB(0x94A3B8),
		blue:         nsgocore.RGB(0x2563EB),
		purple:       nsgocore.RGB(0x7C3AED),
		teal:         nsgocore.RGB(0x0D9488),
		pink:         nsgocore.RGB(0xDB2777),
		amber:        nsgocore.RGB(0xD97706),
		green:        nsgocore.RGB(0x16A34A),
		red:          nsgocore.RGB(0xDC2626),
		slate:        nsgocore.RGB(0x64748B),
		cellEmpty:    nsgocore.RGBA(0x0F172A, 0.035),
		cellBorder:   nsgocore.RGBA(0x0F172A, 0.09),
	}
}

func spanColorForKind(p monitorPalette, kind string) nsgocore.Color {
	switch kind {
	case "cpu":
		return p.blue
	case "gpu":
		return p.pink
	case "hook":
		return p.purple
	case "wasm":
		return p.teal
	case "waiting":
		return p.slate
	case "error":
		return p.red
	default:
		return p.blue
	}
}

func pmText(content string, size nsgocore.Points, weight nsgocore.FontWeight, c nsgocore.Color) nsgocore.Text {
	return appui.Text(content, size, weight, func() nsgocore.Color { return c })
}

func alphaOf(c nsgocore.Color, a float32) nsgocore.Color {
	return nsgocore.RGBA(uint32(c>>8)&0xFFFFFF, a)
}

func pillNode(label string, fg, bg, border nsgocore.Color) nsgocore.Node {
	return nsgocore.View{
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			Padding:      nsgocore.Symmetric(2, 7),
			CornerRadius: 999,
			Background:   bg,
			BorderWidth:  1,
			BorderColor:  border,
			FlexShrink:   nsgocore.NoShrink,
		},
		Children: []nsgocore.Node{
			pmText(label, 10.5, ui.Semibold, fg),
		},
	}
}

func tinyPillButton(testID, label string, active bool, p monitorPalette, onPress func()) nsgocore.Node {
	bg := p.chip
	fg := p.muted
	bd := p.border
	if active {
		bg = p.chipActive
		fg = p.blue
		bd = nsgocore.RGBA(uint32(p.blue)>>8, 0.45)
	}
	return nsgocore.View{
		TestID: testID,
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			Padding:      nsgocore.Symmetric(3, 8),
			CornerRadius: 6,
			Background:   bg,
			BorderWidth:  1,
			BorderColor:  bd,
			FlexShrink:   nsgocore.NoShrink,
			Hover: &nsgocore.Style{
				Background: nsgocore.RGBA(uint32(fg)>>8, 0.16),
			},
		},
		OnPress: func(nsgocore.PressEvent) {
			if onPress != nil {
				onPress()
			}
		},
		Children: []nsgocore.Node{
			pmText(label, 10.5, ui.Semibold, fg),
		},
	}
}

func monitorActionBtn(testID, label string, fg, bg, bd nsgocore.Color, onPress func()) nsgocore.Node {
	return nsgocore.View{
		TestID: testID,
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			Padding:      nsgocore.Symmetric(3, 8),
			CornerRadius: 6,
			Background:   bg,
			BorderWidth:  1,
			BorderColor:  bd,
			FlexShrink:   nsgocore.NoShrink,
			Hover: &nsgocore.Style{
				Background: nsgocore.RGBA(uint32(fg)>>8, 0.18),
			},
		},
		OnPress: func(nsgocore.PressEvent) {
			if onPress != nil {
				onPress()
			}
		},
		Children: []nsgocore.Node{
			pmText(label, 10.5, ui.Medium, fg),
		},
	}
}

func buildPluginSegments(tr *i18n.Bundle, entry PluginMonitorEntry) (segs []MemorySegment, used uint64, capBytes uint64) {
	items := []MemorySegment{
		{ID: "wasm", Fallback: "Wasm Linear", Category: "wasm", Bytes: entry.WasmLinearBytes, ColorHex: 0x2DD4BF, Detail: fmt.Sprintf("%d pages", entry.WasmPages)},
		{ID: "js_alloc", Fallback: "JS Alloc", Category: "js", Bytes: safeUint64(entry.JSAllocatedBytes), ColorHex: 0x4D8EFF, Objects: entry.JSObjects, Detail: fmt.Sprintf("%d objs · %d str · %d shapes", entry.JSObjects, entry.JSStrings, entry.JSShapes)},
		{ID: "js_live", Fallback: "JS Live", Category: "js", Bytes: safeUint64(entry.JSLiveBytes), ColorHex: 0x9B8AFF, Detail: fmt.Sprintf("%d IC · %d pending", entry.JSICEntries, entry.JSPendingJobs)},
		{ID: "js_stack", Fallback: "JS Reg Stack", Category: "js", Bytes: safeUint64(entry.JSRegisterStackBytes), ColorHex: 0x60A5FA},
		{ID: "gpu_tex", Fallback: "GPU Textures", Category: "gpu", Bytes: safeUint64(entry.GPU.TextureBytes), ColorHex: 0xF472B6, Detail: fmt.Sprintf("%d tex", entry.GPU.Textures)},
		{ID: "gpu_buf", Fallback: "GPU Buffers", Category: "gpu", Bytes: safeUint64(entry.GPU.BufferBytes), ColorHex: 0xEC4899, Detail: fmt.Sprintf("%d buf", entry.GPU.Buffers)},
		{ID: "gpu_3d", Fallback: "3D Tex Cache", Category: "gpu", Bytes: safeUint64(entry.GPU.Scene3DTexBytes), ColorHex: 0xFB7185, Detail: fmt.Sprintf("%d cached", entry.GPU.Scene3DTexCount)},
		{ID: "gpu_cap", Fallback: "Canvas Capsules", Category: "gpu", Bytes: safeUint64(entry.GPU.CapsuleBytes), ColorHex: 0xF97316},
		{ID: "cache_wasm", Fallback: "Wasm Cache", Category: "cache", Bytes: safeUint64(entry.CachedWasmBytes), ColorHex: 0xF59E0B, Detail: fmt.Sprintf("%d mod", entry.CachedWasmModules)},
		{ID: "cache_js", Fallback: "JS Cache", Category: "cache", Bytes: safeUint64(entry.CachedJSBytes), ColorHex: 0xFBBF24, Detail: fmt.Sprintf("%d mod", entry.CachedJSModules)},
	}
	for _, it := range items {
		used += it.Bytes
	}
	capBytes = max(used, safeUint64(entry.PeakMemBytes), 16<<20)
	capBytes = ((capBytes + (8<<20) - 1) / (8 << 20)) * (8 << 20)
	freeBytes := uint64(0)
	if capBytes > used {
		freeBytes = capBytes - used
	}
	items = append(items, MemorySegment{
		ID:       "free",
		LabelKey: "pluginMonitor.segments.free",
		Fallback: tr.T("pluginMonitor.segments.free"),
		Category: "free",
		Bytes:    freeBytes,
		ColorHex: 0x2A2D36,
	})
	denom := float64(capBytes)
	if denom <= 0 {
		denom = 1
	}
	for i := range items {
		items[i].Percent = float64(items[i].Bytes) / denom * 100
	}
	return items, used, capBytes
}

func segmentLabel(tr *i18n.Bundle, seg MemorySegment) string {
	if seg.LabelKey != "" {
		v := tr.T(seg.LabelKey)
		if v != "" && v != seg.LabelKey {
			return v
		}
	}
	return seg.Fallback
}

func buildMemoryMatrix(segs []MemorySegment, totalCap uint64, limitRatio float64, p monitorPalette, tr *i18n.Bundle) nsgocore.Node {
	const cols = 12
	const rows = 10
	const totalCells = cols * rows

	if totalCap == 0 {
		totalCap = 1
	}
	cellColors := make([]nsgocore.Color, 0, totalCells)
	nonFreeCount := 0
	for _, seg := range segs {
		if seg.Category == "free" || seg.Bytes == 0 {
			continue
		}
		n := int(math.Round(float64(seg.Bytes) / float64(totalCap) * totalCells))
		if n == 0 && seg.Bytes > 0 {
			n = 1
		}
		col := nsgocore.RGB(seg.ColorHex)
		for range n {
			if len(cellColors) >= totalCells {
				break
			}
			cellColors = append(cellColors, col)
			nonFreeCount++
		}
	}
	for len(cellColors) < totalCells {
		cellColors = append(cellColors, p.cellEmpty)
	}

	thresholdRow := int(math.Round(limitRatio * float64(rows)))
	if thresholdRow < 1 {
		thresholdRow = 1
	}
	if thresholdRow > rows-1 {
		thresholdRow = rows - 1
	}

	gridRows := make([]nsgocore.Node, 0, rows+1)
	for r := range rows {
		if r == thresholdRow {
			gridRows = append(gridRows, nsgocore.View{
				Style: nsgocore.Style{
					Height:      nsgocore.Pt(0),
					Margin:      nsgocore.Symmetric(1, 0),
					Borders:     nsgocore.Edges{Top: 1},
					BorderStyle: nsgocore.BorderDashed,
					BorderColor: nsgocore.RGBA(uint32(p.amber)>>8, 0.55),
				},
			})
		}
		rowCells := make([]nsgocore.Node, 0, cols)
		for c := range cols {
			idx := r*cols + c
			isFree := idx >= nonFreeCount
			borderCol := nsgocore.Transparent
			var borderW nsgocore.Points
			if isFree {
				borderCol = p.cellBorder
				borderW = 0.75
			}
			rowCells = append(rowCells, nsgocore.View{
				Style: nsgocore.Style{
					Width:        nsgocore.Pt(11),
					Height:       nsgocore.Pt(11),
					CornerRadius: 2.5,
					Background:   cellColors[idx],
					BorderWidth:  borderW,
					BorderColor:  borderCol,
					FlexShrink:   nsgocore.NoShrink,
				},
			})
		}
		gridRows = append(gridRows, nsgocore.View{
			Style: nsgocore.Style{
				Direction: nsgocore.Row,
				Gap:       3,
			},
			Children: rowCells,
		})
	}

	return nsgocore.View{
		Style: nsgocore.Style{
			Gap:        3,
			FlexShrink: nsgocore.NoShrink,
		},
		Children: gridRows,
	}
}

func buildStackedBar(segs []MemorySegment, totalCap uint64, height nsgocore.Points, p monitorPalette) nsgocore.Node {
	if totalCap == 0 {
		totalCap = 1
	}
	parts := make([]nsgocore.Node, 0, len(segs))
	for _, seg := range segs {
		if seg.Bytes == 0 || seg.Category == "free" {
			continue
		}
		pct := float32(float64(seg.Bytes) / float64(totalCap) * 100)
		if pct < 0.8 {
			pct = 0.8
		}
		parts = append(parts, nsgocore.View{
			Style: nsgocore.Style{
				FlexGrow:   pct,
				Height:     nsgocore.Pt(height),
				Background: nsgocore.RGB(seg.ColorHex),
			},
		})
	}
	return nsgocore.View{
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			Height:       nsgocore.Pt(height),
			CornerRadius: 999,
			Overflow:     nsgocore.Hidden,
			Background:   p.chip,
			Gap:          1,
		},
		Children: parts,
	}
}

func buildHistorySparkline(history []TelemetrySample, selectedPluginID string, peak uint64, p monitorPalette) nsgocore.Node {
	const maxBars = 40
	slice := history
	if len(slice) > maxBars {
		slice = slice[len(slice)-maxBars:]
	}
	if len(slice) == 0 {
		return nsgocore.View{
			Style: nsgocore.Style{
				Height:     nsgocore.Pt(28),
				Background: p.panelSub,
				CornerRadius: 6,
				AlignItems: nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
			},
		}
	}
	denom := float64(peak)
	if denom <= 0 {
		for _, s := range slice {
			var v uint64
			if selectedPluginID != "" {
				v = safeUint64(s.PluginTotals[selectedPluginID])
			} else {
				v = s.HeapAllocBytes
			}
			if float64(v) > denom {
				denom = float64(v)
			}
		}
	}
	if denom <= 0 {
		denom = 1
	}

	bars := make([]nsgocore.Node, 0, len(slice))
	for _, s := range slice {
		var val uint64
		if selectedPluginID != "" {
			val = safeUint64(s.PluginTotals[selectedPluginID])
		} else {
			val = s.HeapAllocBytes
		}
		ratio := float64(val) / denom
		if ratio > 1 {
			ratio = 1
		}
		h := 3 + ratio*23
		col := p.blue
		if ratio > 0.85 {
			col = p.red
		} else if ratio > 0.65 {
			col = p.amber
		}
		bars = append(bars, nsgocore.View{
			Style: nsgocore.Style{
				FlexGrow:     1,
				Height:       nsgocore.Pt(nsgocore.Points(h)),
				CornerRadius: 2,
				Background:   nsgocore.RGBA(uint32(col)>>8, 0.85),
			},
		})
	}
	return nsgocore.View{
		Style: nsgocore.Style{
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignEnd,
			Height:     nsgocore.Pt(28),
			Gap:        2,
		},
		Children: bars,
	}
}

func buildHatchedStyle(base nsgocore.Color) nsgocore.Style {
	c1 := nsgocore.RGBA(uint32(base)>>8, 0.28)
	c2 := nsgocore.RGBA(uint32(base)>>8, 0.08)
	return nsgocore.Style{
		Background:  c2,
		BorderWidth: 1,
		BorderColor: nsgocore.RGBA(uint32(base)>>8, 0.35),
		Gradients: []nsgocore.Gradient{
			nsgocore.LinearGradient(135, c1, c2, c1, c2, c1, c2),
		},
	}
}

func buildTimelinePanel(
	snap PluginMonitorSnapshot,
	windowSec int,
	setWindow func(int),
	selectedID string,
	onSelectLane func(string),
	onRefresh func(),
	p monitorPalette,
	tr *i18n.Bundle,
) nsgocore.Node {
	now := snap.CapturedAt
	if now.IsZero() {
		now = time.Now()
	}
	spans := snap.TimelineSpans
	var winStart time.Time
	winDuration := float64(windowSec) * 1000.0
	if windowSec > 0 {
		winStart = now.Add(-time.Duration(windowSec) * time.Second)
	} else if len(spans) > 0 {
		winStart = spans[0].StartedAt
		winDuration = math.Max(now.Sub(winStart).Seconds()*1000.0, 5000)
	} else {
		winStart = now.Add(-15 * time.Second)
		winDuration = 15000
	}

	filtered := make([]plugin.ExecutionSpan, 0, len(spans))
	laneOrder := []string{"app"}
	laneSet := map[string]bool{"app": true}
	for _, sp := range spans {
		if windowSec > 0 && sp.StartedAt.Add(time.Duration(sp.DurationMs*1000)*time.Microsecond).Before(winStart) {
			continue
		}
		filtered = append(filtered, sp)
		lane := sp.Lane
		if lane == "" {
			lane = "app"
		}
		if !laneSet[lane] {
			laneSet[lane] = true
			laneOrder = append(laneOrder, lane)
		}
	}
	for _, pl := range snap.Plugins {
		if pl.Running && !laneSet[pl.ID] && len(laneOrder) < 6 {
			laneSet[pl.ID] = true
			laneOrder = append(laneOrder, pl.ID)
		}
	}
	if len(laneOrder) > 6 {
		laneOrder = laneOrder[:6]
	}

	pluginNames := map[string]string{"app": "App / GC"}
	for _, pl := range snap.Plugins {
		pluginNames[pl.ID] = shortenPluginLabel(pl.ID, pl.Name)
	}

	legendDot := func(col nsgocore.Color, label string, hatched bool) nsgocore.Node {
		swatch := nsgocore.View{
			Style: nsgocore.Style{
				Width:        nsgocore.Pt(10),
				Height:       nsgocore.Pt(7),
				CornerRadius: 2,
				Background:   col,
			},
		}
		if hatched {
			hs := buildHatchedStyle(col)
			hs.Width = nsgocore.Pt(10)
			hs.Height = nsgocore.Pt(7)
			hs.CornerRadius = 2
			swatch.Style = hs
		}
		return nsgocore.View{
			Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 5},
			Children: []nsgocore.Node{
				swatch,
				pmText(label, 10.5, ui.Medium, p.muted),
			},
		}
	}

	header := nsgocore.View{
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifySpaceBetween,
			Wrap:           nsgocore.Wrap,
			Gap:            8,
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Wrap: nsgocore.Wrap, Gap: 12},
				Children: []nsgocore.Node{
					pmText(tr.T("pluginMonitor.timelineTitle"), 12, ui.Semibold, p.text),
					legendDot(p.blue, tr.T("pluginMonitor.legend.cpu"), false),
					legendDot(p.pink, tr.T("pluginMonitor.legend.gpu"), false),
					legendDot(p.purple, tr.T("pluginMonitor.legend.hook"), false),
					legendDot(p.teal, tr.T("pluginMonitor.legend.wasm"), false),
					legendDot(p.slate, tr.T("pluginMonitor.legend.waiting"), true),
					legendDot(p.red, tr.T("pluginMonitor.legend.error"), false),
				},
			},
			nsgocore.View{
				Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4},
				Children: []nsgocore.Node{
					tinyPillButton("pm-win-15", "15s", windowSec == 15, p, func() { setWindow(15) }),
					tinyPillButton("pm-win-60", "60s", windowSec == 60, p, func() { setWindow(60) }),
					tinyPillButton("pm-win-0", "All", windowSec == 0, p, func() { setWindow(0) }),
					tinyPillButton("pm-timeline-refresh", "↻", false, p, onRefresh),
				},
			},
		},
	}

	const laneTrackW = 680.0
	laneRows := make([]nsgocore.Node, 0, len(laneOrder))
	for _, laneID := range laneOrder {
		isSelected := (laneID == "app" && selectedID == "") || (laneID != "app" && laneID == selectedID)
		rowBG := nsgocore.Transparent
		labelCol := p.muted
		if isSelected {
			rowBG = nsgocore.RGBA(uint32(p.blue)>>8, 0.08)
			labelCol = p.text
		}
		laneSpans := make([]plugin.ExecutionSpan, 0, 8)
		for _, sp := range filtered {
			sl := sp.Lane
			if sl == "" {
				sl = "app"
			}
			if sl == laneID {
				laneSpans = append(laneSpans, sp)
			}
		}

		barNodes := make([]nsgocore.Node, 0, len(laneSpans)+1)
		barNodes = append(barNodes, nsgocore.View{
			Style: nsgocore.Style{
				Position:   nsgocore.Absolute,
				Left:       nsgocore.Pct(0),
				Right:      nsgocore.Pct(0),
				Top:        nsgocore.Pt(11),
				Height:     nsgocore.Pt(1),
				Background: p.border,
			},
		})
		for _, sp := range laneSpans {
			offMs := sp.StartedAt.Sub(winStart).Seconds() * 1000.0
			leftPct := offMs / winDuration * 100.0
			if leftPct < 0 {
				leftPct = 0
			}
			if leftPct > 98 {
				leftPct = 98
			}
			wPct := math.Max(sp.DurationMs/winDuration*100.0, 2.2)
			if leftPct+wPct > 100 {
				wPct = 100 - leftPct
			}
			baseCol := spanColorForKind(p, sp.Kind)
			st := nsgocore.Style{
				Position:       nsgocore.Absolute,
				Left:           nsgocore.Pct(float32(leftPct)),
				Width:          nsgocore.Pct(float32(wPct)),
				Top:            nsgocore.Pt(3),
				Height:         nsgocore.Pt(17),
				CornerRadius:   4,
				Padding:        nsgocore.Symmetric(0, 5),
				JustifyContent: nsgocore.JustifyCenter,
				Overflow:       nsgocore.Hidden,
			}
			labelText := sp.Label
			txtCol := nsgocore.RGB(0xFFFFFF)
			if sp.Kind == "waiting" {
				hs := buildHatchedStyle(baseCol)
				st.Background = hs.Background
				st.BorderWidth = hs.BorderWidth
				st.BorderColor = hs.BorderColor
				st.Gradients = hs.Gradients
				txtCol = p.text
			} else {
				st.Background = nsgocore.RGBA(uint32(baseCol)>>8, 0.88)
				st.BorderWidth = 1
				st.BorderColor = nsgocore.RGBA(uint32(baseCol)>>8, 1.0)
			}
			if sp.Failed {
				labelText = "× " + labelText
			}
			tipDetail := clampDisplayText(sp.Detail, 200)
			if tipDetail == "" {
				tipDetail = sp.Kind
			}
			barNodes = append(barNodes, nsgocore.View{
				Tooltip: nsgocore.View{
					Style: nsgocore.Style{
						Padding:      nsgocore.Symmetric(8, 10),
						CornerRadius: 8,
						Background:   p.panelSub,
						BorderWidth:  1,
						BorderColor:  p.borderStrong,
						Gap:          3,
						MaxWidth:     nsgocore.Pt(260),
					},
					Children: []nsgocore.Node{
						pmText(fmt.Sprintf("%s · %s", pluginNames[laneID], sp.Label), 11.5, ui.Semibold, p.text),
						pmText(tipDetail, 10.5, ui.Regular, p.muted),
						pmText(fmt.Sprintf("%s  ·  %s", formatCompactDuration(sp.DurationMs), sp.StartedAt.Format("15:04:05.000")), 10.5, ui.Medium, baseCol),
					},
				},
				OnPress: func(nsgocore.PressEvent) {
					if laneID == "app" {
						onSelectLane("")
					} else {
						onSelectLane(laneID)
					}
				},
				Style: st,
				Children: []nsgocore.Node{
					pmText(labelText, 9.5, ui.Semibold, txtCol),
				},
			})
		}

		laneName := pluginNames[laneID]
		if laneName == "" {
			laneName = laneID
		}
		laneRows = append(laneRows, nsgocore.View{
			OnPress: func(nsgocore.PressEvent) {
				if laneID == "app" {
					onSelectLane("")
				} else {
					onSelectLane(laneID)
				}
			},
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Height:       nsgocore.Pt(24),
				CornerRadius: 5,
				Background:   rowBG,
				Padding:      nsgocore.Symmetric(0, 6),
				Gap:          8,
				Hover: &nsgocore.Style{
					Background: nsgocore.RGBA(uint32(p.blue)>>8, 0.06),
				},
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{
						Width:      nsgocore.Pt(108),
						FlexShrink: nsgocore.NoShrink,
						Overflow:   nsgocore.Hidden,
					},
					Children: []nsgocore.Node{
						pmText(laneName, 11, ui.Medium, labelCol),
					},
				},
				nsgocore.View{
					Style: nsgocore.Style{
						FlexGrow: 1,
						MinWidth: nsgocore.Pt(nsgocore.Points(laneTrackW * 0.4)),
						Height:   nsgocore.Pt(23),
					},
					Children: barNodes,
				},
			},
		})
	}

	tickRow := nsgocore.View{
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			JustifyContent: nsgocore.JustifySpaceBetween,
			Padding:        nsgocore.Edges{Left: 122, Right: 6, Top: 4},
		},
		Children: []nsgocore.Node{
			pmText("0s", 10, ui.Regular, p.dim),
			pmText(formatCompactDuration(winDuration*0.25), 10, ui.Regular, p.dim),
			pmText(formatCompactDuration(winDuration*0.50), 10, ui.Regular, p.dim),
			pmText(formatCompactDuration(winDuration*0.75), 10, ui.Regular, p.dim),
			pillNode(formatCompactDuration(winDuration), nsgocore.RGB(0xFFFFFF), p.blue, p.blue),
		},
	}

	return nsgocore.View{
		TestID: "plugin-monitor-timeline",
		Style: nsgocore.Style{
			Padding:      nsgocore.Symmetric(10, 14),
			CornerRadius: 12,
			Background:   p.panel,
			BorderWidth:  1,
			BorderColor:  p.border,
			Gap:          8,
		},
		Children: []nsgocore.Node{
			header,
			nsgocore.View{
				Style: nsgocore.Style{
					Background:   p.panelSub,
					CornerRadius: 8,
					BorderWidth:  1,
					BorderColor:  p.border,
					Padding:      nsgocore.Symmetric(8, 8),
					Gap:          3,
				},
				Children: append(laneRows,
					nsgocore.View{
						Style: nsgocore.Style{
							Position:   nsgocore.Absolute,
							Right:      nsgocore.Pt(10),
							Top:        nsgocore.Pt(6),
							Bottom:     nsgocore.Pt(26),
							Width:      nsgocore.Pt(1.5),
							Background: nsgocore.RGBA(uint32(p.blue)>>8, 0.75),
						},
					},
					tickRow,
				),
			},
		},
	}
}

func clampDisplayText(s string, maxRunes int) string {
	if maxRunes <= 0 || len(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes]) + "…"
}

func splitMonitorRawLines(raw string, maxLineRunes int) []string {
	if raw == "" {
		return nil
	}
	lines := strings.Split(raw, "\n")
	if maxLineRunes <= 0 {
		return lines
	}
	for i, line := range lines {
		lines[i] = clampDisplayText(line, maxLineRunes)
	}
	return lines
}

func PluginMonitorView(host *Host, svc *core.Service) func(cx *nsgocore.Scope) nsgocore.Node {
	return func(cx *nsgocore.Scope) nsgocore.Node {
		bindHostTheme(cx, host)

		snapSig := nsgocore.NewSignalFunc(cx, host.RecordPluginMonitorSample(), nil)
		querySig := nsgocore.NewSignal(cx, "")
		filterSig := nsgocore.NewSignal(cx, "all")
		sortSig := nsgocore.NewSignal(cx, "status")
		tabSig := nsgocore.NewSignal(cx, "plugins")
		selectedID := nsgocore.NewSignal(cx, "")
		windowSecSig := nsgocore.NewSignal(cx, 60)
		autoRefreshSig := nsgocore.NewSignal(cx, true)
		recordingSig := nsgocore.NewSignal(cx, host == nil || host.ensureTelemetry().IsRecording())
		copiedSig := nsgocore.NewSignal(cx, false)
		rawLinesSig := nsgocore.NewSignalFunc(cx, []string(nil), nil)
		rawMetaSig := nsgocore.NewSignal(cx, "")

		captureRawSnapshot := func() {
			s := snapSig.GetUntracked()
			selID := selectedID.GetUntracked()
			raw := ""
			if selID != "" {
				for _, pl := range s.Plugins {
					if pl.ID == selID {
						raw = pl.ExportJSON()
						break
					}
				}
			}
			if raw == "" {
				raw = s.ExportPreviewJSON()
			}
			lines := splitMonitorRawLines(raw, 240)
			rawLinesSig.Set(lines)
			ts := s.CapturedAt
			if ts.IsZero() {
				ts = time.Now()
			}
			rawMetaSig.Set(fmt.Sprintf("%s · %d lines", ts.Format("15:04:05"), len(lines)))
		}

		cx.Effect(func() {
			tab := tabSig.Get()
			_ = selectedID.Get()
			if tab == "raw" {
				captureRawSnapshot()
			} else if len(rawLinesSig.GetUntracked()) > 0 {
				rawLinesSig.Set(nil)
				rawMetaSig.Set("")
			}
		})

		refreshSample := func(record bool) {
			if host == nil {
				return
			}
			host.Post(func() {
				if record {
					snapSig.Set(host.RecordPluginMonitorSample())
				} else {
					snapSig.Set(host.PluginMonitorSnapshot())
				}
			})
		}

		if host != nil {
			var autoRefreshEnabled atomic.Bool
			autoRefreshEnabled.Store(true)
			var recEnabled atomic.Bool
			recEnabled.Store(host.ensureTelemetry().IsRecording())

			cx.Effect(func() {
				autoRefreshEnabled.Store(autoRefreshSig.Get())
			})
			cx.Effect(func() {
				on := recordingSig.Get()
				recEnabled.Store(on)
				host.ensureTelemetry().SetRecording(on)
			})
			unsub := host.Subscribe(func(name string, _ any) {
				if name == "plugin:changed" {
					refreshSample(recEnabled.Load())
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
							refreshSample(recEnabled.Load())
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
			sortBy := sortSig.Get()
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
				case "leak":
					if !p.LeakSuspect {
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
			switch sortBy {
			case "memory":
				sort.SliceStable(out, func(i, j int) bool {
					return out[i].TotalTrackedBytes() > out[j].TotalTrackedBytes()
				})
			case "cpu":
				sort.SliceStable(out, func(i, j int) bool {
					return out[i].TotalCPUMs() > out[j].TotalCPUMs()
				})
			case "gpu":
				sort.SliceStable(out, func(i, j int) bool {
					if out[i].GPU.TotalVRAMBytes != out[j].GPU.TotalVRAMBytes {
						return out[i].GPU.TotalVRAMBytes > out[j].GPU.TotalVRAMBytes
					}
					return out[i].GPU.DrawCalls > out[j].GPU.DrawCalls
				})
			}
			return out
		}, nil)

		return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
			p := resolveMonitorPalette(ui.ColorsOf(cx))

			findSelected := func(s PluginMonitorSnapshot) (PluginMonitorEntry, bool) {
				sel := selectedID.Get()
				if sel == "" {
					return PluginMonitorEntry{}, false
				}
				for _, entry := range s.Plugins {
					if entry.ID == sel {
						return entry, true
					}
				}
				return PluginMonitorEntry{}, false
			}

			kpiBlock := func(label, val, sub string, valColor nsgocore.Color) nsgocore.Node {
				return nsgocore.View{
					Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(78), Gap: 2},
					Children: []nsgocore.Node{
						pmText(label, 10.5, ui.Medium, p.muted),
						pmText(val, 15, ui.Semibold, valColor),
						pmText(sub, 10, ui.Regular, p.dim),
					},
				}
			}

			headerBar := nsgocore.View{
				TestID: "plugin-monitor-summary",
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
					Wrap:           nsgocore.Wrap,
					Padding:        nsgocore.Symmetric(12, 14),
					CornerRadius:   12,
					Background:     p.panel,
					BorderWidth:    1,
					BorderColor:    p.border,
					Gap:            10,
				},
				Children: []nsgocore.Node{
					nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
						s := snapSig.Get()
						live := autoRefreshSig.Get()
						rec := recordingSig.Get()
						statusText := tr.T("pluginMonitor.autoPaused")
						statusCol := p.muted
						if live && rec {
							statusText = "● " + tr.T("pluginMonitor.autoLive") + " · " + tr.T("pluginMonitor.recording")
							statusCol = p.green
						} else if live {
							statusText = "● " + tr.T("pluginMonitor.autoLive")
							statusCol = p.blue
						}
						meta := fmt.Sprintf(
							"%s  ·  %d %s  ·  %d %s  ·  %s / %s  ·  %d %s",
							s.CapturedAt.Format("15:04:05"),
							s.TotalPlugins,
							tr.T("pluginMonitor.pluginsCount"),
							s.TotalJSSessions+s.TotalWasmSessions,
							tr.T("pluginMonitor.activeSessions"),
							formatMonitorBytes(s.App.UsedBytes),
							formatMonitorBytes(s.App.CapacityBytes),
							s.RecordedSamples,
							tr.T("pluginMonitor.samples"),
						)
						if s.App.CPUPercent > 0 {
							meta += fmt.Sprintf("  ·  CPU %.1f%%", s.App.CPUPercent)
						}
						return nsgocore.View{
							Style: nsgocore.Style{Gap: 3, FlexShrink: nsgocore.Shrink(1)},
							Children: []nsgocore.Node{
								nsgocore.View{
									Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
									Children: []nsgocore.Node{
										pmText(tr.T("pluginMonitor.title"), 15, ui.Semibold, p.text),
										pillNode(statusText, statusCol, nsgocore.RGBA(uint32(statusCol)>>8, 0.14), nsgocore.RGBA(uint32(statusCol)>>8, 0.35)),
										nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
											if s.LeakSuspectCount == 0 && s.StalePlugins == 0 {
												return nil
											}
											return pillNode(
												fmt.Sprintf("! %d %s", s.LeakSuspectCount, tr.T("pluginMonitor.status.leak")),
												p.red,
												nsgocore.RGBA(uint32(p.red)>>8, 0.16),
												nsgocore.RGBA(uint32(p.red)>>8, 0.4),
											)
										}),
									},
								},
								pmText(meta, 11, ui.Regular, p.muted),
							},
						}
					}),
					nsgocore.View{
						Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Wrap: nsgocore.Wrap, Gap: 6},
						Children: []nsgocore.Node{
							appui.Input(appui.InputSpec{
								TestID:      "plugin-monitor-search",
								Placeholder: tr.T("pluginMonitor.searchPlaceholder"),
								Value:       querySig.Get,
								OnChange:    querySig.Set,
								Width:       180,
								FlexShrink:  nsgocore.Shrink(1),
							}),
							appui.StyledSelect(cx, appui.SelectSpec[string]{
								TestID: "plugin-monitor-filter",
								Value:  filterSig.Get,
								Options: []ui.Option[string]{
									{Value: "all", Label: tr.T("pluginMonitor.filters.all")},
									{Value: "running", Label: tr.T("pluginMonitor.filters.running")},
									{Value: "leak", Label: tr.T("pluginMonitor.filters.leak")},
									{Value: "stale", Label: tr.T("pluginMonitor.filters.stale")},
									{Value: "enabled", Label: tr.T("pluginMonitor.filters.enabled")},
									{Value: "disabled", Label: tr.T("pluginMonitor.filters.disabled")},
								},
								OnChange: filterSig.Set,
								Width:    112,
							}),
							nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
								live := autoRefreshSig.Get()
								fg, bg, bd := p.muted, p.chip, p.border
								label := tr.T("pluginMonitor.autoPaused")
								if live {
									fg, bg, bd = p.green, nsgocore.RGBA(uint32(p.green)>>8, 0.14), nsgocore.RGBA(uint32(p.green)>>8, 0.35)
									label = tr.T("pluginMonitor.autoLive")
								}
								return monitorActionBtn("plugin-monitor-auto", label, fg, bg, bd, func() {
									autoRefreshSig.Set(!autoRefreshSig.Get())
								})
							}),
							nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
								rec := recordingSig.Get()
								fg, bg, bd := p.muted, p.chip, p.border
								label := tr.T("pluginMonitor.recordPaused")
								if rec {
									fg, bg, bd = p.red, nsgocore.RGBA(uint32(p.red)>>8, 0.14), nsgocore.RGBA(uint32(p.red)>>8, 0.35)
									label = "● " + tr.T("pluginMonitor.recording")
								}
								return monitorActionBtn("plugin-monitor-record", label, fg, bg, bd, func() {
									recordingSig.Set(!recordingSig.Get())
								})
							}),
							monitorActionBtn("plugin-monitor-snapshot", tr.T("pluginMonitor.snapshot"), p.text, p.chip, p.borderStrong, func() {
								snapSig.Set(host.RecordPluginMonitorSample())
							}),
							nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
								label := tr.T("pluginMonitor.copyReport")
								fg := p.text
								if copiedSig.Get() {
									label = tr.T("pluginMonitor.copiedReport")
									fg = p.green
								}
								return monitorActionBtn("plugin-monitor-copy", label, fg, p.chip, p.borderStrong, func() {
									if svc != nil {
										_ = svc.WriteClipboardText(snapSig.Get().ExportJSON())
									}
									copiedSig.Set(true)
									go func() {
										time.Sleep(1500 * time.Millisecond)
										if host != nil {
											host.Post(func() { copiedSig.Set(false) })
										}
									}()
								})
							}),
							monitorActionBtn("plugin-monitor-refresh", tr.T("logs.refresh"), p.muted, p.chip, p.border, func() {
								snapSig.Set(host.PluginMonitorSnapshot())
							}),
							monitorActionBtn("plugin-monitor-purge", tr.T("pluginMonitor.purgeDisabled"), p.amber, nsgocore.RGBA(uint32(p.amber)>>8, 0.12), nsgocore.RGBA(uint32(p.amber)>>8, 0.3), func() {
								if host != nil && host.pluginHost != nil {
									host.pluginHost.PurgeDisabled()
									host.closeDisabledPluginWindows()
									host.exitDisabledPluginPages()
								}
								runtime.GC()
								snapSig.Set(host.RecordPluginMonitorSample())
							}),
							monitorActionBtn("plugin-monitor-gc", tr.T("pluginMonitor.forceGC"), p.blue, nsgocore.RGBA(uint32(p.blue)>>8, 0.14), nsgocore.RGBA(uint32(p.blue)>>8, 0.35), func() {
								runtime.GC()
								debug.FreeOSMemory()
								snapSig.Set(host.RecordPluginMonitorSample())
							}),
						},
					},
				},
			}

			leftCard := nsgocore.View{
				Style: nsgocore.Style{
					FlexGrow:     1.35,
					MinWidth:     nsgocore.Pt(380),
					MinHeight:    nsgocore.Pt(260),
					Padding:      nsgocore.All(12),
					CornerRadius: 12,
					Background:   p.panel,
					BorderWidth:  1,
					BorderColor:  p.border,
					Gap:          10,
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						TestID: "plugin-monitor-tabs",
						Style: nsgocore.Style{
							Direction:      nsgocore.Row,
							AlignItems:     nsgocore.AlignCenter,
							JustifyContent: nsgocore.JustifySpaceBetween,
							Wrap:           nsgocore.Wrap,
							Gap:            6,
						},
						Children: []nsgocore.Node{
							nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
								cur := tabSig.Get()
								return nsgocore.View{
									Style: nsgocore.Style{
										Direction:    nsgocore.Row,
										Padding:      nsgocore.All(3),
										CornerRadius: 8,
										Background:   p.panelSub,
										BorderWidth:  1,
										BorderColor:  p.border,
										Gap:          2,
									},
									Children: []nsgocore.Node{
										tinyPillButton("pm-tab-plugins", tr.T("pluginMonitor.tabs.plugins"), cur == "plugins", p, func() { tabSig.Set("plugins") }),
										tinyPillButton("pm-tab-segments", tr.T("pluginMonitor.tabs.segments"), cur == "segments", p, func() { tabSig.Set("segments") }),
										tinyPillButton("pm-tab-spans", tr.T("pluginMonitor.tabs.spans"), cur == "spans", p, func() { tabSig.Set("spans") }),
										tinyPillButton("pm-tab-raw", tr.T("pluginMonitor.tabs.raw"), cur == "raw", p, func() { tabSig.Set("raw") }),
									},
								}
							}),
							nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
								if tabSig.Get() != "plugins" {
									if selectedID.Get() != "" {
										return tinyPillButton("pm-clear-target", "× "+selectedID.Get(), true, p, func() { selectedID.Set("") })
									}
									return nil
								}
								s := sortSig.Get()
								return nsgocore.View{
									Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 3},
									Children: []nsgocore.Node{
										tinyPillButton("pm-sort-status", tr.T("pluginMonitor.sort.status"), s == "status", p, func() { sortSig.Set("status") }),
										tinyPillButton("pm-sort-mem", tr.T("pluginMonitor.sort.memory"), s == "memory", p, func() { sortSig.Set("memory") }),
										tinyPillButton("pm-sort-cpu", tr.T("pluginMonitor.sort.cpu"), s == "cpu", p, func() { sortSig.Set("cpu") }),
										tinyPillButton("pm-sort-gpu", tr.T("pluginMonitor.sort.gpu"), s == "gpu", p, func() { sortSig.Set("gpu") }),
									},
								}
							}),
						},
					},
					nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
						tab := tabSig.Get()
						switch tab {
						case "segments":
							s := snapSig.Get()
							sel, hasSel := findSelected(s)
							var segs []MemorySegment
							var capBytes uint64
							title := tr.T("pluginMonitor.appProcess")
							if hasSel {
								segs, _, capBytes = buildPluginSegments(tr, sel)
								title = sel.Name + " (" + sel.ID + ")"
							} else {
								segs = s.App.Segments
								capBytes = s.App.CapacityBytes
							}
							rows := make([]nsgocore.Node, 0, len(segs)+2)
							rows = append(rows, nsgocore.View{
								Style: nsgocore.Style{Direction: nsgocore.Row, JustifyContent: nsgocore.JustifySpaceBetween, AlignItems: nsgocore.AlignCenter, Padding: nsgocore.Edges{Bottom: 4}},
								Children: []nsgocore.Node{
									pmText(title, 11.5, ui.Semibold, p.text),
									pmText(formatMonitorBytes(capBytes), 11, ui.Medium, p.muted),
								},
							})
							for _, seg := range segs {
								dotCol := nsgocore.RGB(seg.ColorHex)
								pctW := float32(math.Min(math.Max(seg.Percent, 0), 100))
								rows = append(rows, nsgocore.View{
									Style: nsgocore.Style{
										Padding:      nsgocore.Symmetric(6, 8),
										CornerRadius: 7,
										Background:   p.panelSub,
										BorderWidth:  1,
										BorderColor:  p.border,
										Gap:          4,
									},
									Children: []nsgocore.Node{
										nsgocore.View{
											Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, JustifyContent: nsgocore.JustifySpaceBetween, Gap: 8},
											Children: []nsgocore.Node{
												nsgocore.View{
													Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 7},
													Children: []nsgocore.Node{
														nsgocore.View{Style: nsgocore.Style{Width: nsgocore.Pt(8), Height: nsgocore.Pt(8), CornerRadius: 2, Background: dotCol}},
														pmText(segmentLabel(tr, seg), 11.5, ui.Medium, p.text),
														nsgocore.View{Children: func() []nsgocore.Node {
															if seg.Detail == "" {
																return nil
															}
															return []nsgocore.Node{pmText(seg.Detail, 10, ui.Regular, p.dim)}
														}()},
													},
												},
												nsgocore.View{
													Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
													Children: []nsgocore.Node{
														pmText(fmt.Sprintf("%.1f%%", seg.Percent), 10.5, ui.Regular, p.muted),
														pmText(formatMonitorBytes(seg.Bytes), 11.5, ui.Semibold, p.text),
													},
												},
											},
										},
										nsgocore.View{
											Style: nsgocore.Style{Height: nsgocore.Pt(3), CornerRadius: 999, Background: p.chip, Overflow: nsgocore.Hidden},
											Children: []nsgocore.Node{
												nsgocore.View{Style: nsgocore.Style{Width: nsgocore.Pct(pctW), Height: nsgocore.Pt(3), Background: dotCol}},
											},
										},
									},
								})
							}
							return nsgocore.Scroll{
								Style:    ui.FillRest,
								Children: []nsgocore.Node{nsgocore.View{Style: nsgocore.Style{Gap: 5}, Children: rows}},
							}

						case "spans":
							spansMemo := nsgocore.NewMemoFunc(cx, func() []plugin.ExecutionSpan {
								s := snapSig.Get()
								sel := selectedID.Get()
								out := make([]plugin.ExecutionSpan, 0, len(s.TimelineSpans))
								for i := len(s.TimelineSpans) - 1; i >= 0; i-- {
									sp := s.TimelineSpans[i]
									if sel != "" && sp.PluginID != sel && sp.Lane != sel {
										continue
									}
									out = append(out, sp)
								}
								return out
							}, nil)
							return nsgocore.List{
								TestID:        "pm-spans-list",
								Style:         ui.FillRest,
								Gap:           5,
								EstimatedSize: 52,
								Count:         func() int { return len(spansMemo.Get()) },
								Key: func(i int) any {
									list := spansMemo.Get()
									if i >= 0 && i < len(list) {
										return list[i].ID
									}
									return i
								},
								Empty: appui.EmptyState(cx, icons.Clock, tr.T("pluginMonitor.emptySpans"), "", "", nil, "plugin-monitor-spans-empty"),
								Row: func(cx *nsgocore.Scope, row nsgocore.ListRow) nsgocore.Node {
									return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
										list := spansMemo.Get()
										idx := row.Index()
										if idx < 0 || idx >= len(list) {
											return nil
										}
										sp := list[idx]
										col := spanColorForKind(p, sp.Kind)
										lane := sp.Lane
										if lane == "" {
											lane = "app"
										}
										return nsgocore.View{
											Style: nsgocore.Style{
												Padding:      nsgocore.Symmetric(6, 9),
												CornerRadius: 7,
												Background:   p.panelSub,
												BorderWidth:  1,
												BorderColor:  p.border,
												Gap:          2,
											},
											Children: []nsgocore.Node{
												nsgocore.View{
													Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, JustifyContent: nsgocore.JustifySpaceBetween, Gap: 8},
													Children: []nsgocore.Node{
														nsgocore.View{
															Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
															Children: []nsgocore.Node{
																nsgocore.View{Style: nsgocore.Style{Width: nsgocore.Pt(7), Height: nsgocore.Pt(7), CornerRadius: 999, Background: col}},
																pmText(sp.Label, 11.5, ui.Semibold, p.text),
																pillNode(strings.ToUpper(sp.Kind), col, nsgocore.RGBA(uint32(col)>>8, 0.14), nsgocore.RGBA(uint32(col)>>8, 0.3)),
																pmText(lane, 10.5, ui.Regular, p.dim),
															},
														},
														pmText(formatCompactDuration(sp.DurationMs), 10.5, ui.Semibold, func() nsgocore.Color {
															if sp.Failed {
																return p.red
															}
															if sp.DurationMs >= 50 {
																return p.amber
															}
															return p.muted
														}()),
													},
												},
												nsgocore.View{
													Style: nsgocore.Style{Direction: nsgocore.Row, JustifyContent: nsgocore.JustifySpaceBetween},
													Children: []nsgocore.Node{
														pmText(clampDisplayText(sp.Detail, 240), 10.5, ui.Regular, p.muted),
														pmText(sp.StartedAt.Format("15:04:05.000"), 10, ui.Regular, p.dim),
													},
												},
											},
										}
									})
								},
							}

						case "raw":
							return nsgocore.View{
								TestID: "pm-raw-panel",
								Style: ui.FillRest.Merge(nsgocore.Style{
									Background:   p.panelSub,
									CornerRadius: 8,
									BorderWidth:  1,
									BorderColor:  p.border,
									Padding:      nsgocore.All(8),
									Gap:          6,
								}),
								Children: []nsgocore.Node{
									nsgocore.View{
										Style: nsgocore.Style{
											Direction:      nsgocore.Row,
											AlignItems:     nsgocore.AlignCenter,
											JustifyContent: nsgocore.JustifySpaceBetween,
											Gap:            8,
											FlexShrink:     nsgocore.NoShrink,
										},
										Children: []nsgocore.Node{
											nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
												return pmText(rawMetaSig.Get(), 10, ui.Medium, p.dim)
											}),
											monitorActionBtn("pm-raw-refresh", tr.T("logs.refresh"), p.muted, p.chip, p.border, captureRawSnapshot),
										},
									},
									nsgocore.List{
										TestID:        "pm-raw-list",
										Style:         ui.FillRest,
										Gap:           1,
										EstimatedSize: 15,
										Count:         func() int { return len(rawLinesSig.Get()) },
										Key:           func(i int) any { return i },
										Row: func(cx *nsgocore.Scope, row nsgocore.ListRow) nsgocore.Node {
											return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
												lines := rawLinesSig.Get()
												idx := row.Index()
												if idx < 0 || idx >= len(lines) {
													return nil
												}
												return nsgocore.Text{
													Content:  lines[idx],
													MaxLines: 1,
													Style: nsgocore.Style{
														FontSize:   10.5,
														FontFamily: ui.Mono,
														Color:      p.muted,
													},
												}
											})
										},
									},
								},
							}

						default:
							return nsgocore.List{
								TestID:        "plugin-monitor-list",
								Style:         ui.FillRest,
								Gap:           7,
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
										pl := rows[idx]
										isSelected := selectedID.Get() == pl.ID
										cardBG := p.panelSub
										cardBorder := p.border
										if isSelected {
											cardBG = nsgocore.RGBA(uint32(p.blue)>>8, 0.08)
											cardBorder = nsgocore.RGBA(uint32(p.blue)>>8, 0.45)
										} else if pl.Stale || pl.LeakSuspect {
											cardBorder = nsgocore.RGBA(uint32(p.red)>>8, 0.42)
										}

										rtColor := p.blue
										if pl.Runtime == "wasm" {
											rtColor = p.teal
										} else if pl.Runtime == "ui" {
											rtColor = p.purple
										}
										badges := []nsgocore.Node{
											pillNode(strings.ToUpper(pl.Runtime), rtColor, nsgocore.RGBA(uint32(rtColor)>>8, 0.14), nsgocore.RGBA(uint32(rtColor)>>8, 0.3)),
										}
										if pl.GPU.ActiveBridges > 0 || pl.GPU.TotalVRAMBytes > 0 {
											badges = append(badges, pillNode("GPU", p.pink, nsgocore.RGBA(uint32(p.pink)>>8, 0.14), nsgocore.RGBA(uint32(p.pink)>>8, 0.3)))
										}
										if pl.Running {
											badges = append(badges, pillNode(tr.T("pluginMonitor.status.running"), p.green, nsgocore.RGBA(uint32(p.green)>>8, 0.14), nsgocore.RGBA(uint32(p.green)>>8, 0.3)))
										} else if pl.Enabled {
											badges = append(badges, pillNode(tr.T("pluginMonitor.status.enabled"), p.muted, p.chip, p.border))
										} else {
											badges = append(badges, pillNode(tr.T("pluginMonitor.status.disabled"), p.dim, p.chip, p.border))
										}
										if pl.Stale {
											badges = append(badges, pillNode(tr.T("pluginMonitor.status.stale"), p.red, nsgocore.RGBA(uint32(p.red)>>8, 0.16), nsgocore.RGBA(uint32(p.red)>>8, 0.4)))
										} else if pl.LeakSuspect {
											badges = append(badges, pillNode(tr.T("pluginMonitor.status.leak"), p.amber, nsgocore.RGBA(uint32(p.amber)>>8, 0.16), nsgocore.RGBA(uint32(p.amber)>>8, 0.4)))
										}

										hasSessions := pl.ActiveJSSessions > 0 || pl.ActiveWasmSessions > 0 || len(pl.OpenWindows) > 0 || len(pl.ActivePages) > 0
										hasResources := hasSessions || pl.CachedWasmModules > 0 || pl.CachedJSModules > 0 || len(pl.OpenSQLiteDBs) > 0 || pl.GPU.ActiveBridges > 0

										toggleLabel := tr.T("pluginMonitor.actions.disable")
										if !pl.Enabled {
											toggleLabel = tr.T("pluginMonitor.actions.enable")
										}
										actions := []nsgocore.Node{
											monitorActionBtn("plugin-monitor-toggle-"+pl.ID, toggleLabel, p.text, p.chip, p.border, func() {
												target := !pl.Enabled
												if svc != nil {
													_ = svc.SetPluginEnabled(pl.ID, target)
												}
												if host != nil && host.pluginHost != nil {
													host.pluginHost.SetEnabled(pl.ID, target)
													host.SyncPlugins()
												}
												snapSig.Set(host.RecordPluginMonitorSample())
											}),
										}
										if hasSessions {
											actions = append(actions, monitorActionBtn("plugin-monitor-halt-"+pl.ID, tr.T("pluginMonitor.actions.stop"), p.amber, nsgocore.RGBA(uint32(p.amber)>>8, 0.14), nsgocore.RGBA(uint32(p.amber)>>8, 0.35), func() {
												if host != nil {
													host.StopPluginSessionsOnly(pl.ID)
												}
												snapSig.Set(host.RecordPluginMonitorSample())
											}))
										}
										if hasResources {
											actions = append(actions, monitorActionBtn("plugin-monitor-stop-"+pl.ID, tr.T("pluginMonitor.actions.unload"), p.red, nsgocore.RGBA(uint32(p.red)>>8, 0.12), nsgocore.RGBA(uint32(p.red)>>8, 0.32), func() {
												if host != nil {
													host.StopPluginRuntime(pl.ID)
												}
												runtime.GC()
												snapSig.Set(host.RecordPluginMonitorSample())
											}))
										}

										pSegs, pUsed, pCap := buildPluginSegments(tr, pl)
										meta := fmt.Sprintf(
											"Mem %s (Δ %s)  ·  CPU %s  ·  GPU %s (%d draws)",
											formatMonitorBytes(pUsed),
											formatDeltaBytes(pl.DeltaMemBytes),
											formatCompactDuration(pl.TotalCPUMs()),
											formatSignedMonitorBytes(pl.GPU.TotalVRAMBytes),
											pl.GPU.DrawCalls,
										)
										if pl.LeakReason != "" {
											meta += "  ·  ! " + pl.LeakReason
										}

										children := []nsgocore.Node{
											nsgocore.View{
												Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, JustifyContent: nsgocore.JustifySpaceBetween, Gap: 8},
												Children: []nsgocore.Node{
													nsgocore.View{
														Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Wrap: nsgocore.Wrap, Gap: 5, FlexShrink: nsgocore.Shrink(1)},
														Children: append([]nsgocore.Node{
															pmText(pl.Name, 12.5, ui.Semibold, p.text),
														}, badges...),
													},
													nsgocore.View{
														Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 5, FlexShrink: nsgocore.NoShrink},
														Children: actions,
													},
												},
											},
											pmText(meta, 10.5, ui.Regular, p.muted),
											buildStackedBar(pSegs, pCap, 4, p),
										}

										if isSelected || pl.Stale || len(pl.Sessions) > 0 {
											for _, sess := range pl.Sessions {
												memDesc := formatSignedMonitorBytes(sess.JSAllocatedBytes)
												if sess.Kind == "wasm" {
													memDesc = fmt.Sprintf("%s (%d pg)", formatMonitorBytes(sess.WasmMemoryBytes), sess.WasmPages)
												}
												sessLine := fmt.Sprintf("[%s] %s · %s · frame %d (%s) · %s", strings.ToUpper(sess.Kind), sess.Entry, memDesc, sess.FrameCount, formatCompactDuration(sess.LastFrameMs), formatSessionUptime(sess.StartedAt))
												children = append(children, nsgocore.View{
													Style: nsgocore.Style{
														Direction:      nsgocore.Row,
														AlignItems:     nsgocore.AlignCenter,
														JustifyContent: nsgocore.JustifySpaceBetween,
														Padding:        nsgocore.Symmetric(3, 6),
														CornerRadius:   5,
														Background:     nsgocore.RGBA(uint32(p.blue)>>8, 0.08),
														Gap:            6,
													},
													Children: []nsgocore.Node{
														pmText(sessLine, 10.5, ui.Regular, p.text),
														monitorActionBtn("plugin-monitor-session-stop-"+sess.ID, tr.T("pluginMonitor.actions.stopSession"), p.amber, nsgocore.RGBA(uint32(p.amber)>>8, 0.14), nsgocore.RGBA(uint32(p.amber)>>8, 0.35), func() {
															if host != nil {
																host.StopPluginSession(pl.ID, sess.ID)
															}
															snapSig.Set(host.RecordPluginMonitorSample())
														}),
													},
												})
											}
										}
										if len(pl.OpenWindows) > 0 || len(pl.ActivePages) > 0 {
											children = append(children, pmText(
												fmt.Sprintf("UI: win=[%s] page=[%s]", strings.Join(pl.OpenWindows, ", "), strings.Join(pl.ActivePages, ", ")),
												10.5, ui.Regular, p.teal,
											))
										}

										return nsgocore.View{
											TestID: "plugin-monitor-row-" + pl.ID,
											OnPress: func(nsgocore.PressEvent) {
												if selectedID.Get() == pl.ID {
													selectedID.Set("")
												} else {
													selectedID.Set(pl.ID)
												}
											},
											Style: nsgocore.Style{
												Padding:      nsgocore.Symmetric(9, 11),
												CornerRadius: 9,
												Background:   cardBG,
												BorderWidth:  1,
												BorderColor:  cardBorder,
												Gap:          5,
											},
											Children: children,
										}
									})
								},
							}
						}
					}),
				},
			}

			rightColumn := nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
				s := snapSig.Get()
				sel, hasSel := findSelected(s)

				var title, statusLabel string
				var statusCol nsgocore.Color
				var kpis []nsgocore.Node
				var segs []MemorySegment
				var usedBytes, capBytes uint64
				var limitRatio float64
				var footerNote string

				if hasSel {
					title = sel.Name
					statusLabel = tr.T("pluginMonitor.healthy")
					statusCol = p.green
					if sel.Stale || sel.LeakSuspect {
						statusLabel = tr.T("pluginMonitor.suspectLeak")
						statusCol = p.red
					} else if sel.Running {
						statusLabel = tr.T("pluginMonitor.status.running")
						statusCol = p.blue
					}
					segs, usedBytes, capBytes = buildPluginSegments(tr, sel)
					limitRatio = 0.8
					kpis = []nsgocore.Node{
						kpiBlock(tr.T("pluginMonitor.metrics.totalMem"), formatMonitorBytes(usedBytes), sel.ID, p.text),
						kpiBlock(tr.T("pluginMonitor.metrics.peakDelta"), formatSignedMonitorBytes(sel.PeakMemBytes), formatDeltaBytes(sel.DeltaMemBytes), func() nsgocore.Color {
							if sel.DeltaMemBytes > 4<<20 {
								return p.amber
							}
							return p.text
						}()),
						kpiBlock(tr.T("pluginMonitor.metrics.cpuTime"), formatCompactDuration(sel.TotalCPUMs()), fmt.Sprintf("%d hooks · %d err", sel.TotalHookCalls, sel.FailedHookCalls), p.blue),
						kpiBlock(tr.T("pluginMonitor.metrics.gpuDraws"), fmt.Sprintf("%d", sel.GPU.Frames), fmt.Sprintf("%s · %d draw", formatSignedMonitorBytes(sel.GPU.TotalVRAMBytes), sel.GPU.DrawCalls), p.pink),
					}
					if sel.LeakReason != "" {
						footerNote = "ⓘ " + sel.LeakReason
					} else {
						footerNote = fmt.Sprintf("ⓘ %d JS · %d Wasm · %d DB", sel.ActiveJSSessions, sel.ActiveWasmSessions, len(sel.OpenSQLiteDBs))
					}
				} else {
					title = tr.T("pluginMonitor.appProcess")
					statusLabel = tr.T("pluginMonitor.healthy")
					statusCol = p.green
					if s.StalePlugins > 0 || s.LeakSuspectCount > 0 {
						statusLabel = tr.T("pluginMonitor.warning")
						statusCol = p.amber
					}
					segs = s.App.Segments
					usedBytes = s.App.UsedBytes
					capBytes = s.App.CapacityBytes
					if s.App.MemoryLimitBytes > 0 && capBytes > 0 {
						limitRatio = float64(s.App.MemoryLimitBytes) / float64(capBytes)
					} else {
						limitRatio = 0.8
					}
					rssText := "-"
					if s.App.RSSBytes > 0 {
						rssText = formatMonitorBytes(s.App.RSSBytes)
					}
					cpuText := fmt.Sprintf("%.1f%%", s.App.CPUPercent)
					kpis = []nsgocore.Node{
						kpiBlock(tr.T("pluginMonitor.metrics.processHeap"), formatMonitorBytes(s.HeapAllocBytes), fmt.Sprintf("%d gr · %d obj", s.NumGoroutine, s.App.HeapObjects), p.text),
						kpiBlock(tr.T("pluginMonitor.metrics.rss"), rssText, "peak "+formatMonitorBytes(max(s.PeakRSSBytes, s.PeakHeapBytes)), p.text),
						kpiBlock(tr.T("pluginMonitor.metrics.cpu"), cpuText, fmt.Sprintf("GC #%d · %.1fms", s.NumGC, s.App.LastPauseMs), p.blue),
						kpiBlock(tr.T("pluginMonitor.metrics.gpuVram"), formatSignedMonitorBytes(s.TotalGPUVRAMBytes+s.App.Canvas.AtlasTextureBytes+s.App.Canvas.AtlasUploadBytes), fmt.Sprintf("%d draw · atlas %d/%d", s.TotalGPUDrawCalls, s.App.Canvas.AtlasHiUsed, s.App.Canvas.AtlasHiCap), p.pink),
					}
					if s.App.MemoryLimitBytes > 0 {
						footerNote = "ⓘ " + strings.ReplaceAll(strings.ReplaceAll(tr.T("pluginMonitor.limitAt"), "{{limit}}", formatMonitorBytes(s.App.MemoryLimitBytes)), "{{count}}", fmt.Sprintf("%d", s.LeakSuspectCount))
					} else {
						footerNote = "ⓘ " + strings.ReplaceAll(tr.T("pluginMonitor.noLimit"), "{{count}}", fmt.Sprintf("%d", s.LeakSuspectCount))
					}
				}

				legendInline := make([]nsgocore.Node, 0, 5)
				for _, seg := range segs {
					if seg.Bytes == 0 || seg.Category == "free" {
						continue
					}
					if len(legendInline) >= 5 {
						break
					}
					legendInline = append(legendInline, nsgocore.View{
						Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4},
						Children: []nsgocore.Node{
							nsgocore.View{Style: nsgocore.Style{Width: nsgocore.Pt(7), Height: nsgocore.Pt(7), CornerRadius: 2, Background: nsgocore.RGB(seg.ColorHex)}},
							pmText(fmt.Sprintf("%s %s", segmentLabel(tr, seg), formatMonitorBytes(seg.Bytes)), 10, ui.Medium, p.muted),
						},
					})
				}

				kpiCard := nsgocore.View{
					TestID: "plugin-monitor-kpi",
					Style: nsgocore.Style{
						Padding:      nsgocore.All(14),
						CornerRadius: 12,
						Background:   p.panel,
						BorderWidth:  1,
						BorderColor:  p.border,
						Gap:          10,
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, JustifyContent: nsgocore.JustifySpaceBetween},
							Children: []nsgocore.Node{
								nsgocore.View{
									Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
									Children: []nsgocore.Node{
										nsgocore.View{Style: nsgocore.Style{Width: nsgocore.Pt(8), Height: nsgocore.Pt(8), CornerRadius: 999, Background: statusCol}},
										pmText(title, 12.5, ui.Semibold, p.text),
									},
								},
								pmText(statusLabel, 10.5, ui.Medium, statusCol),
							},
						},
						nsgocore.View{
							Style:    nsgocore.Style{Direction: nsgocore.Row, Wrap: nsgocore.Wrap, Gap: 10},
							Children: kpis,
						},
						buildStackedBar(segs, capBytes, 6, p),
						nsgocore.View{
							Style:    nsgocore.Style{Direction: nsgocore.Row, Wrap: nsgocore.Wrap, Gap: 10},
							Children: legendInline,
						},
						buildHistorySparkline(s.History, selectedID.Get(), s.PeakHeapBytes, p),
					},
				}

				segListRows := make([]nsgocore.Node, 0, len(segs))
				for _, seg := range segs {
					dot := nsgocore.View{
						Style: nsgocore.Style{
							Width:        nsgocore.Pt(7),
							Height:       nsgocore.Pt(7),
							CornerRadius: 2,
							Background:   nsgocore.RGB(seg.ColorHex),
						},
					}
					if seg.Category == "free" {
						dot.Style.Background = p.cellEmpty
						dot.Style.BorderWidth = 1
						dot.Style.BorderColor = p.cellBorder
					}
					segListRows = append(segListRows, nsgocore.View{
						Tooltip: nsgocore.View{
							Style: nsgocore.Style{
								Padding:      nsgocore.Symmetric(5, 8),
								CornerRadius: 6,
								Background:   p.panelSub,
								BorderWidth:  1,
								BorderColor:  p.borderStrong,
							},
							Children: []nsgocore.Node{
								pmText(fmt.Sprintf("%s: %s (%.1f%%) %s", segmentLabel(tr, seg), formatMonitorBytes(seg.Bytes), seg.Percent, seg.Detail), 10.5, ui.Regular, p.text),
							},
						},
						Style: nsgocore.Style{
							Direction:      nsgocore.Row,
							AlignItems:     nsgocore.AlignCenter,
							JustifyContent: nsgocore.JustifySpaceBetween,
							Gap:            8,
						},
						Children: []nsgocore.Node{
							nsgocore.View{
								Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
								Children: []nsgocore.Node{
									dot,
									pmText(segmentLabel(tr, seg), 10.5, ui.Medium, p.muted),
								},
							},
							pmText(formatMonitorBytes(seg.Bytes), 10.5, ui.Semibold, p.text),
						},
					})
				}

				matrixCard := nsgocore.View{
					TestID: "plugin-monitor-memory-matrix",
					Style: nsgocore.Style{
						FlexGrow:     1,
						Padding:      nsgocore.All(14),
						CornerRadius: 12,
						Background:   p.panel,
						BorderWidth:  1,
						BorderColor:  p.border,
						Gap:          12,
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, JustifyContent: nsgocore.JustifySpaceBetween},
							Children: []nsgocore.Node{
								pmText(tr.T("pluginMonitor.memoryWindow"), 12.5, ui.Semibold, p.text),
								pmText(fmt.Sprintf("%s / %s", formatMonitorBytes(usedBytes), formatMonitorBytes(capBytes)), 11, ui.Medium, p.muted),
							},
						},
						nsgocore.View{
							Style: nsgocore.Style{
								Direction:  nsgocore.Row,
								AlignItems: nsgocore.AlignStart,
								Gap:        16,
								FlexGrow:   1,
								FlexShrink: nsgocore.Shrink(1),
							},
							Children: []nsgocore.Node{
								buildMemoryMatrix(segs, capBytes, limitRatio, p, tr),
								nsgocore.Scroll{
									Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(150), MaxHeight: nsgocore.Pt(162)},
									Children: []nsgocore.Node{
										nsgocore.View{Style: nsgocore.Style{Gap: 4}, Children: segListRows},
									},
								},
							},
						},
						nsgocore.View{
							Style: nsgocore.Style{
								Direction:      nsgocore.Row,
								AlignItems:     nsgocore.AlignCenter,
								JustifyContent: nsgocore.JustifySpaceBetween,
								Borders:        nsgocore.Edges{Top: 1},
								BorderColor:    p.border,
								Padding:        nsgocore.Edges{Top: 8},
								Gap:            8,
								FlexShrink:     nsgocore.NoShrink,
							},
							Children: []nsgocore.Node{
								pmText(footerNote, 10.5, ui.Regular, p.muted),
								monitorActionBtn("pm-matrix-gc", tr.T("pluginMonitor.forceGC"), p.text, p.chip, p.borderStrong, func() {
									runtime.GC()
									debug.FreeOSMemory()
									snapSig.Set(host.RecordPluginMonitorSample())
								}),
							},
						},
					},
				}

				return nsgocore.View{
					Style: nsgocore.Style{
						FlexGrow: 1,
						MinWidth: nsgocore.Pt(360),
						Gap:      10,
					},
					Children: []nsgocore.Node{kpiCard, matrixCard},
				}
			})

			return nsgocore.View{
				TestID: "plugin-monitor-view",
				Style: ui.FillRest.Merge(nsgocore.Style{
					Background: p.bg,
					Padding:    nsgocore.All(12),
					Gap:        10,
				}),
				Children: []nsgocore.Node{
					headerBar,
					nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
						return buildTimelinePanel(
							snapSig.Get(),
							windowSecSig.Get(),
							windowSecSig.Set,
							selectedID.Get(),
							func(id string) { selectedID.Set(id) },
							func() { snapSig.Set(host.PluginMonitorSnapshot()) },
							p,
							tr,
						)
					}),
					nsgocore.View{
						Style: nsgocore.Style{
							Direction: nsgocore.Row,
							FlexGrow:  1,
							MinHeight: nsgocore.Pt(280),
							Gap:       10,
						},
						Children: []nsgocore.Node{leftCard, rightColumn},
					},
				},
			}
		})
	}
}
