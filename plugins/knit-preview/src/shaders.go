//go:build wasip1 && wasm

package main

const knitWGSL = `
struct KnitUniforms {
	viewProj: mat4x4<f32>,
	camPos: vec4<f32>,
	lightDir: vec4<f32>,
	grid: vec4<f32>,
	knitState: vec4<f32>,
	foldParams: vec4<f32>,
	styleParams: vec4<f32>,
	elasticParams: vec4<f32>,
	pullTip: vec4<f32>,
	backdrop: vec4<f32>,
}

@group(0) @binding(0) var<uniform> u: KnitUniforms;

struct VertexIn {
	@location(0) uv: vec2<f32>,
	@location(1) instA: vec4<f32>,
	@location(2) instB: vec4<f32>,
}

struct VertexOut {
	@builtin(position) pos: vec4<f32>,
	@location(0) worldPos: vec3<f32>,
	@location(1) worldNorm: vec3<f32>,
	@location(2) worldTan: vec3<f32>,
	@location(3) color: vec3<f32>,
	@location(4) stitchMeta: vec4<f32>,
	@location(5) tubeUV: vec2<f32>,
	@location(6) aoAndFold: vec2<f32>,
}

fn evalLoopCenter(p: f32, ampX: f32, ampY: f32, ampZ: f32, cellW: f32, cellH: f32, waveMix: f32) -> vec3<f32> {
	let t = p * 6.28318530718;
	let xLoop = (p - 0.5) + ampX * sin(2.0 * t);
	let yLoop = -ampY * cos(t);
	let zLoop = -ampZ * cos(2.0 * t);
	let xWave = (p - 0.5);
	let yWave = -0.44 * cos(t);
	let zWave = 0.06 * sin(2.0 * t);
	let x = mix(xLoop, xWave, waveMix) * cellW;
	let y = mix(yLoop, yWave, waveMix) * cellH;
	let z = mix(zLoop, zWave, waveMix) * cellH;
	return vec3<f32>(x, y, z);
}

fn evalFoldPoint(pt: vec3<f32>, foldAmt: f32, halfW: f32, halfH: f32) -> vec4<f32> {
	if (foldAmt <= 0.001) {
		return vec4<f32>(pt, 0.0);
	}
	let axisAngle = 0.68;
	let n = vec2<f32>(cos(axisAngle), sin(axisAngle));
	let t = vec2<f32>(-sin(axisAngle), cos(axisAngle));
	let pivot = vec2<f32>(-halfW * mix(1.05, 0.14, foldAmt), -halfH * mix(1.05, 0.02, foldAmt));
	let rel = pt.xy - pivot;
	let d = dot(rel, n);
	let proj = dot(rel, t);
	if (d >= 0.0) {
		let crease = exp(-d * d * 0.24) * foldAmt * 0.34;
		return vec4<f32>(pt, crease);
	}
	let bendR = mix(1.65, 0.62, clamp(foldAmt, 0.0, 1.0));
	let s = -d;
	let maxArc = 3.14159265 * bendR;
	var foldedXY = pt.xy;
	var foldedZ = pt.z;
	if (s <= maxArc) {
		let ang = s / bendR;
		let distN = -sin(ang) * bendR;
		let liftZ = (1.0 - cos(ang)) * bendR;
		let radOff = pt.z * cos(ang);
		foldedXY = pivot + t * proj + n * (distN - pt.z * sin(ang));
		foldedZ = liftZ + radOff;
	} else {
		let extra = s - maxArc;
		foldedXY = pivot + t * proj + n * extra;
		foldedZ = 2.0 * bendR - pt.z;
	}
	let shade = smoothstep(0.0, 1.6, s) * 0.18 * foldAmt;
	return vec4<f32>(foldedXY, foldedZ, shade);
}

fn rotateXY(v: vec3<f32>, yaw: f32, pitch: f32) -> vec3<f32> {
	let cy = cos(yaw);
	let sy = sin(yaw);
	let rx = vec3<f32>(v.x * cy + v.z * sy, v.y, -v.x * sy + v.z * cy);
	let cp = cos(pitch);
	let sp = sin(pitch);
	return vec3<f32>(rx.x, rx.y * cp - rx.z * sp, rx.y * sp + rx.z * cp);
}

@vertex
fn vs_main(in: VertexIn) -> VertexOut {
	let cols = max(u.grid.x, 1.0);
	let rows = max(u.grid.y, 1.0);
	let cellW = u.grid.z;
	let cellH = u.grid.w;

	let col = in.instA.x;
	let row = in.instA.y;
	let stitchIdx = in.instA.z;
	let way = in.instA.w;
	let baseCol = in.instB.rgb;
	let seed = in.instB.w;

	let unravelHead = u.knitState.x;
	let highlightEnd = u.knitState.y;
	let tubeRad = u.knitState.z;
	let yaw = u.foldParams.y;
	let pitch = u.foldParams.z;
	let foldAmt = u.foldParams.x;
	let waveMix = u.foldParams.w;

	let ampX = u.elasticParams.x;
	let ampY = u.elasticParams.y;
	let ampZ = u.elasticParams.z;
	let stretchY = u.elasticParams.w;

	let halfW = cols * cellW * 0.5;
	let halfH = rows * cellH * 0.5;

	let uRaw = in.uv.x;
	let v = in.uv.y;
	let uPath = select(1.0 - uRaw, uRaw, way > 0.0);

	var centerBase = vec3<f32>(
		(col + 0.5) * cellW - halfW,
		halfH - (row + 0.5) * cellH,
		0.0
	);
	centerBase.y = centerBase.y * stretchY;

	let p0 = evalLoopCenter(uRaw, ampX, ampY, ampZ, cellW, cellH * stretchY, waveMix);
	let eps = 0.008;
	let p1 = evalLoopCenter(min(1.0, uRaw + eps), ampX, ampY, ampZ, cellW, cellH * stretchY, waveMix);
	let pM = evalLoopCenter(max(0.0, uRaw - eps), ampX, ampY, ampZ, cellW, cellH * stretchY, waveMix);
	var lp = centerBase + p0;
	var lt = normalize(p1 - pM);

	let nGlobal = stitchIdx + uPath;
	var unravelBlend = 0.0;
	var hidden = 0.0;

	if (unravelHead > 0.001 && nGlobal < unravelHead) {
		let distBehind = unravelHead - nGlobal;
		unravelBlend = smoothstep(0.0, 0.9, distBehind);
		let pullDir = normalize(u.pullTip.xyz - lp + vec3<f32>(0.001, 0.0, 0.0));
		let straightPos = lp + pullDir * (distBehind * cellW * 0.25);
		lp = mix(lp, straightPos, unravelBlend * 0.55);
		lt = normalize(mix(lt, pullDir, unravelBlend));
		if (distBehind > 0.88) {
			hidden = 1.0;
		}
	}

	let upRef = select(vec3<f32>(0.0, 0.0, 1.0), vec3<f32>(0.0, 1.0, 0.0), abs(lt.z) > 0.86);
	let binorm = normalize(cross(lt, upRef));
	let normFrame = normalize(cross(binorm, lt));

	let phi = v * 6.28318530718;
	let arcCoord = (col + uRaw) * 2.0 + row * 1.3333;
	let plyWave = cos(3.0 * phi + arcCoord * 8.2);
	let radMod = tubeRad * (1.0 + 0.14 * plyWave * (1.0 - u.styleParams.x * 0.72));
	let radial = normFrame * cos(phi) + binorm * sin(phi);

	var posLocal = lp + radial * radMod;
	var normLocal = normalize(radial);
	var tanLocal = lt;

	if (hidden > 0.5) {
		posLocal = vec3<f32>(0.0, -9999.0, 0.0);
	}

	let f0 = evalFoldPoint(posLocal, foldAmt, halfW, halfH);
	let fT = evalFoldPoint(posLocal + tanLocal * 0.03, foldAmt, halfW, halfH);
	let fN = evalFoldPoint(posLocal + normLocal * 0.03, foldAmt, halfW, halfH);
	let foldedPos = f0.xyz;
	let foldedTan = normalize(fT.xyz - foldedPos);
	let foldedNorm = normalize(fN.xyz - foldedPos);

	let worldPos = rotateXY(foldedPos, yaw, pitch);
	let worldNorm = normalize(rotateXY(foldedNorm, yaw, pitch));
	let worldTan = normalize(rotateXY(foldedTan, yaw, pitch));

	let zNorm = clamp((p0.z / max(ampZ * cellH, 0.001)) * 0.5 + 0.5, 0.0, 1.0);
	let valleyAO = mix(0.46, 1.0, zNorm);
	let pinchDist = abs(abs(uRaw - 0.5) - 0.25) * 4.0;
	let crossAO = mix(0.76, 1.0, smoothstep(0.0, 0.65, pinchDist));
	let foldAO = 1.0 - f0.w;
	let stitchAO = mix(valleyAO * crossAO, 1.0, unravelBlend) * foldAO;

	var isHi = 0.0;
	if (highlightEnd >= 0.0 && stitchIdx <= highlightEnd + 0.01) {
		isHi = 1.0;
	}
	if (highlightEnd < -1.5) {
		let targetIdx = -highlightEnd - 2.0;
		if (abs(stitchIdx - targetIdx) < 0.25) {
			isHi = 1.0;
		}
	}

	var out: VertexOut;
	out.pos = u.viewProj * vec4<f32>(worldPos, 1.0);
	if (hidden > 0.5) {
		out.pos = vec4<f32>(0.0, 0.0, 2.0, 1.0);
	}
	out.worldPos = worldPos;
	out.worldNorm = worldNorm;
	out.worldTan = worldTan;
	out.color = baseCol;
	out.stitchMeta = vec4<f32>(isHi, stitchIdx, unravelBlend, seed);
	out.tubeUV = vec2<f32>(arcCoord, v);
	out.aoAndFold = vec2<f32>(stitchAO, unravelBlend);
	return out;
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	let N = normalize(in.worldNorm);
	let T = normalize(in.worldTan);
	let V = normalize(u.camPos.xyz - in.worldPos);
	let L = normalize(u.lightDir.xyz);
	let H = normalize(L + V);

	let wireBlend = u.styleParams.x;
	let lampBoost = u.styleParams.y;
	let isPathDim = u.styleParams.z;
	let bgCol = u.backdrop.rgb;

	let ndv = clamp(abs(dot(N, V)), 0.0, 1.0);

	let phi = in.tubeUV.y * 6.28318530718;
	let s = in.tubeUV.x;
	let plyPhase = 3.0 * phi + s * 8.2;
	let plyGroove = 0.5 + 0.5 * cos(plyPhase);
	let plySlope = -sin(plyPhase);

	let hairPhase = 24.0 * phi + s * 62.0 + sin(s * 7.0 + phi * 3.0) * 1.4;
	let hairGroove = 0.5 + 0.5 * sin(hairPhase);
	let hairSlope = cos(hairPhase);

	let B = normalize(cross(N, T));
	let runs = normalize(T + B * 0.42);
	let Np = normalize(N + B * (plySlope * 0.30 + hairSlope * 0.14));

	let isHi = in.stitchMeta.x;
	let seed = in.stitchMeta.w;
	let lum = dot(in.color, vec3<f32>(0.299, 0.587, 0.114));

	var baseRGB = in.color * (0.94 + seed * 0.10);
	let plyShade = mix(0.64, 1.12, pow(plyGroove, 0.60));
	let hairShade = mix(0.84, 1.10, hairGroove);

	let ndlWrap = clamp((dot(Np, L) + 0.54) / 1.54, 0.0, 1.0);
	let along = dot(runs, H);
	let faces = max(dot(Np, H), 0.0);
	let specExp = mix(mix(3.6, 7.2, lampBoost), 5.0, lum);
	let aniso = pow(max(1.0 - along * along, 0.0), specExp) * faces * faces;

	let backRim = pow(1.0 - ndv, 2.2) * (0.34 + 0.44 * lum);
	let ao = clamp(in.aoAndFold.x, 0.28, 1.0);
	let shadowTerm = mix(0.28, 1.0, ndlWrap);

	var litRGB = baseRGB * plyShade * hairShade * shadowTerm * ao;
	litRGB += mix(vec3<f32>(1.0), baseRGB, 0.45) * aniso * (0.18 + 0.20 * lampBoost) * ao;
	litRGB += (baseRGB * 0.52 + vec3<f32>(0.07)) * backRim * ao;

	if (isHi > 0.5 && wireBlend < 0.5) {
		litRGB = mix(litRGB, vec3<f32>(0.36, 0.62, 1.0), 0.35);
	}

	let camDist = length(u.camPos.xyz - in.worldPos);
	let farBoost = smoothstep(8.0, 22.0, camDist);
	let edgeWidth = mix(0.32, 0.68, farBoost);
	let silEdge = 1.0 - smoothstep(edgeWidth * 0.25, edgeWidth, ndv);
	let plyLine = (1.0 - smoothstep(0.0, 0.16, abs(cos(plyPhase * 0.5)))) * 0.48 * (1.0 - farBoost * 0.65);

	let brightGray = mix(0.46, 0.96, pow(lum, 0.62));
	var wireStroke = vec3<f32>(brightGray);
	var wireFill = bgCol * 1.05;
	var wireAlpha = silEdge * 0.98 + plyLine * (0.58 + lum * 0.22);

	if (farBoost > 0.15) {
		let tint = mix(0.06, 0.22, pow(lum, 0.65));
		wireFill = mix(wireFill, vec3<f32>(tint), farBoost * 0.48);
		wireAlpha = max(silEdge * 1.0, farBoost * (0.20 + lum * 0.40));
	}
	if (isPathDim > 0.5) {
		let mutedGray = mix(0.38, 0.94, pow(lum, 0.65));
		wireStroke = vec3<f32>(mutedGray);
		wireAlpha = max(silEdge * 0.96, farBoost * (0.24 + lum * 0.46));
	}
	if (isHi > 0.5) {
		wireStroke = vec3<f32>(0.36, 0.65, 1.0);
		wireFill = mix(wireFill, vec3<f32>(0.08, 0.18, 0.36), farBoost * 0.80);
		wireAlpha = max(silEdge * 1.0 + plyLine * 0.62, farBoost * 0.62);
	}

	let wireCol = mix(wireFill, wireStroke, clamp(wireAlpha, 0.0, 1.0));
	var finalRGB = mix(litRGB, wireCol, wireBlend);
	finalRGB = clamp(finalRGB, vec3<f32>(0.0), vec3<f32>(1.0));
	return vec4<f32>(finalRGB, 1.0);
}
`

