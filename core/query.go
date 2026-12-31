package core

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

var ErrInvalidQuery = errors.New("invalid query")

type QuerySpec struct {
	Text          string
	Types         []string
	Tags          []string
	Folders       []string
	Colors        []string
	Orientations  []string
	Sizes         []string
	Ratings       []int
	Has           []string
	No            []string
	Untagged      bool
	Uncategorized bool
}

type queryToken struct {
	value  string
	quoted bool
}

func ParseQuery(raw string) (QuerySpec, error) {
	tokens, err := splitQueryTokens(raw)
	if err != nil {
		return QuerySpec{}, err
	}

	var spec QuerySpec
	var textParts []string

	for _, tok := range tokens {
		if tok.quoted {
			textParts = append(textParts, tok.value)
			continue
		}
		key, value, ok := strings.Cut(tok.value, ":")
		if !ok {
			textParts = append(textParts, tok.value)
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)

		recognized := true
		switch key {
		case "type":
			if value == "" {
				return QuerySpec{}, invalidQuery("type requires a value")
			}
			spec.Types = append(spec.Types, strings.TrimPrefix(strings.ToLower(value), "."))
		case "tag":
			if value == "" {
				return QuerySpec{}, invalidQuery("tag requires a value")
			}
			spec.Tags = append(spec.Tags, value)
		case "folder":
			if value == "" {
				return QuerySpec{}, invalidQuery("folder requires a value")
			}
			spec.Folders = append(spec.Folders, value)
		case "color":
			if _, _, _, valid := parseHexRGB(value); !valid {
				return QuerySpec{}, invalidQuery("color must be a #RRGGBB value")
			}
			spec.Colors = append(spec.Colors, value)
		case "orientation":
			switch strings.ToLower(value) {
			case "landscape", "portrait", "square":
				spec.Orientations = append(spec.Orientations, strings.ToLower(value))
			default:
				return QuerySpec{}, invalidQuery("orientation must be landscape, portrait or square")
			}
		case "size":
			switch strings.ToLower(value) {
			case "small", "medium", "large":
				spec.Sizes = append(spec.Sizes, strings.ToLower(value))
			default:
				return QuerySpec{}, invalidQuery("size must be small, medium or large")
			}
		case "rating":
			rating, convErr := strconv.Atoi(value)
			if convErr != nil || rating < 1 || rating > 5 {
				return QuerySpec{}, invalidQuery("rating must be an integer from 1 to 5")
			}
			spec.Ratings = append(spec.Ratings, rating)
		case "no":
			switch strings.ToLower(value) {
			case "url", "note", "prompt", "tag", "folder":
				spec.No = append(spec.No, strings.ToLower(value))
			default:
				return QuerySpec{}, invalidQuery("no must be url, note, prompt, tag or folder")
			}
		case "has":
			switch strings.ToLower(value) {
			case "url", "note", "prompt", "tag", "folder":
				spec.Has = append(spec.Has, strings.ToLower(value))
			default:
				return QuerySpec{}, invalidQuery("has must be url, note, prompt, tag or folder")
			}
		case "is":
			switch strings.ToLower(value) {
			case "untagged":
				spec.Untagged = true
			case "uncategorized":
				spec.Uncategorized = true
			default:
				return QuerySpec{}, invalidQuery("is must be untagged or uncategorized")
			}
		default:
			recognized = false
		}
		if !recognized {
			textParts = append(textParts, tok.value)
		}
	}

	spec.Text = strings.Join(textParts, " ")
	return spec, nil
}

func invalidQuery(message string) error {
	return fmt.Errorf("%w: %s", ErrInvalidQuery, message)
}

