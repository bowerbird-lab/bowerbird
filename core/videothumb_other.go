//go:build !darwin || ios

package core

import "image"

func ExtractNativeVideoFrame(filePath string) (image.Image, int, int) {
	return nil, 0, 0
}
