package nsapp

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"bowerbird/core"
	"bowerbird/internal/plugin"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
)

const scene3DMeshWGSL = `
struct MeshUniforms {
	mvp: mat4x4<f32>,
	model: mat4x4<f32>,
	baseColor: vec4<f32>,
	camPos: vec4<f32>,
	fog: vec4<f32>,
	fogParams: vec4<f32>,
	sconce: vec4<f32>,
	sconceParams: vec4<f32>,
	anim: vec4<f32>,
}

@group(0) @binding(0) var<uniform> u: MeshUniforms;
@group(1) @binding(0) var baseTex: texture_2d<f32>;
@group(1) @binding(1) var baseSamp: sampler;

struct VertexIn {
	@location(0) pos: vec3<f32>,
	@location(1) normal: vec3<f32>,
	@location(2) uv: vec2<f32>,
}

struct VertexOut {
	@builtin(position) pos: vec4<f32>,
	@location(0) worldPos: vec3<f32>,
	@location(1) normal: vec3<f32>,
	@location(2) uv: vec2<f32>,
}

@vertex
fn vs_main(in: VertexIn) -> VertexOut {
	var out: VertexOut;
	let wp = (u.model * vec4<f32>(in.pos, 1.0)).xyz;
	out.pos = u.mvp * vec4<f32>(in.pos, 1.0);
	out.worldPos = wp;
	out.normal = normalize((u.model * vec4<f32>(in.normal, 0.0)).xyz);
	out.uv = in.uv;
	return out;
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	let texCol = textureSample(baseTex, baseSamp, in.uv);
	let albedo = texCol.rgb * u.baseColor.rgb;
	var alpha = texCol.a * u.baseColor.a;
	let mode = u.camPos.w;
	if (mode > 0.5 && mode < 1.5) {
		return vec4<f32>(0.55, 0.72, 0.98, 0.92);
	}
	let camDist = length(in.worldPos - u.camPos.xyz);
	var lit = albedo;
	if (mode > 4.5 && mode < 5.5) {
		let t = u.anim.x;
		let centered = in.uv - vec2<f32>(0.5, 0.5);
		let r = length(centered);
		if (r > 0.50) {
			discard;
		}
		let angle = atan2(centered.y, centered.x);
		let warp =
			sin(angle * 4.0 + t * 2.1) * 0.018 +
			cos(angle * 7.0 - t * 2.9) * 0.012 +
			sin(angle * 11.0 + t * 3.7) * 0.006;
		let ringR = 0.355 + warp;
		let d = r - ringR;
		let innerCut = smoothstep(-0.028, 0.002, d);
		let core = exp(-d * d * 2600.0);
		let band = exp(-d * d * 280.0);
		let wisps = 0.58 + 0.42 * sin(angle * 9.0 + r * 28.0 - t * 4.2) * cos(angle * 5.0 - r * 18.0 + t * 2.6);
		let outerFade = 1.0 - smoothstep(0.41, 0.50, r);
		let ringAlpha = innerCut * (core * 0.98 + band * wisps * 0.85) * outerFade * u.baseColor.a;
		if (ringAlpha <= 0.005) {
			discard;
		}
		let mixVal = 0.5 + 0.5 * sin(angle * 2.0 + t * 1.8 + r * 6.0);
		let cA = vec3<f32>(0.28, 0.82, 1.0);
		let cB = vec3<f32>(0.96, 0.34, 1.0);
		let baseCol = mix(cA, cB, mixVal) * u.baseColor.rgb;
		let hotCol = mix(baseCol * 1.25, vec3<f32>(1.0, 0.94, 1.0), clamp(core * 1.15, 0.0, 1.0));
		return vec4<f32>(hotCol, clamp(ringAlpha, 0.0, 1.0));
	}
	if (mode > 5.5) {
		let n = normalize(in.normal);
		let v = normalize(u.camPos.xyz - in.worldPos);
		let ndv = clamp(abs(dot(n, v)), 0.0, 1.0);
		let fresnel = pow(1.0 - ndv, 2.2);
		let l1 = normalize(vec3<f32>(0.55, 0.90, 0.65));
		let l2 = normalize(vec3<f32>(-0.78, 0.42, 0.35));
		let l3 = normalize(vec3<f32>(0.15, 0.95, -0.35));
		let h1 = normalize(l1 + v);
		let h2 = normalize(l2 + v);
		let h3 = normalize(l3 + v);
		let spec1 = pow(max(abs(dot(n, h1)), 0.0), 140.0) * 1.15;
		let spec2 = pow(max(abs(dot(n, h2)), 0.0), 64.0) * 0.42;
		let spec3 = pow(max(abs(dot(n, h3)), 0.0), 90.0) * 0.35;
		let isEdgeFace = smoothstep(0.45, 0.75, max(abs(n.x), abs(n.y)));
		let diag = in.uv.x * 0.78 + in.uv.y * 0.62;
		let band1 = exp(-pow((diag - 0.38) * 11.5, 2.0)) * 0.22;
		let band2 = exp(-pow((diag - 0.78) * 18.0, 2.0)) * 0.12;
		let edgeDist = min(min(in.uv.x, 1.0 - in.uv.x), min(in.uv.y, 1.0 - in.uv.y));
		let outerRim = 1.0 - smoothstep(0.0, 0.022, edgeDist);
		let innerLine = exp(-pow((edgeDist - 0.036) * 110.0, 2.0));
		let refractDark = exp(-pow((edgeDist - 0.016) * 95.0, 2.0)) * 0.35;
		let brightCol = vec3<f32>(0.95, 0.98, 1.0);
		let darkRefract = vec3<f32>(0.08, 0.10, 0.14);
		let specTotal = spec1 + spec2 + spec3 + band1 + band2;
		var glassCol = mix(u.baseColor.rgb, brightCol, 0.55 + fresnel * 0.40);
		glassCol = mix(glassCol, darkRefract, refractDark * (0.45 + 0.35 * isEdgeFace));
		glassCol = glassCol + brightCol * (specTotal * 0.92 + outerRim * 0.62 + innerLine * 0.30 + fresnel * 0.38 + isEdgeFace * 0.24);
		let baseAlpha = u.baseColor.a * (1.0 + isEdgeFace * 1.45);
		let outAlpha = clamp(
			baseAlpha +
			fresnel * 0.26 +
			outerRim * 0.52 +
			innerLine * 0.24 +
			refractDark * 0.36 +
			band1 * 0.68 +
			band2 * 0.52 +
			spec1 * 0.72 +
			spec2 * 0.45 +
			isEdgeFace * 0.18,
			0.0,
			0.88
		);
		return vec4<f32>(glassCol, outAlpha);
	}
	if (mode > 1.5 && mode < 2.5) {
		lit = albedo * 1.45;
	} else if (mode > 3.5) {
		let n = normalize(in.normal);
		let v = normalize(u.camPos.xyz - in.worldPos);
		let ndv = max(dot(n, v), 0.0);
		let fresnel = pow(1.0 - ndv, 4.0);
		let l1 = normalize(vec3<f32>(0.45, 0.85, 0.65));
		let h1 = normalize(l1 + v);
		let glassSpec = pow(max(dot(n, h1), 0.0), 96.0) * 0.22;
		let sheen = fresnel * 0.14;

		let fx = u.anim.y;
		var outAlpha = alpha;
		if (fx > 0.01) {
			let t = u.anim.x;
			let centered = in.uv - vec2<f32>(0.5, 0.5);
			let dist = length(centered);
			let angle = atan2(centered.y, centered.x);
			let morph =
				sin(angle * 4.0 + t * 2.1) * 0.024 +
				cos(angle * 7.0 - t * 2.9) * 0.016 +
				sin(angle * 11.0 + t * 3.7) * 0.008;
			let edgeR = 0.415 + morph;
			let mask = 1.0 - smoothstep(edgeR - 0.022, edgeR + 0.012, dist);
			alpha = alpha * mask;
			if (alpha <= 0.005) {
				discard;
			}
		}
		let baseLit = albedo * (0.95 + 0.06 * max(dot(n, l1), 0.0));
		lit = baseLit + vec3<f32>(glassSpec + sheen);
	} else {
		let n = normalize(in.normal);
		let v = normalize(u.camPos.xyz - in.worldPos);
		let l1 = normalize(vec3<f32>(0.6, 0.85, 0.55));
		let l2 = normalize(vec3<f32>(-0.7, 0.35, -0.5));
		let l3 = normalize(vec3<f32>(0.0, -0.6, -0.8));

		let d1 = max(dot(n, l1), 0.0) * 0.78;
		let d2 = max(dot(n, l2), 0.0) * 0.34;
		let d3 = max(dot(n, l3), 0.0) * 0.16;

		let h1 = normalize(l1 + v);
		let spec = pow(max(dot(n, h1), 0.0), 32.0) * 0.18;

		let hemi = mix(vec3<f32>(0.18, 0.19, 0.22), vec3<f32>(0.34, 0.36, 0.40), n.y * 0.5 + 0.5);
		var extraLight = vec3<f32>(0.0);

		let lSpacing = u.fogParams.y;
		let lIntensity = u.fogParams.w;
		if (lSpacing > 0.5 && lIntensity > 0.0) {
			let lPhase = u.fogParams.z;
			let lH = u.sconceParams.w;
			let cellZ = round((in.worldPos.z - lPhase) / lSpacing) * lSpacing + lPhase;
			let lp = vec3<f32>(0.0, lH - 0.12, cellZ);
			let toL = lp - in.worldPos;
			let distSq = dot(toL, toL) + 1.8;
			let distL = sqrt(distSq);
			let ndl = max(dot(n, toL / distL), 0.0);
			let cone = pow(max(-(toL.y / distL), 0.0), 1.35);
			let att = lIntensity / distSq;
			let ceilGlow = (0.35 + 0.65 * cone) * (0.28 + 0.72 * ndl);
			let softPool = exp(-dot(in.worldPos.xz - lp.xz, in.worldPos.xz - lp.xz) * 0.09) * 0.32 * max(n.y, 0.0);
			extraLight += vec3<f32>(1.0, 0.96, 0.88) * (att * ceilGlow * 4.5 + softPool * lIntensity);
		}

		let sSpacing = u.sconceParams.x;
		let sIntensity = u.sconce.w;
		if (sSpacing > 0.5 && sIntensity > 0.0) {
			let sPhase = u.sconceParams.y;
			let halfW = u.sconceParams.z;
			let sz = round((in.worldPos.z - sPhase) / sSpacing) * sSpacing + sPhase;
			let spL = vec3<f32>(-halfW + 0.12, 2.05, sz);
			let spR = vec3<f32>(halfW - 0.12, 2.05, sz);
			let vL = spL - in.worldPos;
			let vR = spR - in.worldPos;
			let dL2 = dot(vL, vL) + 0.35;
			let dR2 = dot(vR, vR) + 0.35;
			let haloL = exp(-dL2 * 0.55) * (0.38 + 0.62 * max(dot(n, normalize(vL)), 0.0));
			let haloR = exp(-dR2 * 0.55) * (0.38 + 0.62 * max(dot(n, normalize(vR)), 0.0));
			extraLight += u.sconce.rgb * sIntensity * (haloL + haloR);
		}

		lit = albedo * (hemi + vec3<f32>(d1 + d2 + d3) + extraLight) + vec3<f32>(spec);
		if (mode > 2.5) {
			let ndv = max(dot(n, v), 0.0);
			let fresnel = 0.08 + 0.92 * pow(1.0 - ndv, 3.2);
			let refl = reflect(-v, n);
			let skyMix = clamp(refl.y * 0.65 + 0.35, 0.0, 1.0);
			let envCol = mix(u.fog.rgb, vec3<f32>(0.92, 0.95, 1.0), skyMix * 0.55);
			let lum = dot(albedo, vec3<f32>(0.299, 0.587, 0.114));
			let gloss = clamp(0.45 + lum * 0.55, 0.35, 1.0);
			let clearSpec = pow(max(dot(n, h1), 0.0), 80.0) * 0.35 * gloss;
			lit = mix(lit, envCol, fresnel * 0.42 * gloss) + vec3<f32>(clearSpec);
		}
	}

	let fogDensity = u.fog.w;
	if (fogDensity > 0.0) {
		let fogDist = max(camDist - u.fogParams.x, 0.0);
		let fogFactor = clamp(1.0 - exp(-fogDensity * fogDensity * fogDist * fogDist), 0.0, 1.0);
		lit = mix(lit, u.fog.rgb, fogFactor);
	}
	return vec4<f32>(lit, alpha);
}
`

