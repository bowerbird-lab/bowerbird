package nsapp

import (
	"encoding/binary"
	"hash/fnv"
	"math"
	"sync"

	"github.com/nsgo-dev/nsgo/gpu"
)

const (
	gpuCanvasEdgeVertFloats = 16
	gpuCanvasEdgeVertStride = gpuCanvasEdgeVertFloats * 4
	canvasEdgeSegments      = 28

	canvasEdgeKindRibbon = 0.0
	canvasEdgeKindArrow  = 1.0
	canvasEdgeKindDot    = 2.0

	canvasEdgeFlowDefault  = 0.0
	canvasEdgeFlowItems    = 1.0
	canvasEdgeFlowSelected = 2.0
)

const canvasFluidEdgeWGSL = `
struct EdgeUniforms {
	res_dpr_time: vec4<f32>,
	accent_dark: vec4<f32>,
}

@group(0) @binding(0) var<uniform> u: EdgeUniforms;

struct EdgeVertexIn {
	@location(0) pos_uv: vec4<f32>,
	@location(1) geom: vec4<f32>,
	@location(2) baseColor: vec4<f32>,
	@location(3) hiColor: vec4<f32>,
}

struct EdgeVertexOut {
	@builtin(position) clipPos: vec4<f32>,
	@location(0) uv: vec2<f32>,
	@location(1) geom: vec4<f32>,
	@location(2) baseColor: vec4<f32>,
	@location(3) hiColor: vec4<f32>,
}

@vertex
fn vs_main(in: EdgeVertexIn) -> EdgeVertexOut {
	let clip = vec2<f32>(
		in.pos_uv.x / max(u.res_dpr_time.x, 1.0) * 2.0 - 1.0,
		1.0 - in.pos_uv.y / max(u.res_dpr_time.y, 1.0) * 2.0,
	);
	var out: EdgeVertexOut;
	out.clipPos = vec4<f32>(clip, 0.0, 1.0);
	out.uv = in.pos_uv.zw;
	out.geom = in.geom;
	out.baseColor = in.baseColor;
	out.hiColor = in.hiColor;
	return out;
}

fn computeEdgeFluidStream(uCoord: f32, t: f32, phase: f32, isSelected: bool) -> f32 {
	let speed = select(0.58, 0.84, isSelected);
	let p1 = fract(uCoord - t * speed + phase);
	let c1 = smoothstep(0.0, 0.16, p1) * (1.0 - smoothstep(0.16, 0.50, p1));
	let p2 = fract(uCoord - t * speed + phase + 0.50);
	let c2 = smoothstep(0.0, 0.13, p2) * (1.0 - smoothstep(0.13, 0.42, p2)) * 0.82;
	let ripple = 0.5 + 0.5 * sin((uCoord * 4.5 - t * (speed * 4.6) + phase) * 6.2831853);
	let m = max(c1, c2);
	let shaped = m * sqrt(max(m, 0.0001));
	return clamp(shaped + ripple * select(0.14, 0.22, isSelected), 0.0, 1.0);
}

@fragment
fn fs_main(in: EdgeVertexOut) -> @location(0) vec4<f32> {
	let dpr = max(u.res_dpr_time.z, 1.0);
	let aa = 0.75 / dpr;
	let t = u.res_dpr_time.w;
	let halfW = in.geom.x;
	let kind = in.geom.y;
	let flowMode = in.geom.z;
	let phase = in.geom.w;
	let isFlow = flowMode > 0.5;
	let isSelected = flowMode > 1.5;

	if (kind > 1.5) {
		let dist = length(in.uv);
		let outerR = halfW;
		let innerR = max(outerR - 1.8, outerR * 0.55);
		let outerMask = 1.0 - smoothstep(outerR - aa, outerR + aa, dist);
		let innerMask = 1.0 - smoothstep(innerR - aa, innerR + aa, dist);
		let ringCol = select(vec3<f32>(1.0, 1.0, 1.0), vec3<f32>(0.09, 0.09, 0.11), u.accent_dark.w > 0.5);
		let dotCol = mix(ringCol, in.baseColor.rgb, innerMask);
		var haloA = 0.0;
		if (isSelected) {
			let outDist = max(dist - outerR, 0.0);
			let pulse = 0.72 + 0.28 * sin(t * 5.2 + phase * 6.2831853);
			haloA = exp(-outDist * 0.40) * 0.50 * pulse;
		}
		let outRGB = mix(in.hiColor.rgb, dotCol, outerMask);
		let outA = max(outerMask, haloA);
		if (outA <= 0.002) {
			discard;
		}
		return vec4<f32>(outRGB, outA);
	}

	if (kind > 0.5) {
		let along = in.uv.x;
		let perp = abs(in.uv.y);
		let arrowLen = max(halfW, 4.0);
		let aaNorm = aa / arrowLen;
		let wing = along * 0.46;
		let backCurve = 1.0 - 0.22 * (1.0 - clamp(perp / 0.46, 0.0, 1.0));
		let dSide = (perp - wing) * 0.908;
		let dTip = -along;
		let dBack = along - backCurve;
		let d = max(dSide, max(dTip, dBack));
		let coreMask = 1.0 - smoothstep(-aaNorm, aaNorm, d);
		var col = in.baseColor.rgb;
		var stream = 0.0;
		if (isFlow) {
			stream = computeEdgeFluidStream(0.98, t, phase, isSelected);
			let shimmerCol = mix(in.hiColor.rgb, vec3<f32>(1.0, 1.0, 1.0), select(0.58, 0.86, isSelected));
			col = mix(col, shimmerCol, stream * select(0.62, 0.84, isSelected));
		}
		var haloA = 0.0;
		if (isFlow) {
			let outPx = max(d * arrowLen, 0.0);
			if (isSelected) {
				haloA = exp(-outPx * 0.34) * (0.38 + 0.38 * stream);
			} else {
				haloA = exp(-outPx * 0.52) * stream * 0.32;
			}
		}
		let haloCol = mix(in.baseColor.rgb, in.hiColor.rgb, 0.45 + 0.40 * stream);
		let outRGB = mix(haloCol, col, coreMask);
		let outA = max(coreMask, haloA);
		if (outA <= 0.002) {
			discard;
		}
		return vec4<f32>(outRGB, outA);
	}

	let uCoord = clamp(in.uv.x, 0.0, 1.0);
	let absLat = abs(in.uv.y);

	let organicTaper = 0.90 + 0.10 * smoothstep(0.0, 0.09, uCoord) * (1.0 - 0.12 * smoothstep(0.92, 1.0, uCoord));
	var hw = halfW * organicTaper;
	var stream = 0.0;
	if (isFlow) {
		stream = computeEdgeFluidStream(uCoord, t, phase, isSelected);
		let fluidWave = sin((uCoord * 3.0 - t * select(1.45, 2.05, isSelected) + phase) * 6.2831853);
		let swell = select(0.16, 0.25, isSelected) * (stream * 0.72 + fluidWave * 0.28);
		hw = hw * (1.0 + swell);
	}

	let coreMask = 1.0 - smoothstep(hw - aa, hw + aa, absLat);
	let normLat = absLat / max(hw * 0.52, 0.45);
	let centerSheen = exp(-(normLat * normLat));

	var col = in.baseColor.rgb;
	let liquidLift = min(col * 1.16 + vec3<f32>(0.05, 0.05, 0.05), vec3<f32>(1.0, 1.0, 1.0));
	col = mix(col, liquidLift, centerSheen * 0.20);

	if (isFlow) {
		let shimmerCol = mix(in.hiColor.rgb, vec3<f32>(1.0, 1.0, 1.0), select(0.62, 0.88, isSelected));
		let coreBoost = select(0.62 + 0.38 * centerSheen, 0.76 + 0.24 * centerSheen, isSelected);
		col = mix(col, shimmerCol, clamp(stream * coreBoost, 0.0, 1.0));
	}

	var haloA = 0.0;
	if (isFlow) {
		let outPx = max(absLat - hw, 0.0);
		if (isSelected) {
			haloA = exp(-outPx * 0.30) * (0.42 + 0.36 * stream);
		} else {
			haloA = exp(-outPx * 0.50) * stream * 0.34;
		}
	}

	let haloCol = mix(in.baseColor.rgb, in.hiColor.rgb, 0.45 + 0.45 * stream);
	let outRGB = mix(haloCol, col, coreMask);
	let outA = max(coreMask, haloA);
	if (outA <= 0.002) {
		discard;
	}
	return vec4<f32>(outRGB, outA);
}
`

