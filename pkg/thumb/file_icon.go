package thumb

import (
	"math"
	"strings"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"github.com/owocc/bowerbird/shared/icons"
)

type FileIconStyle struct {
	Color nsgocore.Color
	Icon  func() *icons.Icon
}

type FileIconResolver func(ext, mediaKind string) FileIconStyle

type formatStyleSpec struct {
	color uint32
	icon  func() *icons.Icon
}

var (
	spreadsheetStyle  = formatStyleSpec{color: 0x00A86B, icon: icons.LayoutGrid}
	pdfStyle          = formatStyleSpec{color: 0xEF4444, icon: icons.FileText}
	documentStyle     = formatStyleSpec{color: 0x3B82F6, icon: icons.FileText}
	textStyle         = formatStyleSpec{color: 0x64748B, icon: icons.FileText}
	presentationStyle = formatStyleSpec{color: 0xF97316, icon: icons.Monitor}
	codeStyle         = formatStyleSpec{color: 0x6366F1, icon: icons.Terminal}
	designStyle       = formatStyleSpec{color: 0x8B5CF6, icon: icons.Layers}
	videoStyle        = formatStyleSpec{color: 0xEC4899, icon: icons.Film}
	audioStyle        = formatStyleSpec{color: 0xF59E0B, icon: icons.Music}
	imageStyle        = formatStyleSpec{color: 0x06B6D4, icon: icons.Image}
	archiveStyle      = formatStyleSpec{color: 0x78716C, icon: icons.Inbox}
	fallbackStyle     = formatStyleSpec{color: 0x6B7280, icon: icons.File}
)

var defaultFormatStyles = map[string]formatStyleSpec{
	"xlsx": spreadsheetStyle, "xls": spreadsheetStyle, "csv": spreadsheetStyle,
	"ods": spreadsheetStyle, "numbers": spreadsheetStyle, "tsv": spreadsheetStyle,
	"pdf": pdfStyle,
	"doc": documentStyle, "docx": documentStyle, "odt": documentStyle,
	"pages": documentStyle, "rtf": documentStyle,
	"txt": textStyle, "md": textStyle, "markdown": textStyle,
	"log": textStyle, "prompt": textStyle,
	"ppt": presentationStyle, "pptx": presentationStyle, "key": presentationStyle, "odp": presentationStyle,
	"js": codeStyle, "jsx": codeStyle, "ts": codeStyle, "tsx": codeStyle,
	"go": codeStyle, "py": codeStyle, "rs": codeStyle, "java": codeStyle,
	"c": codeStyle, "cpp": codeStyle, "h": codeStyle, "hpp": codeStyle,
	"sh": codeStyle, "bash": codeStyle, "zsh": codeStyle,
	"json": codeStyle, "yaml": codeStyle, "yml": codeStyle, "toml": codeStyle,
	"xml": codeStyle, "html": codeStyle, "css": codeStyle, "scss": codeStyle, "sql": codeStyle,
	"psd": designStyle, "psb": designStyle, "ai": designStyle, "eps": designStyle,
	"fig": designStyle, "sketch": designStyle, "xd": designStyle,
	"glb": designStyle, "gltf": designStyle, "obj": designStyle, "fbx": designStyle, "blend": designStyle,
	"zip": archiveStyle, "rar": archiveStyle, "7z": archiveStyle,
	"tar": archiveStyle, "gz": archiveStyle, "bz2": archiveStyle, "xz": archiveStyle,
	"dmg": archiveStyle, "iso": archiveStyle,
}

func MediaKindIcon(kind string) func() *icons.Icon {
	switch kind {
	case "video":
		return icons.Film
	case "audio":
		return icons.Music
	default:
		return icons.File
	}
}

func NormalizeExt(ext string) string {
	return strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(ext), "."))
}

func DefaultFileIconStyle(ext, mediaKind string) FileIconStyle {
	norm := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(ext), "."))
	if spec, ok := defaultFormatStyles[norm]; ok {
		return FileIconStyle{Color: nsgocore.RGB(spec.color), Icon: spec.icon}
	}
	switch mediaKind {
	case "video":
		return FileIconStyle{Color: nsgocore.RGB(videoStyle.color), Icon: videoStyle.icon}
	case "audio":
		return FileIconStyle{Color: nsgocore.RGB(audioStyle.color), Icon: audioStyle.icon}
	case "image":
		return FileIconStyle{Color: nsgocore.RGB(imageStyle.color), Icon: imageStyle.icon}
	default:
		return FileIconStyle{Color: nsgocore.RGB(fallbackStyle.color), Icon: fallbackStyle.icon}
	}
}

func FileIconLabelFontSize(ext string, iconHeight nsgocore.Points) nsgocore.Points {
	label := NormalizeExt(ext)
	if label == "" || iconHeight <= 0 {
		return 0
	}
	w := float64(iconHeight) * 0.84
	availW := w * 0.84
	base := float64(iconHeight) * 0.21
	maxByWidth := availW / (float64(len(label)) * 0.72)
	fs := math.Min(base, maxByWidth)
	minFs := math.Max(5.5, float64(iconHeight)*0.09)
	if fs < minFs {
		fs = minFs
	}
	return nsgocore.Points(math.Round(fs*10) / 10)
}

