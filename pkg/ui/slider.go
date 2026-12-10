package ui

import (
	"math"
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

// NativeSliderComponent is the registered native component name for AppKit NSSlider on macOS.
const NativeSliderComponent = "bowerbird/slider"

const (
	dragBarHeight         nsgocore.Points = 24
	dragBarMinWidth       nsgocore.Points = 80
	dragBarPaddingX       nsgocore.Points = 10
	dragBarIndicatorWidth nsgocore.Points = 2
	dragBarIndicatorInset nsgocore.Points = 5
	dragBarDefaultRadius  nsgocore.Points = nsui.RadiusControl
	dragBarFontSize       nsgocore.Points = 12
	defaultStepDebounce                   = 180 * time.Millisecond
)

var (
	dragBarBgTransition = nsgocore.Transition{
		Duration:   140 * time.Millisecond,
		Easing:     nsgocore.EaseOut,
		Properties: nsgocore.TransitionBackground,
	}
	dragBarIndicatorTransition = nsgocore.Transition{
		Duration:   140 * time.Millisecond,
		Easing:     nsgocore.EaseOut,
		Properties: nsgocore.TransitionOpacity,
	}
)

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

	// UIStyle selects the platform/native slider (NSSlider on macOS, nsui.Slider
	// elsewhere) when UIStyleNative is returned, or the custom drag bar otherwise.
	UIStyle func() UIStyle
	// MotionMode and ReducedMotion follow the app's motion settings.
	MotionMode    func() MotionMode
	ReducedMotion func() bool
	// ShowValue renders the current value at the bar's trailing edge;
	// FormatValue, when set, also turns the value on and formats it.
	ShowValue    bool
	FormatValue  func(float64) string
	ShowLabel    *bool
	LabelFunc    func() string
	CornerRadius *nsgocore.Points
	// SnapOnRelease keeps dragging continuous even when Step > 0, and snaps to
	// the nearest Step once dragging stops (debounced by StepDebounce).
	SnapOnRelease bool
	// StepDebounce delays snapping to Step after drag/change stops when
	// SnapOnRelease is true (defaults to 180ms when <= 0).
	StepDebounce time.Duration
}

// Slider renders the custom drag bar by default, and switches to the
// platform/native slider (NSSlider on macOS, nsui.Slider elsewhere) when
// UIStyle returns UIStyleNative.
func Slider(spec SliderSpec) nsgocore.Node {
	isNative := func() bool {
		return spec.UIStyle != nil && spec.UIStyle() == UIStyleNative
	}
	return nsgocore.View{
		Desktop: nsgocore.DesktopViewProps{WindowDrag: nsgocore.WindowDragOff},
		Children: []nsgocore.Node{
			nsgocore.Show{
				When: isNative,
				Then: func(cx *nsgocore.Scope) nsgocore.Node {
					return nativeOrPlatformSliderNode(cx, spec)
				},
				Else: func(cx *nsgocore.Scope) nsgocore.Node {
					return dragBarNode(cx, spec)
				},
			},
		},
	}
}

// stepSnapper defers snapping to Step until dragging/changes settle for
// StepDebounce, keeping continuous motion while dragging.
type stepSnapper struct {
	cx       *nsgocore.Scope
	spec     SliderSpec
	stopPrev func() bool
	hasRaw   bool
	lastRaw  float64
}

func newStepSnapper(cx *nsgocore.Scope, spec SliderSpec) *stepSnapper {
	s := &stepSnapper{cx: cx, spec: spec}
	if cx != nil {
		cx.Cleanup(s.cancel)
	}
	return s
}

func (s *stepSnapper) cancel() {
	if s.stopPrev != nil {
		s.stopPrev()
		s.stopPrev = nil
	}
}

func (s *stepSnapper) snap(v float64) float64 {
	lo, hi := sliderBounds(s.spec)
	step := sliderStep(s.spec)
	if step <= 0 {
		return clampFloat(v, lo, hi)
	}
	return clampFloat(lo+math.Round((v-lo)/step)*step, lo, hi)
}

func (s *stepSnapper) debounce() time.Duration {
	if s.spec.StepDebounce > 0 {
		return s.spec.StepDebounce
	}
	return defaultStepDebounce
}

func (s *stepSnapper) record(v float64) {
	s.cancel()
	s.hasRaw = true
	s.lastRaw = v
}

func (s *stepSnapper) scheduleSnap() {
	s.cancel()
	if !s.spec.SnapOnRelease || sliderStep(s.spec) <= 0 || !s.hasRaw || s.cx == nil {
		return
	}
	s.stopPrev = s.cx.AfterFunc(s.debounce(), func() {
		s.stopPrev = nil
		if !s.hasRaw {
			return
		}
		snapped := s.snap(s.lastRaw)
		changed := snapped != s.lastRaw
		s.hasRaw = false
		if changed && s.spec.OnChange != nil {
			s.spec.OnChange(snapped)
		}
	})
}

func (s *stepSnapper) onContinuousChange(v float64) {
	s.record(v)
	if s.spec.OnChange != nil {
		s.spec.OnChange(v)
	}
	s.scheduleSnap()
}