var (
	canvasFluidEdgeOnce sync.Once
	canvasFluidEdgeMod  *gpu.ShaderModule
)

func canvasFluidEdgeShaderModule() *gpu.ShaderModule {
	canvasFluidEdgeOnce.Do(func() {
		canvasFluidEdgeMod = gpu.MustCompileWGSL(canvasFluidEdgeWGSL)
	})
	return canvasFluidEdgeMod
}

func canvasEdgePhaseSeed(id string) float32 {
	if id == "" {
		return 0
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(id))
	return float32(h.Sum32()%1000) / 1000.0
}

func shouldCanvasEdgeFlow(fromNodeID, toNodeID string, selSet map[string]bool) bool {
	n := len(selSet)
	if n == 0 {
		return false
	}
	if n == 1 {
		return selSet[fromNodeID] || selSet[toNodeID]
	}
	return selSet[fromNodeID] && selSet[toNodeID]
}

func defaultSolidCanvasEdgeRGB(dark bool) (float32, float32, float32) {
	if dark {
		return 108.0 / 255.0, 144.0 / 255.0, 206.0 / 255.0
	}
	return 82.0 / 255.0, 114.0 / 255.0, 174.0 / 255.0
}

func appendCanvasEdgeVert(
	dst []byte,
	sx, sy, uCoord, lat float32,
	halfW, kind, flowMode, phase float32,
	br, bg, bb float32,
	hr, hg, hb float32,
) []byte {
	off := len(dst)
	need := off + gpuCanvasEdgeVertStride
	if cap(dst) < need {
		next := make([]byte, need, max(need, cap(dst)*2))
		copy(next, dst)
		dst = next
	} else {
		dst = dst[:need]
	}
	binary.LittleEndian.PutUint32(dst[off+0:], math.Float32bits(sx))
	binary.LittleEndian.PutUint32(dst[off+4:], math.Float32bits(sy))
	binary.LittleEndian.PutUint32(dst[off+8:], math.Float32bits(uCoord))
	binary.LittleEndian.PutUint32(dst[off+12:], math.Float32bits(lat))
	binary.LittleEndian.PutUint32(dst[off+16:], math.Float32bits(halfW))
	binary.LittleEndian.PutUint32(dst[off+20:], math.Float32bits(kind))
	binary.LittleEndian.PutUint32(dst[off+24:], math.Float32bits(flowMode))
	binary.LittleEndian.PutUint32(dst[off+28:], math.Float32bits(phase))
	binary.LittleEndian.PutUint32(dst[off+32:], math.Float32bits(br))
	binary.LittleEndian.PutUint32(dst[off+36:], math.Float32bits(bg))
	binary.LittleEndian.PutUint32(dst[off+40:], math.Float32bits(bb))
	binary.LittleEndian.PutUint32(dst[off+44:], math.Float32bits(1))
	binary.LittleEndian.PutUint32(dst[off+48:], math.Float32bits(hr))
	binary.LittleEndian.PutUint32(dst[off+52:], math.Float32bits(hg))
	binary.LittleEndian.PutUint32(dst[off+56:], math.Float32bits(hb))
	binary.LittleEndian.PutUint32(dst[off+60:], 0)
	return dst
}

