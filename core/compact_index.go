package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"sync"
)

const (
	compactFlagHasThumb     uint8 = 1 << 0
	compactFlagInTrash      uint8 = 1 << 1
	compactFlagIsLinked     uint8 = 1 << 2
	compactFlagHasVariants  uint8 = 1 << 3
	compactFlagHasVariantOf uint8 = 1 << 4
	compactColorPresent     uint32 = 1 << 24
)

type CompactItem struct {
	Size   int64
	IDOff  uint32
	Width  int32
	Height int32
	DomRGB uint32
	IDLen  uint16
	ExtID  uint16
	MimeID uint16
	Flags  uint8
	Rating uint8
}

type CompactVariantInfo struct {
	VariantOf string
	Variants  []string
}

type CompactLinkInfo struct {
	LinkType          string
	SourceLibraryID   string
	SourceLibraryName string
}

type CompactWorkspaceIndex struct {
	idArena   string
	entries   []CompactItem
	exts      []string
	mimes     []string
	variants  map[string]CompactVariantInfo
	links     map[string]CompactLinkInfo
	totalSize int64

	hashMu    sync.RWMutex
	hashSlots []int32
}

func NewCompactWorkspaceIndexFromItems(items []Item) *CompactWorkspaceIndex {
	if len(items) == 0 {
		return &CompactWorkspaceIndex{}
	}
	idBytes := 0
	for i := range items {
		idBytes += len(items[i].ID)
	}
	idBuf := make([]byte, 0, idBytes)
	entries := make([]CompactItem, len(items))
	extLookup := make(map[string]uint16, 16)
	mimeLookup := make(map[string]uint16, 16)
	exts := []string{""}
	mimes := []string{""}
	var variants map[string]CompactVariantInfo
	var links map[string]CompactLinkInfo
	var totalSize int64

	for i := range items {
		it := &items[i]
		off := uint32(len(idBuf))
		idBuf = append(idBuf, it.ID...)
		var flags uint8
		if it.HasThumbnail {
			flags |= compactFlagHasThumb
		}
		if it.InTrash {
			flags |= compactFlagInTrash
		}
		if it.IsLinked || it.LinkType == LinkTypeLibrary {
			flags |= compactFlagIsLinked
		}
		if len(it.Variants) > 0 {
			flags |= compactFlagHasVariants
		}
		if it.VariantOf != "" {
			flags |= compactFlagHasVariantOf
		}
		rating := uint8(0)
		if it.Rating > 0 {
			if it.Rating > 5 {
				rating = 5
			} else {
				rating = uint8(it.Rating)
			}
		}
		entries[i] = CompactItem{
			Size:   it.Size,
			IDOff:  off,
			Width:  int32(it.Width),
			Height: int32(it.Height),
			DomRGB: packHexRGBString(it.DominantColor),
			IDLen:  uint16(len(it.ID)),
			ExtID:  internString(it.Extension, &exts, extLookup),
			MimeID: internString(it.MimeType, &mimes, mimeLookup),
			Flags:  flags,
			Rating: rating,
		}
		totalSize += it.Size
	}

	arena := string(idBuf)
	for i := range items {
		it := &items[i]
		id := arena[entries[i].IDOff : entries[i].IDOff+uint32(entries[i].IDLen)]
		if len(it.Variants) > 0 || it.VariantOf != "" {
			if variants == nil {
				variants = make(map[string]CompactVariantInfo, 16)
			}
			variants[id] = CompactVariantInfo{
				VariantOf: it.VariantOf,
				Variants:  slices.Clone(it.Variants),
			}
		}
		if it.IsLinked || it.LinkType != "" || it.SourceLibraryID != "" || it.SourceLibraryName != "" {
			if links == nil {
				links = make(map[string]CompactLinkInfo, 8)
			}
			links[id] = CompactLinkInfo{
				LinkType:          it.LinkType,
				SourceLibraryID:   it.SourceLibraryID,
				SourceLibraryName: it.SourceLibraryName,
			}
		}
	}

	return &CompactWorkspaceIndex{
		idArena:   arena,
		entries:   entries,
		exts:      exts,
		mimes:     mimes,
		variants:  variants,
		links:     links,
		totalSize: totalSize,
	}
}

func internString(s string, table *[]string, lookup map[string]uint16) uint16 {
	if s == "" {
		return 0
	}
	if id, ok := lookup[s]; ok {
		return id
	}
	if len(*table) >= 65535 {
		return 0
	}
	id := uint16(len(*table))
	*table = append(*table, s)
	lookup[s] = id
	return id
}

