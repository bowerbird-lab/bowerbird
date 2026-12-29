package plugin

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
)

type Scene3DTexture struct {
	Width  int    `json:"width"`
	Height int    `json:"height"`
	RGBA   string `json:"rgba,omitempty"`
	Image  string `json:"image,omitempty"`
}

type Scene3DPrimitive struct {
	Vertices     []float32  `json:"vertices"`
	Indices      []uint32   `json:"indices"`
	BaseColor    [4]float32 `json:"baseColor"`
	TextureIndex int        `json:"textureIndex"`
}

type Scene3DData struct {
	Primitives    []Scene3DPrimitive `json:"primitives"`
	Textures      []Scene3DTexture   `json:"textures,omitempty"`
	MeshCount     int                `json:"meshCount"`
	VertexCount   int                `json:"vertexCount"`
	TriangleCount int                `json:"triangleCount"`
	MaterialCount int                `json:"materialCount"`
	BoundsMin     [3]float32         `json:"boundsMin"`
	BoundsMax     [3]float32         `json:"boundsMax"`
}

func DecodeScene3DData(raw any) (*Scene3DData, error) {
	if raw == nil {
		return nil, errors.New("scene is required")
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	var scene Scene3DData
	if err := json.Unmarshal(b, &scene); err != nil {
		return nil, err
	}
	if len(scene.Primitives) == 0 {
		return nil, errors.New("scene has no renderable primitives")
	}
	return &scene, nil
}

func (s *Scene3DData) DecodedTextures() []*image.RGBA {
	if s == nil || len(s.Textures) == 0 {
		return nil
	}
	out := make([]*image.RGBA, len(s.Textures))
	for i, t := range s.Textures {
		if t.RGBA != "" && t.Width > 0 && t.Height > 0 {
			pix, err := base64.StdEncoding.DecodeString(t.RGBA)
			if err == nil && len(pix) >= t.Width*t.Height*4 {
				out[i] = &image.RGBA{
					Pix:    pix[:t.Width*t.Height*4],
					Stride: t.Width * 4,
					Rect:   image.Rect(0, 0, t.Width, t.Height),
				}
				continue
			}
		}
		if t.Image != "" {
			raw, err := base64.StdEncoding.DecodeString(t.Image)
			if err == nil {
				if img, _, err := image.Decode(bytes.NewReader(raw)); err == nil {
					b := img.Bounds()
					rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
					draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
					out[i] = rgba
				}
			}
		}
	}
	return out
}