type sampledEdgePt struct {
	x  float64
	y  float64
	nx float64
	ny float64
	u  float64
}

func appendFluidCanvasEdge(
	dst []byte,
	x0, y0, x1, y1 float64,
	halfW, arrowLen, glowPad, flowMode, phase float32,
	br, bg, bb, hr, hg, hb float32,
	withArrow, withEndpoints bool,
) []byte {
	cx1, cy1, cx2, cy2 := edgeBezierControls(x0, y0, x1, y1)
	var pts [canvasEdgeSegments + 1]sampledEdgePt
	totalLen := 0.0
	for i := 0; i <= canvasEdgeSegments; i++ {
		t := float64(i) / float64(canvasEdgeSegments)
		px, py := cubicBezierPoint(x0, y0, cx1, cy1, cx2, cy2, x1, y1, t)
		mt := 1.0 - t
		tx := 3*mt*mt*(cx1-x0) + 6*mt*t*(cx2-cx1) + 3*t*t*(x1-cx2)
		ty := 3*mt*mt*(cy1-y0) + 6*mt*t*(cy2-cy1) + 3*t*t*(y1-cy2)
		tl := math.Hypot(tx, ty)
		if tl < 1e-6 {
			dx, dy := x1-x0, y1-y0
			dl := math.Hypot(dx, dy)
			if dl < 1e-6 {
				tx, ty = 1, 0
			} else {
				tx, ty = dx/dl, dy/dl
			}
		} else {
			tx, ty = tx/tl, ty/tl
		}
		if i > 0 {
			totalLen += math.Hypot(px-pts[i-1].x, py-pts[i-1].y)
		}
		pts[i] = sampledEdgePt{
			x:  px,
			y:  py,
			nx: -ty,
			ny: tx,
			u:  totalLen,
		}
	}
	if totalLen > 1e-5 {
		inv := 1.0 / totalLen
		for i := range pts {
			pts[i].u *= inv
		}
	} else {
		for i := range pts {
			pts[i].u = float64(i) / float64(canvasEdgeSegments)
		}
	}

	ext := float64(halfW + glowPad)
	negExt := float32(-ext)
	posExt := float32(ext)
	for i := 0; i < canvasEdgeSegments; i++ {
		a := pts[i]
		b := pts[i+1]
		alx, aly := float32(a.x-a.nx*ext), float32(a.y-a.ny*ext)
		arx, ary := float32(a.x+a.nx*ext), float32(a.y+a.ny*ext)
		blx, bly := float32(b.x-b.nx*ext), float32(b.y-b.ny*ext)
		brx, bry := float32(b.x+b.nx*ext), float32(b.y+b.ny*ext)
		uA := float32(a.u)
		uB := float32(b.u)

		dst = appendCanvasEdgeVert(dst, alx, aly, uA, negExt, halfW, canvasEdgeKindRibbon, flowMode, phase, br, bg, bb, hr, hg, hb)
		dst = appendCanvasEdgeVert(dst, arx, ary, uA, posExt, halfW, canvasEdgeKindRibbon, flowMode, phase, br, bg, bb, hr, hg, hb)
		dst = appendCanvasEdgeVert(dst, brx, bry, uB, posExt, halfW, canvasEdgeKindRibbon, flowMode, phase, br, bg, bb, hr, hg, hb)

		dst = appendCanvasEdgeVert(dst, alx, aly, uA, negExt, halfW, canvasEdgeKindRibbon, flowMode, phase, br, bg, bb, hr, hg, hb)
		dst = appendCanvasEdgeVert(dst, brx, bry, uB, posExt, halfW, canvasEdgeKindRibbon, flowMode, phase, br, bg, bb, hr, hg, hb)
		dst = appendCanvasEdgeVert(dst, blx, bly, uB, negExt, halfW, canvasEdgeKindRibbon, flowMode, phase, br, bg, bb, hr, hg, hb)
	}

	if withArrow {
		last := pts[canvasEdgeSegments]
		tx := last.ny
		ty := -last.nx
		l := float64(max(arrowLen, 5.0))
		padNorm := float64(glowPad) / l
		minAlong := -padNorm
		maxAlong := 1.0 + padNorm
		maxPerp := 0.50 + padNorm
		nx, ny := -ty, tx
		pt := func(along, perp float64) (float32, float32) {
			return float32(x1 - tx*(along*l) + nx*(perp*l)), float32(y1 - ty*(along*l) + ny*(perp*l))
		}
		ax0, ay0 := pt(minAlong, -maxPerp)
		ax1, ay1 := pt(minAlong, maxPerp)
		ax2, ay2 := pt(maxAlong, maxPerp)
		ax3, ay3 := pt(maxAlong, -maxPerp)
		aMin, aMax := float32(minAlong), float32(maxAlong)
		pNeg, pPos := float32(-maxPerp), float32(maxPerp)

		dst = appendCanvasEdgeVert(dst, ax0, ay0, aMin, pNeg, arrowLen, canvasEdgeKindArrow, flowMode, phase, br, bg, bb, hr, hg, hb)
		dst = appendCanvasEdgeVert(dst, ax1, ay1, aMin, pPos, arrowLen, canvasEdgeKindArrow, flowMode, phase, br, bg, bb, hr, hg, hb)
		dst = appendCanvasEdgeVert(dst, ax2, ay2, aMax, pPos, arrowLen, canvasEdgeKindArrow, flowMode, phase, br, bg, bb, hr, hg, hb)

		dst = appendCanvasEdgeVert(dst, ax0, ay0, aMin, pNeg, arrowLen, canvasEdgeKindArrow, flowMode, phase, br, bg, bb, hr, hg, hb)
		dst = appendCanvasEdgeVert(dst, ax2, ay2, aMax, pPos, arrowLen, canvasEdgeKindArrow, flowMode, phase, br, bg, bb, hr, hg, hb)
		dst = appendCanvasEdgeVert(dst, ax3, ay3, aMax, pNeg, arrowLen, canvasEdgeKindArrow, flowMode, phase, br, bg, bb, hr, hg, hb)
	}

	if withEndpoints {
		dst = appendCanvasEdgeDot(dst, x0, y0, 5.2, 8.0, flowMode, phase, br, bg, bb, hr, hg, hb)
		dst = appendCanvasEdgeDot(dst, x1, y1, 5.2, 8.0, flowMode, phase+0.5, br, bg, bb, hr, hg, hb)
	}
	return dst
}

