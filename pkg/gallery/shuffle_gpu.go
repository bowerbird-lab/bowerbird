package gallery

import (
	"encoding/binary"
	"image/color"
	"math"
	"sort"
	"sync"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
	"github.com/nsgo-dev/nsgo/ui"
)

const shuffleCardWGSL = `
struct FrameUniforms {
	res: vec2<f32>,
	atlasGrid: vec2<f32>,
}

@group(0) @binding(0) var<uniform> frame: FrameUniforms;
@group(0) @binding(1) var atlasTex: texture_2d<f32>;
@group(0) @binding(2) var atlasSamp: sampler;

struct VertexIn {
	@location(0) pos: vec2<f32>,
	@location(1) geom: vec4<f32>,
	@location(2) motion: vec4<f32>,
	@location(3) style: vec4<f32>,
	@location(4) cards: vec4<f32>,
}

struct VertexOut {
	@builtin(position) clipPos: vec4<f32>,
	@location(0) local: vec2<f32>,
	@location(1) halfSize: vec2<f32>,
	@location(2) localVel: vec2<f32>,
	@location(3) style: vec4<f32>,
	@location(4) cards: vec2<f32>,
}

@vertex
fn vs_main(in: VertexIn) -> VertexOut {
	let center = in.geom.xy;
	let halfSize = in.geom.zw;
	let rot = in.motion.z;
	let expand = in.motion.w;
	let ext = halfSize + vec2<f32>(expand, expand);
	let local = in.pos * ext;

	let c = cos(rot);
	let s = sin(rot);
	let rotated = vec2<f32>(local.x * c - local.y * s, local.x * s + local.y * c);
	let screenPos = center + rotated;

	let clip = vec2<f32>(
		screenPos.x / max(frame.res.x, 1.0) * 2.0 - 1.0,
		1.0 - screenPos.y / max(frame.res.y, 1.0) * 2.0,
	);

	var out: VertexOut;
	out.clipPos = vec4<f32>(clip, 0.0, 1.0);
	out.local = local;
	out.halfSize = halfSize;
	out.localVel = in.motion.xy;
	out.style = in.style;
	out.cards = in.cards.xy;
	return out;
}

fn sdRoundBox(p: vec2<f32>, b: vec2<f32>, r: f32) -> f32 {
	let q = abs(p) - b + vec2<f32>(r, r);
	return min(max(q.x, q.y), 0.0) + length(max(q, vec2<f32>(0.0, 0.0))) - r;
}

fn sampleTile(idx: f32, uv: vec2<f32>) -> vec3<f32> {
	let clamped = clamp(uv, vec2<f32>(0.004, 0.004), vec2<f32>(0.996, 0.996));
	let cols = frame.atlasGrid.x;
	let col = idx - floor(idx / cols) * cols;
	let row = floor(idx / cols);
	let atlasUv = (vec2<f32>(col, row) + clamped) / frame.atlasGrid;
	return textureSampleLevel(atlasTex, atlasSamp, atlasUv, 0.0).rgb;
}

fn renderSlot(in: VertexOut) -> vec4<f32> {
	let radius = in.style.x;
	let alpha = in.style.z;
	let reelFrac = in.style.w;
	let cardA = in.cards.x;
	let cardB = in.cards.y;

	let d = sdRoundBox(in.local, in.halfSize, radius);
	let mask = 1.0 - smoothstep(-0.75, 0.75, d);
	if (mask <= 0.001) {
		discard;
	}

	let baseUv = (in.local + in.halfSize) / max(in.halfSize * 2.0, vec2<f32>(1.0, 1.0));
	let blurLen = abs(in.localVel.y) / max(in.halfSize.y * 2.0, 1.0);
	let dir = select(-1.0, 1.0, in.localVel.y >= 0.0);

	if (blurLen < 0.005) {
		let y = baseUv.y + reelFrac;
		let col = select(
			sampleTile(cardB, vec2<f32>(baseUv.x, y - 1.0)),
			sampleTile(cardA, vec2<f32>(baseUv.x, y)),
			y < 1.0,
		);
		return vec4<f32>(col, mask * alpha);
	}

	var acc = vec3<f32>(0.0, 0.0, 0.0);
	var wsum: f32 = 0.0;
	for (var i: i32 = 0; i < 18; i = i + 1) {
		let t = (f32(i) / 17.0) - 0.5;
		let w = 1.0 - 0.55 * abs(t * 2.0);
		let y = baseUv.y + reelFrac + dir * t * blurLen;
		let fy = fract(y);
		let fl = floor(y);
		let pick = fl - floor(fl / 2.0) * 2.0;
		let s = select(
			sampleTile(cardB, vec2<f32>(baseUv.x, fy)),
			sampleTile(cardA, vec2<f32>(baseUv.x, fy)),
			pick < 0.5,
		);
		acc = acc + s * w;
		wsum = wsum + w;
	}
	return vec4<f32>(acc / wsum, mask * alpha);
}

fn renderMovingCard(in: VertexOut) -> vec4<f32> {
	let radius = in.style.x;
	let alpha = in.style.z;
	let cardA = in.cards.x;
	let speed = length(in.localVel);

	if (speed < 0.6) {
		let d = sdRoundBox(in.local, in.halfSize, radius);
		let mask = 1.0 - smoothstep(-0.75, 0.75, d);
		if (mask <= 0.001) {
			discard;
		}
		let uv = (in.local + in.halfSize) / max(in.halfSize * 2.0, vec2<f32>(1.0, 1.0));
		return vec4<f32>(sampleTile(cardA, uv), mask * alpha);
	}

	var accCol = vec3<f32>(0.0, 0.0, 0.0);
	var accA: f32 = 0.0;
	var wsum: f32 = 0.0;
	for (var i: i32 = 0; i < 20; i = i + 1) {
		let t = (f32(i) / 19.0) - 0.5;
		let w = 1.0 - 0.45 * abs(t * 2.0);
		let p = in.local - in.localVel * t;
		let d = sdRoundBox(p, in.halfSize, radius);
		let m = 1.0 - smoothstep(-0.75, 0.75, d);
		if (m > 0.001) {
			let uv = (p + in.halfSize) / max(in.halfSize * 2.0, vec2<f32>(1.0, 1.0));
			accCol = accCol + sampleTile(cardA, uv) * (m * w);
			accA = accA + m * w;
		}
		wsum = wsum + w;
	}
	if (accA <= 0.002) {
		discard;
	}
	let finalCol = accCol / max(accA, 0.0001);
	let finalAlpha = (accA / wsum) * alpha;
	return vec4<f32>(finalCol, finalAlpha);
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	if (in.style.y < 0.5) {
		return renderSlot(in);
	}
	return renderMovingCard(in);
}
`

