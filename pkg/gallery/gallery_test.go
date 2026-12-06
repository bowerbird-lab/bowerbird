package gallery

import (
	"fmt"
	"testing"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestGalleryRenderVirtualizationZoomModesAndSelection(t *testing.T) {
	items := make([]Item, 360)
	for i := range items {
		items[i] = Item{
			ID:        fmt.Sprintf("item-%03d", i),
			Name:      fmt.Sprintf("Sample %03d", i),
			Width:     1600,
			Height:    1000,
			Size:      4096 + int64(i),
			Extension: "png",
			MediaKind: "image",
		}
	}

	var root *nsgocore.Scope
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		root = cx
		rev := nsgocore.NewSignal(cx, 0)
		mode := nsgocore.NewSignal(cx, ModeJustified)
		rowH := nsgocore.NewSignal(cx, 180.0)
		showNames := nsgocore.NewSignal(cx, true)
		selected := nsgocore.NewSignalFunc(cx, map[string]bool{}, nil)
		countSig := nsgocore.NewSignal(cx, len(items))

		_ = rev

		return Render(cx, Spec{
			LayoutMode:        mode.Get,
			RowHeight:         rowH.Get,
			ShowNames:         showNames.Get,
			EnableTransitions: func() bool { return false },
			SetRowHeight:      func(h float64, _ bool) { rowH.Set(h) },
			DataRev:           countSig.Get,
			Count:             countSig.Get,
			IDAt:              func(i int) string { return items[i].ID },
			DimsAt:            func(i int) (int, int) { return items[i].Width, items[i].Height },
			ItemAt:            func(i int, _ string) Item { return items[i] },
			SelectedIDs: func() []string {
				m := selected.Get()
				out := make([]string, 0, len(m))
				for k := range m {
					out = append(out, k)
				}
				return out
			},
			IsSelected: func(id string) bool {
				return selected.Get()[id]
			},
			SelectItem: func(id string, additive, _ bool) {
				next := map[string]bool{}
				if additive {
					for k, v := range selected.Get() {
						next[k] = v
					}
				}
				next[id] = true
				selected.Set(next)
			},
			SetSelection: func(ids []string) {
				next := make(map[string]bool, len(ids))
				for _, id := range ids {
					next[id] = true
				}
				selected.Set(next)
			},
			ClearSelect: func() { selected.Set(map[string]bool{}) },
			Empty: func(*nsgocore.Scope) nsgocore.Node {
				return nsgocore.View{
					TestID: "standalone-empty",
					Style:  nsgocore.Style{Width: nsgocore.Pt(120), Height: nsgocore.Pt(40)},
				}
			},
			SyncMode: true,
		})
	}, nsgotest.Size(1000, 720))
	_ = root

	// Virtualized mounting: top items mounted, far bottom items omitted.
	app.Find("id:gallery-canvas")
	app.Find("id:gallery-item-item-000")
	app.Find("id:gallery-label-item-000")
	if app.Exists("id:gallery-item-item-359") {
		t.Fatal("expected out-of-viewport item-359 not to be mounted")
	}

	// Press selects item-000 and activates accent border on thumb-ring.
	app.Press("id:gallery-item-item-000")
	ring := app.Find("id:gallery-thumb-ring-item-000")
	if ring.Style.BorderWidth != 2 {
		t.Fatalf("selected thumb ring BorderWidth = %v, want 2", ring.Style.BorderWidth)
	}
}

func TestGalleryEmptyStateFallback(t *testing.T) {
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		return Render(cx, Spec{
			Count: func() int { return 0 },
			Empty: func(*nsgocore.Scope) nsgocore.Node {
				return nsgocore.View{
					TestID: "standalone-empty",
					Style:  nsgocore.Style{Width: nsgocore.Pt(120), Height: nsgocore.Pt(40)},
				}
			},
			SyncMode: true,
		})
	}, nsgotest.Size(800, 600))

	app.Find("id:gallery-list")
	app.Find("id:standalone-empty")
}

