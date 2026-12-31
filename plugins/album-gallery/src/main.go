//go:build wasip1 && wasm

package main

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	"bowerbird/pkg/wasmplugin"
)

type albumItem struct {
	ID            string
	Name          string
	Filename      string
	Extension     string
	MimeType      string
	Width         int
	Height        int
	DominantColor string
	AspectLabel   string
}

type viewPhase int

const (
	phaseIdle viewPhase = iota
	phaseExpanding
	phasePreviewing
	phaseReturning
)

const (
	windowRadius       = 20
	rebuildMargin      = 6
	defaultCamFOV      = 27.0
	baseRotX           = -0.02
	actionOpenSelected = "album-gallery.open"
)

var (
	items             []albumItem
	rawOffset         int
	totalLibraryItems int
	hasMoreItems      bool
	loadingMore       bool
	fetchGen          int
	pendingFetchID    string
	pendingFetchGen   int
	pendingFetchSize  int
	pendingFetchAdded int
	pendingFetchTries int
	pendingFetchStart int
	pendingFetchAt    time.Time
	windowStart       int
	windowEnd         int
	sceneBuilt        bool
	sharedFrameV      []byte
	sharedFrameI      []byte
	sharedFrameVC     int
	sharedFrameTC     int
	sharedTrayV       []byte
	sharedTrayI       []byte
	sharedTrayVC      int
	sharedTrayTC      int
	sharedAccentV     []byte
	sharedAccentI     []byte
	sharedAccentVC    int
	sharedAccentTC    int
	sharedGlassV      []byte
	sharedGlassI      []byte
	sharedGlassVC     int
	sharedGlassTC     int

	scrollPos     float64
	targetScroll  float64
	hoveredIdx    = -1
	hoverAnim     = map[int]float64{}
	lastPoses     = map[int]nodePose{}
	camPos        = [3]float64{-0.78, 2.38, 5.55}
	camTarget     = [3]float64{0.05, 0.08, -0.25}
	viewportW     = 1200.0
	viewportH     = 760.0
	pointerX      = -1.0
	pointerY      = -1.0
	pointerDown   bool
	dragging      bool
	dragMoved     bool
	dragStartX    float64
	dragStartY    float64
	dragStartPos  float64
	isDarkTheme   bool
	reducedMotion bool

	spacingMode    = "studio"
	angleMode      = "classic"
	glassMode      = "glossy"
	hoverLiftMode  = "gentle"
	transitionMode = "normal"
	preloadMode    = "balanced"
	autoCrop       = true

	phase          = phaseIdle
	transitionIdx  = -1
	transitionID   string
	transitionProg float64
	sidebarDirty    = true
	lastSidebarKey  string
	lastSidebarAt   time.Time
	lastPreloadKey  string
	loopActive      bool
	binTransformBuf []byte
)

func preloadConfig() (preloadRadius, maxTex int, maxBytes int64, fetchThreshold, batchSize int) {
	switch preloadMode {
	case "off":
		return 0, 48, 56 << 20, 24, 120
	case "high":
		return 36, 160, 192 << 20, 80, 240
	default:
		return 24, 96, 112 << 20, 48, 180
	}
}

func applyTextureBudget() {
	_, maxTex, maxBytes, _, _ := preloadConfig()
	_ = wasmplugin.Scene3DSetTextureBudgetBytes(maxTex, maxBytes)
}

func preloadAroundWindow() {
	preloadRadius, _, _, _, _ := preloadConfig()
	if preloadRadius <= 0 || len(items) == 0 || !sceneBuilt {
		return
	}
	key := fmt.Sprintf("%s|%d|%d|%d", preloadMode, windowStart, windowEnd, len(items))
	if key == lastPreloadKey {
		return
	}
	lastPreloadKey = key
	aheadEnd := windowEnd + preloadRadius
	if aheadEnd > len(items) {
		aheadEnd = len(items)
	}
	behindRadius := preloadRadius / 2
	if behindRadius < 6 {
		behindRadius = 6
	}
	behindStart := windowStart - behindRadius
	if behindStart < 0 {
		behindStart = 0
	}
	ids := make([]string, 0, (aheadEnd-windowEnd)+(windowStart-behindStart))
	for i := windowEnd; i < aheadEnd; i++ {
		ids = append(ids, items[i].ID)
	}
	for i := windowStart - 1; i >= behindStart; i-- {
		ids = append(ids, items[i].ID)
	}
	if len(ids) > 0 {
		_, _ = wasmplugin.Scene3DPreloadTextures(ids, "thumbnail")
	}
}

func setLoopActive(active bool) {
	if loopActive == active {
		return
	}
	loopActive = active
	_ = wasmplugin.FrameSetContinuous(active)
}

func wakeLoop() {
	setLoopActive(true)
}

func init() {
	sharedFrameV, sharedFrameI, sharedFrameVC, sharedFrameTC = buildAcrylicFrameGeometry()
	sharedTrayV, sharedTrayI, sharedTrayVC, sharedTrayTC = buildTrayShellGeometry()
	sharedAccentV, sharedAccentI, sharedAccentVC, sharedAccentTC = buildEdgeAccentGeometry()
	sharedGlassV, sharedGlassI, sharedGlassVC, sharedGlassTC = buildGlassShellGeometry()

	wasmplugin.RegisterHook("actions", handleActions)
	wasmplugin.RegisterHook("runAction", handleRunAction)
	wasmplugin.RegisterNative(wasmplugin.NativeHandlers{
		OnMount:   onMount,
		OnEvent:   onEvent,
		OnPointer: onPointer,
		OnFrame:   onFrame,
		OnUnmount: onUnmount,
	})
}

func main() {}

func handleActions(req map[string]any) (any, error) {
	return []map[string]any{
		{
			"id":     actionOpenSelected,
			"title":  "View in Album Gallery",
			"target": "general",
		},
	}, nil
}

func handleRunAction(req map[string]any) (any, error) {
	return map[string]any{"ok": true}, nil
}

type albumPrefs struct {
	Spacing    string `json:"spacing"`
	Angle      string `json:"angle"`
	Glass      string `json:"glass"`
	HoverLift  string `json:"hoverLift"`
	Transition string `json:"transition"`
	Preload    string `json:"preload"`
	AutoCrop   bool   `json:"autoCrop"`
}

const albumPrefsStorageKey = "prefs"

