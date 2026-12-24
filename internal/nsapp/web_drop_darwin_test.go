//go:build darwin && !ios

package nsapp

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

func TestMacPasteboardWebDropExtraction(t *testing.T) {
	if !initMacWebDropRuntime() {
		t.Fatal("initMacWebDropRuntime failed")
	}

	pool := macWebDropPoolPush()
	defer macWebDropPoolPop(pool)

	clsPB := objc.GetClass("NSPasteboard")
	clsData := objc.GetClass("NSData")
	selUnique := objc.RegisterName("pasteboardWithUniqueName")
	selClear := objc.RegisterName("clearContents")
	selSetStr := objc.RegisterName("setString:forType:")
	selSetData := objc.RegisterName("setData:forType:")
	selDataBytes := objc.RegisterName("dataWithBytes:length:")
	selReleaseGlobal := objc.RegisterName("releaseGlobally")

	pb := objc.ID(clsPB).Send(selUnique)
	if pb == 0 {
		t.Fatal("pasteboardWithUniqueName returned nil")
	}
	defer pb.Send(selReleaseGlobal)

	pb.Send(selClear)
	pb.Send(selSetStr, makeNSString("https://example.com/post/99"), makeNSString("public.url"))
	pb.Send(selSetStr, makeNSString("Hero Banner"), makeNSString("public.url-name"))
	htmlBytes := []byte(`<a href="https://example.com/post/99"><img src="https://cdn.example.com/hero.webp"></a>`)
	htmlData := objc.ID(clsData).Send(selDataBytes, uintptr(unsafe.Pointer(&htmlBytes[0])), uint(len(htmlBytes)))
	pb.Send(selSetData, htmlData, makeNSString("public.html"))
	runtime.KeepAlive(htmlBytes)

	var pngBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	rawPNG := pngBuf.Bytes()
	pngData := objc.ID(clsData).Send(selDataBytes, uintptr(unsafe.Pointer(&rawPNG[0])), uint(len(rawPNG)))
	pb.Send(selSetData, pngData, makeNSString("public.png"))
	runtime.KeepAlive(rawPNG)

	if !pasteboardHasWebDrop(pb) {
		t.Fatal("expected pasteboardHasWebDrop to return true for browser pasteboard")
	}

	got := extractWebDropPayload(pb)
	if len(got.URLs) == 0 || got.URLs[0] != "https://example.com/post/99" {
		t.Fatalf("URLs = %v, want https://example.com/post/99", got.URLs)
	}
	if got.Title != "Hero Banner" {
		t.Fatalf("Title = %q, want Hero Banner", got.Title)
	}
	if !strings.Contains(string(got.HTML), "https://cdn.example.com/hero.webp") {
		t.Fatalf("HTML = %q, want embedded img src", string(got.HTML))
	}
	if !bytes.Equal(got.ImageData, rawPNG) || got.ImageExt != "png" {
		t.Fatalf("ImageData len=%d ext=%q, want len=%d ext=png", len(got.ImageData), got.ImageExt, len(rawPNG))
	}

	pb.Send(selClear)
	pb.Send(selSetStr, makeNSString("just plain text without links"), makeNSString("public.utf8-plain-text"))
	if pasteboardHasWebDrop(pb) {
		t.Fatal("expected plain non-URL text pasteboard to be ignored")
	}
}

func TestValueDragInfoProxyHidesPasteboardAndForwardsSelectors(t *testing.T) {
	if !initMacWebDropRuntime() {
		t.Fatal("initMacWebDropRuntime failed")
	}

	pool := macWebDropPoolPush()
	defer macWebDropPoolPop(pool)

	type cgPoint struct {
		X, Y float64
	}
	dummySrc := objc.ID(objc.GetClass("NSObject")).Send(wdSelAlloc).Send(objc.RegisterName("init"))
	fakePB := objc.ID(objc.GetClass("NSObject")).Send(wdSelAlloc).Send(objc.RegisterName("init"))
	selDraggingLocation := objc.RegisterName("draggingLocation")
	wantPt := cgPoint{X: 123.5, Y: 456.25}

	cls := objc.GetClass("BowerbirdFakeDraggingInfo")
	if cls == 0 {
		var err error
		cls, err = objc.RegisterClass(
			"BowerbirdFakeDraggingInfo",
			objc.GetClass("NSObject"),
			nil,
			nil,
			[]objc.MethodDef{
				{
					Cmd: wdSelDraggingPasteboard,
					Fn:  func(objc.ID, objc.SEL) objc.ID { return fakePB },
				},
				{
					Cmd: wdSelDraggingSource,
					Fn:  func(objc.ID, objc.SEL) objc.ID { return dummySrc },
				},
				{
					Cmd: selDraggingLocation,
					Fn:  func(objc.ID, objc.SEL) cgPoint { return wantPt },
				},
			},
		)
		if err != nil {
			t.Fatalf("RegisterClass BowerbirdFakeDraggingInfo: %v", err)
		}
	}
	realInfo := objc.ID(cls).Send(wdSelAlloc).Send(objc.RegisterName("init"))
	proxy := getValueDragInfoProxy()
	if proxy == 0 {
		t.Fatal("getValueDragInfoProxy returned nil")
	}

	wdValueDragProxyStack = append(wdValueDragProxyStack, realInfo)
	defer func() {
		wdValueDragProxyStack = wdValueDragProxyStack[:len(wdValueDragProxyStack)-1]
	}()

	if gotPB := proxy.Send(wdSelDraggingPasteboard); gotPB != 0 {
		t.Fatalf("proxy.draggingPasteboard = %#x, want 0", gotPB)
	}
	if !objc.Send[bool](proxy, wdSelRespondsToSelector, wdSelDraggingSource) {
		t.Fatal("proxy.respondsToSelector(draggingSource) = false, want true")
	}
	if gotSrc := proxy.Send(wdSelDraggingSource); gotSrc != dummySrc {
		t.Fatalf("proxy.draggingSource = %#x, want %#x", gotSrc, dummySrc)
	}
	if gotPt := objc.Send[cgPoint](proxy, selDraggingLocation); gotPt != wantPt {
		t.Fatalf("proxy.draggingLocation = %+v, want %+v", gotPt, wantPt)
	}
}
