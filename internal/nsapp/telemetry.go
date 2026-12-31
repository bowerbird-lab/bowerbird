package nsapp

import (
	"encoding/json"
	"fmt"
	"math"
	"runtime"
	"runtime/metrics"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"bowerbird/internal/plugin"
	"bowerbird/pkg/gallery"
)

const (
	maxTelemetrySamples = 180
	maxHostSpans        = 160
)

type MemorySegment struct {
	ID       string  `json:"id"`
	LabelKey string  `json:"labelKey"`
	Fallback string  `json:"fallback"`
	Category string  `json:"category"`
	Bytes    uint64  `json:"bytes"`
	ColorHex uint32  `json:"colorHex"`
	Objects  int64   `json:"objects,omitempty"`
	Detail   string  `json:"detail,omitempty"`
	Percent  float64 `json:"percent"`
}

type AppMemoryBreakdown struct {
	HeapAllocBytes    uint64          `json:"heapAllocBytes"`
	HeapLiveBytes     uint64          `json:"heapLiveBytes"`
	HeapInuseBytes    uint64          `json:"heapInuseBytes"`
	HeapIdleBytes     uint64          `json:"heapIdleBytes"`
	HeapReleasedBytes uint64          `json:"heapReleasedBytes"`
	HeapObjects       uint64          `json:"heapObjects"`
	StackInuseBytes   uint64          `json:"stackInuseBytes"`
	OSStackBytes      uint64          `json:"osStackBytes"`
	MSpanInuseBytes   uint64          `json:"mspanInuseBytes"`
	MCacheInuseBytes  uint64          `json:"mcacheInuseBytes"`
	BuckHashSysBytes  uint64          `json:"buckHashSysBytes"`
	GCSysBytes        uint64          `json:"gcSysBytes"`
	OtherSysBytes     uint64          `json:"otherSysBytes"`
	MetaOtherBytes    uint64          `json:"metaOtherBytes"`
	SysBytes          uint64          `json:"sysBytes"`
	TotalAllocBytes   uint64          `json:"totalAllocBytes"`
	RSSBytes          uint64          `json:"rssBytes"`
	HWMBytes          uint64          `json:"hwmBytes"`
	NativeBytes       uint64          `json:"nativeBytes"`
	MemoryLimitBytes  uint64          `json:"memoryLimitBytes"`
	NumGC             uint32          `json:"numGC"`
	PauseTotalMs      float64         `json:"pauseTotalMs"`
	LastPauseMs       float64         `json:"lastPauseMs"`
	GCCPUFraction     float64         `json:"gcCpuFraction"`
	CPUPercent        float64         `json:"cpuPercent"`
	NumGoroutine      int             `json:"numGoroutine"`
	NumCPU            int             `json:"numCpu"`
	WorkspaceItems    int             `json:"workspaceItems"`
	ThumbCacheCount   int             `json:"thumbCacheCount"`
	CanvasPosCount    int             `json:"canvasPosCount"`
	Canvas            gallery.CanvasMonitorSnapshot `json:"canvas"`
	Segments          []MemorySegment `json:"segments"`
	CapacityBytes     uint64          `json:"capacityBytes"`
	UsedBytes         uint64          `json:"usedBytes"`
}

type TelemetrySample struct {
	At             time.Time        `json:"at"`
	HeapAllocBytes uint64           `json:"heapAllocBytes"`
	HeapInuseBytes uint64           `json:"heapInuseBytes"`
	RSSBytes       uint64           `json:"rssBytes"`
	SysBytes       uint64           `json:"sysBytes"`
	AtlasBytes     uint64           `json:"atlasBytes"`
	PluginJSBytes  uint64           `json:"pluginJsBytes"`
	PluginWasm     uint64           `json:"pluginWasmBytes"`
	PluginGPUBytes uint64           `json:"pluginGpuBytes"`
	CPUPercent     float64          `json:"cpuPercent"`
	NumGoroutine   int              `json:"numGoroutine"`
	NumGC          uint32           `json:"numGC"`
	PluginTotals   map[string]int64 `json:"pluginTotals,omitempty"`
}

type pluginMemTrack struct {
	firstBytes int64
	firstAt    time.Time
	peakBytes  int64
	lastBytes  int64
	lastAt     time.Time
	grewCount  int
	samples    int
}

type TelemetryRecorder struct {
	mu         sync.Mutex
	recording  bool
	startedAt  time.Time
	nextSpanID atomic.Uint64
	samples    []TelemetrySample
	spans      []plugin.ExecutionSpan
	pluginMem  map[string]*pluginMemTrack
	lastNumGC  uint32
	peakHeap   uint64
	peakRSS    uint64
}

