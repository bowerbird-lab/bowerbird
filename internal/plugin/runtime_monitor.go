package plugin

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const maxExecutionSpans = 200

type ExecutionSpan struct {
	ID         uint64    `json:"id"`
	PluginID   string    `json:"pluginId"`
	Lane       string    `json:"lane"`
	Kind       string    `json:"kind"`
	Label      string    `json:"label"`
	Detail     string    `json:"detail,omitempty"`
	StartedAt  time.Time `json:"startedAt"`
	DurationMs float64   `json:"durationMs"`
	MemBytes   int64     `json:"memBytes,omitempty"`
	MemDelta   int64     `json:"memDelta,omitempty"`
	Failed     bool      `json:"failed,omitempty"`
	InFlight   bool      `json:"inFlight,omitempty"`
}

type SessionSnapshot struct {
	ID                string    `json:"id"`
	Kind              string    `json:"kind"`
	Entry             string    `json:"entry"`
	StartedAt         time.Time `json:"startedAt"`
	WasmMemoryBytes   uint64    `json:"wasmMemoryBytes"`
	WasmPages         uint64    `json:"wasmPages"`
	JSAllocatedBytes  int64     `json:"jsAllocatedBytes"`
	JSRequestBytes    int64     `json:"jsRequestBytes"`
	JSLiveBytes       int64     `json:"jsLiveBytes"`
	JSObjects         int64     `json:"jsObjects"`
	JSStrings         int64     `json:"jsStrings"`
	JSShapes          int64     `json:"jsShapes"`
	JSICEntries       int       `json:"jsICEntries"`
	JSMemoryLimitHits int64     `json:"jsMemoryLimitHits"`
	JSInterrupts      int64     `json:"jsInterrupts"`
	JSPendingJobs     int       `json:"jsPendingJobs"`
	RegisterStackByte int64     `json:"registerStackBytes"`
	FrameCount        int64     `json:"frameCount"`
	FrameCPUMs        float64   `json:"frameCpuMs"`
	LastFrameMs       float64   `json:"lastFrameMs"`
	EventCount        int64     `json:"eventCount"`
	EventCPUMs        float64   `json:"eventCpuMs"`
}

type PluginRuntimeStats struct {
	ID                   string            `json:"id"`
	Name                 string            `json:"name"`
	Version              string            `json:"version"`
	Kind                 string            `json:"kind"`
	Runtime              string            `json:"runtime"`
	Dir                  string            `json:"dir"`
	Enabled              bool              `json:"enabled"`
	Builtin              bool              `json:"builtin"`
	Running              bool              `json:"running"`
	Stale                bool              `json:"stale"`
	ActiveJSSessions     int               `json:"activeJsSessions"`
	ActiveWasmSessions   int               `json:"activeWasmSessions"`
	Sessions             []SessionSnapshot `json:"sessions"`
	WasmLinearBytes      uint64            `json:"wasmLinearBytes"`
	WasmPages            uint64            `json:"wasmPages"`
	JSAllocatedBytes     int64             `json:"jsAllocatedBytes"`
	JSRequestBytes       int64             `json:"jsRequestBytes"`
	JSLiveBytes          int64             `json:"jsLiveBytes"`
	JSObjects            int64             `json:"jsObjects"`
	JSStrings            int64             `json:"jsStrings"`
	JSShapes             int64             `json:"jsShapes"`
	JSICEntries          int               `json:"jsICEntries"`
	JSMemoryLimitHits    int64             `json:"jsMemoryLimitHits"`
	JSPendingJobs        int               `json:"jsPendingJobs"`
	JSRegisterStackBytes int64             `json:"jsRegisterStackBytes"`
	CachedWasmModules    int               `json:"cachedWasmModules"`
	CachedWasmBytes      int64             `json:"cachedWasmBytes"`
	CachedJSModules      int               `json:"cachedJsModules"`
	CachedJSBytes        int64             `json:"cachedJsBytes"`
	OpenSQLiteDBs        []string          `json:"openSqliteDbs"`
	MCPToolCount         int               `json:"mcpToolCount"`
	InFlightHooks        int               `json:"inFlightHooks"`
	TotalHookCalls       int64             `json:"totalHookCalls"`
	FailedHookCalls      int64             `json:"failedHookCalls"`
	TotalHookCPUMs       float64           `json:"totalHookCpuMs"`
	AvgHookDurationMs    float64           `json:"avgHookDurationMs"`
	MaxHookDurationMs    float64           `json:"maxHookDurationMs"`
	LastHook             string            `json:"lastHook"`
	LastHookDurationMs   int64             `json:"lastHookDurationMs"`
	LastHookAt           time.Time         `json:"lastHookAt"`
	FrameCount           int64             `json:"frameCount"`
	FrameCPUMs           float64           `json:"frameCpuMs"`
	LastFrameMs          float64           `json:"lastFrameMs"`
	EventCount           int64             `json:"eventCount"`
	EventCPUMs           float64           `json:"eventCpuMs"`
	DeclaredHooks        []string          `json:"declaredHooks"`
}