const scene3DGridWGSL = `
struct Grid3DUniforms {
	mvp: mat4x4<f32>,
	color: vec4<f32>,
}

@group(0) @binding(0) var<uniform> u: Grid3DUniforms;

struct VertexIn {
	@location(0) pos: vec3<f32>,
}

struct VertexOut {
	@builtin(position) pos: vec4<f32>,
	@location(0) worldXZ: vec2<f32>,
}

@vertex
fn vs_main(in: VertexIn) -> VertexOut {
	var out: VertexOut;
	out.pos = u.mvp * vec4<f32>(in.pos, 1.0);
	out.worldXZ = in.pos.xz;
	return out;
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	let dist = length(in.worldXZ);
	let fade = clamp(1.0 - dist / 4.2, 0.0, 1.0);
	return vec4<f32>(u.color.rgb, u.color.a * fade * fade);
}
`

var (
	scene3DShaderOnce sync.Once
	scene3DMeshMod    *gpu.ShaderModule
	scene3DGridMod    *gpu.ShaderModule
)

func scene3DShaderModules() (*gpu.ShaderModule, *gpu.ShaderModule) {
	scene3DShaderOnce.Do(func() {
		scene3DMeshMod = gpu.MustCompileWGSL(scene3DMeshWGSL)
		scene3DGridMod = gpu.MustCompileWGSL(scene3DGridWGSL)
	})
	return scene3DMeshMod, scene3DGridMod
}

type gpuPrimBuffers struct {
	id           string
	vb           *gpu.Buffer
	ib           *gpu.Buffer
	wireIB       *gpu.Buffer
	indexCount   uint32
	indexFmt     gpu.IndexFormat
	wireCount    uint32
	rawIdx       []byte
	baseColor    [4]float32
	textureIndex int
	baseModel    [16]float64
	hasBaseModel bool
	model        [16]float64
	sharedBuf    bool
}

type gpuSharedMeshBuffers struct {
	vb         *gpu.Buffer
	ib         *gpu.Buffer
	wireIB     *gpu.Buffer
	indexCount uint32
	indexFmt   gpu.IndexFormat
	wireCount  uint32
	rawIdx     []byte
}

type scene3DNodeUpdate struct {
	ID       string
	HasPos   bool
	Pos      [3]float64
	HasRot   bool
	RotX     float64
	RotY     float64
	RotZ     float64
	HasScale bool
	Scale    [3]float64
	HasColor bool
	Color    [4]float32
}

const (
	defaultScene3DMaxCachedTextures  = 64
	defaultScene3DMaxCachedTexBytes  = 36 << 20
	minScene3DMaxCachedTexBytes      = 8 << 20
	maxScene3DMaxCachedTexBytes      = 512 << 20
	maxScene3DPreloadBatch           = 64
	scene3DMaxUploadsPerFrame        = 3
	scene3DUploadBudgetPerFrame      = 4 * time.Millisecond
)

type scene3DReadyTex struct {
	gen      uint64
	preload  bool
	cacheKey string
	itemID   string
	mips     []*image.RGBA
	loadDur  time.Duration
	mipDur   time.Duration
}

type scene3DItemTexEntry struct {
	tex      *gpu.Texture
	bg       *gpu.BindGroup
	lastUsed uint64
	bytes    int64
}

type Scene3DTextureStats struct {
	CachedCount int   `json:"cachedCount"`
	MaxCached   int   `json:"maxCached"`
	ApproxBytes int64 `json:"approxBytes"`
	MaxBytes    int64 `json:"maxBytes"`
	Hits        int64 `json:"hits"`
	Misses      int64 `json:"misses"`
	Evictions   int64 `json:"evictions"`
	Inflight    int   `json:"inflight"`
	Queued      int   `json:"queued"`
}

type scene3DAtmosphere struct {
	FogColor        [3]float32
	FogDensity      float32
	FogStart        float32
	LightSpacing    float32
	LightPhase      float32
	LightIntensity  float32
	LightHeight     float32
	SconceColor     [3]float32
	SconceIntensity float32
	SconceSpacing   float32
	SconcePhase     float32
	HalfW           float32
	PortalFX        float32
}

type pluginScene3D struct {
	cx *nsgocore.Scope

	mu              sync.Mutex
	startAt         time.Time
	scene           *plugin.Scene3DData
	needsUpload     bool
	dirty           bool
	closed          bool
	loadItemTexture func(itemID, kind string) *image.RGBA
	onFrame         func(dt float32, width, height uint32)
	continuous      bool
	nodeUpdates     map[string]scene3DNodeUpdate
	primIdx         map[string]int
	groupIdx        map[string][]int
	atmosphere      scene3DAtmosphere

	itemTexCache  map[string]*scene3DItemTexEntry
	inflightTex   map[string]bool
	readyTexMu    sync.Mutex
	readyTex      []scene3DReadyTex
	texSlots      map[string][]int
	texGen        uint64
	texSem        chan struct{}
	syncTexUpload bool
	texUseSeq     uint64
	maxCachedTex  int
	maxCachedByte int64
	texHits       int64
	texMisses     int64
	texEvictions  int64
	onFrameStats  func(elapsed time.Duration, draws int64)
	onUploadStats func(started time.Time, elapsed time.Duration, detail string)
	inlineTex    []*gpu.Texture
	inlineBGs    []*gpu.BindGroup

	yaw        float64
	pitch      float64
	distance   float64
	target     [3]float64
	customCam  bool
	camPos     [3]float64
	camTarget  [3]float64
	camFOV     float64
	farPlane   float64
	showGrid   bool
	wireframe  bool
	autoRotate bool
	clearColor nsgocore.Color

	dragging     bool
	panning      bool
	lastX        float64
	lastY        float64
	pinchBase    float64
	rotBaseYaw   float64
	panBaseYaw   float64
	panBasePitch float64
	lastFrameAt  time.Time

	dev          *gpu.Device
	uniformRing  *gpu.RingBuffer
	meshPipe     *gpu.Pipeline
	glassPipe    *gpu.Pipeline
	wirePipe     *gpu.Pipeline
	gridPipe     *gpu.Pipeline
	meshUBG      *gpu.BindGroup
	gridUBG      *gpu.BindGroup
	texBGL       *gpu.BindGroupLayout
	sampler      *gpu.Sampler
	whiteBG      *gpu.BindGroup
	texBGs          []*gpu.BindGroup
	prims           []gpuPrimBuffers
	sharedMeshBufs  []gpuSharedMeshBuffers
	gridVB          *gpu.Buffer
	gridVerts    uint32
	physW        int
	physH        int
}

func newPluginScene3D(cx *nsgocore.Scope) *pluginScene3D {
	return &pluginScene3D{
		cx:           cx,
		startAt:      time.Now(),
		dirty:        true,
		yaw:          0.65,
		pitch:        0.35,
		distance:     2.8,
		target:       [3]float64{0, 0.45, 0},
		showGrid:      true,
		maxCachedTex:  defaultScene3DMaxCachedTextures,
		maxCachedByte: defaultScene3DMaxCachedTexBytes,
		texSem:        make(chan struct{}, 4),
	}
}

func (s *pluginScene3D) SetItemTextureLoader(fn func(itemID, kind string) *image.RGBA) {
	s.mu.Lock()
	s.loadItemTexture = fn
	s.mu.Unlock()
}

func (s *pluginScene3D) SetClearColor(c nsgocore.Color) {
	s.mu.Lock()
	s.clearColor = c
	s.dirty = true
	s.mu.Unlock()
}

func (s *pluginScene3D) SetFrameCallback(fn func(dt float32, width, height uint32)) {
	s.mu.Lock()
	s.onFrame = fn
	s.mu.Unlock()
}

func (s *pluginScene3D) SetContinuous(enabled bool) {
	s.mu.Lock()
	s.continuous = enabled
	if enabled {
		s.dirty = true
	}
	s.mu.Unlock()
}

func (s *pluginScene3D) SetAtmosphere(a scene3DAtmosphere) {
	s.mu.Lock()
	s.atmosphere = a
	s.dirty = true
	s.mu.Unlock()
}

func (s *pluginScene3D) SetScene(scene *plugin.Scene3DData) {
	s.mu.Lock()
	s.scene = scene
	s.needsUpload = true
	s.dirty = true
	s.nodeUpdates = nil
	s.yaw = 0.65
	s.pitch = 0.35
	s.distance = 2.8
	s.target = [3]float64{0, 0.45, 0}
	s.customCam = false
	s.camFOV = 45.0
	s.farPlane = 100.0
	if scene != nil {
		if scene.FarPlane > 1 {
			s.farPlane = scene.FarPlane
		}
		if scene.Camera != nil {
			s.customCam = true
			s.camPos = scene.Camera.Pos
			s.camTarget = scene.Camera.Target
			if scene.Camera.FOV > 1 {
				s.camFOV = scene.Camera.FOV
			}
		}
	}
	s.mu.Unlock()
}

func (s *pluginScene3D) SetCamera(pos, target [3]float64, fov float64) {
	s.mu.Lock()
	s.customCam = true
	s.camPos = pos
	s.camTarget = target
	if fov > 1 && fov < 150 {
		s.camFOV = fov
	} else if s.camFOV <= 1 {
		s.camFOV = 45.0
	}
	s.dirty = true
	s.mu.Unlock()
}

func buildNodeModelMatrix(pos [3]float64, rotX, rotY, rotZ float64, scale [3]float64) [16]float64 {
	if scale[0] == 0 {
		scale[0] = 1
	}
	if scale[1] == 0 {
		scale[1] = 1
	}
	if scale[2] == 0 {
		scale[2] = 1
	}
	cy, sy := math.Cos(rotY), math.Sin(rotY)
	cx, sx := math.Cos(rotX), math.Sin(rotX)
	cz, sz := math.Cos(rotZ), math.Sin(rotZ)
	r00 := cy*cz + sy*sx*sz
	r01 := -cy*sz + sy*sx*cz
	r02 := sy * cx
	r10 := cx * sz
	r11 := cx * cz
	r12 := -sx
	r20 := -sy*cz + cy*sx*sz
	r21 := sy*sz + cy*sx*cz
	r22 := cy * cx
	return [16]float64{
		r00 * scale[0], r10 * scale[0], r20 * scale[0], 0,
		r01 * scale[1], r11 * scale[1], r21 * scale[1], 0,
		r02 * scale[2], r12 * scale[2], r22 * scale[2], 0,
		pos[0], pos[1], pos[2], 1,
	}
}

