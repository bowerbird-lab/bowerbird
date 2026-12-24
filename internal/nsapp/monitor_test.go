package nsapp

import (
	"strings"
	"sync"
	"testing"
	"time"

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

func TestRuntimeMonitorLogsPreviewTimingLevels(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	core.ClearLogsBuffer()

	m := newRuntimeMonitor()
	m.RecordCanvasSnapshot(nil, gallery.CanvasMonitorSnapshot{
		Event:         "frame_sample",
		Mode:          gallery.ModeFreeform,
		Scope:         "all",
		VisibleNodes:  200,
		AtlasPending:  12,
		AtlasInFlight: 4,
		AtlasUploads:  88,
	})
	m.LogPreviewTiming(nil, "open", 12*time.Millisecond, "id=a idx=0/40000")
	m.LogPreviewTiming(nil, "first_frame", 85*time.Millisecond, "mountMs=12.00")

	var sawFast, sawSlow bool
	for _, entry := range core.GetLogsSnapshot() {
		if entry.Category != "monitor" {
			continue
		}
		if entry.Message == "Preview open" && entry.Level == "perf" && entry.DurationMs == 12 && strings.Contains(entry.Detail, "atlasUploads=88") {
			sawFast = true
		}
		if entry.Message == "Preview first_frame" && entry.Level == "warn" && entry.DurationMs == 85 && strings.Contains(entry.Detail, "mode=freeform") {
			sawSlow = true
		}
	}
	if !sawFast || !sawSlow {
		t.Fatalf("expected fast perf and slow warn preview logs: fast=%v slow=%v", sawFast, sawSlow)
	}
}

func TestGalleryItemByIndexOrIDSkipsPageCacheAndPreviewIgnoresPageTick(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)
	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(800, 600))
	app.Settle()

	items := []core.Item{
		{ID: "i-1", Name: "One", Extension: "jpg", MimeType: "image/jpeg", HasThumbnail: true},
		{ID: "i-2", Name: "Two", Extension: "png", MimeType: "image/png", HasThumbnail: true},
	}
	app.Post(func() {
		ws.setItemsResult(items, len(items), 0)
	})
	app.Settle()

	beforeTick := ws.pageTick.Get()
	got := ws.GalleryItemByIndexOrID(1, "i-2")
	if got.ID != "i-2" {
		t.Fatalf("expected i-2, got %+v", got)
	}
	if ws.pageTick.Get() != beforeTick {
		t.Fatalf("expected GalleryItemByIndexOrID not to bump pageTick")
	}

	core.ClearLogsBuffer()
	app.Post(func() {
		ws.OpenPreview("i-1")
	})
	app.Settle()
	stageLogs := func() int {
		n := 0
		for _, e := range core.GetLogsSnapshot() {
			if e.Category == "monitor" && e.Message == "Preview stage_render" {
				n++
			}
		}
		return n
	}
	beforeStages := stageLogs()
	app.Post(func() {
		ws.pageTick.Set(ws.pageTick.Get() + 1)
	})
	app.Settle()
	if afterStages := stageLogs(); afterStages != beforeStages {
		t.Fatalf("expected Preview stage_render not to re-run on pageTick: before=%d after=%d", beforeStages, afterStages)
	}
}
