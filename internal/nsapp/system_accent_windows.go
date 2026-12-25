//go:build windows

package nsapp

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"golang.org/x/sys/windows/registry"
)

func readWindowsAccentDWORD(path, name string) (uint32, bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		return 0, false
	}
	defer k.Close()

	val, _, err := k.GetIntegerValue(name)
	if err != nil {
		return 0, false
	}
	return uint32(val), true
}

func platformSystemAccent() nsgocore.Color {
	// Explorer\Accent\AccentColorMenu and DWM\AccentColor are ABGR DWORDs, while DWM\ColorizationColor is ARGB.
	if abgr, ok := readWindowsAccentDWORD(`Software\Microsoft\Windows\CurrentVersion\Explorer\Accent`, "AccentColorMenu"); ok {
		return parseWindowsABGR(abgr)
	}
	if abgr, ok := readWindowsAccentDWORD(`Software\Microsoft\Windows\DWM`, "AccentColor"); ok {
		return parseWindowsABGR(abgr)
	}
	if argb, ok := readWindowsAccentDWORD(`Software\Microsoft\Windows\DWM`, "ColorizationColor"); ok {
		return parseWindowsARGB(argb)
	}
	return 0
}
