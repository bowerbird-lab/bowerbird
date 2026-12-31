//go:build wasip1 && wasm

package main

const preprocessWGSL = `
struct PrepUniforms {
	srcW: u32,
	srcH: u32,
	dstW: u32,
	dstH: u32,
}

@group(0) @binding(0) var<uniform> u: PrepUniforms;
@group(0) @binding(1) var colour: texture_2d<f32>;
@group(0) @binding(2) var<storage, read_write> outBuf: array<f32>;

fn sampleLinear(uCoord: f32, vCoord: f32) -> vec3<f32> {
	let sx = clamp(uCoord * f32(u.srcW) - 0.5, 0.0, f32(max(u.srcW, 1u) - 1u));
	let sy = clamp(vCoord * f32(u.srcH) - 0.5, 0.0, f32(max(u.srcH, 1u) - 1u));
	let x0 = i32(floor(sx));
	let y0 = i32(floor(sy));
	let x1 = min(x0 + 1, i32(u.srcW) - 1);
	let y1 = min(y0 + 1, i32(u.srcH) - 1);
	let fx = sx - floor(sx);
	let fy = sy - floor(sy);
	let c00 = textureLoad(colour, vec2<i32>(x0, y0), 0).rgb;
	let c10 = textureLoad(colour, vec2<i32>(x1, y0), 0).rgb;
	let c01 = textureLoad(colour, vec2<i32>(x0, y1), 0).rgb;
	let c11 = textureLoad(colour, vec2<i32>(x1, y1), 0).rgb;
	return mix(mix(c00, c10, fx), mix(c01, c11, fx), fy);
}

@compute @workgroup_size(8, 8)
fn main(@builtin(global_invocation_id) gid: vec3<u32>) {
	if (gid.x >= u.dstW || gid.y >= u.dstH) {
		return;
	}
	let uv = (vec2<f32>(gid.xy) + vec2<f32>(0.5)) / vec2<f32>(f32(u.dstW), f32(u.dstH));
	let rgb = sampleLinear(uv.x, uv.y);
	let plane = u.dstW * u.dstH;
	let idx = gid.y * u.dstW + gid.x;
	outBuf[idx] = rgb.r;
	outBuf[plane + idx] = rgb.g;
	outBuf[plane * 2u + idx] = rgb.b;
}
`

const convStdWGSL = `
struct ConvUniforms {
	inC: u32,
	inH: u32,
	inW: u32,
	outC: u32,
	outH: u32,
	outW: u32,
	wOff: u32,
	bOff: u32,
	kSize: u32,
	stride: u32,
	pad: u32,
	act: u32,
}

@group(0) @binding(0) var<uniform> u: ConvUniforms;
@group(0) @binding(1) var<storage, read> weights: array<f32>;
@group(0) @binding(2) var<storage, read> biases: array<f32>;
@group(0) @binding(3) var<storage, read> inp: array<f32>;
@group(0) @binding(4) var<storage, read_write> outBuf: array<f32>;

@compute @workgroup_size(64)
fn main(@builtin(global_invocation_id) gid: vec3<u32>) {
	let outHW = u.outH * u.outW;
	let pix = gid.x;
	let oc = gid.y;
	if (pix >= outHW || oc >= u.outC) {
		return;
	}
	let oy = pix / u.outW;
	let ox = pix - oy * u.outW;
	let inHW = u.inH * u.inW;
	let k2 = u.kSize * u.kSize;
	var acc = biases[u.bOff + oc];
	for (var ic = 0u; ic < u.inC; ic = ic + 1u) {
		let wBase = u.wOff + (oc * u.inC + ic) * k2;
		let iBase = ic * inHW;
		for (var ky = 0u; ky < u.kSize; ky = ky + 1u) {
			let iy = i32(oy * u.stride + ky) - i32(u.pad);
			if (iy >= 0 && iy < i32(u.inH)) {
				let rowOff = iBase + u32(iy) * u.inW;
				for (var kx = 0u; kx < u.kSize; kx = kx + 1u) {
					let ix = i32(ox * u.stride + kx) - i32(u.pad);
					if (ix >= 0 && ix < i32(u.inW)) {
						acc += inp[rowOff + u32(ix)] * weights[wBase + ky * u.kSize + kx];
					}
				}
			}
		}
	}
	if (u.act == 1u) {
		acc = max(acc, 0.0);
	} else if (u.act == 2u) {
		acc = clamp(acc, 0.0, 6.0);
	}
	outBuf[oc * outHW + pix] = acc;
}
`