func internBytes(b []byte, table *[]string, lookup map[string]uint16) uint16 {
	if len(b) == 0 {
		return 0
	}
	if id, ok := lookup[string(b)]; ok {
		return id
	}
	if len(*table) >= 65535 {
		return 0
	}
	s := string(b)
	id := uint16(len(*table))
	*table = append(*table, s)
	lookup[s] = id
	return id
}

func hexNibbleByte(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}

func packHexRGBBytes(b []byte) uint32 {
	if len(b) == 0 {
		return 0
	}
	for len(b) > 0 && (b[0] == ' ' || b[0] == '\t') {
		b = b[1:]
	}
	for len(b) > 0 && (b[len(b)-1] == ' ' || b[len(b)-1] == '\t') {
		b = b[:len(b)-1]
	}
	if len(b) > 0 && b[0] == '#' {
		b = b[1:]
	}
	if len(b) != 6 {
		return 0
	}
	r0, ok0 := hexNibbleByte(b[0])
	r1, ok1 := hexNibbleByte(b[1])
	g0, ok2 := hexNibbleByte(b[2])
	g1, ok3 := hexNibbleByte(b[3])
	b0, ok4 := hexNibbleByte(b[4])
	b1, ok5 := hexNibbleByte(b[5])
	if !ok0 || !ok1 || !ok2 || !ok3 || !ok4 || !ok5 {
		return 0
	}
	r := uint32(r0<<4 | r1)
	g := uint32(g0<<4 | g1)
	bl := uint32(b0<<4 | b1)
	return compactColorPresent | (r << 16) | (g << 8) | bl
}

func packHexRGBString(s string) uint32 {
	if s == "" {
		return 0
	}
	s = strings.TrimSpace(s)
	if len(s) > 0 && s[0] == '#' {
		s = s[1:]
	}
	if len(s) != 6 {
		return 0
	}
	r0, ok0 := hexNibbleByte(s[0])
	r1, ok1 := hexNibbleByte(s[1])
	g0, ok2 := hexNibbleByte(s[2])
	g1, ok3 := hexNibbleByte(s[3])
	b0, ok4 := hexNibbleByte(s[4])
	b1, ok5 := hexNibbleByte(s[5])
	if !ok0 || !ok1 || !ok2 || !ok3 || !ok4 || !ok5 {
		return 0
	}
	r := uint32(r0<<4 | r1)
	g := uint32(g0<<4 | g1)
	bl := uint32(b0<<4 | b1)
	return compactColorPresent | (r << 16) | (g << 8) | bl
}

func formatCompactRGBHex(packed uint32) string {
	if packed&compactColorPresent == 0 {
		return ""
	}
	const hexDigits = "0123456789ABCDEF"
	var buf [7]byte
	buf[0] = '#'
	buf[1] = hexDigits[(packed>>20)&0xF]
	buf[2] = hexDigits[(packed>>16)&0xF]
	buf[3] = hexDigits[(packed>>12)&0xF]
	buf[4] = hexDigits[(packed>>8)&0xF]
	buf[5] = hexDigits[(packed>>4)&0xF]
	buf[6] = hexDigits[packed&0xF]
	return string(buf[:])
}

func fnv1aString(s string) uint64 {
	var h uint64 = 14695981039346656037
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	return h
}

func (c *CompactWorkspaceIndex) Len() int {
	if c == nil {
		return 0
	}
	return len(c.entries)
}

func (c *CompactWorkspaceIndex) TotalSize() int64 {
	if c == nil {
		return 0
	}
	return c.totalSize
}

func (c *CompactWorkspaceIndex) IDAt(i int) string {
	if c == nil || i < 0 || i >= len(c.entries) {
		return ""
	}
	e := c.entries[i]
	return c.idArena[e.IDOff : e.IDOff+uint32(e.IDLen)]
}

func (c *CompactWorkspaceIndex) DimsAt(i int) (int, int) {
	if c == nil || i < 0 || i >= len(c.entries) {
		return 0, 0
	}
	e := c.entries[i]
	return int(e.Width), int(e.Height)
}

func (c *CompactWorkspaceIndex) SizeAt(i int) int64 {
	if c == nil || i < 0 || i >= len(c.entries) {
		return 0
	}
	return c.entries[i].Size
}

func (c *CompactWorkspaceIndex) HasThumbnailAt(i int) bool {
	if c == nil || i < 0 || i >= len(c.entries) {
		return false
	}
	return c.entries[i].Flags&compactFlagHasThumb != 0
}

func (c *CompactWorkspaceIndex) InTrashAt(i int) bool {
	if c == nil || i < 0 || i >= len(c.entries) {
		return false
	}
	return c.entries[i].Flags&compactFlagInTrash != 0
}

func (c *CompactWorkspaceIndex) RatingAt(i int) int {
	if c == nil || i < 0 || i >= len(c.entries) {
		return 0
	}
	return int(c.entries[i].Rating)
}

