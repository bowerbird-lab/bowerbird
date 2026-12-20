package aisearch

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
)

type safeTensorMeta struct {
	DType       string   `json:"dtype"`
	Shape       []int    `json:"shape"`
	DataOffsets [2]int64 `json:"data_offsets"`
}

type safeTensorsFile struct {
	file       *os.File
	dataOffset int64
	tensors    map[string]safeTensorMeta
}

func openSafeTensors(path string) (*safeTensorsFile, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	var hdrLen uint64
	if err := binary.Read(f, binary.LittleEndian, &hdrLen); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("read safetensors header length: %w", err)
	}
	if hdrLen == 0 || hdrLen > 64<<20 {
		_ = f.Close()
		return nil, fmt.Errorf("invalid safetensors header length: %d", hdrLen)
	}
	hdrBytes := make([]byte, hdrLen)
	if _, err := io.ReadFull(f, hdrBytes); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("read safetensors header: %w", err)
	}
	raw := make(map[string]json.RawMessage)
	if err := json.Unmarshal(hdrBytes, &raw); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("parse safetensors header: %w", err)
	}
	tensors := make(map[string]safeTensorMeta, len(raw))
	for k, v := range raw {
		if k == "__metadata__" {
			continue
		}
		var meta safeTensorMeta
		if err := json.Unmarshal(v, &meta); err != nil {
			_ = f.Close()
			return nil, fmt.Errorf("parse tensor %q metadata: %w", k, err)
		}
		tensors[k] = meta
	}
	return &safeTensorsFile{
		file:       f,
		dataOffset: int64(8 + hdrLen),
		tensors:    tensors,
	}, nil
}

func (s *safeTensorsFile) Close() error {
	if s == nil || s.file == nil {
		return nil
	}
	return s.file.Close()
}

func (s *safeTensorsFile) ReadFloat32(name string) ([]float32, []int, error) {
	meta, ok := s.tensors[name]
	if !ok {
		return nil, nil, fmt.Errorf("tensor %q not found", name)
	}
	byteLen := meta.DataOffsets[1] - meta.DataOffsets[0]
	if byteLen < 0 {
		return nil, nil, fmt.Errorf("invalid offsets for tensor %q", name)
	}
	raw := make([]byte, byteLen)
	if _, err := s.file.ReadAt(raw, s.dataOffset+meta.DataOffsets[0]); err != nil {
		return nil, nil, fmt.Errorf("read tensor %q: %w", name, err)
	}
	switch meta.DType {
	case "BF16":
		n := len(raw) / 2
		out := make([]float32, n)
		for i := 0; i < n; i++ {
			bits := uint32(binary.LittleEndian.Uint16(raw[i*2:])) << 16
			out[i] = math.Float32frombits(bits)
		}
		return out, meta.Shape, nil
	case "F32":
		n := len(raw) / 4
		out := make([]float32, n)
		for i := 0; i < n; i++ {
			bits := binary.LittleEndian.Uint32(raw[i*4:])
			out[i] = math.Float32frombits(bits)
		}
		return out, meta.Shape, nil
	case "F16":
		n := len(raw) / 2
		out := make([]float32, n)
		for i := 0; i < n; i++ {
			out[i] = float16ToFloat32(binary.LittleEndian.Uint16(raw[i*2:]))
		}
		return out, meta.Shape, nil
	default:
		return nil, nil, fmt.Errorf("unsupported dtype %q for tensor %q", meta.DType, name)
	}
}

func float16ToFloat32(h uint16) float32 {
	sign := uint32(h>>15) << 31
	exp := uint32((h >> 10) & 0x1F)
	mant := uint32(h & 0x03FF)
	switch exp {
	case 0:
		if mant == 0 {
			return math.Float32frombits(sign)
		}
		for (mant & 0x0400) == 0 {
			mant <<= 1
			exp--
		}
		exp++
		mant &= ^uint32(0x0400)
		return math.Float32frombits(sign | ((exp + 112) << 23) | (mant << 13))
	case 31:
		return math.Float32frombits(sign | 0x7F800000 | (mant << 13))
	default:
		return math.Float32frombits(sign | ((exp + 112) << 23) | (mant << 13))
	}
}
