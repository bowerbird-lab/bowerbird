package gallery

import (
	"cmp"
	"context"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net/http"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/gpu"
	_ "golang.org/x/image/webp"
)

const (
	atlasLoGridBig = 24
	atlasLoGridMid = 16
	atlasLoTile    = 64
	atlasHiGrid    = 12
	atlasHiTileBig = 192
	atlasHiTileMid = 128

	atlasMaxUploadsPerFrame     = 24
	atlasMaxUploadBytesPerFrame = 2 << 20
	atlasMaxPendingUploads      = 24
	atlasEvictScanWindow        = 32
	atlasLargeImagePixels       = 4_000_000
	atlasMaxDecodePixels        = 64_000_000
)

var (
	atlasHTTPClient     = &http.Client{Timeout: 8 * time.Second}
	atlasLargeDecodeSem = make(chan struct{}, 1)
	tilePool64          = sync.Pool{New: func() any { return image.NewRGBA(image.Rect(0, 0, 64, 64)) }}
	tilePool128         = sync.Pool{New: func() any { return image.NewRGBA(image.Rect(0, 0, 128, 128)) }}
	tilePool192         = sync.Pool{New: func() any { return image.NewRGBA(image.Rect(0, 0, 192, 192)) }}
	tilePool256         = sync.Pool{New: func() any { return image.NewRGBA(image.Rect(0, 0, 256, 256)) }}
)

func getTileRGBA(size int) *image.RGBA {
	switch size {
	case 64:
		return tilePool64.Get().(*image.RGBA)
	case 128:
		return tilePool128.Get().(*image.RGBA)
	case 192:
		return tilePool192.Get().(*image.RGBA)
	case 256:
		return tilePool256.Get().(*image.RGBA)
	default:
		return image.NewRGBA(image.Rect(0, 0, size, size))
	}
}

func putTileRGBA(img *image.RGBA) {
	if img == nil {
		return
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if w != h {
		return
	}
	switch w {
	case 64:
		tilePool64.Put(img)
	case 128:
		tilePool128.Put(img)
	case 192:
		tilePool192.Put(img)
	case 256:
		tilePool256.Put(img)
	}
}

type tileHandle struct {
	hiSlot  int
	loSlot  int
	uvX     float32
	uvY     float32
	aspect  float32
	hasHi   bool
	hasLo   bool
	ready   bool
	loading bool
	failed  bool
}

type atlasTierSlot struct {
	path      string
	lastUsed  uint64
	resident  bool
	uploading bool
	uvX       float32
	uvY       float32
	aspect    float32
}

type atlasMeta struct {
	uvX    float32
	uvY    float32
	aspect float32
}

type dirtyTileUpload struct {
	isLo bool
	slot int
	path string
	gen  uint64
	rgba *image.RGBA
}

type decodeJob struct {
	path      string
	wantHi    bool
	hiTile    int
	loTile    int
	lastFrame uint64
	gen       uint64
	viewGen   uint64
	priority  int
	ctx       context.Context
}

type atlasStats struct {
	stopped      bool
	gen          uint64
	hiUsed       int
	hiCap        int
	loUsed       int
	loCap        int
	pending      int
	inFlight     int
	uploads      int
	uploadBytes  int64
	textureBytes int64
	failed       int
	decoded      uint64
	decodeFails  uint64
	evictions    uint64
}

type canvasAtlas struct {
	mu sync.Mutex

	hiGrid int
	hiTile int
	loGrid int
	loTile int

	hiSlots      []atlasTierSlot
	loSlots      []atlasTierSlot
	hiByP        map[string]int
	loByP        map[string]int
	metaByP      map[string]atlasMeta
	hiFreeCursor int
	loFreeCursor int
	hiEvictHand  int
	loEvictHand  int

	inFlight     map[string]bool
	failed       map[string]struct{}
	curFrame     uint64
	gen          uint64
	decodedCount uint64
	failedCount  uint64
	evictCount   uint64
	uploads      []dirtyTileUpload
	uploadHead   int
	flushBatch   []dirtyTileUpload
	flushDone    []dirtyTileUpload
	pending      []decodeJob
	pendingIdx   map[string]int

	paused              bool
	viewGen             uint64
	viewCtx             context.Context
	viewCancel          context.CancelFunc
	activePaths         map[string]struct{}
	activeFilterEnabled bool

	wakeCh  chan struct{}
	stopCh  chan struct{}
	stopped bool
	wg      sync.WaitGroup
}

func (a *canvasAtlas) startWorkersLocked() {
	workers := min(4, max(2, runtime.NumCPU()/2))
	a.wg.Add(workers)
	for range workers {
		go a.worker()
	}
}

func newCanvasAtlas() *canvasAtlas {
	viewCtx, viewCancel := context.WithCancel(context.Background())
	a := &canvasAtlas{
		hiGrid:     atlasHiGrid,
		hiTile:     atlasHiTileBig,
		loGrid:     atlasLoGridBig,
		loTile:     atlasLoTile,
		hiSlots:    make([]atlasTierSlot, atlasHiGrid*atlasHiGrid),
		loSlots:    make([]atlasTierSlot, atlasLoGridBig*atlasLoGridBig),
		hiByP:      make(map[string]int, atlasHiGrid*atlasHiGrid),
		loByP:      make(map[string]int, atlasLoGridBig*atlasLoGridBig),
		metaByP:    make(map[string]atlasMeta, atlasLoGridBig*atlasLoGridBig),
		inFlight:   make(map[string]bool, 64),
		failed:     make(map[string]struct{}, 64),
		pendingIdx: make(map[string]int, 128),
		viewCtx:    viewCtx,
		viewCancel: viewCancel,
		wakeCh:     make(chan struct{}, 1),
		stopCh:     make(chan struct{}),
	}
	a.mu.Lock()
	a.startWorkersLocked()
	a.mu.Unlock()
	return a
}

func (a *canvasAtlas) EnsureRunning() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.stopped {
		return
	}
	a.stopped = false
	a.stopCh = make(chan struct{})
	a.viewCtx, a.viewCancel = context.WithCancel(context.Background())
	a.gen++
	a.startWorkersLocked()
}

