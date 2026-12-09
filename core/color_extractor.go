package core

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"slices"
	"strings"
	"sync"
)

var (
	gifReadBufPool = sync.Pool{
		New: func() any {
			b := make([]byte, 32768)
			return &b
		},
	}
	jpegExifBufPool = sync.Pool{
		New: func() any {
			b := make([]byte, 65536)
			return &b
		},
	}
	colorBucketPool = sync.Pool{
		New: func() any {
			return new([4096]colorBucket)
		},
	}
)

const hexDigitsUpper = "0123456789ABCDEF"

func formatHexRGB(r, g, b uint8) string {
	var buf [7]byte
	buf[0] = '#'
	buf[1] = hexDigitsUpper[r>>4]
	buf[2] = hexDigitsUpper[r&0x0F]
	buf[3] = hexDigitsUpper[g>>4]
	buf[4] = hexDigitsUpper[g&0x0F]
	buf[5] = hexDigitsUpper[b>>4]
	buf[6] = hexDigitsUpper[b&0x0F]
	return string(buf[:])
}

type colorBucket struct {
	rSum  uint64
	gSum  uint64
	bSum  uint64
	count uint64
}

type quantColor struct {
	r     uint8
	g     uint8
	b     uint8
	hex   string
	count uint64
}

// ExtractPaletteAndMeta analyzes a decoded image (and optional scaled RGBA thumbnail)
// to extract up to maxColors dominant hex colors (#RRGGBB) and rich ImageMeta.
func ExtractPaletteAndMeta(origImg image.Image, sampleImg *image.RGBA, origW, origH int, ext string, filePath string) (string, []string, *ImageMeta) {
	meta := &ImageMeta{
		ColorModel:  detectColorModelName(origImg.ColorModel()),
		ColorSpace:  "sRGB",
		BitDepth:    detectBitDepth(origImg.ColorModel()),
		AspectRatio: computeAspectRatioString(origW, origH),
		Orientation: computeOrientation(origW, origH),
		Megapixels:  fmt.Sprintf("%.2f MP", float64(origW*origH)/1_000_000.0),
	}

	if strings.EqualFold(ext, "gif") {
		meta.Animated = checkGIFAnimated(filePath)
	}
	if strings.EqualFold(ext, "jpg") || strings.EqualFold(ext, "jpeg") {
		makeStr, modelStr, dateStr := parseBasicJPEGExif(filePath)
		meta.ExifMake = makeStr
		meta.ExifModel = modelStr
		meta.ExifDate = dateStr
	}

	// Quantize colors from sampleImg (4-bit per channel = 4096 buckets).
	// Using a pooled fixed array + active key list eliminates map hashing and per-bucket heap allocations.
	buckets := colorBucketPool.Get().(*[4096]colorBucket)
	var activeKeyBuf [256]uint16
	activeKeys := activeKeyBuf[:0]
	defer func() {
		for _, k := range activeKeys {
			buckets[k] = colorBucket{}
		}
		colorBucketPool.Put(buckets)
	}()
	hasAlpha := false

	bounds := sampleImg.Bounds()
	w := bounds.Dx()
	h := bounds.Dy()
	stepX := 1
	stepY := 1
	if w > 96 {
		stepX = w / 96
	}
	if h > 96 {
		stepY = h / 96
	}

	pix := sampleImg.Pix
	stride := sampleImg.Stride
	minX, maxX := bounds.Min.X, bounds.Max.X
	minY, maxY := bounds.Min.Y, bounds.Max.Y
	stepXBytes := stepX * 4

	for y := minY; y < maxY; y += stepY {
		rowOff := (y - minY) * stride
		for x := minX; x < maxX; x += stepX {
			r := pix[rowOff+0]
			g := pix[rowOff+1]
			b := pix[rowOff+2]
			a := pix[rowOff+3]
			rowOff += stepXBytes

			if a < 250 {
				hasAlpha = true
			}
			if a < 48 {
				// Ignore transparent pixels for color palette extraction
				continue
			}

			// Un-premultiply if needed
			if a < 255 {
				ai := int(a)
				r = uint8(min(255, int(r)*255/ai))
				g = uint8(min(255, int(g)*255/ai))
				b = uint8(min(255, int(b)*255/ai))
			}

			key := (uint16(r>>4) << 8) | (uint16(g>>4) << 4) | uint16(b>>4)
			bkt := &buckets[key]
			if bkt.count == 0 {
				activeKeys = append(activeKeys, key)
			}
			bkt.rSum += uint64(r)
			bkt.gSum += uint64(g)
			bkt.bSum += uint64(b)
			bkt.count++
		}
	}

	meta.HasAlpha = hasAlpha

	candidates := make([]quantColor, 0, len(activeKeys))
	for _, key := range activeKeys {
		bkt := &buckets[key]
		r := uint8(bkt.rSum / bkt.count)
		g := uint8(bkt.gSum / bkt.count)
		b := uint8(bkt.bSum / bkt.count)
		candidates = append(candidates, quantColor{
			r:     r,
			g:     g,
			b:     b,
			count: bkt.count,
		})
	}

	slices.SortFunc(candidates, func(a, b quantColor) int {
		if a.count > b.count {
			return -1
		}
		if a.count < b.count {
			return 1
		}
		return 0
	})

	// Merge perceptually close colors so the 6 palette swatches are distinct
	const maxPalette = 6
	const minColorDistanceSq = 38.0 * 38.0
	var selected [maxPalette]quantColor
	selLen := 0

	for _, c := range candidates {
		tooClose := false
		for i := 0; i < selLen; i++ {
			sel := selected[i]
			if perceptualColorDistanceSq(c.r, c.g, c.b, sel.r, sel.g, sel.b) < minColorDistanceSq {
				tooClose = true
				break
			}
		}
		if !tooClose {
			selected[selLen] = c
			selLen++
			if selLen >= maxPalette {
				break
			}
		}
	}

	// If strict distance filtered too many on a monochrome image, fill remaining slots
	if selLen < maxPalette {
		for _, c := range candidates {
			exists := false
			for i := 0; i < selLen; i++ {
				sel := selected[i]
				if sel.r == c.r && sel.g == c.g && sel.b == c.b {
					exists = true
					break
				}
			}
			if !exists {
				selected[selLen] = c
				selLen++
				if selLen >= maxPalette {
					break
				}
			}
		}
	}

	palette := make([]string, selLen)
	for i := 0; i < selLen; i++ {
		s := selected[i]
		palette[i] = formatHexRGB(s.r, s.g, s.b)
	}
	dominant := ""
	if len(palette) > 0 {
		dominant = palette[0]
	}

	return dominant, palette, meta
}

