package nsapp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/plugin"
	sharedtheme "github.com/owocc/bowerbird/shared/theme"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

const maxPluginPreviewAssetBytes = 24 << 20

const pluginAPIFetchShimJS = `(function(){
  if (window.__bowerApiShimInstalled) return;
  window.__bowerApiShimInstalled = true;
  const origFetch = window.fetch.bind(window);
  const pending = new Map();
  let seq = 0;
  window.addEventListener('message', function(ev) {
    let msg = ev && ev.data;
    if (typeof msg === 'string') {
      try { msg = JSON.parse(msg); } catch { return; }
    }
    if (!msg || !msg.__bowerApi || !msg.id) return;
    const entry = pending.get(msg.id);
    if (!entry) return;
    pending.delete(msg.id);
    if (msg.error) {
      entry.reject(new Error(msg.error));
      return;
    }
    const raw = msg.bodyBase64 ? Uint8Array.from(atob(msg.bodyBase64), c => c.charCodeAt(0)) : new Uint8Array(0);
    entry.resolve(new Response(raw, { status: msg.status || 200, headers: msg.headers || {} }));
  });
  window.fetch = async function(input, init) {
    const rawUrl = typeof input === 'string' ? input : (input && input.url) || '';
    const method = ((init && init.method) || (typeof input === 'object' && input && input.method) || 'GET').toUpperCase();
    let parsed;
    try { parsed = new URL(rawUrl, location.href); } catch { return origFetch(input, init); }
    const sameOrigin = parsed.origin === location.origin;
    if (!sameOrigin || !parsed.pathname.startsWith('/_api/') || (method === 'GET' || method === 'HEAD')) {
      return origFetch(input, init);
    }
    if (!window.nsgo || typeof window.nsgo.postMessage !== 'function') {
      return origFetch(input, init);
    }
    let bodyText = '';
    const rawBody = init && init.body;
    if (typeof rawBody === 'string') {
      bodyText = rawBody;
    } else if (rawBody instanceof ArrayBuffer || ArrayBuffer.isView(rawBody)) {
      const view = rawBody instanceof ArrayBuffer ? new Uint8Array(rawBody) : new Uint8Array(rawBody.buffer, rawBody.byteOffset, rawBody.byteLength);
      bodyText = new TextDecoder().decode(view);
    } else if (rawBody != null) {
      bodyText = String(rawBody);
    }
    const headers = {};
    if (init && init.headers) {
      if (init.headers instanceof Headers) {
        init.headers.forEach((v, k) => { headers[k] = v; });
      } else if (Array.isArray(init.headers)) {
        for (const [k, v] of init.headers) headers[k] = String(v);
      } else {
        for (const [k, v] of Object.entries(init.headers)) headers[k] = String(v);
      }
    }
    const id = 'api_' + (++seq);
    return new Promise((resolve, reject) => {
      pending.set(id, { resolve, reject });
      window.nsgo.postMessage(JSON.stringify({
        __bowerApi: true,
        id: id,
        method: method,
        path: parsed.pathname + parsed.search,
        headers: headers,
        body: bodyText
      }));
    });
  };
})();`

type schemeResponseWriter struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func newSchemeResponseWriter() *schemeResponseWriter {
	return &schemeResponseWriter{header: make(http.Header)}
}

func (w *schemeResponseWriter) Header() http.Header {
	return w.header
}

func (w *schemeResponseWriter) WriteHeader(code int) {
	w.status = code
}

func (w *schemeResponseWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.body.Write(p)
}

func (w *schemeResponseWriter) toWebSchemeResponse() *nsgocore.WebSchemeResponse {
	status := w.status
	if status == 0 {
		status = http.StatusOK
	}
	headers := make(map[string]string, len(w.header))
	for k, vals := range w.header {
		if len(vals) > 0 {
			headers[k] = strings.Join(vals, ", ")
		}
	}
	return &nsgocore.WebSchemeResponse{
		Status:  status,
		Headers: headers,
		Body:    w.body.Bytes(),
	}
}

func servePluginSchemeRequest(host *Host, pl *plugin.Plugin, item core.Item, r *nsgocore.WebSchemeRequest) *nsgocore.WebSchemeResponse {
	if r == nil {
		return nil
	}
	return servePluginHTTPRequest(host, pl, item, r.Method, r.URL, r.Headers, nil)
}

