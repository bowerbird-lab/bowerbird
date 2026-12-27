package core

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"
)

const (
	CanvasNodeKindItem    = "item"
	CanvasNodeKindAI      = "ai_gen"
	CanvasNodeKindText    = "text"
	CanvasNodeKindBoard   = "board"
	CanvasNodeKindSubject = "subject"

	CanvasNodeStatusIdle       = "idle"
	CanvasNodeStatusGenerating = "generating"
	CanvasNodeStatusDone       = "done"
	CanvasNodeStatusError      = "error"

	CanvasStrokeToolBrush  = "brush"
	CanvasStrokeToolEraser = "eraser"
	CanvasStrokeToolPin    = "pin"
	CanvasStrokeToolArrow  = "arrow"
	CanvasStrokeToolText   = "text"
)

type CanvasStrokePoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	P float64 `json:"p,omitempty"`
}

type CanvasStroke struct {
	ID           string              `json:"id"`
	Tool         string              `json:"tool"`
	Color        string              `json:"color"`
	Width        float64             `json:"width"`
	Opacity      float64             `json:"opacity,omitempty"`
	TargetItemID string              `json:"targetItemId,omitempty"`
	Text         string              `json:"text,omitempty"`
	Index        int                 `json:"index,omitempty"`
	Points       []CanvasStrokePoint `json:"points"`
	CreatedAt    int64               `json:"createdAt"`
}

type CanvasGroup struct {
	ID        string `json:"id"`
	Label     string `json:"label,omitempty"`
	Color     string `json:"color,omitempty"`
	CreatedAt int64  `json:"createdAt,omitempty"`
}

type CanvasNode struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	ItemID     string   `json:"itemId,omitempty"`
	MediaType  string   `json:"mediaType,omitempty"`
	GroupID    string   `json:"groupId,omitempty"`
	X          float64  `json:"x"`
	Y          float64  `json:"y"`
	W          float64  `json:"w"`
	H          float64  `json:"h"`
	ZOrder     int      `json:"zOrder,omitempty"`
	Label      string   `json:"label,omitempty"`
	Text       string   `json:"text,omitempty"`
	Prompt     string   `json:"prompt,omitempty"`
	Size       string   `json:"size,omitempty"`
	Model      string   `json:"model,omitempty"`
	Operation  string   `json:"operation,omitempty"`
	RefNodeID      string   `json:"refNodeId,omitempty"`
	RefNodeIDs     []string `json:"refNodeIds,omitempty"`
	RefItemIDs     []string `json:"refItemIds,omitempty"`
	SubjectItemIDs []string `json:"subjectItemIds,omitempty"`
	Status         string   `json:"status,omitempty"`
	Error      string   `json:"error,omitempty"`
	CreatedAt  int64    `json:"createdAt,omitempty"`
}

type CanvasEdge struct {
	ID         string `json:"id"`
	FromNodeID string `json:"fromNodeId"`
	ToNodeID   string `json:"toNodeId"`
	Label      string `json:"label,omitempty"`
	CreatedAt  int64  `json:"createdAt,omitempty"`
}

type CanvasCamera struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Zoom float64 `json:"zoom"`
}

type CanvasBrushSettings struct {
	StabilizationEnabled  bool `json:"stabilizationEnabled"`
	StabilizationStrength int  `json:"stabilizationStrength"`
	PreserveCorners       bool `json:"preserveCorners"`
}

func DefaultCanvasBrushSettings() CanvasBrushSettings {
	return CanvasBrushSettings{
		StabilizationEnabled:  true,
		StabilizationStrength: 45,
		PreserveCorners:       true,
	}
}

func NormalizeCanvasBrushSettings(s CanvasBrushSettings) CanvasBrushSettings {
	if s.StabilizationStrength < 0 {
		s.StabilizationStrength = 0
	} else if s.StabilizationStrength > 100 {
		s.StabilizationStrength = 100
	}
	return s
}

type CanvasToolState struct {
	Tool        string  `json:"tool,omitempty"`
	BrushTarget string  `json:"brushTarget,omitempty"`
	BrushColor  string  `json:"brushColor,omitempty"`
	BrushWidth  float64 `json:"brushWidth,omitempty"`
}

type CanvasData struct {
	Version   int              `json:"version"`
	Camera    CanvasCamera     `json:"camera"`
	ToolState *CanvasToolState `json:"toolState,omitempty"`
	Nodes     []CanvasNode     `json:"nodes,omitempty"`
	Groups    []CanvasGroup    `json:"groups,omitempty"`
	Edges     []CanvasEdge     `json:"edges,omitempty"`
	Strokes   []CanvasStroke   `json:"strokes,omitempty"`
}