type HostRuntimeSnapshot struct {
	CapturedAt             time.Time            `json:"capturedAt"`
	TotalPlugins           int                  `json:"totalPlugins"`
	EnabledPlugins         int                  `json:"enabledPlugins"`
	RunningPlugins         int                  `json:"runningPlugins"`
	StalePlugins           int                  `json:"stalePlugins"`
	TotalJSSessions        int                  `json:"totalJsSessions"`
	TotalWasmSessions      int                  `json:"totalWasmSessions"`
	TotalInFlightHooks     int                  `json:"totalInFlightHooks"`
	TotalWasmLinear        uint64               `json:"totalWasmLinear"`
	TotalJSAllocated       int64                `json:"totalJsAllocated"`
	TotalJSLive            int64                `json:"totalJsLive"`
	TotalJSMemoryLimitHits int64                `json:"totalJsMemoryLimitHits"`
	TotalCachedWasm        int                  `json:"totalCachedWasm"`
	TotalCachedWasmSize    int64                `json:"totalCachedWasmSize"`
	TotalCachedJS          int                  `json:"totalCachedJs"`
	TotalCachedJSSize      int64                `json:"totalCachedJsSize"`
	TotalSQLiteDBs         int                  `json:"totalSqliteDbs"`
	TotalHookCalls         int64                `json:"totalHookCalls"`
	TotalHookCPUMs         float64              `json:"totalHookCpuMs"`
	TotalFrameCPUMs        float64              `json:"totalFrameCpuMs"`
	Plugins                []PluginRuntimeStats `json:"plugins"`
	RecentSpans            []ExecutionSpan      `json:"recentSpans"`
}

type StopPluginResult struct {
	ClosedJSSessions   int
	ClosedWasmSessions int
	EvictedWasmModules int
	EvictedJSModules   int
	ClosedSQLiteDBs    int
}

type trackedSession struct {
	id        string
	pluginID  string
	entry     string
	startedAt time.Time
}

type pluginHookStats struct {
	inFlight       int
	totalCalls     int64
	failedCalls    int64
	totalNs        int64
	maxNs          int64
	lastHook       string
	lastDurationMs int64
	lastAt         time.Time
}

type runtimeMonitor struct {
	mu           sync.Mutex
	nextID       atomic.Uint64
	nextSpanID   atomic.Uint64
	jsSessions   map[*NativeSession]trackedSession
	wasmSessions map[*WasmNativeSession]trackedSession
	hooks        map[string]*pluginHookStats
	spans        []ExecutionSpan
}

func newRuntimeMonitor() *runtimeMonitor {
	return &runtimeMonitor{
		jsSessions:   make(map[*NativeSession]trackedSession),
		wasmSessions: make(map[*WasmNativeSession]trackedSession),
		hooks:        make(map[string]*pluginHookStats),
		spans:        make([]ExecutionSpan, 0, maxExecutionSpans),
	}
}

