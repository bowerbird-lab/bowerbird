package gallery

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	appui "bowerbird/pkg/ui"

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

	app.Find("id:gallery-canvas")
	app.Find("id:gallery-item-item-000")
	app.Find("id:gallery-label-item-000")
	if app.Exists("id:gallery-item-item-359") {
		t.Fatal("expected out-of-viewport item-359 not to be mounted")
	}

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

	if _, _, changed := computeFocalAnchorScrollY(prev, cur, 0, 700, 245, 0); changed {
		t.Fatal("expected scrollY=0 to remain pinned without shifting")
	}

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

	app.Press("id:test-canvas-folder-banner")
	if app.Exists("id:test-canvas-folder-banner") {
		t.Fatal("expected test-canvas-folder-banner to unmount")
	}
	if y := app.Find("id:gallery-canvas").Bounds().Origin.Y; y != 0 {
		t.Fatalf("after collapsing canvas header, gallery-canvas Y = %v, want 0", y)
	}
}

func TestGalleryResizeDoesNotRequeryVisibleItems(t *testing.T) {
	items := make([]Item, 6)
	for i := range items {
		items[i] = Item{
			ID:     fmt.Sprintf("item-%03d", i),
			Name:   fmt.Sprintf("Item %d", i),
			Width:  800,
			Height: 600,
		}
	}

	var itemAtCalls int
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		return Render(cx, Spec{
			LayoutMode: func() string { return ModeGrid },
			RowHeight:  func() float64 { return 180 },
			Count:      func() int { return len(items) },
			IDAt:       func(i int) string { return items[i].ID },
			DimsAt:     func(i int) (int, int) { return items[i].Width, items[i].Height },
			ItemAt: func(i int, _ string) Item {
				itemAtCalls++
				return items[i]
			},
			SyncMode: true,
		})
	}, nsgotest.Size(1000, 720))

	if itemAtCalls != len(items) {
		t.Fatalf("initial ItemAt calls = %d, want %d", itemAtCalls, len(items))
	}
	wBefore := app.Find("id:gallery-item-item-000").Bounds().Size.Width

	itemAtCalls = 0
	app.Resize(640, 720)

	if itemAtCalls != 0 {
		t.Fatalf("expected 0 ItemAt calls for already-visible items after resize, got %d", itemAtCalls)
	}
	wAfter := app.Find("id:gallery-item-item-000").Bounds().Size.Width
	if wAfter == wBefore {
		t.Fatalf("expected gallery item width to update after resize (remained %v)", wAfter)
	}
}

func TestGalleryGridKeepsColumnCountOnResize(t *testing.T) {
	items := make([]Item, 8)
	for i := range items {
		items[i] = Item{
			ID:     fmt.Sprintf("item-%03d", i),
			Name:   fmt.Sprintf("Item %d", i),
			Width:  800,
			Height: 600,
		}
	}

	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		return Render(cx, Spec{
			LayoutMode: func() string { return ModeGrid },
			RowHeight:  func() float64 { return 190 },
			Count:      func() int { return len(items) },
			IDAt:       func(i int) string { return items[i].ID },
			DimsAt:     func(i int) (int, int) { return items[i].Width, items[i].Height },
			ItemAt:     func(i int, _ string) Item { return items[i] },
			SyncMode:   true,
		})
	}, nsgotest.Size(1000, 720))

	row0YBefore := app.Find("id:gallery-item-item-000").Bounds().Origin.Y
	item3YBefore := app.Find("id:gallery-item-item-003").Bounds().Origin.Y
	if item3YBefore != row0YBefore {
		t.Fatalf("expected item-003 on row 0 (Y=%v), got Y=%v", row0YBefore, item3YBefore)
	}
	item4YBefore := app.Find("id:gallery-item-item-004").Bounds().Origin.Y
	if item4YBefore <= row0YBefore {
		t.Fatalf("expected item-004 on row 1 (>%v), got Y=%v", row0YBefore, item4YBefore)
	}

	app.Resize(600, 720)
	row0YAfter := app.Find("id:gallery-item-item-000").Bounds().Origin.Y
	item3YAfter := app.Find("id:gallery-item-item-003").Bounds().Origin.Y
	if item3YAfter != row0YAfter {
		t.Fatalf("expected item-003 to stay on row 0 after resize (Y=%v), got Y=%v", row0YAfter, item3YAfter)
	}
	item4YAfter := app.Find("id:gallery-item-item-004").Bounds().Origin.Y
	if item4YAfter <= row0YAfter {
		t.Fatalf("expected item-004 to stay on row 1 after resize (>%v), got Y=%v", row0YAfter, item4YAfter)
	}
}

