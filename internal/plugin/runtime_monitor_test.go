package plugin

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"bowerbird/core"
)

func TestRuntimeMonitorTracksSessionsAndTeardownOnDisable(t *testing.T) {
	dir := t.TempDir()
	pluginDir := filepath.Join(dir, "live-js")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
		"id": "test.live-js",
		"name": "Live JS",
		"version": "1.0.0",
		"kind": "preview",
		"preview": {"mode": "native", "nativeEntry": "native.js"},
		"extensions": ["png"]
	}`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	script := `export function mount(ctx) {
		const buf = new Array(200).fill("hello-plugin-memory");
		ctx.setStatus("mounted:" + buf.length);
		return { onUnmount() {} };
	}`
	if err := os.WriteFile(filepath.Join(pluginDir, "native.js"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}

	h := NewHost(filepath.Join(dir, "installed"))
	h.SetLocalDirs(dir)
	p, ok := h.Get("test.live-js")
	if !ok {
		t.Fatal("plugin not found")
	}

	closed := make(chan struct{}, 1)
	sess, err := h.StartNativeSession(NativeSessionOptions{
		Plugin: p,
		Entry:  "native.js",
		Item:   core.Item{ID: "i1", Name: "a.png", Extension: "png"},
		OnClose: func() {
			select {
			case closed <- struct{}{}:
			default:
			}
		},
	})
	if err != nil {
		t.Fatalf("StartNativeSession: %v", err)
	}
	defer sess.Close()

	snap := h.RuntimeSnapshot()
	if snap.TotalJSSessions != 1 || snap.RunningPlugins != 1 || snap.StalePlugins != 0 {
		t.Fatalf("unexpected running snapshot: %+v", snap)
	}
	var found *PluginRuntimeStats
	for i := range snap.Plugins {
		if snap.Plugins[i].ID == "test.live-js" {
			found = &snap.Plugins[i]
			break
		}
	}
	if found == nil || !found.Running || found.ActiveJSSessions != 1 || found.CachedJSModules != 1 || found.JSAllocatedBytes <= 0 {
		t.Fatalf("unexpected plugin stats while running: %+v", found)
	}

	h.SetEnabled("test.live-js", false)

	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("expected disabling plugin to immediately close its active JS session")
	}

	after := h.RuntimeSnapshot()
	if after.TotalJSSessions != 0 || after.RunningPlugins != 0 || after.TotalCachedJS != 0 || after.StalePlugins != 0 {
		t.Fatalf("expected clean zero runtime state after disable, got %+v", after)
	}
}

func TestRuntimeMonitorWasmSessionMemoryAndDisableTeardown(t *testing.T) {
	pluginsDir, err := filepath.Abs(filepath.Join("..", "..", "plugins"))
	if err != nil {
		t.Fatal(err)
	}
	wasmPath := filepath.Join(pluginsDir, "svg-preview", "plugin.wasm")
	if _, err := os.Stat(wasmPath); err != nil {
		t.Skip("svg-preview plugin.wasm not built")
	}

	h := NewHost(t.TempDir())
	h.SetLocalDirs(pluginsDir)
	p, ok := h.Get("official.svg-preview")
	if !ok {
		t.Fatal("official.svg-preview not found")
	}

	closed := make(chan struct{}, 1)
	sess, err := h.StartWasmNativeSession(WasmNativeSessionOptions{
		Plugin: p,
		Entry:  p.Manifest.Preview.NativeEntry,
		Item:   core.Item{ID: "svg1", Name: "x.svg", Extension: "svg"},
		OnClose: func() {
			select {
			case closed <- struct{}{}:
			default:
			}
		},
	})
	if err != nil {
		t.Fatalf("StartWasmNativeSession: %v", err)
	}
	defer sess.Close()

	deadline := time.Now().Add(5 * time.Second)
	var mem uint64
	for time.Now().Before(deadline) {
		mem = sess.MemoryBytes()
		if mem > 0 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if mem == 0 {
		t.Fatal("expected non-zero Wasm linear memory while session is active")
	}

	snap := h.RuntimeSnapshot()
	if snap.TotalWasmSessions != 1 || snap.TotalWasmLinear == 0 || snap.TotalCachedWasm == 0 {
		t.Fatalf("unexpected wasm snapshot: %+v", snap)
	}

	h.SetEnabled("official.svg-preview", false)

	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("expected disabling wasm plugin to close its active session")
	}

	after := h.RuntimeSnapshot()
	if after.TotalWasmSessions != 0 || after.TotalWasmLinear != 0 || after.StalePlugins != 0 {
		t.Fatalf("expected clean wasm state after disable, got %+v", after)
	}
}

func TestStopPluginSessionsKeepsCachesAndRecordsSpans(t *testing.T) {
	dir := t.TempDir()
	pluginDir := filepath.Join(dir, "keep-cache")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
		"id": "test.keep-cache",
		"name": "Keep Cache",
		"version": "1.0.0",
		"kind": "preview",
		"preview": {"mode": "native", "nativeEntry": "native.js"},
		"extensions": ["png"]
	}`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	script := `export function mount(ctx) {
		ctx.setStatus("ready");
		return { onFrame() {}, onUnmount() {} };
	}`
	if err := os.WriteFile(filepath.Join(pluginDir, "native.js"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}

	h := NewHost(filepath.Join(dir, "installed"))
	h.SetLocalDirs(dir)
	p, ok := h.Get("test.keep-cache")
	if !ok {
		t.Fatal("plugin not found")
	}

	s1, err := h.StartNativeSession(NativeSessionOptions{
		Plugin: p,
		Entry:  "native.js",
		Item:   core.Item{ID: "i1", Name: "a.png", Extension: "png"},
	})
	if err != nil {
		t.Fatalf("StartNativeSession s1: %v", err)
	}
	defer s1.Close()

	s2, err := h.StartNativeSession(NativeSessionOptions{
		Plugin: p,
		Entry:  "native.js",
		Item:   core.Item{ID: "i2", Name: "b.png", Extension: "png"},
	})
	if err != nil {
		t.Fatalf("StartNativeSession s2: %v", err)
	}
	defer s2.Close()

	snap := h.RuntimeSnapshot()
	if snap.TotalJSSessions != 2 {
		t.Fatalf("expected 2 active sessions, got %d", snap.TotalJSSessions)
	}
	if len(snap.RecentSpans) == 0 {
		t.Fatal("expected execution spans recorded on mount")
	}

	var firstSessID string
	for _, pl := range snap.Plugins {
		if pl.ID == "test.keep-cache" && len(pl.Sessions) > 0 {
			firstSessID = pl.Sessions[0].ID
			break
		}
	}
	if firstSessID == "" {
		t.Fatal("expected non-empty session ID")
	}
	if !h.StopSession("test.keep-cache", firstSessID) {
		t.Fatalf("expected StopSession(%q) to succeed", firstSessID)
	}

	mid := h.RuntimeSnapshot()
	if mid.TotalJSSessions != 1 || mid.TotalCachedJS != 1 {
		t.Fatalf("expected 1 session and 1 cached module after single stop, got sess=%d cache=%d", mid.TotalJSSessions, mid.TotalCachedJS)
	}

	res := h.StopPluginSessions("test.keep-cache")
	if res.ClosedJSSessions != 1 || res.EvictedJSModules != 0 {
		t.Fatalf("expected StopPluginSessions to close 1 session and evict 0 modules, got %+v", res)
	}

	afterStop := h.RuntimeSnapshot()
	if afterStop.TotalJSSessions != 0 || afterStop.TotalCachedJS != 1 {
		t.Fatalf("expected 0 sessions and cache retained after StopPluginSessions, got sess=%d cache=%d", afterStop.TotalJSSessions, afterStop.TotalCachedJS)
	}
	if !h.IsEnabled("test.keep-cache") {
		t.Fatal("StopPluginSessions must not disable the plugin")
	}

	fullRes := h.StopPlugin("test.keep-cache")
	if fullRes.EvictedJSModules != 1 {
		t.Fatalf("expected StopPlugin to evict 1 cached module, got %+v", fullRes)
	}
	afterUnload := h.RuntimeSnapshot()
	if afterUnload.TotalCachedJS != 0 {
		t.Fatalf("expected 0 cached modules after StopPlugin, got %d", afterUnload.TotalCachedJS)
	}
}