func splitQueryTokens(raw string) ([]queryToken, error) {
	var tokens []queryToken
	var current strings.Builder
	inQuote := false
	escaped := false
	hasContent := false
	startsQuoted := false
	closedAtEnd := false

	flush := func() {
		if !hasContent {
			return
		}
		tokens = append(tokens, queryToken{
			value:  current.String(),
			quoted: startsQuoted && closedAtEnd,
		})
		current.Reset()
		hasContent = false
		startsQuoted = false
		closedAtEnd = false
	}

	for _, r := range raw {
		if escaped {
			current.WriteRune(r)
			hasContent = true
			closedAtEnd = false
			escaped = false
			continue
		}
		if inQuote && r == '\\' {
			escaped = true
			continue
		}
		if r == '"' {
			if inQuote {
				inQuote = false
				closedAtEnd = true
			} else {
				inQuote = true
				closedAtEnd = false
				if !hasContent {
					startsQuoted = true
				}
			}
			hasContent = true
			continue
		}
		if !inQuote && unicode.IsSpace(r) {
			flush()
			continue
		}
		if !inQuote && closedAtEnd {
			closedAtEnd = false
		}
		current.WriteRune(r)
		hasContent = true
	}
	if inQuote {
		return nil, invalidQuery("unterminated quoted value")
	}
	flush()
	return tokens, nil
}

type QueryPage struct {
	Items     []Item `json:"items"`
	Total     int    `json:"total"`
	TotalSize int64  `json:"totalSize"`
	Offset    int    `json:"offset"`
	Limit     int    `json:"limit"`
}

type WorkspaceStats struct {
	Total              int      `json:"total"`
	UntaggedCount      int      `json:"untaggedCount"`
	UncategorizedCount int      `json:"uncategorizedCount"`
	TotalSize          int64    `json:"totalSize"`
	TopColors          []string `json:"topColors"`
}

type FolderPreview struct {
	Total     int    `json:"total"`
	TotalSize int64  `json:"totalSize"`
	Items     []Item `json:"items"`
}

func (m *LibraryManager) QueryItems(spec QuerySpec, sortOrder string, offset int, limit int) ([]Item, int, error) {
	page, err := m.QueryPage(spec, sortOrder, offset, limit, nil, false)
	if err != nil {
		return nil, 0, err
	}
	return page.Items, page.Total, nil
}

func (m *LibraryManager) QueryPage(spec QuerySpec, sortOrder string, offset int, limit int, folderScope []string, onlyUnrated bool) (QueryPage, error) {
	return m.queryPage(spec, sortOrder, offset, limit, folderScope, onlyUnrated, true)
}

