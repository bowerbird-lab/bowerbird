package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"bowerbird/pkg/mcpserver"
)

type AssetServer struct {
	port        int
	listener    net.Listener
	manager     *LibraryManager
	mcpServer   *mcpserver.Server
	mcpMu       sync.Mutex
	mcpListener net.Listener
	mcpPort     int
	mcpErr      string
}

func newAssetServer(manager *LibraryManager) *AssetServer {
	s := &AssetServer{manager: manager}
	s.start()
	return s
}

func (s *AssetServer) start() {
	targetPort := 41595
	if envPort := os.Getenv("BOWERBIRD_API_PORT"); envPort != "" {
		if p, parseErr := strconv.Atoi(envPort); parseErr == nil && p > 0 {
			targetPort = p
		}
	}

	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", targetPort))
	if err != nil {
		listener, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			log.Printf("[AssetServer] failed to listen: %v", err)
			return
		}
	}
	s.listener = listener
	s.port = listener.Addr().(*net.TCPAddr).Port

	mux := http.NewServeMux()
	mux.HandleFunc("/asset/item/", s.handleAssetRequest)
	mux.HandleFunc("/asset/download/", s.handleDownloadRequest)
	mux.HandleFunc("/asset/icon/", s.handleSystemIconRequest)
	mux.HandleFunc("/asset/plugins/", s.handlePluginAssetRequest)
	s.registerAPIRoutes(mux)
	s.mcpServer = mcpserver.New(newMCPBackend(s.manager))
	s.mcpServer.SetActivityObserver(func(snap mcpserver.ActivitySnapshot) {
		if s.manager != nil {
			s.manager.emit(MCPActivityChangedEvent, snap)
		}
	})
	mcpHandler := s.mcpServer.HTTPHandler()
	mux.Handle("/mcp", mcpHandler)
	mux.Handle("/mcp/", mcpHandler)

	handler := s.corsMiddleware(mux)

	go func() {
		if serveErr := http.Serve(listener, handler); serveErr != nil && !errors.Is(serveErr, net.ErrClosed) {
			log.Printf("[AssetServer] serve error: %v", serveErr)
		}
	}()
	log.Printf("[AssetServer] running on http://127.0.0.1:%d", s.port)

	mcpSettings := mcpserver.DefaultSettings()
	if s.manager != nil && s.manager.userData != nil {
		mcpSettings = s.manager.userData.GetMCPSettings()
	}
	if err := s.SyncMCPListener(mcpSettings); err != nil {
		log.Printf("[MCPServer] failed to listen on fixed port %d: %v", mcpSettings.Port, err)
	}
}

func resolveMCPListenPort(settings mcpserver.Settings) (int, bool) {
	if envPort := strings.TrimSpace(os.Getenv("BOWERBIRD_MCP_PORT")); envPort != "" {
		if envPort == "0" {
			return 0, true
		}
		if p, err := strconv.Atoi(envPort); err == nil && p >= 1 && p <= 65535 {
			return p, false
		}
	}
	if strings.TrimSpace(os.Getenv("BOWERBIRD_API_PORT")) == "0" {
		return 0, true
	}
	norm := mcpserver.NormalizeSettings(settings)
	return norm.Port, false
}

func (s *AssetServer) SyncMCPListener(settings mcpserver.Settings) error {
	if s == nil {
		return nil
	}
	s.mcpMu.Lock()
	defer s.mcpMu.Unlock()

	if !settings.Enabled {
		if s.mcpListener != nil {
			_ = s.mcpListener.Close()
			s.mcpListener = nil
		}
		s.mcpPort = 0
		s.mcpErr = ""
		return nil
	}

	targetPort, allowEphemeral := resolveMCPListenPort(settings)
	if s.mcpListener != nil {
		if (!allowEphemeral && s.mcpPort == targetPort) || (allowEphemeral && s.mcpPort > 0) {
			s.mcpErr = ""
			return nil
		}
	}

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", targetPort))
	if err != nil {
		if s.mcpListener == nil {
			s.mcpErr = err.Error()
			s.mcpPort = 0
		}
		return err
	}

	if s.mcpListener != nil {
		_ = s.mcpListener.Close()
	}

	s.mcpListener = ln
	s.mcpPort = ln.Addr().(*net.TCPAddr).Port
	s.mcpErr = ""

	mcpMux := http.NewServeMux()
	mcpHandler := s.mcpServer.HTTPHandler()
	mcpMux.Handle("/mcp", mcpHandler)
	mcpMux.Handle("/mcp/", mcpHandler)
	handler := s.corsMiddleware(mcpMux)

	go func(activeLn net.Listener) {
		if serveErr := http.Serve(activeLn, handler); serveErr != nil && !errors.Is(serveErr, net.ErrClosed) {
			log.Printf("[MCPServer] serve error: %v", serveErr)
		}
	}(ln)
	log.Printf("[MCPServer] running on http://127.0.0.1:%d/mcp", s.mcpPort)
	return nil
}