func (a *canvasAtlas) Stats() atlasStats {
	a.mu.Lock()
	defer a.mu.Unlock()
	var uploadBytes int64
	activeUploads := a.uploads[a.uploadHead:]
	for _, u := range activeUploads {
		if u.rgba != nil {
			uploadBytes += int64(len(u.rgba.Pix))
		}
	}
	var texBytes int64
	if !a.stopped {
		texBytes = int64(len(a.hiSlots))*int64(a.hiTile)*int64(a.hiTile)*4 +
			int64(len(a.loSlots))*int64(a.loTile)*int64(a.loTile)*4
	}
	return atlasStats{
		stopped:      a.stopped,
		gen:          a.gen,
		hiUsed:       len(a.hiByP),
		hiCap:        len(a.hiSlots),
		loUsed:       len(a.loByP),
		loCap:        len(a.loSlots),
		pending:      len(a.pending),
		inFlight:     len(a.inFlight),
		uploads:      len(activeUploads),
		uploadBytes:  uploadBytes,
		textureBytes: texBytes,
		failed:       len(a.failed),
		decoded:      a.decodedCount,
		decodeFails:  a.failedCount,
		evictions:    a.evictCount,
	}
}

func (a *canvasAtlas) ConfigureForDevice(maxTexDim uint32) (hiGrid, hiTile, loGrid, loTile int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if maxTexDim >= 4096 || maxTexDim == 0 {
		a.hiGrid = atlasHiGrid
		a.hiTile = atlasHiTileBig
		a.loGrid = atlasLoGridBig
	} else {
		a.hiGrid = atlasHiGrid
		a.hiTile = atlasHiTileMid
		a.loGrid = atlasLoGridMid
	}
	a.loTile = atlasLoTile
	needLo := a.loGrid * a.loGrid
	if len(a.loSlots) != needLo {
		a.loSlots = make([]atlasTierSlot, needLo)
		clear(a.loByP)
		a.loFreeCursor = 0
		a.loEvictHand = 0
	}
	return a.hiGrid, a.hiTile, a.loGrid, a.loTile
}

func (a *canvasAtlas) LoCapacity() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.loSlots)
}

func (a *canvasAtlas) ResetGPUState() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.gen++
	a.paused = false
	a.activeFilterEnabled = false
	if a.viewCancel != nil {
		a.viewCancel()
	}
	a.viewCtx, a.viewCancel = context.WithCancel(context.Background())
	clear(a.activePaths)
	for i := range a.hiSlots {
		a.hiSlots[i] = atlasTierSlot{}
	}
	for i := range a.loSlots {
		a.loSlots[i] = atlasTierSlot{}
	}
	clear(a.hiByP)
	clear(a.loByP)
	if len(a.metaByP) > 256 {
		a.metaByP = make(map[string]atlasMeta, 64)
	} else {
		clear(a.metaByP)
	}
	if len(a.inFlight) > 256 {
		a.inFlight = make(map[string]bool, 64)
	} else {
		clear(a.inFlight)
	}
	if len(a.failed) > 256 {
		a.failed = make(map[string]struct{}, 64)
	} else {
		clear(a.failed)
	}
	if len(a.pendingIdx) > 256 {
		a.pendingIdx = make(map[string]int, 128)
	} else {
		clear(a.pendingIdx)
	}
	if cap(a.pending) > 256 {
		a.pending = nil
	} else {
		a.pending = a.pending[:0]
	}
	a.curFrame = 0
	for i := a.uploadHead; i < len(a.uploads); i++ {
		if a.uploads[i].rgba != nil {
			putTileRGBA(a.uploads[i].rgba)
			a.uploads[i].rgba = nil
		}
	}
	if cap(a.uploads) > 128 {
		a.uploads = nil
	} else {
		a.uploads = a.uploads[:0]
	}
	a.uploadHead = 0
	a.hiFreeCursor = 0
	a.loFreeCursor = 0
	a.hiEvictHand = 0
	a.loEvictHand = 0
}

