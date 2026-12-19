//go:build darwin && !ios

package core

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestGetSystemFileIconPNG_PureGo(t *testing.T) {
	pngBytes := GetSystemFileIconPNG("txt", "")
	if len(pngBytes) == 0 {
		t.Fatal("expected non-empty PNG for .txt extension")
	}
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("failed to decode PNG for .txt: %v", err)
	}
	if img.Bounds().Dx() <= 0 || img.Bounds().Dy() <= 0 {
		t.Fatalf("unexpected icon dimensions: %v", img.Bounds())
	}

	// Verify file-path lookup works as well.
	tmp := filepath.Join(t.TempDir(), "sample.txt")
	if err := os.WriteFile(tmp, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	filePNG := GetSystemFileIconPNG("txt", tmp)
	if len(filePNG) == 0 {
		t.Fatal("expected non-empty PNG for existing file path")
	}
	if _, err := png.Decode(bytes.NewReader(filePNG)); err != nil {
		t.Fatalf("failed to decode PNG for file path: %v", err)
	}
}
