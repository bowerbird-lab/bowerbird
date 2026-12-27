package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type canvasRectInput struct {
	X      float64 `json:"x" jsonschema:"Left X coordinate in infinite canvas world space."`
	Y      float64 `json:"y" jsonschema:"Top Y coordinate in infinite canvas world space."`
	Width  float64 `json:"width" jsonschema:"Width of the rectangle in canvas world units (must be > 0)."`
	Height float64 `json:"height" jsonschema:"Height of the rectangle in canvas world units (must be > 0)."`
}

type renderCanvasInput struct {
	Library        string           `json:"library,omitempty" jsonschema:"Optional target library ID, name, or directory path. Defaults to the active library."`
	WindowKey      string           `json:"window_key,omitempty" jsonschema:"Optional desktop window key from list_windows to read live canvas viewport, selection, and theme."`
	CanvasID       string           `json:"canvas_id,omitempty" jsonschema:"Optional canvas ID from list_canvases. Defaults to the currently open canvas in the desktop window."`
	Target         string           `json:"target,omitempty" jsonschema:"Render target: node (single node with strokes), selection (currently selected node(s) in window), nodes (explicit node_ids), all (entire canvas including world brush strokes), viewport (current desktop display area), or region (world rect)."`
	NodeID         string           `json:"node_id,omitempty" jsonschema:"Single canvas node ID or item ID when target is node."`
	NodeIDs        []string         `json:"node_ids,omitempty" jsonschema:"One or more canvas node IDs or item IDs when target is nodes."`
	Region         *canvasRectInput `json:"region,omitempty" jsonschema:"World-space rectangle when target is region."`
	IncludeContext bool             `json:"include_context,omitempty" jsonschema:"When true for target=node, selection, or nodes, also draw neighboring nodes inside the framed bounding box."`
	Padding        *float64         `json:"padding,omitempty" jsonschema:"Optional world-unit padding around the target bounds. Omit for automatic framing."`
	MaxWidth       int              `json:"max_width,omitempty" jsonschema:"Maximum output image width in pixels (default 1600, range 128-4096)."`
	MaxHeight      int              `json:"max_height,omitempty" jsonschema:"Maximum output image height in pixels (default 1600, range 128-4096)."`
	Quality        string           `json:"quality,omitempty" jsonschema:"Source image resolution: thumbnail (default, fast) or original (best for fine detail and single-node inspection)."`
	Format         string           `json:"format,omitempty" jsonschema:"Output encoding: png (default) or jpeg."`
	Theme          string           `json:"theme,omitempty" jsonschema:"Canvas background theme: auto (match desktop window, default), light, or dark."`
	ShowGrid       *bool            `json:"show_grid,omitempty" jsonschema:"Draw infinite canvas dot grid (default true)."`
	ShowSelection  *bool            `json:"show_selection,omitempty" jsonschema:"Highlight selected nodes and edges (default true)."`
	ShowLabels     *bool            `json:"show_labels,omitempty" jsonschema:"Overlay #1, #2... badges on rendered nodes matching manifest.nodes[].labelIndex (default true)."`
	IncludeNodes   *bool            `json:"include_nodes,omitempty" jsonschema:"Include structured node contents (text, prompt, item metadata, pixel/world bounds, edges) in the JSON manifest (default true)."`
	IncludeStrokes *bool            `json:"include_strokes,omitempty" jsonschema:"Include raw stroke point arrays in the JSON manifest (default false to keep payload compact; strokes are always rendered visually into the image)."`
}

func defaultBool(v *bool, fallback bool) bool {
	if v == nil {
		return fallback
	}
	return *v
}