func loadAlbumPrefs() {
	prefs, ok, err := wasmplugin.StorageGetJSON[albumPrefs](albumPrefsStorageKey)
	if err != nil || !ok {
		return
	}
	switch prefs.Spacing {
	case "compact", "studio", "wide":
		spacingMode = prefs.Spacing
	}
	switch prefs.Angle {
	case "gentle", "classic", "steep":
		angleMode = prefs.Angle
	}
	switch prefs.Glass {
	case "glossy", "subtle", "off":
		glassMode = prefs.Glass
	}
	switch prefs.HoverLift {
	case "gentle", "high", "off":
		hoverLiftMode = prefs.HoverLift
	}
	switch prefs.Transition {
	case "snappy", "normal", "slow":
		transitionMode = prefs.Transition
	}
	switch prefs.Preload {
	case "off", "balanced", "high":
		preloadMode = prefs.Preload
	}
	autoCrop = prefs.AutoCrop
}

func saveAlbumPrefs() {
	_ = wasmplugin.StorageSetJSON(albumPrefsStorageKey, albumPrefs{
		Spacing:    spacingMode,
		Angle:      angleMode,
		Glass:      glassMode,
		HoverLift:  hoverLiftMode,
		Transition: transitionMode,
		Preload:    preloadMode,
		AutoCrop:   autoCrop,
	})
}

func onMount(ctx map[string]any) {
	viewportW, viewportH = wasmplugin.UIGetViewport()
	applyAppState(wasmplugin.AppGetState())
	loadAlbumPrefs()
	applyAtmosphere()
	_ = wasmplugin.Scene3DSetOptions(map[string]any{
		"grid":       false,
		"wireframe":  false,
		"autoRotate": false,
	})
	applyTextureBudget()
	setLoopActive(true)
	_ = wasmplugin.InputSetRawKeys(true)
	_ = wasmplugin.UIRender(nil)
	registerShortcuts()
	loadLibraryImages()
	if itemMap, ok := ctx["item"].(map[string]any); ok {
		if id, ok := itemMap["id"].(string); ok && id != "" {
			if idx := findItemIndex(id); idx >= 0 {
				scrollPos = float64(idx)
				targetScroll = float64(idx)
			}
		}
	}
	rebuildSceneWindow(true)
	pushTransforms(true)
	renderSidebar(true)
}

func onUnmount() {
	setLoopActive(false)
}

func registerShortcuts() {
	_ = wasmplugin.ShortcutsRegister("album-gallery", 20, []map[string]any{
		{"key": "ArrowRight", "actionId": "album.next", "when": "notEditing", "repeat": true},
		{"key": "ArrowUp", "actionId": "album.next", "when": "notEditing", "repeat": true},
		{"key": "ArrowLeft", "actionId": "album.prev", "when": "notEditing", "repeat": true},
		{"key": "ArrowDown", "actionId": "album.prev", "when": "notEditing", "repeat": true},
		{"key": "Enter", "actionId": "album.open", "when": "notEditing"},
		{"key": "Space", "actionId": "album.open", "when": "notEditing"},
		{"key": "Home", "actionId": "album.first", "when": "notEditing"},
		{"key": "End", "actionId": "album.last", "when": "notEditing"},
		{"key": "R", "actionId": "album.refresh", "when": "notEditing"},
	})
}

func applyAtmosphere() {
	fogCol := []float64{0.89, 0.90, 0.92}
	if isDarkTheme {
		fogCol = []float64{0.20, 0.22, 0.26}
	}
	_ = wasmplugin.Scene3DSetAtmosphere(map[string]any{
		"fogColor":        fogCol,
		"fogDensity":      0.0,
		"fogStart":        100.0,
		"lightSpacing":    0.0,
		"lightIntensity":  0.0,
		"sconceColor":     []float64{1.0, 1.0, 1.0},
		"sconceIntensity": 0.0,
		"sconceSpacing":   0.0,
	})
}

func applyAppState(state map[string]any) {
	if state == nil {
		return
	}
	if d, ok := state["dark"].(bool); ok {
		if d != isDarkTheme {
			isDarkTheme = d
			applyAtmosphere()
			if sceneBuilt {
				rebuildSceneWindow(true)
			}
			wakeLoop()
		}
	}
	if rm, ok := state["reducedMotion"].(bool); ok {
		reducedMotion = rm
	}
}

func isImageItem(m map[string]any) bool {
	mime, _ := m["mimeType"].(string)
	if strings.HasPrefix(strings.ToLower(mime), "image/") {
		return true
	}
	ext, _ := m["extension"].(string)
	ext = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(ext)), ".")
	if ext == "" {
		if fn, ok := m["filename"].(string); ok {
			ext = strings.TrimPrefix(strings.ToLower(filepath.Ext(fn)), ".")
		}
	}
	switch ext {
	case "png", "jpg", "jpeg", "webp", "gif", "bmp", "tif", "tiff", "avif", "heic", "heif", "jxl":
		return true
	default:
		return false
	}
}

func aspectRatioLabel(w, h int) string {
	if w <= 0 || h <= 0 {
		return "1:1"
	}
	r := float64(w) / float64(h)
	switch {
	case r > 1.72 && r < 1.85:
		return "16:9 → 1:1"
	case r > 1.44 && r < 1.56:
		return "3:2 → 1:1"
	case r > 1.28 && r < 1.38:
		return "4:3 → 1:1"
	case r > 0.94 && r < 1.06:
		return "1:1"
	case r > 0.72 && r < 0.80:
		return "3:4 → 1:1"
	case r > 0.62 && r < 0.70:
		return "2:3 → 1:1"
	case r > 0.52 && r < 0.60:
		return "9:16 → 1:1"
	default:
		return fmt.Sprintf("%.2f → 1:1", r)
	}
}

func loadLibraryImages() {
	prevID := ""
	if cur := focusedIndex(); cur >= 0 && cur < len(items) {
		prevID = items[cur].ID
	}
	items = items[:0]
	rawOffset = 0
	totalLibraryItems = 0
	hasMoreItems = false
	loadingMore = false
	fetchGen++
	pendingFetchID = ""
	pendingFetchGen = fetchGen
	pendingFetchSize = 0
	pendingFetchAdded = 0
	pendingFetchTries = 0
	pendingFetchStart = 0
	lastPreloadKey = ""
	_, _, _, _, batchSize := preloadConfig()
	fetchLibraryBatch(batchSize)
	if len(items) == 0 {
		scrollPos = 0
		targetScroll = 0
		hoveredIdx = -1
		sidebarDirty = true
		return
	}
	if prevID != "" {
		if idx := findItemIndex(prevID); idx >= 0 {
			scrollPos = float64(idx)
			targetScroll = float64(idx)
		}
	}
	if targetScroll >= float64(len(items)) {
		targetScroll = float64(len(items) - 1)
		scrollPos = targetScroll
	}
	if targetScroll < 0 {
		targetScroll = 0
		scrollPos = 0
	}
	sidebarDirty = true
}