func nativeOrPlatformSliderNode(cx *nsgocore.Scope, spec SliderSpec) nsgocore.Node {
	if IsMacOS(cx) {
		return nativeSliderNode(cx, spec)
	}
	st := spec.Style
	var zeroLen nsgocore.Length
	if IsMobileScope(cx) && st.MinHeight == zeroLen && st.Height == zeroLen {
		st.MinHeight = nsgocore.Pt(MobileSliderMinHeight)
	}
	step := sliderStep(spec)
	onChange := spec.OnChange
	if spec.SnapOnRelease && step > 0 {
		step = 0
		snapper := newStepSnapper(cx, spec)
		onChange = snapper.onContinuousChange
	}
	return nsui.Slider{
		TestID:   spec.TestID,
		Label:    spec.Label,
		Min:      spec.Min,
		Max:      spec.Max,
		MaxFunc:  spec.MaxFunc,
		Step:     step,
		Value:    spec.Value,
		OnChange: onChange,
		Disabled: spec.Disabled,
		Style:    st,
	}
}

func nativeSliderNode(cx *nsgocore.Scope, spec SliderSpec) nsgocore.Node {
	st := nsgocore.Style{
		AlignSelf: nsgocore.AlignStretch,
		MinWidth:  nsgocore.Pt(80),
		MinHeight: nsgocore.Pt(20),
	}.Merge(spec.Style)
	snapper := newStepSnapper(cx, spec)
	return nsgocore.Native{
		Component: NativeSliderComponent,
		TestID:    spec.TestID,
		Label:     spec.Label,
		Style:     st,
		PropsFunc: func() map[string]any {
			lo, hi := sliderBounds(spec)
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
			step := sliderStep(spec)
			if spec.SnapOnRelease {
				step = 0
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
			if v, ok := data.(float64); ok && name == "change" {
				if spec.SnapOnRelease && sliderStep(spec) > 0 {
					snapper.onContinuousChange(v)
					return
				}
				if spec.OnChange != nil {
					spec.OnChange(v)
				}
			}
		},
	}
}

func sliderBounds(spec SliderSpec) (lo, hi float64) {
	lo, hi = spec.Min, spec.Max
	if spec.MaxFunc != nil {
		hi = spec.MaxFunc()
	} else if !(hi > lo) {
		lo, hi = 0, 100
	}
	if !(hi > lo) {
		hi = lo + 1
	}
	return lo, hi
}

func sliderStep(spec SliderSpec) float64 {
	if spec.StepFunc != nil {
		return spec.StepFunc()
	}
	return spec.Step
}

// sliderThemeRadius matches the app's button corner radius: nsui.RadiusControl
// on desktop (matching nsui.Button), and the theme's buttonRadius token on
// mobile where themed button radii apply.
func sliderThemeRadius(cx *nsgocore.Scope) nsgocore.Points {
	if cx == nil {
		return dragBarDefaultRadius
	}
	if !IsMobileScope(cx) {
		return nsui.RadiusControl
	}
	t := cx.Theme()
	if t == nil {
		return dragBarDefaultRadius
	}
	name := "buttonRadius.light"
	if cx.Dark() {
		name = "buttonRadius.dark"
	}
	if raw, ok := t.Tokens[name]; ok {
		if v, err := strconv.ParseFloat(raw, 64); err == nil && v >= 0 {
			return nsgocore.Points(v)
		}
	}
	if t.Radius > 0 {
		return t.Radius
	}
	return dragBarDefaultRadius
}

func sliderRadius(cx *nsgocore.Scope, spec SliderSpec, height nsgocore.Points) nsgocore.Points {
	r := sliderThemeRadius(cx)
	if spec.CornerRadius != nil {
		r = *spec.CornerRadius
	}
	if max := height / 2; r > max {
		r = max
	}
	if r < 0 {
		r = 0
	}
	return r
}

func sliderValueText(v float64, step float64) string {
	if step >= 1 {
		return strconv.FormatFloat(v, 'f', 0, 64)
	}
	return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64)
}