const ropeWGSL = `
struct RopeUniforms {
	viewProj: mat4x4<f32>,
	camPos: vec4<f32>,
	lightDir: vec4<f32>,
	style: vec4<f32>,
	backdrop: vec4<f32>,
	params: vec4<f32>,
}

@group(0) @binding(0) var<uniform> u: RopeUniforms;

struct VertexIn {
	@location(0) uv: vec2<f32>,
	@location(1) pPrev: vec4<f32>,
	@location(2) p0: vec4<f32>,
	@location(3) p1: vec4<f32>,
	@location(4) pNext: vec4<f32>,
	@location(5) col0: vec4<f32>,
	@location(6) col1: vec4<f32>,
}

struct VertexOut {
	@builtin(position) pos: vec4<f32>,
	@location(0) worldPos: vec3<f32>,
	@location(1) worldNorm: vec3<f32>,
	@location(2) worldTan: vec3<f32>,
	@location(3) color: vec3<f32>,
	@location(4) tubeUV: vec2<f32>,
	@location(5) aoVal: f32,
}

fn catmull(p0: vec3<f32>, p1: vec3<f32>, p2: vec3<f32>, p3: vec3<f32>, t: f32) -> vec3<f32> {
	let t2 = t * t;
	let t3 = t2 * t;
	return 0.5 * (
		(2.0 * p1) +
		(-p0 + p2) * t +
		(2.0 * p0 - 5.0 * p1 + 4.0 * p2 - p3) * t2 +
		(-p0 + 3.0 * p1 - 3.0 * p2 + p3) * t3
	);
}

fn catmullTang(p0: vec3<f32>, p1: vec3<f32>, p2: vec3<f32>, p3: vec3<f32>, t: f32) -> vec3<f32> {
	let t2 = t * t;
	return 0.5 * (
		(-p0 + p2) +
		2.0 * (2.0 * p0 - 5.0 * p1 + 4.0 * p2 - p3) * t +
		3.0 * (-p0 + 3.0 * p1 - 3.0 * p2 + p3) * t2
	);
}

fn rotateXY(v: vec3<f32>, yaw: f32, pitch: f32) -> vec3<f32> {
	let cy = cos(yaw);
	let sy = sin(yaw);
	let rx = vec3<f32>(v.x * cy + v.z * sy, v.y, -v.x * sy + v.z * cy);
	let cp = cos(pitch);
	let sp = sin(pitch);
	return vec3<f32>(rx.x, rx.y * cp - rx.z * sp, rx.y * sp + rx.z * cp);
}

@vertex
fn vs_main(in: VertexIn) -> VertexOut {
	let t = in.uv.x;
	let v = in.uv.y;
	let pt = catmull(in.pPrev.xyz, in.p0.xyz, in.p1.xyz, in.pNext.xyz, t);
	var rawTang = catmullTang(in.pPrev.xyz, in.p0.xyz, in.p1.xyz, in.pNext.xyz, t);
	if (dot(rawTang, rawTang) < 1e-6) {
		rawTang = vec3<f32>(1.0, 0.0, 0.0);
	}
	let tang = normalize(rawTang);
	let upRef = select(vec3<f32>(0.0, 0.0, 1.0), vec3<f32>(0.0, 1.0, 0.0), abs(tang.z) > 0.85);
	let binorm = normalize(cross(tang, upRef));
	let normFrame = normalize(cross(binorm, tang));

	let phi = v * 6.28318530718;
	let s = mix(in.pPrev.w, in.p0.w, t);
	let radBase = u.style.y * in.p1.w;
	let rad = radBase * (1.0 + 0.14 * cos(3.0 * phi + s * 8.2) * (1.0 - u.style.x * 0.72));
	let radial = normFrame * cos(phi) + binorm * sin(phi);

	let yaw = u.style.z;
	let pitch = u.style.w;
	let wp = rotateXY(pt + radial * rad, yaw, pitch);
	let wn = normalize(rotateXY(radial, yaw, pitch));
	let wt = normalize(rotateXY(tang, yaw, pitch));

	var out: VertexOut;
	out.pos = u.viewProj * vec4<f32>(wp, 1.0);
	out.worldPos = wp;
	out.worldNorm = wn;
	out.worldTan = wt;
	out.color = mix(in.col0.rgb, in.col1.rgb, t);
	out.tubeUV = vec2<f32>(s, v);
	out.aoVal = in.col0.w;
	return out;
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	let N = normalize(in.worldNorm);
	let T = normalize(in.worldTan);
	let V = normalize(u.camPos.xyz - in.worldPos);
	let L = normalize(u.lightDir.xyz);
	let H = normalize(L + V);
	let ndv = clamp(abs(dot(N, V)), 0.0, 1.0);

	let phi = in.tubeUV.y * 6.28318530718;
	let s = in.tubeUV.x;
	let plyPhase = 3.0 * phi + s * 8.2;
	let plyGroove = 0.5 + 0.5 * cos(plyPhase);
	let plySlope = -sin(plyPhase);
	let hairPhase = 24.0 * phi + s * 62.0 + sin(s * 7.0 + phi * 3.0) * 1.4;
	let hairGroove = 0.5 + 0.5 * sin(hairPhase);
	let hairSlope = cos(hairPhase);
	let B = normalize(cross(N, T));
	let runs = normalize(T + B * 0.42);
	let Np = normalize(N + B * (plySlope * 0.30 + hairSlope * 0.14));

	let baseRGB = in.color;
	let lum = dot(baseRGB, vec3<f32>(0.299, 0.587, 0.114));
	let ndlWrap = clamp((dot(Np, L) + 0.54) / 1.54, 0.0, 1.0);
	let along = dot(runs, H);
	let faces = max(dot(Np, H), 0.0);
	let lampBoost = u.params.x;
	let aniso = pow(max(1.0 - along * along, 0.0), mix(mix(3.6, 7.2, lampBoost), 5.0, lum)) * faces * faces;
	let backRim = pow(1.0 - ndv, 2.2) * (0.34 + 0.44 * lum);
	let litRGB = baseRGB * mix(0.64, 1.12, pow(plyGroove, 0.60)) * mix(0.84, 1.10, hairGroove) * mix(0.28, 1.0, ndlWrap) * in.aoVal
		+ mix(vec3<f32>(1.0), baseRGB, 0.45) * aniso * (0.18 + 0.20 * lampBoost) * in.aoVal
		+ (baseRGB * 0.52 + vec3<f32>(0.07)) * backRim * in.aoVal;

	let silEdge = 1.0 - smoothstep(0.14, 0.38, ndv);
	let plyLine = (1.0 - smoothstep(0.0, 0.16, abs(cos(plyPhase * 0.5)))) * 0.45;
	var wireTint = vec3<f32>(mix(0.46, 0.94, pow(lum, 0.62)));
	var wireAmt = clamp(silEdge + plyLine, 0.0, 1.0);
	if (u.params.y > 0.5) {
		wireTint = vec3<f32>(0.36, 0.65, 1.0);
		wireAmt = max(wireAmt, 0.55);
	}
	let wireCol = mix(u.backdrop.rgb * 1.04, wireTint, wireAmt);
	let finalRGB = mix(litRGB, wireCol, u.style.x);
	return vec4<f32>(clamp(finalRGB, vec3<f32>(0.0), vec3<f32>(1.0)), 1.0);
}
`