func servePluginHTTPRequest(host *Host, pl *plugin.Plugin, item core.Item, method, rawURL string, headers map[string]string, body []byte) *nsgocore.WebSchemeResponse {
	if pl == nil || pl.Dir == "" {
		return nil
	}
	if host != nil && host.pluginHost != nil {
		current, ok := host.pluginHost.Get(pl.Manifest.ID)
		if !ok || !host.pluginHost.IsEnabled(pl.Manifest.ID) || current.Dir != pl.Dir {
			return &nsgocore.WebSchemeResponse{
				Status:  http.StatusForbidden,
				Headers: map[string]string{"Content-Type": "text/plain; charset=utf-8"},
				Body:    []byte("plugin disabled"),
			}
		}
	}
	method = strings.ToUpper(strings.TrimSpace(method))
	if method == "" {
		method = http.MethodGet
	}
	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return &nsgocore.WebSchemeResponse{
			Status:  http.StatusBadRequest,
			Headers: map[string]string{"Content-Type": "text/plain; charset=utf-8"},
			Body:    []byte("invalid request url"),
		}
	}
	var bodyReader io.Reader
	if len(body) > 0 {
		bodyReader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, parsedURL.String(), bodyReader)
	if err != nil {
		return &nsgocore.WebSchemeResponse{
			Status:  http.StatusBadRequest,
			Headers: map[string]string{"Content-Type": "text/plain; charset=utf-8"},
			Body:    []byte("invalid request"),
		}
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := newSchemeResponseWriter()
	if strings.HasPrefix(req.URL.Path, "/_api/") {
		pluginPreviewAPI(host, pl, item).ServeHTTP(w, req)
	} else {
		plugin.UIResourceHandler(pl.Dir).ServeHTTP(w, req)
	}
	return w.toWebSchemeResponse()
}

type pluginAPIBridgeRequest struct {
	BowerAPI bool              `json:"__bowerApi"`
	ID       string            `json:"id"`
	Method   string            `json:"method"`
	Path     string            `json:"path"`
	Headers  map[string]string `json:"headers"`
	Body     string            `json:"body"`
}

func handlePluginAPIBridgeMessage(host *Host, pl *plugin.Plugin, item core.Item, webRef *nsgocore.Ref, raw string) {
	var msg pluginAPIBridgeRequest
	if err := json.Unmarshal([]byte(raw), &msg); err != nil || !msg.BowerAPI || msg.ID == "" {
		return
	}
	go func() {
		resp := servePluginHTTPRequest(host, pl, item, msg.Method, "bowerplugin://localhost"+msg.Path, msg.Headers, []byte(msg.Body))
		reply := map[string]any{
			"__bowerApi": true,
			"id":         msg.ID,
		}
		if resp == nil {
			reply["error"] = "plugin unavailable"
		} else {
			reply["status"] = resp.Status
			reply["headers"] = resp.Headers
			reply["bodyBase64"] = base64.StdEncoding.EncodeToString(resp.Body)
		}
		payload, err := json.Marshal(reply)
		if err != nil {
			return
		}
		if host != nil {
			host.RunOnMain(func() {
				if webRef != nil {
					webRef.PostMessage(string(payload))
				}
			})
		} else if webRef != nil {
			webRef.PostMessage(string(payload))
		}
	}()
}

