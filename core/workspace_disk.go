package core

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
)

const storedItemColumns = `i.id, COALESCE(i.hex,''), i.name, i.extension, i.filename, i.size,
	i.mime_type, i.width, i.height, i.has_thumbnail, COALESCE(i.tags,''), i.created_at,
	i.imported_at, COALESCE(i.updated_at,0), COALESCE(i.note,''), COALESCE(i.url,''),
	COALESCE(i.rating,0), COALESCE(i.prompt,''), COALESCE(i.in_trash,0),
	COALESCE(i.trashed_at,0), COALESCE(i.dominant_color,''), COALESCE(i.palette,''),
	COALESCE(i.meta_json,''), CASE WHEN i.in_trash=1 THEN COALESCE(NULLIF(i.trashed_folders,''),'[]')
	ELSE (SELECT json_group_array(folder_id) FROM item_folders WHERE item_id=i.id) END,
	COALESCE(i.variants_json,''), COALESCE(i.variant_of,''),
	COALESCE(i.link_type,''), COALESCE(i.source_library_id,''), COALESCE(i.source_item_id,''),
	COALESCE(i.source_library_name,''), COALESCE(i.link_sync_mode,'')`

func scanStoredItem(row interface{ Scan(...any) error }) (Item, error) {
	item := Item{Tags: []string{}, Palette: []string{}, Folders: []string{}}
	var tags, palette, metadata, folders, variantsJSON string
	var thumbnail, trash int
	err := row.Scan(
		&item.ID, &item.Hex, &item.Name, &item.Extension, &item.Filename, &item.Size,
		&item.MimeType, &item.Width, &item.Height, &thumbnail, &tags, &item.CreatedAt,
		&item.ImportedAt, &item.UpdatedAt, &item.Note, &item.URL, &item.Rating,
		&item.Prompt, &trash, &item.TrashedAt, &item.DominantColor, &palette, &metadata, &folders,
		&variantsJSON, &item.VariantOf,
		&item.LinkType, &item.SourceLibraryID, &item.SourceItemID,
		&item.SourceLibraryName, &item.LinkSyncMode,
	)
	if err != nil {
		return item, err
	}
	item.IsLinked = item.LinkType == LinkTypeLibrary
	item.HasThumbnail = thumbnail != 0
	item.InTrash = trash != 0
	if item.UpdatedAt <= 0 {
		item.UpdatedAt = item.ImportedAt
	}
	if tags != "" {
		item.Tags = strings.Split(tags, ",")
	}
	if palette != "" {
		item.Palette = strings.Split(palette, ",")
	}
	if metadata != "" {
		_ = json.Unmarshal([]byte(metadata), &item.Meta)
	}
	if folders != "" && folders != "[]" {
		_ = json.Unmarshal([]byte(folders), &item.Folders)
	}
	if variantsJSON != "" {
		_ = json.Unmarshal([]byte(variantsJSON), &item.Variants)
	}
	return item, nil
}

func diskItemScope(trash bool, folders []string) (string, []any) {
	where := "COALESCE(i.in_trash,0)=0"
	if trash {
		where = "i.in_trash=1"
	}
	var args []any
	if len(folders) > 0 {
		placeholders := make([]string, len(folders))
		for index, folder := range folders {
			placeholders[index] = "?"
			args = append(args, folder)
		}
		where += " AND i.id IN (SELECT f.item_id FROM item_folders f WHERE f.folder_id IN (" + strings.Join(placeholders, ",") + "))"
	}
	return where, args
}

