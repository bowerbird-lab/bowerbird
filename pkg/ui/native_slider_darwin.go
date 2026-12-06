//go:build darwin && !ios

package ui

import (
	"math"
	"structs"
	"sync"

	"github.com/ebitengine/purego/objc"
	nsgocore "github.com/nsgo-dev/nsgo/core"
)

type cgPoint struct {
	_    structs.HostLayout
	X, Y float64
}

type cgSize struct {
	_             structs.HostLayout
	Width, Height float64
}

type cgRect struct {
	_      structs.HostLayout
	Origin cgPoint
	Size   cgSize
}

type darwinSlider struct {
	cx     *nsgocore.NativeContext
	view   objc.ID
	minVal float64
	maxVal float64
	val    float64
	hasVal bool
}

var (
	sliderInitOnce sync.Once
	sliderTarget   objc.ID
	darwinSliders  = map[objc.ID]*darwinSlider{}

	selAlloc                      objc.SEL
	selInitWithFrame              objc.SEL
	selRelease                    objc.SEL
	selChanged                    objc.SEL
	selSetTarget                  objc.SEL
	selSetAction                  objc.SEL
	selSetMinValue                objc.SEL
	selSetMaxValue                objc.SEL
	selDoubleValue                objc.SEL
	selSetDoubleValue             objc.SEL
	selSetContinuous              objc.SEL
	selSetNumberOfTickMarks       objc.SEL
	selSetAllowsTickMarkValues    objc.SEL
	selSetEnabled                 objc.SEL
	selSetControlSize             objc.SEL
	selFittingSize                objc.SEL
	selIntrinsicContentSize       objc.SEL
	selRespondsToSelector         objc.SEL
	selSetVertical                objc.SEL
	defaultSliderInitialFrameRect = cgRect{Size: cgSize{Width: 100, Height: 20}}
)

func initDarwinSliderRuntime() {
	sliderInitOnce.Do(func() {
		selAlloc = objc.RegisterName("alloc")
		selInitWithFrame = objc.RegisterName("initWithFrame:")
		selRelease = objc.RegisterName("release")
		selChanged = objc.RegisterName("changed:")
		selSetTarget = objc.RegisterName("setTarget:")
		selSetAction = objc.RegisterName("setAction:")
		selSetMinValue = objc.RegisterName("setMinValue:")
		selSetMaxValue = objc.RegisterName("setMaxValue:")
		selDoubleValue = objc.RegisterName("doubleValue")
		selSetDoubleValue = objc.RegisterName("setDoubleValue:")
		selSetContinuous = objc.RegisterName("setContinuous:")
		selSetNumberOfTickMarks = objc.RegisterName("setNumberOfTickMarks:")
		selSetAllowsTickMarkValues = objc.RegisterName("setAllowsTickMarkValuesOnly:")
		selSetEnabled = objc.RegisterName("setEnabled:")
		selSetControlSize = objc.RegisterName("setControlSize:")
		selFittingSize = objc.RegisterName("fittingSize")
		selIntrinsicContentSize = objc.RegisterName("intrinsicContentSize")
		selRespondsToSelector = objc.RegisterName("respondsToSelector:")
		selSetVertical = objc.RegisterName("setVertical:")

		cls, err := objc.RegisterClass(
			"BowerbirdSliderTarget",
			objc.GetClass("NSObject"),
			[]*objc.Protocol{},
			[]objc.FieldDef{},
			[]objc.MethodDef{{
				Cmd: selChanged,
				Fn: func(_ objc.ID, _ objc.SEL, sender objc.ID) {
					if s := darwinSliders[sender]; s != nil {
						v := s.value()
						s.val = v
						s.hasVal = true
						s.cx.Emit("change", v)
					}
				},
			}},
		)
		if err != nil {
			panic(err)
		}
		sliderTarget = objc.ID(cls).Send(objc.RegisterName("new"))
	})
}

// NativeComponents returns the platform-native component factories for macOS.
func NativeComponents() nsgocore.NativeComponents {
	return nsgocore.NativeComponents{
		NativeSliderComponent: newNativeSlider,
	}
}

func newNativeSlider(cx *nsgocore.NativeContext) nsgocore.NativeComponent {
	initDarwinSliderRuntime()
	cls := objc.GetClass("NSSlider")
	if cls == 0 {
		return nil
	}
	view := objc.ID(cls).Send(selAlloc).Send(selInitWithFrame, defaultSliderInitialFrameRect)
	if view == 0 {
		return nil
	}
	s := &darwinSlider{
		cx:     cx,
		view:   view,
		minVal: 0,
		maxVal: 100,
	}
	if objc.Send[bool](view, selRespondsToSelector, selSetVertical) {
		view.Send(selSetVertical, false)
	}
	view.Send(selSetMinValue, s.minVal)
	view.Send(selSetMaxValue, s.maxVal)
	view.Send(selSetContinuous, true)
	view.Send(selSetNumberOfTickMarks, 0)
	view.Send(selSetAllowsTickMarkValues, false)
	view.Send(selSetTarget, sliderTarget)
	view.Send(selSetAction, selChanged)

	darwinSliders[view] = s
	s.measure()
	return s
}

func (s *darwinSlider) View() any { return uintptr(s.view) }

func (s *darwinSlider) value() float64 {
	return objc.Send[float64](s.view, selDoubleValue)
}

func (s *darwinSlider) applyValue() {
	if !s.hasVal {
		return
	}
	v := s.val
	if s.maxVal >= s.minVal {
		v = min(max(v, s.minVal), s.maxVal)
	}
	if math.Abs(s.value()-v) > 1e-9 {
		s.view.Send(selSetDoubleValue, v)
	}
}

func (s *darwinSlider) measure() {
	fit := objc.Send[cgSize](s.view, selIntrinsicContentSize)
	if fit.Height <= 0 {
		fit = objc.Send[cgSize](s.view, selFittingSize)
	}
	if fit.Height <= 0 {
		fit.Height = 20
	}
	// Leave Width at 0 so layout width comes from Style while keeping AppKit's natural height.
	s.cx.SetSize(nsgocore.Size{Height: nsgocore.Points(fit.Height)})
}

func (s *darwinSlider) SetProp(name string, value any) {
	switch name {
	case "min":
		if v, ok := value.(float64); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
			s.minVal = v
			s.view.Send(selSetMinValue, v)
			s.applyValue()
		}
	case "max":
		if v, ok := value.(float64); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
			s.maxVal = v
			s.view.Send(selSetMaxValue, v)
			s.applyValue()
		}
	case "value":
		if v, ok := value.(float64); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
			s.val = v
			s.hasVal = true
			s.applyValue()
		}
	case "disabled":
		off, _ := value.(bool)
		s.view.Send(selSetEnabled, !off)
	case "size":
		// NSControlSize: regular=0, small=1, mini=2, large=3.
		var size uint
		switch value {
		case "small":
			size = 1
		case "mini":
			size = 2
		case "large":
			size = 3
		}
		s.view.Send(selSetControlSize, size)
		s.measure()
	}
}

func (s *darwinSlider) Command(string, any) {}

func (s *darwinSlider) Close() {
	if s.view != 0 {
		delete(darwinSliders, s.view)
		s.view.Send(selSetTarget, objc.ID(0))
		s.view.Send(selRelease)
		s.view = 0
	}
}
