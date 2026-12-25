package thumb

import (
	"math"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

type Spec struct {
	ImagePath string
	Ext       string
	MediaKind string

	ImagePathFn func() string
	ItemFn      func() (ext, mediaKind string)
	Blur        bool
	BlurFn      func() bool

	ResizeMode   nsgocore.ResizeMode
	Height       nsgocore.Points
	ImageHeight  nsgocore.Points
	CornerRadius nsgocore.Points

	DocSize         nsgocore.Points
	DocSizeFn       func() nsgocore.Points
	ResolveFileIcon FileIconResolver
	StyleOverride   []FileIconStyle
}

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

func Placeholder(cx *nsgocore.Scope, kind, ext string, docSize, height, cornerRadius nsgocore.Points, styleOverride ...FileIconStyle) nsgocore.Node {
	if docSize <= 0 {
		docSize = 48
	}
	return PlaceholderFunc(cx, kind, ext, func() nsgocore.Points { return docSize }, height, cornerRadius, styleOverride...)
}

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

func PrivacyImageStyle() nsgocore.Style {
	return nsgocore.Style{
		Filters: []nsgocore.Filter{
			nsgocore.Blur(44),
			nsgocore.Contrast(0.32),
			nsgocore.Saturate(0.35),
		},
		Transform: nsgocore.Transform{Scale: 1.45},
	}
}

func buildImageStyleFunc(spec Spec) func() nsgocore.Style {
	if spec.BlurFn != nil {
		fn := spec.BlurFn
		return func() nsgocore.Style {
			if fn() {
				return PrivacyImageStyle()
			}
			return nsgocore.Style{}
		}
	}
	return nil
}

func Render(cx *nsgocore.Scope, spec Spec) nsgocore.Node {
	resizeMode := spec.ResizeMode
	if resizeMode == 0 {
		resizeMode = nsgocore.Cover
	}
	docSizeFn := resolveDocSizeFn(spec)
	imgStyle := buildImageStyle(spec)
	if spec.Blur && spec.BlurFn == nil {
		ps := PrivacyImageStyle()
		imgStyle.Filters = ps.Filters
		imgStyle.Transform = ps.Transform
	}
	imgStyleFunc := buildImageStyleFunc(spec)

	if spec.ImagePathFn != nil {
		return nsgocore.Show{
			When: func() bool { return spec.ImagePathFn() != "" },
			Then: func(*nsgocore.Scope) nsgocore.Node {
				return nsgocore.Image{
					SourceFunc: func() nsgocore.ImageSource { return nsgocore.Src(spec.ImagePathFn()) },
					ResizeMode: resizeMode,
					Style:      imgStyle,
					StyleFunc:  imgStyleFunc,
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
			StyleFunc:  imgStyleFunc,
		}
	}

	ext, mk := spec.Ext, spec.MediaKind
	if spec.ItemFn != nil {
		ext, mk = spec.ItemFn()
	}
	return PlaceholderFunc(cx, mk, NormalizeExt(ext), docSizeFn, spec.Height, spec.CornerRadius, resolveStyle(spec, ext, mk)...)
}
