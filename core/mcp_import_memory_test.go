package core

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"bowerbird/pkg/mcpserver"
)

func makeRealisticJPEGBytes(t *testing.T, w, h, seed int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		off := y * img.Stride
		for x := 0; x < w; x++ {
			img.Pix[off+0] = uint8((x + seed*13) & 0xff)
			img.Pix[off+1] = uint8((y + seed*29) & 0xff)
			img.Pix[off+2] = uint8((x ^ y ^ seed) & 0xff)
			img.Pix[off+3] = 255
			off += 4
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func TestMCPConcurrentImportMemoryAndResourceBounds(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", filepath.Join(tmp, "userdata"))
	t.Setenv("BOWERBIRD_API_PORT", "0")

	mgr := NewLibraryManager()
	t.Cleanup(func() {
		if mgr.assetServer != nil {
			_ = mgr.assetServer.Stop()
		}
		if mgr.mobileServer != nil {
			_ = mgr.mobileServer.Stop()
		}
		_ = mgr.CloseLibrary()
	})

	host := &mcpRecordingHost{}
	svc := NewService(mgr)
	AttachManager(svc, mgr)
	AttachHost(svc, host)

	if _, err := svc.CreateLibrary(tmp, "StressLib"); err != nil {
		t.Fatalf("create library: %v", err)
	}
	folder, err := svc.CreateFolder("Batch", "")
	if err != nil {
		t.Fatalf("create folder: %v", err)
	}

	n := 24
	imgW, imgH := 3000, 3000
	if testing.Short() {
		n = 12
		imgW, imgH = 1200, 1200
	}

	srcDir := t.TempDir()
	paths := make([]string, n)
	b64s := make([]string, n)
	rawURLData := make([][]byte, n)
	for i := 0; i < n; i++ {
		data := makeRealisticJPEGBytes(t, imgW, imgH, i+1)
		switch i % 3 {
		case 0:
			p := filepath.Join(srcDir, fmt.Sprintf("img_%02d.jpg", i))
			if err := os.WriteFile(p, data, 0o644); err != nil {
				t.Fatal(err)
			}
			paths[i] = p
		case 1:
			b64s[i] = base64.StdEncoding.EncodeToString(data)
		default:
			rawURLData[i] = data
		}
	}

	imgSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var idx int
		if _, err := fmt.Sscanf(strings.TrimPrefix(r.URL.Path, "/img_"), "%d.jpg", &idx); err != nil || idx < 0 || idx >= n || len(rawURLData[idx]) == 0 {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(rawURLData[idx])
	}))
	defer imgSrv.Close()

	runtime.GC()
	debug.FreeOSMemory()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	var peakHeap atomic.Uint64
	doneMonitor := make(chan struct{})
	go func() {
		ticker := time.NewTicker(5 * time.Millisecond)
		defer ticker.Stop()
		var ms runtime.MemStats
		for {
			select {
			case <-doneMonitor:
				return
			case <-ticker.C:
				runtime.ReadMemStats(&ms)
				for {
					cur := peakHeap.Load()
					if ms.HeapInuse <= cur || peakHeap.CompareAndSwap(cur, ms.HeapInuse) {
						break
					}
				}
			}
		}
	}()

	backend := newMCPBackend(mgr)
	var wg sync.WaitGroup
	errCh := make(chan error, n)
	start := time.Now()
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			params := mcpserver.ImportItemParams{
				Name:      fmt.Sprintf("Image %d", idx),
				Tags:      []string{"ai", "batch"},
				FolderIDs: []string{folder.ID},
			}
			switch idx % 3 {
			case 0:
				params.FilePath = paths[idx]
			case 1:
				params.Filename = fmt.Sprintf("gen_%02d.jpg", idx)
				params.Base64 = b64s[idx]
			default:
				params.URL = fmt.Sprintf("%s/img_%02d.jpg", imgSrv.URL, idx)
			}
			res, err := backend.ImportItems(context.Background(), mcpserver.BatchImportParams{
				Items: []mcpserver.ImportItemParams{params},
			})
			if err != nil {
				errCh <- err
			} else if res.Failed > 0 {
				errCh <- fmt.Errorf("import failed: %+v", res.Results)
			}
		}(i)
	}
	wg.Wait()
	elapsed := time.Since(start)
	close(doneMonitor)
	close(errCh)

	for err := range errCh {
		t.Fatalf("import failed: %v", err)
	}

	var afterRun runtime.MemStats
	runtime.ReadMemStats(&afterRun)
	dbStats := mgr.db.Stats()

	runtime.GC()
	debug.FreeOSMemory()
	var afterGC runtime.MemStats
	runtime.ReadMemStats(&afterGC)

	mgr.itemLocksMu.Lock()
	lockEntries := len(mgr.itemLocks)
	mgr.itemLocksMu.Unlock()

	t.Logf("Imported %d x %dx%d images in %v", n, imgW, imgH, elapsed)
	t.Logf("Before HeapInuse=%.1fMB | Peak HeapInuse=%.1fMB | AfterRun HeapInuse=%.1fMB | AfterGC HeapInuse=%.1fMB | TotalAlloc=%.1fMB | Sys=%.1fMB",
		float64(before.HeapInuse)/(1<<20),
		float64(peakHeap.Load())/(1<<20),
		float64(afterRun.HeapInuse)/(1<<20),
		float64(afterGC.HeapInuse)/(1<<20),
		float64(afterRun.TotalAlloc-before.TotalAlloc)/(1<<20),
		float64(afterRun.Sys)/(1<<20),
	)
	t.Logf("SQLite MaxOpenConnections=%d OpenConnections=%d | LeakedItemLocks=%d",
		dbStats.MaxOpenConnections, dbStats.OpenConnections, lockEntries)

	if lockEntries != 0 {
		t.Fatalf("itemLocks leaked %d entries after imports completed", lockEntries)
	}
	if dbStats.MaxOpenConnections != 4 {
		t.Fatalf("expected bounded SQLite MaxOpenConnections=4, got %d", dbStats.MaxOpenConnections)
	}
	if !testing.Short() {
		peakDeltaMB := float64(peakHeap.Load()-before.HeapInuse) / (1 << 20)
		if peakDeltaMB > 320 {
			t.Fatalf("peak heap delta too high: %.1fMB (want <= 320MB)", peakDeltaMB)
		}
	}
}

