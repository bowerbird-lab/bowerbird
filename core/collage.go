package core

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"bowerbird/pkg/canvas"
)

type CollageRequest struct {
	ItemIDs        []string
	CanvasID       string
	NodeIDs        []string
	Layout         string
	Columns        int
	Gap            *int
	Padding        *int
	Background     string
	MaxWidth       int
	MaxHeight      int
	Format         string
	JPEGQuality    int
	MaxBytes       int
	ShowLabels     bool
	IncludeStrokes *bool
	SaveToLibrary  bool
	AddToCanvas    bool
	Name           string
	FolderID       string
	Tags           []string
}

type CollageResponse struct {
	Item       *Item
	NodeID     string
	CanvasID   string
	Data       []byte
	MimeType   string
	Width      int
	Height     int
	Layout     string
	Placements []canvas.CollagePlacement
}

func (m *LibraryManager) CreateCollage(req CollageRequest) (*CollageResponse, error) {
	if m == nil {
		return nil, ErrCoreNotInitialized
	}
	activePath := m.GetActiveLibraryPath()
	if activePath == "" {
		return nil, errors.New("no active library")
	}

	includeStrokes := true
	if req.IncludeStrokes != nil {
		includeStrokes = *req.IncludeStrokes
	}

	inputs := make([]canvas.CollageInput, 0, len(req.ItemIDs)+len(req.NodeIDs))
	canvasID := strings.TrimSpace(req.CanvasID)
	var targetCanvas *Canvas

	if len(req.NodeIDs) > 0 {
		if canvasID == "" {
			return nil, errors.New("canvas_id is required when node_ids are specified")
		}
		c, err := m.GetCanvas(canvasID)
		if err != nil {
			return nil, err
		}
		targetCanvas = c
		nodeByID := make(map[string]CanvasNode, len(c.Data.Nodes))
		nodeByItemID := make(map[string]CanvasNode, len(c.Data.Nodes))
		for _, n := range c.Data.Nodes {
			nodeByID[n.ID] = n
			if n.ItemID != "" {
				if _, exists := nodeByItemID[n.ItemID]; !exists {
					nodeByItemID[n.ItemID] = n
				}
			}
		}
		strokesByNode := make(map[string][]canvas.Stroke)
		if includeStrokes {
			for _, st := range c.Data.Strokes {
				if st.TargetItemID == "" {
					continue
				}
				pts := make([]canvas.StrokePoint, len(st.Points))
				for i, p := range st.Points {
					pts[i] = canvas.StrokePoint{X: p.X, Y: p.Y, P: p.P}
				}
				strokesByNode[st.TargetItemID] = append(strokesByNode[st.TargetItemID], canvas.Stroke{
					ID:           st.ID,
					Tool:         st.Tool,
					Color:        st.Color,
					Width:        st.Width,
					Opacity:      st.Opacity,
					TargetNodeID: st.TargetItemID,
					Text:         st.Text,
					Index:        st.Index,
					Points:       pts,
				})
			}
		}

		seen := make(map[string]bool, len(req.NodeIDs))
		for _, rawID := range req.NodeIDs {
			ref := strings.TrimSpace(rawID)
			if ref == "" {
				continue
			}
			n, ok := nodeByID[ref]
			if !ok {
				n, ok = nodeByItemID[ref]
			}
			if !ok || seen[n.ID] {
				continue
			}
			seen[n.ID] = true

			switch n.Kind {
			case CanvasNodeKindBoard:
				inputs = append(inputs, canvas.CollageInput{
					ID:      n.ID,
					Kind:    n.Kind,
					Label:   strings.TrimSpace(n.Label),
					Rect:    canvas.Rect{X: n.X, Y: n.Y, W: n.W, H: n.H},
					Strokes: strokesByNode[n.ID],
				})
			case CanvasNodeKindSubject:
				for idx, sid := range n.SubjectItemIDs {
					it, err := m.GetItem(sid)
					if err != nil || it == nil {
						continue
					}
					imgPath := resolveCollageItemImagePath(activePath, *it)
					if imgPath == "" {
						continue
					}
					lbl := strings.TrimSpace(n.Label)
					if lbl == "" {
						lbl = it.Name
					} else if len(n.SubjectItemIDs) > 1 {
						lbl = fmt.Sprintf("%s #%d", lbl, idx+1)
					}
					inputs = append(inputs, canvas.CollageInput{
						ID:        it.ID,
						Kind:      CanvasNodeKindItem,
						ImagePath: imgPath,
						Label:     lbl,
					})
				}
			default:
				if n.ItemID == "" {
					continue
				}
				it, err := m.GetItem(n.ItemID)
				if err != nil || it == nil {
					continue
				}
				imgPath := resolveCollageItemImagePath(activePath, *it)
				if imgPath == "" {
					continue
				}
				lbl := strings.TrimSpace(n.Label)
				if lbl == "" {
					lbl = it.Name
				}
				inputs = append(inputs, canvas.CollageInput{
					ID:        n.ID,
					Kind:      n.Kind,
					ImagePath: imgPath,
					Label:     lbl,
					Rect:      canvas.Rect{X: n.X, Y: n.Y, W: n.W, H: n.H},
					Strokes:   strokesByNode[n.ID],
				})
			}
		}
	}

	for _, rawID := range req.ItemIDs {
		id := strings.TrimSpace(rawID)
		if id == "" {
			continue
		}
		it, err := m.GetItem(id)
		if err != nil || it == nil {
			return nil, fmt.Errorf("item %q not found", id)
		}
		imgPath := resolveCollageItemImagePath(activePath, *it)
		if imgPath == "" {
			return nil, fmt.Errorf("item %q has no readable image file", id)
		}
		inputs = append(inputs, canvas.CollageInput{
			ID:        it.ID,
			Kind:      CanvasNodeKindItem,
			ImagePath: imgPath,
			Label:     it.Name,
		})
	}

	if len(inputs) == 0 {
		return nil, errors.New("no stitchable images or sketch boards found")
	}

	gap := canvas.DefaultCollageGap
	if req.Gap != nil {
		gap = *req.Gap
	}
	padding := canvas.DefaultCollagePadding
	if req.Padding != nil {
		padding = *req.Padding
	}

	rendered, err := canvas.RenderCollage(inputs, canvas.CollageOptions{
		Layout:      req.Layout,
		Columns:     req.Columns,
		Gap:         gap,
		Padding:     padding,
		Background:  req.Background,
		MaxWidth:    req.MaxWidth,
		MaxHeight:   req.MaxHeight,
		Format:      req.Format,
		JPEGQuality: req.JPEGQuality,
		MaxBytes:    req.MaxBytes,
		ShowLabels:  req.ShowLabels,
	})
	if err != nil {
		return nil, err
	}

	resp := &CollageResponse{
		CanvasID:   canvasID,
		Data:       rendered.Data,
		MimeType:   rendered.MimeType,
		Width:      rendered.Width,
		Height:     rendered.Height,
		Layout:     rendered.Layout,
		Placements: rendered.Placements,
	}

	if req.SaveToLibrary {
		ext := ".png"
		if rendered.MimeType == "image/jpeg" {
			ext = ".jpg"
		}
		name := strings.TrimSpace(req.Name)
		if name == "" {
			name = fmt.Sprintf("Collage (%d)", len(inputs))
		}
		filename := fmt.Sprintf("collage_%d%s", time.Now().UnixMilli(), ext)
		importOpts := ImportItemOptions{
			Name: name,
			Note: fmt.Sprintf("Collage · %s · %d items · %dx%d", rendered.Layout, len(inputs), rendered.Width, rendered.Height),
			Tags: req.Tags,
		}
		if fid := strings.TrimSpace(req.FolderID); fid != "" {
			importOpts.FolderIDs = []string{fid}
		}
		item, err := m.ImportFromBase64WithOptions(filename, base64.StdEncoding.EncodeToString(rendered.Data), importOpts)
		if err != nil {
			return nil, fmt.Errorf("save collage to library: %w", err)
		}
		resp.Item = item

		if req.AddToCanvas && canvasID != "" {
			var updated *Canvas
			if targetCanvas != nil && len(req.NodeIDs) > 0 {
				wx, wy, ok := computeCollageCanvasPlacement(targetCanvas, req.NodeIDs)
				if ok {
					updated, err = m.AddItemsToCanvasAt(canvasID, []string{item.ID}, wx, wy)
				}
			}
			if updated == nil && err == nil {
				updated, err = m.AddItemsToCanvas(canvasID, []string{item.ID})
			}
			if err != nil {
				return nil, fmt.Errorf("add collage to canvas: %w", err)
			}
			for i := len(updated.Data.Nodes) - 1; i >= 0; i-- {
				if updated.Data.Nodes[i].ItemID == item.ID {
					resp.NodeID = updated.Data.Nodes[i].ID
					break
				}
			}
		}
	}

	return resp, nil
}