const (
	shuffleAccelSec   = 0.28
	shuffleBrakeSec   = 0.56
	shuffleStaggerSec = 0.048
	shuffleSpeedMul   = 1.20
	shuffleBlurMul    = 1.00
	shuffleBounce     = 0.25
	shuffleCardRadius = 8.0
	shuffleInstStride = 16 * 4
)

var (
	shuffleShaderOnce sync.Once
	shuffleShaderMod  *gpu.ShaderModule
)

func getShuffleShaderModule() *gpu.ShaderModule {
	shuffleShaderOnce.Do(func() {
		shuffleShaderMod = gpu.MustCompileWGSL(shuffleCardWGSL)
	})
	return shuffleShaderMod
}

type shuffleTargetSlot struct {
	id      string
	imgPath string
	tileID  int
	x, y    float64
	w, h    float64
	cx, cy  float64
	row     int
	col     int
}

type shuffleTargetRow struct {
	y, h  float64
	slots []shuffleTargetSlot
}

type slotSimState struct {
	row, col       int
	x, y, w, h     float64
	cx, cy         float64
	targetX        float64
	targetY        float64
	targetW        float64
	targetH        float64
	hasTarget      bool
	fadeIn         bool
	tileID         int
	targetTileID   int
	pos            float64
	vel            float64
	dir            float64
	speedMul       float64
	reelSeq        []int
	brakeDelay     float64
	braking        bool
	brakeT         float64
	brakeStartPos  float64
	brakeTargetPos float64
	alpha          float64
	settled        bool
}

type rowSimState struct {
	r                 int
	y, h              float64
	targetY, targetH  float64
	dir               float64
	speedMul          float64
	offset            float64
	vel               float64
	brakeDelay        float64
	braking           bool
	brakeT            float64
	brakeStartOffset  float64
	brakeTargetOffset float64
	origSlots         []shuffleTargetSlot
	targetSlots       []shuffleTargetSlot
	hasTarget         bool
	alpha             float64
	settled           bool
}

type vortexSimState struct {
	tileID         int
	displayTileID  int
	hasTarget      bool
	fadeIn         bool
	x, y, w, h     float64
	rot, scale, z  float64
	vx, vy         float64
	alpha          float64
	startX, startY float64
	startW, startH float64
	targetX        float64
	targetY        float64
	targetW        float64
	targetH        float64
	orbitAngle     float64
	orbitRadius    float64
	orbitSpeed     float64
	orbitEcc       float64
	targetRot      float64
	targetScale    float64
	liftDelay      float64
	brakeDelay     float64
	braking        bool
	brakeT         float64
	brakeFromX     float64
	brakeFromY     float64
	brakeFromW     float64
	brakeFromH     float64
	brakeFromRot   float64
	brakeFromScale float64
	settled        bool
}

type cardInstance struct {
	cx, cy     float32
	halfW      float32
	halfH      float32
	localVx    float32
	localVy    float32
	rot        float32
	expand     float32
	radius     float32
	modeFlag   float32
	alpha      float32
	reelFrac   float32
	cardA      float32
	cardB      float32
}

type conveyorRowBatch struct {
	y, h  float64
	cards []cardInstance
}

type shuffleSim struct {
	snap       *shuffleSnapshot
	atlas      *shuffleAtlas
	mode       ShuffleMode
	vpW, vpH   float64
	padX, gap  float64
	usableW    float64
	duration   float64
	brakeStart float64
	midpointAt float64
	elapsed    float64
	braking    bool
	midFired   bool
	finished   bool
	poolCount  int

	slots  []slotSimState
	rows   []rowSimState
	vortex []vortexSimState
}

