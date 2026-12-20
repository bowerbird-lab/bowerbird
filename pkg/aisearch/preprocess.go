package aisearch

import (
	"encoding/json"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"

	_ "golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

type preprocessorConfig struct {
	Size      int        `json:"size"`
	CropSize  int        `json:"crop_size"`
	ImageMean [3]float32 `json:"image_mean"`
	ImageStd  [3]float32 `json:"image_std"`
}

func defaultPreprocessorConfig() preprocessorConfig {
	return preprocessorConfig{
		Size:      224,
		CropSize:  224,
		ImageMean: [3]float32{0.48145466, 0.4578275, 0.40821073},
		ImageStd:  [3]float32{0.26862954, 0.26130258, 0.27577711},
	}
}

func loadPreprocessorConfig(path string) preprocessorConfig {
	cfg := defaultPreprocessorConfig()
	raw, err := os.ReadFile(path)
	if err != nil {
		return cfg
	}
	var parsed preprocessorConfig
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return cfg
	}
	if parsed.Size > 0 {
		cfg.Size = parsed.Size
	}
	if parsed.CropSize > 0 {
		cfg.CropSize = parsed.CropSize
	}
	if parsed.ImageStd[0] > 0 && parsed.ImageStd[1] > 0 && parsed.ImageStd[2] > 0 {
		cfg.ImageMean = parsed.ImageMean
		cfg.ImageStd = parsed.ImageStd
	}
	return cfg
}

func preprocessImage(img image.Image, cfg preprocessorConfig) []float32 {
	bounds := img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return make([]float32, 3*cfg.CropSize*cfg.CropSize)
	}

	target := cfg.Size
	var dstW, dstH int
	if srcW <= srcH {
		dstW = target
		dstH = max(target, int(math.Round(float64(target)*float64(srcH)/float64(srcW))))
	} else {
		dstH = target
		dstW = max(target, int(math.Round(float64(target)*float64(srcW)/float64(srcH))))
	}

	resized := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	xdraw.CatmullRom.Scale(resized, resized.Bounds(), img, bounds, xdraw.Src, nil)

	crop := cfg.CropSize
	offX := max(0, (dstW-crop)/2)
	offY := max(0, (dstH-crop)/2)

	plane := crop * crop
	out := make([]float32, 3*plane)
	inv255 := float32(1.0 / 255.0)
	invStd0 := float32(1.0) / cfg.ImageStd[0]
	invStd1 := float32(1.0) / cfg.ImageStd[1]
	invStd2 := float32(1.0) / cfg.ImageStd[2]
	mean0, mean1, mean2 := cfg.ImageMean[0], cfg.ImageMean[1], cfg.ImageMean[2]

	for y := 0; y < crop; y++ {
		sy := min(offY+y, dstH-1)
		rowOff := sy * resized.Stride
		dstRow := y * crop
		for x := 0; x < crop; x++ {
			sx := min(offX+x, dstW-1)
			pix := resized.Pix[rowOff+sx*4:]
			idx := dstRow + x
			out[idx] = (float32(pix[0])*inv255 - mean0) * invStd0
			out[plane+idx] = (float32(pix[1])*inv255 - mean1) * invStd1
			out[2*plane+idx] = (float32(pix[2])*inv255 - mean2) * invStd2
		}
	}
	return out
}

func decodeImageFile(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	return img, nil
}
