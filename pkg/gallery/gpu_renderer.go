package gallery

import (
	"encoding/binary"
	"math"
	"runtime"
	"slices"
	"sync"
	"time"

	appui "bowerbird/pkg/ui"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	gpuCardInstFloats  = 24
	gpuCardInstStride  = gpuCardInstFloats * 4
	gpuCardMaxPerBatch = 4096

	gpuFlagHasHi     = 1
	gpuFlagHasLo     = 2
	gpuFlagSelected  = 4
	gpuFlagDropOver  = 8
	gpuFlagHovered   = 16
	gpuFlagMarquee   = 32
	gpuFlagCollage   = 64
	gpuFlagPrivacy   = 128

	hudOverlayMinZoom   = 0.45
	gpuMaxHydrateBudget = 512
	gpuMaxHiResVisible  = 200
	gpuRenderOverscan   = 64.0
	gpuPreloadOverscan  = 360.0
	edgeScrollMinScale  = 0.56
	edgeScrollMinAlpha  = 0.25
	hudHysteresisMargin = 120.0
	hudBandOverscan     = 480.0
	hudFlingThrottle    = 80 * time.Millisecond
	hudZoomThrottle     = 50 * time.Millisecond
)

const canvasGridWGSL = `
struct GridUniforms {
	res_dpr_zoom: vec4<f32>,
	cam_pad: vec4<f32>,
	bgColor: vec4<f32>,
	dotColor: vec4<f32>,
}

@group(0) @binding(0) var<uniform> grid: GridUniforms;

struct GridVSOut {
	@builtin(position) clipPos: vec4<f32>,
	@location(0) logicalPos: vec2<f32>,
}

@vertex
fn vs_main(@builtin(vertex_index) vid: u32) -> GridVSOut {
	var pos = vec2<f32>(-1.0, -1.0);
	if (vid == 1u) {
		pos = vec2<f32>(3.0, -1.0);
	} else if (vid == 2u) {
		pos = vec2<f32>(-1.0, 3.0);
	}
	var out: GridVSOut;
	out.clipPos = vec4<f32>(pos, 0.0, 1.0);
	let uv = vec2<f32>(pos.x * 0.5 + 0.5, 0.5 - pos.y * 0.5);
	out.logicalPos = uv * grid.res_dpr_zoom.xy;
	return out;
}

fn dotMask(world: vec2<f32>, spacing: f32, zoom: f32, radiusPx: f32) -> f32 {
	let cell = fract(world / spacing + vec2<f32>(0.5, 0.5)) - vec2<f32>(0.5, 0.5);
	let distPx = length(cell * spacing) * zoom;
	return 1.0 - smoothstep(radiusPx - 0.6, radiusPx + 0.6, distPx);
}

@fragment
fn fs_main(in: GridVSOut) -> @location(0) vec4<f32> {
	let zoom = max(grid.res_dpr_zoom.w, 0.001);
	let world = in.logicalPos / zoom + grid.cam_pad.xy;

	let minorFade = smoothstep(0.22, 0.55, zoom);
	let majorFade = smoothstep(0.05, 0.20, zoom);

	let minorDot = dotMask(world, 40.0, zoom, 1.1) * minorFade * 0.55;
	let majorDot = dotMask(world, 200.0, zoom, 1.6) * majorFade;
	let dotAlpha = clamp(max(minorDot, majorDot), 0.0, 1.0) * grid.dotColor.a;

	let col = mix(grid.bgColor.rgb, grid.dotColor.rgb, dotAlpha);
	return vec4<f32>(col, 1.0);
}
`

const canvasCardWGSL = `
struct CardUniforms {
	res_dpr: vec4<f32>,
	grids: vec4<f32>,
	edgeInsets: vec4<f32>,
	edgeParams: vec4<f32>,
}

@group(0) @binding(0) var<uniform> u: CardUniforms;
@group(0) @binding(1) var atlasHi: texture_2d<f32>;
@group(0) @binding(2) var atlasLo: texture_2d<f32>;
@group(0) @binding(3) var atlasSamp: sampler;

struct VertexIn {
	@location(0) pos: vec2<f32>,
	@location(1) geom: vec4<f32>,
	@location(2) xform: vec4<f32>,
	@location(3) uvInfo: vec4<f32>,
	@location(4) accent: vec4<f32>,
	@location(5) surface: vec4<f32>,
	@location(6) extra: vec4<f32>,
}

struct VertexOut {
	@builtin(position) clipPos: vec4<f32>,
	@location(0) local: vec2<f32>,
	@location(1) halfSize: vec2<f32>,
	@location(2) xform: vec4<f32>,
	@location(3) uvInfo: vec4<f32>,
	@location(4) accent: vec4<f32>,
	@location(5) surface: vec4<f32>,
	@location(6) extra: vec4<f32>,
}

@vertex
fn vs_main(in: VertexIn) -> VertexOut {
	let center = in.geom.xy;
	var halfSize = in.geom.zw;
	var xform = in.xform;
	let rot = xform.x;
	let flags = i32(floor(xform.w + 0.5));
	let isMarquee = (flags & 32) != 0;

	if (u.res_dpr.w > 0.001 && !isMarquee) {
		let leftIn = u.edgeInsets.x;
		let topIn = u.edgeInsets.y;
		let rightIn = u.edgeInsets.z;
		let botIn = u.edgeInsets.w;
		let overLeft = max(0.0, leftIn - center.x);
		let overTop = max(0.0, topIn - center.y);
		let overRight = max(0.0, center.x - (u.res_dpr.x - rightIn));
		let overBot = max(0.0, center.y - (u.res_dpr.y - botIn));
		var over = max(overTop, overBot);
		var refSpan = max(halfSize.y * 2.0 + u.edgeParams.w, 140.0);
		if (u.edgeParams.z > 0.5) {
			over = length(vec2<f32>(max(overLeft, overRight), max(overTop, overBot)));
			refSpan = max(max(halfSize.x, halfSize.y) * 2.0 + u.edgeParams.w, 140.0);
		}
		let t = clamp(over / refSpan, 0.0, 1.0);
		let ease = t * t * (3.0 - 2.0 * t);
		let k = ease * u.res_dpr.w;
		let sc = mix(1.0, u.edgeParams.x, k);
		halfSize = halfSize * sc;
		xform.y = xform.y * sc;
		xform.z = xform.z * mix(1.0, u.edgeParams.y, k);
	}

	let hasRing = (flags & 12) != 0;
	let margin = select(select(2.0, 4.0, hasRing), 16.0, in.surface.w > 0.001);
	let ext = halfSize + vec2<f32>(margin, margin);
	let local = in.pos * ext;

	let c = cos(rot);
	let s = sin(rot);
	let rotated = vec2<f32>(local.x * c - local.y * s, local.x * s + local.y * c);
	let screenPos = center + rotated;

	let clip = vec2<f32>(
		screenPos.x / max(u.res_dpr.x, 1.0) * 2.0 - 1.0,
		1.0 - screenPos.y / max(u.res_dpr.y, 1.0) * 2.0,
	);

	var out: VertexOut;
	out.clipPos = vec4<f32>(clip, 0.0, 1.0);
	out.local = local;
	out.halfSize = halfSize;
	out.xform = xform;
	out.uvInfo = in.uvInfo;
	out.accent = in.accent;
	out.surface = in.surface;
	out.extra = in.extra;
	return out;
}

fn sdRoundBox(p: vec2<f32>, b: vec2<f32>, r: f32) -> f32 {
	let cr = min(r, min(b.x, b.y));
	let q = abs(p) - b + vec2<f32>(cr, cr);
	return min(max(q.x, q.y), 0.0) + length(max(q, vec2<f32>(0.0, 0.0))) - cr;
}

fn sampleAtlas(useLo: bool, slotIdx: f32, uvExtent: vec2<f32>, localUv: vec2<f32>) -> vec4<f32> {
	let gridN = select(u.grids.x, u.grids.z, useLo);
	let tilePx = select(u.grids.y, u.grids.w, useLo);
	let row = floor(slotIdx / gridN);
	let col = slotIdx - row * gridN;
	let pad = 0.5 / max(tilePx, 1.0);
	let safeUv = clamp(localUv * uvExtent, vec2<f32>(pad, pad), max(uvExtent - vec2<f32>(pad, pad), vec2<f32>(pad, pad)));
	let atlasUv = (vec2<f32>(col, row) + safeUv) / gridN;
	if (useLo) {
		return textureSampleLevel(atlasLo, atlasSamp, atlasUv, 0.0);
	}
	return textureSampleLevel(atlasHi, atlasSamp, atlasUv, 0.0);
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	let dpr = max(u.res_dpr.z, 1.0);
	let aa = 0.75 / dpr;
	let radius = in.xform.y;
	let alpha = in.xform.z;
	let flags = i32(floor(in.xform.w + 0.5));

	let isMarquee = (flags & 32) != 0;
	if (isMarquee) {
		let d = sdRoundBox(in.local, in.halfSize, 3.0);
		if (d > aa) {
			discard;
		}
		let edge = smoothstep(-1.5 - aa, -1.5 + aa, d);
		let borderMask = (1.0 - smoothstep(-aa, aa, d)) * edge;
		let fillMask = 1.0 - smoothstep(-aa, aa, d);
		let fillA = fillMask * 0.10 * alpha;
		let borderA = borderMask * 0.85 * alpha;
		let outA = clamp(max(fillA, borderA), 0.0, 1.0);
		if (outA <= 0.002) {
			discard;
		}
		return vec4<f32>(in.accent.rgb, outA);
	}

	let hasHi = (flags & 1) != 0;
	let hasLo = (flags & 2) != 0;
	let isSelected = (flags & 4) != 0;
	let isDropOver = (flags & 8) != 0;
	let isHovered = (flags & 16) != 0;
	let isCollage = (flags & 64) != 0;
	let isPrivacy = (flags & 128) != 0;

	let d = sdRoundBox(in.local, in.halfSize, radius);
	let shadowStrength = in.surface.w;
	var shadowA = 0.0;
	if (shadowStrength > 0.001) {
		let shadowD = sdRoundBox(in.local - vec2<f32>(0.0, 2.0), in.halfSize, radius);
		shadowA = exp(-max(shadowD, 0.0) * 0.18) * shadowStrength * alpha;
	}

	var outRGB = vec3<f32>(0.0, 0.0, 0.0);
	var outA = shadowA;

	if (d <= aa) {
		let cardMask = 1.0 - smoothstep(-aa, aa, d);
		var cardRGB = in.surface.rgb;
		var cardAlpha = 1.0;

		if (hasHi || hasLo) {
			let uv01 = (in.local + in.halfSize) / max(in.halfSize * 2.0, vec2<f32>(1.0, 1.0));
			let cardAspect = in.halfSize.x / max(in.halfSize.y, 0.001);
			let imgAspect = max(in.accent.w, 0.001);
			var coverUv = uv01;
			if (cardAspect > imgAspect) {
				let scale = imgAspect / cardAspect;
				coverUv.y = (uv01.y - 0.5) * scale + 0.5;
			} else {
				let scale = cardAspect / imgAspect;
				coverUv.x = (uv01.x - 0.5) * scale + 0.5;
			}
			let maxDimPx = max(in.halfSize.x, in.halfSize.y) * 2.0 * dpr;
			let useLo = (!hasHi) || (hasLo && maxDimPx <= 68.0) || isPrivacy;
			let slotIdx = select(in.uvInfo.x, in.uvInfo.y, useLo);
			let texSample = sampleAtlas(useLo, slotIdx, in.uvInfo.zw, coverUv);
			let texA = clamp(in.extra.x, 0.0, 1.0);
			if (isPrivacy) {
				let c0 = sampleAtlas(useLo, slotIdx, in.uvInfo.zw, vec2<f32>(0.22, 0.24)).rgb;
				let c1 = sampleAtlas(useLo, slotIdx, in.uvInfo.zw, vec2<f32>(0.78, 0.26)).rgb;
				let c2 = sampleAtlas(useLo, slotIdx, in.uvInfo.zw, vec2<f32>(0.26, 0.76)).rgb;
				let c3 = sampleAtlas(useLo, slotIdx, in.uvInfo.zw, vec2<f32>(0.74, 0.74)).rgb;
				let c4 = sampleAtlas(useLo, slotIdx, in.uvInfo.zw, vec2<f32>(0.50, 0.50)).rgb;
				let seedA = fract(sin(slotIdx * 12.9898 + 1.23) * 43758.5453);
				let seedB = fract(sin(slotIdx * 78.233 + 4.56) * 24634.6345);
				let warp = vec2<f32>(
					sin(uv01.y * 5.2 + seedA * 6.283) * 0.28 + cos(uv01.x * 3.7 + seedB * 6.283) * 0.18,
					cos(uv01.x * 4.9 + seedB * 6.283) * 0.28 + sin(uv01.y * 3.3 + seedA * 6.283) * 0.18,
				);
				let wuv = fract(uv01 + warp);
				let gradTop = mix(c0, c1, wuv.x);
				let gradBot = mix(c2, c3, wuv.x);
				var wash = mix(mix(gradTop, gradBot, wuv.y), c4, 0.42);
				let luma = dot(wash, vec3<f32>(0.299, 0.587, 0.114));
				wash = mix(vec3<f32>(luma, luma, luma), wash, 0.35);
				let gSeed = dot(floor(uv01 * vec2<f32>(48.0, 48.0)) + vec2<f32>(slotIdx * 17.3, slotIdx * 9.1), vec2<f32>(12.9898, 78.233));
				let noise = (fract(sin(gSeed) * 43758.5453) - 0.5) * 0.16;
				let texRGB = clamp(mix(wash, in.surface.rgb, 0.56) + vec3<f32>(noise, noise, noise), vec3<f32>(0.0, 0.0, 0.0), vec3<f32>(1.0, 1.0, 1.0));
				cardRGB = mix(cardRGB, texRGB, texA);
			} else {
				let blended = mix(vec4<f32>(in.surface.rgb, 1.0), texSample, texA);
				cardAlpha = clamp(blended.a, 0.0, 1.0);
				if (blended.a > 0.0001) {
					cardRGB = min(blended.rgb / blended.a, vec3<f32>(1.0, 1.0, 1.0));
				} else {
					cardRGB = vec3<f32>(0.0, 0.0, 0.0);
				}
			}
		}

		if (isCollage) {
			let hair = smoothstep(-1.4 - aa, -1.4 + aa, d);
			cardRGB = mix(cardRGB, vec3<f32>(1.0, 1.0, 1.0), hair * 0.55);
		}

		if (isHovered && !isSelected && !isDropOver) {
			cardRGB = mix(cardRGB, vec3<f32>(1.0, 1.0, 1.0), 0.04);
		}

		let cardA = cardMask * alpha * cardAlpha;
		outA = shadowA * cardAlpha;
		outRGB = mix(outRGB, cardRGB, cardA);
		outA = max(outA, cardA);
	}

	if (isSelected || isDropOver) {
		let ringW = select(2.2, 2.8, isDropOver);
		let ringOut = 1.0 - smoothstep(ringW * 0.5 - aa, ringW * 0.5 + aa, d);
		let ringIn = smoothstep(-ringW * 0.5 - aa, -ringW * 0.5 + aa, d);
		let ringMask = ringOut * ringIn * alpha;
		if (ringMask > 0.002) {
			outRGB = mix(outRGB, in.accent.rgb, ringMask);
			outA = max(outA, ringMask);
		}
	}

	if (outA <= 0.002) {
		discard;
	}
	return vec4<f32>(outRGB, outA);
}
`