func newTelemetryRecorder() *TelemetryRecorder {
	return &TelemetryRecorder{
		recording: true,
		startedAt: time.Now(),
		samples:   make([]TelemetrySample, 0, maxTelemetrySamples),
		spans:     make([]plugin.ExecutionSpan, 0, maxHostSpans),
		pluginMem: make(map[string]*pluginMemTrack),
	}
}

func (r *TelemetryRecorder) IsRecording() bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	v := r.recording
	r.mu.Unlock()
	return v
}

func (r *TelemetryRecorder) SetRecording(on bool) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.recording = on
	r.mu.Unlock()
}

func (r *TelemetryRecorder) Clear() {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.samples = r.samples[:0]
	r.spans = r.spans[:0]
	clear(r.pluginMem)
	r.startedAt = time.Now()
	r.peakHeap = 0
	r.peakRSS = 0
	r.mu.Unlock()
}

func (r *TelemetryRecorder) RecordSpan(span plugin.ExecutionSpan) {
	if r == nil {
		return
	}
	if span.ID == 0 {
		span.ID = 1_000_000 + r.nextSpanID.Add(1)
	}
	if span.Lane == "" {
		if span.PluginID != "" {
			span.Lane = span.PluginID
		} else {
			span.Lane = "app"
		}
	}
	if span.StartedAt.IsZero() {
		span.StartedAt = time.Now()
	}
	r.mu.Lock()
	if len(r.spans) >= maxHostSpans {
		copy(r.spans, r.spans[1:])
		r.spans[len(r.spans)-1] = span
	} else {
		r.spans = append(r.spans, span)
	}
	r.mu.Unlock()
}

func (r *TelemetryRecorder) RecordSnapshot(snap *PluginMonitorSnapshot) {
	if r == nil || snap == nil {
		return
	}
	now := snap.CapturedAt
	if now.IsZero() {
		now = time.Now()
	}
	r.mu.Lock()
	if snap.HeapAllocBytes > r.peakHeap {
		r.peakHeap = snap.HeapAllocBytes
	}
	if snap.App.RSSBytes > r.peakRSS {
		r.peakRSS = snap.App.RSSBytes
	}
	prevGC := r.lastNumGC
	r.lastNumGC = snap.NumGC
	recording := r.recording
	if recording {
		totals := make(map[string]int64, len(snap.Plugins))
		for _, p := range snap.Plugins {
			total := p.TotalTrackedBytes()
			if total > 0 || p.Running {
				totals[p.ID] = total
			}
			tr := r.pluginMem[p.ID]
			if tr == nil {
				tr = &pluginMemTrack{
					firstBytes: total,
					firstAt:    now,
					peakBytes:  total,
					lastBytes:  total,
					lastAt:     now,
					samples:    1,
				}
				r.pluginMem[p.ID] = tr
			} else {
				if total > tr.peakBytes {
					tr.peakBytes = total
				}
				if total > tr.lastBytes+4096 {
					tr.grewCount++
				} else if total < tr.lastBytes {
					tr.grewCount = 0
				}
				tr.lastBytes = total
				tr.lastAt = now
				tr.samples++
			}
		}
		sample := TelemetrySample{
			At:             now,
			HeapAllocBytes: snap.HeapAllocBytes,
			HeapInuseBytes: snap.HeapInuseBytes,
			RSSBytes:       snap.App.RSSBytes,
			SysBytes:       snap.SysBytes,
			AtlasBytes:     safeUint64(snap.App.Canvas.AtlasTextureBytes) + safeUint64(snap.App.Canvas.AtlasUploadBytes),
			PluginJSBytes:  safeUint64(snap.TotalJSAllocated),
			PluginWasm:     snap.TotalWasmLinear,
			PluginGPUBytes: safeUint64(snap.TotalGPUVRAMBytes),
			CPUPercent:     snap.App.CPUPercent,
			NumGoroutine:   snap.NumGoroutine,
			NumGC:          snap.NumGC,
			PluginTotals:   totals,
		}
		if len(r.samples) >= maxTelemetrySamples {
			copy(r.samples, r.samples[1:])
			r.samples[len(r.samples)-1] = sample
		} else {
			r.samples = append(r.samples, sample)
		}
	}
	r.mu.Unlock()

	if prevGC > 0 && snap.NumGC > prevGC {
		r.RecordSpan(plugin.ExecutionSpan{
			PluginID:   "",
			Lane:       "app",
			Kind:       "waiting",
			Label:      fmt.Sprintf("GC ×%d", snap.NumGC-prevGC),
			Detail:     fmt.Sprintf("pause=%.2fms heap=%s", snap.App.LastPauseMs, formatMonitorBytes(snap.HeapAllocBytes)),
			StartedAt:  now,
			DurationMs: math.Max(snap.App.LastPauseMs, 0.5),
			MemBytes:   int64(snap.HeapAllocBytes),
		})
	}
}