func newShuffleSim(snap *shuffleSnapshot, atlas *shuffleAtlas) *shuffleSim {
	sim := &shuffleSim{
		snap:     snap,
		atlas:    atlas,
		mode:     snap.mode,
		vpW:      max(snap.viewportW, 300),
		vpH:      max(snap.viewportH, 260),
		padX:     snap.padX,
		gap:      max(snap.gap, 8),
		duration: snap.duration.Seconds(),
	}
	sim.usableW = max(240, sim.vpW-sim.padX*2)

	paths := make([]string, 0, len(snap.cards))
	for _, c := range snap.cards {
		if c.imgPath != "" {
			paths = append(paths, c.imgPath)
		}
	}
	atlas.register(paths)
	sim.poolCount = max(len(snap.cards), 1)
	if sim.poolCount > shuffleAtlasMax {
		sim.poolCount = shuffleAtlasMax
	}

	var maxStagger float64
	switch sim.mode {
	case ShuffleModeSlots:
		sim.slots = make([]slotSimState, 0, len(snap.cards))
		for ri, r := range snap.rows {
			for ci, c := range r.cards {
				idx := len(sim.slots)
				tileID := atlas.slotOf(c.imgPath, idx)
				dir := 1.0
				if ci%2 == 1 {
					dir = -1.0
				}
				seq := make([]int, 40)
				seq[0] = tileID
				for k := 1; k < len(seq); k++ {
					seq[k] = (tileID + k*7 + idx*3) % sim.poolCount
				}
				x := float64(c.x)
				y := float64(c.y)
				w := float64(c.w)
				h := float64(c.h)
				delay := float64(ri)*shuffleStaggerSec*0.85 + float64(ci)*shuffleStaggerSec*0.25
				if delay > maxStagger {
					maxStagger = delay
				}
				sim.slots = append(sim.slots, slotSimState{
					row:          ri,
					col:          ci,
					x:            x,
					y:            y,
					w:            w,
					h:            h,
					cx:           x + w*0.5,
					cy:           y + h*0.5,
					targetX:      x,
					targetY:      y,
					targetW:      w,
					targetH:      h,
					hasTarget:    true,
					tileID:       tileID,
					targetTileID: tileID,
					dir:          dir,
					speedMul:     0.85 + float64((idx*37)%100)/250.0,
					reelSeq:      seq,
					brakeDelay:   delay,
					alpha:        1,
				})
			}
		}

	case ShuffleModeConveyor:
		sim.rows = make([]rowSimState, 0, len(snap.rows))
		for ri, r := range snap.rows {
			dir := 1.0
			if ri%2 == 1 {
				dir = -1.0
			}
			orig := make([]shuffleTargetSlot, 0, len(r.cards))
			for ci, c := range r.cards {
				tileID := atlas.slotOf(c.imgPath, ri*8+ci)
				x := float64(c.x)
				y := float64(c.y)
				w := float64(c.w)
				h := float64(c.h)
				orig = append(orig, shuffleTargetSlot{
					id:      c.id,
					imgPath: c.imgPath,
					tileID:  tileID,
					x:       x,
					y:       y,
					w:       w,
					h:       h,
					cx:      x + w*0.5,
					cy:      y + h*0.5,
					row:     ri,
					col:     ci,
				})
			}
			delay := float64(ri) * shuffleStaggerSec
			if delay > maxStagger {
				maxStagger = delay
			}
			sim.rows = append(sim.rows, rowSimState{
				r:           ri,
				y:           float64(r.y),
				h:           float64(r.h),
				targetY:     float64(r.y),
				targetH:     float64(r.h),
				dir:         dir,
				speedMul:    0.92 + float64((ri*29)%100)/400.0,
				brakeDelay:  delay,
				origSlots:   orig,
				targetSlots: orig,
				hasTarget:   true,
				alpha:       1,
			})
		}

	default:
		sim.vortex = make([]vortexSimState, 0, len(snap.cards))
		centerX := sim.vpW * 0.5
		centerY := sim.vpH * 0.5
		for i, c := range snap.cards {
			seed := snap.reqID*4099 + uint64(i)*7919
			tileID := atlas.slotOf(c.imgPath, i)
			cx := float64(c.x) + float64(c.w)*0.5
			cy := float64(c.y) + float64(c.h)*0.5
			w := float64(c.w)
			h := float64(c.h)
			orbitSign := 1.0
			if detHash(seed+1) < 0.5 {
				orbitSign = -1.0
			}
			rowApprox := math.Floor((cy / max(1.0, sim.vpH)) * 6.0)
			delay := rowApprox*shuffleStaggerSec*0.7 + detHash(seed+11)*shuffleStaggerSec*0.6
			if delay > maxStagger {
				maxStagger = delay
			}
			sim.vortex = append(sim.vortex, vortexSimState{
				tileID:        tileID,
				displayTileID: tileID,
				hasTarget:     true,
				x:             cx,
				y:             cy,
				w:             w,
				h:             h,
				scale:         1,
				z:             1,
				alpha:         1,
				startX:        cx,
				startY:        cy,
				startW:        w,
				startH:        h,
				targetX:       cx,
				targetY:       cy,
				targetW:       w,
				targetH:       h,
				orbitAngle:    math.Atan2(cy-centerY, cx-centerX) + (detHash(seed+2)-0.5)*0.6,
				orbitRadius:   0.10 + detHash(seed+3)*0.34,
				orbitSpeed:    orbitSign * (2.8 + detHash(seed+4)*2.6),
				orbitEcc:      0.58 + detHash(seed+5)*0.42,
				targetRot:     (detHash(seed+6) - 0.5) * 2.2,
				targetScale:   0.58 + detHash(seed+7)*0.78,
				liftDelay:     float64(c.rowIdx)*0.012 + detHash(seed+8)*0.035,
				brakeDelay:    delay,
			})
		}
	}

	sim.brakeStart = max(shuffleAccelSec+0.35, sim.duration-(shuffleBrakeSec+maxStagger))
	sim.midpointAt = 0.04
	return sim
}

