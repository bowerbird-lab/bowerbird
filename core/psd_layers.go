package core

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"io"
	"os"
	"strings"
	"unicode/utf16"
)

type PSDDocument struct {
	Info      PSDInfo
	Layers    []PSDLayerPixels
	Composite *image.RGBA
}

type PSDLayerPixels struct {
	Index     int
	Name      string
	Visible   bool
	Opacity   int
	BlendMode string
	Left      int
	Top       int
	Width     int
	Height    int
	Pixels    *image.NRGBA
}

type PSDLayerOverride struct {
	Index   int
	Visible *bool
	Opacity *int
}

type psdChannelSpec struct {
	id     int16
	length int64
}

type psdLayerRecord struct {
	layer    PSDLayerPixels
	channels []psdChannelSpec
}

func ReadPSDDocument(path string) (*PSDDocument, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return DecodePSDDocument(data)
}

func DecodePSDDocument(data []byte) (*PSDDocument, error) {
	if len(data) < 26 || string(data[:4]) != "8BPS" {
		return nil, errors.New("not a Photoshop document")
	}
	version := int(binary.BigEndian.Uint16(data[4:6]))
	if version != 1 && version != 2 {
		return nil, fmt.Errorf("unsupported PSD version %d", version)
	}
	info := PSDInfo{Version: version}
	r := &psdReader{data: data, pos: 6}
	_ = r.skip(6)
	info.Channels = int(r.u16())
	info.Height = int(r.u32())
	info.Width = int(r.u32())
	info.Depth = int(r.u16())
	info.ColorMode = psdColorMode(r.u16())
	if r.err != nil {
		return nil, r.err
	}
	if err := r.skipSection(); err != nil {
		return nil, err
	}
	if err := r.skipSection(); err != nil {
		return nil, err
	}

	var sectionLen int64
	if version == 1 {
		sectionLen = int64(r.u32())
	} else {
		sectionLen = int64(r.u64())
	}
	if r.err != nil {
		return nil, r.err
	}
	sectionEnd := r.pos + int(sectionLen)
	if sectionEnd > len(r.data) || sectionLen < 0 {
		return nil, errors.New("truncated layer section")
	}

	var decodedLayers []PSDLayerPixels
	if sectionLen > 0 {
		decodedLayers = parsePSDLayerSectionWithPixels(r.data[r.pos:sectionEnd], version, info.Depth, info.ColorMode)
		info.Layers = make([]PSDLayer, len(decodedLayers))
		for i, l := range decodedLayers {
			info.Layers[i] = PSDLayer{
				Name:      l.Name,
				Visible:   l.Visible,
				Opacity:   l.Opacity,
				Width:     l.Width,
				Height:    l.Height,
				BlendMode: l.BlendMode,
			}
		}
	}
	r.pos = sectionEnd

	var compRGBA *image.RGBA
	if info.Depth == 8 && (info.ColorMode == "RGB" || info.ColorMode == "Grayscale") && r.pos+2 <= len(r.data) {
		compression := int(binary.BigEndian.Uint16(r.data[r.pos : r.pos+2]))
		r.pos += 2
		if img, err := decodePSDComposite(r.data[r.pos:], &info, compression); err == nil && img != nil {
			compRGBA = toRGBA(img)
		}
	}

	return &PSDDocument{
		Info:      info,
		Layers:    decodedLayers,
		Composite: compRGBA,
	}, nil
}

func (doc *PSDDocument) HasPixelLayers() bool {
	if doc == nil {
		return false
	}
	for i := range doc.Layers {
		if doc.Layers[i].Pixels != nil {
			return true
		}
	}
	return false
}

