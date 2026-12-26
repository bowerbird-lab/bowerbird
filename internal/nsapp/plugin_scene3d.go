package nsapp

import (
	"encoding/binary"
	"errors"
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
	let alpha = texCol.a * u.baseColor.a;
	if (u.camPos.w > 0.5) {
		return vec4<f32>(0.55, 0.72, 0.98, 0.92);
	}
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
	let lit = albedo * (hemi + vec3<f32>(d1 + d2 + d3)) + vec3<f32>(spec);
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
	vb           *gpu.Buffer
	ib           *gpu.Buffer
	wireIB       *gpu.Buffer
	indexCount   uint32
	wireCount    uint32
	baseColor    [4]float32
	textureIndex int
}

type pluginScene3D struct {
	cx *nsgocore.Scope

	mu         sync.Mutex
	scene      *core.GLTFScene
	needsUpload bool
	dirty      bool
	closed     bool

	yaw        float64
	pitch      float64
	distance   float64
	target     [3]float64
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
	wirePipe     *gpu.Pipeline
	gridPipe     *gpu.Pipeline
	meshUBG      *gpu.BindGroup
	gridUBG      *gpu.BindGroup
	texBGL       *gpu.BindGroupLayout
	sampler      *gpu.Sampler
	whiteBG      *gpu.BindGroup
	texBGs       []*gpu.BindGroup
	prims        []gpuPrimBuffers
	gridVB       *gpu.Buffer
	gridVerts    uint32
	physW        int
	physH        int
}

func newPluginScene3D(cx *nsgocore.Scope) *pluginScene3D {
	return &pluginScene3D{
		cx:       cx,
		dirty:    true,
		yaw:      0.65,
		pitch:    0.35,
		distance: 2.8,
		target:   [3]float64{0, 0.45, 0},
		showGrid: true,
	}
}