const convDWWGSL = `
struct ConvUniforms {
	inC: u32,
	inH: u32,
	inW: u32,
	outC: u32,
	outH: u32,
	outW: u32,
	wOff: u32,
	bOff: u32,
	kSize: u32,
	stride: u32,
	pad: u32,
	act: u32,
}

@group(0) @binding(0) var<uniform> u: ConvUniforms;
@group(0) @binding(1) var<storage, read> weights: array<f32>;
@group(0) @binding(2) var<storage, read> biases: array<f32>;
@group(0) @binding(3) var<storage, read> inp: array<f32>;
@group(0) @binding(4) var<storage, read_write> outBuf: array<f32>;

@compute @workgroup_size(64)
fn main(@builtin(global_invocation_id) gid: vec3<u32>) {
	let outHW = u.outH * u.outW;
	let pix = gid.x;
	let c = gid.y;
	if (pix >= outHW || c >= u.outC) {
		return;
	}
	let oy = pix / u.outW;
	let ox = pix - oy * u.outW;
	let inHW = u.inH * u.inW;
	let k2 = u.kSize * u.kSize;
	let wBase = u.wOff + c * k2;
	let iBase = c * inHW;
	var acc = biases[u.bOff + c];
	for (var ky = 0u; ky < u.kSize; ky = ky + 1u) {
		let iy = i32(oy * u.stride + ky) - i32(u.pad);
		if (iy >= 0 && iy < i32(u.inH)) {
			let rowOff = iBase + u32(iy) * u.inW;
			for (var kx = 0u; kx < u.kSize; kx = kx + 1u) {
				let ix = i32(ox * u.stride + kx) - i32(u.pad);
				if (ix >= 0 && ix < i32(u.inW)) {
					acc += inp[rowOff + u32(ix)] * weights[wBase + ky * u.kSize + kx];
				}
			}
		}
	}
	if (u.act == 1u) {
		acc = max(acc, 0.0);
	} else if (u.act == 2u) {
		acc = clamp(acc, 0.0, 6.0);
	}
	outBuf[c * outHW + pix] = acc;
}
`

const convPWWGSL = `
struct ConvUniforms {
	inC: u32,
	inH: u32,
	inW: u32,
	outC: u32,
	outH: u32,
	outW: u32,
	wOff: u32,
	bOff: u32,
	kSize: u32,
	stride: u32,
	pad: u32,
	act: u32,
}

@group(0) @binding(0) var<uniform> u: ConvUniforms;
@group(0) @binding(1) var<storage, read> weights: array<f32>;
@group(0) @binding(2) var<storage, read> biases: array<f32>;
@group(0) @binding(3) var<storage, read> inp: array<f32>;
@group(0) @binding(4) var<storage, read_write> outBuf: array<f32>;

@compute @workgroup_size(64)
fn main(@builtin(global_invocation_id) gid: vec3<u32>) {
	let outHW = u.outH * u.outW;
	let pix = gid.x;
	let ocBase = gid.y * 4u;
	if (pix >= outHW || ocBase >= u.outC) {
		return;
	}
	let inHW = u.inH * u.inW;
	var inPix = pix;
	if (u.kSize == 2u) {
		let oy = pix / u.outW;
		let ox = pix - oy * u.outW;
		inPix = (oy / 2u) * u.inW + (ox / 2u);
	}
	let oc0 = ocBase;
	let oc1 = min(ocBase + 1u, u.outC - 1u);
	let oc2 = min(ocBase + 2u, u.outC - 1u);
	let oc3 = min(ocBase + 3u, u.outC - 1u);
	let w0 = u.wOff + oc0 * u.inC;
	let w1 = u.wOff + oc1 * u.inC;
	let w2 = u.wOff + oc2 * u.inC;
	let w3 = u.wOff + oc3 * u.inC;
	var a0 = biases[u.bOff + oc0];
	var a1 = biases[u.bOff + oc1];
	var a2 = biases[u.bOff + oc2];
	var a3 = biases[u.bOff + oc3];
	for (var ic = 0u; ic < u.inC; ic = ic + 1u) {
		let x = inp[ic * inHW + inPix];
		a0 += x * weights[w0 + ic];
		a1 += x * weights[w1 + ic];
		a2 += x * weights[w2 + ic];
		a3 += x * weights[w3 + ic];
	}
	if (u.act == 1u) {
		a0 = max(a0, 0.0);
		a1 = max(a1, 0.0);
		a2 = max(a2, 0.0);
		a3 = max(a3, 0.0);
	} else if (u.act == 2u) {
		a0 = clamp(a0, 0.0, 6.0);
		a1 = clamp(a1, 0.0, 6.0);
		a2 = clamp(a2, 0.0, 6.0);
		a3 = clamp(a3, 0.0, 6.0);
	}
	outBuf[oc0 * outHW + pix] = a0;
	if (ocBase + 1u < u.outC) { outBuf[(ocBase + 1u) * outHW + pix] = a1; }
	if (ocBase + 2u < u.outC) { outBuf[(ocBase + 2u) * outHW + pix] = a2; }
	if (ocBase + 3u < u.outC) { outBuf[(ocBase + 3u) * outHW + pix] = a3; }
}
`

const resizeAddWGSL = `
struct ResizeUniforms {
	c: u32,
	inH: u32,
	inW: u32,
	hasSkip: u32,
}

@group(0) @binding(0) var<uniform> u: ResizeUniforms;
@group(0) @binding(1) var<storage, read> inp: array<f32>;
@group(0) @binding(2) var<storage, read> skip: array<f32>;
@group(0) @binding(3) var<storage, read_write> outBuf: array<f32>;

@compute @workgroup_size(64)
fn main(@builtin(global_invocation_id) gid: vec3<u32>) {
	let outH = u.inH * 2u;
	let outW = u.inW * 2u;
	let outHW = outH * outW;
	let pix = gid.x;
	let ch = gid.y;
	if (pix >= outHW || ch >= u.c) {
		return;
	}
	let oy = pix / outW;
	let ox = pix - oy * outW;
	let iy = oy / 2u;
	let ix = ox / 2u;
	var v = inp[ch * (u.inH * u.inW) + iy * u.inW + ix];
	let outIdx = ch * outHW + pix;
	if (u.hasSkip != 0u) {
		v += skip[outIdx];
	}
	outBuf[outIdx] = v;
}
`

