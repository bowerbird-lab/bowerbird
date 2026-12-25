//go:build !darwin || ios

package nsapp

import "github.com/nsgo-dev/nsgo/desktop"

func isWindowMinimized(w *desktop.Window) bool {
	return w != nil && !w.Closed() && w.Scope() != nil && desktop.Minimized(w.Scope())
}

func focusDesktopWindow(w *desktop.Window) {
	if w != nil && !w.Closed() {
		w.Focus()
	}
}