func perceptualColorDistanceSq(r1, g1, b1, r2, g2, b2 uint8) float64 {
	rmean := (float64(r1) + float64(r2)) * 0.5
	dr := float64(r1) - float64(r2)
	dg := float64(g1) - float64(g2)
	db := float64(b1) - float64(b2)
	weightR := 2.0 + rmean*(1.0/256.0)
	weightG := 4.0
	weightB := 2.0 + (255.0-rmean)*(1.0/256.0)
	return weightR*dr*dr + weightG*dg*dg + weightB*db*db
}

func perceptualColorDistance(r1, g1, b1, r2, g2, b2 uint8) float64 {
	return math.Sqrt(perceptualColorDistanceSq(r1, g1, b1, r2, g2, b2))
}

func detectColorModelName(cm color.Model) string {
	switch cm {
	case color.RGBAModel, color.NRGBAModel:
		return "RGBA"
	case color.RGBA64Model, color.NRGBA64Model:
		return "RGBA (16-bit)"
	case color.YCbCrModel:
		return "RGB (YCbCr)"
	case color.CMYKModel:
		return "CMYK"
	case color.GrayModel, color.Gray16Model:
		return "Grayscale"
	case color.AlphaModel, color.Alpha16Model:
		return "Alpha"
	default:
		return "RGB"
	}
}

func detectBitDepth(cm color.Model) int {
	switch cm {
	case color.RGBA64Model, color.NRGBA64Model, color.Gray16Model, color.Alpha16Model:
		return 16
	default:
		return 8
	}
}

func computeOrientation(w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	ratio := float64(w) / float64(h)
	if ratio >= 0.95 && ratio <= 1.05 {
		return "square"
	}
	if w > h {
		return "landscape"
	}
	return "portrait"
}