func (c *CompactWorkspaceIndex) ExtAt(i int) string {
	if c == nil || i < 0 || i >= len(c.entries) {
		return ""
	}
	id := int(c.entries[i].ExtID)
	if id < 0 || id >= len(c.exts) {
		return ""
	}
	return c.exts[id]
}

func (c *CompactWorkspaceIndex) MimeAt(i int) string {
	if c == nil || i < 0 || i >= len(c.entries) {
		return ""
	}
	id := int(c.entries[i].MimeID)
	if id < 0 || id >= len(c.mimes) {
		return ""
	}
	return c.mimes[id]
}

func (c *CompactWorkspaceIndex) DominantColorRGBAt(i int) (r, g, b uint8, ok bool) {
	if c == nil || i < 0 || i >= len(c.entries) {
		return 0, 0, 0, false
	}
	p := c.entries[i].DomRGB
	if p&compactColorPresent == 0 {
		return 0, 0, 0, false
	}
	return uint8((p >> 16) & 0xFF), uint8((p >> 8) & 0xFF), uint8(p & 0xFF), true
}

func (c *CompactWorkspaceIndex) DominantColorHexAt(i int) string {
	if c == nil || i < 0 || i >= len(c.entries) {
		return ""
	}
	return formatCompactRGBHex(c.entries[i].DomRGB)
}

func (c *CompactWorkspaceIndex) VariantCountAt(i int) int {
	if c == nil || i < 0 || i >= len(c.entries) || c.entries[i].Flags&compactFlagHasVariants == 0 || len(c.variants) == 0 {
		return 0
	}
	return len(c.variants[c.IDAt(i)].Variants)
}

func (c *CompactWorkspaceIndex) SummaryItemAt(i int) Item {
	if c == nil || i < 0 || i >= len(c.entries) {
		return Item{}
	}
	e := c.entries[i]
	id := c.idArena[e.IDOff : e.IDOff+uint32(e.IDLen)]
	var ext, mime string
	if int(e.ExtID) < len(c.exts) {
		ext = c.exts[e.ExtID]
	}
	if int(e.MimeID) < len(c.mimes) {
		mime = c.mimes[e.MimeID]
	}
	it := Item{
		ID:            id,
		Extension:     ext,
		MimeType:      mime,
		Width:         int(e.Width),
		Height:        int(e.Height),
		Size:          e.Size,
		Rating:        int(e.Rating),
		HasThumbnail:  e.Flags&compactFlagHasThumb != 0,
		DominantColor: formatCompactRGBHex(e.DomRGB),
		InTrash:       e.Flags&compactFlagInTrash != 0,
		IsLinked:      e.Flags&compactFlagIsLinked != 0,
	}
	if (e.Flags&(compactFlagHasVariants|compactFlagHasVariantOf)) != 0 && len(c.variants) > 0 {
		if vi, ok := c.variants[id]; ok {
			it.Variants = vi.Variants
			it.VariantOf = vi.VariantOf
		}
	}
	if e.Flags&compactFlagIsLinked != 0 && len(c.links) > 0 {
		if li, ok := c.links[id]; ok {
			it.LinkType = li.LinkType
			it.SourceLibraryID = li.SourceLibraryID
			it.SourceLibraryName = li.SourceLibraryName
			it.IsLinked = li.LinkType == LinkTypeLibrary
		}
	}
	return it
}

func (c *CompactWorkspaceIndex) IDsSlice() []string {
	if c == nil || len(c.entries) == 0 {
		return nil
	}
	out := make([]string, len(c.entries))
	for i, e := range c.entries {
		out[i] = c.idArena[e.IDOff : e.IDOff+uint32(e.IDLen)]
	}
	return out
}

func (c *CompactWorkspaceIndex) ensureHashSlotsLocked() []int32 {
	if len(c.hashSlots) > 0 {
		return c.hashSlots
	}
	n := len(c.entries)
	capSlots := 512
	minSlots := n*4/3 + 1
	for capSlots < minSlots {
		capSlots <<= 1
	}
	slots := make([]int32, capSlots)
	mask := uint64(capSlots - 1)
	for i, e := range c.entries {
		id := c.idArena[e.IDOff : e.IDOff+uint32(e.IDLen)]
		pos := fnv1aString(id) & mask
		for slots[pos] != 0 {
			pos = (pos + 1) & mask
		}
		slots[pos] = int32(i + 1)
	}
	c.hashSlots = slots
	return slots
}

