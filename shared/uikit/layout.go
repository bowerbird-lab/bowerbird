package uikit

import "math"

type LayoutItem struct {
	Index  int
	ID     string
	Width  int
	Height int
}

type GalleryTile struct {
	Index  int
	ID     string
	Width  float32
	Height float32
}

type GalleryRow struct {
	Key    string
	Height float32
	Tiles  []GalleryTile
}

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

func ItemAspectRatio(w, h int) float32 {
	return float32(aspectRatio(w, h))
}

type GallerySlot struct {
	Index int
	Row   int
	X     float32
	Y     float32
	W     float32
	H     float32
	FullH float32
}

type GalleryLayoutRow struct {
	Y      float32
	Height float32
	Start  int
	End    int
}

type compactGallerySlot struct {
	x float32
	w float32
}

type GalleryPlan struct {
	Slots       []GallerySlot
	Rows        []GalleryLayoutRow
	TotalHeight float32

	compact      bool
	compactSlots []compactGallerySlot
	extraH       float32

	uniform bool
	count   int
	cols    int
	numRows int
	tileW   float32
	tileH   float32
	fullH   float32
	gap     float32
}

func (p *GalleryPlan) Uniform() bool {
	return p.uniform
}

func (p *GalleryPlan) SlotCount() int {
	if p.uniform {
		return p.count
	}
	if p.compact {
		return len(p.compactSlots)
	}
	return len(p.Slots)
}

func (p *GalleryPlan) RowCount() int {
	if p.uniform {
		return p.numRows
	}
	return len(p.Rows)
}

func (p *GalleryPlan) rowIndexForSlot(i int) int {
	lo, hi := 0, len(p.Rows)-1
	for lo <= hi {
		mid := (lo + hi) >> 1
		r := p.Rows[mid]
		if i < r.Start {
			hi = mid - 1
		} else if i >= r.End {
			lo = mid + 1
		} else {
			return mid
		}
	}
	return 0
}

func (p *GalleryPlan) SlotAt(i int) GallerySlot {
	if p.uniform {
		row := i / p.cols
		col := i - row*p.cols
		return GallerySlot{
			Index: i,
			Row:   row,
			X:     float32(col) * (p.tileW + p.gap),
			Y:     float32(row) * (p.fullH + p.gap),
			W:     p.tileW,
			H:     p.tileH,
			FullH: p.fullH,
		}
	}
	if p.compact {
		rIdx := p.rowIndexForSlot(i)
		row := p.Rows[rIdx]
		cs := p.compactSlots[i]
		return GallerySlot{
			Index: i,
			Row:   rIdx,
			X:     cs.x,
			Y:     row.Y,
			W:     cs.w,
			H:     row.Height - p.extraH,
			FullH: row.Height,
		}
	}
	return p.Slots[i]
}

func (p *GalleryPlan) RowAt(r int) GalleryLayoutRow {
	if p.uniform {
		start := r * p.cols
		end := start + p.cols
		if end > p.count {
			end = p.count
		}
		return GalleryLayoutRow{
			Y:      float32(r) * (p.fullH + p.gap),
			Height: p.fullH,
			Start:  start,
			End:    end,
		}
	}
	return p.Rows[r]
}