func (s *shuffleSim) applyTargets(targets []shuffleTargetSlot) {
	if len(targets) == 0 {
		return
	}
	paths := make([]string, 0, len(targets))
	for _, t := range targets {
		if t.imgPath != "" {
			paths = append(paths, t.imgPath)
		}
	}
	s.atlas.register(paths)
	for i := range targets {
		targets[i].tileID = s.atlas.slotOf(targets[i].imgPath, i)
	}
	if n := len(targets); n > s.poolCount && n <= shuffleAtlasMax {
		s.poolCount = n
	}

	switch s.mode {
	case ShuffleModeSlots:
		tRows := groupTargetRows(targets)
		origByRow := make(map[int][]int)
		maxRow := len(tRows) - 1
		for i := range s.slots {
			r := s.slots[i].row
			origByRow[r] = append(origByRow[r], i)
			if r > maxRow {
				maxRow = r
			}
		}
		for ri := 0; ri <= maxRow; ri++ {
			origIdxs := origByRow[ri]
			var tSlots []shuffleTargetSlot
			var rowY, rowH float64
			if ri < len(tRows) {
				tSlots = tRows[ri].slots
				rowY = tRows[ri].y
				rowH = tRows[ri].h
			}
			for ci, slotIdx := range origIdxs {
				st := &s.slots[slotIdx]
				if ci < len(tSlots) {
					t := tSlots[ci]
					st.hasTarget = true
					st.targetTileID = t.tileID
					st.targetX = t.x
					st.targetY = t.y
					st.targetW = t.w
					st.targetH = t.h
				} else {
					st.hasTarget = false
					st.targetW = 0
					st.targetH = st.h
					if ri < len(tRows) {
						st.targetY = rowY
						st.targetH = rowH
					} else {
						st.targetY = st.y
					}
				}
			}
			for ci := len(origIdxs); ci < len(tSlots); ci++ {
				t := tSlots[ci]
				idx := len(s.slots)
				dir := 1.0
				if ci%2 == 1 {
					dir = -1.0
				}
				seq := make([]int, 40)
				seq[0] = t.tileID
				for k := 1; k < len(seq); k++ {
					seq[k] = (t.tileID + k*7 + idx*3) % s.poolCount
				}
				s.slots = append(s.slots, slotSimState{
					row:          ri,
					col:          ci,
					x:            t.x,
					y:            rowY,
					w:            0,
					h:            rowH,
					cx:           t.cx,
					cy:           rowY + rowH*0.5,
					targetX:      t.x,
					targetY:      t.y,
					targetW:      t.w,
					targetH:      t.h,
					hasTarget:    true,
					fadeIn:       true,
					tileID:       t.tileID,
					targetTileID: t.tileID,
					vel:          18.0 * shuffleSpeedMul * (0.85 + float64((idx*37)%100)/250.0),
					dir:          dir,
					speedMul:     0.85 + float64((idx*37)%100)/250.0,
					reelSeq:      seq,
					brakeDelay:   float64(ri)*shuffleStaggerSec*0.85 + float64(ci)*shuffleStaggerSec*0.25,
					alpha:        0,
				})
			}
		}

	case ShuffleModeConveyor:
		tRows := groupTargetRows(targets)
		for ri := range s.rows {
			if ri < len(tRows) {
				s.rows[ri].hasTarget = true
				s.rows[ri].targetSlots = tRows[ri].slots
				s.rows[ri].targetY = tRows[ri].y
				s.rows[ri].targetH = tRows[ri].h
			} else {
				s.rows[ri].hasTarget = false
			}
		}

	default:
		for i := range s.vortex {
			if i < len(targets) {
				t := targets[i]
				s.vortex[i].hasTarget = true
				s.vortex[i].tileID = t.tileID
				s.vortex[i].targetX = t.cx
				s.vortex[i].targetY = t.cy
				s.vortex[i].targetW = t.w
				s.vortex[i].targetH = t.h
				seed := s.snap.reqID*4099 + uint64(i)*7919
				rowApprox := math.Floor((t.cy / max(1.0, s.vpH)) * 6.0)
				s.vortex[i].brakeDelay = rowApprox*shuffleStaggerSec*0.7 + detHash(seed+11)*shuffleStaggerSec*0.6
			} else {
				s.vortex[i].hasTarget = false
			}
		}
		centerX := s.vpW * 0.5
		centerY := s.vpH * 0.5
		for i := len(s.vortex); i < len(targets); i++ {
			t := targets[i]
			seed := s.snap.reqID*4099 + uint64(i)*7919
			orbitSign := 1.0
			if detHash(seed+1) < 0.5 {
				orbitSign = -1.0
			}
			rowApprox := math.Floor((t.cy / max(1.0, s.vpH)) * 6.0)
			s.vortex = append(s.vortex, vortexSimState{
				tileID:        t.tileID,
				displayTileID: t.tileID,
				hasTarget:     true,
				fadeIn:        true,
				x:             centerX,
				y:             centerY,
				w:             t.w,
				h:             t.h,
				scale:         0.6,
				z:             0.6,
				alpha:         0,
				startX:        centerX,
				startY:        centerY,
				startW:        t.w,
				startH:        t.h,
				targetX:       t.cx,
				targetY:       t.cy,
				targetW:       t.w,
				targetH:       t.h,
				orbitAngle:    detHash(seed+2) * math.Pi * 2,
				orbitRadius:   0.10 + detHash(seed+3)*0.34,
				orbitSpeed:    orbitSign * (2.8 + detHash(seed+4)*2.6),
				orbitEcc:      0.58 + detHash(seed+5)*0.42,
				targetRot:     (detHash(seed+6) - 0.5) * 2.2,
				targetScale:   0.58 + detHash(seed+7)*0.78,
				brakeDelay:    rowApprox*shuffleStaggerSec*0.7 + detHash(seed+11)*shuffleStaggerSec*0.6,
			})
		}
	}
}

func groupTargetRows(targets []shuffleTargetSlot) []shuffleTargetRow {
	if len(targets) == 0 {
		return nil
	}
	sorted := make([]shuffleTargetSlot, len(targets))
	copy(sorted, targets)
	sort.SliceStable(sorted, func(i, j int) bool {
		if math.Abs(sorted[i].y-sorted[j].y) > 8 {
			return sorted[i].y < sorted[j].y
		}
		return sorted[i].x < sorted[j].x
	})
	var rows []shuffleTargetRow
	curY := sorted[0].y
	curIdx := 0
	for i := range sorted {
		if i > 0 && math.Abs(sorted[i].y-curY) > 10 {
			curIdx++
			curY = sorted[i].y
		}
		for len(rows) <= curIdx {
			rows = append(rows, shuffleTargetRow{y: sorted[i].y, h: sorted[i].h})
		}
		if sorted[i].h > rows[curIdx].h {
			rows[curIdx].h = sorted[i].h
		}
		rows[curIdx].slots = append(rows[curIdx].slots, sorted[i])
	}
	return rows
}

func (s *shuffleSim) step(dt float64, onMidpoint func() []shuffleTargetSlot) (flat []cardInstance, conveyor []conveyorRowBatch, done bool) {
	if dt <= 0 {
		dt = 1.0 / 60.0
	}
	if dt > 0.05 {
		dt = 0.05
	}
	s.elapsed += dt

	if !s.midFired && s.elapsed >= s.midpointAt {
		s.midFired = true
		if onMidpoint != nil {
			if targets := onMidpoint(); len(targets) > 0 {
				s.applyTargets(targets)
			}
		}
	}
	if !s.braking && s.elapsed >= s.brakeStart {
		s.braking = true
	}

	var allSettled bool
	switch s.mode {
	case ShuffleModeSlots:
		flat, allSettled = s.stepSlots(dt)
	case ShuffleModeConveyor:
		conveyor, allSettled = s.stepConveyor(dt)
	default:
		flat, allSettled = s.stepVortex(dt)
	}

	if s.braking && allSettled {
		s.finished = true
		return flat, conveyor, true
	}
	return flat, conveyor, false
}

