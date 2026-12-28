package applogic

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"bowerbird/core"
	"bowerbird/internal/plugin"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

const (
	thumbnailWorkers     = 2
	thumbnailMaxAttempts = 2
)

type thumbTask struct {
	item    core.Item
	force   bool
	gen     uint64
	viewGen uint64
	rank    int
	seq     uint64
}

type ThumbBackfillConfig struct {
	Service      *core.Service
	PluginHost   *plugin.Host
	ExtractVideo func(path string, w, h int) (image.Image, int, int, error)
	Post         func(fn func())
	OnUpdated    func(updated *core.Item)
}

type ThumbBackfillQueue struct {
	cfg            ThumbBackfillConfig
	mu             sync.Mutex
	gen            uint64
	paused         bool
	viewGen        uint64
	hasViewport    bool
	visibleRank    map[string]int
	seq            uint64
	queue          []thumbTask
	queued         map[string]bool
	inFlight       map[string]bool
	inFlightCancel map[string]context.CancelFunc
	inFlightForce  map[string]bool
	attempts       map[string]int
	failed         map[string]bool
	force          map[string]bool
	active         int
}

func NewThumbBackfillQueue(cfg ThumbBackfillConfig) *ThumbBackfillQueue {
	return &ThumbBackfillQueue{
		cfg:            cfg,
		queued:         make(map[string]bool),
		inFlight:       make(map[string]bool),
		inFlightCancel: make(map[string]context.CancelFunc),
		inFlightForce:  make(map[string]bool),
		attempts:       make(map[string]int),
		failed:         make(map[string]bool),
		force:          make(map[string]bool),
	}
}

func (q *ThumbBackfillQueue) Reset() {
	if q == nil {
		return
	}
	for id, cancel := range q.inFlightCancel {
		if cancel != nil {
			cancel()
		}
		delete(q.inFlightCancel, id)
	}
	q.mu.Lock()
	q.gen++
	q.paused = false
	q.viewGen++
	q.hasViewport = false
	q.visibleRank = nil
	q.mu.Unlock()
	q.seq = 0
	q.queue = nil
	q.queued = make(map[string]bool)
	q.inFlight = make(map[string]bool)
	q.inFlightCancel = make(map[string]context.CancelFunc)
	q.inFlightForce = make(map[string]bool)
	q.attempts = make(map[string]int)
	q.failed = make(map[string]bool)
	q.force = make(map[string]bool)
	q.active = 0
}

func (q *ThumbBackfillQueue) IsPaused() bool {
	if q == nil {
		return false
	}
	q.mu.Lock()
	paused := q.paused
	q.mu.Unlock()
	return paused
}

func (q *ThumbBackfillQueue) SetScrollPaused(paused bool) {
	if q == nil {
		return
	}
	q.mu.Lock()
	q.paused = paused
	if paused {
		q.viewGen++
	}
	q.mu.Unlock()
	if !paused {
		q.drain()
		return
	}
	for id, cancel := range q.inFlightCancel {
		if q.inFlightForce[id] {
			continue
		}
		if cancel != nil {
			cancel()
		}
	}
	w := 0
	for _, task := range q.queue {
		if task.force {
			q.queue[w] = task
			w++
			continue
		}
		delete(q.queued, task.item.ID)
	}
	clear(q.queue[w:])
	q.queue = q.queue[:w]
}