func (s *pluginScene3D) applyNodeUpdateLocked(u scene3DNodeUpdate) {
	if u.ID == "" {
		return
	}
	prev := s.nodeUpdates[u.ID]
	prev.ID = u.ID
	if u.HasPos {
		prev.HasPos = true
		prev.Pos = u.Pos
		prev.RotY = u.RotY
		if u.HasRot {
			prev.HasRot = true
			prev.RotX = u.RotX
			prev.RotZ = u.RotZ
		}
		if u.HasScale {
			prev.HasScale = true
			prev.Scale = u.Scale
		}
	} else {
		if u.HasRot {
			prev.HasRot = true
			prev.RotX = u.RotX
			prev.RotY = u.RotY
			prev.RotZ = u.RotZ
		}
		if u.HasScale {
			prev.HasScale = true
			prev.Scale = u.Scale
		}
	}
	if u.HasColor {
		prev.HasColor = true
		prev.Color = u.Color
	}
	s.nodeUpdates[u.ID] = prev
	hasMatrix := prev.HasPos || prev.HasRot || prev.HasScale
	var mat [16]float64
	if hasMatrix {
		mat = buildNodeModelMatrix(prev.Pos, prev.RotX, prev.RotY, prev.RotZ, prev.Scale)
	}
	if groupKey, isGroup := strings.CutPrefix(u.ID, "group:"); isGroup && groupKey != "" {
		if idxs, ok := s.groupIdx[groupKey]; ok {
			for _, idx := range idxs {
				if hasMatrix {
					s.prims[idx].model = mat
				}
				if prev.HasColor {
					s.prims[idx].baseColor = prev.Color
				}
			}
		}
		return
	}
	if idx, ok := s.primIdx[u.ID]; ok {
		if hasMatrix {
			s.prims[idx].model = mat
		}
		if prev.HasColor {
			s.prims[idx].baseColor = prev.Color
		}
	}
}

func (s *pluginScene3D) SetNodeTransforms(updates []scene3DNodeUpdate) {
	if len(updates) == 0 {
		return
	}
	s.mu.Lock()
	if s.nodeUpdates == nil {
		s.nodeUpdates = make(map[string]scene3DNodeUpdate, len(updates))
	}
	for _, u := range updates {
		s.applyNodeUpdateLocked(u)
	}
	s.dirty = true
	s.mu.Unlock()
}

func (s *pluginScene3D) SetNodeTransformsBinary(raw []byte) error {
	if len(raw) == 0 {
		return nil
	}
	s.mu.Lock()
	if s.nodeUpdates == nil {
		s.nodeUpdates = make(map[string]scene3DNodeUpdate, len(raw)/48)
	}
	off := 0
	for off+40 <= len(raw) {
		idLen := int(binary.LittleEndian.Uint32(raw[off:]))
		padded := (idLen + 3) &^ 3
		if idLen < 0 || off+40+padded > len(raw) {
			break
		}
		u := scene3DNodeUpdate{
			ID:       string(raw[off+40 : off+40+idLen]),
			HasPos:   true,
			HasRot:   true,
			HasScale: true,
			Pos: [3]float64{
				float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[off+4:]))),
				float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[off+8:]))),
				float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[off+12:]))),
			},
			RotX: float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[off+16:]))),
			RotY: float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[off+20:]))),
			RotZ: float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[off+24:]))),
			Scale: [3]float64{
				float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[off+28:]))),
				float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[off+32:]))),
				float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[off+36:]))),
			},
		}
		s.applyNodeUpdateLocked(u)
		off += 40 + padded
	}
	s.dirty = true
	s.mu.Unlock()
	return nil
}

func (s *pluginScene3D) SetNodeColorsBinary(raw []byte) error {
	if len(raw) == 0 {
		return nil
	}
	s.mu.Lock()
	if s.nodeUpdates == nil {
		s.nodeUpdates = make(map[string]scene3DNodeUpdate, len(raw)/24)
	}
	off := 0
	for off+20 <= len(raw) {
		idLen := int(binary.LittleEndian.Uint32(raw[off:]))
		padded := (idLen + 3) &^ 3
		if idLen < 0 || off+20+padded > len(raw) {
			break
		}
		u := scene3DNodeUpdate{
			ID:       string(raw[off+20 : off+20+idLen]),
			HasColor: true,
			Color: [4]float32{
				math.Float32frombits(binary.LittleEndian.Uint32(raw[off+4:])),
				math.Float32frombits(binary.LittleEndian.Uint32(raw[off+8:])),
				math.Float32frombits(binary.LittleEndian.Uint32(raw[off+12:])),
				math.Float32frombits(binary.LittleEndian.Uint32(raw[off+16:])),
			},
		}
		s.applyNodeUpdateLocked(u)
		off += 20 + padded
	}
	s.dirty = true
	s.mu.Unlock()
	return nil
}

func (s *pluginScene3D) SetOptions(showGrid, wireframe, autoRotate *bool) {
	s.mu.Lock()
	if showGrid != nil {
		s.showGrid = *showGrid
	}
	if wireframe != nil {
		s.wireframe = *wireframe
	}
	if autoRotate != nil {
		s.autoRotate = *autoRotate
	}
	s.dirty = true
	s.mu.Unlock()
}

func (s *pluginScene3D) ResetCamera() {
	s.mu.Lock()
	s.yaw = 0.65
	s.pitch = 0.35
	s.distance = 2.8
	s.target = [3]float64{0, 0.45, 0}
	s.dirty = true
	s.mu.Unlock()
}

func (s *pluginScene3D) SetTextureBudget(maxTextures int) {
	s.SetTextureBudgetBytes(maxTextures, 0)
}

func (s *pluginScene3D) SetTextureBudgetBytes(maxTextures int, maxBytes int64) {
	if maxTextures < 8 {
		maxTextures = 8
	}
	if maxTextures > 512 {
		maxTextures = 512
	}
	if maxBytes > 0 {
		if maxBytes < minScene3DMaxCachedTexBytes {
			maxBytes = minScene3DMaxCachedTexBytes
		}
		if maxBytes > maxScene3DMaxCachedTexBytes {
			maxBytes = maxScene3DMaxCachedTexBytes
		}
	}
	s.mu.Lock()
	s.maxCachedTex = maxTextures
	if maxBytes > 0 {
		s.maxCachedByte = maxBytes
	}
	s.evictItemTexturesLocked(nil)
	s.mu.Unlock()
}

func (s *pluginScene3D) PreloadItemTextures(itemIDs []string, kind string) int {
	if len(itemIDs) == 0 {
		return 0
	}
	if kind == "" {
		kind = "thumbnail"
	}
	type preloadJob struct {
		cacheKey string
		itemID   string
		kind     string
	}
	s.mu.Lock()
	if s.closed || s.loadItemTexture == nil {
		s.mu.Unlock()
		return 0
	}
	if s.itemTexCache == nil {
		s.itemTexCache = make(map[string]*scene3DItemTexEntry)
	}
	if s.inflightTex == nil {
		s.inflightTex = make(map[string]bool)
	}
	curGen := s.texGen
	loadFn := s.loadItemTexture
	sem := s.texSem
	syncUpload := s.syncTexUpload
	jobs := make([]preloadJob, 0, min(len(itemIDs), maxScene3DPreloadBatch))
	for _, rawID := range itemIDs {
		if len(jobs) >= maxScene3DPreloadBatch {
			break
		}
		id := strings.TrimSpace(rawID)
		if id == "" {
			continue
		}
		cacheKey := id + ":" + kind
		if entry, ok := s.itemTexCache[cacheKey]; ok && entry != nil && entry.bg != nil {
			s.texUseSeq++
			entry.lastUsed = s.texUseSeq
			continue
		}
		if s.inflightTex[cacheKey] {
			continue
		}
		s.inflightTex[cacheKey] = true
		jobs = append(jobs, preloadJob{
			cacheKey: cacheKey,
			itemID:   id,
			kind:     kind,
		})
	}
	if len(jobs) > 0 {
		s.dirty = true
	}
	s.mu.Unlock()

	if len(jobs) == 0 {
		return 0
	}
	if syncUpload {
		queued := 0
		for _, j := range jobs {
			ls := time.Now()
			img := loadFn(j.itemID, j.kind)
			lDur := time.Since(ls)
			if img == nil {
				s.mu.Lock()
				delete(s.inflightTex, j.cacheKey)
				s.mu.Unlock()
				continue
			}
			w := uint32(img.Bounds().Dx())
			h := uint32(img.Bounds().Dy())
			if w == 0 || h == 0 {
				s.mu.Lock()
				delete(s.inflightTex, j.cacheKey)
				s.mu.Unlock()
				continue
			}
			ms := time.Now()
			mips := gpu.GenerateMipChainRGBA(img, gpu.MaxMipLevels(w, h))
			mDur := time.Since(ms)
			s.readyTexMu.Lock()
			s.readyTex = append(s.readyTex, scene3DReadyTex{
				gen:      curGen,
				preload:  true,
				cacheKey: j.cacheKey,
				itemID:   j.itemID,
				mips:     mips,
				loadDur:  lDur,
				mipDur:   mDur,
			})
			s.readyTexMu.Unlock()
			queued++
		}
		return queued
	}
	for _, job := range jobs {
		j := job
		go func() {
			if sem != nil {
				sem <- struct{}{}
				defer func() { <-sem }()
			}
			s.mu.Lock()
			stale := s.closed
			s.mu.Unlock()
			if stale {
				s.mu.Lock()
				delete(s.inflightTex, j.cacheKey)
				s.mu.Unlock()
				return
			}
			ls := time.Now()
			img := loadFn(j.itemID, j.kind)
			lDur := time.Since(ls)
			if img == nil {
				s.mu.Lock()
				delete(s.inflightTex, j.cacheKey)
				s.mu.Unlock()
				return
			}
			w := uint32(img.Bounds().Dx())
			h := uint32(img.Bounds().Dy())
			if w == 0 || h == 0 {
				s.mu.Lock()
				delete(s.inflightTex, j.cacheKey)
				s.mu.Unlock()
				return
			}
			ms := time.Now()
			mips := gpu.GenerateMipChainRGBA(img, gpu.MaxMipLevels(w, h))
			mDur := time.Since(ms)
			s.mu.Lock()
			closed := s.closed
			if closed {
				delete(s.inflightTex, j.cacheKey)
				s.mu.Unlock()
				return
			}
			s.dirty = true
			s.mu.Unlock()
			s.readyTexMu.Lock()
			s.readyTex = append(s.readyTex, scene3DReadyTex{
				gen:      curGen,
				preload:  true,
				cacheKey: j.cacheKey,
				itemID:   j.itemID,
				mips:     mips,
				loadDur:  lDur,
				mipDur:   mDur,
			})
			s.readyTexMu.Unlock()
		}()
	}
	return len(jobs)
}

func (s *pluginScene3D) EvictTextures(keepAllActive bool) {
	s.mu.Lock()
	var active map[string]bool
	if keepAllActive && s.scene != nil {
		active = make(map[string]bool, len(s.scene.Textures))
		for _, t := range s.scene.Textures {
			if t.ItemID != "" {
				kind := t.Kind
				if kind == "" {
					kind = "thumbnail"
				}
				active[t.ItemID+":"+kind] = true
			}
		}
	}
	s.evictItemTexturesToLocked(active, 0)
	s.mu.Unlock()
}

func (s *pluginScene3D) TextureStats() Scene3DTextureStats {
	s.mu.Lock()
	defer s.mu.Unlock()
	var approx int64
	for _, e := range s.itemTexCache {
		approx += e.bytes
	}
	byteLimit := s.maxCachedByte
	if byteLimit <= 0 {
		byteLimit = defaultScene3DMaxCachedTexBytes
	}
	s.readyTexMu.Lock()
	queued := len(s.readyTex)
	s.readyTexMu.Unlock()
	return Scene3DTextureStats{
		CachedCount: len(s.itemTexCache),
		MaxCached:   s.maxCachedTex,
		ApproxBytes: approx,
		MaxBytes:    byteLimit,
		Hits:        s.texHits,
		Misses:      s.texMisses,
		Evictions:   s.texEvictions,
		Inflight:    len(s.inflightTex),
		Queued:      queued,
	}
}