func (s *shuffleSim) stepSlots(dt float64) ([]cardInstance, bool) {
	maxReelVel := 18.0 * shuffleSpeedMul
	accelRate := maxReelVel / max(0.08, shuffleAccelSec)
	allSettled := true

	maxRow := -1
	for i := range s.slots {
		if s.slots[i].row > maxRow {
			maxRow = s.slots[i].row
		}
	}
	byRow := make([][]int, maxRow+1)
	for i := range s.slots {
		st := &s.slots[i]
		if st.row >= 0 && st.row < len(byRow) {
			byRow[st.row] = append(byRow[st.row], i)
		}
		targetCruise := maxReelVel * st.speedMul
		rowMorphEnd := s.brakeStart + float64(st.row)*shuffleStaggerSec*0.85 + shuffleBrakeSec
		mp := clamp01((s.elapsed - s.midpointAt) / max(0.25, rowMorphEnd-s.midpointAt))

		if !s.braking {
			st.vel = min(targetCruise, st.vel+accelRate*dt)
			st.pos += st.vel * dt
			allSettled = false
			if !st.hasTarget {
				st.alpha = max(0, 1.0-easeOutCubic(clamp01(mp*1.25)))
			} else if st.fadeIn {
				st.alpha = easeOutCubic(clamp01(mp * 1.4))
			}
		} else if !st.settled {
			allSettled = false
			if !st.braking {
				st.brakeDelay -= dt
				st.vel = min(targetCruise, st.vel+accelRate*dt)
				st.pos += st.vel * dt
				if !st.hasTarget {
					st.alpha = max(0, 1.0-easeOutCubic(clamp01(mp*1.25)))
				} else if st.fadeIn {
					st.alpha = easeOutCubic(clamp01(mp * 1.4))
				}
				if st.brakeDelay <= 0 {
					st.braking = true
					st.brakeT = 0
					st.brakeStartPos = st.pos
					extraSteps := max(2.0, math.Round(st.vel*shuffleBrakeSec*0.42))
					st.brakeTargetPos = math.Ceil(st.pos) + extraSteps
					targetIdx := int(math.Round(st.brakeTargetPos))
					for len(st.reelSeq) <= targetIdx+2 {
						st.reelSeq = append(st.reelSeq, (len(st.reelSeq)*13+i*5)%s.poolCount)
					}
					st.reelSeq[targetIdx] = st.targetTileID
				}
			} else {
				st.brakeT += dt / max(0.15, shuffleBrakeSec)
				prevPos := st.pos
				if st.brakeT >= 1 {
					st.pos = st.brakeTargetPos
					st.vel = 0
					st.settled = true
					if !st.hasTarget {
						st.alpha = 0
					} else {
						st.alpha = 1
					}
				} else {
					e := easeOutBackCustom(st.brakeT, shuffleBounce*0.45)
					st.pos = st.brakeStartPos + (st.brakeTargetPos-st.brakeStartPos)*e
					st.vel = math.Abs(st.pos-prevPos) / max(0.001, dt)
					if !st.hasTarget {
						st.alpha = max(0, 1.0-easeOutCubic(clamp01(mp*1.25)))
					} else if st.fadeIn {
						st.alpha = easeOutCubic(clamp01(mp * 1.4))
					}
				}
			}
		}
	}

	out := make([]cardInstance, 0, len(s.slots))
	for ri, idxs := range byRow {
		if len(idxs) == 0 {
			continue
		}
		rowMorphEnd := s.brakeStart + float64(ri)*shuffleStaggerSec*0.85 + shuffleBrakeSec
		mp := clamp01((s.elapsed - s.midpointAt) / max(0.25, rowMorphEnd-s.midpointAt))
		e := mp * mp * (3.0 - 2.0*mp)

		curX := s.padX
		for _, idx := range idxs {
			st := &s.slots[idx]
			var x, y, w, h float64
			if !s.midFired {
				x, y, w, h = st.x, st.y, st.w, st.h
			} else if mp >= 1.0 {
				if !st.hasTarget {
					continue
				}
				x, y, w, h = st.targetX, st.targetY, st.targetW, st.targetH
			} else {
				w = st.w + (st.targetW-st.w)*e
				h = st.h + (st.targetH-st.h)*e
				y = st.y + (st.targetY-st.y)*e
				x = curX
				if w > 0.5 {
					effGap := s.gap * min(1.0, w/16.0)
					curX += w + effGap
				}
			}
			if st.alpha <= 0.002 || w < 2.0 || h < 2.0 {
				continue
			}

			idxFloor := max(0, int(math.Floor(st.pos)))
			frac := st.pos - float64(idxFloor)
			cardA := st.reelSeq[idxFloor%len(st.reelSeq)]
			cardB := st.reelSeq[(idxFloor+1)%len(st.reelSeq)]
			blurPx := st.vel * h * 0.055 * shuffleBlurMul * st.dir
			reelFrac := frac
			if st.dir < 0 {
				reelFrac = 1.0 - frac
			}
			out = append(out, cardInstance{
				cx:       float32(x + w*0.5),
				cy:       float32(y + h*0.5),
				halfW:    float32(w * 0.5),
				halfH:    float32(h * 0.5),
				localVy:  float32(blurPx),
				radius:   float32(min(shuffleCardRadius, min(w*0.22, h*0.22))),
				modeFlag: 0,
				alpha:    float32(st.alpha),
				reelFrac: float32(reelFrac),
				cardA:    float32(cardA),
				cardB:    float32(cardB),
			})
		}
	}
	return out, allSettled
}