func (c *CompactWorkspaceIndex) IndexOf(id string) int {
	if c == nil || id == "" || len(c.entries) == 0 {
		return -1
	}
	if len(c.entries) <= 256 {
		for i, e := range c.entries {
			if int(e.IDLen) == len(id) && c.idArena[e.IDOff:e.IDOff+uint32(e.IDLen)] == id {
				return i
			}
		}
		return -1
	}
	c.hashMu.RLock()
	slots := c.hashSlots
	c.hashMu.RUnlock()
	if len(slots) == 0 {
		c.hashMu.Lock()
		slots = c.ensureHashSlotsLocked()
		c.hashMu.Unlock()
	}
	mask := uint64(len(slots) - 1)
	pos := fnv1aString(id) & mask
	for {
		v := slots[pos]
		if v == 0 {
			return -1
		}
		idx := int(v - 1)
		e := c.entries[idx]
		if int(e.IDLen) == len(id) && c.idArena[e.IDOff:e.IDOff+uint32(e.IDLen)] == id {
			return idx
		}
		pos = (pos + 1) & mask
	}
}

func (c *CompactWorkspaceIndex) TrimHashIndex() {
	if c == nil {
		return
	}
	c.hashMu.Lock()
	c.hashSlots = nil
	c.hashMu.Unlock()
}

func (c *CompactWorkspaceIndex) UpdateEntryFromItem(i int, item Item) {
	if c == nil || i < 0 || i >= len(c.entries) {
		return
	}
	e := &c.entries[i]
	c.totalSize += item.Size - e.Size
	e.Size = item.Size
	if item.Width > 0 {
		e.Width = int32(item.Width)
	}
	if item.Height > 0 {
		e.Height = int32(item.Height)
	}
	if item.HasThumbnail {
		e.Flags |= compactFlagHasThumb
	} else {
		e.Flags &^= compactFlagHasThumb
	}
	if packed := packHexRGBString(item.DominantColor); packed != 0 {
		e.DomRGB = packed
	}
	if item.Rating >= 0 && item.Rating <= 5 {
		e.Rating = uint8(item.Rating)
	}
}

func (c *CompactWorkspaceIndex) ApplyVariantGrouping(expanded map[string]bool, variantMode string) {
	if c == nil || len(c.entries) == 0 || variantMode == "flat" || len(c.variants) == 0 {
		return
	}

	hasVariantChild := false
	hasExpandedVariant := false
	for i := range c.entries {
		f := c.entries[i].Flags
		if f&compactFlagHasVariantOf != 0 {
			hasVariantChild = true
		}
		if f&compactFlagHasVariants != 0 && len(expanded) > 0 {
			if expanded[c.IDAt(i)] {
				hasExpandedVariant = true
			}
		}
	}
	if !hasVariantChild && !hasExpandedVariant {
		return
	}

	needed := make(map[string]int, len(c.variants)*2)
	for i := range c.entries {
		f := c.entries[i].Flags
		if f&(compactFlagHasVariantOf|compactFlagHasVariants) == 0 {
			continue
		}
		id := c.IDAt(i)
		vi, ok := c.variants[id]
		if !ok {
			continue
		}
		if vi.VariantOf != "" {
			needed[vi.VariantOf] = -1
		}
		if expanded[id] && len(vi.Variants) > 0 {
			for _, vid := range vi.Variants {
				needed[vid] = -1
			}
		}
	}
	if len(needed) == 0 {
		return
	}
	for i := range c.entries {
		id := c.IDAt(i)
		if _, ok := needed[id]; ok {
			needed[id] = i
		}
	}

	needsRebuild := false
	for i := range c.entries {
		f := c.entries[i].Flags
		if f&(compactFlagHasVariantOf|compactFlagHasVariants) == 0 {
			continue
		}
		id := c.IDAt(i)
		vi, ok := c.variants[id]
		if !ok {
			continue
		}
		if vi.VariantOf != "" {
			if idx, ok := needed[vi.VariantOf]; ok && idx >= 0 {
				needsRebuild = true
				break
			}
		}
		if expanded[id] && len(vi.Variants) > 0 {
			for _, vid := range vi.Variants {
				if idx, ok := needed[vid]; ok && idx >= 0 {
					needsRebuild = true
					break
				}
			}
			if needsRebuild {
				break
			}
		}
	}
	if !needsRebuild {
		return
	}

	c.TrimHashIndex()

	if !hasExpandedVariant {
		write := 0
		var totalSize int64
		for i := range c.entries {
			e := c.entries[i]
			if e.Flags&compactFlagHasVariantOf != 0 {
				if vi, ok := c.variants[c.IDAt(i)]; ok && vi.VariantOf != "" {
					if idx, ok := needed[vi.VariantOf]; ok && idx >= 0 {
						continue
					}
				}
			}
			if write != i {
				c.entries[write] = e
			}
			totalSize += e.Size
			write++
		}
		c.entries = c.entries[:write]
		c.totalSize = totalSize
		return
	}

	out := make([]CompactItem, 0, len(c.entries))
	var totalSize int64
	for i := range c.entries {
		e := c.entries[i]
		id := c.IDAt(i)
		if e.Flags&compactFlagHasVariantOf != 0 {
			if vi, ok := c.variants[id]; ok && vi.VariantOf != "" {
				if idx, ok := needed[vi.VariantOf]; ok && idx >= 0 {
					continue
				}
			}
		}
		out = append(out, e)
		totalSize += e.Size
		if e.Flags&compactFlagHasVariants != 0 && expanded[id] {
			if vi, ok := c.variants[id]; ok && len(vi.Variants) > 0 {
				for _, vid := range vi.Variants {
					if vIdx, ok := needed[vid]; ok && vIdx >= 0 {
						ve := c.entries[vIdx]
						out = append(out, ve)
						totalSize += ve.Size
					}
				}
			}
		}
	}
	c.entries = out
	c.totalSize = totalSize
}