func TestMCPNotifyMutationDeduplicatesSharedHost(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", filepath.Join(tmp, "userdata"))
	t.Setenv("BOWERBIRD_API_PORT", "0")

	mgr := NewLibraryManager()
	t.Cleanup(func() {
		if mgr.assetServer != nil {
			_ = mgr.assetServer.Stop()
		}
		if mgr.mobileServer != nil {
			_ = mgr.mobileServer.Stop()
		}
		_ = mgr.CloseLibrary()
	})
	host := &mcpRecordingHost{}
	mgr.SetHost(host)

	child := mgr.newChildManager()
	backend := newMCPBackend(mgr)
	backend.notifyMutation(child, "items-updated")

	host.mu.Lock()
	count := 0
	for _, ev := range host.events {
		if ev == "items-updated" {
			count++
		}
	}
	host.mu.Unlock()
	if count != 1 {
		t.Fatalf("expected 1 items-updated event on shared host, got %d", count)
	}
}

func TestLibraryPoolAcquireDeduplicatesConcurrentOpens(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", filepath.Join(tmp, "userdata"))
	t.Setenv("BOWERBIRD_API_PORT", "0")

	root := NewLibraryManager()
	t.Cleanup(func() {
		if root.assetServer != nil {
			_ = root.assetServer.Stop()
		}
		if root.mobileServer != nil {
			_ = root.mobileServer.Stop()
		}
		_ = root.CloseLibrary()
	})

	info, err := root.CreateLibrary(tmp, "PoolDedupe")
	if err != nil {
		t.Fatalf("create library: %v", err)
	}
	libPath := info.Path
	if err := root.CloseLibrary(); err != nil {
		t.Fatalf("close library: %v", err)
	}

	const workers = 16
	acquired := make([]*LibraryManager, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			acquired[idx], errs[idx] = root.Pool().Acquire(libPath)
		}(i)
	}
	close(start)
	wg.Wait()

	var first *LibraryManager
	for i := 0; i < workers; i++ {
		if errs[i] != nil {
			t.Fatalf("Acquire[%d] failed: %v", i, errs[i])
		}
		if acquired[i] == nil {
			t.Fatalf("Acquire[%d] returned nil manager", i)
		}
		if first == nil {
			first = acquired[i]
		} else if acquired[i] != first {
			t.Fatalf("Acquire[%d] returned distinct manager instance", i)
		}
	}
	for i := 0; i < workers; i++ {
		root.Pool().Release(acquired[i])
	}
}

