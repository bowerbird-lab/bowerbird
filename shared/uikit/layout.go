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

// ItemAspectRatio returns the clamped width/height ratio used by justified gallery layout.
func ItemAspectRatio(w, h int) float32 {
	return float32(aspectRatio(w, h))
}

// GallerySlot is one positioned item inside a flat virtualized GalleryPlan.
// Slots are stored in item-index order so item i is always at Plan.Slots[i].
type GallerySlot struct {
	Index int
	Row   int
	X     float32
	Y     float32
	W     float32
	H     float32
	FullH float32
}

// GalleryLayoutRow describes one horizontal row inside a GalleryPlan, sorted by Y.
type GalleryLayoutRow struct {
	Y      float32
	Height float32
	Start  int // inclusive index into GalleryPlan.Slots
	End    int // exclusive index into GalleryPlan.Slots
}

// GalleryPlan holds precomputed flat coordinates for all gallery items and rows,
// supporting O(log N) visible-range queries, hit-testing, and focal-anchor zooming.
type GalleryPlan struct {
	Slots       []GallerySlot
	Rows        []GalleryLayoutRow
	TotalHeight float32
}

// VisibleRowRange returns the inclusive [firstRow, lastRow] overlapping [topY, bottomY].
func (p *GalleryPlan) VisibleRowRange(topY, bottomY float32) (firstRow, lastRow int, ok bool) {
	n := len(p.Rows)
	if n == 0 || bottomY < 0 || topY > p.TotalHeight {
		return 0, 0, false
	}
	// Binary search first row whose bottom (Y + Height) >= topY.
	lo, hi := 0, n-1
	firstRow = n
	for lo <= hi {
		mid := (lo + hi) >> 1
		r := p.Rows[mid]
		if r.Y+r.Height >= topY {
			firstRow = mid
			hi = mid - 1
		} else {
			lo = mid + 1
		}
	}
	if firstRow >= n {
		return 0, 0, false
	}
	// Binary search last row whose top (Y) <= bottomY.
	lo, hi = firstRow, n-1
	lastRow = firstRow - 1
	for lo <= hi {
		mid := (lo + hi) >> 1
		if p.Rows[mid].Y <= bottomY {
			lastRow = mid
			lo = mid + 1
		} else {
			hi = mid - 1
		}
	}
	if lastRow < firstRow {
		return 0, 0, false
	}
	return firstRow, lastRow, true
}

// VisibleSlotRange returns the [firstSlot, lastSlot) slice range overlapping [topY, bottomY].
func (p *GalleryPlan) VisibleSlotRange(topY, bottomY float32) (firstSlot, lastSlot int, ok bool) {
	firstRow, lastRow, ok := p.VisibleRowRange(topY, bottomY)
	if !ok {
		return 0, 0, false
	}
	return p.Rows[firstRow].Start, p.Rows[lastRow].End, true
}

// IndexAtPoint returns the item index under content-local coordinates (x, y), or -1.
func (p *GalleryPlan) IndexAtPoint(x, y float32) int {
	firstRow, lastRow, ok := p.VisibleRowRange(y, y)
	if !ok {
		return -1
	}
	for r := firstRow; r <= lastRow; r++ {
		row := p.Rows[r]
		for i := row.Start; i < row.End; i++ {
			s := p.Slots[i]
			if x >= s.X && x <= s.X+s.W && y >= s.Y && y <= s.Y+s.FullH {
				return s.Index
			}
		}
	}
	return -1
}

// AppendItemsInRect appends all item indices intersecting [left, top, right, bottom] to dst.
func (p *GalleryPlan) AppendItemsInRect(dst []int, left, top, right, bottom float32) []int {
	firstRow, lastRow, ok := p.VisibleRowRange(top, bottom)
	if !ok {
		return dst
	}
	for r := firstRow; r <= lastRow; r++ {
		row := p.Rows[r]
		for i := row.Start; i < row.End; i++ {
			s := p.Slots[i]
			if !(s.X+s.W < left || s.X > right || s.Y+s.FullH < top || s.Y > bottom) {
				dst = append(dst, s.Index)
			}
		}
	}
	return dst
}