func appendCanvasEdgeDot(
	dst []byte,
	sx, sy float64,
	radius, glowPad, flowMode, phase float32,
	br, bg, bb, hr, hg, hb float32,
) []byte {
	ext := float64(radius + glowPad)
	e32 := float32(ext)
	x0, y0 := float32(sx-ext), float32(sy-ext)
	x1, y1 := float32(sx+ext), float32(sy-ext)
	x2, y2 := float32(sx+ext), float32(sy+ext)
	x3, y3 := float32(sx-ext), float32(sy+ext)

	dst = appendCanvasEdgeVert(dst, x0, y0, -e32, -e32, radius, canvasEdgeKindDot, flowMode, phase, br, bg, bb, hr, hg, hb)
	dst = appendCanvasEdgeVert(dst, x1, y1, e32, -e32, radius, canvasEdgeKindDot, flowMode, phase, br, bg, bb, hr, hg, hb)
	dst = appendCanvasEdgeVert(dst, x2, y2, e32, e32, radius, canvasEdgeKindDot, flowMode, phase, br, bg, bb, hr, hg, hb)

	dst = appendCanvasEdgeVert(dst, x0, y0, -e32, -e32, radius, canvasEdgeKindDot, flowMode, phase, br, bg, bb, hr, hg, hb)
	dst = appendCanvasEdgeVert(dst, x2, y2, e32, e32, radius, canvasEdgeKindDot, flowMode, phase, br, bg, bb, hr, hg, hb)
	dst = appendCanvasEdgeVert(dst, x3, y3, -e32, e32, radius, canvasEdgeKindDot, flowMode, phase, br, bg, bb, hr, hg, hb)
	return dst
}
