package nsapp

import (
	"encoding/binary"
	"math"
)

const (
	gpuCapsuleInstanceStride = 28
	canvasMinZoom            = 0.1
	canvasMaxZoom            = 4.0
)

func clampZoom(z float64) float64 {
	if math.IsNaN(z) || math.IsInf(z, 0) || z <= 0 {
		return 1.0
	}
	if z < canvasMinZoom {
		return canvasMinZoom
	}
	if z > canvasMaxZoom {
		return canvasMaxZoom
	}
	return z
}

func packColorRGBA8f(r, g, b, a float32) [4]byte {
	clampByte := func(v float32) byte {
		if v <= 0 {
			return 0
		}
		if v >= 1 {
			return 255
		}
		return byte(v*255.0 + 0.5)
	}
	return [4]byte{clampByte(r), clampByte(g), clampByte(b), clampByte(a)}
}

func appendCapsuleInstance(buf *[]byte, x0, y0, x1, y1, r0, r1 float32, rgba [4]byte) {
	n := len(*buf)
	if cap(*buf)-n < gpuCapsuleInstanceStride {
		newCap := max(cap(*buf)*2, n+gpuCapsuleInstanceStride*32)
		grown := make([]byte, n, newCap)
		copy(grown, *buf)
		*buf = grown
	}
	*buf = (*buf)[:n+gpuCapsuleInstanceStride]
	dst := (*buf)[n:]
	binary.LittleEndian.PutUint32(dst[0:], math.Float32bits(x0))
	binary.LittleEndian.PutUint32(dst[4:], math.Float32bits(y0))
	binary.LittleEndian.PutUint32(dst[8:], math.Float32bits(x1))
	binary.LittleEndian.PutUint32(dst[12:], math.Float32bits(y1))
	binary.LittleEndian.PutUint32(dst[16:], math.Float32bits(r0))
	binary.LittleEndian.PutUint32(dst[20:], math.Float32bits(r1))
	dst[24] = rgba[0]
	dst[25] = rgba[1]
	dst[26] = rgba[2]
	dst[27] = rgba[3]
}

func appendCapsuleDisc(buf *[]byte, cx, cy, rad float32, rgba [4]byte) {
	appendCapsuleInstance(buf, cx, cy, cx, cy, rad, rad, rgba)
}

func appendCapsuleRing(buf *[]byte, cx, cy, rad, thickness float32, rgba [4]byte) {
	halfT := max(float32(0.5), thickness*0.5)
	appendCapsuleInstance(buf, cx, cy, cx, cy, rad, -halfT, rgba)
}

func appendCapsuleRectOutline(buf *[]byte, x, y, w, h, thickness float32, rgba [4]byte) {
	halfT := max(float32(0.5), thickness*0.5)
	appendCapsuleInstance(buf, x, y, x+w, y, halfT, halfT, rgba)
	appendCapsuleInstance(buf, x+w, y, x+w, y+h, halfT, halfT, rgba)
	appendCapsuleInstance(buf, x+w, y+h, x, y+h, halfT, halfT, rgba)
	appendCapsuleInstance(buf, x, y+h, x, y, halfT, halfT, rgba)
}

const canvasGridWGSL = `
struct GridUniforms {
	viewport: vec4<f32>,
	params: vec4<f32>,
	bgColor: vec4<f32>,
	dotColor: vec4<f32>,
}

@group(0) @binding(0) var<uniform> u: GridUniforms;

struct VertexOut {
	@builtin(position) pos: vec4<f32>,
	@location(0) screenPt: vec2<f32>,
}

@vertex
fn vs_main(@builtin(vertex_index) vid: u32) -> VertexOut {
	var out: VertexOut;
	var ndc = vec2<f32>(-1.0, -1.0);
	if (vid == 1u) {
		ndc = vec2<f32>(3.0, -1.0);
	} else if (vid == 2u) {
		ndc = vec2<f32>(-1.0, 3.0);
	}
	out.pos = vec4<f32>(ndc, 0.0, 1.0);
	out.screenPt = vec2<f32>(
		(ndc.x * 0.5 + 0.5) * u.viewport.x,
		(0.5 - ndc.y * 0.5) * u.viewport.y
	);
	return out;
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	let zoom = u.params.x;
	let spacing = u.params.y;
	let dotRadius = u.params.z;
	let showDots = u.params.w;
	var col = u.bgColor;
	if (showDots > 0.5) {
		let worldPt = in.screenPt / zoom + u.viewport.zw;
		let cell = fract(worldPt / spacing + vec2<f32>(0.5, 0.5)) - vec2<f32>(0.5, 0.5);
		let distPx = length(cell * spacing * zoom);
		let dotAlpha = (1.0 - smoothstep(dotRadius - 0.55, dotRadius + 0.55, distPx)) * u.dotColor.a;
		col = vec4<f32>(mix(col.rgb, u.dotColor.rgb, dotAlpha), 1.0);
	}
	return col;
}
`

