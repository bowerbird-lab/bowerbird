package thumb

import (
	"math"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

// Spec configures a unified media thumbnail (raster image or folded file-icon placeholder).
type Spec struct {
	// Static fields (used when ImagePathFn / ItemFn are nil).
	ImagePath string
	Ext       string
	MediaKind string

	// Reactive fields (used in virtualized/reactive views such as gallery tiles).
	ImagePathFn func() string
	ItemFn      func() (ext, mediaKind string)

	// Layout and rendering options.
	ResizeMode   nsgocore.ResizeMode // defaults to nsgocore.Cover
	Height       nsgocore.Points     // 0 => 100%
	ImageHeight  nsgocore.Points     // optional override for raster image height when different from Height
	CornerRadius nsgocore.Points

	// Placeholder file-icon sizing and style resolution.
	DocSize         nsgocore.Points
	DocSizeFn       func() nsgocore.Points
	ResolveFileIcon FileIconResolver
	StyleOverride   []FileIconStyle
}

// DocSizeForBox computes a balanced FileIcon height for a thumbnail container
// of the given width and height.
func DocSizeForBox(w, h float64, minSize nsgocore.Points) nsgocore.Points {
	dim := math.Min(w, h)
	if dim <= 0 {
		return max(minSize, minFileIconHeight)
	}
	sz := nsgocore.Points(math.Round(dim * 0.68))
	if sz < minSize {
		return minSize
	}
	return sz
}

// Placeholder renders a centered FileIcon inside a container box.
func Placeholder(cx *nsgocore.Scope, kind, ext string, docSize, height, cornerRadius nsgocore.Points, styleOverride ...FileIconStyle) nsgocore.Node {
	if docSize <= 0 {
		docSize = 48
	}
	return PlaceholderFunc(cx, kind, ext, func() nsgocore.Points { return docSize }, height, cornerRadius, styleOverride...)
}

// PlaceholderFunc renders Placeholder with a reactive FileIcon height.
func PlaceholderFunc(cx *nsgocore.Scope, kind, ext string, docSizeFn func() nsgocore.Points, height, cornerRadius nsgocore.Points, styleOverride ...FileIconStyle) nsgocore.Node {
	st := nsgocore.Style{
		Width:          nsgocore.Pct(100),
		AlignItems:     nsgocore.AlignCenter,
		JustifyContent: nsgocore.JustifyCenter,
	}
	if height > 0 {
		st.Height = nsgocore.Pt(height)
	} else {
		st.Height = nsgocore.Pct(100)
	}
	if cornerRadius > 0 {
		st.CornerRadius = cornerRadius
	}
	return nsgocore.View{
		Style: st,
		Children: []nsgocore.Node{
			FileIconFunc(cx, ext, kind, docSizeFn, styleOverride...),
		},
	}
}

func resolveStyle(spec Spec, ext, mediaKind string) []FileIconStyle {
	if len(spec.StyleOverride) > 0 {
		return spec.StyleOverride
	}
	if spec.ResolveFileIcon != nil {
		return []FileIconStyle{spec.ResolveFileIcon(ext, mediaKind)}
	}
	return nil
}

func resolveDocSizeFn(spec Spec) func() nsgocore.Points {
	if spec.DocSizeFn != nil {
		return spec.DocSizeFn
	}
	sz := spec.DocSize
	if sz <= 0 {
		sz = 48
	}
	return func() nsgocore.Points { return sz }
}

func buildImageStyle(spec Spec) nsgocore.Style {
	st := nsgocore.Style{
		Width: nsgocore.Pct(100),
	}
	h := spec.ImageHeight
	if h <= 0 {
		h = spec.Height
	}
	if h > 0 {
		st.Height = nsgocore.Pt(h)
	} else {
		st.Height = nsgocore.Pct(100)
	}
	if spec.CornerRadius > 0 {
		st.CornerRadius = spec.CornerRadius
	}
	return st
}

// Render renders a unified media thumbnail: a raster image when available, or a
// resolved folded-corner FileIcon placeholder otherwise.
func Render(cx *nsgocore.Scope, spec Spec) nsgocore.Node {
	resizeMode := spec.ResizeMode
	if resizeMode == 0 {
		resizeMode = nsgocore.Cover
	}
	docSizeFn := resolveDocSizeFn(spec)
	imgStyle := buildImageStyle(spec)

	if spec.ImagePathFn != nil {
		return nsgocore.Show{
			When: func() bool { return spec.ImagePathFn() != "" },
			Then: func(*nsgocore.Scope) nsgocore.Node {
				return nsgocore.Image{
					SourceFunc: func() nsgocore.ImageSource { return nsgocore.Src(spec.ImagePathFn()) },
					ResizeMode: resizeMode,
					Style:      imgStyle,
				}
			},
			Else: func(cx *nsgocore.Scope) nsgocore.Node {
				ext, mk := spec.Ext, spec.MediaKind
				if spec.ItemFn != nil {
					ext, mk = spec.ItemFn()
				}
				return PlaceholderFunc(cx, mk, NormalizeExt(ext), docSizeFn, spec.Height, spec.CornerRadius, resolveStyle(spec, ext, mk)...)
			},
		}
	}

	if spec.ImagePath != "" {
		return nsgocore.Image{
			Source:     nsgocore.Src(spec.ImagePath),
			ResizeMode: resizeMode,
			Style:      imgStyle,
		}
	}

	ext, mk := spec.Ext, spec.MediaKind
	if spec.ItemFn != nil {
		ext, mk = spec.ItemFn()
	}
	return PlaceholderFunc(cx, mk, NormalizeExt(ext), docSizeFn, spec.Height, spec.CornerRadius, resolveStyle(spec, ext, mk)...)
}
