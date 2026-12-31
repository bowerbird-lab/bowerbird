package gallery

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"testing"
)

func TestFitTileDimsAspectPreserving(t *testing.T) {
	w, h, ux, uy := fitTileDims(800, 400, 256)
	if w != 256 || h != 128 {
		t.Fatalf("landscape fit = %dx%d, want 256x128", w, h)
	}
	if math.Abs(float64(ux-1.0)) > 1e-5 || math.Abs(float64(uy-0.5)) > 1e-5 {
		t.Fatalf("landscape uv = (%v,%v), want (1,0.5)", ux, uy)
	}

	w, h, ux, uy = fitTileDims(300, 600, 64)
	if w != 32 || h != 64 {
		t.Fatalf("portrait fit = %dx%d, want 32x64", w, h)
	}
	if math.Abs(float64(ux-0.5)) > 1e-5 || math.Abs(float64(uy-1.0)) > 1e-5 {
		t.Fatalf("portrait uv = (%v,%v), want (0.5,1)", ux, uy)
	}

	src := image.NewRGBA(image.Rect(0, 0, 100, 50))
	src.SetRGBA(99, 25, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	tile, _, _ := fitImageToTile(src, 64)
	if tile == nil || tile.Bounds().Dx() != 64 || tile.Bounds().Dy() != 64 {
		t.Fatalf("unexpected tile bounds")
	}
}

func TestAtlasViewportPinnedLRU(t *testing.T) {
	a := newCanvasAtlas()
	defer a.Close()

	a.mu.Lock()
	slots := make([]atlasTierSlot, 2)
	byP := make(map[string]int)
	i0, ok0 := a.allocSlotLocked(slots, byP, "p0", 10)
	i1, ok1 := a.allocSlotLocked(slots, byP, "p1", 10)
	if !ok0 || !ok1 || i0 == i1 {
		a.mu.Unlock()
		t.Fatalf("initial alloc failed")
	}
	if _, ok := a.allocSlotLocked(slots, byP, "p2", 10); ok {
		a.mu.Unlock()
		t.Fatalf("expected pinned frame slots not to be evicted mid-frame")
	}
	slots[0].lastUsed = 5
	i2, ok2 := a.allocSlotLocked(slots, byP, "p2", 10)
	a.mu.Unlock()
	if !ok2 || i2 != 0 {
		t.Fatalf("expected oldest slot 0 evicted on next frame, got idx=%d ok=%v", i2, ok2)
	}
}

func TestAtlasCompleteDecodeEvictsOffscreenSlots(t *testing.T) {
	a := newCanvasAtlas()
	defer a.Close()

	a.mu.Lock()
	a.hiSlots = make([]atlasTierSlot, 2)
	a.loSlots = make([]atlasTierSlot, 2)
	a.curFrame = 1
	a.mu.Unlock()

	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	a.completeDecode(decodeJob{path: "a", wantHi: true, hiTile: 16, loTile: 16}, img)
	a.completeDecode(decodeJob{path: "b", wantHi: true, hiTile: 16, loTile: 16}, img)

	a.mu.Lock()
	a.curFrame = 2
	a.hiSlots[1].lastUsed = 2
	a.loSlots[1].lastUsed = 2
	a.mu.Unlock()

	a.completeDecode(decodeJob{path: "c", wantHi: true, hiTile: 16, loTile: 16}, img)

	a.mu.Lock()
	_, hasA := a.hiByP["a"]
	_, hasB := a.hiByP["b"]
	_, hasC := a.hiByP["c"]
	a.mu.Unlock()

	if hasA || !hasB || !hasC {
		t.Fatalf("expected off-screen slot 'a' evicted and 'b','c' retained; hasA=%v hasB=%v hasC=%v", hasA, hasB, hasC)
	}
}

func TestAtlasPriorityQueueDropsStaleJobsAndFastSamplesYCbCr(t *testing.T) {
	a := newCanvasAtlas()
	defer a.Close()

	a.mu.Lock()
	a.curFrame = 20
	a.pending = []decodeJob{
		{path: "stale", lastFrame: 2},
		{path: "mid", lastFrame: 19},
		{path: "newest", lastFrame: 20},
	}
	a.pendingIdx = map[string]int{"stale": 0, "mid": 1, "newest": 2}
	a.mu.Unlock()

	j, ok := a.popJob()
	if !ok || j.path != "newest" {
		t.Fatalf("expected newest job popped first, got %+v ok=%v", j, ok)
	}
	a.mu.Lock()
	_, hasStale := a.pendingIdx["stale"]
	a.mu.Unlock()
	if hasStale {
		t.Fatalf("expected stale job dropped")
	}

	yc := image.NewYCbCr(image.Rect(0, 0, 16, 16), image.YCbCrSubsampleRatio420)
	for i := range yc.Y {
		yc.Y[i] = 200
	}
	for i := range yc.Cb {
		yc.Cb[i] = 128
		yc.Cr[i] = 128
	}
	tile, ux, uy := fitImageToTile(yc, 32)
	if tile == nil || ux != 1 || uy != 1 {
		t.Fatalf("unexpected YCbCr tile result: nil=%v uv=(%v,%v)", tile == nil, ux, uy)
	}
	if px := tile.RGBAAt(0, 0); px.A != 255 || px.R < 180 {
		t.Fatalf("unexpected YCbCr sampled pixel: %+v", px)
	}
}

func TestAtlasConfigureLoCapacity(t *testing.T) {
	a := newCanvasAtlas()
	defer a.Close()

	a.ConfigureForDevice(4096)
	wantBig := atlasLoGridBig * atlasLoGridBig
	if cap4k := a.LoCapacity(); cap4k != wantBig {
		t.Fatalf("LoCapacity(4096) = %d, want %d", cap4k, wantBig)
	}
	a.ConfigureForDevice(2048)
	wantMid := atlasLoGridMid * atlasLoGridMid
	if cap2k := a.LoCapacity(); cap2k != wantMid {
		t.Fatalf("LoCapacity(2048) = %d, want %d", cap2k, wantMid)
	}
}

func TestAtlasResetGPUStateKeepsWorkersAliveAndEnsureRunningRestarts(t *testing.T) {
	a := newCanvasAtlas()
	defer a.Close()

	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i] = 100
		img.Pix[i+1] = 150
		img.Pix[i+2] = 200
		img.Pix[i+3] = 255
	}

	a.completeDecode(decodeJob{path: "p1", wantHi: true, hiTile: 64, loTile: 32, lastFrame: 1, gen: a.gen}, img)
	st := a.Stats()
	if st.decoded != 1 || st.uploads != 2 || st.uploadBytes <= 0 || st.hiUsed != 1 || st.loUsed != 1 {
		t.Fatalf("unexpected stats before reset: %+v", st)
	}
	prevGen := st.gen

	a.ResetGPUState()
	st = a.Stats()
	if st.stopped || st.gen <= prevGen || st.uploads != 0 || st.hiUsed != 0 || st.loUsed != 0 {
		t.Fatalf("unexpected stats after ResetGPUState: %+v", st)
	}

	a.completeDecode(decodeJob{path: "stale", wantHi: false, hiTile: 64, loTile: 32, lastFrame: 2, gen: prevGen}, img)
	if st = a.Stats(); st.uploads != 0 || st.loUsed != 0 {
		t.Fatalf("expected stale pre-reset decode dropped, got %+v", st)
	}

	a.completeDecode(decodeJob{path: "p2", wantHi: false, hiTile: 64, loTile: 32, lastFrame: 3, gen: st.gen}, img)
	if st = a.Stats(); st.uploads != 1 || st.loUsed != 1 {
		t.Fatalf("expected post-reset decode accepted, got %+v", st)
	}

	a.Close()
	if !a.Stats().stopped {
		t.Fatalf("expected stopped=true after Close")
	}
	a.EnsureRunning()
	st = a.Stats()
	if st.stopped {
		t.Fatalf("expected stopped=false after EnsureRunning")
	}
	a.completeDecode(decodeJob{path: "p3", wantHi: false, hiTile: 64, loTile: 32, lastFrame: 4, gen: st.gen}, img)
	if st = a.Stats(); st.loUsed != 2 {
		t.Fatalf("expected decode accepted after EnsureRunning, got %+v", st)
	}
}

