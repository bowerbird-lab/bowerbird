package nsapp

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"testing"

	"bowerbird/core"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestShuffleRouletteFilterPinAndReset(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "ShuffleLab"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	sampleDir := t.TempDir()
	paths := make([]string, 0, 6)
	for i := range 6 {
		p := writeTestPNG(t, sampleDir, fmt.Sprintf("img_%d.png", i), 64, 64, color.RGBA{
			R: uint8(40 + i*35),
			G: uint8(90 + i*20),
			B: uint8(200 - i*25),
			A: 255,
		})
		paths = append(paths, p)
	}
	if _, err := svc.ImportFiles(paths); err != nil {
		t.Fatalf("ImportFiles: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)
	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1280, 820))
	ws.RefreshAll()
	app.Settle()

	origIDs := make([]string, 0, len(ws.items.Get()))
	for _, it := range ws.items.Get() {
		origIDs = append(origIDs, it.ID)
	}
	if len(origIDs) != 6 {
		t.Fatalf("expected 6 items, got %d", len(origIDs))
	}

	if app.Exists("id:rail-shuffle-dial-btn") {
		t.Fatal("expected shuffle dial button hidden when setting is off")
	}

	ws.SavePrefs(func(p *Prefs) { p.ShuffleRouletteEnabled = true })
	app.Settle()

	app.Press("id:rail-shuffle-dial-btn")
	app.Settle()
	app.Find("id:shuffle-dial-knob")
	if fx := app.Find("id:shuffle-dial-shader").Shader; fx == nil || !fx.WGSL {
		t.Fatal("expected WGSL motion blur shader mounted on shuffle dial")
	}
	if app.Exists("id:shuffle-dial-pointer-shader") {
		t.Fatal("expected single ShaderEffect to avoid shared emptyEffectMask collision")
	}

	if app.Exists("id:shuffle-count-btn") {
		t.Fatal("expected no UI count limit button on shuffle dial")
	}

	app.Press("id:shuffle-dial-knob")
	app.Settle()

	if app.Exists("id:shuffle-winner-overlay") {
		t.Fatal("expected no popup overlay")
	}
	app.Find("id:shuffle-result-bar")

	winners := ws.shuffleWinnerItems.Get()
	if len(winners) != len(origIDs) {
		t.Fatalf("expected all %d items reordered, got %d", len(origIDs), len(winners))
	}
	reordered := ws.items.Get()
	if len(reordered) != len(origIDs) {
		t.Fatalf("expected full canvas of %d items, got %d", len(origIDs), len(reordered))
	}
	if reordered[0].ID == origIDs[0] {
		t.Fatalf("expected first item to change after shuffle, still %s", reordered[0].ID)
	}
	for i, w := range winners {
		if reordered[i].ID != w.ID {
			t.Fatalf("reordered item %d = %s, want %s", i, reordered[i].ID, w.ID)
		}
		if !slices.Contains(origIDs, reordered[i].ID) {
			t.Fatalf("unexpected item %s in reordered canvas", reordered[i].ID)
		}
	}

	app.Press("id:shuffle-bar-clear-btn")
	app.Settle()

	if app.Exists("id:shuffle-result-bar") {
		t.Fatal("expected result bar dismissed after close")
	}
	restored := ws.items.Get()
	for i := range origIDs {
		if restored[i].ID != origIDs[i] {
			t.Fatalf("original order mismatch at %d: got %s want %s", i, restored[i].ID, origIDs[i])
		}
	}

	app.Press("id:shuffle-dial-close-btn")
	app.Settle()
	if app.Exists("id:shuffle-dial-overlay") {
		t.Fatal("expected dial overlay closed after pressing close button")
	}
}

func TestDialLandingSettlesAtRestSmoothly(t *testing.T) {
	for _, spec := range []dialLayerSpec{dialWheelLayer, dialPointerLayer} {
		for i := range 200 {
			now := 0.2 + float64(i)*0.013
			base := dialRestAngle + float64(i%7)*0.37
			m := newDialLayerMotion(spec, base).land(now)
			if m.stopAt < now {
				t.Fatalf("landing starts in the past: stopAt=%v now=%v", m.stopAt, now)
			}
			cruise := newDialLayerMotion(spec, base)
			if d := math.Abs(m.angle(now) - cruise.angle(now)); d > 1e-9 {
				t.Fatalf("landing jumps the angle by %v at now=%v", d, now)
			}
			if d := math.Abs(m.angle(m.stopAt) - cruise.angle(m.stopAt)); d > 1e-9 {
				t.Fatalf("decel start jumps the angle by %v", d)
			}
			if d := math.Abs(cruise.angle(spec.enter-1e-9) - cruise.angle(spec.enter)); d > 1e-6 {
				t.Fatalf("spin-up jumps the angle by %v", d)
			}
			rest := math.Mod(m.angle(m.end())-dialRestAngle, 2*math.Pi)
			if rest > math.Pi {
				rest -= 2 * math.Pi
			}
			if math.Abs(rest) > 1e-9 {
				t.Fatalf("layer settles %v rad away from rest", rest)
			}
			prevV := spec.omega
			const steps = 400
			for k := 1; k <= steps; k++ {
				a := m.stopAt + m.spec.exit*float64(k-1)/steps
				b := m.stopAt + m.spec.exit*float64(k)/steps
				v := (m.angle(b) - m.angle(a)) / (b - a)
				if v < -1e-6 || v > prevV+1e-6 {
					t.Fatalf("landing velocity not monotone: %v after %v", v, prevV)
				}
				prevV = v
			}
			if now >= spec.enter && math.Abs(m.end()-now-dialLandLead-dialPhaseSeconds) > 1e-9 {
				t.Fatalf("landing should take exactly %v s, took %v s", dialPhaseSeconds, m.end()-now)
			}
			if m.glide < 0 || m.glide > 0.55 || m.brakeK < -1 || m.brakeK > 2 {
				t.Fatalf("landing profile out of range: glide=%v k=%v", m.glide, m.brakeK)
			}
		}
	}
}
