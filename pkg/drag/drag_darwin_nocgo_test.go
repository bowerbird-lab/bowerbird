//go:build darwin && !ios && !cgo

package drag

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInitDarwinDragNoCgo(t *testing.T) {
	if err := initDarwinDrag(); err != nil {
		t.Fatalf("initDarwinDrag failed: %v", err)
	}
	if darwinDragSource == 0 {
		t.Fatal("expected darwinDragSource singleton to be initialized")
	}
}

func TestStartNativeFilesDragValidationNoCgo(t *testing.T) {
	var ended bool
	if err := StartFiles(nil, Options{OnEnd: func() { ended = true }}); err == nil {
		t.Fatal("expected error for empty paths")
	}
	if !ended {
		t.Fatal("expected onEnd to be called on empty paths")
	}

	ended = false
	if err := StartFiles([]string{filepath.Join(t.TempDir(), "missing.png")}, Options{OnEnd: func() { ended = true }}); err == nil {
		t.Fatal("expected error for nonexistent file")
	}
	if !ended {
		t.Fatal("expected onEnd to be called when no files exist")
	}
}

func TestCopyFilesToClipboardNoCgo(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "sample.txt")
	if err := os.WriteFile(tmp, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := CopyFiles([]string{tmp}); err != nil {
		t.Fatalf("CopyFiles failed: %v", err)
	}
}
