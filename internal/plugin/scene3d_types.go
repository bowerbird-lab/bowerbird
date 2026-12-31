package plugin

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"math"
)

const maxScene3DTextureDimension = 2048

type Scene3DTexture struct {
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	RGBA     string `json:"rgba,omitempty"`
	Image    string `json:"image,omitempty"`
	ItemID   string `json:"itemId,omitempty"`
	Kind     string `json:"kind,omitempty"`
	RawRGBA  []byte `json:"-"`
	RawImage []byte `json:"-"`
}

type Scene3DCamera struct {
	Pos    [3]float64 `json:"pos"`
	Target [3]float64 `json:"target"`
	FOV    float64    `json:"fov,omitempty"`
}

const (
	Scene3DIndexUint32 uint8 = 0
	Scene3DIndexUint16 uint8 = 1
)

type Scene3DMesh struct {
	Vertices       []float32 `json:"vertices,omitempty"`
	VerticesBase64 string    `json:"verticesBase64,omitempty"`
	Indices        []uint32  `json:"indices,omitempty"`
	IndicesBase64  string    `json:"indicesBase64,omitempty"`
	RawVertices    []byte    `json:"-"`
	RawIndices     []byte    `json:"-"`
	IndexFormat    uint8     `json:"-"`
}

type Scene3DPrimitive struct {
	ID             string      `json:"id,omitempty"`
	MeshID         string      `json:"meshId,omitempty"`
	Vertices       []float32   `json:"vertices,omitempty"`
	VerticesBase64 string      `json:"verticesBase64,omitempty"`
	Indices        []uint32    `json:"indices,omitempty"`
	IndicesBase64  string      `json:"indicesBase64,omitempty"`
	RawVertices    []byte      `json:"-"`
	RawIndices     []byte      `json:"-"`
	IndexFormat    uint8       `json:"-"`
	BaseColor      [4]float32  `json:"baseColor"`
	TextureIndex   int         `json:"textureIndex"`
	HasTransform   bool        `json:"-"`
	Transform      [16]float64 `json:"-"`
}

type Scene3DData struct {
	Meshes        map[string]Scene3DMesh `json:"meshes,omitempty"`
	Primitives    []Scene3DPrimitive     `json:"primitives"`
	Textures      []Scene3DTexture       `json:"textures,omitempty"`
	MeshCount     int                    `json:"meshCount"`
	VertexCount   int                    `json:"vertexCount"`
	TriangleCount int                    `json:"triangleCount"`
	MaterialCount int                    `json:"materialCount"`
	BoundsMin     [3]float32             `json:"boundsMin"`
	BoundsMax     [3]float32             `json:"boundsMax"`
	WorldSpace    bool                   `json:"worldSpace,omitempty"`
	FarPlane      float64                `json:"farPlane,omitempty"`
	Camera        *Scene3DCamera         `json:"camera,omitempty"`
}

