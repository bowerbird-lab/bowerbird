package core

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
)

type GLTFScene struct {
	Primitives    []GLTFPrimitive
	Textures      []*image.RGBA
	MeshCount     int
	VertexCount   int
	TriangleCount int
	MaterialCount int
	BoundsMin     [3]float32
	BoundsMax     [3]float32
}

type GLTFPrimitive struct {
	Vertices     []float32
	Indices      []uint32
	BaseColor    [4]float32
	TextureIndex int
}

type gltfRoot struct {
	Scene       *int           `json:"scene"`
	Scenes      []gltfSceneDef `json:"scenes"`
	Nodes       []gltfNodeDef  `json:"nodes"`
	Meshes      []gltfMeshDef  `json:"meshes"`
	Accessors   []gltfAccessor `json:"accessors"`
	BufferViews []gltfBufView  `json:"bufferViews"`
	Buffers     []gltfBuffer   `json:"buffers"`
	Materials   []gltfMaterial `json:"materials"`
	Textures    []gltfTexture  `json:"textures"`
	Images      []gltfImage    `json:"images"`
}

type gltfSceneDef struct {
	Nodes []int `json:"nodes"`
}

type gltfNodeDef struct {
	Mesh        *int      `json:"mesh"`
	Children    []int     `json:"children"`
	Matrix      []float64 `json:"matrix"`
	Translation []float64 `json:"translation"`
	Rotation    []float64 `json:"rotation"`
	Scale       []float64 `json:"scale"`
}

type gltfMeshDef struct {
	Primitives []gltfPrimDef `json:"primitives"`
}

type gltfPrimDef struct {
	Attributes map[string]int `json:"attributes"`
	Indices    *int           `json:"indices"`
	Material   *int           `json:"material"`
	Mode       *int           `json:"mode"`
}

type gltfAccessor struct {
	BufferView    *int   `json:"bufferView"`
	ByteOffset    int    `json:"byteOffset"`
	ComponentType int    `json:"componentType"`
	Count         int    `json:"count"`
	Type          string `json:"type"`
	Normalized    bool   `json:"normalized"`
}

type gltfBufView struct {
	Buffer     int `json:"buffer"`
	ByteOffset int `json:"byteOffset"`
	ByteLength int `json:"byteLength"`
	ByteStride int `json:"byteStride"`
}

type gltfBuffer struct {
	URI        string `json:"uri"`
	ByteLength int    `json:"byteLength"`
}

type gltfMaterial struct {
	PBR *gltfPBR `json:"pbrMetallicRoughness"`
}

type gltfPBR struct {
	BaseColorFactor  []float64        `json:"baseColorFactor"`
	BaseColorTexture *gltfTextureInfo `json:"baseColorTexture"`
}

type gltfTextureInfo struct {
	Index int `json:"index"`
}

type gltfTexture struct {
	Source *int `json:"source"`
}

type gltfImage struct {
	URI        string `json:"uri"`
	BufferView *int   `json:"bufferView"`
	MimeType   string `json:"mimeType"`
}

func ReadGLTFScene(path string) (*GLTFScene, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return DecodeGLTFScene(data, filepath.Dir(path))
}

