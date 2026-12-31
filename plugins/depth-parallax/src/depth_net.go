//go:build wasip1 && wasm

package main

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"math"
)

//go:embed models/fastdepth.f16.bin
var fastDepthF16 []byte

const (
	fastDepthW        = 320
	fastDepthH        = 256
	fastDepthPixels   = fastDepthW * fastDepthH
	fastDepthMaxAct   = 56 * 128 * 160
	fastDepthSkip0Len = 56 * 128 * 160
	fastDepthSkip1Len = 120 * 64 * 80
	fastDepthSkip2Len = 256 * 32 * 40
	uniformSlotBytes  = 256
)

const (
	actNone  uint32 = 0
	actRelu  uint32 = 1
	actRelu6 uint32 = 2
)

type convLayerSpec struct {
	kind   uint8
	inC    uint32
	inH    uint32
	inW    uint32
	outC   uint32
	outH   uint32
	outW   uint32
	kSize  uint32
	stride uint32
	pad    uint32
	act    uint32
	wOff   uint32
	bOff   uint32
	src    uint8
	dst    uint8
}

type resizeLayerSpec struct {
	c       uint32
	inH     uint32
	inW     uint32
	hasSkip uint32
	src     uint8
	skip    uint8
	dst     uint8
}

type netOp struct {
	isResize bool
	conv     convLayerSpec
	resize   resizeLayerSpec
	slot     uint32
}

const (
	bufActA  uint8 = 0
	bufActB  uint8 = 1
	bufSkip0 uint8 = 2
	bufSkip1 uint8 = 3
	bufSkip2 uint8 = 4
	bufRawD  uint8 = 5
)

const (
	convKindStd uint8 = 0
	convKindDW  uint8 = 1
	convKindPW  uint8 = 2
)

type fastDepthWeights struct {
	weightsF32 []byte
	biasesF32  []byte
	ops        []netOp
	slotCount  uint32
}

func halfToFloat32(h uint16) float32 {
	sign := uint32(h&0x8000) << 16
	exp := int((h >> 10) & 0x1F)
	mant := uint32(h & 0x03FF)
	switch exp {
	case 0:
		if mant == 0 {
			return math.Float32frombits(sign)
		}
		exp = -14
		for (mant & 0x0400) == 0 {
			mant <<= 1
			exp--
		}
		mant &= 0x03FF
		return math.Float32frombits(sign | (uint32(exp+127) << 23) | (mant << 13))
	case 31:
		return math.Float32frombits(sign | 0x7F800000 | (mant << 13))
	default:
		return math.Float32frombits(sign | (uint32(exp-15+127) << 23) | (mant << 13))
	}
}

func unpackF16SliceToF32Bytes(src []byte, count uint32) []byte {
	out := make([]byte, int(count)*4)
	for i := uint32(0); i < count; i++ {
		h := binary.LittleEndian.Uint16(src[i*2:])
		v := halfToFloat32(h)
		binary.LittleEndian.PutUint32(out[i*4:], math.Float32bits(v))
	}
	return out
}

