//go:build !darwin || ios

package core

func GetSystemFileIconPNG(ext string, filePath string) []byte {
	return nil
}
