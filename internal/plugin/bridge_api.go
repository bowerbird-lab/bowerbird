package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"bowerbird/core"
	"bowerbird/pkg/mcpserver"

	"github.com/MoeForge/moejs"
)

type LibraryImportRequest struct {
	Base64   string
	Filename string
	Name     string
	Prompt   string
	Note     string
	Tags     []string
}

type LibraryBridge interface {
	ActiveLibraryPath() string
	ListItems(limit, offset int, query string) ([]core.Item, int, error)
	GetItem(id string) (*core.Item, error)
	ImportItem(req LibraryImportRequest) (*core.Item, error)
	ListCanvases() ([]core.CanvasSummary, error)
	GetCanvas(id string) (*core.Canvas, error)
	CreateCanvas(name string, itemIDs []string) (*core.Canvas, error)
	SaveCanvasData(id string, data core.CanvasData) (*core.Canvas, error)
	DeleteCanvas(id string) error
	RenderCanvasHeadless(ctx context.Context, args map[string]any) (*mcpserver.DynamicToolResult, error)
	GetLegacyAIImageSettings() core.AIImageSettings
}

type MLBridge interface {
	Status() core.AISearchStatus
	SelectModel(modelID string) error
	DownloadModel(mirrorURL string) error
	CancelDownload()
	DeleteModel() error
	EnsureLoaded() error
	EmbedText(text string) ([]float32, error)
	EmbedImage(imagePath string) ([]float32, error)
	EmbedComposed(imagePath, text string) ([]float32, error)
}

func (h *Host) SetLibraryBridge(b LibraryBridge) {
	h.bridgeMu.Lock()
	h.libraryBridge = b
	h.bridgeMu.Unlock()
}

func (h *Host) SetMLBridge(b MLBridge) {
	h.bridgeMu.Lock()
	h.mlBridge = b
	h.bridgeMu.Unlock()
}

func (h *Host) currentLibraryBridge() LibraryBridge {
	h.bridgeMu.RLock()
	b := h.libraryBridge
	h.bridgeMu.RUnlock()
	return b
}

func (h *Host) currentMLBridge() MLBridge {
	h.bridgeMu.RLock()
	b := h.mlBridge
	h.bridgeMu.RUnlock()
	return b
}

func (h *Host) activeLibraryPath() string {
	if b := h.currentLibraryBridge(); b != nil {
		return strings.TrimSpace(b.ActiveLibraryPath())
	}
	return ""
}