func TestAtlasResidentWaitsForUploadAndAvoidsDuplicateDecode(t *testing.T) {
	a := newCanvasAtlas()
	defer a.Close()

	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	a.completeDecode(decodeJob{path: "img-1", wantHi: true, hiTile: 32, loTile: 16, lastFrame: 1, gen: a.gen}, img)

	h := a.Peek("img-1", 2)
	if h.ready || h.hasLo || h.hasHi || !h.loading {
		t.Fatalf("expected decoded-but-not-uploaded tile to be loading and not ready, got %+v", h)
	}

	th := a.Touch("img-1", 3, true)
	if th.ready || !th.loading {
		t.Fatalf("expected Touch while uploading to remain loading and not ready, got %+v", th)
	}
	a.mu.Lock()
	pendingLen := len(a.pending)
	uploads := append([]dirtyTileUpload(nil), a.uploads...)
	a.mu.Unlock()
	if pendingLen != 0 {
		t.Fatalf("expected Touch not to re-queue uploading tile, got pending=%d", pendingLen)
	}

	a.mu.Lock()
	a.markUploadedLocked(uploads)
	a.mu.Unlock()

	h = a.Peek("img-1", 4)
	if !h.ready || !h.hasLo || !h.hasHi || h.loading {
		t.Fatalf("expected tile ready after upload commit, got %+v", h)
	}
}