func isASCIIString(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func escapeSQLLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

func appendSpecSQLFilters(spec QuerySpec, where string, args []any, trash bool) (string, []any) {
	var b strings.Builder
	b.WriteString(where)

	for _, r := range spec.Ratings {
		b.WriteString(" AND COALESCE(i.rating,0)=?")
		args = append(args, r)
	}
	for _, sz := range spec.Sizes {
		const oneMB = int64(1024 * 1024)
		const tenMB = 10 * oneMB
		switch sz {
		case "small":
			b.WriteString(" AND i.size < ?")
			args = append(args, oneMB)
		case "medium":
			b.WriteString(" AND i.size >= ? AND i.size <= ?")
			args = append(args, oneMB, tenMB)
		case "large":
			b.WriteString(" AND i.size > ?")
			args = append(args, tenMB)
		}
	}
	if spec.Untagged {
		b.WriteString(" AND COALESCE(i.tags,'')=''")
	}
	if spec.Uncategorized && !trash {
		b.WriteString(" AND NOT EXISTS (SELECT 1 FROM item_folders f WHERE f.item_id=i.id)")
	}
	if !trash {
		for _, folder := range spec.Folders {
			if strings.EqualFold(folder, "none") {
				b.WriteString(" AND NOT EXISTS (SELECT 1 FROM item_folders f WHERE f.item_id=i.id)")
			} else {
				b.WriteString(" AND i.id IN (SELECT f.item_id FROM item_folders f WHERE f.folder_id=?)")
				args = append(args, folder)
			}
		}
	}
	for _, field := range spec.Has {
		switch field {
		case "url":
			b.WriteString(" AND TRIM(COALESCE(i.url,''))<>''")
		case "note":
			b.WriteString(" AND TRIM(COALESCE(i.note,''))<>''")
		case "prompt":
			b.WriteString(" AND TRIM(COALESCE(i.prompt,''))<>''")
		case "tag":
			b.WriteString(" AND COALESCE(i.tags,'')<>''")
		case "folder":
			if !trash {
				b.WriteString(" AND EXISTS (SELECT 1 FROM item_folders f WHERE f.item_id=i.id)")
			}
		}
	}
	for _, field := range spec.No {
		switch field {
		case "url":
			b.WriteString(" AND TRIM(COALESCE(i.url,''))=''")
		case "note":
			b.WriteString(" AND TRIM(COALESCE(i.note,''))=''")
		case "prompt":
			b.WriteString(" AND TRIM(COALESCE(i.prompt,''))=''")
		case "tag":
			b.WriteString(" AND COALESCE(i.tags,'')=''")
		case "folder":
			if !trash {
				b.WriteString(" AND NOT EXISTS (SELECT 1 FROM item_folders f WHERE f.item_id=i.id)")
			}
		}
	}
	for _, tag := range spec.Tags {
		if isASCIIString(tag) {
			b.WriteString(` AND LOWER(',' || COALESCE(i.tags,'') || ',') LIKE ? ESCAPE '\'`)
			args = append(args, "%,"+escapeSQLLike(strings.ToLower(tag))+",%")
		} else {
			b.WriteString(" AND COALESCE(i.tags,'')<>''")
		}
	}
	if len(spec.Colors) > 0 {
		b.WriteString(" AND (COALESCE(i.dominant_color,'')<>'' OR COALESCE(i.palette,'')<>'')")
	}
	text := strings.ToLower(strings.TrimSpace(spec.Text))
	if text != "" && isASCIIString(text) {
		b.WriteString(" AND (INSTR(LOWER(i.name),?)>0 OR INSTR(LOWER(COALESCE(i.tags,'')),?)>0 OR INSTR(LOWER(i.extension),?)>0 OR INSTR(LOWER(COALESCE(i.hex,'')),?)>0 OR INSTR(LOWER(COALESCE(i.note,'')),?)>0 OR INSTR(LOWER(COALESCE(i.prompt,'')),?)>0)")
		args = append(args, text, text, text, text, text, text)
	}
	return b.String(), args
}

func normalizeSortOrder(sortOrder string) string {
	switch strings.ToLower(strings.TrimSpace(sortOrder)) {
	case "asc":
		return "asc"
	case "name_asc":
		return "name_asc"
	case "name_desc":
		return "name_desc"
	default:
		return "desc"
	}
}

func isNameSortOrder(sortOrder string) bool {
	s := normalizeSortOrder(sortOrder)
	return s == "name_asc" || s == "name_desc"
}

func sortItemsByName(items []Item, desc bool) {
	n := len(items)
	if n <= 1 {
		return
	}
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		na, nb := items[a].Name, items[b].Name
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
		ia, ib := items[a].ID, items[b].ID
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
	sorted := make([]Item, n)
	for i, src := range order {
		sorted[i] = items[src]
	}
	copy(items, sorted)
}

func diskItemOrder(sortOrder string, trash bool) string {
	switch normalizeSortOrder(sortOrder) {
	case "asc":
		if trash {
			return "i.trashed_at ASC, i.imported_at ASC, i.id ASC"
		}
		return "i.imported_at ASC, i.id ASC"
	case "name_asc":
		return "LOWER(i.name) ASC, i.name ASC, i.id ASC"
	case "name_desc":
		return "LOWER(i.name) DESC, i.name DESC, i.id DESC"
	default:
		if trash {
			return "i.trashed_at DESC, i.imported_at DESC, i.id DESC"
		}
		return "i.imported_at DESC, i.id DESC"
	}
}

func simpleWorkspaceQuery(spec QuerySpec) bool {
	return strings.TrimSpace(spec.Text) == "" &&
		len(spec.Types)+len(spec.Tags)+len(spec.Folders)+len(spec.Colors)+len(spec.Orientations)+len(spec.Sizes)+len(spec.Ratings)+len(spec.Has)+len(spec.No) == 0 &&
		!spec.Untagged && !spec.Uncategorized
}

func (m *LibraryManager) diskQuery(spec QuerySpec, sortOrder string, scope []string, unrated, trash, compact bool, visit func(Item)) error {
	return m.diskQueryContext(context.Background(), spec, sortOrder, scope, unrated, trash, compact, visit)
}

func (m *LibraryManager) diskQueryContext(ctx context.Context, spec QuerySpec, sortOrder string, scope []string, unrated, trash, compact bool, visit func(Item)) error {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.db == nil || m.activeLib == nil {
		return nil
	}
	where, args := diskItemScope(trash, scope)
	if unrated {
		where += " AND COALESCE(i.rating,0)=0"
	}
	text := strings.ToLower(strings.TrimSpace(spec.Text))
	simple := simpleWorkspaceQuery(spec)
	if !simple {
		where, args = appendSpecSQLFilters(spec, where, args, trash)
	}

	cq := compileQuery(spec)
	if !cq.colorValid {
		return nil
	}

	needTrashFolders := trash && (len(spec.Folders) > 0 || spec.Uncategorized || slices.Contains(spec.Has, "folder") || slices.Contains(spec.No, "folder"))

	if compact && !needTrashFolders {
		if simple {
			columns := "i.id, i.name, i.extension, i.size, i.mime_type, i.width, i.height, i.has_thumbnail, COALESCE(i.dominant_color,''), COALESCE(i.rating,0), COALESCE(i.variants_json,''), COALESCE(i.variant_of,''), COALESCE(i.link_type,''), COALESCE(i.source_library_id,''), COALESCE(i.source_library_name,'')"
			rows, err := m.db.QueryContext(ctx, "SELECT "+columns+" FROM items i WHERE "+where+" ORDER BY "+diskItemOrder(sortOrder, trash), args...)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var item Item
				var thumbnail int
				var variantsJSON string
				if err := rows.Scan(&item.ID, &item.Name, &item.Extension, &item.Size, &item.MimeType, &item.Width, &item.Height, &thumbnail, &item.DominantColor, &item.Rating, &variantsJSON, &item.VariantOf, &item.LinkType, &item.SourceLibraryID, &item.SourceLibraryName); err != nil {
					return err
				}
				item.IsLinked = item.LinkType == LinkTypeLibrary
				item.HasThumbnail = thumbnail != 0
				item.InTrash = trash
				if variantsJSON != "" {
					_ = json.Unmarshal([]byte(variantsJSON), &item.Variants)
				}
				visit(item)
			}
			return rows.Err()
		}

		needColors := len(spec.Colors) > 0
		needOrient := len(spec.Orientations) > 0
		needTags := len(spec.Tags) > 0 || text != ""
		needTextFields := text != ""

		columns := "i.id, i.name, i.extension, i.size, i.mime_type, i.width, i.height, i.has_thumbnail, COALESCE(i.dominant_color,''), COALESCE(i.rating,0), COALESCE(i.variants_json,''), COALESCE(i.variant_of,'')"
		if needColors {
			columns += ", COALESCE(i.palette,'')"
		}
		if needOrient {
			columns += ", COALESCE(i.meta_json,'')"
		}
		if needTags {
			columns += ", COALESCE(i.tags,'')"
		}
		if needTextFields {
			columns += ", COALESCE(i.hex,''), COALESCE(i.note,''), COALESCE(i.prompt,'')"
		}

		rows, err := m.db.QueryContext(ctx, "SELECT "+columns+" FROM items i WHERE "+where+" ORDER BY "+diskItemOrder(sortOrder, trash), args...)
		if err != nil {
			return err
		}
		defer rows.Close()

		var item Item
		var thumbnail int
		var variantsJSON, domColor, paletteStr, metaJSON, tagsStr, hexStr, noteStr, promptStr string
		scanDest := make([]any, 0, 18)
		scanDest = append(scanDest, &item.ID, &item.Name, &item.Extension, &item.Size, &item.MimeType, &item.Width, &item.Height, &thumbnail, &domColor, &item.Rating, &variantsJSON, &item.VariantOf)
		if needColors {
			scanDest = append(scanDest, &paletteStr)
		}
		if needOrient {
			scanDest = append(scanDest, &metaJSON)
		}
		if needTags {
			scanDest = append(scanDest, &tagsStr)
		}
		if needTextFields {
			scanDest = append(scanDest, &hexStr, &noteStr, &promptStr)
		}

		for rows.Next() {
			item = Item{InTrash: trash}
			variantsJSON, domColor, paletteStr, metaJSON, tagsStr, hexStr, noteStr, promptStr = "", "", "", "", "", "", "", ""
			if err := rows.Scan(scanDest...); err != nil {
				return err
			}
			item.HasThumbnail = thumbnail != 0
			item.DominantColor = domColor

			if len(spec.Types) > 0 {
				ok := true
				for _, want := range spec.Types {
					if !itemMatchesType(&item, want) {
						ok = false
						break
					}
				}
				if !ok {
					continue
				}
			}
			if needTags && len(spec.Tags) > 0 {
				var tags []string
				if tagsStr != "" {
					tags = strings.Split(tagsStr, ",")
				}
				ok := true
				for _, tag := range spec.Tags {
					if !containsFold(tags, tag) {
						ok = false
						break
					}
				}
				if !ok {
					continue
				}
				item.Tags = tags
			}
			if needColors {
				if !diskRowMatchesColors(domColor, paletteStr, cq.colors) {
					continue
				}
			}
			if needOrient {
				if metaJSON != "" {
					_ = json.Unmarshal([]byte(metaJSON), &item.Meta)
				}
				ok := true
				for _, orient := range spec.Orientations {
					if itemOrientation(item) != orient {
						ok = false
						break
					}
				}
				if !ok {
					continue
				}
				item.Meta = nil
			}
			if needTextFields {
				if item.Tags == nil && tagsStr != "" {
					item.Tags = strings.Split(tagsStr, ",")
				}
				item.Hex = hexStr
				item.Note = noteStr
				item.Prompt = promptStr
				if !strings.Contains(buildItemSearchKey(&item), text) {
					continue
				}
				item.Tags = nil
				item.Hex = ""
				item.Note = ""
				item.Prompt = ""
			} else {
				item.Tags = nil
			}
			if variantsJSON != "" {
				_ = json.Unmarshal([]byte(variantsJSON), &item.Variants)
			}
			visit(item)
		}
		return rows.Err()
	}

	rows, err := m.db.QueryContext(ctx, "SELECT "+storedItemColumns+" FROM items i WHERE "+where+" ORDER BY "+diskItemOrder(sortOrder, trash), args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		item, err := scanStoredItem(rows)
		if err != nil {
			return err
		}
		if !simple && (!spec.matches(&item) || text != "" && !strings.Contains(buildItemSearchKey(&item), text)) {
			continue
		}
		if compact {
			item = compactWorkspaceItem(item)
		} else {
			m.populateItemPaths(&item, m.activeLib.Path, m.GetAssetServerPort())
		}
		visit(item)
	}
	return rows.Err()
}