const canvasCardWGSL = `
struct CardUniforms {
	viewport: vec4<f32>,
	rect: vec4<f32>,
	style: vec4<f32>,
	borderColor: vec4<f32>,
	fillColor: vec4<f32>,
}

@group(0) @binding(0) var<uniform> u: CardUniforms;
@group(1) @binding(0) var cardTex: texture_2d<f32>;
@group(1) @binding(1) var cardSamp: sampler;

struct VertexOut {
	@builtin(position) pos: vec4<f32>,
	@location(0) localPt: vec2<f32>,
}

@vertex
fn vs_main(@builtin(vertex_index) vid: u32) -> VertexOut {
	let pad = 2.0;
	let x0 = u.rect.x - pad;
	let y0 = u.rect.y - pad;
	let x1 = u.rect.x + u.rect.z + pad;
	let y1 = u.rect.y + u.rect.w + pad;

	var pt = vec2<f32>(x0, y0);
	if (vid == 1u) {
		pt = vec2<f32>(x1, y0);
	} else if (vid == 2u) {
		pt = vec2<f32>(x1, y1);
	} else if (vid == 3u) {
		pt = vec2<f32>(x0, y0);
	} else if (vid == 4u) {
		pt = vec2<f32>(x1, y1);
	} else if (vid == 5u) {
		pt = vec2<f32>(x0, y1);
	}

	var out: VertexOut;
	let ndcX = (pt.x / max(u.viewport.x, 1.0)) * 2.0 - 1.0;
	let ndcY = 1.0 - (pt.y / max(u.viewport.y, 1.0)) * 2.0;
	out.pos = vec4<f32>(ndcX, ndcY, 0.0, 1.0);
	out.localPt = pt - u.rect.xy;
	return out;
}

fn sdRoundedBox(p: vec2<f32>, b: vec2<f32>, r: f32) -> f32 {
	let q = abs(p) - b + vec2<f32>(r, r);
	return min(max(q.x, q.y), 0.0) + length(max(q, vec2<f32>(0.0, 0.0))) - r;
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	let size = u.rect.zw;
	let halfSize = size * 0.5;
	let p = in.localPt - halfSize;
	let radius = min(u.style.x, min(halfSize.x, halfSize.y));
	let borderW = u.style.y;
	let texAspect = u.style.z;
	let hasTex = u.style.w;

	let uvRaw = clamp(in.localPt / max(size, vec2<f32>(1.0, 1.0)), vec2<f32>(0.0, 0.0), vec2<f32>(1.0, 1.0));
	let boxAspect = size.x / max(size.y, 1.0);
	var uv = uvRaw;
	var insideTex = 1.0;
	if (texAspect > 0.001) {
		if (texAspect > boxAspect) {
			let scale = texAspect / boxAspect;
			uv.y = (uvRaw.y - 0.5) * scale + 0.5;
		} else {
			let scale = boxAspect / texAspect;
			uv.x = (uvRaw.x - 0.5) * scale + 0.5;
		}
		if (uv.x < 0.0 || uv.x > 1.0 || uv.y < 0.0 || uv.y > 1.0) {
			insideTex = 0.0;
		}
	}
	let sampled = textureSample(cardTex, cardSamp, clamp(uv, vec2<f32>(0.0, 0.0), vec2<f32>(1.0, 1.0)));
	var basePremul = vec4<f32>(u.fillColor.rgb * u.fillColor.a, u.fillColor.a);
	if (hasTex > 0.5 && insideTex > 0.5) {
		basePremul = sampled;
	}

	let d = sdRoundedBox(p, halfSize, radius);
	let fillMask = 1.0 - smoothstep(-0.75, 0.75, d);
	if (fillMask <= 0.001) {
		discard;
	}
	var borderMask = 0.0;
	var innerMask = fillMask;
	if (borderW > 0.001) {
		innerMask = 1.0 - smoothstep(-0.75, 0.75, d + borderW);
		borderMask = clamp(fillMask - innerMask, 0.0, 1.0);
	}
	let inner = basePremul * innerMask;
	let borderA = u.borderColor.a * borderMask;
	let border = vec4<f32>(u.borderColor.rgb * borderA, borderA);
	let outCol = border + inner * (1.0 - border.a);
	if (outCol.a <= 0.001) {
		discard;
	}
	return outCol;
}
`