func DecodeGLTFScene(data []byte, baseDir string) (*GLTFScene, error) {
	var jsonBytes []byte
	var binChunk []byte

	if len(data) >= 12 && binary.LittleEndian.Uint32(data[0:4]) == 0x46546C67 {
		version := binary.LittleEndian.Uint32(data[4:8])
		if version != 2 {
			return nil, fmt.Errorf("unsupported GLB version %d", version)
		}
		totalLen := int(binary.LittleEndian.Uint32(data[8:12]))
		if totalLen > len(data) {
			totalLen = len(data)
		}
		pos := 12
		for pos+8 <= totalLen {
			chunkLen := int(binary.LittleEndian.Uint32(data[pos : pos+4]))
			chunkType := binary.LittleEndian.Uint32(data[pos+4 : pos+8])
			pos += 8
			if chunkLen < 0 || pos+chunkLen > totalLen {
				break
			}
			chunk := data[pos : pos+chunkLen]
			pos += chunkLen
			switch chunkType {
			case 0x4E4F534A:
				jsonBytes = chunk
			case 0x004E4942:
				binChunk = chunk
			}
		}
		if len(jsonBytes) == 0 {
			return nil, errors.New("GLB missing JSON chunk")
		}
	} else {
		jsonBytes = data
	}

	var root gltfRoot
	if err := json.Unmarshal(jsonBytes, &root); err != nil {
		return nil, fmt.Errorf("parse glTF JSON: %w", err)
	}

	buffers := make([][]byte, len(root.Buffers))
	for i, b := range root.Buffers {
		if b.URI == "" {
			if i == 0 && binChunk != nil {
				buffers[i] = binChunk
			}
			continue
		}
		raw, err := loadGLTFURI(b.URI, baseDir)
		if err != nil {
			return nil, err
		}
		buffers[i] = raw
	}

	textures := make([]*image.RGBA, len(root.Textures))
	for i, tex := range root.Textures {
		if tex.Source == nil || *tex.Source < 0 || *tex.Source >= len(root.Images) {
			continue
		}
		imgDef := root.Images[*tex.Source]
		var imgBytes []byte
		if imgDef.BufferView != nil {
			imgBytes = gltfSliceBufferView(&root, buffers, *imgDef.BufferView)
		} else if imgDef.URI != "" {
			imgBytes, _ = loadGLTFURI(imgDef.URI, baseDir)
		}
		if len(imgBytes) > 0 {
			if decoded, _, err := image.Decode(bytes.NewReader(imgBytes)); err == nil && decoded != nil {
				textures[i] = toRGBA(decoded)
			}
		}
	}

	out := &GLTFScene{
		Textures:      textures,
		MeshCount:     len(root.Meshes),
		MaterialCount: len(root.Materials),
		BoundsMin:     [3]float32{math.MaxFloat32, math.MaxFloat32, math.MaxFloat32},
		BoundsMax:     [3]float32{-math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32},
	}

	var rootNodes []int
	if len(root.Scenes) > 0 {
		sceneIdx := 0
		if root.Scene != nil && *root.Scene >= 0 && *root.Scene < len(root.Scenes) {
			sceneIdx = *root.Scene
		}
		rootNodes = root.Scenes[sceneIdx].Nodes
	} else if len(root.Nodes) > 0 {
		for i := range root.Nodes {
			rootNodes = append(rootNodes, i)
		}
	}

	var walk func(nodeIdx int, parentMat [16]float64, depth int)
	walk = func(nodeIdx int, parentMat [16]float64, depth int) {
		if depth > 64 || nodeIdx < 0 || nodeIdx >= len(root.Nodes) {
			return
		}
		node := root.Nodes[nodeIdx]
		local := nodeLocalMatrix(node)
		world := mat4Mul(parentMat, local)
		if node.Mesh != nil && *node.Mesh >= 0 && *node.Mesh < len(root.Meshes) {
			appendGLTFMesh(&root, buffers, root.Meshes[*node.Mesh], world, out)
		}
		for _, ch := range node.Children {
			walk(ch, world, depth+1)
		}
	}

	if len(rootNodes) > 0 {
		for _, ni := range rootNodes {
			walk(ni, mat4Identity(), 0)
		}
	} else {
		for _, mesh := range root.Meshes {
			appendGLTFMesh(&root, buffers, mesh, mat4Identity(), out)
		}
	}

	if len(out.Primitives) == 0 {
		return nil, errors.New("glTF contains no renderable triangle meshes")
	}
	return out, nil
}

