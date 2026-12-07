package core

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// UserData represents the ultra-thin configuration saved in the user's data directory.
type UserData struct {
	ActiveLibraryPath string   `json:"activeLibraryPath"`
	RecentLibraries   []string `json:"recentLibraries"`
	// Theme is the persisted colour mode: "dark", "light" or "system".
	Theme    string `json:"theme,omitempty"`
	Language string `json:"language,omitempty"`
	// ImportMode controls whether local files are copied or moved into the
	// library: "copy" (default) or "move".
	ImportMode string `json:"importMode,omitempty"`
	// LightweightModeEnabled, when true, destroys webview windows after the
	// main window has been hidden for a minute (or immediately from the tray).
	LightweightModeEnabled bool `json:"lightweightModeEnabled,omitempty"`
	// VibrancyEnabled puts a blurred material behind the window and lets the
	// native UI draw its header without an opaque background. nil means the
	// untouched default: on.
	VibrancyEnabled *bool               `json:"vibrancyEnabled,omitempty"`
	Network         NetworkSettings     `json:"network,omitempty"`
	Mobile          *MobileSettings     `json:"mobile,omitempty"`
	Shortcuts       *ShortcutSettings   `json:"shortcuts,omitempty"`
	Screenshot      *ScreenshotSettings `json:"screenshot,omitempty"`
	DropZone        *DropZoneSettings   `json:"dropZone,omitempty"`
	UpdatedAt       int64               `json:"updatedAt"`
}

// UserDataStore provides thread-safe, atomic persistence for user configuration.
type UserDataStore struct {
	mu       sync.RWMutex
	filePath string
	data     UserData
}

// UserDataDir returns the directory holding this app's state (user_data.json,
// drag-debug.log). BOWERBIRD_USER_DATA_DIR overrides it, which keeps test runs
// and portable installs out of the real user profile.
func UserDataDir() string {
	if dir := os.Getenv("BOWERBIRD_USER_DATA_DIR"); dir != "" {
		return dir
	}
	configDir, err := os.UserConfigDir()
	if err != nil || configDir == "" {
		configDir = os.TempDir()
	}
	return filepath.Join(configDir, "bowerbird")
}

// NewUserDataStore initializes the user data store in the system user data directory.
func NewUserDataStore() (*UserDataStore, error) {
	appDataDir := UserDataDir()
	if err := os.MkdirAll(appDataDir, 0755); err != nil {
		return nil, err
	}

	store := &UserDataStore{
		filePath: filepath.Join(appDataDir, "user_data.json"),
		data: UserData{
			RecentLibraries: []string{},
		},
	}

	// Load existing data if file exists
	if raw, err := os.ReadFile(store.filePath); err == nil {
		var loaded UserData
		if jsonErr := json.Unmarshal(raw, &loaded); jsonErr == nil {
			store.data = loaded
		}
	}

	// Also migrate legacy config.json if present and user_data.json is empty
	legacyPath := filepath.Join(appDataDir, "config.json")
	if store.data.ActiveLibraryPath == "" {
		if raw, err := os.ReadFile(legacyPath); err == nil {
			var legacy struct {
				LastLibraryPath string `json:"lastLibraryPath"`
			}
			if json.Unmarshal(raw, &legacy) == nil && legacy.LastLibraryPath != "" {
				store.data.ActiveLibraryPath = legacy.LastLibraryPath
				store.data.RecentLibraries = append(store.data.RecentLibraries, legacy.LastLibraryPath)
				_ = store.saveLocked()
			}
		}
	}

	return store, nil
}

// GetActiveLibraryPath returns the remembered active library path.
func (s *UserDataStore) GetActiveLibraryPath() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.ActiveLibraryPath
}

