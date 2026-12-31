package plugin

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"bowerbird/core"
)

func TestGlobalStorageImmediatePersistenceAndLifecycle(t *testing.T) {
	root := t.TempDir()
	baseDir := filepath.Join(root, "plugins")
	h := NewHost(baseDir)

	if err := h.StorageSet("example.store", "theme", "solar", nil); err != nil {
		t.Fatalf("StorageSet: %v", err)
	}
	if err := h.StorageSetMany("example.store", map[string]string{
		"ui:a": "1",
		"ui:b": "2",
		"misc": "3",
	}, nil); err != nil {
		t.Fatalf("StorageSetMany: %v", err)
	}

	canonical := filepath.Join(root, "plugin-data", "example.store", "storage.json")
	if _, err := os.Stat(canonical); err != nil {
		t.Fatalf("expected immediate storage file at %s: %v", canonical, err)
	}

	h2 := NewHost(baseDir)
	val, ok, err := h2.StorageGet("example.store", "theme")
	if err != nil || !ok || val != "solar" {
		t.Fatalf("reloaded StorageGet = (%q, %v, %v), want (solar, true, nil)", val, ok, err)
	}
	keys, err := h2.StorageKeys("example.store", "ui:")
	if err != nil || !reflect.DeepEqual(keys, []string{"ui:a", "ui:b"}) {
		t.Fatalf("StorageKeys(ui:) = (%v, %v), want [ui:a ui:b]", keys, err)
	}
	all, err := h2.StorageGetAll("example.store", "ui:")
	if err != nil || !reflect.DeepEqual(all, map[string]string{"ui:a": "1", "ui:b": "2"}) {
		t.Fatalf("StorageGetAll(ui:) = (%v, %v)", all, err)
	}
	if err := h2.StorageRemove("example.store", "ui:a", nil); err != nil {
		t.Fatalf("StorageRemove: %v", err)
	}
	if err := h2.StorageClear("example.store", "ui:", nil); err != nil {
		t.Fatalf("StorageClear: %v", err)
	}
	rem, err := h2.StorageKeys("example.store", "")
	if err != nil || !reflect.DeepEqual(rem, []string{"misc", "theme"}) {
		t.Fatalf("remaining keys = (%v, %v), want [misc theme]", rem, err)
	}

	if err := h2.StorageSet("example.store", "bad\nkey", "x", nil); err == nil {
		t.Fatal("expected invalid control-char key error")
	}
	if err := h2.StorageSet("example.store", strings.Repeat("k", maxStorageKeyLen+1), "x", nil); err == nil {
		t.Fatal("expected oversized key error")
	}
	if err := h2.StorageSet("example.store", "big", strings.Repeat("v", maxStorageValueBytes+1), nil); err == nil {
		t.Fatal("expected oversized value error")
	}

	h2.RegisterBuiltin(Manifest{
		ID:      "example.store",
		Name:    "Store",
		Version: "1.0.0",
		Preview: PreviewContribution{Mode: "native", NativeEntry: "native.js"},
	})
	if err := h2.Uninstall("example.store"); err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	if _, err := os.Stat(canonical); !os.IsNotExist(err) {
		t.Fatalf("expected canonical storage removed on uninstall, stat err=%v", err)
	}
}

func TestGlobalStorageLegacyMigrationFallback(t *testing.T) {
	root := t.TempDir()
	baseDir := filepath.Join(root, "plugins")
	legacyDir := filepath.Join(root, "plugin-storage")
	if err := os.MkdirAll(legacyDir, 0o755); err != nil {
		t.Fatalf("MkdirAll legacy: %v", err)
	}
	legacyPath := filepath.Join(legacyDir, "example.legacy.json")
	if err := os.WriteFile(legacyPath, []byte(`{"history":"[1,2]"}`), 0o600); err != nil {
		t.Fatalf("WriteFile legacy: %v", err)
	}

	h := NewHost(baseDir)
	val, ok, err := h.StorageGet("example.legacy", "history")
	if err != nil || !ok || val != "[1,2]" {
		t.Fatalf("legacy StorageGet = (%q, %v, %v)", val, ok, err)
	}
	if err := h.StorageSet("example.legacy", "next", "ok", nil); err != nil {
		t.Fatalf("StorageSet after legacy load: %v", err)
	}
	h2 := NewHost(baseDir)
	got, ok, err := h2.StorageGet("example.legacy", "history")
	if err != nil || !ok || got != "[1,2]" {
		t.Fatalf("migrated StorageGet(history) = (%q, %v, %v)", got, ok, err)
	}
	got, ok, err = h2.StorageGet("example.legacy", "next")
	if err != nil || !ok || got != "ok" {
		t.Fatalf("migrated StorageGet(next) = (%q, %v, %v)", got, ok, err)
	}
}

