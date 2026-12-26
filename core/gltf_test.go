package core

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

func buildTestTriangleGLB() []byte {
	var bin bytes.Buffer
	verts := []float32{
		-1, 0, 0,
		1, 0, 0,
		0, 2, 0,
	}
	for _, v := range verts {
		_ = binary.Write(&bin, binary.LittleEndian, math.Float32bits(v))
	}
	for _, idx := range []uint16{0, 1, 2} {
		_ = binary.Write(&bin, binary.LittleEndian, idx)
	}
	for bin.Len()%4 != 0 {
		bin.WriteByte(0)
	}

	jsonStr := `{"asset":{"version":"2.0"},"scene":0,"scenes":[{"nodes":[0]}],"nodes":[{"mesh":0}],"meshes":[{"primitives":[{"attributes":{"POSITION":0},"indices":1}]}],"buffers":[{"byteLength":44}],"bufferViews":[{"buffer":0,"byteOffset":0,"byteLength":36},{"buffer":0,"byteOffset":36,"byteLength":6}],"accessors":[{"bufferView":0,"componentType":5126,"count":3,"type":"VEC3"},{"bufferView":1,"componentType":5123,"count":3,"type":"SCALAR"}]}`
	jsonBytes := []byte(jsonStr)
	for len(jsonBytes)%4 != 0 {
		jsonBytes = append(jsonBytes, ' ')
	}

	totalLen := 12 + 8 + len(jsonBytes) + 8 + bin.Len()
	var glb bytes.Buffer
	_ = binary.Write(&glb, binary.LittleEndian, uint32(0x46546C67))
	_ = binary.Write(&glb, binary.LittleEndian, uint32(2))
	_ = binary.Write(&glb, binary.LittleEndian, uint32(totalLen))

	_ = binary.Write(&glb, binary.LittleEndian, uint32(len(jsonBytes)))
	_ = binary.Write(&glb, binary.LittleEndian, uint32(0x4E4F534A))
	glb.Write(jsonBytes)

	_ = binary.Write(&glb, binary.LittleEndian, uint32(bin.Len()))
	_ = binary.Write(&glb, binary.LittleEndian, uint32(0x004E4942))
	glb.Write(bin.Bytes())

	return glb.Bytes()
}

func TestDecodeGLTFSceneTriangleGLB(t *testing.T) {
	scene, err := DecodeGLTFScene(buildTestTriangleGLB(), "")
	if err != nil {
		t.Fatalf("DecodeGLTFScene failed: %v", err)
	}
	if scene.MeshCount != 1 || scene.VertexCount != 3 || scene.TriangleCount != 1 {
		t.Fatalf("unexpected scene stats: meshes=%d verts=%d tris=%d", scene.MeshCount, scene.VertexCount, scene.TriangleCount)
	}
	if scene.BoundsMin[0] != -1 || scene.BoundsMax[0] != 1 || scene.BoundsMax[1] != 2 {
		t.Fatalf("unexpected bounds: min=%v max=%v", scene.BoundsMin, scene.BoundsMax)
	}
}