// dragBarNode builds the custom scrubby drag bar directly on base.Slider so
// pointer capture, drag tracking, step math, keyboard nudges and accessibility
// are handled natively by NSGo without competing local/external state.
func dragBarNode(cx *nsgocore.Scope, spec SliderSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	dragging := nsgocore.NewSignal(cx, false)
	snapper := newStepSnapper(cx, spec)

	height := dragBarHeight
	if IsMobileScope(cx) {
		height = MobileSliderMinHeight
	}

	readValue := func() float64 {
		lo, hi := sliderBounds(spec)
		v := lo
		if spec.Value != nil {
			v = spec.Value()
		}
		return clampFloat(v, lo, hi)
	}
	format := func(v float64) string {
		if spec.FormatValue != nil {
			return spec.FormatValue(v)
		}
		return sliderValueText(v, sliderStep(spec))
	}
	bgTransition := func() nsgocore.Transition {
		if !dragging.Get() && !ResolveReducedMotion(cx, spec.MotionMode, spec.ReducedMotion) {
			return dragBarBgTransition
		}
		return nsgocore.Transition{}
	}
	indicatorTransition := func() nsgocore.Transition {
		if !ResolveReducedMotion(cx, spec.MotionMode, spec.ReducedMotion) {
			return dragBarIndicatorTransition
		}
		return nsgocore.Transition{}
	}

	showLabel := spec.Label != "" || spec.LabelFunc != nil
	if spec.ShowLabel != nil {
		showLabel = *spec.ShowLabel
	}
	showValue := spec.ShowValue || spec.FormatValue != nil

	var content []nsgocore.Node
	if showLabel {
		label := nsui.Textf(func() string {
			if spec.LabelFunc != nil {
				return spec.LabelFunc()
			}
			return spec.Label
		}, dragBarFontSize, nsui.Regular, colors.Muted)
		label.MaxLines = 1
		label.Style.FlexShrink = nsgocore.Shrink(1)
		content = append(content, label)
	} else {
		content = append(content, nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}})
	}
	if showValue {
		val := nsui.Textf(func() string { return format(readValue()) }, dragBarFontSize, nsui.Medium, colors.Text)
		val.MaxLines = 1
		val.Style.FlexShrink = nsgocore.NoShrink
		content = append(content, val)
	}

	indicatorID := ""
	if spec.TestID != "" {
		indicatorID = spec.TestID + "-indicator"
	}
	radius := func() nsgocore.Points { return sliderRadius(cx, spec, height) }

	return base.Slider{
		TestID:      spec.TestID,
		ThumbTestID: indicatorID,
		Label:       spec.Label,
		LabelFunc:   spec.LabelFunc,
		ValueText:   format,
		Disabled:    spec.Disabled,
		Min:         func() float64 { lo, _ := sliderBounds(spec); return lo },
		Max:         func() float64 { _, hi := sliderBounds(spec); return hi },
		Step: func() float64 {
			if spec.SnapOnRelease {
				return 0
			}
			return sliderStep(spec)
		},
		Value: func() base.SliderValue {
			return base.SingleValue(readValue())
		},
		OnChange: func(v base.SliderValue) {
			dragging.Set(true)
			if spec.SnapOnRelease && sliderStep(spec) > 0 {
				snapper.record(v.End)
			}
			if spec.OnChange != nil {
				spec.OnChange(v.End)
			}
		},
		OnChangeEnd: func(v base.SliderValue) {
			dragging.Set(false)
			if spec.SnapOnRelease && sliderStep(spec) > 0 {
				snapper.record(v.End)
				snapper.scheduleSnap()
			}
		},
		Style: nsgocore.Style{
			MinWidth: nsgocore.Pt(dragBarMinWidth),
			Height:   nsgocore.Pt(height),
			Cursor:   nsgocore.CursorPointer,
			Disabled: nsui.Dimmed(),
		}.Merge(spec.Style),
		TrackStyle: nsgocore.Style{
			Height:   nsgocore.Pct(100),
			Overflow: nsgocore.Hidden,
		},
		IndicatorStyle: nsgocore.Style{
			Height:   nsgocore.Pct(100),
			Overflow: nsgocore.Hidden,
		},
		IndicatorStyleFunc: func() nsgocore.Style {
			bg := colors.Inset()
			if dragging.Get() {
				bg = colors.Pressed()
			}
			return nsgocore.Style{
				Background:   bg,
				CornerRadius: radius(),
				BorderCurve:  nsgocore.BorderCurveContinuous,
				Hover:        &nsgocore.Style{Background: colors.Hover()},
				Active:       &nsgocore.Style{Background: colors.Pressed()},
				Transition:   bgTransition(),
			}
		},
		RangeStyle: nsgocore.Style{
			Height: nsgocore.Pct(100),
		},
		RangeStyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Background: nsui.Alpha(colors.Text(), 0.10),
			}
		},
		ThumbStyle: nsgocore.Style{
			Width:        nsgocore.Pt(dragBarIndicatorWidth),
			Height:       nsgocore.Pt(height - dragBarIndicatorInset*2),
			CornerRadius: dragBarIndicatorWidth / 2,
		},
		ThumbStyleFunc: func() nsgocore.Style {
			opacity := nsgocore.Alpha(0)
			if dragging.Get() {
				opacity = nsgocore.Alpha(1)
			}
			return nsgocore.Style{
				Background: colors.Text(),
				Opacity:    opacity,
				Transition: indicatorTransition(),
			}
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				PointerEvents: nsgocore.PointerEventsNone,
				Style: nsgocore.Style{
					Position:       nsgocore.Absolute,
					Left:           nsgocore.Pt(0),
					Right:          nsgocore.Pt(0),
					Top:            nsgocore.Pt(0),
					Bottom:         nsgocore.Pt(0),
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
					Gap:            8,
					Padding:        nsgocore.Symmetric(0, dragBarPaddingX),
				},
				Children: content,
			},
		},
	}
}

func clampFloat(v, lo, hi float64) float64 {
	if math.IsNaN(v) {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
