package plugin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"bowerbird/core"
	"bowerbird/pkg/headless2d"

	"github.com/MoeForge/moejs"
)

func (h *Host) render2DForPlugin(pl *Plugin, spec headless2d.SceneSpec) (*headless2d.RenderResult, error) {
	if pl == nil {
		return nil, errors.New("plugin is required")
	}
	canReadAssets := hasAssetPermission(pl.Manifest, "read")
	canReadFS := hasFSPermission(pl.Manifest, "read")

	resolvers := headless2d.Resolvers{
		ResolveItemImage: func(itemID, quality string) (string, error) {
			if !canReadAssets {
				return "", errors.New("asset read permission denied")
			}
			b := h.currentLibraryBridge()
			if b == nil {
				return "", errors.New("library bridge unavailable")
			}
			it, err := b.GetItem(strings.TrimSpace(itemID))
			if err != nil || it == nil {
				return "", errors.New("item not found")
			}
			if quality != "original" && it.HasThumbnail && it.ItemPath != "" {
				if tp := core.ResolveThumbnailPath(it.ItemPath); tp != "" {
					if _, statErr := os.Stat(tp); statErr == nil {
						return tp, nil
					}
				}
			}
			if it.FilePath != "" {
				if _, statErr := os.Stat(it.FilePath); statErr == nil {
					return it.FilePath, nil
				}
			}
			if it.ItemPath != "" && it.Filename != "" {
				p := filepath.Join(it.ItemPath, it.Filename)
				if _, statErr := os.Stat(p); statErr == nil {
					return p, nil
				}
			}
			return "", errors.New("item image file unavailable")
		},
		ResolveFilePath: func(relPath string) (string, error) {
			if !canReadFS && !canReadAssets {
				return "", errors.New("fs read permission denied")
			}
			return h.resolvePluginFSPath(pl, relPath, false)
		},
	}
	return headless2d.Render(spec, resolvers)
}

func (h *Host) handleRenderHostCall(ctx context.Context, pl *Plugin, method string, args map[string]any) (any, error) {
	switch method {
	case "render.render2D":
		raw, err := json.Marshal(args)
		if err != nil {
			return nil, err
		}
		var spec headless2d.SceneSpec
		if err := json.Unmarshal(raw, &spec); err != nil {
			return nil, err
		}
		return h.render2DForPlugin(pl, spec)

	case "render.render3D":
		if pl == nil || !hasAssetPermission(pl.Manifest, "read") {
			return nil, errors.New("asset read permission denied")
		}
		render3D := h.currentRender3DThumbnailFunc()
		if render3D == nil {
			return nil, errors.New("3D headless renderer unavailable")
		}
		filePath, _ := args["filePath"].(string)
		filePath = strings.TrimSpace(filePath)
		if filePath == "" {
			if itemID, ok := args["itemId"].(string); ok && strings.TrimSpace(itemID) != "" {
				if b := h.currentLibraryBridge(); b != nil {
					if it, err := b.GetItem(strings.TrimSpace(itemID)); err == nil && it != nil {
						filePath = it.FilePath
					}
				}
			}
		}
		if filePath == "" {
			return nil, errors.New("filePath or itemId is required")
		}
		var opts Render3DThumbnailOptions
		if v, ok := toIntOpt(args["width"]); ok {
			opts.Width = v
		}
		if v, ok := toIntOpt(args["height"]); ok {
			opts.Height = v
		}
		if v, ok := toFloatOpt(args["yaw"]); ok {
			opts.Yaw = &v
		}
		if v, ok := toFloatOpt(args["pitch"]); ok {
			opts.Pitch = &v
		}
		if v, ok := toFloatOpt(args["distance"]); ok {
			opts.Distance = &v
		}
		if v, ok := args["grid"].(bool); ok {
			opts.ShowGrid = &v
		}
		if v, ok := args["background"].(string); ok {
			opts.Background = strings.TrimSpace(v)
		}
		if ctx != nil && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		img, err := render3D(filePath, opts)
		if err != nil {
			return nil, err
		}
		if img == nil {
			return nil, errors.New("3D renderer returned empty image")
		}
		var buf strings.Builder
		enc := base64.NewEncoder(base64.StdEncoding, &buf)
		if err := png.Encode(enc, img); err != nil {
			return nil, err
		}
		if err := enc.Close(); err != nil {
			return nil, err
		}
		b := img.Bounds()
		return map[string]any{
			"base64":   buf.String(),
			"mimeType": "image/png",
			"width":    b.Dx(),
			"height":   b.Dy(),
		}, nil
	}
	return nil, fmt.Errorf("unknown render method %q", method)
}

func (h *Host) buildRenderBinding(callCtx context.Context, rt *moejs.Runtime, pl *Plugin) map[string]any {
	if pl == nil {
		return nil
	}
	render2DFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if len(args) == 0 || !args[0].IsObject() {
			return moejs.Undefined(), errors.New("render.render2D requires a scene spec object")
		}
		raw, err := rt.ToGo(args[0])
		if err != nil {
			return moejs.Undefined(), err
		}
		m, ok := raw.(map[string]any)
		if !ok {
			return moejs.Undefined(), errors.New("render.render2D requires a scene spec object")
		}
		res, err := h.handleRenderHostCall(callCtx, pl, "render.render2D", m)
		if err != nil {
			return moejs.Undefined(), err
		}
		return rt.FromGo(res)
	})

	render3DFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		params := map[string]any{}
		if len(args) > 0 {
			if args[0].IsString() {
				params["filePath"] = strings.TrimSpace(args[0].String())
				if len(args) > 1 && args[1].IsObject() {
					if raw, err := rt.ToGo(args[1]); err == nil {
						if m, ok := raw.(map[string]any); ok {
							for k, v := range m {
								params[k] = v
							}
						}
					}
				}
			} else if args[0].IsObject() {
				if raw, err := rt.ToGo(args[0]); err == nil {
					if m, ok := raw.(map[string]any); ok {
						params = m
					}
				}
			}
		}
		res, err := h.handleRenderHostCall(callCtx, pl, "render.render3D", params)
		if err != nil {
			return moejs.Undefined(), err
		}
		return rt.FromGo(res)
	})

	return map[string]any{
		"render2D": render2DFn,
		"render3D": render3DFn,
	}
}