type Canvas struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	SortOrder   int        `json:"sortOrder"`
	ItemCount   int        `json:"itemCount"`
	StrokeCount int        `json:"strokeCount"`
	Data        CanvasData `json:"data"`
	CreatedAt   int64      `json:"createdAt"`
	UpdatedAt   int64      `json:"updatedAt"`
}

type CanvasSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	SortOrder   int    `json:"sortOrder"`
	ItemCount   int    `json:"itemCount"`
	StrokeCount int    `json:"strokeCount"`
	CreatedAt   int64  `json:"createdAt"`
	UpdatedAt   int64  `json:"updatedAt"`
}

func defaultCanvasData() CanvasData {
	return CanvasData{
		Version: 1,
		Camera:  CanvasCamera{X: 0, Y: 0, Zoom: 1},
		Nodes:   []CanvasNode{},
		Groups:  []CanvasGroup{},
		Edges:   []CanvasEdge{},
		Strokes: []CanvasStroke{},
	}
}

func normalizeCanvasData(d CanvasData) CanvasData {
	if d.Version <= 0 {
		d.Version = 1
	}
	if d.Camera.Zoom <= 0 || math.IsNaN(d.Camera.Zoom) || math.IsInf(d.Camera.Zoom, 0) {
		d.Camera.Zoom = 1
	}
	if math.IsNaN(d.Camera.X) || math.IsInf(d.Camera.X, 0) {
		d.Camera.X = 0
	}
	if math.IsNaN(d.Camera.Y) || math.IsInf(d.Camera.Y, 0) {
		d.Camera.Y = 0
	}
	if d.Nodes == nil {
		d.Nodes = []CanvasNode{}
	}
	if d.Groups == nil {
		d.Groups = []CanvasGroup{}
	}
	if d.Edges == nil {
		d.Edges = []CanvasEdge{}
	}
	if d.Strokes == nil {
		d.Strokes = []CanvasStroke{}
	}
	return d
}

func newCanvasID(prefix string) string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return prefix + "_" + hex.EncodeToString(b[:])
}

func decodeCanvasData(raw string) CanvasData {
	if strings.TrimSpace(raw) == "" {
		return defaultCanvasData()
	}
	var d CanvasData
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		return defaultCanvasData()
	}
	return normalizeCanvasData(d)
}

func canvasCounts(d CanvasData) (itemCount, strokeCount int) {
	itemCount = len(d.Nodes)
	strokeCount = len(d.Strokes)
	return itemCount, strokeCount
}

func (m *LibraryManager) defaultCanvasNodeDims(itemID string) (float64, float64) {
	const baseW = 280.0
	const baseH = 220.0
	if item, err := m.GetItem(itemID); err == nil && item != nil && item.Width > 0 && item.Height > 0 {
		ratio := float64(item.Width) / float64(item.Height)
		if ratio > 4 {
			ratio = 4
		} else if ratio < 0.25 {
			ratio = 0.25
		}
		w := 320.0
		h := w / ratio
		if h > 420.0 {
			h = 420.0
			w = h * ratio
		}
		if w < 120.0 {
			w = 120.0
			h = w / ratio
		}
		return math.Round(w), math.Round(h)
	}
	return baseW, baseH
}

func placeItemsOnCanvas(data *CanvasData, existingDims func(string) (float64, float64), itemIDs []string) int {
	if len(itemIDs) == 0 {
		return 0
	}
	existing := make(map[string]bool, len(data.Nodes))
	maxZ := 0
	startX := 80.0
	startY := 80.0
	if len(data.Nodes) > 0 {
		maxRight := -math.MaxFloat64
		minY := math.MaxFloat64
		for _, n := range data.Nodes {
			if n.ItemID != "" {
				existing[n.ItemID] = true
			}
			if n.ZOrder > maxZ {
				maxZ = n.ZOrder
			}
			if right := n.X + n.W; right > maxRight {
				maxRight = right
			}
			if n.Y < minY {
				minY = n.Y
			}
		}
		if maxRight > -math.MaxFloat64/2 {
			startX = maxRight + 40
		}
		if minY < math.MaxFloat64/2 {
			startY = minY
		}
	}

	const gap = 28.0
	const cols = 4
	colX := startX
	curY := startY
	rowMaxH := 0.0
	col := 0
	added := 0
	now := time.Now().UnixMilli()

	for _, rawID := range itemIDs {
		id := strings.TrimSpace(rawID)
		if id == "" || existing[id] {
			continue
		}
		existing[id] = true
		w, h := existingDims(id)
		maxZ++
		data.Nodes = append(data.Nodes, CanvasNode{
			ID:        newCanvasID("cn"),
			Kind:      CanvasNodeKindItem,
			ItemID:    id,
			X:         colX,
			Y:         curY,
			W:         w,
			H:         h,
			ZOrder:    maxZ,
			Status:    CanvasNodeStatusDone,
			CreatedAt: now,
		})
		colX += w + gap
		if h > rowMaxH {
			rowMaxH = h
		}
		col++
		added++
		if col >= cols {
			col = 0
			colX = startX
			curY += rowMaxH + gap
			rowMaxH = 0
		}
	}
	return added
}

