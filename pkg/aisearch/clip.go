package aisearch

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
)

const EmbeddingDim = 512

type clipConfig struct {
	ProjectionDim int               `json:"projection_dim"`
	TextConfig    clipTextConfig    `json:"text_config"`
	VisionConfig  clipVisionConfig  `json:"vision_config"`
}

type clipTextConfig struct {
	VocabSize             int     `json:"vocab_size"`
	HiddenSize            int     `json:"hidden_size"`
	IntermediateSize      int     `json:"intermediate_size"`
	NumHiddenLayers       int     `json:"num_hidden_layers"`
	NumAttentionHeads     int     `json:"num_attention_heads"`
	MaxPositionEmbeddings int     `json:"max_position_embeddings"`
	LayerNormEps          float32 `json:"layer_norm_eps"`
	HiddenAct             string  `json:"hidden_act"`
}

type clipVisionConfig struct {
	ImageSize         int     `json:"image_size"`
	PatchSize         int     `json:"patch_size"`
	HiddenSize        int     `json:"hidden_size"`
	IntermediateSize  int     `json:"intermediate_size"`
	NumHiddenLayers   int     `json:"num_hidden_layers"`
	NumAttentionHeads int     `json:"num_attention_heads"`
	LayerNormEps      float32 `json:"layer_norm_eps"`
	HiddenAct         string  `json:"hidden_act"`
}

type transformerLayer struct {
	ln1W, ln1B   []float32
	qW, qB       []float32
	kW, kB       []float32
	vW, vB       []float32
	outW, outB   []float32
	ln2W, ln2B   []float32
	fc1W, fc1B   []float32
	fc2W, fc2B   []float32
}

type CLIPModel struct {
	cfg        clipConfig
	preprocess preprocessorConfig
	tokenizer  *clipTokenizer

	visionClassEmbed []float32
	visionPatchW     []float32
	visionPosEmbed   []float32
	visionPreLNW     []float32
	visionPreLNB     []float32
	visionPostLNW    []float32
	visionPostLNB    []float32
	visionLayers     []transformerLayer
	visualProjW      []float32

	textTokenEmbed []float32
	textPosEmbed   []float32
	textFinalLNW   []float32
	textFinalLNB   []float32
	textLayers     []transformerLayer
	textProjW      []float32
}