// SetActiveLibraryPath updates the remembered active library path and saves atomically.
func (s *UserDataStore) SetActiveLibraryPath(libPath string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.data.ActiveLibraryPath = libPath
	s.data.UpdatedAt = time.Now().Unix()

	if libPath != "" {
		// Add to recent libraries (deduplicated, newest first, max 10)
		recents := []string{libPath}
		for _, p := range s.data.RecentLibraries {
			if p != libPath && len(recents) < 10 {
				recents = append(recents, p)
			}
		}
		s.data.RecentLibraries = recents
	}

	return s.saveLocked()
}

// ClearActiveLibraryPath clears the active library path and saves.
func (s *UserDataStore) ClearActiveLibraryPath() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.data.ActiveLibraryPath = ""
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

// GetRecentLibraries returns recent library paths that still exist on disk.
func (s *UserDataStore) GetRecentLibraries() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var existing []string
	for _, p := range s.data.RecentLibraries {
		if _, err := os.Stat(p); err == nil {
			existing = append(existing, p)
		}
	}
	return existing
}

// RemoveRecentLibrary removes a library path from the recent list and saves atomically.
func (s *UserDataStore) RemoveRecentLibrary(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	filtered := make([]string, 0, len(s.data.RecentLibraries))
	for _, p := range s.data.RecentLibraries {
		if p != path {
			filtered = append(filtered, p)
		}
	}
	s.data.RecentLibraries = filtered
	if s.data.ActiveLibraryPath == path {
		s.data.ActiveLibraryPath = ""
	}
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

// GetTheme returns the persisted colour mode (may be empty on first run).
func (s *UserDataStore) GetTheme() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.Theme
}

// SetTheme persists the colour mode and saves atomically.
func (s *UserDataStore) SetTheme(theme string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.data.Theme = theme
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

// GetLanguage returns the persisted language code (may be empty on first run).
func (s *UserDataStore) GetLanguage() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.Language
}

// SetLanguage persists the language code and saves atomically.
func (s *UserDataStore) SetLanguage(language string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.data.Language = language
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

// GetImportMode returns the persisted import mode ("copy" or "move"),
// defaulting to "copy".
func (s *UserDataStore) GetImportMode() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.data.ImportMode == ImportModeMove {
		return ImportModeMove
	}
	return ImportModeCopy
}

// SetImportMode persists the import mode and saves atomically.
func (s *UserDataStore) SetImportMode(mode string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.data.ImportMode = mode
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

// GetLightweightModeEnabled returns whether idle webviews should be torn down.
func (s *UserDataStore) GetLightweightModeEnabled() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.LightweightModeEnabled
}

// SetLightweightModeEnabled persists the lightweight-mode preference.
func (s *UserDataStore) SetLightweightModeEnabled(enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.data.LightweightModeEnabled = enabled
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

// GetVibrancyEnabled returns whether windows show a blurred material behind a
// transparent page. A preference that was never written defaults to on, so
// the native header material is enabled for new and existing profiles.
func (s *UserDataStore) GetVibrancyEnabled() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.data.VibrancyEnabled == nil {
		return true
	}
	return *s.data.VibrancyEnabled
}

// SetVibrancyEnabled persists the vibrancy preference.
func (s *UserDataStore) SetVibrancyEnabled(enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.data.VibrancyEnabled = &enabled
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

// GetNetworkSettings returns the persisted network/proxy configuration.
func (s *UserDataStore) GetNetworkSettings() NetworkSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	settings := s.data.Network
	if settings.ProxyMode == "" {
		settings.ProxyMode = ProxyModeSystem
	}
	return settings
}