func buildWireframeIndexBytes(raw []byte, fmt gpu.IndexFormat) ([]byte, uint32) {
	if len(raw) == 0 {
		return nil, 0
	}
	if fmt == gpu.IndexUint16 {
		n := len(raw) / 2
		tris := n / 3
		if tris == 0 {
			return nil, 0
		}
		out := make([]byte, tris*6*4)
		o := 0
		for i := 0; i+2 < n; i += 3 {
			a := uint32(binary.LittleEndian.Uint16(raw[i*2 : i*2+2]))
			b := uint32(binary.LittleEndian.Uint16(raw[(i+1)*2 : (i+1)*2+2]))
			c := uint32(binary.LittleEndian.Uint16(raw[(i+2)*2 : (i+2)*2+2]))
			binary.LittleEndian.PutUint32(out[o:], a)
			binary.LittleEndian.PutUint32(out[o+4:], b)
			binary.LittleEndian.PutUint32(out[o+8:], b)
			binary.LittleEndian.PutUint32(out[o+12:], c)
			binary.LittleEndian.PutUint32(out[o+16:], c)
			binary.LittleEndian.PutUint32(out[o+20:], a)
			o += 24
		}
		return out, uint32(tris * 6)
	}
	n := len(raw) / 4
	tris := n / 3
	if tris == 0 {
		return nil, 0
	}
	out := make([]byte, tris*6*4)
	o := 0
	for i := 0; i+2 < n; i += 3 {
		a := binary.LittleEndian.Uint32(raw[i*4 : i*4+4])
		b := binary.LittleEndian.Uint32(raw[(i+1)*4 : (i+1)*4+4])
		c := binary.LittleEndian.Uint32(raw[(i+2)*4 : (i+2)*4+4])
		binary.LittleEndian.PutUint32(out[o:], a)
		binary.LittleEndian.PutUint32(out[o+4:], b)
		binary.LittleEndian.PutUint32(out[o+8:], b)
		binary.LittleEndian.PutUint32(out[o+12:], c)
		binary.LittleEndian.PutUint32(out[o+16:], c)
		binary.LittleEndian.PutUint32(out[o+20:], a)
		o += 24
	}
	return out, uint32(tris * 6)
}

func (s *pluginScene3D) ensureWireBuffersLocked(dev *gpu.Device) {
	sharedBuilt := make(map[*gpu.Buffer]struct {
		wb    *gpu.Buffer
		count uint32
	})
	for i := range s.sharedMeshBufs {
		sb := &s.sharedMeshBufs[i]
		if sb.wireIB != nil || len(sb.rawIdx) == 0 {
			continue
		}
		wBytes, wc := buildWireframeIndexBytes(sb.rawIdx, sb.indexFmt)
		if wc == 0 {
			sb.rawIdx = nil
			continue
		}
		wb, err := dev.CreateBuffer(s.cx, gpu.BufferDesc{Usage: gpu.UsageIndex, Data: wBytes, Retained: true})
		if err != nil {
			continue
		}
		sb.wireIB = wb
		sb.wireCount = wc
		sb.rawIdx = nil
		sharedBuilt[sb.ib] = struct {
			wb    *gpu.Buffer
			count uint32
		}{wb: wb, count: wc}
	}
	for i := range s.prims {
		p := &s.prims[i]
		if p.wireIB != nil {
			continue
		}
		if p.sharedBuf {
			if built, ok := sharedBuilt[p.ib]; ok {
				p.wireIB = built.wb
				p.wireCount = built.count
				p.rawIdx = nil
			}
			continue
		}
		if len(p.rawIdx) == 0 {
			continue
		}
		wBytes, wc := buildWireframeIndexBytes(p.rawIdx, p.indexFmt)
		if wc == 0 {
			p.rawIdx = nil
			continue
		}
		wb, err := dev.CreateBuffer(s.cx, gpu.BufferDesc{Usage: gpu.UsageIndex, Data: wBytes, Retained: true})
		if err != nil {
			continue
		}
		p.wireIB = wb
		p.wireCount = wc
		p.rawIdx = nil
	}
}

func (s *pluginScene3D) releasePrimsLocked() {
	for i := range s.prims {
		if s.prims[i].sharedBuf {
			continue
		}
		if s.prims[i].vb != nil {
			_ = s.prims[i].vb.Close()
		}
		if s.prims[i].ib != nil {
			_ = s.prims[i].ib.Close()
		}
		if s.prims[i].wireIB != nil {
			_ = s.prims[i].wireIB.Close()
		}
	}
	for i := range s.sharedMeshBufs {
		if s.sharedMeshBufs[i].vb != nil {
			_ = s.sharedMeshBufs[i].vb.Close()
		}
		if s.sharedMeshBufs[i].ib != nil {
			_ = s.sharedMeshBufs[i].ib.Close()
		}
		if s.sharedMeshBufs[i].wireIB != nil {
			_ = s.sharedMeshBufs[i].wireIB.Close()
		}
	}
	s.prims = nil
	s.sharedMeshBufs = nil
	clear(s.primIdx)
	clear(s.groupIdx)
}

func (s *pluginScene3D) releaseInlineTexturesLocked() {
	for _, bg := range s.inlineBGs {
		if bg != nil {
			_ = bg.Close()
		}
	}
	for _, tex := range s.inlineTex {
		if tex != nil {
			_ = tex.Close()
		}
	}
	s.inlineBGs = nil
	s.inlineTex = nil
}

func (s *pluginScene3D) releaseAllItemTexturesLocked() {
	for k, e := range s.itemTexCache {
		if e.bg != nil {
			_ = e.bg.Close()
		}
		if e.tex != nil {
			_ = e.tex.Close()
		}
		delete(s.itemTexCache, k)
	}
}

func (s *pluginScene3D) evictItemTexturesLocked(active map[string]bool) {
	budget := s.maxCachedTex
	if budget <= 0 {
		budget = defaultScene3DMaxCachedTextures
	}
	s.evictItemTexturesToLocked(active, budget)
}

func (s *pluginScene3D) evictItemTexturesToLocked(active map[string]bool, limit int) {
	byteLimit := s.maxCachedByte
	if byteLimit <= 0 {
		byteLimit = defaultScene3DMaxCachedTexBytes
	}
	var totalBytes int64
	for _, e := range s.itemTexCache {
		totalBytes += e.bytes
	}
	for len(s.itemTexCache) > limit || (limit > 0 && totalBytes > byteLimit) {
		var victimKey string
		var victimUsed uint64 = math.MaxUint64
		for k, e := range s.itemTexCache {
			if active != nil && active[k] {
				continue
			}
			if e.lastUsed < victimUsed {
				victimUsed = e.lastUsed
				victimKey = k
			}
		}
		if victimKey == "" {
			return
		}
		e := s.itemTexCache[victimKey]
		totalBytes -= e.bytes
		if e.bg != nil {
			_ = e.bg.Close()
		}
		if e.tex != nil {
			_ = e.tex.Close()
		}
		delete(s.itemTexCache, victimKey)
		s.texEvictions++
	}
}

func (s *pluginScene3D) Close() {
	s.mu.Lock()
	s.closed = true
	s.texGen++
	s.scene = nil
	s.texSlots = nil
	clear(s.inflightTex)
	s.primIdx = nil
	s.groupIdx = nil
	s.releasePrimsLocked()
	s.releaseInlineTexturesLocked()
	s.releaseAllItemTexturesLocked()
	s.texBGs = nil
	s.mu.Unlock()
	s.readyTexMu.Lock()
	s.readyTex = nil
	s.readyTexMu.Unlock()
}

func (s *pluginScene3D) HandleMouseDown(ev nsgocore.MouseButtonEvent) {
	if ev.Clicks >= 2 {
		s.ResetCamera()
		return
	}
	s.mu.Lock()
	s.dragging = true
	s.panning = ev.Modifiers.Shift || ev.Button == nsgocore.MouseButtonRight
	s.lastX = float64(ev.Position.X)
	s.lastY = float64(ev.Position.Y)
	s.mu.Unlock()
}

func (s *pluginScene3D) HandleMouseMove(ev nsgocore.MouseEvent) {
	s.mu.Lock()
	if !s.dragging {
		s.mu.Unlock()
		return
	}
	dx := float64(ev.Position.X) - s.lastX
	dy := float64(ev.Position.Y) - s.lastY
	s.lastX = float64(ev.Position.X)
	s.lastY = float64(ev.Position.Y)
	if s.panning {
		panScale := s.distance * 0.0022
		cosY := math.Cos(s.yaw)
		sinY := math.Sin(s.yaw)
		s.target[0] -= dx * panScale * cosY
		s.target[2] += dx * panScale * sinY
		s.target[1] += dy * panScale
	} else {
		s.yaw -= dx * 0.008
		s.pitch = math.Max(-1.45, math.Min(1.45, s.pitch+dy*0.008))
	}
	s.dirty = true
	s.mu.Unlock()
}

func (s *pluginScene3D) HandleMouseUp(_ nsgocore.MouseButtonEvent) {
	s.mu.Lock()
	s.dragging = false
	s.panning = false
	s.mu.Unlock()
}

func (s *pluginScene3D) HandleMouseLeave() {
	s.mu.Lock()
	s.dragging = false
	s.panning = false
	s.mu.Unlock()
}

func (s *pluginScene3D) HandleWheel(ev nsgocore.WheelEvent) {
	s.mu.Lock()
	if ev.Touchpad && !ev.Modifiers.Control && !ev.Modifiers.Platform {
		if ev.Modifiers.Shift {
			panScale := s.distance * 0.0022
			cosY := math.Cos(s.yaw)
			sinY := math.Sin(s.yaw)
			s.target[0] -= float64(ev.Delta.X) * panScale * cosY
			s.target[2] += float64(ev.Delta.X) * panScale * sinY
			s.target[1] += float64(ev.Delta.Y) * panScale
		} else {
			s.yaw -= float64(ev.Delta.X) * 0.008
			s.pitch = math.Max(-1.45, math.Min(1.45, s.pitch+float64(ev.Delta.Y)*0.008))
		}
	} else {
		factor := math.Exp(float64(ev.Delta.Y) * 0.0022)
		s.distance = math.Max(0.45, math.Min(18.0, s.distance*factor))
	}
	s.dirty = true
	s.mu.Unlock()
}

func (s *pluginScene3D) HandlePinch(ev nsgocore.GestureEvent) {
	s.mu.Lock()
	if ev.Phase == nsgocore.GestureBegan {
		s.pinchBase = s.distance
	} else if s.pinchBase > 0 && ev.Value > 0 {
		s.distance = math.Max(0.45, math.Min(18.0, s.pinchBase/float64(ev.Value)))
		s.dirty = true
	}
	s.mu.Unlock()
}

func (s *pluginScene3D) HandleRotation(ev nsgocore.GestureEvent) {
	s.mu.Lock()
	switch ev.Phase {
	case nsgocore.GestureBegan:
		s.rotBaseYaw = s.yaw
	case nsgocore.GestureChanged:
		s.yaw = s.rotBaseYaw - float64(ev.Value)
		s.dirty = true
	}
	s.mu.Unlock()
}

func (s *pluginScene3D) HandlePan(ev nsgocore.PanEvent) {
	s.mu.Lock()
	if s.dragging {
		s.mu.Unlock()
		return
	}
	switch ev.Phase {
	case nsgocore.GestureBegan:
		s.panBaseYaw = s.yaw
		s.panBasePitch = s.pitch
	case nsgocore.GestureChanged:
		s.yaw = s.panBaseYaw - float64(ev.Translation.X)*0.008
		s.pitch = math.Max(-1.45, math.Min(1.45, s.panBasePitch+float64(ev.Translation.Y)*0.008))
		s.dirty = true
	}
	s.mu.Unlock()
}