func TestBuildCrossZoomGhostScalesAndSlots(t *testing.T) {
	ratios := make([]float32, 20)
	for i := range ratios {
		ratios[i] = 1.0
	}
	prev := computePlanState(layoutPrefs{layoutMode: ModeGrid, rowHeight: float64(gridColsForZoom(280))}, ratios, 840, len(ratios), "item-000")
	if prev.cols != 3 {
		t.Fatalf("prev.cols = %d, want 3", prev.cols)
	}

	ghostOut := buildCrossZoomGhost(prev, 0, 0, 700, 245, 0, 3.0/5.0, 1.0, func(i int) string {
		return fmt.Sprintf("thumb-%d.jpg", i)
	})
	if ghostOut == nil || len(ghostOut.slots) == 0 {
		t.Fatalf("expected non-empty cross-zoom ghost slots")
	}
	if ghostOut.oldEndScale >= 1.0 || ghostOut.newStartScale <= 1.0 {
		t.Fatalf("expected zoom-out oldEndScale < 1 and newStartScale > 1, got old=%v new=%v",
			ghostOut.oldEndScale, ghostOut.newStartScale)
	}

	prev5 := computePlanState(layoutPrefs{layoutMode: ModeGrid, rowHeight: float64(gridColsForZoom(155))}, ratios, 840, len(ratios), "item-000")
	if prev5.cols != 5 {
		t.Fatalf("prev5.cols = %d, want 5", prev5.cols)
	}
	ghostIn := buildCrossZoomGhost(prev5, 100, 140, 700, 245, 0, 5.0/3.0, 1.0, nil)
	if ghostIn == nil {
		t.Fatalf("expected non-nil zoom-in ghost")
	}
	if ghostIn.oldEndScale <= 1.0 || ghostIn.newStartScale >= 1.0 {
		t.Fatalf("expected zoom-in oldEndScale > 1 and newStartScale < 1, got old=%v new=%v",
			ghostIn.oldEndScale, ghostIn.newStartScale)
	}
	if ghostIn.offsetY != 40 {
		t.Fatalf("expected offsetY = 40, got %v", ghostIn.offsetY)
	}
}

func TestGalleryPagesOverlayExpandsInPlaceWithoutReflow(t *testing.T) {
	cover := Item{
		ID:           "cover-1",
		Name:         "48th Street",
		Width:        600,
		Height:       800,
		VariantCount: 2,
	}
	neighbor := Item{
		ID:     "other-1",
		Name:   "Neighbor",
		Width:  600,
		Height: 800,
	}
	page2 := Item{ID: "page-2", Name: "Meeting Notes", Width: 600, Height: 800, VariantOf: "cover-1"}
	page3 := Item{ID: "page-3", Name: "Things to buy", Width: 600, Height: 800, VariantOf: "cover-1"}
	items := []Item{cover, neighbor}

	var selectedID string
	var activatedID string
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		sel := nsgocore.NewSignal(cx, "")
		return Render(cx, Spec{
			LayoutMode:        func() string { return ModeGrid },
			RowHeight:         func() float64 { return 180 },
			EnableTransitions: func() bool { return false },
			Count:             func() int { return len(items) },
			IDAt:              func(i int) string { return items[i].ID },
			DimsAt:            func(i int) (int, int) { return items[i].Width, items[i].Height },
			ItemAt:            func(i int, _ string) Item { return items[i] },
			IsSelected:        func(id string) bool { return sel.Get() == id },
			SelectItem: func(id string, _, _ bool) {
				selectedID = id
				sel.Set(id)
			},
			ClearSelect: func() { sel.Set("") },
			OnActivate:  func(id string) { activatedID = id },
			VariantPagesAt: func(id string) []Item {
				if id == "cover-1" {
					return []Item{cover, page2, page3}
				}
				return nil
			},
			SyncMode: true,
		})
	}, nsgotest.Size(1000, 720))

	neighborBoundsBefore := app.Find("id:gallery-item-other-1").Bounds()

	app.Press("id:gallery-item-cover-1")
	if selectedID != "cover-1" {
		t.Fatalf("selectedID = %q, want cover-1", selectedID)
	}
	if app.Exists("id:gallery-pages-overlay-cover-1") {
		t.Fatalf("expected pages overlay to stay closed on card click")
	}

	app.Press("id:gallery-variant-toggle-cover-1")
	backdrop := app.Find("id:gallery-pages-backdrop")
	if backdrop.Bounds().Size.Height < 700 {
		t.Fatalf("expected backdrop to cover full viewport height (>=700), got %v", backdrop.Bounds().Size.Height)
	}
	app.Find("id:gallery-pages-overlay-cover-1")
	app.Find("id:gallery-item-page-2")
	app.Find("id:gallery-item-page-3")

	neighborBoundsAfter := app.Find("id:gallery-item-other-1").Bounds()
	if neighborBoundsAfter != neighborBoundsBefore {
		t.Fatalf("neighbor reflowed on overlay expand: before=%+v after=%+v", neighborBoundsBefore, neighborBoundsAfter)
	}

	app.Press("id:gallery-item-page-2")
	if selectedID != "page-2" {
		t.Fatalf("selectedID after clicking overlay page = %q, want page-2", selectedID)
	}
	app.DoublePress("id:gallery-item-page-3")
	if activatedID != "page-3" {
		t.Fatalf("activatedID after double-clicking overlay page = %q, want page-3", activatedID)
	}

	app.Press("id:gallery-pages-backdrop")
	if app.Exists("id:gallery-pages-overlay-cover-1") {
		t.Fatalf("expected pages overlay to close on backdrop click")
	}
	app.Press("id:gallery-variant-toggle-cover-1")
	app.Find("id:gallery-pages-overlay-cover-1")
	app.Press("id:gallery-pages-cover-toggle-cover-1")
	if app.Exists("id:gallery-pages-overlay-cover-1") {
		t.Fatalf("expected pages overlay to close on cover toggle click")
	}
}

