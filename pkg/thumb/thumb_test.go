package thumb

import (
	"testing"

	"github.com/owocc/bowerbird/shared/icons"
	sharedtheme "github.com/owocc/bowerbird/shared/theme"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestFileIconLabelFontSizeAutoScales(t *testing.T) {
	short := FileIconLabelFontSize("pdf", 80)
	four := FileIconLabelFontSize(".xlsx", 80)
	long := FileIconLabelFontSize("markdown", 80)

	if short <= 0 || four <= 0 || long <= 0 {
		t.Fatalf("expected positive font sizes, got short=%v four=%v long=%v", short, four, long)
	}
	if long >= four {
		t.Fatalf("expected longer extension font size (%v) < 4-char (%v)", long, four)
	}
	if FileIconLabelFontSize("", 80) != 0 {
		t.Fatal("expected 0 font size for empty extension")
	}
}

func TestDefaultFileIconStyle(t *testing.T) {
	xlsx := DefaultFileIconStyle(".XLSX", "other")
	if xlsx.Color != nsgocore.RGB(0x00A86B) || xlsx.Icon == nil {
		t.Fatalf("unexpected xlsx style: %+v", xlsx)
	}
	vid := DefaultFileIconStyle("customvid", "video")
	if vid.Color != nsgocore.RGB(0xEC4899) || vid.Icon == nil {
		t.Fatalf("unexpected video fallback style: %+v", vid)
	}
	unk := DefaultFileIconStyle("unknownext", "other")
	if unk.Color != nsgocore.RGB(0x6B7280) || unk.Icon == nil {
		t.Fatalf("unexpected unknown fallback style: %+v", unk)
	}
}

func TestFileIconAndPlaceholderRender(t *testing.T) {
	theme := sharedtheme.BuildCoreTheme(nil, nil, 0)
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		cx.SetTheme(theme)
		return nsgocore.View{
			Style: nsgocore.Style{Gap: 12, Padding: nsgocore.All(16)},
			Children: []nsgocore.Node{
				FileIcon(cx, "xlsx", "other", 64),
				FileIcon(cx, "custom", "other", 64, FileIconStyle{
					Color: nsgocore.RGB(0x123456),
					Icon:  icons.Sparkles,
				}),
				FileIcon(cx, "xlsx", "other", 24),
				Placeholder(cx, "other", "markdown", 58, 120, 8),
				Render(cx, Spec{
					Ext:       ".glb",
					MediaKind: "other",
					DocSize:   32,
					Height:    44,
				}),
			},
		}
	}, nsgotest.Size(400, 400))

	app.Find("text:XLSX")
	app.Find("text:CUSTOM")
	app.Find("text:MARKDOWN")
	app.Find("text:GLB")
}

func TestFileIconFuncReactiveResize(t *testing.T) {
	theme := sharedtheme.BuildCoreTheme(nil, nil, 0)
	var sizeSig *nsgocore.Signal[nsgocore.Points]
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		cx.SetTheme(theme)
		sizeSig = nsgocore.NewSignal[nsgocore.Points](cx, 50)
		return nsgocore.View{
			Style: nsgocore.Style{AlignItems: nsgocore.AlignStart},
			Children: []nsgocore.Node{
				nsgocore.View{
					TestID:   "reactive-file-icon-wrap",
					Children: []nsgocore.Node{FileIconFunc(cx, "glb", "other", sizeSig.Get)},
				},
			},
		}
	}, nsgotest.Size(400, 400))

	b1 := app.Find("id:reactive-file-icon-wrap").Bounds().Size
	app.Post(func() { sizeSig.Set(120) })
	app.Settle()
	b2 := app.Find("id:reactive-file-icon-wrap").Bounds().Size
	if b2.Height <= b1.Height || b2.Width <= b1.Width {
		t.Fatalf("expected reactive resize to grow bounds: before=%+v after=%+v", b1, b2)
	}
	app.Post(func() { sizeSig.Set(8) })
	app.Settle()
	b3 := app.Find("id:reactive-file-icon-wrap").Bounds().Size
	if b3.Height < minFileIconHeight {
		t.Fatalf("expected minimum height >= %v, got %v", minFileIconHeight, b3.Height)
	}
}
