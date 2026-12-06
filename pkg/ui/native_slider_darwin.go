//go:build darwin && !ios

package ui

import (
	"math"
	"structs"
	"sync"
	"time"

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
	cx          *nsgocore.NativeContext
	view        objc.ID
	minVal      float64
	maxVal      float64
	step        float64
	val         float64
	hasVal      bool
	dragging    bool
	lastEmit    time.Time
	lastEmitted float64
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
	selSharedApplication          objc.SEL
	selCurrentEvent               objc.SEL
	selEventType                  objc.SEL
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
		selSharedApplication = objc.RegisterName("sharedApplication")
		selCurrentEvent = objc.RegisterName("currentEvent")
		selEventType = objc.RegisterName("type")

		cls, err := objc.RegisterClass(
			"BowerbirdSliderTarget",
			objc.GetClass("NSObject"),
			[]*objc.Protocol{},
			[]objc.FieldDef{},
			[]objc.MethodDef{{
				Cmd: selChanged,
				Fn: func(_ objc.ID, _ objc.SEL, sender objc.ID) {
					if s := darwinSliders[sender]; s != nil {
						dragging := false
						if app := objc.ID(objc.GetClass("NSApplication")).Send(selSharedApplication); app != 0 {
							if ev := app.Send(selCurrentEvent); ev != 0 {
								// NSEventTypeLeftMouseDown = 1, NSEventTypeLeftMouseDragged = 6
								switch objc.Send[uint](ev, selEventType) {
								case 1, 6:
									dragging = true
								}
							}
						}
						v := s.value()
						if s.step > 0 && s.hasVal && math.Abs(v-s.lastEmitted) < 1e-6 {
							return
						}
						s.dragging = dragging
						s.lastEmit = time.Now()
						s.lastEmitted = v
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
	if s.dragging && time.Since(s.lastEmit) < 400*time.Millisecond {
		return
	}
	s.dragging = false
	if !s.lastEmit.IsZero() && time.Since(s.lastEmit) < 180*time.Millisecond && math.Abs(s.val-s.lastEmitted) < 2.0 {
		return
	}
	v := s.val
	if s.maxVal >= s.minVal {
		v = min(max(v, s.minVal), s.maxVal)
	}
	if math.Abs(s.value()-v) > 1e-6 {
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

func (s *darwinSlider) applyStep() {
	if s.step > 0 && s.maxVal > s.minVal {
		ticks := max(int(math.Round((s.maxVal-s.minVal)/s.step))+1, 2)
		s.view.Send(selSetNumberOfTickMarks, ticks)
		s.view.Send(selSetAllowsTickMarkValues, true)
		return
	}
	s.view.Send(selSetNumberOfTickMarks, 0)
	s.view.Send(selSetAllowsTickMarkValues, false)
}

func (s *darwinSlider) SetProp(name string, value any) {
	switch name {
	case "min":
		if v, ok := value.(float64); ok && !math.IsNaN(v) && !math.IsInf(v, 0) && v != s.minVal {
			s.minVal = v
			s.view.Send(selSetMinValue, v)
			s.applyStep()
			s.applyValue()
		}
	case "max":
		if v, ok := value.(float64); ok && !math.IsNaN(v) && !math.IsInf(v, 0) && v != s.maxVal {
			s.maxVal = v
			s.view.Send(selSetMaxValue, v)
			s.applyStep()
			s.applyValue()
		}
	case "step":
		if v, ok := value.(float64); ok && !math.IsNaN(v) && !math.IsInf(v, 0) && v != s.step {
			s.step = v
			s.applyStep()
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