func TestGalleryPagesOverlayWithTransitionsDoesNotLoop(t *testing.T) {
	cover := Item{ID: "cover-1", Name: "Cover", Width: 600, Height: 800, VariantCount: 1}
	page2 := Item{ID: "page-2", Name: "Page 2", Width: 600, Height: 800, VariantOf: "cover-1"}
	items := []Item{cover}

	var postCalls int
	var app *nsgotest.App
	app = nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		return Render(cx, Spec{
			LayoutMode:        func() string { return ModeGrid },
			RowHeight:         func() float64 { return 180 },
			EnableTransitions: func() bool { return true },
			Count:             func() int { return len(items) },
			IDAt:              func(i int) string { return items[i].ID },
			DimsAt:            func(i int) (int, int) { return items[i].Width, items[i].Height },
			ItemAt:            func(i int, _ string) Item { return items[i] },
			VariantPagesAt: func(id string) []Item {
				if id == "cover-1" {
					return []Item{cover, page2}
				}
				return nil
			},
			PostUI: func(fn func()) {
				postCalls++
				if app != nil {
					app.Post(fn)
				}
			},
		})
	}, nsgotest.Size(800, 600))

	app.Press("id:gallery-variant-toggle-cover-1")
	app.WaitUntil(time.Second, func() bool { return postCalls >= 1 })
	app.Settle()
	app.Find("id:gallery-pages-overlay-cover-1")
	app.Find("id:gallery-item-page-2")
	if postCalls > 4 {
		t.Fatalf("expected bounded PostUI calls (no infinite re-render loop), got %d", postCalls)
	}
}

func TestLayoutPagesCanvasWrapsFixedHeightRows(t *testing.T) {
	widths := []float64{120, 120, 120, 120, 120, 120}
	placements, totalH := layoutPagesCanvas(widths, pagesOverlayCardHeight, 440, 20, pagesOverlayTopPad, pagesOverlayBottomPad, pagesOverlayCardGap)
	if len(placements) != len(widths) {
		t.Fatalf("len(placements) = %d, want %d", len(placements), len(widths))
	}
	if placements[0].x != 20 || placements[0].y != pagesOverlayTopPad {
		t.Fatalf("first placement = %+v, want x=20 y=%v", placements[0], pagesOverlayTopPad)
	}
	if placements[3].y <= placements[0].y {
		t.Fatalf("expected 4th card to wrap onto next row: p0=%+v p3=%+v", placements[0], placements[3])
	}
	for i, p := range placements {
		if p.h != pagesOverlayCardHeight {
			t.Fatalf("placement %d height = %v, want %v", i, p.h, pagesOverlayCardHeight)
		}
		if p.x < 20 || p.x+p.w > 420 {
			t.Fatalf("placement %d out of horizontal bounds [20,420]: %+v", i, p)
		}
	}
	if totalH <= pagesOverlayTopPad+pagesOverlayCardHeight+pagesOverlayBottomPad {
		t.Fatalf("expected multi-row totalH, got %v", totalH)
	}
}

