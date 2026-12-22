package gallery

import (
	"fmt"
	"math"
	"testing"
	"time"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestShuffleModesCycleAndWrapExact(t *testing.T) {
	if got := resolveConcreteShuffleMode(ShuffleModeAuto, 1); got != ShuffleModeSlots {
		t.Fatalf("seq 1 = %q, want slots", got)
	}
	if got := resolveConcreteShuffleMode(ShuffleModeAuto, 2); got != ShuffleModeVortex {
		t.Fatalf("seq 2 = %q, want vortex", got)
	}
	if got := resolveConcreteShuffleMode(ShuffleModeAuto, 3); got != ShuffleModeConveyor {
		t.Fatalf("seq 3 = %q, want conveyor", got)
	}
	if got := resolveConcreteShuffleMode(ShuffleModeAuto, 4); got != ShuffleModeSlots {
		t.Fatalf("seq 4 = %q, want slots", got)
	}
	if got := resolveConcreteShuffleMode(ShuffleModeVortex, 1); got != ShuffleModeVortex {
		t.Fatalf("explicit mode = %q, want vortex", got)
	}

	items := make([]Item, 18)
	ratios := make([]float32, len(items))
	for i := range items {
		items[i] = Item{
			ID:        fmt.Sprintf("s-%d", i),
			Name:      fmt.Sprintf("Item %d", i),
			Width:     1600,
			Height:    1000,
			Extension: "png",
			MediaKind: "image",
		}
		ratios[i] = 1.6
	}
	ps := computePlanState(layoutPrefs{layoutMode: ModeGrid, rowHeight: 3}, ratios, 900, len(items), items[0].ID)

	for _, mode := range []ShuffleMode{ShuffleModeConveyor, ShuffleModeSlots, ShuffleModeVortex} {
		snap := buildShuffleSnapshot(
			ShuffleRequest{ID: 7, Mode: mode},
			ps, 0, 720, 0,
			func(i int) string { return items[i].ID },
			func(int) string { return "" },
		)
		if snap == nil {
			t.Fatalf("mode %q returned nil snapshot", mode)
		}
		if len(snap.cards) == 0 || len(snap.rows) == 0 {
			t.Fatalf("mode %q returned empty rows/cards", mode)
		}
		for _, r := range snap.rows {
			if r.wraps != math.Trunc(r.wraps) || r.wraps < 2 {
				t.Fatalf("mode %q row %d wraps=%v should be integer >= 2", mode, r.rowIdx, r.wraps)
			}
			for _, c := range r.cards {
				rawEnd := float64(c.x) + r.dir*r.wraps*r.wrapW
				wrapped := wrapOffset(rawEnd+80, r.wrapW) - 80
				if math.Abs(wrapped-float64(c.x)) > 1e-4 {
					t.Fatalf("mode %q row %d card %s did not return cleanly: got %v want %v", mode, r.rowIdx, c.id, wrapped, c.x)
				}
			}
		}
	}
}

func TestGalleryShuffleTriggersMidpointAndComplete(t *testing.T) {
	items := make([]Item, 12)
	for i := range items {
		items[i] = Item{
			ID:        fmt.Sprintf("item-%02d", i),
			Name:      fmt.Sprintf("Sample %02d", i),
			Width:     1000,
			Height:    1000,
			Extension: "png",
			MediaKind: "image",
		}
	}
	var reqSig *nsgocore.Signal[*ShuffleRequest]
	var midpointID, completeID uint64
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		reqSig = nsgocore.NewSignalFunc[*ShuffleRequest](cx, nil, nil)
		return Render(cx, Spec{
			LayoutMode:        func() string { return ModeGrid },
			RowHeight:         func() float64 { return 180 },
			EnableTransitions: func() bool { return false },
			DataRev:           func() int { return len(items) },
			Count:             func() int { return len(items) },
			IDAt:              func(i int) string { return items[i].ID },
			DimsAt:            func(i int) (int, int) { return items[i].Width, items[i].Height },
			ItemAt:            func(i int, _ string) Item { return items[i] },
			ShuffleRequest:    reqSig.Get,
			OnShuffleMidpoint: func(id uint64) { midpointID = id },
			OnShuffleComplete: func(id uint64) { completeID = id },
			SyncMode:          true,
		})
	}, nsgotest.Size(960, 720))
	_ = app

	reqSig.Set(&ShuffleRequest{ID: 42, Mode: ShuffleModeSlots})
	app.Settle()

	if midpointID != 42 || completeID != 42 {
		t.Fatalf("expected midpoint=42 complete=42, got midpoint=%d complete=%d", midpointID, completeID)
	}
}