func (p *GalleryPlan) VisibleRowRange(topY, bottomY float32) (firstRow, lastRow int, ok bool) {
	if p.uniform {
		if p.numRows == 0 || bottomY < 0 || topY > p.TotalHeight {
			return 0, 0, false
		}
		stepY := p.fullH + p.gap
		if stepY <= 0 {
			return 0, p.numRows - 1, true
		}
		firstRow = int(math.Ceil(float64(topY-p.fullH) / float64(stepY)))
		if firstRow < 0 {
			firstRow = 0
		}
		if firstRow >= p.numRows {
			return 0, 0, false
		}
		if float32(firstRow)*stepY+p.fullH < topY {
			firstRow++
			if firstRow >= p.numRows {
				return 0, 0, false
			}
		}
		lastRow = int(math.Floor(float64(bottomY) / float64(stepY)))
		if lastRow >= p.numRows {
			lastRow = p.numRows - 1
		}
		if lastRow < firstRow {
			return 0, 0, false
		}
		return firstRow, lastRow, true
	}
	n := len(p.Rows)
	if n == 0 || bottomY < 0 || topY > p.TotalHeight {
		return 0, 0, false
	}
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

func (p *GalleryPlan) VisibleSlotRange(topY, bottomY float32) (firstSlot, lastSlot int, ok bool) {
	firstRow, lastRow, ok := p.VisibleRowRange(topY, bottomY)
	if !ok {
		return 0, 0, false
	}
	if p.uniform {
		firstSlot = firstRow * p.cols
		lastSlot = (lastRow + 1) * p.cols
		if lastSlot > p.count {
			lastSlot = p.count
		}
		return firstSlot, lastSlot, true
	}
	return p.Rows[firstRow].Start, p.Rows[lastRow].End, true
}

func (p *GalleryPlan) IndexAtPoint(x, y float32) int {
	if p.uniform {
		if p.count == 0 || x < 0 || y < 0 || y > p.TotalHeight {
			return -1
		}
		stepY := p.fullH + p.gap
		stepX := p.tileW + p.gap
		if stepY <= 0 || stepX <= 0 {
			return -1
		}
		row := int(y / stepY)
		if row < 0 || row >= p.numRows || y > float32(row)*stepY+p.fullH {
			return -1
		}
		col := int(x / stepX)
		if col < 0 || col >= p.cols || x > float32(col)*stepX+p.tileW {
			return -1
		}
		idx := row*p.cols + col
		if idx >= p.count {
			return -1
		}
		return idx
	}
	firstRow, lastRow, ok := p.VisibleRowRange(y, y)
	if !ok {
		return -1
	}
	if p.compact {
		for r := firstRow; r <= lastRow; r++ {
			row := p.Rows[r]
			if y < row.Y || y > row.Y+row.Height {
				continue
			}
			for i := row.Start; i < row.End; i++ {
				cs := p.compactSlots[i]
				if x >= cs.x && x <= cs.x+cs.w {
					return i
				}
			}
		}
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

func (p *GalleryPlan) AppendItemsInRect(dst []int, left, top, right, bottom float32) []int {
	if p.uniform {
		firstRow, lastRow, ok := p.VisibleRowRange(top, bottom)
		if !ok || right < 0 {
			return dst
		}
		stepX := p.tileW + p.gap
		if stepX <= 0 {
			return dst
		}
		col0 := int(math.Ceil(float64(left-p.tileW) / float64(stepX)))
		if col0 < 0 {
			col0 = 0
		}
		if col0 >= p.cols {
			return dst
		}
		if float32(col0)*stepX+p.tileW < left {
			col0++
			if col0 >= p.cols {
				return dst
			}
		}
		col1 := int(math.Floor(float64(right) / float64(stepX)))
		if col1 >= p.cols {
			col1 = p.cols - 1
		}
		if col1 < col0 {
			return dst
		}
		for r := firstRow; r <= lastRow; r++ {
			base := r * p.cols
			for c := col0; c <= col1; c++ {
				idx := base + c
				if idx >= p.count {
					break
				}
				dst = append(dst, idx)
			}
		}
		return dst
	}
	firstRow, lastRow, ok := p.VisibleRowRange(top, bottom)
	if !ok {
		return dst
	}
	if p.compact {
		for r := firstRow; r <= lastRow; r++ {
			row := p.Rows[r]
			if row.Y+row.Height < top || row.Y > bottom {
				continue
			}
			for i := row.Start; i < row.End; i++ {
				cs := p.compactSlots[i]
				if !(cs.x+cs.w < left || cs.x > right) {
					dst = append(dst, i)
				}
			}
		}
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

func BuildJustifiedPlanInto(dst *GalleryPlan, ratios []float32, containerWidth, targetHeight, gap float32, showCaption bool, captionHeight float32) {
	if dst == nil {
		return
	}
	dst.uniform = false
	dst.compact = true
	dst.Slots = nil
	dst.count = 0
	dst.cols = 0
	dst.numRows = 0
	dst.tileW = 0
	dst.tileH = 0
	dst.fullH = 0
	dst.gap = 0

	n := len(ratios)
	if n == 0 {
		dst.compactSlots = nil
		dst.Rows = nil
		dst.TotalHeight = 0
		dst.extraH = 0
		return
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
	dst.extraH = extraH

	if cap(dst.compactSlots) < n || cap(dst.compactSlots) > max(4096, n*4) {
		dst.compactSlots = make([]compactGallerySlot, n)
	} else {
		dst.compactSlots = dst.compactSlots[:n]
	}
	slots := dst.compactSlots
	estPerRow := max(1, int(containerWidth/(targetHeight+gap)))
	estRows := (n+estPerRow-1)/estPerRow + 1
	if cap(dst.Rows) < estRows || cap(dst.Rows) > max(1024, estRows*4) {
		dst.Rows = make([]GalleryLayoutRow, 0, estRows)
	} else {
		dst.Rows = dst.Rows[:0]
	}
	rows := dst.Rows

	cw64 := float64(containerWidth)
	th64 := float64(targetHeight)
	gap64 := float64(gap)
	maxH := th64 * 1.45
	lastFillMaxH := th64 * 1.35

	rowStart := 0
	ratiosSum := 0.0
	curY := float32(0)

	for i := range n {
		r := float64(ratios[i])
		if r <= 0 {
			r = 1.0
		}
		count := i - rowStart + 1
		nextSum := ratiosSum + r
		projectedW := nextSum*th64 + gap64*float64(count-1)
		if count > 1 && projectedW > cw64 {
			rowCount := i - rowStart
			if rowCount > 0 && ratiosSum > 0 {
				availableW := cw64 - gap64*float64(rowCount-1)
				if availableW < 40 {
					availableW = 40
				}
				rowH := availableW / ratiosSum
				if rowH < 64 {
					rowH = 64
				}
				tileH := float32(int(rowH + 0.5))
				fullH := tileH + extraH
				curX := float32(0)
				for j := rowStart; j < rowStart+rowCount; j++ {
					jr := float64(ratios[j])
					if jr <= 0 {
						jr = 1.0
					}
					tileW := float32(int(rowH*jr + 0.5))
					if tileW < 36 {
						tileW = 36
					}
					slots[j] = compactGallerySlot{
						x: curX,
						w: tileW,
					}
					curX += tileW + gap
				}
				rows = append(rows, GalleryLayoutRow{
					Y:      curY,
					Height: fullH,
					Start:  rowStart,
					End:    rowStart + rowCount,
				})
				curY += fullH + gap
			}
			rowStart = i
			ratiosSum = r
		} else {
			ratiosSum = nextSum
		}
		if i == n-1 {
			remCount := i - rowStart + 1
			if remCount > 0 && ratiosSum > 0 {
				availableW := cw64 - gap64*float64(remCount-1)
				projectedH := availableW / math.Max(ratiosSum, 0.1)
				shouldFill := projectedH <= lastFillMaxH
				if availableW < 40 {
					availableW = 40
				}
				rowH := th64
				if shouldFill {
					rowH = availableW / ratiosSum
				}
				if rowH < 64 {
					rowH = 64
				}
				if !shouldFill && rowH > maxH {
					rowH = maxH
				}
				tileH := float32(int(rowH + 0.5))
				fullH := tileH + extraH
				curX := float32(0)
				for j := rowStart; j < rowStart+remCount; j++ {
					jr := float64(ratios[j])
					if jr <= 0 {
						jr = 1.0
					}
					tileW := float32(int(rowH*jr + 0.5))
					if tileW < 36 {
						tileW = 36
					}
					slots[j] = compactGallerySlot{
						x: curX,
						w: tileW,
					}
					curX += tileW + gap
				}
				rows = append(rows, GalleryLayoutRow{
					Y:      curY,
					Height: fullH,
					Start:  rowStart,
					End:    rowStart + remCount,
				})
				curY += fullH + gap
			}
		}
	}

	totalH := curY
	if len(rows) > 0 {
		totalH -= gap
	}
	dst.compactSlots = slots
	dst.Rows = rows
	dst.TotalHeight = totalH
}

func BuildJustifiedPlan(ratios []float32, containerWidth, targetHeight, gap float32, showCaption bool, captionHeight float32) GalleryPlan {
	var p GalleryPlan
	BuildJustifiedPlanInto(&p, ratios, containerWidth, targetHeight, gap, showCaption, captionHeight)
	return p
}

func BuildFastGridPlan(count int, containerWidth, gap float32, cols int, showCaption bool, captionHeight float32) GalleryPlan {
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
	numRows := (count + cols - 1) / cols
	totalH := float32(numRows)*fullH + float32(max(numRows-1, 0))*gap
	return GalleryPlan{
		TotalHeight: totalH,
		uniform:     true,
		count:       count,
		cols:        cols,
		numRows:     numRows,
		tileW:       tileSize,
		tileH:       tileSize,
		fullH:       fullH,
		gap:         gap,
	}
}

func BuildFastListPlan(count int, containerWidth, rowHeight, gap float32) GalleryPlan {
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
	totalH := float32(count)*rowHeight + float32(max(count-1, 0))*gap
	return GalleryPlan{
		TotalHeight: totalH,
		uniform:     true,
		count:       count,
		cols:        1,
		numRows:     count,
		tileW:       containerWidth,
		tileH:       rowHeight,
		fullH:       rowHeight,
		gap:         gap,
	}
}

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