func appendGLTFMesh(root *gltfRoot, buffers [][]byte, mesh gltfMeshDef, world [16]float64, out *GLTFScene) {
	normMat := mat3NormalMatrix(world)
	for _, prim := range mesh.Primitives {
		if prim.Mode != nil && *prim.Mode != 4 {
			continue
		}
		posAccIdx, ok := prim.Attributes["POSITION"]
		if !ok {
			continue
		}
		positions := readGLTFVec3(root, buffers, posAccIdx)
		if len(positions) == 0 {
			continue
		}
		var normals [][3]float32
		if normAccIdx, hasNorm := prim.Attributes["NORMAL"]; hasNorm {
			normals = readGLTFVec3(root, buffers, normAccIdx)
		}
		var uvs [][2]float32
		if uvAccIdx, hasUV := prim.Attributes["TEXCOORD_0"]; hasUV {
			uvs = readGLTFVec2(root, buffers, uvAccIdx)
		}

		var indices []uint32
		if prim.Indices != nil {
			indices = readGLTFIndices(root, buffers, *prim.Indices)
		} else {
			indices = make([]uint32, len(positions))
			for i := range positions {
				indices[i] = uint32(i)
			}
		}
		if len(indices) < 3 {
			continue
		}

		worldPos := make([][3]float32, len(positions))
		for i, p := range positions {
			wp := mat4TransformPoint(world, p)
			worldPos[i] = wp
			for k := 0; k < 3; k++ {
				if wp[k] < out.BoundsMin[k] {
					out.BoundsMin[k] = wp[k]
				}
				if wp[k] > out.BoundsMax[k] {
					out.BoundsMax[k] = wp[k]
				}
			}
		}

		worldNorm := make([][3]float32, len(positions))
		if len(normals) == len(positions) {
			for i, n := range normals {
				worldNorm[i] = vec3Normalize(mat3TransformVec(normMat, n))
			}
		} else {
			for i := 0; i+2 < len(indices); i += 3 {
				i0, i1, i2 := indices[i], indices[i+1], indices[i+2]
				if int(i0) >= len(worldPos) || int(i1) >= len(worldPos) || int(i2) >= len(worldPos) {
					continue
				}
				e1 := vec3Sub(worldPos[i1], worldPos[i0])
				e2 := vec3Sub(worldPos[i2], worldPos[i0])
				fn := vec3Cross(e1, e2)
				worldNorm[i0] = vec3Add(worldNorm[i0], fn)
				worldNorm[i1] = vec3Add(worldNorm[i1], fn)
				worldNorm[i2] = vec3Add(worldNorm[i2], fn)
			}
			for i := range worldNorm {
				worldNorm[i] = vec3Normalize(worldNorm[i])
			}
		}

		verts := make([]float32, len(positions)*8)
		for i := range positions {
			base := i * 8
			verts[base] = worldPos[i][0]
			verts[base+1] = worldPos[i][1]
			verts[base+2] = worldPos[i][2]
			verts[base+3] = worldNorm[i][0]
			verts[base+4] = worldNorm[i][1]
			verts[base+5] = worldNorm[i][2]
			if i < len(uvs) {
				verts[base+6] = uvs[i][0]
				verts[base+7] = uvs[i][1]
			}
		}

		baseColor := [4]float32{0.82, 0.84, 0.88, 1.0}
		texIdx := -1
		if prim.Material != nil && *prim.Material >= 0 && *prim.Material < len(root.Materials) {
			mat := root.Materials[*prim.Material]
			if mat.PBR != nil {
				if len(mat.PBR.BaseColorFactor) >= 4 {
					baseColor = [4]float32{
						float32(mat.PBR.BaseColorFactor[0]),
						float32(mat.PBR.BaseColorFactor[1]),
						float32(mat.PBR.BaseColorFactor[2]),
						float32(mat.PBR.BaseColorFactor[3]),
					}
				}
				if mat.PBR.BaseColorTexture != nil && mat.PBR.BaseColorTexture.Index >= 0 && mat.PBR.BaseColorTexture.Index < len(out.Textures) && out.Textures[mat.PBR.BaseColorTexture.Index] != nil {
					texIdx = mat.PBR.BaseColorTexture.Index
				}
			}
		}

		out.Primitives = append(out.Primitives, GLTFPrimitive{
			Vertices:     verts,
			Indices:      indices,
			BaseColor:    baseColor,
			TextureIndex: texIdx,
		})
		out.VertexCount += len(positions)
		out.TriangleCount += len(indices) / 3
	}
}

func loadGLTFURI(uri, baseDir string) ([]byte, error) {
	if strings.HasPrefix(uri, "data:") {
		comma := strings.IndexByte(uri, ',')
		if comma < 0 {
			return nil, errors.New("invalid glTF data URI")
		}
		return base64.StdEncoding.DecodeString(uri[comma+1:])
	}
	if baseDir == "" {
		return nil, errors.New("external glTF URI requires base directory")
	}
	clean, err := CleanRelativePluginPath(uri)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(baseDir, filepath.FromSlash(clean)))
}

