package nsapp

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/pkg/gallery"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const scallopDialPathD = `M 500.0,40.0 C 536.8,40.0 541.9,76.8 573.6,82.4 C 605.3,88.0 622.7,55.1 657.3,67.7 C 691.9,80.3 684.1,116.7 712.0,132.8 C 739.9,148.9 767.5,123.9 795.7,147.6 C 823.9,171.3 804.1,202.8 824.8,227.5 C 845.5,252.2 880.0,238.1 898.4,270.0 C 916.8,301.9 887.4,324.7 898.4,355.0 C 909.4,385.3 946.6,383.9 953.0,420.1 C 959.4,456.3 924.0,467.8 924.0,500.0 C 924.0,532.2 959.4,543.7 953.0,579.9 C 946.6,616.1 909.4,614.7 898.4,645.0 C 887.4,675.3 916.8,698.1 898.4,730.0 C 880.0,761.9 845.5,747.8 824.8,772.5 C 804.1,797.2 823.9,828.7 795.7,852.4 C 767.5,876.1 739.9,851.1 712.0,867.2 C 684.1,883.3 691.9,919.7 657.3,932.3 C 622.7,944.9 605.3,912.0 573.6,917.6 C 541.9,923.2 536.8,960.0 500.0,960.0 C 463.2,960.0 458.1,923.2 426.4,917.6 C 394.7,912.0 377.3,944.9 342.7,932.3 C 308.1,919.7 315.9,883.3 288.0,867.2 C 260.1,851.1 232.5,876.1 204.3,852.4 C 176.1,828.7 195.9,797.2 175.2,772.5 C 154.5,747.8 120.0,761.9 101.6,730.0 C 83.2,698.1 112.6,675.3 101.6,645.0 C 90.6,614.7 53.4,616.1 47.0,579.9 C 40.6,543.7 76.0,532.2 76.0,500.0 C 76.0,467.8 40.6,456.3 47.0,420.1 C 53.4,383.9 90.6,385.3 101.6,355.0 C 112.6,324.7 83.2,301.9 101.6,270.0 C 120.0,238.1 154.5,252.2 175.2,227.5 C 195.9,202.8 176.1,171.3 204.3,147.6 C 232.5,123.9 260.1,148.9 288.0,132.8 C 315.9,116.7 308.1,80.3 342.7,67.7 C 377.3,55.1 394.7,88.0 426.4,82.4 C 458.1,76.8 463.2,40.0 500.0,40.0 Z`

const (
	dialBaseSize       = 420.0
	dialRestScale      = 1.0 / 3.0
	dialGrowScale      = 1.0
	dialGrowShift      = 52.0
	dialRestAngle      = 5.0 * math.Pi / 4.0
	dialCenterInset    = 38.0
	dialLeftOffset     = dialCenterInset - dialBaseSize/2.0
	dialBottomOffset   = dialCenterInset - dialBaseSize/2.0
	dialControlsShiftX = 196.0
	dialClockSpan      = 600.0
	dialIdleStop       = 1.0e6
	dialLandLead       = 0.03
	dialPhaseSeconds   = float64(gallery.ShuffleEdge) / float64(time.Second)
)

var (
	dialWheelLayer = dialLayerSpec{
		omega:    2.6 * 2.0 * math.Pi,
		enter:    dialPhaseSeconds,
		exit:     dialPhaseSeconds,
		exposure: 0.034,
		maxBlur:  0.60,
	}
	dialPointerLayer = dialLayerSpec{
		omega:    5.2 * 2.0 * math.Pi,
		enter:    dialPhaseSeconds,
		exit:     dialPhaseSeconds,
		exposure: 0.058,
		maxBlur:  1.90,
	}
	dialPopSpring    = nsgocore.SpringConfig{Stiffness: 170, Damping: 14, Mass: 1}
	dialSettleSpring = nsgocore.SpringConfig{Stiffness: 150, Damping: 15, Mass: 1}
)