var (
	canvasGridShaderOnce sync.Once
	canvasGridShaderMod  *gpu.ShaderModule
	canvasCardShaderOnce sync.Once
	canvasCardShaderMod  *gpu.ShaderModule
)

func getCanvasGridShader() *gpu.ShaderModule {
	canvasGridShaderOnce.Do(func() {
		canvasGridShaderMod = gpu.MustCompileWGSL(canvasGridWGSL)
	})
	return canvasGridShaderMod
}

func getCanvasCardShader() *gpu.ShaderModule {
	canvasCardShaderOnce.Do(func() {
		canvasCardShaderMod = gpu.MustCompileWGSL(canvasCardWGSL)
	})
	return canvasCardShaderMod
}

func smoothstep01(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := (x - edge0) / (edge1 - edge0)
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return t * t * (3.0 - 2.0*t)
}

func computeEdgeScrollInsets(cam *camera2D, isFreeform bool) (leftIn, topIn, rightIn, botIn, innerBand float64) {
	if cam == nil {
		return 0, 0, 0, 0, 120
	}
	if isFreeform {
		innerBand = clampFloat(min(cam.vpW, cam.vpH)*0.16, 80.0, 160.0, 120.0)
		return innerBand, innerBand, innerBand, innerBand, innerBand
	}
	innerBand = clampFloat(cam.vpH*0.16, 80.0, 160.0, 120.0)
	topIn = smoothstep01(0, 80, cam.y) * innerBand
	rem := max(0.0, cam.MaxScrollY()-cam.y)
	botIn = smoothstep01(0, 80, rem) * innerBand
	return 0, topIn, 0, botIn, innerBand
}

func evalEdgeScrollTransform(cx, cy, halfW, halfH, vpW, vpH, leftIn, topIn, rightIn, botIn, innerBand, animStrength float64, isFreeform bool) (scale, alpha float64) {
	if animStrength <= 0.001 {
		return 1.0, 1.0
	}
	overLeft := max(0.0, leftIn-cx)
	overTop := max(0.0, topIn-cy)
	overRight := max(0.0, cx-(vpW-rightIn))
	overBot := max(0.0, cy-(vpH-botIn))
	over := max(overTop, overBot)
	refSpan := max(halfH*2.0+innerBand, 140.0)
	if isFreeform {
		over = math.Hypot(max(overLeft, overRight), max(overTop, overBot))
		refSpan = max(max(halfW, halfH)*2.0+innerBand, 140.0)
	}
	t := over / refSpan
	if t <= 0 {
		return 1.0, 1.0
	}
	if t > 1 {
		t = 1
	}
	ease := t * t * (3.0 - 2.0*t)
	k := ease * animStrength
	return 1.0 + (edgeScrollMinScale-1.0)*k, 1.0 + (edgeScrollMinAlpha-1.0)*k
}

func evalListEdgeScrollTransform(rowY, rowH, scrollY, vpH, maxScrollY float64, active bool) (scale, alpha float32) {
	if !active || vpH <= 0 {
		return 1.0, 1.0
	}
	innerBand := clampFloat(vpH*0.14, 60.0, 130.0, 96.0)
	topIn := smoothstep01(0, 60, scrollY) * innerBand
	botIn := smoothstep01(0, 60, max(0.0, maxScrollY-scrollY)) * innerBand
	rowCenterScreenY := (rowY + rowH*0.5) - scrollY
	overTop := max(0.0, topIn-rowCenterScreenY)
	overBot := max(0.0, rowCenterScreenY-(vpH-botIn))
	over := max(overTop, overBot)
	refSpan := max(rowH*2.0+innerBand, 140.0)
	t := over / refSpan
	if t <= 0 {
		return 1.0, 1.0
	}
	if t > 1 {
		t = 1
	}
	ease := t * t * (3.0 - 2.0*t)
	return float32(1.0 + (0.88-1.0)*ease), float32(1.0 + (0.35-1.0)*ease)
}

func appendPackedCard(
	dst []byte,
	cx, cy, halfW, halfH float32,
	rot, radius, alpha float32,
	flags uint32,
	hiSlot, loSlot float32,
	uvX, uvY float32,
	accentR, accentG, accentB float32,
	imgAspect float32,
	surfR, surfG, surfB float32,
	shadowStrength float32,
	texAlpha float32,
) []byte {
	off := len(dst)
	need := off + gpuCardInstStride
	if cap(dst) < need {
		next := make([]byte, need, max(need, cap(dst)*2))
		copy(next, dst)
		dst = next
	} else {
		dst = dst[:need]
	}
	binary.LittleEndian.PutUint32(dst[off+0:], math.Float32bits(cx))
	binary.LittleEndian.PutUint32(dst[off+4:], math.Float32bits(cy))
	binary.LittleEndian.PutUint32(dst[off+8:], math.Float32bits(halfW))
	binary.LittleEndian.PutUint32(dst[off+12:], math.Float32bits(halfH))
	binary.LittleEndian.PutUint32(dst[off+16:], math.Float32bits(rot))
	binary.LittleEndian.PutUint32(dst[off+20:], math.Float32bits(radius))
	binary.LittleEndian.PutUint32(dst[off+24:], math.Float32bits(alpha))
	binary.LittleEndian.PutUint32(dst[off+28:], math.Float32bits(float32(flags)))
	binary.LittleEndian.PutUint32(dst[off+32:], math.Float32bits(hiSlot))
	binary.LittleEndian.PutUint32(dst[off+36:], math.Float32bits(loSlot))
	binary.LittleEndian.PutUint32(dst[off+40:], math.Float32bits(uvX))
	binary.LittleEndian.PutUint32(dst[off+44:], math.Float32bits(uvY))
	binary.LittleEndian.PutUint32(dst[off+48:], math.Float32bits(accentR))
	binary.LittleEndian.PutUint32(dst[off+52:], math.Float32bits(accentG))
	binary.LittleEndian.PutUint32(dst[off+56:], math.Float32bits(accentB))
	binary.LittleEndian.PutUint32(dst[off+60:], math.Float32bits(imgAspect))
	binary.LittleEndian.PutUint32(dst[off+64:], math.Float32bits(surfR))
	binary.LittleEndian.PutUint32(dst[off+68:], math.Float32bits(surfG))
	binary.LittleEndian.PutUint32(dst[off+72:], math.Float32bits(surfB))
	binary.LittleEndian.PutUint32(dst[off+76:], math.Float32bits(shadowStrength))
	binary.LittleEndian.PutUint32(dst[off+80:], math.Float32bits(texAlpha))
	binary.LittleEndian.PutUint32(dst[off+84:], 0)
	binary.LittleEndian.PutUint32(dst[off+88:], 0)
	binary.LittleEndian.PutUint32(dst[off+92:], 0)
	return dst
}

