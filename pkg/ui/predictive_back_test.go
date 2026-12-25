package ui

import (
	"math"
	"testing"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestBindBackPredictiveLifecycleAndStyle(t *testing.T) {
	var open *nsgocore.Signal[bool]
	var pb PredictiveBack
	var phases []nsgocore.BackGesturePhase
	var backs int

	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		open = nsgocore.NewSignal(cx, true)
		pb = BindBack(cx, BackHandlerSpec{
			Takes: open.Get,
			OnBack: func() bool {
				backs++
				open.Set(false)
				return true
			},
			OnProgress: func(p nsgocore.BackProgress) {
				phases = append(phases, p.Phase)
			},
		})
		return PredictiveBackView(cx, PredictiveBackViewSpec{
			TestID: "pb-view",
			Takes:  func() bool { return false },
			Style:  nsgocore.Style{FlexGrow: 1},
		})
	}, nsgotest.Size(400, 800))

	if pb.IsActive() || pb.ProgressValue() != 0 {
		t.Fatalf("expected idle predictive back state, got active=%v progress=%v", pb.IsActive(), pb.ProgressValue())
	}

	g := app.StartBack(nsgocore.BackEdgeLeft, 0.2)
	if !pb.IsActive() || math.Abs(float64(pb.ProgressValue()-0.2)) > 0.001 {
		t.Fatalf("expected active progress 0.2, got active=%v progress=%v", pb.IsActive(), pb.ProgressValue())
	}
	if pb.EdgeValue() != nsgocore.BackEdgeLeft {
		t.Fatalf("expected left edge, got %v", pb.EdgeValue())
	}
	st := pb.PageStyle(nil)
	if st.Transform.TranslateX <= 0 || st.Transform.Scale >= 1 || st.CornerRadius <= 0 {
		t.Fatalf("unexpected left-edge PageStyle: %+v", st)
	}

	g.Progress(0.6)
	if math.Abs(float64(pb.ProgressValue()-0.6)) > 0.001 {
		t.Fatalf("expected progress 0.6, got %v", pb.ProgressValue())
	}
	g.Cancel()
	if pb.IsActive() || pb.ProgressValue() != 0 || backs != 0 || !open.Get() {
		t.Fatalf("expected cancel to reset state without closing: active=%v progress=%v backs=%d open=%v", pb.IsActive(), pb.ProgressValue(), backs, open.Get())
	}

	g2 := app.StartBack(nsgocore.BackEdgeRight, 0.5)
	if pb.EdgeValue() != nsgocore.BackEdgeRight {
		t.Fatalf("expected right edge, got %v", pb.EdgeValue())
	}
	rightSt := pb.PageStyle(nil)
	if rightSt.Transform.TranslateX >= 0 {
		t.Fatalf("expected negative TranslateX for right edge, got %v", rightSt.Transform.TranslateX)
	}
	g2.Finish()
	if backs != 1 || open.Get() || pb.IsActive() {
		t.Fatalf("expected finish to close once and reset: backs=%d open=%v active=%v", backs, open.Get(), pb.IsActive())
	}

	app.Back()
	if backs != 1 {
		t.Fatalf("expected inactive handler not to fire again, got backs=%d", backs)
	}
	if len(phases) != 5 {
		t.Fatalf("expected 5 gesture phase events, got %v", phases)
	}
}

func TestPredictiveBackHelpers(t *testing.T) {
	var pb PredictiveBack
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		pb = BindBack(cx, BackHandlerSpec{
			Takes:  func() bool { return true },
			OnBack: func() bool { return true },
		})
		return nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}}
	}, nsgotest.Size(390, 844))

	if got := pb.DrawerTranslateX(300, true); got != 0 {
		t.Fatalf("expected 0 idle right drawer offset, got %v", got)
	}
	if got := pb.ScrimOpacity(0.4); got != 0.4 {
		t.Fatalf("expected base scrim opacity when idle, got %v", got)
	}

	g := app.StartBack(nsgocore.BackEdgeLeft, 0.5)
	if got := pb.DrawerTranslateX(300, true); math.Abs(float64(got-150)) > 0.1 {
		t.Fatalf("expected right drawer offset 150, got %v", got)
	}
	if got := pb.DrawerTranslateX(300, false); math.Abs(float64(got+150)) > 0.1 {
		t.Fatalf("expected left drawer offset -150, got %v", got)
	}
	if got := pb.ScrimOpacity(0.4); math.Abs(float64(got-0.2)) > 0.001 {
		t.Fatalf("expected scrim opacity 0.2, got %v", got)
	}
	g.Cancel()
}