const yarnWGSL = `
struct YarnUniforms {
	viewProj: mat4x4<f32>,
	camPos: vec4<f32>,
	lightDir: vec4<f32>,
	yarnColor: vec4<f32>,
	stageParams: vec4<f32>,
	lampParams: vec4<f32>,
	backdrop: vec4<f32>,
}

@group(0) @binding(0) var<uniform> u: YarnUniforms;

struct VertexIn {
	@location(0) uv: vec2<f32>,
	@location(1) instPly: vec4<f32>,
}

struct VertexOut {
	@builtin(position) pos: vec4<f32>,
	@location(0) worldPos: vec3<f32>,
	@location(1) worldNorm: vec3<f32>,
	@location(2) worldTan: vec3<f32>,
	@location(3) tubeUV: vec2<f32>,
	@location(4) plyMeta: vec4<f32>,
}

fn evalPlyCenter(xNorm: f32, plyIdx: f32, phase: f32) -> vec3<f32> {
	let halfLen = 5.4;
	let x = xNorm * halfLen;
	let twist = 4.65;
	let ang = x * twist * 0.28 + plyIdx * 2.0943951 + phase;
	let orbitR = 0.265;
	return vec3<f32>(x, sin(ang) * orbitR, cos(ang) * orbitR);
}

@vertex
fn vs_main(in: VertexIn) -> VertexOut {
	let uT = in.uv.x;
	let v = in.uv.y;
	let plyIdx = in.instPly.x;
	let phase = u.stageParams.w;

	let xNorm = uT * 2.0 - 1.0;
	let pt = evalPlyCenter(xNorm, plyIdx, phase);
	let pN = evalPlyCenter(min(1.0, xNorm + 0.004), plyIdx, phase);
	let pP = evalPlyCenter(max(-1.0, xNorm - 0.004), plyIdx, phase);
	let tang = normalize(pN - pP);
	let upRef = vec3<f32>(0.0, 0.0, 1.0);
	let binorm = normalize(cross(tang, upRef));
	let normFrame = normalize(cross(binorm, tang));

	let phi = v * 6.28318530718;
	let plyR = 0.268;
	let radial = normFrame * cos(phi) + binorm * sin(phi);
	let wp = pt + radial * plyR;

	var out: VertexOut;
	out.pos = u.viewProj * vec4<f32>(wp, 1.0);
	out.worldPos = wp;
	out.worldNorm = normalize(radial);
	out.worldTan = tang;
	out.tubeUV = vec2<f32>(uT * 18.0, v);
	out.plyMeta = vec4<f32>(plyIdx, xNorm, 0.0, 0.0);
	return out;
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	let N = normalize(in.worldNorm);
	let T = normalize(in.worldTan);
	let V = normalize(u.camPos.xyz - in.worldPos);
	let ndv = clamp(abs(dot(N, V)), 0.0, 1.0);

	let solidBlend = u.stageParams.x;
	let plyVis = u.stageParams.y;
	let hairsVis = u.stageParams.z;
	let bgCol = u.backdrop.rgb;

	let lampPos = u.lampParams.xyz;
	let lampOn = u.lampParams.w;
	let L = normalize(mix(u.lightDir.xyz, lampPos - in.worldPos, lampOn));
	let H = normalize(L + V);

	let phi = in.tubeUV.y * 6.28318530718;
	let s = in.tubeUV.x;
	let hairPhase = 48.0 * phi + s * 10.6 + sin(s * 2.8 + phi * 5.0) * 1.8;
	let hairWave = 0.5 + 0.5 * sin(hairPhase);
	let fineNoise = 0.5 + 0.5 * sin(hairPhase * 2.3 + s * 19.0);
	let B = normalize(cross(N, T));
	let runs = normalize(T + B * 0.46);
	let Np = normalize(N + B * (cos(hairPhase) * 0.20 + cos(hairPhase * 2.3) * 0.09));

	let baseRGB = u.yarnColor.rgb;
	let lum = dot(baseRGB, vec3<f32>(0.299, 0.587, 0.114));
	let distToLamp = length(in.worldPos - lampPos);
	let lampFalloff = mix(1.0, 1.0 / (1.0 + distToLamp * distToLamp * 0.07), lampOn);

	let ndlWrap = clamp((dot(Np, L) + 0.48) / 1.48, 0.0, 1.0);
	let along = dot(runs, H);
	let faces = max(dot(Np, H), 0.0);
	let bright = pow(max(1.0 - along * along, 0.0), mix(mix(3.8, 6.2, lampOn), 5.0, lum)) * faces * faces;

	var solidCol = baseRGB * mix(0.72, 1.12, hairWave * 0.65 + fineNoise * 0.35) * mix(0.24, 1.0, ndlWrap) * lampFalloff;
	solidCol += mix(vec3<f32>(1.0), baseRGB, 0.42) * bright * (0.28 + 0.30 * lampOn) * lampFalloff;
	solidCol += vec3<f32>(0.11) * pow(1.0 - ndv, 2.4) * (0.45 + 0.55 * lampFalloff);

	let silLine = (1.0 - smoothstep(0.08, 0.36, ndv)) * plyVis;
	let wireCol = mix(bgCol, vec3<f32>(0.94) * mix(1.0, 0.42, hairsVis * 0.55), clamp(silLine, 0.0, 1.0));

	if (solidBlend < 0.001 && silLine < 0.02) {
		return vec4<f32>(bgCol, 1.0);
	}
	let outCol = mix(wireCol, solidCol, solidBlend);
	return vec4<f32>(clamp(outCol, vec3<f32>(0.0), vec3<f32>(1.0)), 1.0);
}
`

