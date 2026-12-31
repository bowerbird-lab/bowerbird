package nsapp

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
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

func makeTestJPEGBytes(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("jpeg.Encode: %v", err)
	}
	return buf.Bytes()
}

func makeTestPNGBytes(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

func makeMinimalTriangleGLB(t *testing.T) []byte {
	t.Helper()
	var bin bytes.Buffer
	positions := []float32{
		-1, 0, 0,
		1, 0, 0,
		0, 2, 0,
	}
	for _, v := range positions {
		_ = binary.Write(&bin, binary.LittleEndian, math.Float32bits(v))
	}
	indices := []uint16{0, 1, 2, 0}
	for _, idx := range indices {
		_ = binary.Write(&bin, binary.LittleEndian, idx)
	}
	for bin.Len()%4 != 0 {
		bin.WriteByte(0)
	}
	jsonStr := `{"asset":{"version":"2.0"},"scene":0,"scenes":[{"nodes":[0]}],"nodes":[{"mesh":0}],"meshes":[{"primitives":[{"attributes":{"POSITION":0},"indices":1}]}],"buffers":[{"byteLength":44}],"bufferViews":[{"buffer":0,"byteOffset":0,"byteLength":36},{"buffer":0,"byteOffset":36,"byteLength":6}],"accessors":[{"bufferView":0,"componentType":5126,"count":3,"type":"VEC3","min":[-1,0,0],"max":[1,2,0]},{"bufferView":1,"componentType":5123,"count":3,"type":"SCALAR"}]}`
	jsonBytes := []byte(jsonStr)
	for len(jsonBytes)%4 != 0 {
		jsonBytes = append(jsonBytes, ' ')
	}
	totalLen := 12 + 8 + len(jsonBytes) + 8 + bin.Len()
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x46546C67))
	_ = binary.Write(&out, binary.LittleEndian, uint32(2))
	_ = binary.Write(&out, binary.LittleEndian, uint32(totalLen))
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(jsonBytes)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x4E4F534A))
	out.Write(jsonBytes)
	_ = binary.Write(&out, binary.LittleEndian, uint32(bin.Len()))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x004E4942))
	out.Write(bin.Bytes())
	return out.Bytes()
}