const dialMotionBlurWGSL = `struct Uniforms {
	startAngle: f32,
	active: f32,
	wheelMaxBlur: f32,
	pointerMaxBlur: f32,
	wheelExposure: f32,
	pointerExposure: f32,
	wheelMotion: vec4f,
	wheelLand: vec4f,
	pointerMotion: vec4f,
	pointerLand: vec4f,
	slotRimHi: vec4f,
	slotRimLo: vec4f,
	slotFillTop: vec4f,
	slotFillBot: vec4f,
}

fn rot2(p: vec2f, a: f32) -> vec2f {
	let c = cos(a);
	let s = sin(a);
	return vec2f(p.x * c - p.y * s, p.x * s + p.y * c);
}

fn sdCapsuleY(p: vec2f, y0: f32, y1: f32, r: f32) -> f32 {
	let cy = clamp(p.y, y0, y1);
	return length(p - vec2f(0.0, cy)) - r;
}

fn layerMotion(t: f32, m: vec4f, land: vec4f) -> vec2f {
	let omega = m.x;
	let enter = m.y;
	let stopAt = m.z;
	let exitDur = m.w;
	if uniforms.active < 0.5 || t <= 0.0 {
		return vec2f(uniforms.startAngle, 0.0);
	}
	if t < enter {
		let inv = 1.0 - t / enter;
		let inv3 = inv * inv * inv;
		return vec2f(land.w + omega * (t - enter * (1.0 - inv3 * inv) * 0.25), omega * (1.0 - inv3));
	}
	if t < stopAt {
		return vec2f(land.w + omega * enter * 0.75 + omega * (t - enter), omega);
	}
	let s = clamp((t - stopAt) / exitDur, 0.0, 1.0);
	let glide = land.x;
	if s < glide {
		return vec2f(land.z + omega * exitDur * s, omega);
	}
	let k = land.y;
	let span = 1.0 - glide;
	let x = (s - glide) / span;
	let x2 = x * x;
	let brake = x + (k - 2.0) * x2 * 0.5 + (1.0 - 2.0 * k) * x2 * x / 3.0 + k * x2 * x2 * 0.25;
	let inv = 1.0 - x;
	return vec2f(land.z + omega * exitDur * (glide + span * brake), omega * inv * inv * (1.0 + k * x));
}

fn trailSpread(speed: f32, exposure: f32, maxBlur: f32) -> f32 {
	return maxBlur * (1.0 - exp(-speed * exposure / maxBlur));
}

fn trailWeight(u: f32, strength: f32) -> f32 {
	let f = smoothstep(0.0, 1.0, u);
	return pow(f, 1.35 / max(strength, 0.06));
}

fn samplePointer(localP: vec2f, aa: f32) -> vec4f {
	let dRim = sdCapsuleY(localP, -0.236, -0.106, 0.020);
	let rimA = (1.0 - smoothstep(-aa, aa, dRim)) * 0.65;
	let dFill = sdCapsuleY(localP, -0.2365, -0.1055, 0.0175);
	let fillA = 1.0 - smoothstep(-aa, aa, dFill);
	let gradT = clamp((localP.y + 0.256) / 0.170, 0.0, 1.0);
	let rimCol = mix(uniforms.slotRimLo.rgb, uniforms.slotRimHi.rgb, gradT);
	let fillCol = mix(uniforms.slotFillTop.rgb, uniforms.slotFillBot.rgb, gradT);
	let rimPM = vec4f(rimCol * rimA, rimA);
	let fillPM = vec4f(fillCol * fillA, fillA);
	return fillPM + rimPM * (1.0 - fillPM.a);
}

fn shade(uv: vec2f) -> vec4f {
	let t = nsh.progress;
	let p = uv - vec2f(0.5, 0.5);
	let r = length(p);
	let aa = 0.0012;

	let wm = layerMotion(t, uniforms.wheelMotion, uniforms.wheelLand);
	let wAngle = wm.x;
	let wStrength = smoothstep(0.0, 1.0, clamp(abs(wm.y) / max(uniforms.wheelMotion.x, 0.001), 0.0, 1.0));
	let wRadial = smoothstep(0.20, 0.34, r);
	let wSpread = trailSpread(abs(wm.y), uniforms.wheelExposure, uniforms.wheelMaxBlur) * wRadial;
	let wDir = select(-1.0, 1.0, wm.y >= 0.0);

	var wheelPM = vec4f(0.0);
	if wSpread < 0.002 || r < 0.01 {
		let c = sample_content(rot2(p, -wAngle) + vec2f(0.5, 0.5));
		wheelPM = vec4f(c.rgb * c.a, c.a);
	} else {
		var acc = vec4f(0.0);
		var wsum = 0.0;
		const WTAPS: i32 = 28;
		for (var i: i32 = 0; i <= WTAPS; i = i + 1) {
			let u = f32(i) / f32(WTAPS);
			let w = trailWeight(u, wStrength);
			let a = wAngle + wDir * (u - 1.0) * wSpread;
			let c = sample_content(rot2(p, -a) + vec2f(0.5, 0.5));
			acc = acc + vec4f(c.rgb * c.a, c.a) * w;
			wsum = wsum + w;
		}
		if wsum > 0.0001 {
			wheelPM = acc / wsum;
		}
	}

	let pm = layerMotion(t, uniforms.pointerMotion, uniforms.pointerLand);
	let pAngle = pm.x;
	let pStrength = smoothstep(0.0, 1.0, clamp(abs(pm.y) / max(uniforms.pointerMotion.x, 0.001), 0.0, 1.0));
	let pSpread = trailSpread(abs(pm.y), uniforms.pointerExposure, uniforms.pointerMaxBlur);
	let pDir = select(-1.0, 1.0, pm.y >= 0.0);

	var ptrPM = vec4f(0.0);
	if pSpread < 0.002 {
		ptrPM = samplePointer(rot2(p, -pAngle), aa);
	} else if r >= 0.06 && r <= 0.28 {
		var bestPM = vec4f(0.0);
		const PTAPS: i32 = 48;
		for (var i: i32 = 0; i <= PTAPS; i = i + 1) {
			let u = f32(i) / f32(PTAPS);
			let a = pAngle + pDir * (u - 1.0) * pSpread;
			let s = samplePointer(rot2(p, -a), aa) * trailWeight(u, pStrength);
			if s.a > bestPM.a {
				bestPM = s;
			}
		}
		ptrPM = bestPM;
	}

	let outPM = ptrPM + wheelPM * (1.0 - ptrPM.a);
	if outPM.a <= 0.0001 {
		return vec4f(0.0);
	}
	return vec4f(outPM.rgb / outPM.a, outPM.a);
}
`

type dialLayerSpec struct {
	omega    float64
	enter    float64
	exit     float64
	exposure float64
	maxBlur  float64
}

type dialLayerMotion struct {
	spec      dialLayerSpec
	base      float64
	stopAt    float64
	glide     float64
	brakeK    float64
	thetaStop float64
}

type dialSpinConfig struct {
	active  bool
	wheel   dialLayerMotion
	pointer dialLayerMotion
}

func newDialLayerMotion(spec dialLayerSpec, base float64) dialLayerMotion {
	return dialLayerMotion{spec: spec, base: base, stopAt: dialIdleStop}
}

func (m dialLayerMotion) cruiseAngle(t float64) float64 {
	return m.spec.omega*m.spec.enter*0.75 + m.spec.omega*(t-m.spec.enter)
}