func (s *pluginScene3D) OnReady(dev *gpu.Device) {
	meshMod, gridMod := scene3DShaderModules()
	fmtColor := dev.SurfaceFormat()
	sampleCount := 1
	if dev.Features().MSAA4x {
		sampleCount = 4
	}

	ring, err := dev.CreateRingBuffer(s.cx, gpu.RingBufferDesc{
		Label:    "scene3d-uniform-ring",
		SlotSize: 128 * 1024,
		Usage:    gpu.UsageUniform,
		Retained: true,
	})
	if err != nil {
		return
	}
	dynUBGL, err := dev.CreateBindGroupLayout(s.cx, []gpu.BindGroupLayoutEntry{
		{Binding: 0, Visibility: gpu.StageVertex | gpu.StageFragment, Type: gpu.BindingUniform, HasDynamicOffset: true},
	})
	if err != nil {
		return
	}
	texBGL, err := dev.CreateBindGroupLayout(s.cx, []gpu.BindGroupLayoutEntry{
		{Binding: 0, Visibility: gpu.StageFragment, Type: gpu.BindingTexture},
		{Binding: 1, Visibility: gpu.StageFragment, Type: gpu.BindingSampler},
	})
	if err != nil {
		return
	}
	meshUBG, err := dev.CreateBindGroup(s.cx, dynUBGL, []gpu.BindGroupEntry{
		{Binding: 0, Buffer: ring.Buffer(), Size: 240},
	})
	if err != nil {
		return
	}
	gridUBG, err := dev.CreateBindGroup(s.cx, dynUBGL, []gpu.BindGroupEntry{
		{Binding: 0, Buffer: ring.Buffer(), Size: 80},
	})
	if err != nil {
		return
	}
	samp, err := dev.CreateSampler(s.cx, gpu.SamplerDesc{
		MinFilter: gpu.FilterLinear,
		MagFilter: gpu.FilterLinear,
		AddressU:  gpu.AddressRepeat,
		AddressV:  gpu.AddressRepeat,
		Retained:  true,
	})
	if err != nil {
		return
	}
	whiteImg := &image.RGBA{
		Pix:    []byte{255, 255, 255, 255},
		Stride: 4,
		Rect:   image.Rect(0, 0, 1, 1),
	}
	whiteTex, err := dev.CreateTexture(s.cx, gpu.TextureDesc{
		Dimension: gpu.Dim2D,
		Width:     1,
		Height:    1,
		MipLevels: 1,
		Format:    gpu.FormatRGBA8Unorm,
		Usage:     gpu.TextureSampled | gpu.TextureCopyDst,
		Retained:  true,
	})
	if err != nil {
		return
	}
	dev.WriteTextureRGBA(whiteTex, 0, 0, whiteImg)
	whiteBG, err := dev.CreateBindGroup(s.cx, texBGL, []gpu.BindGroupEntry{
		{Binding: 0, Texture: whiteTex},
		{Binding: 1, Sampler: samp},
	})
	if err != nil {
		return
	}

	vertexLayout := []gpu.VertexBufferLayout{{
		Stride:   32,
		StepMode: gpu.StepVertex,
		Attributes: []gpu.VertexAttribute{
			{Location: 0, Offset: 0, Format: gpu.VertexFloat32x3},
			{Location: 1, Offset: 12, Format: gpu.VertexFloat32x3},
			{Location: 2, Offset: 24, Format: gpu.VertexFloat32x2},
		},
	}}
	depthState := &gpu.DepthStencilState{
		Format:       gpu.FormatDepth24Plus,
		DepthWrite:   true,
		DepthCompare: gpu.CompareLessEqual,
	}

	meshPipe, err := dev.CreatePipeline(s.cx, gpu.PipelineDesc{
		Label:         "scene3d-mesh",
		Vertex:        gpu.ShaderStage{Module: meshMod, EntryPoint: "vs_main"},
		Fragment:      gpu.ShaderStage{Module: meshMod, EntryPoint: "fs_main"},
		Layouts:       []*gpu.BindGroupLayout{dynUBGL, texBGL},
		VertexBuffers: vertexLayout,
		Primitive:     gpu.PrimitiveState{Topology: gpu.TopologyTriangleList, CullMode: gpu.CullNone},
		DepthStencil:  depthState,
		Targets:       []gpu.ColorTargetState{{Format: fmtColor, Blend: gpu.BlendAlpha(), WriteMask: gpu.ColorWriteAll}},
		SampleCount:   sampleCount,
		Retained:      true,
	})
	if err != nil {
		return
	}
	glassDepthState := &gpu.DepthStencilState{
		Format:       gpu.FormatDepth24Plus,
		DepthWrite:   false,
		DepthCompare: gpu.CompareLessEqual,
	}
	glassPipe, err := dev.CreatePipeline(s.cx, gpu.PipelineDesc{
		Label:         "scene3d-glass",
		Vertex:        gpu.ShaderStage{Module: meshMod, EntryPoint: "vs_main"},
		Fragment:      gpu.ShaderStage{Module: meshMod, EntryPoint: "fs_main"},
		Layouts:       []*gpu.BindGroupLayout{dynUBGL, texBGL},
		VertexBuffers: vertexLayout,
		Primitive:     gpu.PrimitiveState{Topology: gpu.TopologyTriangleList, CullMode: gpu.CullNone},
		DepthStencil:  glassDepthState,
		Targets:       []gpu.ColorTargetState{{Format: fmtColor, Blend: gpu.BlendAlpha(), WriteMask: gpu.ColorWriteAll}},
		SampleCount:   sampleCount,
		Retained:      true,
	})
	if err != nil {
		return
	}
	wirePipe, err := dev.CreatePipeline(s.cx, gpu.PipelineDesc{
		Label:         "scene3d-wire",
		Vertex:        gpu.ShaderStage{Module: meshMod, EntryPoint: "vs_main"},
		Fragment:      gpu.ShaderStage{Module: meshMod, EntryPoint: "fs_main"},
		Layouts:       []*gpu.BindGroupLayout{dynUBGL, texBGL},
		VertexBuffers: vertexLayout,
		Primitive:     gpu.PrimitiveState{Topology: gpu.TopologyLineList, CullMode: gpu.CullNone},
		DepthStencil:  depthState,
		Targets:       []gpu.ColorTargetState{{Format: fmtColor, Blend: gpu.BlendAlpha(), WriteMask: gpu.ColorWriteAll}},
		SampleCount:   sampleCount,
		Retained:      true,
	})
	if err != nil {
		return
	}
	gridPipe, err := dev.CreatePipeline(s.cx, gpu.PipelineDesc{
		Label:    "scene3d-grid",
		Vertex:   gpu.ShaderStage{Module: gridMod, EntryPoint: "vs_main"},
		Fragment: gpu.ShaderStage{Module: gridMod, EntryPoint: "fs_main"},
		Layouts:  []*gpu.BindGroupLayout{dynUBGL},
		VertexBuffers: []gpu.VertexBufferLayout{{
			Stride:     12,
			StepMode:   gpu.StepVertex,
			Attributes: []gpu.VertexAttribute{{Location: 0, Offset: 0, Format: gpu.VertexFloat32x3}},
		}},
		Primitive:    gpu.PrimitiveState{Topology: gpu.TopologyLineList},
		DepthStencil: &gpu.DepthStencilState{Format: gpu.FormatDepth24Plus, DepthWrite: false, DepthCompare: gpu.CompareLessEqual},
		Targets:      []gpu.ColorTargetState{{Format: fmtColor, Blend: gpu.BlendAlpha(), WriteMask: gpu.ColorWriteAll}},
		SampleCount:  sampleCount,
		Retained:     true,
	})
	if err != nil {
		return
	}

	gridData, gridVerts := buildScene3DGridLines(8, 0.5)
	gridVB, err := dev.CreateBuffer(s.cx, gpu.BufferDesc{
		Label:    "scene3d-grid-vb",
		Usage:    gpu.UsageVertex,
		Data:     gridData,
		Retained: true,
	})
	if err != nil {
		return
	}

	s.mu.Lock()
	s.dev = dev
	s.uniformRing = ring
	s.meshPipe = meshPipe
	s.glassPipe = glassPipe
	s.wirePipe = wirePipe
	s.gridPipe = gridPipe
	s.meshUBG = meshUBG
	s.gridUBG = gridUBG
	s.texBGL = texBGL
	s.sampler = samp
	s.whiteBG = whiteBG
	s.gridVB = gridVB
	s.gridVerts = gridVerts
	s.needsUpload = s.scene != nil
	s.dirty = true
	s.mu.Unlock()
}

func (s *pluginScene3D) OnResize(w, h int) {
	s.mu.Lock()
	s.physW = w
	s.physH = h
	s.dirty = true
	s.mu.Unlock()
}

func (s *pluginScene3D) OnDeviceLost(_ gpu.DeviceLostEvent) {
	s.mu.Lock()
	s.dev = nil
	s.releasePrimsLocked()
	s.releaseInlineTexturesLocked()
	s.releaseAllItemTexturesLocked()
	s.texBGs = nil
	s.dirty = true
	s.mu.Unlock()
}