func gltfSliceBufferView(root *gltfRoot, buffers [][]byte, idx int) []byte {
	if idx < 0 || idx >= len(root.BufferViews) {
		return nil
	}
	bv := root.BufferViews[idx]
	if bv.Buffer < 0 || bv.Buffer >= len(buffers) {
		return nil
	}
	buf := buffers[bv.Buffer]
	if bv.ByteOffset < 0 || bv.ByteLength < 0 || bv.ByteOffset+bv.ByteLength > len(buf) {
		return nil
	}
	return buf[bv.ByteOffset : bv.ByteOffset+bv.ByteLength]
}

func gltfAccessorSlice(root *gltfRoot, buffers [][]byte, idx int) ([]byte, int, gltfAccessor, bool) {
	if idx < 0 || idx >= len(root.Accessors) {
		return nil, 0, gltfAccessor{}, false
	}
	acc := root.Accessors[idx]
	if acc.BufferView == nil || *acc.BufferView < 0 || *acc.BufferView >= len(root.BufferViews) {
		return nil, 0, acc, false
	}
	bv := root.BufferViews[*acc.BufferView]
	view := gltfSliceBufferView(root, buffers, *acc.BufferView)
	if view == nil || acc.ByteOffset < 0 || acc.ByteOffset > len(view) {
		return nil, 0, acc, false
	}
	return view[acc.ByteOffset:], bv.ByteStride, acc, true
}

func readGLTFVec3(root *gltfRoot, buffers [][]byte, idx int) [][3]float32 {
	data, stride, acc, ok := gltfAccessorSlice(root, buffers, idx)
	if !ok || acc.ComponentType != 5126 || acc.Type != "VEC3" {
		return nil
	}
	if stride == 0 {
		stride = 12
	}
	out := make([][3]float32, 0, acc.Count)
	for i := 0; i < acc.Count; i++ {
		off := i * stride
		if off+12 > len(data) {
			break
		}
		out = append(out, [3]float32{
			math.Float32frombits(binary.LittleEndian.Uint32(data[off : off+4])),
			math.Float32frombits(binary.LittleEndian.Uint32(data[off+4 : off+8])),
			math.Float32frombits(binary.LittleEndian.Uint32(data[off+8 : off+12])),
		})
	}
	return out
}

func readGLTFVec2(root *gltfRoot, buffers [][]byte, idx int) [][2]float32 {
	data, stride, acc, ok := gltfAccessorSlice(root, buffers, idx)
	if !ok || acc.ComponentType != 5126 || acc.Type != "VEC2" {
		return nil
	}
	if stride == 0 {
		stride = 8
	}
	out := make([][2]float32, 0, acc.Count)
	for i := 0; i < acc.Count; i++ {
		off := i * stride
		if off+8 > len(data) {
			break
		}
		out = append(out, [2]float32{
			math.Float32frombits(binary.LittleEndian.Uint32(data[off : off+4])),
			math.Float32frombits(binary.LittleEndian.Uint32(data[off+4 : off+8])),
		})
	}
	return out
}

func readGLTFIndices(root *gltfRoot, buffers [][]byte, idx int) []uint32 {
	data, stride, acc, ok := gltfAccessorSlice(root, buffers, idx)
	if !ok || acc.Type != "SCALAR" {
		return nil
	}
	out := make([]uint32, 0, acc.Count)
	switch acc.ComponentType {
	case 5121:
		if stride == 0 {
			stride = 1
		}
		for i := 0; i < acc.Count && i*stride < len(data); i++ {
			out = append(out, uint32(data[i*stride]))
		}
	case 5123:
		if stride == 0 {
			stride = 2
		}
		for i := 0; i < acc.Count && i*stride+2 <= len(data); i++ {
			out = append(out, uint32(binary.LittleEndian.Uint16(data[i*stride:i*stride+2])))
		}
	case 5125:
		if stride == 0 {
			stride = 4
		}
		for i := 0; i < acc.Count && i*stride+4 <= len(data); i++ {
			out = append(out, binary.LittleEndian.Uint32(data[i*stride:i*stride+4]))
		}
	}
	return out
}

func mat4Identity() [16]float64 {
	return [16]float64{
		1, 0, 0, 0,
		0, 1, 0, 0,
		0, 0, 1, 0,
		0, 0, 0, 1,
	}
}

