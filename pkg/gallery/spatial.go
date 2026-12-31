package gallery

import "math"

const spatialCellSize float32 = 512

type worldRect struct {
	x, y, w, h float32
}

func packCellKey(cx, cy int32) uint64 {
	return (uint64(uint32(cx)) << 32) | uint64(uint32(cy))
}

type spatialGrid struct {
	rects      []worldRect
	cells      map[uint64][]int
	queryMarks []uint32
	queryGen   uint32
	hasBounds  bool
	minCX      int32
	minCY      int32
	maxCX      int32
	maxCY      int32
}

func newSpatialGrid() spatialGrid {
	return spatialGrid{
		cells: make(map[uint64][]int, 64),
	}
}

func cellRange(r worldRect) (x0, y0, x1, y1 int32) {
	inv := float64(1.0 / spatialCellSize)
	x0 = int32(math.Floor(float64(r.x) * inv))
	y0 = int32(math.Floor(float64(r.y) * inv))
	x1 = int32(math.Floor(float64(r.x+max(r.w, 0)) * inv))
	y1 = int32(math.Floor(float64(r.y+max(r.h, 0)) * inv))
	return x0, y0, x1, y1
}

func (g *spatialGrid) ensureInit() {
	if g.cells == nil {
		g.cells = make(map[uint64][]int, 64)
	}
}

func (g *spatialGrid) expandBounds(x0, y0, x1, y1 int32) {
	if !g.hasBounds {
		g.hasBounds = true
		g.minCX, g.minCY, g.maxCX, g.maxCY = x0, y0, x1, y1
		return
	}
	if x0 < g.minCX {
		g.minCX = x0
	}
	if y0 < g.minCY {
		g.minCY = y0
	}
	if x1 > g.maxCX {
		g.maxCX = x1
	}
	if y1 > g.maxCY {
		g.maxCY = y1
	}
}

func (g *spatialGrid) Rebuild(rects []worldRect) {
	g.ensureInit()
	for k, s := range g.cells {
		if len(s) > 0 {
			g.cells[k] = s[:0]
		}
	}
	if len(rects) == 0 {
		g.cells = nil
		g.rects = nil
		g.queryMarks = nil
		g.queryGen = 0
		g.hasBounds = false
		return
	}
	if len(g.cells) > max(256, len(rects)*2) {
		g.cells = make(map[uint64][]int, max(64, len(rects)/4))
	}
	if cap(g.rects) < len(rects) || cap(g.rects) > max(4096, len(rects)*4) {
		g.rects = make([]worldRect, len(rects))
	} else {
		g.rects = g.rects[:len(rects)]
	}
	copy(g.rects, rects)
	if cap(g.queryMarks) < len(rects) || cap(g.queryMarks) > max(4096, len(rects)*4) {
		g.queryMarks = make([]uint32, len(rects))
		g.queryGen = 0
	} else {
		g.queryMarks = g.queryMarks[:len(rects)]
	}
	g.hasBounds = false
	for i, r := range g.rects {
		x0, y0, x1, y1 := cellRange(r)
		g.expandBounds(x0, y0, x1, y1)
		for cy := y0; cy <= y1; cy++ {
			for cx := x0; cx <= x1; cx++ {
				k := packCellKey(cx, cy)
				g.cells[k] = append(g.cells[k], i)
			}
		}
	}
}

func (g *spatialGrid) Update(idx int, next worldRect) {
	if idx < 0 || idx >= len(g.rects) {
		return
	}
	g.ensureInit()
	old := g.rects[idx]
	ox0, oy0, ox1, oy1 := cellRange(old)
	nx0, ny0, nx1, ny1 := cellRange(next)
	g.rects[idx] = next
	if ox0 == nx0 && oy0 == ny0 && ox1 == nx1 && oy1 == ny1 {
		return
	}
	for cy := oy0; cy <= oy1; cy++ {
		for cx := ox0; cx <= ox1; cx++ {
			k := packCellKey(cx, cy)
			bucket := g.cells[k]
			for i := 0; i < len(bucket); i++ {
				if bucket[i] == idx {
					last := len(bucket) - 1
					bucket[i] = bucket[last]
					g.cells[k] = bucket[:last]
					break
				}
			}
		}
	}
	g.expandBounds(nx0, ny0, nx1, ny1)
	for cy := ny0; cy <= ny1; cy++ {
		for cx := nx0; cx <= nx1; cx++ {
			k := packCellKey(cx, cy)
			g.cells[k] = append(g.cells[k], idx)
		}
	}
}

func (g *spatialGrid) QueryRect(minX, minY, maxX, maxY float32, dst []int) []int {
	if len(g.rects) == 0 || !g.hasBounds || maxX < minX || maxY < minY {
		return dst
	}
	inv := float64(1.0 / spatialCellSize)
	x0 := int32(math.Floor(float64(minX) * inv))
	y0 := int32(math.Floor(float64(minY) * inv))
	x1 := int32(math.Floor(float64(maxX) * inv))
	y1 := int32(math.Floor(float64(maxY) * inv))
	if x0 < g.minCX {
		x0 = g.minCX
	}
	if y0 < g.minCY {
		y0 = g.minCY
	}
	if x1 > g.maxCX {
		x1 = g.maxCX
	}
	if y1 > g.maxCY {
		y1 = g.maxCY
	}
	if x1 < x0 || y1 < y0 {
		return dst
	}
	g.queryGen++
	if g.queryGen == 0 {
		clear(g.queryMarks)
		g.queryGen = 1
	}
	gen := g.queryGen

	for cy := y0; cy <= y1; cy++ {
		for cx := x0; cx <= x1; cx++ {
			bucket := g.cells[packCellKey(cx, cy)]
			for _, idx := range bucket {
				if idx < 0 || idx >= len(g.rects) || g.queryMarks[idx] == gen {
					continue
				}
				g.queryMarks[idx] = gen
				r := g.rects[idx]
				if r.x+r.w < minX || r.x > maxX || r.y+r.h < minY || r.y > maxY {
					continue
				}
				dst = append(dst, idx)
			}
		}
	}
	return dst
}

func (g *spatialGrid) HitTest(wx, wy float32, zOrderOf func(int) int) int {
	return g.HitTestExcluding(wx, wy, zOrderOf, nil)
}

func (g *spatialGrid) HitTestExcluding(wx, wy float32, zOrderOf func(int) int, exclude func(int) bool) int {
	if len(g.rects) == 0 || !g.hasBounds {
		return -1
	}
	inv := float64(1.0 / spatialCellSize)
	cx := int32(math.Floor(float64(wx) * inv))
	cy := int32(math.Floor(float64(wy) * inv))
	if cx < g.minCX || cx > g.maxCX || cy < g.minCY || cy > g.maxCY {
		return -1
	}
	bucket := g.cells[packCellKey(cx, cy)]
	bestIdx := -1
	bestZ := math.MinInt
	for _, idx := range bucket {
		if idx < 0 || idx >= len(g.rects) || (exclude != nil && exclude(idx)) {
			continue
		}
		r := g.rects[idx]
		if wx < r.x || wx > r.x+r.w || wy < r.y || wy > r.y+r.h {
			continue
		}
		z := idx
		if zOrderOf != nil {
			z = zOrderOf(idx)
		}
		if bestIdx < 0 || z > bestZ || (z == bestZ && idx > bestIdx) {
			bestIdx = idx
			bestZ = z
		}
	}
	return bestIdx
}