func (q *ThumbBackfillQueue) SubmitViewport(visibleItems []core.Item) {
	if q == nil {
		return
	}
	rank := make(map[string]int, len(visibleItems))
	for i, item := range visibleItems {
		if item.ID != "" {
			if _, exists := rank[item.ID]; !exists {
				rank[item.ID] = i
			}
		}
	}
	q.mu.Lock()
	q.paused = false
	q.hasViewport = true
	q.visibleRank = rank
	q.viewGen++
	curViewGen := q.viewGen
	q.mu.Unlock()

	for id, cancel := range q.inFlightCancel {
		if q.inFlightForce[id] {
			continue
		}
		if _, ok := rank[id]; !ok {
			if cancel != nil {
				cancel()
			}
		}
	}

	w := 0
	for _, task := range q.queue {
		if task.force {
			q.queue[w] = task
			w++
			continue
		}
		r, ok := rank[task.item.ID]
		if !ok {
			delete(q.queued, task.item.ID)
			continue
		}
		task.rank = r
		task.viewGen = curViewGen
		q.queue[w] = task
		w++
	}
	clear(q.queue[w:])
	q.queue = q.queue[:w]

	const maxViewportQueue = 256
	for i, item := range visibleItems {
		if i >= maxViewportQueue {
			break
		}
		if (item.HasThumbnail && item.DominantColor != "") || item.InTrash {
			continue
		}
		q.enqueueWithCap(item, false, i, curViewGen, maxViewportQueue)
	}

	q.sortQueue()
	q.drain()
}

func (q *ThumbBackfillQueue) sortQueue() {
	if len(q.queue) <= 1 {
		return
	}
	slices.SortFunc(q.queue, func(a, b thumbTask) int {
		if a.force != b.force {
			if a.force {
				return -1
			}
			return 1
		}
		if a.rank != b.rank {
			return cmp.Compare(a.rank, b.rank)
		}
		return cmp.Compare(a.seq, b.seq)
	})
}

func (q *ThumbBackfillQueue) isTaskWanted(gen uint64, id string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if gen != q.gen || q.paused {
		return false
	}
	if q.hasViewport {
		_, ok := q.visibleRank[id]
		return ok
	}
	return true
}

func (q *ThumbBackfillQueue) isTaskPaused() bool {
	q.mu.Lock()
	p := q.paused
	q.mu.Unlock()
	return p
}

func (q *ThumbBackfillQueue) currentGen() uint64 {
	q.mu.Lock()
	g := q.gen
	q.mu.Unlock()
	return g
}

func (q *ThumbBackfillQueue) currentViewGen() uint64 {
	q.mu.Lock()
	g := q.viewGen
	q.mu.Unlock()
	return g
}

func MediaCategory(item core.Item) string {
	mime := strings.ToLower(item.MimeType)
	switch {
	case strings.HasPrefix(mime, "image/"):
		return "image"
	case strings.HasPrefix(mime, "video/"):
		return "video"
	case strings.HasPrefix(mime, "audio/"):
		return "audio"
	}
	ext := strings.ToLower(strings.TrimPrefix(item.Extension, "."))
	switch ext {
	case "png", "jpg", "jpeg", "webp", "gif", "bmp", "svg", "tiff", "tif", "heic", "avif":
		return "image"
	case "mp4", "mov", "webm", "mkv", "m4v", "avi":
		return "video"
	case "mp3", "wav", "m4a", "aac", "flac", "ogg":
		return "audio"
	case "pdf", "md", "txt", "doc", "docx":
		return "document"
	default:
		if ext == "" && item.FilePath != "" {
			switch strings.ToLower(strings.TrimPrefix(filepath.Ext(item.FilePath), ".")) {
			case "png", "jpg", "jpeg", "webp", "gif":
				return "image"
			case "mp4", "mov", "webm":
				return "video"
			case "mp3", "wav", "m4a":
				return "audio"
			}
		}
		return "other"
	}
}

func (q *ThumbBackfillQueue) CanGenerate(item core.Item) bool {
	if item.FilePath == "" {
		return false
	}
	ext := strings.ToLower(item.Extension)
	if core.IsImageExtension(ext) {
		return true
	}
	featureOn := func(id string) bool {
		return q.cfg.PluginHost == nil || q.cfg.PluginHost.IsEnabled(id)
	}
	nativePreviewOn := func(renderer string) bool {
		return q.cfg.PluginHost == nil || q.cfg.PluginHost.HasNativePreview(renderer, ext, item.MimeType)
	}
	switch {
	case (ext == "psd" || ext == "psb") && nativePreviewOn("psd"):
		return true
	case ext == "hsj" && nativePreviewOn("hsj"):
		return true
	case ext == "ipv" && nativePreviewOn("ipv"):
		return true
	case ext == "pntr" && nativePreviewOn("pntr"):
		return true
	case MediaCategory(item) == "video" && featureOn("builtin.video"):
		return true
	}
	return q.cfg.PluginHost != nil && q.cfg.PluginHost.CanGenerateThumbnail(item.Extension, item.MimeType)
}