const hairWGSL = `
struct HairUniforms {
	viewProj: mat4x4<f32>,
	camPos: vec4<f32>,
	lightDir: vec4<f32>,
	grid: vec4<f32>,
	modeParams: vec4<f32>,
	lampParams: vec4<f32>,
	colorParams: vec4<f32>,
}

@group(0) @binding(0) var<uniform> u: HairUniforms;

struct VertexIn {
	@location(0) ts: vec2<f32>,
	@location(1) instA: vec4<f32>,
	@location(2) instB: vec4<f32>,
}

struct VertexOut {
	@builtin(position) pos: vec4<f32>,
	@location(0) worldPos: vec3<f32>,
	@location(1) tangent: vec3<f32>,
	@location(2) meta: vec4<f32>,
}

fn evalLoop(p: f32, cellW: f32, cellH: f32) -> vec3<f32> {
	let t = p * 6.28318530718;
	return vec3<f32>(
		((p - 0.5) + 0.27 * sin(2.0 * t)) * cellW,
		(-0.72 * cos(t)) * cellH,
		(-0.23 * cos(2.0 * t)) * cellH
	);
}

fn evalFold(pt: vec3<f32>, foldAmt: f32, halfW: f32, halfH: f32) -> vec3<f32> {
	if (foldAmt <= 0.001) {
		return pt;
	}
	let axisAngle = 0.68;
	let n = vec2<f32>(cos(axisAngle), sin(axisAngle));
	let t = vec2<f32>(-sin(axisAngle), cos(axisAngle));
	let pivot = vec2<f32>(-halfW * mix(1.05, 0.14, foldAmt), -halfH * mix(1.05, 0.02, foldAmt));
	let rel = pt.xy - pivot;
	let d = dot(rel, n);
	let proj = dot(rel, t);
	if (d >= 0.0) {
		return pt;
	}
	let bendR = mix(1.65, 0.62, clamp(foldAmt, 0.0, 1.0));
	let s = -d;
	let maxArc = 3.14159265 * bendR;
	if (s <= maxArc) {
		let ang = s / bendR;
		return vec3<f32>(pivot + t * proj + n * (-sin(ang) * bendR - pt.z * sin(ang)), (1.0 - cos(ang)) * bendR + pt.z * cos(ang));
	}
	return vec3<f32>(pivot + t * proj + n * (s - maxArc), 2.0 * bendR - pt.z);
}

fn rotateXY(v: vec3<f32>, yaw: f32, pitch: f32) -> vec3<f32> {
	let cy = cos(yaw);
	let sy = sin(yaw);
	let rx = vec3<f32>(v.x * cy + v.z * sy, v.y, -v.x * sy + v.z * cy);
	let cp = cos(pitch);
	let sp = sin(pitch);
	return vec3<f32>(rx.x, rx.y * cp - rx.z * sp, rx.y * sp + rx.z * cp);
}

fn evalPlyPoint(xNorm: f32, plyIdx: f32, phase: f32) -> vec3<f32> {
	let x = xNorm * 5.4;
	let ang = x * 4.65 * 0.28 + plyIdx * 2.0943951 + phase;
	return vec3<f32>(x, sin(ang) * 0.265, cos(ang) * 0.265);
}

@vertex
fn vs_main(in: VertexIn) -> VertexOut {
	let t = in.ts.x;
	let side = in.ts.y;
	let isMacro = u.modeParams.x;

	var wp = vec3<f32>(0.0, -9999.0, 0.0);
	var tang = vec3<f32>(1.0, 0.0, 0.0);
	var alpha = 0.0;
	var hero = 0.0;
	var isFluff = 0.0;
	var lum = 0.5;

	if (isMacro < 0.5) {
		let cols = max(u.grid.x, 1.0);
		let rows = max(u.grid.y, 1.0);
		let cellW = u.grid.z;
		let cellH = u.grid.w;
		let col = in.instA.x;
		let row = in.instA.y;
		let stitchIdx = in.instA.z;
		let uPos = in.instA.w;
		let phi = in.instB.x;
		let hLen = in.instB.y * cellW * u.modeParams.w;
		lum = in.instB.z;
		let seed = in.instB.w;
		let unravelHead = u.modeParams.y;
		let foldAmt = u.modeParams.z;
		let yaw = u.lampParams.x;
		let pitch = u.lampParams.y;

		if (stitchIdx >= unravelHead && u.modeParams.w > 0.01) {
			let halfW = cols * cellW * 0.5;
			let halfH = rows * cellH * 0.5;
			let base = vec3<f32>((col + 0.5) * cellW - halfW, halfH - (row + 0.5) * cellH, 0.0);
			let lp = base + evalLoop(uPos, cellW, cellH);
			let lT = normalize(evalLoop(min(1.0, uPos + 0.02), cellW, cellH) - evalLoop(max(0.0, uPos - 0.02), cellW, cellH));
			let upRef = select(vec3<f32>(0.0, 0.0, 1.0), vec3<f32>(0.0, 1.0, 0.0), abs(lT.z) > 0.85);
			let bN = normalize(cross(lT, upRef));
			let nF = normalize(cross(bN, lT));
			let radDir = normalize(nF * cos(phi) + bN * sin(phi));
			let curveDir = normalize(radDir + lT * (seed - 0.5) * 1.15);
			let pLocal = lp + radDir * (cellW * 0.12) + curveDir * (t * hLen) + lT * (t * t * hLen * 0.35 * sin(seed * 19.0));
			let fPos = evalFold(pLocal, foldAmt, halfW, halfH);
			wp = rotateXY(fPos, yaw, pitch);
			tang = normalize(rotateXY(curveDir, yaw, pitch));
			let viewDir = normalize(u.camPos.xyz - wp);
			let perp = normalize(cross(tang, viewDir));
			let width = mix(cellW * 0.014, cellW * 0.004, t);
			wp += perp * (side * width);
			alpha = (1.0 - t * t) * 0.42 * min(u.modeParams.w, 1.2);
			isFluff = 1.0;
		}
	} else {
		let hairsVis = u.modeParams.y;
		let fluffVis = u.modeParams.z;
		let phase = u.modeParams.w;
		isFluff = in.instB.y;

		if (isFluff < 0.5) {
			if (hairsVis > 0.01) {
				let plyIdx = in.instA.x;
				let baseAng = in.instA.y;
				let radScale = in.instA.z;
				hero = in.instA.w;
				let xNorm = t * 2.0 - 1.0;
				let pt = evalPlyPoint(xNorm, plyIdx, phase);
				let pN = evalPlyPoint(min(1.0, xNorm + 0.005), plyIdx, phase);
				let pP = evalPlyPoint(max(-1.0, xNorm - 0.005), plyIdx, phase);
				let pTan = normalize(pN - pP);
				let bN = normalize(cross(pTan, vec3<f32>(0.0, 0.0, 1.0)));
				let nF = normalize(cross(bN, pTan));
				let twistAng = baseAng + xNorm * 4.2 + in.instB.x;
				let radial = nF * cos(twistAng) + bN * sin(twistAng);
				let rPly = 0.278 * radScale;
				wp = pt + radial * rPly;
				let xNext = min(1.0, xNorm + 0.015);
				let pNext = evalPlyPoint(xNext, plyIdx, phase);
				let pN2 = evalPlyPoint(min(1.0, xNext + 0.005), plyIdx, phase);
				let pTan2 = normalize(pN2 - pt);
				let bN2 = normalize(cross(pTan2, vec3<f32>(0.0, 0.0, 1.0)));
				let nF2 = normalize(cross(bN2, pTan2));
				let twistAngN = baseAng + xNext * 4.2 + in.instB.x;
				let rN = nF2 * cos(twistAngN) + bN2 * sin(twistAngN);
				tang = normalize((pNext + rN * rPly) - wp);
				let viewDir = normalize(u.camPos.xyz - wp);
				let perp = normalize(cross(tang, viewDir));
				let width = select(0.0065, 0.016, hero > 0.5);
				wp += perp * (side * width);
				alpha = hairsVis * select(0.78, 1.0, hero > 0.5);
			}
		} else {
			if (fluffVis > 0.01) {
				let xNorm = in.instA.x;
				let ang = in.instA.y;
				let length = in.instA.z * 1.35;
				let curl = in.instA.w;
				let slant = in.instB.x;
				let thickness = in.instB.z;
				let plyIdx = floor(in.instB.w * 3.0);
				let root = evalPlyPoint(xNorm, plyIdx, phase);
				let radDir = normalize(vec3<f32>(0.0, sin(ang), cos(ang)));
				let sway = vec3<f32>(slant * 0.45 + sin(t * 2.4 + ang) * 0.22 * curl, cos(t * 1.9 + xNorm * 5.0) * 0.14 * curl, sin(t * 1.5) * 0.10);
				let startPt = root + radDir * 0.268;
				let endDir = normalize(radDir + vec3<f32>(slant * 0.65, 0.0, 0.0));
				wp = startPt + endDir * (t * length) + sway * (t * t * length * 0.55);
				tang = normalize(endDir + sway * t * 0.8);
				let viewDir = normalize(u.camPos.xyz - wp);
				let perp = normalize(cross(tang, viewDir));
				let width = mix(0.0055, 0.0014, t) * thickness;
				wp += perp * (side * width);
				alpha = fluffVis * (1.0 - t * 0.85) * 0.88;
			}
		}
	}

	var out: VertexOut;
	out.pos = u.viewProj * vec4<f32>(wp, 1.0);
	if (alpha <= 0.01) {
		out.pos = vec4<f32>(0.0, 0.0, 2.0, 1.0);
	}
	out.worldPos = wp;
	out.tangent = tang;
	out.meta = vec4<f32>(alpha, hero, isFluff, t);
	out.meta.w = lum;
	return out;
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	let alpha = in.meta.x;
	if (alpha <= 0.01) {
		discard;
	}
	let isMacro = u.modeParams.x;
	let hero = in.meta.y;
	let isFluff = in.meta.z;
	let lum = in.meta.w;
	let V = normalize(u.camPos.xyz - in.worldPos);
	let T = normalize(in.tangent);

	if (isMacro < 0.5) {
		let L = normalize(u.lightDir.xyz);
		let H = normalize(L + V);
		let along = dot(T, H);
		let sheen = pow(max(1.0 - along * along, 0.0), 5.0);
		let col = mix(vec3<f32>(0.55), vec3<f32>(0.92), lum) * (0.45 + 0.75 * sheen);
		return vec4<f32>(col, alpha);
	}

	let lampPos = u.lampParams.xyz;
	let lampOn = u.lampParams.w;
	let solidBlend = u.colorParams.w;
	let L = normalize(mix(u.lightDir.xyz, lampPos - in.worldPos, lampOn));
	let H = normalize(L + V);
	let along = dot(T, H);
	let faces = max(abs(dot(normalize(cross(T, vec3<f32>(0.0, 0.0, 1.0))), H)), 0.18);
	let baseLum = dot(u.colorParams.rgb, vec3<f32>(0.299, 0.587, 0.114));
	let dist = length(in.worldPos - lampPos);
	let falloff = mix(1.0, 1.0 / (1.0 + dist * dist * 0.075), lampOn);
	let bright = pow(max(1.0 - along * along, 0.0), mix(mix(4.4, 9.0, lampOn), 6.0, baseLum)) * faces * faces;

	var col = mix(vec3<f32>(0.48), vec3<f32>(0.96), bright * falloff * 1.45 + 0.32 * (1.0 - lampOn));
	if (solidBlend > 0.01) {
		let woolCol = mix(u.colorParams.rgb, vec3<f32>(0.90), 0.24) * (0.34 + 1.15 * bright * falloff);
		col = mix(col, woolCol, solidBlend);
	}
	if (isFluff > 0.5) {
		col *= mix(0.95, 1.30, bright * falloff);
	}
	if (hero > 0.5) {
		let heroWire = mix(vec3<f32>(0.36, 0.65, 1.0), vec3<f32>(0.76, 0.92, 1.0), bright * falloff * 0.9);
		let heroSolid = mix(u.colorParams.rgb, vec3<f32>(0.88), 0.16) * (0.34 + 1.15 * bright * falloff);
		col = mix(heroWire, heroSolid, solidBlend);
	}
	let aOut = alpha * mix(0.40 + 0.60 * clamp(bright * falloff * 2.2, 0.0, 1.0), 1.0, hero * (1.0 - solidBlend) + (1.0 - lampOn) * 0.92);
	return vec4<f32>(clamp(col, vec3<f32>(0.0), vec3<f32>(1.0)), clamp(aOut, 0.0, 1.0));
}
`

