package peerserver

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/grandcat/zeroconf"
)

const shareDebounce = 1500 * time.Millisecond

type wsClient struct {
	conn       *websocket.Conn
	send       chan []byte
	token      string
	deviceID   string
	deviceName string
	platform   string
	connected  time.Time
}

// Server handles multi-client LAN/Tailscale HTTP, WebSocket, and mDNS peer endpoints.
type Server struct {
	mu                  sync.RWMutex
	backend             Backend
	listener            net.Listener
	httpServer          *http.Server
	mdnsServer          *zeroconf.Server
	port                int
	running             bool
	pairingCode         string
	legacyPairToken     string
	legacyPairTokenCode string
	codeMu              sync.RWMutex
	clientsMu           sync.Mutex
	clients             map[*wsClient]bool
	urlImporter         func(rawURL, folderID string) ([]ItemDetail, error)

	shareMu           sync.Mutex
	activeShares      int
	shareNotifyCount  int
	shareNotifyFirst  string
	shareNotifyFolder string
	shareNotifyMode   string
	shareNotifyTimer  *time.Timer
}

// New creates a new multi-client peer Server backed by backend.
func New(backend Backend) *Server {
	s := &Server{
		backend: backend,
		port:    17878,
		clients: make(map[*wsClient]bool),
	}
	s.regeneratePairingCodeInternal()
	return s
}

// SetURLImporter registers a custom URL resolver/importer callback for /api/v1/share/text.
func (s *Server) SetURLImporter(fn func(rawURL, folderID string) ([]ItemDetail, error)) {
	s.mu.Lock()
	s.urlImporter = fn
	s.mu.Unlock()
}

// Start launches the HTTP listener and announces mDNS if enabled in settings.
func (s *Server) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.running {
		return nil
	}

	settings := PeerSettings{Enabled: true, Port: 17878, PairingRequired: true}
	if s.backend != nil && s.backend.HasSettings() {
		settings = s.backend.GetPeerSettings()
	}

	if !settings.Enabled {
		log.Printf("[PeerServer] peer server is disabled in settings")
		return nil
	}

	targetPort := settings.Port
	if targetPort <= 0 {
		targetPort = 17878
	}

	listener, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", targetPort))
	if err != nil {
		log.Printf("[PeerServer] port %d busy, falling back to random port: %v", targetPort, err)
		listener, err = net.Listen("tcp", "0.0.0.0:0")
		if err != nil {
			return err
		}
	}

	s.listener = listener
	s.port = listener.Addr().(*net.TCPAddr).Port

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/status", s.handleStatus)
	mux.HandleFunc("/api/v1/pair", s.handlePair)
	mux.HandleFunc("/api/v1/ws", s.handleWebSocket)
	mux.HandleFunc("/ws", s.handleWebSocket)
	mux.HandleFunc("/api/v1/libraries", s.authMiddleware(s.handleLibrariesList))
	mux.HandleFunc("/api/v1/libraries/switch", s.authMiddleware(s.handleLibrarySwitch))
	mux.HandleFunc("/api/v1/upload", s.authMiddleware(s.handleUpload))
	mux.HandleFunc("/api/v1/share/text", s.authMiddleware(s.handleShareText))
	mux.HandleFunc("/api/v1/tags", s.authMiddleware(s.handleTagsList))
	mux.HandleFunc("/api/v1/folders", s.authMiddleware(s.handleFoldersList))
	mux.HandleFunc("/api/v1/colors", s.authMiddleware(s.handleColorsList))
	mux.HandleFunc("/api/v1/items", s.authMiddleware(s.handleItemsList))
	mux.HandleFunc("/api/v1/query", s.authMiddleware(s.handleQuery))
	mux.HandleFunc("/api/v1/stats", s.authMiddleware(s.handleStats))
	mux.HandleFunc("/api/v1/items/collection", s.authMiddleware(s.handleCollectionItems))
	mux.HandleFunc("/api/v1/items/", s.authMiddleware(s.handleItemRoutes))
	mux.HandleFunc("/api/v1/thumbs/", s.authMiddleware(s.handleThumbnail))
	mux.HandleFunc("/api/v1/originals/", s.authMiddleware(s.handleOriginal))

	s.httpServer = &http.Server{
		Handler:      s.corsMiddleware(mux),
		ReadTimeout:  60 * time.Second,
		WriteTimeout: 60 * time.Second,
	}
	s.running = true

	go func() {
		log.Printf("[PeerServer] HTTP server listening on http://0.0.0.0:%d", s.port)
		if serveErr := s.httpServer.Serve(listener); serveErr != nil && !errors.Is(serveErr, net.ErrClosed) && !errors.Is(serveErr, http.ErrServerClosed) {
			log.Printf("[PeerServer] HTTP serve error: %v", serveErr)
		}
	}()

	log.Printf("[PeerServer] pairing code: %s", s.GetPairingCode())
	s.startMDNS(settings.PairingRequired)
	return nil
}