func (s *pluginScene3D) uploadSceneLocked(dev *gpu.Device, scene *plugin.Scene3DData) {
	uploadStart := time.Now()
	var loadDur, mipDur, texUploadDur, evictDur, geomDur time.Duration
	var hits, misses, loaded, evictedBefore, evictedAfter int64
	var addedBytes int64
	var slowestItem string
	var slowestLoad time.Duration
	evictedBefore = s.texEvictions

	s.releasePrimsLocked()
	s.releaseInlineTexturesLocked()
	if s.itemTexCache == nil {
		s.itemTexCache = make(map[string]*scene3DItemTexEntry)
	}
	s.texGen++
	curGen := s.texGen
	s.texBGs = make([]*gpu.BindGroup, len(scene.Textures))
	s.texSlots = make(map[string][]int, len(scene.Textures))
	if s.inflightTex == nil {
		s.inflightTex = make(map[string]bool)
	}
	activeKeys := make(map[string]bool, len(scene.Textures))
	type texMissJob struct {
		idx      int
		cacheKey string
		itemID   string
		kind     string
		mips     []*image.RGBA
		loadDur  time.Duration
		mipDur   time.Duration
	}
	var syncJobs []texMissJob
	var asyncJobs []texMissJob
	for i := range scene.Textures {
		t := scene.Textures[i]
		cacheKey := ""
		if t.ItemID != "" {
			kind := t.Kind
			if kind == "" {
				kind = "thumbnail"
			}
			cacheKey = t.ItemID + ":" + kind
			activeKeys[cacheKey] = true
			s.texSlots[cacheKey] = append(s.texSlots[cacheKey], i)
			if entry, ok := s.itemTexCache[cacheKey]; ok && entry != nil && entry.bg != nil {
				s.texUseSeq++
				entry.lastUsed = s.texUseSeq
				s.texHits++
				hits++
				s.texBGs[i] = entry.bg
				continue
			}
			s.texMisses++
			misses++
			if s.inflightTex[cacheKey] {
				continue
			}
			if !s.syncTexUpload && s.loadItemTexture != nil {
				s.inflightTex[cacheKey] = true
				asyncJobs = append(asyncJobs, texMissJob{
					idx:      i,
					cacheKey: cacheKey,
					itemID:   t.ItemID,
					kind:     kind,
				})
				continue
			}
			syncJobs = append(syncJobs, texMissJob{
				idx:      i,
				cacheKey: cacheKey,
				itemID:   t.ItemID,
				kind:     kind,
			})
			continue
		}
		syncJobs = append(syncJobs, texMissJob{idx: i})
	}
	s.readyTexMu.Lock()
	kept := s.readyTex[:0]
	for _, rt := range s.readyTex {
		if rt.preload || len(s.texSlots[rt.cacheKey]) > 0 {
			kept = append(kept, rt)
		} else {
			delete(s.inflightTex, rt.cacheKey)
		}
	}
	s.readyTex = kept
	s.readyTexMu.Unlock()
	if len(asyncJobs) > 0 && s.loadItemTexture != nil {
		loadFn := s.loadItemTexture
		sem := s.texSem
		for _, job := range asyncJobs {
			j := job
			go func() {
				if sem != nil {
					sem <- struct{}{}
					defer func() { <-sem }()
				}
				s.mu.Lock()
				_, stillWanted := s.texSlots[j.cacheKey]
				stale := s.closed || (s.texGen != curGen && !stillWanted)
				s.mu.Unlock()
				if stale {
					s.mu.Lock()
					delete(s.inflightTex, j.cacheKey)
					s.mu.Unlock()
					return
				}
				ls := time.Now()
				img := loadFn(j.itemID, j.kind)
				lDur := time.Since(ls)
				if img == nil {
					s.mu.Lock()
					delete(s.inflightTex, j.cacheKey)
					s.mu.Unlock()
					return
				}
				w := uint32(img.Bounds().Dx())
				h := uint32(img.Bounds().Dy())
				if w == 0 || h == 0 {
					s.mu.Lock()
					delete(s.inflightTex, j.cacheKey)
					s.mu.Unlock()
					return
				}
				ms := time.Now()
				mips := gpu.GenerateMipChainRGBA(img, gpu.MaxMipLevels(w, h))
				mDur := time.Since(ms)
				s.mu.Lock()
				_, stillWanted = s.texSlots[j.cacheKey]
				stale = s.closed || (s.texGen != curGen && !stillWanted)
				if stale {
					delete(s.inflightTex, j.cacheKey)
					s.mu.Unlock()
					return
				}
				s.dirty = true
				s.mu.Unlock()
				s.readyTexMu.Lock()
				s.readyTex = append(s.readyTex, scene3DReadyTex{
					gen:      curGen,
					cacheKey: j.cacheKey,
					itemID:   j.itemID,
					mips:     mips,
					loadDur:  lDur,
					mipDur:   mDur,
				})
				s.readyTexMu.Unlock()
			}()
		}
	}
	if len(syncJobs) > 0 {
		loadFn := s.loadItemTexture
		for j := range syncJobs {
			job := &syncJobs[j]
			ls := time.Now()
			var img *image.RGBA
			if job.itemID != "" && loadFn != nil {
				img = loadFn(job.itemID, job.kind)
			}
			if img == nil {
				img = scene.DecodeTexture(job.idx)
			}
			job.loadDur = time.Since(ls)
			if img == nil {
				continue
			}
			w := uint32(img.Bounds().Dx())
			h := uint32(img.Bounds().Dy())
			if w == 0 || h == 0 {
				continue
			}
			ms := time.Now()
			job.mips = gpu.GenerateMipChainRGBA(img, gpu.MaxMipLevels(w, h))
			job.mipDur = time.Since(ms)
		}
		for j := range syncJobs {
			job := &syncJobs[j]
			loadDur += job.loadDur
			mipDur += job.mipDur
			if job.itemID != "" && job.loadDur > slowestLoad {
				slowestLoad = job.loadDur
				slowestItem = job.itemID
			}
			if len(job.mips) == 0 {
				continue
			}
			w := uint32(job.mips[0].Bounds().Dx())
			h := uint32(job.mips[0].Bounds().Dy())
			var approxBytes int64
			for _, mip := range job.mips {
				approxBytes += int64(len(mip.Pix))
			}
			us := time.Now()
			tex, err := dev.CreateTexture(s.cx, gpu.TextureDesc{
				Dimension: gpu.Dim2D,
				Width:     w,
				Height:    h,
				MipLevels: uint32(len(job.mips)),
				Format:    gpu.FormatRGBA8Unorm,
				Usage:     gpu.TextureSampled | gpu.TextureCopyDst,
				Retained:  true,
			})
			if err != nil {
				texUploadDur += time.Since(us)
				job.mips = nil
				continue
			}
			for lvl, mip := range job.mips {
				dev.WriteTextureRGBA(tex, uint32(lvl), 0, mip)
			}
			job.mips = nil
			bg, err := dev.CreateBindGroup(s.cx, s.texBGL, []gpu.BindGroupEntry{
				{Binding: 0, Texture: tex},
				{Binding: 1, Sampler: s.sampler},
			})
			texUploadDur += time.Since(us)
			if err != nil {
				_ = tex.Close()
				continue
			}
			s.texBGs[job.idx] = bg
			loaded++
			addedBytes += approxBytes
			if job.cacheKey != "" {
				s.texUseSeq++
				s.itemTexCache[job.cacheKey] = &scene3DItemTexEntry{
					tex:      tex,
					bg:       bg,
					lastUsed: s.texUseSeq,
					bytes:    approxBytes,
				}
			} else {
				s.inlineTex = append(s.inlineTex, tex)
				s.inlineBGs = append(s.inlineBGs, bg)
			}
		}
	}
	es := time.Now()
	s.evictItemTexturesLocked(activeKeys)
	evictDur = time.Since(es)
	evictedAfter = s.texEvictions
	for i := range scene.Textures {
		scene.Textures[i].RGBA = ""
		scene.Textures[i].Image = ""
		scene.Textures[i].RawRGBA = nil
		scene.Textures[i].RawImage = nil
	}

	gs := time.Now()
	buildWire := s.wireframe
	sharedByID := make(map[string]gpuSharedMeshBuffers, len(scene.Meshes))
	for meshID, mesh := range scene.Meshes {
		var vBytes, iBytes []byte
		idxFmt := gpu.IndexUint32
		var indexCount uint32
		if len(mesh.RawVertices) > 0 && len(mesh.RawIndices) > 0 {
			vBytes = mesh.RawVertices
			iBytes = mesh.RawIndices
			if mesh.IndexFormat == plugin.Scene3DIndexUint16 {
				idxFmt = gpu.IndexUint16
				indexCount = uint32(len(iBytes) / 2)
			} else {
				indexCount = uint32(len(iBytes) / 4)
			}
		} else {
			if len(mesh.Vertices) == 0 || len(mesh.Indices) < 3 {
				continue
			}
			vBytes = float32SliceBytes(mesh.Vertices)
			iBytes = uint32SliceBytes(mesh.Indices)
			indexCount = uint32(len(mesh.Indices))
		}
		if len(vBytes) == 0 || indexCount < 3 {
			continue
		}
		vb, err := dev.CreateBuffer(s.cx, gpu.BufferDesc{Usage: gpu.UsageVertex, Data: vBytes, Retained: true})
		if err != nil {
			continue
		}
		ib, err := dev.CreateBuffer(s.cx, gpu.BufferDesc{Usage: gpu.UsageIndex, Data: iBytes, Retained: true})
		if err != nil {
			_ = vb.Close()
			continue
		}
		var wib *gpu.Buffer
		var wireCount uint32
		var rawIdx []byte
		if buildWire {
			wBytes, wc := buildWireframeIndexBytes(iBytes, idxFmt)
			if wc > 0 {
				if wb, wErr := dev.CreateBuffer(s.cx, gpu.BufferDesc{Usage: gpu.UsageIndex, Data: wBytes, Retained: true}); wErr == nil {
					wib = wb
					wireCount = wc
				}
			}
		} else {
			rawIdx = iBytes
		}
		sb := gpuSharedMeshBuffers{
			vb:         vb,
			ib:         ib,
			wireIB:     wib,
			indexCount: indexCount,
			indexFmt:   idxFmt,
			wireCount:  wireCount,
			rawIdx:     rawIdx,
		}
		sharedByID[meshID] = sb
		s.sharedMeshBufs = append(s.sharedMeshBufs, sb)
	}
	for _, p := range scene.Primitives {
		var vb, ib, wib *gpu.Buffer
		var indexCount, wireCount uint32
		idxFmt := gpu.IndexUint32
		var rawIdx []byte
		var sharedBuf bool
		if p.MeshID != "" {
			sb, ok := sharedByID[p.MeshID]
			if !ok {
				continue
			}
			vb, ib, wib = sb.vb, sb.ib, sb.wireIB
			indexCount, idxFmt, wireCount = sb.indexCount, sb.indexFmt, sb.wireCount
			rawIdx = sb.rawIdx
			sharedBuf = true
		} else {
			var vBytes, iBytes []byte
			if len(p.RawVertices) > 0 && len(p.RawIndices) > 0 {
				vBytes = p.RawVertices
				iBytes = p.RawIndices
				if p.IndexFormat == plugin.Scene3DIndexUint16 {
					idxFmt = gpu.IndexUint16
					indexCount = uint32(len(iBytes) / 2)
				} else {
					indexCount = uint32(len(iBytes) / 4)
				}
			} else {
				if len(p.Vertices) == 0 || len(p.Indices) < 3 {
					continue
				}
				vBytes = float32SliceBytes(p.Vertices)
				iBytes = uint32SliceBytes(p.Indices)
				indexCount = uint32(len(p.Indices))
			}
			if len(vBytes) == 0 || indexCount < 3 {
				continue
			}
			var err error
			vb, err = dev.CreateBuffer(s.cx, gpu.BufferDesc{Usage: gpu.UsageVertex, Data: vBytes, Retained: true})
			if err != nil {
				continue
			}
			ib, err = dev.CreateBuffer(s.cx, gpu.BufferDesc{Usage: gpu.UsageIndex, Data: iBytes, Retained: true})
			if err != nil {
				_ = vb.Close()
				continue
			}
			if buildWire {
				wBytes, wc := buildWireframeIndexBytes(iBytes, idxFmt)
				if wc > 0 {
					if wb, wErr := dev.CreateBuffer(s.cx, gpu.BufferDesc{Usage: gpu.UsageIndex, Data: wBytes, Retained: true}); wErr == nil {
						wib = wb
						wireCount = wc
					}
				}
			} else {
				rawIdx = iBytes
			}
		}
		m := mat4IdentityF64()
		baseModel := m
		hasBaseModel := p.HasTransform
		if hasBaseModel {
			baseModel = p.Transform
			m = p.Transform
		}
		bc := p.BaseColor
		if p.ID != "" && s.nodeUpdates != nil {
			if _, groupKey, hasColon := strings.Cut(p.ID, ":"); hasColon && groupKey != "" {
				if u, ok := s.nodeUpdates["group:"+groupKey]; ok {
					if u.HasPos || u.HasRot || u.HasScale {
						m = buildNodeModelMatrix(u.Pos, u.RotX, u.RotY, u.RotZ, u.Scale)
					}
					if u.HasColor {
						bc = u.Color
					}
				}
			}
			if u, ok := s.nodeUpdates[p.ID]; ok {
				if u.HasPos || u.HasRot || u.HasScale {
					m = buildNodeModelMatrix(u.Pos, u.RotX, u.RotY, u.RotZ, u.Scale)
				}
				if u.HasColor {
					bc = u.Color
				}
			}
		}
		primPos := len(s.prims)
		s.prims = append(s.prims, gpuPrimBuffers{
			id:           p.ID,
			vb:           vb,
			ib:           ib,
			wireIB:       wib,
			indexCount:   indexCount,
			indexFmt:     idxFmt,
			wireCount:    wireCount,
			rawIdx:       rawIdx,
			baseColor:    bc,
			textureIndex: p.TextureIndex,
			baseModel:    baseModel,
			hasBaseModel: hasBaseModel,
			model:        m,
			sharedBuf:    sharedBuf,
		})
		if p.ID != "" {
			if s.primIdx == nil {
				s.primIdx = make(map[string]int, len(scene.Primitives))
			}
			s.primIdx[p.ID] = primPos
			if _, groupKey, hasColon := strings.Cut(p.ID, ":"); hasColon && groupKey != "" {
				if s.groupIdx == nil {
					s.groupIdx = make(map[string][]int, len(scene.Primitives)/4)
				}
				s.groupIdx[groupKey] = append(s.groupIdx[groupKey], primPos)
			}
		}
	}
	geomDur = time.Since(gs)
	clear(scene.Meshes)
	for i := range scene.Primitives {
		scene.Primitives[i].Vertices = nil
		scene.Primitives[i].VerticesBase64 = ""
		scene.Primitives[i].Indices = nil
		scene.Primitives[i].IndicesBase64 = ""
		scene.Primitives[i].RawVertices = nil
		scene.Primitives[i].RawIndices = nil
	}

	var cacheBytes int64
	for _, e := range s.itemTexCache {
		cacheBytes += e.bytes
	}
	totalElapsed := time.Since(uploadStart)
	totalMs := totalElapsed.Milliseconds()
	detail := fmt.Sprintf(
		"prims=%d tex[total=%d hit=%d miss=%d loaded=%d evict=%d added=%.1fMB cache=%d(%.1fMB)] timing[load=%.1fms mip=%.1fms upload=%.1fms evict=%.1fms geom=%.1fms total=%.1fms] slowest=%s(%.1fms)",
		len(s.prims),
		len(scene.Textures),
		hits,
		misses,
		loaded,
		evictedAfter-evictedBefore,
		float64(addedBytes)/(1024*1024),
		len(s.itemTexCache),
		float64(cacheBytes)/(1024*1024),
		float64(loadDur.Microseconds())/1000.0,
		float64(mipDur.Microseconds())/1000.0,
		float64(texUploadDur.Microseconds())/1000.0,
		float64(evictDur.Microseconds())/1000.0,
		float64(geomDur.Microseconds())/1000.0,
		float64(totalElapsed.Microseconds())/1000.0,
		slowestItem,
		float64(slowestLoad.Microseconds())/1000.0,
	)
	level := "perf"
	if totalMs >= 16 || misses > 0 {
		if totalMs >= 16 {
			level = "warn"
		}
		core.RecordLog(level, "scene3d", "Scene3D upload", detail, totalMs)
	}
	if s.onUploadStats != nil {
		s.onUploadStats(uploadStart, totalElapsed, detail)
	}
}

