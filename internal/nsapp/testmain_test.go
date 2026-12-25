package nsapp

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	if os.Getenv("BOWERBIRD_USER_DATA_DIR") == "" {
		dir, err := os.MkdirTemp("", "bowerbird-nsapp-test-userdata-*")
		if err != nil {
			panic(err)
		}
		_ = os.Setenv("BOWERBIRD_USER_DATA_DIR", dir)
		code := m.Run()
		_ = os.RemoveAll(dir)
		os.Exit(code)
	}
	os.Exit(m.Run())
}