// SetNetworkSettings updates and persists the network/proxy configuration atomically.
func (s *UserDataStore) SetNetworkSettings(settings NetworkSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.data.Network = settings
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

// MobileSettings holds LAN server configuration and authorized tokens.
type MobileSettings struct {
	Enabled         bool               `json:"enabled"`
	Port            int                `json:"port,omitempty"`
	PairingRequired bool               `json:"pairingRequired"`
	Tokens          []MobileTokenEntry `json:"tokens,omitempty"`
	// AllowedNetworks lists the network interfaces (or interface types/IPs)
	// exposed for discovery and pairing QR codes. A nil list means the
	// conservative default (LAN only); an explicit empty list means the user
	// turned every interface off, so it must survive a JSON round trip.
	AllowedNetworks []string `json:"allowedNetworks"`
	// ShareNotifyDisabled turns off desktop notifications when mobile shares
	// are saved. Zero value (false) keeps notifications enabled by default.
	ShareNotifyDisabled bool `json:"shareNotifyDisabled,omitempty"`
	// DeviceID is a persistent unique identifier for this desktop instance so
	// mobile clients can bind multiple IPs to the same desktop device.
	DeviceID string `json:"deviceId,omitempty"`
}

// Token source identifiers for MobileTokenEntry.Source.
const (
	MobileTokenSourcePairing = "pairing"
	MobileTokenSourceAPI     = "api"
)

// MobileTokenEntry represents an authorized client token.
type MobileTokenEntry struct {
	ID         string `json:"id,omitempty"`
	Token      string `json:"token"`
	DeviceName string `json:"deviceName,omitempty"`
	Source     string `json:"source,omitempty"`
	Platform   string `json:"platform,omitempty"`
	DeviceID   string `json:"deviceId,omitempty"`
	CreatedAt  int64  `json:"createdAt"`
	LastUsedAt int64  `json:"lastUsedAt,omitempty"`
}

// GetMobileSettings returns persisted mobile LAN settings or safe defaults.
func (s *UserDataStore) GetMobileSettings() MobileSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.data.Mobile == nil {
		return MobileSettings{
			Enabled:         true,
			Port:            17878,
			PairingRequired: true,
			Tokens:          []MobileTokenEntry{},
		}
	}
	ms := *s.data.Mobile
	if ms.Port <= 0 {
		ms.Port = 17878
	}
	if ms.Tokens == nil {
		ms.Tokens = []MobileTokenEntry{}
	}
	return ms
}

