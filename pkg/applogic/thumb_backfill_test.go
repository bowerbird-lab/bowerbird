package applogic

import (
	"context"
	"testing"

	"bowerbird/core"
)

func TestThumbBackfillPauseAndViewportPriority(t *testing.T) {
	q := NewThumbBackfillQueue(ThumbBackfillConfig{})
	q.SetScrollPaused(true)
	if !q.IsPaused() {
		t.Fatal("expected queue paused")
	}

	items := []core.Item{
		{ID: "off", Extension: "jpg", FilePath: "/tmp/off.jpg"},
		{ID: "edge", Extension: "jpg", FilePath: "/tmp/edge.jpg"},
		{ID: "center", Extension: "jpg", FilePath: "/tmp/center.jpg"},
	}
	q.Backfill(items)
	if len(q.queue) != 0 {
		t.Fatalf("expected Backfill ignored while paused, got %d queued", len(q.queue))
	}

	q.SubmitViewport([]core.Item{items[2], items[1]})
	if q.IsPaused() {
		t.Fatal("expected SubmitViewport to unpause")
	}
	if len(q.queue) != 2 || q.queue[0].item.ID != "center" || q.queue[1].item.ID != "edge" {
		t.Fatalf("expected viewport priority [center edge], got %+v", q.queue)
	}

	q.SetScrollPaused(true)
	if len(q.queue) != 0 {
		t.Fatalf("expected non-force tasks cleared on pause, got %d", len(q.queue))
	}

	ctx, cancel := context.WithCancel(context.Background())
	q.inFlightCancel["edge"] = cancel
	q.inFlightForce["edge"] = false
	q.SubmitViewport([]core.Item{items[2]})
	if ctx.Err() == nil {
		t.Fatal("expected off-viewport in-flight non-force task cancelled")
	}

	q.finish(thumbTask{item: items[1], gen: q.currentGen()}, nil, context.Canceled)
	if q.failed["edge"] || q.attempts["edge"] != 0 {
		t.Fatalf("expected canceled task not counted as failure: failed=%v attempts=%d", q.failed["edge"], q.attempts["edge"])
	}

	q.SetScrollPaused(true)
	if n := q.Regenerate(items, []string{"off"}); n != 1 || len(q.queue) != 1 || !q.queue[0].force {
		t.Fatalf("expected forced Regenerate kept while paused, n=%d len=%d", n, len(q.queue))
	}
}