func (m *runtimeMonitor) registerJS(s *NativeSession, pluginID, entry string) {
	if m == nil || s == nil {
		return
	}
	id := fmt.Sprintf("js-%d", m.nextID.Add(1))
	m.mu.Lock()
	m.jsSessions[s] = trackedSession{
		id:        id,
		pluginID:  pluginID,
		entry:     entry,
		startedAt: time.Now(),
	}
	m.mu.Unlock()
}

func (m *runtimeMonitor) unregisterJS(s *NativeSession) {
	if m == nil || s == nil {
		return
	}
	m.mu.Lock()
	delete(m.jsSessions, s)
	m.mu.Unlock()
}

func (m *runtimeMonitor) registerWasm(s *WasmNativeSession, pluginID, entry string) {
	if m == nil || s == nil {
		return
	}
	id := fmt.Sprintf("wasm-%d", m.nextID.Add(1))
	m.mu.Lock()
	m.wasmSessions[s] = trackedSession{
		id:        id,
		pluginID:  pluginID,
		entry:     entry,
		startedAt: time.Now(),
	}
	m.mu.Unlock()
}

func (m *runtimeMonitor) unregisterWasm(s *WasmNativeSession) {
	if m == nil || s == nil {
		return
	}
	m.mu.Lock()
	delete(m.wasmSessions, s)
	m.mu.Unlock()
}

func (m *runtimeMonitor) recordSpan(span ExecutionSpan) {
	if m == nil {
		return
	}
	if span.ID == 0 {
		span.ID = m.nextSpanID.Add(1)
	}
	if span.Lane == "" {
		span.Lane = span.PluginID
	}
	if span.StartedAt.IsZero() {
		span.StartedAt = time.Now()
	}
	m.mu.Lock()
	if len(m.spans) >= maxExecutionSpans {
		copy(m.spans, m.spans[1:])
		m.spans[len(m.spans)-1] = span
	} else {
		m.spans = append(m.spans, span)
	}
	m.mu.Unlock()
}

func (m *runtimeMonitor) beginHook(pluginID, hook string) func() {
	return m.beginHookDetail(pluginID, hook, "hook", "")
}

func (m *runtimeMonitor) beginHookDetail(pluginID, hook, kind, detail string) func() {
	if m == nil || pluginID == "" {
		return func() {}
	}
	started := time.Now()
	m.mu.Lock()
	st := m.hooks[pluginID]
	if st == nil {
		st = &pluginHookStats{}
		m.hooks[pluginID] = st
	}
	st.inFlight++
	st.totalCalls++
	st.lastHook = hook
	st.lastAt = started
	m.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			elapsed := time.Since(started)
			durMs := elapsed.Milliseconds()
			durFloat := float64(elapsed.Microseconds()) / 1000.0
			ns := elapsed.Nanoseconds()
			m.mu.Lock()
			if cur := m.hooks[pluginID]; cur != nil {
				if cur.inFlight > 0 {
					cur.inFlight--
				}
				cur.totalNs += ns
				if ns > cur.maxNs {
					cur.maxNs = ns
				}
				cur.lastHook = hook
				cur.lastDurationMs = durMs
				cur.lastAt = time.Now()
			}
			m.mu.Unlock()
			m.recordSpan(ExecutionSpan{
				PluginID:   pluginID,
				Lane:       pluginID,
				Kind:       kind,
				Label:      hook,
				Detail:     detail,
				StartedAt:  started,
				DurationMs: durFloat,
			})
		})
	}
}

func (m *runtimeMonitor) recordHookFailure(pluginID, hook, detail string, started time.Time) {
	if m == nil || pluginID == "" {
		return
	}
	elapsed := time.Since(started)
	m.mu.Lock()
	if cur := m.hooks[pluginID]; cur != nil {
		cur.failedCalls++
	}
	m.mu.Unlock()
	m.recordSpan(ExecutionSpan{
		PluginID:   pluginID,
		Lane:       pluginID,
		Kind:       "error",
		Label:      hook,
		Detail:     detail,
		StartedAt:  started,
		DurationMs: float64(elapsed.Microseconds()) / 1000.0,
		Failed:     true,
	})
}

