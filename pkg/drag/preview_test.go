package drag

import (
	"image"
	"image/color"
	"testing"
)

func TestRenderFileIconPreview(t *testing.T) {
	accent := color.NRGBA{R: 0x8B, G: 0x5C, B: 0xF6, A: 0xFF}

	for _, tc := range []struct {
		name     string
		label    string
		wantText bool
	}{
		{name: "short", label: "GLB", wantText: true},
		{name: "dotted", label: ".pdf", wantText: true},
		{name: "empty", label: "", wantText: false},
		{name: "long", label: "SUPERLONGEXTENSION", wantText: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img := RenderFileIconPreview(tc.label, accent)
			if img == nil {
				t.Fatal("expected non-nil image")
			}
			b := img.Bounds()
			if b.Dx() != FileIconPreviewWidth || b.Dy() != FileIconPreviewHeight {
				t.Fatalf("size = %dx%d, want %dx%d", b.Dx(), b.Dy(), FileIconPreviewWidth, FileIconPreviewHeight)
			}
			_, _, _, ca := img.At(0, 0).RGBA()
			if ca != 0 {
				t.Fatalf("top-left outer corner alpha = %d, want 0", ca)
			}
			_, _, _, midA := img.At(b.Dx()/2, b.Dy()/2).RGBA()
			if midA < 0xF000 {
				t.Fatalf("interior alpha = %d, want opaque", midA)
			}
			cr, cg, cb, _ := img.At(b.Dx()/2, b.Dy()/2).RGBA()
			if cr == 0 && cg == 0 && cb == 0 {
				t.Fatal("interior pixel is unexpectedly black")
			}
			brightPixels := 0
			for y := int(float64(b.Dy()) * 0.58); y < int(float64(b.Dy())*0.84); y++ {
				for x := int(float64(b.Dx()) * 0.18); x < int(float64(b.Dx())*0.82); x++ {
					r, g, bl, a := img.At(x, y).RGBA()
					if a > 0xE000 && r > 0xD000 && g > 0xD000 && bl > 0xD000 {
						brightPixels++
					}
				}
			}
			if tc.wantText && brightPixels < 20 {
				t.Fatalf("expected white text pixels in lower half for %q, got %d", tc.label, brightPixels)
			}
			if !tc.wantText && brightPixels > 0 {
				t.Fatalf("expected no white text pixels in lower half for empty label, got %d", brightPixels)
			}
		})
	}
}

func TestBuildPreviewWithOptionsCountBadge(t *testing.T) {
	solid := image.NewRGBA(image.Rect(0, 0, 120, 120))
	for y := range 120 {
		for x := range 120 {
			solid.SetRGBA(x, y, color.RGBA{R: 40, G: 110, B: 190, A: 255})
		}
	}
	load := func(int) image.Image { return solid }

	without := BuildPreviewWithOptions(4, load, PreviewOptions{TotalCount: 7, ShowCountBadge: false})
	with := BuildPreviewWithOptions(4, load, PreviewOptions{TotalCount: 7, ShowCountBadge: true})
	if without == nil || with == nil {
		t.Fatal("expected non-nil previews")
	}
	if with.Image.Bounds().Dx() != PreviewStackCanvas || with.Image.Bounds().Dy() != PreviewStackCanvas {
		t.Fatalf("size = %v, want %dx%d", with.Image.Bounds().Size(), PreviewStackCanvas, PreviewStackCanvas)
	}
	if with.Hotspot != image.Pt(PreviewStackCanvas/2, PreviewStackCanvas/2) {
		t.Fatalf("hotspot = %v, want (%d,%d)", with.Hotspot, PreviewStackCanvas/2, PreviewStackCanvas/2)
	}

	countRed := func(img image.Image) int {
		b := img.Bounds()
		n := 0
		for y := 0; y < b.Dy()/3; y++ {
			for x := b.Dx() * 2 / 3; x < b.Dx(); x++ {
				r, g, bl, a := img.At(x, y).RGBA()
				if a > 0xE000 && r > 0xC000 && g < 0x7000 && bl < 0x7000 {
					n++
				}
			}
		}
		return n
	}

	if got := countRed(without.Image); got != 0 {
		t.Fatalf("unexpected red badge pixels without ShowCountBadge: %d", got)
	}
	if got := countRed(with.Image); got < 50 {
		t.Fatalf("expected red count badge pixels in top-right corner, got %d", got)
	}
}

func TestRoundPreviewLayerPreservesTransparentCorners(t *testing.T) {
	icon := image.NewRGBA(image.Rect(0, 0, 80, 80))
	for y := 20; y < 60; y++ {
		for x := 20; x < 60; x++ {
			icon.SetRGBA(x, y, color.RGBA{R: 50, G: 120, B: 200, A: 255})
		}
	}
	rounded := roundPreviewLayer(icon)
	for _, pt := range []image.Point{{0, 0}, {79, 0}, {0, 79}, {79, 79}, {10, 10}} {
		_, _, _, a := rounded.At(pt.X, pt.Y).RGBA()
		if a != 0 {
			t.Fatalf("transparent pixel at %v got alpha %d, want 0", pt, a)
		}
	}
	_, _, _, centerA := rounded.At(40, 40).RGBA()
	if centerA != 0xFFFF {
		t.Fatalf("center alpha = %d, want opaque", centerA)
	}
}