func DecodeScene3DData(raw any) (*Scene3DData, error) {
	if raw == nil {
		return nil, errors.New("scene is required")
	}
	if m, ok := raw.(map[string]any); ok {
		return decodeScene3DFromMap(m)
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	var scene Scene3DData
	if err := json.Unmarshal(b, &scene); err != nil {
		return nil, err
	}
	if err := scene.materializeBinaryPrimitives(); err != nil {
		return nil, err
	}
	if len(scene.Primitives) == 0 {
		return nil, errors.New("scene has no renderable primitives")
	}
	return &scene, nil
}

func decodeScene3DFromMap(m map[string]any) (*Scene3DData, error) {
	scene := &Scene3DData{
		MeshCount:     scene3DInt(m["meshCount"]),
		VertexCount:   scene3DInt(m["vertexCount"]),
		TriangleCount: scene3DInt(m["triangleCount"]),
		MaterialCount: scene3DInt(m["materialCount"]),
		BoundsMin:     scene3DVec3(m["boundsMin"]),
		BoundsMax:     scene3DVec3(m["boundsMax"]),
		FarPlane:      scene3DFloat(m["farPlane"]),
	}
	if ws, ok := m["worldSpace"].(bool); ok {
		scene.WorldSpace = ws
	}
	if cm, ok := m["camera"].(map[string]any); ok {
		pos3 := scene3DVec3(cm["pos"])
		tgt3 := scene3DVec3(cm["target"])
		scene.Camera = &Scene3DCamera{
			Pos:    [3]float64{float64(pos3[0]), float64(pos3[1]), float64(pos3[2])},
			Target: [3]float64{float64(tgt3[0]), float64(tgt3[1]), float64(tgt3[2])},
			FOV:    scene3DFloat(cm["fov"]),
		}
	}

	if rawMeshes, ok := m["meshes"].(map[string]any); ok && len(rawMeshes) > 0 {
		scene.Meshes = make(map[string]Scene3DMesh, len(rawMeshes))
		for meshID, rawMesh := range rawMeshes {
			mm, ok := rawMesh.(map[string]any)
			if !ok {
				continue
			}
			var mesh Scene3DMesh
			if vb64, ok := mm["verticesBase64"].(string); ok && vb64 != "" {
				verts, err := decodeFloat32sBase64(vb64)
				if err != nil {
					return nil, err
				}
				mesh.Vertices = verts
			} else if rawVerts, ok := mm["vertices"].([]any); ok {
				verts := make([]float32, len(rawVerts))
				for i, v := range rawVerts {
					verts[i] = float32(scene3DFloat(v))
				}
				mesh.Vertices = verts
			}
			if ib64, ok := mm["indicesBase64"].(string); ok && ib64 != "" {
				idxs, err := decodeUint32sBase64(ib64)
				if err != nil {
					return nil, err
				}
				mesh.Indices = idxs
			} else if rawIdxs, ok := mm["indices"].([]any); ok {
				idxs := make([]uint32, len(rawIdxs))
				for i, v := range rawIdxs {
					idxs[i] = uint32(scene3DInt(v))
				}
				mesh.Indices = idxs
			}
			if len(mesh.Vertices) > 0 && len(mesh.Indices) >= 3 {
				scene.Meshes[meshID] = mesh
			}
		}
	}

	if rawPrims, ok := m["primitives"].([]any); ok {
		scene.Primitives = make([]Scene3DPrimitive, 0, len(rawPrims))
		for _, item := range rawPrims {
			pm, ok := item.(map[string]any)
			if !ok {
				continue
			}
			var prim Scene3DPrimitive
			if id, ok := pm["id"].(string); ok {
				prim.ID = id
			}
			if mid, ok := pm["meshId"].(string); ok {
				prim.MeshID = mid
			}
			prim.BaseColor = scene3DVec4(pm["baseColor"])
			prim.TextureIndex = scene3DInt(pm["textureIndex"])
			if prim.MeshID == "" {
				if vb64, ok := pm["verticesBase64"].(string); ok && vb64 != "" {
					verts, err := decodeFloat32sBase64(vb64)
					if err != nil {
						return nil, err
					}
					prim.Vertices = verts
				} else if rawVerts, ok := pm["vertices"].([]any); ok {
					verts := make([]float32, len(rawVerts))
					for i, v := range rawVerts {
						verts[i] = float32(scene3DFloat(v))
					}
					prim.Vertices = verts
				}
				if ib64, ok := pm["indicesBase64"].(string); ok && ib64 != "" {
					idxs, err := decodeUint32sBase64(ib64)
					if err != nil {
						return nil, err
					}
					prim.Indices = idxs
				} else if rawIdxs, ok := pm["indices"].([]any); ok {
					idxs := make([]uint32, len(rawIdxs))
					for i, v := range rawIdxs {
						idxs[i] = uint32(scene3DInt(v))
					}
					prim.Indices = idxs
				}
			}
			scene.Primitives = append(scene.Primitives, prim)
		}
	}

	if rawTextures, ok := m["textures"].([]any); ok {
		scene.Textures = make([]Scene3DTexture, 0, len(rawTextures))
		for _, item := range rawTextures {
			tm, ok := item.(map[string]any)
			if !ok {
				scene.Textures = append(scene.Textures, Scene3DTexture{})
				continue
			}
			t := Scene3DTexture{
				Width:  scene3DInt(tm["width"]),
				Height: scene3DInt(tm["height"]),
			}
			if s, ok := tm["rgba"].(string); ok {
				t.RGBA = s
			}
			if s, ok := tm["image"].(string); ok {
				t.Image = s
			}
			if s, ok := tm["itemId"].(string); ok {
				t.ItemID = s
			}
			if s, ok := tm["kind"].(string); ok {
				t.Kind = s
			}
			scene.Textures = append(scene.Textures, t)
		}
	}

	if len(scene.Primitives) == 0 {
		return nil, errors.New("scene has no renderable primitives")
	}
	return scene, nil
}

func (s *Scene3DData) materializeBinaryPrimitives() error {
	for id, m := range s.Meshes {
		if len(m.Vertices) == 0 && m.VerticesBase64 != "" {
			verts, err := decodeFloat32sBase64(m.VerticesBase64)
			if err != nil {
				return err
			}
			m.Vertices = verts
			m.VerticesBase64 = ""
		}
		if len(m.Indices) == 0 && m.IndicesBase64 != "" {
			idxs, err := decodeUint32sBase64(m.IndicesBase64)
			if err != nil {
				return err
			}
			m.Indices = idxs
			m.IndicesBase64 = ""
		}
		s.Meshes[id] = m
	}
	for i := range s.Primitives {
		p := &s.Primitives[i]
		if p.MeshID != "" {
			continue
		}
		if len(p.Vertices) == 0 && p.VerticesBase64 != "" {
			verts, err := decodeFloat32sBase64(p.VerticesBase64)
			if err != nil {
				return err
			}
			p.Vertices = verts
			p.VerticesBase64 = ""
		}
		if len(p.Indices) == 0 && p.IndicesBase64 != "" {
			idxs, err := decodeUint32sBase64(p.IndicesBase64)
			if err != nil {
				return err
			}
			p.Indices = idxs
			p.IndicesBase64 = ""
		}
	}
	return nil
}

func decodeFloat32sBase64(s string) ([]float32, error) {
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	if len(raw)%4 != 0 {
		return nil, errors.New("invalid float32 buffer length")
	}
	out := make([]float32, len(raw)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
	}
	return out, nil
}

func decodeUint32sBase64(s string) ([]uint32, error) {
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	if len(raw)%4 != 0 {
		return nil, errors.New("invalid uint32 buffer length")
	}
	out := make([]uint32, len(raw)/4)
	for i := range out {
		out[i] = binary.LittleEndian.Uint32(raw[i*4:])
	}
	return out, nil
}

func scene3DInt(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	case json.Number:
		n, _ := x.Int64()
		return int(n)
	default:
		return 0
	}
}