func (r *TelemetryRecorder) EnrichSnapshot(snap *PluginMonitorSnapshot, pluginSpans []plugin.ExecutionSpan) {
	if r == nil || snap == nil {
		return
	}
	r.mu.Lock()
	snap.Recording = r.recording
	snap.RecordedSamples = len(r.samples)
	snap.PeakHeapBytes = r.peakHeap
	snap.PeakRSSBytes = r.peakRSS
	snap.History = make([]TelemetrySample, len(r.samples))
	copy(snap.History, r.samples)
	hostSpans := make([]plugin.ExecutionSpan, len(r.spans))
	copy(hostSpans, r.spans)
	for i := range snap.Plugins {
		p := &snap.Plugins[i]
		cur := p.TotalTrackedBytes()
		if tr := r.pluginMem[p.ID]; tr != nil {
			p.PeakMemBytes = max(tr.peakBytes, cur)
			p.DeltaMemBytes = cur - tr.firstBytes
			elapsedMin := tr.lastAt.Sub(tr.firstAt).Minutes()
			if elapsedMin > 0.1 {
				p.TrendBytesPerMin = float64(cur-tr.firstBytes) / elapsedMin
			}
			p.ConsecutiveGrowth = tr.grewCount
		} else {
			p.PeakMemBytes = cur
		}
		p.LeakSuspect, p.LeakReason = evaluateLeakSuspect(p)
		if p.LeakSuspect {
			snap.LeakSuspectCount++
		}
	}
	r.mu.Unlock()

	merged := make([]plugin.ExecutionSpan, 0, len(hostSpans)+len(pluginSpans))
	merged = append(merged, hostSpans...)
	merged = append(merged, pluginSpans...)
	sort.SliceStable(merged, func(i, j int) bool {
		return merged[i].StartedAt.Before(merged[j].StartedAt)
	})
	if len(merged) > 120 {
		merged = merged[len(merged)-120:]
	}
	snap.TimelineSpans = merged
}

func evaluateLeakSuspect(p *PluginMonitorEntry) (bool, string) {
	if p == nil {
		return false, ""
	}
	if p.Stale {
		return true, "disabled with active runtime/cache"
	}
	if p.JSMemoryLimitHits > 0 {
		return true, fmt.Sprintf("JS memory limit hit ×%d", p.JSMemoryLimitHits)
	}
	if p.ConsecutiveGrowth >= 5 && p.DeltaMemBytes >= 4<<20 {
		return true, fmt.Sprintf("growing +%s (%d ticks)", formatSignedMonitorBytes(p.DeltaMemBytes), p.ConsecutiveGrowth)
	}
	if p.GPU.TotalVRAMBytes >= 256<<20 {
		return true, fmt.Sprintf("high GPU VRAM (%s)", formatSignedMonitorBytes(p.GPU.TotalVRAMBytes))
	}
	if p.WasmLinearBytes >= 128<<20 {
		return true, fmt.Sprintf("high Wasm mem (%s)", formatMonitorBytes(p.WasmLinearBytes))
	}
	if p.JSAllocatedBytes >= 128<<20 {
		return true, fmt.Sprintf("high JS alloc (%s)", formatSignedMonitorBytes(p.JSAllocatedBytes))
	}
	return false, ""
}

func safeUint64(v int64) uint64 {
	if v <= 0 {
		return 0
	}
	return uint64(v)
}

func (h *Host) ensureTelemetry() *TelemetryRecorder {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	if h.telemetry == nil {
		h.telemetry = newTelemetryRecorder()
	}
	t := h.telemetry
	h.mu.Unlock()
	return t
}

func (h *Host) registerGPUBridge(b *pluginGPUBridge) {
	if h == nil || b == nil {
		return
	}
	h.gpuBridgesMu.Lock()
	if h.gpuBridges == nil {
		h.gpuBridges = make(map[*pluginGPUBridge]struct{})
	}
	h.gpuBridges[b] = struct{}{}
	h.gpuBridgesMu.Unlock()
}

