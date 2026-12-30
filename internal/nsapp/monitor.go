package nsapp

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"time"

	"bowerbird/core"
	"bowerbird/internal/plugin"
	"bowerbird/pkg/gallery"
)

type RuntimeMonitor struct {
	mu            sync.Mutex
	latestCanvas  gallery.CanvasMonitorSnapshot
	hasCanvas     bool
	lastAnomalyAt time.Time
	lastFailCount uint64
	peakHeapBytes uint64
	previewOpenAt time.Time
}

func newRuntimeMonitor() *RuntimeMonitor {
	return &RuntimeMonitor{}
}

func (m *RuntimeMonitor) RecordCanvasSnapshot(ws *Workspace, snap gallery.CanvasMonitorSnapshot) {
	if m == nil {
		return
	}
	now := time.Now()
	var logLevel, logMsg string
	var ms runtime.MemStats
	m.mu.Lock()
	m.latestCanvas = snap
	m.hasCanvas = true
	switch snap.Event {
	case "gpu_ready", "gpu_unmount", "gpu_device_lost", "layout_switch":
		logLevel = "info"
		logMsg = "Canvas " + snap.Event
	case "blank_anomaly":
		if now.Sub(m.lastAnomalyAt) >= 5*time.Second {
			m.lastAnomalyAt = now
			m.lastFailCount = snap.AtlasDecodeFails
			logLevel = "warn"
			logMsg = "Canvas display anomaly"
		}
	default:
		if snap.AtlasStopped || snap.AtlasDecodeFails > m.lastFailCount {
			if now.Sub(m.lastAnomalyAt) >= 5*time.Second {
				m.lastAnomalyAt = now
				m.lastFailCount = snap.AtlasDecodeFails
				logLevel = "warn"
				logMsg = "Canvas display anomaly"
			}
		}
	}
	m.mu.Unlock()
	if logLevel == "" {
		return
	}
	runtime.ReadMemStats(&ms)
	peak := m.recordPeakHeap(ms.HeapAlloc)
	detail := formatMonitorDetail(ws, snap, &ms, peak)
	core.RecordLog(logLevel, "monitor", logMsg, detail, 0)
	if ws != nil && ws.host != nil {
		kind := "gpu"
		failed := false
		if logLevel == "warn" || snap.Event == "gpu_device_lost" || snap.Event == "blank_anomaly" {
			kind = "error"
			failed = true
		}
		ws.host.recordTelemetrySpan(plugin.ExecutionSpan{
			Lane:       "app",
			Kind:       kind,
			Label:      "canvas:" + snap.Event,
			Detail:     fmt.Sprintf("vis=%d atlas=%.1fMB blank=%d", snap.VisibleNodes, float64(snap.AtlasUploadBytes)/(1024*1024), snap.BlankTexCards),
			StartedAt:  now,
			DurationMs: 2,
			MemBytes:   int64(ms.HeapAlloc),
			Failed:     failed,
		})
	}
}