func (m *runtimeMonitor) sessionsForPlugin(pluginID string) ([]*NativeSession, []*WasmNativeSession) {
	if m == nil {
		return nil, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var jsList []*NativeSession
	for s, info := range m.jsSessions {
		if info.pluginID == pluginID {
			jsList = append(jsList, s)
		}
	}
	var wasmList []*WasmNativeSession
	for s, info := range m.wasmSessions {
		if info.pluginID == pluginID {
			wasmList = append(wasmList, s)
		}
	}
	return jsList, wasmList
}

func (m *runtimeMonitor) findSession(pluginID, sessionID string) (*NativeSession, *WasmNativeSession) {
	if m == nil || sessionID == "" {
		return nil, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for s, info := range m.jsSessions {
		if info.id == sessionID && (pluginID == "" || info.pluginID == pluginID) {
			return s, nil
		}
	}
	for s, info := range m.wasmSessions {
		if info.id == sessionID && (pluginID == "" || info.pluginID == pluginID) {
			return nil, s
		}
	}
	return nil, nil
}

func pluginRuntimeLabel(m Manifest) string {
	if strings.EqualFold(strings.TrimSpace(m.Runtime), "wasm") ||
		strings.HasSuffix(strings.ToLower(strings.TrimSpace(m.Main)), ".wasm") ||
		strings.HasSuffix(strings.ToLower(strings.TrimSpace(m.Preview.NativeEntry)), ".wasm") {
		return "wasm"
	}
	if strings.TrimSpace(m.Main) != "" || strings.TrimSpace(m.Preview.NativeEntry) != "" {
		return "js"
	}
	if strings.TrimSpace(m.Preview.Entry) != "" || len(m.UI.Windows) > 0 || len(m.UI.Pages) > 0 {
		return "ui"
	}
	if strings.TrimSpace(m.Native) != "" {
		return "native"
	}
	return "declarative"
}

func (h *Host) StopPluginSessions(id string) StopPluginResult {
	var res StopPluginResult
	if h == nil || strings.TrimSpace(id) == "" {
		return res
	}
	jsList, wasmList := h.monitor.sessionsForPlugin(id)
	for _, s := range jsList {
		s.Close()
		res.ClosedJSSessions++
	}
	for _, s := range wasmList {
		s.Close()
		res.ClosedWasmSessions++
	}
	h.monitor.recordSpan(ExecutionSpan{
		PluginID:   id,
		Lane:       id,
		Kind:       "waiting",
		Label:      "stop",
		Detail:     fmt.Sprintf("js=%d wasm=%d cache=kept", res.ClosedJSSessions, res.ClosedWasmSessions),
		StartedAt:  time.Now(),
		DurationMs: 1,
	})
	return res
}

func (h *Host) StopSession(pluginID, sessionID string) bool {
	if h == nil || strings.TrimSpace(sessionID) == "" {
		return false
	}
	jsSess, wasmSess := h.monitor.findSession(pluginID, sessionID)
	if jsSess != nil {
		jsSess.Close()
		return true
	}
	if wasmSess != nil {
		wasmSess.Close()
		return true
	}
	return false
}

func (h *Host) StopPlugin(id string) StopPluginResult {
	var res StopPluginResult
	if h == nil || strings.TrimSpace(id) == "" {
		return res
	}
	var dir string
	if p, ok := h.Get(id); ok {
		dir = p.Dir
	}

	jsList, wasmList := h.monitor.sessionsForPlugin(id)
	for _, s := range jsList {
		s.Close()
		res.ClosedJSSessions++
	}
	for _, s := range wasmList {
		s.Close()
		res.ClosedWasmSessions++
	}

	if dir != "" && h.wasmPool != nil {
		res.EvictedWasmModules = h.wasmPool.evictDir(dir)
	}
	res.EvictedJSModules = h.evictJSModulesForPlugin(id, dir)
	if h.sqlitePool != nil {
		res.ClosedSQLiteDBs = h.sqlitePool.closePlugin(id)
	}
	return res
}

func (h *Host) PurgeDisabled() StopPluginResult {
	var total StopPluginResult
	if h == nil {
		return total
	}
	disabledIDs := map[string]struct{}{}
	h.mu.RLock()
	for id, p := range h.plugins {
		if p != nil && !p.Enabled {
			disabledIDs[id] = struct{}{}
		}
	}
	h.mu.RUnlock()

	if h.monitor != nil {
		h.monitor.mu.Lock()
		for _, info := range h.monitor.jsSessions {
			if !h.IsEnabled(info.pluginID) {
				disabledIDs[info.pluginID] = struct{}{}
			}
		}
		for _, info := range h.monitor.wasmSessions {
			if !h.IsEnabled(info.pluginID) {
				disabledIDs[info.pluginID] = struct{}{}
			}
		}
		h.monitor.mu.Unlock()
	}

	for id := range disabledIDs {
		r := h.StopPlugin(id)
		total.ClosedJSSessions += r.ClosedJSSessions
		total.ClosedWasmSessions += r.ClosedWasmSessions
		total.EvictedWasmModules += r.EvictedWasmModules
		total.EvictedJSModules += r.EvictedJSModules
		total.ClosedSQLiteDBs += r.ClosedSQLiteDBs
	}
	return total
}

func (h *Host) evictJSModulesForPlugin(pluginID, dir string) int {
	if h == nil {
		return 0
	}
	prefix := pluginID + "|"
	h.modMu.Lock()
	defer h.modMu.Unlock()
	evicted := 0
	for k := range h.modules {
		_, filePath, hasSep := strings.Cut(k, "|")
		if (pluginID != "" && strings.HasPrefix(k, prefix)) || (hasSep && dir != "" && isPathWithinRoot(filePath, dir)) || (!hasSep && dir != "" && isPathWithinRoot(k, dir)) {
			delete(h.modules, k)
			evicted++
		}
	}
	return evicted
}

func (h *Host) jsModulesForPlugin(pluginID, dir string) (int, int64) {
	if h == nil {
		return 0, 0
	}
	prefix := pluginID + "|"
	h.modMu.Lock()
	defer h.modMu.Unlock()
	var count int
	var total int64
	for k, mod := range h.modules {
		_, filePath, hasSep := strings.Cut(k, "|")
		if (pluginID != "" && strings.HasPrefix(k, prefix)) || (hasSep && dir != "" && isPathWithinRoot(filePath, dir)) || (!hasSep && dir != "" && isPathWithinRoot(k, dir)) {
			count++
			total += mod.size
		}
	}
	return count, total
}

func (h *Host) RuntimeSnapshot() HostRuntimeSnapshot {
	snap := HostRuntimeSnapshot{
		CapturedAt: time.Now(),
	}
	if h == nil {
		return snap
	}

	plugins := h.Plugins()
	byID := make(map[string]*PluginRuntimeStats, len(plugins))
	order := make([]string, 0, len(plugins))

	for _, p := range plugins {
		if p == nil {
			continue
		}
		cachedWasmCount, cachedWasmBytes := 0, int64(0)
		if h.wasmPool != nil && p.Dir != "" {
			cachedWasmCount, cachedWasmBytes = h.wasmPool.snapshotForDir(p.Dir)
		}
		cachedJSCount, cachedJSBytes := h.jsModulesForPlugin(p.Manifest.ID, p.Dir)
		var openDBs []string
		if h.sqlitePool != nil {
			openDBs = h.sqlitePool.dbsForPlugin(p.Manifest.ID)
		}
		st := &PluginRuntimeStats{
			ID:                p.Manifest.ID,
			Name:              p.Manifest.Name,
			Version:           p.Manifest.Version,
			Kind:              p.Manifest.Kind,
			Runtime:           pluginRuntimeLabel(p.Manifest),
			Dir:               filepath.Clean(p.Dir),
			Enabled:           p.Enabled,
			Builtin:           p.Manifest.Builtin,
			CachedWasmModules: cachedWasmCount,
			CachedWasmBytes:   cachedWasmBytes,
			CachedJSModules:   cachedJSCount,
			CachedJSBytes:     cachedJSBytes,
			OpenSQLiteDBs:     openDBs,
			MCPToolCount:      len(p.Manifest.MCP.Tools),
			DeclaredHooks:     append([]string(nil), p.Manifest.Hooks...),
		}
		byID[st.ID] = st
		order = append(order, st.ID)
	}

	type jsSnapEntry struct {
		sess *NativeSession
		info trackedSession
	}
	type wasmSnapEntry struct {
		sess *WasmNativeSession
		info trackedSession
	}
	var jsEntries []jsSnapEntry
	var wasmEntries []wasmSnapEntry
	hookCopy := map[string]pluginHookStats{}
	var spansCopy []ExecutionSpan

	if h.monitor != nil {
		h.monitor.mu.Lock()
		for s, info := range h.monitor.jsSessions {
			jsEntries = append(jsEntries, jsSnapEntry{sess: s, info: info})
		}
		for s, info := range h.monitor.wasmSessions {
			wasmEntries = append(wasmEntries, wasmSnapEntry{sess: s, info: info})
		}
		for id, hs := range h.monitor.hooks {
			if hs != nil {
				hookCopy[id] = *hs
			}
		}
		spansCopy = make([]ExecutionSpan, len(h.monitor.spans))
		copy(spansCopy, h.monitor.spans)
		h.monitor.mu.Unlock()
	}

	ensureEntry := func(id string) *PluginRuntimeStats {
		if st, ok := byID[id]; ok {
			return st
		}
		st := &PluginRuntimeStats{
			ID:      id,
			Name:    id,
			Runtime: "unknown",
			Enabled: false,
		}
		byID[id] = st
		order = append(order, id)
		return st
	}

	for _, e := range jsEntries {
		st := ensureEntry(e.info.pluginID)
		jsStats := e.sess.StatsSnapshot()
		fCount, fCPUMs, fLastMs, eCount, eCPUMs := e.sess.CPUSnapshot()
		st.ActiveJSSessions++
		st.JSAllocatedBytes += jsStats.AllocatedBytes
		st.JSRequestBytes += jsStats.RequestAllocatedBytes
		st.JSLiveBytes += jsStats.LiveBytes
		st.JSObjects += jsStats.Objects
		st.JSStrings += jsStats.Strings
		st.JSShapes += jsStats.Shapes
		st.JSICEntries += jsStats.ICEntries
		st.JSMemoryLimitHits += jsStats.MemoryLimitHits
		st.JSPendingJobs += jsStats.PendingJobs
		st.JSRegisterStackBytes += jsStats.RegisterStackBytes
		st.FrameCount += fCount
		st.FrameCPUMs += fCPUMs
		if fLastMs > st.LastFrameMs {
			st.LastFrameMs = fLastMs
		}
		st.EventCount += eCount
		st.EventCPUMs += eCPUMs
		st.Sessions = append(st.Sessions, SessionSnapshot{
			ID:                e.info.id,
			Kind:              "js",
			Entry:             e.info.entry,
			StartedAt:         e.info.startedAt,
			JSAllocatedBytes:  jsStats.AllocatedBytes,
			JSRequestBytes:    jsStats.RequestAllocatedBytes,
			JSLiveBytes:       jsStats.LiveBytes,
			JSObjects:         jsStats.Objects,
			JSStrings:         jsStats.Strings,
			JSShapes:          jsStats.Shapes,
			JSICEntries:       jsStats.ICEntries,
			JSMemoryLimitHits: jsStats.MemoryLimitHits,
			JSInterrupts:      jsStats.Interrupts,
			JSPendingJobs:     jsStats.PendingJobs,
			RegisterStackByte: jsStats.RegisterStackBytes,
			FrameCount:        fCount,
			FrameCPUMs:        fCPUMs,
			LastFrameMs:       fLastMs,
			EventCount:        eCount,
			EventCPUMs:        eCPUMs,
		})
	}

	for _, e := range wasmEntries {
		st := ensureEntry(e.info.pluginID)
		memBytes := e.sess.MemoryBytes()
		pages := memBytes / 65536
		fCount, fCPUMs, fLastMs, eCount, eCPUMs := e.sess.CPUSnapshot()
		st.ActiveWasmSessions++
		st.WasmLinearBytes += memBytes
		st.WasmPages += pages
		st.FrameCount += fCount
		st.FrameCPUMs += fCPUMs
		if fLastMs > st.LastFrameMs {
			st.LastFrameMs = fLastMs
		}
		st.EventCount += eCount
		st.EventCPUMs += eCPUMs
		st.Sessions = append(st.Sessions, SessionSnapshot{
			ID:              e.info.id,
			Kind:            "wasm",
			Entry:           e.info.entry,
			StartedAt:       e.info.startedAt,
			WasmMemoryBytes: memBytes,
			WasmPages:       pages,
			FrameCount:      fCount,
			FrameCPUMs:      fCPUMs,
			LastFrameMs:     fLastMs,
			EventCount:      eCount,
			EventCPUMs:      eCPUMs,
		})
	}

	for id, hs := range hookCopy {
		if st, ok := byID[id]; ok {
			st.InFlightHooks = hs.inFlight
			st.TotalHookCalls = hs.totalCalls
			st.FailedHookCalls = hs.failedCalls
			st.TotalHookCPUMs = float64(hs.totalNs) / 1e6
			if hs.totalCalls > 0 {
				st.AvgHookDurationMs = st.TotalHookCPUMs / float64(hs.totalCalls)
			}
			st.MaxHookDurationMs = float64(hs.maxNs) / 1e6
			st.LastHook = hs.lastHook
			st.LastHookDurationMs = hs.lastDurationMs
			st.LastHookAt = hs.lastAt
		}
	}

	out := make([]PluginRuntimeStats, 0, len(order))
	for _, id := range order {
		st := byID[id]
		st.Running = st.ActiveJSSessions > 0 || st.ActiveWasmSessions > 0 || st.InFlightHooks > 0
		hasRuntimeResources := st.Running || st.CachedWasmModules > 0 || st.CachedJSModules > 0 || len(st.OpenSQLiteDBs) > 0
		st.Stale = !st.Enabled && hasRuntimeResources

		snap.TotalPlugins++
		if st.Enabled {
			snap.EnabledPlugins++
		}
		if st.Running {
			snap.RunningPlugins++
		}
		if st.Stale {
			snap.StalePlugins++
		}
		snap.TotalJSSessions += st.ActiveJSSessions
		snap.TotalWasmSessions += st.ActiveWasmSessions
		snap.TotalInFlightHooks += st.InFlightHooks
		snap.TotalWasmLinear += st.WasmLinearBytes
		snap.TotalJSAllocated += st.JSAllocatedBytes
		snap.TotalJSLive += st.JSLiveBytes
		snap.TotalJSMemoryLimitHits += st.JSMemoryLimitHits
		snap.TotalCachedWasm += st.CachedWasmModules
		snap.TotalCachedWasmSize += st.CachedWasmBytes
		snap.TotalCachedJS += st.CachedJSModules
		snap.TotalCachedJSSize += st.CachedJSBytes
		snap.TotalSQLiteDBs += len(st.OpenSQLiteDBs)
		snap.TotalHookCalls += st.TotalHookCalls
		snap.TotalHookCPUMs += st.TotalHookCPUMs
		snap.TotalFrameCPUMs += st.FrameCPUMs

		sort.Slice(st.Sessions, func(i, j int) bool {
			return st.Sessions[i].StartedAt.Before(st.Sessions[j].StartedAt)
		})
		out = append(out, *st)
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Stale != out[j].Stale {
			return out[i].Stale
		}
		if out[i].Running != out[j].Running {
			return out[i].Running
		}
		if out[i].Enabled != out[j].Enabled {
			return out[i].Enabled
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	snap.Plugins = out
	snap.RecentSpans = spansCopy
	return snap
}