func TestGalleryClickMovesFocusFromInputAndButtonForSpaceShortcut(t *testing.T) {
	items := []Item{
		{ID: "cover-1", Name: "Cover", Width: 600, Height: 800, VariantCount: 1},
		{ID: "other-1", Name: "Other", Width: 800, Height: 600},
	}
	page2 := Item{ID: "page-2", Name: "Page 2", Width: 600, Height: 800, VariantOf: "cover-1"}

	var spaceCalls int
	var buttonPresses int
	var inputText string
	var focusedID string

	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		cx.OnKey("space", func() {
			spaceCalls++
		})
		query := nsgocore.NewSignal(cx, "")
		return nsgocore.View{
			Style: nsgocore.Style{Direction: nsgocore.Column, Width: nsgocore.Pct(100), Height: nsgocore.Pct(100)},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{Direction: nsgocore.Row, Height: nsgocore.Pt(40), Gap: 8},
					Children: []nsgocore.Node{
						nsgocore.Input{
							TestID:   "search-input",
							Value:    query.Get,
							Style:    nsgocore.Style{Width: nsgocore.Pt(160), Height: nsgocore.Pt(32)},
							OnFocus:  func() { focusedID = "search-input" },
							OnChange: func(v string) { query.Set(v); inputText = v },
						},
						nsgocore.View{
							TestID:  "toolbar-btn",
							Style:   nsgocore.Style{Width: nsgocore.Pt(80), Height: nsgocore.Pt(32)},
							OnFocus: func() { focusedID = "toolbar-btn" },
							OnPress: func(nsgocore.PressEvent) { buttonPresses++ },
						},
					},
				},
				Render(cx, Spec{
					LayoutMode:        func() string { return ModeGrid },
					RowHeight:         func() float64 { return 180 },
					EnableTransitions: func() bool { return false },
					Count:             func() int { return len(items) },
					IDAt:              func(i int) string { return items[i].ID },
					DimsAt:            func(i int) (int, int) { return items[i].Width, items[i].Height },
					ItemAt:            func(i int, _ string) Item { return items[i] },
					VariantPagesAt: func(id string) []Item {
						if id == "cover-1" {
							return []Item{items[0], page2}
						}
						return nil
					},
					SyncMode: true,
				}),
			},
		}
	}, nsgotest.Size(900, 680), nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}))

	if item := app.Find("id:gallery-item-cover-1"); !item.Props.NoFocus {
		t.Fatal("expected gallery item to have NoFocus=true")
	}
	if container := app.Find("id:gallery-container"); !container.Props.Focusable {
		t.Fatal("expected gallery container to be Focusable")
	}

	app.Focus("id:search-input")
	if focusedID != "search-input" {
		t.Fatalf("focusedID = %q, want search-input", focusedID)
	}
	app.Key("space")
	if spaceCalls != 0 {
		t.Fatalf("space fired while search-input was focused: %d", spaceCalls)
	}

	beforeInput := inputText
	app.Press("id:gallery-item-other-1")
	app.Key("space")
	if spaceCalls != 1 {
		t.Fatalf("spaceCalls after clicking item from input = %d, want 1", spaceCalls)
	}
	if inputText != beforeInput {
		t.Fatalf("inputText changed after clicking item and pressing space: %q -> %q", beforeInput, inputText)
	}

	app.Focus("id:toolbar-btn")
	if focusedID != "toolbar-btn" {
		t.Fatalf("focusedID = %q, want toolbar-btn", focusedID)
	}
	app.Key("space")
	if buttonPresses != 1 || spaceCalls != 1 {
		t.Fatalf("while button focused: buttonPresses=%d spaceCalls=%d, want 1 and 1", buttonPresses, spaceCalls)
	}

	app.Press("id:gallery-item-cover-1")
	app.Key("space")
	if buttonPresses != 1 || spaceCalls != 2 {
		t.Fatalf("after clicking item from button: buttonPresses=%d spaceCalls=%d, want 1 and 2", buttonPresses, spaceCalls)
	}

	app.Press("id:gallery-variant-toggle-cover-1")
	app.Find("id:gallery-pages-overlay-cover-1")
	if pageItem := app.Find("id:gallery-item-page-2"); !pageItem.Props.NoFocus {
		t.Fatal("expected fan page item to have NoFocus=true")
	}
	if coverItem := app.Find("id:gallery-pages-cover-cover-1"); !coverItem.Props.NoFocus {
		t.Fatal("expected overlay cover item to have NoFocus=true")
	}
	if backdrop := app.Find("id:gallery-pages-backdrop"); !backdrop.Props.NoFocus {
		t.Fatal("expected pages backdrop to have NoFocus=true")
	}

	app.Focus("id:toolbar-btn")
	app.Press("id:gallery-item-page-2")
	app.Key("space")
	if buttonPresses != 1 || spaceCalls != 3 {
		t.Fatalf("after clicking fan page item from button: buttonPresses=%d spaceCalls=%d, want 1 and 3", buttonPresses, spaceCalls)
	}

	app.Focus("id:toolbar-btn")
	app.Press("id:gallery-pages-backdrop")
	app.Key("space")
	if buttonPresses != 1 || spaceCalls != 4 {
		t.Fatalf("after clicking pages backdrop from button: buttonPresses=%d spaceCalls=%d, want 1 and 4", buttonPresses, spaceCalls)
	}

	app.Focus("id:toolbar-btn")
	app.Key("tab")
	if !app.Find("id:gallery-container").Focused {
		t.Fatal("expected Tab from toolbar-btn to focus gallery-container, skipping gallery items")
	}
	app.Key("space")
	if buttonPresses != 1 || spaceCalls != 5 {
		t.Fatalf("after tabbing to gallery-container: buttonPresses=%d spaceCalls=%d, want 1 and 5", buttonPresses, spaceCalls)
	}

	app.Focus("id:search-input")
	app.MouseDownAt("id:gallery-container", nsgocore.Point{X: 850, Y: 550}, nsgocore.MouseButtonLeft)
	app.MouseUpAt("id:gallery-container", nsgocore.Point{X: 850, Y: 550}, nsgocore.MouseButtonLeft)
	app.Key("space")
	if spaceCalls != 6 {
		t.Fatalf("after clicking empty gallery area from input: spaceCalls=%d, want 6", spaceCalls)
	}
}

