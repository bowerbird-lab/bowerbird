package core

import (
	"fmt"
	"image"
	"image/color"
	"testing"
)

func BenchmarkCoreHotPaths(b *testing.B) {
	b.Run("NaturalLess_30k_sort", func(b *testing.B) {
		base := make([]Item, 5000)
		for i := range base {
			base[i] = Item{
				ID:   fmt.Sprintf("id-%06d", i),
				Name: fmt.Sprintf("Asset_%d_photo_%d.png", (i*7919)%5000, i%97),
			}
		}
		buf := make([]Item, len(base))
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			copy(buf, base)
			sortItemsByName(buf, false)
		}
	})

	b.Run("ExtractPaletteAndMeta_256x256", func(b *testing.B) {
		img := image.NewRGBA(image.Rect(0, 0, 256, 256))
		for y := 0; y < 256; y++ {
			for x := 0; x < 256; x++ {
				img.SetRGBA(x, y, color.RGBA{
					R: uint8((x * 3) & 0xFF),
					G: uint8((y * 5) & 0xFF),
					B: uint8(((x + y) * 7) & 0xFF),
					A: 255,
				})
			}
		}
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			_, _, _ = ExtractPaletteAndMeta(img, img, 1920, 1080, "png", "")
		}
	})

	b.Run("Cached_5000_QueryPage_Unfiltered", func(b *testing.B) {
		mgr := benchmarkWorkspaceSeed(b, 5000)
		spec, _ := ParseQuery("")
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			if _, err := mgr.QueryPage(spec, "desc", 0, 200, nil, false); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Cached_5000_QueryPage_Tag", func(b *testing.B) {
		mgr := benchmarkWorkspaceSeed(b, 5000)
		spec, _ := ParseQuery("tag:tag-7")
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			if _, err := mgr.QueryPage(spec, "desc", 0, 200, nil, false); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Cached_5000_QueryPage_Color", func(b *testing.B) {
		mgr := benchmarkWorkspaceSeed(b, 5000)
		spec, _ := ParseQuery("color:#EF4444")
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			if _, err := mgr.QueryPage(spec, "desc", 0, 200, nil, false); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Cached_5000_QueryPage_FolderScope", func(b *testing.B) {
		mgr := benchmarkWorkspaceSeed(b, 5000)
		spec, _ := ParseQuery("")
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			if _, err := mgr.QueryPage(spec, "desc", 0, 200, []string{"f-007"}, false); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Cached_5000_WorkspaceStats", func(b *testing.B) {
		mgr := benchmarkWorkspaceSeed(b, 5000)
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			if _, err := mgr.WorkspaceStats("desc"); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Cached_5000_FolderPreviews_20groups", func(b *testing.B) {
		mgr := benchmarkWorkspaceSeed(b, 5000)
		groups := make([][]string, 20)
		for i := range groups {
			groups[i] = []string{fmt.Sprintf("f-%03d", i)}
		}
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			if _, err := mgr.FolderPreviews(groups, "desc"); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Disk_30000_FilteredTagQuery", func(b *testing.B) {
		mgr := diskWorkspaceSeed(b, 30000)
		spec, _ := ParseQuery("tag:reference rating:3")
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			if _, err := mgr.QueryPage(spec, "desc", 0, 96, nil, false); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Disk_30000_FilteredColorQuery", func(b *testing.B) {
		mgr := diskWorkspaceSeed(b, 30000)
		spec, _ := ParseQuery("color:#FF0000")
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			if _, err := mgr.QueryPage(spec, "desc", 0, 96, nil, false); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Disk_30000_WorkspaceStats", func(b *testing.B) {
		mgr := diskWorkspaceSeed(b, 30000)
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			if _, err := mgr.WorkspaceStats("desc"); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Disk_30000_FolderPreviews_10groups", func(b *testing.B) {
		mgr := diskWorkspaceSeed(b, 30000)
		groups := make([][]string, 10)
		for i := range groups {
			if i == 0 {
				groups[i] = []string{"f1"}
			} else {
				groups[i] = []string{fmt.Sprintf("f-%d", i)}
			}
		}
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			if _, err := mgr.FolderPreviews(groups, "desc"); err != nil {
				b.Fatal(err)
			}
		}
	})
}