const reduceRangeWGSL = `
struct Uniforms {
	count: u32,
	pad0: u32,
	pad1: u32,
	pad2: u32,
}

@group(0) @binding(0) var<uniform> uniforms: Uniforms;
@group(0) @binding(1) var<storage, read> depth: array<f32>;
@group(0) @binding(2) var<storage, read_write> range: array<u32>;

const THREADS: u32 = 64u;
var<workgroup> shared_min: array<u32, 64>;
var<workgroup> shared_max: array<u32, 64>;

fn key_of(value: f32) -> u32 {
	let bits = bitcast<u32>(value);
	let mask = select(0x80000000u, 0xFFFFFFFFu, (bits & 0x80000000u) != 0u);
	return bits ^ mask;
}

@compute @workgroup_size(64)
fn main(@builtin(local_invocation_index) lane: u32) {
	var local_min = 0xFFFFFFFFu;
	var local_max = 0u;

	var i = lane;
	loop {
		if (i >= uniforms.count) { break; }
		let value = depth[i];
		if (value == value) {
			let key = key_of(value);
			local_min = min(local_min, key);
			local_max = max(local_max, key);
		}
		i = i + THREADS;
	}

	shared_min[lane] = local_min;
	shared_max[lane] = local_max;
	workgroupBarrier();

	var stride = THREADS / 2u;
	loop {
		if (stride == 0u) { break; }
		if (lane < stride) {
			shared_min[lane] = min(shared_min[lane], shared_min[lane + stride]);
			shared_max[lane] = max(shared_max[lane], shared_max[lane + stride]);
		}
		workgroupBarrier();
		stride = stride / 2u;
	}

	if (lane == 0u) {
		range[0] = shared_min[0];
		range[1] = shared_max[0];
	}
}
`

const normalizeDepthWGSL = `
struct Uniforms {
	count: u32,
	mode: f32,
	near_meters: f32,
	far_meters: f32,
}

@group(0) @binding(0) var<uniform> uniforms: Uniforms;
@group(0) @binding(1) var<storage, read> depth: array<f32>;
@group(0) @binding(2) var<storage, read> range: array<u32>;
@group(0) @binding(3) var<storage, read_write> nearness: array<f32>;

fn value_of(key: u32) -> f32 {
	let bits = select(~key, key & 0x7fffffffu, (key & 0x80000000u) != 0u);
	return bitcast<f32>(bits);
}

fn nearness_of(value: f32) -> f32 {
	if (uniforms.mode > 0.5) {
		let lo = value_of(range[0]);
		let hi = value_of(range[1]);
		let span = hi - lo;
		if (span <= 0.0) {
			return 0.0;
		}
		return clamp(1.0 - (value - lo) / span, 0.0, 1.0);
	}
	let near = max(uniforms.near_meters, 1e-3);
	let far = max(uniforms.far_meters, near * 1.001);
	let d = clamp(value, near, far);
	return clamp(1.0 - log(d / near) / log(far / near), 0.0, 1.0);
}

@compute @workgroup_size(64)
fn main(@builtin(global_invocation_id) id: vec3<u32>) {
	if (id.x >= uniforms.count) {
		return;
	}
	let value = depth[id.x];
	nearness[id.x] = select(0.0, nearness_of(value), value == value);
}
`

