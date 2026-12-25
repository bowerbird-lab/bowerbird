//go:build linux && !android

package nsapp

import (
	"runtime"
	"unsafe"
)

func readPlatformClipboardHTML(done func([]byte)) {
	if done == nil {
		return
	}
	if !initLinuxWebDropRuntime() || lwdGdkDisplayGetDefault() == 0 {
		done(nil)
		return
	}
	runOnLinuxWebDropMain(func() {
		display := lwdGdkDisplayGetDefault()
		if display == 0 {
			done(nil)
			return
		}
		clip := lwdGdkDisplayGetClipboard(display)
		if clip == 0 {
			done(nil)
			return
		}
		mimes := readLinuxFormatsMIMEs(lwdGdkClipboardGetFormats(clip))
		htmlMIME := findBestMIME(mimes, []string{"text/html;charset=utf-8", "text/html"}, "text/html")
		if htmlMIME == "" {
			done(nil)
			return
		}
		cMIME := linuxCStr(htmlMIME)
		cArray := [2]uintptr{uintptr(unsafe.Pointer(cMIME)), 0}
		cbID := registerLinuxAsync(func(source, result uintptr) {
			stream := lwdGdkClipboardReadFinish(source, result, 0, 0)
			if stream == 0 {
				done(nil)
				return
			}
			readLinuxClipboardHTMLChunk(stream, nil, done)
		})
		lwdGdkClipboardReadAsync(clip, &cArray[0], 0, 0, lwdCBAsyncReady, cbID)
		runtime.KeepAlive(cMIME)
		runtime.KeepAlive(&cArray)
	})
}

func readLinuxClipboardHTMLChunk(stream uintptr, buf []byte, done func([]byte)) {
	cbID := registerLinuxAsync(func(source, result uintptr) {
		b := lwdGInputStreamReadFinish(source, result, 0)
		if b == 0 {
			closeLinuxDropStream(stream)
			done(decodeDropHTML(buf))
			return
		}
		var n uintptr
		ptr := lwdGBytesGetData(b, &n)
		if n == 0 {
			lwdGBytesUnref(b)
			closeLinuxDropStream(stream)
			done(decodeDropHTML(buf))
			return
		}
		if ptr == 0 || len(buf)+int(n) > linuxDropMaxTextBytes {
			lwdGBytesUnref(b)
			closeLinuxDropStream(stream)
			done(nil)
			return
		}
		buf = append(buf, unsafe.Slice((*byte)(linuxCPtr(ptr)), n)...)
		lwdGBytesUnref(b)
		readLinuxClipboardHTMLChunk(stream, buf, done)
	})
	lwdGInputStreamReadAsync(stream, linuxDropReadChunk, 0, 0, lwdCBAsyncReady, cbID)
}