func (a *canvasAtlas) TrimIdle(keepHi, keepLo int) (evictedHi, evictedLo int) {
	if keepHi < 0 {
		keepHi = 0
	}
	if keepLo < 0 {
		keepLo = 0
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	minActive := uint64(0)
	if a.curFrame > 1 {
		minActive = a.curFrame - 1
	} else if a.curFrame == 1 {
		minActive = 1
	}
	type candidate struct {
		idx      int
		lastUsed uint64
	}
	trimTier := func(slots []atlasTierSlot, byPath map[string]int, keep int) int {
		if len(byPath) <= keep || len(slots) == 0 {
			return 0
		}
		var evictable []candidate
		for i := range slots {
			sl := &slots[i]
			if sl.path == "" || sl.uploading {
				continue
			}
			if minActive > 0 && sl.lastUsed >= minActive {
				continue
			}
			evictable = append(evictable, candidate{idx: i, lastUsed: sl.lastUsed})
		}
		excess := len(byPath) - keep
		if excess <= 0 || len(evictable) == 0 {
			return 0
		}
		slices.SortFunc(evictable, func(x, y candidate) int {
			return cmp.Compare(x.lastUsed, y.lastUsed)
		})
		if excess > len(evictable) {
			excess = len(evictable)
		}
		for i := range excess {
			idx := evictable[i].idx
			p := slots[idx].path
			if p != "" {
				delete(byPath, p)
			}
			slots[idx] = atlasTierSlot{}
		}
		return excess
	}
	evictedHi = trimTier(a.hiSlots, a.hiByP, keepHi)
	evictedLo = trimTier(a.loSlots, a.loByP, keepLo)
	if evictedHi > 0 || evictedLo > 0 {
		a.evictCount += uint64(evictedHi + evictedLo)
		for p := range a.metaByP {
			_, inHi := a.hiByP[p]
			_, inLo := a.loByP[p]
			if !inHi && !inLo {
				delete(a.metaByP, p)
			}
		}
		if len(a.metaByP) > max(256, (len(a.hiByP)+len(a.loByP))*2) {
			rebuilt := make(map[string]atlasMeta, len(a.metaByP))
			for k, v := range a.metaByP {
				rebuilt[k] = v
			}
			a.metaByP = rebuilt
		}
	}
	if len(a.failed) > 256 {
		a.failed = make(map[string]struct{}, 64)
	}
	return evictedHi, evictedLo
}

func (a *canvasAtlas) Close() {
	a.mu.Lock()
	if a.stopped {
		a.mu.Unlock()
		return
	}
	a.stopped = true
	if a.viewCancel != nil {
		a.viewCancel()
		a.viewCancel = nil
	}
	close(a.stopCh)
	a.mu.Unlock()
	a.wg.Wait()
}

func (a *canvasAtlas) rotateViewCtxLocked() {
	if a.viewCancel != nil {
		a.viewCancel()
	}
	a.viewCtx, a.viewCancel = context.WithCancel(context.Background())
}

func (a *canvasAtlas) dropUploadLocked(u dirtyTileUpload) {
	if u.isLo {
		if u.slot >= 0 && u.slot < len(a.loSlots) && a.loSlots[u.slot].path == u.path && a.loSlots[u.slot].uploading {
			delete(a.loByP, u.path)
			a.loSlots[u.slot] = atlasTierSlot{}
		}
	} else {
		if u.slot >= 0 && u.slot < len(a.hiSlots) && a.hiSlots[u.slot].path == u.path && a.hiSlots[u.slot].uploading {
			delete(a.hiByP, u.path)
			a.hiSlots[u.slot] = atlasTierSlot{}
		}
	}
	putTileRGBA(u.rgba)
}

func (a *canvasAtlas) clearPendingAndUploadsLocked(keepActive bool) {
	for _, j := range a.pending {
		delete(a.pendingIdx, j.path)
	}
	a.pending = a.pending[:0]
	if a.uploadHead >= len(a.uploads) {
		return
	}
	if !keepActive {
		for i := a.uploadHead; i < len(a.uploads); i++ {
			a.dropUploadLocked(a.uploads[i])
			a.uploads[i] = dirtyTileUpload{}
		}
		a.uploads = a.uploads[:0]
		a.uploadHead = 0
		return
	}
	w := 0
	for i := a.uploadHead; i < len(a.uploads); i++ {
		u := a.uploads[i]
		if _, ok := a.activePaths[u.path]; !ok {
			a.dropUploadLocked(u)
			continue
		}
		a.uploads[w] = u
		w++
	}
	clear(a.uploads[w:])
	a.uploads = a.uploads[:w]
	a.uploadHead = 0
}

func (a *canvasAtlas) PauseAndClearPending(viewGen uint64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.paused = true
	a.activeFilterEnabled = true
	if viewGen > a.viewGen {
		a.viewGen = viewGen
	} else {
		a.viewGen++
	}
	clear(a.activePaths)
	a.rotateViewCtxLocked()
	a.clearPendingAndUploadsLocked(false)
}

func (a *canvasAtlas) SetViewportState(paused bool, viewGen uint64, paths []string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	wasPaused := a.paused
	a.paused = paused
	a.activeFilterEnabled = true
	if viewGen > a.viewGen {
		a.viewGen = viewGen
	}
	if paused {
		clear(a.activePaths)
		a.rotateViewCtxLocked()
		a.clearPendingAndUploadsLocked(false)
		return
	}
	if a.activePaths == nil {
		a.activePaths = make(map[string]struct{}, max(len(paths), 64))
	} else {
		clear(a.activePaths)
	}
	for _, p := range paths {
		if p != "" {
			a.activePaths[p] = struct{}{}
		}
	}
	if wasPaused {
		a.rotateViewCtxLocked()
	}
	w := 0
	for _, j := range a.pending {
		if _, ok := a.activePaths[j.path]; !ok {
			delete(a.pendingIdx, j.path)
			continue
		}
		a.pending[w] = j
		a.pendingIdx[j.path] = w
		w++
	}
	a.pending = a.pending[:w]
	if len(a.pending) > 0 {
		select {
		case a.wakeCh <- struct{}{}:
		default:
		}
	}
}

func (a *canvasAtlas) isJobStillWantedLocked(job decodeJob) bool {
	if a.stopped || job.gen != a.gen {
		return false
	}
	if job.ctx != nil && job.ctx.Err() != nil {
		return false
	}
	if a.paused {
		return false
	}
	if a.activeFilterEnabled {
		_, ok := a.activePaths[job.path]
		return ok
	}
	return true
}

func (a *canvasAtlas) isJobStillWanted(job decodeJob) bool {
	a.mu.Lock()
	ok := a.isJobStillWantedLocked(job)
	a.mu.Unlock()
	return ok
}

func (a *canvasAtlas) abandonJob(job decodeJob) {
	a.mu.Lock()
	delete(a.inFlight, job.path)
	a.mu.Unlock()
}

func (a *canvasAtlas) ReleaseMemory() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := a.uploadHead; i < len(a.uploads); i++ {
		if a.uploads[i].rgba != nil {
			putTileRGBA(a.uploads[i].rgba)
			a.uploads[i].rgba = nil
		}
	}
	a.hiSlots = nil
	a.loSlots = nil
	a.hiByP = nil
	a.loByP = nil
	a.metaByP = nil
	a.inFlight = nil
	a.failed = nil
	a.uploads = nil
	a.uploadHead = 0
	a.flushBatch = nil
	a.flushDone = nil
	a.pending = nil
	a.pendingIdx = nil
	a.activePaths = nil
	a.viewCancel = nil
}

