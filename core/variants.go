package core

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

func (m *LibraryManager) updateItemMetadataVariants(libPath, itemID string, variants []string, now int64) error {
	metaPath := filepath.Join(libPath, "items", itemID, itemMetadataName)
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		return err
	}
	var meta ItemMetadata
	if err := json.Unmarshal(raw, &meta); err != nil {
		return err
	}
	if len(variants) > 0 {
		meta.Variants = append([]string(nil), variants...)
	} else {
		meta.Variants = nil
	}
	meta.UpdatedAt = now
	out, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(metaPath, out, 0o644)
}

func marshalVariantsJSON(variants []string) string {
	if len(variants) == 0 {
		return ""
	}
	b, err := json.Marshal(variants)
	if err != nil {
		return ""
	}
	return string(b)
}

func (m *LibraryManager) LinkVariants(parentID string, variantIDs []string) (*Item, error) {
	m.mu.RLock()
	active := m.activeLib
	db := m.db
	m.mu.RUnlock()
	if active == nil || db == nil {
		return nil, errors.New("no active library")
	}

	parent, err := m.GetItem(parentID)
	if err != nil || parent == nil {
		return nil, errors.New("parent item not found")
	}
	if parent.InTrash {
		return nil, errors.New("cannot link variants to a trashed item")
	}
	if parent.VariantOf != "" {
		if root, rErr := m.GetItem(parent.VariantOf); rErr == nil && root != nil && !root.InTrash {
			parent = root
		}
	}

	existing := make(map[string]bool, len(parent.Variants)+1)
	existing[parent.ID] = true
	nextVariants := make([]string, 0, len(parent.Variants)+len(variantIDs))
	for _, vid := range parent.Variants {
		if vid == "" || existing[vid] {
			continue
		}
		existing[vid] = true
		nextVariants = append(nextVariants, vid)
	}

	var toAdd []string
	var flattenSources []*Item
	oldParentRemovals := make(map[string]map[string]bool)

	for _, vid := range variantIDs {
		vid = strings.TrimSpace(vid)
		if vid == "" || existing[vid] {
			continue
		}
		vItem, vErr := m.GetItem(vid)
		if vErr != nil || vItem == nil || vItem.InTrash {
			continue
		}
		existing[vid] = true
		toAdd = append(toAdd, vid)
		if vItem.VariantOf != "" && vItem.VariantOf != parent.ID {
			if oldParentRemovals[vItem.VariantOf] == nil {
				oldParentRemovals[vItem.VariantOf] = make(map[string]bool)
			}
			oldParentRemovals[vItem.VariantOf][vid] = true
		}
		if len(vItem.Variants) > 0 {
			flattenSources = append(flattenSources, vItem)
			for _, subID := range vItem.Variants {
				subID = strings.TrimSpace(subID)
				if subID == "" || existing[subID] {
					continue
				}
				subItem, subErr := m.GetItem(subID)
				if subErr != nil || subItem == nil || subItem.InTrash {
					continue
				}
				existing[subID] = true
				toAdd = append(toAdd, subID)
			}
		}
	}

	if len(toAdd) == 0 {
		return parent, nil
	}
	nextVariants = append(nextVariants, toAdd...)
	now := time.Now().Unix()

	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}

	for oldParentID, removedSet := range oldParentRemovals {
		oldParent, opErr := m.GetItem(oldParentID)
		if opErr != nil || oldParent == nil {
			continue
		}
		filtered := make([]string, 0, len(oldParent.Variants))
		for _, id := range oldParent.Variants {
			if !removedSet[id] {
				filtered = append(filtered, id)
			}
		}
		_, _ = tx.Exec("UPDATE items SET variants_json = ?, updated_at = ? WHERE id = ?", marshalVariantsJSON(filtered), now, oldParentID)
		_ = m.updateItemMetadataVariants(active.Path, oldParentID, filtered, now)
		m.mutateCachedItem(oldParentID, func(it *Item) {
			it.Variants = filtered
			it.UpdatedAt = now
		})
	}

	for _, src := range flattenSources {
		_, _ = tx.Exec("UPDATE items SET variants_json = '', updated_at = ? WHERE id = ?", now, src.ID)
		_ = m.updateItemMetadataVariants(active.Path, src.ID, nil, now)
		m.mutateCachedItem(src.ID, func(it *Item) {
			it.Variants = nil
			it.UpdatedAt = now
		})
	}

	if _, err := tx.Exec("UPDATE items SET variants_json = ?, variant_of = '', updated_at = ? WHERE id = ?", marshalVariantsJSON(nextVariants), now, parent.ID); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	var parentFolders []string
	if fRows, qErr := tx.Query("SELECT folder_id FROM item_folders WHERE item_id = ?", parent.ID); qErr == nil {
		for fRows.Next() {
			var fid string
			if fRows.Scan(&fid) == nil && fid != "" {
				parentFolders = append(parentFolders, fid)
			}
		}
		fRows.Close()
	}

	for _, vid := range toAdd {
		if _, err := tx.Exec("UPDATE items SET variant_of = ?, updated_at = ? WHERE id = ?", parent.ID, now, vid); err != nil {
			_ = tx.Rollback()
			return nil, err
		}
		if _, err := tx.Exec("DELETE FROM item_folders WHERE item_id = ?", vid); err != nil {
			_ = tx.Rollback()
			return nil, err
		}
		for _, fid := range parentFolders {
			if _, err := tx.Exec("INSERT OR IGNORE INTO item_folders (item_id, folder_id, added_at) VALUES (?, ?, ?)", vid, fid, now); err != nil {
				_ = tx.Rollback()
				return nil, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	if err := m.updateItemMetadataVariants(active.Path, parent.ID, nextVariants, now); err != nil {
		return nil, err
	}

	var upserted []Item
	m.mutateCachedItem(parent.ID, func(it *Item) {
		it.Variants = append([]string(nil), nextVariants...)
		it.VariantOf = ""
		it.UpdatedAt = now
	})
	if updatedParent, gErr := m.GetItem(parent.ID); gErr == nil && updatedParent != nil {
		parent = updatedParent
		upserted = append(upserted, *updatedParent)
	}
	for _, vid := range toAdd {
		copiedFolders := append([]string(nil), parentFolders...)
		m.mutateCachedItem(vid, func(it *Item) {
			it.VariantOf = parent.ID
			it.Folders = copiedFolders
			it.UpdatedAt = now
		})
		if vIt, gErr := m.GetItem(vid); gErr == nil && vIt != nil {
			upserted = append(upserted, *vIt)
		}
	}
	if len(upserted) > 0 {
		m.emit("library-items-upserted", upserted)
	}
	m.notifyItemsUpdated()
	return parent, nil
}

func (m *LibraryManager) UnlinkVariant(parentID string, variantID string) (*Item, error) {
	m.mu.RLock()
	active := m.activeLib
	db := m.db
	m.mu.RUnlock()
	if active == nil || db == nil {
		return nil, errors.New("no active library")
	}

	parent, err := m.GetItem(parentID)
	if err != nil || parent == nil {
		return nil, errors.New("parent item not found")
	}

	filtered := make([]string, 0, len(parent.Variants))
	removed := false
	for _, vid := range parent.Variants {
		if vid == variantID {
			removed = true
			continue
		}
		filtered = append(filtered, vid)
	}
	if !removed {
		return parent, nil
	}

	now := time.Now().Unix()
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec("UPDATE items SET variants_json = ?, updated_at = ? WHERE id = ?", marshalVariantsJSON(filtered), now, parent.ID); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	if _, err := tx.Exec("UPDATE items SET variant_of = '', updated_at = ? WHERE id = ?", now, variantID); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	if err := m.updateItemMetadataVariants(active.Path, parent.ID, filtered, now); err != nil {
		return nil, err
	}

	var upserted []Item
	m.mutateCachedItem(parent.ID, func(it *Item) {
		it.Variants = filtered
		it.UpdatedAt = now
	})
	if updatedParent, gErr := m.GetItem(parent.ID); gErr == nil && updatedParent != nil {
		parent = updatedParent
		upserted = append(upserted, *updatedParent)
	}
	m.mutateCachedItem(variantID, func(it *Item) {
		it.VariantOf = ""
		it.UpdatedAt = now
	})
	if vIt, gErr := m.GetItem(variantID); gErr == nil && vIt != nil {
		upserted = append(upserted, *vIt)
	}
	if len(upserted) > 0 {
		m.emit("library-items-upserted", upserted)
	}
	m.notifyItemsUpdated()
	return parent, nil
}

func (m *LibraryManager) SetPrimaryVariant(parentID string, newPrimaryID string) (*Item, error) {
	m.mu.RLock()
	active := m.activeLib
	db := m.db
	m.mu.RUnlock()
	if active == nil || db == nil {
		return nil, errors.New("no active library")
	}
	if parentID == "" || newPrimaryID == "" || parentID == newPrimaryID {
		return nil, errors.New("invalid variant ids")
	}

	parent, err := m.GetItem(parentID)
	if err != nil || parent == nil {
		return nil, errors.New("parent item not found")
	}
	found := false
	others := make([]string, 0, len(parent.Variants))
	for _, vid := range parent.Variants {
		if vid == newPrimaryID {
			found = true
			continue
		}
		if vid != "" && vid != parentID {
			others = append(others, vid)
		}
	}
	if !found {
		return nil, errors.New("target item is not a variant of parent")
	}

	newPrimary, err := m.GetItem(newPrimaryID)
	if err != nil || newPrimary == nil || newPrimary.InTrash {
		return nil, errors.New("new primary item not found")
	}

	nextVariants := make([]string, 0, 1+len(others))
	nextVariants = append(nextVariants, parent.ID)
	nextVariants = append(nextVariants, others...)
	now := time.Now().Unix()

	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec("UPDATE items SET variants_json = '', variant_of = ?, updated_at = ? WHERE id = ?", newPrimary.ID, now, parent.ID); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	if _, err := tx.Exec("UPDATE items SET variants_json = ?, variant_of = '', updated_at = ? WHERE id = ?", marshalVariantsJSON(nextVariants), now, newPrimary.ID); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	for _, vid := range others {
		if _, err := tx.Exec("UPDATE items SET variant_of = ?, updated_at = ? WHERE id = ?", newPrimary.ID, now, vid); err != nil {
			_ = tx.Rollback()
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	if err := m.updateItemMetadataVariants(active.Path, parent.ID, nil, now); err != nil {
		return nil, err
	}
	if err := m.updateItemMetadataVariants(active.Path, newPrimary.ID, nextVariants, now); err != nil {
		return nil, err
	}

	var upserted []Item
	m.mutateCachedItem(parent.ID, func(it *Item) {
		it.Variants = nil
		it.VariantOf = newPrimary.ID
		it.UpdatedAt = now
	})
	if oldP, gErr := m.GetItem(parent.ID); gErr == nil && oldP != nil {
		upserted = append(upserted, *oldP)
	}
	m.mutateCachedItem(newPrimary.ID, func(it *Item) {
		it.Variants = append([]string(nil), nextVariants...)
		it.VariantOf = ""
		it.UpdatedAt = now
	})
	if np, gErr := m.GetItem(newPrimary.ID); gErr == nil && np != nil {
		newPrimary = np
		upserted = append(upserted, *np)
	}
	for _, vid := range others {
		m.mutateCachedItem(vid, func(it *Item) {
			it.VariantOf = newPrimary.ID
			it.UpdatedAt = now
		})
		if vIt, gErr := m.GetItem(vid); gErr == nil && vIt != nil {
			upserted = append(upserted, *vIt)
		}
	}
	if len(upserted) > 0 {
		m.emit("library-items-upserted", upserted)
	}
	m.notifyItemsUpdated()
	return newPrimary, nil
}

func NaturalLess(s1, s2 string) bool {
	n1, n2 := len(s1), len(s2)
	i, j := 0, 0
	for i < n1 && j < n2 {
		b1, b2 := s1[i], s2[j]
		if b1 < utf8.RuneSelf && b2 < utf8.RuneSelf {
			d1 := b1 >= '0' && b1 <= '9'
			d2 := b2 >= '0' && b2 <= '9'
			if d1 && d2 {
				start1 := i
				for i < n1 && s1[i] >= '0' && s1[i] <= '9' {
					i++
				}
				start2 := j
				for j < n2 && s2[j] >= '0' && s2[j] <= '9' {
					j++
				}
				t1 := start1
				for t1 < i && s1[t1] == '0' {
					t1++
				}
				t2 := start2
				for t2 < j && s2[t2] == '0' {
					t2++
				}
				len1, len2 := i-t1, j-t2
				if len1 != len2 {
					return len1 < len2
				}
				if s1[t1:i] != s2[t2:j] {
					return s1[t1:i] < s2[t2:j]
				}
				if (i - start1) != (j - start2) {
					return (i - start1) < (j - start2)
				}
				continue
			}
			l1 := b1
			if l1 >= 'A' && l1 <= 'Z' {
				l1 += 'a' - 'A'
			}
			l2 := b2
			if l2 >= 'A' && l2 <= 'Z' {
				l2 += 'a' - 'A'
			}
			if l1 != l2 {
				return l1 < l2
			}
			i++
			j++
			continue
		}

		c1, w1 := utf8.DecodeRuneInString(s1[i:])
		c2, w2 := utf8.DecodeRuneInString(s2[j:])
		if unicode.IsDigit(c1) && unicode.IsDigit(c2) {
			start1 := i
			i += w1
			for i < n1 {
				r, w := utf8.DecodeRuneInString(s1[i:])
				if !unicode.IsDigit(r) {
					break
				}
				i += w
			}
			start2 := j
			j += w2
			for j < n2 {
				r, w := utf8.DecodeRuneInString(s2[j:])
				if !unicode.IsDigit(r) {
					break
				}
				j += w
			}
			digits1 := s1[start1:i]
			digits2 := s2[start2:j]
			trim1 := strings.TrimLeft(digits1, "0")
			trim2 := strings.TrimLeft(digits2, "0")
			if len(trim1) != len(trim2) {
				return len(trim1) < len(trim2)
			}
			if trim1 != trim2 {
				return trim1 < trim2
			}
			if len(digits1) != len(digits2) {
				return len(digits1) < len(digits2)
			}
			continue
		}
		low1 := unicode.ToLower(c1)
		low2 := unicode.ToLower(c2)
		if low1 != low2 {
			return low1 < low2
		}
		i += w1
		j += w2
	}
	if i >= n1 && j >= n2 {
		return s1 < s2
	}
	return i >= n1 && j < n2
}

func (m *LibraryManager) ReorderVariants(rootID string, orderedIDs []string) (*Item, error) {
	m.mu.RLock()
	active := m.activeLib
	db := m.db
	m.mu.RUnlock()
	if active == nil || db == nil {
		return nil, errors.New("no active library")
	}

	parent, err := m.GetItem(rootID)
	if err != nil || parent == nil {
		return nil, errors.New("parent item not found")
	}
	if parent.InTrash {
		return nil, errors.New("cannot reorder a trashed item")
	}
	if parent.VariantOf != "" {
		if root, rErr := m.GetItem(parent.VariantOf); rErr == nil && root != nil && !root.InTrash {
			parent = root
		}
	}

	currentMembers := make([]string, 0, 1+len(parent.Variants))
	currentMembers = append(currentMembers, parent.ID)
	memberSet := map[string]bool{parent.ID: true}
	for _, vid := range parent.Variants {
		vid = strings.TrimSpace(vid)
		if vid != "" && !memberSet[vid] {
			memberSet[vid] = true
			currentMembers = append(currentMembers, vid)
		}
	}
	if len(currentMembers) <= 1 {
		return parent, nil
	}

	finalOrder := make([]string, 0, len(currentMembers))
	seen := make(map[string]bool, len(currentMembers))
	for _, id := range orderedIDs {
		id = strings.TrimSpace(id)
		if memberSet[id] && !seen[id] {
			seen[id] = true
			finalOrder = append(finalOrder, id)
		}
	}
	for _, id := range currentMembers {
		if !seen[id] {
			seen[id] = true
			finalOrder = append(finalOrder, id)
		}
	}

	same := true
	for i, id := range finalOrder {
		if id != currentMembers[i] {
			same = false
			break
		}
	}
	if same {
		return parent, nil
	}

	newPrimaryID := finalOrder[0]
	newVariants := finalOrder[1:]
	now := time.Now().Unix()

	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}

	var upserted []Item

	if newPrimaryID == parent.ID {
		if _, err := tx.Exec("UPDATE items SET variants_json = ?, updated_at = ? WHERE id = ?", marshalVariantsJSON(newVariants), now, parent.ID); err != nil {
			_ = tx.Rollback()
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		if err := m.updateItemMetadataVariants(active.Path, parent.ID, newVariants, now); err != nil {
			return nil, err
		}
		m.mutateCachedItem(parent.ID, func(it *Item) {
			it.Variants = append([]string(nil), newVariants...)
			it.UpdatedAt = now
		})
		if up, gErr := m.GetItem(parent.ID); gErr == nil && up != nil {
			parent = up
			upserted = append(upserted, *up)
		}
	} else {
		if _, err := tx.Exec("UPDATE items SET variants_json = '', variant_of = ?, updated_at = ? WHERE id = ?", newPrimaryID, now, parent.ID); err != nil {
			_ = tx.Rollback()
			return nil, err
		}
		if _, err := tx.Exec("UPDATE items SET variants_json = ?, variant_of = '', updated_at = ? WHERE id = ?", marshalVariantsJSON(newVariants), now, newPrimaryID); err != nil {
			_ = tx.Rollback()
			return nil, err
		}
		for _, vid := range newVariants {
			if vid != parent.ID {
				if _, err := tx.Exec("UPDATE items SET variant_of = ?, updated_at = ? WHERE id = ?", newPrimaryID, now, vid); err != nil {
					_ = tx.Rollback()
					return nil, err
				}
			}
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		if err := m.updateItemMetadataVariants(active.Path, parent.ID, nil, now); err != nil {
			return nil, err
		}
		if err := m.updateItemMetadataVariants(active.Path, newPrimaryID, newVariants, now); err != nil {
			return nil, err
		}

		m.mutateCachedItem(parent.ID, func(it *Item) {
			it.Variants = nil
			it.VariantOf = newPrimaryID
			it.UpdatedAt = now
		})
		if oldP, gErr := m.GetItem(parent.ID); gErr == nil && oldP != nil {
			upserted = append(upserted, *oldP)
		}

		m.mutateCachedItem(newPrimaryID, func(it *Item) {
			it.Variants = append([]string(nil), newVariants...)
			it.VariantOf = ""
			it.UpdatedAt = now
		})
		if np, gErr := m.GetItem(newPrimaryID); gErr == nil && np != nil {
			parent = np
			upserted = append(upserted, *np)
		}

		for _, vid := range newVariants {
			if vid != parent.ID {
				m.mutateCachedItem(vid, func(it *Item) {
					it.VariantOf = newPrimaryID
					it.UpdatedAt = now
				})
				if vIt, gErr := m.GetItem(vid); gErr == nil && vIt != nil {
					upserted = append(upserted, *vIt)
				}
			}
		}
	}

	if len(upserted) > 0 {
		m.emit("library-items-upserted", upserted)
	}
	m.notifyItemsUpdated()
	return parent, nil
}

func filterItemActiveVariants(it *Item, isActive func(string) bool) {
	if it == nil {
		return
	}
	if it.InTrash {
		it.Variants = nil
		it.VariantOf = ""
		return
	}
	if it.VariantOf != "" && !isActive(it.VariantOf) {
		it.VariantOf = ""
	}
	if len(it.Variants) == 0 {
		return
	}
	var filtered []string
	changed := false
	for i, vid := range it.Variants {
		if isActive(vid) {
			if changed {
				filtered = append(filtered, vid)
			}
			continue
		}
		if !changed {
			changed = true
			if i > 0 {
				filtered = make([]string, i, len(it.Variants)-1)
				copy(filtered, it.Variants[:i])
			}
		}
	}
	if changed {
		it.Variants = filtered
	}
}

func (m *LibraryManager) filterActiveVariants(items []Item) {
	m.filterActiveVariantsContext(context.Background(), items)
}

func (m *LibraryManager) filterActiveVariantsContext(ctx context.Context, items []Item) {
	if len(items) == 0 {
		return
	}
	m.mu.RLock()
	db := m.db
	m.mu.RUnlock()
	m.filterActiveVariantsLocked(ctx, db, items)
}

func (m *LibraryManager) filterActiveVariantsLocked(ctx context.Context, db *sql.DB, items []Item) {
	if len(items) == 0 {
		return
	}
	var refs []string
	var seen map[string]struct{}
	for i := range items {
		it := &items[i]
		if it.InTrash {
			it.Variants = nil
			it.VariantOf = ""
			continue
		}
		if it.VariantOf != "" {
			if seen == nil {
				seen = make(map[string]struct{})
			}
			if _, ok := seen[it.VariantOf]; !ok {
				seen[it.VariantOf] = struct{}{}
				refs = append(refs, it.VariantOf)
			}
		}
		for _, vid := range it.Variants {
			if vid == "" {
				continue
			}
			if seen == nil {
				seen = make(map[string]struct{})
			}
			if _, ok := seen[vid]; !ok {
				seen[vid] = struct{}{}
				refs = append(refs, vid)
			}
		}
	}
	if len(refs) == 0 || db == nil {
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
	isActive := func(id string) bool { return active[id] }
	for i := range items {
		filterItemActiveVariants(&items[i], isActive)
	}
}

func (m *LibraryManager) activeVariantView(it Item) Item {
	if it.InTrash {
		it.Variants = nil
		it.VariantOf = ""
		return it
	}
	if len(it.Variants) == 0 && it.VariantOf == "" {
		return it
	}
	items := []Item{it}
	m.filterActiveVariants(items)
	return items[0]
}

func (m *LibraryManager) GetVariantGroup(itemID string) (*Item, []Item, error) {
	item, err := m.GetItem(itemID)
	if err != nil || item == nil {
		return nil, nil, errors.New("item not found")
	}
	if item.InTrash {
		cp := *item
		cp.Variants = nil
		cp.VariantOf = ""
		return &cp, nil, nil
	}
	primary := item
	if item.VariantOf != "" {
		if root, rErr := m.GetItem(item.VariantOf); rErr == nil && root != nil && !root.InTrash {
			primary = root
		}
	}
	if len(primary.Variants) == 0 {
		cp := *primary
		cp.VariantOf = ""
		return &cp, nil, nil
	}
	variants := make([]Item, 0, len(primary.Variants))
	activeIDs := make([]string, 0, len(primary.Variants))
	for _, vid := range primary.Variants {
		vIt, vErr := m.GetItem(vid)
		if vErr != nil || vIt == nil || vIt.InTrash {
			continue
		}
		variants = append(variants, *vIt)
		activeIDs = append(activeIDs, vIt.ID)
	}
	primaryCopy := *primary
	if len(activeIDs) > 0 {
		primaryCopy.Variants = activeIDs
	} else {
		primaryCopy.Variants = nil
	}
	primaryCopy.VariantOf = ""
	return &primaryCopy, variants, nil
}

func (m *LibraryManager) AddVariantFromFile(parentID string, sourcePath string) (*Item, error) {
	cleanPath := normalizeDropPath(sourcePath)
	if cleanPath == "" {
		return nil, errors.New("variant file path is empty")
	}

	m.mu.RLock()
	active := m.activeLib
	m.mu.RUnlock()
	if active != nil && pathIsWithin(active.Path, cleanPath) {
		internalID := extractInternalItemID(cleanPath)
		if internalID == "" {
			return nil, errors.New("cannot add internal library file as variant")
		}
		existing, err := m.GetItem(internalID)
		if err != nil || existing == nil {
			return nil, errors.New("variant item not found")
		}
		if existing.InTrash {
			return nil, errors.New("cannot link a trashed item as variant")
		}
		if _, err := m.LinkVariants(parentID, []string{internalID}); err != nil {
			return nil, err
		}
		return m.GetItem(internalID)
	}

	imported, err := m.importSingleFile(cleanPath)
	if err != nil {
		return nil, err
	}
	if imported == nil {
		return nil, errors.New("failed to import variant file")
	}
	if _, err := m.LinkVariants(parentID, []string{imported.ID}); err != nil {
		return nil, err
	}
	return m.GetItem(imported.ID)
}

func (m *LibraryManager) SaveVariantFromBytes(parentID string, data []byte, filename string, opts ImportItemOptions) (*Item, error) {
	if len(data) == 0 {
		return nil, errors.New("variant file data is empty")
	}
	cleanName := strings.TrimSpace(filepath.Base(filename))
	if cleanName == "" || cleanName == "." || cleanName == string(filepath.Separator) {
		ext := detectImageExt(data, "")
		cleanName = fmt.Sprintf("variant-%d.%s", time.Now().Unix(), ext)
	} else if filepath.Ext(cleanName) == "" {
		ext := detectImageExt(data, "")
		cleanName = cleanName + "." + ext
	}
	b64 := base64.StdEncoding.EncodeToString(data)
	imported, err := m.ImportFromBase64WithOptions(cleanName, b64, opts)
	if err != nil {
		return nil, err
	}
	if imported == nil {
		return nil, errors.New("failed to import variant")
	}
	if _, err := m.LinkVariants(parentID, []string{imported.ID}); err != nil {
		return nil, err
	}
	return m.GetItem(imported.ID)
}

func (m *LibraryManager) cleanupItemVariantLinks(deletedID string) {
	it, err := m.GetItem(deletedID)
	if err != nil || it == nil {
		return
	}
	if it.VariantOf != "" {
		_, _ = m.UnlinkVariant(it.VariantOf, deletedID)
	}
	if len(it.Variants) > 0 {
		for _, vid := range it.Variants {
			_, _ = m.UnlinkVariant(deletedID, vid)
		}
	}
}