func (m *LibraryManager) queryPage(spec QuerySpec, sortOrder string, offset int, limit int, folderScope []string, onlyUnrated bool, needTotalSize bool) (QueryPage, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	if offset < 0 {
		offset = 0
	}
	page := QueryPage{Items: []Item{}, Offset: offset, Limit: limit}

	m.mu.RLock()
	db := m.db
	active := m.activeLib
	m.mu.RUnlock()
	if db == nil || active == nil {
		return page, nil
	}
	idx, ok := m.acquireDerivedRLock()
	if !ok {
		m.cacheMu.RUnlock()
		return m.diskQueryPageWithOptions(spec, sortOrder, offset, limit, folderScope, onlyUnrated, needTotalSize)
	}
	defer m.cacheMu.RUnlock()

	text := strings.ToLower(strings.TrimSpace(spec.Text))
	order := normalizeSortOrder(sortOrder)
	isAsc := order == "asc"
	nameSort := isNameSortOrder(order)
	n := len(m.itemsDesc)

	isActive := func(id string) bool {
		ref, exists := m.itemsByID[id]
		return exists && !ref.InTrash
	}
	filterPage := func() {
		for i := range page.Items {
			filterItemActiveVariants(&page.Items[i], isActive)
		}
	}

	if !nameSort && !onlyUnrated && len(folderScope) == 0 && simpleWorkspaceQuery(spec) {
		page.Total = n
		page.TotalSize = idx.totalSize
		if offset < n {
			count := min(limit, n-offset)
			page.Items = make([]Item, count)
			if !isAsc {
				copy(page.Items, m.itemsDesc[offset:offset+count])
			} else {
				for i := 0; i < count; i++ {
					page.Items[i] = m.itemsDesc[n-1-offset-i]
				}
			}
			filterPage()
		}
		return page, nil
	}

	candList, hasCand, exactCand, exactTotalSize := selectCandidateList(idx, spec, text, folderScope, onlyUnrated)

	if !nameSort && exactCand {
		mLen := len(candList)
		page.Total = mLen
		page.TotalSize = exactTotalSize
		if offset < mLen {
			count := min(limit, mLen-offset)
			page.Items = make([]Item, count)
			if !isAsc {
				for i := 0; i < count; i++ {
					page.Items[i] = m.itemsDesc[candList[offset+i]]
				}
			} else {
				for i := 0; i < count; i++ {
					page.Items[i] = m.itemsDesc[candList[mLen-1-offset-i]]
				}
			}
			filterPage()
		}
		return page, nil
	}

	var scope map[string]struct{}
	if len(folderScope) > 0 {
		scope = make(map[string]struct{}, len(folderScope))
		for _, id := range folderScope {
			if id != "" {
				scope[id] = struct{}{}
			}
		}
	}

	cq := compileQuery(spec)
	if !cq.colorValid {
		return page, nil
	}

	if nameSort {
		var matchedItems []Item
		if hasCand {
			matchedItems = make([]Item, 0, len(candList))
			for _, itemPos := range candList {
				it := &m.itemsDesc[itemPos]
				if !exactCand {
					if text != "" && !strings.Contains(m.searchIndex[it.ID], text) {
						continue
					}
					if !cq.matchesIndexed(it, idx, itemPos) {
						continue
					}
					if onlyUnrated && it.Rating != 0 {
						continue
					}
					if scope != nil && !itemInFolderScope(it, scope) {
						continue
					}
				}
				page.Total++
				page.TotalSize += it.Size
				matchedItems = append(matchedItems, *it)
			}
		} else {
			for step := 0; step < n; step++ {
				it := &m.itemsDesc[step]
				if text != "" && !strings.Contains(m.searchIndex[it.ID], text) {
					continue
				}
				if !cq.matchesIndexed(it, idx, step) {
					continue
				}
				if onlyUnrated && it.Rating != 0 {
					continue
				}
				if scope != nil && !itemInFolderScope(it, scope) {
					continue
				}
				page.Total++
				page.TotalSize += it.Size
				matchedItems = append(matchedItems, *it)
			}
		}
		sortItemsByName(matchedItems, order == "name_desc")
		if offset < len(matchedItems) {
			end := min(offset+limit, len(matchedItems))
			page.Items = make([]Item, end-offset)
			copy(page.Items, matchedItems[offset:end])
			filterPage()
		}
		return page, nil
	}

	matched := 0
	if hasCand {
		mLen := len(candList)
		page.Items = make([]Item, 0, min(limit, mLen))
		for step := 0; step < mLen; step++ {
			posIdx := step
			if isAsc {
				posIdx = mLen - 1 - step
			}
			itemPos := candList[posIdx]
			it := &m.itemsDesc[itemPos]
			if text != "" && !strings.Contains(m.searchIndex[it.ID], text) {
				continue
			}
			if !cq.matchesIndexed(it, idx, itemPos) {
				continue
			}
			if onlyUnrated && it.Rating != 0 {
				continue
			}
			if scope != nil && !itemInFolderScope(it, scope) {
				continue
			}
			page.Total++
			page.TotalSize += it.Size
			if matched >= offset && len(page.Items) < limit {
				page.Items = append(page.Items, *it)
			}
			matched++
		}
		filterPage()
		return page, nil
	}

	page.Items = make([]Item, 0, min(limit, n))
	for step := 0; step < n; step++ {
		itemPos := step
		if isAsc {
			itemPos = n - 1 - step
		}
		it := &m.itemsDesc[itemPos]
		if text != "" && !strings.Contains(m.searchIndex[it.ID], text) {
			continue
		}
		if !cq.matchesIndexed(it, idx, itemPos) {
			continue
		}
		if onlyUnrated && it.Rating != 0 {
			continue
		}
		if scope != nil && !itemInFolderScope(it, scope) {
			continue
		}
		page.Total++
		page.TotalSize += it.Size
		if matched >= offset && len(page.Items) < limit {
			page.Items = append(page.Items, *it)
		}
		matched++
	}
	filterPage()
	return page, nil
}