const upsampleDepthWGSL = `
struct Uniforms {
	low_size: vec2<u32>,
	high_size: vec2<u32>,
	tex_size: vec2<u32>,
	refine: u32,
	pad0: u32,
}

@group(0) @binding(0) var<uniform> uniforms: Uniforms;
@group(0) @binding(1) var<storage, read> low: array<f32>;
@group(0) @binding(2) var colour: texture_2d<f32>;
@group(0) @binding(3) var<storage, read_write> high: array<f32>;

const RADIUS: i32 = 2;
const SIGMA_SPACE: f32 = 1.0;
const SIGMA_RANGE: f32 = 0.08;

fn colour_at_high(p: vec2<i32>) -> vec3<f32> {
	let hp = clamp(p, vec2<i32>(0), vec2<i32>(uniforms.high_size) - vec2<i32>(1));
	let tp = vec2<i32>(
		clamp(
			(vec2<f32>(hp) + vec2<f32>(0.5)) * vec2<f32>(uniforms.tex_size) / vec2<f32>(uniforms.high_size),
			vec2<f32>(0.0),
			vec2<f32>(uniforms.tex_size) - vec2<f32>(1.0)
		)
	);
	return textureLoad(colour, tp, 0).rgb;
}

fn low_sample_bilinear(q: vec2<f32>) -> f32 {
	let lo = vec2<f32>(uniforms.low_size) - vec2<f32>(1.0);
	let qc = clamp(q, vec2<f32>(0.0), lo);
	let i0 = vec2<i32>(floor(qc));
	let i1 = min(i0 + vec2<i32>(1), vec2<i32>(uniforms.low_size) - vec2<i32>(1));
	let f = qc - floor(qc);
	let lw = uniforms.low_size.x;
	let v00 = low[u32(i0.y) * lw + u32(i0.x)];
	let v10 = low[u32(i0.y) * lw + u32(i1.x)];
	let v01 = low[u32(i1.y) * lw + u32(i0.x)];
	let v11 = low[u32(i1.y) * lw + u32(i1.x)];
	return mix(mix(v00, v10, f.x), mix(v01, v11, f.x), f.y);
}

@compute @workgroup_size(8, 8)
fn main(@builtin(global_invocation_id) id: vec3<u32>) {
	if (id.x >= uniforms.high_size.x || id.y >= uniforms.high_size.y) {
		return;
	}
	let low_size = vec2<f32>(uniforms.low_size);
	let scale = vec2<f32>(uniforms.high_size) / low_size;
	let q = (vec2<f32>(id.xy) + vec2<f32>(0.5)) / scale - vec2<f32>(0.5);
	if (uniforms.refine == 0u) {
		high[id.y * uniforms.high_size.x + id.x] = low_sample_bilinear(q);
		return;
	}
	let base = vec2<i32>(floor(q));
	let centre = colour_at_high(vec2<i32>(id.xy));
	var sum = 0.0;
	var weight = 0.0;
	for (var dy = -RADIUS; dy <= RADIUS + 1; dy = dy + 1) {
		for (var dx = -RADIUS; dx <= RADIUS + 1; dx = dx + 1) {
			let j = clamp(base + vec2<i32>(dx, dy), vec2<i32>(0), vec2<i32>(uniforms.low_size) - vec2<i32>(1));
			let d = vec2<f32>(j) - q;
			let ws = exp(-dot(d, d) / (2.0 * SIGMA_SPACE * SIGMA_SPACE));
			let guide = colour_at_high(vec2<i32>((vec2<f32>(j) + vec2<f32>(0.5)) * scale));
			let diff = guide - centre;
			let wr = exp(-dot(diff, diff) / (2.0 * SIGMA_RANGE * SIGMA_RANGE));
			let w = ws * wr + 1e-6;
			sum += low[u32(j.y) * uniforms.low_size.x + u32(j.x)] * w;
			weight += w;
		}
	}
	high[id.y * uniforms.high_size.x + id.x] = sum / weight;
}
`

const closeDepthWGSL = `
struct Uniforms {
	size: vec2<u32>,
	radius: i32,
	mode: u32,
}

@group(0) @binding(0) var<uniform> uniforms: Uniforms;
@group(0) @binding(1) var<storage, read> source: array<f32>;
@group(0) @binding(2) var<storage, read_write> closed: array<f32>;

@compute @workgroup_size(8, 8)
fn main(@builtin(global_invocation_id) id: vec3<u32>) {
	if (id.x >= uniforms.size.x || id.y >= uniforms.size.y) {
		return;
	}
	let limit = vec2<i32>(uniforms.size) - vec2<i32>(1);
	let r = uniforms.radius;
	let index = id.y * uniforms.size.x + id.x;
	var value = source[index];
	for (var dy = -r; dy <= r; dy = dy + 1) {
		for (var dx = -r; dx <= r; dx = dx + 1) {
			if (dx * dx + dy * dy > r * r) {
				continue;
			}
			let p = clamp(vec2<i32>(id.xy) + vec2<i32>(dx, dy), vec2<i32>(0), limit);
			let n = source[u32(p.y) * uniforms.size.x + u32(p.x)];
			value = select(max(value, n), min(value, n), uniforms.mode == 1u);
		}
	}
	closed[index] = value;
}
`

const sharpenDepthWGSL = `
struct Uniforms {
	size: vec2<u32>,
	grow: i32,
	enabled: u32,
}

@group(0) @binding(0) var<uniform> uniforms: Uniforms;
@group(0) @binding(1) var<storage, read> nearness: array<f32>;
@group(0) @binding(2) var<storage, read_write> sharpened: array<f32>;

const RADIUS: i32 = 4;
const THRESHOLD: f32 = 0.15;
const NEAR_BIAS: f32 = 0.3;

@compute @workgroup_size(8, 8)
fn main(@builtin(global_invocation_id) id: vec3<u32>) {
	if (id.x >= uniforms.size.x || id.y >= uniforms.size.y) {
		return;
	}
	let index = id.y * uniforms.size.x + id.x;
	let n = nearness[index];
	if (uniforms.enabled == 0u) {
		sharpened[index] = n;
		return;
	}
	let limit = vec2<i32>(uniforms.size) - vec2<i32>(1);
	var lo = n;
	var hi = n;
	for (var k = -RADIUS; k <= RADIUS; k = k + 1) {
		let h = clamp(vec2<i32>(i32(id.x) + k, i32(id.y)), vec2<i32>(0), limit);
		let v = clamp(vec2<i32>(i32(id.x), i32(id.y) + k), vec2<i32>(0), limit);
		let a = nearness[u32(h.y) * uniforms.size.x + u32(h.x)];
		let b = nearness[u32(v.y) * uniforms.size.x + u32(v.x)];
		lo = min(lo, min(a, b));
		hi = max(hi, max(a, b));
	}
	if (hi - lo < THRESHOLD) {
		sharpened[index] = n;
		return;
	}
	let near_from = lo + (hi - lo) * NEAR_BIAS;
	if (n >= near_from) {
		sharpened[index] = hi;
		return;
	}
	let g = uniforms.grow;
	for (var dy = -g; dy <= g; dy = dy + 1) {
		for (var dx = -g; dx <= g; dx = dx + 1) {
			if (dx * dx + dy * dy > g * g) {
				continue;
			}
			let p = clamp(vec2<i32>(id.xy) + vec2<i32>(dx, dy), vec2<i32>(0), limit);
			if (nearness[u32(p.y) * uniforms.size.x + u32(p.x)] >= near_from) {
				sharpened[index] = hi;
				return;
			}
		}
	}
	sharpened[index] = lo;
}
`

