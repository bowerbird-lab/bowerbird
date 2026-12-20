package aisearch

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMatmulAccelMatchesGeneric(t *testing.T) {
	cases := []struct {
		m, n, k int
	}{
		{1, 16, 32},
		{17, 64, 48},
		{197, 768, 768},
		{77, 512, 2048},
	}
	for _, tc := range cases {
		a := make([]float32, tc.m*tc.k)
		bNT := make([]float32, tc.n*tc.k)
		bNN := make([]float32, tc.k*tc.n)
		for i := range a {
			a[i] = float32((i%19)-9) * 0.13
		}
		for i := range bNT {
			bNT[i] = float32((i%23)-11) * 0.07
		}
		for i := range bNN {
			bNN[i] = float32((i%17)-8) * 0.09
		}

		gotNT := make([]float32, tc.m*tc.n)
		wantNT := make([]float32, tc.m*tc.n)
		matmulNT(gotNT, a, bNT, tc.m, tc.n, tc.k)
		matmulNTGeneric(wantNT, a, bNT, tc.m, tc.n, tc.k)
		for i := range gotNT {
			if diff := math.Abs(float64(gotNT[i] - wantNT[i])); diff > 1e-3 {
				t.Fatalf("matmulNT(%d,%d,%d)[%d] = %v, want %v", tc.m, tc.n, tc.k, i, gotNT[i], wantNT[i])
			}
		}

		gotNN := make([]float32, tc.m*tc.n)
		wantNN := make([]float32, tc.m*tc.n)
		matmulNN(gotNN, a, bNN, tc.m, tc.n, tc.k)
		matmulNNGeneric(wantNN, a, bNN, tc.m, tc.n, tc.k)
		for i := range gotNN {
			if diff := math.Abs(float64(gotNN[i] - wantNN[i])); diff > 1e-3 {
				t.Fatalf("matmulNN(%d,%d,%d)[%d] = %v, want %v", tc.m, tc.n, tc.k, i, gotNN[i], wantNN[i])
			}
		}
	}
}