func (s *pluginScene3D) drainReadyTexturesLocked(dev *gpu.Device) bool {
	s.readyTexMu.Lock()
	if len(s.readyTex) == 0 {
		s.readyTexMu.Unlock()
		return false
	}
	pending := s.readyTex
	s.readyTex = nil
	s.readyTexMu.Unlock()

	activePending := pending[:0]
	var bgPending []scene3DReadyTex
	for _, item := range pending {
		if len(s.texSlots[item.cacheKey]) > 0 {
			activePending = append(activePending, item)
		} else {
			bgPending = append(bgPending, item)
		}
	}
	pending = append(activePending, bgPending...)

	start := time.Now()
	uploaded := 0
	var addedBytes int64
	var loadSum, mipSum time.Duration
	remainingStart := len(pending)
	justUploaded := make(map[string]bool, scene3DMaxUploadsPerFrame)
	for i, item := range pending {
		if s.closed {
			delete(s.inflightTex, item.cacheKey)
			continue
		}
		if !item.preload && item.gen != s.texGen && len(s.texSlots[item.cacheKey]) == 0 {
			delete(s.inflightTex, item.cacheKey)
			continue
		}
		if uploaded >= scene3DMaxUploadsPerFrame || (uploaded > 0 && time.Since(start) >= scene3DUploadBudgetPerFrame) {
			remainingStart = i
			break
		}
		delete(s.inflightTex, item.cacheKey)
		if entry, ok := s.itemTexCache[item.cacheKey]; ok && entry != nil && entry.bg != nil {
			s.texUseSeq++
			entry.lastUsed = s.texUseSeq
			if slots, ok := s.texSlots[item.cacheKey]; ok {
				for _, slot := range slots {
					if slot >= 0 && slot < len(s.texBGs) {
						s.texBGs[slot] = entry.bg
					}
				}
			}
			continue
		}
		if len(item.mips) == 0 {
			continue
		}
		w := uint32(item.mips[0].Bounds().Dx())
		h := uint32(item.mips[0].Bounds().Dy())
		var approxBytes int64
		for _, mip := range item.mips {
			approxBytes += int64(len(mip.Pix))
		}
		tex, err := dev.CreateTexture(s.cx, gpu.TextureDesc{
			Dimension: gpu.Dim2D,
			Width:     w,
			Height:    h,
			MipLevels: uint32(len(item.mips)),
			Format:    gpu.FormatRGBA8Unorm,
			Usage:     gpu.TextureSampled | gpu.TextureCopyDst,
			Retained:  true,
		})
		if err != nil {
			continue
		}
		for lvl, mip := range item.mips {
			dev.WriteTextureRGBA(tex, uint32(lvl), 0, mip)
		}
		bg, err := dev.CreateBindGroup(s.cx, s.texBGL, []gpu.BindGroupEntry{
			{Binding: 0, Texture: tex},
			{Binding: 1, Sampler: s.sampler},
		})
		if err != nil {
			_ = tex.Close()
			continue
		}
		s.texUseSeq++
		s.itemTexCache[item.cacheKey] = &scene3DItemTexEntry{
			tex:      tex,
			bg:       bg,
			lastUsed: s.texUseSeq,
			bytes:    approxBytes,
		}
		justUploaded[item.cacheKey] = true
		if slots, ok := s.texSlots[item.cacheKey]; ok {
			for _, slot := range slots {
				if slot >= 0 && slot < len(s.texBGs) {
					s.texBGs[slot] = bg
				}
			}
		}
		uploaded++
		addedBytes += approxBytes
		loadSum += item.loadDur
		mipSum += item.mipDur
	}
	if remainingStart < len(pending) {
		s.readyTexMu.Lock()
		s.readyTex = append(pending[remainingStart:], s.readyTex...)
		s.readyTexMu.Unlock()
		s.dirty = true
	}
	if uploaded > 0 {
		active := make(map[string]bool, len(s.texSlots)+len(justUploaded))
		for k := range s.texSlots {
			active[k] = true
		}
		for k := range justUploaded {
			active[k] = true
		}
		s.evictItemTexturesLocked(active)
		elapsed := time.Since(start)
		if elapsed >= 4*time.Millisecond {
			core.RecordLog(
				"perf",
				"scene3d",
				"Scene3D async upload",
				fmt.Sprintf("uploaded=%d remain=%d added=%.1fMB loadSum=%.1fms mipSum=%.1fms upload=%.1fms", uploaded, len(pending)-remainingStart, float64(addedBytes)/(1024*1024), float64(loadSum.Microseconds())/1000.0, float64(mipSum.Microseconds())/1000.0, float64(elapsed.Microseconds())/1000.0),
				elapsed.Milliseconds(),
			)
		}
		return true
	}
	return remainingStart < len(pending)
}

func (s *pluginScene3D) OnFrame(frame *gpu.Frame) {
	s.mu.Lock()
	dev := s.dev
	if dev == nil || s.closed || s.meshPipe == nil || s.uniformRing == nil {
		s.mu.Unlock()
		return
	}
	if s.needsUpload && s.scene != nil {
		s.uploadSceneLocked(dev, s.scene)
		s.needsUpload = false
		s.dirty = true
	}
	if s.wireframe {
		s.ensureWireBuffersLocked(dev)
	}
	if s.drainReadyTexturesLocked(dev) {
		s.dirty = true
	}
	now := time.Now()
	dt := 0.016
	if !s.lastFrameAt.IsZero() {
		dt = math.Min(0.05, math.Max(0.001, now.Sub(s.lastFrameAt).Seconds()))
	}
	s.lastFrameAt = now
	if s.autoRotate && !s.dragging {
		s.yaw += dt * 0.55
		s.dirty = true
	}
	onFrame := s.onFrame
	continuous := s.continuous
	if continuous || len(s.inflightTex) > 0 {
		s.dirty = true
	}
	if !s.dirty {
		s.mu.Unlock()
		if onFrame != nil && continuous {
			surfW, surfH := frame.Size()
			onFrame(float32(dt), uint32(surfW), uint32(surfH))
		}
		return
	}
	s.dirty = continuous || len(s.inflightTex) > 0
	onFrameStats := s.onFrameStats
	frameStart := time.Now()
	var drawCount int64
	defer func() {
		if onFrameStats != nil {
			onFrameStats(time.Since(frameStart), drawCount)
		}
	}()

	scene := s.scene
	prims := s.prims
	texBGs := s.texBGs
	whiteBG := s.whiteBG
	meshPipe := s.meshPipe
	glassPipe := s.glassPipe
	wirePipe := s.wirePipe
	gridPipe := s.gridPipe
	meshUBG := s.meshUBG
	gridUBG := s.gridUBG
	gridVB := s.gridVB
	gridVerts := s.gridVerts
	ring := s.uniformRing
	yaw := s.yaw
	pitch := s.pitch
	dist := s.distance
	target := s.target
	customCam := s.customCam
	camPos := s.camPos
	camTarget := s.camTarget
	camFOV := s.camFOV
	farPlane := s.farPlane
	showGrid := s.showGrid
	wireframe := s.wireframe
	clearColor := s.clearColor
	atmo := s.atmosphere
	s.mu.Unlock()

	surfW, surfH := frame.Size()
	if surfW <= 0 || surfH <= 0 {
		surfW, surfH = s.physW, s.physH
	}
	if surfW <= 0 || surfH <= 0 {
		return
	}
	if onFrame != nil && continuous {
		onFrame(float32(dt), uint32(surfW), uint32(surfH))
	}
	aspect := float64(surfW) / float64(surfH)

	var camX, camY, camZ float64
	activeTarget := target
	fovDeg := 45.0
	if customCam {
		camX, camY, camZ = camPos[0], camPos[1], camPos[2]
		activeTarget = camTarget
		if camFOV > 1 {
			fovDeg = camFOV
		}
	} else {
		camX = target[0] + dist*math.Cos(pitch)*math.Sin(yaw)
		camY = target[1] + dist*math.Sin(pitch)
		camZ = target[2] + dist*math.Cos(pitch)*math.Cos(yaw)
	}
	if farPlane < 10 {
		farPlane = 100.0
	}

	proj := mat4Perspective(fovDeg*math.Pi/180.0, aspect, 0.05, farPlane)
	view := mat4LookAt([3]float64{camX, camY, camZ}, activeTarget, [3]float64{0, 1, 0})
	vp := mat4MulF64(proj, view)

	baseModel := mat4IdentityF64()
	if scene != nil && !scene.WorldSpace {
		cx := float64(scene.BoundsMin[0]+scene.BoundsMax[0]) * 0.5
		cy := float64(scene.BoundsMin[1])
		cz := float64(scene.BoundsMin[2]+scene.BoundsMax[2]) * 0.5
		dx := float64(scene.BoundsMax[0] - scene.BoundsMin[0])
		dy := float64(scene.BoundsMax[1] - scene.BoundsMin[1])
		dz := float64(scene.BoundsMax[2] - scene.BoundsMin[2])
		maxDim := math.Max(dx, math.Max(dy, dz))
		sc := 1.0
		if maxDim > 1e-5 {
			sc = 1.6 / maxDim
		}
		baseModel = [16]float64{
			sc, 0, 0, 0,
			0, sc, 0, 0,
			0, 0, sc, 0,
			-cx * sc, -cy * sc, -cz * sc, 1,
		}
	}

	pass := frame.BeginRenderPass(gpu.RenderPassDesc{
		ColorAttachments: []gpu.ColorAttachment{{
			LoadOp:     gpu.LoadClear,
			StoreOp:    gpu.StoreStore,
			ClearColor: clearColor,
		}},
		DepthStencil: &gpu.DepthStencilAttachment{
			DepthLoadOp:  gpu.LoadClear,
			DepthStoreOp: gpu.StoreStore,
			ClearDepth:   1.0,
		},
	})

	if showGrid && gridPipe != nil && gridVB != nil && gridVerts > 0 {
		var gbuf [80]byte
		putMat4F32(gbuf[0:64], vp)
		putFloat32s(gbuf[64:80], 0.55, 0.58, 0.65, 0.45)
		if _, off, err := ring.Write(gbuf[:]); err == nil {
			pass.SetPipeline(gridPipe)
			pass.SetBindGroup(0, gridUBG, off)
			pass.SetVertexBuffer(0, gridVB, 0)
			pass.Draw(gridVerts, 0)
		}
	}

	wireFlag := float32(0)
	activePipe := meshPipe
	if wireframe {
		wireFlag = 1
		activePipe = wirePipe
	}
	pass.SetPipeline(activePipe)
	type glassDraw struct {
		p     gpuPrimBuffers
		model [16]float64
		dist2 float64
	}
	var glassPrims []glassDraw
	for _, p := range prims {
		model := baseModel
		if p.id != "" || p.hasBaseModel {
			model = mat4MulF64(baseModel, p.model)
		}
		if !wireframe && strings.HasPrefix(p.id, "glass:") {
			dx := model[12] - camX
			dy := model[13] - camY
			dz := model[14] - camZ
			glassPrims = append(glassPrims, glassDraw{p: p, model: model, dist2: dx*dx + dy*dy + dz*dz})
			continue
		}
		mvp := mat4MulF64(vp, model)
		mode := wireFlag
		if !wireframe {
			if strings.HasPrefix(p.id, "portalring:") {
				mode = 5
			} else if strings.HasPrefix(p.id, "glow:") {
				mode = 2
			} else if strings.HasPrefix(p.id, "reflect:") {
				mode = 3
			} else if strings.HasPrefix(p.id, "art:") {
				mode = 4
			}
		}
		fogDensity := atmo.FogDensity
		if p.id == "glow:sky" {
			fogDensity = 0
		}
		var mbuf [240]byte
		putMat4F32(mbuf[0:64], mvp)
		putMat4F32(mbuf[64:128], model)
		putFloat32s(mbuf[128:144], p.baseColor[0], p.baseColor[1], p.baseColor[2], p.baseColor[3])
		putFloat32s(mbuf[144:160], float32(camX), float32(camY), float32(camZ), mode)
		putFloat32s(mbuf[160:176], atmo.FogColor[0], atmo.FogColor[1], atmo.FogColor[2], fogDensity)
		putFloat32s(mbuf[176:192], atmo.FogStart, atmo.LightSpacing, atmo.LightPhase, atmo.LightIntensity)
		putFloat32s(mbuf[192:208], atmo.SconceColor[0], atmo.SconceColor[1], atmo.SconceColor[2], atmo.SconceIntensity)
		putFloat32s(mbuf[208:224], atmo.SconceSpacing, atmo.SconcePhase, atmo.HalfW, atmo.LightHeight)
		putFloat32s(mbuf[224:240], float32(time.Since(s.startAt).Seconds()), atmo.PortalFX, 0, 0)
		_, off, err := ring.Write(mbuf[:])
		if err != nil {
			continue
		}
		texBG := whiteBG
		if p.textureIndex >= 0 && p.textureIndex < len(texBGs) && texBGs[p.textureIndex] != nil {
			texBG = texBGs[p.textureIndex]
		}
		pass.SetBindGroup(0, meshUBG, off)
		pass.SetBindGroup(1, texBG)
		pass.SetVertexBuffer(0, p.vb, 0)
		if wireframe && p.wireIB != nil {
			pass.SetIndexBuffer(p.wireIB, gpu.IndexUint32, 0)
			pass.DrawIndexed(p.wireCount, 0, 0)
		} else {
			pass.SetIndexBuffer(p.ib, p.indexFmt, 0)
			pass.DrawIndexed(p.indexCount, 0, 0)
		}
		drawCount++
	}
	if len(glassPrims) > 0 && glassPipe != nil {
		for i := 1; i < len(glassPrims); i++ {
			cur := glassPrims[i]
			j := i - 1
			for j >= 0 && glassPrims[j].dist2 < cur.dist2 {
				glassPrims[j+1] = glassPrims[j]
				j--
			}
			glassPrims[j+1] = cur
		}
		pass.SetPipeline(glassPipe)
		for _, gd := range glassPrims {
			p := gd.p
			mvp := mat4MulF64(vp, gd.model)
			var mbuf [240]byte
			putMat4F32(mbuf[0:64], mvp)
			putMat4F32(mbuf[64:128], gd.model)
			putFloat32s(mbuf[128:144], p.baseColor[0], p.baseColor[1], p.baseColor[2], p.baseColor[3])
			putFloat32s(mbuf[144:160], float32(camX), float32(camY), float32(camZ), 6.0)
			putFloat32s(mbuf[160:176], atmo.FogColor[0], atmo.FogColor[1], atmo.FogColor[2], atmo.FogDensity)
			putFloat32s(mbuf[176:192], atmo.FogStart, atmo.LightSpacing, atmo.LightPhase, atmo.LightIntensity)
			putFloat32s(mbuf[192:208], atmo.SconceColor[0], atmo.SconceColor[1], atmo.SconceColor[2], atmo.SconceIntensity)
			putFloat32s(mbuf[208:224], atmo.SconceSpacing, atmo.SconcePhase, atmo.HalfW, atmo.LightHeight)
			putFloat32s(mbuf[224:240], float32(time.Since(s.startAt).Seconds()), atmo.PortalFX, 0, 0)
			_, off, err := ring.Write(mbuf[:])
			if err != nil {
				continue
			}
			texBG := whiteBG
			if p.textureIndex >= 0 && p.textureIndex < len(texBGs) && texBGs[p.textureIndex] != nil {
				texBG = texBGs[p.textureIndex]
			}
			pass.SetBindGroup(0, meshUBG, off)
			pass.SetBindGroup(1, texBG)
			pass.SetVertexBuffer(0, p.vb, 0)
			pass.SetIndexBuffer(p.ib, p.indexFmt, 0)
			pass.DrawIndexed(p.indexCount, 0, 0)
			drawCount++
		}
	}

	pass.End()
}