func resolveCollageItemImagePath(activePath string, it Item) string {
	candidates := make([]string, 0, 3)
	if strings.TrimSpace(it.FilePath) != "" {
		candidates = append(candidates, it.FilePath)
	}
	if strings.TrimSpace(it.ItemPath) != "" && strings.TrimSpace(it.Filename) != "" {
		candidates = append(candidates, filepath.Join(it.ItemPath, it.Filename))
	}
	if thumb := resolveCanvasImagePath(activePath, it, "thumbnail"); thumb != "" {
		candidates = append(candidates, thumb)
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

func computeCollageCanvasPlacement(c *Canvas, nodeIDs []string) (float64, float64, bool) {
	if c == nil || len(nodeIDs) == 0 {
		return 0, 0, false
	}
	wanted := make(map[string]bool, len(nodeIDs))
	for _, id := range nodeIDs {
		wanted[strings.TrimSpace(id)] = true
	}
	var bounds canvas.Rect
	for _, n := range c.Data.Nodes {
		if wanted[n.ID] || (n.ItemID != "" && wanted[n.ItemID]) {
			bounds = bounds.Union(canvas.Rect{X: n.X, Y: n.Y, W: n.W, H: n.H})
		}
	}
	if bounds.Empty() {
		return 0, 0, false
	}
	return bounds.MaxX() + 48, bounds.Y, true
}