func writeTestSafeTensors(t *testing.T, path string, tensors map[string]struct {
	dtype string
	shape []int
	vals  []float32
}) {
	t.Helper()
	meta := make(map[string]safeTensorMeta, len(tensors))
	var payload []byte
	for name, spec := range tensors {
		start := int64(len(payload))
		switch spec.dtype {
		case "BF16":
			for _, v := range spec.vals {
				u := uint16(math.Float32bits(v) >> 16)
				payload = binary.LittleEndian.AppendUint16(payload, u)
			}
		case "F32":
			for _, v := range spec.vals {
				payload = binary.LittleEndian.AppendUint32(payload, math.Float32bits(v))
			}
		default:
			t.Fatalf("unsupported test dtype %s", spec.dtype)
		}
		meta[name] = safeTensorMeta{
			DType:       spec.dtype,
			Shape:       spec.shape,
			DataOffsets: [2]int64{start, int64(len(payload))},
		}
	}
	hdrBytes, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	var fileBytes []byte
	fileBytes = binary.LittleEndian.AppendUint64(fileBytes, uint64(len(hdrBytes)))
	fileBytes = append(fileBytes, hdrBytes...)
	fileBytes = append(fileBytes, payload...)
	if err := os.WriteFile(path, fileBytes, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMiniCLIPEndToEndAndComposedFusion(t *testing.T) {
	dir := t.TempDir()

	cfg := clipConfig{
		ProjectionDim: 8,
		VisionConfig: clipVisionConfig{
			ImageSize:         8,
			PatchSize:         4,
			HiddenSize:        8,
			IntermediateSize:  16,
			NumHiddenLayers:   1,
			NumAttentionHeads: 2,
			LayerNormEps:      1e-5,
			HiddenAct:         "quick_gelu",
		},
		TextConfig: clipTextConfig{
			VocabSize:             16,
			HiddenSize:            8,
			IntermediateSize:      16,
			NumHiddenLayers:       1,
			NumAttentionHeads:     2,
			MaxPositionEmbeddings: 12,
			LayerNormEps:          1e-5,
			HiddenAct:             "quick_gelu",
		},
	}
	cfgBytes, _ := json.Marshal(cfg)
	if err := os.WriteFile(filepath.Join(dir, "config.json"), cfgBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	prepBytes, _ := json.Marshal(preprocessorConfig{
		Size:      8,
		CropSize:  8,
		ImageMean: [3]float32{0.5, 0.5, 0.5},
		ImageStd:  [3]float32{0.5, 0.5, 0.5},
	})
	if err := os.WriteFile(filepath.Join(dir, "preprocessor_config.json"), prepBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	vocab := map[string]int{
		"<|startoftext|>": 0,
		"<|endoftext|>":   1,
		"c":               2,
		"a":               3,
		"t</w>":           4,
		"ca":              5,
		"cat</w>":         6,
		"d":               7,
		"o":               8,
		"g</w>":           9,
		"dog</w>":         10,
	}
	vocabBytes, _ := json.Marshal(vocab)
	if err := os.WriteFile(filepath.Join(dir, "vocab.json"), vocabBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	merges := "#version: 0.2\nc a\nca t</w>\n"
	if err := os.WriteFile(filepath.Join(dir, "merges.txt"), []byte(merges), 0o644); err != nil {
		t.Fatal(err)
	}

	fill := func(n int, seed float32) []float32 {
		out := make([]float32, n)
		for i := range out {
			out[i] = float32(math.Sin(float64(i+1)*float64(seed))) * 0.25
		}
		return out
	}
	ones := func(n int) []float32 {
		out := make([]float32, n)
		for i := range out {
			out[i] = 1.0
		}
		return out
	}
	zeros := func(n int) []float32 { return make([]float32, n) }

	tensors := map[string]struct {
		dtype string
		shape []int
		vals  []float32
	}{
		"vision_model.embeddings.class_embedding":          {"BF16", []int{8}, fill(8, 1.1)},
		"vision_model.embeddings.patch_embedding.weight":   {"BF16", []int{8, 3, 4, 4}, fill(8*3*4*4, 1.3)},
		"vision_model.embeddings.position_embedding.weight": {"BF16", []int{5, 8}, fill(5*8, 1.5)},
		"vision_model.pre_layrnorm.weight":                 {"BF16", []int{8}, ones(8)},
		"vision_model.pre_layrnorm.bias":                   {"BF16", []int{8}, zeros(8)},
		"vision_model.post_layernorm.weight":               {"BF16", []int{8}, ones(8)},
		"vision_model.post_layernorm.bias":                 {"BF16", []int{8}, zeros(8)},
		"visual_projection.weight":                         {"BF16", []int{8, 8}, fill(64, 1.7)},
		"text_model.embeddings.token_embedding.weight":     {"BF16", []int{16, 8}, fill(16*8, 2.1)},
		"text_model.embeddings.position_embedding.weight":  {"BF16", []int{12, 8}, fill(12*8, 2.3)},
		"text_model.final_layer_norm.weight":               {"BF16", []int{8}, ones(8)},
		"text_model.final_layer_norm.bias":                 {"BF16", []int{8}, zeros(8)},
		"text_projection.weight":                           {"BF16", []int{8, 8}, fill(64, 2.7)},
	}
	for _, prefix := range []string{"vision_model.encoder.layers.0.", "text_model.encoder.layers.0."} {
		tensors[prefix+"layer_norm1.weight"] = struct {
			dtype string
			shape []int
			vals  []float32
		}{"BF16", []int{8}, ones(8)}
		tensors[prefix+"layer_norm1.bias"] = struct {
			dtype string
			shape []int
			vals  []float32
		}{"BF16", []int{8}, zeros(8)}
		tensors[prefix+"self_attn.q_proj.weight"] = struct {
			dtype string
			shape []int
			vals  []float32
		}{"BF16", []int{8, 8}, fill(64, 3.1)}
		tensors[prefix+"self_attn.q_proj.bias"] = struct {
			dtype string
			shape []int
			vals  []float32
		}{"BF16", []int{8}, zeros(8)}
		tensors[prefix+"self_attn.k_proj.weight"] = struct {
			dtype string
			shape []int
			vals  []float32
		}{"BF16", []int{8, 8}, fill(64, 3.2)}
		tensors[prefix+"self_attn.k_proj.bias"] = struct {
			dtype string
			shape []int
			vals  []float32
		}{"BF16", []int{8}, zeros(8)}
		tensors[prefix+"self_attn.v_proj.weight"] = struct {
			dtype string
			shape []int
			vals  []float32
		}{"BF16", []int{8, 8}, fill(64, 3.3)}
		tensors[prefix+"self_attn.v_proj.bias"] = struct {
			dtype string
			shape []int
			vals  []float32
		}{"BF16", []int{8}, zeros(8)}
		tensors[prefix+"self_attn.out_proj.weight"] = struct {
			dtype string
			shape []int
			vals  []float32
		}{"BF16", []int{8, 8}, fill(64, 3.4)}
		tensors[prefix+"self_attn.out_proj.bias"] = struct {
			dtype string
			shape []int
			vals  []float32
		}{"BF16", []int{8}, zeros(8)}
		tensors[prefix+"layer_norm2.weight"] = struct {
			dtype string
			shape []int
			vals  []float32
		}{"BF16", []int{8}, ones(8)}
		tensors[prefix+"layer_norm2.bias"] = struct {
			dtype string
			shape []int
			vals  []float32
		}{"BF16", []int{8}, zeros(8)}
		tensors[prefix+"mlp.fc1.weight"] = struct {
			dtype string
			shape []int
			vals  []float32
		}{"BF16", []int{16, 8}, fill(128, 3.5)}
		tensors[prefix+"mlp.fc1.bias"] = struct {
			dtype string
			shape []int
			vals  []float32
		}{"BF16", []int{16}, zeros(16)}
		tensors[prefix+"mlp.fc2.weight"] = struct {
			dtype string
			shape []int
			vals  []float32
		}{"BF16", []int{8, 16}, fill(128, 3.6)}
		tensors[prefix+"mlp.fc2.bias"] = struct {
			dtype string
			shape []int
			vals  []float32
		}{"BF16", []int{8}, zeros(8)}
	}
	writeTestSafeTensors(t, filepath.Join(dir, "model.safetensors"), tensors)

	model, err := LoadCLIPModel(dir)
	if err != nil {
		t.Fatalf("LoadCLIPModel failed: %v", err)
	}

	ids := model.tokenizer.Encode("Cat")
	if len(ids) != 3 || ids[0] != 0 || ids[1] != 6 || ids[2] != 1 {
		t.Fatalf("unexpected BPE token IDs for 'Cat': %v", ids)
	}

	img := image.NewRGBA(image.Rect(0, 0, 16, 12))
	for y := 0; y < 12; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 15), G: uint8(y * 20), B: 120, A: 255})
		}
	}

	imgVec, err := model.EncodeImage(img)
	if err != nil {
		t.Fatalf("EncodeImage: %v", err)
	}
	txtVec, err := model.EncodeText("cat")
	if err != nil {
		t.Fatalf("EncodeText: %v", err)
	}
	compVec, err := model.EncodeComposed(img, "cat")
	if err != nil {
		t.Fatalf("EncodeComposed: %v", err)
	}

	for name, vec := range map[string][]float32{"img": imgVec, "txt": txtVec, "comp": compVec} {
		if len(vec) != 8 {
			t.Fatalf("%s dim = %d, want 8", name, len(vec))
		}
		var norm float64
		for _, v := range vec {
			norm += float64(v) * float64(v)
		}
		if math.Abs(math.Sqrt(norm)-1.0) > 1e-4 {
			t.Fatalf("%s norm = %v, want 1.0", name, math.Sqrt(norm))
		}
	}

	rawImg, _ := model.EncodeImageRaw(img)
	rawTxt, _ := model.EncodeTextRaw("cat")
	wantComp := make([]float32, 8)
	for i := range wantComp {
		wantComp[i] = rawImg[i] + rawTxt[i]
	}
	l2NormalizeInPlace(wantComp)
	for i := range compVec {
		if math.Abs(float64(compVec[i]-wantComp[i])) > 1e-5 {
			t.Fatalf("composed[%d] = %v, want %v", i, compVec[i], wantComp[i])
		}
	}
}

func TestDownloadBGEVLBaseMockServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("payload:" + filepath.Base(r.URL.Path)))
	}))
	defer srv.Close()

	dir := t.TempDir()
	var progressCalls int
	err := DownloadBGEVLBase(context.Background(), srv.Client(), dir, srv.URL, func(p DownloadProgress) {
		progressCalls++
	})
	if err != nil {
		t.Fatalf("DownloadBGEVLBase: %v", err)
	}
	if progressCalls == 0 {
		t.Fatal("expected progress callbacks")
	}
	ready, size := ModelFilesReady(dir)
	if !ready || size == 0 {
		t.Fatalf("expected ModelFilesReady=true, size>0; got ready=%v size=%d", ready, size)
	}
	unrelated := filepath.Join(dir, "keep-me.txt")
	if err := os.WriteFile(unrelated, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := DeleteModelFiles(dir); err != nil {
		t.Fatalf("DeleteModelFiles: %v", err)
	}
	if ready, _ := ModelFilesReady(dir); ready {
		t.Fatal("expected ModelFilesReady=false after delete")
	}
	if _, err := os.Stat(unrelated); err != nil {
		t.Fatalf("expected unrelated file to be preserved: %v", err)
	}
}

func TestParallelRangeDownload(t *testing.T) {
	payload := make([]byte, 9<<20)
	for i := range payload {
		payload[i] = byte((i*31 + 7) & 0xff)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "model.safetensors", time.Unix(1700000000, 0), bytes.NewReader(payload))
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "model.safetensors")
	var maxDone int64
	if err := downloadFileParallelOrFallback(context.Background(), srv.Client(), srv.URL+"/model.safetensors", dest, func(done, total int64) {
		if done > maxDone {
			maxDone = done
		}
	}); err != nil {
		t.Fatalf("downloadFileParallelOrFallback: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("read downloaded file: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("downloaded payload mismatch: len=%d want=%d", len(got), len(payload))
	}
	if maxDone != int64(len(payload)) {
		t.Fatalf("maxDone = %d, want %d", maxDone, len(payload))
	}
}