func itemInFolderScope(item *Item, scope map[string]struct{}) bool {
	for _, id := range item.Folders {
		if _, ok := scope[id]; ok {
			return true
		}
	}
	return false
}

func (m *LibraryManager) WorkspaceStats(sortOrder string) (WorkspaceStats, error) {
	stats := WorkspaceStats{TopColors: []string{}}
	m.mu.RLock()
	db := m.db
	active := m.activeLib
	m.mu.RUnlock()
	if db == nil || active == nil {
		return stats, nil
	}
	idx, ok := m.acquireDerivedRLock()
	if !ok {
		m.cacheMu.RUnlock()
		return m.diskWorkspaceStats(sortOrder)
	}
	defer m.cacheMu.RUnlock()

	cached := idx.statsDesc
	if strings.ToLower(sortOrder) == "asc" {
		cached = idx.statsAsc
	}
	if len(cached.TopColors) > 0 {
		colors := make([]string, len(cached.TopColors))
		copy(colors, cached.TopColors)
		cached.TopColors = colors
	} else {
		cached.TopColors = []string{}
	}
	return cached, nil
}

func (m *LibraryManager) FolderPreviews(folderGroups [][]string, sortOrder string) ([]FolderPreview, error) {
	previews := make([]FolderPreview, len(folderGroups))
	for i := range folderGroups {
		previews[i] = FolderPreview{Items: []Item{}}
	}

	m.mu.RLock()
	db := m.db
	active := m.activeLib
	m.mu.RUnlock()
	if db == nil || active == nil {
		return previews, nil
	}

	idx, ok := m.acquireDerivedRLock()
	if !ok {
		m.cacheMu.RUnlock()
		return m.diskFolderPreviews(folderGroups, sortOrder)
	}
	defer m.cacheMu.RUnlock()

	order := normalizeSortOrder(sortOrder)
	isAsc := order == "asc"
	nameSort := isNameSortOrder(order)

	if !nameSort {
		for gi, group := range folderGroups {
			if len(group) == 0 {
				continue
			}
			if len(group) == 1 {
				fid := group[0]
				if fid == "" {
					continue
				}
				list := idx.folderIdx[fid]
				previews[gi].Total = len(list)
				previews[gi].TotalSize = idx.folderTotalSize[fid]
				take := min(4, len(list))
				if take > 0 {
					previews[gi].Items = make([]Item, take)
					if !isAsc {
						for k := 0; k < take; k++ {
							previews[gi].Items[k] = m.itemsDesc[list[k]]
						}
					} else {
						for k := 0; k < take; k++ {
							previews[gi].Items[k] = m.itemsDesc[list[len(list)-1-k]]
						}
					}
				}
				continue
			}

			seenPos := make(map[int]struct{})
			seenCover := make(map[int]struct{}, 4)
			for _, fid := range group {
				if fid == "" {
					continue
				}
				list := idx.folderIdx[fid]
				for _, pos := range list {
					if _, dup := seenPos[pos]; !dup {
						seenPos[pos] = struct{}{}
						previews[gi].Total++
						previews[gi].TotalSize += m.itemsDesc[pos].Size
					}
				}
				if len(previews[gi].Items) < 4 {
					for step := 0; step < len(list) && len(previews[gi].Items) < 4; step++ {
						pos := list[step]
						if isAsc {
							pos = list[len(list)-1-step]
						}
						if _, dup := seenCover[pos]; dup {
							continue
						}
						seenCover[pos] = struct{}{}
						previews[gi].Items = append(previews[gi].Items, m.itemsDesc[pos])
					}
				}
			}
		}
		return previews, nil
	}

	folderFirst := make(map[string][]Item, len(folderGroups)*2)
	for gi, group := range folderGroups {
		if len(group) == 0 {
			continue
		}
		seenPos := make(map[int]struct{})
		for _, fid := range group {
			if fid == "" {
				continue
			}
			list := idx.folderIdx[fid]
			for _, pos := range list {
				if _, dup := seenPos[pos]; !dup {
					seenPos[pos] = struct{}{}
					previews[gi].Total++
					previews[gi].TotalSize += m.itemsDesc[pos].Size
				}
			}
			if _, built := folderFirst[fid]; !built && len(list) > 0 {
				cands := make([]Item, len(list))
				for k, pos := range list {
					cands[k] = m.itemsDesc[pos]
				}
				sortItemsByName(cands, order == "name_desc")
				if len(cands) > 4 {
					cands = cands[:4]
				}
				folderFirst[fid] = cands
			}
		}
		seenID := make(map[string]struct{}, 4)
		for _, fid := range group {
			for _, it := range folderFirst[fid] {
				if len(previews[gi].Items) >= 4 {
					break
				}
				if _, dup := seenID[it.ID]; dup {
					continue
				}
				seenID[it.ID] = struct{}{}
				previews[gi].Items = append(previews[gi].Items, it)
			}
			if len(previews[gi].Items) >= 4 {
				break
			}
		}
	}
	return previews, nil
}