const fillBackgroundWGSL = `
struct Uniforms {
	size: vec2<u32>,
	other_size: vec2<u32>,
	depth_size: vec2<u32>,
	tex_size: vec2<u32>,
	offset: u32,
	other_offset: u32,
	mode: u32,
	grow: i32,
	cutoff: f32,
	pad0: f32,
	pad1: f32,
	pad2: f32,
}

@group(0) @binding(0) var<uniform> uniforms: Uniforms;
@group(0) @binding(1) var<storage, read> nearness: array<f32>;
@group(0) @binding(2) var colour: texture_2d<f32>;
@group(0) @binding(3) var<storage, read_write> pyramid: array<u32>;

fn unpack(p: u32) -> vec4<f32> {
	return vec4<f32>(
		f32(p & 0xffu),
		f32((p >> 8u) & 0xffu),
		f32((p >> 16u) & 0xffu),
		f32((p >> 24u) & 0xffu),
	) / 255.0;
}

fn pack(c: vec4<f32>) -> u32 {
	let q = vec4<u32>(round(clamp(c, vec4<f32>(0.0), vec4<f32>(1.0)) * 255.0));
	return q.x | (q.y << 8u) | (q.z << 16u) | (q.w << 24u);
}

fn read_other(texel: vec2<i32>) -> vec4<f32> {
	let c = clamp(texel, vec2<i32>(0), vec2<i32>(uniforms.other_size) - vec2<i32>(1));
	return unpack(pyramid[uniforms.other_offset + u32(c.y) * uniforms.other_size.x + u32(c.x)]);
}

fn nearness_at_fill(id: vec2<i32>) -> f32 {
	let d = vec2<i32>(
		clamp(
			(vec2<f32>(id) + vec2<f32>(0.5)) * vec2<f32>(uniforms.depth_size) / vec2<f32>(uniforms.size),
			vec2<f32>(0.0),
			vec2<f32>(uniforms.depth_size) - vec2<f32>(1.0)
		)
	);
	return nearness[u32(d.y) * uniforms.depth_size.x + u32(d.x)];
}

fn colour_at_fill(id: vec2<i32>) -> vec3<f32> {
	let t = vec2<i32>(
		clamp(
			(vec2<f32>(id) + vec2<f32>(0.5)) * vec2<f32>(uniforms.tex_size) / vec2<f32>(uniforms.size),
			vec2<f32>(0.0),
			vec2<f32>(uniforms.tex_size) - vec2<f32>(1.0)
		)
	);
	return textureLoad(colour, t, 0).rgb;
}

fn seed(id: vec2<i32>) -> vec4<f32> {
	let size = vec2<i32>(uniforms.size);
	let limit = size - vec2<i32>(1);
	let r = uniforms.grow;
	var near = 0.0;
	for (var dy = -r; dy <= r; dy = dy + 1) {
		for (var dx = -r; dx <= r; dx = dx + 1) {
			if (dx * dx + dy * dy > r * r) {
				continue;
			}
			let p = clamp(id + vec2<i32>(dx, dy), vec2<i32>(0), limit);
			near = max(near, nearness_at_fill(p));
		}
	}
	let weight = 1.0 - smoothstep(uniforms.cutoff - 0.06, uniforms.cutoff - 0.02, near);
	let rgb = colour_at_fill(id);
	return vec4<f32>(rgb, weight);
}

fn push(id: vec2<i32>) -> vec4<f32> {
	var sum = vec3<f32>(0.0);
	var weight = 0.0;
	for (var dy = 0; dy < 2; dy = dy + 1) {
		for (var dx = 0; dx < 2; dx = dx + 1) {
			let c = read_other(id * 2 + vec2<i32>(dx, dy));
			sum += c.rgb * c.a;
			weight += c.a;
		}
	}
	if (weight <= 0.0) {
		return vec4<f32>(0.0);
	}
	return vec4<f32>(sum / weight, min(1.0, weight));
}

fn pull(id: vec2<i32>) -> vec4<f32> {
	let index = uniforms.offset + u32(id.y) * uniforms.size.x + u32(id.x);
	let fine = unpack(pyramid[index]);
	if (fine.a >= 1.0) {
		return fine;
	}
	let p = (vec2<f32>(id) + 0.5) * vec2<f32>(uniforms.other_size) / vec2<f32>(uniforms.size) - 0.5;
	let base = floor(p);
	let f = p - base;
	let i = vec2<i32>(base);
	let top = mix(read_other(i).rgb, read_other(i + vec2<i32>(1, 0)).rgb, f.x);
	let bottom = mix(read_other(i + vec2<i32>(0, 1)).rgb, read_other(i + vec2<i32>(1, 1)).rgb, f.x);
	let coarse = mix(top, bottom, f.y);
	return vec4<f32>(mix(coarse, fine.rgb, fine.a), 1.0);
}

@compute @workgroup_size(8, 8)
fn main(@builtin(global_invocation_id) gid: vec3<u32>) {
	if (gid.x >= uniforms.size.x || gid.y >= uniforms.size.y) {
		return;
	}
	let id = vec2<i32>(gid.xy);
	var out: vec4<f32>;
	switch uniforms.mode {
		case 0u: { out = seed(id); }
		case 1u: { out = push(id); }
		default: { out = pull(id); }
	}
	pyramid[uniforms.offset + gid.y * uniforms.size.x + gid.x] = pack(out);
}
`

