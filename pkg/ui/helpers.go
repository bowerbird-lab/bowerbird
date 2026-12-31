package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
)

func Text(content string, size nsgocore.Points, weight nsgocore.FontWeight, c func() nsgocore.Color) nsgocore.Text {
	return nsgocore.Text{
		Content:   content,
		Style:     nsgocore.Style{FontSize: size, FontWeight: weight},
		StyleFunc: func() nsgocore.Style { return nsgocore.Style{Color: c()} },
	}
}

func Textf(fn func() string, size nsgocore.Points, weight nsgocore.FontWeight, c func() nsgocore.Color) nsgocore.Text {
	t := Text("", size, weight, c)
	t.ContentFunc = fn
	return t
}

func Colored(c func() nsgocore.Color) func() nsgocore.Style {
	return func() nsgocore.Style { return nsgocore.Style{Color: c()} }
}

func Filled(c func() nsgocore.Color) func() nsgocore.Style {
	return func() nsgocore.Style { return nsgocore.Style{Background: c()} }
}

func Icon(svg func() *nsgocore.SVG, size nsgocore.Points, tint func() nsgocore.Color) nsgocore.Node {
	i := nsgocore.Icon{
		Style:     nsgocore.Style{Width: nsgocore.Pt(size), Height: nsgocore.Pt(size)},
		StyleFunc: func() nsgocore.Style { return nsgocore.Style{Color: tint()} },
	}
	if svg != nil {
		i.SVG = svg()
	}
	return i
}