func (doc *PSDDocument) CompositeLayers(overrides []PSDLayerOverride) *image.RGBA {
	if doc == nil || doc.Info.Width <= 0 || doc.Info.Height <= 0 {
		return nil
	}
	if !doc.HasPixelLayers() {
		if doc.Composite != nil {
			out := image.NewRGBA(doc.Composite.Bounds())
			copy(out.Pix, doc.Composite.Pix)
			return out
		}
		return image.NewRGBA(image.Rect(0, 0, doc.Info.Width, doc.Info.Height))
	}

	ovMap := make(map[int]PSDLayerOverride, len(overrides))
	for _, ov := range overrides {
		ovMap[ov.Index] = ov
	}

	w, h := doc.Info.Width, doc.Info.Height
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))

	for i := range doc.Layers {
		layer := &doc.Layers[i]
		visible := layer.Visible
		opacity := layer.Opacity
		if ov, ok := ovMap[layer.Index]; ok {
			if ov.Visible != nil {
				visible = *ov.Visible
			}
			if ov.Opacity != nil {
				opacity = *ov.Opacity
			}
		}
		if !visible || opacity <= 0 || layer.Pixels == nil {
			continue
		}
		if opacity > 255 {
			opacity = 255
		}
		blendLayerOver(dst, layer.Pixels, layer.Left, layer.Top, opacity, layer.BlendMode)
	}

	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Bounds(), dst, image.Point{}, draw.Src)
	return out
}

func parsePSDLayerSectionWithPixels(section []byte, version, depth int, colorMode string) []PSDLayerPixels {
	r := &psdReader{data: section}
	var layerInfoLen int64
	if version == 1 {
		layerInfoLen = int64(r.u32())
	} else {
		layerInfoLen = int64(r.u64())
	}
	if r.err != nil || layerInfoLen <= 0 || r.pos+int(layerInfoLen) > len(section) {
		return nil
	}
	infoEnd := r.pos + int(layerInfoLen)
	count := int(int16(r.u16()))
	if count < 0 {
		count = -count
	}
	if count <= 0 || count > 4096 {
		return nil
	}

	records := make([]psdLayerRecord, 0, count)
	for i := 0; i < count && r.err == nil && r.pos < infoEnd; i++ {
		top := int(int32(r.u32()))
		left := int(int32(r.u32()))
		bottom := int(int32(r.u32()))
		right := int(int32(r.u32()))
		chCount := int(r.u16())
		if r.err != nil || chCount > 64 {
			break
		}
		chSpecs := make([]psdChannelSpec, chCount)
		for c := 0; c < chCount; c++ {
			cid := int16(r.u16())
			var clen int64
			if version == 1 {
				clen = int64(r.u32())
			} else {
				clen = int64(r.u64())
			}
			chSpecs[c] = psdChannelSpec{id: cid, length: clen}
		}
		sig := string(r.bytes(4))
		if sig != "8BIM" {
			break
		}
		blend := psdBlendName(r.bytes(4))
		opacity := int(r.u8())
		_ = r.u8()
		flags := r.u8()
		_ = r.u8()
		extraLen := int(r.u32())
		extraEnd := r.pos + extraLen
		if r.err != nil || extraEnd > infoEnd {
			break
		}
		extraStart := r.pos
		name := parsePSDLayerExtraName(section[extraStart:extraEnd])
		r.pos = extraEnd

		w := right - left
		h := bottom - top
		if w < 0 {
			w = 0
		}
		if h < 0 {
			h = 0
		}
		records = append(records, psdLayerRecord{
			layer: PSDLayerPixels{
				Index:     i,
				Name:      name,
				Visible:   flags&2 == 0,
				Opacity:   opacity,
				BlendMode: blend,
				Left:      left,
				Top:       top,
				Width:     w,
				Height:    h,
			},
			channels: chSpecs,
		})
	}

	canDecodePixels := depth == 8 && (colorMode == "RGB" || colorMode == "Grayscale")
	out := make([]PSDLayerPixels, len(records))
	for i, rec := range records {
		layer := rec.layer
		w, h := layer.Width, layer.Height
		chPlanes := map[int16][]byte{}
		valid := true
		for _, ch := range rec.channels {
			if ch.length < 0 || r.pos+int(ch.length) > infoEnd {
				valid = false
				break
			}
			raw := section[r.pos : r.pos+int(ch.length)]
			r.pos += int(ch.length)
			if canDecodePixels && w > 0 && h > 0 && int64(w)*int64(h) <= 64_000_000 && (ch.id == -1 || (ch.id >= 0 && ch.id <= 2)) {
				if plane, err := decodePSDChannelData(raw, w, h, version); err == nil {
					chPlanes[ch.id] = plane
				}
			}
		}
		if valid && canDecodePixels && w > 0 && h > 0 && len(chPlanes) > 0 {
			layer.Pixels = assemblePSDLayerNRGBA(w, h, colorMode, chPlanes)
		}
		out[i] = layer
	}
	return out
}

