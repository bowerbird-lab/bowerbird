package core

import (
	"testing"
)

func TestCanvasPositionsPerScopeAndCleanup(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")
	mgr := NewLibraryManager()
	t.Cleanup(func() { _ = mgr.CloseLibrary() })
	if _, err := mgr.CreateLibrary(t.TempDir(), "CanvasTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	parent, err := mgr.CreateFolder("Parent", "")
	if err != nil {
		t.Fatalf("CreateFolder parent: %v", err)
	}
	child, err := mgr.CreateFolder("Child", parent.ID)
	if err != nil {
		t.Fatalf("CreateFolder child: %v", err)
	}

	if err := mgr.SaveCanvasPositions("all", map[string]CanvasItemPosition{
		"item1": {X: 10, Y: 20, ZOrder: 3},
	}); err != nil {
		t.Fatalf("SaveCanvasPositions all: %v", err)
	}
	if err := mgr.SaveCanvasPositions("folder:"+parent.ID, map[string]CanvasItemPosition{
		"item1": {X: 100, Y: 200, ZOrder: 7},
	}); err != nil {
		t.Fatalf("SaveCanvasPositions parent: %v", err)
	}
	if err := mgr.SaveCanvasPositions("folder:"+child.ID, map[string]CanvasItemPosition{
		"item1": {X: -50, Y: -80, ZOrder: 9},
		"item2": {X: 30, Y: 40, ZOrder: 2},
	}); err != nil {
		t.Fatalf("SaveCanvasPositions child: %v", err)
	}

	allPos, err := mgr.GetCanvasPositions("all")
	if err != nil || allPos["item1"] != (CanvasItemPosition{X: 10, Y: 20, ZOrder: 3}) {
		t.Fatalf("allPos = %+v, err=%v", allPos, err)
	}
	parentPos, err := mgr.GetCanvasPositions("folder:" + parent.ID)
	if err != nil || parentPos["item1"] != (CanvasItemPosition{X: 100, Y: 200, ZOrder: 7}) {
		t.Fatalf("parentPos = %+v, err=%v", parentPos, err)
	}
	childPos, err := mgr.GetCanvasPositions("folder:" + child.ID)
	if err != nil || childPos["item1"] != (CanvasItemPosition{X: -50, Y: -80, ZOrder: 9}) {
		t.Fatalf("childPos = %+v, err=%v", childPos, err)
	}

	if err := mgr.DeleteFolder(parent.ID); err != nil {
		t.Fatalf("DeleteFolder parent: %v", err)
	}
	if p, _ := mgr.GetCanvasPositions("folder:" + parent.ID); len(p) != 0 {
		t.Fatalf("expected parent canvas positions deleted, got %+v", p)
	}
	if p, _ := mgr.GetCanvasPositions("folder:" + child.ID); len(p) != 0 {
		t.Fatalf("expected child canvas positions deleted, got %+v", p)
	}
	if p, _ := mgr.GetCanvasPositions("all"); p["item1"].X != 10 {
		t.Fatalf("expected all canvas positions preserved, got %+v", p)
	}

	if err := mgr.DeleteItem("item1"); err != nil {
		t.Fatalf("DeleteItem: %v", err)
	}
	if p, _ := mgr.GetCanvasPositions("all"); len(p) != 0 {
		t.Fatalf("expected item1 removed from all canvas positions, got %+v", p)
	}
}