func (a *canvasAtlas) resolvePathLocked(path string, frameSeq uint64, wantHi, allowDecode bool, priority int, hintLo, hintHi *int32, hintGen *uint64) (tileHandle, bool) {
	if frameSeq > a.curFrame {
		a.curFrame = frameSeq
	}
	var h tileHandle
	_, h.failed = a.failed[path]

	loIdx := -1
	hiIdx := -1
	if hintGen != nil && *hintGen == a.gen {
		if hintLo != nil && *hintLo >= 0 && int(*hintLo) < len(a.loSlots) && a.loSlots[*hintLo].path == path {
			loIdx = int(*hintLo)
		}
		if hintHi != nil && *hintHi >= 0 && int(*hintHi) < len(a.hiSlots) && a.hiSlots[*hintHi].path == path {
			hiIdx = int(*hintHi)
		}
	}
	if loIdx < 0 {
		if idx, ok := a.loByP[path]; ok {
			loIdx = idx
		}
	}
	if hiIdx < 0 {
		if idx, ok := a.hiByP[path]; ok {
			hiIdx = idx
		}
	}
	if hintGen != nil {
		*hintGen = a.gen
	}
	if hintLo != nil {
		*hintLo = int32(loIdx)
	}
	if hintHi != nil {
		*hintHi = int32(hiIdx)
	}

	var loUploading, hiUploading bool
	if loIdx >= 0 {
		sl := &a.loSlots[loIdx]
		sl.lastUsed = frameSeq
		h.loSlot = loIdx
		if sl.resident {
			h.hasLo = true
			h.uvX = sl.uvX
			h.uvY = sl.uvY
			h.aspect = sl.aspect
		} else if sl.uploading {
			loUploading = true
			h.loading = true
		}
	}
	if hiIdx >= 0 {
		sl := &a.hiSlots[hiIdx]
		sl.lastUsed = frameSeq
		h.hiSlot = hiIdx
		if sl.resident {
			h.hasHi = true
			h.uvX = sl.uvX
			h.uvY = sl.uvY
			h.aspect = sl.aspect
		} else if sl.uploading {
			hiUploading = true
			h.loading = true
		}
	}
	if !h.hasLo && !h.hasHi {
		if m, ok := a.metaByP[path]; ok {
			h.uvX = m.uvX
			h.uvY = m.uvY
			h.aspect = m.aspect
		}
	}
	h.ready = h.hasHi || h.hasLo

	if !allowDecode || a.stopped || a.paused || h.failed {
		return h, false
	}
	needLo := !h.hasLo && !loUploading
	needHi := wantHi && !h.hasHi && !hiUploading
	if !needLo && !needHi {
		return h, false
	}
	if a.inFlight[path] {
		h.loading = true
		return h, false
	}
	if idx, ok := a.pendingIdx[path]; ok {
		a.pending[idx].lastFrame = frameSeq
		if a.viewGen > a.pending[idx].viewGen {
			a.pending[idx].viewGen = a.viewGen
			a.pending[idx].priority = priority
			a.pending[idx].ctx = a.viewCtx
		} else if a.viewGen == a.pending[idx].viewGen && priority < a.pending[idx].priority {
			a.pending[idx].priority = priority
		}
		if needHi {
			a.pending[idx].wantHi = true
		}
		h.loading = true
		return h, false
	}
	a.pendingIdx[path] = len(a.pending)
	a.pending = append(a.pending, decodeJob{
		path:      path,
		wantHi:    needHi,
		hiTile:    a.hiTile,
		loTile:    a.loTile,
		lastFrame: frameSeq,
		gen:       a.gen,
		viewGen:   a.viewGen,
		priority:  priority,
		ctx:       a.viewCtx,
	})
	h.loading = true
	return h, true
}

func (a *canvasAtlas) ResolveFrame(frameSeq uint64, wantHi bool, nodes []*cardSceneNode, indices []int, allowDecode func(int) bool, out []tileHandle) []tileHandle {
	return a.ResolveFramePrioritized(frameSeq, wantHi, func(idx int) *cardSceneNode {
		if idx < 0 || idx >= len(nodes) {
			return nil
		}
		return nodes[idx]
	}, indices, allowDecode, nil, out)
}