// Stop shuts down the HTTP server, closes WebSocket clients, and deregisters mDNS.
func (s *Server) Stop() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.running {
		return nil
	}

	log.Printf("[PeerServer] stopping peer server...")
	s.stopMDNSInternal()

	s.shareMu.Lock()
	if s.shareNotifyTimer != nil {
		s.shareNotifyTimer.Stop()
		s.shareNotifyTimer = nil
	}
	s.shareMu.Unlock()

	s.clientsMu.Lock()
	for c := range s.clients {
		_ = c.conn.Close(websocket.StatusGoingAway, "server shutting down")
	}
	s.clients = make(map[*wsClient]bool)
	s.clientsMu.Unlock()

	if s.httpServer != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = s.httpServer.Shutdown(ctx)
		cancel()
		s.httpServer = nil
	}
	if s.listener != nil {
		_ = s.listener.Close()
		s.listener = nil
	}

	s.running = false
	return nil
}

// IsRunning reports whether the HTTP listener is currently active.
func (s *Server) IsRunning() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.running
}

// GetPort returns the active listening port.
func (s *Server) GetPort() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.port
}

// GetPairingCode returns the current 6-digit pairing code.
func (s *Server) GetPairingCode() string {
	s.codeMu.RLock()
	defer s.codeMu.RUnlock()
	return s.pairingCode
}

// RegeneratePairingCode generates a fresh 6-digit pairing code.
func (s *Server) RegeneratePairingCode() string {
	s.codeMu.Lock()
	defer s.codeMu.Unlock()
	s.regeneratePairingCodeInternal()
	return s.pairingCode
}

func (s *Server) regeneratePairingCodeInternal() {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		s.pairingCode = fmt.Sprintf("%06d", time.Now().UnixNano()%1000000)
	} else {
		s.pairingCode = fmt.Sprintf("%06d", n.Int64())
	}
	s.legacyPairToken = ""
	s.legacyPairTokenCode = ""
}

// RestartMDNS re-announces the mDNS service with updated network filters.
func (s *Server) RestartMDNS() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.running {
		return
	}
	s.stopMDNSInternal()
	pairingRequired := true
	if s.backend != nil && s.backend.HasSettings() {
		pairingRequired = s.backend.GetPeerSettings().PairingRequired
	}
	s.startMDNS(pairingRequired)
}

func (s *Server) startMDNS(pairingRequired bool) {
	hostname, err := os.Hostname()
	if err != nil || hostname == "" {
		hostname = "Bowerbird"
	}
	instanceName := fmt.Sprintf("Bowerbird (%s)", hostname)
	var allowed []string
	if s.backend != nil && s.backend.HasSettings() {
		allowed = s.backend.GetPeerSettings().AllowedNetworks
	}
	ips := GetFilteredLocalIPs(allowed)
	var ifaces []net.Interface
	if allIfaces, ifErr := net.Interfaces(); ifErr == nil {
		ipSet := make(map[string]bool, len(ips))
		for _, ip := range ips {
			ipSet[ip] = true
		}
		for _, iface := range allIfaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagMulticast == 0 {
				continue
			}
			addrs, aErr := iface.Addrs()
			if aErr != nil {
				continue
			}
			for _, addr := range addrs {
				if ipNet, ok := addr.(*net.IPNet); ok {
					if ip4 := ipNet.IP.To4(); ip4 != nil && ipSet[ip4.String()] {
						ifaces = append(ifaces, iface)
						break
					}
				}
			}
		}
	}

	txtRecords := []string{
		fmt.Sprintf("version=%s", Version),
		fmt.Sprintf("pairing=%v", pairingRequired),
		fmt.Sprintf("platform=%s", runtime.GOOS),
		"app=bowerbird",
	}
	var srv *zeroconf.Server
	if len(ifaces) > 0 {
		srv, err = zeroconf.Register(instanceName, "_bowerbird._tcp", "local.", s.port, txtRecords, ifaces)
	}
	if err != nil || srv == nil {
		srv, err = zeroconf.Register(instanceName, "_bowerbird._tcp", "local.", s.port, txtRecords, nil)
	}
	if err != nil {
		log.Printf("[PeerServer] failed to start mDNS: %v", err)
		return
	}
	s.mdnsServer = srv
}

func (s *Server) stopMDNSInternal() {
	if s.mdnsServer != nil {
		s.mdnsServer.Shutdown()
		s.mdnsServer = nil
	}
}

// Broadcast sends a WebSocket event to all connected clients.
func (s *Server) Broadcast(event string, data any) {
	msg := map[string]any{"event": event}
	if data != nil {
		msg["data"] = data
	}
	payload, err := json.Marshal(msg)
	if err != nil {
		return
	}
	s.clientsMu.Lock()
	for c := range s.clients {
		select {
		case c.send <- payload:
		default:
		}
	}
	s.clientsMu.Unlock()
}

