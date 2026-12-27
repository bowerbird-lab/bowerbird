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

type createCollageInput struct {
	Library        string   `json:"library,omitempty" jsonschema:"Optional target library ID, name, or directory path. Defaults to the active library."`
	WindowKey      string   `json:"window_key,omitempty" jsonschema:"Optional desktop window key from list_windows when using use_selection or default active canvas."`
	CanvasID       string   `json:"canvas_id,omitempty" jsonschema:"Optional canvas ID from list_canvases (used for node_ids, use_selection in canvas, or add_to_canvas). Defaults to the active canvas."`
	ItemIDs        []string `json:"item_ids,omitempty" jsonschema:"Library item IDs (raw or qualified libraryId:itemId) to stitch into one image."`
	NodeIDs        []string `json:"node_ids,omitempty" jsonschema:"Infinite canvas node IDs (or item IDs on the canvas) to stitch together, preserving strokes and optional board layout."`
	UseSelection   bool     `json:"use_selection,omitempty" jsonschema:"When true and neither item_ids nor node_ids are given, stitch the currently selected canvas nodes or gallery items in the desktop window."`
	Layout         string   `json:"layout,omitempty" jsonschema:"Collage layout: auto (default: horizontal for 2 images, grid for 3+), horizontal, vertical, grid, or board (preserve canvas spatial positions)."`
	Columns        int      `json:"columns,omitempty" jsonschema:"Optional column count override when layout is grid."`
	Gap            *int     `json:"gap,omitempty" jsonschema:"Spacing in pixels between images (default 16)."`
	Padding        *int     `json:"padding,omitempty" jsonschema:"Outer margin in pixels around the collage board (default 24)."`
	Background     string   `json:"background,omitempty" jsonschema:"Board background color: hex like #FFFFFF (default), white, black, or transparent."`
	MaxWidth       int      `json:"max_width,omitempty" jsonschema:"Maximum output width in pixels (default 2048, range 128-4096)."`
	MaxHeight      int      `json:"max_height,omitempty" jsonschema:"Maximum output height in pixels (default 2048, range 128-4096)."`
	Format         string   `json:"format,omitempty" jsonschema:"Output encoding: png (default) or jpeg."`
	ShowLabels     bool     `json:"show_labels,omitempty" jsonschema:"Overlay #1, #2... badges on each stitched image (default false)."`
	IncludeStrokes *bool    `json:"include_strokes,omitempty" jsonschema:"Bake node-bound brush annotations onto canvas nodes when stitching node_ids (default true)."`
	SaveToLibrary  *bool    `json:"save_to_library,omitempty" jsonschema:"Import the rendered collage into the library as a new item (default true). Set false for pure headless render output."`
	AddToCanvas    bool     `json:"add_to_canvas,omitempty" jsonschema:"When save_to_library is true, also place the rendered collage onto the infinite canvas (default false)."`
	Name           string   `json:"name,omitempty" jsonschema:"Optional item name when saving to library."`
	FolderID       string   `json:"folder_id,omitempty" jsonschema:"Optional folder ID when saving to library."`
	Tags           []string `json:"tags,omitempty" jsonschema:"Optional tags to attach when saving to library."`
	ReturnImage    *bool    `json:"return_image,omitempty" jsonschema:"Include the rendered collage image payload in the tool response (default true)."`
}

func (s *Server) registerCollageTool() {
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "create_collage",
		Description: "Headlessly stitch 2 or more library images or infinite-canvas nodes onto a clean board and render them into a single composite PNG/JPEG image (horizontal, vertical, grid, or freeform canvas board layout). Ideal for combining multiple reference images into one image for AI image generation. Supports saving to the library, placing onto an infinite canvas, and returning the rendered image directly without GUI.",
		Annotations: writeAnnotations("Create Image Collage", false, false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createCollageInput) (*mcp.CallToolResult, any, error) {
		itemIDs := cleanNonEmpty(in.ItemIDs)
		nodeIDs := cleanNonEmpty(in.NodeIDs)
		if len(itemIDs) == 0 && len(nodeIDs) == 0 && !in.UseSelection {
			return toolError(errors.New("item_ids, node_ids, or use_selection=true is required")), nil, nil
		}

		layout := strings.ToLower(strings.TrimSpace(in.Layout))
		if layout == "" {
			layout = "auto"
		}
		switch layout {
		case "auto", "horizontal", "row", "h", "vertical", "column", "col", "v", "grid", "board", "canvas", "freeform":
		default:
			return toolError(errors.New("layout must be auto, horizontal, vertical, grid, or board")), nil, nil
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

		res, err := s.backend.CreateCollage(ctx, CreateCollageParams{
			Library:        strings.TrimSpace(in.Library),
			WindowKey:      strings.TrimSpace(in.WindowKey),
			CanvasID:       strings.TrimSpace(in.CanvasID),
			ItemIDs:        itemIDs,
			NodeIDs:        nodeIDs,
			UseSelection:   in.UseSelection,
			Layout:         layout,
			Columns:        in.Columns,
			Gap:            in.Gap,
			Padding:        in.Padding,
			Background:     strings.TrimSpace(in.Background),
			MaxWidth:       in.MaxWidth,
			MaxHeight:      in.MaxHeight,
			Format:         format,
			ShowLabels:     in.ShowLabels,
			IncludeStrokes: defaultBool(in.IncludeStrokes, true),
			SaveToLibrary:  defaultBool(in.SaveToLibrary, true),
			AddToCanvas:    in.AddToCanvas,
			Name:           strings.TrimSpace(in.Name),
			FolderID:       strings.TrimSpace(in.FolderID),
			Tags:           cleanNonEmpty(in.Tags),
		})
		if err != nil {
			return toolError(err), nil, nil
		}
		manifestJSON, err := json.Marshal(res.Manifest)
		if err != nil {
			return toolError(err), nil, nil
		}
		content := []mcp.Content{
			&mcp.TextContent{Text: string(manifestJSON)},
		}
		if defaultBool(in.ReturnImage, true) && len(res.Data) > 0 {
			content = append(content, &mcp.ImageContent{
				Data:     res.Data,
				MIMEType: res.MimeType,
			})
		}
		return &mcp.CallToolResult{Content: content}, nil, nil
	})
}