func (m *RuntimeMonitor) LogPeriodicSnapshot(ws *Workspace) {
	if m == nil {
		return
	}
	if ws != nil && ws.host != nil {
		ws.host.refreshMemoryLimit()
		ws.host.MaybeRunIdleMemoryReclaim()
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	peak := m.recordPeakHeap(ms.HeapAlloc)

	m.mu.Lock()
	snap := m.latestCanvas
	hasCanvas := m.hasCanvas
	m.mu.Unlock()

	level := "perf"
	if (hasCanvas && snap.GPUReady && snap.VisibleNodes > 0 && (snap.AtlasStopped || snap.BlankTexCards > 0)) || ms.HeapAlloc >= 512<<20 {
		level = "warn"
	}
	detail := formatMonitorDetail(ws, snap, &ms, peak)
	core.RecordLog(level, "monitor", "Display & memory snapshot", detail, 0)
	if ws != nil && ws.host != nil {
		if t := ws.host.ensureTelemetry(); t != nil && t.IsRecording() {
			ws.host.RecordPluginMonitorSample()
		}
	}
}

func (m *RuntimeMonitor) MarkPreviewOpenStart() time.Time {
	now := time.Now()
	if m == nil {
		return now
	}
	m.mu.Lock()
	m.previewOpenAt = now
	m.mu.Unlock()
	return now
}

func (m *RuntimeMonitor) SincePreviewOpen() time.Duration {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	start := m.previewOpenAt
	m.mu.Unlock()
	if start.IsZero() {
		return 0
	}
	return time.Since(start)
}

func (m *RuntimeMonitor) LogPreviewTiming(ws *Workspace, phase string, elapsed time.Duration, extra string) {
	if m == nil {
		return
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	_ = m.recordPeakHeap(ms.HeapAlloc)

	m.mu.Lock()
	snap := m.latestCanvas
	m.mu.Unlock()

	level := "perf"
	if elapsed >= 50*time.Millisecond {
		level = "warn"
	}
	const mb = 1024.0 * 1024.0
	base := fmt.Sprintf(
		"mode=%s scope=%s vis=%d atlasPending=%d atlasInFlight=%d atlasUploads=%d heap=%.1fMB",
		snap.Mode,
		snap.Scope,
		snap.VisibleNodes,
		snap.AtlasPending,
		snap.AtlasInFlight,
		snap.AtlasUploads,
		float64(ms.HeapAlloc)/mb,
	)
	detail := base
	if extra != "" {
		detail = extra + " " + base
	}
	core.RecordLog(level, "monitor", "Preview "+phase, detail, elapsed.Milliseconds())
	if ws != nil && ws.host != nil {
		kind := "cpu"
		if level == "warn" {
			kind = "error"
		}
		ws.host.recordTelemetrySpan(plugin.ExecutionSpan{
			Lane:       "app",
			Kind:       kind,
			Label:      "preview:" + phase,
			Detail:     detail,
			StartedAt:  time.Now().Add(-elapsed),
			DurationMs: float64(elapsed.Microseconds()) / 1000.0,
			MemBytes:   int64(ms.HeapAlloc),
		})
	}
}

func (m *RuntimeMonitor) recordPeakHeap(cur uint64) uint64 {
	m.mu.Lock()
	if cur > m.peakHeapBytes {
		m.peakHeapBytes = cur
	}
	peak := m.peakHeapBytes
	m.mu.Unlock()
	return peak
}

func (m *RuntimeMonitor) Start(ctx context.Context, ws *Workspace, interval time.Duration) {
	if m == nil {
		return
	}
	if interval <= 0 {
		interval = 15 * time.Second
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.LogPeriodicSnapshot(ws)
			}
		}
	}()
}

func formatMonitorDetail(ws *Workspace, snap gallery.CanvasMonitorSnapshot, ms *runtime.MemStats, peakHeap uint64) string {
	var itemsCount, thumbCacheCount, canvasPosCount int
	if ws != nil {
		itemsCount, thumbCacheCount, canvasPosCount, _, _, _ = ws.monitorWorkspaceCounts()
	}
	const mb = 1024.0 * 1024.0
	return fmt.Sprintf(
		"mode=%s scope=%s gpuReady=%t nodes=%d vis=%d rendered=%d ready=%d loading=%d blank=%d missingPath=%d atlas[stopped=%t gen=%d hi=%d/%d lo=%d/%d pending=%d inflight=%d uploads=%d(%.1fMB) failed=%d decoded=%d decodeFails=%d evict=%d] mem[heap=%.1fMB peakHeap=%.1fMB inuse=%.1fMB sys=%.1fMB gc=%d goroutines=%d] ws[items=%d thumbCache=%d canvasPos=%d]",
		snap.Mode,
		snap.Scope,
		snap.GPUReady,
		snap.TotalNodes,
		snap.VisibleNodes,
		snap.RenderedCards,
		snap.ReadyTexCards,
		snap.LoadingTexCards,
		snap.BlankTexCards,
		snap.MissingPathCards,
		snap.AtlasStopped,
		snap.AtlasGen,
		snap.AtlasHiUsed,
		snap.AtlasHiCap,
		snap.AtlasLoUsed,
		snap.AtlasLoCap,
		snap.AtlasPending,
		snap.AtlasInFlight,
		snap.AtlasUploads,
		float64(snap.AtlasUploadBytes)/mb,
		snap.AtlasFailed,
		snap.AtlasDecoded,
		snap.AtlasDecodeFails,
		snap.AtlasEvictions,
		float64(ms.HeapAlloc)/mb,
		float64(peakHeap)/mb,
		float64(ms.HeapInuse)/mb,
		float64(ms.Sys)/mb,
		ms.NumGC,
		runtime.NumGoroutine(),
		itemsCount,
		thumbCacheCount,
		canvasPosCount,
	)
}