func (m *LibraryManager) filterActiveCompactVariantsLocked(ctx context.Context, db *sql.DB, idx *CompactWorkspaceIndex) {
	if idx == nil || len(idx.variants) == 0 || db == nil {
		return
	}
	var refs []string
	seen := make(map[string]struct{}, len(idx.variants)*2)
	for id, vi := range idx.variants {
		if vi.VariantOf != "" {
			if _, ok := seen[vi.VariantOf]; !ok {
				seen[vi.VariantOf] = struct{}{}
				refs = append(refs, vi.VariantOf)
			}
		}
		for _, vid := range vi.Variants {
			if vid == "" {
				continue
			}
			if _, ok := seen[vid]; !ok {
				seen[vid] = struct{}{}
				refs = append(refs, vid)
			}
		}
		_ = id
	}
	if len(refs) == 0 {
		return
	}
	active := make(map[string]bool, len(refs))
	const chunkSize = 500
	for start := 0; start < len(refs); start += chunkSize {
		end := min(start+chunkSize, len(refs))
		chunk := refs[start:end]
		placeholders := make([]string, len(chunk))
		args := make([]any, len(chunk))
		for i, id := range chunk {
			placeholders[i] = "?"
			args[i] = id
		}
		rows, err := db.QueryContext(ctx, "SELECT id FROM items WHERE id IN ("+strings.Join(placeholders, ",")+") AND COALESCE(in_trash,0)=0", args...)
		if err != nil {
			return
		}
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil && id != "" {
				active[id] = true
			}
		}
		rows.Close()
	}

	changed := false
	for id, vi := range idx.variants {
		origOf := vi.VariantOf
		if vi.VariantOf != "" && !active[vi.VariantOf] {
			vi.VariantOf = ""
		}
		var filtered []string
		varChanged := false
		for i, vid := range vi.Variants {
			if active[vid] {
				if varChanged {
					filtered = append(filtered, vid)
				}
				continue
			}
			if !varChanged {
				varChanged = true
				if i > 0 {
					filtered = make([]string, i, len(vi.Variants)-1)
					copy(filtered, vi.Variants[:i])
				}
			}
		}
		if varChanged {
			vi.Variants = filtered
		}
		if vi.VariantOf != origOf || varChanged {
			changed = true
			if vi.VariantOf == "" && len(vi.Variants) == 0 {
				delete(idx.variants, id)
			} else {
				idx.variants[id] = vi
			}
		}
	}
	if !changed {
		return
	}
	for i := range idx.entries {
		if idx.entries[i].Flags&(compactFlagHasVariants|compactFlagHasVariantOf) == 0 {
			continue
		}
		id := idx.IDAt(i)
		vi, ok := idx.variants[id]
		if !ok {
			idx.entries[i].Flags &^= compactFlagHasVariants | compactFlagHasVariantOf
			continue
		}
		if len(vi.Variants) == 0 {
			idx.entries[i].Flags &^= compactFlagHasVariants
		}
		if vi.VariantOf == "" {
			idx.entries[i].Flags &^= compactFlagHasVariantOf
		}
	}
}

