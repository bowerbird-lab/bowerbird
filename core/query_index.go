package core

import (
	"sort"
	"strings"
)

// memDerivedIndex holds immutable, lazily-built inverted indexes and aggregates
// derived from LibraryManager.itemsDesc for O(1) stats, O(1) unfiltered pagination,
// O(1) single-folder previews, and posting-list accelerated filtered queries.
type memDerivedIndex struct {
	gen      uint64
	itemsLen int
	itemsPtr *Item
	firstID  string
	lastID   string

	totalSize        int64
	statsDesc        WorkspaceStats
	statsAsc         WorkspaceStats
	folderIdx        map[string][]int
	folderTotalSize  map[string]int64
	tagIdx           map[string][]int
	tagTotalSize     map[string]int64
	typeIdx          map[string][]int
	ratingIdx        [6][]int
	untaggedIdx      []int
	uncategorizedIdx []int

	// Flat contiguous pre-parsed RGB palette per item index.
	// Item i's colors are colorData[colorStart[i]:colorStart[i+1]].
	colorData  []rgbColor
	colorStart []uint32
}

func (idx *memDerivedIndex) matchesSnapshot(gen uint64, items []Item) bool {
	if idx == nil || idx.gen != gen || idx.itemsLen != len(items) {
		return false
	}
	if len(items) == 0 {
		return idx.itemsPtr == nil
	}
	return idx.itemsPtr == &items[0] &&
		idx.firstID == items[0].ID &&
		idx.lastID == items[len(items)-1].ID
}

func buildMemDerivedIndex(gen uint64, items []Item) *memDerivedIndex {
	n := len(items)
	idx := &memDerivedIndex{
		gen:             gen,
		itemsLen:        n,
		folderIdx:       make(map[string][]int, 32),
		folderTotalSize: make(map[string]int64, 32),
		tagIdx:          make(map[string][]int, 64),
		tagTotalSize:    make(map[string]int64, 64),
		typeIdx:         make(map[string][]int, 16),
		colorData:       make([]rgbColor, 0, n*2),
		colorStart:      make([]uint32, n+1),
	}
	if n > 0 {
		idx.itemsPtr = &items[0]
		idx.firstID = items[0].ID
		idx.lastID = items[n-1].ID
	}

	var untaggedCount, uncategorizedCount int
	var totalSize int64

	// Track per-item deduplication for tags/folders/colors without allocating per item.
	var seenTags [8]string
	var seenFolders [8]string
	var seenRGB [8]rgbColor

	for i := 0; i < n; i++ {
		it := &items[i]
		totalSize += it.Size

		if len(it.Tags) == 0 {
			untaggedCount++
			idx.untaggedIdx = append(idx.untaggedIdx, i)
		} else {
			stLen := 0
			for _, rawTag := range it.Tags {
				lt := strings.ToLower(rawTag)
				dup := false
				for k := 0; k < stLen; k++ {
					if seenTags[k] == lt {
						dup = true
						break
					}
				}
				if dup {
					continue
				}
				if stLen < len(seenTags) {
					seenTags[stLen] = lt
					stLen++
				}
				idx.tagIdx[lt] = append(idx.tagIdx[lt], i)
				idx.tagTotalSize[lt] += it.Size
			}
		}

		if len(it.Folders) == 0 {
			uncategorizedCount++
			idx.uncategorizedIdx = append(idx.uncategorizedIdx, i)
		} else {
			sfLen := 0
			for _, fid := range it.Folders {
				dup := false
				for k := 0; k < sfLen; k++ {
					if seenFolders[k] == fid {
						dup = true
						break
					}
				}
				if dup {
					continue
				}
				if sfLen < len(seenFolders) {
					seenFolders[sfLen] = fid
					sfLen++
				}
				idx.folderIdx[fid] = append(idx.folderIdx[fid], i)
				idx.folderTotalSize[fid] += it.Size
			}
		}

		cat := fileCategory(it.Extension, it.MimeType)
		idx.typeIdx[cat] = append(idx.typeIdx[cat], i)
		ext := strings.TrimPrefix(strings.ToLower(it.Extension), ".")
		if ext != "" && ext != cat {
			idx.typeIdx[ext] = append(idx.typeIdx[ext], i)
		}

		if it.Rating >= 0 && it.Rating <= 5 {
			idx.ratingIdx[it.Rating] = append(idx.ratingIdx[it.Rating], i)
		}

		// Pre-parse item RGB colors into flat contiguous buffer.
		idx.colorStart[i] = uint32(len(idx.colorData))
		cLen := 0
		addRGB := func(hex string) {
			if hex == "" {
				return
			}
			r, g, b, ok := parseHexRGB(hex)
			if !ok {
				return
			}
			c := rgbColor{r: r, g: g, b: b}
			for k := 0; k < cLen; k++ {
				if seenRGB[k] == c {
					return
				}
			}
			if cLen < len(seenRGB) {
				seenRGB[cLen] = c
				cLen++
			}
			idx.colorData = append(idx.colorData, c)
		}
		addRGB(it.DominantColor)
		for _, p := range it.Palette {
			addRGB(p)
		}
	}
	idx.colorStart[n] = uint32(len(idx.colorData))
	idx.totalSize = totalSize

	idx.statsDesc = WorkspaceStats{
		Total:              n,
		UntaggedCount:      untaggedCount,
		UncategorizedCount: uncategorizedCount,
		TotalSize:          totalSize,
		TopColors:          computeTopColors(items, false),
	}
	idx.statsAsc = WorkspaceStats{
		Total:              n,
		UntaggedCount:      untaggedCount,
		UncategorizedCount: uncategorizedCount,
		TotalSize:          totalSize,
		TopColors:          computeTopColors(items, true),
	}
	return idx
}