func LoadCLIPModel(modelDir string) (*CLIPModel, error) {
	cfgBytes, err := os.ReadFile(filepath.Join(modelDir, "config.json"))
	if err != nil {
		return nil, fmt.Errorf("read config.json: %w", err)
	}
	var cfg clipConfig
	if err := json.Unmarshal(cfgBytes, &cfg); err != nil {
		return nil, fmt.Errorf("parse config.json: %w", err)
	}
	if cfg.ProjectionDim <= 0 {
		cfg.ProjectionDim = EmbeddingDim
	}
	if cfg.VisionConfig.LayerNormEps <= 0 {
		cfg.VisionConfig.LayerNormEps = 1e-5
	}
	if cfg.TextConfig.LayerNormEps <= 0 {
		cfg.TextConfig.LayerNormEps = 1e-5
	}
	if cfg.VisionConfig.ImageSize <= 0 {
		cfg.VisionConfig.ImageSize = 224
	}
	if cfg.VisionConfig.PatchSize <= 0 {
		cfg.VisionConfig.PatchSize = 16
	}

	tok, err := loadCLIPTokenizer(
		filepath.Join(modelDir, "vocab.json"),
		filepath.Join(modelDir, "merges.txt"),
		cfg.TextConfig.MaxPositionEmbeddings,
	)
	if err != nil {
		return nil, err
	}

	st, err := openSafeTensors(filepath.Join(modelDir, "model.safetensors"))
	if err != nil {
		return nil, err
	}
	defer st.Close()

	read := func(name string) ([]float32, error) {
		v, _, err := st.ReadFloat32(name)
		return v, err
	}
	readEither := func(primary, fallback string) ([]float32, error) {
		v, _, err := st.ReadFloat32(primary)
		if err == nil {
			return v, nil
		}
		v, _, err = st.ReadFloat32(fallback)
		return v, err
	}

	m := &CLIPModel{
		cfg:          cfg,
		preprocess:   loadPreprocessorConfig(filepath.Join(modelDir, "preprocessor_config.json")),
		tokenizer:    tok,
		visionLayers: make([]transformerLayer, cfg.VisionConfig.NumHiddenLayers),
		textLayers:   make([]transformerLayer, cfg.TextConfig.NumHiddenLayers),
	}

	if m.visionClassEmbed, err = read("vision_model.embeddings.class_embedding"); err != nil {
		return nil, err
	}
	if m.visionPatchW, err = read("vision_model.embeddings.patch_embedding.weight"); err != nil {
		return nil, err
	}
	if m.visionPosEmbed, err = read("vision_model.embeddings.position_embedding.weight"); err != nil {
		return nil, err
	}
	if m.visionPreLNW, err = readEither("vision_model.pre_layrnorm.weight", "vision_model.pre_layernorm.weight"); err != nil {
		return nil, err
	}
	if m.visionPreLNB, err = readEither("vision_model.pre_layrnorm.bias", "vision_model.pre_layernorm.bias"); err != nil {
		return nil, err
	}
	if m.visionPostLNW, err = read("vision_model.post_layernorm.weight"); err != nil {
		return nil, err
	}
	if m.visionPostLNB, err = read("vision_model.post_layernorm.bias"); err != nil {
		return nil, err
	}
	if m.visualProjW, err = read("visual_projection.weight"); err != nil {
		return nil, err
	}

	for i := 0; i < cfg.VisionConfig.NumHiddenLayers; i++ {
		prefix := fmt.Sprintf("vision_model.encoder.layers.%d.", i)
		layer, err := loadTransformerLayer(st, prefix)
		if err != nil {
			return nil, err
		}
		m.visionLayers[i] = layer
	}

	if m.textTokenEmbed, err = read("text_model.embeddings.token_embedding.weight"); err != nil {
		return nil, err
	}
	if m.textPosEmbed, err = read("text_model.embeddings.position_embedding.weight"); err != nil {
		return nil, err
	}
	if m.textFinalLNW, err = read("text_model.final_layer_norm.weight"); err != nil {
		return nil, err
	}
	if m.textFinalLNB, err = read("text_model.final_layer_norm.bias"); err != nil {
		return nil, err
	}
	if m.textProjW, err = read("text_projection.weight"); err != nil {
		return nil, err
	}

	for i := 0; i < cfg.TextConfig.NumHiddenLayers; i++ {
		prefix := fmt.Sprintf("text_model.encoder.layers.%d.", i)
		layer, err := loadTransformerLayer(st, prefix)
		if err != nil {
			return nil, err
		}
		m.textLayers[i] = layer
	}

	return m, nil
}

func loadTransformerLayer(st *safeTensorsFile, prefix string) (transformerLayer, error) {
	read := func(suffix string) ([]float32, error) {
		v, _, err := st.ReadFloat32(prefix + suffix)
		return v, err
	}
	var l transformerLayer
	var err error
	if l.ln1W, err = read("layer_norm1.weight"); err != nil {
		return l, err
	}
	if l.ln1B, err = read("layer_norm1.bias"); err != nil {
		return l, err
	}
	if l.qW, err = read("self_attn.q_proj.weight"); err != nil {
		return l, err
	}
	if l.qB, err = read("self_attn.q_proj.bias"); err != nil {
		return l, err
	}
	if l.kW, err = read("self_attn.k_proj.weight"); err != nil {
		return l, err
	}
	if l.kB, err = read("self_attn.k_proj.bias"); err != nil {
		return l, err
	}
	if l.vW, err = read("self_attn.v_proj.weight"); err != nil {
		return l, err
	}
	if l.vB, err = read("self_attn.v_proj.bias"); err != nil {
		return l, err
	}
	if l.outW, err = read("self_attn.out_proj.weight"); err != nil {
		return l, err
	}
	if l.outB, err = read("self_attn.out_proj.bias"); err != nil {
		return l, err
	}
	if l.ln2W, err = read("layer_norm2.weight"); err != nil {
		return l, err
	}
	if l.ln2B, err = read("layer_norm2.bias"); err != nil {
		return l, err
	}
	if l.fc1W, err = read("mlp.fc1.weight"); err != nil {
		return l, err
	}
	if l.fc1B, err = read("mlp.fc1.bias"); err != nil {
		return l, err
	}
	if l.fc2W, err = read("mlp.fc2.weight"); err != nil {
		return l, err
	}
	if l.fc2B, err = read("mlp.fc2.bias"); err != nil {
		return l, err
	}
	return l, nil
}

