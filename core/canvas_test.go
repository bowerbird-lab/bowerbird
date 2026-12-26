package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCanvasesSQLitePureDataCRUD(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")
	mgr := NewLibraryManager()
	t.Cleanup(func() { _ = mgr.CloseLibrary() })
	libDir := t.TempDir()
	info, err := mgr.CreateLibrary(libDir, "CanvasPureData")
	if err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	c1, err := mgr.CreateCanvas("Moodboard", "item-a", "item-b")
	if err != nil {
		t.Fatalf("CreateCanvas: %v", err)
	}
	if c1.Name != "Moodboard" || c1.ItemCount != 2 || len(c1.Data.Nodes) != 2 {
		t.Fatalf("unexpected c1: %+v", c1)
	}

	c1.Data.Strokes = append(c1.Data.Strokes,
		CanvasStroke{
			ID:     "st-free",
			Tool:   CanvasStrokeToolBrush,
			Color:  "#EF4444",
			Width:  6,
			Points: []CanvasStrokePoint{{X: 10, Y: 20}, {X: 50, Y: 80}},
		},
		CanvasStroke{
			ID:           "st-item-a",
			Tool:         CanvasStrokeToolBrush,
			Color:        "#3B82F6",
			Width:        4,
			TargetItemID: c1.Data.Nodes[0].ID,
			Points:       []CanvasStrokePoint{{X: 0.1, Y: 0.2}, {X: 0.8, Y: 0.9}},
		},
	)
	c1.Data.Camera = CanvasCamera{X: -40, Y: 120, Zoom: 1.5}
	if err := mgr.SaveCanvasData(c1.ID, c1.Data); err != nil {
		t.Fatalf("SaveCanvasData: %v", err)
	}

	loaded, err := mgr.GetCanvas(c1.ID)
	if err != nil {
		t.Fatalf("GetCanvas: %v", err)
	}
	if loaded.StrokeCount != 2 || loaded.Data.Camera.Zoom != 1.5 || loaded.Data.Camera.X != -40 {
		t.Fatalf("unexpected loaded canvas: %+v", loaded)
	}

	updated, err := mgr.AddItemsToCanvas(c1.ID, []string{"item-b", "item-c"})
	if err != nil {
		t.Fatalf("AddItemsToCanvas: %v", err)
	}
	if updated.ItemCount != 3 {
		t.Fatalf("expected 3 items after deduped add, got %d", updated.ItemCount)
	}

	if err := mgr.RenameCanvas(c1.ID, "Hero Board"); err != nil {
		t.Fatalf("RenameCanvas: %v", err)
	}
	dup, err := mgr.DuplicateCanvas(c1.ID, "Hero Copy")
	if err != nil {
		t.Fatalf("DuplicateCanvas: %v", err)
	}
	if dup.ItemCount != 3 || dup.StrokeCount != 2 {
		t.Fatalf("unexpected dup counts: %+v", dup)
	}

	if err := mgr.ReorderCanvases([]string{dup.ID, c1.ID}); err != nil {
		t.Fatalf("ReorderCanvases: %v", err)
	}
	list, err := mgr.ListCanvases()
	if err != nil {
		t.Fatalf("ListCanvases: %v", err)
	}
	if len(list) != 2 || list[0].ID != dup.ID || list[1].ID != c1.ID || list[1].Name != "Hero Board" {
		t.Fatalf("unexpected list order: %+v", list)
	}

	if _, err := os.Stat(filepath.Join(info.Path, "canvases")); err == nil {
		t.Fatal("expected no canvases directory on disk (pure SQLite data)")
	}

	if err := mgr.DeleteItem("item-a"); err != nil {
		t.Fatalf("DeleteItem: %v", err)
	}
	afterDel, err := mgr.GetCanvas(c1.ID)
	if err != nil {
		t.Fatalf("GetCanvas after DeleteItem: %v", err)
	}
	if afterDel.ItemCount != 2 {
		t.Fatalf("expected item-a removed from canvas, got %d nodes", afterDel.ItemCount)
	}
	if afterDel.StrokeCount != 1 || afterDel.Data.Strokes[0].ID != "st-free" {
		t.Fatalf("expected stroke attached to deleted item-a removed, got %+v", afterDel.Data.Strokes)
	}

	if err := mgr.DeleteCanvas(dup.ID); err != nil {
		t.Fatalf("DeleteCanvas: %v", err)
	}
	list, _ = mgr.ListCanvases()
	if len(list) != 1 {
		t.Fatalf("expected 1 canvas left, got %d", len(list))
	}

	dropped, err := mgr.AddItemsToCanvasAt(c1.ID, []string{"item-b", "item-b"}, 500, 300)
	if err != nil {
		t.Fatalf("AddItemsToCanvasAt: %v", err)
	}
	if dropped.ItemCount != 4 {
		t.Fatalf("expected duplicates allowed on canvas drop (2 -> 4 nodes), got %d", dropped.ItemCount)
	}
}