func TestWasmStorageHostCallDispatch(t *testing.T) {
	root := t.TempDir()
	h := NewHost(filepath.Join(root, "plugins"))
	pl := &Plugin{Manifest: Manifest{ID: "example.wasm", Name: "Wasm", Version: "1.0.0"}}
	st := &wasmHostCallState{host: h, plugin: pl, hook: "native"}

	if _, err := dispatchWasmHostCall(context.Background(), st, "storage.set", map[string]any{"key": "mode", "value": "holo"}); err != nil {
		t.Fatalf("storage.set: %v", err)
	}
	res, err := dispatchWasmHostCall(context.Background(), st, "storage.get", map[string]any{"key": "mode"})
	if err != nil || res != "holo" {
		t.Fatalf("storage.get = (%v, %v), want holo", res, err)
	}
	if _, err := dispatchWasmHostCall(context.Background(), st, "storage.setMany", map[string]any{"entries": map[string]any{"p:1": "a", "p:2": "b"}}); err != nil {
		t.Fatalf("storage.setMany: %v", err)
	}
	all, err := dispatchWasmHostCall(context.Background(), st, "storage.getAll", map[string]any{"prefix": "p:"})
	if err != nil || !reflect.DeepEqual(all, map[string]string{"p:1": "a", "p:2": "b"}) {
		t.Fatalf("storage.getAll = (%v, %v)", all, err)
	}
	keys, err := dispatchWasmHostCall(context.Background(), st, "storage.keys", map[string]any{"prefix": "p:"})
	if err != nil || !reflect.DeepEqual(keys, []string{"p:1", "p:2"}) {
		t.Fatalf("storage.keys = (%v, %v)", keys, err)
	}
	if _, err := dispatchWasmHostCall(context.Background(), st, "storage.remove", map[string]any{"key": "p:1"}); err != nil {
		t.Fatalf("storage.remove: %v", err)
	}
	if _, err := dispatchWasmHostCall(context.Background(), st, "storage.clear", map[string]any{"prefix": "p:"}); err != nil {
		t.Fatalf("storage.clear: %v", err)
	}
	res, err = dispatchWasmHostCall(context.Background(), st, "storage.get", map[string]any{"key": "p:2"})
	if err != nil || res != nil {
		t.Fatalf("storage.get after clear = (%v, %v), want nil", res, err)
	}
}

func TestJSAndNativeStorageSharedSyncAndEvents(t *testing.T) {
	root := t.TempDir()
	pluginsDir := filepath.Join(root, "plugins")
	pDir := filepath.Join(pluginsDir, "example.shared")
	if err := os.MkdirAll(pDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	manifest := `{
		"id": "example.shared",
		"name": "Shared",
		"version": "1.0.0",
		"main": "index.js",
		"hooks": ["runAction"],
		"preview": {"mode": "native", "nativeEntry": "native.js"}
	}`
	if err := os.WriteFile(filepath.Join(pDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	indexJS := `export function runAction(input) {
		if (input.id === "write") {
			host.storage.set("hookKey", "hookVal");
			host.storage.setMany({ "h:1": "one", "h:2": "two" });
		}
		return {
			hookKey: host.storage.get("hookKey"),
			nativeKey: host.storage.get("nativeKey"),
			keys: host.storage.keys("h:"),
		};
	}`
	if err := os.WriteFile(filepath.Join(pDir, "index.js"), []byte(indexJS), 0o644); err != nil {
		t.Fatalf("write index.js: %v", err)
	}
	nativeJS := `export async function mount(ctx) {
		await ctx.storage.set("nativeKey", "fromNative");
		await ctx.storage.setJSON("cfg", { spin: "fast", lift: true });
		const cfg = await ctx.storage.getJSON("cfg");
		ctx.setStatus("cfg:" + cfg.spin + ":" + String(cfg.lift));
		return {
			onEvent(ev) {
				if (ev.type === "storageChanged") {
					ctx.setStatus("changed:" + ev.keys.join(","));
				}
			}
		};
	}`
	if err := os.WriteFile(filepath.Join(pDir, "native.js"), []byte(nativeJS), 0o644); err != nil {
		t.Fatalf("write native.js: %v", err)
	}

	h := NewHost(pluginsDir)
	pl, ok := h.Get("example.shared")
	if !ok {
		t.Fatal("plugin not loaded")
	}

	var mu sync.Mutex
	var statuses []string
	sess, err := h.StartNativeSession(NativeSessionOptions{
		Plugin: pl,
		Entry:  "native.js",
		Item:   core.Item{ID: "i1"},
		OnStatus: func(text string) {
			mu.Lock()
			statuses = append(statuses, text)
			mu.Unlock()
		},
	})
	if err != nil {
		t.Fatalf("StartNativeSession: %v", err)
	}
	defer sess.Close()

	waitForStatus := func(want string) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			mu.Lock()
			for _, s := range statuses {
				if s == want {
					mu.Unlock()
					return
				}
			}
			mu.Unlock()
			time.Sleep(10 * time.Millisecond)
		}
		mu.Lock()
		defer mu.Unlock()
		t.Fatalf("timed out waiting for status %q, got %v", want, statuses)
	}

	waitForStatus("cfg:fast:true")

	var out map[string]any
	if err := h.callContext(context.Background(), pl, "runAction", map[string]any{"id": "write"}, &out); err != nil {
		t.Fatalf("runAction: %v", err)
	}
	if out["nativeKey"] != "fromNative" || out["hookKey"] != "hookVal" {
		t.Fatalf("unexpected runAction output: %+v", out)
	}
	waitForStatus("changed:hookKey")
}

func TestWasmSessionOrderWaitsForUnmount(t *testing.T) {
	h := NewHost(t.TempDir())
	ch := make(chan struct{})
	h.recordWasmClosing("example.order", ch)

	started := make(chan time.Time, 1)
	go func() {
		prev := h.takeWasmClosing("example.order")
		if prev != nil {
			select {
			case <-prev:
			case <-time.After(nativeUnmountTimeout):
			}
		}
		started <- time.Now()
	}()

	time.Sleep(30 * time.Millisecond)
	released := time.Now()
	close(ch)
	got := <-started
	if got.Before(released) {
		t.Fatalf("expected waiter to resume after unmount close (%v < %v)", got, released)
	}
}