func (m *CLIPModel) ModelID() string {
	return DefaultModelID
}

func (m *CLIPModel) Close() error {
	return nil
}

func (m *CLIPModel) Dim() int {
	if m == nil || m.cfg.ProjectionDim <= 0 {
		return EmbeddingDim
	}
	return m.cfg.ProjectionDim
}

func (m *CLIPModel) EncodeImage(img image.Image) ([]float32, error) {
	raw, err := m.EncodeImageRaw(img)
	if err != nil {
		return nil, err
	}
	l2NormalizeInPlace(raw)
	return raw, nil
}

func (m *CLIPModel) EncodeImageFile(path string) ([]float32, error) {
	img, err := decodeImageFile(path)
	if err != nil {
		return nil, err
	}
	return m.EncodeImage(img)
}

func (m *CLIPModel) EncodeImageFileRaw(path string) ([]float32, error) {
	img, err := decodeImageFile(path)
	if err != nil {
		return nil, err
	}
	return m.EncodeImageRaw(img)
}

func (m *CLIPModel) EncodeText(text string) ([]float32, error) {
	raw, err := m.EncodeTextRaw(text)
	if err != nil {
		return nil, err
	}
	l2NormalizeInPlace(raw)
	return raw, nil
}

func (m *CLIPModel) EncodeComposed(img image.Image, text string) ([]float32, error) {
	hasImg := img != nil
	hasText := strings.TrimSpace(text) != ""
	if !hasImg && !hasText {
		return nil, errors.New("image and text cannot both be empty")
	}
	if hasImg && !hasText {
		return m.EncodeImage(img)
	}
	if !hasImg && hasText {
		return m.EncodeText(text)
	}
	imgRaw, err := m.EncodeImageRaw(img)
	if err != nil {
		return nil, err
	}
	txtRaw, err := m.EncodeTextRaw(text)
	if err != nil {
		return nil, err
	}
	out := make([]float32, len(imgRaw))
	for i := range out {
		out[i] = imgRaw[i] + txtRaw[i]
	}
	l2NormalizeInPlace(out)
	return out, nil
}

func (m *CLIPModel) EncodeComposedFile(imagePath, text string) ([]float32, error) {
	var img image.Image
	if strings.TrimSpace(imagePath) != "" {
		var err error
		img, err = decodeImageFile(imagePath)
		if err != nil {
			return nil, err
		}
	}
	return m.EncodeComposed(img, text)
}

func (m *CLIPModel) EncodeImageRaw(img image.Image) ([]float32, error) {
	if m == nil {
		return nil, errors.New("model is not loaded")
	}
	if img == nil {
		return nil, errors.New("image is nil")
	}
	vc := m.cfg.VisionConfig
	pixels := preprocessImage(img, m.preprocess)

	grid := vc.ImageSize / vc.PatchSize
	numPatches := grid * grid
	patchDim := 3 * vc.PatchSize * vc.PatchSize
	patches := make([]float32, numPatches*patchDim)
	plane := vc.ImageSize * vc.ImageSize
	ps := vc.PatchSize

	for py := 0; py < grid; py++ {
		for px := 0; px < grid; px++ {
			row := (py*grid + px) * patchDim
			dst := 0
			for c := 0; c < 3; c++ {
				cOff := c * plane
				for dy := 0; dy < ps; dy++ {
					yOff := cOff + (py*ps+dy)*vc.ImageSize + px*ps
					copy(patches[row+dst:row+dst+ps], pixels[yOff:yOff+ps])
					dst += ps
				}
			}
		}
	}

	seqLen := numPatches + 1
	d := vc.HiddenSize
	x := make([]float32, seqLen*d)
	copy(x[:d], m.visionClassEmbed)
	matmulNT(x[d:], patches, m.visionPatchW, numPatches, d, patchDim)

	for i := range x {
		x[i] += m.visionPosEmbed[i]
	}
	layerNormRows(x, x, m.visionPreLNW, m.visionPreLNB, seqLen, d, vc.LayerNormEps)

	useQuickGELU := vc.HiddenAct == "" || vc.HiddenAct == "quick_gelu"
	runTransformerStack(x, m.visionLayers, seqLen, d, vc.IntermediateSize, vc.NumAttentionHeads, vc.LayerNormEps, false, useQuickGELU)

	cls := make([]float32, d)
	layerNormRow(cls, x[:d], m.visionPostLNW, m.visionPostLNB, vc.LayerNormEps)

	proj := make([]float32, m.cfg.ProjectionDim)
	matmulNT(proj, cls, m.visualProjW, 1, m.cfg.ProjectionDim, d)
	return proj, nil
}