// SetMobileSettings persists mobile server settings.
func (s *UserDataStore) SetMobileSettings(settings MobileSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if settings.Port <= 0 {
		settings.Port = 17878
	}
	if settings.Tokens == nil {
		settings.Tokens = []MobileTokenEntry{}
	}
	if settings.DeviceID == "" && s.data.Mobile != nil {
		settings.DeviceID = s.data.Mobile.DeviceID
	}
	s.data.Mobile = &settings
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

// EnsureMobileDeviceID returns a persistent unique ID for this desktop's mobile server.
func (s *UserDataStore) EnsureMobileDeviceID() string {
	s.mu.RLock()
	if s.data.Mobile != nil && s.data.Mobile.DeviceID != "" {
		id := s.data.Mobile.DeviceID
		s.mu.RUnlock()
		return id
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data.Mobile == nil {
		s.data.Mobile = &MobileSettings{
			Enabled:         true,
			Port:            17878,
			PairingRequired: true,
			Tokens:          []MobileTokenEntry{},
		}
	}
	if s.data.Mobile.DeviceID == "" {
		buf := make([]byte, 16)
		if _, err := rand.Read(buf); err == nil {
			s.data.Mobile.DeviceID = hex.EncodeToString(buf)
			s.data.UpdatedAt = time.Now().Unix()
			_ = s.saveLocked()
		}
	}
	return s.data.Mobile.DeviceID
}

// AddMobileToken stores a new authorized token.
func (s *UserDataStore) AddMobileToken(entry MobileTokenEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data.Mobile == nil {
		s.data.Mobile = &MobileSettings{
			Enabled:         true,
			Port:            17878,
			PairingRequired: true,
			Tokens:          []MobileTokenEntry{},
		}
	}
	// Avoid duplicates
	found := false
	for i, t := range s.data.Mobile.Tokens {
		if t.Token == entry.Token {
			s.data.Mobile.Tokens[i] = entry
			found = true
			break
		}
	}
	if !found {
		if entry.ID == "" {
			entry.ID = newMobileTokenID()
		}
		if entry.Source == "" {
			entry.Source = MobileTokenSourcePairing
		}
		s.data.Mobile.Tokens = append(s.data.Mobile.Tokens, entry)
	}
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

func newMobileTokenID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// ListMobileTokens returns a copy of persisted tokens.
func (s *UserDataStore) ListMobileTokens() []MobileTokenEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.data.Mobile == nil {
		return []MobileTokenEntry{}
	}
	out := make([]MobileTokenEntry, len(s.data.Mobile.Tokens))
	copy(out, s.data.Mobile.Tokens)
	return out
}

// GetMobileTokenByID looks up a token by its public id.
func (s *UserDataStore) GetMobileTokenByID(id string) (MobileTokenEntry, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.data.Mobile == nil || id == "" {
		return MobileTokenEntry{}, false
	}
	for _, t := range s.data.Mobile.Tokens {
		if t.ID == id {
			return t, true
		}
	}
	return MobileTokenEntry{}, false
}

// HasMobileToken checks if the given token is recognized.
func (s *UserDataStore) HasMobileToken(token string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.data.Mobile == nil {
		return false
	}
	for _, t := range s.data.Mobile.Tokens {
		if t.Token == token {
			return true
		}
	}
	return false
}

// TouchMobileToken updates the lastUsedAt timestamp of a token.
func (s *UserDataStore) TouchMobileToken(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data.Mobile == nil {
		return
	}
	for i, t := range s.data.Mobile.Tokens {
		if t.Token == token {
			s.data.Mobile.Tokens[i].LastUsedAt = time.Now().Unix()
			_ = s.saveLocked()
			return
		}
	}
}

// RemoveMobileToken deletes a token.
func (s *UserDataStore) RemoveMobileToken(token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data.Mobile == nil {
		return nil
	}
	newTokens := make([]MobileTokenEntry, 0, len(s.data.Mobile.Tokens))
	for _, t := range s.data.Mobile.Tokens {
		if t.Token != token {
			newTokens = append(newTokens, t)
		}
	}
	s.data.Mobile.Tokens = newTokens
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

func (s *UserDataStore) GetShortcutSettings() ShortcutSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.data.Shortcuts == nil {
		return DefaultShortcutSettings()
	}
	return NormalizeShortcutSettings(*s.data.Shortcuts)
}

func (s *UserDataStore) SetShortcutSettings(settings ShortcutSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	norm := NormalizeShortcutSettings(settings)
	s.data.Shortcuts = &norm
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

func (s *UserDataStore) GetScreenshotSettings() ScreenshotSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.data.Screenshot == nil {
		return DefaultScreenshotSettings()
	}
	return NormalizeScreenshotSettings(*s.data.Screenshot)
}

func (s *UserDataStore) SetScreenshotSettings(settings ScreenshotSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	norm := NormalizeScreenshotSettings(settings)
	s.data.Screenshot = &norm
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

func (s *UserDataStore) GetDropZoneSettings() DropZoneSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.data.DropZone == nil {
		return DefaultDropZoneSettings()
	}
	return NormalizeDropZoneSettings(*s.data.DropZone)
}

func (s *UserDataStore) SetDropZoneSettings(settings DropZoneSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	norm := NormalizeDropZoneSettings(settings)
	s.data.DropZone = &norm
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

// GetFilePath returns the file path of user_data.json.
func (s *UserDataStore) GetFilePath() string {
	return s.filePath
}

func (s *UserDataStore) saveLocked() error {
	bytes, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}

	// Atomic write via temp file
	tmpFile := s.filePath + ".tmp"
	if err := os.WriteFile(tmpFile, bytes, 0644); err != nil {
		return err
	}
	return os.Rename(tmpFile, s.filePath)
}