func (s *AssetServer) GetMCPListenerStatus() (port int, running bool, errMsg string) {
	if s == nil {
		return 0, false, ""
	}
	s.mcpMu.Lock()
	defer s.mcpMu.Unlock()
	return s.mcpPort, s.mcpListener != nil, s.mcpErr
}

func (s *AssetServer) GetMCPActivity() mcpserver.ActivitySnapshot {
	if s == nil || s.mcpServer == nil {
		return mcpserver.ActivitySnapshot{}
	}
	return s.mcpServer.ActivitySnapshot()
}

func (s *AssetServer) MCPServer() *mcpserver.Server {
	if s == nil {
		return nil
	}
	return s.mcpServer
}

func (s *AssetServer) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS, HEAD")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Accept, X-Requested-With, Range, Origin, Mcp-Session-Id, Mcp-Protocol-Version, Last-Event-ID, X-MCP-Token")
		w.Header().Set("Access-Control-Expose-Headers", "Content-Length, Content-Range, Accept-Ranges, Content-Type, Mcp-Session-Id")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *AssetServer) Stop() error {
	s.mcpMu.Lock()
	if s.mcpListener != nil {
		_ = s.mcpListener.Close()
		s.mcpListener = nil
		s.mcpPort = 0
	}
	s.mcpMu.Unlock()
	if s.listener != nil {
		return s.listener.Close()
	}
	return nil
}

func (s *AssetServer) getPort() int {
	return s.port
}
func (s *AssetServer) handleAssetRequest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Range, Content-Type, Accept")
	w.Header().Set("Access-Control-Expose-Headers", "Content-Length, Content-Range, Accept-Ranges, Content-Type")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/asset/item/"), "/")
	if len(parts) < 2 {
		http.NotFound(w, r)
		return
	}
	itemID := parts[0]
	assetKind := parts[1]

	activePath := s.manager.GetActiveLibraryPath()
	if activePath == "" && s.manager != nil && s.manager.Pool() != nil {
		if active := s.manager.Pool().AnyActive(); active != nil {
			activePath = active.GetActiveLibraryPath()
		}
	}
	if activePath == "" {
		http.Error(w, "no active library", http.StatusServiceUnavailable)
		return
	}

	item, itemErr := s.resolveItemAcrossManagers(itemID)
	itemDir := filepath.Join(activePath, "items", itemID)
	if itemErr == nil && item != nil && item.ItemPath != "" {
		itemDir = item.ItemPath
	}
	if assetKind == "thumbnail" {
		if r.Method == http.MethodPost {
			var req struct {
				Base64Data string `json:"base64Data"`
				Width      int    `json:"width"`
				Height     int    `json:"height"`
			}
			body, err := io.ReadAll(io.LimitReader(r.Body, 16*1024*1024))
			if err != nil {
				http.Error(w, "failed to read request body", http.StatusBadRequest)
				return
			}
			if err := json.Unmarshal(body, &req); err != nil || strings.TrimSpace(req.Base64Data) == "" {
				http.Error(w, "invalid JSON payload", http.StatusBadRequest)
				return
			}
			updated, err := s.manager.SaveItemThumbnail(itemID, req.Base64Data, req.Width, req.Height)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(updated)
			return
		}
		thumbPath := ResolveThumbnailPath(itemDir)
		if _, err := os.Stat(thumbPath); err != nil {
			if itemErr != nil || item == nil {
				http.NotFound(w, r)
				return
			}
			originalPath := item.FilePath
			if originalPath == "" {
				originalPath = filepath.Join(itemDir, item.Filename)
			}
			if _, statErr := os.Stat(originalPath); statErr != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Cache-Control", "public, max-age=86400")
			http.ServeFile(w, r, originalPath)
			return
		}
		if strings.HasSuffix(thumbPath, ".png") {
			w.Header().Set("Content-Type", "image/png")
		} else {
			w.Header().Set("Content-Type", "image/jpeg")
		}
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		http.ServeFile(w, r, thumbPath)
		return
	}

	if itemErr != nil || item == nil {
		http.NotFound(w, r)
		return
	}
	originalPath := item.FilePath
	if originalPath == "" {
		originalPath = filepath.Join(itemDir, item.Filename)
	}
	if _, statErr := os.Stat(originalPath); statErr != nil {
		http.NotFound(w, r)
		return
	}
	mimeType := item.MimeType
	if mimeType == "" || mimeType == "application/octet-stream" {
		mimeType = DetectMimeType(originalPath, item.Extension)
	}
	if mimeType != "" {
		w.Header().Set("Content-Type", mimeType)
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeFile(w, r, originalPath)
}

