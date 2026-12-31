package gallery

import (
	"fmt"
	"image"
	"runtime"
	"runtime/debug"
	"testing"

	"github.com/owocc/bowerbird/shared/uikit"
)

func BenchmarkGalleryVerticalFrame10k(b *testing.B) {
	const total = 10000
	e := newSceneEngine()
	ids := make([]string, total)
	ratios := make([]float32, total)
	paths := make([]string, total)
	for i := range total {
		ids[i] = fmt.Sprintf("v-%d", i)
		ratios[i] = 4.0 / 3.0
		paths[i] = fmt.Sprintf("/bench/%d.jpg", i)
	}
	plan := computePlanState(layoutPrefs{layoutMode: ModeJustified, rowHeight: 180}, ratios, 1280, total, ids[0])
	e.SyncLayout(sceneSyncParams{
		mode:      ModeJustified,
		plan:      plan,
		itemCount: total,
		idAt:      func(i int) string { return ids[i] },
		dimsAt:    func(int) (int, int) { return 400, 300 },
		animate:   false,
	})
	cam := newCamera2D()
	cam.setViewport(1280, 800)
	cam.setMode(cameraModeVertical)
	cam.setContentHeight(float64(plan.padY*2 + plan.plan.TotalHeight))
	atlas := newCanvasAtlas()
	defer atlas.Close()

	var vis []int
	var tiles []tileHandle
	var pack []byte

	b.ResetTimer()
	b.ReportAllocs()
	for i := range b.N {
		cam.JumpTo(0, float64((i*37)%int(max(1, cam.MaxScrollY()))))
		vis = e.QueryVisibleSorted(cam, gpuRenderOverscan, vis)
		for _, idx := range vis {
			if n := e.NodeAt(idx); n != nil && n.imgPath == "" {
				n.imgPath = paths[idx]
			}
		}
		tiles = atlas.ResolveFramePrioritized(uint64(i+1), false, e.NodeAt, vis, func(int) bool { return false }, nil, tiles)
		pack = pack[:0]
		for j, idx := range vis {
			n := e.NodeAt(idx)
			if n == nil {
				continue
			}
			th := tiles[j]
			pack = appendPackedCard(pack, float32(n.x.pos), float32(n.y.pos), float32(n.w.pos*0.5), float32(n.h.pos*0.5), 0, 8, 1, 0, float32(th.hiSlot), float32(th.loSlot), th.uvX, th.uvY, 1, 1, 1, n.imgRatio, 0.2, 0.2, 0.2, 0, 1)
		}
	}
}

func BenchmarkGalleryFreeformFrame10k(b *testing.B) {
	const total = 10000
	e := newSceneEngine()
	ids := make([]string, total)
	paths := make([]string, total)
	for i := range total {
		ids[i] = fmt.Sprintf("f-%d", i)
		paths[i] = fmt.Sprintf("/bench/%d.jpg", i)
	}
	e.SyncLayout(sceneSyncParams{
		mode:      ModeFreeform,
		itemCount: total,
		idAt:      func(i int) string { return ids[i] },
		dimsAt:    func(int) (int, int) { return 400, 300 },
		animate:   false,
	})
	cam := newCamera2D()
	cam.setViewport(1280, 800)
	cam.setMode(cameraModeFreeform)
	cam.zoom = 0.5
	atlas := newCanvasAtlas()
	defer atlas.Close()

	var vis []int
	var tiles []tileHandle
	var pack []byte

	b.ResetTimer()
	b.ReportAllocs()
	for i := range b.N {
		cam.JumpTo(float64((i*53)%4000-2000), float64((i*41)%4000-2000))
		vis = e.QueryVisibleSorted(cam, gpuRenderOverscan, vis)
		for _, idx := range vis {
			if n := e.NodeAt(idx); n != nil && n.imgPath == "" {
				n.imgPath = paths[idx]
			}
		}
		tiles = atlas.ResolveFramePrioritized(uint64(i+1), false, e.NodeAt, vis, func(int) bool { return false }, nil, tiles)
		pack = pack[:0]
		for j, idx := range vis {
			n := e.NodeAt(idx)
			if n == nil {
				continue
			}
			th := tiles[j]
			pack = appendPackedCard(pack, float32(n.x.pos), float32(n.y.pos), float32(n.w.pos*0.5), float32(n.h.pos*0.5), 0, 8, 1, 0, float32(th.hiSlot), float32(th.loSlot), th.uvX, th.uvY, 1, 1, 1, n.imgRatio, 0.2, 0.2, 0.2, 0, 1)
		}
	}
}