func parsePSDLayerExtraName(extra []byte) string {
	r := &psdReader{data: extra}
	maskLen := int(r.u32())
	if r.err != nil || r.skip(maskLen) != nil {
		return ""
	}
	rangesLen := int(r.u32())
	if r.err != nil || r.skip(rangesLen) != nil {
		return ""
	}
	name := ""
	if r.pos < len(extra) {
		n := int(r.u8())
		if n > 0 && r.pos+n <= len(extra) {
			name = strings.TrimRight(string(extra[r.pos:r.pos+n]), "\x00")
		}
		padded := ((1 + n + 3) / 4) * 4
		r.pos += padded - 1
	}
	for r.pos+12 <= len(extra) {
		sig := string(extra[r.pos : r.pos+4])
		if sig != "8BIM" && sig != "8B64" {
			break
		}
		key := string(extra[r.pos+4 : r.pos+8])
		size := int(binary.BigEndian.Uint32(extra[r.pos+8 : r.pos+12]))
		r.pos += 12
		if size < 0 || r.pos+size > len(extra) {
			break
		}
		block := extra[r.pos : r.pos+size]
		if key == "luni" && len(block) >= 4 {
			charCount := int(binary.BigEndian.Uint32(block[0:4]))
			if charCount > 0 && 4+charCount*2 <= len(block) {
				u16s := make([]uint16, charCount)
				for i := 0; i < charCount; i++ {
					u16s[i] = binary.BigEndian.Uint16(block[4+i*2 : 6+i*2])
				}
				uni := strings.TrimRight(string(utf16.Decode(u16s)), "\x00")
				if uni != "" {
					name = uni
				}
			}
		}
		r.pos += (size + 1) &^ 1
	}
	return name
}

func decodePSDChannelData(raw []byte, w, h, version int) ([]byte, error) {
	if len(raw) < 2 {
		return nil, errors.New("empty channel data")
	}
	compression := int(binary.BigEndian.Uint16(raw[0:2]))
	payload := raw[2:]
	plane := make([]byte, w*h)

	switch compression {
	case 0:
		if len(payload) < len(plane) {
			return nil, errors.New("truncated raw layer channel")
		}
		copy(plane, payload[:len(plane)])
		return plane, nil
	case 1:
		ps := 2
		if version == 2 {
			ps = 4
		}
		tableBytes := h * ps
		if len(payload) < tableBytes {
			return nil, errors.New("truncated RLE layer table")
		}
		pos := tableBytes
		for y := 0; y < h; y++ {
			var n int
			if ps == 2 {
				n = int(binary.BigEndian.Uint16(payload[y*2 : y*2+2]))
			} else {
				n = int(binary.BigEndian.Uint32(payload[y*4 : y*4+4]))
			}
			if pos+n > len(payload) {
				return nil, errors.New("truncated RLE layer row")
			}
			if err := unpackBits(payload[pos:pos+n], plane[y*w:(y+1)*w]); err != nil {
				return nil, err
			}
			pos += n
		}
		return plane, nil
	case 2, 3:
		zr, err := zlib.NewReader(bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		defer zr.Close()
		decoded, err := io.ReadAll(io.LimitReader(zr, int64(len(plane))+1))
		if err != nil || len(decoded) < len(plane) {
			return nil, errors.New("truncated zip layer channel")
		}
		copy(plane, decoded[:len(plane)])
		if compression == 3 {
			for y := 0; y < h; y++ {
				row := plane[y*w : (y+1)*w]
				for x := 1; x < w; x++ {
					row[x] += row[x-1]
				}
			}
		}
		return plane, nil
	default:
		return nil, fmt.Errorf("unsupported layer compression %d", compression)
	}
}

func assemblePSDLayerNRGBA(w, h int, colorMode string, planes map[int16][]byte) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	rPlane := planes[0]
	gPlane := planes[1]
	bPlane := planes[2]
	aPlane := planes[-1]

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			off := idx * 4
			var r, g, b uint8
			if colorMode == "Grayscale" {
				if rPlane != nil {
					r, g, b = rPlane[idx], rPlane[idx], rPlane[idx]
				}
			} else {
				if rPlane != nil {
					r = rPlane[idx]
				}
				if gPlane != nil {
					g = gPlane[idx]
				}
				if bPlane != nil {
					b = bPlane[idx]
				}
			}
			a := uint8(255)
			if aPlane != nil {
				a = aPlane[idx]
			}
			img.Pix[off] = r
			img.Pix[off+1] = g
			img.Pix[off+2] = b
			img.Pix[off+3] = a
		}
	}
	return img
}

