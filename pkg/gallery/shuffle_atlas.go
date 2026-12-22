package gallery

import (
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"runtime"
	"sync"
	"sync/atomic"

	_ "golang.org/x/image/webp"
)

const (
	shuffleAtlasCols = 8
	shuffleAtlasRows = 8
	shuffleAtlasMax  = shuffleAtlasCols * shuffleAtlasRows
	shuffleTileSize  = 256
)

type shuffleAtlas struct {
	mu       sync.Mutex
	rgba     *image.RGBA
	pathToID map[string]int
	nextSlot int
	version  atomic.Uint64
	surface  color.RGBA
}

func newShuffleAtlas(surface color.RGBA) *shuffleAtlas {
	w := shuffleAtlasCols * shuffleTileSize
	h := shuffleAtlasRows * shuffleTileSize
	rgba := image.NewRGBA(image.Rect(0, 0, w, h))
	a := &shuffleAtlas{
		rgba:     rgba,
		pathToID: make(map[string]int, shuffleAtlasMax),
		surface:  surface,
	}
	for i := range shuffleAtlasMax {
		fillAtlasTilePlaceholder(rgba, i, surface)
	}
	a.version.Store(1)
	return a
}

func (a *shuffleAtlas) register(paths []string) map[string]int {
	type job struct {
		slot int
		path string
	}
	a.mu.Lock()
	var jobs []job
	out := make(map[string]int, len(paths))
	for _, p := range paths {
		if p == "" {
			continue
		}
		if idx, ok := a.pathToID[p]; ok {
			out[p] = idx
			continue
		}
		if a.nextSlot >= shuffleAtlasMax {
			out[p] = a.nextSlot % shuffleAtlasMax
			continue
		}
		idx := a.nextSlot
		a.nextSlot++
		a.pathToID[p] = idx
		out[p] = idx
		jobs = append(jobs, job{slot: idx, path: p})
	}
	a.mu.Unlock()

	if len(jobs) == 0 {
		return out
	}

	go func() {
		workers := min(len(jobs), max(2, runtime.NumCPU()))
		ch := make(chan job, len(jobs))
		for _, j := range jobs {
			ch <- j
		}
		close(ch)

		var wg sync.WaitGroup
		wg.Add(workers)
		for range workers {
			go func() {
				defer wg.Done()
				for j := range ch {
					tile := decodeAtlasTile(j.path)
					if tile == nil {
						continue
					}
					a.mu.Lock()
					blitAtlasTile(a.rgba, j.slot, tile)
					a.mu.Unlock()
					a.version.Add(1)
				}
			}()
		}
		wg.Wait()
	}()

	return out
}

func (a *shuffleAtlas) slotOf(path string, fallback int) int {
	if path == "" {
		return fallback % shuffleAtlasMax
	}
	a.mu.Lock()
	idx, ok := a.pathToID[path]
	a.mu.Unlock()
	if !ok {
		return fallback % shuffleAtlasMax
	}
	return idx
}

func (a *shuffleAtlas) snapshotRGBA() (*image.RGBA, uint64) {
	v := a.version.Load()
	a.mu.Lock()
	dst := image.NewRGBA(a.rgba.Rect)
	copy(dst.Pix, a.rgba.Pix)
	a.mu.Unlock()
	return dst, v
}

func decodeAtlasTile(path string) *image.RGBA {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	if err != nil {
		return nil
	}
	return resizeCoverToTile(src, shuffleTileSize)
}

func resizeCoverToTile(src image.Image, size int) *image.RGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return nil
	}
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	scaleX := float64(sw) / float64(size)
	scaleY := float64(sh) / float64(size)
	for dy := range size {
		fy := float64(b.Min.Y) + (float64(dy)+0.5)*scaleY - 0.5
		y0 := int(fy)
		if y0 < b.Min.Y {
			y0 = b.Min.Y
		}
		y1 := min(y0+1, b.Max.Y-1)
		wy := fy - float64(y0)
		if wy < 0 {
			wy = 0
		} else if wy > 1 {
			wy = 1
		}
		for dx := range size {
			fx := float64(b.Min.X) + (float64(dx)+0.5)*scaleX - 0.5
			x0 := int(fx)
			if x0 < b.Min.X {
				x0 = b.Min.X
			}
			x1 := min(x0+1, b.Max.X-1)
			wx := fx - float64(x0)
			if wx < 0 {
				wx = 0
			} else if wx > 1 {
				wx = 1
			}
			r00, g00, b00, a00 := src.At(x0, y0).RGBA()
			r10, g10, b10, a10 := src.At(x1, y0).RGBA()
			r01, g01, b01, a01 := src.At(x0, y1).RGBA()
			r11, g11, b11, a11 := src.At(x1, y1).RGBA()
			w00 := (1 - wx) * (1 - wy)
			w10 := wx * (1 - wy)
			w01 := (1 - wx) * wy
			w11 := wx * wy
			r := uint8((float64(r00)*w00 + float64(r10)*w10 + float64(r01)*w01 + float64(r11)*w11) / 257.0)
			g := uint8((float64(g00)*w00 + float64(g10)*w10 + float64(g01)*w01 + float64(g11)*w11) / 257.0)
			bl := uint8((float64(b00)*w00 + float64(b10)*w10 + float64(b01)*w01 + float64(b11)*w11) / 257.0)
			al := uint8((float64(a00)*w00 + float64(a10)*w10 + float64(a01)*w01 + float64(a11)*w11) / 257.0)
			off := dst.PixOffset(dx, dy)
			dst.Pix[off] = r
			dst.Pix[off+1] = g
			dst.Pix[off+2] = bl
			dst.Pix[off+3] = al
		}
	}
	return dst
}

func blitAtlasTile(atlas *image.RGBA, slot int, tile *image.RGBA) {
	col := slot % shuffleAtlasCols
	row := slot / shuffleAtlasCols
	ox := col * shuffleTileSize
	oy := row * shuffleTileSize
	for y := range shuffleTileSize {
		srcOff := tile.PixOffset(0, y)
		dstOff := atlas.PixOffset(ox, oy+y)
		copy(atlas.Pix[dstOff:dstOff+shuffleTileSize*4], tile.Pix[srcOff:srcOff+shuffleTileSize*4])
	}
}

func fillAtlasTilePlaceholder(atlas *image.RGBA, slot int, base color.RGBA) {
	col := slot % shuffleAtlasCols
	row := slot / shuffleAtlasCols
	ox := col * shuffleTileSize
	oy := row * shuffleTileSize
	shade := int((slot%7)-3) * 4
	r := clampByte(int(base.R) + shade)
	g := clampByte(int(base.G) + shade)
	b := clampByte(int(base.B) + shade)
	for y := range shuffleTileSize {
		dstOff := atlas.PixOffset(ox, oy+y)
		for x := range shuffleTileSize {
			p := dstOff + x*4
			atlas.Pix[p] = r
			atlas.Pix[p+1] = g
			atlas.Pix[p+2] = b
			atlas.Pix[p+3] = 255
		}
	}
}

func clampByte(v int) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}
