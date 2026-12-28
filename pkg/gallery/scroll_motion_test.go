package gallery

import (
	"math"
	"testing"
	"time"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

func TestScrollMotionSlowFastJumpAndHysteresisSettle(t *testing.T) {
	settled := make(chan uint64, 4)
	m := newScrollMotion(func(fn func()) { fn() }, func(gen uint64) {
		settled <- gen
	})
	defer m.Dispose()

	now := time.Now()
	for i := range 20 {
		now = now.Add(16 * time.Millisecond)
		if entered := m.Observe(16, 0.016, 800, now); entered {
			t.Fatalf("slow scroll step %d unexpectedly entered throttle", i)
		}
		if m.Throttled() || m.State() != scrollSlow {
			t.Fatalf("slow scroll step %d state=%d throttled=%v, want scrollSlow", i, m.State(), m.Throttled())
		}
	}

	enteredFast := false
	for range 8 {
		now = now.Add(16 * time.Millisecond)
		if m.Observe(60, 0.016, 800, now) {
			enteredFast = true
		}
	}
	if !enteredFast || !m.Throttled() || m.State() != scrollFast {
		t.Fatalf("expected sustained fast scroll to enter scrollFast, entered=%v state=%d throttled=%v", enteredFast, m.State(), m.Throttled())
	}

	now = now.Add(16 * time.Millisecond)
	m.Observe(24, 0.016, 800, now)
	if !m.Throttled() {
		t.Fatalf("expected mid-speed hysteresis band to stay throttled")
	}

	for range 5 {
		now = now.Add(16 * time.Millisecond)
		m.Observe(4, 0.016, 800, now)
	}
	select {
	case <-settled:
	case <-time.After(400 * time.Millisecond):
		t.Fatal("expected settle callback after deceleration")
	}
	if m.Throttled() || m.State() != scrollIdle {
		t.Fatalf("expected idle after settle, state=%d throttled=%v", m.State(), m.Throttled())
	}

	now = now.Add(16 * time.Millisecond)
	if !m.Observe(900, 0.016, 800, now) || m.State() != scrollJump || !m.Throttled() {
		t.Fatalf("expected big delta to immediately enter scrollJump, state=%d throttled=%v", m.State(), m.Throttled())
	}
	select {
	case <-settled:
	case <-time.After(400 * time.Millisecond):
		t.Fatal("expected jump settle callback")
	}
}

func TestScrollMotionScrubbingWaitsForReleaseAndSettle(t *testing.T) {
	settled := make(chan struct{}, 2)
	m := newScrollMotion(func(fn func()) { fn() }, func(uint64) {
		settled <- struct{}{}
	})
	defer m.Dispose()

	entered, _ := m.SetScrubbing(true)
	if !entered || m.State() != scrollJump || !m.Throttled() {
		t.Fatalf("expected scrubbing to enter scrollJump")
	}
	select {
	case <-settled:
		t.Fatal("should not settle while scrubbing")
	case <-time.After(150 * time.Millisecond):
	}
	_, armed := m.SetScrubbing(false)
	if !armed {
		t.Fatal("expected settle armed on scrubbing release")
	}
	select {
	case <-settled:
	case <-time.After(400 * time.Millisecond):
		t.Fatal("expected settle after scrubbing release")
	}
}

func TestLoadedPathLRUAndDominantColorParsing(t *testing.T) {
	c := newLoadedPathLRU(2)
	c.Add("a")
	c.Add("b")
	if !c.Has("a") {
		t.Fatal("expected a in cache")
	}
	c.Add("c")
	if !c.Has("a") || c.Has("b") || !c.Has("c") {
		t.Fatalf("unexpected LRU eviction: a=%v b=%v c=%v", c.Has("a"), c.Has("b"), c.Has("c"))
	}

	r, g, b, ok := parseHexColorRGB("#ff8000")
	if !ok || math.Abs(float64(r-1.0)) > 1e-3 || math.Abs(float64(g-128.0/255.0)) > 1e-3 || math.Abs(float64(b)) > 1e-3 {
		t.Fatalf("unexpected parseHexColorRGB(#ff8000) = (%v,%v,%v,%v)", r, g, b, ok)
	}
	if _, _, _, ok := parseHexColorRGB("#0f8"); !ok {
		t.Fatal("expected 3-digit hex supported")
	}
	if _, _, _, ok := parseHexColorRGB("invalid"); ok {
		t.Fatal("expected invalid hex rejected")
	}
	if col, ok := parseDominantColor("#336699"); !ok || col == 0 {
		t.Fatalf("unexpected parseDominantColor result: col=%v ok=%v", col, ok)
	}
}

func TestNeedsFileIconPlaceholderSkipsUnhydrated(t *testing.T) {
	if needsFileIconPlaceholder("", "", false) {
		t.Fatal("expected unhydrated node without mediaKind not to show file icon")
	}
	if needsFileIconPlaceholder("", "image", false) {
		t.Fatal("expected image node not to show file icon")
	}
	if needsFileIconPlaceholder("", "video", true) {
		t.Fatal("expected node with thumbnail not to show file icon")
	}
	if !needsFileIconPlaceholder("", "document", false) {
		t.Fatal("expected hydrated document without thumbnail to show file icon")
	}
}

func TestBlendDominantPlaceholderColor(t *testing.T) {
	r, g, b := blendRGB(1, 0, 0, 0, 0, 1, dominantPlaceholderAlpha)
	if math.Abs(float64(r-0.5)) > 1e-4 || math.Abs(float64(g)) > 1e-4 || math.Abs(float64(b-0.5)) > 1e-4 {
		t.Fatalf("unexpected blendRGB = (%v,%v,%v), want (0.5,0,0.5)", r, g, b)
	}
	got := blendColor(parseColorMust(t, "#FF0000"), parseColorMust(t, "#000000"), dominantPlaceholderAlpha)
	gr, gg, gb := colorRGBFloat(got)
	if math.Abs(float64(gr-0.5)) > 0.01 || gg != 0 || gb != 0 {
		t.Fatalf("unexpected blendColor = (%v,%v,%v), want (~0.5,0,0)", gr, gg, gb)
	}
}

func parseColorMust(t *testing.T, hex string) nsgocore.Color {
	t.Helper()
	c, ok := parseDominantColor(hex)
	if !ok {
		t.Fatalf("invalid color %q", hex)
	}
	return c
}