func (m *LibraryManager) hydrateCompactLinkMetadataLocked(ctx context.Context, db *sql.DB, idx *CompactWorkspaceIndex, linkedIDs []string) {
	if idx == nil || len(linkedIDs) == 0 || db == nil {
		return
	}
	if idx.links == nil {
		idx.links = make(map[string]CompactLinkInfo, len(linkedIDs))
	}
	const chunkSize = 500
	for start := 0; start < len(linkedIDs); start += chunkSize {
		end := min(start+chunkSize, len(linkedIDs))
		chunk := linkedIDs[start:end]
		placeholders := make([]string, len(chunk))
		args := make([]any, len(chunk))
		for i, id := range chunk {
			placeholders[i] = "?"
			args[i] = id
		}
		rows, err := db.QueryContext(ctx, "SELECT id, COALESCE(link_type,''), COALESCE(source_library_id,''), COALESCE(source_library_name,'') FROM items WHERE id IN ("+strings.Join(placeholders, ",")+")", args...)
		if err != nil {
			return
		}
		for rows.Next() {
			var id, lt, srcLibID, srcLibName string
			if rows.Scan(&id, &lt, &srcLibID, &srcLibName) == nil && id != "" {
				idx.links[id] = CompactLinkInfo{
					LinkType:          lt,
					SourceLibraryID:   srcLibID,
					SourceLibraryName: srcLibName,
				}
			}
		}
		rows.Close()
	}
}

func sortCompactEntriesByName(entries []CompactItem, names []string, idArena string, desc bool) {
	n := len(entries)
	if n <= 1 || len(names) != n {
		return
	}
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		na, nb := names[a], names[b]
		if na != nb {
			if desc {
				if NaturalLess(nb, na) {
					return -1
				}
				return 1
			}
			if NaturalLess(na, nb) {
				return -1
			}
			return 1
		}
		ea, eb := entries[a], entries[b]
		ia := idArena[ea.IDOff : ea.IDOff+uint32(ea.IDLen)]
		ib := idArena[eb.IDOff : eb.IDOff+uint32(eb.IDLen)]
		if ia == ib {
			return 0
		}
		if desc {
			if ia > ib {
				return -1
			}
			return 1
		}
		if ia < ib {
			return -1
		}
		return 1
	})
	sorted := make([]CompactItem, n)
	for i, src := range order {
		sorted[i] = entries[src]
	}
	copy(entries, sorted)
}

func (m *LibraryManager) WorkspaceCompactIndex(spec QuerySpec, sortOrder string, scope []string, unrated, trash bool) (*CompactWorkspaceIndex, error) {
	return m.WorkspaceCompactIndexContext(context.Background(), spec, sortOrder, scope, unrated, trash)
}