func FileIcon(cx *nsgocore.Scope, ext, mediaKind string, size nsgocore.Points, override ...FileIconStyle) nsgocore.Node {
	if size <= 0 {
		size = 48
	}
	return FileIconFunc(cx, ext, mediaKind, func() nsgocore.Points { return size }, override...)
}

const minFileIconHeight nsgocore.Points = 24

func FileIconFunc(cx *nsgocore.Scope, ext, mediaKind string, sizeFn func() nsgocore.Points, override ...FileIconStyle) nsgocore.Node {
	if sizeFn == nil {
		sizeFn = func() nsgocore.Points { return 48 }
	}
	style := DefaultFileIconStyle(ext, mediaKind)
	if len(override) > 0 {
		if override[0].Color != 0 {
			style.Color = override[0].Color
		}
		if override[0].Icon != nil {
			style.Icon = override[0].Icon
		}
	}

	dims := func() (w, h nsgocore.Points) {
		h = sizeFn()
		if h <= 0 {
			h = 48
		} else if h < minFileIconHeight {
			h = minFileIconHeight
		}
		w = nsgocore.Points(math.Round(float64(h) * 0.84))
		return w, h
	}

	children := []nsgocore.Node{
		nsgocore.View{
			PointerEvents: nsgocore.PointerEventsNone,
			StyleFunc: func() nsgocore.Style {
				w, h := dims()
				return nsgocore.Style{
					Width:        nsgocore.Pt(w),
					Height:       nsgocore.Pt(h),
					Background:   style.Color,
					CornerRadius: nsgocore.Points(math.Round(float64(h) * 0.12)),
					BorderCurve:  nsgocore.BorderCurveContinuous,
					Overflow:     nsgocore.Hidden,
				}
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					PointerEvents: nsgocore.PointerEventsNone,
					Style: nsgocore.Style{
						Position: nsgocore.Absolute,
						Top:      nsgocore.Pt(0),
						Right:    nsgocore.Pt(0),
					},
					StyleFunc: func() nsgocore.Style {
						_, h := dims()
						fold := nsgocore.Points(math.Round(float64(h) * 0.24))
						return nsgocore.Style{
							Width:        nsgocore.Pt(fold),
							Height:       nsgocore.Pt(fold),
							Background:   nsgocore.RGBA(0xFFFFFF, 0.35),
							CornerRadii:  nsgocore.Corners{BottomLeft: nsgocore.Points(math.Round(float64(h) * 0.08))},
						}
					},
				},
			},
		},
	}

	if style.Icon != nil {
		children = append(children, nsgocore.View{
			PointerEvents: nsgocore.PointerEventsNone,
			Style: nsgocore.Style{
				Position: nsgocore.Absolute,
			},
			StyleFunc: func() nsgocore.Style {
				w, h := dims()
				return nsgocore.Style{
					Top:  nsgocore.Pt(nsgocore.Points(math.Round(float64(h) * 0.14))),
					Left: nsgocore.Pt(nsgocore.Points(math.Round(float64(w) * 0.14))),
				}
			},
			Children: []nsgocore.Node{
				nsgocore.Icon{
					SVGFunc: func() *nsgocore.SVG {
						return icons.SVG(style.Icon, nsgocore.RGB(0xFFFFFF))
					},
					StyleFunc: func() nsgocore.Style {
						_, h := dims()
						innerSize := nsgocore.Points(math.Round(float64(h) * 0.28))
						return nsgocore.Style{
							Width:  nsgocore.Pt(innerSize),
							Height: nsgocore.Pt(innerSize),
							Color:  nsgocore.RGB(0xFFFFFF),
						}
					},
				},
			},
		})
	}

	label := NormalizeExt(ext)
	if label != "" {
		children = append(children, nsgocore.Show{
			When: func() bool {
				_, h := dims()
				return h >= 30
			},
			Then: func(*nsgocore.Scope) nsgocore.Node {
				return nsgocore.View{
					PointerEvents: nsgocore.PointerEventsNone,
					Style: nsgocore.Style{
						Position:   nsgocore.Absolute,
						Left:       nsgocore.Pt(0),
						Right:      nsgocore.Pt(0),
						AlignItems: nsgocore.AlignCenter,
					},
					StyleFunc: func() nsgocore.Style {
						w, h := dims()
						return nsgocore.Style{
							Bottom:  nsgocore.Pt(nsgocore.Points(math.Round(float64(h) * 0.11))),
							Padding: nsgocore.Symmetric(0, nsgocore.Points(math.Round(float64(w)*0.07))),
						}
					},
					Children: []nsgocore.Node{
						nsgocore.Text{
							Content:  label,
							MaxLines: 1,
							StyleFunc: func() nsgocore.Style {
								_, h := dims()
								return nsgocore.Style{
									FontSize:   FileIconLabelFontSize(label, h),
									FontWeight: nsui.Bold,
									TextAlign:  nsgocore.TextAlignCenter,
									Color:      nsgocore.RGB(0xFFFFFF),
								}
							},
						},
					},
				}
			},
		})
	}

	return nsgocore.View{
		Style: nsgocore.Style{
			Position: nsgocore.Relative,
		},
		StyleFunc: func() nsgocore.Style {
			w, h := dims()
			return nsgocore.Style{
				Width:  nsgocore.Pt(w),
				Height: nsgocore.Pt(h),
			}
		},
		Children: children,
	}
}
