package plugin

import (
	"context"
	"errors"
	"strings"

	"bowerbird/core"

	"github.com/MoeForge/moejs"
	"github.com/MoeForge/moejs/eventloop"
)

type LibraryImportRequest struct {
	Base64   string
	Bytes    []byte
	Filename string
	Name     string
	Prompt   string
	Note     string
	Source   string
	Tags     []string
}

type LibraryBridge interface {
	ActiveLibraryPath() string
	ListItems(limit, offset int, query string) ([]core.Item, int, error)
	GetItem(id string) (*core.Item, error)
	ImportItem(req LibraryImportRequest) (*core.Item, error)
	CreateItemVersion(itemID string, req LibraryImportRequest) (*core.Item, error)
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

func (h *Host) buildLibraryBinding(callCtx context.Context, rt *moejs.Runtime, loop *eventloop.Loop, pl *Plugin) map[string]any {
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
	getItemsFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		b := h.currentLibraryBridge()
		if b == nil {
			return rt.FromGo(map[string]any{})
		}
		raw, err := rt.ToGo(moejs.Arg(args, 0))
		if err != nil {
			return rt.FromGo(map[string]any{})
		}
		ids := parseStringSlice(raw)
		out := make(map[string]any, len(ids))
		for _, id := range ids {
			if _, seen := out[id]; seen {
				continue
			}
			it, err := b.GetItem(id)
			if err != nil || it == nil {
				continue
			}
			out[id] = pluginItemSnapshot(*it)
		}
		return rt.FromGo(out)
	})
	createItemVersionFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if !canWrite {
			return moejs.Undefined(), errors.New("asset write permission denied")
		}
		b := h.currentLibraryBridge()
		if b == nil {
			return moejs.Undefined(), errors.New("library bridge unavailable")
		}
		if len(args) == 0 || !args[0].IsObject() {
			return moejs.Undefined(), errors.New("createItemVersion requires an options object")
		}
		raw, err := rt.ToGo(args[0])
		if err != nil {
			return moejs.Undefined(), err
		}
		m, ok := raw.(map[string]any)
		if !ok {
			return moejs.Undefined(), errors.New("createItemVersion requires an options object")
		}
		itemID, _ := m["itemId"].(string)
		req := LibraryImportRequest{}
		req.Base64, _ = m["base64"].(string)
		if rawBytes, ok := m["bytes"].([]byte); ok && len(rawBytes) > 0 {
			req.Bytes = rawBytes
		}
		req.Filename, _ = m["filename"].(string)
		req.Name, _ = m["name"].(string)
		req.Prompt, _ = m["prompt"].(string)
		req.Note, _ = m["note"].(string)
		req.Source, _ = m["source"].(string)
		it, err := b.CreateItemVersion(strings.TrimSpace(itemID), req)
		if err != nil {
			return moejs.Undefined(), err
		}
		return rt.FromGo(pluginItemSnapshot(*it))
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
		if rawBytes, ok := m["bytes"].([]byte); ok && len(rawBytes) > 0 {
			req.Bytes = rawBytes
		}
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
	out := map[string]any{
		"activePath":        activePathFn,
		"listItems":         listItemsFn,
		"getItem":           getItemFn,
		"getItems":          getItemsFn,
		"importItem":        importItemFn,
		"createItemVersion": createItemVersionFn,
	}
	if loop != nil {
		out["listItemsAsync"] = moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			p, settle := loop.NewPromise()
			opts := map[string]any{}
			if len(args) > 0 && args[0].IsObject() {
				if raw, err := rt.ToGo(args[0]); err == nil {
					if m, ok := raw.(map[string]any); ok {
						opts = cloneHostArgs(m)
					}
				}
			}
			go func() {
				defer func() {
					if r := recover(); r != nil {
						err := errors.New("library.listItemsAsync panic")
						h.logPlugin("error", pl, "library.listItemsAsync", err.Error(), 0)
						settle(func(*moejs.Runtime) (moejs.Value, error) {
							return moejs.Undefined(), err
						})
					}
				}()
				res, err := h.execLibraryListItems(pl, opts, "library.listItemsAsync")
				if err != nil {
					settle(func(*moejs.Runtime) (moejs.Value, error) {
						return moejs.Undefined(), err
					})
					return
				}
				if rawItems, ok := res["items"].([]core.Item); ok {
					snaps := make([]map[string]any, 0, len(rawItems))
					for _, it := range rawItems {
						snaps = append(snaps, pluginItemSnapshot(it))
					}
					res["items"] = snaps
				}
				settle(func(rt *moejs.Runtime) (moejs.Value, error) {
					return rt.FromGo(res)
				})
			}()
			return p, nil
		})
	}
	return out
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