func (m *CLIPModel) EncodeTextRaw(text string) ([]float32, error) {
	if m == nil {
		return nil, errors.New("model is not loaded")
	}
	tc := m.cfg.TextConfig
	ids := m.tokenizer.Encode(text)
	seqLen := len(ids)
	d := tc.HiddenSize
	x := make([]float32, seqLen*d)
	for i, id := range ids {
		if id < 0 || id >= tc.VocabSize {
			id = m.tokenizer.eosID
		}
		tokRow := m.textTokenEmbed[id*d : (id+1)*d]
		posRow := m.textPosEmbed[i*d : (i+1)*d]
		dst := x[i*d : (i+1)*d]
		for j := 0; j < d; j++ {
			dst[j] = tokRow[j] + posRow[j]
		}
	}

	useQuickGELU := tc.HiddenAct == "" || tc.HiddenAct == "quick_gelu"
	runTransformerStack(x, m.textLayers, seqLen, d, tc.IntermediateSize, tc.NumAttentionHeads, tc.LayerNormEps, true, useQuickGELU)

	eosRow := x[(seqLen-1)*d : seqLen*d]
	normed := make([]float32, d)
	layerNormRow(normed, eosRow, m.textFinalLNW, m.textFinalLNB, tc.LayerNormEps)

	proj := make([]float32, m.cfg.ProjectionDim)
	matmulNT(proj, normed, m.textProjW, 1, m.cfg.ProjectionDim, d)
	return proj, nil
}

