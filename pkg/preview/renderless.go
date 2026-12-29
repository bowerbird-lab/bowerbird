package preview

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
)

type Renderless struct {
	TestID     string
	Controller *Controller
	Style      nsgocore.Style
	Focusable  func() bool
	Builder    func(cx *nsgocore.Scope, state func() ViewportState) nsgocore.Node
	Children   []nsgocore.Node
}

func (r Renderless) Render(cx *nsgocore.Scope) nsgocore.Node {
	ctrl := r.Controller
	if ctrl == nil {
		ctrl = NewController(cx, Options{})
	}

	focusable := r.Focusable
	if focusable == nil {
		focusable = func() bool { return true }
	}

	children := make([]nsgocore.Node, 0, len(r.Children)+1)
	if r.Builder != nil {
		if built := r.Builder(cx, ctrl.State); built != nil {
			children = append(children, built)
		}
	}
	children = append(children, r.Children...)

	baseStyle := nsgocore.Style{
		Width:     nsgocore.Pct(100),
		FlexGrow:  1,
		MinWidth:  nsgocore.Pt(0),
		MinHeight: nsgocore.Pt(0),
		Overflow:  nsgocore.Hidden,
	}.Merge(r.Style)

	var onPress func(nsgocore.PressEvent)
	if ctrl.HasOnTap() {
		onPress = ctrl.HandlePress
	}

	return nsgocore.View{
		TestID:        r.TestID,
		Ref:           ctrl.Ref(),
		Style:         baseStyle,
		StyleFunc:     func() nsgocore.Style { return nsgocore.Style{Cursor: ctrl.State().Cursor} },
		Focusable:     focusable,
		OnLayout:      ctrl.HandleLayout,
		OnFocus:       ctrl.HandleFocus,
		OnBlur:        ctrl.HandleBlur,
		OnMouseEnter:  ctrl.HandleMouseEnter,
		OnMouseLeave:  ctrl.HandleMouseLeave,
		OnMouseDown:   ctrl.HandleMouseDown,
		OnMouseMove:   ctrl.HandleMouseMove,
		OnMouseUp:     ctrl.HandleMouseUp,
		OnPress:       onPress,
		OnWheel: func(ev nsgocore.WheelEvent) bool {
			ctrl.HandleWheel(ev)
			return true
		},
		OnPinch:       ctrl.HandlePinch,
		OnPan:         ctrl.HandlePan,
		OnRotation:    ctrl.HandleRotation,
		OnKeyDown:     ctrl.HandleKeyDown,
		OnKeyUp:       ctrl.HandleKeyUp,
		PanActivation: nsgocore.PanActivation{ActiveOffsetX: 4, ActiveOffsetY: 4},
		Children:      children,
	}
}
