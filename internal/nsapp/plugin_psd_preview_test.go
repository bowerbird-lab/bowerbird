package nsapp

import (
	"bytes"
	"encoding/binary"
	"image"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"bowerbird/core"
	"bowerbird/internal/plugin"
)

func packBitsRowForTest(w int, val byte) []byte {
	var out []byte
	rem := w
	for rem > 0 {
		run := min(rem, 128)
		out = append(out, byte(int8(1-run)), val)
		rem -= run
	}
	return out
}

func buildLargeStreamingTestPSD(w, h, layerCount int) []byte {
	var buf bytes.Buffer
	writeU16 := func(b *bytes.Buffer, v uint16) { _ = binary.Write(b, binary.BigEndian, v) }
	writeU32 := func(b *bytes.Buffer, v uint32) { _ = binary.Write(b, binary.BigEndian, v) }
	writeI32 := func(b *bytes.Buffer, v int32) { _ = binary.Write(b, binary.BigEndian, v) }

	buf.WriteString("8BPS")
	writeU16(&buf, 1)
	buf.Write(make([]byte, 6))
	writeU16(&buf, 4)
	writeU32(&buf, uint32(h))
	writeU32(&buf, uint32(w))
	writeU16(&buf, 8)
	writeU16(&buf, 3)

	writeU32(&buf, 0)
	writeU32(&buf, 0)

	makeRLEChan := func(val byte) []byte {
		row := packBitsRowForTest(w, val)
		var ch bytes.Buffer
		writeU16(&ch, 1)
		for range h {
			writeU16(&ch, uint16(len(row)))
		}
		for range h {
			ch.Write(row)
		}
		return ch.Bytes()
	}

	var layerInfo bytes.Buffer
	writeU16(&layerInfo, uint16(layerCount))
	payloads := make([][4][]byte, layerCount)
	for i := range layerCount {
		vals := [4]byte{255, byte((i * 41) & 0xFF), byte((i * 79) & 0xFF), byte((i * 113) & 0xFF)}
		if i == 0 {
			vals = [4]byte{255, 220, 40, 30}
		}
		for c, v := range vals {
			payloads[i][c] = makeRLEChan(v)
		}
		writeI32(&layerInfo, 0)
		writeI32(&layerInfo, 0)
		writeI32(&layerInfo, int32(h))
		writeI32(&layerInfo, int32(w))
		writeU16(&layerInfo, 4)
		for c, cid := range [4]int16{-1, 0, 1, 2} {
			writeU16(&layerInfo, uint16(cid))
			writeU32(&layerInfo, uint32(len(payloads[i][c])))
		}
		layerInfo.WriteString("8BIM")
		layerInfo.WriteString("norm")
		layerInfo.WriteByte(255)
		layerInfo.WriteByte(0)
		if i > 0 {
			layerInfo.WriteByte(2)
		} else {
			layerInfo.WriteByte(0)
		}
		layerInfo.WriteByte(0)
		var extra bytes.Buffer
		writeU32(&extra, 0)
		writeU32(&extra, 0)
		extra.WriteByte(5)
		extra.WriteString("Layer")
		extra.Write([]byte{0, 0})
		writeU32(&layerInfo, uint32(extra.Len()))
		layerInfo.Write(extra.Bytes())
	}
	for i := range layerCount {
		for c := range 4 {
			layerInfo.Write(payloads[i][c])
		}
	}
	var layerSection bytes.Buffer
	writeU32(&layerSection, uint32(layerInfo.Len()))
	layerSection.Write(layerInfo.Bytes())
	writeU32(&buf, uint32(layerSection.Len()))
	buf.Write(layerSection.Bytes())

	writeU16(&buf, 1)
	compRows := [4][]byte{
		packBitsRowForTest(w, 50),
		packBitsRowForTest(w, 170),
		packBitsRowForTest(w, 240),
		packBitsRowForTest(w, 255),
	}
	for c := range 4 {
		for range h {
			writeU16(&buf, uint16(len(compRows[c])))
		}
	}
	for c := range 4 {
		for range h {
			buf.Write(compRows[c])
		}
	}
	return buf.Bytes()
}

