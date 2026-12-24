//go:build darwin && !ios && cgo

package drag

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOutboundFileURLPasteboard(t *testing.T) {
	dir := t.TempDir()
	f1 := filepath.Join(dir, "alpha.png")
	f2 := filepath.Join(dir, "beta.jpg")
	if err := os.WriteFile(f1, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, []byte("jpg"), 0o644); err != nil {
		t.Fatal(err)
	}

	hasPlain, urlCount, nameCount, err := checkOutboundFileURLPasteboard([]string{f1, f2})
	if err != nil {
		t.Fatalf("checkOutboundFileURLPasteboard: %v", err)
	}
	if hasPlain {
		t.Fatal("outbound file pasteboard must not contain public.utf8-plain-text")
	}
	if urlCount != 2 {
		t.Fatalf("urlCount = %d, want 2", urlCount)
	}
	if nameCount != 2 {
		t.Fatalf("filenameCount = %d, want 2", nameCount)
	}
}
