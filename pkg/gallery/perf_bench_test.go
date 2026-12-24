package gallery

import (
	"fmt"
	"image"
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
			if e.nodes[idx].imgPath == "" {
				e.nodes[idx].imgPath = paths[idx]
			}
		}
		tiles = atlas.ResolveFrame(uint64(i+1), false, e.nodes, vis, func(int) bool { return false }, tiles)
		pack = pack[:0]
		for j, idx := range vis {
			n := e.nodes[idx]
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
			if e.nodes[idx].imgPath == "" {
				e.nodes[idx].imgPath = paths[idx]
			}
		}
		tiles = atlas.ResolveFrame(uint64(i+1), false, e.nodes, vis, func(int) bool { return false }, tiles)
		pack = pack[:0]
		for j, idx := range vis {
			n := e.nodes[idx]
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