func (s *Server) connectedTokenSet() map[string]bool {
	s.clientsMu.Lock()
	defer s.clientsMu.Unlock()
	connected := make(map[string]bool)
	for c := range s.clients {
		if c.token != "" {
			connected[c.token] = true
		}
	}
	return connected
}

// CloseClientsWithToken notifies and disconnects all WebSocket clients using token.
func (s *Server) CloseClientsWithToken(token string) {
	if token == "" {
		return
	}
	revokedMsg, _ := json.Marshal(map[string]any{"event": "pairing_revoked"})
	s.clientsMu.Lock()
	var targets []*wsClient
	for c := range s.clients {
		if c.token == token {
			targets = append(targets, c)
		}
	}
	s.clientsMu.Unlock()

	for _, c := range targets {
		wCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		_ = c.conn.Write(wCtx, websocket.MessageText, revokedMsg)
		cancel()
		_ = c.conn.Close(websocket.StatusPolicyViolation, "pairing revoked")
	}
}

// ListDevices returns persisted tokens and their live connection status.
func (s *Server) ListDevices() []DeviceInfo {
	if s.backend == nil || !s.backend.HasSettings() {
		return []DeviceInfo{}
	}
	tokens := s.backend.ListTokens()
	connected := s.connectedTokenSet()
	out := make([]DeviceInfo, 0, len(tokens))
	for _, entry := range tokens {
		source := entry.Source
		if source == "" {
			source = "pairing"
		}
		out = append(out, DeviceInfo{
			ID:         entry.ID,
			Name:       entry.Name,
			Source:     source,
			Platform:   entry.Platform,
			DeviceID:   entry.DeviceID,
			CreatedAt:  entry.CreatedAt,
			LastUsedAt: entry.LastUsedAt,
			Connected:  connected[entry.Token],
			TokenHint:  tokenHint(entry.Token),
		})
	}
	return out
}

func tokenHint(token string) string {
	if len(token) <= 8 {
		return token
	}
	return token[:4] + "..." + token[len(token)-4:]
}

func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Bowerbird-Device, X-Device-Name")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) authMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.backend == nil || !s.backend.HasSettings() {
			writeJSONError(w, http.StatusServiceUnavailable, "NOT_INITIALIZED", "server not initialized")
			return
		}
		settings := s.backend.GetPeerSettings()
		if !settings.PairingRequired {
			next(w, r)
			return
		}
		token := extractToken(r)
		if token == "" {
			writeJSONError(w, http.StatusUnauthorized, "UNAUTHORIZED", "missing authentication token")
			return
		}
		if !s.backend.HasToken(token) {
			if issued, ok := s.issueTokenFromLegacyPairingCode(token, r); ok {
				r.Header.Set("Authorization", "Bearer "+issued)
				next(w, r)
				return
			}
			writeJSONError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid or revoked pairing token")
			return
		}
		go s.backend.TouchToken(token)
		next(w, r)
	}
}

func extractToken(r *http.Request) string {
	auth := r.Header.Get("Authorization")
	if strings.HasPrefix(auth, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
	}
	if q := strings.TrimSpace(r.URL.Query().Get("token")); q != "" {
		return q
	}
	return ""
}

func deviceNameFromRequest(r *http.Request) string {
	if name := strings.TrimSpace(r.Header.Get("X-Device-Name")); name != "" {
		return name
	}
	if name := strings.TrimSpace(r.Header.Get("X-Bowerbird-Device")); name != "" {
		return name
	}
	if ua := strings.TrimSpace(r.Header.Get("User-Agent")); ua != "" {
		if len(ua) > 64 {
			return ua[:64]
		}
		return ua
	}
	return "Peer Device"
}

func (s *Server) issueTokenFromLegacyPairingCode(code string, r *http.Request) (string, bool) {
	if s.backend == nil || !s.backend.HasSettings() || code == "" || code != s.GetPairingCode() {
		return "", false
	}
	s.codeMu.Lock()
	defer s.codeMu.Unlock()
	if s.legacyPairToken != "" && s.legacyPairTokenCode == code && s.backend.HasToken(s.legacyPairToken) {
		return s.legacyPairToken, true
	}
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return "", false
	}
	token := hex.EncodeToString(tokenBytes)
	now := time.Now().Unix()
	if err := s.backend.AddToken(TokenEntry{
		Token:      token,
		Name:       deviceNameFromRequest(r),
		Source:     "pairing",
		CreatedAt:  now,
		LastUsedAt: now,
	}); err != nil {
		return "", false
	}
	s.legacyPairToken = token
	s.legacyPairTokenCode = code
	return token, true
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
		return
	}
	var itemCount int64
	name := "Bowerbird"
	pairingRequired := true
	var deviceID string
	var allowed []string

	s.mu.RLock()
	port := s.port
	s.mu.RUnlock()

	if s.backend != nil {
		if libName, count, ok := s.backend.ActiveLibrarySummary(); ok {
			itemCount = count
			if libName != "" {
				name = libName
			}
		}
		if s.backend.HasSettings() {
			settings := s.backend.GetPeerSettings()
			pairingRequired = settings.PairingRequired
			allowed = settings.AllowedNetworks
			if port <= 0 && settings.Port > 0 {
				port = settings.Port
			}
			deviceID = s.backend.EnsureDeviceID()
		}
	}

	writeJSON(w, http.StatusOK, StatusResponse{
		Name:            name,
		Version:         Version,
		ItemCount:       itemCount,
		PairingRequired: pairingRequired,
		Capabilities:    []string{"query"},
		DeviceID:        deviceID,
		Platform:        runtime.GOOS,
		Addresses:       GetFilteredLocalIPs(allowed),
		Port:            port,
	})
}