func computeAspectRatioString(w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	g := gcd(w, h)
	rw, rh := w/g, h/g
	if rw <= 32 && rh <= 32 {
		return fmt.Sprintf("%d:%d", rw, rh)
	}
	// Match common aspect ratios within 2%
	ratio := float64(w) / float64(h)
	common := []struct {
		label string
		val   float64
	}{
		{"1:1", 1.0},
		{"16:9", 16.0 / 9.0},
		{"9:16", 9.0 / 16.0},
		{"4:3", 4.0 / 3.0},
		{"3:4", 3.0 / 4.0},
		{"3:2", 3.0 / 2.0},
		{"2:3", 2.0 / 3.0},
		{"21:9", 21.0 / 9.0},
	}
	for _, c := range common {
		if math.Abs(ratio-c.val) < 0.025 {
			return c.label
		}
	}
	return fmt.Sprintf("%.2f:1", ratio)
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	if a < 1 {
		return 1
	}
	return a
}

func checkGIFAnimated(filePath string) bool {
	f, err := os.Open(filePath)
	if err != nil {
		return false
	}
	defer f.Close()
	bufPtr := gifReadBufPool.Get().(*[]byte)
	buf := *bufPtr
	defer gifReadBufPool.Put(bufPtr)
	n, _ := f.Read(buf)
	if n <= 0 {
		return false
	}
	// Count Graphic Control Extension blocks (0x21 0xF9)
	count := bytes.Count(buf[:n], []byte{0x21, 0xF9})
	return count > 1
}

// parseBasicJPEGExif reads up to 64KB of a JPEG to extract Make, Model, DateTime if present.
func parseBasicJPEGExif(filePath string) (makeStr, modelStr, dateStr string) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", "", ""
	}
	defer f.Close()

	bufPtr := jpegExifBufPool.Get().(*[]byte)
	buf := *bufPtr
	defer jpegExifBufPool.Put(bufPtr)
	n, err := f.Read(buf)
	if err != nil || n < 12 {
		return "", "", ""
	}
	data := buf[:n]
	if data[0] != 0xFF || data[1] != 0xD8 {
		return "", "", ""
	}

	pos := 2
	for pos+4 < len(data) {
		if data[pos] != 0xFF {
			break
		}
		marker := data[pos+1]
		if marker == 0xDA || marker == 0xD9 {
			break
		}
		segLen := int(binary.BigEndian.Uint16(data[pos+2 : pos+4]))
		if segLen < 2 || pos+2+segLen > len(data) {
			break
		}
		if marker == 0xE1 && segLen >= 14 {
			payload := data[pos+4 : pos+2+segLen]
			if bytes.HasPrefix(payload, []byte("Exif\x00\x00")) {
				return parseExifTIFF(payload[6:])
			}
		}
		pos += 2 + segLen
	}
	return "", "", ""
}

func parseExifTIFF(tiff []byte) (makeStr, modelStr, dateStr string) {
	if len(tiff) < 8 {
		return "", "", ""
	}
	var bo binary.ByteOrder
	switch string(tiff[0:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return "", "", ""
	}
	if bo.Uint16(tiff[2:4]) != 0x002A {
		return "", "", ""
	}
	ifdOffset := int(bo.Uint32(tiff[4:8]))
	if ifdOffset < 8 || ifdOffset+2 > len(tiff) {
		return "", "", ""
	}

	numEntries := int(bo.Uint16(tiff[ifdOffset : ifdOffset+2]))
	base := ifdOffset + 2
	for i := range numEntries {
		entryPos := base + i*12
		if entryPos+12 > len(tiff) {
			break
		}
		tag := bo.Uint16(tiff[entryPos : entryPos+2])
		fieldType := bo.Uint16(tiff[entryPos+2 : entryPos+4])
		count := int(bo.Uint32(tiff[entryPos+4 : entryPos+8]))
		if fieldType != 2 || count <= 0 || count > 256 { // ASCII string
			continue
		}
		var valBytes []byte
		if count <= 4 {
			valBytes = tiff[entryPos+8 : entryPos+8+count]
		} else {
			strOffset := int(bo.Uint32(tiff[entryPos+8 : entryPos+12]))
			if strOffset >= 0 && strOffset+count <= len(tiff) {
				valBytes = tiff[strOffset : strOffset+count]
			}
		}
		val := strings.TrimSpace(strings.TrimRight(string(valBytes), "\x00"))
		switch tag {
		case 0x010F:
			makeStr = val
		case 0x0110:
			modelStr = val
		case 0x0132, 0x9003:
			dateStr = val
		}
	}
	return makeStr, modelStr, dateStr
}
