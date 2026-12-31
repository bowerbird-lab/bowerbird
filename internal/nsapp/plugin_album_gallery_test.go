package nsapp

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"bowerbird/core"
	"bowerbird/internal/plugin"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
)

type stubAlbumLibraryBridge struct {
	items []core.Item
}

func (b *stubAlbumLibraryBridge) ActiveLibraryPath() string { return "/tmp/test-lib" }
func (b *stubAlbumLibraryBridge) ListItems(limit, offset int, _ string) ([]core.Item, int, error) {
	if offset >= len(b.items) {
		return nil, len(b.items), nil
	}
	end := offset + limit
	if end > len(b.items) {
		end = len(b.items)
	}
	return b.items[offset:end], len(b.items), nil
}
func (b *stubAlbumLibraryBridge) GetItem(id string) (*core.Item, error) {
	for i := range b.items {
		if b.items[i].ID == id {
			cp := b.items[i]
			return &cp, nil
		}
	}
	return nil, nil
}
func (b *stubAlbumLibraryBridge) ImportItem(_ plugin.LibraryImportRequest) (*core.Item, error) {
	return nil, nil
}
func (b *stubAlbumLibraryBridge) CreateItemVersion(_ string, _ plugin.LibraryImportRequest) (*core.Item, error) {
	return nil, nil
}

func TestScene3DEulerTransformMatrix(t *testing.T) {
	mY := buildNodeModelMatrix([3]float64{1, 2, 3}, 0, 0.5, 0, [3]float64{2, 2, 2})
	if math.Abs(mY[0]-2*math.Cos(0.5)) > 1e-6 || math.Abs(mY[2]+2*math.Sin(0.5)) > 1e-6 || math.Abs(mY[12]-1) > 1e-6 {
		t.Fatalf("unexpected Y-only model matrix: %+v", mY)
	}
	mX := buildNodeModelMatrix([3]float64{0, 0, 0}, math.Pi/2, 0, 0, [3]float64{1, 1, 1})
	if math.Abs(mX[5]) > 1e-6 || math.Abs(mX[6]-1) > 1e-6 || math.Abs(mX[9]+1) > 1e-6 {
		t.Fatalf("unexpected X-rotation model matrix: %+v", mX)
	}
}

