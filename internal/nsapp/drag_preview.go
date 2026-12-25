package nsapp

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"path/filepath"
	"strings"

	"bowerbird/core"
	"bowerbird/pkg/thumb"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/owocc/bowerbird/drag"
)

func dragPreviewImageSource(p *drag.Preview) (nsgocore.ImageSource, nsgocore.Point) {
	if p == nil {
		return nsgocore.ImageSource{}, nsgocore.Point{}
	}
	hotspot := nsgocore.Point{
		X: nsgocore.Points(p.Hotspot.X),
		Y: nsgocore.Points(p.Hotspot.Y),
	}
	if p.Image != nil {
		b := p.Image.Bounds()
		if !b.Empty() {
			var rgba *image.RGBA
			if img, ok := p.Image.(*image.RGBA); ok {
				rgba = img
			} else {
				rgba = image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
				draw.Draw(rgba, rgba.Bounds(), p.Image, b.Min, draw.Src)
			}
			return nsgocore.ImageSource{
				Pixels: rgba,
				Size: nsgocore.Size{
					Width:  nsgocore.Points(b.Dx()),
					Height: nsgocore.Points(b.Dy()),
				},
			}, hotspot
		}
	}
	if len(p.PNG) > 0 {
		return nsgocore.ImageSource{Data: p.PNG}, hotspot
	}
	return nsgocore.ImageSource{}, nsgocore.Point{}
}

func nsColorToNRGBA(c nsgocore.Color) color.NRGBA {
	u := uint32(c)
	return color.NRGBA{
		R: uint8(u >> 24),
		G: uint8(u >> 16),
		B: uint8(u >> 8),
		A: uint8(u),
	}
}

func dragItemExt(item core.Item) string {
	if item.Extension != "" {
		return item.Extension
	}
	return filepath.Ext(item.Filename)
}

func (w *Workspace) dragFileIconColor(item core.Item) nsgocore.Color {
	ext := dragItemExt(item)
	kind := MediaKind(item)
	if w != nil && w.host != nil {
		return w.host.ResolveFileIcon(ext, kind).Color
	}
	return thumb.DefaultFileIconStyle(ext, kind).Color
}

func (w *Workspace) dragPreviewFor(items []core.Item, showCountBadge bool) *drag.Preview {
	if len(items) == 0 {
		return nil
	}
	totalCount := len(items)
	if len(items) > drag.PreviewStackSlots {
		items = items[len(items)-drag.PreviewStackSlots:]
	}
	privacy := w != nil && w.prefs != nil && w.prefs.Get().PrivacyMode
	if w.dragPreviewCache == nil {
		w.dragPreviewCache = drag.NewPreviewCache()
	}
	key := w.dragPreviewKey(items, totalCount, showCountBadge, privacy)
	return w.dragPreviewCache.GetOrBuildWithOptions(key, len(items), func(i int) image.Image {
		return w.dragPreviewSource(items[i], privacy)
	}, drag.PreviewOptions{
		TotalCount:     totalCount,
		ShowCountBadge: showCountBadge,
	})
}

func (w *Workspace) dragPreviewKey(items []core.Item, totalCount int, showCountBadge, privacy bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d\x00%t\x00%t\x00", totalCount, showCountBadge, privacy)
	for _, it := range items {
		fmt.Fprintf(&b, "%s\x00%d\x00%t\x00%s\x00%x\x00", it.ID, it.UpdatedAt, it.HasThumbnail, thumb.NormalizeExt(dragItemExt(it)), uint32(w.dragFileIconColor(it)))
	}
	return b.String()
}

func (w *Workspace) dragPreviewSource(item core.Item, privacy bool) image.Image {
	if item.FilePath == "" && w.svc != nil {
		if full, err := w.svc.GetItem(item.ID); err == nil && full != nil {
			item = *full
		}
	}
	if !privacy {
		var paths []string
		if item.HasThumbnail && item.ItemPath != "" {
			paths = append(paths, core.ResolveThumbnailPath(item.ItemPath))
		}
		if MediaKind(item) == "image" && item.FilePath != "" {
			paths = append(paths, item.FilePath)
		}
		for _, path := range paths {
			if img := drag.DecodeImageFile(path); img != nil {
				return img
			}
		}
		if item.FilePath != "" {
			if data := core.GetSystemFileIconPNG(item.Extension, item.FilePath); len(data) > 0 {
				if img, _, err := image.Decode(bytes.NewReader(data)); err == nil {
					return img
				}
			}
		}
	}
	ext := dragItemExt(item)
	accent := nsColorToNRGBA(w.dragFileIconColor(item))
	return drag.RenderFileIconPreview(thumb.NormalizeExt(ext), accent)
}