func TestGalleryShuffleGPUOverlayAllModes(t *testing.T) {
	if mod := getShuffleShaderModule(); mod == nil {
		t.Fatal("expected compiled WGSL shuffle shader module")
	}

	modes := []ShuffleMode{ShuffleModeSlots, ShuffleModeConveyor, ShuffleModeVortex}
	for idx, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			items := make([]Item, 8)
			ratios := make([]float32, len(items))
			for i := range items {
				items[i] = Item{
					ID:        fmt.Sprintf("gpu-%s-%02d", mode, i),
					Name:      fmt.Sprintf("Item %02d", i),
					Width:     1200,
					Height:    900,
					Extension: "png",
					MediaKind: "image",
				}
				ratios[i] = 1.33
			}

			ps := computePlanState(layoutPrefs{layoutMode: ModeGrid, rowHeight: 3}, ratios, 480, len(items), items[0].ID)
			snap := buildShuffleSnapshot(
				ShuffleRequest{ID: uint64(200 + idx), Mode: mode},
				ps, 0, 360, 0,
				func(i int) string { return items[i].ID },
				func(int) string { return "" },
			)
			if snap == nil {
				t.Fatalf("mode %q: nil snapshot", mode)
			}
			atlas := newShuffleAtlas(colorToRGBA(nsgocore.RGB(0x20222a)))
			sim := newShuffleSim(snap, atlas)
			var midFired, finished bool
			var totalInstances int
			for step := 0; step < 260 && !finished; step++ {
				flat, conveyor, done := sim.step(1.0/60.0, func() []shuffleTargetSlot {
					midFired = true
					return buildShuffleTargetSlots(ps, 0, 360, 0, func(i int) string { return items[i].ID }, func(int) string { return "" })
				})
				totalInstances += len(flat)
				for _, b := range conveyor {
					totalInstances += len(b.cards)
				}
				if done {
					finished = true
				}
			}
			if !midFired {
				t.Fatalf("mode %q: midpoint did not fire", mode)
			}
			if !finished {
				t.Fatalf("mode %q: simulation did not settle", mode)
			}
			if totalInstances == 0 {
				t.Fatalf("mode %q: expected non-zero card instances", mode)
			}

			var reqSig *nsgocore.Signal[*ShuffleRequest]
			reqID := uint64(100 + idx)
			app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
				reqSig = nsgocore.NewSignalFunc[*ShuffleRequest](cx, nil, nil)
				return Render(cx, Spec{
					LayoutMode:        func() string { return ModeGrid },
					RowHeight:         func() float64 { return 180 },
					EnableTransitions: func() bool { return false },
					DataRev:           func() int { return len(items) },
					Count:             func() int { return len(items) },
					IDAt:              func(i int) string { return items[i].ID },
					DimsAt:            func(i int) (int, int) { return items[i].Width, items[i].Height },
					ItemAt:            func(i int, _ string) Item { return items[i] },
					ShuffleRequest:    reqSig.Get,
				})
			}, nsgotest.Size(160, 120), nsgotest.ManualFrames())

			app.Settle()
			reqSig.Set(&ShuffleRequest{ID: reqID, Mode: mode})
			app.Settle()

			var drew bool
			for range 3 {
				app.Advance(16 * time.Millisecond)
				for _, fr := range app.GPUFrames() {
					if fr.DrawsCount > 0 {
						drew = true
					}
				}
			}
			if !drew {
				t.Fatalf("mode %q: expected GPU draw calls during shuffle", mode)
			}
		})
	}
}