func (m *LibraryManager) WorkspaceCompactIndexContext(ctx context.Context, spec QuerySpec, sortOrder string, scope []string, unrated, trash bool) (*CompactWorkspaceIndex, error) {
	m.cacheMu.RLock()
	cached := m.cacheLoaded
	m.cacheMu.RUnlock()
	if cached {
		page, err := m.WorkspaceIndexContext(ctx, spec, sortOrder, scope, unrated, trash)
		if err != nil {
			return nil, err
		}
		return NewCompactWorkspaceIndexFromItems(page.Items), nil
	}

	m.mu.RLock()
	db := m.db
	active := m.activeLib
	if db == nil || active == nil {
		m.mu.RUnlock()
		return &CompactWorkspaceIndex{}, nil
	}
	defer m.mu.RUnlock()

	simple := simpleWorkspaceQuery(spec)
	nameSort := isNameSortOrder(sortOrder)
	needTrashFolders := trash && (len(spec.Folders) > 0 || spec.Uncategorized || slices.Contains(spec.Has, "folder") || slices.Contains(spec.No, "folder"))

	if simple && !nameSort && !needTrashFolders {
		where, args := diskItemScope(trash, scope)
		if unrated {
			where += " AND COALESCE(i.rating,0)=0"
		}
		var countHint int
		_ = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM items i WHERE "+where, args...).Scan(&countHint)

		cols := "i.id, i.width, i.height, i.size, i.has_thumbnail, COALESCE(i.dominant_color,''), i.extension, i.mime_type, COALESCE(i.rating,0), COALESCE(i.variant_of,''), COALESCE(i.variants_json,''), COALESCE(i.link_type,'')"
		rows, err := db.QueryContext(ctx, "SELECT "+cols+" FROM items i WHERE "+where+" ORDER BY "+diskItemOrder(sortOrder, trash), args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()

		entries := make([]CompactItem, 0, countHint)
		idBuf := make([]byte, 0, countHint*18)
		extLookup := make(map[string]uint16, 24)
		mimeLookup := make(map[string]uint16, 24)
		exts := []string{""}
		mimes := []string{""}
		type rawVariant struct {
			off          uint32
			idLen        uint16
			variantOf    string
			variantsJSON string
		}
		var rawVariants []rawVariant
		var linkedRefs []struct {
			off   uint32
			idLen uint16
		}
		var totalSize int64

		var (
			rawID      sql.RawBytes
			width      int32
			height     int32
			size       int64
			hasThumb   int
			rawDom     sql.RawBytes
			rawExt     sql.RawBytes
			rawMime    sql.RawBytes
			rating     int
			rawVarOf   sql.RawBytes
			rawVarJSON sql.RawBytes
			rawLink    sql.RawBytes
		)

		for rows.Next() {
			if err := rows.Scan(&rawID, &width, &height, &size, &hasThumb, &rawDom, &rawExt, &rawMime, &rating, &rawVarOf, &rawVarJSON, &rawLink); err != nil {
				return nil, err
			}
			off := uint32(len(idBuf))
			idBuf = append(idBuf, rawID...)
			idLen := uint16(len(rawID))

			var flags uint8
			if hasThumb != 0 {
				flags |= compactFlagHasThumb
			}
			if trash {
				flags |= compactFlagInTrash
			}
			if len(rawLink) > 0 && string(rawLink) == LinkTypeLibrary {
				flags |= compactFlagIsLinked
				linkedRefs = append(linkedRefs, struct {
					off   uint32
					idLen uint16
				}{off: off, idLen: idLen})
			}
			if !trash && (len(rawVarOf) > 0 || len(rawVarJSON) > 0) {
				if len(rawVarOf) > 0 {
					flags |= compactFlagHasVariantOf
				}
				if len(rawVarJSON) > 0 {
					flags |= compactFlagHasVariants
				}
				rawVariants = append(rawVariants, rawVariant{
					off:          off,
					idLen:        idLen,
					variantOf:    string(rawVarOf),
					variantsJSON: string(rawVarJSON),
				})
			}
			rVal := uint8(0)
			if rating > 0 {
				if rating > 5 {
					rVal = 5
				} else {
					rVal = uint8(rating)
				}
			}
			entries = append(entries, CompactItem{
				Size:   size,
				IDOff:  off,
				Width:  width,
				Height: height,
				DomRGB: packHexRGBBytes(rawDom),
				IDLen:  idLen,
				ExtID:  internBytes(rawExt, &exts, extLookup),
				MimeID: internBytes(rawMime, &mimes, mimeLookup),
				Flags:  flags,
				Rating: rVal,
			})
			totalSize += size
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}

		arena := string(idBuf)
		idBuf = nil
		idx := &CompactWorkspaceIndex{
			idArena:   arena,
			entries:   entries,
			exts:      exts,
			mimes:     mimes,
			totalSize: totalSize,
		}
		if len(rawVariants) > 0 {
			idx.variants = make(map[string]CompactVariantInfo, len(rawVariants))
			for _, rv := range rawVariants {
				id := arena[rv.off : rv.off+uint32(rv.idLen)]
				var vList []string
				if rv.variantsJSON != "" {
					_ = json.Unmarshal([]byte(rv.variantsJSON), &vList)
				}
				if rv.variantOf != "" || len(vList) > 0 {
					idx.variants[id] = CompactVariantInfo{
						VariantOf: rv.variantOf,
						Variants:  vList,
					}
				}
			}
			m.filterActiveCompactVariantsLocked(ctx, db, idx)
		}
		if len(linkedRefs) > 0 {
			linkedIDs := make([]string, len(linkedRefs))
			for i, ref := range linkedRefs {
				linkedIDs[i] = arena[ref.off : ref.off+uint32(ref.idLen)]
			}
			m.hydrateCompactLinkMetadataLocked(ctx, db, idx, linkedIDs)
		}
		return idx, nil
	}

	m.mu.RUnlock()
	var (
		entries    []CompactItem
		names      []string
		idBuf      []byte
		extLookup  = make(map[string]uint16, 24)
		mimeLookup = make(map[string]uint16, 24)
		exts       = []string{""}
		mimes      = []string{""}
		totalSize  int64
	)
	type pendingVariant struct {
		off       uint32
		idLen     uint16
		variantOf string
		variants  []string
	}
	type pendingLink struct {
		off  uint32
		idLen uint16
		info CompactLinkInfo
	}
	var pVariants []pendingVariant
	var pLinks []pendingLink

	err := m.diskQueryContext(ctx, spec, sortOrder, scope, unrated, trash, true, func(item Item) {
		off := uint32(len(idBuf))
		idBuf = append(idBuf, item.ID...)
		idLen := uint16(len(item.ID))
		var flags uint8
		if item.HasThumbnail {
			flags |= compactFlagHasThumb
		}
		if item.InTrash || trash {
			flags |= compactFlagInTrash
		}
		if item.IsLinked || item.LinkType == LinkTypeLibrary {
			flags |= compactFlagIsLinked
			pLinks = append(pLinks, pendingLink{
				off:   off,
				idLen: idLen,
				info: CompactLinkInfo{
					LinkType:          item.LinkType,
					SourceLibraryID:   item.SourceLibraryID,
					SourceLibraryName: item.SourceLibraryName,
				},
			})
		}
		if !trash && (len(item.Variants) > 0 || item.VariantOf != "") {
			if len(item.Variants) > 0 {
				flags |= compactFlagHasVariants
			}
			if item.VariantOf != "" {
				flags |= compactFlagHasVariantOf
			}
			pVariants = append(pVariants, pendingVariant{
				off:       off,
				idLen:     idLen,
				variantOf: item.VariantOf,
				variants:  item.Variants,
			})
		}
		rVal := uint8(0)
		if item.Rating > 0 {
			if item.Rating > 5 {
				rVal = 5
			} else {
				rVal = uint8(item.Rating)
			}
		}
		entries = append(entries, CompactItem{
			Size:   item.Size,
			IDOff:  off,
			Width:  int32(item.Width),
			Height: int32(item.Height),
			DomRGB: packHexRGBString(item.DominantColor),
			IDLen:  idLen,
			ExtID:  internString(item.Extension, &exts, extLookup),
			MimeID: internString(item.MimeType, &mimes, mimeLookup),
			Flags:  flags,
			Rating: rVal,
		})
		if nameSort {
			names = append(names, item.Name)
		}
		totalSize += item.Size
	})
	m.mu.RLock()
	if err != nil {
		return nil, err
	}
	arena := string(idBuf)
	idBuf = nil
	if nameSort {
		sortCompactEntriesByName(entries, names, arena, normalizeSortOrder(sortOrder) == "name_desc")
		names = nil
	}
	idx := &CompactWorkspaceIndex{
		idArena:   arena,
		entries:   entries,
		exts:      exts,
		mimes:     mimes,
		totalSize: totalSize,
	}
	if len(pVariants) > 0 {
		idx.variants = make(map[string]CompactVariantInfo, len(pVariants))
		for _, pv := range pVariants {
			id := arena[pv.off : pv.off+uint32(pv.idLen)]
			idx.variants[id] = CompactVariantInfo{
				VariantOf: pv.variantOf,
				Variants:  pv.variants,
			}
		}
		if m.db != nil {
			m.filterActiveCompactVariantsLocked(ctx, m.db, idx)
		}
	}
	if len(pLinks) > 0 {
		idx.links = make(map[string]CompactLinkInfo, len(pLinks))
		for _, pl := range pLinks {
			id := arena[pl.off : pl.off+uint32(pl.idLen)]
			idx.links[id] = pl.info
		}
	}
	return idx, nil
}

func (m *LibraryManager) SearchQuickItems(query string, scope []string, trash bool, limit int) ([]Item, error) {
	tokens := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	if len(tokens) == 0 {
		return nil, nil
	}
	if limit <= 0 {
		limit = 24
	}
	m.mu.RLock()
	db := m.db
	active := m.activeLib
	port := m.GetAssetServerPort()
	m.mu.RUnlock()
	if db == nil || active == nil {
		return nil, nil
	}

	where, args := diskItemScope(trash, scope)
	var b strings.Builder
	b.WriteString(where)
	for _, tok := range tokens {
		b.WriteString(" AND (INSTR(LOWER(i.name),?)>0 OR INSTR(LOWER(i.filename),?)>0 OR INSTR(LOWER(i.extension),?)>0 OR INSTR(LOWER(i.id),?)>0)")
		args = append(args, tok, tok, tok, tok)
	}
	prefix := escapeSQLLike(tokens[0]) + "%"
	args = append(args, prefix, prefix, limit)
	sqlStr := `SELECT i.id, i.name, i.filename, i.extension, i.mime_type, i.width, i.height, i.size, i.has_thumbnail, COALESCE(i.dominant_color,''), COALESCE(i.link_type,''), COALESCE(i.source_library_id,''), COALESCE(i.source_item_id,'')
		FROM items i
		WHERE ` + b.String() + `
		ORDER BY CASE WHEN LOWER(i.name) LIKE ? ESCAPE '\' OR LOWER(i.filename) LIKE ? ESCAPE '\' THEN 0 ELSE 1 END, i.imported_at DESC
		LIMIT ?`
	rows, err := db.Query(sqlStr, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Item, 0, min(limit, 24))
	for rows.Next() {
		var it Item
		var hasThumb int
		if scanErr := rows.Scan(&it.ID, &it.Name, &it.Filename, &it.Extension, &it.MimeType, &it.Width, &it.Height, &it.Size, &hasThumb, &it.DominantColor, &it.LinkType, &it.SourceLibraryID, &it.SourceItemID); scanErr != nil {
			return nil, scanErr
		}
		it.HasThumbnail = hasThumb != 0
		it.InTrash = trash
		m.populateItemPaths(&it, active.Path, port)
		out = append(out, it)
	}
	return out, rows.Err()
}