func (m dialLayerMotion) angle(t float64) float64 {
	o, enter := m.spec.omega, m.spec.enter
	switch {
	case t <= 0:
		return m.base
	case t < enter:
		inv := 1.0 - t/enter
		inv3 := inv * inv * inv
		return m.base + o*(t-enter*(1.0-inv3*inv)*0.25)
	case t < m.stopAt:
		return m.base + m.cruiseAngle(t)
	}
	s := min(1.0, (t-m.stopAt)/m.spec.exit)
	v := o * m.spec.exit
	if s < m.glide {
		return m.thetaStop + v*s
	}
	k := m.brakeK
	span := 1.0 - m.glide
	x := (s - m.glide) / span
	x2 := x * x
	brake := x + (k-2.0)*x2*0.5 + (1.0-2.0*k)*x2*x/3.0 + k*x2*x2*0.25
	return m.thetaStop + v*(m.glide+span*brake)
}

func (m dialLayerMotion) landFrom(now float64) float64 {
	return max(now+dialLandLead, m.spec.enter)
}

func (m dialLayerMotion) land(now float64) dialLayerMotion {
	return m.landAt(m.landFrom(now))
}

func (m dialLayerMotion) landAt(from float64) dialLayerMotion {
	from = max(from, m.spec.enter)
	theta0 := m.base + m.cruiseAngle(from)
	v := m.spec.omega * m.spec.exit
	twoPi := 2.0 * math.Pi
	r := math.Mod(dialRestAngle-(theta0+v/4.0), twoPi)
	if r < 0 {
		r += twoPi
	}
	dist := v/4.0 + r
	m.stopAt = from
	m.thetaStop = theta0
	if dist <= v/2.0 {
		m.glide = 0
		m.brakeK = 12.0*dist/v - 4.0
	} else {
		m.glide = 2.0*dist/v - 1.0
		m.brakeK = 2.0
	}
	return m
}

func (m dialLayerMotion) end() float64 { return m.stopAt + m.spec.exit }

func (m dialLayerMotion) motionUniform() []float64 {
	return []float64{m.spec.omega, m.spec.enter, m.stopAt, m.spec.exit}
}

func (m dialLayerMotion) landUniform() []float64 {
	return []float64{m.glide, m.brakeK, m.thetaStop, m.base}
}

func idleDialSpinConfig() dialSpinConfig {
	return dialSpinConfig{
		wheel:   newDialLayerMotion(dialWheelLayer, dialRestAngle),
		pointer: newDialLayerMotion(dialPointerLayer, dialRestAngle),
	}
}

type dialPaletteColors struct {
	rimHi   nsgocore.Color
	rimLo   nsgocore.Color
	fillTop nsgocore.Color
	fillBot nsgocore.Color
}