func TestGalleryPagesOverlayFixedSizeScrollableAndLocksBackground(t *testing.T) {
	cover := Item{ID: "cover-1", Name: "Cover", Width: 600, Height: 800, VariantCount: 24}
	pages := make([]Item, 0, 25)
	pages = append(pages, cover)
	for i := 2; i <= 25; i++ {
		w, h := 600, 800
		if i%2 == 1 {
			w, h = 1200, 800
		}
		pages = append(pages, Item{
			ID:        fmt.Sprintf("page-%d", i),
			Name:      fmt.Sprintf("Page %d", i),
			Width:     w,
			Height:    h,
			VariantOf: "cover-1",
		})
	}
	items := make([]Item, 0, 24)
	items = append(items, cover)
	for i := 1; i < 24; i++ {
		items = append(items, Item{
			ID:     fmt.Sprintf("item-%d", i),
			Name:   fmt.Sprintf("Item %d", i),
			Width:  800,
			Height: 600,
		})
	}

	var rowHSig *nsgocore.Signal[float64]
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		rowHSig = nsgocore.NewSignal(cx, 100.0)
		return Render(cx, Spec{
			LayoutMode:        func() string { return ModeGrid },
			RowHeight:         rowHSig.Get,
			EnableTransitions: func() bool { return false },
			Count:             func() int { return len(items) },
			IDAt:              func(i int) string { return items[i].ID },
			DimsAt:            func(i int) (int, int) { return items[i].Width, items[i].Height },
			ItemAt:            func(i int, _ string) Item { return items[i] },
			VariantPagesAt: func(id string) []Item {
				if id == "cover-1" {
					return pages
				}
				return nil
			},
			SyncMode: true,
		})
	}, nsgotest.Size(1000, 680), nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}))

	if app.Find("id:gallery-list").Scroll.Behavior.NoScroll {
		t.Fatal("expected gallery scroll enabled before opening pages overlay")
	}

	app.Press("id:gallery-variant-toggle-cover-1")
	if !app.Find("id:gallery-list").Scroll.Behavior.NoScroll {
		t.Fatal("expected background gallery scroll locked while pages overlay is open")
	}
	overlayScroll := app.Find("id:gallery-pages-scroll")
	if overlayScroll.Scroll.Behavior.NoScroll {
		t.Fatal("expected pages overlay scroll view to be scrollable")
	}
	overlayCanvas := app.Find("id:gallery-pages-canvas")
	if overlayCanvas.Bounds().Size.Height <= 680 {
		t.Fatalf("expected 25-page overlay canvas height > 680 for scrolling, got %v", overlayCanvas.Bounds().Size.Height)
	}
	app.Find("id:gallery-pages-veil")
	app.Find("id:gallery-pages-header")
	app.Find("id:gallery-item-page-25")

	coverSmall := app.Find("id:gallery-pages-cover-cover-1").Bounds().Size
	p2Small := app.Find("id:gallery-item-page-2").Bounds().Size
	p3Small := app.Find("id:gallery-item-page-3").Bounds().Size
	if math.Abs(float64(coverSmall.Height)-pagesOverlayCardHeight) > 1 {
		t.Fatalf("cover height at small rowHeight = %v, want %v", coverSmall.Height, pagesOverlayCardHeight)
	}
	if math.Abs(float64(p2Small.Height)-pagesOverlayCardHeight) > 1 {
		t.Fatalf("page-2 height at small rowHeight = %v, want %v", p2Small.Height, pagesOverlayCardHeight)
	}
	if math.Abs(float64(p3Small.Height)-pagesOverlayCardHeight) > 1 {
		t.Fatalf("page-3 height at small rowHeight = %v, want %v", p3Small.Height, pagesOverlayCardHeight)
	}

	app.Key("Escape")
	if app.Exists("id:gallery-pages-overlay-cover-1") {
		t.Fatal("expected Escape to close pages overlay")
	}
	if app.Find("id:gallery-list").Scroll.Behavior.NoScroll {
		t.Fatal("expected background gallery scroll unlocked after Escape")
	}

	app.Post(func() { rowHSig.Set(360.0) })
	app.Settle()
	app.Press("id:gallery-variant-toggle-cover-1")
	if !app.Find("id:gallery-list").Scroll.Behavior.NoScroll {
		t.Fatal("expected background gallery scroll locked at large rowHeight")
	}
	coverLarge := app.Find("id:gallery-pages-cover-cover-1").Bounds().Size
	p2Large := app.Find("id:gallery-item-page-2").Bounds().Size
	p3Large := app.Find("id:gallery-item-page-3").Bounds().Size
	if coverLarge != coverSmall {
		t.Fatalf("cover size changed with gallery zoom: small=%+v large=%+v", coverSmall, coverLarge)
	}
	if p2Large != p2Small {
		t.Fatalf("page-2 size changed with gallery zoom: small=%+v large=%+v", p2Small, p2Large)
	}
	if p3Large != p3Small {
		t.Fatalf("page-3 size changed with gallery zoom: small=%+v large=%+v", p3Small, p3Large)
	}

	app.Press("id:gallery-pages-close")
	if app.Exists("id:gallery-pages-overlay-cover-1") {
		t.Fatal("expected close button to close pages overlay")
	}
	if app.Find("id:gallery-list").Scroll.Behavior.NoScroll {
		t.Fatal("expected background gallery scroll unlocked after close button")
	}
}