func TestPSDPreviewStreamingMemoryAndLayerToggle(t *testing.T) {
	pluginDir := filepath.Join("..", "..", "plugins", "psd-preview")
	if _, err := os.Stat(filepath.Join(pluginDir, "plugin.wasm")); err != nil {
		t.Skipf("psd-preview plugin.wasm not built: %v", err)
	}

	tmp := t.TempDir()
	psdPath := filepath.Join(tmp, "mega.psd")
	if err := os.WriteFile(psdPath, buildLargeStreamingTestPSD(6000, 4000, 20), 0o600); err != nil {
		t.Fatalf("write test psd: %v", err)
	}

	ph := plugin.NewHost(filepath.Join(tmp, "userdata"))
	ph.SetLocalDirs(filepath.Join("..", "..", "plugins"))
	pl, ok := ph.Get("official.psd-preview")
	if !ok {
		t.Fatal("official.psd-preview plugin not found")
	}

	var (
		mu       sync.Mutex
		frames   int
		lastW    int
		lastH    int
		lastRGBA [4]byte
		base64Op atomic.Int32
	)
	sess, err := ph.StartWasmNativeSession(plugin.WasmNativeSessionOptions{
		Plugin: pl,
		Entry:  "plugin.wasm",
		Item: core.Item{
			ID:        "psd-mega",
			Filename:  "mega.psd",
			Extension: "psd",
			FilePath:  psdPath,
		},
		OnSetRGBA: func(raw []byte, width, height int) error {
			mu.Lock()
			frames++
			lastW = width
			lastH = height
			if len(raw) >= 4 {
				off := (height/2*width + width/2) * 4
				if off+4 <= len(raw) {
					copy(lastRGBA[:], raw[off:off+4])
				}
			}
			mu.Unlock()
			return nil
		},
		ExtraHostCall: func(method string, _ map[string]any) (any, error) {
			if method == "assets.readBytes" {
				base64Op.Add(1)
			}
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
		n := frames
		mu.Unlock()
		if n >= 1 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	mu.Lock()
	gotFrames, w, h, px := frames, lastW, lastH, lastRGBA
	mu.Unlock()
	if gotFrames < 1 {
		t.Fatal("expected initial RGBA preview frame from psd-preview")
	}
	if base64Op.Load() != 0 {
		t.Fatalf("expected zero assets.readBytes base64 calls, got %d", base64Op.Load())
	}
	if w != 2048 || h != 1365 {
		t.Fatalf("preview frame size = %dx%d, want 2048x1365", w, h)
	}
	if px != [4]byte{50, 170, 240, 255} {
		t.Fatalf("initial composite pixel = %v, want [50 170 240 255]", px)
	}
	mountMemMB := float64(sess.MemoryBytes()) / (1024 * 1024)
	t.Logf("psd-preview 6000x4000x20 wasm linear memory after streaming mount: %.2f MB", mountMemMB)
	if mountMemMB > 64 {
		t.Fatalf("wasm linear memory after mount %.2f MB exceeded 64 MB budget", mountMemMB)
	}

	sess.DispatchEvent(map[string]any{
		"type":     "action",
		"actionId": "layer:19",
		"value":    true,
	})
	deadline = time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := frames
		mu.Unlock()
		if n >= 2 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	mu.Lock()
	gotFrames, px = frames, lastRGBA
	mu.Unlock()
	if gotFrames < 2 {
		t.Fatal("expected recomposited RGBA frame after toggling layer:19")
	}
	wantToggle := [4]byte{byte((19 * 41) & 0xFF), byte((19 * 79) & 0xFF), byte((19 * 113) & 0xFF), 255}
	if px != wantToggle {
		t.Fatalf("toggled layer pixel = %v, want %v", px, wantToggle)
	}
	toggleMemMB := float64(sess.MemoryBytes()) / (1024 * 1024)
	t.Logf("psd-preview 6000x4000x20 wasm linear memory after layer toggle: %.2f MB", toggleMemMB)
	if toggleMemMB > 80 {
		t.Fatalf("wasm linear memory after layer toggle %.2f MB exceeded 80 MB budget", toggleMemMB)
	}

	thumbRes, err := ph.Thumbnail(psdPath, "psd", "image/vnd.adobe.photoshop")
	if err != nil {
		t.Fatalf("Thumbnail: %v", err)
	}
	if _, hasBase64 := thumbRes["imageBase64"]; hasBase64 {
		t.Fatalf("expected binary zero-base64 thumbnail, got imageBase64")
	}
	if _, ok := thumbRes["image"].(*image.RGBA); !ok {
		t.Fatalf("expected direct *image.RGBA in thumbRes[image], got %T", thumbRes["image"])
	}
	img, origW, origH, err := plugin.DecodeThumbnailResult(thumbRes)
	if err != nil {
		t.Fatalf("DecodeThumbnailResult: %v", err)
	}
	if img.Bounds().Dx() != 512 || img.Bounds().Dy() != 341 {
		t.Fatalf("thumbnail dims = %v, want 512x341", img.Bounds().Size())
	}
	if origW != 6000 || origH != 4000 {
		t.Fatalf("original dims = %dx%d, want 6000x4000", origW, origH)
	}
}
