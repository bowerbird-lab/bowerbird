package gallery

import (
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/gpu"
	_ "golang.org/x/image/webp"
)

const (
	atlasLoGridBig = 64
	atlasLoGridMid = 32
	atlasLoTile    = 64
	atlasHiGrid    = 16
	atlasHiTileBig = 256
	atlasHiTileMid = 128

	atlasMaxUploadsPerFrame = 32
)

var atlasHTTPClient = &http.Client{Timeout: 8 * time.Second}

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
}

type atlasStats struct {
	stopped     bool
	gen         uint64
	hiUsed      int
	hiCap       int
	loUsed      int
	loCap       int
	pending     int
	inFlight    int
	uploads     int
	uploadBytes int64
	failed      int
	decoded     uint64
	decodeFails uint64
	evictions   uint64
}

type canvasAtlas struct {
	mu sync.Mutex

	hiGrid int
	hiTile int
	loGrid int
	loTile int

	hiSlots []atlasTierSlot
	loSlots []atlasTierSlot
	hiByP   map[string]int
	loByP   map[string]int
	metaByP map[string]atlasMeta

	inFlight     map[string]bool
	failed       map[string]struct{}
	curFrame     uint64
	gen          uint64
	decodedCount uint64
	failedCount  uint64
	evictCount   uint64
	uploads      []dirtyTileUpload
	pending      []decodeJob
	pendingIdx   map[string]int

	wakeCh  chan struct{}
	stopCh  chan struct{}
	stopped bool
	wg      sync.WaitGroup
}

func (a *canvasAtlas) startWorkersLocked() {
	workers := min(6, max(2, runtime.NumCPU()))
	a.wg.Add(workers)
	for range workers {
		go a.worker()
	}
}

func newCanvasAtlas() *canvasAtlas {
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
	a.gen++
	a.startWorkersLocked()
}