func BenchmarkAtlasFitYCbCr420(b *testing.B) {
	yc := image.NewYCbCr(image.Rect(0, 0, 1200, 900), image.YCbCrSubsampleRatio420)
	for i := range yc.Y {
		yc.Y[i] = uint8(i)
	}
	for i := range yc.Cb {
		yc.Cb[i] = 128
		yc.Cr[i] = 128
	}
	b.ResetTimer()
	b.ReportAllocs()
	for range b.N {
		img, _, _ := fitImageToTile(yc, 256)
		putTileRGBA(img)
	}
}

func BenchmarkGalleryGridPlanAndSync50k(b *testing.B) {
	const total = 50000
	ids := make([]string, total)
	for i := range total {
		ids[i] = fmt.Sprintf("g-%d", i)
	}
	idAt := func(i int) string { return ids[i] }
	dimsAt := func(int) (int, int) { return 400, 300 }
	lp := layoutPrefs{layoutMode: ModeGrid, rowHeight: 6, showNames: true}

	b.ResetTimer()
	b.ReportAllocs()
	for range b.N {
		ps := computePlanStateInto(nil, lp, nil, 0, 1280, total, ids[0])
		first, last, _ := ps.plan.VisibleSlotRange(20000, 21200)
		for i := first; i < last; i++ {
			_ = ps.plan.SlotAt(i)
		}
		_ = idAt
		_ = dimsAt
	}
}

func BenchmarkGalleryJustifiedPlanInto50k(b *testing.B) {
	const total = 50000
	ratios := make([]float32, total)
	for i := range total {
		ratios[i] = uikit.ItemAspectRatio(600+(i*37)%3000, 400+(i*53)%2000)
	}
	lp := layoutPrefs{layoutMode: ModeJustified, rowHeight: 190, showNames: true}
	var dst uikit.GalleryPlan
	computePlanStateInto(&dst, lp, ratios, 1, 1280, total, "j-0")

	b.ResetTimer()
	b.ReportAllocs()
	for range b.N {
		ps := computePlanStateInto(&dst, lp, ratios, 1, 1280, total, "j-0")
		_, _, _ = ps.plan.VisibleSlotRange(20000, 21200)
	}
}

func BenchmarkGalleryListPlanAndVisible50k(b *testing.B) {
	const total = 50000
	lp := layoutPrefs{layoutMode: ModeList, rowHeight: 180}

	b.ResetTimer()
	b.ReportAllocs()
	for range b.N {
		ps := computePlanStateInto(nil, lp, nil, 0, 1280, total, "l-0")
		first, last, _ := ps.plan.VisibleSlotRange(20000, 21200)
		for i := first; i < last; i++ {
			_ = ps.plan.SlotAt(i)
		}
	}
}