var (
	shuffleDialBtnSVG, _  = nsgocore.ParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="3"/><path d="M12 3v3"/><path d="M12 18v3"/><path d="M3 12h3"/><path d="M18 12h3"/><path d="m5.6 5.6 2.1 2.1"/><path d="m16.3 16.3 2.1 2.1"/><path d="m18.4 5.6-2.1 2.1"/><path d="m7.7 16.3-2.1 2.1"/></svg>`))
	dialMotionBlurProgram = nsgocore.MustCompileWGSL(dialMotionBlurWGSL)
	dialSVGCacheMu        sync.Mutex
	dialSVGCache          = make(map[nsgocore.Color]*nsgocore.SVG, 8)
)

func shuffleDialIcon() *nsgocore.SVG { return shuffleDialBtnSVG }

func rgbToHSL(c nsgocore.Color) (h, s, l float64) {
	r := float64((c>>24)&0xff) / 255.0
	g := float64((c>>16)&0xff) / 255.0
	b := float64((c>>8)&0xff) / 255.0
	maxC := math.Max(r, math.Max(g, b))
	minC := math.Min(r, math.Min(g, b))
	l = (maxC + minC) / 2.0
	if maxC == minC {
		return 0, 0, l
	}
	d := maxC - minC
	if l > 0.5 {
		s = d / (2.0 - maxC - minC)
	} else {
		s = d / (maxC + minC)
	}
	switch maxC {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h * 60.0, s, l
}

func hslRGB(h, s, l float64) (int, int, int) {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	s = max(0.0, min(1.0, s))
	l = max(0.0, min(1.0, l))
	c := (1.0 - math.Abs(2.0*l-1.0)) * s
	x := c * (1.0 - math.Abs(math.Mod(h/60.0, 2.0)-1.0))
	m := l - c/2.0
	var r, g, b float64
	switch {
	case h < 60:
		r, g, b = c, x, 0
	case h < 120:
		r, g, b = x, c, 0
	case h < 180:
		r, g, b = 0, c, x
	case h < 240:
		r, g, b = 0, x, c
	case h < 300:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return int(math.Round((r + m) * 255)), int(math.Round((g + m) * 255)), int(math.Round((b + m) * 255))
}

func hslHex(h, s, l float64) string {
	ri, gi, bi := hslRGB(h, s, l)
	return fmt.Sprintf("#%02X%02X%02X", ri, gi, bi)
}

func hslColor(h, s, l float64) nsgocore.Color {
	ri, gi, bi := hslRGB(h, s, l)
	return nsgocore.RGB(uint32(ri)<<16 | uint32(gi)<<8 | uint32(bi))
}

func buildThemedDialSVGString(accent nsgocore.Color) string {
	h, s, _ := rgbToHSL(accent)
	if s < 0.08 {
		s = 0.06
	}
	satHi := min(0.92, s*0.92)
	satMid := min(0.88, s*0.86)
	satDeep := min(0.92, s*0.90)

	shade := func(sat, lit float64) string {
		return hslHex(h, sat, lit)
	}

	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1000 1000" width="1000" height="1000">`)
	b.WriteString(`<defs>`)
	fmt.Fprintf(&b, `<linearGradient id="gRim" x1="15%%" y1="15%%" x2="85%%" y2="85%%"><stop offset="0%%" stop-color="%s"/><stop offset="45%%" stop-color="%s"/><stop offset="100%%" stop-color="%s"/></linearGradient>`,
		shade(satHi, 0.72), shade(satMid, 0.47), shade(satDeep, 0.28))
	fmt.Fprintf(&b, `<linearGradient id="gFace" x1="18%%" y1="15%%" x2="82%%" y2="85%%"><stop offset="0%%" stop-color="%s"/><stop offset="48%%" stop-color="%s"/><stop offset="100%%" stop-color="%s"/></linearGradient>`,
		shade(satHi, 0.70), shade(satMid, 0.54), shade(satDeep, 0.40))
	fmt.Fprintf(&b, `<linearGradient id="gColSh" x1="18%%" y1="15%%" x2="82%%" y2="85%%"><stop offset="0%%" stop-color="%s"/><stop offset="55%%" stop-color="%s"/><stop offset="100%%" stop-color="%s"/></linearGradient>`,
		shade(satMid, 0.46), shade(satDeep, 0.32), shade(satDeep, 0.22))
	fmt.Fprintf(&b, `<linearGradient id="gColBv" x1="15%%" y1="15%%" x2="85%%" y2="85%%"><stop offset="0%%" stop-color="%s"/><stop offset="50%%" stop-color="%s"/><stop offset="100%%" stop-color="%s"/></linearGradient>`,
		shade(satHi, 0.78), shade(satMid, 0.52), shade(satDeep, 0.34))
	fmt.Fprintf(&b, `<linearGradient id="gColFc" x1="18%%" y1="18%%" x2="82%%" y2="82%%"><stop offset="0%%" stop-color="%s"/><stop offset="50%%" stop-color="%s"/><stop offset="100%%" stop-color="%s"/></linearGradient>`,
		shade(satHi, 0.68), shade(satMid, 0.52), shade(satDeep, 0.41))
	fmt.Fprintf(&b, `<linearGradient id="gBezGr" x1="20%%" y1="15%%" x2="80%%" y2="85%%"><stop offset="0%%" stop-color="%s"/><stop offset="60%%" stop-color="%s"/><stop offset="100%%" stop-color="%s"/></linearGradient>`,
		shade(satDeep, 0.20), shade(satDeep, 0.29), shade(satMid, 0.39))
	fmt.Fprintf(&b, `<linearGradient id="gBezLp" x1="15%%" y1="15%%" x2="85%%" y2="85%%"><stop offset="0%%" stop-color="%s"/><stop offset="50%%" stop-color="%s"/><stop offset="100%%" stop-color="%s"/></linearGradient>`,
		shade(satHi, 0.82), shade(satMid, 0.55), shade(satDeep, 0.33))
	fmt.Fprintf(&b, `<linearGradient id="gDishW" x1="18%%" y1="15%%" x2="82%%" y2="85%%"><stop offset="0%%" stop-color="%s"/><stop offset="48%%" stop-color="%s"/><stop offset="100%%" stop-color="%s"/></linearGradient>`,
		shade(satDeep, 0.31), shade(satMid, 0.50), shade(satHi, 0.79))
	fmt.Fprintf(&b, `<radialGradient id="gDishB" cx="53%%" cy="53%%" r="50%%" fx="56%%" fy="56%%"><stop offset="0%%" stop-color="%s" stop-opacity="1"/><stop offset="62%%" stop-color="%s" stop-opacity="0.96"/><stop offset="86%%" stop-color="%s" stop-opacity="0.55"/><stop offset="100%%" stop-color="%s" stop-opacity="0"/></radialGradient>`,
		shade(satHi, 0.60), shade(satMid, 0.52), shade(satDeep, 0.44), shade(satDeep, 0.44))
	b.WriteString(`</defs>`)

	fmt.Fprintf(&b, `<path d="%s" fill="url(#gRim)"/>`, scallopDialPathD)
	fmt.Fprintf(&b, `<path d="%s" fill="url(#gFace)" transform="translate(500 500) scale(0.976) translate(-500 -500)"/>`, scallopDialPathD)

	b.WriteString(`<circle cx="500" cy="500" r="365" fill="url(#gColSh)"/>`)
	b.WriteString(`<circle cx="500" cy="500" r="354" fill="url(#gColBv)"/>`)
	b.WriteString(`<circle cx="500" cy="500" r="345" fill="url(#gColFc)"/>`)

	tickColor := shade(satDeep, 0.28)
	for i := range 60 {
		deg := i * 6
		fmt.Fprintf(&b, `<rect x="497.2" y="169" width="5.6" height="23" rx="2.8" fill="%s" opacity="0.72" transform="rotate(%d 500 500)"/>`, tickColor, deg)
	}

	b.WriteString(`<circle cx="500" cy="500" r="292" fill="url(#gBezGr)"/>`)
	b.WriteString(`<circle cx="500" cy="500" r="286" fill="url(#gBezLp)"/>`)
	b.WriteString(`<circle cx="500" cy="500" r="277" fill="url(#gDishW)"/>`)
	b.WriteString(`<circle cx="500" cy="500" r="268" fill="url(#gDishB)"/>`)
	b.WriteString(`</svg>`)
	return b.String()
}

func themedDialPointerColors(accent nsgocore.Color) dialPaletteColors {
	if accent == 0 {
		accent = nsgocore.RGB(0xF5B400)
	}
	h, s, _ := rgbToHSL(accent)
	if s < 0.08 {
		s = 0.06
	}
	satHi := min(0.92, s*0.92)
	satDeep := min(0.92, s*0.90)
	return dialPaletteColors{
		rimLo:   hslColor(h, satDeep, 0.33),
		rimHi:   hslColor(h, satHi, 0.74),
		fillTop: hslColor(h, min(0.75, satDeep), 0.10),
		fillBot: hslColor(h, min(0.75, satDeep), 0.19),
	}
}