func (a *canvasAtlas) ResolveFramePrioritized(frameSeq uint64, wantHi bool, nodeAt func(int) *cardSceneNode, indices []int, allowDecode func(int) bool, priorityOf func(int) int, out []tileHandle) []tileHandle {
	if cap(out) < len(indices) {
		out = make([]tileHandle, len(indices))
	} else {
		out = out[:len(indices)]
	}
	if len(indices) == 0 || nodeAt == nil {
		return out
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	woke := false
	for i, idx := range indices {
		n := nodeAt(idx)
		if n == nil || n.imgPath == "" || n.collageCount >= 2 {
			out[i] = tileHandle{}
			continue
		}
		allow := allowDecode == nil || allowDecode(idx)
		prio := i
		if priorityOf != nil {
			prio = priorityOf(idx)
		}
		h, queued := a.resolvePathLocked(n.imgPath, frameSeq, wantHi, allow, prio, &n.atlasLoSlot, &n.atlasHiSlot, &n.atlasGen)
		out[i] = h
		if queued {
			woke = true
		}
	}
	if woke {
		select {
		case a.wakeCh <- struct{}{}:
		default:
		}
	}
	return out
}

func (a *canvasAtlas) TouchPreloadBatch(frameSeq uint64, wantHi bool, paths []string) {
	if len(paths) == 0 {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.stopped || a.paused {
		return
	}
	woke := false
	for i, p := range paths {
		if p == "" {
			continue
		}
		if _, queued := a.resolvePathLocked(p, frameSeq, wantHi, true, 100000+i, nil, nil, nil); queued {
			woke = true
		}
	}
	if woke {
		select {
		case a.wakeCh <- struct{}{}:
		default:
		}
	}
}

func (a *canvasAtlas) lookupLocked(path string, frameSeq uint64) tileHandle {
	h, _ := a.resolvePathLocked(path, frameSeq, false, false, 0, nil, nil, nil)
	return h
}

func (a *canvasAtlas) Peek(path string, frameSeq uint64) tileHandle {
	if path == "" {
		return tileHandle{}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lookupLocked(path, frameSeq)
}

func (a *canvasAtlas) Touch(path string, frameSeq uint64, wantHi bool) tileHandle {
	return a.TouchWithPriority(path, frameSeq, wantHi, 0)
}

func (a *canvasAtlas) TouchWithPriority(path string, frameSeq uint64, wantHi bool, priority int) tileHandle {
	if path == "" {
		return tileHandle{}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	h, queued := a.resolvePathLocked(path, frameSeq, wantHi, true, priority, nil, nil, nil)
	if queued {
		select {
		case a.wakeCh <- struct{}{}:
		default:
		}
	}
	return h
}

func (a *canvasAtlas) popJob() (decodeJob, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.stopped || a.paused {
		return decodeJob{}, false
	}
	if len(a.uploads)-a.uploadHead >= atlasMaxPendingUploads {
		return decodeJob{}, false
	}

	w := 0
	for i := range a.pending {
		j := a.pending[i]
		stale := a.curFrame > j.lastFrame+12 || (j.ctx != nil && j.ctx.Err() != nil)
		if !stale && a.activeFilterEnabled {
			if _, ok := a.activePaths[j.path]; !ok {
				stale = true
			}
		}
		if stale {
			delete(a.pendingIdx, j.path)
			continue
		}
		a.pending[w] = j
		a.pendingIdx[j.path] = w
		w++
	}
	a.pending = a.pending[:w]

	if len(a.pending) == 0 {
		return decodeJob{}, false
	}

	best := 0
	bestJob := a.pending[0]
	for i := 1; i < len(a.pending); i++ {
		cand := a.pending[i]
		better := false
		switch {
		case cand.viewGen != bestJob.viewGen:
			better = cand.viewGen > bestJob.viewGen
		case cand.priority != bestJob.priority:
			better = cand.priority < bestJob.priority
		default:
			better = cand.lastFrame > bestJob.lastFrame
		}
		if better {
			best = i
			bestJob = cand
		}
	}

	job := a.pending[best]
	last := len(a.pending) - 1
	delete(a.pendingIdx, job.path)
	if best != last {
		moved := a.pending[last]
		a.pending[best] = moved
		a.pendingIdx[moved.path] = best
	}
	a.pending = a.pending[:last]
	a.inFlight[job.path] = true
	return job, true
}

func (a *canvasAtlas) allocSlotLocked(slots []atlasTierSlot, byPath map[string]int, path string, frameSeq uint64) (int, bool) {
	if idx, ok := byPath[path]; ok {
		slots[idx].lastUsed = frameSeq
		return idx, true
	}
	for i := range slots {
		if slots[i].path == "" {
			slots[i] = atlasTierSlot{path: path, lastUsed: frameSeq}
			byPath[path] = i
			return i, true
		}
	}
	oldestIdx := -1
	var oldestSeq uint64 = math.MaxUint64
	for i := range slots {
		if slots[i].lastUsed < frameSeq && slots[i].lastUsed < oldestSeq {
			oldestSeq = slots[i].lastUsed
			oldestIdx = i
		}
	}
	if oldestIdx < 0 {
		return -1, false
	}
	oldPath := slots[oldestIdx].path
	if oldPath != "" {
		delete(byPath, oldPath)
		a.evictCount++
	}
	slots[oldestIdx] = atlasTierSlot{path: path, lastUsed: frameSeq}
	byPath[path] = oldestIdx
	return oldestIdx, true
}

func (a *canvasAtlas) allocTierSlotLocked(isLo bool, path string, frameSeq uint64) (int, bool) {
	var (
		slots      []atlasTierSlot
		byPath     map[string]int
		freeCursor *int
		evictHand  *int
	)
	if isLo {
		slots = a.loSlots
		byPath = a.loByP
		freeCursor = &a.loFreeCursor
		evictHand = &a.loEvictHand
	} else {
		slots = a.hiSlots
		byPath = a.hiByP
		freeCursor = &a.hiFreeCursor
		evictHand = &a.hiEvictHand
	}
	n := len(slots)
	if n <= 64 {
		return a.allocSlotLocked(slots, byPath, path, frameSeq)
	}
	if idx, ok := byPath[path]; ok {
		slots[idx].lastUsed = frameSeq
		return idx, true
	}
	if len(byPath) < n {
		start := *freeCursor % n
		for i := range n {
			idx := (start + i) % n
			if slots[idx].path == "" {
				*freeCursor = (idx + 1) % n
				slots[idx] = atlasTierSlot{path: path, lastUsed: frameSeq}
				byPath[path] = idx
				return idx, true
			}
		}
	}
	start := *evictHand % n
	win := min(n, atlasEvictScanWindow)
	oldestIdx := -1
	var oldestSeq uint64 = math.MaxUint64
	for i := range win {
		idx := (start + i) % n
		if slots[idx].lastUsed < frameSeq && slots[idx].lastUsed < oldestSeq {
			oldestSeq = slots[idx].lastUsed
			oldestIdx = idx
		}
	}
	if oldestIdx < 0 && win < n {
		for i := win; i < n; i++ {
			idx := (start + i) % n
			if slots[idx].lastUsed < frameSeq && slots[idx].lastUsed < oldestSeq {
				oldestSeq = slots[idx].lastUsed
				oldestIdx = idx
				break
			}
		}
	}
	if oldestIdx < 0 {
		*evictHand = (start + win) % n
		return -1, false
	}
	*evictHand = (oldestIdx + 1) % n
	oldPath := slots[oldestIdx].path
	if oldPath != "" {
		delete(byPath, oldPath)
		a.evictCount++
	}
	slots[oldestIdx] = atlasTierSlot{path: path, lastUsed: frameSeq}
	byPath[path] = oldestIdx
	return oldestIdx, true
}

func (a *canvasAtlas) worker() {
	defer a.wg.Done()
	for {
		if job, ok := a.popJob(); ok {
			if !a.isJobStillWanted(job) {
				a.abandonJob(job)
				continue
			}
			img, cancelled := decodeImageSourceWithCheck(job.ctx, job.path, func() bool {
				return a.isJobStillWanted(job)
			})
			if cancelled {
				a.abandonJob(job)
				continue
			}
			a.completeDecode(job, img)
			continue
		}
		select {
		case <-a.stopCh:
			return
		case <-a.wakeCh:
		}
	}
}

func (a *canvasAtlas) completeDecode(job decodeJob, src image.Image) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.inFlight, job.path)
	if !a.isJobStillWantedLocked(job) {
		return
	}
	if src == nil {
		a.failedCount++
		if len(a.failed) > 4096 {
			clear(a.failed)
		}
		a.failed[job.path] = struct{}{}
		return
	}

	b := src.Bounds()
	srcW, srcH := b.Dx(), b.Dy()
	if srcW <= 0 || srcH <= 0 {
		return
	}
	aspect := float32(srcW) / float32(srcH)
	frame := a.curFrame
	if frame == 0 {
		frame = 1
	}

	var (
		decodedAny            bool
		loRGBA, hiRGBA        *image.RGBA
		loUVX, loUVY          float32
		hiUVX, hiUVY          float32
		hiFitW, hiFitH        int
	)
	if job.wantHi {
		hiRGBA, hiFitW, hiFitH, hiUVX, hiUVY = fitImageToTileWithDims(src, job.hiTile)
		if hiRGBA != nil {
			loRGBA, loUVX, loUVY = downsampleTileRGBA(hiRGBA, hiFitW, hiFitH, job.loTile)
		}
	} else {
		loRGBA, loUVX, loUVY = fitImageToTile(src, job.loTile)
	}

	if loRGBA != nil {
		loIdx, okLo := a.allocTierSlotLocked(true, job.path, frame)
		if okLo {
			a.loSlots[loIdx].resident = false
			a.loSlots[loIdx].uploading = true
			a.loSlots[loIdx].uvX = loUVX
			a.loSlots[loIdx].uvY = loUVY
			a.loSlots[loIdx].aspect = aspect
			a.loSlots[loIdx].lastUsed = frame
			a.metaByP[job.path] = atlasMeta{uvX: loUVX, uvY: loUVY, aspect: aspect}
			a.uploads = append(a.uploads, dirtyTileUpload{isLo: true, slot: loIdx, path: job.path, gen: job.gen, rgba: loRGBA})
			decodedAny = true
		} else {
			putTileRGBA(loRGBA)
		}
	}

	if job.wantHi && hiRGBA != nil {
		hiIdx, okHi := a.allocTierSlotLocked(false, job.path, frame)
		if okHi {
			a.hiSlots[hiIdx].resident = false
			a.hiSlots[hiIdx].uploading = true
			a.hiSlots[hiIdx].uvX = hiUVX
			a.hiSlots[hiIdx].uvY = hiUVY
			a.hiSlots[hiIdx].aspect = aspect
			a.hiSlots[hiIdx].lastUsed = frame
			a.metaByP[job.path] = atlasMeta{uvX: hiUVX, uvY: hiUVY, aspect: aspect}
			a.uploads = append(a.uploads, dirtyTileUpload{isLo: false, slot: hiIdx, path: job.path, gen: job.gen, rgba: hiRGBA})
			decodedAny = true
		} else {
			putTileRGBA(hiRGBA)
		}
	}
	if decodedAny {
		a.decodedCount++
	}
}

func (a *canvasAtlas) markUploadedLocked(done []dirtyTileUpload) {
	for _, u := range done {
		if u.gen != a.gen {
			continue
		}
		if u.isLo {
			if u.slot >= 0 && u.slot < len(a.loSlots) && a.loSlots[u.slot].path == u.path {
				a.loSlots[u.slot].uploading = false
				a.loSlots[u.slot].resident = true
			}
		} else {
			if u.slot >= 0 && u.slot < len(a.hiSlots) && a.hiSlots[u.slot].path == u.path {
				a.hiSlots[u.slot].uploading = false
				a.hiSlots[u.slot].resident = true
			}
		}
	}
}

func (a *canvasAtlas) FlushUploads(dev *gpu.Device, hiTex, loTex *gpu.Texture, budget int) (uploaded int, remaining bool) {
	if budget <= 0 {
		budget = atlasMaxUploadsPerFrame
	}
	a.mu.Lock()
	if a.uploadHead >= len(a.uploads) {
		if len(a.uploads) > 0 {
			a.uploads = a.uploads[:0]
			a.uploadHead = 0
		}
		a.mu.Unlock()
		return 0, false
	}
	batch := a.flushBatch[:0]
	var bytesUsed int64
	consumed := a.uploadHead
	for consumed < len(a.uploads) && len(batch) < budget {
		u := a.uploads[consumed]
		if len(batch) >= 4 && u.rgba != nil && bytesUsed+int64(len(u.rgba.Pix)) > atlasMaxUploadBytesPerFrame {
			break
		}
		consumed++
		if u.rgba == nil || u.gen != a.gen {
			putTileRGBA(u.rgba)
			continue
		}
		if a.activeFilterEnabled {
			if _, ok := a.activePaths[u.path]; !ok {
				a.dropUploadLocked(u)
				continue
			}
		}
		if u.isLo {
			if u.slot < 0 || u.slot >= len(a.loSlots) || a.loSlots[u.slot].path != u.path {
				putTileRGBA(u.rgba)
				continue
			}
		} else {
			if u.slot < 0 || u.slot >= len(a.hiSlots) || a.hiSlots[u.slot].path != u.path {
				putTileRGBA(u.rgba)
				continue
			}
		}
		bytesUsed += int64(len(u.rgba.Pix))
		batch = append(batch, u)
	}
	a.uploadHead = consumed
	if a.uploadHead >= len(a.uploads) {
		if cap(a.uploads) > 128 {
			a.uploads = nil
		} else {
			a.uploads = a.uploads[:0]
		}
		a.uploadHead = 0
	} else if a.uploadHead >= 64 && a.uploadHead*2 >= len(a.uploads) {
		n := copy(a.uploads, a.uploads[a.uploadHead:])
		a.uploads = a.uploads[:n]
		a.uploadHead = 0
	}
	remaining = a.uploadHead < len(a.uploads)
	hiGrid, hiTile := a.hiGrid, a.hiTile
	loGrid, loTile := a.loGrid, a.loTile
	a.flushBatch = batch
	done := a.flushDone[:0]
	shouldWake := len(a.pending) > 0 && len(a.uploads)-a.uploadHead < atlasMaxPendingUploads
	a.mu.Unlock()
	if shouldWake {
		select {
		case a.wakeCh <- struct{}{}:
		default:
		}
	}

	for _, u := range batch {
		if u.isLo {
			if loTex != nil {
				col := uint32(u.slot % loGrid)
				row := uint32(u.slot / loGrid)
				dev.WriteTextureRegion(gpu.TextureWrite{
					Texture: loTex,
					OriginX: col * uint32(loTile),
					OriginY: row * uint32(loTile),
					Width:   uint32(loTile),
					Height:  uint32(loTile),
				}, u.rgba.Pix, gpu.DataLayout{
					BytesPerRow:  uint32(u.rgba.Stride),
					RowsPerImage: uint32(loTile),
				})
				done = append(done, dirtyTileUpload{isLo: true, slot: u.slot, path: u.path, gen: u.gen})
				uploaded++
			}
		} else {
			if hiTex != nil {
				col := uint32(u.slot % hiGrid)
				row := uint32(u.slot / hiGrid)
				dev.WriteTextureRegion(gpu.TextureWrite{
					Texture: hiTex,
					OriginX: col * uint32(hiTile),
					OriginY: row * uint32(hiTile),
					Width:   uint32(hiTile),
					Height:  uint32(hiTile),
				}, u.rgba.Pix, gpu.DataLayout{
					BytesPerRow:  uint32(u.rgba.Stride),
					RowsPerImage: uint32(hiTile),
				})
				done = append(done, dirtyTileUpload{isLo: false, slot: u.slot, path: u.path, gen: u.gen})
				uploaded++
			}
		}
		putTileRGBA(u.rgba)
	}
	a.mu.Lock()
	if len(done) > 0 {
		a.markUploadedLocked(done)
	}
	clear(batch)
	a.flushBatch = batch[:0]
	a.flushDone = done[:0]
	a.mu.Unlock()
	return uploaded, remaining
}

func decodeImageSource(path string) image.Image {
	img, _ := decodeImageSourceWithCheck(nil, path, nil)
	return img
}

func decodeImageSourceWithCheck(ctx context.Context, path string, stillWanted func() bool) (image.Image, bool) {
	if stillWanted != nil && !stillWanted() {
		return nil, true
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, path, nil)
		if err != nil {
			return nil, false
		}
		resp, err := atlasHTTPClient.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, true
			}
			return nil, false
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, false
		}
		if stillWanted != nil && !stillWanted() {
			return nil, true
		}
		img, _, err := image.Decode(resp.Body)
		if err != nil {
			if ctx.Err() != nil {
				return nil, true
			}
			return nil, false
		}
		return img, false
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	if stillWanted != nil && !stillWanted() {
		return nil, true
	}
	largeDecode := false
	if cfg, _, cfgErr := image.DecodeConfig(f); cfgErr == nil && cfg.Width > 0 && cfg.Height > 0 {
		pixels := int64(cfg.Width) * int64(cfg.Height)
		if pixels > atlasMaxDecodePixels {
			return nil, false
		}
		largeDecode = pixels > atlasLargeImagePixels
	}
	if _, seekErr := f.Seek(0, io.SeekStart); seekErr != nil {
		return nil, false
	}
	if largeDecode {
		select {
		case atlasLargeDecodeSem <- struct{}{}:
			defer func() { <-atlasLargeDecodeSem }()
		case <-ctx.Done():
			return nil, true
		}
		if stillWanted != nil && !stillWanted() {
			return nil, true
		}
	}
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, false
	}
	return img, false
}