const canvasCapsuleWGSL = `
struct CapsuleUniforms {
	viewport: vec4<f32>,
	xform: vec4<f32>,
}

@group(0) @binding(0) var<uniform> u: CapsuleUniforms;

struct VertexIn {
	@location(0) corner: vec2<f32>,
	@location(1) p0: vec2<f32>,
	@location(2) p1: vec2<f32>,
	@location(3) radii: vec2<f32>,
	@location(4) color: vec4<f32>,
}

struct VertexOut {
	@builtin(position) pos: vec4<f32>,
	@location(0) localUV: vec2<f32>,
	@location(1) segInfo: vec3<f32>,
	@location(2) color: vec4<f32>,
}

@vertex
fn vs_main(in: VertexIn) -> VertexOut {
	var out: VertexOut;
	let a = in.p0 * u.xform.xy + u.viewport.zw;
	let b = in.p1 * u.xform.xy + u.viewport.zw;
	let isRing = in.radii.y < 0.0;
	let r0 = max(in.radii.x * u.xform.z, 0.35);
	var r1 = max(in.radii.y * u.xform.z, 0.35);
	var halfT = 0.0;
	if (isRing) {
		halfT = max(-in.radii.y * u.xform.z, 0.5);
		r1 = -halfT;
	}

	let ab = b - a;
	let segLen = length(ab);
	var dir = vec2<f32>(1.0, 0.0);
	if (segLen > 0.0001) {
		dir = ab / segLen;
	}
	let perp = vec2<f32>(-dir.y, dir.x);

	let pad = 1.25;
	var extentL = r0 + pad;
	var extentR = r1 + pad;
	var extentV = max(r0, r1) + pad;
	if (isRing) {
		let outer = r0 + halfT + pad;
		extentL = outer;
		extentR = outer;
		extentV = outer;
	}
	let uCoord = mix(-extentL, segLen + extentR, in.corner.x * 0.5 + 0.5);
	let vCoord = in.corner.y * extentV;
	let screenPt = a + dir * uCoord + perp * vCoord;

	let ndcX = (screenPt.x / max(u.viewport.x, 1.0)) * 2.0 - 1.0;
	let ndcY = 1.0 - (screenPt.y / max(u.viewport.y, 1.0)) * 2.0;
	out.pos = vec4<f32>(ndcX, ndcY, 0.0, 1.0);
	out.localUV = vec2<f32>(uCoord, vCoord);
	out.segInfo = vec3<f32>(segLen, r0, r1);
	out.color = in.color;
	return out;
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	let p = in.localUV;
	let segLen = in.segInfo.x;
	let r0 = in.segInfo.y;
	let r1 = in.segInfo.z;
	var d = 0.0;
	if (r1 < 0.0) {
		d = abs(length(p) - r0) - (-r1);
	} else if (segLen <= 0.0001) {
		d = length(p) - max(r0, r1);
	} else {
		let dr = r0 - r1;
		if (abs(dr) >= segLen) {
			if (r0 >= r1) {
				d = length(p) - r0;
			} else {
				d = length(vec2<f32>(p.x - segLen, p.y)) - r1;
			}
		} else {
			let py = abs(p.y);
			let sinT = dr / segLen;
			let cosT = sqrt(max(1.0 - sinT * sinT, 0.0));
			let s = p.x * cosT - py * sinT;
			if (s < 0.0) {
				d = length(vec2<f32>(p.x, py)) - r0;
			} else if (s > segLen * cosT) {
				d = length(vec2<f32>(p.x - segLen, py)) - r1;
			} else {
				d = p.x * sinT + py * cosT - r0;
			}
		}
	}
	let aa = 1.0 - smoothstep(-0.6, 0.6, d);
	let a = in.color.a * aa;
	if (a <= 0.002) {
		discard;
	}
	return vec4<f32>(in.color.rgb, a);
}
`