func themedShuffleDialSVG(accent nsgocore.Color) *nsgocore.SVG {
	if accent == 0 {
		accent = nsgocore.RGB(0xF5B400)
	}
	dialSVGCacheMu.Lock()
	if cached, ok := dialSVGCache[accent]; ok {
		dialSVGCacheMu.Unlock()
		return cached
	}
	dialSVGCacheMu.Unlock()

	wheel, _ := nsgocore.ParseSVG([]byte(buildThemedDialSVGString(accent)))
	if wheel != nil {
		dialSVGCacheMu.Lock()
		if len(dialSVGCache) > 16 {
			clear(dialSVGCache)
		}
		dialSVGCache[accent] = wheel
		dialSVGCacheMu.Unlock()
	}
	return wheel
}

const (
	shuffleResultFilter = "filter"
	shuffleResultPin    = "pin"
)

type pendingShuffleCommit struct {
	reqID   uint64
	winners []core.Item
	ids     []string
	applied bool
}

func (w *Workspace) ToggleShuffleDial() {
	if w.shuffleDialOpen == nil {
		return
	}
	next := !w.shuffleDialOpen.Get()
	w.shuffleDialOpen.Set(next)
	if next {
		w.shuffleSFX.playOpen()
	} else {
		w.cancelShuffleTickAudio()
		if w.shuffleSpinning != nil {
			w.shuffleSpinning.Set(false)
		}
		w.DismissShuffleWinners()
	}
}

func (w *Workspace) CloseShuffleDial() {
	w.cancelShuffleTickAudio()
	if w.shuffleDialOpen != nil {
		w.shuffleDialOpen.Set(false)
	}
	if w.shuffleSpinning != nil {
		w.shuffleSpinning.Set(false)
	}
	w.DismissShuffleWinners()
}

func (w *Workspace) applyShuffleOrderView(ordered []core.Item, topID string) {
	if w.shuffleBackupItems == nil {
		return
	}
	w.itemIndexMu.Lock()
	w.itemIndexByID = nil
	w.itemIndexMu.Unlock()
	w.items.Set(slices.Clone(ordered))
	if w.pageTick != nil {
		w.pageTick.Set(w.pageTick.Get() + 1)
	}
	if topID != "" {
		w.SetSelection([]string{topID})
	}
}

func (w *Workspace) ToggleShuffleResultMode() {
	if w.shuffleResultMode == nil {
		return
	}
	w.shuffleSFX.playTick(1.45, 0.24, 0)
	if w.shuffleResultMode.Get() == shuffleResultPin {
		w.shuffleResultMode.Set(shuffleResultFilter)
	} else {
		w.shuffleResultMode.Set(shuffleResultPin)
	}
	if w.shuffleWinnerItems == nil {
		return
	}
}

func (w *Workspace) DismissShuffleWinners() {
	if w.shuffleWinnerItems != nil {
		w.shuffleWinnerItems.Set(nil)
	}
	if w.shuffleActive != nil {
		w.shuffleActive.Set(false)
	}
	if w.shuffleBackupItems != nil {
		backup := w.shuffleBackupItems
		w.shuffleBackupItems = nil
		w.itemIndexMu.Lock()
		w.itemIndexByID = nil
		w.itemIndexMu.Unlock()
		w.items.Set(backup)
		if w.pageTick != nil {
			w.pageTick.Set(w.pageTick.Get() + 1)
		}
	}
}

func (w *Workspace) cancelShuffleTickAudio() {
	if w.shuffleStopTicks != nil {
		w.shuffleStopTicks()
		w.shuffleStopTicks = nil
	}
}

func (w *Workspace) CycleShuffleMode() {
	if w.shuffleMode == nil {
		return
	}
	w.shuffleSFX.playTick(1.35, 0.25, 0)
	switch w.shuffleMode.Get() {
	case gallery.ShuffleModeAuto:
		w.shuffleMode.Set(gallery.ShuffleModeConveyor)
	case gallery.ShuffleModeConveyor:
		w.shuffleMode.Set(gallery.ShuffleModeSlots)
	case gallery.ShuffleModeSlots:
		w.shuffleMode.Set(gallery.ShuffleModeVortex)
	default:
		w.shuffleMode.Set(gallery.ShuffleModeAuto)
	}
}

func (w *Workspace) CycleShuffleCount() {
	if w.shuffleCount == nil {
		return
	}
	w.shuffleSFX.playTick(1.55, 0.25, 0)
	switch w.shuffleCount.Get() {
	case 1:
		w.shuffleCount.Set(3)
	case 3:
		w.shuffleCount.Set(5)
	default:
		w.shuffleCount.Set(1)
	}
}

func (w *Workspace) ResetShuffleOrder() {
	w.DismissShuffleWinners()
}