func TestBinaryExchange_ZeroCopyPreviewAndThumbnails(t *testing.T) {
	pluginsRoot := filepath.Join("..", "..", "plugins")
	ph := plugin.NewHost(t.TempDir())
	ph.SetLocalDirs(pluginsRoot)
	ph.SetRender3DSceneFunc(RenderScene3DThumbnail)

	tmpDir := t.TempDir()
	bigBlob := make([]byte, 12<<20)

	t.Run("ipv-zero-copy", func(t *testing.T) {
		pl, ok := ph.Get("official.ipv-preview")
		if !ok {
			t.Skip("official.ipv-preview not found")
		}
		pngBytes := makeTestPNGBytes(t, 48, 32, color.RGBA{R: 30, G: 180, B: 240, A: 255})
		ipvPath := filepath.Join(tmpDir, "large.ipv")
		var buf bytes.Buffer
		buf.Write(bytes.Repeat([]byte{0x01}, 16))
		_ = binary.Write(&buf, binary.BigEndian, uint32(48))
		_ = binary.Write(&buf, binary.BigEndian, uint32(32))
		buf.Write(bigBlob)
		buf.Write(pngBytes)
		buf.Write([]byte("tail"))
		if err := os.WriteFile(ipvPath, buf.Bytes(), 0o644); err != nil {
			t.Fatalf("write ipv: %v", err)
		}

		var mu sync.Mutex
		var gotBytes []byte
		sess, err := ph.StartWasmNativeSession(plugin.WasmNativeSessionOptions{
			Plugin: pl,
			Entry:  pl.Manifest.Preview.NativeEntry,
			Item:   core.Item{ID: "ipv-1", FilePath: ipvPath, Extension: "ipv"},
			OnSetImage: func(raw []byte) error {
				mu.Lock()
				gotBytes = append([]byte(nil), raw...)
				mu.Unlock()
				return nil
			},
			ExtraHostCall: func(method string, args map[string]any) (any, error) {
				return map[string]any{"ok": true}, nil
			},
		})
		if err != nil {
			t.Fatalf("StartWasmNativeSession: %v", err)
		}
		defer sess.Close()

		deadline := time.Now().Add(25 * time.Second)
		for time.Now().Before(deadline) {
			mu.Lock()
			n := len(gotBytes)
			mu.Unlock()
			if n > 0 {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		mu.Lock()
		got := gotBytes
		mu.Unlock()
		if !bytes.Equal(got, pngBytes) {
			t.Fatalf("expected exact zero-copy PNG bytes (len=%d), got len=%d", len(pngBytes), len(got))
		}
		memMB := float64(sess.MemoryBytes()) / (1024 * 1024)
		t.Logf("ipv-preview 12MB file wasm memory: %.2f MB", memMB)
		if memMB > 16 {
			t.Fatalf("ipv-preview wasm memory %.2f MB exceeded 16 MB budget", memMB)
		}

		res, err := ph.Thumbnail(ipvPath, "ipv", "application/octet-stream")
		if err != nil {
			t.Fatalf("ipv Thumbnail: %v", err)
		}
		if _, hasB64 := res["imageBase64"]; hasB64 {
			t.Fatal("expected zero-base64 ipv thumbnail")
		}
		img, w, h, err := plugin.DecodeThumbnailResult(res)
		if err != nil || img == nil || w != 48 || h != 32 {
			t.Fatalf("unexpected ipv thumb result: %v (%dx%d)", err, w, h)
		}
	})

	t.Run("hsj-streaming-zip", func(t *testing.T) {
		pl, ok := ph.Get("official.hsj-preview")
		if !ok {
			t.Skip("official.hsj-preview not found")
		}
		jpgBytes := makeTestJPEGBytes(t, 40, 24, color.RGBA{R: 220, G: 110, B: 60, A: 255})
		hsjPath := filepath.Join(tmpDir, "large.hsj")
		f, err := os.Create(hsjPath)
		if err != nil {
			t.Fatalf("create hsj: %v", err)
		}
		zw := zip.NewWriter(f)
		bigEntry, _ := zw.CreateHeader(&zip.FileHeader{Name: "layers.bin", Method: zip.Store})
		_, _ = bigEntry.Write(bigBlob)
		canvasEntry, _ := zw.Create("0")
		_, _ = canvasEntry.Write(jpgBytes)
		_ = zw.Close()
		_ = f.Close()

		var mu sync.Mutex
		var gotBytes []byte
		sess, err := ph.StartWasmNativeSession(plugin.WasmNativeSessionOptions{
			Plugin: pl,
			Entry:  pl.Manifest.Preview.NativeEntry,
			Item:   core.Item{ID: "hsj-1", FilePath: hsjPath, Extension: "hsj"},
			OnSetImage: func(raw []byte) error {
				mu.Lock()
				gotBytes = append([]byte(nil), raw...)
				mu.Unlock()
				return nil
			},
			ExtraHostCall: func(method string, args map[string]any) (any, error) {
				return map[string]any{"ok": true}, nil
			},
		})
		if err != nil {
			t.Fatalf("StartWasmNativeSession: %v", err)
		}
		defer sess.Close()

		deadline := time.Now().Add(25 * time.Second)
		for time.Now().Before(deadline) {
			mu.Lock()
			n := len(gotBytes)
			mu.Unlock()
			if n > 0 {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		mu.Lock()
		got := gotBytes
		mu.Unlock()
		if !bytes.Equal(got, jpgBytes) {
			t.Fatalf("expected exact JPEG bytes (len=%d), got len=%d", len(jpgBytes), len(got))
		}
		memMB := float64(sess.MemoryBytes()) / (1024 * 1024)
		t.Logf("hsj-preview 12MB archive wasm memory: %.2f MB", memMB)
		if memMB > 16 {
			t.Fatalf("hsj-preview wasm memory %.2f MB exceeded 16 MB budget", memMB)
		}

		res, err := ph.Thumbnail(hsjPath, "hsj", "application/octet-stream")
		if err != nil {
			t.Fatalf("hsj Thumbnail: %v", err)
		}
		if _, hasB64 := res["imageBase64"]; hasB64 {
			t.Fatal("expected zero-base64 hsj thumbnail")
		}
		img, w, h, err := plugin.DecodeThumbnailResult(res)
		if err != nil || img == nil || w != 40 || h != 24 {
			t.Fatalf("unexpected hsj thumb result: %v (%dx%d)", err, w, h)
		}
	})

	t.Run("pntr-streaming-zip", func(t *testing.T) {
		pl, ok := ph.Get("official.pntr-preview")
		if !ok {
			t.Skip("official.pntr-preview not found")
		}
		jpgBytes := makeTestJPEGBytes(t, 36, 28, color.RGBA{R: 70, G: 130, B: 230, A: 255})
		pntrPath := filepath.Join(tmpDir, "large.pntr")
		f, err := os.Create(pntrPath)
		if err != nil {
			t.Fatalf("create pntr: %v", err)
		}
		zw := zip.NewWriter(f)
		bigEntry, _ := zw.CreateHeader(&zip.FileHeader{Name: "playback/strokes.bin", Method: zip.Store})
		_, _ = bigEntry.Write(bigBlob)
		prevEntry, _ := zw.Create("preview_full")
		_, _ = prevEntry.Write(jpgBytes)
		_ = zw.Close()
		_ = f.Close()

		var mu sync.Mutex
		var gotBytes []byte
		sess, err := ph.StartWasmNativeSession(plugin.WasmNativeSessionOptions{
			Plugin: pl,
			Entry:  pl.Manifest.Preview.NativeEntry,
			Item:   core.Item{ID: "pntr-1", FilePath: pntrPath, Extension: "pntr"},
			OnSetImage: func(raw []byte) error {
				mu.Lock()
				gotBytes = append([]byte(nil), raw...)
				mu.Unlock()
				return nil
			},
			ExtraHostCall: func(method string, args map[string]any) (any, error) {
				return map[string]any{"ok": true}, nil
			},
		})
		if err != nil {
			t.Fatalf("StartWasmNativeSession: %v", err)
		}
		defer sess.Close()

		deadline := time.Now().Add(25 * time.Second)
		for time.Now().Before(deadline) {
			mu.Lock()
			n := len(gotBytes)
			mu.Unlock()
			if n > 0 {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		mu.Lock()
		got := gotBytes
		mu.Unlock()
		if !bytes.Equal(got, jpgBytes) {
			t.Fatalf("expected exact JPEG bytes (len=%d), got len=%d", len(jpgBytes), len(got))
		}
		memMB := float64(sess.MemoryBytes()) / (1024 * 1024)
		t.Logf("pntr-preview 12MB archive wasm memory: %.2f MB", memMB)
		if memMB > 16 {
			t.Fatalf("pntr-preview wasm memory %.2f MB exceeded 16 MB budget", memMB)
		}

		res, err := ph.Thumbnail(pntrPath, "pntr", "application/octet-stream")
		if err != nil {
			t.Fatalf("pntr Thumbnail: %v", err)
		}
		if _, hasB64 := res["imageBase64"]; hasB64 {
			t.Fatal("expected zero-base64 pntr thumbnail")
		}
		img, w, h, err := plugin.DecodeThumbnailResult(res)
		if err != nil || img == nil || w != 36 || h != 28 {
			t.Fatalf("unexpected pntr thumb result: %v (%dx%d)", err, w, h)
		}
	})

	t.Run("svg-binary-rgba-thumb", func(t *testing.T) {
		if _, ok := ph.Get("official.svg-preview"); !ok {
			t.Skip("official.svg-preview not found")
		}
		svgPath := filepath.Join(tmpDir, "card.svg")
		svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 50"><rect width="100" height="50" fill="#22aa88"/></svg>`
		if err := os.WriteFile(svgPath, []byte(svg), 0o644); err != nil {
			t.Fatalf("write svg: %v", err)
		}
		res, err := ph.Thumbnail(svgPath, "svg", "image/svg+xml")
		if err != nil {
			t.Fatalf("svg Thumbnail: %v", err)
		}
		if _, hasB64 := res["imageBase64"]; hasB64 {
			t.Fatal("expected zero-base64 svg thumbnail")
		}
		if _, ok := res["image"].(*image.RGBA); !ok {
			t.Fatalf("expected direct *image.RGBA, got %T", res["image"])
		}
		img, _, _, err := plugin.DecodeThumbnailResult(res)
		if err != nil || img.Bounds().Dx() != 512 || img.Bounds().Dy() != 256 {
			t.Fatalf("unexpected svg thumb: %v (%v)", err, img)
		}
	})

	t.Run("glb-binary-streaming-thumb", func(t *testing.T) {
		if _, ok := ph.Get("official.glb-preview"); !ok {
			t.Skip("official.glb-preview not found")
		}
		glbPath := filepath.Join(tmpDir, "tri.glb")
		if err := os.WriteFile(glbPath, makeMinimalTriangleGLB(t), 0o644); err != nil {
			t.Fatalf("write glb: %v", err)
		}
		res, err := ph.Thumbnail(glbPath, "glb", "model/gltf-binary")
		if err != nil {
			t.Fatalf("glb Thumbnail: %v", err)
		}
		if _, hasB64 := res["imageBase64"]; hasB64 {
			t.Fatal("expected zero-base64 glb thumbnail")
		}
		if _, ok := res["image"].(*image.RGBA); !ok {
			t.Fatalf("expected direct *image.RGBA, got %T", res["image"])
		}
		img, _, _, err := plugin.DecodeThumbnailResult(res)
		if err != nil || img.Bounds().Dx() != 480 || img.Bounds().Dy() != 480 {
			t.Fatalf("unexpected glb thumb: %v (%v)", err, img)
		}
	})

	t.Run("gallery-roamer-binary-scene3d", func(t *testing.T) {
		pl, ok := ph.Get("official.gallery-roamer")
		if !ok {
			t.Skip("official.gallery-roamer not found")
		}
		cx := nsgocore.NewRoot(nsgocore.RootOptions{})
		defer cx.Dispose()
		s3d := newPluginScene3D(cx)
		defer s3d.Close()

		items := []core.Item{
			{ID: "img-1", Name: "One", Filename: "1.jpg", Extension: "jpg", MimeType: "image/jpeg", Width: 1200, Height: 800, HasThumbnail: true, DominantColor: "#38BDF8"},
			{ID: "img-2", Name: "Two", Filename: "2.png", Extension: "png", MimeType: "image/png", Width: 900, Height: 1200, HasThumbnail: true, DominantColor: "#EC4899"},
		}
		ph.SetLibraryBridge(&stubAlbumLibraryBridge{items: items})

		var (
			mu         sync.Mutex
			binScenes  int
			jsonScenes int
			binCams    int
			binTrans   int
			itemTexCnt int
		)
		sess, err := ph.StartWasmNativeSession(plugin.WasmNativeSessionOptions{
			Plugin: pl,
			Entry:  "plugin.wasm",
			OnScene3DScene: func(scene *plugin.Scene3DData) error {
				s3d.SetScene(scene)
				mu.Lock()
				binScenes++
				for _, tex := range scene.Textures {
					if tex.ItemID != "" {
						itemTexCnt++
					}
				}
				mu.Unlock()
				return nil
			},
			OnScene3DCamera: func(pos, target [3]float64, fov float64) error {
				s3d.SetCamera(pos, target, fov)
				mu.Lock()
				binCams++
				mu.Unlock()
				return nil
			},
			OnScene3DTransforms: func(raw []byte) error {
				if err := s3d.SetNodeTransformsBinary(raw); err != nil {
					return err
				}
				mu.Lock()
				binTrans++
				mu.Unlock()
				return nil
			},
			OnScene3DColors: func(raw []byte) error {
				return s3d.SetNodeColorsBinary(raw)
			},
			ExtraHostCall: func(method string, args map[string]any) (any, error) {
				if method == "scene3d.setScene" {
					mu.Lock()
					jsonScenes++
					mu.Unlock()
				}
				return map[string]any{"ok": true}, nil
			},
		})
		if err != nil {
			t.Fatalf("StartWasmNativeSession gallery-roamer: %v", err)
		}
		defer sess.Close()

		deadline := time.Now().Add(25 * time.Second)
		for time.Now().Before(deadline) {
			mu.Lock()
			ready := binScenes > 0 && binCams > 0 && binTrans > 0
			mu.Unlock()
			if ready {
				break
			}
			time.Sleep(15 * time.Millisecond)
		}
		mu.Lock()
		bs, js, bc, bt, itc := binScenes, jsonScenes, binCams, binTrans, itemTexCnt
		mu.Unlock()
		if bs == 0 || js != 0 {
			t.Fatalf("expected binary scene3d upload only (bin=%d json=%d)", bs, js)
		}
		if bc == 0 || bt == 0 || itc != 2 {
			t.Fatalf("expected binary camera=%d transforms=%d itemTex=%d", bc, bt, itc)
		}
		t.Logf("gallery-roamer binary wasm memory: %.2f MB (binScenes=%d, itemTex=%d, binCams=%d, binTrans=%d)",
			float64(sess.MemoryBytes())/(1024*1024), bs, itc, bc, bt)

		s3d.syncTexUpload = true
		s3d.SetItemTextureLoader(func(_, _ string) *image.RGBA {
			img := image.NewRGBA(image.Rect(0, 0, 32, 32))
			for y := 0; y < 32; y++ {
				for x := 0; x < 32; x++ {
					img.SetRGBA(x, y, color.RGBA{R: 220, G: 90, B: 140, A: 255})
				}
			}
			return img
		})
		sw := gpu.NewSoftwareRendererWithConfig(320, 200, gpu.FormatRGBA8Unorm, gpu.FormatDepth24Plus, 4)
		defer sw.Close()
		dev := sw.Device()
		s3d.OnReady(dev)
		s3d.OnResize(320, 200)
		frame := dev.BeginFrame(time.Now())
		s3d.OnFrame(frame)
		frame.Submit()
		dev.EndFrame(frame)
		sw.WaitIdle()
		if err := sw.LastError(); err != nil {
			t.Fatalf("gallery-roamer software render error: %v", err)
		}
		rendered := sw.Image()
		if rendered == nil {
			t.Fatal("gallery-roamer software render produced nil image")
		}
		distinct := map[uint32]struct{}{}
		for y := 0; y < rendered.Bounds().Dy(); y += 4 {
			for x := 0; x < rendered.Bounds().Dx(); x += 4 {
				c := rendered.RGBAAt(x, y)
				distinct[uint32(c.R)<<16|uint32(c.G)<<8|uint32(c.B)] = struct{}{}
			}
		}
		if len(distinct) < 4 {
			t.Fatalf("expected gallery-roamer rendered frame to have textured geometry, got only %d distinct colors", len(distinct))
		}
	})
}
