//go:build linux && !android

package drag

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestInitLinuxDrag(t *testing.T) {
	if err := initLinuxDrag(); err != nil {
		t.Fatalf("initLinuxDrag failed: %v", err)
	}
	if cbIdleDispatch == 0 || cbDragDropPerformed == 0 || cbDragFinished == 0 || cbDragCancel == 0 {
		t.Fatal("expected purego callbacks to be initialized")
	}
}

func TestLinuxFileListContentProvider(t *testing.T) {
	if err := initLinuxDrag(); err != nil {
		t.Fatalf("initLinuxDrag failed: %v", err)
	}
	tmp := filepath.Join(t.TempDir(), "测试 图片.png")
	if err := os.WriteFile(tmp, []byte("fake png"), 0o644); err != nil {
		t.Fatal(err)
	}

	valueMIME := "application/x-nsgo-value.626f776572626972642e6974656d73"
	provider := newDragContentProvider([]string{tmp}, valueMIME, []byte(`{"itemIds":["a"]}`))
	if provider == 0 {
		t.Fatal("expected non-zero GdkContentProvider")
	}
	defer gObjectUnref(provider)

	mimes := contentProviderMimeTypes(provider)
	if !slices.Contains(mimes, "text/uri-list") {
		t.Fatalf("expected text/uri-list in %v", mimes)
	}
	if !slices.Contains(mimes, valueMIME) {
		t.Fatalf("expected %s in %v", valueMIME, mimes)
	}
	uriList := buildURIList([]string{tmp})
	if !strings.HasPrefix(uriList, "file://") || !strings.HasSuffix(uriList, "\r\n") || !strings.Contains(uriList, "%20") {
		t.Fatalf("unexpected uri-list: %q", uriList)
	}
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