func nodeLocalMatrix(n gltfNodeDef) [16]float64 {
	if len(n.Matrix) == 16 {
		var m [16]float64
		copy(m[:], n.Matrix)
		return m
	}
	tx, ty, tz := 0.0, 0.0, 0.0
	if len(n.Translation) == 3 {
		tx, ty, tz = n.Translation[0], n.Translation[1], n.Translation[2]
	}
	qx, qy, qz, qw := 0.0, 0.0, 0.0, 1.0
	if len(n.Rotation) == 4 {
		qx, qy, qz, qw = n.Rotation[0], n.Rotation[1], n.Rotation[2], n.Rotation[3]
	}
	sx, sy, sz := 1.0, 1.0, 1.0
	if len(n.Scale) == 3 {
		sx, sy, sz = n.Scale[0], n.Scale[1], n.Scale[2]
	}
	xx, yy, zz := qx*qx, qy*qy, qz*qz
	xy, xz, yz := qx*qy, qx*qz, qy*qz
	wx, wy, wz := qw*qx, qw*qy, qw*qz

	return [16]float64{
		(1 - 2*(yy+zz)) * sx, (2 * (xy + wz)) * sx, (2 * (xz - wy)) * sx, 0,
		(2 * (xy - wz)) * sy, (1 - 2*(xx+zz)) * sy, (2 * (yz + wx)) * sy, 0,
		(2 * (xz + wy)) * sz, (2 * (yz - wx)) * sz, (1 - 2*(xx+yy)) * sz, 0,
		tx, ty, tz, 1,
	}
}

func mat4Mul(a, b [16]float64) [16]float64 {
	var out [16]float64
	for col := 0; col < 4; col++ {
		for row := 0; row < 4; row++ {
			sum := 0.0
			for k := 0; k < 4; k++ {
				sum += a[k*4+row] * b[col*4+k]
			}
			out[col*4+row] = sum
		}
	}
	return out
}

func mat4TransformPoint(m [16]float64, p [3]float32) [3]float32 {
	x, y, z := float64(p[0]), float64(p[1]), float64(p[2])
	return [3]float32{
		float32(m[0]*x + m[4]*y + m[8]*z + m[12]),
		float32(m[1]*x + m[5]*y + m[9]*z + m[13]),
		float32(m[2]*x + m[6]*y + m[10]*z + m[14]),
	}
}

func mat3NormalMatrix(m [16]float64) [9]float64 {
	a, b, c := m[0], m[4], m[8]
	d, e, f := m[1], m[5], m[9]
	g, h, i := m[2], m[6], m[10]

	c00 := e*i - f*h
	c01 := -(d*i - f*g)
	c02 := d*h - e*g
	det := a*c00 + b*c01 + c*c02
	if math.Abs(det) < 1e-10 {
		return [9]float64{1, 0, 0, 0, 1, 0, 0, 0, 1}
	}
	invDet := 1.0 / det
	return [9]float64{
		c00 * invDet, c01 * invDet, c02 * invDet,
		-(b*i - c*h) * invDet, (a*i - c*g) * invDet, -(a*h - b*g) * invDet,
		(b*f - c*e) * invDet, -(a*f - c*d) * invDet, (a*e - b*d) * invDet,
	}
}

func mat3TransformVec(m [9]float64, v [3]float32) [3]float32 {
	x, y, z := float64(v[0]), float64(v[1]), float64(v[2])
	return [3]float32{
		float32(m[0]*x + m[3]*y + m[6]*z),
		float32(m[1]*x + m[4]*y + m[7]*z),
		float32(m[2]*x + m[5]*y + m[8]*z),
	}
}

func vec3Add(a, b [3]float32) [3]float32 {
	return [3]float32{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func vec3Sub(a, b [3]float32) [3]float32 {
	return [3]float32{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func vec3Cross(a, b [3]float32) [3]float32 {
	return [3]float32{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func vec3Normalize(v [3]float32) [3]float32 {
	l := float32(math.Sqrt(float64(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])))
	if l < 1e-6 {
		return [3]float32{0, 1, 0}
	}
	return [3]float32{v[0] / l, v[1] / l, v[2] / l}
}