func fitTileDims(srcW, srcH, tileSize int) (fitW, fitH int, uvX, uvY float32) {
	if srcW <= 0 || srcH <= 0 || tileSize <= 0 {
		return tileSize, tileSize, 1, 1
	}
	if srcW >= srcH {
		fitW = tileSize
		fitH = max(1, int(math.Round(float64(tileSize)*float64(srcH)/float64(srcW))))
	} else {
		fitH = tileSize
		fitW = max(1, int(math.Round(float64(tileSize)*float64(srcW)/float64(srcH))))
	}
	if fitW > tileSize {
		fitW = tileSize
	}
	if fitH > tileSize {
		fitH = tileSize
	}
	return fitW, fitH, float32(fitW) / float32(tileSize), float32(fitH) / float32(tileSize)
}

func padTileEdges(dp []uint8, dStride, fitW, fitH, tileSize int) {
	if fitW < tileSize {
		for y := range fitH {
			srcOff := y*dStride + (fitW-1)*4
			dstOff := srcOff + 4
			dp[dstOff] = dp[srcOff]
			dp[dstOff+1] = dp[srcOff+1]
			dp[dstOff+2] = dp[srcOff+2]
			dp[dstOff+3] = dp[srcOff+3]
		}
	}
	if fitH < tileSize {
		limX := min(tileSize, fitW+1)
		srcRow := (fitH - 1) * dStride
		dstRow := fitH * dStride
		copy(dp[dstRow:dstRow+limX*4], dp[srcRow:srcRow+limX*4])
	}
}

