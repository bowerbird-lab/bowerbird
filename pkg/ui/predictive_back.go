package ui

import (
	"math"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

type PredictiveBack struct {
	Active   *nsgocore.Signal[bool]
	Progress *nsgocore.Signal[float32]
	Edge     *nsgocore.Signal[nsgocore.BackEdge]
}

type BackHandlerSpec struct {
	Takes      func() bool
	OnBack     func() bool
	OnProgress func(nsgocore.BackProgress)
}

type PredictiveBackViewSpec struct {
	TestID    string
	Takes     func() bool
	OnBack    func() bool
	Style     nsgocore.Style
	StyleFunc func() nsgocore.Style
	Children  []nsgocore.Node
}

func BindBack(cx *nsgocore.Scope, spec BackHandlerSpec) PredictiveBack {
	pb := PredictiveBack{
		Active:   nsgocore.NewSignal(cx, false),
		Progress: nsgocore.NewSignal[float32](cx, 0),
		Edge:     nsgocore.NewSignal(cx, nsgocore.BackEdgeLeft),
	}
	if cx == nil {
		return pb
	}
	reset := func() {
		if pb.Active.GetUntracked() {
			pb.Active.Set(false)
		}
		if pb.Progress.GetUntracked() != 0 {
			pb.Progress.Set(0)
		}
	}
	cx.OnBackPressWith(func() bool {
		reset()
		if spec.OnBack == nil {
			return false
		}
		return spec.OnBack()
	}, nsgocore.BackOptions{
		Takes: spec.Takes,
		OnProgress: func(p nsgocore.BackProgress) {
			clamped := clampBackProgress(p.Progress)
			switch p.Phase {
			case nsgocore.BackGestureStart, nsgocore.BackGestureMove:
				pb.Edge.Set(p.Edge)
				pb.Progress.Set(clamped)
				if !pb.Active.GetUntracked() {
					pb.Active.Set(true)
				}
			case nsgocore.BackGestureCancel, nsgocore.BackGestureFinish:
				reset()
			}
			if spec.OnProgress != nil {
				spec.OnProgress(nsgocore.BackProgress{
					Edge:     p.Edge,
					Progress: clamped,
					Phase:    p.Phase,
				})
			}
		},
	})
	return pb
}

func (pb PredictiveBack) IsActive() bool {
	return pb.Active != nil && pb.Active.Get()
}

func (pb PredictiveBack) ProgressValue() float32 {
	if pb.Active == nil || pb.Progress == nil || !pb.Active.Get() {
		return 0
	}
	return clampBackProgress(pb.Progress.Get())
}

func (pb PredictiveBack) EdgeValue() nsgocore.BackEdge {
	if pb.Edge == nil {
		return nsgocore.BackEdgeLeft
	}
	return pb.Edge.Get()
}

func (pb PredictiveBack) PageStyle(cx *nsgocore.Scope) nsgocore.Style {
	p := pb.ProgressValue()
	if p <= 0 {
		return nsgocore.Style{}
	}
	var w nsgocore.Points = 390
	if cx != nil {
		if win := cx.Env().Window(); win.Width > 0 {
			w = win.Width
		}
	}
	dir := nsgocore.Points(1)
	if pb.EdgeValue() == nsgocore.BackEdgeRight {
		dir = -1
	}
	pf := float64(p)
	return nsgocore.Style{
		Transform: nsgocore.Transform{
			TranslateX: dir * w * nsgocore.Points(0.22*pf),
			Scale:      float32(1.0 - 0.08*pf),
		},
		CornerRadius: nsgocore.Points(24.0 * pf),
		Opacity:      nsgocore.Alpha(float32(1.0 - 0.14*pf)),
		Overflow:     nsgocore.Hidden,
	}
}

func (pb PredictiveBack) DrawerTranslateX(width nsgocore.Points, fromRight bool) nsgocore.Points {
	p := pb.ProgressValue()
	if p <= 0 || width <= 0 {
		return 0
	}
	offset := width * nsgocore.Points(p)
	if fromRight {
		return offset
	}
	return -offset
}

func (pb PredictiveBack) ScrimOpacity(base float32) float32 {
	p := pb.ProgressValue()
	if p <= 0 {
		return base
	}
	return base * (1 - p)
}

func PredictiveBackView(cx *nsgocore.Scope, spec PredictiveBackViewSpec) nsgocore.Node {
	pb := BindBack(cx, BackHandlerSpec{
		Takes:  spec.Takes,
		OnBack: spec.OnBack,
	})
	return nsgocore.View{
		TestID: spec.TestID,
		Style:  spec.Style,
		StyleFunc: func() nsgocore.Style {
			var st nsgocore.Style
			if spec.StyleFunc != nil {
				st = spec.StyleFunc()
			}
			return st.Merge(pb.PageStyle(cx))
		},
		Children: spec.Children,
	}
}

func clampBackProgress(v float32) float32 {
	if math.IsNaN(float64(v)) || v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}