func (w *Workspace) SpinShuffleDial() {
	if w.shuffleSpinning != nil && w.shuffleSpinning.Get() {
		return
	}
	if w.nav != nil && w.nav.Get() == NavTags {
		w.Navigate(NavAll, "")
	}
	source := w.shuffleBackupItems
	if len(source) == 0 {
		source = w.items.Get()
		if len(source) == 0 {
			return
		}
		w.shuffleBackupItems = slices.Clone(source)
	} else {
		w.itemIndexMu.Lock()
		w.itemIndexByID = nil
		w.itemIndexMu.Unlock()
		w.items.Set(slices.Clone(source))
		if w.pageTick != nil {
			w.pageTick.Set(w.pageTick.Get() + 1)
		}
	}
	if w.shuffleWinnerItems != nil {
		w.shuffleWinnerItems.Set(nil)
	}

	perm := rand.Perm(len(source))
	if len(source) > 1 && source[perm[0]].ID == w.items.Get()[0].ID {
		perm[0], perm[1] = perm[1], perm[0]
	}
	ordered := make([]core.Item, 0, len(source))
	ids := make([]string, 0, len(source))
	for _, idx := range perm {
		it := source[idx]
		if it.ID == "" {
			continue
		}
		ordered = append(ordered, it)
		ids = append(ids, it.ID)
	}
	if len(ordered) == 0 {
		return
	}
	if w.svc != nil && (ordered[0].Name == "" || ordered[0].Filename == "") {
		if full, err := w.svc.GetItem(ordered[0].ID); err == nil && full != nil {
			ordered[0] = *full
		}
	}

	w.shuffleSeq++
	reqID := w.shuffleSeq
	mode := gallery.ShuffleModeSlots
	if w.shuffleMode != nil {
		mode = w.shuffleMode.Get()
	}
	w.shufflePending = &pendingShuffleCommit{
		reqID:   reqID,
		winners: ordered,
		ids:     ids,
	}
	dur := gallery.ShuffleDuration(mode, reqID)
	w.shuffleSpinDur = dur
	if w.shuffleSpinning != nil {
		w.shuffleSpinning.Set(true)
	}
	w.cancelShuffleTickAudio()
	if !w.syncLoad {
		w.shuffleStopTicks = w.shuffleSFX.scheduleSpinTicks(dur, w.postUI)
	}
	if w.shuffleReq != nil {
		w.shuffleReq.Set(&gallery.ShuffleRequest{
			ID:   reqID,
			Mode: mode,
		})
	}
}

func (w *Workspace) HandleShuffleMidpoint(reqID uint64) {
	p := w.shufflePending
	if p == nil || p.reqID != reqID || p.applied {
		return
	}
	if len(p.winners) > 0 {
		p.applied = true
		topID := ""
		if len(p.ids) > 0 {
			topID = p.ids[0]
		}
		w.applyShuffleOrderView(p.winners, topID)
	}
}

func (w *Workspace) HandleShuffleComplete(reqID uint64) {
	w.cancelShuffleTickAudio()
	if w.shuffleSpinning != nil {
		w.shuffleSpinning.Set(false)
	}
	p := w.shufflePending
	if p == nil || p.reqID != reqID {
		return
	}
	w.shufflePending = nil
	if len(p.winners) > 0 {
		w.shuffleSFX.playWin()
		if w.shuffleWinnerItems != nil {
			w.shuffleWinnerItems.Set(slices.Clone(p.winners))
		}
		if w.shuffleActive != nil {
			w.shuffleActive.Set(true)
		}
		if !p.applied {
			topID := ""
			if len(p.ids) > 0 {
				topID = p.ids[0]
			}
			w.applyShuffleOrderView(p.winners, topID)
		}
	}
}

func shuffleModeLabel(tr *i18n.Bundle, mode gallery.ShuffleMode) string {
	switch mode {
	case gallery.ShuffleModeConveyor:
		return tr.T("sidebar.shuffleModeConveyor")
	case gallery.ShuffleModeSlots:
		return tr.T("sidebar.shuffleModeSlots")
	case gallery.ShuffleModeVortex:
		return tr.T("sidebar.shuffleModeVortex")
	default:
		return tr.T("sidebar.shuffleModeAuto")
	}
}

func renderShuffleResultBar(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	return nsgocore.Show{
		When: func() bool {
			return ws.shuffleWinnerItems != nil && len(ws.shuffleWinnerItems.Get()) > 0
		},
		Then: func(cx *nsgocore.Scope) nsgocore.Node {
			return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
				colors := ui.ColorsOf(cx)
				winners := ws.shuffleWinnerItems.Get()
				heading := tr.Tf("sidebar.shufflePickedMany", map[string]any{"count": len(winners)})
				if len(winners) == 1 {
					name := winners[0].Name
					if name == "" {
						name = winners[0].Filename
					}
					if name == "" {
						name = winners[0].ID
					}
					heading = tr.Tf("sidebar.shufflePickedOne", map[string]any{"name": name})
				}
				return nsgocore.View{
					TestID: "shuffle-result-bar",
					Style: nsgocore.Style{
						Direction:      nsgocore.Row,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifySpaceBetween,
						Padding:        nsgocore.Symmetric(6, 12),
						Borders:        nsgocore.Edges{Bottom: 1},
						Gap:            8,
						FlexShrink:     nsgocore.NoShrink,
					},
					StyleFunc: func() nsgocore.Style {
						accent := colors.Accent()
						return nsgocore.Style{
							Background:   accent.Faded(0.11),
							BorderColors: nsgocore.EdgeColors{Bottom: accent.Faded(0.32)},
						}
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8, FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
							Children: []nsgocore.Node{
								ui.Icon(icons.Sparkles, 14, colors.Accent),
								nsgocore.Text{
									Content:   heading,
									MaxLines:  1,
									Style:     nsgocore.Style{FontSize: 12, FontWeight: ui.Semibold, FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
									StyleFunc: ui.Colored(colors.Text),
								},
							},
						},
						nsgocore.View{
							Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6, FlexShrink: nsgocore.NoShrink},
							Children: []nsgocore.Node{
								appui.SmallButton(ui.ButtonPrimary, "shuffle-bar-spin-btn", tr.T("sidebar.shuffleSpin"), icons.Sparkles, ws.SpinShuffleDial),
								appui.SmallButton(ui.ButtonGhost, "shuffle-bar-clear-btn", tr.T("common.close"), icons.X, ws.DismissShuffleWinners),
							},
						},
					},
				}
			})
		},
	}
}