func (h *Host) buildLibraryBinding(callCtx context.Context, rt *moejs.Runtime, pl *Plugin) map[string]any {
	if pl == nil || !hasAssetPermission(pl.Manifest, "read") {
		return nil
	}
	canWrite := hasAssetPermission(pl.Manifest, "write")
	activePathFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		return moejs.String(h.activeLibraryPath()), nil
	})
	listItemsFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		b := h.currentLibraryBridge()
		if b == nil {
			return rt.FromGo(map[string]any{"items": []any{}, "total": 0})
		}
		limit := 100
		offset := 0
		query := ""
		if len(args) > 0 && args[0].IsObject() {
			if raw, err := rt.ToGo(args[0]); err == nil {
				if m, ok := raw.(map[string]any); ok {
					if v := toInt64(m["limit"]); v > 0 {
						limit = int(v)
					}
					if v := toInt64(m["offset"]); v >= 0 {
						offset = int(v)
					}
					if s, ok := m["query"].(string); ok {
						query = s
					}
				}
			}
		}
		items, total, err := b.ListItems(limit, offset, query)
		if err != nil {
			return moejs.Undefined(), err
		}
		snaps := make([]map[string]any, 0, len(items))
		for _, it := range items {
			snaps = append(snaps, pluginItemSnapshot(it))
		}
		return rt.FromGo(map[string]any{
			"items": snaps,
			"total": total,
		})
	})
	getItemFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		b := h.currentLibraryBridge()
		if b == nil {
			return moejs.Null(), nil
		}
		id := strings.TrimSpace(moejs.Arg(args, 0).String())
		if id == "" {
			return moejs.Null(), nil
		}
		it, err := b.GetItem(id)
		if err != nil || it == nil {
			return moejs.Null(), nil
		}
		return rt.FromGo(pluginItemSnapshot(*it))
	})
	renderCanvasFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		b := h.currentLibraryBridge()
		if b == nil {
			return moejs.Undefined(), errors.New("library bridge unavailable")
		}
		params := map[string]any{}
		if len(args) > 0 && args[0].IsObject() {
			if raw, err := rt.ToGo(args[0]); err == nil {
				if m, ok := raw.(map[string]any); ok {
					params = m
				}
			}
		}
		res, err := b.RenderCanvasHeadless(callCtx, params)
		if err != nil {
			return moejs.Undefined(), err
		}
		return rt.FromGo(res)
	})
	listCanvasesFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		b := h.currentLibraryBridge()
		if b == nil {
			return rt.FromGo([]any{})
		}
		list, err := b.ListCanvases()
		if err != nil {
			return moejs.Undefined(), err
		}
		return rt.FromGo(list)
	})
	getCanvasFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		b := h.currentLibraryBridge()
		if b == nil {
			return moejs.Null(), nil
		}
		c, err := b.GetCanvas(strings.TrimSpace(moejs.Arg(args, 0).String()))
		if err != nil || c == nil {
			return moejs.Null(), nil
		}
		return rt.FromGo(c)
	})
	createCanvasFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if !canWrite {
			return moejs.Undefined(), errors.New("asset write permission denied")
		}
		b := h.currentLibraryBridge()
		if b == nil {
			return moejs.Undefined(), errors.New("library bridge unavailable")
		}
		name := strings.TrimSpace(moejs.Arg(args, 0).String())
		var itemIDs []string
		if len(args) > 1 && args[1].IsObject() {
			if raw, err := rt.ToGo(args[1]); err == nil {
				if list, ok := raw.([]any); ok {
					for _, x := range list {
						if s, ok := x.(string); ok && strings.TrimSpace(s) != "" {
							itemIDs = append(itemIDs, strings.TrimSpace(s))
						}
					}
				}
			}
		}
		c, err := b.CreateCanvas(name, itemIDs)
		if err != nil {
			return moejs.Undefined(), err
		}
		return rt.FromGo(c)
	})

	saveCanvasFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if !canWrite {
			return moejs.Undefined(), errors.New("asset write permission denied")
		}
		b := h.currentLibraryBridge()
		if b == nil {
			return moejs.Undefined(), errors.New("library bridge unavailable")
		}
		id := strings.TrimSpace(moejs.Arg(args, 0).String())
		if id == "" || len(args) < 2 || !args[1].IsObject() {
			return moejs.Undefined(), errors.New("canvas id and data are required")
		}
		raw, err := rt.ToGo(args[1])
		if err != nil {
			return moejs.Undefined(), err
		}
		encoded, err := json.Marshal(raw)
		if err != nil {
			return moejs.Undefined(), err
		}
		var data core.CanvasData
		if err := json.Unmarshal(encoded, &data); err != nil {
			return moejs.Undefined(), err
		}
		c, err := b.SaveCanvasData(id, data)
		if err != nil {
			return moejs.Undefined(), err
		}
		return rt.FromGo(c)
	})
	deleteCanvasFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if !canWrite {
			return moejs.Undefined(), errors.New("asset write permission denied")
		}
		b := h.currentLibraryBridge()
		if b == nil {
			return moejs.Undefined(), errors.New("library bridge unavailable")
		}
		if err := b.DeleteCanvas(strings.TrimSpace(moejs.Arg(args, 0).String())); err != nil {
			return moejs.Undefined(), err
		}
		return moejs.Bool(true), nil
	})
	importItemFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if !canWrite {
			return moejs.Undefined(), errors.New("asset write permission denied")
		}
		b := h.currentLibraryBridge()
		if b == nil {
			return moejs.Undefined(), errors.New("library bridge unavailable")
		}
		if len(args) == 0 || !args[0].IsObject() {
			return moejs.Undefined(), errors.New("importItem requires an options object")
		}
		raw, err := rt.ToGo(args[0])
		if err != nil {
			return moejs.Undefined(), err
		}
		m, ok := raw.(map[string]any)
		if !ok {
			return moejs.Undefined(), errors.New("importItem requires an options object")
		}
		req := LibraryImportRequest{}
		req.Base64, _ = m["base64"].(string)
		req.Filename, _ = m["filename"].(string)
		req.Name, _ = m["name"].(string)
		req.Prompt, _ = m["prompt"].(string)
		req.Note, _ = m["note"].(string)
		if rawTags, ok := m["tags"].([]any); ok {
			for _, t := range rawTags {
				if s, ok := t.(string); ok && strings.TrimSpace(s) != "" {
					req.Tags = append(req.Tags, strings.TrimSpace(s))
				}
			}
		}
		it, err := b.ImportItem(req)
		if err != nil {
			return moejs.Undefined(), err
		}
		return rt.FromGo(pluginItemSnapshot(*it))
	})
	legacyAISettingsFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		b := h.currentLibraryBridge()
		if b == nil {
			return rt.FromGo(map[string]any{})
		}
		return rt.FromGo(b.GetLegacyAIImageSettings())
	})

	return map[string]any{
		"activePath":               activePathFn,
		"listItems":                listItemsFn,
		"getItem":                  getItemFn,
		"importItem":               importItemFn,
		"listCanvases":             listCanvasesFn,
		"getCanvas":                getCanvasFn,
		"createCanvas":             createCanvasFn,
		"saveCanvasData":           saveCanvasFn,
		"deleteCanvas":             deleteCanvasFn,
		"renderCanvasHeadless":     renderCanvasFn,
		"getLegacyAIImageSettings": legacyAISettingsFn,
	}
}