func fetchLibraryBatch(batchSize int) int {
	if loadingMore || batchSize <= 0 {
		return 0
	}
	loadingMore = true
	defer func() { loadingMore = false }()
	batchStart := time.Now()
	startOffset := rawOffset
	added := 0
	triesUsed := 0
	minFill := batchSize * 3 / 4
	if minFill < 1 {
		minFill = batchSize
	}
	for tries := 0; tries < 4 && added < minFill; tries++ {
		triesUsed++
		callStart := time.Now()
		res, err := wasmplugin.CallHost("library.listItems", map[string]any{
			"limit":     batchSize,
			"offset":    rawOffset,
			"mediaKind": "image",
			"fields":    []string{"id", "name", "filename", "extension", "mimeType", "width", "height", "dominantColor"},
		})
		callMs := float64(time.Since(callStart).Microseconds()) / 1000.0
		if err != nil {
			wasmplugin.Log("warn", "album-gallery listItems failed", fmt.Sprintf("offset=%d ms=%.1f err=%s", rawOffset, callMs, err.Error()))
			hasMoreItems = false
			break
		}
		m, ok := res.(map[string]any)
		if !ok {
			hasMoreItems = false
			break
		}
		pageAdded, stepCount := appendLibraryResponse(m, batchSize)
		if stepCount == 0 {
			break
		}
		added += pageAdded
		if !hasMoreItems {
			break
		}
	}
	totalMs := float64(time.Since(batchStart).Microseconds()) / 1000.0
	level := "perf"
	if totalMs >= 16 {
		level = "warn"
	}
	wasmplugin.Log(level, "album.fetchBatch", fmt.Sprintf("offset=%d->%d tries=%d added=%d loaded=%d total=%d hasMore=%t total=%.1fms", startOffset, rawOffset, triesUsed, added, len(items), totalLibraryItems, hasMoreItems, totalMs))
	return added
}

func appendLibraryResponse(m map[string]any, batchSize int) (int, int) {
	rawItems, _ := m["items"].([]any)
	totalF, _ := m["total"].(float64)
	totalLibraryItems = int(totalF)
	stepCount := len(rawItems)
	if rc, ok := m["rawCount"].(float64); ok && rc >= 0 {
		stepCount = int(rc)
	}
	if stepCount == 0 {
		hasMoreItems = false
		return 0, 0
	}
	added := 0
	for _, entry := range rawItems {
		im, ok := entry.(map[string]any)
		if !ok || !isImageItem(im) {
			continue
		}
		id, _ := im["id"].(string)
		if id == "" {
			continue
		}
		name, _ := im["name"].(string)
		filename, _ := im["filename"].(string)
		ext, _ := im["extension"].(string)
		mime, _ := im["mimeType"].(string)
		dom, _ := im["dominantColor"].(string)
		wf, _ := im["width"].(float64)
		hf, _ := im["height"].(float64)
		w := int(wf)
		h := int(hf)
		if name == "" {
			name = filename
		}
		if ext == "" {
			ext = strings.TrimPrefix(strings.ToLower(filepath.Ext(filename)), ".")
		}
		items = append(items, albumItem{
			ID:            id,
			Name:          name,
			Filename:      filename,
			Extension:     strings.ToUpper(ext),
			MimeType:      mime,
			Width:         w,
			Height:        h,
			DominantColor: dom,
			AspectLabel:   aspectRatioLabel(w, h),
		})
		added++
	}
	rawOffset += stepCount
	hasMoreItems = rawOffset < totalLibraryItems && stepCount >= batchSize
	return added, stepCount
}

func requestNextBatchAsync(batchSize int) {
	if loadingMore || !hasMoreItems || batchSize <= 0 {
		return
	}
	loadingMore = true
	pendingFetchGen = fetchGen
	pendingFetchSize = batchSize
	pendingFetchAdded = 0
	pendingFetchTries = 1
	pendingFetchStart = rawOffset
	pendingFetchAt = time.Now()
	reqID, err := wasmplugin.LibraryListItemsAsync(map[string]any{
		"limit":     batchSize,
		"offset":    rawOffset,
		"mediaKind": "image",
		"fields":    []string{"id", "name", "filename", "extension", "mimeType", "width", "height", "dominantColor"},
	})
	if err != nil {
		loadingMore = false
		pendingFetchID = ""
		wasmplugin.Log("warn", "album-gallery listItemsAsync failed", fmt.Sprintf("offset=%d err=%s", rawOffset, err.Error()))
		return
	}
	pendingFetchID = reqID
}

func handleLibraryItemsLoaded(ev map[string]any) {
	reqID, _ := ev["requestId"].(string)
	if !loadingMore || (pendingFetchID != "" && reqID != pendingFetchID) || pendingFetchGen != fetchGen {
		return
	}
	if errMsg, _ := ev["error"].(string); errMsg != "" {
		loadingMore = false
		pendingFetchID = ""
		hasMoreItems = false
		wasmplugin.Log("warn", "album-gallery listItemsAsync error", fmt.Sprintf("offset=%d err=%s", rawOffset, errMsg))
		return
	}
	added, _ := appendLibraryResponse(ev, pendingFetchSize)
	pendingFetchAdded += added
	minFill := pendingFetchSize * 3 / 4
	if minFill < 1 {
		minFill = pendingFetchSize
	}
	if hasMoreItems && pendingFetchAdded < minFill && pendingFetchTries < 4 {
		pendingFetchTries++
		nextID, err := wasmplugin.LibraryListItemsAsync(map[string]any{
			"limit":     pendingFetchSize,
			"offset":    rawOffset,
			"mediaKind": "image",
			"fields":    []string{"id", "name", "filename", "extension", "mimeType", "width", "height", "dominantColor"},
		})
		if err == nil {
			pendingFetchID = nextID
			if pendingFetchAdded > 0 {
				preloadAroundWindow()
				sidebarDirty = true
				wakeLoop()
			}
			return
		}
		wasmplugin.Log("warn", "album-gallery listItemsAsync continuation failed", fmt.Sprintf("offset=%d err=%s", rawOffset, err.Error()))
	}
	totalMs := float64(time.Since(pendingFetchAt).Microseconds()) / 1000.0
	triesUsed := pendingFetchTries
	totalAdded := pendingFetchAdded
	startOff := pendingFetchStart
	loadingMore = false
	pendingFetchID = ""
	level := "perf"
	if totalMs >= 100 {
		level = "warn"
	}
	wasmplugin.Log(level, "album.fetchAsync", fmt.Sprintf("offset=%d->%d tries=%d added=%d loaded=%d total=%d hasMore=%t total=%.1fms", startOff, rawOffset, triesUsed, totalAdded, len(items), totalLibraryItems, hasMoreItems, totalMs))
	if totalAdded > 0 {
		preloadAroundWindow()
		sidebarDirty = true
		wakeLoop()
	}
}