func buildFastDepthPlan() (fastDepthWeights, error) {
	if len(fastDepthF16) < 20 || string(fastDepthF16[:4]) != "FD16" {
		return fastDepthWeights{}, errors.New("invalid fastdepth weights header")
	}
	version := binary.LittleEndian.Uint32(fastDepthF16[4:8])
	convCount := binary.LittleEndian.Uint32(fastDepthF16[8:12])
	weightCount := binary.LittleEndian.Uint32(fastDepthF16[12:16])
	biasCount := binary.LittleEndian.Uint32(fastDepthF16[16:20])
	if version != 1 || convCount != 38 {
		return fastDepthWeights{}, errors.New("unexpected fastdepth weights version")
	}
	wBytes := int(weightCount) * 2
	bBytes := int(biasCount) * 2
	if len(fastDepthF16) < 20+wBytes+bBytes {
		return fastDepthWeights{}, errors.New("truncated fastdepth weights")
	}
	wF32 := unpackF16SliceToF32Bytes(fastDepthF16[20:20+wBytes], weightCount)
	bF32 := unpackF16SliceToF32Bytes(fastDepthF16[20+wBytes:20+wBytes+bBytes], biasCount)

	var ops []netOp
	var wOff, bOff, slot uint32

	addConv := func(kind uint8, inC, inH, inW, outC, outH, outW, kSize, stride, pad, act uint32, src, dst uint8) {
		var wLen uint32
		if kind == convKindDW {
			wLen = outC * kSize * kSize
		} else {
			wLen = outC * inC * kSize * kSize
		}
		ops = append(ops, netOp{
			isResize: false,
			conv: convLayerSpec{
				kind:   kind,
				inC:    inC,
				inH:    inH,
				inW:    inW,
				outC:   outC,
				outH:   outH,
				outW:   outW,
				kSize:  kSize,
				stride: stride,
				pad:    pad,
				act:    act,
				wOff:   wOff,
				bOff:   bOff,
				src:    src,
				dst:    dst,
			},
			slot: slot,
		})
		wOff += wLen
		bOff += outC
		slot++
	}

	addResize := func(c, inH, inW, hasSkip uint32, src, skip, dst uint8) {
		ops = append(ops, netOp{
			isResize: true,
			resize: resizeLayerSpec{
				c:       c,
				inH:     inH,
				inW:     inW,
				hasSkip: hasSkip,
				src:     src,
				skip:    skip,
				dst:     dst,
			},
			slot: slot,
		})
		slot++
	}

	addConv(convKindStd, 3, 256, 320, 16, 128, 160, 3, 2, 1, actRelu6, bufActA, bufActB)
	addConv(convKindDW, 16, 128, 160, 16, 128, 160, 3, 1, 1, actRelu6, bufActB, bufActA)
	addConv(convKindPW, 16, 128, 160, 56, 128, 160, 1, 1, 0, actRelu6, bufActA, bufSkip0)

	addConv(convKindDW, 56, 128, 160, 56, 64, 80, 3, 2, 1, actRelu6, bufSkip0, bufActB)
	addConv(convKindPW, 56, 64, 80, 88, 64, 80, 1, 1, 0, actRelu6, bufActB, bufActA)
	addConv(convKindDW, 88, 64, 80, 88, 64, 80, 3, 1, 1, actRelu6, bufActA, bufActB)
	addConv(convKindPW, 88, 64, 80, 120, 64, 80, 1, 1, 0, actRelu6, bufActB, bufSkip1)

	addConv(convKindDW, 120, 64, 80, 120, 32, 40, 3, 2, 1, actRelu6, bufSkip1, bufActB)
	addConv(convKindPW, 120, 32, 40, 144, 32, 40, 1, 1, 0, actRelu6, bufActB, bufActA)
	addConv(convKindDW, 144, 32, 40, 144, 32, 40, 3, 1, 1, actRelu6, bufActA, bufActB)
	addConv(convKindPW, 144, 32, 40, 256, 32, 40, 1, 1, 0, actRelu6, bufActB, bufSkip2)

	addConv(convKindDW, 256, 32, 40, 256, 16, 20, 3, 2, 1, actRelu6, bufSkip2, bufActB)
	addConv(convKindPW, 256, 16, 20, 408, 16, 20, 1, 1, 0, actRelu6, bufActB, bufActA)
	addConv(convKindDW, 408, 16, 20, 408, 16, 20, 3, 1, 1, actRelu6, bufActA, bufActB)
	addConv(convKindPW, 408, 16, 20, 376, 16, 20, 1, 1, 0, actRelu6, bufActB, bufActA)
	addConv(convKindDW, 376, 16, 20, 376, 16, 20, 3, 1, 1, actRelu6, bufActA, bufActB)
	addConv(convKindPW, 376, 16, 20, 272, 16, 20, 1, 1, 0, actRelu6, bufActB, bufActA)
	addConv(convKindDW, 272, 16, 20, 272, 16, 20, 3, 1, 1, actRelu6, bufActA, bufActB)
	addConv(convKindPW, 272, 16, 20, 288, 16, 20, 1, 1, 0, actRelu6, bufActB, bufActA)
	addConv(convKindDW, 288, 16, 20, 288, 16, 20, 3, 1, 1, actRelu6, bufActA, bufActB)
	addConv(convKindPW, 288, 16, 20, 296, 16, 20, 1, 1, 0, actRelu6, bufActB, bufActA)
	addConv(convKindDW, 296, 16, 20, 296, 16, 20, 3, 1, 1, actRelu6, bufActA, bufActB)
	addConv(convKindPW, 296, 16, 20, 328, 16, 20, 1, 1, 0, actRelu6, bufActB, bufActA)

	addConv(convKindDW, 328, 16, 20, 328, 8, 10, 3, 2, 1, actRelu6, bufActA, bufActB)
	addConv(convKindPW, 328, 8, 10, 480, 8, 10, 1, 1, 0, actRelu6, bufActB, bufActA)
	addConv(convKindDW, 480, 8, 10, 480, 8, 10, 3, 1, 1, actRelu6, bufActA, bufActB)
	addConv(convKindPW, 480, 8, 10, 512, 8, 10, 1, 1, 0, actRelu6, bufActB, bufActA)

	addConv(convKindDW, 512, 8, 10, 512, 8, 10, 5, 1, 2, actRelu, bufActA, bufActB)
	addConv(convKindPW, 512, 8, 10, 200, 8, 10, 1, 1, 0, actRelu, bufActB, bufActA)
	addResize(200, 8, 10, 0, bufActA, bufActA, bufActB)

	addConv(convKindDW, 200, 16, 20, 200, 16, 20, 5, 1, 2, actRelu, bufActB, bufActA)
	addConv(convKindPW, 200, 16, 20, 256, 16, 20, 1, 1, 0, actRelu, bufActA, bufActB)
	addResize(256, 16, 20, 1, bufActB, bufSkip2, bufActA)

	addConv(convKindDW, 256, 32, 40, 256, 32, 40, 5, 1, 2, actRelu, bufActA, bufActB)
	addConv(convKindPW, 256, 32, 40, 120, 32, 40, 1, 1, 0, actRelu, bufActB, bufActA)
	addResize(120, 32, 40, 1, bufActA, bufSkip1, bufActB)

	addConv(convKindDW, 120, 64, 80, 120, 64, 80, 5, 1, 2, actRelu, bufActB, bufActA)
	addConv(convKindPW, 120, 64, 80, 56, 64, 80, 1, 1, 0, actRelu, bufActA, bufActB)
	addResize(56, 64, 80, 1, bufActB, bufSkip0, bufActA)

	addConv(convKindDW, 56, 128, 160, 56, 128, 160, 5, 1, 2, actRelu, bufActA, bufActB)
	addConv(convKindPW, 56, 128, 160, 16, 128, 160, 1, 1, 0, actRelu, bufActB, bufActA)

	ops = append(ops, netOp{
		isResize: false,
		conv: convLayerSpec{
			kind:   convKindPW,
			inC:    16,
			inH:    128,
			inW:    160,
			outC:   1,
			outH:   256,
			outW:   320,
			kSize:  2,
			stride: 1,
			pad:    0,
			act:    actRelu,
			wOff:   wOff,
			bOff:   bOff,
			src:    bufActA,
			dst:    bufRawD,
		},
		slot: slot,
	})
	wOff += 16
	bOff += 1
	slot++

	if wOff != weightCount || bOff != biasCount {
		return fastDepthWeights{}, errors.New("fastdepth layer offset mismatch")
	}

	return fastDepthWeights{
		weightsF32: wF32,
		biasesF32:  bF32,
		ops:        ops,
		slotCount:  slot,
	}, nil
}

