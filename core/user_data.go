package core

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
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
	AIImage                *AIImageSettings                `json:"aiImage,omitempty"`
	AIProviders            *AIProviderRegistry             `json:"aiProviders,omitempty"`
	LibraryRegistry        map[string]LibraryRegistryEntry `json:"libraryRegistry,omitempty"`
	CrossLibrary           *CrossLibrarySettings           `json:"crossLibrary,omitempty"`
	UpdatedAt              int64                           `json:"updatedAt"`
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

	bakPath := store.filePath + ".bak"
	if raw, err := os.ReadFile(store.filePath); err == nil {
		var loaded UserData
		if jsonErr := json.Unmarshal(raw, &loaded); jsonErr == nil {
			if loaded.RecentLibraries == nil {
				loaded.RecentLibraries = []string{}
			}
			store.data = loaded
		} else {
			log.Printf("[Core] failed to parse %s: %v", store.filePath, jsonErr)
			corruptPath := fmt.Sprintf("%s.corrupt.%d", store.filePath, time.Now().Unix())
			_ = os.WriteFile(corruptPath, raw, 0644)
			if bakRaw, bakErr := os.ReadFile(bakPath); bakErr == nil {
				var recovered UserData
				if bakJSONErr := json.Unmarshal(bakRaw, &recovered); bakJSONErr == nil {
					if recovered.RecentLibraries == nil {
						recovered.RecentLibraries = []string{}
					}
					store.data = recovered
					log.Printf("[Core] recovered user data from %s", bakPath)
				}
			}
		}
	} else if errors.Is(err, os.ErrNotExist) {
		if bakRaw, bakErr := os.ReadFile(bakPath); bakErr == nil {
			var recovered UserData
			if bakJSONErr := json.Unmarshal(bakRaw, &recovered); bakJSONErr == nil {
				if recovered.RecentLibraries == nil {
					recovered.RecentLibraries = []string{}
				}
				store.data = recovered
				log.Printf("[Core] recovered user data from %s", bakPath)
			}
		}
	} else {
		log.Printf("[Core] failed to read %s: %v", store.filePath, err)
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

	trimmed := strings.TrimSpace(libPath)
	clean := ""
	if trimmed != "" {
		clean = filepath.Clean(trimmed)
	}
	s.data.ActiveLibraryPath = clean
	s.data.UpdatedAt = time.Now().Unix()

	if clean != "" {
		recents := []string{clean}
		seen := map[string]bool{clean: true}
		for _, p := range s.data.RecentLibraries {
			t := strings.TrimSpace(p)
			if t == "" {
				continue
			}
			norm := filepath.Clean(t)
			if seen[norm] || len(recents) >= 10 {
				continue
			}
			seen[norm] = true
			recents = append(recents, norm)
		}
		s.data.RecentLibraries = recents

		if len(s.data.OpenLibraries) <= 1 {
			s.data.OpenLibraries = []string{clean}
		} else {
			open := make([]string, 0, len(s.data.OpenLibraries)+1)
			open = append(open, clean)
			seenOpen := map[string]bool{clean: true}
			for _, p := range s.data.OpenLibraries {
				t := strings.TrimSpace(p)
				if t == "" {
					continue
				}
				norm := filepath.Clean(t)
				if seenOpen[norm] {
					continue
				}
				seenOpen[norm] = true
				open = append(open, norm)
			}
			s.data.OpenLibraries = open
		}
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

	trimmedTarget := strings.TrimSpace(path)
	cleanTarget := filepath.Clean(trimmedTarget)
	matches := func(p string) bool {
		if p == path {
			return true
		}
		if trimmedTarget == "" || cleanTarget == "." {
			return false
		}
		t := strings.TrimSpace(p)
		if t == "" {
			return false
		}
		return filepath.Clean(t) == cleanTarget
	}

	filtered := make([]string, 0, len(s.data.RecentLibraries))
	for _, p := range s.data.RecentLibraries {
		if !matches(p) {
			filtered = append(filtered, p)
		}
	}
	s.data.RecentLibraries = filtered

	if len(s.data.OpenLibraries) > 0 {
		openFiltered := make([]string, 0, len(s.data.OpenLibraries))
		for _, p := range s.data.OpenLibraries {
			if !matches(p) {
				openFiltered = append(openFiltered, p)
			}
		}
		if len(openFiltered) == 0 {
			s.data.OpenLibraries = nil
		} else {
			s.data.OpenLibraries = openFiltered
		}
	}

	if matches(s.data.ActiveLibraryPath) {
		if len(s.data.OpenLibraries) > 0 {
			s.data.ActiveLibraryPath = s.data.OpenLibraries[0]
		} else {
			s.data.ActiveLibraryPath = ""
		}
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

func (s *UserDataStore) GetAIImageSettings() AIImageSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.data.AIImage == nil {
		return DefaultAIImageSettings()
	}
	return NormalizeAIImageSettings(*s.data.AIImage)
}

func (s *UserDataStore) SetAIImageSettings(settings AIImageSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	norm := NormalizeAIImageSettings(settings)
	s.data.AIImage = &norm
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

func (s *UserDataStore) GetAIProviderRegistry() AIProviderRegistry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.data.AIProviders != nil {
		return NormalizeAIProviderRegistry(*s.data.AIProviders)
	}
	if s.data.AIImage != nil {
		return MigrateLegacyAIImageSettings(*s.data.AIImage)
	}
	return DefaultAIProviderRegistry()
}

func (s *UserDataStore) SetAIProviderRegistry(reg AIProviderRegistry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	norm := NormalizeAIProviderRegistry(reg)
	s.data.AIProviders = &norm
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

func (s *UserDataStore) RegisterLibrary(id, name, libPath string) error {
	id = strings.TrimSpace(id)
	libPath = strings.TrimSpace(libPath)
	if id == "" || libPath == "" {
		return nil
	}
	cleanPath := filepath.Clean(libPath)
	cleanName := strings.TrimSpace(name)

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data.LibraryRegistry == nil {
		s.data.LibraryRegistry = make(map[string]LibraryRegistryEntry)
	}
	existing, exists := s.data.LibraryRegistry[id]
	if exists && existing.Path == cleanPath && existing.Name == cleanName {
		return nil
	}
	s.data.LibraryRegistry[id] = LibraryRegistryEntry{
		ID:         id,
		Name:       cleanName,
		Path:       cleanPath,
		LastSeenAt: time.Now().Unix(),
	}
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

func (s *UserDataStore) LookupLibrary(id string) (LibraryRegistryEntry, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return LibraryRegistryEntry{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.data.LibraryRegistry == nil {
		return LibraryRegistryEntry{}, false
	}
	entry, ok := s.data.LibraryRegistry[id]
	return entry, ok
}

func (s *UserDataStore) GetLibraryRegistry() map[string]LibraryRegistryEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]LibraryRegistryEntry, len(s.data.LibraryRegistry))
	for k, v := range s.data.LibraryRegistry {
		out[k] = v
	}
	return out
}

func (s *UserDataStore) GetCrossLibrarySettings() CrossLibrarySettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.data.CrossLibrary == nil {
		return DefaultCrossLibrarySettings()
	}
	return NormalizeCrossLibrarySettings(*s.data.CrossLibrary)
}

func (s *UserDataStore) SetCrossLibrarySettings(settings CrossLibrarySettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	norm := NormalizeCrossLibrarySettings(settings)
	s.data.CrossLibrary = &norm
	s.data.UpdatedAt = time.Now().Unix()
	return s.saveLocked()
}

func (s *UserDataStore) GetFilePath() string {
	return s.filePath
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, 0644); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func (s *UserDataStore) saveLocked() error {
	bytes, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}

	if err := writeFileAtomic(s.filePath, bytes); err != nil {
		return err
	}
	if s.data.ActiveLibraryPath != "" || len(s.data.OpenLibraries) > 0 || len(s.data.RecentLibraries) > 0 {
		_ = writeFileAtomic(s.filePath+".bak", bytes)
	}
	return nil
}
