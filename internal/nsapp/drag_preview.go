package nsapp

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"strings"

	"bowerbird/core"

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

func (w *Workspace) dragPreviewFor(items []core.Item) *drag.Preview {
	if len(items) == 0 {
		return nil
	}
	if len(items) > drag.PreviewStackSlots {
		items = items[len(items)-drag.PreviewStackSlots:]
	}
	if w.dragPreviewCache == nil {
		w.dragPreviewCache = drag.NewPreviewCache()
	}
	return w.dragPreviewCache.GetOrBuild(dragPreviewKey(items), len(items), func(i int) image.Image {
		return w.dragPreviewSource(items[i])
	})
}

func dragPreviewKey(items []core.Item) string {
	var b strings.Builder
	for _, it := range items {
		fmt.Fprintf(&b, "%s\x00%d\x00%t\x00", it.ID, it.UpdatedAt, it.HasThumbnail)
	}
	return b.String()
}

func (w *Workspace) dragPreviewSource(item core.Item) image.Image {
	if item.FilePath == "" && w.svc != nil {
		if full, err := w.svc.GetItem(item.ID); err == nil && full != nil {
			item = *full
		}
	}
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
	return nil
}