func ycbcrToRGB(y, cb, cr uint8) (uint8, uint8, uint8) {
	yy1 := int32(y) * 0x10101
	cb1 := int32(cb) - 128
	cr1 := int32(cr) - 128
	r := (yy1 + 91881*cr1) >> 16
	g := (yy1 - 22554*cb1 - 46802*cr1) >> 16
	b := (yy1 + 116130*cb1) >> 16
	if uint32(r)&^0xff != 0 {
		if r < 0 {
			r = 0
		} else {
			r = 255
		}
	}
	if uint32(g)&^0xff != 0 {
		if g < 0 {
			g = 0
		} else {
			g = 255
		}
	}
	if uint32(b)&^0xff != 0 {
		if b < 0 {
			b = 0
		} else {
			b = 255
		}
	}
	return uint8(r), uint8(g), uint8(b)
}

func downsampleTileRGBA(src *image.RGBA, srcW, srcH, dstTileSize int) (*image.RGBA, float32, float32) {
	if src == nil || srcW <= 0 || srcH <= 0 || dstTileSize <= 0 {
		return nil, 1, 1
	}
	fitW, fitH, uvX, uvY := fitTileDims(srcW, srcH, dstTileSize)
	dst := getTileRGBA(dstTileSize)
	sp := src.Pix
	sStride := src.Stride
	dp := dst.Pix
	dStride := dst.Stride

	for y := range fitH {
		y0 := (y * srcH) / fitH
		y1 := ((y + 1) * srcH) / fitH
		if y1 <= y0 {
			y1 = min(srcH, y0+1)
		}
		dOff := y * dStride
		for x := range fitW {
			x0 := (x * srcW) / fitW
			x1 := ((x + 1) * srcW) / fitW
			if x1 <= x0 {
				x1 = min(srcW, x0+1)
			}
			var sr, sg, sb, sa, cnt uint32
			for sy := y0; sy < y1; sy++ {
				rowOff := sy * sStride
				for sx := x0; sx < x1; sx++ {
					off := rowOff + sx*4
					sr += uint32(sp[off])
					sg += uint32(sp[off+1])
					sb += uint32(sp[off+2])
					sa += uint32(sp[off+3])
					cnt++
				}
			}
			dp[dOff] = uint8(sr / cnt)
			dp[dOff+1] = uint8(sg / cnt)
			dp[dOff+2] = uint8(sb / cnt)
			dp[dOff+3] = uint8(sa / cnt)
			dOff += 4
		}
	}
	padTileEdges(dp, dStride, fitW, fitH, dstTileSize)
	return dst, uvX, uvY
}

func fitImageToTile(src image.Image, tileSize int) (*image.RGBA, float32, float32) {
	img, _, _, uvX, uvY := fitImageToTileWithDims(src, tileSize)
	return img, uvX, uvY
}