func TestAtlasResolveFrameBatchCacheHitAndPool(t *testing.T) {
	a := newCanvasAtlas()
	defer a.Close()

	yc := image.NewYCbCr(image.Rect(0, 0, 128, 64), image.YCbCrSubsampleRatio420)
	for i := range yc.Y {
		yc.Y[i] = 180
	}
	for i := range yc.Cb {
		yc.Cb[i] = 128
		yc.Cr[i] = 128
	}
	a.completeDecode(decodeJob{path: "batch-1", wantHi: true, hiTile: 128, loTile: 64, lastFrame: 1, gen: a.gen}, yc)
	a.mu.Lock()
	uploads := append([]dirtyTileUpload(nil), a.uploads[a.uploadHead:]...)
	a.markUploadedLocked(uploads)
	a.mu.Unlock()
	for _, u := range uploads {
		putTileRGBA(u.rgba)
	}

	node := &cardSceneNode{id: "n1", index: 0, imgPath: "batch-1", atlasLoSlot: -1, atlasHiSlot: -1}
	nodes := []*cardSceneNode{node}
	indices := []int{0}

	out := a.ResolveFrame(2, true, nodes, indices, nil, nil)
	if len(out) != 1 || !out[0].ready || !out[0].hasLo || !out[0].hasHi {
		t.Fatalf("expected ResolveFrame ready handle, got %+v", out)
	}
	if node.atlasLoSlot < 0 || node.atlasHiSlot < 0 || node.atlasGen != a.gen {
		t.Fatalf("expected slot hints cached on node, got lo=%d hi=%d gen=%d", node.atlasLoSlot, node.atlasHiSlot, node.atlasGen)
	}

	out = a.ResolveFrame(3, true, nodes, indices, nil, out)
	if !out[0].ready || out[0].loSlot != int(node.atlasLoSlot) || out[0].hiSlot != int(node.atlasHiSlot) {
		t.Fatalf("expected ResolveFrame cache hit, got %+v", out)
	}

	a.ResetGPUState()
	out = a.ResolveFrame(4, true, nodes, indices, nil, out)
	if out[0].ready || node.atlasLoSlot != -1 || node.atlasHiSlot != -1 {
		t.Fatalf("expected ResetGPUState to invalidate slot hints, got ready=%v lo=%d hi=%d", out[0].ready, node.atlasLoSlot, node.atlasHiSlot)
	}
}