func (s *Server) handlePair(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
		return
	}
	var req struct {
		Code       string `json:"code"`
		DeviceName string `json:"deviceName"`
		DeviceID   string `json:"deviceId"`
		Platform   string `json:"platform"`
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1024*1024))
	if err == nil && len(body) > 0 {
		_ = json.Unmarshal(body, &req)
	}
	if req.Code == "" {
		req.Code = r.URL.Query().Get("code")
	}
	inputCode := strings.TrimSpace(req.Code)
	activeCode := s.GetPairingCode()
	if inputCode == "" || inputCode != activeCode {
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"error":   "invalid_code",
			"code":    "invalid_code",
			"message": "invalid or expired pairing code",
		})
		return
	}

	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to generate token")
		return
	}
	token := hex.EncodeToString(tokenBytes)

	deviceName := strings.TrimSpace(req.DeviceName)
	if deviceName == "" {
		deviceName = "Peer Device"
	}
	if s.backend != nil && s.backend.HasSettings() {
		now := time.Now().Unix()
		if err := s.backend.AddToken(TokenEntry{
			Token:      token,
			Name:       deviceName,
			Source:     "pairing",
			Platform:   strings.TrimSpace(req.Platform),
			DeviceID:   strings.TrimSpace(req.DeviceID),
			CreatedAt:  now,
			LastUsedAt: now,
		}); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to persist token")
			return
		}
	}
	var selfDeviceID string
	if s.backend != nil && s.backend.HasSettings() {
		selfDeviceID = s.backend.EnsureDeviceID()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "success",
		"code":   "OK",
		"data": map[string]any{
			"token":    token,
			"name":     "Bowerbird",
			"deviceId": selfDeviceID,
		},
	})
}

func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	token := extractToken(r)
	var deviceName, deviceID, plat string
	if s.backend != nil && s.backend.HasSettings() {
		settings := s.backend.GetPeerSettings()
		if settings.PairingRequired {
			if token == "" {
				writeJSONError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized: valid pairing token required")
				return
			}
			if !s.backend.HasToken(token) {
				issued, ok := s.issueTokenFromLegacyPairingCode(token, r)
				if !ok {
					writeJSONError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized: valid pairing token required")
					return
				}
				token = issued
			}
			go s.backend.TouchToken(token)
		}
		for _, entry := range s.backend.ListTokens() {
			if entry.Token == token {
				deviceName = entry.Name
				deviceID = entry.DeviceID
				plat = entry.Platform
				break
			}
		}
	}

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}

	client := &wsClient{
		conn:       conn,
		send:       make(chan []byte, 64),
		token:      token,
		deviceID:   deviceID,
		deviceName: deviceName,
		platform:   plat,
		connected:  time.Now(),
	}
	s.clientsMu.Lock()
	s.clients[client] = true
	s.clientsMu.Unlock()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case msg, ok := <-client.send:
				if !ok {
					return
				}
				wCtx, wCancel := context.WithTimeout(ctx, 5*time.Second)
				err := client.conn.Write(wCtx, websocket.MessageText, msg)
				wCancel()
				if err != nil {
					cancel()
					return
				}
			case <-ticker.C:
				pCtx, pCancel := context.WithTimeout(ctx, 5*time.Second)
				err := client.conn.Ping(pCtx)
				pCancel()
				if err != nil {
					cancel()
					return
				}
			}
		}
	}()

	defer func() {
		s.clientsMu.Lock()
		delete(s.clients, client)
		s.clientsMu.Unlock()
		close(client.send)
		_ = client.conn.Close(websocket.StatusNormalClosure, "disconnect")
	}()

	for {
		_, msg, err := client.conn.Read(ctx)
		if err != nil {
			break
		}
		var req map[string]any
		if json.Unmarshal(msg, &req) == nil && req["type"] == "ping" {
			pong, _ := json.Marshal(map[string]string{"type": "pong"})
			select {
			case client.send <- pong:
			default:
			}
		}
	}
}