func (s *pluginScene3D) SetScene(scene *core.GLTFScene) {
	s.mu.Lock()
	s.scene = scene
	s.needsUpload = true
	s.dirty = true
	s.yaw = 0.65
	s.pitch = 0.35
	s.distance = 2.8
	s.target = [3]float64{0, 0.45, 0}
	s.mu.Unlock()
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

func (s *pluginScene3D) Close() {
	s.mu.Lock()
	s.closed = true
	s.scene = nil
	s.prims = nil
	s.texBGs = nil
	s.mu.Unlock()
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
		{Binding: 0, Buffer: ring.Buffer(), Size: 160},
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
	s.prims = nil
	s.texBGs = nil
	s.dirty = true
	s.mu.Unlock()
}

func (s *pluginScene3D) uploadSceneLocked(dev *gpu.Device, scene *core.GLTFScene) {
	s.prims = nil
	s.texBGs = make([]*gpu.BindGroup, len(scene.Textures))
	for i, img := range scene.Textures {
		if img == nil {
			continue
		}
		w := uint32(img.Bounds().Dx())
		h := uint32(img.Bounds().Dy())
		if w == 0 || h == 0 {
			continue
		}
		mips := gpu.GenerateMipChainRGBA(img, gpu.MaxMipLevels(w, h))
		tex, err := dev.CreateTexture(s.cx, gpu.TextureDesc{
			Dimension: gpu.Dim2D,
			Width:     w,
			Height:    h,
			MipLevels: uint32(len(mips)),
			Format:    gpu.FormatRGBA8Unorm,
			Usage:     gpu.TextureSampled | gpu.TextureCopyDst,
			Retained:  true,
		})
		if err != nil {
			continue
		}
		for lvl, mip := range mips {
			dev.WriteTextureRGBA(tex, uint32(lvl), 0, mip)
		}
		if bg, err := dev.CreateBindGroup(s.cx, s.texBGL, []gpu.BindGroupEntry{
			{Binding: 0, Texture: tex},
			{Binding: 1, Sampler: s.sampler},
		}); err == nil {
			s.texBGs[i] = bg
		}
	}

	for _, p := range scene.Primitives {
		if len(p.Vertices) == 0 || len(p.Indices) < 3 {
			continue
		}
		vBytes := float32SliceBytes(p.Vertices)
		iBytes := uint32SliceBytes(p.Indices)
		wireIdx := make([]uint32, 0, len(p.Indices)*2)
		for i := 0; i+2 < len(p.Indices); i += 3 {
			a, b, c := p.Indices[i], p.Indices[i+1], p.Indices[i+2]
			wireIdx = append(wireIdx, a, b, b, c, c, a)
		}
		wBytes := uint32SliceBytes(wireIdx)

		vb, err := dev.CreateBuffer(s.cx, gpu.BufferDesc{Usage: gpu.UsageVertex, Data: vBytes, Retained: true})
		if err != nil {
			continue
		}
		ib, err := dev.CreateBuffer(s.cx, gpu.BufferDesc{Usage: gpu.UsageIndex, Data: iBytes, Retained: true})
		if err != nil {
			continue
		}
		wib, err := dev.CreateBuffer(s.cx, gpu.BufferDesc{Usage: gpu.UsageIndex, Data: wBytes, Retained: true})
		if err != nil {
			continue
		}
		s.prims = append(s.prims, gpuPrimBuffers{
			vb:           vb,
			ib:           ib,
			wireIB:       wib,
			indexCount:   uint32(len(p.Indices)),
			wireCount:    uint32(len(wireIdx)),
			baseColor:    p.BaseColor,
			textureIndex: p.TextureIndex,
		})
	}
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
	now := time.Now()
	if s.autoRotate && !s.dragging {
		dt := 0.016
		if !s.lastFrameAt.IsZero() {
			dt = math.Min(0.1, now.Sub(s.lastFrameAt).Seconds())
		}
		s.yaw += dt * 0.55
		s.dirty = true
	}
	s.lastFrameAt = now
	if !s.dirty {
		s.mu.Unlock()
		return
	}
	s.dirty = false

	scene := s.scene
	prims := s.prims
	texBGs := s.texBGs
	whiteBG := s.whiteBG
	meshPipe := s.meshPipe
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
	showGrid := s.showGrid
	wireframe := s.wireframe
	clearColor := s.clearColor
	s.mu.Unlock()

	surfW, surfH := frame.Size()
	if surfW <= 0 || surfH <= 0 {
		surfW, surfH = s.physW, s.physH
	}
	if surfW <= 0 || surfH <= 0 {
		return
	}
	aspect := float64(surfW) / float64(surfH)

	camX := target[0] + dist*math.Cos(pitch)*math.Sin(yaw)
	camY := target[1] + dist*math.Sin(pitch)
	camZ := target[2] + dist*math.Cos(pitch)*math.Cos(yaw)

	proj := mat4Perspective(45.0*math.Pi/180.0, aspect, 0.05, 100.0)
	view := mat4LookAt([3]float64{camX, camY, camZ}, target, [3]float64{0, 1, 0})
	vp := mat4MulF64(proj, view)

	model := mat4IdentityF64()
	if scene != nil {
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
		model = [16]float64{
			sc, 0, 0, 0,
			0, sc, 0, 0,
			0, 0, sc, 0,
			-cx * sc, -cy * sc, -cz * sc, 1,
		}
	}
	mvp := mat4MulF64(vp, model)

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
	for _, p := range prims {
		var mbuf [160]byte
		putMat4F32(mbuf[0:64], mvp)
		putMat4F32(mbuf[64:128], model)
		putFloat32s(mbuf[128:144], p.baseColor[0], p.baseColor[1], p.baseColor[2], p.baseColor[3])
		putFloat32s(mbuf[144:160], float32(camX), float32(camY), float32(camZ), wireFlag)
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
		if wireframe {
			pass.SetIndexBuffer(p.wireIB, gpu.IndexUint32, 0)
			pass.DrawIndexed(p.wireCount, 0, 0)
		} else {
			pass.SetIndexBuffer(p.ib, gpu.IndexUint32, 0)
			pass.DrawIndexed(p.indexCount, 0, 0)
		}
	}

	pass.End()
}

func RenderGLTFThumbnail(filePath string, opts plugin.Render3DThumbnailOptions) (*image.RGBA, error) {
	scene, err := core.ReadGLTFScene(filePath)
	if err != nil {
		return nil, err
	}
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