func TestGalleryPagesOverlayLeftRightAndDrag(t *testing.T) {
	cover := Item{ID: "cover-1", Name: "Cover", Width: 600, Height: 800, VariantCount: 2}
	page2 := Item{ID: "page-2", Name: "Page 2", Width: 600, Height: 800, VariantOf: "cover-1"}
	page3 := Item{ID: "page-3", Name: "Page 3", Width: 600, Height: 800, VariantOf: "cover-1"}
	other := Item{ID: "other-1", Name: "Other", Width: 800, Height: 600}
	items := []Item{cover, other}

	var overlayIDs []string
	var draggedIDs []string
	var appKeyEvents int

	var selected *nsgocore.Signal[[]string]
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		selected = nsgocore.NewSignalFunc[[]string](cx, []string{"cover-1"}, nil)
		cx.OnKey("left", func() { appKeyEvents++ })
		cx.OnKey("right", func() { appKeyEvents++ })
		return Render(cx, Spec{
			LayoutMode:        func() string { return ModeGrid },
			RowHeight:         func() float64 { return 180 },
			EnableTransitions: func() bool { return false },
			Count:             func() int { return len(items) },
			IDAt:              func(i int) string { return items[i].ID },
			DimsAt:            func(i int) (int, int) { return items[i].Width, items[i].Height },
			ItemAt:            func(i int, _ string) Item { return items[i] },
			SelectedIDs:       selected.Get,
			IsSelected:        func(id string) bool { return slices.Contains(selected.Get(), id) },
			SelectItem: func(id string, _, _ bool) {
				selected.Set([]string{id})
			},
			VariantPagesAt: func(id string) []Item {
				if id == "cover-1" {
					return []Item{cover, page2, page3}
				}
				return nil
			},
			OnPagesOverlayChange: func(coverID string) {
				overlayIDs = append(overlayIDs, coverID)
			},
			OnDragStart: func(id string) {
				draggedIDs = append(draggedIDs, id)
			},
			SyncMode: true,
		})
	}, nsgotest.Size(900, 680), nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}))

	app.Press("id:gallery-variant-toggle-cover-1")
	app.Find("id:gallery-pages-overlay-cover-1")
	if !slices.Equal(overlayIDs, []string{"cover-1"}) {
		t.Fatalf("overlayIDs after open = %v, want [cover-1]", overlayIDs)
	}

	app.Key("right")
	if !slices.Equal(selected.Get(), []string{"page-2"}) || appKeyEvents != 0 {
		t.Fatalf("after 1st right: selected=%v appKeyEvents=%d, want [page-2] and 0", selected.Get(), appKeyEvents)
	}
	app.Key("right")
	if !slices.Equal(selected.Get(), []string{"page-3"}) || appKeyEvents != 0 {
		t.Fatalf("after 2nd right: selected=%v appKeyEvents=%d, want [page-3] and 0", selected.Get(), appKeyEvents)
	}
	app.Key("right")
	if !slices.Equal(selected.Get(), []string{"cover-1"}) || appKeyEvents != 0 {
		t.Fatalf("after wrap right: selected=%v appKeyEvents=%d, want [cover-1] and 0", selected.Get(), appKeyEvents)
	}
	app.Key("left")
	if !slices.Equal(selected.Get(), []string{"page-3"}) || appKeyEvents != 0 {
		t.Fatalf("after wrap left: selected=%v appKeyEvents=%d, want [page-3] and 0", selected.Get(), appKeyEvents)
	}
	app.Key("left")
	if !slices.Equal(selected.Get(), []string{"page-2"}) || appKeyEvents != 0 {
		t.Fatalf("after 2nd left: selected=%v appKeyEvents=%d, want [page-2] and 0", selected.Get(), appKeyEvents)
	}

	app.Drag("id:gallery-pages-cover-cover-1", nsgocore.Point{X: 40, Y: 20})
	app.Drag("id:gallery-item-page-2", nsgocore.Point{X: 40, Y: 20})
	app.Drag("id:gallery-item-page-3", nsgocore.Point{X: 40, Y: 20})
	if !slices.Equal(draggedIDs, []string{"cover-1", "page-2", "page-3"}) {
		t.Fatalf("draggedIDs = %v, want [cover-1 page-2 page-3]", draggedIDs)
	}

	app.Press("id:gallery-pages-close")
	if app.Exists("id:gallery-pages-overlay-cover-1") {
		t.Fatal("expected overlay closed")
	}
	if !slices.Equal(overlayIDs, []string{"cover-1", ""}) {
		t.Fatalf("overlayIDs after close = %v, want [cover-1 \"\"]", overlayIDs)
	}
	app.Key("right")
	if appKeyEvents != 1 {
		t.Fatalf("expected right key to reach app handler after overlay close, got %d", appKeyEvents)
	}
}