func (h *Host) buildMLBinding(rt *moejs.Runtime, pl *Plugin) map[string]any {
	if pl == nil || !pl.Manifest.Permissions.ML {
		return nil
	}
	statusFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		b := h.currentMLBridge()
		if b == nil {
			return moejs.Undefined(), errors.New("ml bridge unavailable")
		}
		return rt.FromGo(b.Status())
	})
	selectModelFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		b := h.currentMLBridge()
		if b == nil {
			return moejs.Undefined(), errors.New("ml bridge unavailable")
		}
		if err := b.SelectModel(strings.TrimSpace(moejs.Arg(args, 0).String())); err != nil {
			return moejs.Undefined(), err
		}
		return moejs.Bool(true), nil
	})
	downloadModelFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		b := h.currentMLBridge()
		if b == nil {
			return moejs.Undefined(), errors.New("ml bridge unavailable")
		}
		mirror := ""
		if len(args) > 0 && args[0].IsString() {
			mirror = strings.TrimSpace(args[0].String())
		}
		if err := b.DownloadModel(mirror); err != nil {
			return moejs.Undefined(), err
		}
		return moejs.Bool(true), nil
	})
	cancelDownloadFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		if b := h.currentMLBridge(); b != nil {
			b.CancelDownload()
		}
		return moejs.Undefined(), nil
	})
	deleteModelFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		b := h.currentMLBridge()
		if b == nil {
			return moejs.Undefined(), errors.New("ml bridge unavailable")
		}
		if err := b.DeleteModel(); err != nil {
			return moejs.Undefined(), err
		}
		return moejs.Bool(true), nil
	})
	ensureLoadedFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		b := h.currentMLBridge()
		if b == nil {
			return moejs.Undefined(), errors.New("ml bridge unavailable")
		}
		if err := b.EnsureLoaded(); err != nil {
			return moejs.Undefined(), err
		}
		return moejs.Bool(true), nil
	})
	embedTextFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		b := h.currentMLBridge()
		if b == nil {
			return moejs.Undefined(), errors.New("ml bridge unavailable")
		}
		vec, err := b.EmbedText(moejs.Arg(args, 0).String())
		if err != nil {
			return moejs.Undefined(), err
		}
		return rt.FromGo(float32SliceToFloat64(vec))
	})
	embedImageFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		b := h.currentMLBridge()
		if b == nil {
			return moejs.Undefined(), errors.New("ml bridge unavailable")
		}
		vec, err := b.EmbedImage(strings.TrimSpace(moejs.Arg(args, 0).String()))
		if err != nil {
			return moejs.Undefined(), err
		}
		return rt.FromGo(float32SliceToFloat64(vec))
	})
	embedComposedFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		b := h.currentMLBridge()
		if b == nil {
			return moejs.Undefined(), errors.New("ml bridge unavailable")
		}
		vec, err := b.EmbedComposed(strings.TrimSpace(moejs.Arg(args, 0).String()), moejs.Arg(args, 1).String())
		if err != nil {
			return moejs.Undefined(), err
		}
		return rt.FromGo(float32SliceToFloat64(vec))
	})

	return map[string]any{
		"status":         statusFn,
		"selectModel":    selectModelFn,
		"downloadModel":  downloadModelFn,
		"cancelDownload": cancelDownloadFn,
		"deleteModel":    deleteModelFn,
		"ensureLoaded":   ensureLoadedFn,
		"embedText":      embedTextFn,
		"embedImage":     embedImageFn,
		"embedComposed":  embedComposedFn,
	}
}

func float32SliceToFloat64(in []float32) []float64 {
	out := make([]float64, len(in))
	for i, v := range in {
		out[i] = float64(v)
	}
	return out
}