func fitImageToTileWithDims(src image.Image, tileSize int) (*image.RGBA, int, int, float32, float32) {
	b := src.Bounds()
	srcW, srcH := b.Dx(), b.Dy()
	if srcW <= 0 || srcH <= 0 || tileSize <= 0 {
		return nil, 0, 0, 1, 1
	}
	fitW, fitH, uvX, uvY := fitTileDims(srcW, srcH, tileSize)
	dst := getTileRGBA(tileSize)
	dp := dst.Pix
	dStride := dst.Stride
	stepX := (srcW << 16) / fitW

	switch s := src.(type) {
	case *image.RGBA:
		sp := s.Pix
		sStride := s.Stride
		for y := range fitH {
			sy := (y * srcH) / fitH
			sRow := sp[sy*sStride:]
			dOff := y * dStride
			fx := 0
			for range fitW {
				sx := (fx >> 16) * 4
				dp[dOff] = sRow[sx]
				dp[dOff+1] = sRow[sx+1]
				dp[dOff+2] = sRow[sx+2]
				dp[dOff+3] = sRow[sx+3]
				dOff += 4
				fx += stepX
			}
		}
	case *image.NRGBA:
		sp := s.Pix
		sStride := s.Stride
		for y := range fitH {
			sy := (y * srcH) / fitH
			sRow := sp[sy*sStride:]
			dOff := y * dStride
			fx := 0
			for range fitW {
				sx := (fx >> 16) * 4
				a := uint32(sRow[sx+3])
				dp[dOff] = uint8((uint32(sRow[sx]) * a) / 255)
				dp[dOff+1] = uint8((uint32(sRow[sx+1]) * a) / 255)
				dp[dOff+2] = uint8((uint32(sRow[sx+2]) * a) / 255)
				dp[dOff+3] = uint8(a)
				dOff += 4
				fx += stepX
			}
		}
	case *image.YCbCr:
		minX := b.Min.X
		minY := b.Min.Y
		rectMinX := s.Rect.Min.X
		rectMinY := s.Rect.Min.Y
		yPix, cbPix, crPix := s.Y, s.Cb, s.Cr
		yStride, cStride := s.YStride, s.CStride
		switch s.SubsampleRatio {
		case image.YCbCrSubsampleRatio420:
			cBaseX := rectMinX / 2
			cBaseY := rectMinY / 2
			for y := range fitH {
				sy := minY + (y*srcH)/fitH
				yi := (sy - rectMinY) * yStride
				ciBase := (sy/2 - cBaseY) * cStride
				dOff := y * dStride
				fx := 0
				for range fitW {
					sx := minX + (fx >> 16)
					ci := ciBase + (sx/2 - cBaseX)
					r, g, bl := ycbcrToRGB(yPix[yi+sx-rectMinX], cbPix[ci], crPix[ci])
					dp[dOff] = r
					dp[dOff+1] = g
					dp[dOff+2] = bl
					dp[dOff+3] = 255
					dOff += 4
					fx += stepX
				}
			}
		case image.YCbCrSubsampleRatio422:
			cBaseX := rectMinX / 2
			for y := range fitH {
				sy := minY + (y*srcH)/fitH
				yi := (sy - rectMinY) * yStride
				ciBase := (sy - rectMinY) * cStride
				dOff := y * dStride
				fx := 0
				for range fitW {
					sx := minX + (fx >> 16)
					ci := ciBase + (sx/2 - cBaseX)
					r, g, bl := ycbcrToRGB(yPix[yi+sx-rectMinX], cbPix[ci], crPix[ci])
					dp[dOff] = r
					dp[dOff+1] = g
					dp[dOff+2] = bl
					dp[dOff+3] = 255
					dOff += 4
					fx += stepX
				}
			}
		case image.YCbCrSubsampleRatio444:
			for y := range fitH {
				sy := minY + (y*srcH)/fitH
				yi := (sy - rectMinY) * yStride
				ciBase := (sy - rectMinY) * cStride
				dOff := y * dStride
				fx := 0
				for range fitW {
					sx := minX + (fx >> 16)
					offX := sx - rectMinX
					ci := ciBase + offX
					r, g, bl := ycbcrToRGB(yPix[yi+offX], cbPix[ci], crPix[ci])
					dp[dOff] = r
					dp[dOff+1] = g
					dp[dOff+2] = bl
					dp[dOff+3] = 255
					dOff += 4
					fx += stepX
				}
			}
		default:
			for y := range fitH {
				sy := minY + (y*srcH)/fitH
				yi := (sy - rectMinY) * yStride
				var ciBase int
				switch s.SubsampleRatio {
				case image.YCbCrSubsampleRatio440, image.YCbCrSubsampleRatio410:
					ciBase = (sy/2 - rectMinY/2) * cStride
				default:
					ciBase = (sy - rectMinY) * cStride
				}
				dOff := y * dStride
				fx := 0
				for range fitW {
					sx := minX + (fx >> 16)
					var ci int
					switch s.SubsampleRatio {
					case image.YCbCrSubsampleRatio440:
						ci = ciBase + (sx - rectMinX)
					case image.YCbCrSubsampleRatio411, image.YCbCrSubsampleRatio410:
						ci = ciBase + (sx/4 - rectMinX/4)
					default:
						ci = ciBase + (sx - rectMinX)
					}
					r, g, bl := ycbcrToRGB(yPix[yi+sx-rectMinX], cbPix[ci], crPix[ci])
					dp[dOff] = r
					dp[dOff+1] = g
					dp[dOff+2] = bl
					dp[dOff+3] = 255
					dOff += 4
					fx += stepX
				}
			}
		}
	case *image.Gray:
		sp := s.Pix
		sStride := s.Stride
		for y := range fitH {
			sy := (y * srcH) / fitH
			sRow := sp[sy*sStride:]
			dOff := y * dStride
			fx := 0
			for range fitW {
				v := sRow[fx>>16]
				dp[dOff] = v
				dp[dOff+1] = v
				dp[dOff+2] = v
				dp[dOff+3] = 255
				dOff += 4
				fx += stepX
			}
		}
	default:
		for y := range fitH {
			sy := b.Min.Y + (y*srcH)/fitH
			dOff := y * dStride
			fx := 0
			for range fitW {
				sx := b.Min.X + (fx >> 16)
				c := color.RGBAModel.Convert(src.At(sx, sy)).(color.RGBA)
				dp[dOff] = c.R
				dp[dOff+1] = c.G
				dp[dOff+2] = c.B
				dp[dOff+3] = c.A
				dOff += 4
				fx += stepX
			}
		}
	}

	padTileEdges(dp, dStride, fitW, fitH, tileSize)
	return dst, fitW, fitH, uvX, uvY
}
