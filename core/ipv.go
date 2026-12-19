package core

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	_ "image/png"
	"os"
)

var ipvPNGSignature = []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}

func ReadIPV(path string) (image.Image, int, int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("read ipv file: %w", err)
	}
	return DecodeIPV(data)
}

func DecodeIPV(data []byte) (image.Image, int, int, error) {
	if len(data) < 24 {
		return nil, 0, 0, errors.New("ipv file too small")
	}

	var canvasW, canvasH int
	w := int(binary.BigEndian.Uint32(data[16:20]))
	h := int(binary.BigEndian.Uint32(data[20:24]))
	if w > 0 && w <= 32768 && h > 0 && h <= 32768 {
		canvasW, canvasH = w, h
	}

	end := len(data)
	for end > 0 {
		idx := bytes.LastIndex(data[:end], ipvPNGSignature)
		if idx < 0 {
			break
		}
		img, _, err := image.Decode(bytes.NewReader(data[idx:]))
		if err == nil && img != nil {
			b := img.Bounds()
			if (canvasW == 0 && canvasH == 0) || (b.Dx() == canvasW && b.Dy() == canvasH) {
				return img, b.Dx(), b.Dy(), nil
			}
			if idx == 0 {
				return img, b.Dx(), b.Dy(), nil
			}
			if earlier := findExactCanvasPNG(data[:idx], canvasW, canvasH); earlier != nil {
				eb := earlier.Bounds()
				return earlier, eb.Dx(), eb.Dy(), nil
			}
			return img, b.Dx(), b.Dy(), nil
		}
		end = idx
	}
	return nil, 0, 0, errors.New("no embedded preview PNG found in ipv file")
}

func findExactCanvasPNG(data []byte, canvasW, canvasH int) image.Image {
	end := len(data)
	for end > 0 {
		idx := bytes.LastIndex(data[:end], ipvPNGSignature)
		if idx < 0 {
			return nil
		}
		if img, _, err := image.Decode(bytes.NewReader(data[idx:])); err == nil && img != nil {
			b := img.Bounds()
			if b.Dx() == canvasW && b.Dy() == canvasH {
				return img
			}
		}
		end = idx
	}
	return nil
}