func TestGalleryItemDropOverShrinkAnimation(t *testing.T) {
	if got := dropOverTransform(true, true, 0.92).Scale; got != 0.92 {
		t.Fatalf("dropOverTransform(true, true) = %v, want 0.92", got)
	}
	if got := dropOverTransform(true, false, 0.92).Scale; got != 1 {
		t.Fatalf("dropOverTransform(true, false) = %v, want 1", got)
	}
	if got := dropOverTransform(false, true, 0.92).Scale; got != 1 {
		t.Fatalf("dropOverTransform(false, true) = %v, want 1", got)
	}
	if got := dropOverTransition(true).Properties; got&nsgocore.TransitionTransform == 0 {
		t.Fatalf("expected TransitionTransform when motion is enabled, got %v", got)
	}
	if got := dropOverTransition(false).Properties; got&nsgocore.TransitionTransform != 0 {
		t.Fatalf("expected no TransitionTransform when motion is disabled, got %v", got)
	}

	items := []Item{
		{ID: "item-a", Name: "A", Width: 600, Height: 600},
		{ID: "item-b", Name: "B", Width: 600, Height: 600},
	}

	var motionMode *nsgocore.Signal[appui.MotionMode]
	var transitionsOn *nsgocore.Signal[bool]
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		motionMode = nsgocore.NewSignal(cx, appui.MotionEnabled)
		transitionsOn = nsgocore.NewSignal(cx, true)
		return Render(cx, Spec{
			LayoutMode:        func() string { return ModeGrid },
			RowHeight:         func() float64 { return 180 },
			EnableTransitions: transitionsOn.Get,
			MotionMode:        motionMode.Get,
			Count:             func() int { return len(items) },
			IDAt:              func(i int) string { return items[i].ID },
			DimsAt:            func(i int) (int, int) { return items[i].Width, items[i].Height },
			ItemAt:            func(i int, _ string) Item { return items[i] },
			SyncMode:          true,
		})
	}, nsgotest.Size(800, 600), nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}))

	thumbB := app.FindMounted("id:gallery-thumb-item-b")
	if thumbB.Style.Transition.Properties&nsgocore.TransitionTransform == 0 {
		t.Fatalf("expected TransitionTransform on gallery thumb with motion enabled, got %v", thumbB.Style.Transition.Properties)
	}

	app.Post(func() { motionMode.Set(appui.MotionReduced) })
	app.Settle()
	if got := app.FindMounted("id:gallery-thumb-item-b").Style.Transition.Properties; got&nsgocore.TransitionTransform != 0 {
		t.Fatalf("expected TransitionTransform disabled under MotionReduced, got %v", got)
	}

	app.Post(func() {
		motionMode.Set(appui.MotionEnabled)
		transitionsOn.Set(false)
	})
	app.Settle()
	if got := app.FindMounted("id:gallery-thumb-item-b").Style.Transition.Properties; got&nsgocore.TransitionTransform != 0 {
		t.Fatalf("expected TransitionTransform disabled when EnableTransitions=false, got %v", got)
	}
}