func (h *Host) unregisterGPUBridge(b *pluginGPUBridge) {
	if h == nil || b == nil {
		return
	}
	h.gpuBridgesMu.Lock()
	delete(h.gpuBridges, b)
	h.gpuBridgesMu.Unlock()
}

func (h *Host) pluginGPUSnapshots() map[string]PluginGPUSnapshot {
	out := map[string]PluginGPUSnapshot{}
	if h == nil {
		return out
	}
	h.gpuBridgesMu.RLock()
	bridges := make([]*pluginGPUBridge, 0, len(h.gpuBridges))
	for b := range h.gpuBridges {
		bridges = append(bridges, b)
	}
	h.gpuBridgesMu.RUnlock()

	for _, b := range bridges {
		pid, gs := b.gpuSnapshot()
		if pid == "" {
			continue
		}
		cur := out[pid]
		cur.ActiveBridges += gs.ActiveBridges
		cur.Shaders += gs.Shaders
		cur.Buffers += gs.Buffers
		cur.BufferBytes += gs.BufferBytes
		cur.Textures += gs.Textures
		cur.TextureBytes += gs.TextureBytes
		cur.ItemTexCached += gs.ItemTexCached
		cur.Scene3DTexCount += gs.Scene3DTexCount
		cur.Scene3DTexBytes += gs.Scene3DTexBytes
		cur.CapsuleBytes += gs.CapsuleBytes
		cur.Samplers += gs.Samplers
		cur.Pipelines += gs.Pipelines
		cur.BindGroups += gs.BindGroups
		cur.Frames += gs.Frames
		cur.TotalFrameMs += gs.TotalFrameMs
		if gs.LastFrameMs > cur.LastFrameMs {
			cur.LastFrameMs = gs.LastFrameMs
		}
		cur.DrawCalls += gs.DrawCalls
		cur.TotalVRAMBytes += gs.TotalVRAMBytes
		if cur.Frames > 0 {
			cur.AvgFrameMs = cur.TotalFrameMs / float64(cur.Frames)
		}
		out[pid] = cur
	}
	return out
}

func (h *Host) recordTelemetrySpan(span plugin.ExecutionSpan) {
	if t := h.ensureTelemetry(); t != nil {
		t.RecordSpan(span)
	}
}

