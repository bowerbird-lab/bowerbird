package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

// NativeSliderComponent is the registered native component name for AppKit NSSlider on macOS.
const NativeSliderComponent = "bowerbird/slider"

type SliderSpec struct {
	TestID   string
	Label    string
	Min      float64
	Max      float64
	MaxFunc  func() float64
	Step     float64
	StepFunc func() float64
	Value    func() float64
	OnChange func(float64)
	Disabled func() bool
	Size     string
	Style    nsgocore.Style
}

// Slider renders a native NSSlider on macOS and falls back to nsui.Slider with
// enlarged touch height on mobile platforms.
func Slider(spec SliderSpec) nsgocore.Node {
	return nsgocore.Func(func(cx *nsgocore.Scope) nsgocore.Node {
		if IsMacOS(cx) {
			st := nsgocore.Style{
				AlignSelf: nsgocore.AlignStretch,
				MinWidth:  nsgocore.Pt(80),
				MinHeight: nsgocore.Pt(20),
			}.Merge(spec.Style)
			return nsgocore.Native{
				Component: NativeSliderComponent,
				TestID:    spec.TestID,
				Label:     spec.Label,
				Style:     st,
				PropsFunc: func() map[string]any {
					lo, hi := spec.Min, spec.Max
					if spec.MaxFunc != nil {
						hi = spec.MaxFunc()
					} else if !(hi > lo) {
						lo, hi = 0, 100
					}
					val := lo
					if spec.Value != nil {
						val = spec.Value()
					}
					props := map[string]any{
						"min":   lo,
						"max":   hi,
						"value": val,
					}
					if spec.Disabled != nil {
						props["disabled"] = spec.Disabled()
					}
					step := spec.Step
					if spec.StepFunc != nil {
						step = spec.StepFunc()
					}
					if step > 0 {
						props["step"] = step
					} else {
						props["step"] = 0.0
					}
					if spec.Size != "" {
						props["size"] = spec.Size
					}
					return props
				},
				OnEvent: func(name string, data any) {
					if v, ok := data.(float64); ok && name == "change" && spec.OnChange != nil {
						spec.OnChange(v)
					}
				},
			}
		}
		st := spec.Style
		var zeroLen nsgocore.Length
		if IsMobileScope(cx) && st.MinHeight == zeroLen && st.Height == zeroLen {
			st.MinHeight = nsgocore.Pt(MobileSliderMinHeight)
		}
		return nsui.Slider{
			TestID:   spec.TestID,
			Label:    spec.Label,
			Min:      spec.Min,
			Max:      spec.Max,
			MaxFunc:  spec.MaxFunc,
			Step:     spec.Step,
			Value:    spec.Value,
			OnChange: spec.OnChange,
			Disabled: spec.Disabled,
			Style:    st,
		}
	})
}