type boundedConcurrencyEmbedder struct {
	cur    atomic.Int32
	peak   atomic.Int32
	called atomic.Int32
}

func (e *boundedConcurrencyEmbedder) ModelID() string { return "test-bounded" }
func (e *boundedConcurrencyEmbedder) Dim() int        { return 4 }
func (e *boundedConcurrencyEmbedder) Close() error    { return nil }
func (e *boundedConcurrencyEmbedder) EncodeText(string) ([]float32, error) {
	return []float32{1, 0, 0, 0}, nil
}
func (e *boundedConcurrencyEmbedder) EncodeImage(image.Image) ([]float32, error) {
	return []float32{1, 0, 0, 0}, nil
}
func (e *boundedConcurrencyEmbedder) EncodeImageFile(string) ([]float32, error) {
	n := e.cur.Add(1)
	for {
		p := e.peak.Load()
		if n <= p || e.peak.CompareAndSwap(p, n) {
			break
		}
	}
	time.Sleep(15 * time.Millisecond)
	e.cur.Add(-1)
	e.called.Add(1)
	return []float32{1, 0, 0, 0}, nil
}
func (e *boundedConcurrencyEmbedder) EncodeComposed(image.Image, string) ([]float32, error) {
	return []float32{1, 0, 0, 0}, nil
}
func (e *boundedConcurrencyEmbedder) EncodeComposedFile(string, string) ([]float32, error) {
	return []float32{1, 0, 0, 0}, nil
}

func TestAISearchEnqueueItemsBoundsConcurrency(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", filepath.Join(tmp, "userdata"))
	t.Setenv("BOWERBIRD_API_PORT", "0")

	mgr := NewLibraryManager()
	t.Cleanup(func() {
		if mgr.assetServer != nil {
			_ = mgr.assetServer.Stop()
		}
		if mgr.mobileServer != nil {
			_ = mgr.mobileServer.Stop()
		}
		_ = mgr.CloseLibrary()
	})
	if _, err := mgr.CreateLibrary(tmp, "AIBoundLib"); err != nil {
		t.Fatalf("create library: %v", err)
	}

	embedder := &boundedConcurrencyEmbedder{}
	mgr.aiSearch.SetInitialIndexConcurrency(2)
	mgr.aiSearch.SetModelForTest(embedder)

	const total = 16
	items := make([]Item, total)
	for i := 0; i < total; i++ {
		data := makeRealisticJPEGBytes(t, 64, 64, i+10)
		it, err := mgr.ImportFromBytesWithOptions(fmt.Sprintf("ai_%02d.jpg", i), data, ImportItemOptions{})
		if err != nil {
			t.Fatalf("import item %d: %v", i, err)
		}
		items[i] = *it
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if int(embedder.called.Load()) >= total {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	if got := int(embedder.called.Load()); got != total {
		t.Fatalf("expected %d encoded items, got %d", total, got)
	}
	if peak := embedder.peak.Load(); peak > 2 {
		t.Fatalf("AI EnqueueItems exceeded configured concurrency 2: peak=%d", peak)
	}
}