func (s *Server) handleLibrariesList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
		return
	}
	libs := []LibraryInfo{}
	if s.backend != nil {
		libs = s.backend.ListLibraries()
	}
	writeJSON(w, http.StatusOK, map[string]any{"libraries": libs})
}

func (s *Server) handleLibrarySwitch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
		return
	}
	var req struct {
		ID   string `json:"id"`
		Path string `json:"path"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_JSON", "invalid request body")
		return
	}
	if s.backend == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "NOT_INITIALIZED", "backend not initialized")
		return
	}
	if err := s.backend.SwitchLibrary(req.ID, req.Path); err != nil {
		writeJSONError(w, http.StatusBadRequest, "SWITCH_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "success"})
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
		return
	}
	if s.backend == nil || !s.backend.HasActiveLibrary() {
		writeJSONError(w, http.StatusServiceUnavailable, "NO_ACTIVE_LIBRARY", "no active library opened")
		return
	}
	folderID := strings.TrimSpace(r.URL.Query().Get("folderId"))
	r.Body = http.MaxBytesReader(w, r.Body, 500<<20)
	mr, err := r.MultipartReader()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_MULTIPART", "invalid multipart request: "+err.Error())
		return
	}
	tempDir, err := os.MkdirTemp("", "bowerbird_upload_*")
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create temporary upload directory")
		return
	}
	defer os.RemoveAll(tempDir)

	var savedPaths []string
	for {
		part, pErr := mr.NextPart()
		if pErr == io.EOF {
			break
		}
		if pErr != nil {
			writeJSONError(w, http.StatusBadRequest, "INVALID_MULTIPART", pErr.Error())
			return
		}
		filename := part.FileName()
		if filename == "" {
			if part.FormName() == "folderId" {
				if raw, readErr := io.ReadAll(io.LimitReader(part, 1024)); readErr == nil {
					if v := strings.TrimSpace(string(raw)); v != "" {
						folderID = v
					}
				}
			}
			_ = part.Close()
			continue
		}
		cleanName := filepath.Base(filepath.Clean(filename))
		if cleanName == "." || cleanName == "/" || strings.Contains(cleanName, "..") {
			_ = part.Close()
			writeJSONError(w, http.StatusBadRequest, "INVALID_FILENAME", "unsafe filename provided")
			return
		}
		destPath := filepath.Join(tempDir, cleanName)
		out, cErr := os.Create(destPath)
		if cErr != nil {
			_ = part.Close()
			writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to save uploaded file")
			return
		}
		_, copyErr := io.Copy(out, part)
		_ = out.Close()
		_ = part.Close()
		if copyErr != nil {
			writeJSONError(w, http.StatusBadRequest, "UPLOAD_FAILED", "file upload interrupted: "+copyErr.Error())
			return
		}
		savedPaths = append(savedPaths, destPath)
	}
	if len(savedPaths) == 0 {
		writeJSONError(w, http.StatusBadRequest, "NO_FILES", "no files found in upload request")
		return
	}

	s.beginShare()
	var sharedItems []ItemDetail
	defer func() { s.finishShare(sharedItems, folderID, "file") }()

	items, importErr := s.backend.ImportFiles(savedPaths, folderID)
	if importErr != nil {
		writeJSONError(w, http.StatusInternalServerError, "IMPORT_FAILED", importErr.Error())
		return
	}
	sharedItems = items
	if len(items) > 0 {
		s.backend.EmitEvent("library-items-upserted", items)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "success",
		"count":  len(items),
		"items":  items,
	})
}

func (s *Server) handleShareText(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
		return
	}
	if s.backend == nil || !s.backend.HasActiveLibrary() {
		writeJSONError(w, http.StatusServiceUnavailable, "NO_ACTIVE_LIBRARY", "no active library opened")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	var req struct {
		Text     string `json:"text"`
		Subject  string `json:"subject,omitempty"`
		FolderID string `json:"folderId,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_JSON", "invalid request body: "+err.Error())
		return
	}
	req.Text = strings.TrimSpace(req.Text)
	req.Subject = strings.TrimSpace(req.Subject)
	req.FolderID = strings.TrimSpace(req.FolderID)
	if req.Text == "" {
		writeJSONError(w, http.StatusBadRequest, "EMPTY_TEXT", "text is required")
		return
	}

	urls := extractURLsFromShareText(req.Text)
	var items []ItemDetail
	mode := "text"
	s.beginShare()
	defer func() { s.finishShare(items, req.FolderID, mode) }()

	if len(urls) > 0 {
		mode = "url"
		s.mu.RLock()
		importer := s.urlImporter
		s.mu.RUnlock()
		if importer == nil {
			writeJSONError(w, http.StatusUnprocessableEntity, "URL_IMPORT_FAILED", "URL importer not configured")
			return
		}
		var firstErr error
		for _, rawURL := range urls {
			imported, err := importer(rawURL, req.FolderID)
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			items = append(items, imported...)
		}
		if len(items) == 0 {
			msg := "URL import failed"
			if firstErr != nil {
				msg = firstErr.Error()
			}
			writeJSONError(w, http.StatusUnprocessableEntity, "URL_IMPORT_FAILED", msg)
			return
		}
	} else {
		tempDir, err := os.MkdirTemp("", "bowerbird_share_text_*")
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create temporary directory")
			return
		}
		defer os.RemoveAll(tempDir)
		name := sanitizeShareTextFilename(req.Subject)
		destPath := filepath.Join(tempDir, name)
		if err := os.WriteFile(destPath, []byte(req.Text), 0o600); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to write shared text")
			return
		}
		imported, err := s.backend.ImportFiles([]string{destPath}, req.FolderID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "IMPORT_FAILED", err.Error())
			return
		}
		items = imported
	}

	if len(items) > 0 {
		s.backend.EmitEvent("library-items-upserted", items)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "success",
		"mode":   mode,
		"count":  len(items),
		"items":  items,
	})
}