func scene3DFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case json.Number:
		f, _ := x.Float64()
		return f
	default:
		return 0
	}
}

func scene3DVec3(v any) [3]float32 {
	var out [3]float32
	if arr, ok := v.([]any); ok {
		for i := 0; i < 3 && i < len(arr); i++ {
			out[i] = float32(scene3DFloat(arr[i]))
		}
	}
	return out
}

func scene3DVec4(v any) [4]float32 {
	out := [4]float32{0.82, 0.84, 0.88, 1.0}
	if arr, ok := v.([]any); ok && len(arr) >= 4 {
		for i := 0; i < 4; i++ {
			out[i] = float32(scene3DFloat(arr[i]))
		}
	}
	return out
}

func (s *Scene3DData) DecodeTexture(index int) *image.RGBA {
	if s == nil || index < 0 || index >= len(s.Textures) {
		return nil
	}
	t := s.Textures[index]
	if len(t.RawRGBA) > 0 && t.Width > 0 && t.Height > 0 && len(t.RawRGBA) >= t.Width*t.Height*4 {
		img := &image.RGBA{
			Pix:    t.RawRGBA[:t.Width*t.Height*4],
			Stride: t.Width * 4,
			Rect:   image.Rect(0, 0, t.Width, t.Height),
		}
		return clampScene3DTexture(img, maxScene3DTextureDimension)
	}
	if len(t.RawImage) > 0 {
		if img, _, err := image.Decode(bytes.NewReader(t.RawImage)); err == nil && img != nil {
			return clampScene3DTexture(imageToRGBA(img), maxScene3DTextureDimension)
		}
	}
	if t.RGBA != "" && t.Width > 0 && t.Height > 0 {
		pix, err := base64.StdEncoding.DecodeString(t.RGBA)
		if err == nil && len(pix) >= t.Width*t.Height*4 {
			img := &image.RGBA{
				Pix:    pix[:t.Width*t.Height*4],
				Stride: t.Width * 4,
				Rect:   image.Rect(0, 0, t.Width, t.Height),
			}
			return clampScene3DTexture(img, maxScene3DTextureDimension)
		}
	}
	if t.Image != "" {
		raw, err := base64.StdEncoding.DecodeString(t.Image)
		if err == nil {
			if img, _, err := image.Decode(bytes.NewReader(raw)); err == nil && img != nil {
				return clampScene3DTexture(imageToRGBA(img), maxScene3DTextureDimension)
			}
		}
	}
	return nil
}

func (s *Scene3DData) DecodedTextures() []*image.RGBA {
	if s == nil || len(s.Textures) == 0 {
		return nil
	}
	out := make([]*image.RGBA, len(s.Textures))
	for i := range s.Textures {
		out[i] = s.DecodeTexture(i)
	}
	return out
}

func imageToRGBA(img image.Image) *image.RGBA {
	if r, ok := img.(*image.RGBA); ok && r.Bounds().Min == (image.Point{}) {
		return r
	}
	b := img.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
	return rgba
}

func clampScene3DTexture(src *image.RGBA, maxDim int) *image.RGBA {
	if src == nil || maxDim <= 0 {
		return src
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if w <= maxDim && h <= maxDim {
		return src
	}
	scale := float64(maxDim) / float64(max(w, h))
	nw := max(1, int(math.Round(float64(w)*scale)))
	nh := max(1, int(math.Round(float64(h)*scale)))
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	for y := 0; y < nh; y++ {
		sy := (y * h) / nh
		sOff := sy * src.Stride
		dOff := y * dst.Stride
		for x := 0; x < nw; x++ {
			sx := (x * w) / nw
			sp := sOff + sx*4
			dp := dOff + x*4
			dst.Pix[dp] = src.Pix[sp]
			dst.Pix[dp+1] = src.Pix[sp+1]
			dst.Pix[dp+2] = src.Pix[sp+2]
			dst.Pix[dp+3] = src.Pix[sp+3]
		}
	}
	return dst
}
