// Package uikit provides shared gallery layout algorithms and NSGo native UI
// primitives used by both desktop and mobile Bowerbird clients.
package uikit

import "math"

// LayoutItem describes one item to arrange in a justified or fixed-grid gallery row.
type LayoutItem struct {
	Index  int
	ID     string
	Width  int
	Height int
}

// GalleryTile is one positioned item inside a GalleryRow.
type GalleryTile struct {
	Index  int
	ID     string
	Width  float32
	Height float32
}

// GalleryRow is one virtualized horizontal row rendered by core.List.
type GalleryRow struct {
	Key    string
	Height float32
	Tiles  []GalleryTile
}

// ComputeJustifiedRows partitions items into justified rows whose heights adapt
// around targetHeight so each full row spans containerWidth cleanly.
func ComputeJustifiedRows(items []LayoutItem, containerWidth, targetHeight, gap float32, showCaption bool, captionHeight float32) []GalleryRow {
	if len(items) == 0 {
		return nil
	}
	if containerWidth <= 0 {
		containerWidth = 800
	}
	if targetHeight <= 0 {
		targetHeight = 190
	}
	if gap < 0 {
		gap = 0
	}
	extraH := float32(0)
	if showCaption && captionHeight > 0 {
		extraH = captionHeight
	}

	var rows []GalleryRow
	rowStart := 0
	ratiosSum := 0.0

	commit := func(start, count int, sumRatios float64, fill bool) {
		if count <= 0 || sumRatios <= 0 {
			return
		}
		availableW := float64(containerWidth) - float64(gap)*float64(count-1)
		if availableW < 40 {
			availableW = 40
		}
		rowH := float64(targetHeight)
		if fill {
			rowH = availableW / sumRatios
		}
		if rowH < 64 {
			rowH = 64
		}
		maxH := float64(targetHeight) * 1.45
		if !fill && rowH > maxH {
			rowH = maxH
		}
		tiles := make([]GalleryTile, 0, count)
		for i := start; i < start+count; i++ {
			it := items[i]
			r := aspectRatio(it.Width, it.Height)
			tileW := float32(math.Round(rowH * r))
			if tileW < 36 {
				tileW = 36
			}
			tiles = append(tiles, GalleryTile{
				Index:  it.Index,
				ID:     it.ID,
				Width:  tileW,
				Height: float32(math.Round(rowH)),
			})
		}
		key := items[start].ID
		if key == "" {
			key = string(rune('r')) + itoa(start)
		}
		rows = append(rows, GalleryRow{
			Key:    key,
			Height: float32(math.Round(rowH)) + extraH,
			Tiles:  tiles,
		})
	}

	for i, it := range items {
		r := aspectRatio(it.Width, it.Height)
		count := i - rowStart + 1
		nextSum := ratiosSum + r
		projectedW := nextSum*float64(targetHeight) + float64(gap)*float64(count-1)
		if count > 1 && projectedW > float64(containerWidth) {
			commit(rowStart, i-rowStart, ratiosSum, true)
			rowStart = i
			ratiosSum = r
		} else {
			ratiosSum = nextSum
		}
		if i == len(items)-1 {
			remCount := i - rowStart + 1
			availableW := float64(containerWidth) - float64(gap)*float64(remCount-1)
			projectedH := availableW / math.Max(ratiosSum, 0.1)
			shouldFill := projectedH <= float64(targetHeight)*1.35
			commit(rowStart, remCount, ratiosSum, shouldFill)
		}
	}
	return rows
}

// ComputeGridRows arranges items into fixed-column square/uniform tiles.
func ComputeGridRows(items []LayoutItem, containerWidth, gap float32, cols int, showCaption bool, captionHeight float32) []GalleryRow {
	if len(items) == 0 {
		return nil
	}
	if containerWidth <= 0 {
		containerWidth = 800
	}
	if gap < 0 {
		gap = 0
	}
	if cols < 1 {
		cols = 1
	}
	extraH := float32(0)
	if showCaption && captionHeight > 0 {
		extraH = captionHeight
	}
	tileSize := (containerWidth - gap*float32(cols-1)) / float32(cols)
	if tileSize < 48 {
		tileSize = 48
	}
	tileSize = float32(math.Floor(float64(tileSize)))

	var rows []GalleryRow
	for i := 0; i < len(items); i += cols {
		end := i + cols
		if end > len(items) {
			end = len(items)
		}
		tiles := make([]GalleryTile, 0, end-i)
		for j := i; j < end; j++ {
			tiles = append(tiles, GalleryTile{
				Index:  items[j].Index,
				ID:     items[j].ID,
				Width:  tileSize,
				Height: tileSize,
			})
		}
		key := items[i].ID
		if key == "" {
			key = "row-" + itoa(i)
		}
		rows = append(rows, GalleryRow{
			Key:    key,
			Height: tileSize + extraH,
			Tiles:  tiles,
		})
	}
	return rows
}

func aspectRatio(w, h int) float64 {
	if w <= 0 || h <= 0 {
		return 1.0
	}
	r := float64(w) / float64(h)
	if r < 0.35 {
		return 0.35
	}
	if r > 3.2 {
		return 3.2
	}
	return r
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := false
	if v < 0 {
		neg = true
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
