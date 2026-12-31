package ui

import (
	"time"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

func PopupOrigin(placement nsgocore.Placement, align nsgocore.Align) nsgocore.ObjectPosition {
	x := nsgocore.Pct(50)
	y := nsgocore.Pct(50)
	switch placement {
	case nsgocore.PlaceBottom:
		y = nsgocore.Pct(0)
	case nsgocore.PlaceTop:
		y = nsgocore.Pct(100)
	case nsgocore.PlaceRight:
		x = nsgocore.Pct(0)
	case nsgocore.PlaceLeft:
		x = nsgocore.Pct(100)
	}
	if placement == nsgocore.PlaceBottom || placement == nsgocore.PlaceTop {
		switch align {
		case nsgocore.AlignStart:
			x = nsgocore.Pct(0)
		case nsgocore.AlignEnd:
			x = nsgocore.Pct(100)
		}
	} else {
		switch align {
		case nsgocore.AlignStart:
			y = nsgocore.Pct(0)
		case nsgocore.AlignEnd:
			y = nsgocore.Pct(100)
		}
	}
	return nsgocore.ObjectPosition{
		X: nsgocore.PositionAxis{Offset: x},
		Y: nsgocore.PositionAxis{Offset: y},
	}
}

func PopupMotion(cx *nsgocore.Scope, mode func() MotionMode, reduced func() bool, placement nsgocore.Placement, align nsgocore.Align) (nsgocore.Transition, nsgocore.ObjectPosition, nsgocore.Style, nsgocore.Style) {
	origin := PopupOrigin(placement, align)
	if ResolveReducedMotion(cx, mode, reduced) {
		return nsgocore.Transition{}, origin, nsgocore.Style{}, nsgocore.Style{}
	}
	transition := nsgocore.Transition{
		Duration:   180 * time.Millisecond,
		Easing:     nsgocore.Curve{X1: 0.16, Y1: 1, X2: 0.3, Y2: 1},
		Properties: nsgocore.TransitionOpacity | nsgocore.TransitionTransform,
	}
	var dx, dy nsgocore.Points
	switch placement {
	case nsgocore.PlaceBottom:
		dy = -6
	case nsgocore.PlaceTop:
		dy = 6
	case nsgocore.PlaceRight:
		dx = -6
	case nsgocore.PlaceLeft:
		dx = 6
	}
	starting := nsgocore.Style{
		Opacity:         nsgocore.Alpha(0),
		TransformOrigin: origin,
		Transform:       nsgocore.Transform{Scale: 0.90, TranslateX: dx, TranslateY: dy},
	}
	ending := nsgocore.Style{
		Opacity:         nsgocore.Alpha(0),
		TransformOrigin: origin,
		Transform:       nsgocore.Transform{Scale: 0.94, TranslateX: dx / 2, TranslateY: dy / 2},
	}
	return transition, origin, starting, ending
}

func OverlayPopupStyle(cx *nsgocore.Scope, _ bool, radius nsgocore.Points) nsgocore.Style {
	colors := nsui.ColorsOf(cx)
	if radius <= 0 {
		radius = 10
	}
	shadowAlpha := float32(0.12)
	if cx != nil && cx.Dark() {
		shadowAlpha = 0.46
	}
	shadows := []nsgocore.BoxShadow{
		{Offset: nsgocore.Point{Y: 10}, Blur: 28, Color: nsui.Black(shadowAlpha)},
		{Offset: nsgocore.Point{Y: 2}, Blur: 6, Color: nsui.Black(shadowAlpha * 0.5)},
	}
	bg := colors.Surface()
	if cx != nil && cx.Dark() {
		bg = nsgocore.RGB(0x1F1F23)
	}
	return nsgocore.Style{
		Background:   bg,
		CornerRadius: radius,
		BorderWidth:  1,
		BorderColor:  colors.Border(),
		Color:        colors.Text(),
		Shadows:      shadows,
	}
}

func OverlayMenuStyle(cx *nsgocore.Scope, radius nsgocore.Points) nsgocore.Style {
	return OverlayPopupStyle(cx, false, radius)
}

func IsMacOS(cx *nsgocore.Scope) bool {
	return cx != nil && cx.Env().OS() == nsgocore.OSMacOS && !cx.Env().Simulated()
}

const macOSGlassFullRadius nsgocore.Points = 9999

func GlassCapsuleStyle(cx *nsgocore.Scope, radius nsgocore.Points, interactive bool) nsgocore.Style {
	colors := nsui.ColorsOf(cx)
	alpha := float32(0.28)
	if cx != nil && cx.Dark() {
		alpha = 0.24
	}
	if IsMacOS(cx) {
		radius = macOSGlassFullRadius
	}
	return nsgocore.Style{
		Background:       nsui.Alpha(colors.Surface(), alpha),
		CornerRadius:     radius,
		BorderColor:      nsgocore.Transparent,
		BackdropFilters:  []nsgocore.Filter{nsgocore.Blur(18)},
		GlassEffect:      nsgocore.GlassRegular,
		GlassInteractive: interactive,
	}
}

func GlassPanelStyle(cx *nsgocore.Scope, radius nsgocore.Points) nsgocore.Style {
	colors := nsui.ColorsOf(cx)
	alpha := float32(0.32)
	if cx != nil && cx.Dark() {
		alpha = 0.28
	}
	if IsMacOS(cx) {
		radius = macOSGlassFullRadius
	}
	return nsgocore.Style{
		Background:      nsui.Alpha(colors.Surface(), alpha),
		CornerRadius:    radius,
		BorderColor:     nsgocore.Transparent,
		BackdropFilters: []nsgocore.Filter{nsgocore.Blur(22)},
		GlassEffect:     nsgocore.GlassRegular,
	}
}

func GlassPopoverStyle(cx *nsgocore.Scope, radius nsgocore.Points) nsgocore.Style {
	colors := nsui.ColorsOf(cx)
	alpha := float32(0.42)
	if cx != nil && cx.Dark() {
		alpha = 0.36
	}
	return nsgocore.Style{
		Background:      nsui.Alpha(colors.Surface(), alpha),
		CornerRadius:    radius,
		BorderColor:     nsgocore.Transparent,
		BackdropFilters: []nsgocore.Filter{nsgocore.Blur(24)},
		GlassEffect:     nsgocore.GlassRegular,
	}
}
