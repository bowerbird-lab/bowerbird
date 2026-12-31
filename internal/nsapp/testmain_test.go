package nsapp

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMain(m *testing.M) {
	cleanupDir := ""
	userDataDir := os.Getenv("BOWERBIRD_USER_DATA_DIR")
	if userDataDir == "" {
		dir, err := os.MkdirTemp("", "bowerbird-nsapp-test-userdata-*")
		if err != nil {
			panic(err)
		}
		cleanupDir = dir
		userDataDir = dir
		_ = os.Setenv("BOWERBIRD_USER_DATA_DIR", userDataDir)
	}
	if os.Getenv("BOWERBIRD_WASM_CACHE_DIR") == "" {
		_ = os.Setenv("BOWERBIRD_WASM_CACHE_DIR", filepath.Join(userDataDir, ".wasm-cache"))
	}
	code := m.Run()
	if cleanupDir != "" {
		_ = os.RemoveAll(cleanupDir)
	}
	os.Exit(code)
}
