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
	if r == nil || pl == nil || pl.Dir == "" {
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
	method := strings.ToUpper(strings.TrimSpace(r.Method))
	if method == "" {
		method = http.MethodGet
	}
	parsedURL, err := url.Parse(r.URL)
	if err != nil {
		return &nsgocore.WebSchemeResponse{
			Status:  http.StatusBadRequest,
			Headers: map[string]string{"Content-Type": "text/plain; charset=utf-8"},
			Body:    []byte("invalid request url"),
		}
	}
	req, err := http.NewRequest(method, parsedURL.String(), nil)
	if err != nil {
		return &nsgocore.WebSchemeResponse{
			Status:  http.StatusBadRequest,
			Headers: map[string]string{"Content-Type": "text/plain; charset=utf-8"},
			Body:    []byte("invalid request"),
		}
	}
	for k, v := range r.Headers {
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

func pluginPreviewAPI(host *Host, pl *plugin.Plugin, selected core.Item) http.Handler {
	pluginID := pl.Manifest.ID
	canReadSelected := func() bool {
		if host == nil || host.pluginHost == nil {
			return false
		}
		if host.pluginHost.UIGranted(pluginID, "assets.read") {
			return true
		}
		// Preview plugins explicitly declared kind:"preview" are granted read-only
		// access to the single previewed item opened by the user.
		return pl.Manifest.Kind == "preview" && host.pluginHost.IsEnabled(pluginID)
	}
	resolveSelected := func() (*core.Item, bool) {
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
		f, err := os.Open(item.FilePath)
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
		f, err := os.Open(item.FilePath)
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