func (m *LibraryManager) ListCanvases() ([]CanvasSummary, error) {
	m.mu.RLock()
	db := m.db
	m.mu.RUnlock()
	if db == nil {
		return []CanvasSummary{}, nil
	}
	rows, err := db.Query(`SELECT id, name, data_json, sort_order, created_at, updated_at
		FROM canvases
		ORDER BY sort_order ASC, updated_at DESC, created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]CanvasSummary, 0)
	for rows.Next() {
		var s CanvasSummary
		var raw string
		if err := rows.Scan(&s.ID, &s.Name, &raw, &s.SortOrder, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		d := decodeCanvasData(raw)
		s.ItemCount, s.StrokeCount = canvasCounts(d)
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (m *LibraryManager) GetCanvas(id string) (*Canvas, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, errors.New("canvas id required")
	}
	m.mu.RLock()
	db := m.db
	m.mu.RUnlock()
	if db == nil {
		return nil, errors.New("no active library")
	}
	var c Canvas
	var raw string
	err := db.QueryRow(`SELECT id, name, data_json, sort_order, created_at, updated_at
		FROM canvases WHERE id = ?`, id).
		Scan(&c.ID, &c.Name, &raw, &c.SortOrder, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return nil, err
	}
	c.Data = decodeCanvasData(raw)
	c.ItemCount, c.StrokeCount = canvasCounts(c.Data)
	return &c, nil
}

func (m *LibraryManager) CreateCanvas(name string, itemIDs ...string) (*Canvas, error) {
	m.mu.RLock()
	db := m.db
	m.mu.RUnlock()
	if db == nil {
		return nil, errors.New("no active library")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Untitled Canvas"
	}
	var maxSort int
	_ = db.QueryRow("SELECT COALESCE(MAX(sort_order), 0) FROM canvases").Scan(&maxSort)

	data := defaultCanvasData()
	placeItemsOnCanvas(&data, m.defaultCanvasNodeDims, itemIDs)
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	now := time.Now().UnixMilli()
	c := &Canvas{
		ID:        newCanvasID("cv"),
		Name:      name,
		SortOrder: maxSort + 1,
		Data:      data,
		CreatedAt: now,
		UpdatedAt: now,
	}
	c.ItemCount, c.StrokeCount = canvasCounts(data)
	if _, err := db.Exec(`INSERT INTO canvases (id, name, data_json, sort_order, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		c.ID, c.Name, string(raw), c.SortOrder, c.CreatedAt, c.UpdatedAt); err != nil {
		return nil, err
	}
	return c, nil
}

func (m *LibraryManager) RenameCanvas(id, name string) error {
	id = strings.TrimSpace(id)
	name = strings.TrimSpace(name)
	if id == "" || name == "" {
		return errors.New("canvas id and name required")
	}
	m.mu.RLock()
	db := m.db
	m.mu.RUnlock()
	if db == nil {
		return errors.New("no active library")
	}
	res, err := db.Exec("UPDATE canvases SET name = ?, updated_at = ? WHERE id = ?",
		name, time.Now().UnixMilli(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("canvas not found")
	}
	return nil
}

func (m *LibraryManager) DuplicateCanvas(id string, newName string) (*Canvas, error) {
	src, err := m.GetCanvas(id)
	if err != nil {
		return nil, err
	}
	m.mu.RLock()
	db := m.db
	m.mu.RUnlock()
	if db == nil {
		return nil, errors.New("no active library")
	}
	name := strings.TrimSpace(newName)
	if name == "" {
		name = src.Name + " Copy"
	}
	var maxSort int
	_ = db.QueryRow("SELECT COALESCE(MAX(sort_order), 0) FROM canvases").Scan(&maxSort)
	raw, err := json.Marshal(normalizeCanvasData(src.Data))
	if err != nil {
		return nil, err
	}
	now := time.Now().UnixMilli()
	dup := &Canvas{
		ID:          newCanvasID("cv"),
		Name:        name,
		SortOrder:   maxSort + 1,
		ItemCount:   src.ItemCount,
		StrokeCount: src.StrokeCount,
		Data:        src.Data,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if _, err := db.Exec(`INSERT INTO canvases (id, name, data_json, sort_order, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		dup.ID, dup.Name, string(raw), dup.SortOrder, dup.CreatedAt, dup.UpdatedAt); err != nil {
		return nil, err
	}
	return dup, nil
}

func (m *LibraryManager) DeleteCanvas(id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("canvas id required")
	}
	m.mu.RLock()
	db := m.db
	m.mu.RUnlock()
	if db == nil {
		return errors.New("no active library")
	}
	_, err := db.Exec("DELETE FROM canvases WHERE id = ?", id)
	return err
}

func (m *LibraryManager) SaveCanvasData(id string, data CanvasData) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("canvas id required")
	}
	m.mu.RLock()
	db := m.db
	m.mu.RUnlock()
	if db == nil {
		return errors.New("no active library")
	}
	norm := normalizeCanvasData(data)
	raw, err := json.Marshal(norm)
	if err != nil {
		return err
	}
	res, err := db.Exec("UPDATE canvases SET data_json = ?, updated_at = ? WHERE id = ?",
		string(raw), time.Now().UnixMilli(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("canvas not found")
	}
	return nil
}

func (m *LibraryManager) AddItemsToCanvas(id string, itemIDs []string) (*Canvas, error) {
	c, err := m.GetCanvas(id)
	if err != nil {
		return nil, err
	}
	if added := placeItemsOnCanvas(&c.Data, m.defaultCanvasNodeDims, itemIDs); added == 0 {
		return c, nil
	}
	if err := m.SaveCanvasData(id, c.Data); err != nil {
		return nil, err
	}
	c.ItemCount, c.StrokeCount = canvasCounts(c.Data)
	c.UpdatedAt = time.Now().UnixMilli()
	return c, nil
}

func DetectCanvasMediaType(it *Item) string {
	if it == nil {
		return "file"
	}
	mime := strings.ToLower(strings.TrimSpace(it.MimeType))
	if strings.HasPrefix(mime, "video/") {
		return "video"
	}
	if strings.HasPrefix(mime, "audio/") {
		return "audio"
	}
	if strings.HasPrefix(mime, "image/") {
		return "image"
	}
	ext := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(it.Extension), "."))
	switch ext {
	case "mp4", "mov", "webm", "mkv", "avi", "m4v", "wmv", "flv":
		return "video"
	case "mp3", "wav", "flac", "aac", "ogg", "m4a", "opus", "wma":
		return "audio"
	case "jpg", "jpeg", "png", "gif", "webp", "bmp", "tiff", "tif", "svg", "heic", "heif", "avif", "ico", "psd":
		return "image"
	}
	return "file"
}

func ComputeCanvasChains(nodes []CanvasNode, edges []CanvasEdge) [][]string {
	if len(edges) == 0 {
		return nil
	}
	nodeSet := make(map[string]bool, len(nodes))
	for _, n := range nodes {
		nodeSet[n.ID] = true
	}
	outMap := make(map[string][]string)
	inCount := make(map[string]int)
	for _, e := range edges {
		if !nodeSet[e.FromNodeID] || !nodeSet[e.ToNodeID] || e.FromNodeID == e.ToNodeID {
			continue
		}
		outMap[e.FromNodeID] = append(outMap[e.FromNodeID], e.ToNodeID)
		inCount[e.ToNodeID]++
	}
	if len(outMap) == 0 {
		return nil
	}
	var chains [][]string
	visited := make(map[string]bool)
	var dfs func(cur string, path []string, inPath map[string]bool)
	dfs = func(cur string, path []string, inPath map[string]bool) {
		visited[cur] = true
		nexts := outMap[cur]
		extended := false
		for _, nxt := range nexts {
			if inPath[nxt] {
				continue
			}
			extended = true
			inPath[nxt] = true
			dfs(nxt, append(path, nxt), inPath)
			delete(inPath, nxt)
		}
		if !extended && len(path) >= 2 {
			cp := make([]string, len(path))
			copy(cp, path)
			chains = append(chains, cp)
		}
	}
	for _, n := range nodes {
		if inCount[n.ID] == 0 && len(outMap[n.ID]) > 0 {
			dfs(n.ID, []string{n.ID}, map[string]bool{n.ID: true})
		}
	}
	for _, n := range nodes {
		if !visited[n.ID] && len(outMap[n.ID]) > 0 {
			dfs(n.ID, []string{n.ID}, map[string]bool{n.ID: true})
		}
	}
	return chains
}

func (m *LibraryManager) AddItemsToCanvasAt(id string, itemIDs []string, worldX, worldY float64) (*Canvas, error) {
	if len(itemIDs) == 0 {
		return m.GetCanvas(id)
	}
	c, err := m.GetCanvas(id)
	if err != nil {
		return nil, err
	}
	maxZ := 0
	for _, n := range c.Data.Nodes {
		if n.ZOrder > maxZ {
			maxZ = n.ZOrder
		}
	}
	now := time.Now().UnixMilli()
	added := 0
	for _, rawID := range itemIDs {
		itemID := strings.TrimSpace(rawID)
		if itemID == "" {
			continue
		}
		w, h := m.defaultCanvasNodeDims(itemID)
		mediaType := "image"
		label := ""
		if it, getErr := m.GetItem(itemID); getErr == nil && it != nil {
			mediaType = DetectCanvasMediaType(it)
			label = it.Name
		}
		maxZ++
		offset := float64(added) * 24.0
		c.Data.Nodes = append(c.Data.Nodes, CanvasNode{
			ID:        newCanvasID("cn"),
			Kind:      CanvasNodeKindItem,
			ItemID:    itemID,
			MediaType: mediaType,
			Label:     label,
			X:         math.Round(worldX - w*0.5 + offset),
			Y:         math.Round(worldY - h*0.5 + offset),
			W:         w,
			H:         h,
			ZOrder:    maxZ,
			Status:    CanvasNodeStatusDone,
			CreatedAt: now,
		})
		added++
	}
	if added == 0 {
		return c, nil
	}
	if err := m.SaveCanvasData(id, c.Data); err != nil {
		return nil, err
	}
	c.ItemCount, c.StrokeCount = canvasCounts(c.Data)
	c.UpdatedAt = now
	return c, nil
}

func (m *LibraryManager) ReorderCanvases(orderedIDs []string) error {
	if len(orderedIDs) == 0 {
		return nil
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
	stmt, err := tx.Prepare("UPDATE canvases SET sort_order = ? WHERE id = ?")
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer stmt.Close()
	for i, id := range orderedIDs {
		if _, err := stmt.Exec(i+1, strings.TrimSpace(id)); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func (m *LibraryManager) removeItemFromCanvases(itemID string) {
	itemID = strings.TrimSpace(itemID)
	if itemID == "" {
		return
	}
	m.mu.RLock()
	db := m.db
	m.mu.RUnlock()
	if db == nil {
		return
	}
	rows, err := db.Query("SELECT id, data_json FROM canvases")
	if err != nil {
		return
	}
	type canvasRow struct {
		id  string
		raw string
	}
	var all []canvasRow
	for rows.Next() {
		var r canvasRow
		if rows.Scan(&r.id, &r.raw) == nil {
			all = append(all, r)
		}
	}
	rows.Close()

	for _, r := range all {
		if !strings.Contains(r.raw, itemID) {
			continue
		}
		d := decodeCanvasData(r.raw)
		removedNodeIDs := make(map[string]bool)
		keptNodes := make([]CanvasNode, 0, len(d.Nodes))
		changed := false
		for _, n := range d.Nodes {
			if n.ItemID == itemID {
				removedNodeIDs[n.ID] = true
				changed = true
				continue
			}
			keptNodes = append(keptNodes, n)
		}
		if !changed {
			continue
		}
		keptEdges := make([]CanvasEdge, 0, len(d.Edges))
		for _, e := range d.Edges {
			if removedNodeIDs[e.FromNodeID] || removedNodeIDs[e.ToNodeID] {
				continue
			}
			keptEdges = append(keptEdges, e)
		}
		d.Edges = keptEdges
		keptStrokes := make([]CanvasStroke, 0, len(d.Strokes))
		for _, s := range d.Strokes {
			if s.TargetItemID != "" && (removedNodeIDs[s.TargetItemID] || s.TargetItemID == itemID) {
				continue
			}
			keptStrokes = append(keptStrokes, s)
		}
		d.Nodes = keptNodes
		d.Strokes = keptStrokes
		if encoded, err := json.Marshal(d); err == nil {
			_, _ = db.Exec("UPDATE canvases SET data_json = ?, updated_at = ? WHERE id = ?",
				string(encoded), time.Now().UnixMilli(), r.id)
		}
	}
}
