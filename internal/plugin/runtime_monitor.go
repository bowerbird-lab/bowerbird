package plugin

import (
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type SessionSnapshot struct {
	Kind              string
	Entry             string
	StartedAt         time.Time
	WasmMemoryBytes   uint64
	JSAllocatedBytes  int64
	JSLiveBytes       int64
	JSObjects         int64
	JSPendingJobs     int
	RegisterStackByte int64
}

type PluginRuntimeStats struct {
	ID                   string
	Name                 string
	Version              string
	Kind                 string
	Runtime              string
	Dir                  string
	Enabled              bool
	Builtin              bool
	Running              bool
	Stale                bool
	ActiveJSSessions     int
	ActiveWasmSessions   int
	Sessions             []SessionSnapshot
	WasmLinearBytes      uint64
	JSAllocatedBytes     int64
	JSLiveBytes          int64
	JSObjects            int64
	CachedWasmModules    int
	CachedWasmBytes      int64
	CachedJSModules      int
	CachedJSBytes        int64
	OpenSQLiteDBs        []string
	MCPToolCount         int
	InFlightHooks        int
	TotalHookCalls       int64
	LastHook             string
	LastHookDurationMs   int64
	LastHookAt           time.Time
	DeclaredHooks        []string
}

type HostRuntimeSnapshot struct {
	CapturedAt          time.Time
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
	Plugins             []PluginRuntimeStats
}

type StopPluginResult struct {
	ClosedJSSessions   int
	ClosedWasmSessions int
	EvictedWasmModules int
	EvictedJSModules   int
	ClosedSQLiteDBs    int
}

type trackedSession struct {
	pluginID  string
	entry     string
	startedAt time.Time
}

type pluginHookStats struct {
	inFlight       int
	totalCalls     int64
	lastHook       string
	lastDurationMs int64
	lastAt         time.Time
}

type runtimeMonitor struct {
	mu           sync.Mutex
	jsSessions   map[*NativeSession]trackedSession
	wasmSessions map[*WasmNativeSession]trackedSession
	hooks        map[string]*pluginHookStats
}

func newRuntimeMonitor() *runtimeMonitor {
	return &runtimeMonitor{
		jsSessions:   make(map[*NativeSession]trackedSession),
		wasmSessions: make(map[*WasmNativeSession]trackedSession),
		hooks:        make(map[string]*pluginHookStats),
	}
}

func (m *runtimeMonitor) registerJS(s *NativeSession, pluginID, entry string) {
	if m == nil || s == nil {
		return
	}
	m.mu.Lock()
	m.jsSessions[s] = trackedSession{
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
	m.mu.Lock()
	m.wasmSessions[s] = trackedSession{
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

func (m *runtimeMonitor) beginHook(pluginID, hook string) func() {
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
			dur := time.Since(started).Milliseconds()
			m.mu.Lock()
			if cur := m.hooks[pluginID]; cur != nil {
				if cur.inFlight > 0 {
					cur.inFlight--
				}
				cur.lastHook = hook
				cur.lastDurationMs = dur
				cur.lastAt = time.Now()
			}
			m.mu.Unlock()
		})
	}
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
		st.ActiveJSSessions++
		st.JSAllocatedBytes += jsStats.AllocatedBytes
		st.JSLiveBytes += jsStats.LiveBytes
		st.JSObjects += jsStats.Objects
		st.Sessions = append(st.Sessions, SessionSnapshot{
			Kind:              "js",
			Entry:             e.info.entry,
			StartedAt:         e.info.startedAt,
			JSAllocatedBytes:  jsStats.AllocatedBytes,
			JSLiveBytes:       jsStats.LiveBytes,
			JSObjects:         jsStats.Objects,
			JSPendingJobs:     jsStats.PendingJobs,
			RegisterStackByte: jsStats.RegisterStackBytes,
		})
	}

	for _, e := range wasmEntries {
		st := ensureEntry(e.info.pluginID)
		memBytes := e.sess.MemoryBytes()
		st.ActiveWasmSessions++
		st.WasmLinearBytes += memBytes
		st.Sessions = append(st.Sessions, SessionSnapshot{
			Kind:            "wasm",
			Entry:           e.info.entry,
			StartedAt:       e.info.startedAt,
			WasmMemoryBytes: memBytes,
		})
	}

	for id, hs := range hookCopy {
		if st, ok := byID[id]; ok {
			st.InFlightHooks = hs.inFlight
			st.TotalHookCalls = hs.totalCalls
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
		snap.TotalCachedWasm += st.CachedWasmModules
		snap.TotalCachedWasmSize += st.CachedWasmBytes
		snap.TotalCachedJS += st.CachedJSModules
		snap.TotalSQLiteDBs += len(st.OpenSQLiteDBs)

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
	return snap
}