func (h *Host) collectAppMemory(ms *runtime.MemStats, pluginJS, pluginWasm, pluginGPU uint64) AppMemoryBreakdown {
	rss, hwm := readProcessMemory()
	cpuPct := readProcessCPUPercent()
	var lastPauseMs float64
	if ms.NumGC > 0 {
		idx := (ms.NumGC + 255) % 256
		lastPauseMs = float64(ms.PauseNs[idx]) / 1e6
	}

	samples := []metrics.Sample{
		{Name: "/gc/heap/live:bytes"},
		{Name: "/memory/classes/os-stacks:bytes"},
		{Name: "/memory/classes/metadata/other:bytes"},
	}
	metrics.Read(samples)
	var liveHeap, osStacks, metaOther uint64
	if samples[0].Value.Kind() == metrics.KindUint64 {
		liveHeap = samples[0].Value.Uint64()
	}
	if samples[1].Value.Kind() == metrics.KindUint64 {
		osStacks = samples[1].Value.Uint64()
	}
	if samples[2].Value.Kind() == metrics.KindUint64 {
		metaOther = samples[2].Value.Uint64()
	}

	var limitBytes uint64
	var canvasSnap gallery.CanvasMonitorSnapshot
	var itemsCount, thumbCacheCount, canvasPosCount int
	if h != nil {
		rawLimit := h.lastMemLimit.Load()
		if rawLimit > 0 && rawLimit < math.MaxInt64 {
			limitBytes = uint64(rawLimit)
		}
		h.mu.RLock()
		ws := h.mainWS
		h.mu.RUnlock()
		if ws != nil {
			itemsCount, thumbCacheCount, canvasPosCount, _, _, _ = ws.monitorWorkspaceCounts()
			if ws.monitor != nil {
				ws.monitor.mu.Lock()
				canvasSnap = ws.monitor.latestCanvas
				ws.monitor.mu.Unlock()
			}
		}
	}

	heapIdleActive := uint64(0)
	if ms.HeapIdle > ms.HeapReleased {
		heapIdleActive = ms.HeapIdle - ms.HeapReleased
	}
	atlasBytes := safeUint64(canvasSnap.AtlasTextureBytes) + safeUint64(canvasSnap.AtlasUploadBytes)
	stackBytes := ms.StackInuse + osStacks
	metaBytes := ms.MSpanInuse + ms.MCacheInuse + ms.BuckHashSys + metaOther
	gcSys := ms.GCSys
	otherSys := ms.OtherSys
	coreHeap := ms.HeapAlloc
	if pluginJS > coreHeap {
		coreHeap = ms.HeapAlloc
	}

	appCore := coreHeap
	if pluginWasm < appCore {
		appCore -= pluginWasm
	} else {
		appCore = 0
	}
	goRuntimeAccounted := ms.HeapInuse + stackBytes + metaBytes + gcSys + otherSys
	accountedWithGPU := goRuntimeAccounted + atlasBytes + pluginGPU
	var nativeBytes uint64
	if rss > accountedWithGPU {
		nativeBytes = rss - accountedWithGPU
	}
	used := ms.HeapAlloc + stackBytes + metaBytes + gcSys + otherSys + atlasBytes + pluginGPU + nativeBytes
	capBytes := limitBytes
	if capBytes == 0 {
		capBytes = max(rss, ms.Sys+atlasBytes+pluginGPU, used)
		if capBytes == 0 {
			capBytes = 256 << 20
		}
		capBytes = roundUpCapacity(capBytes)
	} else if used > capBytes {
		capBytes = roundUpCapacity(used)
	}
	freeBytes := uint64(0)
	if capBytes > used {
		freeBytes = capBytes - used
	}

	segs := []MemorySegment{
		{ID: "heap_live", LabelKey: "pluginMonitor.segments.heapLive", Fallback: "Go Heap Live", Category: "go", Bytes: appCore, ColorHex: 0x9B8AFF, Objects: int64(ms.HeapObjects), Detail: fmt.Sprintf("%d objs", ms.HeapObjects)},
		{ID: "wasm_linear", LabelKey: "pluginMonitor.segments.wasmLinear", Fallback: "Wasm Linear", Category: "plugin", Bytes: pluginWasm, ColorHex: 0x2DD4BF},
		{ID: "plugin_js", LabelKey: "pluginMonitor.segments.pluginJS", Fallback: "Plugin JS Alloc", Category: "plugin", Bytes: pluginJS, ColorHex: 0x4D8EFF},
		{ID: "plugin_gpu", LabelKey: "pluginMonitor.segments.pluginGPU", Fallback: "Plugin GPU VRAM", Category: "gpu", Bytes: pluginGPU, ColorHex: 0xF472B6},
		{ID: "canvas_atlas", LabelKey: "pluginMonitor.segments.canvasAtlas", Fallback: "Canvas Atlas", Category: "gpu", Bytes: atlasBytes, ColorHex: 0xF59E0B, Detail: fmt.Sprintf("hi %d/%d lo %d/%d", canvasSnap.AtlasHiUsed, canvasSnap.AtlasHiCap, canvasSnap.AtlasLoUsed, canvasSnap.AtlasLoCap)},
		{ID: "native_rss", LabelKey: "pluginMonitor.segments.native", Fallback: "Native & Graphics", Category: "os", Bytes: nativeBytes, ColorHex: 0xFB7185},
		{ID: "stacks", LabelKey: "pluginMonitor.segments.stacks", Fallback: "Go Stacks", Category: "go", Bytes: stackBytes, ColorHex: 0x60A5FA, Detail: fmt.Sprintf("%d goroutines", runtime.NumGoroutine())},
		{ID: "metadata", LabelKey: "pluginMonitor.segments.metadata", Fallback: "Metadata", Category: "go", Bytes: metaBytes, ColorHex: 0x818CF8},
		{ID: "gc_sys", LabelKey: "pluginMonitor.segments.gcSys", Fallback: "GC Runtime", Category: "go", Bytes: gcSys, ColorHex: 0x38BDF8, Detail: fmt.Sprintf("%d cycles", ms.NumGC)},
		{ID: "other_sys", LabelKey: "pluginMonitor.segments.otherSys", Fallback: "Other Sys", Category: "go", Bytes: otherSys, ColorHex: 0xA78BFA},
		{ID: "heap_idle", LabelKey: "pluginMonitor.segments.heapIdle", Fallback: "Heap Idle", Category: "go", Bytes: heapIdleActive, ColorHex: 0x64748B},
		{ID: "heap_released", LabelKey: "pluginMonitor.segments.heapReleased", Fallback: "OS Released", Category: "os", Bytes: ms.HeapReleased, ColorHex: 0x475569},
		{ID: "free", LabelKey: "pluginMonitor.segments.free", Fallback: "Headroom", Category: "free", Bytes: freeBytes, ColorHex: 0x2A2D36},
	}

	denom := float64(capBytes)
	if denom <= 0 {
		denom = 1
	}
	for i := range segs {
		segs[i].Percent = float64(segs[i].Bytes) / denom * 100
	}

	return AppMemoryBreakdown{
		HeapAllocBytes:    ms.HeapAlloc,
		HeapLiveBytes:     liveHeap,
		HeapInuseBytes:    ms.HeapInuse,
		HeapIdleBytes:     ms.HeapIdle,
		HeapReleasedBytes: ms.HeapReleased,
		HeapObjects:       ms.HeapObjects,
		StackInuseBytes:   ms.StackInuse,
		OSStackBytes:      osStacks,
		MSpanInuseBytes:   ms.MSpanInuse,
		MCacheInuseBytes:  ms.MCacheInuse,
		BuckHashSysBytes:  ms.BuckHashSys,
		GCSysBytes:        ms.GCSys,
		OtherSysBytes:     ms.OtherSys,
		MetaOtherBytes:    metaOther,
		SysBytes:          ms.Sys,
		TotalAllocBytes:   ms.TotalAlloc,
		RSSBytes:          rss,
		HWMBytes:          hwm,
		NativeBytes:       nativeBytes,
		MemoryLimitBytes:  limitBytes,
		NumGC:             ms.NumGC,
		PauseTotalMs:      float64(ms.PauseTotalNs) / 1e6,
		LastPauseMs:       lastPauseMs,
		GCCPUFraction:     ms.GCCPUFraction,
		CPUPercent:        cpuPct,
		NumGoroutine:      runtime.NumGoroutine(),
		NumCPU:            runtime.NumCPU(),
		WorkspaceItems:    itemsCount,
		ThumbCacheCount:   thumbCacheCount,
		CanvasPosCount:    canvasPosCount,
		Canvas:            canvasSnap,
		Segments:          segs,
		CapacityBytes:     capBytes,
		UsedBytes:         used,
	}
}

