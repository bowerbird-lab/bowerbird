package gallery

import "testing"

func TestSpatialGridNegativeQueryDedupAndUpdate(t *testing.T) {
	g := newSpatialGrid()
	rects := []worldRect{
		{x: -600, y: -600, w: 300, h: 300},
		{x: 400, y: 400, w: 300, h: 300},
		{x: 450, y: 450, w: 200, h: 200},
	}
	g.Rebuild(rects)

	hits := g.QueryRect(-700, -700, -400, -400, nil)
	if len(hits) != 1 || hits[0] != 0 {
		t.Fatalf("negative query hits = %v, want [0]", hits)
	}

	multi := g.QueryRect(350, 350, 750, 750, nil)
	if len(multi) != 2 {
		t.Fatalf("expected 2 deduplicated hits across multi-cell boundary, got %v", multi)
	}

	zOrders := []int{1, 5, 10}
	top := g.HitTest(500, 500, func(i int) int { return zOrders[i] })
	if top != 2 {
		t.Fatalf("HitTest top = %d, want 2", top)
	}
	zOrders[1] = 20
	top = g.HitTest(500, 500, func(i int) int { return zOrders[i] })
	if top != 1 {
		t.Fatalf("HitTest after zOrder change = %d, want 1", top)
	}

	g.Update(0, worldRect{x: 2000, y: 2000, w: 100, h: 100})
	if old := g.QueryRect(-700, -700, -400, -400, nil); len(old) != 0 {
		t.Fatalf("expected old cell empty after Update, got %v", old)
	}
	if moved := g.QueryRect(1950, 1950, 2150, 2150, nil); len(moved) != 1 || moved[0] != 0 {
		t.Fatalf("expected item 0 at moved position, got %v", moved)
	}
}