func colorRGBFloat(c nsgocore.Color) (r, g, b float32) {
	u := uint32(c)
	return float32((u>>24)&0xff) / 255.0, float32((u>>16)&0xff) / 255.0, float32((u>>8)&0xff) / 255.0
}

type marqueeOverlayState struct {
	active bool
	x, y   float64
	w, h   float64
}

type gpuCanvasState struct {
	cam    *camera2D
	scene  *sceneEngine
	atlas  *canvasAtlas
	motion *scrollMotion

	dirtyFrames           int
	frameSeq              uint64
	dataRev               int
	lastPrefetchPage      int
	lastPrefetchCount     int
	lastPrefetchTailCount int
	pendingSettleFlush    bool
	lastMotionThrottled   bool
	lastSlowMotionFirst   int
	lastSlowMotionLast    int
	lastSlowMotionCount   int
	lastAtlasViewGen      uint64
	lastAtlasPaused       bool
	lastAtlasPathCount    int
	lastAtlasFirstPath    string
	lastAtlasLastPath     string
	scrollPlaceholderFn   func() bool
	onScrollMotion        func(throttled bool, visibleIndices []int)

	scrollEnergy    float64
	prevFrameCamX   float64
	prevFrameCamY   float64
	prevFrameZoom   float64
	hasPrevFrameCam bool
	lastScrollSpeed float64

	visCacheValid     bool
	visCacheCamX      float64
	visCacheCamY      float64
	visCacheZoom      float64
	visCacheVpW       float64
	visCacheVpH       float64
	visCacheEpoch     uint64
	visCacheZOrderRev uint64
	visCacheMode      string

	hudBandValid     bool
	hudBandMinX      float64
	hudBandMinY      float64
	hudBandMaxX      float64
	hudBandMaxY      float64
	hudBandZoom      float64
	hudBandEpoch     uint64
	hudBandDataRev   int
	hudBandSelRev    uint64
	hudBandMode      string
	hudBandShowNames bool
	hudLastFlingSync time.Time
	hudLastZoomSync  time.Time

	wheelZoomRowHActive bool
	wheelZoomRowHBase   float64
	wheelZoomRowHAccum  float64

	marquee              marqueeOverlayState
	marqueePointerX      float64
	marqueePointerY      float64
	onMarqueeScroll      func()
	freeformDragActive   bool
	freeformDragX        float64
	freeformDragY        float64
	onFreeformDragScroll func()
	valueDragActive      bool
	valueDragX           float64
	valueDragY           float64
	valueDragIDs         []string
	valueDragSkip        map[string]bool
	onValueDragScroll    func()
	pagesOverlayActive   func() bool
	hasLocalSel          bool
	lastLocalSel      []string
	hudCam            *nsgocore.Signal[canvasHUDCamera]
	hudItems          *nsgocore.Signal[[]hudOverlayItem]
	cursor            *nsgocore.Signal[nsgocore.Cursor]
	lastHUDCam        canvasHUDCamera
	lastHUDItems      []hudOverlayItem
	gpuReady          bool
	scrollbarDragging bool
	spaceHeld         bool
	spacePanned       bool
	finishSpacePan    func()
	lastMouseX        float64
	lastMouseY        float64
	lastRendered      int
	lastReadyTex      int
	lastLoadingTex    int
	lastBlankTex      int
	lastMissingPath   int
	lastSwitchAt      time.Time
	lastMonitorAt     time.Time
	lastAnomalyAt     time.Time

	visibleScratch      []int
	hudQueryScratch     []int
	lookAheadScratch    []int
	tileScratch         []tileHandle
	preloadPathsScratch []string
	activePathsScratch  []string
	decodeOrderScratch  []int
	decodePrioScratch   []int
	visMarks            []uint32
	visMarkGen          uint32
	decodeAllowMarks    []uint32
	decodeAllowGen      uint32
	packScratch         []byte
	hudScratch          []hudOverlayItem
	marqueeHitsScratch  []int
	marqueeNextScratch  []string
}

func newGPUCanvasState(cx *nsgocore.Scope) *gpuCanvasState {
	st := &gpuCanvasState{
		cam:                   newCamera2D(),
		scene:                 newSceneEngine(),
		atlas:                 newCanvasAtlas(),
		dirtyFrames:           2,
		lastPrefetchPage:      -1,
		lastPrefetchCount:     -1,
		lastPrefetchTailCount: -1,
		lastSlowMotionFirst:   -1,
		lastSlowMotionLast:    -1,
		hudCam:                nsgocore.NewSignal(cx, canvasHUDCamera{zoom: 1}),
		hudItems:              nsgocore.NewSignalFunc[[]hudOverlayItem](cx, nil, nil),
		cursor:                nsgocore.NewSignal(cx, nsgocore.CursorDefault),
	}
	st.motion = newScrollMotion(nil, func(uint64) {
		st.pendingSettleFlush = true
		st.lastMotionThrottled = false
		st.hudBandValid = false
		st.markDirty()
	})
	return st
}

func (s *gpuCanvasState) scrollPlaceholderEnabled() bool {
	return s != nil && (s.scrollPlaceholderFn == nil || s.scrollPlaceholderFn())
}

func (s *gpuCanvasState) bindMotionPostUI(postUI func(func()), scrollPlaceholder func() bool, onScrollMotion func(bool, []int)) {
	s.scrollPlaceholderFn = scrollPlaceholder
	s.onScrollMotion = onScrollMotion
	if s.motion == nil {
		s.motion = newScrollMotion(postUI, func(uint64) {
			s.pendingSettleFlush = true
			s.lastMotionThrottled = false
			s.hudBandValid = false
			s.markDirty()
		})
		return
	}
	if postUI != nil {
		s.motion.setPostUI(postUI)
	}
}

func (s *gpuCanvasState) notifyJump(armSettle bool) {
	if s == nil || s.motion == nil || !s.scrollPlaceholderEnabled() {
		return
	}
	if s.motion.NotifyJump(armSettle) {
		s.onEnteredThrottle()
	}
	if s.atlas != nil {
		s.atlas.PauseAndClearPending(s.motion.ViewGen())
		s.lastAtlasPaused = true
		s.lastAtlasViewGen = s.motion.ViewGen()
	}
	s.markDirty()
}

func (s *gpuCanvasState) setScrollbarScrubbing(active bool) {
	if s == nil || s.motion == nil {
		return
	}
	if active && !s.scrollPlaceholderEnabled() {
		return
	}
	entered, _ := s.motion.SetScrubbing(active)
	if entered || active {
		if entered {
			s.onEnteredThrottle()
		}
		if s.atlas != nil {
			s.atlas.PauseAndClearPending(s.motion.ViewGen())
			s.lastAtlasPaused = true
			s.lastAtlasViewGen = s.motion.ViewGen()
		}
	}
	s.markDirty()
}

func (s *gpuCanvasState) onEnteredThrottle() {
	if s.lastMotionThrottled {
		return
	}
	s.lastMotionThrottled = true
	s.hudBandValid = false
	if s.atlas != nil {
		s.atlas.PauseAndClearPending(s.motion.ViewGen())
		s.lastAtlasPaused = true
		s.lastAtlasViewGen = s.motion.ViewGen()
	}
	if s.onScrollMotion != nil {
		s.onScrollMotion(true, nil)
	}
}

func (s *gpuCanvasState) updateFreeformCursor(panning bool) {
	if s == nil || s.cursor == nil {
		return
	}
	cur := nsgocore.CursorDefault
	if s.scene != nil && s.scene.mode == ModeFreeform {
		if panning {
			cur = nsgocore.CursorGrabbing
		} else if s.spaceHeld {
			cur = nsgocore.CursorGrab
		}
	}
	if s.cursor.GetUntracked() != cur {
		s.cursor.Set(cur)
	}
}

func (s *gpuCanvasState) markDirty() {
	if s.dirtyFrames < 2 {
		s.dirtyFrames = 2
	}
}

func (s *gpuCanvasState) setValueDrag(x, y float64, ids []string) {
	if len(ids) == 0 {
		s.clearValueDrag()
		return
	}
	s.valueDragActive = true
	s.valueDragX = x
	s.valueDragY = y
	if !slices.Equal(s.valueDragIDs, ids) {
		s.valueDragIDs = slices.Clone(ids)
		s.valueDragSkip = make(map[string]bool, len(ids))
		for _, id := range ids {
			s.valueDragSkip[id] = true
		}
	}
}

func (s *gpuCanvasState) clearValueDrag() {
	s.valueDragActive = false
	s.valueDragIDs = nil
	s.valueDragSkip = nil
}

func (s *gpuCanvasState) stepAutoScroll(dt float64) bool {
	if s.cam == nil || dt <= 0 {
		return false
	}
	if s.pagesOverlayActive != nil && s.pagesOverlayActive() {
		return false
	}
	stepDt := dt
	if stepDt > 0.05 {
		stepDt = 0.05
	}
	var moved bool
	switch {
	case s.marquee.active:
		var vx float64
		if s.scene.mode == ModeFreeform {
			vx = edgeScrollVelocity(s.marqueePointerX, s.cam.vpW)
		}
		vy := edgeScrollVelocity(s.marqueePointerY, s.cam.vpH)
		moved = s.cam.PanByAutoScroll(vx*stepDt, vy*stepDt)
	case s.freeformDragActive:
		vx := edgeScrollVelocity(s.freeformDragX, s.cam.vpW)
		vy := edgeScrollVelocity(s.freeformDragY, s.cam.vpH)
		moved = s.cam.PanByAutoScroll(vx*stepDt, vy*stepDt)
	case s.valueDragActive && s.scene.mode != ModeFreeform:
		vy := edgeScrollVelocity(s.valueDragY, s.cam.vpH)
		moved = s.cam.PanByAutoScroll(0, vy*stepDt)
	}
	if moved {
		s.markDirty()
	}
	return moved
}