func (q *ThumbBackfillQueue) Backfill(items []core.Item) {
	if q == nil || q.isTaskPaused() {
		return
	}
	curViewGen := q.currentViewGen()
	for _, item := range items {
		if (item.HasThumbnail && item.DominantColor != "") || item.InTrash {
			continue
		}
		rank := 100000
		q.mu.Lock()
		if r, ok := q.visibleRank[item.ID]; ok {
			rank = r
		}
		q.mu.Unlock()
		q.enqueueWithCap(item, false, rank, curViewGen, 64)
	}
	q.sortQueue()
	q.drain()
}

func (q *ThumbBackfillQueue) Regenerate(items []core.Item, ids []string) int {
	if q == nil || len(ids) == 0 {
		return 0
	}
	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		wanted[id] = true
	}
	curViewGen := q.currentViewGen()
	queued := 0
	for _, item := range items {
		if !wanted[item.ID] || item.InTrash || !q.CanGenerate(item) {
			continue
		}
		q.enqueueWithCap(item, true, -1, curViewGen, 0)
		queued++
	}
	q.sortQueue()
	q.drain()
	return queued
}

func (q *ThumbBackfillQueue) enqueueWithCap(item core.Item, force bool, rank int, viewGen uint64, maxQueue int) {
	if item.ID == "" || !q.CanGenerate(item) {
		return
	}
	if force {
		delete(q.failed, item.ID)
		delete(q.attempts, item.ID)
		q.force[item.ID] = true
	} else if q.failed[item.ID] {
		return
	}
	if q.inFlight[item.ID] {
		return
	}
	if q.queued[item.ID] {
		for i := range q.queue {
			if q.queue[i].item.ID == item.ID {
				if force {
					q.queue[i].force = true
				}
				if rank < q.queue[i].rank {
					q.queue[i].rank = rank
				}
				q.queue[i].viewGen = viewGen
				break
			}
		}
		return
	}
	if !force && maxQueue > 0 && len(q.queue) >= maxQueue {
		return
	}
	q.seq++
	q.queued[item.ID] = true
	q.queue = append(q.queue, thumbTask{
		item:    item,
		force:   force || q.force[item.ID],
		gen:     q.currentGen(),
		viewGen: viewGen,
		rank:    rank,
		seq:     q.seq,
	})
	delete(q.force, item.ID)
}