func computeTopColors(items []Item, isAsc bool) []string {
	n := len(items)
	if n == 0 {
		return []string{}
	}
	colorCounts := make(map[string]int, 32)
	colorOrder := make([]string, 0, 16)
	limit := min(n, 1000)
	for step := 0; step < limit; step++ {
		i := step
		if isAsc {
			i = n - 1 - step
		}
		dc := items[i].DominantColor
		if dc != "" {
			hex := strings.ToUpper(dc)
			if _, seen := colorCounts[hex]; !seen {
				colorOrder = append(colorOrder, hex)
			}
			colorCounts[hex]++
		}
	}
	sort.SliceStable(colorOrder, func(i, j int) bool {
		return colorCounts[colorOrder[i]] > colorCounts[colorOrder[j]]
	})
	if len(colorOrder) > 8 {
		colorOrder = colorOrder[:8]
	}
	return colorOrder
}

// acquireDerivedRLock acquires cacheMu.RLock and returns a fresh, immutable
// memDerivedIndex for the current itemsDesc snapshot. Caller must call m.cacheMu.RUnlock().
func (m *LibraryManager) acquireDerivedRLock() (*memDerivedIndex, bool) {
	m.cacheMu.RLock()
	if !m.cacheLoaded {
		return nil, false
	}
	if m.derived.matchesSnapshot(m.cacheGen, m.itemsDesc) {
		return m.derived, true
	}
	m.cacheMu.RUnlock()

	m.cacheMu.Lock()
	if !m.cacheLoaded {
		m.cacheMu.Unlock()
		m.cacheMu.RLock()
		return nil, false
	}
	if !m.derived.matchesSnapshot(m.cacheGen, m.itemsDesc) {
		m.derived = buildMemDerivedIndex(m.cacheGen, m.itemsDesc)
	}
	m.cacheMu.Unlock()

	m.cacheMu.RLock()
	if !m.cacheLoaded {
		return nil, false
	}
	if !m.derived.matchesSnapshot(m.cacheGen, m.itemsDesc) {
		// Rare concurrent mutation between Unlock and RLock: build a local snapshot.
		return buildMemDerivedIndex(m.cacheGen, m.itemsDesc), true
	}
	return m.derived, true
}

// compiledQuery holds pre-parsed query predicates to avoid repeated parsing per item.
type compiledQuery struct {
	spec       QuerySpec
	colors     []rgbColor
	colorValid bool
}

func compileQuery(spec QuerySpec) compiledQuery {
	cq := compiledQuery{spec: spec, colorValid: true}
	if len(spec.Colors) > 0 {
		cq.colors = make([]rgbColor, 0, len(spec.Colors))
		for _, hex := range spec.Colors {
			r, g, b, ok := parseHexRGB(hex)
			if !ok {
				cq.colorValid = false
				return cq
			}
			cq.colors = append(cq.colors, rgbColor{r: r, g: g, b: b})
		}
	}
	return cq
}