func pluginPreviewAPI(host *Host, pl *plugin.Plugin, selected core.Item) http.Handler {
	pluginID := pl.Manifest.ID
	canReadSelected := func() bool {
		if host == nil || host.pluginHost == nil {
			return false
		}
		if host.pluginHost.UIGranted(pluginID, "assets.read") {
			return true
		}
		return pl.Manifest.Kind == "preview" && host.pluginHost.IsEnabled(pluginID)
	}
	resolveSelected := func() (*core.Item, bool) {
		if isRemoteAssetURL(selected.FilePath) {
			cp := selected
			return &cp, true
		}
		if host != nil && host.svc != nil && selected.ID != "" {
			if loaded, err := host.svc.GetItem(selected.ID); err == nil && loaded != nil {
				return loaded, true
			}
		}
		if selected.FilePath == "" {
			return nil, false
		}
		cp := selected
		return &cp, true
	}

	mux := http.NewServeMux()
	if host != nil && host.pluginHost != nil {
		mux.Handle("/_api/settings/", host.pluginHost.UISettingsHandler(pluginID))
		mux.Handle("/_api/network", host.pluginHost.UINetworkHandler(pluginID))
		mux.HandleFunc("/_api/storage", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			switch r.Method {
			case http.MethodGet:
				key := strings.TrimSpace(r.URL.Query().Get("key"))
				if key != "" {
					val, ok, err := host.pluginHost.StorageGet(pluginID, key)
					if err != nil {
						http.Error(w, err.Error(), http.StatusBadRequest)
						return
					}
					if !ok {
						_ = json.NewEncoder(w).Encode(map[string]any{"value": nil})
						return
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"value": val})
					return
				}
				prefix := r.URL.Query().Get("prefix")
				if r.URL.Query().Get("keys") == "1" {
					keys, err := host.pluginHost.StorageKeys(pluginID, prefix)
					if err != nil {
						http.Error(w, err.Error(), http.StatusBadRequest)
						return
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"keys": keys})
					return
				}
				all, err := host.pluginHost.StorageGetAll(pluginID, prefix)
				if err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"entries": all})
			case http.MethodPost, http.MethodPut:
				var req struct {
					Key     string            `json:"key"`
					Value   *string           `json:"value"`
					Entries map[string]string `json:"entries"`
				}
				if err := json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&req); err != nil {
					http.Error(w, "invalid json", http.StatusBadRequest)
					return
				}
				if req.Entries != nil {
					if err := host.pluginHost.StorageSetMany(pluginID, req.Entries, nil); err != nil {
						http.Error(w, err.Error(), http.StatusBadRequest)
						return
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
					return
				}
				if req.Value == nil {
					http.Error(w, "value is required", http.StatusBadRequest)
					return
				}
				if err := host.pluginHost.StorageSet(pluginID, req.Key, *req.Value, nil); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
			case http.MethodDelete:
				key := strings.TrimSpace(r.URL.Query().Get("key"))
				if key != "" {
					if err := host.pluginHost.StorageRemove(pluginID, key, nil); err != nil {
						http.Error(w, err.Error(), http.StatusBadRequest)
						return
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
					return
				}
				if err := host.pluginHost.StorageClear(pluginID, r.URL.Query().Get("prefix"), nil); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
			default:
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			}
		})
	}
	mux.HandleFunc("/_api/theme", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		mode, light, dark := resolvePluginThemePayload(host)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"mode":  mode,
			"light": themeToPluginJSON(light, false),
			"dark":  themeToPluginJSON(dark, true),
		})
	})
	mux.HandleFunc("/_api/asset", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !canReadSelected() {
			http.Error(w, "asset read permission denied", http.StatusForbidden)
			return
		}
		item, ok := resolveSelected()
		if !ok || item.FilePath == "" {
			http.Error(w, "asset not found", http.StatusNotFound)
			return
		}
		localPath, cleanup, err := materializeAssetFile(item.FilePath, itemExtension(*item))
		if err != nil {
			http.Error(w, "cannot read asset", http.StatusInternalServerError)
			return
		}
		if cleanup != nil {
			defer cleanup()
		}
		f, err := os.Open(localPath)
		if err != nil {
			http.Error(w, "cannot read asset", http.StatusInternalServerError)
			return
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, maxPluginPreviewAssetBytes+1))
		if err != nil || len(data) > maxPluginPreviewAssetBytes {
			http.Error(w, "asset too large or unreadable", http.StatusRequestEntityTooLarge)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":         item.ID,
			"name":       item.Name,
			"filename":   item.Filename,
			"mimeType":   item.MimeType,
			"bodyBase64": base64.StdEncoding.EncodeToString(data),
		})
	})
	mux.HandleFunc("/_api/asset/raw", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !canReadSelected() {
			http.Error(w, "asset read permission denied", http.StatusForbidden)
			return
		}
		item, ok := resolveSelected()
		if !ok || item.FilePath == "" {
			http.Error(w, "asset not found", http.StatusNotFound)
			return
		}
		localPath, cleanup, err := materializeAssetFile(item.FilePath, itemExtension(*item))
		if err != nil {
			http.Error(w, "cannot read asset", http.StatusInternalServerError)
			return
		}
		if cleanup != nil {
			defer cleanup()
		}
		f, err := os.Open(localPath)
		if err != nil {
			http.Error(w, "cannot read asset", http.StatusInternalServerError)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() {
			http.Error(w, "cannot read asset", http.StatusInternalServerError)
			return
		}
		contentType := item.MimeType
		if contentType == "" {
			contentType = mime.TypeByExtension(filepath.Ext(item.Filename))
		}
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "no-store")
		http.ServeContent(w, r, item.Filename, info.ModTime(), f)
	})
	mux.HandleFunc("/_api/asset/save", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if host == nil || host.pluginHost == nil || !host.pluginHost.UIGranted(pluginID, "assets.write") {
			http.Error(w, "asset write permission denied", http.StatusForbidden)
			return
		}
		if host.svc == nil {
			http.Error(w, "service unavailable", http.StatusServiceUnavailable)
			return
		}
		var req struct {
			Mode       string `json:"mode"`
			Filename   string `json:"filename"`
			BodyBase64 string `json:"bodyBase64"`
			Prompt     string `json:"prompt"`
			Note       string `json:"note"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, maxPluginPreviewAssetBytes*2)).Decode(&req); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		data, err := base64.StdEncoding.DecodeString(req.BodyBase64)
		if err != nil || len(data) == 0 {
			http.Error(w, "invalid bodyBase64", http.StatusBadRequest)
			return
		}
		if len(data) > maxPluginPreviewAssetBytes {
			http.Error(w, "asset too large", http.StatusRequestEntityTooLarge)
			return
		}
		filename := filepath.Base(strings.TrimSpace(req.Filename))
		if filename == "" || filename == "." || filename == ".." {
			filename = "plugin-output.bin"
		}
		mode := strings.ToLower(strings.TrimSpace(req.Mode))
		if mode == "" {
			mode = "create"
		}
		var saved *core.Item
		switch mode {
		case "create":
			saved, err = host.svc.SaveNewItemFromBytes(data, filename, core.ImportItemOptions{
				Prompt: req.Prompt,
				Note:   req.Note,
			})
		case "replace":
			item, ok := resolveSelected()
			if !ok || item.ID == "" {
				http.Error(w, "no selected asset", http.StatusBadRequest)
				return
			}
			ext := strings.TrimPrefix(filepath.Ext(filename), ".")
			saved, err = host.svc.ReplaceItemWithBackup(item.ID, data, core.ReplaceItemOptions{
				Extension: ext,
				Prompt:    req.Prompt,
				Note:      req.Note,
			})
		case "variant", "page":
			item, ok := resolveSelected()
			if !ok || item.ID == "" {
				http.Error(w, "no selected asset", http.StatusBadRequest)
				return
			}
			parentID := item.ID
			if item.VariantOf != "" {
				parentID = item.VariantOf
			}
			saved, err = host.svc.SaveVariantFromBytes(parentID, data, filename, core.ImportItemOptions{
				Prompt: req.Prompt,
				Note:   req.Note,
			})
		default:
			http.Error(w, "unsupported save mode", http.StatusBadRequest)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		host.Post(func() {
			if ws := host.ensureMainWorkspace(); ws != nil {
				ws.RefreshAll()
			}
		})
		savedID := ""
		if saved != nil {
			savedID = saved.ID
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":   true,
			"id":   savedID,
			"item": saved,
		})
	})
	return mux
}

func resolvePluginThemePayload(host *Host) (string, *sharedtheme.Theme, *sharedtheme.Theme) {
	mode := core.ThemeSystem
	var light, dark *sharedtheme.Theme
	if host != nil {
		if host.svc != nil {
			if m := host.svc.GetTheme(); m != "" {
				mode = m
			}
		}
		p := host.PrefsSnapshot()
		if host.themes != nil {
			if t := host.themes.ByID[p.LightTheme]; t != nil {
				light = t
			}
			if t := host.themes.ByID[p.DarkTheme]; t != nil {
				dark = t
			}
		}
	}
	if light == nil {
		light = sharedtheme.Default(sharedtheme.Light)
	}
	if dark == nil {
		dark = sharedtheme.Default(sharedtheme.Dark)
	}
	if host != nil && host.PrefsSnapshot().SystemAccent {
		accent := host.CachedSystemAccent()
		if accent == 0 {
			accent = host.SystemAccentColor(nil)
		}
		if accent != 0 {
			light = light.Clone()
			dark = dark.Clone()
			hex := sharedtheme.FormatColor(accent)
			onHex := sharedtheme.FormatColor(sharedtheme.AccentText(accent))
			light.Colors.Accent = hex
			light.Colors.OnAccent = onHex
			dark.Colors.Accent = hex
			dark.Colors.OnAccent = onHex
		}
	}
	return mode, light, dark
}

func themeToPluginJSON(t *sharedtheme.Theme, isDark bool) map[string]any {
	c := t.Colors
	btnR := t.ButtonRadius()
	pillR := t.Material.PillRadius
	if pillR <= 0 {
		pillR = 6
	}
	menuR := t.Material.MenuRadius
	if menuR <= 0 {
		menuR = 8
	}
	return map[string]any{
		"dark": isDark,
		"colors": map[string]string{
			"bg":       c.Background,
			"sidebar":  c.Sidebar,
			"surface":  c.Surface,
			"surface2": c.SurfaceAlt,
			"text":     c.Text,
			"muted":    c.TextMuted,
			"faint":    c.TextFaint,
			"hairline": c.Border,
			"hover":    c.Hover,
			"press":    c.Pressed,
			"accent":   c.Accent,
			"onAccent": c.OnAccent,
			"danger":   c.Danger,
			"warning":  c.Warning,
			"info":     c.Info,
		},
		"radius": map[string]float32{
			"button": btnR,
			"menu":   menuR,
			"pill":   pillR,
		},
	}
}