func (s *shuffleSim) stepConveyor(dt float64) ([]conveyorRowBatch, bool) {
	maxRowVel := s.vpW * 2.55 * shuffleSpeedMul
	accelRate := maxRowVel / max(0.08, shuffleAccelSec)
	rowSpan := s.usableW + s.gap
	allSettled := true
	batches := make([]conveyorRowBatch, 0, len(s.rows))

	for ri := range s.rows {
		rs := &s.rows[ri]
		targetCruise := maxRowVel * rs.speedMul

		if !s.braking {
			rs.vel = min(targetCruise, rs.vel+accelRate*dt)
			rs.offset += rs.vel * dt
			allSettled = false
		} else if !rs.settled {
			allSettled = false
			if !rs.braking {
				rs.brakeDelay -= dt
				rs.vel = min(targetCruise, rs.vel+accelRate*dt)
				rs.offset += rs.vel * dt
				if rs.brakeDelay <= 0 {
					rs.braking = true
					rs.brakeT = 0
					rs.brakeStartOffset = rs.offset
					desiredDist := max(rowSpan*0.55, rs.vel*shuffleBrakeSec*0.42)
					k := math.Ceil((rs.offset + desiredDist) / rowSpan)
					rs.brakeTargetOffset = k * rowSpan
				}
			} else {
				rs.brakeT += dt / max(0.15, shuffleBrakeSec)
				prevOff := rs.offset
				if rs.brakeT >= 1 {
					rs.offset = rs.brakeTargetOffset
					rs.vel = 0
					rs.settled = true
					if !rs.hasTarget {
						rs.alpha = 0
					}
				} else {
					e := easeOutBackCustom(rs.brakeT, shuffleBounce*0.38)
					rs.offset = rs.brakeStartOffset + (rs.brakeTargetOffset-rs.brakeStartOffset)*e
					rs.vel = math.Abs(rs.offset-prevOff) / max(0.001, dt)
					if !rs.hasTarget {
						rs.alpha = max(0, 1.0-easeOutCubic(rs.brakeT))
					}
				}
			}
		}

		if rs.alpha <= 0.002 {
			continue
		}

		blurPx := rs.vel * 0.036 * shuffleBlurMul * rs.dir
		expand := min(180.0, math.Abs(blurPx)*0.55+2.0)

		useTarget := (rs.braking || rs.settled) && rs.hasTarget && len(rs.targetSlots) > 0
		slots := rs.origSlots
		if useTarget {
			slots = rs.targetSlots
		}
		remaining := 0.0
		if rs.braking {
			remaining = rs.brakeTargetOffset - rs.offset
		}

		rowY := rs.y
		rowH := rs.h
		if useTarget {
			e := easeOutCubic(min(1, rs.brakeT))
			if rs.settled {
				e = 1
			}
			rowY = rs.y + (rs.targetY-rs.y)*e
			rowH = rs.h + (rs.targetH-rs.h)*e
		}

		batch := conveyorRowBatch{
			y:     rowY,
			h:     rowH,
			cards: make([]cardInstance, 0, len(slots)*2),
		}
		for _, sl := range slots {
			var cx float64
			if useTarget {
				shift := -rs.dir * remaining
				rel := math.Mod(sl.cx-s.padX+shift, rowSpan)
				if rel < 0 {
					rel += rowSpan
				}
				cx = s.padX + rel
			} else {
				shift := rs.dir * rs.offset
				rel := math.Mod(sl.cx-s.padX+shift, rowSpan)
				if rel < 0 {
					rel += rowSpan
				}
				cx = s.padX + rel
			}

			copies := []float64{cx}
			if cx-sl.w*0.5-expand < s.padX {
				copies = append(copies, cx+rowSpan)
			}
			if cx+sl.w*0.5+expand > s.padX+s.usableW {
				copies = append(copies, cx-rowSpan)
			}
			for _, px := range copies {
				batch.cards = append(batch.cards, cardInstance{
					cx:       float32(px),
					cy:       float32(rowY + rowH*0.5),
					halfW:    float32(sl.w * 0.5),
					halfH:    float32(rowH * 0.5),
					localVx:  float32(blurPx),
					expand:   float32(expand),
					radius:   float32(min(shuffleCardRadius, min(sl.w*0.22, rowH*0.22))),
					modeFlag: 1,
					alpha:    float32(rs.alpha),
					cardA:    float32(sl.tileID),
					cardB:    float32(sl.tileID),
				})
			}
		}
		batches = append(batches, batch)
	}
	return batches, allSettled
}