func (s *gpuCanvasState) syncInteractionAfterCameraStep() {
	switch {
	case s.marquee.active && s.onMarqueeScroll != nil:
		s.onMarqueeScroll()
	case s.freeformDragActive && s.onFreeformDragScroll != nil:
		s.onFreeformDragScroll()
	case s.valueDragActive && s.onValueDragScroll != nil:
		s.onValueDragScroll()
	}
}

func (s *gpuCanvasState) stepScrollEnergy(dt float64, animOn bool) bool {
	if s.cam == nil {
		return false
	}
	z := s.cam.safeZoom()
	if !animOn {
		s.scrollEnergy = 0
		s.lastScrollSpeed = 0
		s.prevFrameCamX = s.cam.x
		s.prevFrameCamY = s.cam.y
		s.prevFrameZoom = z
		s.hasPrevFrameCam = true
		return false
	}
	if !s.hasPrevFrameCam {
		s.prevFrameCamX = s.cam.x
		s.prevFrameCamY = s.cam.y
		s.prevFrameZoom = z
		s.hasPrevFrameCam = true
		s.lastScrollSpeed = 0
		return s.scrollEnergy > 0
	}
	stepDt := dt
	if stepDt < 1.0/120.0 {
		stepDt = 1.0 / 120.0
	} else if stepDt > 0.05 {
		stepDt = 0.05
	}
	dxPx := (s.cam.x - s.prevFrameCamX) * z
	dyPx := (s.cam.y - s.prevFrameCamY) * z
	zoomDelta := math.Abs(z-s.prevFrameZoom) / max(s.prevFrameZoom, 0.1) * min(s.cam.vpW, s.cam.vpH) * 0.35
	camDeltaPx := math.Hypot(dxPx, dyPx) + zoomDelta
	s.prevFrameCamX = s.cam.x
	s.prevFrameCamY = s.cam.y
	s.prevFrameZoom = z
	s.lastScrollSpeed = camDeltaPx / stepDt

	if camDeltaPx > 0.15 {
		s.scrollEnergy += (1.0 - s.scrollEnergy) * (1.0 - math.Exp(-24.0*stepDt))
		if s.scrollEnergy > 1.0 {
			s.scrollEnergy = 1.0
		}
	} else if s.scrollEnergy > 0 {
		s.scrollEnergy *= math.Exp(-7.5 * stepDt)
		if s.scrollEnergy < 0.002 {
			s.scrollEnergy = 0
		}
	}
	return s.scrollEnergy > 0
}

func (s *gpuCanvasState) ensureMarksCap(marks []uint32, n int) []uint32 {
	if cap(marks) < n {
		return make([]uint32, n)
	}
	return marks[:n]
}

func (s *gpuCanvasState) snapshot(event string) CanvasMonitorSnapshot {
	st := s.atlas.Stats()
	return CanvasMonitorSnapshot{
		Event:            event,
		Mode:             s.scene.mode,
		Scope:            s.scene.freeformScope,
		GPUReady:         s.gpuReady,
		TotalNodes:       len(s.scene.nodes),
		VisibleNodes:     len(s.visibleScratch),
		RenderedCards:    s.lastRendered,
		ReadyTexCards:    s.lastReadyTex,
		LoadingTexCards:  s.lastLoadingTex,
		BlankTexCards:    s.lastBlankTex,
		MissingPathCards: s.lastMissingPath,
		AtlasStopped:     st.stopped,
		AtlasGen:         st.gen,
		AtlasHiUsed:      st.hiUsed,
		AtlasHiCap:       st.hiCap,
		AtlasLoUsed:      st.loUsed,
		AtlasLoCap:       st.loCap,
		AtlasPending:     st.pending,
		AtlasInFlight:    st.inFlight,
		AtlasUploads:     st.uploads,
		AtlasFailed:      st.failed,
		AtlasUploadBytes: st.uploadBytes,
		AtlasDecoded:     st.decoded,
		AtlasDecodeFails: st.decodeFails,
		AtlasEvictions:   st.evictions,
		Zoom:             s.cam.safeZoom(),
		ViewportW:        int(math.Round(s.cam.vpW)),
		ViewportH:        int(math.Round(s.cam.vpH)),
	}
}

func (s *gpuCanvasState) emitMonitor(spec *Spec, event string) {
	if spec == nil || spec.OnCanvasMonitor == nil {
		return
	}
	spec.OnCanvasMonitor(s.snapshot(event))
}

func roundHUDCoord(v float64) float64 {
	return math.Round(v*4.0) * 0.25
}

func roundHUDAlpha(v float64) float32 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return float32(math.Round(v*50.0) * 0.02)
}

func equalHUDCamera(a, b canvasHUDCamera) bool {
	if a.mode != b.mode ||
		math.Abs(a.camX-b.camX) > 0.25 ||
		math.Abs(a.camY-b.camY) > 0.25 ||
		math.Abs(a.maxScroll-b.maxScroll) > 0.25 ||
		math.Abs(a.vpW-b.vpW) > 0.25 ||
		math.Abs(a.vpH-b.vpH) > 0.25 ||
		math.Abs(a.zoom-b.zoom) > 0.001 {
		return false
	}
	if a.mode == ModeFreeform || b.mode == ModeFreeform {
		return a.selectedCount == b.selectedCount
	}
	return true
}

func needsFileIconPlaceholder(imgPath, mediaKind string, hasThumb bool) bool {
	return imgPath == "" && !hasThumb && mediaKind != "" && mediaKind != "image"
}

func (s *gpuCanvasState) syncHUD(spec *Spec) {
	if s.hudCam == nil || s.hudItems == nil {
		return
	}
	z := s.cam.safeZoom()
	nextCam := canvasHUDCamera{
		mode:      s.scene.mode,
		camX:      roundHUDCoord(s.cam.x),
		camY:      roundHUDCoord(s.cam.y),
		maxScroll: roundHUDCoord(s.cam.MaxScrollY()),
		vpW:           roundHUDCoord(s.cam.vpW),
		vpH:           roundHUDCoord(s.cam.vpH),
		zoom:          z,
		selectedCount: len(s.scene.selectedSet),
	}
	if !equalHUDCamera(s.lastHUDCam, nextCam) {
		s.lastHUDCam = nextCam
		s.hudCam.Set(nextCam)
	}

	showNames := s.scene.mode != ModeFreeform && spec.ShowNames != nil && spec.ShowNames()
	animating := len(s.scene.animating) > 0
	vpMinX := s.cam.x
	vpMinY := s.cam.y
	vpMaxX := s.cam.x + s.cam.vpW/z
	vpMaxY := s.cam.y + s.cam.vpH/z

	metaChanged := !s.hudBandValid ||
		s.hudBandMode != s.scene.mode ||
		s.hudBandShowNames != showNames ||
		s.hudBandEpoch != s.scene.layoutEpoch ||
		s.hudBandDataRev != s.dataRev ||
		(showNames && s.hudBandSelRev != s.scene.selectionRev) ||
		math.Abs(s.hudBandZoom-z) > 0.001

	marginW := hudHysteresisMargin / z
	outOfBand := vpMinX < s.hudBandMinX+marginW ||
		vpMinY < s.hudBandMinY+marginW ||
		vpMaxX > s.hudBandMaxX-marginW ||
		vpMaxY > s.hudBandMaxY-marginW

	if !animating && !metaChanged && !outOfBand {
		return
	}
	zoomOnly := s.cam.zoomActive &&
		s.hudBandValid &&
		s.hudBandMode == s.scene.mode &&
		s.hudBandShowNames == showNames &&
		s.hudBandEpoch == s.scene.layoutEpoch &&
		s.hudBandDataRev == s.dataRev &&
		(!showNames || s.hudBandSelRev == s.scene.selectionRev)
	if zoomOnly {
		now := time.Now()
		if !s.hudLastZoomSync.IsZero() && now.Sub(s.hudLastZoomSync) < hudZoomThrottle {
			return
		}
		s.hudLastZoomSync = now
	} else if !s.cam.zoomActive {
		s.hudLastZoomSync = time.Time{}
	}
	if !animating && !metaChanged && s.lastScrollSpeed > 2400 {
		now := time.Now()
		if !s.hudLastFlingSync.IsZero() && now.Sub(s.hudLastFlingSync) < hudFlingThrottle {
			return
		}
		s.hudLastFlingSync = now
	}

	var srcIndices []int
	if z >= hudOverlayMinZoom && len(s.scene.nodes) > 0 {
		s.hudQueryScratch = s.scene.QueryVisibleSorted(s.cam, hudBandOverscan, s.hudQueryScratch)
		srcIndices = s.hudQueryScratch
	}
	bandPadW := hudBandOverscan / z
	s.hudBandValid = true
	s.hudBandMinX = vpMinX - bandPadW
	s.hudBandMinY = vpMinY - bandPadW
	s.hudBandMaxX = vpMaxX + bandPadW
	s.hudBandMaxY = vpMaxY + bandPadW
	s.hudBandZoom = z
	s.hudBandEpoch = s.scene.layoutEpoch
	s.hudBandDataRev = s.dataRev
	s.hudBandSelRev = s.scene.selectionRev
	s.hudBandMode = s.scene.mode
	s.hudBandShowNames = showNames

	items := s.hudScratch[:0]
	throttled := s.scrollPlaceholderEnabled() && s.motion != nil && s.motion.Throttled()
	if z >= hudOverlayMinZoom && len(srcIndices) > 0 {
		for _, idx := range srcIndices {
			if idx < 0 || idx >= len(s.scene.nodes) {
				continue
			}
			n := s.scene.nodes[idx]
			if n.alpha.pos <= 0.02 && n.alpha.target <= 0.02 {
				continue
			}
			showIcon := !throttled && needsFileIconPlaceholder(n.imgPath, n.mediaKind, n.hasThumbnail)
			needsOverlay := showIcon || n.variantCount > 0 || n.rating > 0 || showNames
			if !needsOverlay {
				continue
			}
			sw := n.w.pos * z
			sh := n.h.pos * z
			items = append(items, hudOverlayItem{
				id:           n.id,
				name:         n.name,
				ext:          n.ext,
				mediaKind:    n.mediaKind,
				imgPath:      n.imgPath,
				hasThumbnail: n.hasThumbnail,
				showIcon:     showIcon,
				rating:       n.rating,
				variantCount: n.variantCount,
				selected:     n.selected,
				showNames:    showNames,
				wx:           roundHUDCoord(n.x.pos * z),
				wy:           roundHUDCoord(n.y.pos * z),
				w:            roundHUDCoord(sw),
				h:            roundHUDCoord(sh),
				alpha:        roundHUDAlpha(n.alpha.pos),
			})
		}
	}
	s.hudScratch = items

	if len(items) == 0 && len(s.lastHUDItems) == 0 {
		return
	}
	if slices.Equal(s.lastHUDItems, items) {
		return
	}
	cp := make([]hudOverlayItem, len(items))
	copy(cp, items)
	s.lastHUDItems = cp
	s.hudItems.Set(cp)
}