func blendLayerOver(dst *image.NRGBA, src *image.NRGBA, offX, offY, opacity int, mode string) {
	dw, dh := dst.Bounds().Dx(), dst.Bounds().Dy()
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	op := float64(opacity) / 255.0

	y0 := max(0, offY)
	y1 := min(dh, offY+sh)
	x0 := max(0, offX)
	x1 := min(dw, offX+sw)

	for y := y0; y < y1; y++ {
		sy := y - offY
		for x := x0; x < x1; x++ {
			sx := x - offX
			sOff := sy*src.Stride + sx*4
			sa := (float64(src.Pix[sOff+3]) / 255.0) * op
			if sa <= 0 {
				continue
			}
			dOff := y*dst.Stride + x*4
			da := float64(dst.Pix[dOff+3]) / 255.0

			sr := float64(src.Pix[sOff]) / 255.0
			sg := float64(src.Pix[sOff+1]) / 255.0
			sb := float64(src.Pix[sOff+2]) / 255.0

			dr := float64(dst.Pix[dOff]) / 255.0
			dg := float64(dst.Pix[dOff+1]) / 255.0
			db := float64(dst.Pix[dOff+2]) / 255.0

			br, bg, bb := applyBlendMode(dr, dg, db, sr, sg, sb, mode)

			outA := sa + da*(1.0-sa)
			if outA <= 0 {
				continue
			}
			invSA := 1.0 - sa
			invDA := 1.0 - da
			outR := (sa*invDA*sr + sa*da*br + invSA*da*dr) / outA
			outG := (sa*invDA*sg + sa*da*bg + invSA*da*dg) / outA
			outB := (sa*invDA*sb + sa*da*bb + invSA*da*db) / outA

			dst.Pix[dOff] = clampByte(outR * 255.0)
			dst.Pix[dOff+1] = clampByte(outG * 255.0)
			dst.Pix[dOff+2] = clampByte(outB * 255.0)
			dst.Pix[dOff+3] = clampByte(outA * 255.0)
		}
	}
}

func applyBlendMode(dr, dg, db, sr, sg, sb float64, mode string) (float64, float64, float64) {
	switch mode {
	case "Multiply":
		return dr * sr, dg * sg, db * sb
	case "Screen":
		return 1 - (1-dr)*(1-sr), 1 - (1-dg)*(1-sg), 1 - (1-db)*(1-sb)
	case "Overlay":
		return overlayChan(dr, sr), overlayChan(dg, sg), overlayChan(db, sb)
	case "Darken":
		return min(dr, sr), min(dg, sg), min(db, sb)
	case "Lighten":
		return max(dr, sr), max(dg, sg), max(db, sb)
	case "Difference":
		return absDiff(dr, sr), absDiff(dg, sg), absDiff(db, sb)
	default:
		return sr, sg, sb
	}
}

func overlayChan(d, s float64) float64 {
	if d < 0.5 {
		return 2 * d * s
	}
	return 1 - 2*(1-d)*(1-s)
}

func absDiff(a, b float64) float64 {
	if a > b {
		return a - b
	}
	return b - a
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

func toRGBA(img image.Image) *image.RGBA {
	if img == nil {
		return nil
	}
	if rgba, ok := img.(*image.RGBA); ok {
		return rgba
	}
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), img, b.Min, draw.Src)
	return out
}