func TestComputeFocalAnchorScrollY(t *testing.T) {
	ratios := make([]float32, 200)
	for i := range ratios {
		ratios[i] = 1.5
	}
	prev := computePlanState(layoutPrefs{layoutMode: ModeJustified, rowHeight: 160}, ratios, 900, len(ratios), "0")
	cur := computePlanState(layoutPrefs{layoutMode: ModeJustified, rowHeight: 280}, ratios, 900, len(ratios), "0")

	// When pinned at top (scrollY <= 2), anchor should stay pinned at top.
	if _, _, changed := computeFocalAnchorScrollY(prev, cur, 0, 700, 245, 0); changed {
		t.Fatal("expected scrollY=0 to remain pinned without shifting")
	}

	// When scrolled down mid-library, zoom increase should shift scrollY downward to keep focal row visible.
	nextY, _, changed := computeFocalAnchorScrollY(prev, cur, 600, 700, 245, 0)
	if !changed || nextY <= 600 {
		t.Fatalf("expected focal anchor scrollY to advance on zoom-in, got changed=%v nextY=%v", changed, nextY)
	}
}

func TestGalleryCanvasHeaderLayoutAndSelection(t *testing.T) {
	items := make([]Item, 12)
	for i := range items {
		items[i] = Item{
			ID:        fmt.Sprintf("item-%03d", i),
			Name:      fmt.Sprintf("Canvas Item %03d", i),
			Width:     800,
			Height:    600,
			Size:      2048,
			Extension: "png",
			MediaKind: "image",
		}
	}

	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		selected := nsgocore.NewSignalFunc(cx, map[string]bool{}, nil)
		showCanvasHeader := nsgocore.NewSignal(cx, true)
		return Render(cx, Spec{
			LayoutMode:        func() string { return ModeGrid },
			RowHeight:         func() float64 { return 160 },
			ShowNames:         func() bool { return true },
			EnableTransitions: func() bool { return false },
			Count:             func() int { return len(items) },
			IDAt:              func(i int) string { return items[i].ID },
			DimsAt:            func(i int) (int, int) { return items[i].Width, items[i].Height },
			ItemAt:            func(i int, _ string) Item { return items[i] },
			IsSelected:        func(id string) bool { return selected.Get()[id] },
			SelectItem: func(id string, _, _ bool) {
				selected.Set(map[string]bool{id: true})
			},
			CanvasHeader: func(*nsgocore.Scope) nsgocore.Node {
				return nsgocore.Show{
					When: showCanvasHeader.Get,
					Then: func(*nsgocore.Scope) nsgocore.Node {
						return nsgocore.View{
							TestID: "test-canvas-folder-banner",
							Style:  nsgocore.Style{Width: nsgocore.Pct(100), Height: nsgocore.Pt(180)},
							OnPress: func(nsgocore.PressEvent) {
								showCanvasHeader.Set(false)
							},
						}
					},
				}
			},
			SyncMode: true,
		})
	}, nsgotest.Size(1000, 720))

	header := app.Find("id:gallery-canvas-header")
	banner := app.Find("id:test-canvas-folder-banner")
	canvas := app.Find("id:gallery-canvas")
	if header.Bounds().Size.Height != 180 {
		t.Fatalf("canvas header height = %v, want 180", header.Bounds().Size.Height)
	}
	if canvas.Bounds().Origin.Y < banner.Bounds().Origin.Y+banner.Bounds().Size.Height {
		t.Fatalf("expected gallery-canvas (%v) below canvas banner (%v+%v)",
			canvas.Bounds().Origin.Y, banner.Bounds().Origin.Y, banner.Bounds().Size.Height)
	}

	app.Press("id:gallery-item-item-000")
	ring := app.Find("id:gallery-thumb-ring-item-000")
	if ring.Style.BorderWidth != 2 {
		t.Fatalf("selected thumb ring BorderWidth = %v, want 2", ring.Style.BorderWidth)
	}

	// Collapsing canvas header shrinks gallery-canvas-header back to 0 height and pulls gallery-canvas to Y=0.
	app.Press("id:test-canvas-folder-banner")
	if app.Exists("id:test-canvas-folder-banner") {
		t.Fatal("expected test-canvas-folder-banner to unmount")
	}
	if y := app.Find("id:gallery-canvas").Bounds().Origin.Y; y != 0 {
		t.Fatalf("after collapsing canvas header, gallery-canvas Y = %v, want 0", y)
	}
}