func findItemIndex(id string) int {
	for i := range items {
		if items[i].ID == id {
			return i
		}
	}
	return -1
}

func rackStep() (dx, dy, dz float64) {
	switch spacingMode {
	case "compact":
		return 0.19, 0.115, -0.22
	case "wide":
		return 0.31, 0.185, -0.36
	default:
		return 0.24, 0.145, -0.28
	}
}

func rackRotY() float64 {
	switch angleMode {
	case "gentle":
		return -0.30
	case "steep":
		return -0.68
	default:
		return -0.48
	}
}

func transitionDurations() (expand, ret float64) {
	switch transitionMode {
	case "snappy":
		return 0.22, 0.26
	case "slow":
		return 0.50, 0.58
	default:
		return 0.34, 0.40
	}
}

func slotBasePose(idx int) nodePose {
	d := float64(idx) - scrollPos
	sx, sy, sz := rackStep()
	return nodePose{
		pos:   [3]float64{d * sx, d * sy, d * sz},
		rotX:  baseRotX,
		rotY:  rackRotY(),
		rotZ:  0.0,
		scale: 1.0,
	}
}

func easeOutCubic(t float64) float64 {
	u := 1.0 - t
	return 1.0 - u*u*u
}

func easeInOutCubic(t float64) float64 {
	if t < 0.5 {
		return 4.0 * t * t * t
	}
	u := -2.0*t + 2.0
	return 1.0 - u*u*u/2.0
}

func lerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func computeAlbumPose(idx int) nodePose {
	p := slotBasePose(idx)
	h := hoverAnim[idx]

	slideDist := 0.56
	switch hoverLiftMode {
	case "off":
		slideDist = 0.0
	case "high":
		slideDist = 0.84
	}

	if slideDist > 0 && h > 0.001 && !(phase != phaseIdle && idx == transitionIdx) {
		he := easeOutCubic(clamp01(h))
		ry := rackRotY()
		p.pos[0] += math.Cos(ry) * slideDist * he
		p.pos[2] += -math.Sin(ry) * slideDist * he
	}

	if phase != phaseIdle && idx == transitionIdx {
		var t float64
		if phase == phaseExpanding {
			t = easeInOutCubic(clamp01(transitionProg))
		} else if phase == phasePreviewing {
			t = 1.0
		} else {
			t = easeOutCubic(clamp01(transitionProg))
		}
		arc := math.Sin(t * math.Pi)
		expPose := expandedPose()
		p.pos[0] = lerp(p.pos[0], expPose.pos[0], t)
		p.pos[1] = lerp(p.pos[1], expPose.pos[1], t) + 0.18*arc
		p.pos[2] = lerp(p.pos[2], expPose.pos[2], t) + 0.45*arc
		p.rotX = lerp(p.rotX, expPose.rotX, t)
		p.rotY = lerp(p.rotY, expPose.rotY, t)
		p.rotZ = lerp(p.rotZ, expPose.rotZ, t)
		p.scale = lerp(p.scale, expPose.scale, t)
	} else if phase != phaseIdle && transitionIdx >= 0 {
		t := clamp01(transitionProg)
		if phase == phaseExpanding {
			t = easeOutCubic(t)
		} else if phase == phasePreviewing {
			t = 1.0
		}
		p.pos[2] -= 0.42 * t
	}
	return p
}

