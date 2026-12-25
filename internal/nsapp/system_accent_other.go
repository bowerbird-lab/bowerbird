//go:build (!darwin && !windows && !linux) || ios || android

package nsapp

import nsgocore "github.com/nsgo-dev/nsgo/core"

func platformSystemAccent() nsgocore.Color {
	return 0
}