func runTransformerStack(
	x []float32,
	layers []transformerLayer,
	seqLen int,
	d int,
	inter int,
	numHeads int,
	eps float32,
	causal bool,
	quickGELU bool,
) {
	headDim := d / numHeads
	scale := float32(1.0 / math.Sqrt(float64(headDim)))

	normBuf := make([]float32, seqLen*d)
	qBuf := make([]float32, seqLen*d)
	kBuf := make([]float32, seqLen*d)
	vBuf := make([]float32, seqLen*d)
	ctxBuf := make([]float32, seqLen*d)
	outBuf := make([]float32, seqLen*d)
	mlpBuf := make([]float32, seqLen*inter)
	scores := make([]float32, seqLen*seqLen)
	qHead := make([]float32, seqLen*headDim)
	kHead := make([]float32, seqLen*headDim)
	vHead := make([]float32, seqLen*headDim)
	cHead := make([]float32, seqLen*headDim)

	for i := range layers {
		l := &layers[i]

		layerNormRows(normBuf, x, l.ln1W, l.ln1B, seqLen, d, eps)
		matmulNT(qBuf, normBuf, l.qW, seqLen, d, d)
		addBiasRows(qBuf, l.qB, seqLen, d)
		matmulNT(kBuf, normBuf, l.kW, seqLen, d, d)
		addBiasRows(kBuf, l.kB, seqLen, d)
		matmulNT(vBuf, normBuf, l.vW, seqLen, d, d)
		addBiasRows(vBuf, l.vB, seqLen, d)

		for h := 0; h < numHeads; h++ {
			hOff := h * headDim
			for s := 0; s < seqLen; s++ {
				src := s*d + hOff
				dst := s * headDim
				copy(qHead[dst:dst+headDim], qBuf[src:src+headDim])
				copy(kHead[dst:dst+headDim], kBuf[src:src+headDim])
				copy(vHead[dst:dst+headDim], vBuf[src:src+headDim])
			}
			matmulNT(scores, qHead, kHead, seqLen, seqLen, headDim)
			for r := 0; r < seqLen; r++ {
				row := scores[r*seqLen : (r+1)*seqLen]
				maxVal := float32(-math.MaxFloat32)
				limit := seqLen
				if causal {
					limit = r + 1
				}
				for c := 0; c < limit; c++ {
					v := row[c] * scale
					row[c] = v
					if v > maxVal {
						maxVal = v
					}
				}
				var sum float32
				for c := 0; c < limit; c++ {
					e := float32(math.Exp(float64(row[c] - maxVal)))
					row[c] = e
					sum += e
				}
				inv := float32(1.0) / sum
				for c := 0; c < limit; c++ {
					row[c] *= inv
				}
				for c := limit; c < seqLen; c++ {
					row[c] = 0
				}
			}
			matmulNN(cHead, scores, vHead, seqLen, headDim, seqLen)
			for s := 0; s < seqLen; s++ {
				copy(ctxBuf[s*d+hOff:s*d+hOff+headDim], cHead[s*headDim:(s+1)*headDim])
			}
		}

		matmulNT(outBuf, ctxBuf, l.outW, seqLen, d, d)
		addBiasRows(outBuf, l.outB, seqLen, d)
		addInPlace(x, outBuf)

		layerNormRows(normBuf, x, l.ln2W, l.ln2B, seqLen, d, eps)
		matmulNT(mlpBuf, normBuf, l.fc1W, seqLen, inter, d)
		addBiasRows(mlpBuf, l.fc1B, seqLen, inter)
		if quickGELU {
			quickGELUInPlace(mlpBuf)
		} else {
			geluInPlace(mlpBuf)
		}
		matmulNT(outBuf, mlpBuf, l.fc2W, seqLen, d, inter)
		addBiasRows(outBuf, l.fc2B, seqLen, d)
		addInPlace(x, outBuf)
	}
}

func layerNormRows(dst, src, w, b []float32, rows, d int, eps float32) {
	for r := 0; r < rows; r++ {
		layerNormRow(dst[r*d:(r+1)*d], src[r*d:(r+1)*d], w, b, eps)
	}
}

func layerNormRow(dst, src, w, b []float32, eps float32) {
	var mean float32
	for _, v := range src {
		mean += v
	}
	mean /= float32(len(src))
	var variance float32
	for _, v := range src {
		diff := v - mean
		variance += diff * diff
	}
	variance /= float32(len(src))
	invStd := float32(1.0 / math.Sqrt(float64(variance+eps)))
	for i, v := range src {
		dst[i] = (v-mean)*invStd*w[i] + b[i]
	}
}

func addBiasRows(x, bias []float32, rows, d int) {
	for r := 0; r < rows; r++ {
		row := x[r*d : (r+1)*d]
		for j := 0; j < d; j++ {
			row[j] += bias[j]
		}
	}
}

func addInPlace(dst, src []float32) {
	for i := range dst {
		dst[i] += src[i]
	}
}

func quickGELUInPlace(x []float32) {
	for i, v := range x {
		x[i] = v / float32(1.0+math.Exp(float64(-1.702*v)))
	}
}

func geluInPlace(x []float32) {
	const invSqrt2 = 0.7071067811865476
	for i, v := range x {
		x[i] = 0.5 * v * float32(1.0+math.Erf(float64(v)*invSqrt2))
	}
}

func l2NormalizeInPlace(v []float32) {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	norm := math.Sqrt(sum)
	if norm <= 1e-12 {
		return
	}
	inv := float32(1.0 / norm)
	for i := range v {
		v[i] *= inv
	}
}

func CosineSimilarity(a, b []float32) float32 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
	}
	return float32(dot)
}
