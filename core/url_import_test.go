package core_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"

	"bowerbird/core"
)

func TestImportFromURLSkipURL(t *testing.T) {
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(buf.Bytes())
	}))
	defer srv.Close()

	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	mgr := core.NewLibraryManager()
	if _, err := mgr.CreateLibrary(t.TempDir(), "URLTest"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mgr.CloseLibrary() })

	withURL, err := mgr.ImportFromURLWithOptions(srv.URL+"/with.png", core.ImportItemOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if withURL.URL != srv.URL+"/with.png" {
		t.Fatalf("URL = %q, want source URL", withURL.URL)
	}

	img.Set(1, 0, color.RGBA{B: 255, A: 255})
	buf.Reset()
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	withoutURL, err := mgr.ImportFromURLWithOptions(srv.URL+"/without.png", core.ImportItemOptions{SkipURL: true})
	if err != nil {
		t.Fatal(err)
	}
	if withoutURL.URL != "" {
		t.Fatalf("URL = %q, want empty when SkipURL is set", withoutURL.URL)
	}
}

func TestImportFromURLReportsDownloadProgress(t *testing.T) {
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	img.Set(2, 2, color.RGBA{G: 200, A: 255})
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	payload := buf.Bytes()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	mgr := core.NewLibraryManager()
	if _, err := mgr.CreateLibrary(t.TempDir(), "URLProgressTest"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mgr.CloseLibrary() })

	var lastReceived, lastTotal int64
	var calls int
	if _, err := mgr.ImportFromURLWithOptions(srv.URL+"/pic.png", core.ImportItemOptions{
		OnDownloadProgress: func(received, total int64) {
			calls++
			lastReceived = received
			lastTotal = total
		},
	}); err != nil {
		t.Fatal(err)
	}
	if calls < 2 {
		t.Fatalf("OnDownloadProgress calls = %d, want >= 2", calls)
	}
	if lastReceived != int64(len(payload)) || lastTotal != int64(len(payload)) {
		t.Fatalf("last progress = (%d/%d), want (%d/%d)", lastReceived, lastTotal, len(payload), len(payload))
	}
}
