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

	case "render.render3D", "render.render3DScene":
		render3D := h.currentRender3DSceneFunc()
		if render3D == nil {
			return nil, errors.New("3D headless renderer unavailable")
		}
		sceneRaw := args["scene"]
		if sceneRaw == nil {
			sceneRaw = args
		}
		scene, err := DecodeScene3DData(sceneRaw)
		if err != nil {
			return nil, err
		}
		optMap := args
		if nested, ok := args["options"].(map[string]any); ok {
			optMap = nested
		}
		var opts Render3DThumbnailOptions
		if v, ok := toIntOpt(optMap["width"]); ok {
			opts.Width = v
		}
		if v, ok := toIntOpt(optMap["height"]); ok {
			opts.Height = v
		}
		if v, ok := toFloatOpt(optMap["yaw"]); ok {
			opts.Yaw = &v
		}
		if v, ok := toFloatOpt(optMap["pitch"]); ok {
			opts.Pitch = &v
		}
		if v, ok := toFloatOpt(optMap["distance"]); ok {
			opts.Distance = &v
		}
		if v, ok := optMap["grid"].(bool); ok {
			opts.ShowGrid = &v
		}
		if v, ok := optMap["background"].(string); ok {
			opts.Background = strings.TrimSpace(v)
		}
		if ctx != nil && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		img, err := render3D(scene, opts)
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

	case "media.extractVideoFrame":
		if pl == nil || !hasAssetPermission(pl.Manifest, "read") {
			return nil, errors.New("asset read permission denied")
		}
		filePath, _ := args["filePath"].(string)
		filePath = strings.TrimSpace(filePath)
		if filePath == "" {
			return nil, errors.New("filePath is required")
		}
		if ctx != nil && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		img, vw, vh := core.ExtractNativeVideoFrame(filePath)
		if img == nil {
			return nil, errors.New("unable to extract video frame")
		}
		var buf strings.Builder
		enc := base64.NewEncoder(base64.StdEncoding, &buf)
		if err := png.Encode(enc, img); err != nil {
			return nil, err
		}
		if err := enc.Close(); err != nil {
			return nil, err
		}
		if vw <= 0 || vh <= 0 {
			b := img.Bounds()
			vw, vh = b.Dx(), b.Dy()
		}
		return map[string]any{
			"imageBase64": buf.String(),
			"base64":      buf.String(),
			"mimeType":    "image/png",
			"width":       vw,
			"height":      vh,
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
		if len(args) > 0 && args[0].IsObject() {
			if raw, err := rt.ToGo(args[0]); err == nil {
				if m, ok := raw.(map[string]any); ok {
					if _, hasScene := m["scene"]; hasScene {
						params = m
					} else {
						params["scene"] = m
					}
				}
			}
		}
		if len(args) > 1 && args[1].IsObject() {
			if raw, err := rt.ToGo(args[1]); err == nil {
				if m, ok := raw.(map[string]any); ok {
					params["options"] = m
				}
			}
		}
		res, err := h.handleRenderHostCall(callCtx, pl, "render.render3DScene", params)
		if err != nil {
			return moejs.Undefined(), err
		}
		return rt.FromGo(res)
	})

	return map[string]any{
		"render2D":      render2DFn,
		"render3D":      render3DFn,
		"render3DScene": render3DFn,
	}
}