func renderShuffleDialOverlay(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	return nsgocore.Show{
		When: func() bool {
			return ws.prefs != nil &&
				ws.prefs.Get().ShuffleRouletteEnabled &&
				ws.shuffleDialOpen != nil &&
				ws.shuffleDialOpen.Get()
		},
		Then: func(cx *nsgocore.Scope) nsgocore.Node {
			spinCfg := nsgocore.NewSignal(cx, idleDialSpinConfig())
			spinClock := nsgocore.NewAnimatedValue(cx, 0.0)
			grow := nsgocore.NewAnimatedValue(cx, 0.0)
			growTo := func(out []float64) nsgocore.AnimatedNode {
				return nsgocore.Interpolate(grow, nsgocore.Interpolation{
					Input:       []float64{0.0, 1.0},
					Output:      out,
					Extrapolate: nsgocore.ExtrapolateExtend,
				})
			}
			dialScale := growTo([]float64{dialRestScale, dialGrowScale})
			dialShiftX := growTo([]float64{0.0, dialGrowShift})
			dialShiftY := growTo([]float64{0.0, -dialGrowShift})
			controlsShift := growTo([]float64{0.0, dialControlsShiftX})

			var clockRun, growRun, landRun *nsgocore.AnimationRun
			var spinStart time.Time
			phaseSpinning := false
			planned := false
			stopRuns := func() {
				if landRun != nil {
					landRun.Stop()
					landRun = nil
				}
				if clockRun != nil {
					clockRun.Stop()
					clockRun = nil
				}
				if growRun != nil {
					growRun.Stop()
					growRun = nil
				}
			}
			cx.Cleanup(stopRuns)

			beginSpin := func() {
				cfg := spinCfg.Get()
				wheelBase, pointerBase := dialRestAngle, dialRestAngle
				if cfg.active {
					t := cx.Now().Sub(spinStart).Seconds()
					wheelBase = math.Mod(cfg.wheel.angle(t), 2.0*math.Pi)
					pointerBase = math.Mod(cfg.pointer.angle(t), 2.0*math.Pi)
				}
				stopRuns()
				spinCfg.Set(dialSpinConfig{
					active:  true,
					wheel:   newDialLayerMotion(dialWheelLayer, wheelBase),
					pointer: newDialLayerMotion(dialPointerLayer, pointerBase),
				})
				spinStart = cx.Now()
				spinClock.Set(0.0)
				clockRun = cx.StartAnimation(
					nsgocore.Timing(spinClock, dialClockSpan, nsgocore.TimingConfig{
						Duration: time.Duration(dialClockSpan * float64(time.Second)),
					}),
					nil,
				)
				growRun = cx.StartAnimation(nsgocore.Spring(grow, 1.0, dialPopSpring), nil)
				planned = false
				total := ws.shuffleSpinDur.Seconds()
				if total < 2.0*dialPhaseSeconds {
					return
				}
				planned = true
				from := total - dialPhaseSeconds
				cfg = spinCfg.Get()
				cfg.wheel = cfg.wheel.landAt(from)
				cfg.pointer = cfg.pointer.landAt(from)
				spinCfg.Set(cfg)
				clockRun.Stop()
				clockRun = cx.StartAnimation(
					nsgocore.Timing(spinClock, total, nsgocore.TimingConfig{
						Duration: time.Duration(total * float64(time.Second)),
					}),
					func(finished bool) {
						if !finished {
							return
						}
						clockRun = nil
						spinCfg.Set(idleDialSpinConfig())
						spinClock.Set(0.0)
					},
				)
				landRun = cx.StartAnimation(
					nsgocore.Delay(time.Duration(from*float64(time.Second))),
					func(finished bool) {
						if !finished {
							return
						}
						landRun = nil
						if growRun != nil {
							growRun.Stop()
						}
						growRun = cx.StartAnimation(nsgocore.Spring(grow, 0.0, dialSettleSpring), nil)
					},
				)
			}

			landSpin := func() {
				cfg := spinCfg.Get()
				if !cfg.active {
					return
				}
				now := cx.Now().Sub(spinStart).Seconds()
				cfg.wheel = cfg.wheel.land(now)
				cfg.pointer = cfg.pointer.land(now)
				spinCfg.Set(cfg)
				from := cfg.wheel.landFrom(now)
				end := max(cfg.wheel.end(), cfg.pointer.end())
				stopRuns()
				growRun = cx.StartAnimation(
					nsgocore.Sequence(
						nsgocore.Delay(time.Duration((from-now)*float64(time.Second))),
						nsgocore.Spring(grow, 0.0, dialSettleSpring),
					),
					nil,
				)
				clockRun = cx.StartAnimation(
					nsgocore.Timing(spinClock, end, nsgocore.TimingConfig{
						Duration: time.Duration((end - now) * float64(time.Second)),
					}),
					func(finished bool) {
						if !finished {
							return
						}
						clockRun = nil
						spinCfg.Set(idleDialSpinConfig())
						spinClock.Set(0.0)
					},
				)
			}

			cx.Effect(func() {
				spinning := ws.shuffleSpinning != nil && ws.shuffleSpinning.Get()
				cx.Untrack(func() {
					switch {
					case spinning && !phaseSpinning:
						phaseSpinning = true
						beginSpin()
					case !spinning && phaseSpinning:
						phaseSpinning = false
						if !planned {
							landSpin()
						}
					}
				})
			})

			return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
				colors := ui.ColorsOf(cx)
				chipBtn := func(testID, label string, onPress func(), highlight bool) nsgocore.Node {
					return nsgocore.View{
						TestID:  testID,
						Label:   label,
						Role:    nsgocore.RoleButton,
						OnPress: func(nsgocore.PressEvent) { onPress() },
						Style: nsgocore.Style{
							Height:         nsgocore.Pt(26),
							Padding:        nsgocore.Symmetric(0, 9),
							CornerRadius:   13,
							AlignItems:     nsgocore.AlignCenter,
							JustifyContent: nsgocore.JustifyCenter,
							Cursor:         nsgocore.CursorPointer,
						},
						StyleFunc: func() nsgocore.Style {
							if highlight {
								return nsgocore.Style{
									Background: colors.Accent().Faded(0.22),
								}
							}
							return nsgocore.Style{
								Background: nsgocore.Transparent,
								Hover:      &nsgocore.Style{Background: colors.Hover()},
							}
						},
						Children: []nsgocore.Node{
							ui.Text(label, 11.5, ui.Semibold, colors.Text),
						},
					}
				}

				controlsBar := nsgocore.View{
					TestID: "shuffle-dial-controls",
					Style: nsgocore.Style{
						Direction:    nsgocore.Row,
						AlignItems:   nsgocore.AlignCenter,
						Gap:          2,
						Padding:      nsgocore.All(4),
						CornerRadius: 18,
						BorderWidth:  1,
						Margin:       nsgocore.Edges{Left: 114, Bottom: 12},
						Shadows: []nsgocore.BoxShadow{
							{Offset: nsgocore.Point{Y: 6}, Blur: 18, Color: nsgocore.RGBA(0, 0.20)},
						},
						Animated: &nsgocore.AnimatedStyle{
							TranslateX: controlsShift,
						},
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{
							Background:  colors.Surface().Faded(0.94),
							BorderColor: colors.Border(),
						}
					},
					Children: []nsgocore.Node{
						nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
							mode := gallery.ShuffleModeSlots
							if ws.shuffleMode != nil {
								mode = ws.shuffleMode.Get()
							}
							return chipBtn("shuffle-mode-btn", shuffleModeLabel(tr, mode), ws.CycleShuffleMode, false)
						}),
						nsgocore.View{
							TestID:  "shuffle-dial-close-btn",
							Label:   tr.T("common.close"),
							Role:    nsgocore.RoleButton,
							OnPress: func(nsgocore.PressEvent) { ws.CloseShuffleDial() },
							Style: nsgocore.Style{
								Width:          nsgocore.Pt(24),
								Height:         nsgocore.Pt(24),
								CornerRadius:   12,
								AlignItems:     nsgocore.AlignCenter,
								JustifyContent: nsgocore.JustifyCenter,
								Cursor:         nsgocore.CursorPointer,
							},
							StyleFunc: func() nsgocore.Style {
								return nsgocore.Style{Hover: &nsgocore.Style{Background: colors.Hover()}}
							},
							Children: []nsgocore.Node{ui.Icon(icons.X, 13, colors.Muted)},
						},
					},
				}

				dialKnob := nsgocore.View{
					TestID: "shuffle-dial-knob",
					Label:  tr.T("sidebar.shuffleSpin"),
					Role:   nsgocore.RoleButton,
					OnPress: func(nsgocore.PressEvent) {
						ws.SpinShuffleDial()
					},
					Style: nsgocore.Style{
						Position:       nsgocore.Absolute,
						Left:           nsgocore.Pt(dialLeftOffset),
						Bottom:         nsgocore.Pt(dialBottomOffset),
						Width:          nsgocore.Pt(dialBaseSize),
						Height:         nsgocore.Pt(dialBaseSize),
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
						Cursor:         nsgocore.CursorPointer,
						Filters: []nsgocore.Filter{
							nsgocore.DropShadow(nsgocore.Point{Y: 6}, 14, nsgocore.RGBA(0, 0.30)),
						},
						Animated: &nsgocore.AnimatedStyle{
							TranslateX: dialShiftX,
							TranslateY: dialShiftY,
							Scale:      dialScale,
						},
					},
					Children: []nsgocore.Node{
						nsgocore.ShaderEffect{
							TestID:       "shuffle-dial-shader",
							Program:      dialMotionBlurProgram,
							ProgressNode: spinClock,
							UniformsFunc: func() nsgocore.Uniforms {
								cfg := spinCfg.Get()
								pal := themedDialPointerColors(colors.Accent())
								return nsgocore.Uniforms{
									"startAngle":      dialRestAngle,
									"active":          cfg.active,
									"wheelMaxBlur":    dialWheelLayer.maxBlur,
									"pointerMaxBlur":  dialPointerLayer.maxBlur,
									"wheelExposure":   dialWheelLayer.exposure,
									"pointerExposure": dialPointerLayer.exposure,
									"wheelMotion":     cfg.wheel.motionUniform(),
									"wheelLand":       cfg.wheel.landUniform(),
									"pointerMotion":   cfg.pointer.motionUniform(),
									"pointerLand":     cfg.pointer.landUniform(),
									"slotRimHi":       pal.rimHi,
									"slotRimLo":       pal.rimLo,
									"slotFillTop":     pal.fillTop,
									"slotFillBot":     pal.fillBot,
								}
							},
							Style: nsgocore.Style{
								Width:  nsgocore.Pt(dialBaseSize),
								Height: nsgocore.Pt(dialBaseSize),
							},
							Children: []nsgocore.Node{
								nsgocore.SVGView{
									SVGFunc: func() *nsgocore.SVG {
										return themedShuffleDialSVG(colors.Accent())
									},
									Style: nsgocore.Style{
										Width:  nsgocore.Pt(dialBaseSize),
										Height: nsgocore.Pt(dialBaseSize),
									},
								},
							},
						},
					},
				}

				return nsgocore.View{
					TestID:        "shuffle-dial-overlay",
					PointerEvents: nsgocore.PointerEventsBoxNone,
					Style: nsgocore.Style{
						Position:       nsgocore.Absolute,
						Left:           nsgocore.Pt(0),
						Bottom:         nsgocore.Pt(0),
						Right:          nsgocore.Pt(0),
						Height:         nsgocore.Pt(310),
						JustifyContent: nsgocore.JustifyEnd,
						AlignItems:     nsgocore.AlignStart,
						ZIndex:         60,
					},
					Children: []nsgocore.Node{
						dialKnob,
						controlsBar,
					},
				}
			})
		},
	}
}