func (s *QuerySpec) matches(item *Item) bool {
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
	for _, color := range s.Colors {
		if !itemMatchesColor(*item, color) {
			return false
		}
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

func containsFold(values []string, want string) bool {
	for _, value := range values {
		if strings.EqualFold(value, want) {
			return true
		}
	}
	return false
}

func containsExact(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func itemMatchesType(item *Item, want string) bool {
	if fileCategory(item.Extension, item.MimeType) == want {
		return true
	}
	ext := strings.TrimPrefix(strings.ToLower(item.Extension), ".")
	return ext == strings.TrimPrefix(strings.ToLower(want), ".")
}

func itemMatchesSize(size int64, filter string) bool {
	const oneMB = int64(1024 * 1024)
	const tenMB = 10 * oneMB
	switch filter {
	case "small":
		return size < oneMB
	case "medium":
		return size >= oneMB && size <= tenMB
	case "large":
		return size > tenMB
	default:
		return true
	}
}

func itemHasField(item *Item, field string) bool {
	switch field {
	case "url":
		return strings.TrimSpace(item.URL) != ""
	case "note":
		return strings.TrimSpace(item.Note) != ""
	case "prompt":
		return strings.TrimSpace(item.Prompt) != ""
	case "tag":
		return len(item.Tags) > 0
	case "folder":
		return len(item.Folders) > 0
	default:
		return true
	}
}

func itemOrientation(item Item) string {
	if item.Meta != nil && item.Meta.Orientation != "" {
		return item.Meta.Orientation
	}
	if item.Width <= 0 || item.Height <= 0 {
		return ""
	}
	ratio := float64(item.Width) / float64(item.Height)
	if ratio >= 0.95 && ratio <= 1.05 {
		return "square"
	}
	if item.Width > item.Height {
		return "landscape"
	}
	return "portrait"
}

func fileCategory(ext, mimeType string) string {
	e := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(ext), "."))
	m := strings.ToLower(strings.TrimSpace(mimeType))
	if e == "ts" {
		if strings.HasPrefix(m, "video/") {
			return "video"
		}
		return "document"
	}
	switch e {
	case "png", "jpg", "jpeg", "webp", "gif", "bmp", "svg", "tiff", "tif", "avif", "ico":
		return "image"
	case "mp4", "mov", "qt", "mkv", "avi", "webm", "m4v", "flv", "f4v", "mts", "m2ts",
		"m3u8", "mpd", "ogv", "ogm", "3gp", "3g2", "wmv", "asf", "mpg", "mpeg", "m2v",
		"vob", "rmvb", "rm":
		return "video"
	case "mp3", "wav", "flac", "aac", "ogg", "m4a", "opus":
		return "audio"
	case "pdf", "txt", "md", "doc", "docx", "xls", "xlsx", "ppt", "pptx", "json", "js", "go", "py":
		return "document"
	case "zip", "tar", "gz", "rar", "7z":
		return "archive"
	}
	if strings.HasPrefix(m, "video/") {
		return "video"
	}
	if strings.HasPrefix(m, "image/") {
		return "image"
	}
	if strings.HasPrefix(m, "audio/") {
		return "audio"
	}
	return "other"
}
