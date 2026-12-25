//go:build !linux || android

package nsapp

func readPlatformClipboardHTML(done func([]byte)) {
	if done != nil {
		done(nil)
	}
}