const focusWGSL = `
struct Uniforms {
	point: vec2<f32>,
	follow: f32,
	focus: f32,
	ease: f32,
	pad0: f32,
	depth_size: vec2<f32>,
}

@group(0) @binding(0) var<uniform> uniforms: Uniforms;
@group(0) @binding(1) var<storage, read> nearness: array<f32>;
@group(0) @binding(2) var<storage, read_write> focus_state: array<f32>;

fn nearness_at(uv: vec2<f32>) -> f32 {
	let size = vec2<i32>(uniforms.depth_size);
	let c = clamp(vec2<i32>(uv * uniforms.depth_size), vec2<i32>(0), size - vec2<i32>(1));
	return nearness[u32(c.y) * u32(size.x) + u32(c.x)];
}

@compute @workgroup_size(1)
fn main() {
	var sum = nearness_at(uniforms.point) * 2.0;
	var weight = 2.0;
	for (var i = 0; i < 8; i = i + 1) {
		let a = f32(i) * 0.78539816;
		let tap = uniforms.point + vec2<f32>(cos(a), sin(a)) * 0.02;
		sum += nearness_at(clamp(tap, vec2<f32>(0.0), vec2<f32>(1.0)));
		weight += 1.0;
	}
	let goal = mix(uniforms.focus, sum / weight, uniforms.follow);
	focus_state[0] = mix(focus_state[0], goal, clamp(uniforms.ease, 0.0, 1.0));
}
`

