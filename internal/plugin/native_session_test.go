package plugin

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"bowerbird/core"

	"github.com/MoeForge/moejs"
	"github.com/MoeForge/moejs/eventloop"
)

func TestDualModeManifestAndRouting(t *testing.T) {
	base := t.TempDir()
	pluginDir := filepath.Join(base, "dual-preview")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifestJSON := `{
		"id": "test.dual-preview",
		"name": "Dual Preview",
		"version": "1.0.0",
		"kind": "preview",
		"extensions": ["xyz"],
		"priority": 90,
		"preview": {
			"mode": "auto",
			"nativeEntry": "native.js",
			"entry": "view.html"
		}
	}`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifestJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "native.js"), []byte(`export function mount() {}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "view.html"), []byte(`<html></html>`), 0o644); err != nil {
		t.Fatal(err)
	}

	host := NewHost(base)
	if pl := host.MatchPreviewNative("xyz", ""); pl == nil || pl.Manifest.ID != "test.dual-preview" {
		t.Fatalf("expected MatchPreviewNative to match dual-preview, got %+v", pl)
	}
	if pl := host.MatchPreviewWebView("xyz", ""); pl == nil || pl.Manifest.ID != "test.dual-preview" {
		t.Fatalf("expected MatchPreviewWebView to match dual-preview in auto mode, got %+v", pl)
	}

	bad := &core.PluginManifest{
		ID:      "test.bad-path",
		Name:    "Bad",
		Version: "1.0.0",
		Preview: core.PreviewContribution{
			Mode:        "native",
			NativeEntry: "../escape.js",
		},
	}
	if err := core.ValidatePluginManifest(bad); err == nil {
		t.Fatal("expected path traversal in preview.nativeEntry to fail validation")
	}

	badMode := &core.PluginManifest{
		ID:      "test.bad-mode",
		Name:    "Bad",
		Version: "1.0.0",
		Preview: core.PreviewContribution{
			Mode:        "invalid",
			NativeEntry: "native.js",
		},
	}
	if err := core.ValidatePluginManifest(badMode); err == nil {
		t.Fatal("expected invalid preview.mode to fail validation")
	}
}

func TestNativeSessionLifecycleAndBinaryRead(t *testing.T) {
	base := t.TempDir()
	pluginDir := filepath.Join(base, "native-demo")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	assetPath := filepath.Join(base, "sample.bin")
	wantBytes := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}
	if err := os.WriteFile(assetPath, wantBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	manifestJSON := `{
		"id": "test.native-demo",
		"name": "Native Demo",
		"version": "1.0.0",
		"kind": "preview",
		"extensions": ["bin"],
		"permissions": {
			"assets": ["read"]
		},
		"preview": {
			"mode": "native",
			"nativeEntry": "native.js"
		}
	}`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifestJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	script := `
export async function mount(ctx) {
  const buf = await ctx.assets.readBytes(0, 4);
  const view = new Uint8Array(buf);
  ctx.setStatus("bytes:" + view.length + ":" + view[0]);
  ctx.custom.notify("mounted");
  return {
    onEvent(ev) {
      if (ev && ev.type === "doubleClick") {
        ctx.custom.notify("dbl:" + ev.x);
      }
    },
    onUnmount() {
      ctx.custom.notify("unmounted");
    },
  };
}
`
	if err := os.WriteFile(filepath.Join(pluginDir, "native.js"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}

	host := NewHost(base)
	pl := host.MatchPreviewNative("bin", "")
	if pl == nil {
		t.Fatal("expected MatchPreviewNative to find test.native-demo")
	}

	events := make(chan string, 8)
	statusCh := make(chan string, 4)
	var onCloseCalled atomic.Bool

	sess, err := host.StartNativeSession(NativeSessionOptions{
		Plugin: pl,
		Entry:  pl.Manifest.Preview.NativeEntry,
		Item: core.Item{
			ID:        "item-1",
			Name:      "sample.bin",
			Extension: "bin",
			FilePath:  assetPath,
		},
		Bindings: func(rt *moejs.Runtime, _ *eventloop.Loop) (map[string]any, error) {
			return map[string]any{
				"custom": map[string]any{
					"notify": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
						events <- moejs.Arg(args, 0).String()
						return moejs.Undefined(), nil
					}),
				},
			}, nil
		},
		OnStatus: func(text string) {
			statusCh <- text
		},
		OnClose: func() {
			onCloseCalled.Store(true)
		},
	})
	if err != nil {
		t.Fatalf("StartNativeSession failed: %v", err)
	}

	waitMsg := func(ch <-chan string, want string) {
		t.Helper()
		select {
		case got := <-ch:
			if got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("timed out waiting for %q", want)
		}
	}

	waitMsg(statusCh, "bytes:4:137")
	waitMsg(events, "mounted")

	sess.DispatchEvent(map[string]any{"type": "doubleClick", "x": 42})
	waitMsg(events, "dbl:42")

	sess.Close()
	waitMsg(events, "unmounted")
	if !onCloseCalled.Load() {
		t.Fatal("expected OnClose callback to run on Close")
	}
}