func TestGalleryVariantStyleCollageAndMaxThreePages(t *testing.T) {
	five := []Item{
		{ID: "p0"}, {ID: "p1"}, {ID: "p2"}, {ID: "p3"}, {ID: "p4"},
	}
	if got := len(collagePreviewItems(five)); got != 3 {
		t.Fatalf("collagePreviewItems len = %d, want 3", got)
	}

	rest0 := collageCardTransform(0, 3, false, false, true)
	hover2 := collageCardTransform(2, 3, true, false, true)
	drop2 := collageCardTransform(2, 3, false, true, true)
	if hover2.TranslateX <= collageCardTransform(2, 3, false, false, true).TranslateX {
		t.Fatalf("expected back collage card to fan outward on hover")
	}
	if drop2.Scale >= collageCardTransform(2, 3, false, false, true).Scale {
		t.Fatalf("expected back collage card to tuck smaller on drop-over")
	}
	if rest0.Scale >= 1 {
		t.Fatalf("expected front collage card slightly inset at rest, got %v", rest0.Scale)
	}

	cover := Item{ID: "cover-1", Name: "Cover", Width: 600, Height: 800, VariantCount: 4}
	pages := []Item{
		cover,
		{ID: "p1", Name: "P1", Width: 600, Height: 800, VariantOf: "cover-1"},
		{ID: "p2", Name: "P2", Width: 600, Height: 800, VariantOf: "cover-1"},
		{ID: "p3", Name: "P3", Width: 600, Height: 800, VariantOf: "cover-1"},
		{ID: "p4", Name: "P4", Width: 600, Height: 800, VariantOf: "cover-1"},
	}
	items := []Item{cover}

	var variantStyle *nsgocore.Signal[string]
	var selectedIDs *nsgocore.Signal[[]string]
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		variantStyle = nsgocore.NewSignal(cx, VariantStyleCollage)
		selectedIDs = nsgocore.NewSignalFunc[[]string](cx, nil, nil)
		return Render(cx, Spec{
			LayoutMode:        func() string { return ModeGrid },
			VariantStyle:      variantStyle.Get,
			RowHeight:         func() float64 { return 180 },
			EnableTransitions: func() bool { return true },
			Count:             func() int { return len(items) },
			IDAt:              func(i int) string { return items[i].ID },
			DimsAt:            func(i int) (int, int) { return items[i].Width, items[i].Height },
			ItemAt:            func(i int, _ string) Item { return items[i] },
			SelectedIDs:       selectedIDs.Get,
			IsSelected:        func(id string) bool { return slices.Contains(selectedIDs.Get(), id) },
			VariantPagesAt: func(id string) []Item {
				if id == "cover-1" {
					return pages
				}
				return nil
			},
			SyncMode: true,
		})
	}, nsgotest.Size(800, 600), nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}))

	collage := app.FindMounted("id:gallery-collage-cover-1")
	if collage.Style.Background != nsgocore.Transparent || collage.Style.BorderColor != nsgocore.Transparent {
		t.Fatalf("expected transparent collage container, got bg=%v border=%v", collage.Style.Background, collage.Style.BorderColor)
	}
	if app.Exists("id:gallery-thumb-ring-cover-1") {
		t.Fatal("expected no rectangular selection ring on collage item")
	}
	if app.Exists("id:gallery-drop-halo-cover-1") {
		t.Fatal("expected no rectangular drop halo on collage item")
	}
	app.Find("id:gallery-collage-card-cover-1-0")
	app.Find("id:gallery-collage-card-cover-1-1")
	app.Find("id:gallery-collage-card-cover-1-2")
	if app.Exists("id:gallery-collage-card-cover-1-3") {
		t.Fatal("expected collage to display at most 3 thumbnails")
	}
	if got := app.FindMounted("id:gallery-collage-outline-cover-1-0").Style.Opacity; got != 0 {
		t.Fatalf("unselected collage outline opacity = %v, want 0", got)
	}

	app.Post(func() { selectedIDs.Set([]string{"cover-1"}) })
	app.Settle()
	for idx := range 3 {
		if got := app.FindMounted(fmt.Sprintf("id:gallery-collage-outline-cover-1-%d", idx)).Style.Opacity; got != 1 {
			t.Fatalf("selected collage outline %d opacity = %v, want 1", idx, got)
		}
	}
	if len(collage.Children) != 6 {
		t.Fatalf("collage children len = %d, want 6 (3 outlines behind 3 cards)", len(collage.Children))
	}
	for i := range 3 {
		if collage.Children[i].Props.TestID[:24] != "gallery-collage-outline-" {
			t.Fatalf("child %d = %q, expected outline behind cards", i, collage.Children[i].Props.TestID)
		}
		if collage.Children[i+3].Props.TestID[:21] != "gallery-collage-card-" {
			t.Fatalf("child %d = %q, expected card in front of outlines", i+3, collage.Children[i+3].Props.TestID)
		}
	}

	app.Post(func() { variantStyle.Set(VariantStyleCover) })
	app.Settle()
	if app.Exists("id:gallery-collage-cover-1") {
		t.Fatal("expected collage hidden when VariantStyle is cover")
	}
}