func (s *Server) beginShare() {
	s.shareMu.Lock()
	defer s.shareMu.Unlock()
	s.activeShares++
	if s.shareNotifyTimer != nil {
		s.shareNotifyTimer.Stop()
		s.shareNotifyTimer = nil
	}
}

func (s *Server) finishShare(items []ItemDetail, folderID, mode string) {
	s.shareMu.Lock()
	defer s.shareMu.Unlock()
	if s.activeShares > 0 {
		s.activeShares--
	}
	if len(items) > 0 {
		s.shareNotifyCount += len(items)
		if s.shareNotifyFirst == "" {
			s.shareNotifyFirst = items[0].Name
		}
		if folderID != "" {
			s.shareNotifyFolder = folderID
		}
		if mode != "" {
			s.shareNotifyMode = mode
		}
	}
	if s.activeShares == 0 && s.shareNotifyCount > 0 {
		if s.shareNotifyTimer != nil {
			s.shareNotifyTimer.Stop()
		}
		s.shareNotifyTimer = time.AfterFunc(shareDebounce, s.flushShareNotify)
	}
}

func (s *Server) flushShareNotify() {
	s.shareMu.Lock()
	if s.activeShares > 0 || s.shareNotifyCount == 0 {
		s.shareMu.Unlock()
		return
	}
	payload := ShareSavedPayload{
		Count:     s.shareNotifyCount,
		FirstName: s.shareNotifyFirst,
		FolderID:  s.shareNotifyFolder,
		Mode:      s.shareNotifyMode,
	}
	s.shareNotifyCount = 0
	s.shareNotifyFirst = ""
	s.shareNotifyFolder = ""
	s.shareNotifyMode = ""
	s.shareNotifyTimer = nil
	s.shareMu.Unlock()

	if s.backend != nil {
		s.backend.EmitEvent(ShareSavedEvent, payload)
	}
	s.Broadcast("items_updated", map[string]any{
		"action": "mobile_share_saved",
		"count":  payload.Count,
	})
}

