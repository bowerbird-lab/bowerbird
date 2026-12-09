package applogic

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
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
	item  core.Item
	force bool
	gen   uint64
}

// ThumbBackfillConfig supplies dependencies for generating missing item covers.
type ThumbBackfillConfig struct {
	Service    *core.Service
	PluginHost *plugin.Host
	// ExtractVideo optionally supplies a cross-platform decoder fallback when
	// core.ExtractNativeVideoFrame yields nil.
	ExtractVideo func(path string, w, h int) (image.Image, int, int, error)
	// Post dispatches task completion onto the UI thread.
	Post func(fn func())
	// OnUpdated receives items whose thumbnail/dominant color was generated.
	OnUpdated func(updated *core.Item)
}

// ThumbBackfillQueue schedules deduplicated, bounded background cover thumbnail
// generation for items whose thumbnails or dominant colors are missing.
type ThumbBackfillQueue struct {
	cfg      ThumbBackfillConfig
	gen      uint64
	queue    []thumbTask
	queued   map[string]bool
	inFlight map[string]bool
	attempts map[string]int
	failed   map[string]bool
	force    map[string]bool
	active   int
}

// NewThumbBackfillQueue creates a cover backfill scheduler.
func NewThumbBackfillQueue(cfg ThumbBackfillConfig) *ThumbBackfillQueue {
	return &ThumbBackfillQueue{
		cfg:      cfg,
		queued:   make(map[string]bool),
		inFlight: make(map[string]bool),
		attempts: make(map[string]int),
		failed:   make(map[string]bool),
		force:    make(map[string]bool),
	}
}

// Reset cancels pending work by advancing the queue generation and clears caches.
func (q *ThumbBackfillQueue) Reset() {
	if q == nil {
		return
	}
	q.gen++
	q.queue = nil
	q.queued = make(map[string]bool)
	q.inFlight = make(map[string]bool)
	q.attempts = make(map[string]int)
	q.failed = make(map[string]bool)
	q.force = make(map[string]bool)
	q.active = 0
}

// MediaCategory returns "image", "video", "audio", "document", or "other".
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

// CanGenerate reports whether item has a native or plugin thumbnail generator.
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

// Backfill queues any items missing a thumbnail or dominant color.
func (q *ThumbBackfillQueue) Backfill(items []core.Item) {
	if q == nil {
		return
	}
	for _, item := range items {
		if (item.HasThumbnail && item.DominantColor != "") || item.InTrash {
			continue
		}
		q.enqueue(item, false)
	}
	q.drain()
}

// Regenerate queues forced thumbnail regeneration for matching item IDs.
func (q *ThumbBackfillQueue) Regenerate(items []core.Item, ids []string) int {
	if q == nil || len(ids) == 0 {
		return 0
	}
	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		wanted[id] = true
	}
	queued := 0
	for _, item := range items {
		if !wanted[item.ID] || item.InTrash || !q.CanGenerate(item) {
			continue
		}
		q.enqueue(item, true)
		queued++
	}
	q.drain()
	return queued
}

func (q *ThumbBackfillQueue) enqueue(item core.Item, force bool) {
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
		if force {
			for i := range q.queue {
				if q.queue[i].item.ID == item.ID {
					q.queue[i].force = true
					break
				}
			}
		}
		return
	}
	if !force && len(q.queue) >= 64 {
		return
	}
	q.queued[item.ID] = true
	q.queue = append(q.queue, thumbTask{item: item, force: force || q.force[item.ID], gen: q.gen})
	delete(q.force, item.ID)
}

func (q *ThumbBackfillQueue) drain() {
	if q.cfg.Service == nil {
		return
	}
	post := q.cfg.Post
	if post == nil {
		post = func(fn func()) { fn() }
	}
	for q.active < thumbnailWorkers && len(q.queue) > 0 {
		task := q.queue[0]
		q.queue[0] = thumbTask{}
		q.queue = q.queue[1:]
		id := task.item.ID
		delete(q.queued, id)
		if q.inFlight[id] {
			continue
		}
		if !task.force && ((task.item.HasThumbnail && task.item.DominantColor != "") || q.failed[id]) {
			continue
		}
		q.active++
		q.inFlight[id] = true
		go func(t thumbTask) {
			updated, err := q.generate(t.item, t.force)
			post(func() { q.finish(t, updated, err) })
		}(task)
	}
}

func (q *ThumbBackfillQueue) finish(task thumbTask, updated *core.Item, err error) {
	if task.gen != q.gen {
		return
	}
	id := task.item.ID
	if q.active > 0 {
		q.active--
	}
	delete(q.inFlight, id)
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
			q.queued[id] = true
			q.queue = append(q.queue, task)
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

func (q *ThumbBackfillQueue) generate(item core.Item, force bool) (*core.Item, error) {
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
		img, _, err := image.Decode(f)
		_ = f.Close()
		if err != nil {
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
		if info, img, err := core.ReadPSD(item.FilePath); err == nil && img != nil {
			if updated, err := q.cfg.Service.SaveItemThumbnailImage(item.ID, img, info.Width, info.Height); err == nil {
				logThumbSuccess(item, "psd", start)
				return updated, nil
			}
		} else if err != nil && !pluginFallback {
			return nil, err
		}
	}
	if ext == "hsj" && nativePreviewOn("hsj") {
		if img, w, h, err := core.ReadHSJ(item.FilePath); err == nil && img != nil {
			if updated, err := q.cfg.Service.SaveItemThumbnailImage(item.ID, img, w, h); err == nil {
				logThumbSuccess(item, "hsj", start)
				return updated, nil
			}
		} else if err != nil && !pluginFallback {
			return nil, err
		}
	}
	if ext == "ipv" && nativePreviewOn("ipv") {
		if img, w, h, err := core.ReadIPV(item.FilePath); err == nil && img != nil {
			if updated, err := q.cfg.Service.SaveItemThumbnailImage(item.ID, img, w, h); err == nil {
				logThumbSuccess(item, "ipv", start)
				return updated, nil
			}
		} else if err != nil && !pluginFallback {
			return nil, err
		}
	}
	if ext == "pntr" && nativePreviewOn("pntr") {
		if img, w, h, err := core.ReadPNTR(item.FilePath); err == nil && img != nil {
			if updated, err := q.cfg.Service.SaveItemThumbnailImage(item.ID, img, w, h); err == nil {
				logThumbSuccess(item, "pntr", start)
				return updated, nil
			}
		} else if err != nil && !pluginFallback {
			return nil, err
		}
	}
	if MediaCategory(item) == "video" && featureOn("builtin.video") {
		img, w, h := core.ExtractNativeVideoFrame(item.FilePath)
		var err error
		if img == nil && q.cfg.ExtractVideo != nil {
			img, w, h, err = q.cfg.ExtractVideo(item.FilePath, item.Width, item.Height)
		}
		if err == nil && img != nil {
			if updated, saveErr := q.cfg.Service.SaveItemThumbnailImage(item.ID, img, w, h); saveErr == nil {
				logThumbSuccess(item, "video", start)
				return updated, nil
			}
		} else if err != nil && !pluginFallback {
			return nil, err
		}
	}
	if pluginFallback {
		out, err := q.cfg.PluginHost.Thumbnail(item.FilePath, item.Extension, item.MimeType)
		if err != nil {
			return nil, err
		}
		imagePath, _ := out["imagePath"].(string)
		if imagePath == "" {
			return nil, errors.New("plugin returned no imagePath")
		}
		data, err := os.ReadFile(imagePath)
		if err != nil {
			return nil, err
		}
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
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