func expandedPose() nodePose {
	eye := vec3{camPos[0], camPos[1], camPos[2]}
	tgt := vec3{camTarget[0], camTarget[1], camTarget[2]}
	dir := tgt.sub(eye).norm()
	dist := 2.45
	pos := eye.add(dir.mul(dist))
	pitch := math.Asin(-dir.y)
	yaw := math.Atan2(-dir.x, -dir.z)
	return nodePose{
		pos:   [3]float64{pos.x, pos.y, pos.z},
		rotX:  -pitch,
		rotY:  yaw,
		rotZ:  0.0,
		scale: 1.18,
	}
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

func albumEdgeColor(dom string) [4]float32 {
	base := [3]float32{0.82, 0.84, 0.88}
	if isDarkTheme {
		base = [3]float32{0.34, 0.36, 0.42}
	}
	rgb := parseHexColorRGB(dom, base)
	mix := float32(0.72)
	return [4]float32{
		rgb[0]*mix + base[0]*(1-mix),
		rgb[1]*mix + base[1]*(1-mix),
		rgb[2]*mix + base[2]*(1-mix),
		1.0,
	}
}

func glassBaseColor() [4]float32 {
	switch glassMode {
	case "subtle":
		if isDarkTheme {
			return [4]float32{0.82, 0.88, 0.96, 0.045}
		}
		return [4]float32{0.94, 0.97, 1.0, 0.04}
	default:
		if isDarkTheme {
			return [4]float32{0.86, 0.92, 0.98, 0.085}
		}
		return [4]float32{0.95, 0.98, 1.0, 0.075}
	}
}

func rebuildSceneWindow(force bool) {
	reason := "window"
	if force {
		reason = "force"
	}
	rebuildSceneWindowReason(force, reason)
}

func rebuildSceneWindowReason(force bool, reason string) {
	if len(items) == 0 {
		sceneBuilt = false
		return
	}
	started := time.Now()
	prevStart, prevEnd := windowStart, windowEnd
	center := int(math.Round(scrollPos))
	if center < 0 {
		center = 0
	}
	if center >= len(items) {
		center = len(items) - 1
	}
	ns := center - windowRadius
	if ns < 0 {
		ns = 0
	}
	ne := center + windowRadius
	if ne > len(items) {
		ne = len(items)
	}
	if !force && sceneBuilt && ns == windowStart && ne == windowEnd {
		return
	}
	windowStart = ns
	windowEnd = ne
	count := ne - ns

	showGlass := glassMode != "off"
	mult := 4
	if showGlass {
		mult = 5
	}

	frameCol := [4]float32{0.96, 0.97, 0.99, 1.0}
	trayCol := [4]float32{0.34, 0.35, 0.39, 1.0}
	if isDarkTheme {
		frameCol = [4]float32{0.84, 0.86, 0.90, 1.0}
		trayCol = [4]float32{0.18, 0.19, 0.23, 1.0}
	}
	glassCol := glassBaseColor()
	whiteCol := [4]float32{1.0, 1.0, 1.0, 1.0}

	meshCap := uint32(count + 4)
	primCap := uint32(count * mult)
	if err := wasmplugin.Scene3DBegin(meshCap, primCap, uint32(count), true); err != nil {
		return
	}
	_ = wasmplugin.Scene3DUploadMeshRaw("tray", sharedTrayV, sharedTrayI, true)
	_ = wasmplugin.Scene3DUploadMeshRaw("accent", sharedAccentV, sharedAccentI, true)
	_ = wasmplugin.Scene3DUploadMeshRaw("frame", sharedFrameV, sharedFrameI, true)
	if showGlass {
		_ = wasmplugin.Scene3DUploadMeshRaw("glass", sharedGlassV, sharedGlassI, true)
	}

	totalVerts := 0
	totalTris := 0
	primCount := 0
	for i := ns; i < ne; i++ {
		it := items[i]
		texIdx := int32(i - ns)
		_ = wasmplugin.Scene3DUploadItemTexture(uint32(texIdx), it.ID, "thumbnail")
		artV, artI, artVC, artTC := buildCoverArtworkGeometryMode(it.Width, it.Height, autoCrop)
		artMeshID := fmt.Sprintf("artmesh_%d", i)
		_ = wasmplugin.Scene3DUploadMeshRaw(artMeshID, artV, artI, true)

		caseID := fmt.Sprintf("case:album_%d", i)
		accentID := fmt.Sprintf("accent:album_%d", i)
		frameID := fmt.Sprintf("reflect:album_%d", i)
		artID := fmt.Sprintf("art:album_%d", i)
		edgeCol := albumEdgeColor(it.DominantColor)

		_ = wasmplugin.Scene3DAddPrim(caseID, "tray", nil, &trayCol, -1)
		_ = wasmplugin.Scene3DAddPrim(accentID, "accent", nil, &edgeCol, -1)
		_ = wasmplugin.Scene3DAddPrim(frameID, "frame", nil, &frameCol, -1)
		_ = wasmplugin.Scene3DAddPrim(artID, artMeshID, nil, &whiteCol, texIdx)
		primCount += 4
		totalVerts += sharedTrayVC + sharedAccentVC + sharedFrameVC + artVC
		totalTris += sharedTrayTC + sharedAccentTC + sharedFrameTC + artTC
		if showGlass {
			glassID := fmt.Sprintf("glass:album_%d", i)
			_ = wasmplugin.Scene3DAddPrim(glassID, "glass", nil, &glassCol, -1)
			primCount++
			totalVerts += sharedGlassVC
			totalTris += sharedGlassTC
		}
	}

	clear(lastPoses)
	buildElapsed := time.Since(started)
	callStart := time.Now()
	_ = wasmplugin.Scene3DCommit(wasmplugin.Scene3DCommitMeta{
		BoundsMin:     [3]float32{-8, -8, -16},
		BoundsMax:     [3]float32{8, 8, 8},
		MeshCount:     uint32(primCount),
		VertexCount:   uint32(totalVerts),
		TriangleCount: uint32(totalTris),
		MaterialCount: uint32(count),
		FarPlane:      80.0,
		HasCamera:     true,
		CamPos:        [3]float32{float32(camPos[0]), float32(camPos[1]), float32(camPos[2])},
		CamTarget:     [3]float32{float32(camTarget[0]), float32(camTarget[1]), float32(camTarget[2])},
		CamFOV:        defaultCamFOV,
	})
	_ = wasmplugin.Scene3DSetCamera(camPos, camTarget, defaultCamFOV)
	callElapsed := time.Since(callStart)
	sceneBuilt = true
	pushTransforms(true)
	preloadAroundWindow()
	totalElapsed := time.Since(started)
	level := "perf"
	if totalElapsed >= 16*time.Millisecond {
		level = "warn"
	}
	wasmplugin.Log(level, "album.rebuildWindow", fmt.Sprintf("reason=%s win=[%d..%d]->[%d..%d] center=%d loaded=%d prims=%d tex=%d build=%.1fms setScene=%.1fms total=%.1fms", reason, prevStart, prevEnd, ns, ne, center, len(items), primCount, count, float64(buildElapsed.Microseconds())/1000.0, float64(callElapsed.Microseconds())/1000.0, float64(totalElapsed.Microseconds())/1000.0))
}

func poseDiffers(a, b nodePose) bool {
	const eps = 1e-4
	return math.Abs(a.pos[0]-b.pos[0]) > eps ||
		math.Abs(a.pos[1]-b.pos[1]) > eps ||
		math.Abs(a.pos[2]-b.pos[2]) > eps ||
		math.Abs(a.rotX-b.rotX) > eps ||
		math.Abs(a.rotY-b.rotY) > eps ||
		math.Abs(a.rotZ-b.rotZ) > eps ||
		math.Abs(a.scale-b.scale) > eps
}

func pushTransforms(force bool) {
	if !sceneBuilt || len(items) == 0 {
		return
	}
	buf := binTransformBuf[:0]
	count := 0
	for i := windowStart; i < windowEnd; i++ {
		pose := computeAlbumPose(i)
		prev, ok := lastPoses[i]
		if !force && ok && !poseDiffers(prev, pose) {
			continue
		}
		lastPoses[i] = pose
		pos := [3]float32{float32(pose.pos[0]), float32(pose.pos[1]), float32(pose.pos[2])}
		rot := [3]float32{float32(pose.rotX), float32(pose.rotY), float32(pose.rotZ)}
		sc := float32(pose.scale)
		scale := [3]float32{sc, sc, sc}
		buf = wasmplugin.AppendScene3DTransform(buf, fmt.Sprintf("group:album_%d", i), pos, rot, scale)
		count++
	}
	binTransformBuf = buf
	if count > 0 {
		_ = wasmplugin.Scene3DSetTransformsBin(buf)
	}
}

func pickAlbum(px, py float64) int {
	if !sceneBuilt || len(items) == 0 || px < 0 || py < 0 || phase != phaseIdle {
		return -1
	}
	orig, dir := screenToRay(px, py, viewportW, viewportH, camPos, camTarget, defaultCamFOV)
	bestIdx := -1
	bestT := 1e9
	for i := windowStart; i < windowEnd; i++ {
		pose := computeAlbumPose(i)
		if t, hit := intersectCaseOBB(orig, dir, pose); hit && t < bestT {
			bestT = t
			bestIdx = i
		}
	}
	return bestIdx
}

func beginExpandToPreview(idx int) {
	if idx < 0 || idx >= len(items) || phase != phaseIdle {
		return
	}
	it := items[idx]
	targetScroll = float64(idx)
	transitionIdx = idx
	transitionID = it.ID
	sidebarDirty = true
	if reducedMotion {
		scrollPos = float64(idx)
		phase = phasePreviewing
		transitionProg = 1.0
		pushTransforms(true)
		_ = wasmplugin.PreviewOpen(it.ID)
		return
	}
	phase = phaseExpanding
	transitionProg = 0.0
	wakeLoop()
	renderSidebar(false)
}

func handlePreviewClosed(itemID string) {
	if itemID == "" {
		itemID = transitionID
	}
	idx := findItemIndex(itemID)
	if idx < 0 {
		idx = transitionIdx
	}
	if idx < 0 || idx >= len(items) {
		phase = phaseIdle
		transitionIdx = -1
		transitionID = ""
		transitionProg = 0.0
		sidebarDirty = true
		return
	}
	transitionIdx = idx
	transitionID = items[idx].ID
	targetScroll = float64(idx)
	if reducedMotion {
		scrollPos = float64(idx)
		rebuildSceneWindow(false)
		phase = phaseIdle
		transitionIdx = -1
		transitionID = ""
		transitionProg = 0.0
		pushTransforms(true)
		sidebarDirty = true
		return
	}
	if idx < windowStart+2 || idx >= windowEnd-2 {
		scrollPos = float64(idx)
		rebuildSceneWindow(true)
	}
	phase = phaseReturning
	transitionProg = 1.0
	sidebarDirty = true
	wakeLoop()
}

func focusedIndex() int {
	if len(items) == 0 {
		return -1
	}
	if hoveredIdx >= 0 && hoveredIdx < len(items) {
		return hoveredIdx
	}
	idx := int(math.Round(scrollPos))
	if idx < 0 {
		idx = 0
	}
	if idx >= len(items) {
		idx = len(items) - 1
	}
	return idx
}

func clampScroll() {
	if len(items) == 0 {
		targetScroll = 0
		return
	}
	if targetScroll < 0 {
		targetScroll = 0
	}
	maxIdx := float64(len(items) - 1)
	if targetScroll > maxIdx {
		targetScroll = maxIdx
	}
}

func handlePointerMove(x, y float64) {
	pointerX = x
	pointerY = y
	if pointerDown && phase == phaseIdle && len(items) > 0 {
		dx := x - dragStartX
		dy := y - dragStartY
		if math.Abs(dx) > 5 || math.Abs(dy) > 5 {
			dragging = true
			dragMoved = true
		}
		if dragging {
			delta := (dx - dy*0.6) * -0.0085
			targetScroll = dragStartPos + delta
			clampScroll()
			hoveredIdx = -1
			sidebarDirty = true
			wakeLoop()
			return
		}
	}
	nextHover := pickAlbum(x, y)
	if nextHover != hoveredIdx {
		hoveredIdx = nextHover
		sidebarDirty = true
		wakeLoop()
	}
}

func handlePointerDown(x, y float64, isLeft bool) {
	if !isLeft {
		return
	}
	pointerX = x
	pointerY = y
	pointerDown = true
	dragging = false
	dragMoved = false
	dragStartX = x
	dragStartY = y
	dragStartPos = targetScroll
}

func handlePointerUp() {
	if !pointerDown {
		return
	}
	pointerDown = false
	if dragMoved {
		dragging = false
		dragMoved = false
		hoveredIdx = pickAlbum(pointerX, pointerY)
		sidebarDirty = true
		wakeLoop()
		return
	}
	if phase == phaseIdle && len(items) > 0 {
		hit := pickAlbum(pointerX, pointerY)
		if hit >= 0 {
			beginExpandToPreview(hit)
		}
	}
}

func handlePointerLeave() {
	pointerDown = false
	dragging = false
	dragMoved = false
	pointerX = -1
	pointerY = -1
	if hoveredIdx != -1 {
		hoveredIdx = -1
		sidebarDirty = true
		wakeLoop()
	}
}

func onPointer(ev wasmplugin.PointerEvent) {
	switch ev.Kind {
	case wasmplugin.PointerMove:
		handlePointerMove(float64(ev.X), float64(ev.Y))
	case wasmplugin.PointerDown:
		handlePointerDown(float64(ev.X), float64(ev.Y), ev.Button == wasmplugin.MouseLeft)
	case wasmplugin.PointerUp:
		handlePointerUp()
	case wasmplugin.PointerLeave:
		handlePointerLeave()
	}
}

func onEvent(ev map[string]any) {
	typ, _ := ev["type"].(string)
	switch typ {
	case "resize":
		if w, ok := ev["width"].(float64); ok && w > 0 {
			viewportW = w
		}
		if h, ok := ev["height"].(float64); ok && h > 0 {
			viewportH = h
		}

	case "appStateChanged":
		if st, ok := ev["state"].(map[string]any); ok {
			applyAppState(st)
		}

	case "previewOpened":
		if id, ok := ev["itemId"].(string); ok && id != "" {
			if phase == phasePreviewing || phase == phaseExpanding {
				if idx := findItemIndex(id); idx >= 0 {
					transitionIdx = idx
					transitionID = id
					targetScroll = float64(idx)
					scrollPos = float64(idx)
					rebuildSceneWindow(false)
					sidebarDirty = true
					wakeLoop()
				}
			}
		}

	case "previewClosed":
		id, _ := ev["itemId"].(string)
		handlePreviewClosed(id)

	case "libraryItemsLoaded":
		handleLibraryItemsLoaded(ev)

	case "wheel":
		if phase != phaseIdle || len(items) == 0 {
			return
		}
		dx, _ := ev["deltaX"].(float64)
		dy, _ := ev["deltaY"].(float64)
		delta := dy
		if math.Abs(dx) > math.Abs(dy) {
			delta = dx
		}
		if math.Abs(delta) < 0.01 {
			return
		}
		step := delta * 0.016
		if step > 4.0 {
			step = 4.0
		}
		if step < -4.0 {
			step = -4.0
		}
		targetScroll += step
		clampScroll()
		hoveredIdx = pickAlbum(pointerX, pointerY)
		sidebarDirty = true
		wakeLoop()

	case "pointerMove":
		x, _ := ev["x"].(float64)
		y, _ := ev["y"].(float64)
		handlePointerMove(x, y)

	case "pointerDown":
		btn, _ := ev["button"].(string)
		x, _ := ev["x"].(float64)
		y, _ := ev["y"].(float64)
		handlePointerDown(x, y, btn == "left" || btn == "")

	case "pointerUp":
		handlePointerUp()

	case "pointerLeave":
		handlePointerLeave()

	case "shortcut", "action":
		actionID, _ := ev["actionId"].(string)
		val, _ := ev["value"].(string)
		handleUIAction(actionID, val)
	}
}

func handleUIAction(actionID, value string) {
	defer wakeLoop()
	switch actionID {
	case "album.next":
		if phase != phaseIdle || len(items) == 0 {
			return
		}
		targetScroll = math.Round(targetScroll) + 1
		clampScroll()
		sidebarDirty = true
	case "album.prev":
		if phase != phaseIdle || len(items) == 0 {
			return
		}
		targetScroll = math.Round(targetScroll) - 1
		clampScroll()
		sidebarDirty = true
	case "album.first":
		if phase != phaseIdle || len(items) == 0 {
			return
		}
		targetScroll = 0
		sidebarDirty = true
	case "album.last":
		if phase != phaseIdle || len(items) == 0 {
			return
		}
		targetScroll = float64(len(items) - 1)
		sidebarDirty = true
	case "album.open":
		if phase == phaseIdle {
			if idx := focusedIndex(); idx >= 0 {
				beginExpandToPreview(idx)
			}
		}
	case "album.spacing":
		if value != "" {
			spacingMode = value
			saveAlbumPrefs()
			pushTransforms(true)
			sidebarDirty = true
		}
	case "album.angle":
		if value != "" {
			angleMode = value
			saveAlbumPrefs()
			pushTransforms(true)
			sidebarDirty = true
		}
	case "album.glass":
		if value != "" {
			glassMode = value
			saveAlbumPrefs()
			rebuildSceneWindow(true)
			pushTransforms(true)
			sidebarDirty = true
		}
	case "album.hover":
		if value != "" {
			hoverLiftMode = value
			saveAlbumPrefs()
			pushTransforms(true)
			sidebarDirty = true
		}
	case "album.transition":
		if value != "" {
			transitionMode = value
			saveAlbumPrefs()
			sidebarDirty = true
		}
	case "album.preload":
		if value != "" && value != preloadMode {
			preloadMode = value
			saveAlbumPrefs()
			lastPreloadKey = ""
			applyTextureBudget()
			preloadAroundWindow()
			sidebarDirty = true
		}
	case "album.autoCrop":
		autoCrop = !autoCrop
		saveAlbumPrefs()
		rebuildSceneWindow(true)
		pushTransforms(true)
		sidebarDirty = true
	case "album.reset":
		spacingMode = "studio"
		angleMode = "classic"
		glassMode = "glossy"
		hoverLiftMode = "gentle"
		transitionMode = "normal"
		preloadMode = "balanced"
		autoCrop = true
		saveAlbumPrefs()
		lastPreloadKey = ""
		applyTextureBudget()
		targetScroll = 0
		rebuildSceneWindow(true)
		pushTransforms(true)
		sidebarDirty = true
	case "album.refresh":
		loadLibraryImages()
		rebuildSceneWindow(true)
		pushTransforms(true)
		sidebarDirty = true
	}
}

func onFrame(dt float32, _, _ uint32) {
	step := float64(dt)
	if step <= 0 || step > 0.05 {
		step = 0.016
	}

	if len(items) == 0 {
		if sidebarDirty {
			renderSidebar(false)
		}
		setLoopActive(false)
		return
	}

	scrollAlpha := 1.0 - math.Exp(-10.5*step)
	if reducedMotion {
		scrollPos = targetScroll
	} else {
		scrollPos += (targetScroll - scrollPos) * scrollAlpha
		if math.Abs(targetScroll-scrollPos) < 0.0008 {
			scrollPos = targetScroll
		}
	}
	stillMoving := math.Abs(targetScroll-scrollPos) > 0.0008

	frameStart := time.Now()
	var fetchMs, rebuildMs, transformMs, sidebarMs float64
	var didFetch, didRebuild bool

	center := int(math.Round(scrollPos))
	_, _, _, fetchThreshold, batchSize := preloadConfig()
	if hasMoreItems && !loadingMore && len(items)-center < fetchThreshold {
		fs := time.Now()
		requestNextBatchAsync(batchSize)
		fetchMs = float64(time.Since(fs).Microseconds()) / 1000.0
		didFetch = loadingMore
	}
	if center-windowStart < rebuildMargin && windowStart > 0 {
		rs := time.Now()
		rebuildSceneWindowReason(false, "edge-prev")
		rebuildMs += float64(time.Since(rs).Microseconds()) / 1000.0
		didRebuild = true
	} else if windowEnd-center < rebuildMargin && windowEnd < len(items) {
		rs := time.Now()
		rebuildSceneWindowReason(false, "edge-next")
		rebuildMs += float64(time.Since(rs).Microseconds()) / 1000.0
		didRebuild = true
	}

	hoverIn := 1.0 - math.Exp(-14.0*step)
	hoverOut := 1.0 - math.Exp(-10.0*step)
	for i := windowStart; i < windowEnd; i++ {
		target := 0.0
		if i == hoveredIdx && phase == phaseIdle && hoverLiftMode != "off" {
			target = 1.0
		}
		cur := hoverAnim[i]
		rate := hoverOut
		if target > cur {
			rate = hoverIn
		}
		if reducedMotion {
			cur = target
		} else {
			cur += (target - cur) * rate
			if math.Abs(target-cur) < 0.002 {
				cur = target
			}
		}
		if cur == 0 {
			delete(hoverAnim, i)
		} else {
			hoverAnim[i] = cur
			if math.Abs(target-cur) > 0.002 {
				stillMoving = true
			}
		}
	}

	expandDur, returnDur := transitionDurations()
	switch phase {
	case phaseExpanding:
		transitionProg += step / expandDur
		if transitionProg >= 1.0 {
			transitionProg = 1.0
			phase = phasePreviewing
			pushTransforms(true)
			if transitionID != "" {
				_ = wasmplugin.PreviewOpen(transitionID)
			}
			sidebarDirty = true
		}
	case phaseReturning:
		transitionProg -= step / returnDur
		if transitionProg <= 0.0 {
			transitionProg = 0.0
			phase = phaseIdle
			transitionIdx = -1
			transitionID = ""
			sidebarDirty = true
		}
	}

	ts := time.Now()
	pushTransforms(false)
	transformMs = float64(time.Since(ts).Microseconds()) / 1000.0
	if sidebarDirty && (!stillMoving || phase != phaseIdle || time.Since(lastSidebarAt) >= 80*time.Millisecond) {
		ss := time.Now()
		renderSidebar(false)
		sidebarMs = float64(time.Since(ss).Microseconds()) / 1000.0
	}
	totalMs := float64(time.Since(frameStart).Microseconds()) / 1000.0
	if didFetch || didRebuild || totalMs >= 8.0 {
		level := "perf"
		if totalMs >= 16.0 {
			level = "warn"
		}
		wasmplugin.Log(level, "album.frameHitch", fmt.Sprintf("center=%d scroll=%.2f win=[%d..%d] fetch=%t(%.1fms) rebuild=%t(%.1fms) xform=%.1fms sidebar=%.1fms total=%.1fms", center, scrollPos, windowStart, windowEnd, didFetch, fetchMs, didRebuild, rebuildMs, transformMs, sidebarMs, totalMs))
	}
	if phase == phaseExpanding || phase == phaseReturning {
		stillMoving = true
	}
	if !stillMoving && !dragging {
		setLoopActive(false)
	}
}

func renderSidebar(force bool) {
	idx := focusedIndex()
	title := "No images"
	dims := "—"
	counter := "0 / 0"
	if idx >= 0 && idx < len(items) {
		it := items[idx]
		title = it.Name
		if len([]rune(title)) > 28 {
			r := []rune(title)
			title = string(r[:27]) + "…"
		}
		if it.Width > 0 && it.Height > 0 {
			dims = fmt.Sprintf("%d×%d · %s", it.Width, it.Height, it.Extension)
		} else {
			dims = it.Extension
		}
		counter = fmt.Sprintf("%d / %d", idx+1, len(items))
		if hasMoreItems {
			counter = fmt.Sprintf("%d / %d+", idx+1, len(items))
		}
	}
	key := fmt.Sprintf("%d|%s|%s|%s|%s|%s|%s|%s|%s|%t", idx, title, counter, spacingMode, angleMode, glassMode, hoverLiftMode, transitionMode, preloadMode, autoCrop)
	if !force && key == lastSidebarKey {
		sidebarDirty = false
		return
	}
	lastSidebarKey = key
	lastSidebarAt = time.Now()
	sidebarDirty = false

	_ = wasmplugin.UIRenderSidebar(map[string]any{
		"type":    "panel",
		"padding": 12,
		"gap":     12,
		"children": []map[string]any{
			{
				"type":  "sidebarHeader",
				"title": "Album Gallery",
			},
			{
				"type":    "card",
				"padding": 10,
				"gap":     4,
				"children": []map[string]any{
					{
						"type":  "row",
						"align": "between",
						"children": []map[string]any{
							{"type": "text", "text": title, "fontSize": 12, "weight": "semibold"},
							{"type": "badge", "text": counter},
						},
					},
					{"type": "text", "text": dims, "fontSize": 11, "tone": "muted"},
				},
			},
			{"type": "divider"},
			{"type": "text", "text": "LAYOUT", "fontSize": 10, "weight": "semibold", "tone": "faint"},
			{
				"type": "column",
				"gap":  6,
				"children": []map[string]any{
					{"type": "text", "text": "Spacing", "fontSize": 12, "tone": "muted"},
					{
						"type":     "select",
						"actionId": "album.spacing",
						"value":    spacingMode,
						"options": []map[string]any{
							{"value": "compact", "label": "Compact"},
							{"value": "studio", "label": "Studio"},
							{"value": "wide", "label": "Wide"},
						},
					},
					{"type": "text", "text": "Rack Angle", "fontSize": 12, "tone": "muted"},
					{
						"type":     "select",
						"actionId": "album.angle",
						"value":    angleMode,
						"options": []map[string]any{
							{"value": "gentle", "label": "Gentle (-18°)"},
							{"value": "classic", "label": "Classic (-32°)"},
							{"value": "steep", "label": "Steep (-42°)"},
						},
					},
				},
			},
			{"type": "divider"},
			{"type": "text", "text": "APPEARANCE", "fontSize": 10, "weight": "semibold", "tone": "faint"},
			{
				"type": "column",
				"gap":  6,
				"children": []map[string]any{
					{"type": "text", "text": "Acrylic Case", "fontSize": 12, "tone": "muted"},
					{
						"type":     "select",
						"actionId": "album.glass",
						"value":    glassMode,
						"options": []map[string]any{
							{"value": "glossy", "label": "Crystal Clear"},
							{"value": "subtle", "label": "Subtle"},
							{"value": "off", "label": "Off"},
						},
					},
					{
						"type":     "toggle",
						"actionId": "album.autoCrop",
						"text":     "Auto-Crop (1:1)",
						"subtext":  "Center-crop cover art to square",
						"checked":  autoCrop,
					},
				},
			},
			{"type": "divider"},
			{"type": "text", "text": "MOTION", "fontSize": 10, "weight": "semibold", "tone": "faint"},
			{
				"type": "column",
				"gap":  6,
				"children": []map[string]any{
					{"type": "text", "text": "Hover Slide", "fontSize": 12, "tone": "muted"},
					{
						"type":     "select",
						"actionId": "album.hover",
						"value":    hoverLiftMode,
						"options": []map[string]any{
							{"value": "gentle", "label": "Gentle"},
							{"value": "high", "label": "Wide"},
							{"value": "off", "label": "Off"},
						},
					},
					{"type": "text", "text": "Transition Speed", "fontSize": 12, "tone": "muted"},
					{
						"type":     "select",
						"actionId": "album.transition",
						"value":    transitionMode,
						"options": []map[string]any{
							{"value": "snappy", "label": "Snappy"},
							{"value": "normal", "label": "Normal"},
							{"value": "slow", "label": "Slow"},
						},
					},
					{"type": "text", "text": "Preload", "fontSize": 12, "tone": "muted"},
					{
						"type":     "select",
						"actionId": "album.preload",
						"value":    preloadMode,
						"options": []map[string]any{
							{"value": "off", "label": "Off"},
							{"value": "balanced", "label": "Balanced"},
							{"value": "high", "label": "High"},
						},
					},
				},
			},
			{"type": "spacer"},
			{
				"type": "row",
				"gap":  8,
				"children": []map[string]any{
					{"type": "button", "text": "Refresh", "actionId": "album.refresh", "variant": "secondary", "flexGrow": 1},
					{"type": "button", "text": "Reset", "actionId": "album.reset", "variant": "ghost"},
				},
			},
		},
	})
}