func (s *shuffleSim) stepVortex(dt float64) ([]cardInstance, bool) {
	centerX := s.vpW * 0.5
	centerY := s.vpH * 0.5
	baseR := min(s.vpW, s.vpH)
	allSettled := true

	for i := range s.vortex {
		vs := &s.vortex[i]
		prevX, prevY := vs.x, vs.y

		if !s.braking {
			allSettled = false
			tLift := clamp01((s.elapsed - vs.liftDelay) / max(0.08, shuffleAccelSec))
			blend := easeOutCubic(tLift)
			vs.orbitAngle += vs.orbitSpeed * shuffleSpeedMul * dt * (0.35 + 0.65*blend)
			rx := baseR * vs.orbitRadius * 1.15
			ry := baseR * vs.orbitRadius * vs.orbitEcc
			ox := centerX + math.Cos(vs.orbitAngle)*rx
			oy := centerY + math.Sin(vs.orbitAngle)*ry
			depthPulse := math.Sin(vs.orbitAngle*1.3+float64(i)) * 0.22

			vs.x = vs.startX + (ox-vs.startX)*blend
			vs.y = vs.startY + (oy-vs.startY)*blend
			vs.w = vs.startW + (vs.targetW-vs.startW)*blend
			vs.h = vs.startH + (vs.targetH-vs.startH)*blend
			vs.rot = (vs.targetRot + math.Sin(vs.orbitAngle)*0.55) * blend
			vs.scale = 1.0 + (vs.targetScale+depthPulse-1.0)*blend
			vs.z = vs.scale
			if blend > 0.55 && vs.hasTarget {
				vs.displayTileID = vs.tileID
			}
		} else if !vs.settled {
			allSettled = false
			if !vs.braking {
				vs.brakeDelay -= dt
				vs.orbitAngle += vs.orbitSpeed * shuffleSpeedMul * dt
				rx := baseR * vs.orbitRadius * 1.15
				ry := baseR * vs.orbitRadius * vs.orbitEcc
				vs.x = centerX + math.Cos(vs.orbitAngle)*rx
				vs.y = centerY + math.Sin(vs.orbitAngle)*ry
				depthPulse := math.Sin(vs.orbitAngle*1.3+float64(i)) * 0.22
				vs.rot = vs.targetRot + math.Sin(vs.orbitAngle)*0.55
				vs.scale = vs.targetScale + depthPulse
				vs.z = vs.scale
				if vs.hasTarget {
					vs.displayTileID = vs.tileID
				}
				if vs.brakeDelay <= 0 {
					vs.braking = true
					vs.brakeT = 0
					vs.brakeFromX = vs.x
					vs.brakeFromY = vs.y
					vs.brakeFromW = vs.w
					vs.brakeFromH = vs.h
					vs.brakeFromRot = vs.rot
					vs.brakeFromScale = vs.scale
				}
			} else {
				vs.brakeT += dt / max(0.15, shuffleBrakeSec)
				if vs.brakeT >= 1 {
					if vs.hasTarget {
						vs.x = vs.targetX
						vs.y = vs.targetY
						vs.w = vs.targetW
						vs.h = vs.targetH
						vs.rot = 0
						vs.scale = 1
						vs.z = 1
						vs.alpha = 1
					} else {
						vs.alpha = 0
					}
					vs.settled = true
				} else if vs.hasTarget {
					e := easeOutBackCustom(vs.brakeT, shuffleBounce*0.55)
					sign := 1.0
					if i%2 == 1 {
						sign = -1.0
					}
					arc := math.Sin(vs.brakeT*math.Pi) * 28.0 * sign
					vs.x = vs.brakeFromX + (vs.targetX-vs.brakeFromX)*e + arc*(1.0-vs.brakeT)
					vs.y = vs.brakeFromY + (vs.targetY-vs.brakeFromY)*e
					vs.w = vs.brakeFromW + (vs.targetW-vs.brakeFromW)*e
					vs.h = vs.brakeFromH + (vs.targetH-vs.brakeFromH)*e
					vs.rot = vs.brakeFromRot * (1.0 - e)
					vs.scale = vs.brakeFromScale + (1.0-vs.brakeFromScale)*e
					vs.z = vs.scale
					if vs.fadeIn {
						vs.alpha = easeOutCubic(vs.brakeT)
					}
				} else {
					e := easeOutCubic(vs.brakeT)
					vs.scale = vs.brakeFromScale * (1.0 - 0.65*e)
					vs.alpha = max(0, 1.0-e)
					vs.z = vs.scale * 0.5
				}
			}
		}

		invDt := 1.0 / max(0.004, dt)
		rawVx := (vs.x - prevX) * invDt
		rawVy := (vs.y - prevY) * invDt
		vs.vx = vs.vx*0.35 + rawVx*0.65
		vs.vy = vs.vy*0.35 + rawVy*0.65
		if vs.settled {
			vs.vx = 0
			vs.vy = 0
		}
	}

	order := make([]int, len(s.vortex))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(i, j int) bool {
		return s.vortex[order[i]].z < s.vortex[order[j]].z
	})

	out := make([]cardInstance, 0, len(order))
	for _, idx := range order {
		vs := &s.vortex[idx]
		if vs.alpha <= 0.002 {
			continue
		}
		c := math.Cos(-vs.rot)
		sn := math.Sin(-vs.rot)
		blurScale := 0.042 * shuffleBlurMul
		lvx := (vs.vx*c - vs.vy*sn) * blurScale
		lvy := (vs.vx*sn + vs.vy*c) * blurScale
		blurMag := math.Hypot(lvx, lvy)
		expand := min(120.0, blurMag*0.58+2.0)
		w := vs.w * vs.scale
		h := vs.h * vs.scale
		out = append(out, cardInstance{
			cx:       float32(vs.x),
			cy:       float32(vs.y),
			halfW:    float32(w * 0.5),
			halfH:    float32(h * 0.5),
			localVx:  float32(lvx),
			localVy:  float32(lvy),
			rot:      float32(vs.rot),
			expand:   float32(expand),
			radius:   float32(min(shuffleCardRadius, min(w*0.22, h*0.22))),
			modeFlag: 2,
			alpha:    float32(vs.alpha),
			cardA:    float32(vs.displayTileID),
			cardB:    float32(vs.tileID),
		})
	}
	return out, allSettled
}

func easeOutCubic(t float64) float64 {
	inv := 1.0 - clamp01(t)
	return 1.0 - inv*inv*inv
}

func easeOutBackCustom(t, bounce float64) float64 {
	t = clamp01(t)
	if bounce <= 0.001 {
		return easeOutCubic(t)
	}
	c1 := bounce * 2.2
	c3 := c1 + 1.0
	u := t - 1.0
	return 1.0 + c3*u*u*u + c1*u*u
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func colorToRGBA(c nsgocore.Color) color.RGBA {
	u := uint32(c)
	return color.RGBA{
		R: uint8(u >> 24),
		G: uint8(u >> 16),
		B: uint8(u >> 8),
		A: uint8(u),
	}
}

func packShuffleInstances(cards []cardInstance) []byte {
	buf := make([]byte, len(cards)*shuffleInstStride)
	for i, c := range cards {
		off := i * shuffleInstStride
		vals := [16]float32{
			c.cx, c.cy, c.halfW, c.halfH,
			c.localVx, c.localVy, c.rot, c.expand,
			c.radius, c.modeFlag, c.alpha, c.reelFrac,
			c.cardA, c.cardB, 0, 0,
		}
		for j, v := range vals {
			binary.LittleEndian.PutUint32(buf[off+j*4:], math.Float32bits(v))
		}
	}
	return buf
}

func packFloat32Slice(vals ...float32) []byte {
	buf := make([]byte, len(vals)*4)
	for i, v := range vals {
		binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(v))
	}
	return buf
}

