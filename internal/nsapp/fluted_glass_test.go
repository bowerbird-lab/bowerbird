package nsapp

import (
	"math"
	"testing"
	"time"

	"bowerbird/core"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestFlutedGlassWGSLCompiles(t *testing.T) {
	prog, err := nsgocore.CompileWGSL(flutedGlassWGSL)
	if err != nil {
		t.Fatalf("CompileWGSL failed: %v", err)
	}
	if prog == nil {
		t.Fatal("expected non-nil shader program")
	}
	required := []string{
		"prevBase", "prevPrimary", "prevSecondary", "prevAccent",
		"nextBase", "nextPrimary", "nextSecondary", "nextAccent",
		"prevParams", "nextParams", "modes", "focus",
	}
	for _, name := range required {
		if !prog.HasUniform(name) {
			t.Errorf("shader missing required uniform %q", name)
		}
	}
}

func TestSetupPresetForStepProgression(t *testing.T) {
	if got := setupPresetForStep(setupStepStart, true).ID; got != "ember" {
		t.Fatalf("dark start preset = %q, want ember", got)
	}
	if got := setupPresetForStep(setupStepCreate, true).ID; got != "dusk" {
		t.Fatalf("dark create preset = %q, want dusk", got)
	}
	if got := setupPresetForStep(setupStepOpening, true).ID; got != "night" {
		t.Fatalf("dark opening preset = %q, want night", got)
	}
	if got := setupPresetForStep(setupStepStart, false).ID; got != "tide" {
		t.Fatalf("light start preset = %q, want tide", got)
	}
	if got := setupPresetForStep(setupStepCreate, false).ID; got != "moss" {
		t.Fatalf("light create preset = %q, want moss", got)
	}
	if got := setupPresetForStep(setupStepOpening, false).ID; got != "mist" {
		t.Fatalf("light opening preset = %q, want mist", got)
	}
}

func TestSetupViewBorderlessStepFlow(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	enableLocalTestPlugins(t, host, "image-preview")
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1024, 680), nsgotest.ManualFrames())
	app.Find("id:setup-view")
	app.Find("id:setup-arch-layer")
	for _, c := range setupArchCards {
		app.Find("id:setup-arch-card-" + c.id)
		app.Find("id:setup-fluted-card-" + c.id)
	}
	app.Find("id:setup-step-start")
	app.Find("id:setup-create-btn")
	app.Find("id:setup-open-btn")
	for _, forbidden := range []string{
		"id:setup-preset-deck",
		"id:setup-customize-btn",
		"id:setup-customize-panel",
		"id:setup-motion-btn",
		"id:setup-dot-ember",
		"id:setup-preset-ember",
	} {
		if app.Exists(forbidden) {
			t.Fatalf("expected %s to be removed from setup view", forbidden)
		}
	}
	assertNoRawI18nKeys(t, "SetupView(start-en)", app.Texts())

	t.Logf("t=0ms heroArm=%v typeArm=%v", app.Animated("id:setup-arch-arm-hero").Opacity, app.Animated("id:setup-arch-arm-type").Transform.Rotate)
	if app.Animated("id:setup-arch-arm-hero").Opacity > 0.05 {
		t.Fatalf("expected hero arm to start near opacity 0, got %v", app.Animated("id:setup-arch-arm-hero").Opacity)
	}
	if math.Abs(float64(app.Animated("id:setup-arch-arm-type").Transform.Rotate-setupDeckAngle)) > 1 {
		t.Fatalf("expected type arm to start stacked at deck angle %v, got %v", setupDeckAngle, app.Animated("id:setup-arch-arm-type").Transform.Rotate)
	}
	app.Advance(140 * time.Millisecond)
	rightOp := app.Animated("id:setup-arch-arm-audio").Opacity
	leftOp := app.Animated("id:setup-arch-arm-film").Opacity
	if rightOp <= leftOp {
		t.Fatalf("expected rightmost card (audio=%v) to deal before leftmost card (film=%v)", rightOp, leftOp)
	}
	app.Advance(1600 * time.Millisecond)
	heroCardStyle := app.Animated("id:setup-arch-card-hero")
	if heroCardStyle.BorderWidth != 0 {
		t.Fatalf("expected borderless arch card, got BorderWidth=%v", heroCardStyle.BorderWidth)
	}
	if app.Animated("id:setup-arch-arm-hero").Opacity < 0.98 {
		t.Fatalf("expected setup-arch-arm-hero opacity >= 0.98 after entrance, got %v", app.Animated("id:setup-arch-arm-hero").Opacity)
	}
	startStyle := app.Animated("id:setup-step-start")
	if startStyle.Opacity < 0.98 {
		t.Fatalf("expected setup-step-start opacity >= 0.98 after entrance, got %v", startStyle.Opacity)
	}
	typeArm := app.Animated("id:setup-arch-arm-type")
	if math.Abs(float64(typeArm.Transform.Rotate-(-73.5))) > 2 {
		t.Fatalf("expected setup-arch-arm-type rotate near -73.5, got %v", typeArm.Transform.Rotate)
	}

	app.Press("id:setup-create-btn")
	app.Find("id:setup-step-create")
	app.Find("id:setup-create-name-input")
	app.Find("id:setup-create-submit-btn")
	if app.Exists("id:setup-create-dir-btn") {
		t.Fatal("expected setup-create-dir-btn to be removed")
	}
	assertNoRawI18nKeys(t, "SetupView(create-en)", app.Texts())
	app.Advance(1000 * time.Millisecond)
	collected := app.Animated("id:setup-arch-arm-hero")
	if collected.Opacity > 0.05 {
		t.Fatalf("expected hero arm collected to right deck on create step, got opacity %v", collected.Opacity)
	}
	if math.Abs(float64(collected.Transform.Rotate-setupDeckAngle)) > 2 {
		t.Fatalf("expected collected hero arm rotated back to deck angle %v, got %v", setupDeckAngle, collected.Transform.Rotate)
	}
	if op := app.Animated("id:setup-step-create").Opacity; op < 0.95 {
		t.Fatalf("expected create form faded in smoothly, got %v", op)
	}

	app.Clear("id:setup-create-name-input")
	app.Press("id:setup-create-submit-btn")
	app.Find("id:setup-error-text")

	app.Press("id:setup-back-btn")
	app.Find("id:setup-step-start")
	app.Advance(1600 * time.Millisecond)
	dealtBack := app.Animated("id:setup-arch-arm-hero")
	if dealtBack.Opacity < 0.95 {
		t.Fatalf("expected hero arm fanned back on start step, got %v", dealtBack.Opacity)
	}
	if math.Abs(float64(dealtBack.Transform.Rotate)) > 2 {
		t.Fatalf("expected hero arm rotate back near 0 on start step, got %v", dealtBack.Transform.Rotate)
	}
}

func TestSetupViewStepFlowZHNoRawKeys(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	if err := svc.SetLanguage("zh"); err != nil {
		t.Fatalf("SetLanguage: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1024, 680))
	app.Find("id:setup-view")
	assertNoRawI18nKeys(t, "SetupView(start-zh)", app.Texts())
	app.Press("id:setup-create-btn")
	app.Find("id:setup-step-create")
	assertNoRawI18nKeys(t, "SetupView(create-zh)", app.Texts())
}
