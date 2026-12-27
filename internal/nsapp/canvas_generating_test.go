package nsapp

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"bowerbird/core"
	"bowerbird/internal/i18n"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

func TestBuildASCIIFieldFromImage_MapsDarkAndLightRegions(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			if x < 32 {
				img.Set(x, y, color.RGBA{R: 10, G: 10, B: 10, A: 255})
			} else {
				img.Set(x, y, color.RGBA{R: 250, G: 250, B: 250, A: 255})
			}
		}
	}

	field := buildASCIIFieldFromImage(img, 16, 16)
	if field == nil {
		t.Fatalf("expected non-nil ascii density field")
	}
	darkVal := field.sample(0.15, 0.5)
	lightVal := field.sample(0.85, 0.5)
	if darkVal <= 0.8 {
		t.Fatalf("expected dark half density > 0.8, got %v", darkVal)
	}
	if lightVal >= 0.2 {
		t.Fatalf("expected light half density < 0.2, got %v", lightVal)
	}
}

func TestLoadASCIIFieldFromImage_DecodesPNG(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ref.png")
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			if y >= 16 {
				img.Set(x, y, color.RGBA{R: 0, G: 0, B: 0, A: 255})
			} else {
				img.Set(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
			}
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create png: %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatalf("encode png: %v", err)
	}
	_ = f.Close()

	field, err := loadASCIIFieldFromImage(path)
	if err != nil {
		t.Fatalf("loadASCIIFieldFromImage: %v", err)
	}
	if top, bot := field.sample(0.5, 0.15), field.sample(0.5, 0.85); bot <= top+0.6 {
		t.Fatalf("expected bottom dark density (%v) >> top light density (%v)", bot, top)
	}
}

func TestResolveFirstGeneratingRefItemID(t *testing.T) {
	eng := &CanvasEngine{
		nodes: []core.CanvasNode{
			{ID: "img1", Kind: core.CanvasNodeKindItem, ItemID: "item-img-1", MediaType: "image"},
			{ID: "sub1", Kind: core.CanvasNodeKindSubject, SubjectItemIDs: []string{"item-sub-1", "item-sub-2"}},
		},
		nodeIndex: map[string]int{
			"img1": 0,
			"sub1": 1,
		},
	}

	if got := resolveFirstGeneratingRefItemID(eng, core.CanvasNode{RefNodeIDs: []string{"img1", "sub1"}}); got != "item-img-1" {
		t.Fatalf("from RefNodeIDs image = %q, want item-img-1", got)
	}
	if got := resolveFirstGeneratingRefItemID(eng, core.CanvasNode{RefNodeID: "sub1"}); got != "item-sub-1" {
		t.Fatalf("from RefNodeID subject = %q, want item-sub-1", got)
	}
	if got := resolveFirstGeneratingRefItemID(eng, core.CanvasNode{RefItemIDs: []string{"item-direct-1"}}); got != "item-direct-1" {
		t.Fatalf("from RefItemIDs = %q, want item-direct-1", got)
	}
	if got := resolveFirstGeneratingRefItemID(eng, core.CanvasNode{}); got != "" {
		t.Fatalf("from empty refs = %q, want empty", got)
	}
}

func TestGeneratingASCIINode_MotionModeAndDispersion(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)
	updateSettingsPrefs(host, ws, func(p *Prefs) { p.MotionMode = MotionEnabled })

	key := canvasNodeContentKey{
		id:     "ai_test_1",
		kind:   core.CanvasNodeKindAI,
		status: core.CanvasNodeStatusGenerating,
		prompt: "neon cyber cat",
		nodeW:  320,
		nodeH:  320,
	}

	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		colors := ui.ColorsOf(cx)
		return nsgocore.View{
			Style: nsgocore.Style{
				Width:  nsgocore.Pt(320),
				Height: nsgocore.Pt(320),
			},
			Children: []nsgocore.Node{
				renderCanvasGeneratingNode(cx, ws, colors, key),
			},
		}
	}, nsgotest.Size(360, 360))
	app.Settle()

	c1 := app.Find("id:canvas-generating-ascii-ai_test_1")
	if c1 == nil || len(c1.Ops) == 0 {
		t.Fatalf("expected generating ASCII canvas ops")
	}

	var hasRed, hasGreen, hasBlue, hasScale bool
	for _, op := range c1.Ops {
		if op.Kind == nsgocore.DrawScale {
			hasScale = true
		}
		if op.Kind == nsgocore.DrawFillColor {
			r, g, b, _ := colorToRGBAf(op.Color)
			if r > 0.85 && g < 0.4 && b < 0.5 {
				hasRed = true
			}
			if g > 0.65 && r < 0.3 && b > 0.35 && b < 0.65 {
				hasGreen = true
			}
			if b > 0.85 && r < 0.3 && g > 0.35 && g < 0.65 {
				hasBlue = true
			}
		}
	}
	if !hasScale {
		t.Fatalf("expected full-bleed DrawScale op to lock ASCII grid to card frame")
	}
	if !hasRed || !hasGreen || !hasBlue {
		t.Fatalf("expected RGB chromatic dispersion colors in canvas ops, got red=%v green=%v blue=%v", hasRed, hasGreen, hasBlue)
	}

	ops1 := c1.Ops
	app.Advance(240 * time.Millisecond)
	c2 := app.Find("id:canvas-generating-ascii-ai_test_1")
	if c2 == nil || len(c2.Ops) == 0 {
		t.Fatalf("expected generating ASCII canvas ops after advance")
	}
	if reflect.DeepEqual(ops1, c2.Ops) {
		t.Fatalf("expected generating ASCII canvas ops to animate when MotionEnabled")
	}

	updateSettingsPrefs(host, ws, func(p *Prefs) { p.MotionMode = MotionReduced })
	app.Settle()
	reduced1 := app.Find("id:canvas-generating-ascii-ai_test_1")
	if reduced1 == nil || len(reduced1.Ops) == 0 {
		t.Fatalf("expected generating ASCII canvas ops in MotionReduced")
	}
	reducedOps := reduced1.Ops
	app.Advance(240 * time.Millisecond)
	reduced2 := app.Find("id:canvas-generating-ascii-ai_test_1")
	if reduced2 == nil || len(reduced2.Ops) == 0 {
		t.Fatalf("expected generating ASCII canvas ops after advance in MotionReduced")
	}
	if !reflect.DeepEqual(reducedOps, reduced2.Ops) {
		t.Fatalf("expected generating ASCII canvas to remain static when MotionReduced")
	}
}