func renderGPUCanvas(
	cx *nsgocore.Scope,
	spec *Spec,
	st *gpuCanvasState,
	activePagesID *nsgocore.Signal[string],
	pagesExpanded *nsgocore.Signal[bool],
	togglePagesOverlay func(string),
	closePagesOverlay func(),
	focusGallery func(),
	canvasHeaderH *nsgocore.Signal[float64],
	planMemo *nsgocore.Memo[planState],
	modeMemo *nsgocore.Memo[string],
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	cx.Cleanup(func() {
		st.gpuReady = false
		st.clearValueDrag()
		st.onValueDragScroll = nil
		st.pagesOverlayActive = nil
		st.visibleScratch = nil
		st.hudQueryScratch = nil
		st.lookAheadScratch = nil
		st.tileScratch = nil
		st.preloadPathsScratch = nil
		st.activePathsScratch = nil
		st.decodeOrderScratch = nil
		st.decodePrioScratch = nil
		st.packScratch = nil
		st.marqueeHitsScratch = nil
		st.marqueeNextScratch = nil
		st.atlas.ResetGPUState()
		st.emitMonitor(spec, "gpu_unmount")
	})

	var (
		quadVB     *gpu.Buffer
		gridUB     *gpu.Buffer
		cardUB     *gpu.Buffer
		instRing   *gpu.RingBuffer
		hiTex      *gpu.Texture
		loTex      *gpu.Texture
		gridBG     *gpu.BindGroup
		cardBG     *gpu.BindGroup
		gridPipe   *gpu.Pipeline
		cardPipe   *gpu.Pipeline
		hiGrid     int = atlasHiGrid
		hiTile     int = atlasHiTileBig
		loGrid     int = atlasLoGridBig
		loTile     int = atlasLoTile
		ready      bool
	)

	quadData := make([]byte, 12*4)
	quadPts := [12]float32{-1, -1, 1, -1, 1, 1, -1, -1, 1, 1, -1, 1}
	for i, v := range quadPts {
		binary.LittleEndian.PutUint32(quadData[i*4:], math.Float32bits(v))
	}

	writeGridUniforms := func(dev *gpu.Device, dpr float32) {
		if gridUB == nil {
			return
		}
		bgR, bgG, bgB := colorRGBFloat(colors.Background())
		dotCol := nsgocore.RGBA(0x888894, 0.34)
		if cx.Dark() {
			dotCol = nsgocore.RGBA(0xFFFFFF, 0.16)
		}
		dR, dG, dB := colorRGBFloat(dotCol)
		dA := float32(uint32(dotCol)&0xff) / 255.0
		vals := [16]float32{
			float32(st.cam.vpW), float32(st.cam.vpH), dpr, float32(st.cam.safeZoom()),
			float32(st.cam.x), float32(st.cam.y), 0, 0,
			bgR, bgG, bgB, 1,
			dR, dG, dB, dA,
		}
		var buf [64]byte
		for i, v := range vals {
			binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(v))
		}
		dev.WriteBuffer(gridUB, 0, buf[:])
	}

	writeCardUniforms := func(dev *gpu.Device, dpr float32, animStrength float64, isFreeform bool) {
		if cardUB == nil {
			return
		}
		leftIn, topIn, rightIn, botIn, innerBand := computeEdgeScrollInsets(st.cam, isFreeform)
		modeFlag := float32(0)
		if isFreeform {
			modeFlag = 1
		}
		vals := [16]float32{
			float32(st.cam.vpW), float32(st.cam.vpH), dpr, float32(animStrength),
			float32(hiGrid), float32(hiTile), float32(loGrid), float32(loTile),
			float32(leftIn), float32(topIn), float32(rightIn), float32(botIn),
			float32(edgeScrollMinScale), float32(edgeScrollMinAlpha), modeFlag, float32(innerBand),
		}
		var buf [64]byte
		for i, v := range vals {
			binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(v))
		}
		dev.WriteBuffer(cardUB, 0, buf[:])
	}

	appendCard := func(out []byte, count int, n *cardSceneNode, preResolved tileHandle, surfR, surfG, surfB, bgR, bgG, bgB, accR, accG, accB float32, z, dt float64, wantHi, allowDecode, animOn, privacyOn, domPlaceholderOn bool, cardPrio int) ([]byte, int, bool, uint8) {
		scale := n.dropScale.pos
		if scale <= 0 {
			scale = 1
		}
		w := n.w.pos * z * scale
		h := n.h.pos * z * scale
		if w <= 0.5 || h <= 0.5 {
			return out, count, false, 0
		}
		sx, sy := st.cam.WorldToScreen(n.x.pos, n.y.pos)
		cxPt := sx + n.w.pos*z*0.5
		cyPt := sy + n.h.pos*z*0.5
		if cxPt+w*0.5+gpuRenderOverscan < 0 || cyPt+h*0.5+gpuRenderOverscan < 0 || cxPt-w*0.5-gpuRenderOverscan > st.cam.vpW || cyPt-h*0.5-gpuRenderOverscan > st.cam.vpH {
			return out, count, false, 0
		}

		stepTexAlpha := func(ready bool) bool {
			if !ready {
				n.texAlpha = 0
				return false
			}
			if !animOn {
				n.texAlpha = 1
				return false
			}
			if n.texAlpha >= 0.995 {
				n.texAlpha = 1
				return false
			}
			stepDt := dt
			if stepDt < 1.0/120.0 {
				stepDt = 1.0 / 120.0
			} else if stepDt > 0.05 {
				stepDt = 0.05
			}
			n.texAlpha += (1.0 - n.texAlpha) * (1.0 - math.Exp(-14.0*stepDt))
			if n.texAlpha >= 0.995 {
				n.texAlpha = 1
				return false
			}
			return true
		}

		if n.collageCount >= 2 {
			total := n.collageCount
			anyFading := false
			anyReady := false
			anyLoading := false
			anyFailed := false
			for ci := total - 1; ci >= 0; ci-- {
				p := n.collagePaths[ci]
				var th tileHandle
				if allowDecode {
					th = st.atlas.TouchWithPriority(p, st.frameSeq, wantHi, cardPrio)
				} else {
					th = st.atlas.Peek(p, st.frameSeq)
				}
				if th.ready {
					anyReady = true
				} else if th.loading {
					anyLoading = true
				} else if th.failed {
					anyFailed = true
				}
				var fl uint32 = gpuFlagCollage
				if th.hasHi {
					fl |= gpuFlagHasHi
				}
				if th.hasLo {
					fl |= gpuFlagHasLo
				}
				if n.selected {
					fl |= gpuFlagSelected
				}
				if n.dropOver {
					fl |= gpuFlagDropOver
				}
				if n.hovered {
					fl |= gpuFlagHovered
				}
				if privacyOn {
					fl |= gpuFlagPrivacy
				}
				lift := n.hoverLift.pos
				var rotDeg, tx, ty, sc float64
				if total == 2 {
					if ci == 0 {
						rotDeg = -2 - 2*lift
						tx = -6 - 4*lift
						ty = 3 + 2*lift
						sc = 0.94 + 0.04*lift
					} else {
						rotDeg = 5 + 4*lift
						tx = 10 + 6*lift
						ty = -4 - 3*lift
						sc = 0.89 + 0.03*lift
					}
				} else {
					switch ci {
					case 0:
						rotDeg = 0
						tx = 0
						ty = 6 + 2*lift
						sc = 0.94 + 0.04*lift
					case 1:
						rotDeg = -7 - 4*lift
						tx = -13 - 7*lift
						ty = -2 - 2*lift
						sc = 0.87 + 0.03*lift
					default:
						rotDeg = 7 + 5*lift
						tx = 13 + 7*lift
						ty = -6 - 3*lift
						sc = 0.84 + 0.02*lift
					}
				}
				cw := max(28.0, n.w.pos*0.68) * z * scale * sc
				ch := max(28.0, n.h.pos*0.70) * z * scale * sc
				aspect := n.imgRatio
				if th.aspect > 0 {
					aspect = th.aspect
				}
				if ci == total-1 {
					anyFading = stepTexAlpha(anyReady)
				}
				ta := float32(n.texAlpha)
				collageShadow := float32(0.16)
				if st.scene.mode == ModeFreeform {
					collageShadow = 0.0
				}
				cSurfR, cSurfG, cSurfB := surfR, surfG, surfB
				if domPlaceholderOn && !privacyOn && n.hasDomColor && (!th.ready || n.texAlpha < 0.995) {
					cSurfR, cSurfG, cSurfB = blendRGB(n.domR, n.domG, n.domB, bgR, bgG, bgB, dominantPlaceholderAlpha)
				}
				out = appendPackedCard(
					out,
					float32(cxPt+tx*z), float32(cyPt+ty*z), float32(cw*0.5), float32(ch*0.5),
					float32(rotDeg*math.Pi/180.0), float32(min(7.0*z, min(cw, ch)*0.22)), float32(n.alpha.pos),
					fl,
					float32(th.hiSlot), float32(th.loSlot), max(th.uvX, 0.001), max(th.uvY, 0.001),
					accR, accG, accB, max(aspect, 0.01),
					cSurfR, cSurfG, cSurfB, collageShadow,
					ta,
				)
				count++
			}
			var ts uint8 = 3
			if anyReady {
				ts = 1
			} else if anyLoading {
				ts = 2
			} else if anyFailed {
				ts = 0
			}
			return out, count, anyFading, ts
		}

		th := preResolved
		fading := stepTexAlpha(th.ready)
		var fl uint32
		if th.hasHi {
			fl |= gpuFlagHasHi
		}
		if th.hasLo {
			fl |= gpuFlagHasLo
		}
		if n.selected {
			fl |= gpuFlagSelected
		}
		if n.dropOver {
			fl |= gpuFlagDropOver
		}
		if n.hovered {
			fl |= gpuFlagHovered
		}
		if privacyOn {
			fl |= gpuFlagPrivacy
		}
		aspect := n.imgRatio
		if th.aspect > 0 {
			aspect = th.aspect
		}
		shStr := float32(0.0)
		if n.dropOver {
			shStr = 0.26
		}
		rad := float32(min(8.0*z, min(w, h)*0.25))
		if rad < 2 {
			rad = 2
		}
		cardSurfR, cardSurfG, cardSurfB := surfR, surfG, surfB
		if domPlaceholderOn && !privacyOn && n.hasDomColor && (!th.ready || n.texAlpha < 0.995) {
			cardSurfR, cardSurfG, cardSurfB = blendRGB(n.domR, n.domG, n.domB, bgR, bgG, bgB, dominantPlaceholderAlpha)
		}
		out = appendPackedCard(
			out,
			float32(cxPt), float32(cyPt), float32(w*0.5), float32(h*0.5),
			0, rad, float32(n.alpha.pos),
			fl,
			float32(th.hiSlot), float32(th.loSlot), max(th.uvX, 0.001), max(th.uvY, 0.001),
			accR, accG, accB, max(aspect, 0.01),
			cardSurfR, cardSurfG, cardSurfB, shStr,
			float32(n.texAlpha),
		)
		count++
		var ts uint8
		if n.imgPath != "" {
			if th.ready {
				ts = 1
			} else if th.loading {
				ts = 2
			} else if !th.failed {
				ts = 3
			}
		}
		return out, count, fading, ts
	}

	gpuNode := gpu.View(cx, gpu.ViewProps{
		TestID: "gallery-gpu-surface",
		Style: nsgocore.Style{
			Position: nsgocore.Absolute,
			Top:      nsgocore.Pt(0),
			Left:     nsgocore.Pt(0),
			Right:    nsgocore.Pt(0),
			Bottom:   nsgocore.Pt(0),
			ZIndex:   0,
		},
		OnDeviceLost: func(gpu.DeviceLostEvent) {
			ready = false
			st.gpuReady = false
			st.atlas.ResetGPUState()
			st.emitMonitor(spec, "gpu_device_lost")
		},
		OnResize: func(_, _ int) {
			st.markDirty()
		},
		OnReady: func(dev *gpu.Device) {
			st.atlas.EnsureRunning()
			st.atlas.ResetGPUState()
			hiGrid, hiTile, loGrid, loTile = st.atlas.ConfigureForDevice(dev.Limits().MaxTextureDimension2D)

			var err error
			quadVB, err = dev.CreateBuffer(cx, gpu.BufferDesc{
				Label: "gallery-quad",
				Usage: gpu.UsageVertex,
				Data:  quadData,
			})
			if err != nil {
				return
			}
			gridUB, err = dev.CreateBuffer(cx, gpu.BufferDesc{
				Label: "gallery-grid-u",
				Usage: gpu.UsageUniform | gpu.UsageCopyDst,
				Data:  make([]byte, 64),
			})
			if err != nil {
				return
			}
			cardUB, err = dev.CreateBuffer(cx, gpu.BufferDesc{
				Label: "gallery-card-u",
				Usage: gpu.UsageUniform | gpu.UsageCopyDst,
				Data:  make([]byte, 64),
			})
			if err != nil {
				return
			}
			instRing, err = dev.CreateRingBuffer(cx, gpu.RingBufferDesc{
				Label:    "gallery-instances",
				SlotSize: gpuCardMaxPerBatch * gpuCardInstStride,
				Usage:    gpu.UsageVertex,
			})
			if err != nil {
				return
			}
			hiTex, err = dev.CreateTexture(cx, gpu.TextureDesc{
				Label:  "gallery-atlas-hi",
				Width:  uint32(hiGrid * hiTile),
				Height: uint32(hiGrid * hiTile),
				Format: gpu.FormatRGBA8Unorm,
				Usage:  gpu.TextureSampled | gpu.TextureCopyDst,
			})
			if err != nil {
				return
			}
			loTex, err = dev.CreateTexture(cx, gpu.TextureDesc{
				Label:  "gallery-atlas-lo",
				Width:  uint32(loGrid * loTile),
				Height: uint32(loGrid * loTile),
				Format: gpu.FormatRGBA8Unorm,
				Usage:  gpu.TextureSampled | gpu.TextureCopyDst,
			})
			if err != nil {
				return
			}
			samp, err := dev.CreateSampler(cx, gpu.SamplerDesc{
				Label:     "gallery-atlas-sampler",
				MinFilter: gpu.FilterLinear,
				MagFilter: gpu.FilterLinear,
				AddressU:  gpu.AddressClampToEdge,
				AddressV:  gpu.AddressClampToEdge,
			})
			if err != nil {
				return
			}

			gridBGL, err := dev.CreateBindGroupLayout(cx, []gpu.BindGroupLayoutEntry{
				{Binding: 0, Visibility: gpu.StageVertex | gpu.StageFragment, Type: gpu.BindingUniform},
			})
			if err != nil {
				return
			}
			gridBG, err = dev.CreateBindGroup(cx, gridBGL, []gpu.BindGroupEntry{
				{Binding: 0, Buffer: gridUB},
			})
			if err != nil {
				return
			}
			gridPipe, err = dev.CreatePipeline(cx, gpu.PipelineDesc{
				Label:    "gallery-grid-pipe",
				Vertex:   gpu.ShaderStage{Module: getCanvasGridShader(), EntryPoint: "vs_main"},
				Fragment: gpu.ShaderStage{Module: getCanvasGridShader(), EntryPoint: "fs_main"},
				Layouts:  []*gpu.BindGroupLayout{gridBGL},
				Targets: []gpu.ColorTargetState{{
					Format: dev.SurfaceFormat(),
				}},
			})
			if err != nil {
				return
			}

			cardBGL, err := dev.CreateBindGroupLayout(cx, []gpu.BindGroupLayoutEntry{
				{Binding: 0, Visibility: gpu.StageVertex | gpu.StageFragment, Type: gpu.BindingUniform},
				{Binding: 1, Visibility: gpu.StageFragment, Type: gpu.BindingTexture},
				{Binding: 2, Visibility: gpu.StageFragment, Type: gpu.BindingTexture},
				{Binding: 3, Visibility: gpu.StageFragment, Type: gpu.BindingSampler},
			})
			if err != nil {
				return
			}
			cardBG, err = dev.CreateBindGroup(cx, cardBGL, []gpu.BindGroupEntry{
				{Binding: 0, Buffer: cardUB},
				{Binding: 1, Texture: hiTex},
				{Binding: 2, Texture: loTex},
				{Binding: 3, Sampler: samp},
			})
			if err != nil {
				return
			}
			cardPipe, err = dev.CreatePipeline(cx, gpu.PipelineDesc{
				Label:    "gallery-card-pipe",
				Vertex:   gpu.ShaderStage{Module: getCanvasCardShader(), EntryPoint: "vs_main"},
				Fragment: gpu.ShaderStage{Module: getCanvasCardShader(), EntryPoint: "fs_main"},
				Layouts:  []*gpu.BindGroupLayout{cardBGL},
				VertexBuffers: []gpu.VertexBufferLayout{
					{
						Stride:   2 * 4,
						StepMode: gpu.VertexStepVertex,
						Attributes: []gpu.VertexAttribute{
							{Location: 0, Offset: 0, Format: gpu.VertexFloat32x2},
						},
					},
					{
						Stride:   gpuCardInstStride,
						StepMode: gpu.VertexStepInstance,
						Attributes: []gpu.VertexAttribute{
							{Location: 1, Offset: 0, Format: gpu.VertexFloat32x4},
							{Location: 2, Offset: 4 * 4, Format: gpu.VertexFloat32x4},
							{Location: 3, Offset: 8 * 4, Format: gpu.VertexFloat32x4},
							{Location: 4, Offset: 12 * 4, Format: gpu.VertexFloat32x4},
							{Location: 5, Offset: 16 * 4, Format: gpu.VertexFloat32x4},
							{Location: 6, Offset: 20 * 4, Format: gpu.VertexFloat32x4},
						},
					},
				},
				Targets: []gpu.ColorTargetState{{
					Format: dev.SurfaceFormat(),
					Blend:  gpu.BlendAlpha(),
				}},
			})
			if err != nil {
				return
			}
			ready = true
			st.gpuReady = true
			st.lastSwitchAt = time.Now()
			st.markDirty()
			st.emitMonitor(spec, "gpu_ready")
		},
		OnFrame: func(frame *gpu.Frame) {
			if !ready || (spec.Paused != nil && spec.Paused()) {
				return
			}
			dev := frame.Device()
			uploaded, moreUploads := st.atlas.FlushUploads(dev, hiTex, loTex, atlasMaxUploadsPerFrame)
			if uploaded > 0 || moreUploads {
				st.markDirty()
			}
			dt := frame.Delta().Seconds()
			animOn := animationsEnabled(cx, spec)
			privacyOn := spec.PrivacyMode != nil && spec.PrivacyMode()
			st.cam.smoothEnabled = animOn
			autoScrolled := st.stepAutoScroll(dt)
			camMoving := st.cam.step(dt)
			if autoScrolled || camMoving {
				st.syncInteractionAfterCameraStep()
			}
			sceneMoving := st.scene.Step(dt)
			prevCamX, prevCamY, prevZoom := st.prevFrameCamX, st.prevFrameCamY, st.prevFrameZoom
			hadPrevCam := st.hasPrevFrameCam
			scrollAnimating := st.stepScrollEnergy(dt, animOn)
			settleFlush := st.pendingSettleFlush
			if !autoScrolled && !camMoving && !sceneMoving && !scrollAnimating && !settleFlush && uploaded == 0 && st.dirtyFrames <= 0 {
				return
			}
			if st.dirtyFrames > 0 {
				st.dirtyFrames--
			}
			st.frameSeq += 2

			z := st.cam.safeZoom()
			camDeltaPx := 0.0
			if hadPrevCam {
				dxPx := (st.cam.x - prevCamX) * z
				dyPx := (st.cam.y - prevCamY) * z
				zoomDelta := math.Abs(z-prevZoom) / max(prevZoom, 0.1) * min(st.cam.vpW, st.cam.vpH) * 0.35
				camDeltaPx = math.Hypot(dxPx, dyPx) + zoomDelta
			}
			scrollPlaceholderOn := !spec.SyncMode && st.scrollPlaceholderEnabled()
			domPlaceholderOn := scrollPlaceholderOn && (spec.ScrollPlaceholderStyle == nil || spec.ScrollPlaceholderStyle() != ScrollPlaceholderSkeleton)
			if st.motion != nil {
				if scrollPlaceholderOn {
					if entered := st.motion.Observe(camDeltaPx, dt, st.cam.vpH, time.Now()); entered {
						st.onEnteredThrottle()
					}
				} else if st.motion.ForceSettle() || st.lastMotionThrottled {
					st.lastMotionThrottled = false
					settleFlush = true
					st.hudBandValid = false
				}
			}
			throttled := scrollPlaceholderOn && st.motion != nil && st.motion.Throttled()
			if settleFlush {
				st.pendingSettleFlush = false
			}

			physW, _ := frame.Size()
			dpr := float32(1.0)
			if st.cam.vpW > 0 && physW > 0 {
				dpr = float32(float64(physW) / st.cam.vpW)
			}

			bgCol := colors.Background()
			bgR, bgG, bgB := colorRGBFloat(bgCol)
			surfR, surfG, surfB := colorRGBFloat(colors.Surface())
			accR, accG, accB := colorRGBFloat(colors.Accent())
			isFreeform := st.scene.mode == ModeFreeform

			writeCardUniforms(dev, dpr, st.scrollEnergy, isFreeform)
			if isFreeform {
				writeGridUniforms(dev, dpr)
			}

			canReuseVis := st.visCacheValid &&
				len(st.scene.animating) == 0 &&
				st.visCacheMode == st.scene.mode &&
				st.visCacheEpoch == st.scene.layoutEpoch &&
				st.visCacheZOrderRev == st.scene.zOrderRev &&
				st.visCacheCamX == st.cam.x &&
				st.visCacheCamY == st.cam.y &&
				st.visCacheZoom == z &&
				st.visCacheVpW == st.cam.vpW &&
				st.visCacheVpH == st.cam.vpH
			if !canReuseVis {
				st.visibleScratch = st.scene.QueryVisibleSorted(st.cam, gpuRenderOverscan, st.visibleScratch)
				st.visCacheValid = true
				st.visCacheMode = st.scene.mode
				st.visCacheEpoch = st.scene.layoutEpoch
				st.visCacheZOrderRev = st.scene.zOrderRev
				st.visCacheCamX = st.cam.x
				st.visCacheCamY = st.cam.y
				st.visCacheZoom = z
				st.visCacheVpW = st.cam.vpW
				st.visCacheVpH = st.cam.vpH
			}
			centerWX := st.cam.x + st.cam.vpW/(2*z)
			centerWY := st.cam.y + st.cam.vpH/(2*z)
			collage := spec.VariantStyle != nil && spec.VariantStyle() == VariantStyleCollage
			st.scene.SyncVisibleMetadata(st.visibleScratch, st.dataRev, gpuMaxHydrateBudget, centerWX, centerWY, throttled, spec.ImagePathAt, spec.CachedImagePathAt, spec.DominantColorAt, spec.ItemAt, collage, spec.VariantPagesAt)
			if !throttled {
				st.maybePrefetchVisible(spec, isFreeform)
			}
			allowHi := len(st.visibleScratch) <= gpuMaxHiResVisible && (!isFreeform || freeformBaseHeight*z*float64(dpr) >= 84.0)
			decodeBudget := st.atlas.LoCapacity()
			allowAllDecode := len(st.visibleScratch) <= decodeBudget
			var allowDecodeFn func(int) bool
			var prioOf func(int) int
			decodeOrder := st.visibleScratch
			if !throttled && len(st.visibleScratch) > 0 {
				ordered := st.scene.selectClosestIndices(st.visibleScratch, len(st.visibleScratch), centerWX, centerWY)
				st.decodeOrderScratch = append(st.decodeOrderScratch[:0], ordered...)
				decodeOrder = st.decodeOrderScratch
				if len(st.decodePrioScratch) < len(st.scene.nodes) {
					st.decodePrioScratch = make([]int, len(st.scene.nodes))
				}
				for rank, idx := range decodeOrder {
					if idx >= 0 && idx < len(st.decodePrioScratch) {
						st.decodePrioScratch[idx] = rank
					}
				}
				prioOf = func(idx int) int {
					if idx >= 0 && idx < len(st.decodePrioScratch) {
						return st.decodePrioScratch[idx]
					}
					return len(decodeOrder)
				}
				if !allowAllDecode {
					st.decodeAllowMarks = st.ensureMarksCap(st.decodeAllowMarks, len(st.scene.nodes))
					st.decodeAllowGen++
					if st.decodeAllowGen == 0 {
						clear(st.decodeAllowMarks)
						st.decodeAllowGen = 1
					}
					gen := st.decodeAllowGen
					for _, idx := range decodeOrder[:decodeBudget] {
						if idx >= 0 && idx < len(st.decodeAllowMarks) {
							st.decodeAllowMarks[idx] = gen
						}
					}
					allowDecodeFn = func(idx int) bool {
						return idx >= 0 && idx < len(st.decodeAllowMarks) && st.decodeAllowMarks[idx] == gen
					}
				}
			} else if throttled {
				allowDecodeFn = func(int) bool { return false }
			}

			preloadPaths := st.preloadPathsScratch[:0]
			if !throttled && len(st.visibleScratch) < decodeBudget {
				st.visMarks = st.ensureMarksCap(st.visMarks, len(st.scene.nodes))
				st.visMarkGen++
				if st.visMarkGen == 0 {
					clear(st.visMarks)
					st.visMarkGen = 1
				}
				vGen := st.visMarkGen
				for _, idx := range st.visibleScratch {
					if idx >= 0 && idx < len(st.visMarks) {
						st.visMarks[idx] = vGen
					}
				}
				limit := min(64, decodeBudget-len(st.visibleScratch))
				if camMoving {
					if laMinX, laMinY, laMaxX, laMaxY, ok := st.cam.LookAheadWorldRect(gpuPreloadOverscan); ok {
						st.lookAheadScratch = st.scene.QueryWorldRect(float32(laMinX), float32(laMinY), float32(laMaxX), float32(laMaxY), st.lookAheadScratch[:0])
						for _, idx := range st.lookAheadScratch {
							if len(preloadPaths) >= limit {
								break
							}
							if idx < 0 || idx >= len(st.scene.nodes) || st.visMarks[idx] == vGen {
								continue
							}
							st.visMarks[idx] = vGen
							n := st.scene.nodes[idx]
							if n.imgPath == "" && spec.ImagePathAt != nil {
								n.imgPath = spec.ImagePathAt(n.index)
							}
							if n.imgPath != "" {
								preloadPaths = append(preloadPaths, n.imgPath)
							}
						}
					}
				}
				if len(preloadPaths) < limit {
					pMinX, pMinY, pMaxX, pMaxY := st.cam.VisibleWorldRect(gpuPreloadOverscan)
					st.lookAheadScratch = st.scene.QueryWorldRect(float32(pMinX), float32(pMinY), float32(pMaxX), float32(pMaxY), st.lookAheadScratch[:0])
					for _, idx := range st.lookAheadScratch {
						if len(preloadPaths) >= limit {
							break
						}
						if idx < 0 || idx >= len(st.scene.nodes) || st.visMarks[idx] == vGen {
							continue
						}
						st.visMarks[idx] = vGen
						n := st.scene.nodes[idx]
						if n.imgPath == "" && spec.ImagePathAt != nil {
							n.imgPath = spec.ImagePathAt(n.index)
						}
						if n.imgPath != "" {
							preloadPaths = append(preloadPaths, n.imgPath)
						}
					}
				}
				st.preloadPathsScratch = preloadPaths
			}

			if throttled {
				if !st.lastAtlasPaused || st.lastAtlasViewGen != st.motion.ViewGen() {
					st.atlas.PauseAndClearPending(st.motion.ViewGen())
					st.lastAtlasPaused = true
					st.lastAtlasViewGen = st.motion.ViewGen()
				}
			} else {
				activePaths := st.activePathsScratch[:0]
				for _, idx := range st.visibleScratch {
					if idx < 0 || idx >= len(st.scene.nodes) {
						continue
					}
					n := st.scene.nodes[idx]
					if n.collageCount >= 2 {
						for ci := range n.collageCount {
							if n.collagePaths[ci] != "" {
								activePaths = append(activePaths, n.collagePaths[ci])
							}
						}
					} else if n.imgPath != "" {
						activePaths = append(activePaths, n.imgPath)
					}
				}
				activePaths = append(activePaths, preloadPaths...)
				st.activePathsScratch = activePaths
				firstP, lastP := "", ""
				if len(activePaths) > 0 {
					firstP = activePaths[0]
					lastP = activePaths[len(activePaths)-1]
				}
				vg := st.motion.ViewGen()
				if settleFlush || st.lastAtlasPaused || st.lastAtlasViewGen != vg || st.lastAtlasPathCount != len(activePaths) || st.lastAtlasFirstPath != firstP || st.lastAtlasLastPath != lastP {
					st.atlas.SetViewportState(false, vg, activePaths)
					st.lastAtlasPaused = false
					st.lastAtlasViewGen = vg
					st.lastAtlasPathCount = len(activePaths)
					st.lastAtlasFirstPath = firstP
					st.lastAtlasLastPath = lastP
				}
			}

			st.tileScratch = st.atlas.ResolveFramePrioritized(st.frameSeq, allowHi, st.scene.nodes, st.visibleScratch, allowDecodeFn, prioOf, st.tileScratch)

			packBuf := st.packScratch[:0]
			cardCount := 0
			texFading := false
			var readyTex, loadingTex, blankTex, missingPath int
			for i, idx := range st.visibleScratch {
				if idx < 0 || idx >= len(st.scene.nodes) {
					continue
				}
				n := st.scene.nodes[idx]
				if n.imgPath == "" && n.hasThumbnail {
					missingPath++
				}
				allowDec := !throttled && (allowAllDecode || allowDecodeFn(idx))
				cardPrio := i
				if prioOf != nil {
					cardPrio = prioOf(idx)
				}
				var fading bool
				var ts uint8
				packBuf, cardCount, fading, ts = appendCard(packBuf, cardCount, n, st.tileScratch[i], surfR, surfG, surfB, bgR, bgG, bgB, accR, accG, accB, z, dt, allowHi, allowDec, animOn, privacyOn, domPlaceholderOn, cardPrio)
				switch ts {
				case 1:
					readyTex++
				case 2:
					loadingTex++
				case 3:
					blankTex++
				}
				if fading {
					texFading = true
				}
			}
			for _, n := range st.scene.exiting {
				var th tileHandle
				if n.imgPath != "" {
					th = st.atlas.Peek(n.imgPath, st.frameSeq)
				}
				packBuf, cardCount, _, _ = appendCard(packBuf, cardCount, n, th, surfR, surfG, surfB, bgR, bgG, bgB, accR, accG, accB, z, dt, false, false, animOn, privacyOn, domPlaceholderOn, 0)
			}
			st.lastRendered = cardCount
			st.lastReadyTex = readyTex
			st.lastLoadingTex = loadingTex
			st.lastBlankTex = blankTex
			st.lastMissingPath = missingPath

			if !throttled && len(preloadPaths) > 0 {
				st.atlas.TouchPreloadBatch(st.frameSeq-1, allowHi, preloadPaths)
			}
			if !throttled && spec.OnScrollMotion != nil {
				firstVis, lastVis := -1, -1
				if len(decodeOrder) > 0 {
					firstVis = decodeOrder[0]
					lastVis = decodeOrder[len(decodeOrder)-1]
				}
				if settleFlush || st.lastSlowMotionFirst != firstVis || st.lastSlowMotionLast != lastVis || st.lastSlowMotionCount != len(decodeOrder) {
					st.lastSlowMotionFirst = firstVis
					st.lastSlowMotionLast = lastVis
					st.lastSlowMotionCount = len(decodeOrder)
					spec.OnScrollMotion(false, decodeOrder)
				}
			}

			if texFading {
				st.markDirty()
			}
			if st.marquee.active && (st.marquee.w >= 2 || st.marquee.h >= 2) {
				packBuf = appendPackedCard(
					packBuf,
					float32(st.marquee.x+st.marquee.w*0.5), float32(st.marquee.y+st.marquee.h*0.5),
					float32(st.marquee.w*0.5), float32(st.marquee.h*0.5),
					0, 0, 1,
					gpuFlagMarquee,
					0, 0, 0, 0,
					accR, accG, accB, 0,
					0, 0, 0, 0,
					0,
				)
				cardCount++
			}
			st.packScratch = packBuf

			pass := frame.BeginRenderPass(gpu.RenderPassDesc{})
			pass.ClearColor(bgCol)
			if isFreeform {
				pass.SetPipeline(gridPipe)
				pass.SetBindGroup(0, gridBG)
				pass.Draw(3, 0)
			}
			if cardCount > 0 {
				pass.SetPipeline(cardPipe)
				pass.SetBindGroup(0, cardBG)
				pass.SetVertexBuffer(0, quadVB, 0)
				for start := 0; start < cardCount; start += gpuCardMaxPerBatch {
					end := min(start+gpuCardMaxPerBatch, cardCount)
					byteStart := start * gpuCardInstStride
					byteEnd := end * gpuCardInstStride
					slice, _, err := instRing.Write(packBuf[byteStart:byteEnd])
					if err != nil {
						break
					}
					pass.SetVertexBuffer(1, slice.Buffer, slice.Offset)
					pass.DrawInstanced(6, uint32(end-start), 0, 0)
				}
			}
			pass.End()
			frame.Submit()
			st.syncHUD(spec)
			if spec.OnCanvasMonitor != nil {
				now := time.Now()
				atlasSt := st.atlas.Stats()
				if st.gpuReady && len(st.visibleScratch) > 0 && (atlasSt.stopped || ((blankTex > 0 || missingPath > 0) && now.Sub(st.lastSwitchAt) >= 2*time.Second)) {
					if now.Sub(st.lastAnomalyAt) >= 5*time.Second {
						st.lastAnomalyAt = now
						st.emitMonitor(spec, "blank_anomaly")
					}
				}
				if now.Sub(st.lastMonitorAt) >= 3*time.Second {
					st.lastMonitorAt = now
					st.emitMonitor(spec, "frame_sample")
				}
			}
		},
	})

	inputLayer := renderGestureLayer(cx, spec, st, activePagesID, closePagesOverlay, focusGallery, modeMemo)
	hudLayer := renderHUDOverlay(cx, spec, st, activePagesID, pagesExpanded, togglePagesOverlay, focusGallery, canvasHeaderH, planMemo, modeMemo)

	motionOn := func() bool {
		return animationsEnabled(cx, spec)
	}
	canDropTarget := func(targetID string, draggedIDs []string) bool {
		if targetID == "" {
			return false
		}
		if activePagesID != nil && activePagesID.Get() != "" {
			return false
		}
		if spec.CanDropOnItem != nil && !spec.CanDropOnItem() {
			return false
		}
		if spec.CanDropTarget != nil && !spec.CanDropTarget(targetID, draggedIDs) {
			return false
		}
		return true
	}
	st.pagesOverlayActive = func() bool {
		return activePagesID != nil && activePagesID.Get() != ""
	}
	resolveValueDropTarget := func(px, py float64, draggedIDs []string, skip map[string]bool, fallbackDropID bool) string {
		if len(draggedIDs) == 0 || (activePagesID != nil && activePagesID.Get() != "") {
			return ""
		}
		if skip == nil {
			skip = make(map[string]bool, len(draggedIDs))
			for _, id := range draggedIDs {
				skip[id] = true
			}
		}
		if hit := st.scene.HitTestExcluding(px, py, st.cam, skip); hit != nil && canDropTarget(hit.id, draggedIDs) {
			return hit.id
		}
		if fallbackDropID && px == 0 && py == 0 && st.scene.dropID != "" && canDropTarget(st.scene.dropID, draggedIDs) {
			return st.scene.dropID
		}
		return ""
	}
	st.onValueDragScroll = func() {
		if !st.valueDragActive || len(st.valueDragIDs) == 0 {
			return
		}
		targetID := resolveValueDropTarget(st.valueDragX, st.valueDragY, st.valueDragIDs, st.valueDragSkip, false)
		if st.scene.SetDropTarget(targetID, motionOn()) {
			st.markDirty()
		}
	}
	handleValueHover := func(ev nsgocore.ValueDropEvent) {
		ids := appui.DecodeItemDragEvent(ev)
		px, py := float64(ev.Position.X), float64(ev.Position.Y)
		st.setValueDrag(px, py, ids)
		targetID := resolveValueDropTarget(px, py, ids, st.valueDragSkip, false)
		if st.scene.SetDropTarget(targetID, motionOn()) {
			st.markDirty()
		}
	}
	handleValueLeave := func(nsgocore.ValueDropEvent) {
		st.clearValueDrag()
		if st.scene.SetDropTarget("", motionOn()) {
			st.markDirty()
		}
	}
	handleValueDrop := func(ev nsgocore.ValueDropEvent) {
		ids := appui.DecodeItemDragEvent(ev)
		px, py := float64(ev.Position.X), float64(ev.Position.Y)
		var skip map[string]bool
		if slices.Equal(st.valueDragIDs, ids) {
			skip = st.valueDragSkip
		}
		targetID := resolveValueDropTarget(px, py, ids, skip, true)
		st.clearValueDrag()
		st.scene.SetDropTarget("", motionOn())
		st.markDirty()
		if targetID != "" && spec.OnDropItems != nil {
			spec.OnDropItems(targetID, ids)
		}
	}

	// On Linux, nsgo turns Ctrl+wheel into 2^(-delta/20) pseudo-pinch events whenever OnPinch is set; omitting OnPinch without touch gestures delivers full wheel notch deltas to OnWheel.
	var pinchHandler func(nsgocore.GestureEvent)
	if runtime.GOOS != "linux" || (spec.EnableTouch != nil && spec.EnableTouch()) {
		pinchHandler = func(ev nsgocore.GestureEvent) {
			handleCanvasPinch(spec, st, activePagesID, ev)
		}
	}

	return nsgocore.View{
		TestID: "gallery-gpu-stage",
		Style: nsgocore.Style{
			FlexGrow: 1,
			MinWidth: nsgocore.Pt(0),
			Overflow: nsgocore.Hidden,
		},
		OnLayout: func(b nsgocore.Bounds) {
			w, h := float64(b.Size.Width), float64(b.Size.Height)
			if w > 0 && h > 0 {
				st.cam.setViewport(w, h)
				st.cam.ClampVerticalBounds()
				st.markDirty()
			}
		},
		OnWheel: func(ev nsgocore.WheelEvent) bool {
			handleCanvasWheel(spec, st, activePagesID, ev)
			return true
		},
		OnPinch: pinchHandler,
		Desktop: nsgocore.DesktopViewProps{
			DropValueTypes:   []string{appui.DragTypeItems},
			DropValueActions: nsgocore.DragActionMove | nsgocore.DragActionCopy | nsgocore.DragActionLink,
			OnValueDragEnter: handleValueHover,
			OnValueDragMove:  handleValueHover,
			OnValueDragLeave: handleValueLeave,
			OnValueDrop:      handleValueDrop,
		},
		OnFileDragEnter: func() {
			hit := st.scene.HitTestScreen(st.lastMouseX, st.lastMouseY, st.cam)
			if hit != nil && canDropTarget(hit.id, nil) {
				if st.scene.SetDropTarget(hit.id, motionOn()) {
					st.markDirty()
				}
			}
		},
		OnFileDragLeave: func() {
			if st.scene.SetDropTarget("", motionOn()) {
				st.markDirty()
			}
		},
		OnFileDrop: func(uris []string) {
			target := st.scene.dropID
			if target == "" {
				if hit := st.scene.HitTestScreen(st.lastMouseX, st.lastMouseY, st.cam); hit != nil {
					target = hit.id
				}
			}
			st.scene.SetDropTarget("", motionOn())
			st.markDirty()
			if target != "" && canDropTarget(target, nil) && spec.OnDropOnItem != nil {
				spec.OnDropOnItem(target, uris)
			} else if spec.OnDropOnBackground != nil {
				spec.OnDropOnBackground(uris)
			}
		},
		Children: []nsgocore.Node{
			gpuNode,
			inputLayer,
			hudLayer,
		},
	}
}

func (st *gpuCanvasState) maybePrefetchVisible(spec *Spec, isFreeform bool) {
	if spec == nil || spec.OnPrefetchRange == nil || isFreeform || len(st.visibleScratch) == 0 || len(st.visibleScratch) > gpuMaxHydrateBudget {
		return
	}
	nodeCount := len(st.scene.nodes)
	if nodeCount != st.lastPrefetchCount {
		st.lastPrefetchCount = nodeCount
		st.lastPrefetchPage = -1
	}
	maxIdx := 0
	for _, idx := range st.visibleScratch {
		if idx > maxIdx {
			maxIdx = idx
		}
	}
	if endIdx := itemsPrefetchEnd(nodeCount, maxIdx); endIdx >= 0 {
		pg := endIdx / 96
		nearEnd := nodeCount > 0 && endIdx >= nodeCount-1 && st.lastPrefetchTailCount != nodeCount
		if pg != st.lastPrefetchPage || nearEnd {
			st.lastPrefetchPage = pg
			if nearEnd {
				st.lastPrefetchTailCount = nodeCount
			}
			spec.OnPrefetchRange(endIdx)
		}
	}
}