// BuildJustifiedPlan computes a flat justified layout from precomputed aspect ratios
// using only two contiguous slice allocations (Slots and Rows) regardless of item count.
func BuildJustifiedPlan(ratios []float32, containerWidth, targetHeight, gap float32, showCaption bool, captionHeight float32) GalleryPlan {
	n := len(ratios)
	if n == 0 {
		return GalleryPlan{}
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

	slots := make([]GallerySlot, n)
	estPerRow := max(1, int(containerWidth/(targetHeight+gap)))
	rows := make([]GalleryLayoutRow, 0, (n+estPerRow-1)/estPerRow+1)

	rowStart := 0
	ratiosSum := 0.0
	curY := float32(0)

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
		tileH := float32(math.Round(rowH))
		fullH := tileH + extraH
		rowIdx := len(rows)
		curX := float32(0)
		for i := start; i < start+count; i++ {
			r := float64(ratios[i])
			if r <= 0 {
				r = 1.0
			}
			tileW := float32(math.Round(rowH * r))
			if tileW < 36 {
				tileW = 36
			}
			slots[i] = GallerySlot{
				Index: i,
				Row:   rowIdx,
				X:     curX,
				Y:     curY,
				W:     tileW,
				H:     tileH,
				FullH: fullH,
			}
			curX += tileW + gap
		}
		rows = append(rows, GalleryLayoutRow{
			Y:      curY,
			Height: fullH,
			Start:  start,
			End:    start + count,
		})
		curY += fullH + gap
	}

	for i, rf := range ratios {
		r := float64(rf)
		if r <= 0 {
			r = 1.0
		}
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
		if i == n-1 {
			remCount := i - rowStart + 1
			availableW := float64(containerWidth) - float64(gap)*float64(remCount-1)
			projectedH := availableW / math.Max(ratiosSum, 0.1)
			shouldFill := projectedH <= float64(targetHeight)*1.35
			commit(rowStart, remCount, ratiosSum, shouldFill)
		}
	}

	totalH := curY
	if len(rows) > 0 {
		totalH -= gap
	}
	return GalleryPlan{
		Slots:       slots,
		Rows:        rows,
		TotalHeight: totalH,
	}
}

// BuildGridPlan computes a flat uniform-grid layout for count items.
func BuildGridPlan(count int, containerWidth, gap float32, cols int, showCaption bool, captionHeight float32) GalleryPlan {
	if count <= 0 {
		return GalleryPlan{}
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
	fullH := tileSize + extraH

	slots := make([]GallerySlot, count)
	numRows := (count + cols - 1) / cols
	rows := make([]GalleryLayoutRow, numRows)
	stepY := fullH + gap
	stepX := tileSize + gap

	for r := 0; r < numRows; r++ {
		start := r * cols
		end := start + cols
		if end > count {
			end = count
		}
		y := float32(r) * stepY
		rows[r] = GalleryLayoutRow{
			Y:      y,
			Height: fullH,
			Start:  start,
			End:    end,
		}
		for i := start; i < end; i++ {
			col := i - start
			slots[i] = GallerySlot{
				Index: i,
				Row:   r,
				X:     float32(col) * stepX,
				Y:     y,
				W:     tileSize,
				H:     tileSize,
				FullH: fullH,
			}
		}
	}
	totalH := float32(numRows)*fullH + float32(max(numRows-1, 0))*gap
	return GalleryPlan{
		Slots:       slots,
		Rows:        rows,
		TotalHeight: totalH,
	}
}

// BuildListPlan computes a flat single-column list layout for count items.
func BuildListPlan(count int, containerWidth, rowHeight, gap float32) GalleryPlan {
	if count <= 0 {
		return GalleryPlan{}
	}
	if containerWidth <= 0 {
		containerWidth = 800
	}
	if rowHeight <= 0 {
		rowHeight = 48
	}
	if gap < 0 {
		gap = 0
	}
	slots := make([]GallerySlot, count)
	rows := make([]GalleryLayoutRow, count)
	stepY := rowHeight + gap
	for i := 0; i < count; i++ {
		y := float32(i) * stepY
		slots[i] = GallerySlot{
			Index: i,
			Row:   i,
			X:     0,
			Y:     y,
			W:     containerWidth,
			H:     rowHeight,
			FullH: rowHeight,
		}
		rows[i] = GalleryLayoutRow{
			Y:      y,
			Height: rowHeight,
			Start:  i,
			End:    i + 1,
		}
	}
	totalH := float32(count)*rowHeight + float32(max(count-1, 0))*gap
	return GalleryPlan{
		Slots:       slots,
		Rows:        rows,
		TotalHeight: totalH,
	}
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
