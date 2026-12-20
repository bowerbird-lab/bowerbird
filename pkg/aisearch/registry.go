package aisearch

import (
	"image"
	"strings"
)

type Embedder interface {
	ModelID() string
	Dim() int
	EncodeImage(img image.Image) ([]float32, error)
	EncodeImageFile(path string) ([]float32, error)
	EncodeText(text string) ([]float32, error)
	EncodeComposed(img image.Image, text string) ([]float32, error)
	EncodeComposedFile(imagePath, text string) ([]float32, error)
	Close() error
}

type ThresholdPair struct {
	AbsFloor float32
	RelRatio float32
}

type ModalityThresholds struct {
	Relaxed  ThresholdPair
	Balanced ThresholdPair
	Strict   ThresholdPair
}

type ThresholdProfile struct {
	Text     ModalityThresholds
	Image    ModalityThresholds
	Composed ModalityThresholds
}

type ModelSpec struct {
	ID          string
	Slug        string
	Name        string
	Description string
	Languages   []string
	Dim         int
	RepoID      string
	Files       []ModelFileSpec
	Thresholds  ThresholdProfile
	Load        func(modelDir string) (Embedder, error)
}

var defaultBGEVLThresholds = ThresholdProfile{
	Text: ModalityThresholds{
		Relaxed:  ThresholdPair{AbsFloor: 0.06, RelRatio: 0.50},
		Balanced: ThresholdPair{AbsFloor: 0.09, RelRatio: 0.62},
		Strict:   ThresholdPair{AbsFloor: 0.13, RelRatio: 0.75},
	},
	Image: ModalityThresholds{
		Relaxed:  ThresholdPair{AbsFloor: 0.52, RelRatio: 0.70},
		Balanced: ThresholdPair{AbsFloor: 0.62, RelRatio: 0.78},
		Strict:   ThresholdPair{AbsFloor: 0.72, RelRatio: 0.86},
	},
	Composed: ModalityThresholds{
		Relaxed:  ThresholdPair{AbsFloor: 0.16, RelRatio: 0.58},
		Balanced: ThresholdPair{AbsFloor: 0.20, RelRatio: 0.68},
		Strict:   ThresholdPair{AbsFloor: 0.25, RelRatio: 0.78},
	},
}

var registeredModels = []ModelSpec{
	{
		ID:          DefaultModelID,
		Slug:        "bge-vl-base",
		Name:        "BAAI/BGE-VL-base",
		Description: "Lightweight CLIP dual-encoder (~301 MB) for similar-image, English text, and composed image+text search.",
		Languages:   []string{"en"},
		Dim:         EmbeddingDim,
		RepoID:      DefaultModelID,
		Files:       BGEVLBaseFiles,
		Thresholds:  defaultBGEVLThresholds,
		Load: func(modelDir string) (Embedder, error) {
			return LoadCLIPModel(modelDir)
		},
	},
}

func AvailableModels() []ModelSpec {
	out := make([]ModelSpec, len(registeredModels))
	copy(out, registeredModels)
	return out
}

func DefaultModelSpec() ModelSpec {
	return registeredModels[0]
}

func LookupModel(id string) (ModelSpec, bool) {
	trimmed := strings.TrimSpace(id)
	if trimmed == "" {
		return DefaultModelSpec(), true
	}
	for _, spec := range registeredModels {
		if spec.ID == trimmed {
			return spec, true
		}
	}
	return ModelSpec{}, false
}