func (s *Server) registerCanvasRenderTool() {
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "render_canvas",
		Description: "Headlessly render an infinite canvas (or any part of it) into a PNG/JPEG image plus a structured JSON manifest mapping #1, #2... badges to node contents (assets, sketch boards, text notes, prompts, edges, and both node-bound and world-space brush strokes). Supports target=node, selection, nodes, all, viewport (current desktop display area), or region. Works headlessly without OS screen capture.",
		Annotations: readOnlyAnnotations("Render Canvas"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in renderCanvasInput) (*mcp.CallToolResult, any, error) {
		target := strings.ToLower(strings.TrimSpace(in.Target))
		nodeID := strings.TrimSpace(in.NodeID)
		nodeIDs := cleanNonEmpty(in.NodeIDs)
		if target == "" {
			switch {
			case nodeID != "":
				target = "node"
			case len(nodeIDs) == 1:
				target = "node"
				nodeID = nodeIDs[0]
			case len(nodeIDs) > 1:
				target = "nodes"
			case in.Region != nil:
				target = "region"
			default:
				target = "all"
			}
		}
		switch target {
		case "node", "selection", "nodes", "all", "viewport", "region":
		default:
			return toolError(errors.New("target must be node, selection, nodes, all, viewport, or region")), nil, nil
		}
		if target == "node" && nodeID == "" && len(nodeIDs) > 0 {
			nodeID = nodeIDs[0]
		}
		if target == "node" && nodeID == "" {
			return toolError(errors.New("node_id is required when target is node")), nil, nil
		}
		if target == "nodes" && len(nodeIDs) == 0 {
			return toolError(errors.New("node_ids is required when target is nodes")), nil, nil
		}
		if target == "region" && (in.Region == nil || in.Region.Width <= 0 || in.Region.Height <= 0) {
			return toolError(errors.New("region with positive width and height is required when target is region")), nil, nil
		}

		quality := strings.ToLower(strings.TrimSpace(in.Quality))
		if quality == "" {
			if target == "node" {
				quality = "original"
			} else {
				quality = "thumbnail"
			}
		}
		if quality != "thumbnail" && quality != "original" {
			return toolError(errors.New("quality must be thumbnail or original")), nil, nil
		}

		format := strings.ToLower(strings.TrimSpace(in.Format))
		if format == "" {
			format = "png"
		} else if format == "jpg" {
			format = "jpeg"
		}
		if format != "png" && format != "jpeg" {
			return toolError(errors.New("format must be png or jpeg")), nil, nil
		}

		theme := strings.ToLower(strings.TrimSpace(in.Theme))
		if theme == "" {
			theme = "auto"
		}
		if theme != "auto" && theme != "light" && theme != "dark" {
			return toolError(errors.New("theme must be auto, light, or dark")), nil, nil
		}

		var reg *CanvasRect
		if in.Region != nil {
			reg = &CanvasRect{
				X:      in.Region.X,
				Y:      in.Region.Y,
				Width:  in.Region.Width,
				Height: in.Region.Height,
			}
		}

		res, err := s.backend.RenderCanvas(ctx, RenderCanvasParams{
			Library:        strings.TrimSpace(in.Library),
			WindowKey:      strings.TrimSpace(in.WindowKey),
			CanvasID:       strings.TrimSpace(in.CanvasID),
			Target:         target,
			NodeID:         nodeID,
			NodeIDs:        nodeIDs,
			Region:         reg,
			IncludeContext: in.IncludeContext,
			Padding:        in.Padding,
			MaxWidth:       in.MaxWidth,
			MaxHeight:      in.MaxHeight,
			Quality:        quality,
			Format:         format,
			Theme:          theme,
			ShowGrid:       defaultBool(in.ShowGrid, true),
			ShowSelection:  defaultBool(in.ShowSelection, true),
			ShowLabels:     defaultBool(in.ShowLabels, true),
			IncludeNodes:   defaultBool(in.IncludeNodes, true),
			IncludeStrokes: defaultBool(in.IncludeStrokes, false),
		})
		if err != nil {
			return toolError(err), nil, nil
		}
		manifestJSON, err := json.Marshal(res.Manifest)
		if err != nil {
			return toolError(err), nil, nil
		}
		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.TextContent{Text: string(manifestJSON)},
				&mcp.ImageContent{
					Data:     res.Data,
					MIMEType: res.MimeType,
				},
			},
		}, nil, nil
	})
}