func diskRowMatchesColors(domColor, paletteCSV string, targets []rgbColor) bool {
	var rowRGBs [8]rgbColor
	n := 0
	if domColor != "" {
		if r, g, b, ok := parseHexRGB(domColor); ok {
			rowRGBs[n] = rgbColor{r: r, g: g, b: b}
			n++
		}
	}
	rest := paletteCSV
	for rest != "" {
		var part string
		if comma := strings.IndexByte(rest, ','); comma >= 0 {
			part = rest[:comma]
			rest = rest[comma+1:]
		} else {
			part = rest
			rest = ""
		}
		if r, g, b, ok := parseHexRGB(part); ok {
			if n < len(rowRGBs) {
				rowRGBs[n] = rgbColor{r: r, g: g, b: b}
				n++
			}
		}
	}
	if n == 0 {
		return false
	}
	for _, t := range targets {
		matched := false
		for i := 0; i < n; i++ {
			c := rowRGBs[i]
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

func compactWorkspaceItem(item Item) Item {
	return Item{
		ID: item.ID, Name: item.Name, Extension: item.Extension, MimeType: item.MimeType,
		Width: item.Width, Height: item.Height, Size: item.Size, Rating: item.Rating,
		HasThumbnail: item.HasThumbnail, DominantColor: item.DominantColor, InTrash: item.InTrash,
		Variants: item.Variants, VariantOf: item.VariantOf,
		IsLinked: item.IsLinked, LinkType: item.LinkType,
		SourceLibraryID: item.SourceLibraryID, SourceLibraryName: item.SourceLibraryName,
	}
}

func (m *LibraryManager) WorkspaceIndex(spec QuerySpec, sortOrder string, scope []string, unrated, trash bool) (QueryPage, error) {
	return m.WorkspaceIndexContext(context.Background(), spec, sortOrder, scope, unrated, trash)
}

func (m *LibraryManager) WorkspaceIndexContext(ctx context.Context, spec QuerySpec, sortOrder string, scope []string, unrated, trash bool) (QueryPage, error) {
	page := QueryPage{Items: []Item{}}
	if simpleWorkspaceQuery(spec) {
		m.mu.RLock()
		if m.db != nil {
			where, args := diskItemScope(trash, scope)
			if unrated {
				where += " AND COALESCE(i.rating,0)=0"
			}
			var count int
			if err := m.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM items i WHERE "+where, args...).Scan(&count); err == nil {
				page.Items = make([]Item, 0, count)
			}
		}
		m.mu.RUnlock()
	}
	err := m.diskQueryContext(ctx, spec, sortOrder, scope, unrated, trash, true, func(item Item) {
		page.Items = append(page.Items, item)
		page.Total++
		page.TotalSize += item.Size
	})
	if err == nil {
		m.filterActiveVariantsContext(ctx, page.Items)
		if isNameSortOrder(sortOrder) {
			sortItemsByName(page.Items, normalizeSortOrder(sortOrder) == "name_desc")
		}
	}
	return page, err
}

func (m *LibraryManager) WorkspaceItems(ids []string) ([]Item, error) {
	return m.workspaceItems(ids, false)
}

func (m *LibraryManager) workspaceItems(ids []string, cards bool) ([]Item, error) {
	if len(ids) == 0 {
		return []Item{}, nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.db == nil || m.activeLib == nil {
		return []Item{}, nil
	}
	placeholders := make([]string, len(ids))
	args := make([]any, len(ids))
	for index, id := range ids {
		placeholders[index], args[index] = "?", id
	}
	columns := storedItemColumns
	if cards {
		columns = `i.id, COALESCE(i.hex,''), i.name, i.extension, i.filename, i.size,
			i.mime_type, i.width, i.height, i.has_thumbnail, '', i.created_at,
			i.imported_at, COALESCE(i.updated_at,0), '', '', COALESCE(i.rating,0),
			'', COALESCE(i.in_trash,0), COALESCE(i.trashed_at,0),
			COALESCE(i.dominant_color,''), '', '', '[]',
			COALESCE(i.variants_json,''), COALESCE(i.variant_of,''),
			COALESCE(i.link_type,''), COALESCE(i.source_library_id,''), COALESCE(i.source_item_id,''),
			COALESCE(i.source_library_name,''), COALESCE(i.link_sync_mode,'')`
	}
	rows, err := m.db.Query("SELECT "+columns+" FROM items i WHERE i.id IN ("+strings.Join(placeholders, ",")+")", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Item, 0, len(ids))
	activePath := m.activeLib.Path
	port := m.GetAssetServerPort()
	for rows.Next() {
		item, err := scanStoredItem(rows)
		if err != nil {
			return nil, err
		}
		m.populateItemPaths(&item, activePath, port)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	m.filterActiveVariantsLocked(context.Background(), m.db, items)
	return items, nil
}

func (m *LibraryManager) diskQueryPage(spec QuerySpec, sortOrder string, offset, limit int, scope []string, unrated bool) (QueryPage, error) {
	return m.diskQueryPageWithOptions(spec, sortOrder, offset, limit, scope, unrated, true)
}

func (m *LibraryManager) diskQueryPageWithOptions(spec QuerySpec, sortOrder string, offset, limit int, scope []string, unrated, needTotalSize bool) (QueryPage, error) {
	page := QueryPage{Items: []Item{}, Offset: offset, Limit: limit}
	var ids []string
	var err error
	if !isNameSortOrder(sortOrder) && simpleWorkspaceQuery(spec) {
		m.mu.RLock()
		db := m.db
		active := m.activeLib
		m.mu.RUnlock()
		if db == nil || active == nil {
			return page, nil
		}
		where, args := diskItemScope(false, scope)
		if unrated {
			where += " AND COALESCE(i.rating,0)=0"
		}
		if needTotalSize {
			err = db.QueryRow("SELECT COUNT(*), COALESCE(SUM(i.size),0) FROM items i WHERE "+where, args...).Scan(&page.Total, &page.TotalSize)
		} else {
			err = db.QueryRow("SELECT COUNT(*) FROM items i WHERE "+where, args...).Scan(&page.Total)
		}
		if err != nil {
			return page, err
		}
		if offset < page.Total && limit > 0 {
			capHint := min(limit, page.Total-offset)
			ids = make([]string, 0, capHint)
			idArgs := make([]any, 0, len(args)+2)
			idArgs = append(idArgs, args...)
			idArgs = append(idArgs, limit, offset)
			rows, qErr := db.Query("SELECT i.id FROM items i WHERE "+where+" ORDER BY "+diskItemOrder(sortOrder, false)+" LIMIT ? OFFSET ?", idArgs...)
			if qErr != nil {
				return page, qErr
			}
			for rows.Next() {
				var id string
				if sErr := rows.Scan(&id); sErr != nil {
					rows.Close()
					return page, sErr
				}
				ids = append(ids, id)
			}
			if rErr := rows.Err(); rErr != nil {
				rows.Close()
				return page, rErr
			}
			rows.Close()
		}
	} else if isNameSortOrder(sortOrder) {
		var matched []Item
		err = m.diskQuery(spec, sortOrder, scope, unrated, false, true, func(item Item) {
			matched = append(matched, item)
			page.Total++
			page.TotalSize += item.Size
		})
		if err != nil {
			return page, err
		}
		sortItemsByName(matched, normalizeSortOrder(sortOrder) == "name_desc")
		if offset < len(matched) {
			end := min(offset+limit, len(matched))
			ids = make([]string, 0, end-offset)
			for _, item := range matched[offset:end] {
				ids = append(ids, item.ID)
			}
		}
	} else {
		ids = make([]string, 0, limit)
		err = m.diskQuery(spec, sortOrder, scope, unrated, false, true, func(item Item) {
			if page.Total >= offset && len(ids) < limit {
				ids = append(ids, item.ID)
			}
			page.Total++
			page.TotalSize += item.Size
		})
		if err != nil {
			return page, err
		}
	}
	if len(ids) == 0 {
		return page, nil
	}
	items, err := m.WorkspaceItems(ids)
	if err != nil {
		return page, err
	}
	byID := make(map[string]Item, len(items))
	for _, item := range items {
		byID[item.ID] = item
	}
	page.Items = make([]Item, 0, len(ids))
	for _, id := range ids {
		if item, ok := byID[id]; ok {
			page.Items = append(page.Items, item)
		}
	}
	return page, nil
}

func (m *LibraryManager) diskWorkspaceStats(sortOrder string) (WorkspaceStats, error) {
	stats := WorkspaceStats{TopColors: []string{}}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.db == nil {
		return stats, nil
	}
	err := m.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(size),0)
		FROM items i WHERE COALESCE(i.in_trash,0)=0`).Scan(&stats.Total, &stats.TotalSize)
	if err != nil {
		return stats, err
	}
	var taggedCount int
	if err := m.db.QueryRow(`SELECT COUNT(*) FROM items i WHERE COALESCE(i.in_trash,0)=0 AND tags != ''`).Scan(&taggedCount); err != nil {
		return stats, err
	}
	stats.UntaggedCount = stats.Total - taggedCount
	if stats.UntaggedCount < 0 {
		stats.UntaggedCount = 0
	}
	var categorized, trashedCategorized int
	if err := m.db.QueryRow(`SELECT COUNT(DISTINCT item_id) FROM item_folders`).Scan(&categorized); err != nil {
		return stats, err
	}
	if err := m.db.QueryRow(`SELECT COUNT(DISTINCT f.item_id) FROM items i JOIN item_folders f ON f.item_id = i.id WHERE i.in_trash = 1`).Scan(&trashedCategorized); err != nil {
		return stats, err
	}
	activeCategorized := categorized - trashedCategorized
	if activeCategorized < 0 {
		activeCategorized = 0
	}
	if activeCategorized > stats.Total {
		activeCategorized = stats.Total
	}
	stats.UncategorizedCount = stats.Total - activeCategorized

	rows, err := m.db.Query(`SELECT UPPER(dominant_color) FROM
		(SELECT i.dominant_color, ROW_NUMBER() OVER (ORDER BY ` + diskItemOrder(sortOrder, false) + `) AS sample_order
		FROM items i WHERE COALESCE(i.in_trash,0)=0 ORDER BY ` + diskItemOrder(sortOrder, false) + ` LIMIT 1000)
		WHERE COALESCE(dominant_color,'')<>'' GROUP BY UPPER(dominant_color) ORDER BY COUNT(*) DESC, MIN(sample_order) LIMIT 8`)
	if err != nil {
		return stats, err
	}
	defer rows.Close()
	for rows.Next() {
		var color string
		if err := rows.Scan(&color); err != nil {
			return stats, err
		}
		stats.TopColors = append(stats.TopColors, color)
	}
	return stats, rows.Err()
}

func (m *LibraryManager) diskFolderPreviews(groups [][]string, sortOrder string) ([]FolderPreview, error) {
	previews := make([]FolderPreview, len(groups))
	for i := range previews {
		previews[i].Items = []Item{}
	}
	if len(groups) == 0 {
		return previews, nil
	}

	m.mu.RLock()
	db := m.db
	if db == nil {
		m.mu.RUnlock()
		return previews, nil
	}

	allFolderSet := make(map[string]struct{}, len(groups)*2)
	allFolders := make([]string, 0, len(groups)*2)
	for _, group := range groups {
		for _, fid := range group {
			if fid == "" {
				continue
			}
			if _, seen := allFolderSet[fid]; !seen {
				allFolderSet[fid] = struct{}{}
				allFolders = append(allFolders, fid)
			}
		}
	}
	if len(allFolders) == 0 {
		m.mu.RUnlock()
		return previews, nil
	}

	type folderAgg struct {
		count int
		size  int64
	}
	singleStats := make(map[string]folderAgg, len(allFolders))
	placeholders := make([]string, len(allFolders))
	args := make([]any, len(allFolders))
	for i, fid := range allFolders {
		placeholders[i], args[i] = "?", fid
	}
	aggRows, err := db.Query(
		"SELECT f.folder_id, COUNT(*), COALESCE(SUM(i.size),0) FROM item_folders f CROSS JOIN items i ON i.id=f.item_id WHERE f.folder_id IN ("+strings.Join(placeholders, ",")+") AND COALESCE(i.in_trash,0)=0 GROUP BY f.folder_id",
		args...,
	)
	if err != nil {
		m.mu.RUnlock()
		return nil, err
	}
	for aggRows.Next() {
		var fid string
		var cnt int
		var sz int64
		if err := aggRows.Scan(&fid, &cnt, &sz); err != nil {
			aggRows.Close()
			m.mu.RUnlock()
			return nil, err
		}
		singleStats[fid] = folderAgg{count: cnt, size: sz}
	}
	aggErr := aggRows.Err()
	aggRows.Close()
	if aggErr != nil {
		m.mu.RUnlock()
		return nil, aggErr
	}

	orderSQL := diskItemOrder(sortOrder, false)
	folderTopIDs := make(map[string][]string, len(allFolders))
	neededCoverIDs := make([]string, 0, len(groups)*4)
	neededCoverSet := make(map[string]struct{}, len(groups)*4)
	groupCoverIDs := make([][]string, len(groups))

	for gi, group := range groups {
		if len(group) == 0 {
			continue
		}
		nonEmpty := make([]string, 0, len(group))
		for _, fid := range group {
			if fid != "" && singleStats[fid].count > 0 {
				nonEmpty = append(nonEmpty, fid)
			}
		}
		if len(nonEmpty) == 0 {
			continue
		}
		if len(nonEmpty) == 1 {
			agg := singleStats[nonEmpty[0]]
			previews[gi].Total = agg.count
			previews[gi].TotalSize = agg.size
		} else {
			where, gArgs := diskItemScope(false, nonEmpty)
			if err := db.QueryRow("SELECT COUNT(*), COALESCE(SUM(i.size),0) FROM items i WHERE "+where, gArgs...).Scan(&previews[gi].Total, &previews[gi].TotalSize); err != nil {
				m.mu.RUnlock()
				return nil, err
			}
		}

		seenInGroup := make(map[string]struct{}, 4)
		for _, fid := range nonEmpty {
			ids, cached := folderTopIDs[fid]
			if !cached {
				rows, qErr := db.Query("SELECT i.id FROM item_folders f CROSS JOIN items i ON i.id=f.item_id WHERE f.folder_id=? AND COALESCE(i.in_trash,0)=0 ORDER BY "+orderSQL+" LIMIT 4", fid)
				if qErr != nil {
					m.mu.RUnlock()
					return nil, qErr
				}
				for rows.Next() {
					var id string
					if sErr := rows.Scan(&id); sErr != nil {
						rows.Close()
						m.mu.RUnlock()
						return nil, sErr
					}
					ids = append(ids, id)
				}
				rErr := rows.Err()
				rows.Close()
				if rErr != nil {
					m.mu.RUnlock()
					return nil, rErr
				}
				folderTopIDs[fid] = ids
			}
			for _, id := range ids {
				if len(groupCoverIDs[gi]) >= 4 {
					break
				}
				if _, dup := seenInGroup[id]; dup {
					continue
				}
				seenInGroup[id] = struct{}{}
				groupCoverIDs[gi] = append(groupCoverIDs[gi], id)
				if _, queued := neededCoverSet[id]; !queued {
					neededCoverSet[id] = struct{}{}
					neededCoverIDs = append(neededCoverIDs, id)
				}
			}
			if len(groupCoverIDs[gi]) >= 4 {
				break
			}
		}
	}
	m.mu.RUnlock()

	if len(neededCoverIDs) == 0 {
		return previews, nil
	}

	items, err := m.WorkspaceItems(neededCoverIDs)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]Item, len(items))
	for _, item := range items {
		byID[item.ID] = item
	}
	for gi, ids := range groupCoverIDs {
		for _, id := range ids {
			if item, ok := byID[id]; ok {
				previews[gi].Items = append(previews[gi].Items, item)
			}
		}
	}
	return previews, nil
}

func (m *LibraryManager) diskAllItems(query, sortOrder string, trash bool) ([]Item, error) {
	items := []Item{}
	err := m.diskQuery(QuerySpec{Text: query}, sortOrder, nil, false, trash, false, func(item Item) {
		items = append(items, item)
	})
	if err != nil {
		return nil, err
	}
	if isNameSortOrder(sortOrder) {
		sortItemsByName(items, normalizeSortOrder(sortOrder) == "name_desc")
	}
	return items, nil
}