func TestGalleryVertical200kMemoryBounds(t *testing.T) {
	const total = 200000
	runtime.GC()
	debug.FreeOSMemory()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	ratios := make([]float32, total)
	for i := range total {
		ratios[i] = uikit.ItemAspectRatio(600+(i*37)%2400, 400+(i*53)%1800)
	}
	var planBuf uikit.GalleryPlan
	lp := layoutPrefs{layoutMode: ModeJustified, rowHeight: 190, showNames: false}
	ps := computePlanStateInto(&planBuf, lp, ratios, 1, 1440, total, "id-000000")
	if ps.plan.SlotCount() != total {
		t.Fatalf("SlotCount=%d want %d", ps.plan.SlotCount(), total)
	}

	e := newSceneEngine()
	e.SyncLayout(sceneSyncParams{
		mode:      ModeJustified,
		plan:      ps,
		itemCount: total,
		idAt:      func(i int) string { return fmt.Sprintf("id-%06d", i) },
		dimsAt:    func(i int) (int, int) { return 600 + (i*37)%2400, 400 + (i*53)%1800 },
		animate:   false,
	})
	if !e.virtualVertical || e.nodes != nil {
		t.Fatalf("expected virtualized vertical scene with nil nodes slice")
	}

	cam := newCamera2D()
	cam.setViewport(1440, 900)
	cam.setMode(cameraModeVertical)
	cam.setContentHeight(float64(ps.padY*2 + ps.plan.TotalHeight))

	var vis []int
	maxScroll := cam.MaxScrollY()
	for step := range 50 {
		cam.JumpTo(0, maxScroll*float64(step)/49.0)
		vis = e.QueryVisibleSorted(cam, gpuRenderOverscan, vis)
		if len(vis) == 0 {
			t.Fatalf("step %d returned 0 visible slots", step)
		}
		if len(e.activeNodes) > 512 {
			t.Fatalf("step %d activeNodes=%d exceeded cap 512", step, len(e.activeNodes))
		}
	}

	runtime.GC()
	debug.FreeOSMemory()
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	var delta uint64
	if after.HeapAlloc > before.HeapAlloc {
		delta = after.HeapAlloc - before.HeapAlloc
	}
	t.Logf("200k vertical gallery (ratios+plan+scene+50 scrolls): heapDelta=%.2f MiB activeNodes=%d totalHeight=%.0f",
		float64(delta)/(1<<20), len(e.activeNodes), ps.plan.TotalHeight)
	if delta > 12<<20 {
		t.Fatalf("200k gallery heap delta %.2f MiB exceeded 12 MiB budget", float64(delta)/(1<<20))
	}
	runtime.KeepAlive(ratios)
	runtime.KeepAlive(&planBuf)
	runtime.KeepAlive(e)
}

func BenchmarkGalleryVerticalFrame200k(b *testing.B) {
	const total = 200000
	ratios := make([]float32, total)
	for i := range total {
		ratios[i] = uikit.ItemAspectRatio(600+(i*37)%2400, 400+(i*53)%1800)
	}
	var planBuf uikit.GalleryPlan
	ps := computePlanStateInto(&planBuf, layoutPrefs{layoutMode: ModeJustified, rowHeight: 190}, ratios, 1, 1440, total, "v-0")
	e := newSceneEngine()
	e.SyncLayout(sceneSyncParams{
		mode:      ModeJustified,
		plan:      ps,
		itemCount: total,
		idAt:      func(i int) string { return fmt.Sprintf("v-%d", i) },
		dimsAt:    func(int) (int, int) { return 400, 300 },
		animate:   false,
	})
	cam := newCamera2D()
	cam.setViewport(1440, 900)
	cam.setMode(cameraModeVertical)
	cam.setContentHeight(float64(ps.padY*2 + ps.plan.TotalHeight))
	atlas := newCanvasAtlas()
	defer atlas.Close()

	var vis []int
	var tiles []tileHandle
	var pack []byte
	maxScroll := max(1.0, cam.MaxScrollY())

	b.ResetTimer()
	b.ReportAllocs()
	for i := range b.N {
		cam.JumpTo(0, float64((i*7919)%int(maxScroll)))
		vis = e.QueryVisibleSorted(cam, gpuRenderOverscan, vis)
		tiles = atlas.ResolveFramePrioritized(uint64(i+1), false, e.NodeAt, vis, func(int) bool { return false }, nil, tiles)
		pack = pack[:0]
		for j, idx := range vis {
			n := e.NodeAt(idx)
			if n == nil {
				continue
			}
			th := tiles[j]
			pack = appendPackedCard(pack, float32(n.x.pos), float32(n.y.pos), float32(n.w.pos*0.5), float32(n.h.pos*0.5), 0, 8, 1, 0, float32(th.hiSlot), float32(th.loSlot), th.uvX, th.uvY, 1, 1, 1, n.imgRatio, 0.2, 0.2, 0.2, 0, 1)
		}
	}
}