func renderShuffleGPUOverlay(
	cx *nsgocore.Scope,
	snap *shuffleSnapshot,
	onMidpoint func() []shuffleTargetSlot,
	onFinish func(),
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	bgColor := colors.Background()
	atlas := newShuffleAtlas(colorToRGBA(colors.Surface()))
	sim := newShuffleSim(snap, atlas)

	var (
		quadVB     *gpu.Buffer
		uniformBuf *gpu.Buffer
		instRing   *gpu.RingBuffer
		atlasTex   *gpu.Texture
		bindGroup  *gpu.BindGroup
		pipeline   *gpu.Pipeline
		uploadedV  uint64
		ready      bool
		finishSent bool
	)

	quadData := packFloat32Slice(
		-1, -1,
		1, -1,
		1, 1,
		-1, -1,
		1, 1,
		-1, 1,
	)

	return gpu.View(cx, gpu.ViewProps{
		TestID: "gallery-shuffle-overlay",
		Style: nsgocore.Style{
			Width:  nsgocore.Pct(100),
			Height: nsgocore.Pct(100),
		},
		OnReady: func(dev *gpu.Device) {
			var err error
			quadVB, err = dev.CreateBuffer(cx, gpu.BufferDesc{
				Label: "shuffle-quad",
				Usage: gpu.UsageVertex,
				Data:  quadData,
			})
			if err != nil {
				return
			}
			uniformBuf, err = dev.CreateBuffer(cx, gpu.BufferDesc{
				Label: "shuffle-uniforms",
				Usage: gpu.UsageUniform | gpu.UsageCopyDst,
				Data: packFloat32Slice(
					float32(sim.vpW), float32(sim.vpH),
					float32(shuffleAtlasCols), float32(shuffleAtlasRows),
				),
			})
			if err != nil {
				return
			}
			instRing, err = dev.CreateRingBuffer(cx, gpu.RingBufferDesc{
				Label:    "shuffle-instances",
				SlotSize: 512 * shuffleInstStride,
				Usage:    gpu.UsageVertex,
			})
			if err != nil {
				return
			}
			atlasTex, err = dev.CreateTexture(cx, gpu.TextureDesc{
				Label:  "shuffle-atlas",
				Width:  shuffleAtlasCols * shuffleTileSize,
				Height: shuffleAtlasRows * shuffleTileSize,
				Format: gpu.FormatRGBA8Unorm,
				Usage:  gpu.TextureSampled | gpu.TextureCopyDst,
			})
			if err != nil {
				return
			}
			rgba, ver := atlas.snapshotRGBA()
			dev.WriteTextureRGBA(atlasTex, 0, 0, rgba)
			uploadedV = ver

			sampler, err := dev.CreateSampler(cx, gpu.SamplerDesc{
				Label:     "shuffle-sampler",
				MinFilter: gpu.FilterLinear,
				MagFilter: gpu.FilterLinear,
				AddressU:  gpu.AddressClampToEdge,
				AddressV:  gpu.AddressClampToEdge,
			})
			if err != nil {
				return
			}
			bgl, err := dev.CreateBindGroupLayout(cx, []gpu.BindGroupLayoutEntry{
				{Binding: 0, Visibility: gpu.StageVertex | gpu.StageFragment, Type: gpu.BindingUniform},
				{Binding: 1, Visibility: gpu.StageFragment, Type: gpu.BindingTexture},
				{Binding: 2, Visibility: gpu.StageFragment, Type: gpu.BindingSampler},
			})
			if err != nil {
				return
			}
			bindGroup, err = dev.CreateBindGroup(cx, bgl, []gpu.BindGroupEntry{
				{Binding: 0, Buffer: uniformBuf},
				{Binding: 1, Texture: atlasTex},
				{Binding: 2, Sampler: sampler},
			})
			if err != nil {
				return
			}
			mod := getShuffleShaderModule()
			pipeline, err = dev.CreatePipeline(cx, gpu.PipelineDesc{
				Label:    "shuffle-cards",
				Vertex:   gpu.ShaderStage{Module: mod, EntryPoint: "vs_main"},
				Fragment: gpu.ShaderStage{Module: mod, EntryPoint: "fs_main"},
				Layouts:  []*gpu.BindGroupLayout{bgl},
				VertexBuffers: []gpu.VertexBufferLayout{
					{
						Stride:   2 * 4,
						StepMode: gpu.VertexStepVertex,
						Attributes: []gpu.VertexAttribute{
							{Location: 0, Offset: 0, Format: gpu.VertexFloat32x2},
						},
					},
					{
						Stride:   shuffleInstStride,
						StepMode: gpu.VertexStepInstance,
						Attributes: []gpu.VertexAttribute{
							{Location: 1, Offset: 0, Format: gpu.VertexFloat32x4},
							{Location: 2, Offset: 4 * 4, Format: gpu.VertexFloat32x4},
							{Location: 3, Offset: 8 * 4, Format: gpu.VertexFloat32x4},
							{Location: 4, Offset: 12 * 4, Format: gpu.VertexFloat32x4},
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
		},
		OnFrame: func(frame *gpu.Frame) {
			if !ready || finishSent {
				return
			}
			dev := frame.Device()
			if curV := atlas.version.Load(); curV != uploadedV {
				rgba, ver := atlas.snapshotRGBA()
				dev.WriteTextureRGBA(atlasTex, 0, 0, rgba)
				uploadedV = ver
			}

			dt := frame.Delta().Seconds()
			flat, conveyor, done := sim.step(dt, onMidpoint)

			physW, physH := frame.Size()
			dprX := float64(physW) / max(sim.vpW, 1.0)
			dprY := float64(physH) / max(sim.vpH, 1.0)

			pass := frame.BeginRenderPass(gpu.RenderPassDesc{})
			pass.ClearColor(bgColor)
			pass.SetPipeline(pipeline)
			pass.SetBindGroup(0, bindGroup)
			pass.SetVertexBuffer(0, quadVB, 0)

			if sim.mode == ShuffleModeConveyor {
				for _, b := range conveyor {
					if len(b.cards) == 0 {
						continue
					}
					slice, _, err := instRing.Write(packShuffleInstances(b.cards))
					if err != nil {
						continue
					}
					sx := int32(math.Round(sim.padX * dprX))
					sy := int32(math.Round(b.y * dprY))
					sw := int32(math.Round(sim.usableW * dprX))
					sh := int32(math.Round(b.h * dprY))
					if sw <= 0 || sh <= 0 {
						continue
					}
					pass.SetScissor(sx, sy, sw, sh)
					pass.SetVertexBuffer(1, slice.Buffer, slice.Offset)
					pass.DrawInstanced(6, uint32(len(b.cards)), 0, 0)
				}
			} else if len(flat) > 0 {
				if slice, _, err := instRing.Write(packShuffleInstances(flat)); err == nil {
					pass.SetVertexBuffer(1, slice.Buffer, slice.Offset)
					pass.DrawInstanced(6, uint32(len(flat)), 0, 0)
				}
			}

			pass.End()
			frame.Submit()

			if done && !finishSent {
				finishSent = true
				if onFinish != nil {
					onFinish()
				}
			}
		},
	})
}