func TestGeneratingNodeTitleAndTopDownRipple(t *testing.T) {
	tr := i18n.New("zh")

	upscaleNode := core.CanvasNode{
		ID:        "ai_up",
		Kind:      core.CanvasNodeKindAI,
		Status:    core.CanvasNodeStatusGenerating,
		Operation: core.AIImageOpUpscale,
		Prompt:    tr.T("canvas.opUpscale"),
	}
	if !isLabeledCanvasNode(upscaleNode) {
		t.Fatalf("expected generating node to be included in labeled nodes")
	}
	if got := formatGeneratingNodeTitle(tr, upscaleNode); got != "正在生成… · 超清" {
		t.Fatalf("upscale title = %q, want %q", got, "正在生成… · 超清")
	}

	editNode := core.CanvasNode{
		ID:        "ai_edit",
		Kind:      core.CanvasNodeKindAI,
		Status:    core.CanvasNodeStatusGenerating,
		Operation: core.AIImageOpEdit,
		Prompt:    "赛博朋克风格",
	}
	if got := formatGeneratingNodeTitle(tr, editNode); got != "正在生成… · 智能改图 · 赛博朋克风格" {
		t.Fatalf("edit title = %q, want %q", got, "正在生成… · 智能改图 · 赛博朋克风格")
	}

	_, envTopEarly := evalTopDownWaterRipple(0.5, 0.1, 0.65)
	_, envBotEarly := evalTopDownWaterRipple(0.5, 0.9, 0.65)
	if envTopEarly <= envBotEarly {
		t.Fatalf("expected early ripple stronger near top (%v) than bottom (%v)", envTopEarly, envBotEarly)
	}

	_, envTopLate := evalTopDownWaterRipple(0.5, 0.1, 2.05)
	_, envBotLate := evalTopDownWaterRipple(0.5, 0.9, 2.05)
	if envBotLate <= envTopLate {
		t.Fatalf("expected later ripple stronger near bottom (%v) than top (%v)", envBotLate, envTopLate)
	}
}

func TestASCIIFieldCoverCrop_16x9To9x16(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 160, 90))
	for y := 0; y < 90; y++ {
		for x := 0; x < 160; x++ {
			if x >= 55 && x < 105 {
				img.Set(x, y, color.RGBA{R: 10, G: 10, B: 10, A: 255})
			} else {
				img.Set(x, y, color.RGBA{R: 250, G: 250, B: 250, A: 255})
			}
		}
	}
	field := buildASCIIFieldFromImage(img, 32, 32)
	if field == nil {
		t.Fatalf("expected non-nil field")
	}
	leftEdgeIn9x16 := field.sampleCover(0.05, 0.5, 9.0/16.0)
	if leftEdgeIn9x16 < 0.7 {
		t.Fatalf("expected 16:9->9:16 cover crop to sample center dark band at u=0.05, got %v", leftEdgeIn9x16)
	}
}

func TestHostAISettingsRevUpdatesOnSave(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)

	var revSeen int
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		host.BindScope(cx)
		return nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
			revSeen = host.AISettingsRev()
			return nsgocore.View{}
		})
	}, nsgotest.Size(200, 100))
	app.Settle()

	before := revSeen
	if err := svc.SetAIImageSettings(core.AIImageSettings{
		BaseURL: "https://example.com/v1",
		APIKey:  "k",
		Model:   "gpt-image-1.5",
		Models:  []string{"gpt-image-1.5", "gemini-3-pro-image-preview"},
	}); err != nil {
		t.Fatalf("SetAIImageSettings: %v", err)
	}
	app.Settle()

	if revSeen <= before {
		t.Fatalf("expected AISettingsRev to increment reactively after SetAIImageSettings (before=%d, after=%d)", before, revSeen)
	}
}

func TestInferClosestAspectRatio(t *testing.T) {
	cases := []struct {
		w, h float64
		want string
	}{
		{1920, 1080, "16:9"},
		{1080, 1920, "9:16"},
		{1200, 900, "4:3"},
		{900, 1200, "3:4"},
		{1024, 1024, "1:1"},
	}
	for _, tc := range cases {
		if got := inferClosestAspectRatio(tc.w, tc.h); got != tc.want {
			t.Fatalf("inferClosestAspectRatio(%v, %v) = %q, want %q", tc.w, tc.h, got, tc.want)
		}
	}
}