func (a *canvasAtlas) Stats() atlasStats {
	a.mu.Lock()
	defer a.mu.Unlock()
	var uploadBytes int64
	for _, u := range a.uploads {
		if u.rgba != nil {
			uploadBytes += int64(len(u.rgba.Pix))
		}
	}
	return atlasStats{
		stopped:     a.stopped,
		gen:         a.gen,
		hiUsed:      len(a.hiByP),
		hiCap:       len(a.hiSlots),
		loUsed:      len(a.loByP),
		loCap:       len(a.loSlots),
		pending:     len(a.pending),
		inFlight:    len(a.inFlight),
		uploads:     len(a.uploads),
		uploadBytes: uploadBytes,
		failed:      len(a.failed),
		decoded:     a.decodedCount,
		decodeFails: a.failedCount,
		evictions:   a.evictCount,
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
	for i := range a.hiSlots {
		a.hiSlots[i] = atlasTierSlot{}
	}
	for i := range a.loSlots {
		a.loSlots[i] = atlasTierSlot{}
	}
	clear(a.hiByP)
	clear(a.loByP)
	clear(a.metaByP)
	clear(a.inFlight)
	clear(a.failed)
	clear(a.pendingIdx)
	a.pending = a.pending[:0]
	a.curFrame = 0
	a.uploads = a.uploads[:0]
}

func (a *canvasAtlas) Close() {
	a.mu.Lock()
	if a.stopped {
		a.mu.Unlock()
		return
	}
	a.stopped = true
	close(a.stopCh)
	a.mu.Unlock()
	a.wg.Wait()
}

func (a *canvasAtlas) lookupLocked(path string, frameSeq uint64) tileHandle {
	if frameSeq > a.curFrame {
		a.curFrame = frameSeq
	}
	var h tileHandle
	_, h.failed = a.failed[path]
	if m, ok := a.metaByP[path]; ok {
		h.uvX = m.uvX
		h.uvY = m.uvY
		h.aspect = m.aspect
	}
	if loIdx, ok := a.loByP[path]; ok {
		sl := &a.loSlots[loIdx]
		sl.lastUsed = frameSeq
		h.loSlot = loIdx
		if sl.resident {
			h.hasLo = true
			h.uvX = sl.uvX
			h.uvY = sl.uvY
			h.aspect = sl.aspect
		} else if sl.uploading {
			h.loading = true
		}
	}
	if hiIdx, ok := a.hiByP[path]; ok {
		sl := &a.hiSlots[hiIdx]
		sl.lastUsed = frameSeq
		h.hiSlot = hiIdx
		if sl.resident {
			h.hasHi = true
			h.uvX = sl.uvX
			h.uvY = sl.uvY
			h.aspect = sl.aspect
		} else if sl.uploading {
			h.loading = true
		}
	}
	h.ready = h.hasHi || h.hasLo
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
	if path == "" {
		return tileHandle{}
	}
	a.mu.Lock()
	defer a.mu.Unlock()

	h := a.lookupLocked(path, frameSeq)
	loUploading := false
	if loIdx, ok := a.loByP[path]; ok {
		loUploading = a.loSlots[loIdx].uploading
	}
	hiUploading := false
	if hiIdx, ok := a.hiByP[path]; ok {
		hiUploading = a.hiSlots[hiIdx].uploading
	}
	needLo := !h.hasLo && !loUploading
	needHi := wantHi && !h.hasHi && !hiUploading
	if (needLo || needHi) && !a.stopped {
		if _, bad := a.failed[path]; !bad {
			if a.inFlight[path] {
				h.loading = true
			} else if idx, ok := a.pendingIdx[path]; ok {
				a.pending[idx].lastFrame = frameSeq
				if needHi {
					a.pending[idx].wantHi = true
				}
				h.loading = true
			} else {
				a.pendingIdx[path] = len(a.pending)
				a.pending = append(a.pending, decodeJob{
					path:      path,
					wantHi:    needHi,
					hiTile:    a.hiTile,
					loTile:    a.loTile,
					lastFrame: frameSeq,
					gen:       a.gen,
				})
				h.loading = true
				select {
				case a.wakeCh <- struct{}{}:
				default:
				}
			}
		}
	}
	return h
}

func (a *canvasAtlas) popJob() (decodeJob, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()

	w := 0
	for i := range a.pending {
		j := a.pending[i]
		if a.curFrame > j.lastFrame+12 {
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
	bestFrame := a.pending[0].lastFrame
	for i := 1; i < len(a.pending); i++ {
		if a.pending[i].lastFrame > bestFrame {
			best = i
			bestFrame = a.pending[i].lastFrame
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

func (a *canvasAtlas) worker() {
	defer a.wg.Done()
	for {
		if job, ok := a.popJob(); ok {
			img := decodeImageSource(job.path)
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
	if a.stopped || job.gen != a.gen {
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

	var decodedAny bool
	loRGBA, loUVX, loUVY := fitImageToTile(src, job.loTile)
	loIdx, okLo := a.allocSlotLocked(a.loSlots, a.loByP, job.path, frame)
	if okLo && loRGBA != nil {
		a.loSlots[loIdx].resident = false
		a.loSlots[loIdx].uploading = true
		a.loSlots[loIdx].uvX = loUVX
		a.loSlots[loIdx].uvY = loUVY
		a.loSlots[loIdx].aspect = aspect
		a.loSlots[loIdx].lastUsed = frame
		a.metaByP[job.path] = atlasMeta{uvX: loUVX, uvY: loUVY, aspect: aspect}
		a.uploads = append(a.uploads, dirtyTileUpload{isLo: true, slot: loIdx, path: job.path, gen: job.gen, rgba: loRGBA})
		decodedAny = true
	}

	if job.wantHi {
		hiRGBA, hiUVX, hiUVY := fitImageToTile(src, job.hiTile)
		hiIdx, okHi := a.allocSlotLocked(a.hiSlots, a.hiByP, job.path, frame)
		if okHi && hiRGBA != nil {
			a.hiSlots[hiIdx].resident = false
			a.hiSlots[hiIdx].uploading = true
			a.hiSlots[hiIdx].uvX = hiUVX
			a.hiSlots[hiIdx].uvY = hiUVY
			a.hiSlots[hiIdx].aspect = aspect
			a.hiSlots[hiIdx].lastUsed = frame
			a.metaByP[job.path] = atlasMeta{uvX: hiUVX, uvY: hiUVY, aspect: aspect}
			a.uploads = append(a.uploads, dirtyTileUpload{isLo: false, slot: hiIdx, path: job.path, gen: job.gen, rgba: hiRGBA})
			decodedAny = true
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
	if len(a.uploads) == 0 {
		a.mu.Unlock()
		return 0, false
	}
	batch := make([]dirtyTileUpload, 0, min(budget, len(a.uploads)))
	consumed := 0
	for consumed < len(a.uploads) && len(batch) < budget {
		u := a.uploads[consumed]
		consumed++
		if u.rgba == nil || u.gen != a.gen {
			continue
		}
		if u.isLo {
			if u.slot < 0 || u.slot >= len(a.loSlots) || a.loSlots[u.slot].path != u.path {
				continue
			}
		} else {
			if u.slot < 0 || u.slot >= len(a.hiSlots) || a.hiSlots[u.slot].path != u.path {
				continue
			}
		}
		batch = append(batch, u)
	}
	copy(a.uploads, a.uploads[consumed:])
	a.uploads = a.uploads[:len(a.uploads)-consumed]
	remaining = len(a.uploads) > 0
	hiGrid, hiTile := a.hiGrid, a.hiTile
	loGrid, loTile := a.loGrid, a.loTile
	a.mu.Unlock()

	done := make([]dirtyTileUpload, 0, len(batch))
	for _, u := range batch {
		if u.isLo {
			if loTex == nil {
				continue
			}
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
			done = append(done, u)
			uploaded++
		} else {
			if hiTex == nil {
				continue
			}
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
			done = append(done, u)
			uploaded++
		}
	}
	if len(done) > 0 {
		a.mu.Lock()
		a.markUploadedLocked(done)
		a.mu.Unlock()
	}
	return uploaded, remaining
}

func decodeImageSource(path string) image.Image {
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		resp, err := atlasHTTPClient.Get(path)
		if err != nil {
			return nil
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil
		}
		img, _, err := image.Decode(resp.Body)
		if err != nil {
			return nil
		}
		return img
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil
	}
	return img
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

func fitImageToTile(src image.Image, tileSize int) (*image.RGBA, float32, float32) {
	b := src.Bounds()
	srcW, srcH := b.Dx(), b.Dy()
	if srcW <= 0 || srcH <= 0 || tileSize <= 0 {
		return nil, 1, 1
	}
	fitW, fitH, uvX, uvY := fitTileDims(srcW, srcH, tileSize)
	dst := image.NewRGBA(image.Rect(0, 0, tileSize, tileSize))
	dp := dst.Pix
	dStride := dst.Stride

	switch s := src.(type) {
	case *image.RGBA:
		sp := s.Pix
		sStride := s.Stride
		for y := range fitH {
			sy := (y * srcH) / fitH
			sRow := sp[sy*sStride:]
			dOff := y * dStride
			for x := range fitW {
				sx := ((x * srcW) / fitW) * 4
				dp[dOff] = sRow[sx]
				dp[dOff+1] = sRow[sx+1]
				dp[dOff+2] = sRow[sx+2]
				dp[dOff+3] = sRow[sx+3]
				dOff += 4
			}
		}
	case *image.NRGBA:
		sp := s.Pix
		sStride := s.Stride
		for y := range fitH {
			sy := (y * srcH) / fitH
			sRow := sp[sy*sStride:]
			dOff := y * dStride
			for x := range fitW {
				sx := ((x * srcW) / fitW) * 4
				a := uint32(sRow[sx+3])
				dp[dOff] = uint8((uint32(sRow[sx]) * a) / 255)
				dp[dOff+1] = uint8((uint32(sRow[sx+1]) * a) / 255)
				dp[dOff+2] = uint8((uint32(sRow[sx+2]) * a) / 255)
				dp[dOff+3] = uint8(a)
				dOff += 4
			}
		}
	case *image.YCbCr:
		for y := range fitH {
			sy := b.Min.Y + (y*srcH)/fitH
			yi := (sy - s.Rect.Min.Y) * s.YStride
			var ciBase int
			switch s.SubsampleRatio {
			case image.YCbCrSubsampleRatio444:
				ciBase = (sy - s.Rect.Min.Y) * s.CStride
			case image.YCbCrSubsampleRatio422:
				ciBase = (sy - s.Rect.Min.Y) * s.CStride
			case image.YCbCrSubsampleRatio420:
				ciBase = ((sy / 2) - (s.Rect.Min.Y / 2)) * s.CStride
			case image.YCbCrSubsampleRatio440:
				ciBase = ((sy / 2) - (s.Rect.Min.Y / 2)) * s.CStride
			case image.YCbCrSubsampleRatio411:
				ciBase = (sy - s.Rect.Min.Y) * s.CStride
			case image.YCbCrSubsampleRatio410:
				ciBase = ((sy / 2) - (s.Rect.Min.Y / 2)) * s.CStride
			default:
				ciBase = (sy - s.Rect.Min.Y) * s.CStride
			}
			dOff := y * dStride
			for x := range fitW {
				sx := b.Min.X + (x*srcW)/fitW
				yy := s.Y[yi+(sx-s.Rect.Min.X)]
				var ci int
				switch s.SubsampleRatio {
				case image.YCbCrSubsampleRatio444, image.YCbCrSubsampleRatio440:
					ci = ciBase + (sx - s.Rect.Min.X)
				case image.YCbCrSubsampleRatio422, image.YCbCrSubsampleRatio420:
					ci = ciBase + (sx/2 - s.Rect.Min.X/2)
				case image.YCbCrSubsampleRatio411, image.YCbCrSubsampleRatio410:
					ci = ciBase + (sx/4 - s.Rect.Min.X/4)
				default:
					ci = ciBase + (sx - s.Rect.Min.X)
				}
				r, g, bl := color.YCbCrToRGB(yy, s.Cb[ci], s.Cr[ci])
				dp[dOff] = r
				dp[dOff+1] = g
				dp[dOff+2] = bl
				dp[dOff+3] = 255
				dOff += 4
			}
		}
	case *image.Gray:
		sp := s.Pix
		sStride := s.Stride
		for y := range fitH {
			sy := (y * srcH) / fitH
			sRow := sp[sy*sStride:]
			dOff := y * dStride
			for x := range fitW {
				v := sRow[(x*srcW)/fitW]
				dp[dOff] = v
				dp[dOff+1] = v
				dp[dOff+2] = v
				dp[dOff+3] = 255
				dOff += 4
			}
		}
	default:
		for y := range fitH {
			sy := b.Min.Y + (y*srcH)/fitH
			dOff := y * dStride
			for x := range fitW {
				sx := b.Min.X + (x*srcW)/fitW
				c := color.RGBAModel.Convert(src.At(sx, sy)).(color.RGBA)
				dp[dOff] = c.R
				dp[dOff+1] = c.G
				dp[dOff+2] = c.B
				dp[dOff+3] = c.A
				dOff += 4
			}
		}
	}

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
	return dst, uvX, uvY
}