func (idx *memDerivedIndex) itemMatchesCompiledColor(itemPos int, targets []rgbColor) bool {
	start := idx.colorStart[itemPos]
	end := idx.colorStart[itemPos+1]
	if start == end {
		return false
	}
	itemRGBs := idx.colorData[start:end]
	for _, t := range targets {
		matched := false
		for _, c := range itemRGBs {
			if perceptualColorDistanceSq(c.r, c.g, c.b, t.r, t.g, t.b) <= colorMatchToleranceSq {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func (cq *compiledQuery) matchesIndexed(item *Item, idx *memDerivedIndex, itemPos int) bool {
	if !cq.colorValid {
		return false
	}
	s := &cq.spec
	for _, tag := range s.Tags {
		if !containsFold(item.Tags, tag) {
			return false
		}
	}
	for _, folder := range s.Folders {
		if strings.EqualFold(folder, "none") {
			if len(item.Folders) > 0 {
				return false
			}
			continue
		}
		if !containsExact(item.Folders, folder) {
			return false
		}
	}
	if len(cq.colors) > 0 && !idx.itemMatchesCompiledColor(itemPos, cq.colors) {
		return false
	}
	for _, want := range s.Types {
		if !itemMatchesType(item, want) {
			return false
		}
	}
	for _, orientation := range s.Orientations {
		if itemOrientation(*item) != orientation {
			return false
		}
	}
	for _, size := range s.Sizes {
		if !itemMatchesSize(item.Size, size) {
			return false
		}
	}
	for _, rating := range s.Ratings {
		if item.Rating != rating {
			return false
		}
	}
	for _, field := range s.Has {
		if !itemHasField(item, field) {
			return false
		}
	}
	for _, field := range s.No {
		if itemHasField(item, field) {
			return false
		}
	}
	if s.Untagged && len(item.Tags) > 0 {
		return false
	}
	if s.Uncategorized && len(item.Folders) > 0 {
		return false
	}
	return true
}

// selectCandidateList picks the smallest inverted posting list that is a
// guaranteed superset of all items matching (spec, folderScope, onlyUnrated).
// Returns (list, hasList, exactMatch) where exactMatch is true if EVERY item
// in list is guaranteed to match all predicates (skipping per-item checks).
func selectCandidateList(idx *memDerivedIndex, spec QuerySpec, text string, folderScope []string, onlyUnrated bool) (list []int, hasList bool, exact bool, exactTotalSize int64) {
	pick := func(cand []int) {
		if !hasList || len(cand) < len(list) {
			list = cand
			hasList = true
		}
	}

	// Count active predicate groups to know if a single posting list is an exact match.
	extraPredicates := 0
	if text != "" {
		extraPredicates++
	}
	extraPredicates += len(spec.Colors) + len(spec.Orientations) + len(spec.Sizes) + len(spec.Has) + len(spec.No)

	// Single-predicate exact fast paths:
	if extraPredicates == 0 && !onlyUnrated && len(folderScope) == 0 &&
		len(spec.Folders) == 0 && len(spec.Types) == 0 && len(spec.Ratings) == 0 &&
		!spec.Untagged && !spec.Uncategorized && len(spec.Tags) == 1 {
		lt := strings.ToLower(spec.Tags[0])
		return idx.tagIdx[lt], true, true, idx.tagTotalSize[lt]
	}
	if extraPredicates == 0 && !onlyUnrated && len(folderScope) == 1 && folderScope[0] != "" &&
		simpleWorkspaceQuery(spec) {
		fid := folderScope[0]
		return idx.folderIdx[fid], true, true, idx.folderTotalSize[fid]
	}
	if extraPredicates == 0 && !onlyUnrated && len(folderScope) == 0 &&
		len(spec.Tags) == 0 && len(spec.Types) == 0 && len(spec.Ratings) == 0 &&
		!spec.Untagged && !spec.Uncategorized && len(spec.Folders) == 1 && !strings.EqualFold(spec.Folders[0], "none") {
		fid := spec.Folders[0]
		return idx.folderIdx[fid], true, true, idx.folderTotalSize[fid]
	}

	for _, tag := range spec.Tags {
		pick(idx.tagIdx[strings.ToLower(tag)])
	}
	for _, folder := range spec.Folders {
		if strings.EqualFold(folder, "none") {
			pick(idx.uncategorizedIdx)
		} else {
			pick(idx.folderIdx[folder])
		}
	}
	if len(folderScope) == 1 && folderScope[0] != "" {
		pick(idx.folderIdx[folderScope[0]])
	}
	for _, want := range spec.Types {
		pick(idx.typeIdx[want])
	}
	for _, r := range spec.Ratings {
		if r >= 0 && r <= 5 {
			pick(idx.ratingIdx[r])
		} else {
			return nil, true, false, 0
		}
	}
	if onlyUnrated {
		pick(idx.ratingIdx[0])
	}
	if spec.Untagged {
		pick(idx.untaggedIdx)
	}
	if spec.Uncategorized {
		pick(idx.uncategorizedIdx)
	}
	return list, hasList, false, 0
}