func makeCoverArt(idx, w, h int, c1, c2 color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		t := float64(y) / float64(max(h-1, 1))
		for x := 0; x < w; x++ {
			s := float64(x) / float64(max(w-1, 1))
			r := uint8(float64(c1.R)*(1-t) + float64(c2.R)*t)
			g := uint8(float64(c1.G)*(1-s) + float64(c2.G)*s)
			b := uint8(float64(c1.B)*(1-t*0.6) + float64(c2.B)*t*0.6)
			dx := (s - 0.5) * float64(w) / float64(min(w, h))
			dy := (t - 0.5) * float64(h) / float64(min(w, h))
			dist := math.Sqrt(dx*dx + dy*dy)
			if dist > 0.24 && dist < 0.28 {
				r = 250
				g = 250
				b = 252
			}
			if idx%3 == 0 && y < h/7 {
				r = 235
				g = 236
				b = 240
			}
			if idx%3 == 1 && x > w*3/5 && y > h*3/5 {
				r = 245
				g = 228
				b = 42
			}
			if y < 6 || y >= h-6 || x < 6 || x >= w-6 {
				r = 24
				g = 24
				b = 28
			}
			img.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return img
}

func TestAlbumGalleryWasmLifecycleAndRender(t *testing.T) {
	pluginDir := filepath.Join("..", "..", "plugins", "album-gallery")
	if _, err := os.Stat(filepath.Join(pluginDir, "plugin.wasm")); err != nil {
		t.Skipf("album-gallery plugin.wasm not built: %v", err)
	}

	tmp := t.TempDir()
	ph := plugin.NewHost(tmp)

	palettes := []struct {
		dom    string
		c1, c2 color.RGBA
		w, h   int
	}{
		{"#5294a8", color.RGBA{46, 120, 148, 255}, color.RGBA{222, 232, 235, 255}, 1200, 800},
		{"#c86d3b", color.RGBA{214, 118, 52, 255}, color.RGBA{64, 48, 120, 255}, 800, 1200},
		{"#6b47e6", color.RGBA{96, 56, 224, 255}, color.RGBA{242, 198, 92, 255}, 1000, 1000},
		{"#e048a2", color.RGBA{242, 142, 198, 255}, color.RGBA{128, 112, 232, 255}, 1600, 900},
		{"#dfd23c", color.RGBA{246, 232, 58, 255}, color.RGBA{224, 48, 62, 255}, 900, 1400},
		{"#3a6fe0", color.RGBA{48, 102, 232, 255}, color.RGBA{176, 224, 252, 255}, 1080, 1080},
		{"#d93842", color.RGBA{216, 48, 56, 255}, color.RGBA{248, 212, 212, 255}, 1200, 900},
		{"#8272e8", color.RGBA{132, 110, 236, 255}, color.RGBA{36, 42, 92, 255}, 900, 1200},
	}

	var libItems []core.Item
	texMap := map[string]*image.RGBA{}
	for i := 0; i < 18; i++ {
		p := palettes[i%len(palettes)]
		id := "img-" + string(rune('a'+i))
		libItems = append(libItems, core.Item{
			ID:            id,
			Name:          "Album Cover " + string(rune('A'+i)),
			Filename:      id + ".png",
			Extension:     "png",
			MimeType:      "image/png",
			Width:         p.w,
			Height:        p.h,
			DominantColor: p.dom,
		})
		tw, th := p.w/4, p.h/4
		texMap[id] = makeCoverArt(i, tw, th, p.c1, p.c2)
	}
	libItems = append(libItems, core.Item{
		ID:        "doc-1",
		Name:      "Notes",
		Filename:  "notes.md",
		Extension: "md",
		MimeType:  "text/markdown",
	})
	ph.SetLibraryBridge(&stubAlbumLibraryBridge{items: libItems})

	manifest := core.PluginManifest{
		ID:          "official.album-gallery",
		Name:        "Album Gallery",
		Version:     "1.0.0",
		Kind:        "action",
		Runtime:     "wasm",
		Main:        "plugin.wasm",
		Hooks:       []string{"actions", "runAction"},
		Permissions: core.PluginPermissions{Assets: []string{"read"}},
	}
	pl := &plugin.Plugin{Manifest: manifest, Dir: pluginDir, Enabled: true}

	cx := nsgocore.NewRoot(nsgocore.RootOptions{})
	defer cx.Dispose()
	s3d := newPluginScene3D(cx)
	s3d.syncTexUpload = true
	defer s3d.Close()
	s3d.SetItemTextureLoader(func(itemID, _ string) *image.RGBA {
		return texMap[itemID]
	})
	s3d.SetClearColor(nsgocore.RGBA(0x18181b, 1))

	var (
		mu             sync.Mutex
		sceneSetCount  int
		transformCalls int
		previewOpened  string
		sidebarBuilt   bool
	)
	waitFor := func(cond func() bool, msg string) {
		t.Helper()
		deadline := time.Now().Add(25 * time.Second)
		for time.Now().Before(deadline) {
			mu.Lock()
			ok := cond()
			mu.Unlock()
			if ok {
				return
			}
			time.Sleep(15 * time.Millisecond)
		}
		t.Fatal(msg)
	}

	sess, err := ph.StartWasmNativeSession(plugin.WasmNativeSessionOptions{
		Plugin: pl,
		Entry:  "plugin.wasm",
		Item:   libItems[6],
		OnScene3DTransforms: func(raw []byte) error {
			if err := s3d.SetNodeTransformsBinary(raw); err != nil {
				return err
			}
			mu.Lock()
			transformCalls++
			mu.Unlock()
			return nil
		},
		OnScene3DCamera: func(pos, target [3]float64, fov float64) error {
			s3d.SetCamera(pos, target, fov)
			return nil
		},
		OnScene3DScene: func(scene *plugin.Scene3DData) error {
			if len(scene.Textures) != 18 {
				t.Errorf("expected 18 image textures (markdown excluded), got %d", len(scene.Textures))
			}
			s3d.SetScene(scene)
			mu.Lock()
			sceneSetCount++
			mu.Unlock()
			return nil
		},
		OnError: func(err error) {
			t.Logf("wasm error: %v", err)
		},
		ExtraHostCall: func(method string, args map[string]any) (any, error) {
			switch method {
			case "ui.viewportSize":
				return map[string]any{"width": 1200.0, "height": 760.0}, nil
			case "app.getState":
				return map[string]any{"dark": true, "reducedMotion": false}, nil
			case "scene3d.setOptions":
				var g, w, r *bool
				if v, ok := args["grid"].(bool); ok {
					g = &v
				}
				if v, ok := args["wireframe"].(bool); ok {
					w = &v
				}
				if v, ok := args["autoRotate"].(bool); ok {
					r = &v
				}
				s3d.SetOptions(g, w, r)
				return map[string]any{"ok": true}, nil
			case "scene3d.setCamera":
				s3d.SetCamera(parseScene3DVec3Arg(args["pos"]), parseScene3DVec3Arg(args["target"]), pluginFloatArg(args["fov"], 34))
				return map[string]any{"ok": true}, nil
			case "scene3d.setScene":
				scene, err := plugin.DecodeScene3DData(args)
				if err != nil {
					return nil, err
				}
				if len(scene.Textures) != 18 {
					t.Errorf("expected 18 image textures (markdown excluded), got %d", len(scene.Textures))
				}
				s3d.SetScene(scene)
				mu.Lock()
				sceneSetCount++
				mu.Unlock()
				return map[string]any{"ok": true}, nil
			case "scene3d.setTransforms":
				rawUpdates, _ := args["updates"].([]any)
				updates := make([]scene3DNodeUpdate, 0, len(rawUpdates))
				for _, it := range rawUpdates {
					um, ok := it.(map[string]any)
					if !ok {
						continue
					}
					u := scene3DNodeUpdate{ID: pluginStringArg(um["id"])}
					if _, has := um["pos"]; has {
						u.HasPos = true
						u.Pos = parseScene3DVec3Arg(um["pos"])
						u.RotY = pluginFloatArg(um["rotY"], 0)
					}
					_, hasRotX := um["rotX"]
					_, hasRotZ := um["rotZ"]
					if hasRotX || hasRotZ {
						u.HasRot = true
						u.RotX = pluginFloatArg(um["rotX"], 0)
						u.RotY = pluginFloatArg(um["rotY"], u.RotY)
						u.RotZ = pluginFloatArg(um["rotZ"], 0)
					}
					if _, has := um["scale"]; has {
						u.HasScale = true
						u.Scale = parseScene3DVec3Arg(um["scale"])
					}
					updates = append(updates, u)
				}
				s3d.SetNodeTransforms(updates)
				mu.Lock()
				transformCalls++
				mu.Unlock()
				return map[string]any{"ok": true}, nil
			case "scene3d.setAtmosphere":
				fog := parseScene3DVec3Arg(args["fogColor"])
				s3d.SetAtmosphere(scene3DAtmosphere{
					FogColor:   [3]float32{float32(fog[0]), float32(fog[1]), float32(fog[2])},
					FogDensity: float32(pluginFloatArg(args["fogDensity"], 0)),
					FogStart:   float32(pluginFloatArg(args["fogStart"], 100)),
				})
				return map[string]any{"ok": true}, nil
			case "scene3d.setTextureBudget":
				return map[string]any{"ok": true}, nil
			case "frame.setContinuous":
				return map[string]any{"ok": true}, nil
			case "input.setRawKeys":
				return map[string]any{"ok": true}, nil
			case "shortcuts.register":
				return map[string]any{"ok": true}, nil
			case "ui.renderSidebar":
				mu.Lock()
				sidebarBuilt = true
				mu.Unlock()
				return map[string]any{"ok": true}, nil
			case "ui.render":
				return map[string]any{"ok": true}, nil
			case "preview.open":
				mu.Lock()
				previewOpened = pluginStringArg(args["itemId"])
				mu.Unlock()
				return map[string]any{"ok": true}, nil
			case "log":
				return map[string]any{"ok": true}, nil
			default:
				return map[string]any{"ok": true}, nil
			}
		},
	})
	if err != nil {
		t.Fatalf("StartWasmNativeSession: %v", err)
	}
	defer sess.Close()

	waitFor(func() bool { return sceneSetCount > 0 && sidebarBuilt && transformCalls > 0 }, "expected album-gallery to mount, build scene, and render sidebar")

	var sw *gpu.SoftwareRenderer
	if outDir := os.Getenv("ALBUM_RENDER_DIR"); outDir != "" {
		sw = gpu.NewSoftwareRendererWithConfig(960, 600, gpu.FormatRGBA8Unorm, gpu.FormatDepth24Plus, 4)
		defer sw.Close()
		s3d.OnReady(sw.Device())
		s3d.OnResize(960, 600)
	}
	renderFrame := func(outName string) {
		if outDir := os.Getenv("ALBUM_RENDER_DIR"); outDir != "" && sw != nil {
			dev := sw.Device()
			frame := dev.BeginFrame(s3d.startAt)
			s3d.OnFrame(frame)
			frame.Submit()
			dev.EndFrame(frame)
			sw.WaitIdle()
			if err := sw.LastError(); err != nil {
				t.Fatalf("software render %s: %v", outName, err)
			}
			_ = os.MkdirAll(outDir, 0o755)
			f, err := os.Create(filepath.Join(outDir, outName))
			if err != nil {
				t.Fatalf("create %s: %v", outName, err)
			}
			_ = png.Encode(f, sw.Image())
			_ = f.Close()
		}
	}

	renderFrame("01_idle.png")

	mu.Lock()
	beforeHoverTransforms := transformCalls
	mu.Unlock()
	if !sess.DispatchPointer(1, 3, 0, 600.0, 380.0, 0) {
		t.Fatal("expected DispatchPointer fast path to be active")
	}
	time.Sleep(40 * time.Millisecond)
	for i := 0; i < 18; i++ {
		sess.DispatchFrame(0.025, 1200, 760)
		time.Sleep(8 * time.Millisecond)
	}
	waitFor(func() bool { return transformCalls > beforeHoverTransforms }, "expected DispatchPointer hover to trigger lift transform updates")
	renderFrame("02_hover.png")

	mu.Lock()
	beforeClickTransforms := transformCalls
	mu.Unlock()
	sess.DispatchEvent(map[string]any{"type": "shortcut", "actionId": "album.open"})
	time.Sleep(30 * time.Millisecond)
	for i := 0; i < 8; i++ {
		sess.DispatchFrame(0.025, 1200, 760)
		time.Sleep(8 * time.Millisecond)
	}
	renderFrame("03_expanding.png")

	for i := 0; i < 20; i++ {
		sess.DispatchFrame(0.025, 1200, 760)
		time.Sleep(8 * time.Millisecond)
	}
	waitFor(func() bool { return previewOpened != "" && transformCalls > beforeClickTransforms }, "expected expand transition to invoke preview.open")

	mu.Lock()
	beforeCloseTransforms := transformCalls
	openedID := previewOpened
	mu.Unlock()
	sess.DispatchEvent(map[string]any{"type": "previewClosed", "open": false, "itemId": openedID})
	time.Sleep(30 * time.Millisecond)
	for i := 0; i < 12; i++ {
		sess.DispatchFrame(0.025, 1200, 760)
		time.Sleep(8 * time.Millisecond)
	}
	renderFrame("04_returning.png")

	for i := 0; i < 25; i++ {
		sess.DispatchFrame(0.025, 1200, 760)
		time.Sleep(8 * time.Millisecond)
	}
	waitFor(func() bool { return transformCalls > beforeCloseTransforms }, "expected previewClosed hook to animate album back into rack")
}
