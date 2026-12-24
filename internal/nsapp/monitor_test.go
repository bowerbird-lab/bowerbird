package nsapp

import (
	"strings"
	"sync"
	"testing"

	"bowerbird/core"
	"bowerbird/pkg/gallery"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestRuntimeMonitorLogsLifecycleAnomalyAndPeriodicSnapshot(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	core.ClearLogsBuffer()

	m := newRuntimeMonitor()
	m.RecordCanvasSnapshot(nil, gallery.CanvasMonitorSnapshot{
		Event:        "gpu_ready",
		Mode:         gallery.ModeFreeform,
		Scope:        "all",
		GPUReady:     true,
		TotalNodes:   48,
		VisibleNodes: 16,
		AtlasHiCap:   256,
		AtlasLoCap:   4096,
	})
	m.RecordCanvasSnapshot(nil, gallery.CanvasMonitorSnapshot{
		Event:         "blank_anomaly",
		Mode:          gallery.ModeFreeform,
		Scope:         "folder:empty",
		GPUReady:      true,
		TotalNodes:    48,
		VisibleNodes:  16,
		BlankTexCards: 16,
		AtlasStopped:  true,
		AtlasHiCap:    256,
		AtlasLoCap:    4096,
	})
	m.LogPeriodicSnapshot(nil)

	logs := core.GetLogsSnapshot()
	var sawInfo, sawWarn, sawPeriodic bool
	for _, entry := range logs {
		if entry.Category != "monitor" {
			continue
		}
		if entry.Level == "info" && strings.Contains(entry.Message, "gpu_ready") {
			sawInfo = true
		}
		if entry.Level == "warn" && strings.Contains(entry.Message, "anomaly") && strings.Contains(entry.Detail, "stopped=true") {
			sawWarn = true
		}
		if entry.Message == "Display & memory snapshot" && strings.Contains(entry.Detail, "mem[heap=") && strings.Contains(entry.Detail, "atlas[") {
			sawPeriodic = true
		}
	}
	if !sawInfo || !sawWarn || !sawPeriodic {
		t.Fatalf("missing monitor logs: info=%v warn=%v periodic=%v entries=%+v", sawInfo, sawWarn, sawPeriodic, logs)
	}
}

func TestRuntimeMonitorPeriodicSnapshotSafeOffUIThread(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)
	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(800, 600))
	app.Settle()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		ws.monitor.LogPeriodicSnapshot(ws)
	}()
	wg.Wait()
}