func TestAtlasTrimIdleKeepsActiveAndEvictsOld(t *testing.T) {
	a := newCanvasAtlas()
	defer a.Close()

	src := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for i := range 10 {
		path := fmt.Sprintf("img-%d", i)
		a.mu.Lock()
		a.curFrame = uint64(i + 1)
		a.mu.Unlock()
		a.completeDecode(decodeJob{path: path, wantHi: true, hiTile: 128, loTile: 64, gen: a.gen}, src)
	}
	a.mu.Lock()
	for i := range 10 {
		p := fmt.Sprintf("img-%d", i)
		if idx, ok := a.hiByP[p]; ok {
			a.hiSlots[idx].uploading = false
			a.hiSlots[idx].resident = true
			a.hiSlots[idx].lastUsed = uint64(i + 1)
		}
		if idx, ok := a.loByP[p]; ok {
			a.loSlots[idx].uploading = false
			a.loSlots[idx].resident = true
			a.loSlots[idx].lastUsed = uint64(i + 1)
		}
	}
	a.curFrame = 10
	a.mu.Unlock()

	evHi, evLo := a.TrimIdle(3, 4)
	if evHi != 7 || evLo != 6 {
		t.Fatalf("TrimIdle(3, 4) evicted hi=%d lo=%d, want hi=7 lo=6", evHi, evLo)
	}
	st := a.Stats()
	if st.hiUsed != 3 || st.loUsed != 4 {
		t.Fatalf("Stats after TrimIdle = hi:%d lo:%d, want hi:3 lo:4", st.hiUsed, st.loUsed)
	}
	a.mu.Lock()
	_, keptActive := a.hiByP["img-9"]
	_, keptPrev := a.hiByP["img-8"]
	_, droppedOld := a.hiByP["img-0"]
	_, metaDropped := a.metaByP["img-0"]
	a.mu.Unlock()
	if !keptActive || !keptPrev || droppedOld || metaDropped {
		t.Fatalf("unexpected retention keptActive=%v keptPrev=%v droppedOld=%v metaDropped=%v", keptActive, keptPrev, droppedOld, metaDropped)
	}
}

func TestAtlasViewportPriorityPauseAndCancel(t *testing.T) {
	a := newCanvasAtlas()
	defer a.Close()

	a.SetViewportState(false, 1, []string{"edge", "center", "preload"})
	a.mu.Lock()
	a.curFrame = 10
	a.pending = []decodeJob{
		{path: "offscreen", lastFrame: 10, viewGen: 1, priority: 0, gen: a.gen, ctx: a.viewCtx},
		{path: "preload", lastFrame: 10, viewGen: 1, priority: 100000, gen: a.gen, ctx: a.viewCtx},
		{path: "edge", lastFrame: 10, viewGen: 1, priority: 5, gen: a.gen, ctx: a.viewCtx},
		{path: "center", lastFrame: 10, viewGen: 1, priority: 0, gen: a.gen, ctx: a.viewCtx},
	}
	a.pendingIdx = map[string]int{"offscreen": 0, "preload": 1, "edge": 2, "center": 3}
	a.mu.Unlock()

	j1, ok1 := a.popJob()
	j2, ok2 := a.popJob()
	j3, ok3 := a.popJob()
	if !ok1 || j1.path != "center" || !ok2 || j2.path != "edge" || !ok3 || j3.path != "preload" {
		t.Fatalf("unexpected pop order: (%v,%s) (%v,%s) (%v,%s)", ok1, j1.path, ok2, j2.path, ok3, j3.path)
	}
	if _, ok := a.popJob(); ok {
		t.Fatal("expected offscreen job dropped")
	}

	a.PauseAndClearPending(2)
	a.mu.Lock()
	a.pending = []decodeJob{{path: "center", lastFrame: 11, viewGen: 2, priority: 0, gen: a.gen, ctx: a.viewCtx}}
	a.pendingIdx = map[string]int{"center": 0}
	a.mu.Unlock()
	if _, ok := a.popJob(); ok {
		t.Fatal("expected popJob blocked while paused")
	}

	staleCtx := j1.ctx
	a.SetViewportState(false, 3, []string{"new-center"})
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	a.completeDecode(decodeJob{path: "center", wantHi: false, hiTile: 64, loTile: 32, gen: a.gen, viewGen: 1, ctx: staleCtx}, img)
	if a.Stats().loUsed != 0 || a.Stats().decodeFails != 0 {
		t.Fatalf("expected cancelled offscreen decode dropped cleanly without failure, stats=%+v", a.Stats())
	}
}

func TestAtlasStatsReportsTextureBytes(t *testing.T) {
	a := newCanvasAtlas()
	st := a.Stats()
	want := int64(atlasHiGrid*atlasHiGrid*atlasHiTileBig*atlasHiTileBig*4) +
		int64(atlasLoGridBig*atlasLoGridBig*atlasLoTile*atlasLoTile*4)
	if st.textureBytes != want {
		t.Fatalf("textureBytes=%d want %d", st.textureBytes, want)
	}
	a.Close()
	if got := a.Stats().textureBytes; got != 0 {
		t.Fatalf("textureBytes after Close = %d, want 0", got)
	}
}