func roundUpCapacity(b uint64) uint64 {
	const unit = 64 << 20
	if b <= unit {
		return unit
	}
	return ((b + unit - 1) / unit) * unit
}

func (p *PluginMonitorEntry) TotalTrackedBytes() int64 {
	var total int64
	if p.WasmLinearBytes > 0 {
		total += int64(p.WasmLinearBytes)
	}
	if p.JSAllocatedBytes > 0 {
		total += p.JSAllocatedBytes
	}
	total += p.CachedWasmBytes + p.CachedJSBytes + p.GPU.TotalVRAMBytes
	return total
}

func (p *PluginMonitorEntry) TotalCPUMs() float64 {
	return p.TotalHookCPUMs + p.FrameCPUMs + p.EventCPUMs
}

func (snap PluginMonitorSnapshot) ExportJSON() string {
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return fmt.Sprintf(`{"error": %q}`, err.Error())
	}
	return string(data)
}

func (snap PluginMonitorSnapshot) ExportPreviewJSON() string {
	compact := snap
	if len(compact.History) > 12 {
		compact.History = compact.History[len(compact.History)-12:]
	}
	if len(compact.TimelineSpans) > 24 {
		compact.TimelineSpans = compact.TimelineSpans[len(compact.TimelineSpans)-24:]
	}
	data, err := json.MarshalIndent(compact, "", "  ")
	if err != nil {
		return fmt.Sprintf(`{"error": %q}`, err.Error())
	}
	return string(data)
}

func (p PluginMonitorEntry) ExportJSON() string {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return fmt.Sprintf(`{"error": %q}`, err.Error())
	}
	return string(data)
}

func formatCompactDuration(ms float64) string {
	if ms < 0 {
		ms = 0
	}
	if ms >= 1000 {
		return fmt.Sprintf("%.2fs", ms/1000.0)
	}
	if ms >= 10 {
		return fmt.Sprintf("%.0fms", ms)
	}
	if ms >= 1 {
		return fmt.Sprintf("%.1fms", ms)
	}
	return fmt.Sprintf("%.2fms", ms)
}

func shortenPluginLabel(id, name string) string {
	if strings.TrimSpace(name) != "" {
		return name
	}
	if i := strings.LastIndexByte(id, '.'); i >= 0 && i+1 < len(id) {
		return id[i+1:]
	}
	return id
}
