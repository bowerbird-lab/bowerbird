//go:build !darwin || (!arm64 && !amd64)

package aisearch

func sgemmAccel(_, _, _ []float32, _, _, _ int, _, _ bool) bool {
	return false
}
