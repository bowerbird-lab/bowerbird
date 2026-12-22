package core

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"bowerbird/pkg/mcpserver"
)

type MCPSettings = mcpserver.Settings

type UserData struct {
	ActiveLibraryPath      string              `json:"activeLibraryPath"`
	OpenLibraries          []string            `json:"openLibraries,omitempty"`
	RecentLibraries        []string            `json:"recentLibraries"`
	Theme                  string              `json:"theme,omitempty"`
	Language               string              `json:"language,omitempty"`
	ImportMode             string              `json:"importMode,omitempty"`
	AIModelID              string              `json:"aiModelId,omitempty"`
	AIModelDir             string              `json:"aiModelDir,omitempty"`
	AIIndexConcurrency     int                 `json:"aiIndexConcurrency,omitempty"`
	LightweightModeEnabled bool                `json:"lightweightModeEnabled,omitempty"`
	RestoreLastWindows     bool                `json:"restoreLastWindows,omitempty"`
	VibrancyEnabled        *bool               `json:"vibrancyEnabled,omitempty"`
	Network                NetworkSettings     `json:"network,omitempty"`
	Mobile                 *MobileSettings     `json:"mobile,omitempty"`
	MCP                    *MCPSettings        `json:"mcp,omitempty"`
	Shortcuts              *ShortcutSettings   `json:"shortcuts,omitempty"`
	Screenshot             *ScreenshotSettings `json:"screenshot,omitempty"`
	DropZone               *DropZoneSettings   `json:"dropZone,omitempty"`
	UpdatedAt              int64               `json:"updatedAt"`
}

type UserDataStore struct {
	mu       sync.RWMutex
	filePath string
	data     UserData
}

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

	if raw, err := os.ReadFile(store.filePath); err == nil {
		var loaded UserData
		if jsonErr := json.Unmarshal(raw, &loaded); jsonErr == nil {
			store.data = loaded
		}
	}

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

func (s *UserDataStore) GetActiveLibraryPath() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.ActiveLibraryPath
}

func (s *UserDataStore) SetActiveLibraryPath(libPath string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.data.ActiveLibraryPath = libPath
	s.data.UpdatedAt = time.Now().Unix()

	if libPath != "" {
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

func (s *UserDataStore) ClearActiveLibraryPath() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.data.ActiveLibraryPath = ""
	s.data.OpenLibraries = nil
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

func (s *UserDataStore) GetOpenLibraries() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]string, len(s.data.OpenLibraries))
	copy(out, s.data.OpenLibraries)
	return out
}

func (s *UserDataStore) SetOpenLibraries(paths []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	cleaned := make([]string, 0, len(paths))
	seen := make(map[string]bool, len(paths))
	for _, p := range paths {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			continue
		}
		norm := filepath.Clean(trimmed)
		if seen[norm] {
			continue
		}
		seen[norm] = true
		cleaned = append(cleaned, norm)
	}
	s.data.OpenLibraries = cleaned
	if len(cleaned) > 0 {
		s.data.ActiveLibraryPath = cleaned[0]
	} else {
		s.data.ActiveLibraryPath = ""
	}
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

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

func (s *UserDataStore) GetTheme() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.Theme
}

func (s *UserDataStore) GetAIModelID() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.AIModelID
}

func (s *UserDataStore) SetAIModelID(modelID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.AIModelID = modelID
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

func (s *UserDataStore) GetAIModelDir() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.AIModelDir
}

func (s *UserDataStore) SetAIModelDir(dir string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.AIModelDir = dir
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

func (s *UserDataStore) GetAIIndexConcurrency() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.AIIndexConcurrency
}

func (s *UserDataStore) SetAIIndexConcurrency(n int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.AIIndexConcurrency = n
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

func (s *UserDataStore) SetTheme(theme string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.data.Theme = theme
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

func (s *UserDataStore) GetLanguage() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.Language
}

func (s *UserDataStore) SetLanguage(language string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.data.Language = language
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

func (s *UserDataStore) GetImportMode() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.data.ImportMode == ImportModeMove {
		return ImportModeMove
	}
	return ImportModeCopy
}

func (s *UserDataStore) SetImportMode(mode string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.data.ImportMode = mode
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

func (s *UserDataStore) GetLightweightModeEnabled() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.LightweightModeEnabled
}

func (s *UserDataStore) SetLightweightModeEnabled(enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.data.LightweightModeEnabled = enabled
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

func (s *UserDataStore) GetRestoreLastWindows() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.RestoreLastWindows
}

func (s *UserDataStore) SetRestoreLastWindows(enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.data.RestoreLastWindows = enabled
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

func (s *UserDataStore) GetVibrancyEnabled() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.data.VibrancyEnabled == nil {
		return true
	}
	return *s.data.VibrancyEnabled
}

func (s *UserDataStore) SetVibrancyEnabled(enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.data.VibrancyEnabled = &enabled
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

func (s *UserDataStore) GetNetworkSettings() NetworkSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	settings := s.data.Network
	if settings.ProxyMode == "" {
		settings.ProxyMode = ProxyModeSystem
	}
	return settings
}

func (s *UserDataStore) SetNetworkSettings(settings NetworkSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.data.Network = settings
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

type MobileSettings struct {
	Enabled             bool               `json:"enabled"`
	Port                int                `json:"port,omitempty"`
	PairingRequired     bool               `json:"pairingRequired"`
	Tokens              []MobileTokenEntry `json:"tokens,omitempty"`
	AllowedNetworks     []string           `json:"allowedNetworks"`
	ShareNotifyDisabled bool               `json:"shareNotifyDisabled,omitempty"`
	DeviceID            string             `json:"deviceId,omitempty"`
}

const (
	MobileTokenSourcePairing = "pairing"
	MobileTokenSourceAPI     = "api"
)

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

func (s *UserDataStore) GetMCPSettings() MCPSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.data.MCP == nil {
		return mcpserver.DefaultSettings()
	}
	return mcpserver.NormalizeSettings(*s.data.MCP)
}

func (s *UserDataStore) SetMCPSettings(settings MCPSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := mcpserver.NormalizeSettings(settings)
	s.data.MCP = &cp
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

func (s *UserDataStore) GetFilePath() string {
	return s.filePath
}

func (s *UserDataStore) saveLocked() error {
	bytes, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}

	tmpFile := s.filePath + ".tmp"
	if err := os.WriteFile(tmpFile, bytes, 0644); err != nil {
		return err
	}
	return os.Rename(tmpFile, s.filePath)
}