func (s *Server) handleItemsList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
		return
	}
	if s.backend == nil || !s.backend.HasActiveLibrary() {
		writeJSONError(w, http.StatusServiceUnavailable, "NO_ACTIVE_LIBRARY", "no active library opened")
		return
	}
	q := r.URL.Query()
	offset := parseBoundedInt(q.Get("offset"), 0, 0, 1000000)
	limit := parseBoundedInt(q.Get("limit"), 60, 1, 200)
	search := strings.TrimSpace(q.Get("q"))
	if search == "" {
		search = strings.TrimSpace(q.Get("search"))
	}
	resp, err := s.backend.LegacyList(LegacyListParams{
		Search:      search,
		Tag:         strings.TrimSpace(q.Get("tag")),
		FolderID:    strings.TrimSpace(q.Get("folderId")),
		Color:       strings.TrimSpace(q.Get("color")),
		Orientation: strings.TrimSpace(q.Get("orientation")),
		Offset:      offset,
		Limit:       limit,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleQuery(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
		return
	}
	if s.backend == nil || !s.backend.HasActiveLibrary() {
		writeJSONError(w, http.StatusServiceUnavailable, "NO_ACTIVE_LIBRARY", "no active library opened")
		return
	}
	var req struct {
		Query  string `json:"query"`
		Sort   string `json:"sort"`
		Offset int    `json:"offset"`
		Limit  int    `json:"limit"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_JSON", "invalid request body")
		return
	}
	if req.Offset < 0 {
		req.Offset = 0
	}
	if req.Limit <= 0 {
		req.Limit = 60
	} else if req.Limit > 500 {
		req.Limit = 500
	}
	if req.Sort != "asc" && req.Sort != "desc" {
		req.Sort = "desc"
	}
	resp, err := s.backend.Query(req.Query, req.Sort, req.Offset, req.Limit)
	if err != nil {
		if errors.Is(err, ErrInvalidQuery) {
			writeJSONError(w, http.StatusBadRequest, "INVALID_QUERY", err.Error())
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
		return
	}
	if s.backend == nil || !s.backend.HasActiveLibrary() {
		writeJSONError(w, http.StatusServiceUnavailable, "NO_ACTIVE_LIBRARY", "no active library opened")
		return
	}
	stats, err := s.backend.Stats()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (s *Server) handleCollectionItems(w http.ResponseWriter, r *http.Request) {
	if s.backend == nil || !s.backend.HasActiveLibrary() {
		writeJSONError(w, http.StatusServiceUnavailable, "NO_ACTIVE_LIBRARY", "no active library opened")
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if r.Method == http.MethodDelete {
		if name != "trash" {
			writeJSONError(w, http.StatusBadRequest, "INVALID_COLLECTION", "only trash collection can be emptied")
			return
		}
		if err := s.backend.EmptyTrash(); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": "success"})
		return
	}
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
		return
	}
	offset := parseBoundedInt(r.URL.Query().Get("offset"), 0, 0, 1000000)
	limit := parseBoundedInt(r.URL.Query().Get("limit"), 60, 1, 500)
	resp, err := s.backend.CollectionItems(name, offset, limit)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "INVALID_COLLECTION", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleTagsList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
		return
	}
	if s.backend == nil || !s.backend.HasActiveLibrary() {
		writeJSONError(w, http.StatusServiceUnavailable, "NO_ACTIVE_LIBRARY", "no active library opened")
		return
	}
	tags, err := s.backend.Tags()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, tags)
}

func (s *Server) handleFoldersList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
		return
	}
	if s.backend == nil || !s.backend.HasActiveLibrary() {
		writeJSONError(w, http.StatusServiceUnavailable, "NO_ACTIVE_LIBRARY", "no active library opened")
		return
	}
	folders, err := s.backend.Folders()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, folders)
}

func (s *Server) handleColorsList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
		return
	}
	if s.backend == nil || !s.backend.HasActiveLibrary() {
		writeJSONError(w, http.StatusServiceUnavailable, "NO_ACTIVE_LIBRARY", "no active library opened")
		return
	}
	colors, err := s.backend.Colors()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, colors)
}

func (s *Server) handleItemRoutes(w http.ResponseWriter, r *http.Request) {
	if s.backend == nil || !s.backend.HasActiveLibrary() {
		writeJSONError(w, http.StatusServiceUnavailable, "NO_ACTIVE_LIBRARY", "no active library opened")
		return
	}
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/v1/items/")
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeJSONError(w, http.StatusBadRequest, "INVALID_ITEM_ID", "item ID is required")
		return
	}
	itemID := parts[0]
	if len(parts) == 2 {
		switch parts[1] {
		case "restore":
			if r.Method != http.MethodPost {
				writeJSONError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
				return
			}
			found, err := s.backend.RestoreItem(itemID)
			if !found {
				writeJSONError(w, http.StatusNotFound, "NOT_FOUND", "item not found")
				return
			}
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"status": "success"})
			return
		case "tags":
			if r.Method != http.MethodPost {
				writeJSONError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
				return
			}
			var req struct {
				Tag string `json:"tag"`
			}
			if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil || strings.TrimSpace(req.Tag) == "" {
				writeJSONError(w, http.StatusBadRequest, "INVALID_TAG", "tag is required")
				return
			}
			found, err := s.backend.AddItemTag(itemID, strings.TrimSpace(req.Tag))
			if !found {
				writeJSONError(w, http.StatusNotFound, "NOT_FOUND", "item not found")
				return
			}
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"status": "success"})
			return
		case "folders":
			if r.Method != http.MethodPost {
				writeJSONError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
				return
			}
			var req struct {
				FolderID string `json:"folderId"`
			}
			if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil || strings.TrimSpace(req.FolderID) == "" {
				writeJSONError(w, http.StatusBadRequest, "INVALID_FOLDER", "folderId is required")
				return
			}
			found, err := s.backend.AddItemFolder(itemID, strings.TrimSpace(req.FolderID))
			if !found {
				writeJSONError(w, http.StatusNotFound, "NOT_FOUND", "item not found")
				return
			}
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"status": "success"})
			return
		}
	}

	switch r.Method {
	case http.MethodGet:
		detail, err := s.backend.ItemDetail(itemID)
		if err != nil || detail == nil {
			writeJSONError(w, http.StatusNotFound, "NOT_FOUND", "item not found")
			return
		}
		writeJSON(w, http.StatusOK, detail)
	case http.MethodDelete:
		status, code, msg := s.backend.DeleteItem(itemID)
		if status != http.StatusOK {
			writeJSONError(w, status, code, msg)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "success",
			"code":   "OK",
			"data": map[string]any{
				"id":      itemID,
				"inTrash": true,
			},
		})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
	}
}

func (s *Server) handleThumbnail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
		return
	}
	if s.backend == nil || !s.backend.HasActiveLibrary() {
		writeJSONError(w, http.StatusServiceUnavailable, "NO_ACTIVE_LIBRARY", "no active library opened")
		return
	}
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/thumbs/"), "/")
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, "INVALID_ITEM_ID", "item ID is required")
		return
	}
	thumbPath, ok := s.backend.ThumbnailPath(id)
	if !ok {
		writeJSONError(w, http.StatusNotFound, "NOT_FOUND", "thumbnail not found")
		return
	}
	http.ServeFile(w, r, thumbPath)
}

func (s *Server) handleOriginal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeJSONError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
		return
	}
	if s.backend == nil || !s.backend.HasActiveLibrary() {
		writeJSONError(w, http.StatusServiceUnavailable, "NO_ACTIVE_LIBRARY", "no active library opened")
		return
	}
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/originals/"), "/")
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, "INVALID_ITEM_ID", "item ID is required")
		return
	}
	filePath, filename, ok := s.backend.OriginalPath(id)
	if !ok {
		writeJSONError(w, http.StatusNotFound, "NOT_FOUND", "original file not found")
		return
	}
	if filename != "" {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, strings.ReplaceAll(filename, `"`, "")))
	}
	http.ServeFile(w, r, filePath)
}

// GetPairingURL returns a bowerbird://pair?data=... URL for QR code pairing.
func (s *Server) GetPairingURL() string {
	s.mu.RLock()
	port := s.port
	running := s.running
	s.mu.RUnlock()

	var allowed []string
	name := "Bowerbird"
	var deviceID string
	if s.backend != nil {
		if libName, _, ok := s.backend.ActiveLibrarySummary(); ok && strings.TrimSpace(libName) != "" {
			name = libName
		}
		if s.backend.HasSettings() {
			settings := s.backend.GetPeerSettings()
			allowed = settings.AllowedNetworks
			if !running && settings.Port > 0 {
				port = settings.Port
			}
			deviceID = s.backend.EnsureDeviceID()
		}
	}
	payload := struct {
		V        int      `json:"v"`
		Name     string   `json:"name"`
		IPs      []string `json:"ips"`
		Port     int      `json:"port"`
		Code     string   `json:"code"`
		DeviceID string   `json:"deviceId,omitempty"`
	}{
		V:        1,
		Name:     name,
		IPs:      GetFilteredLocalIPs(allowed),
		Port:     port,
		Code:     s.GetPairingCode(),
		DeviceID: deviceID,
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("bowerbird://pair?data=%s", url.QueryEscape(string(b)))
}

// GetStatus returns detailed diagnostics and pairing details for the host UI.
func (s *Server) GetStatus() ServerStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()

	enabled := true
	pairedCount := 0
	pairingRequired := true
	port := s.port
	var allowed []string
	if s.backend != nil && s.backend.HasSettings() {
		ms := s.backend.GetPeerSettings()
		enabled = ms.Enabled
		pairedCount = len(s.backend.ListTokens())
		pairingRequired = ms.PairingRequired
		allowed = ms.AllowedNetworks
		if !s.running && ms.Port > 0 {
			port = ms.Port
		}
	}
	var itemCount int64
	if s.backend != nil {
		if _, c, ok := s.backend.ActiveLibrarySummary(); ok {
			itemCount = c
		}
	}
	return ServerStatus{
		Enabled:           enabled,
		Running:           s.running,
		Port:              port,
		PairingCode:       s.GetPairingCode(),
		Addresses:         GetFilteredLocalIPs(allowed),
		PairedDevices:     pairedCount,
		ItemCount:         itemCount,
		PairingRequired:   pairingRequired,
		AllowedNetworks:   allowed,
		AvailableNetworks: GetAvailableNetworkInterfaces(allowed),
		Devices:           s.ListDevices(),
	}
}

func extractURLsFromShareText(text string) []string {
	fields := strings.Fields(text)
	seen := make(map[string]bool)
	var out []string
	for _, f := range fields {
		trimmed := strings.Trim(f, "<>\"'()[]{},.;")
		if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
			if !seen[trimmed] {
				seen[trimmed] = true
				out = append(out, trimmed)
			}
		}
	}
	return out
}

func sanitizeShareTextFilename(subject string) string {
	clean := strings.TrimSpace(subject)
	clean = strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|' {
			return '-'
		}
		return r
	}, clean)
	if clean == "" {
		clean = "shared-note-" + time.Now().Format("20060102-150405")
	}
	if !strings.HasSuffix(strings.ToLower(clean), ".txt") {
		clean += ".txt"
	}
	return clean
}

func parseBoundedInt(raw string, def, minVal, maxVal int) int {
	if raw == "" {
		return def
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	if v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"status":  "error",
		"code":    code,
		"error":   code,
		"message": message,
	})
}