func RenderScene3DThumbnail(scene *plugin.Scene3DData, opts plugin.Render3DThumbnailOptions) (*image.RGBA, error) {
	if scene == nil || len(scene.Primitives) == 0 {
		return nil, errors.New("scene has no renderable primitives")
	}

	w := opts.Width
	if w <= 0 {
		w = 480
	}
	if w < 64 {
		w = 64
	}
	if w > 1024 {
		w = 1024
	}
	h := opts.Height
	if h <= 0 {
		h = 480
	}
	if h < 64 {
		h = 64
	}
	if h > 1024 {
		h = 1024
	}

	cx := nsgocore.NewRoot(nsgocore.RootOptions{})
	defer cx.Dispose()

	s3d := newPluginScene3D(cx)
	s3d.syncTexUpload = true
	defer s3d.Close()

	dx := float64(scene.BoundsMax[0] - scene.BoundsMin[0])
	dy := float64(scene.BoundsMax[1] - scene.BoundsMin[1])
	dz := float64(scene.BoundsMax[2] - scene.BoundsMin[2])
	maxDim := math.Max(dx, math.Max(dy, dz))
	sc := 1.0
	if maxDim > 1e-5 {
		sc = 1.6 / maxDim
	}

	s3d.mu.Lock()
	s3d.yaw = 0.65
	s3d.pitch = 0.35
	s3d.distance = 2.35
	s3d.target = [3]float64{0, dy * sc * 0.5, 0}
	s3d.showGrid = false
	s3d.clearColor = parseHexColorOrDefault(opts.Background, nsgocore.RGBA(0x262930, 1))
	if opts.Yaw != nil {
		s3d.yaw = *opts.Yaw
	}
	if opts.Pitch != nil {
		s3d.pitch = math.Max(-1.45, math.Min(1.45, *opts.Pitch))
	}
	if opts.Distance != nil {
		s3d.distance = math.Max(0.4, math.Min(30.0, *opts.Distance))
	}
	if opts.ShowGrid != nil {
		s3d.showGrid = *opts.ShowGrid
	}
	s3d.mu.Unlock()
	s3d.SetScene(scene)

	sw := gpu.NewSoftwareRendererWithConfig(w, h, gpu.FormatRGBA8Unorm, gpu.FormatDepth24Plus, 4)
	defer sw.Close()

	dev := sw.Device()
	s3d.OnReady(dev)
	s3d.OnResize(w, h)

	frame := dev.BeginFrame(time.Now())
	s3d.OnFrame(frame)
	frame.Submit()
	dev.EndFrame(frame)
	sw.WaitIdle()

	if err := sw.LastError(); err != nil {
		return nil, err
	}
	src := sw.Image()
	if src == nil {
		return nil, errors.New("software renderer produced nil image")
	}
	out := image.NewRGBA(src.Bounds())
	copy(out.Pix, src.Pix)
	return out, nil
}

func parseHexColorOrDefault(raw string, fallback nsgocore.Color) nsgocore.Color {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	switch len(s) {
	case 6:
		v, err := strconv.ParseUint(s, 16, 32)
		if err != nil {
			return fallback
		}
		return nsgocore.RGBA(uint32(v), 1)
	case 8:
		v, err := strconv.ParseUint(s, 16, 32)
		if err != nil {
			return fallback
		}
		rgb := uint32(v >> 8)
		a := float32(v&0xff) / 255.0
		return nsgocore.RGBA(rgb, a)
	default:
		return fallback
	}
}

func buildScene3DGridLines(halfCount int, step float32) ([]byte, uint32) {
	extent := float32(halfCount) * step
	verts := make([]float32, 0, (halfCount*2+1)*4*3)
	for i := -halfCount; i <= halfCount; i++ {
		p := float32(i) * step
		verts = append(verts, -extent, 0, p, extent, 0, p)
		verts = append(verts, p, 0, -extent, p, 0, extent)
	}
	return float32SliceBytes(verts), uint32(len(verts) / 3)
}

func float32SliceBytes(src []float32) []byte {
	out := make([]byte, len(src)*4)
	for i, v := range src {
		binary.LittleEndian.PutUint32(out[i*4:], math.Float32bits(v))
	}
	return out
}

func uint32SliceBytes(src []uint32) []byte {
	out := make([]byte, len(src)*4)
	for i, v := range src {
		binary.LittleEndian.PutUint32(out[i*4:], v)
	}
	return out
}

func putMat4F32(dst []byte, m [16]float64) {
	for i := 0; i < 16; i++ {
		binary.LittleEndian.PutUint32(dst[i*4:], math.Float32bits(float32(m[i])))
	}
}

func mat4IdentityF64() [16]float64 {
	return [16]float64{
		1, 0, 0, 0,
		0, 1, 0, 0,
		0, 0, 1, 0,
		0, 0, 0, 1,
	}
}

func mat4MulF64(a, b [16]float64) [16]float64 {
	var out [16]float64
	for col := 0; col < 4; col++ {
		for row := 0; row < 4; row++ {
			sum := 0.0
			for k := 0; k < 4; k++ {
				sum += a[k*4+row] * b[col*4+k]
			}
			out[col*4+row] = sum
		}
	}
	return out
}

func mat4Perspective(fovRad, aspect, near, far float64) [16]float64 {
	f := 1.0 / math.Tan(fovRad*0.5)
	nf := 1.0 / (near - far)
	return [16]float64{
		f / aspect, 0, 0, 0,
		0, f, 0, 0,
		0, 0, far * nf, -1,
		0, 0, (far * near) * nf, 0,
	}
}

func mat4LookAt(eye, center, up [3]float64) [16]float64 {
	fx := center[0] - eye[0]
	fy := center[1] - eye[1]
	fz := center[2] - eye[2]
	fl := math.Sqrt(fx*fx + fy*fy + fz*fz)
	if fl > 1e-8 {
		fx, fy, fz = fx/fl, fy/fl, fz/fl
	}
	sx := fy*up[2] - fz*up[1]
	sy := fz*up[0] - fx*up[2]
	sz := fx*up[1] - fy*up[0]
	sl := math.Sqrt(sx*sx + sy*sy + sz*sz)
	if sl > 1e-8 {
		sx, sy, sz = sx/sl, sy/sl, sz/sl
	}
	ux := sy*fz - sz*fy
	uy := sz*fx - sx*fz
	uz := sx*fy - sy*fx
	return [16]float64{
		sx, ux, -fx, 0,
		sy, uy, -fy, 0,
		sz, uz, -fz, 0,
		-(sx*eye[0] + sy*eye[1] + sz*eye[2]),
		-(ux*eye[0] + uy*eye[1] + uz*eye[2]),
		fx*eye[0] + fy*eye[1] + fz*eye[2],
		1,
	}
}