const parallaxWGSL = `
struct Uniforms {
	resolution: vec2<f32>,
	depth_size: vec2<f32>,
	colour_size: vec2<f32>,
	fill_size: vec2<f32>,
	pointer: vec2<f32>,
	fit_scale: vec2<f32>,
	fit_offset: vec2<f32>,
	strength: f32,
	focus: f32,
	has_result: f32,
	view: f32,
	blur: f32,
	layer: f32,
	cutoff: f32,
	zoom: f32,
	is_dark: f32,
	pad0: f32,
}

@group(0) @binding(0) var<uniform> uniforms: Uniforms;
@group(0) @binding(1) var<storage, read> nearness: array<f32>;
@group(0) @binding(2) var colour: texture_2d<f32>;
@group(0) @binding(3) var<storage, read> focus_state: array<f32>;
@group(0) @binding(4) var<storage, read> filledPyramid: array<u32>;
@group(0) @binding(5) var bilinear: sampler;

struct VertexOut {
	@builtin(position) pos: vec4<f32>,
}

@vertex
fn vs_main(@builtin(vertex_index) vid: u32) -> VertexOut {
	var p = vec2<f32>(-1.0, -1.0);
	if (vid == 1u) {
		p = vec2<f32>(3.0, -1.0);
	} else if (vid == 2u) {
		p = vec2<f32>(-1.0, 3.0);
	}
	var out: VertexOut;
	out.pos = vec4<f32>(p, 0.0, 1.0);
	return out;
}

const MAX_STEPS: i32 = 64;
const HOLE_TAPS: i32 = 4;
const DISOCCLUSION_JUMP: f32 = 0.12;
const MAX_BLUR: f32 = 0.014;
const BLUR_TAPS: i32 = 16;
const GOLDEN_ANGLE: f32 = 2.39996323;

fn nearness_texel(ix: i32, iy: i32) -> f32 {
	let w = i32(uniforms.depth_size.x);
	let h = i32(uniforms.depth_size.y);
	let cx = clamp(ix, 0, max(w - 1, 0));
	let cy = clamp(iy, 0, max(h - 1, 0));
	return nearness[u32(cy * w + cx)];
}

fn nearness_sample(uv: vec2<f32>) -> f32 {
	let p = uv * uniforms.depth_size - vec2<f32>(0.5);
	let base = floor(p);
	let f = p - base;
	let i = vec2<i32>(base);
	let v00 = nearness_texel(i.x, i.y);
	let v10 = nearness_texel(i.x + 1, i.y);
	let v01 = nearness_texel(i.x, i.y + 1);
	let v11 = nearness_texel(i.x + 1, i.y + 1);
	return mix(mix(v00, v10, f.x), mix(v01, v11, f.x), f.y);
}

fn nearness_nearest(uv: vec2<f32>) -> f32 {
	let c = vec2<i32>(floor(uv * uniforms.depth_size));
	return nearness_texel(c.x, c.y);
}

fn colour_sample(uv: vec2<f32>) -> vec4<f32> {
	return textureSampleLevel(colour, bilinear, clamp(uv, vec2<f32>(0.0), vec2<f32>(1.0)), 0.0);
}

fn unpack_rgba8(p: u32) -> vec4<f32> {
	return vec4<f32>(
		f32(p & 0xffu),
		f32((p >> 8u) & 0xffu),
		f32((p >> 16u) & 0xffu),
		f32((p >> 24u) & 0xffu),
	) / 255.0;
}

fn filled_texel(ix: i32, iy: i32) -> vec3<f32> {
	let w = i32(uniforms.fill_size.x);
	let h = i32(uniforms.fill_size.y);
	let cx = clamp(ix, 0, max(w - 1, 0));
	let cy = clamp(iy, 0, max(h - 1, 0));
	return unpack_rgba8(filledPyramid[u32(cy * w + cx)]).rgb;
}

fn filled_sample(uv: vec2<f32>) -> vec4<f32> {
	let p = clamp(uv, vec2<f32>(0.0), vec2<f32>(1.0)) * uniforms.fill_size - vec2<f32>(0.5);
	let base = floor(p);
	let f = p - base;
	let i = vec2<i32>(base);
	let top = mix(filled_texel(i.x, i.y), filled_texel(i.x + 1, i.y), f.x);
	let bot = mix(filled_texel(i.x, i.y + 1), filled_texel(i.x + 1, i.y + 1), f.x);
	return vec4<f32>(mix(top, bot, f.y), 1.0);
}

fn backdrop_color(pos: vec2<f32>) -> vec4<f32> {
	if (uniforms.is_dark > 0.5) {
		return vec4<f32>(0.045, 0.048, 0.056, 1.0);
	}
	return vec4<f32>(0.935, 0.94, 0.95, 1.0);
}

fn checker_color(pos: vec2<f32>) -> vec3<f32> {
	let cell = 12.0;
	let gx = floor(pos.x / cell);
	let gy = floor(pos.y / cell);
	let odd = (gx + gy) - floor((gx + gy) * 0.5) * 2.0;
	if (uniforms.is_dark > 0.5) {
		return select(vec3<f32>(0.11, 0.115, 0.13), vec3<f32>(0.16, 0.165, 0.18), odd > 0.5);
	}
	return select(vec3<f32>(0.84, 0.845, 0.86), vec3<f32>(0.92, 0.925, 0.935), odd > 0.5);
}

struct March {
	s: vec2<f32>,
	n: f32,
	hole: f32,
	background: f32,
}

fn hit(s: vec2<f32>, n: f32) -> March {
	return March(s, n, 0.0, 0.0);
}

fn parallax_uv(u: vec2<f32>, o: vec2<f32>) -> March {
	let shift_px = length(o * uniforms.depth_size);
	if (shift_px < 0.01) {
		return hit(u, nearness_sample(u));
	}
	let steps = clamp(i32(ceil(shift_px)), 4, MAX_STEPS);

	var prev_s = u - o * (1.0 - uniforms.focus);
	var prev_n = nearness_sample(prev_s);
	var prev_diff = prev_n - 1.0;
	if (prev_diff >= 0.0) {
		return hit(prev_s, prev_n);
	}
	var s = prev_s;
	for (var i = 1; i <= steps; i = i + 1) {
		let h = 1.0 - f32(i) / f32(steps);
		s = u - o * (h - uniforms.focus);
		let n = nearness_sample(s);
		let diff = n - h;
		if (diff >= 0.0) {
			if (n - prev_n > DISOCCLUSION_JUMP) {
				let away = (prev_s - s) * uniforms.depth_size;
				let len = max(length(away), 1e-4);
				return March(prev_s + away / len * 2.0 / uniforms.depth_size, prev_n, 1.0, prev_n);
			}
			let t = prev_diff / (prev_diff - diff);
			return hit(mix(prev_s, s, t), mix(prev_n, n, t));
		}
		prev_s = s;
		prev_n = n;
		prev_diff = diff;
	}
	return hit(s, prev_n);
}

fn hole_colour(m: March, o: vec2<f32>) -> vec4<f32> {
	let dir = normalize(o * uniforms.depth_size + vec2<f32>(1e-6, 0.0));
	let across = vec2<f32>(-dir.y, dir.x) / uniforms.depth_size;
	let along = dir / uniforms.depth_size;
	var sum = vec4<f32>(0.0);
	var weight = 0.0;
	for (var k = -HOLE_TAPS; k <= HOLE_TAPS; k = k + 1) {
		for (var j = 0; j < 3; j = j + 1) {
			let p = m.s + across * f32(k) * 2.0 - along * f32(j) * 3.0;
			let n = nearness_nearest(p);
			if (n <= m.background + 0.08) {
				let w = 1.0 / (1.0 + abs(f32(k)) * 0.35);
				let c = colour_sample(p);
				sum += vec4<f32>(c.rgb * c.a, c.a) * w;
				weight += w;
			}
		}
	}
	if (weight <= 0.0) {
		let c = colour_sample(m.s);
		return vec4<f32>(c.rgb * c.a, c.a);
	}
	return sum / weight;
}

fn defocused(s: vec2<f32>, n: f32, aspect: f32) -> vec4<f32> {
	let focus = focus_state[0];
	let defocus = smoothstep(0.04, 0.55, abs(n - focus));
	let radius = uniforms.blur * MAX_BLUR * defocus;
	let centre = colour_sample(s);
	let centre_pm = vec4<f32>(centre.rgb * centre.a, centre.a);
	if (radius * uniforms.colour_size.y < 0.5) {
		return centre_pm;
	}
	var sum = centre_pm;
	var weight = 1.0;
	for (var i = 0; i < BLUR_TAPS; i = i + 1) {
		let k = f32(i) + 0.5;
		let r = radius * sqrt(k / f32(BLUR_TAPS));
		let a = k * GOLDEN_ANGLE;
		let tap = s + vec2<f32>(cos(a) / aspect, sin(a)) * r;
		let tap_n = nearness_nearest(tap);
		let sharper_in_front = tap_n > n + 0.08 && abs(tap_n - focus) < abs(n - focus);
		let w = select(1.0, 0.0, sharper_in_front);
		let c = colour_sample(tap);
		sum += vec4<f32>(c.rgb * c.a, c.a) * w;
		weight += w;
	}
	return sum / weight;
}

fn flat_layer(u: vec2<f32>, o: vec2<f32>, aspect: f32, px: vec2<f32>) -> vec4<f32> {
	let is_background = uniforms.layer > 2.5;
	let plane = select((1.0 + uniforms.cutoff) * 0.5, uniforms.cutoff * 0.5, is_background);
	let s = clamp(u - o * (plane - uniforms.focus), vec2<f32>(0.0), vec2<f32>(1.0));
	let n = nearness_sample(s);
	var alpha = 1.0;
	if (uniforms.layer < 1.5) {
		alpha = smoothstep(uniforms.cutoff - 0.03, uniforms.cutoff + 0.03, n);
	}
	if (is_background) {
		if (uniforms.view > 0.5) {
			let rgb = vec3<f32>(0.04 + 0.92 * min(n, uniforms.cutoff));
			return vec4<f32>(clamp(rgb, vec3<f32>(0.0), vec3<f32>(1.0)), 1.0);
		}
		if (uniforms.blur > 0.0 && n < uniforms.cutoff - 0.06) {
			return clamp(defocused(s, n, aspect), vec4<f32>(0.0), vec4<f32>(1.0));
		}
		let c = filled_sample(s);
		return vec4<f32>(clamp(c.rgb, vec3<f32>(0.0), vec3<f32>(1.0)), 1.0);
	}
	let bg = checker_color(px);
	if (alpha <= 0.0) {
		return vec4<f32>(bg, 1.0);
	}
	if (uniforms.view > 0.5) {
		let rgb = clamp(vec3<f32>(0.04 + 0.92 * n), vec3<f32>(0.0), vec3<f32>(1.0));
		return vec4<f32>(mix(bg, rgb, alpha), 1.0);
	}
	var fg = vec4<f32>(0.0);
	if (uniforms.blur > 0.0) {
		fg = clamp(defocused(s, n, aspect), vec4<f32>(0.0), vec4<f32>(1.0)) * alpha;
	} else {
		let c = colour_sample(s);
		let a = clamp(c.a, 0.0, 1.0) * alpha;
		fg = vec4<f32>(clamp(c.rgb, vec3<f32>(0.0), vec3<f32>(1.0)) * a, a);
	}
	return vec4<f32>(fg.rgb + bg * (1.0 - fg.a), 1.0);
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	let uv = (in.pos.xy / max(uniforms.resolution, vec2<f32>(1.0))) * uniforms.fit_scale + uniforms.fit_offset;
	if (any(uv < vec2<f32>(0.0)) || any(uv > vec2<f32>(1.0))) {
		return backdrop_color(in.pos.xy);
	}
	if (uniforms.has_result < 0.5) {
		let c = colour_sample(uv);
		return vec4<f32>(c.rgb, 1.0);
	}
	let aspect = uniforms.colour_size.x / max(uniforms.colour_size.y, 1.0);
	let o = -uniforms.pointer * uniforms.strength * vec2<f32>(1.0 / aspect, 1.0);
	let u = vec2<f32>(0.5) + (uv - vec2<f32>(0.5)) * uniforms.zoom;

	if (uniforms.layer > 0.5) {
		return flat_layer(u, o, aspect, in.pos.xy);
	}

	let m = parallax_uv(u, o);
	let s = m.s;
	let n = m.n;
	if (uniforms.view > 0.5) {
		let rgb = vec3<f32>(0.04 + 0.92 * select(n, m.background, m.hole > 0.5));
		return vec4<f32>(clamp(rgb, vec3<f32>(0.0), vec3<f32>(1.0)), 1.0);
	}
	var outCol = vec4<f32>(0.0);
	if (m.hole > 0.5) {
		outCol = clamp(hole_colour(m, o), vec4<f32>(0.0), vec4<f32>(1.0));
	} else if (uniforms.blur > 0.0) {
		outCol = clamp(defocused(s, n, aspect), vec4<f32>(0.0), vec4<f32>(1.0));
	} else {
		let c = colour_sample(s);
		let a = clamp(c.a, 0.0, 1.0);
		outCol = vec4<f32>(clamp(c.rgb, vec3<f32>(0.0), vec3<f32>(1.0)) * a, a);
	}
	let bg = backdrop_color(in.pos.xy).rgb;
	return vec4<f32>(outCol.rgb + bg * (1.0 - outCol.a), 1.0);
}
`
