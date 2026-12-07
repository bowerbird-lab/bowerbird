package nsapp

import (
	"fmt"
	"strings"

	"bowerbird/core"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

// AcceleratorForNSGo converts Bowerbird's portable shortcut syntax (for example
// "CmdOrCtrl+Shift+B", "Alt+A", "Space", "Left") into NSGo's normalized key
// syntax (for example "mod+shift+b", "alt+a", "space", "left").
func AcceleratorForNSGo(accel string) string {
	accel = strings.TrimSpace(accel)
	if accel == "" {
		return ""
	}

	rawParts := strings.Split(accel, "+")
	// Preserve trailing "+" when accel ends with "+".
	if strings.HasSuffix(accel, "+") {
		rawParts = append(rawParts[:len(rawParts)-1], "+")
	}

	var mods []string
	var key string
	seenMod := make(map[string]bool, 4)
	addMod := func(m string) {
		if !seenMod[m] {
			seenMod[m] = true
			mods = append(mods, m)
		}
	}

	for i, part := range rawParts {
		token := strings.TrimSpace(part)
		lower := strings.ToLower(token)
		isLast := i == len(rawParts)-1
		if !isLast {
			switch lower {
			case "cmdorctrl", "commandorcontrol", "mod":
				addMod("mod")
			case "cmd", "command", "super", "meta", "win":
				addMod("meta")
			case "ctrl", "control":
				addMod("ctrl")
			case "alt", "option":
				addMod("alt")
			case "shift":
				addMod("shift")
			default:
				if lower != "" {
					mods = append(mods, lower)
				}
			}
			continue
		}

		switch lower {
		case "space", "spacebar":
			key = "space"
		case "esc", "escape":
			key = "escape"
		case "return", "enter":
			key = "enter"
		case "del", "delete":
			key = "delete"
		case "backspace":
			key = "backspace"
		case "left", "arrowleft":
			key = "left"
		case "right", "arrowright":
			key = "right"
		case "up", "arrowup":
			key = "up"
		case "down", "arrowdown":
			key = "down"
		case "plus":
			key = "+"
		case "minus":
			key = "-"
		case "equal", "equals":
			key = "="
		case "comma":
			key = ","
		case "tab":
			key = "tab"
		default:
			key = lower
		}
	}

	if key == "" {
		return ""
	}
	if len(mods) == 0 {
		return key
	}
	return strings.Join(append(mods, key), "+")
}

// KeyEventToAccelerator converts an NSGo KeyEvent captured in a shortcut
// recorder into Bowerbird's normalized core.ShortcutSettings string (for example
// "CmdOrCtrl+Shift+B", "Alt+A", "F11"). Bare modifier presses return ("", false).
func KeyEventToAccelerator(ev nsgocore.KeyEvent) (string, bool) {
	k := strings.TrimSpace(ev.Key)
	lower := strings.ToLower(k)
	switch lower {
	case "", "shift", "ctrl", "alt", "meta", "control", "command", "option", "super":
		return "", false
	}

	var mods []string
	if ev.Modifiers.Platform {
		mods = append(mods, "CmdOrCtrl")
	} else if ev.Modifiers.Control {
		mods = append(mods, "Ctrl")
	}
	if ev.Modifiers.Alt {
		mods = append(mods, "Alt")
	}
	if ev.Modifiers.Shift {
		mods = append(mods, "Shift")
	}

	var keyName string
	switch lower {
	case "space":
		keyName = "Space"
	case "escape":
		keyName = "Escape"
	case "enter", "return":
		keyName = "Enter"
	case "tab":
		keyName = "Tab"
	case "backspace":
		keyName = "Backspace"
	case "delete":
		keyName = "Delete"
	case "insert":
		keyName = "Insert"
	case "home":
		keyName = "Home"
	case "end":
		keyName = "End"
	case "pageup":
		keyName = "PageUp"
	case "pagedown":
		keyName = "PageDown"
	case "up", "down", "left", "right":
		keyName = strings.ToUpper(lower[:1]) + lower[1:]
	default:
		if len(lower) == 1 {
			keyName = strings.ToUpper(lower)
		} else if strings.HasPrefix(lower, "f") && len(lower) <= 3 {
			keyName = fmt.Sprintf("F%s", lower[1:])
		} else {
			keyName = lower
		}
	}

	raw := keyName
	if len(mods) > 0 {
		raw = strings.Join(append(mods, keyName), "+")
	}
	return core.NormalizeAccelerator(raw), true
}
