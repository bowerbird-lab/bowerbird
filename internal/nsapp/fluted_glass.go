package nsapp

import (
	"image"
	"math"
	"sync"
	"time"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

const (
	FlutedModePlume   = 0
	FlutedModeWave    = 1
	FlutedModeHorizon = 2
	FlutedModeBloom   = 3
	FlutedModeCore    = 4
	FlutedModeShaft   = 5
)

type FlutedGlassPreset struct {
	ID           string
	Mode         int
	IsDark       bool
	Base         nsgocore.Color
	Primary      nsgocore.Color
	Secondary    nsgocore.Color
	Accent       nsgocore.Color
	FluteDensity float32
	Refraction   float32
	Intensity    float32
	Speed        float32
	Grain        float32
}

type FlutedGlassParams struct {
	PresetID     string
	Mode         int
	IsDark       bool
	Base         nsgocore.Color
	Primary      nsgocore.Color
	Secondary    nsgocore.Color
	Accent       nsgocore.Color
	FluteDensity float32
	Refraction   float32
	Intensity    float32
	Speed        float32
	Grain        float32
	FocalX       float32
	FocalY       float32
}

var FlutedGlassPresets = []FlutedGlassPreset{
	{
		ID:           "ember",
		Mode:         FlutedModePlume,
		IsDark:       true,
		Base:         nsgocore.RGB(0x0E0E10),
		Primary:      nsgocore.RGB(0xF0581D),
		Secondary:    nsgocore.RGB(0xB83C12),
		Accent:       nsgocore.RGB(0xFF9E5A),
		FluteDensity: 54,
		Refraction:   0.62,
		Intensity:    1.00,
		Speed:        0.55,
		Grain:        0.012,
	},
	{
		ID:           "tide",
		Mode:         FlutedModeWave,
		IsDark:       false,
		Base:         nsgocore.RGB(0xF3F2EE),
		Primary:      nsgocore.RGB(0x2B4AF0),
		Secondary:    nsgocore.RGB(0x6D86F7),
		Accent:       nsgocore.RGB(0xFFFFFF),
		FluteDensity: 58,
		Refraction:   0.58,
		Intensity:    0.96,
		Speed:        0.48,
		Grain:        0.008,
	},
	{
		ID:           "mist",
		Mode:         FlutedModeHorizon,
		IsDark:       false,
		Base:         nsgocore.RGB(0x9A9EA4),
		Primary:      nsgocore.RGB(0xFFFFFF),
		Secondary:    nsgocore.RGB(0xD5D9DF),
		Accent:       nsgocore.RGB(0x757A82),
		FluteDensity: 60,
		Refraction:   0.66,
		Intensity:    1.00,
		Speed:        0.38,
		Grain:        0.010,
	},
	{
		ID:           "dusk",
		Mode:         FlutedModeBloom,
		IsDark:       true,
		Base:         nsgocore.RGB(0x232758),
		Primary:      nsgocore.RGB(0xDEC3E6),
		Secondary:    nsgocore.RGB(0x7E64A4),
		Accent:       nsgocore.RGB(0x3D4180),
		FluteDensity: 54,
		Refraction:   0.60,
		Intensity:    0.95,
		Speed:        0.42,
		Grain:        0.012,
	},
	{
		ID:           "moss",
		Mode:         FlutedModeCore,
		IsDark:       false,
		Base:         nsgocore.RGB(0xEFF1EB),
		Primary:      nsgocore.RGB(0x1E513A),
		Secondary:    nsgocore.RGB(0x5B8672),
		Accent:       nsgocore.RGB(0xDCE3DA),
		FluteDensity: 56,
		Refraction:   0.56,
		Intensity:    0.95,
		Speed:        0.40,
		Grain:        0.008,
	},
	{
		ID:           "night",
		Mode:         FlutedModeShaft,
		IsDark:       true,
		Base:         nsgocore.RGB(0x0B0F17),
		Primary:      nsgocore.RGB(0x8CA8FA),
		Secondary:    nsgocore.RGB(0x384E8A),
		Accent:       nsgocore.RGB(0xC9D8FF),
		FluteDensity: 60,
		Refraction:   0.64,
		Intensity:    0.98,
		Speed:        0.34,
		Grain:        0.012,
	},
}

func FindFlutedPreset(id string) FlutedGlassPreset {
	for _, p := range FlutedGlassPresets {
		if p.ID == id {
			return p
		}
	}
	return FlutedGlassPresets[0]
}

func ParamsFromPreset(p FlutedGlassPreset) FlutedGlassParams {
	return FlutedGlassParams{
		PresetID:     p.ID,
		Mode:         p.Mode,
		IsDark:       p.IsDark,
		Base:         p.Base,
		Primary:      p.Primary,
		Secondary:    p.Secondary,
		Accent:       p.Accent,
		FluteDensity: p.FluteDensity,
		Refraction:   p.Refraction,
		Intensity:    p.Intensity,
		Speed:        p.Speed,
		Grain:        p.Grain,
		FocalX:       0.5,
		FocalY:       0.5,
	}
}

func clamp01f(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func lerpFloat32(a, b, t float32) float32 {
	return a + (b-a)*t
}

func colorFromFloat(r, g, b, a float64) nsgocore.Color {
	ri := uint32(clamp01f(r)*255 + 0.5)
	gi := uint32(clamp01f(g)*255 + 0.5)
	bi := uint32(clamp01f(b)*255 + 0.5)
	ai := uint32(clamp01f(a)*255 + 0.5)
	return nsgocore.Color((ri << 24) | (gi << 16) | (bi << 8) | ai)
}

func lerpColor(a, b nsgocore.Color, t float32) nsgocore.Color {
	ar, ag, ab, aa := a.Components()
	br, bg, bb, ba := b.Components()
	tf := float64(t)
	return colorFromFloat(
		ar+(br-ar)*tf,
		ag+(bg-ag)*tf,
		ab+(bb-ab)*tf,
		aa+(ba-aa)*tf,
	)
}

func flutedInkColor(dark bool) nsgocore.Color {
	if dark {
		return nsgocore.RGB(0xF5F5F7)
	}
	return nsgocore.RGB(0x161618)
}

func flutedMutedInkColor(dark bool) nsgocore.Color {
	if dark {
		return nsgocore.RGBA(0xF5F5F7, 0.72)
	}
	return nsgocore.RGBA(0x161618, 0.66)
}

const flutedGlassWGSL = `struct Uniforms {
	prevBase: vec3f,
	prevPrimary: vec3f,
	prevSecondary: vec3f,
	prevAccent: vec3f,
	nextBase: vec3f,
	nextPrimary: vec3f,
	nextSecondary: vec3f,
	nextAccent: vec3f,
	prevParams: vec4f,
	nextParams: vec4f,
	modes: vec4f,
	focus: vec4f,
}

fn fg_hash(p: vec2f) -> f32 {
	let q = fract(p * vec2f(123.34, 456.21));
	let r = q + dot(q, q + 45.32);
	return fract(r.x * r.y);
}

fn fg_eval_mode(p: vec2f, mode: f32, t: f32, fx: f32, fy: f32) -> vec3f {
	let m = i32(round(mode));
	let sx = (fx - 0.5) * 0.16;
	let sy = (fy - 0.5) * 0.10;
	let q = p - vec2f(sx, sy);

	if (m == 0) {
		let sway = sin(t * 0.72 + q.y * 2.6) * 0.026 + cos(t * 0.41 + q.y * 4.2) * 0.012;
		let breathe = 1.0 + 0.05 * sin(t * 0.9);
		let dx = q.x - (0.46 + sway);
		let dy = q.y - 0.92;
		let outer = exp(-(dx * dx * 12.5 + dy * dy * 4.4) / breathe);
		let mid = exp(-((dx + 0.015) * (dx + 0.015) * 24.0 + (dy + 0.03) * (dy + 0.03) * 8.2));
		let core = exp(-((dx - 0.02) * (dx - 0.02) * 34.0 + (q.y - 0.95) * (q.y - 0.95) * 18.0));
		let lift = exp(-(dx * dx * 28.0 + (q.y - 0.46) * (q.y - 0.46) * 7.5)) * 0.28;
		let topFade = smoothstep(0.08, 0.42, q.y);
		let w1 = clamp((mid * 0.96 + outer * 0.34) * topFade, 0.0, 1.0);
		let w2 = clamp((outer * 0.72 + lift) * topFade, 0.0, 1.0);
		let w3 = clamp(core * 0.80 * topFade, 0.0, 1.0);
		return vec3f(w1, w2, w3);
	}
	if (m == 1) {
		let wave = 0.56 + 0.095 * sin(q.x * 5.0 - 0.55 + t * 0.48) + 0.035 * cos(q.x * 2.4 - t * 0.32);
		let band = exp(-((q.y - wave) * (q.y - wave)) * 26.0);
		let spread = exp(-((q.y - wave) * (q.y - wave)) * 11.5);
		let hazeX = 0.55 + 0.45 * sin(q.x * 2.3 + t * 0.25);
		let brightPool = exp(-((q.x - 0.36) * (q.x - 0.36) * 7.5 + (q.y - 0.90) * (q.y - 0.90) * 20.0));
		let w1 = clamp(band * (0.82 + 0.18 * hazeX), 0.0, 1.0);
		let w2 = clamp(spread * 0.56, 0.0, 1.0);
		let w3 = clamp(brightPool * 0.85, 0.0, 1.0);
		return vec3f(w1, w2, w3);
	}
	if (m == 2) {
		let ridge = 0.78 + 0.020 * sin(q.x * 3.8 + t * 0.42);
		let lower = exp(-((q.y - ridge) * (q.y - ridge)) * 22.0);
		let wash = smoothstep(0.46, 0.98, q.y) * 0.62;
		let crest = exp(-((q.x - 0.54) * (q.x - 0.54) * 4.2 + (q.y - 0.82) * (q.y - 0.82) * 24.0));
		let w1 = clamp(lower * 0.78 + crest * 0.86, 0.0, 1.0);
		let w2 = clamp(wash, 0.0, 1.0);
		let w3 = 0.0;
		return vec3f(w1, w2, w3);
	}
	if (m == 3) {
		let driftX = 0.43 + 0.035 * sin(t * 0.42);
		let driftY = 0.48 + 0.028 * cos(t * 0.35);
		let dx = q.x - driftX;
		let dy = q.y - driftY;
		let bloom = exp(-(dx * dx * 11.5 + dy * dy * 11.5));
		let halo = exp(-(dx * dx * 4.8 + dy * dy * 4.5));
		let bar = exp(-((q.y - 0.86) * (q.y - 0.86)) * 68.0) * (0.72 + 0.28 * cos((q.x - 0.5) * 2.0));
		let w1 = clamp(bloom * 0.92 + bar * 0.82, 0.0, 1.0);
		let w2 = clamp(halo * 0.66 + bar * 0.24, 0.0, 1.0);
		let w3 = 0.0;
		return vec3f(w1, w2, w3);
	}
	if (m == 4) {
		let dx = q.x - (0.49 + 0.025 * sin(t * 0.38));
		let dy = q.y - (0.56 + 0.022 * cos(t * 0.44));
		let core = exp(-(dx * dx * 17.5 + dy * dy * 7.8));
		let halo = exp(-(dx * dx * 8.2 + dy * dy * 4.2));
		let w1 = clamp(core * 0.94, 0.0, 1.0);
		let w2 = clamp(halo * 0.58, 0.0, 1.0);
		let w3 = 0.0;
		return vec3f(w1, w2, w3);
	}
	let sx2 = 0.79 + 0.020 * sin(t * 0.36);
	let sy2 = 0.55 + 0.025 * cos(t * 0.30);
	let dxs = q.x - sx2;
	let dys = q.y - sy2;
	let beam = exp(-(dxs * dxs * 44.0 + dys * dys * 7.2));
	let aura = exp(-(dxs * dxs * 18.0 + dys * dys * 3.0));
	let gl = exp(-(dxs * dxs * 160.0 + (q.y - 0.54) * (q.y - 0.54) * 16.0));
	let w1 = clamp(beam * 0.96, 0.0, 1.0);
	let w2 = clamp(aura * 0.68, 0.0, 1.0);
	let w3 = clamp(gl * 0.58, 0.0, 1.0);
	return vec3f(w1, w2, w3);
}

fn fg_mix_palette(w: vec3f, base: vec3f, p1: vec3f, p2: vec3f, p3: vec3f, intensity: f32) -> vec3f {
	var c = base;
	c = mix(c, p2, clamp(w.y * intensity, 0.0, 1.0));
	c = mix(c, p1, clamp(w.x * intensity, 0.0, 1.0));
	c = mix(c, p3, clamp(w.z * intensity * 0.90, 0.0, 1.0));
	return c;
}

fn fg_sample(uv: vec2f, prevMode: f32, nextMode: f32, blend: f32, t: f32, fx: f32, fy: f32, base: vec3f, p1: vec3f, p2: vec3f, p3: vec3f, intensity: f32) -> vec4f {
	let wPrev = fg_eval_mode(uv, prevMode, t, fx, fy);
	let wNext = fg_eval_mode(uv, nextMode, t, fx, fy);
	let w = mix(wPrev, wNext, blend);
	let col = fg_mix_palette(w, base, p1, p2, p3, intensity);
	let energy = clamp(max(w.x, max(w.y * 0.85, w.z * 0.92)), 0.0, 1.0);
	return vec4f(col, energy);
}

fn shade(uv: vec2f) -> vec4f {
	let blend = clamp(uniforms.modes.z, 0.0, 1.0);
	let density = mix(uniforms.prevParams.x, uniforms.nextParams.x, blend);
	let refractAmt = mix(uniforms.prevParams.y, uniforms.nextParams.y, blend);
	let intensity = mix(uniforms.prevParams.z, uniforms.nextParams.z, blend);
	let speed = mix(uniforms.prevParams.w, uniforms.nextParams.w, blend);
	let prevMode = uniforms.modes.x;
	let nextMode = uniforms.modes.y;
	let grain = uniforms.modes.w;
	let fx = uniforms.focus.x;
	let fy = uniforms.focus.y;

	let t = nsh.time * speed;
	let ribs = max(density, 8.0);
	let cell = fract(uv.x * ribs);
	let lx = cell * 2.0 - 1.0;
	let cyl = sqrt(max(0.0, 1.0 - lx * lx));
	let bend = lx * (1.0 - 0.35 * abs(lx));
	let disp = bend * (refractAmt * 1.45 / ribs);

	let base = mix(uniforms.prevBase, uniforms.nextBase, blend);
	let p1 = mix(uniforms.prevPrimary, uniforms.nextPrimary, blend);
	let p2 = mix(uniforms.prevSecondary, uniforms.nextSecondary, blend);
	let p3 = mix(uniforms.prevAccent, uniforms.nextAccent, blend);

	let sMid = fg_sample(vec2f(uv.x + disp, uv.y), prevMode, nextMode, blend, t, fx, fy, base, p1, p2, p3, intensity);
	let sR = fg_sample(vec2f(uv.x + disp * 1.28, uv.y), prevMode, nextMode, blend, t, fx, fy, base, p1, p2, p3, intensity);
	let sB = fg_sample(vec2f(uv.x + disp * 0.72, uv.y), prevMode, nextMode, blend, t, fx, fy, base, p1, p2, p3, intensity);

	var col = vec3f(sR.x, sMid.y, sB.z);
	let energy = sMid.w;

	let ribMask = mix(0.025, 1.0, pow(smoothstep(0.06, 0.56, energy), 1.25));
	let seam = pow(abs(lx), 2.2);
	let ridge = pow(cyl, 1.6);
	let spec = pow(max(0.0, cos((lx - 0.12) * 3.14159265)), 7.0);

	let lumaBase = dot(base, vec3f(0.2126, 0.7152, 0.0722));
	let isDarkBase = select(0.0, 1.0, lumaBase < 0.52);

	let grooveDepth = mix(0.28, 0.56, isDarkBase) * ribMask * (0.45 + 0.55 * refractAmt);
	let ridgeLift = mix(0.24, 0.28, isDarkBase) * ribMask * (0.45 + 0.55 * refractAmt);
	let specLift = mix(0.22, 0.14, isDarkBase) * ribMask * energy * (0.35 + 0.65 * refractAmt);

	let sheenTarget = mix(vec3f(1.0), p3 * 0.30 + vec3f(0.70), 0.5);
	col = col * (1.0 - grooveDepth * seam);
	col = mix(col, sheenTarget, ridgeLift * max(0.0, ridge - 0.40) * 0.46);
	col = col + vec3f(1.0) * spec * specLift;
	col = mix(col, base, smoothstep(0.86, 1.0, abs(lx)) * 0.34 * ribMask);

	let g = (fg_hash(uv * nsh.size + vec2f(t * 7.3, -t * 5.1)) - 0.5) * grain * 2.0;
	col = clamp(col + vec3f(g), vec3f(0.0), vec3f(1.0));
	return vec4f(col, 1.0);
}
`

var (
	flutedProgramOnce sync.Once
	flutedProgram     *nsgocore.ShaderProgram
	flutedCardMu      sync.Mutex
	flutedCardCache   = map[string]*image.RGBA{}
)

func fgEvalModeCPU(px, py float64, mode int, t float64) (w1, w2, w3 float64) {
	switch mode {
	case FlutedModePlume:
		sway := math.Sin(t*0.72+py*2.6)*0.026 + math.Cos(t*0.41+py*4.2)*0.012
		breathe := 1.0 + 0.05*math.Sin(t*0.9)
		dx := px - (0.46 + sway)
		dy := py - 0.92
		outer := math.Exp(-(dx*dx*12.5 + dy*dy*4.4) / breathe)
		mid := math.Exp(-((dx+0.015)*(dx+0.015)*24.0 + (dy+0.03)*(dy+0.03)*8.2))
		core := math.Exp(-((dx-0.02)*(dx-0.02)*34.0 + (py-0.95)*(py-0.95)*18.0))
		lift := math.Exp(-(dx*dx*28.0 + (py-0.46)*(py-0.46)*7.5)) * 0.28
		topFade := smoothstep(0.08, 0.42, py)
		return clamp01f((mid*0.96 + outer*0.34) * topFade), clamp01f((outer*0.72 + lift) * topFade), clamp01f(core * 0.80 * topFade)
	case FlutedModeWave:
		wave := 0.56 + 0.095*math.Sin(px*5.0-0.55+t*0.48) + 0.035*math.Cos(px*2.4-t*0.32)
		band := math.Exp(-((py - wave) * (py - wave)) * 26.0)
		spread := math.Exp(-((py - wave) * (py - wave)) * 11.5)
		hazeX := 0.55 + 0.45*math.Sin(px*2.3+t*0.25)
		brightPool := math.Exp(-((px-0.36)*(px-0.36)*7.5 + (py-0.90)*(py-0.90)*20.0))
		return clamp01f(band * (0.82 + 0.18*hazeX)), clamp01f(spread * 0.56), clamp01f(brightPool * 0.85)
	case FlutedModeHorizon:
		ridge := 0.78 + 0.020*math.Sin(px*3.8+t*0.42)
		lower := math.Exp(-((py - ridge) * (py - ridge)) * 22.0)
		wash := smoothstep(0.46, 0.98, py) * 0.62
		crest := math.Exp(-((px-0.54)*(px-0.54)*4.2 + (py-0.82)*(py-0.82)*24.0))
		return clamp01f(lower*0.78 + crest*0.86), clamp01f(wash), 0
	case FlutedModeBloom:
		dx := px - 0.43
		dy := py - 0.48
		bloom := math.Exp(-(dx*dx*11.5 + dy*dy*11.5))
		halo := math.Exp(-(dx*dx*4.8 + dy*dy*4.5))
		bar := math.Exp(-((py-0.86)*(py-0.86))*68.0) * (0.72 + 0.28*math.Cos((px-0.5)*2.0))
		return clamp01f(bloom*0.92 + bar*0.82), clamp01f(halo*0.66 + bar*0.24), 0
	case FlutedModeCore:
		dx := px - 0.49
		dy := py - 0.56
		core := math.Exp(-(dx*dx*17.5 + dy*dy*7.8))
		halo := math.Exp(-(dx*dx*8.2 + dy*dy*4.2))
		return clamp01f(core * 0.94), clamp01f(halo * 0.58), 0
	default:
		sx := 0.79
		sy := 0.55
		dx := px - sx
		dy := py - sy
		beam := math.Exp(-(dx*dx*44.0 + dy*dy*7.2))
		aura := math.Exp(-(dx*dx*18.0 + dy*dy*3.0))
		gl := math.Exp(-(dx*dx*160.0 + (py-0.54)*(py-0.54)*16.0))
		return clamp01f(beam * 0.96), clamp01f(aura * 0.68), clamp01f(gl * 0.58)
	}
}

func smoothstep(e0, e1, x float64) float64 {
	t := clamp01f((x - e0) / (e1 - e0))
	return t * t * (3 - 2*t)
}

func mixF(a, b, t float64) float64 {
	return a + (b-a)*t
}

func fgHashCPU(x, y float64) float64 {
	qx := math.Mod(x*123.34, 1)
	qy := math.Mod(y*456.21, 1)
	d := qx*(qx+45.32) + qy*(qy+45.32)
	rx := qx + d
	ry := qy + d
	v := rx * ry
	return v - math.Floor(v)
}

func RenderFlutedPresetImage(p FlutedGlassPreset, w, h int, ribsOverride float64) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	br, bg, bb, _ := p.Base.Components()
	p1r, p1g, p1b, _ := p.Primary.Components()
	p2r, p2g, p2b, _ := p.Secondary.Components()
	p3r, p3g, p3b, _ := p.Accent.Components()

	ribs := float64(p.FluteDensity)
	if ribsOverride > 0 {
		ribs = ribsOverride
	}
	if ribs < 8 {
		ribs = 8
	}
	refract := float64(p.Refraction)
	intensity := float64(p.Intensity)
	grain := float64(p.Grain)
	lumaBase := 0.2126*br + 0.7152*bg + 0.0722*bb
	isDarkBase := 0.0
	if lumaBase < 0.52 {
		isDarkBase = 1.0
	}

	sheenR := mixF(1.0, p3r*0.30+0.70, 0.5)
	sheenG := mixF(1.0, p3g*0.30+0.70, 0.5)
	sheenB := mixF(1.0, p3b*0.30+0.70, 0.5)

	sampleRGB := func(sx, sy float64) (r, g, b, energy float64) {
		w1, w2, w3 := fgEvalModeCPU(sx, sy, p.Mode, 0)
		r, g, b = br, bg, bb
		t2 := clamp01f(w2 * intensity)
		r, g, b = mixF(r, p2r, t2), mixF(g, p2g, t2), mixF(b, p2b, t2)
		t1 := clamp01f(w1 * intensity)
		r, g, b = mixF(r, p1r, t1), mixF(g, p1g, t1), mixF(b, p1b, t1)
		t3 := clamp01f(w3 * intensity * 0.90)
		r, g, b = mixF(r, p3r, t3), mixF(g, p3g, t3), mixF(b, p3b, t3)
		energy = clamp01f(math.Max(w1, math.Max(w2*0.85, w3*0.92)))
		return
	}

	for y := 0; y < h; y++ {
		uvY := (float64(y) + 0.5) / float64(h)
		for x := 0; x < w; x++ {
			uvX := (float64(x) + 0.5) / float64(w)
			cell := uvX*ribs - math.Floor(uvX*ribs)
			lx := cell*2.0 - 1.0
			cyl := math.Sqrt(math.Max(0, 1.0-lx*lx))
			bend := lx * (1.0 - 0.35*math.Abs(lx))
			disp := bend * (refract * 1.45 / ribs)

			_, mg, _, energy := sampleRGB(uvX+disp, uvY)
			rr, _, _, _ := sampleRGB(uvX+disp*1.28, uvY)
			_, _, bbOut, _ := sampleRGB(uvX+disp*0.72, uvY)

			cr, cg, cb := rr, mg, bbOut
			ribMask := mixF(0.025, 1.0, math.Pow(smoothstep(0.06, 0.56, energy), 1.25))
			seam := math.Pow(math.Abs(lx), 2.2)
			ridge := math.Pow(cyl, 1.6)
			cosVal := math.Cos((lx - 0.12) * math.Pi)
			if cosVal < 0 {
				cosVal = 0
			}
			spec := math.Pow(cosVal, 7.0)

			grooveDepth := mixF(0.28, 0.56, isDarkBase) * ribMask * (0.45 + 0.55*refract)
			ridgeLift := mixF(0.24, 0.28, isDarkBase) * ribMask * (0.45 + 0.55*refract)
			specLift := mixF(0.22, 0.14, isDarkBase) * ribMask * energy * (0.35 + 0.65*refract)

			cr *= 1.0 - grooveDepth*seam
			cg *= 1.0 - grooveDepth*seam
			cb *= 1.0 - grooveDepth*seam

			st := ridgeLift * math.Max(0, ridge-0.40) * 0.46
			cr = mixF(cr, sheenR, st)
			cg = mixF(cg, sheenG, st)
			cb = mixF(cb, sheenB, st)

			cr += spec * specLift
			cg += spec * specLift
			cb += spec * specLift

			edgeT := smoothstep(0.86, 1.0, math.Abs(lx)) * 0.34 * ribMask
			cr = mixF(cr, br, edgeT)
			cg = mixF(cg, bg, edgeT)
			cb = mixF(cb, bb, edgeT)

			gn := (fgHashCPU(float64(x), float64(y)) - 0.5) * grain * 2.0
			cr = clamp01f(cr + gn)
			cg = clamp01f(cg + gn)
			cb = clamp01f(cb + gn)

			off := img.PixOffset(x, y)
			img.Pix[off] = uint8(cr*255 + 0.5)
			img.Pix[off+1] = uint8(cg*255 + 0.5)
			img.Pix[off+2] = uint8(cb*255 + 0.5)
			img.Pix[off+3] = 255
		}
	}
	return img
}

func flutedCardSource(preset FlutedGlassPreset) nsgocore.ImageSource {
	flutedCardMu.Lock()
	defer flutedCardMu.Unlock()
	img, ok := flutedCardCache[preset.ID]
	if !ok {
		img = RenderFlutedPresetImage(preset, 280, 344, float64(preset.FluteDensity))
		flutedCardCache[preset.ID] = img
	}
	return nsgocore.ImageSource{
		Pixels: img,
		Frozen: true,
		Size:   nsgocore.Size{Width: 140, Height: 172},
	}
}

func getFlutedGlassProgram() *nsgocore.ShaderProgram {
	flutedProgramOnce.Do(func() {
		flutedProgram = nsgocore.MustCompileWGSL(flutedGlassWGSL)
	})
	return flutedProgram
}

type FlutedGlassController struct {
	cx        *nsgocore.Scope
	prev      FlutedGlassParams
	next      FlutedGlassParams
	blend     *nsgocore.AnimatedValue
	startTime time.Time
	duration  time.Duration
	reduced   func() bool
	version   *nsgocore.Signal[int]
}

func NewFlutedGlassController(cx *nsgocore.Scope, initial FlutedGlassParams, reduced func() bool) *FlutedGlassController {
	return &FlutedGlassController{
		cx:       cx,
		prev:     initial,
		next:     initial,
		blend:    nsgocore.NewAnimatedValue(cx, 1.0),
		duration: 650 * time.Millisecond,
		reduced:  reduced,
		version:  nsgocore.NewSignal(cx, 0),
	}
}

func (c *FlutedGlassController) currentInterpolated() FlutedGlassParams {
	if c.duration <= 0 || c.startTime.IsZero() {
		return c.next
	}
	raw := float32(time.Since(c.startTime)) / float32(c.duration)
	if raw >= 1 {
		return c.next
	}
	if raw < 0 {
		raw = 0
	}
	inv := 1 - raw
	t := 1 - inv*inv*inv
	mode := c.next.Mode
	if t < 0.5 {
		mode = c.prev.Mode
	}
	return FlutedGlassParams{
		PresetID:     c.next.PresetID,
		Mode:         mode,
		IsDark:       c.next.IsDark,
		Base:         lerpColor(c.prev.Base, c.next.Base, t),
		Primary:      lerpColor(c.prev.Primary, c.next.Primary, t),
		Secondary:    lerpColor(c.prev.Secondary, c.next.Secondary, t),
		Accent:       lerpColor(c.prev.Accent, c.next.Accent, t),
		FluteDensity: lerpFloat32(c.prev.FluteDensity, c.next.FluteDensity, t),
		Refraction:   lerpFloat32(c.prev.Refraction, c.next.Refraction, t),
		Intensity:    lerpFloat32(c.prev.Intensity, c.next.Intensity, t),
		Speed:        lerpFloat32(c.prev.Speed, c.next.Speed, t),
		Grain:        lerpFloat32(c.prev.Grain, c.next.Grain, t),
		FocalX:       lerpFloat32(c.prev.FocalX, c.next.FocalX, t),
		FocalY:       lerpFloat32(c.prev.FocalY, c.next.FocalY, t),
	}
}

func (c *FlutedGlassController) TransitionTo(next FlutedGlassParams, instant bool) {
	if instant || (c.reduced != nil && c.reduced()) {
		c.prev = next
		c.next = next
		c.startTime = time.Time{}
		c.blend.Set(1.0)
		c.version.Set(c.version.Get() + 1)
		return
	}
	c.prev = c.currentInterpolated()
	c.next = next
	c.startTime = time.Now()
	c.blend.Set(0.0)
	c.version.Set(c.version.Get() + 1)
	c.cx.StartAnimation(nsgocore.Timing(c.blend, 1.0, nsgocore.TimingConfig{
		Duration: c.duration,
		Easing:   nsgocore.BezierEasing(nsgocore.Curve{X1: 0.22, Y1: 1.0, X2: 0.36, Y2: 1.0}),
	}), nil)
}

func (c *FlutedGlassController) Uniforms() nsgocore.Uniforms {
	_ = c.version.Get()
	p := c.prev
	n := c.next
	return nsgocore.Uniforms{
		"prevBase":      p.Base,
		"prevPrimary":   p.Primary,
		"prevSecondary": p.Secondary,
		"prevAccent":    p.Accent,
		"nextBase":      n.Base,
		"nextPrimary":   n.Primary,
		"nextSecondary": n.Secondary,
		"nextAccent":    n.Accent,
		"prevParams":    []float32{p.FluteDensity, p.Refraction, p.Intensity, p.Speed},
		"nextParams":    []float32{n.FluteDensity, n.Refraction, n.Intensity, n.Speed},
		"modes":         []any{float32(p.Mode), float32(n.Mode), c.blend, n.Grain},
		"focus":         []float32{n.FocalX, n.FocalY, 0, 0},
	}
}

func FlutedGlassCard(preset FlutedGlassPreset, testID string, _ func() bool, style nsgocore.Style, _ ...nsgocore.Node) nsgocore.Node {
	return nsgocore.Image{
		TestID:         testID,
		Source:         flutedCardSource(preset),
		ResizeMode:     nsgocore.Cover,
		ElementsHidden: true,
		Style:          style.Merge(nsgocore.Style{Background: preset.Base}),
	}
}

func FlutedGlassBackdrop(cx *nsgocore.Scope, ctrl *FlutedGlassController, paused func() bool, style nsgocore.Style, children ...nsgocore.Node) nsgocore.Node {
	_ = cx
	return nsgocore.Shader{
		TestID:       "setup-fluted-shader",
		Program:      getFlutedGlassProgram(),
		UniformsFunc: ctrl.Uniforms,
		PausedFunc:   paused,
		RenderScale:  0.75,
		Style:        style,
		StyleFunc: func() nsgocore.Style {
			_ = ctrl.version.Get()
			return nsgocore.Style{Background: ctrl.next.Base}
		},
		Children: children,
	}
}