const hudWGSL = `
struct HUDUniforms {
	viewport: vec4<f32>,
}

@group(0) @binding(0) var<uniform> u: HUDUniforms;

struct VertexIn {
	@location(0) corner: vec2<f32>,
	@location(1) rect: vec4<f32>,
	@location(2) params: vec4<f32>,
	@location(3) color: vec4<f32>,
}

struct VertexOut {
	@builtin(position) pos: vec4<f32>,
	@location(0) px: vec2<f32>,
	@location(1) rect: vec4<f32>,
	@location(2) params: vec4<f32>,
	@location(3) color: vec4<f32>,
}

@vertex
fn vs_main(in: VertexIn) -> VertexOut {
	let pad = max(in.params.y, 4.0) + max(in.params.z, 0.0);
	let lo = min(in.rect.xy, in.rect.zw) - vec2<f32>(pad, pad);
	let hi = max(in.rect.xy, in.rect.zw) + vec2<f32>(pad, pad);
	let px = mix(lo, hi, in.corner);
	let ndcX = (px.x / max(u.viewport.x, 1.0)) * 2.0 - 1.0;
	let ndcY = 1.0 - (px.y / max(u.viewport.y, 1.0)) * 2.0;
	var out: VertexOut;
	out.pos = vec4<f32>(ndcX, ndcY, 0.0, 1.0);
	out.px = px;
	out.rect = in.rect;
	out.params = in.params;
	out.color = in.color;
	return out;
}

fn segDist(p: vec2<f32>, a: vec2<f32>, b: vec2<f32>) -> f32 {
	let pa = p - a;
	let ba = b - a;
	let h = clamp(dot(pa, ba) / max(dot(ba, ba), 1e-5), 0.0, 1.0);
	return length(pa - ba * h);
}

fn boxDist(p: vec2<f32>, c: vec2<f32>, halfSize: vec2<f32>, r: f32) -> f32 {
	let q = abs(p - c) - (halfSize - vec2<f32>(r, r));
	return length(max(q, vec2<f32>(0.0))) + min(max(q.x, q.y), 0.0) - r;
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	let kind = in.params.x;
	let thickness = max(in.params.y, 0.5);
	let softness = max(in.params.z, 1.0);
	let extra = in.params.w;
	var a = 0.0;

	if (kind < 0.5) {
		let c = (in.rect.xy + in.rect.zw) * 0.5;
		let hs = abs(in.rect.zw - in.rect.xy) * 0.5;
		let d = boxDist(in.px, c, hs, extra);
		a = 1.0 - smoothstep(-softness * 0.25, softness, d);
	} else if (kind < 1.5) {
		let d = segDist(in.px, in.rect.xy, in.rect.zw);
		a = 1.0 - smoothstep(thickness * 0.5 - 0.65, thickness * 0.5 + 0.65, d);
	} else if (kind < 2.5) {
		let c = (in.rect.xy + in.rect.zw) * 0.5;
		let r = length(in.rect.zw - in.rect.xy) * 0.5;
		let d = length(in.px - c) - r;
		if (extra > 0.5) {
			a = 1.0 - smoothstep(thickness * 0.5 - 0.65, thickness * 0.5 + 0.65, abs(d));
		} else {
			a = 1.0 - smoothstep(-0.7, 0.9, d);
		}
	} else {
		let c = (in.rect.xy + in.rect.zw) * 0.5;
		let r = max(length(in.rect.zw - in.rect.xy) * 0.5, 1.0);
		let d = length(in.px - c) / r;
		a = pow(clamp(1.0 - d, 0.0, 1.0), max(extra, 1.4));
	}

	let outA = a * in.color.a;
	if (outA <= 0.004) {
		discard;
	}
	return vec4<f32>(in.color.rgb, outA);
}
`