func (q *ThumbBackfillQueue) drain() {
	if q.cfg.Service == nil {
		return
	}
	paused := q.isTaskPaused()
	post := q.cfg.Post
	if post == nil {
		post = func(fn func()) { fn() }
	}
	for q.active < thumbnailWorkers && len(q.queue) > 0 {
		task := q.queue[0]
		if paused && !task.force {
			break
		}
		q.queue[0] = thumbTask{}
		q.queue = q.queue[1:]
		id := task.item.ID
		delete(q.queued, id)
		if q.inFlight[id] {
			continue
		}
		if !task.force && ((task.item.HasThumbnail && task.item.DominantColor != "") || q.failed[id] || !q.isTaskWanted(task.gen, id)) {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		q.active++
		q.inFlight[id] = true
		q.inFlightCancel[id] = cancel
		q.inFlightForce[id] = task.force
		go func(t thumbTask, taskCtx context.Context, taskCancel context.CancelFunc) {
			updated, err := q.generate(taskCtx, t)
			post(func() {
				taskCancel()
				q.finish(t, updated, err)
			})
		}(task, ctx, cancel)
	}
}

func (q *ThumbBackfillQueue) finish(task thumbTask, updated *core.Item, err error) {
	if task.gen != q.currentGen() {
		return
	}
	id := task.item.ID
	if q.active > 0 {
		q.active--
	}
	delete(q.inFlight, id)
	delete(q.inFlightCancel, id)
	delete(q.inFlightForce, id)
	if errors.Is(err, context.Canceled) {
		if task.force || q.isTaskWanted(task.gen, id) {
			rank := task.rank
			if !task.force {
				q.mu.Lock()
				if r, ok := q.visibleRank[id]; ok {
					rank = r
				}
				q.mu.Unlock()
			}
			q.enqueueWithCap(task.item, task.force, rank, q.currentViewGen(), 256)
			q.sortQueue()
		}
		q.drain()
		return
	}
	if err == nil && updated != nil {
		delete(q.attempts, id)
		delete(q.failed, id)
		if q.cfg.OnUpdated != nil {
			q.cfg.OnUpdated(updated)
		}
	} else {
		tries := q.attempts[id] + 1
		q.attempts[id] = tries
		if tries < thumbnailMaxAttempts {
			if task.force || q.isTaskWanted(task.gen, id) {
				q.queued[id] = true
				q.queue = append(q.queue, task)
				q.sortQueue()
			}
		} else {
			q.failed[id] = true
			delete(q.attempts, id)
			detail := ""
			if err != nil {
				detail = err.Error()
			}
			core.RecordLog("error", "plugin",
				fmt.Sprintf("Cover thumbnail generation failed: %s", id),
				detail, 0)
		}
	}
	q.drain()
}

func (q *ThumbBackfillQueue) generate(ctx context.Context, task thumbTask) (*core.Item, error) {
	item := task.item
	force := task.force
	checkAlive := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !force && !q.isTaskWanted(task.gen, item.ID) {
			return context.Canceled
		}
		return nil
	}
	if err := checkAlive(); err != nil {
		return nil, err
	}
	start := time.Now()
	ext := strings.ToLower(item.Extension)
	featureOn := func(id string) bool {
		return q.cfg.PluginHost == nil || q.cfg.PluginHost.IsEnabled(id)
	}
	pluginFallback := q.cfg.PluginHost != nil && q.cfg.PluginHost.CanGenerateThumbnail(item.Extension, item.MimeType)

	if core.IsImageExtension(ext) || (!force && item.HasThumbnail && item.DominantColor == "") {
		path := item.FilePath
		if !force && item.HasThumbnail {
			path = filepath.Join(item.ItemPath, "thumbnail.jpg")
		}
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		if err := checkAlive(); err != nil {
			_ = f.Close()
			return nil, err
		}
		img, _, err := image.Decode(f)
		_ = f.Close()
		if err != nil {
			return nil, err
		}
		if err := checkAlive(); err != nil {
			return nil, err
		}
		w, h := item.Width, item.Height
		if force || !item.HasThumbnail {
			w, h = img.Bounds().Dx(), img.Bounds().Dy()
		}
		updated, err := q.cfg.Service.SaveItemThumbnailImage(item.ID, img, w, h)
		if err == nil {
			logThumbSuccess(item, "image", start)
		}
		return updated, err
	}

	nativePreviewOn := func(renderer string) bool {
		return q.cfg.PluginHost == nil || q.cfg.PluginHost.HasNativePreview(renderer, ext, item.MimeType)
	}

	if (ext == "psd" || ext == "psb") && nativePreviewOn("psd") {
		if err := checkAlive(); err != nil {
			return nil, err
		}
		if info, img, err := core.ReadPSD(item.FilePath); err == nil && img != nil {
			if err := checkAlive(); err != nil {
				return nil, err
			}
			if updated, err := q.cfg.Service.SaveItemThumbnailImage(item.ID, img, info.Width, info.Height); err == nil {
				logThumbSuccess(item, "psd", start)
				return updated, nil
			}
		} else if err != nil && !pluginFallback {
			return nil, err
		}
	}
	if ext == "hsj" && nativePreviewOn("hsj") {
		if err := checkAlive(); err != nil {
			return nil, err
		}
		if img, w, h, err := core.ReadHSJ(item.FilePath); err == nil && img != nil {
			if err := checkAlive(); err != nil {
				return nil, err
			}
			if updated, err := q.cfg.Service.SaveItemThumbnailImage(item.ID, img, w, h); err == nil {
				logThumbSuccess(item, "hsj", start)
				return updated, nil
			}
		} else if err != nil && !pluginFallback {
			return nil, err
		}
	}
	if ext == "ipv" && nativePreviewOn("ipv") {
		if err := checkAlive(); err != nil {
			return nil, err
		}
		if img, w, h, err := core.ReadIPV(item.FilePath); err == nil && img != nil {
			if err := checkAlive(); err != nil {
				return nil, err
			}
			if updated, err := q.cfg.Service.SaveItemThumbnailImage(item.ID, img, w, h); err == nil {
				logThumbSuccess(item, "ipv", start)
				return updated, nil
			}
		} else if err != nil && !pluginFallback {
			return nil, err
		}
	}
	if ext == "pntr" && nativePreviewOn("pntr") {
		if err := checkAlive(); err != nil {
			return nil, err
		}
		if img, w, h, err := core.ReadPNTR(item.FilePath); err == nil && img != nil {
			if err := checkAlive(); err != nil {
				return nil, err
			}
			if updated, err := q.cfg.Service.SaveItemThumbnailImage(item.ID, img, w, h); err == nil {
				logThumbSuccess(item, "pntr", start)
				return updated, nil
			}
		} else if err != nil && !pluginFallback {
			return nil, err
		}
	}
	if MediaCategory(item) == "video" && featureOn("builtin.video") {
		if err := checkAlive(); err != nil {
			return nil, err
		}
		img, w, h := core.ExtractNativeVideoFrame(item.FilePath)
		var err error
		if img == nil && q.cfg.ExtractVideo != nil {
			if err := checkAlive(); err != nil {
				return nil, err
			}
			img, w, h, err = q.cfg.ExtractVideo(item.FilePath, item.Width, item.Height)
		}
		if err == nil && img != nil {
			if err := checkAlive(); err != nil {
				return nil, err
			}
			if updated, saveErr := q.cfg.Service.SaveItemThumbnailImage(item.ID, img, w, h); saveErr == nil {
				logThumbSuccess(item, "video", start)
				return updated, nil
			}
		} else if err != nil && !pluginFallback {
			return nil, err
		}
	}
	if pluginFallback {
		if err := checkAlive(); err != nil {
			return nil, err
		}
		out, err := q.cfg.PluginHost.ThumbnailContext(ctx, item.FilePath, item.Extension, item.MimeType)
		if err != nil {
			return nil, err
		}
		imagePath, _ := out["imagePath"].(string)
		if imagePath == "" {
			return nil, errors.New("plugin returned no imagePath")
		}
		if cleanup, _ := out["cleanup"].(bool); cleanup {
			defer os.Remove(imagePath)
		}
		if err := checkAlive(); err != nil {
			return nil, err
		}
		data, err := os.ReadFile(imagePath)
		if err != nil {
			return nil, err
		}
		if err := checkAlive(); err != nil {
			return nil, err
		}
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		if err := checkAlive(); err != nil {
			return nil, err
		}
		w, h := anyInt(out["width"]), anyInt(out["height"])
		updated, err := q.cfg.Service.SaveItemThumbnailImage(item.ID, img, w, h)
		if err == nil {
			logThumbSuccess(item, "plugin", start)
		}
		return updated, err
	}
	return nil, errors.New("no thumbnail provider")
}

func logThumbSuccess(item core.Item, provider string, start time.Time) {
	ms := time.Since(start).Milliseconds()
	core.RecordLog("info", "plugin",
		fmt.Sprintf("Cover thumbnail generated: %s", item.ID),
		fmt.Sprintf("provider=%s ext=%s bytes=%d durationMs=%d", provider, item.Extension, item.Size, ms),
		ms)
}

func anyInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case float32:
		return int(n)
	default:
		return 0
	}
}