func encodeFastDepthUniforms(ops []netOp, slotCount uint32) []byte {
	buf := make([]byte, int(slotCount)*uniformSlotBytes)
	for _, op := range ops {
		off := int(op.slot) * uniformSlotBytes
		if op.isResize {
			r := op.resize
			binary.LittleEndian.PutUint32(buf[off:], r.c)
			binary.LittleEndian.PutUint32(buf[off+4:], r.inH)
			binary.LittleEndian.PutUint32(buf[off+8:], r.inW)
			binary.LittleEndian.PutUint32(buf[off+12:], r.hasSkip)
			continue
		}
		c := op.conv
		binary.LittleEndian.PutUint32(buf[off:], c.inC)
		binary.LittleEndian.PutUint32(buf[off+4:], c.inH)
		binary.LittleEndian.PutUint32(buf[off+8:], c.inW)
		binary.LittleEndian.PutUint32(buf[off+12:], c.outC)
		binary.LittleEndian.PutUint32(buf[off+16:], c.outH)
		binary.LittleEndian.PutUint32(buf[off+20:], c.outW)
		binary.LittleEndian.PutUint32(buf[off+24:], c.wOff)
		binary.LittleEndian.PutUint32(buf[off+28:], c.bOff)
		binary.LittleEndian.PutUint32(buf[off+32:], c.kSize)
		binary.LittleEndian.PutUint32(buf[off+36:], c.stride)
		binary.LittleEndian.PutUint32(buf[off+40:], c.pad)
		binary.LittleEndian.PutUint32(buf[off+44:], c.act)
	}
	return buf
}
