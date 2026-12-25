//go:build linux && !android

package nsapp

import (
	"os"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

func platformSystemAccent() nsgocore.Color {
	dir, err := os.UserConfigDir()
	if err != nil {
		return 0
	}
	return linuxSystemAccentFromConfigDir(dir)
}
