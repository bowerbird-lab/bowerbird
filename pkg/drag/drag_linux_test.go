//go:build linux && !android

package drag

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInitLinuxDrag(t *testing.T) {
	if err := initLinuxDrag(); err != nil {
		t.Fatalf("initLinuxDrag failed: %v", err)
	}
	if cbIdleDispatch == 0 || cbDragDropPerformed == 0 || cbDragCancel == 0 {
		t.Fatal("expected purego callbacks to be initialized")
	}
}

func TestLinuxFileListContentProvider(t *testing.T) {
	if err := initLinuxDrag(); err != nil {
		t.Fatalf("initLinuxDrag failed: %v", err)
	}
	tmp := filepath.Join(t.TempDir(), "sample.png")
	if err := os.WriteFile(tmp, []byte("fake png"), 0o644); err != nil {
		t.Fatal(err)
	}

	provider := newFileListContentProvider([]string{tmp})
	if provider == 0 {
		t.Fatal("expected non-zero GdkContentProvider")
	}
	gObjectUnref(provider)
}

func TestLinuxAugmentPasteboardForTesting(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "sample.txt")
	if err := os.WriteFile(f, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := AugmentPasteboardForTesting([]string{f})
	if err != nil {
		t.Fatalf("AugmentPasteboardForTesting failed: %v", err)
	}
	if len(out) != 1 || out[0] != f {
		t.Fatalf("got %v, want [%s]", out, f)
	}
	if _, err := AugmentPasteboardForTesting([]string{dir}); err == nil {
		t.Fatal("expected error for directory")
	}
}