func (s *AssetServer) resolveItemAcrossManagers(itemID string) (*Item, error) {
	if s.manager != nil {
		if item, err := s.manager.GetItem(itemID); err == nil && item != nil {
			return item, nil
		}
		if pool := s.manager.Pool(); pool != nil {
			for _, mgr := range pool.ActiveManagers() {
				if mgr == nil || mgr == s.manager {
					continue
				}
				if item, err := mgr.GetItem(itemID); err == nil && item != nil {
					return item, nil
				}
			}
		}
	}
	return nil, os.ErrNotExist
}

func (s *AssetServer) handleDownloadRequest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	itemID := strings.TrimPrefix(r.URL.Path, "/asset/download/")
	activePath := s.manager.GetActiveLibraryPath()
	if activePath == "" && s.manager != nil && s.manager.Pool() != nil {
		if active := s.manager.Pool().AnyActive(); active != nil {
			activePath = active.GetActiveLibraryPath()
		}
	}
	if activePath == "" {
		http.Error(w, "no active library", http.StatusServiceUnavailable)
		return
	}

	item, err := s.resolveItemAcrossManagers(itemID)
	if err != nil || item == nil {
		http.NotFound(w, r)
		return
	}

	originalPath := item.FilePath
	if originalPath == "" {
		originalPath = filepath.Join(activePath, "items", item.ID, item.Filename)
	}
	if _, statErr := os.Stat(originalPath); statErr != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, item.Filename))
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeFile(w, r, originalPath)
}

func (s *AssetServer) handleSystemIconRequest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	ext := strings.TrimPrefix(r.URL.Path, "/asset/icon/")
	ext = strings.TrimPrefix(ext, ".")
	if ext == "" {
		http.NotFound(w, r)
		return
	}

	filePath := r.URL.Query().Get("path")
	pngBytes := GetSystemFileIconPNG(ext, filePath)
	if len(pngBytes) == 0 {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(pngBytes)
}

func (s *AssetServer) handlePluginAssetRequest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "*")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	rel := strings.TrimPrefix(r.URL.Path, "/asset/plugins/")
	rel = strings.TrimPrefix(rel, "/")
	parts := strings.SplitN(rel, "/", 2)
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		http.Error(w, "invalid plugin asset path", http.StatusBadRequest)
		return
	}

	pluginID := parts[0]
	filePath := parts[1]

	if strings.Contains(pluginID, "..") || strings.Contains(pluginID, "/") || strings.Contains(pluginID, "\\") {
		http.Error(w, "invalid plugin id", http.StatusBadRequest)
		return
	}

	cleanFile := filepath.Clean(filePath)
	if strings.HasPrefix(cleanFile, "..") || filepath.IsAbs(cleanFile) || strings.HasPrefix(cleanFile, "/") || strings.HasPrefix(cleanFile, "\\") {
		http.Error(w, "invalid file path", http.StatusBadRequest)
		return
	}

	var baseDir string
	if s.manager != nil && s.manager.GetPluginManager() != nil {
		baseDir = s.manager.GetPluginManager().GetBaseDir()
	} else {
		baseDir = filepath.Join(UserDataDir(), "plugins")
	}

	fullPath := filepath.Join(baseDir, pluginID, filepath.FromSlash(cleanFile))
	expectedPrefix := filepath.Join(baseDir, pluginID)
	if !strings.HasPrefix(fullPath, expectedPrefix) {
		http.Error(w, "forbidden path traversal", http.StatusForbidden)
		return
	}

	info, err := os.Stat(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if info.IsDir() {
		http.Error(w, "cannot serve directory", http.StatusForbidden)
		return
	}

	ext := strings.ToLower(filepath.Ext(fullPath))
	var contentType string
	switch ext {
	case ".js", ".mjs":
		contentType = "application/javascript; charset=utf-8"
	case ".css":
		contentType = "text/css; charset=utf-8"
	case ".json":
		contentType = "application/json; charset=utf-8"
	case ".svg":
		contentType = "image/svg+xml"
	case ".png":
		contentType = "image/png"
	case ".jpg", ".jpeg":
		contentType = "image/jpeg"
	case ".webp":
		contentType = "image/webp"
	case ".gif":
		contentType = "image/gif"
	case ".woff2":
		contentType = "font/woff2"
	case ".woff":
		contentType = "font/woff"
	case ".ttf":
		contentType = "font/ttf"
	case ".html", ".htm":
		contentType = "text/html; charset=utf-8"
	default:
		contentType = mime.TypeByExtension(ext)
		if contentType == "" {
			contentType = "application/octet-stream"
		}
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-cache")

	file, err := os.Open(fullPath)
	if err != nil {
		http.Error(w, "failed to open file", http.StatusInternalServerError)
		return
	}
	defer file.Close()

	http.ServeContent(w, r, filepath.Base(fullPath), info.ModTime(), file)
}
