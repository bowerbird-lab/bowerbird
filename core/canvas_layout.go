package core

import (
	"errors"
	"strings"
	"time"
)

type CanvasItemPosition struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	ZOrder int     `json:"zOrder,omitempty"`
}

func (m *LibraryManager) GetCanvasPositions(scopeKey string) (map[string]CanvasItemPosition, error) {
	scopeKey = strings.TrimSpace(scopeKey)
	if scopeKey == "" {
		scopeKey = "all"
	}
	m.mu.RLock()
	db := m.db
	m.mu.RUnlock()
	if db == nil {
		return map[string]CanvasItemPosition{}, nil
	}
	var count int
	_ = db.QueryRow("SELECT COUNT(*) FROM canvas_positions WHERE scope_key = ?", scopeKey).Scan(&count)
	rows, err := db.Query("SELECT item_id, x, y, z_order FROM canvas_positions WHERE scope_key = ?", scopeKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]CanvasItemPosition, count)
	for rows.Next() {
		var itemID string
		var pos CanvasItemPosition
		if err := rows.Scan(&itemID, &pos.X, &pos.Y, &pos.ZOrder); err != nil {
			return nil, err
		}
		out[itemID] = pos
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (m *LibraryManager) SaveCanvasPositions(scopeKey string, moves map[string]CanvasItemPosition) error {
	if len(moves) == 0 {
		return nil
	}
	scopeKey = strings.TrimSpace(scopeKey)
	if scopeKey == "" {
		scopeKey = "all"
	}
	m.mu.RLock()
	db := m.db
	m.mu.RUnlock()
	if db == nil {
		return errors.New("no active library")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	stmt, err := tx.Prepare(`INSERT INTO canvas_positions (scope_key, item_id, x, y, z_order, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(scope_key, item_id) DO UPDATE SET
			x = excluded.x,
			y = excluded.y,
			z_order = excluded.z_order,
			updated_at = excluded.updated_at`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer stmt.Close()
	now := time.Now().UnixMilli()
	for itemID, pos := range moves {
		if itemID == "" {
			continue
		}
		if _, err := stmt.Exec(scopeKey, itemID, pos.X, pos.Y, pos.ZOrder, now); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func (m *LibraryManager) ClearCanvasPositions(scopeKey string) error {
	scopeKey = strings.TrimSpace(scopeKey)
	if scopeKey == "" {
		scopeKey = "all"
	}
	m.mu.RLock()
	db := m.db
	m.mu.RUnlock()
	if db == nil {
		return errors.New("no active library")
	}
	_, err := db.Exec("DELETE FROM canvas_positions WHERE scope_key = ?", scopeKey)
	return err
}
