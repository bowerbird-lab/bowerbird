package core

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
)

type PluginManifest struct {
	ID            string                      `json:"id"`
	Name          string                      `json:"name"`
	Version       string                      `json:"version"`
	MinAppVersion string                      `json:"minAppVersion,omitempty"`
	Kind          string                      `json:"kind,omitempty"`
	Runtime       string                      `json:"runtime,omitempty"`
	Native        string                      `json:"native,omitempty"`
	Preview       PreviewContribution         `json:"preview,omitempty"`
	Main          string                      `json:"main,omitempty"`
	Description   string                      `json:"description,omitempty"`
	Author        string                      `json:"author,omitempty"`
	Priority      int                         `json:"priority,omitempty"`
	Extensions    []string                    `json:"extensions,omitempty"`
	MimePrefixes  []string                    `json:"mimePrefixes,omitempty"`
	SupportsZoom  bool                        `json:"supportsZoom,omitempty"`
	Capabilities  []string                    `json:"capabilities,omitempty"`
	URLPatterns   []string                    `json:"urlPatterns,omitempty"`
	URLHosts      []string                    `json:"urlHosts,omitempty"`
	Permissions   PluginPermissions           `json:"permissions,omitempty"`
	Dependencies  []PluginDependency          `json:"dependencies,omitempty"`
	UI            PluginUI                    `json:"ui,omitempty"`
	MCP           PluginMCP                   `json:"mcp,omitempty"`
	Skills        []PluginSkill               `json:"skills,omitempty"`
	Settings      []PluginSetting             `json:"settings,omitempty"`
	Hooks         []string                    `json:"hooks,omitempty"`
	Icon          string                      `json:"icon,omitempty"`
	FormatIcons   map[string]FormatIconConfig `json:"formatIcons,omitempty"`
	Homepage      string                      `json:"homepage,omitempty"`
	Repository    string                      `json:"repository,omitempty"`
	License       string                      `json:"license,omitempty"`
	DownloadURL   string                      `json:"downloadUrl,omitempty"`
	Builtin       bool                        `json:"builtin,omitempty"`
	Platforms     []string                    `json:"platforms,omitempty"`
	Extra         map[string]any              `json:"-,"`
}

type FormatIconConfig struct {
	Color string `json:"color,omitempty"`
	Icon  string `json:"icon,omitempty"`
}

type PreviewContribution struct {
	Mode         string   `json:"mode,omitempty"`
	Renderer     string   `json:"renderer,omitempty"`
	NativeEntry  string   `json:"nativeEntry,omitempty"`
	Entry        string   `json:"entry,omitempty"`
	Extensions   []string `json:"extensions,omitempty"`
	MimePrefixes []string `json:"mimePrefixes,omitempty"`
	SupportsZoom bool     `json:"supportsZoom,omitempty"`
	Priority     int      `json:"priority,omitempty"`
	Platforms    []string `json:"platforms,omitempty"`
}

type PluginUI struct {
	Panels         []PluginUIEntry         `json:"panels,omitempty"`
	Windows        []PluginUIEntry         `json:"windows,omitempty"`
	Pages          []PluginUIEntry         `json:"pages,omitempty"`
	Settings       *PluginUIEntry          `json:"settings,omitempty"`
	Inspector      []PluginInspectorAction `json:"inspector,omitempty"`
	Rail           []PluginRailAction      `json:"rail,omitempty"`
	Search         []PluginSearchAction    `json:"search,omitempty"`
	PersistActions []string                `json:"persistActions,omitempty"`
}

type PluginInspectorAction struct {
	ID        string `json:"id"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	Window    string `json:"window,omitempty"`
	Icon      string `json:"icon,omitempty"`
	Placement string `json:"placement,omitempty"`
}

type PluginRailAction struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Title  string `json:"title"`
	Window string `json:"window,omitempty"`
	Page   string `json:"page,omitempty"`
	Icon   string `json:"icon,omitempty"`
}

type PluginSearchAction struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Title  string `json:"title"`
	Window string `json:"window,omitempty"`
	Page   string `json:"page,omitempty"`
	Icon   string `json:"icon,omitempty"`
}

type PluginUIEntry struct {
	ID                 string `json:"id"`
	Title              string `json:"title,omitempty"`
	Location           string `json:"location,omitempty"`
	Mode               string `json:"mode,omitempty"`
	NativeEntry        string `json:"nativeEntry,omitempty"`
	Entry              string `json:"entry,omitempty"`
	URL                string `json:"url,omitempty"`
	GPU                bool   `json:"gpu,omitempty"`
	Floating           bool   `json:"floating,omitempty"`
	Sidebar            string `json:"sidebar,omitempty"`
	Inspector          string `json:"inspector,omitempty"`
	InterceptDownloads bool   `json:"interceptDownloads,omitempty"`
}

type PluginDependency struct {
	ID         string `json:"id,omitempty"`
	Capability string `json:"capability,omitempty"`
	Optional   bool   `json:"optional,omitempty"`
}

type PluginPermissions struct {
	Network      []string `json:"network,omitempty"`
	Assets       []string `json:"assets,omitempty"`
	FS           []string `json:"fs,omitempty"`
	SQLite       bool     `json:"sqlite,omitempty"`
	ML           bool     `json:"ml,omitempty"`
	AI           bool     `json:"ai,omitempty"`
	MCP          bool     `json:"mcp,omitempty"`
	Plugins      bool     `json:"plugins,omitempty"`
	Process      []string `json:"process,omitempty"`
	OpenExternal bool     `json:"openExternal,omitempty"`
}

type PluginMCP struct {
	Tools     []PluginMCPTool     `json:"tools,omitempty"`
	Resources []PluginMCPResource `json:"resources,omitempty"`
	Prompts   []PluginMCPPrompt   `json:"prompts,omitempty"`
}

type PluginMCPTool struct {
	Name          string         `json:"name"`
	Title         string         `json:"title,omitempty"`
	Description   string         `json:"description"`
	InputSchema   map[string]any `json:"inputSchema,omitempty"`
	ReadOnly      bool           `json:"readOnly,omitempty"`
	Destructive   bool           `json:"destructive,omitempty"`
	Idempotent    bool           `json:"idempotent,omitempty"`
	RequiresWrite bool           `json:"requiresWrite,omitempty"`
	RequiresTrash bool           `json:"requiresTrash,omitempty"`
}

type PluginMCPResource struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	MIMEType    string `json:"mimeType,omitempty"`
}

type PluginMCPPromptArgument struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
}

type PluginMCPPrompt struct {
	Name        string                    `json:"name"`
	Title       string                    `json:"title,omitempty"`
	Description string                    `json:"description,omitempty"`
	Arguments   []PluginMCPPromptArgument `json:"arguments,omitempty"`
}

type PluginSkill struct {
	ID          string `json:"id,omitempty"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	Path        string `json:"path"`
}

type PluginSettingOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type PluginSetting struct {
	Key         string                `json:"key"`
	Label       string                `json:"label"`
	Section     string                `json:"section,omitempty"`
	Type        string                `json:"type,omitempty"`
	Help        string                `json:"help,omitempty"`
	Placeholder string                `json:"placeholder,omitempty"`
	Default     string                `json:"default,omitempty"`
	Secret      bool                  `json:"secret,omitempty"`
	Options     []PluginSettingOption `json:"options,omitempty"`
	OptionsHook string                `json:"optionsHook,omitempty"`
}

func isValidHexColor(s string) bool {
	if !strings.HasPrefix(s, "#") {
		return false
	}
	hex := s[1:]
	switch len(hex) {
	case 3, 4, 6, 8:
	default:
		return false
	}
	for i := 0; i < len(hex); i++ {
		c := hex[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return false
		}
	}
	return true
}

func CleanRelativePluginPath(raw string) (string, error) {
	cleaned := filepath.Clean(raw)
	if cleaned == "." || strings.HasPrefix(cleaned, "..") || filepath.IsAbs(cleaned) || strings.HasPrefix(cleaned, "/") || strings.HasPrefix(cleaned, "\\") || strings.Contains(raw, "\\") {
		return "", fmt.Errorf("invalid file path %q: path traversal or absolute paths not allowed", raw)
	}
	return filepath.ToSlash(cleaned), nil
}

func NormalizePluginExtensions(list []string) []string {
	out := make([]string, 0, len(list))
	seen := map[string]bool{}
	for _, ext := range list {
		cleaned := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(ext), "."))
		if cleaned == "" || seen[cleaned] {
			continue
		}
		seen[cleaned] = true
		out = append(out, cleaned)
	}
	return out
}

func ValidatePluginManifest(m *PluginManifest) error {
	if m == nil {
		return errors.New("manifest is nil")
	}
	m.ID = strings.TrimSpace(m.ID)
	m.Name = strings.TrimSpace(m.Name)
	m.Version = strings.TrimSpace(m.Version)
	if m.ID == "" || strings.Contains(m.ID, "..") || strings.ContainsAny(m.ID, `/\`) || !validPluginIDRegex.MatchString(m.ID) {
		return errors.New("invalid plugin id")
	}
	if m.Name == "" || m.Version == "" {
		return errors.New("plugin name and version are required")
	}
	if m.Runtime != "" {
		m.Runtime = strings.ToLower(strings.TrimSpace(m.Runtime))
		if m.Runtime != "js" && m.Runtime != "wasm" {
			return fmt.Errorf("invalid plugin runtime %q: must be 'js' or 'wasm'", m.Runtime)
		}
	}
	if m.Main != "" {
		cleanMain, err := CleanRelativePluginPath(m.Main)
		if err != nil {
			return errors.New("plugin main must stay inside its directory")
		}
		m.Main = cleanMain
	}
	if m.Preview.Mode != "" {
		m.Preview.Mode = strings.ToLower(strings.TrimSpace(m.Preview.Mode))
		switch m.Preview.Mode {
		case "auto", "native", "webview":
		default:
			return fmt.Errorf("invalid preview mode %q: must be 'auto', 'native', or 'webview'", m.Preview.Mode)
		}
	}
	if m.Preview.NativeEntry != "" {
		cleanNative, err := CleanRelativePluginPath(m.Preview.NativeEntry)
		if err != nil {
			return fmt.Errorf("plugin preview nativeEntry must stay inside its directory: %q", m.Preview.NativeEntry)
		}
		m.Preview.NativeEntry = cleanNative
	}
	if m.Preview.Entry != "" {
		cleanEntry, err := CleanRelativePluginPath(m.Preview.Entry)
		if err != nil {
			return fmt.Errorf("plugin preview entry must stay inside its directory: %q", m.Preview.Entry)
		}
		m.Preview.Entry = cleanEntry
	}
	for idx, entries := range [][]PluginUIEntry{m.UI.Panels, m.UI.Windows, m.UI.Pages} {
		isWindow := idx == 1
		seen := map[string]bool{}
		for i := range entries {
			entry := &entries[i]
			if entry.ID == "" || strings.ContainsAny(entry.ID, "/\\") || seen[entry.ID] {
				return fmt.Errorf("invalid or duplicate plugin UI id %q", entry.ID)
			}
			seen[entry.ID] = true
			if entry.Mode != "" {
				entry.Mode = strings.ToLower(strings.TrimSpace(entry.Mode))
				switch entry.Mode {
				case "auto", "native", "webview":
				default:
					return fmt.Errorf("invalid plugin UI mode %q for %q", entry.Mode, entry.ID)
				}
			}
			if entry.NativeEntry != "" {
				cleanNative, err := CleanRelativePluginPath(entry.NativeEntry)
				if err != nil {
					return fmt.Errorf("plugin UI nativeEntry must stay inside its directory: %q", entry.NativeEntry)
				}
				entry.NativeEntry = cleanNative
			}
			if entry.URL != "" {
				if !isWindow {
					return fmt.Errorf("plugin UI entry %q cannot use an external url", entry.ID)
				}
				if entry.Entry != "" || entry.NativeEntry != "" {
					return fmt.Errorf("plugin UI window %q cannot specify both entry/nativeEntry and url", entry.ID)
				}
				parsed, err := url.Parse(entry.URL)
				if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil {
					return fmt.Errorf("plugin UI window url must be a valid https URL: %q", entry.URL)
				}
				continue
			}
			if entry.Entry == "" && entry.NativeEntry == "" {
				return fmt.Errorf("plugin UI entry must specify entry or nativeEntry: %q", entry.ID)
			}
			if entry.Entry != "" {
				cleanEntry, err := CleanRelativePluginPath(entry.Entry)
				if err != nil {
					return fmt.Errorf("plugin UI entry must stay inside its directory: %q", entry.Entry)
				}
				entry.Entry = cleanEntry
			}
		}
	}
	if m.UI.Settings != nil {
		entry := m.UI.Settings
		if entry.NativeEntry == "" && entry.Entry == "" {
			return errors.New("plugin UI settings must specify nativeEntry or entry")
		}
		if entry.NativeEntry != "" {
			cleanNative, err := CleanRelativePluginPath(entry.NativeEntry)
			if err != nil {
				return fmt.Errorf("plugin UI settings nativeEntry must stay inside its directory: %q", entry.NativeEntry)
			}
			entry.NativeEntry = cleanNative
		}
		if entry.Entry != "" {
			cleanEntry, err := CleanRelativePluginPath(entry.Entry)
			if err != nil {
				return fmt.Errorf("plugin UI settings entry must stay inside its directory: %q", entry.Entry)
			}
			entry.Entry = cleanEntry
		}
	}
	windowIDs := make(map[string]bool, len(m.UI.Windows))
	for _, window := range m.UI.Windows {
		windowIDs[window.ID] = true
	}
	pageIDs := make(map[string]bool, len(m.UI.Pages))
	for _, page := range m.UI.Pages {
		pageIDs[page.ID] = true
	}
	hasPreview := strings.TrimSpace(m.Native) != "" ||
		strings.TrimSpace(m.Preview.Renderer) != "" ||
		strings.TrimSpace(m.Preview.Entry) != "" ||
		strings.TrimSpace(m.Preview.NativeEntry) != ""
	actionIDs := map[string]bool{}
	for i := range m.UI.Inspector {
		action := &m.UI.Inspector[i]
		action.Placement = strings.ToLower(strings.TrimSpace(action.Placement))
		validPlacement := action.Placement == "" || action.Placement == "footer" || action.Placement == "more"
		validTarget := (action.Type == "window" && windowIDs[action.Window]) || (action.Type == "preview" && hasPreview)
		if action.ID == "" || strings.ContainsAny(action.ID, "/\\") || actionIDs[action.ID] || strings.TrimSpace(action.Title) == "" || !validPlacement || !validTarget {
			return fmt.Errorf("invalid inspector action %q", action.ID)
		}
		if action.Icon != "" {
			cleanIcon, err := CleanRelativePluginPath(action.Icon)
			if err != nil {
				return fmt.Errorf("plugin inspector icon must stay inside its directory: %q", action.Icon)
			}
			action.Icon = cleanIcon
		}
		actionIDs[action.ID] = true
	}
	if len(m.UI.PersistActions) > 0 {
		seenPersist := make(map[string]bool, len(m.UI.PersistActions))
		normalizedPersist := make([]string, 0, len(m.UI.PersistActions))
		for _, raw := range m.UI.PersistActions {
			rule := strings.TrimSpace(raw)
			if rule == "" || strings.ContainsAny(rule, "\x00\r\n\t") {
				return fmt.Errorf("invalid ui.persistActions entry %q", raw)
			}
			if seenPersist[rule] {
				continue
			}
			seenPersist[rule] = true
			normalizedPersist = append(normalizedPersist, rule)
		}
		m.UI.PersistActions = normalizedPersist
	}
	railIDs := map[string]bool{}
	for i := range m.UI.Rail {
		action := &m.UI.Rail[i]
		validTarget := (action.Type == "window" && windowIDs[action.Window]) || (action.Type == "page" && pageIDs[action.Page])
		if action.ID == "" || strings.ContainsAny(action.ID, "/\\") || railIDs[action.ID] || strings.TrimSpace(action.Title) == "" || !validTarget {
			return fmt.Errorf("invalid rail action %q", action.ID)
		}
		if action.Icon != "" {
			cleanIcon, err := CleanRelativePluginPath(action.Icon)
			if err != nil {
				return fmt.Errorf("plugin rail icon must stay inside its directory: %q", action.Icon)
			}
			action.Icon = cleanIcon
		}
		railIDs[action.ID] = true
	}
	searchIDs := map[string]bool{}
	for i := range m.UI.Search {
		action := &m.UI.Search[i]
		validTarget := (action.Type == "window" && windowIDs[action.Window]) || (action.Type == "page" && pageIDs[action.Page]) || action.Type == "aiSearch"
		if action.ID == "" || strings.ContainsAny(action.ID, "/\\") || searchIDs[action.ID] || strings.TrimSpace(action.Title) == "" || !validTarget {
			return fmt.Errorf("invalid search action %q", action.ID)
		}
		if action.Icon != "" {
			cleanIcon, err := CleanRelativePluginPath(action.Icon)
			if err != nil {
				return fmt.Errorf("plugin search icon must stay inside its directory: %q", action.Icon)
			}
			action.Icon = cleanIcon
		}
		searchIDs[action.ID] = true
	}
	if m.Preview.Renderer != "" {
		if m.Native == "" {
			m.Native = strings.TrimSpace(m.Preview.Renderer)
		}
		if len(m.Extensions) == 0 {
			m.Extensions = m.Preview.Extensions
		}
		if len(m.MimePrefixes) == 0 {
			m.MimePrefixes = m.Preview.MimePrefixes
		}
		if !m.SupportsZoom {
			m.SupportsZoom = m.Preview.SupportsZoom
		}
		if m.Priority == 0 {
			m.Priority = m.Preview.Priority
		}
	}
	if m.Native != "" && strings.ContainsAny(m.Native, " /\\") {
		return errors.New("invalid native renderer id")
	}
	if m.Kind == "" {
		if m.Native != "" || m.Preview.Entry != "" || m.Preview.NativeEntry != "" {
			m.Kind = "preview"
		} else {
			m.Kind = "metadata"
		}
	} else {
		switch m.Kind {
		case "preview", "metadata", "resolver", "action":
		default:
			return fmt.Errorf("invalid kind %q: must be 'preview', 'metadata', 'resolver', or 'action'", m.Kind)
		}
	}
	m.Extensions = NormalizePluginExtensions(m.Extensions)
	if len(m.FormatIcons) > 0 {
		normalizedIcons := make(map[string]FormatIconConfig, len(m.FormatIcons))
		for rawKey, cfg := range m.FormatIcons {
			key := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(rawKey), "."))
			if key == "" {
				return errors.New("formatIcons key must not be empty")
			}
			cfg.Color = strings.TrimSpace(cfg.Color)
			cfg.Icon = strings.TrimSpace(cfg.Icon)
			if cfg.Color != "" && !isValidHexColor(cfg.Color) {
				return fmt.Errorf("invalid formatIcons color %q for %q", cfg.Color, rawKey)
			}
			if cfg.Icon != "" {
				if strings.Contains(cfg.Icon, "/") || strings.Contains(cfg.Icon, "\\") || strings.HasSuffix(strings.ToLower(cfg.Icon), ".svg") {
					cleanIcon, err := CleanRelativePluginPath(cfg.Icon)
					if err != nil {
						return fmt.Errorf("formatIcons icon path must stay inside plugin directory: %q", cfg.Icon)
					}
					cfg.Icon = cleanIcon
				} else if strings.Contains(cfg.Icon, "..") {
					return fmt.Errorf("invalid formatIcons icon name %q", cfg.Icon)
				}
			}
			normalizedIcons[key] = cfg
		}
		m.FormatIcons = normalizedIcons
	}
	allowedHooks := map[string]bool{
		"resolveUrl":     true,
		"inspect":        true,
		"actions":        true,
		"runAction":      true,
		"thumbnail":      true,
		"settingOptions": true,
		"mcpTool":        true,
		"mcpResource":    true,
		"mcpPrompt":      true,
		"search":         true,
		"indexItem":      true,
		"service":        true,
		"taskCompleted":  true,
	}
	seenHooks := map[string]bool{}
	normalizedHooks := make([]string, 0, len(m.Hooks))
	for _, raw := range m.Hooks {
		hook := strings.TrimSpace(raw)
		if hook == "" {
			continue
		}
		if !allowedHooks[hook] {
			return fmt.Errorf("unknown plugin hook %q", hook)
		}
		if seenHooks[hook] {
			continue
		}
		seenHooks[hook] = true
		normalizedHooks = append(normalizedHooks, hook)
	}
	m.Hooks = normalizedHooks
	if m.Main == "" && m.Native == "" && m.Preview.Entry == "" && m.Preview.NativeEntry == "" && len(m.UI.Windows) == 0 && len(m.UI.Panels) == 0 && len(m.UI.Pages) == 0 && m.UI.Settings == nil {
		return errors.New("plugin must declare at least one of main, preview.entry, preview.nativeEntry, native, or ui (windows/panels/pages/settings)")
	}
	if m.Main != "" && len(m.Hooks) == 0 {
		return errors.New("JavaScript plugins must declare hooks in plugin.json")
	}
	if m.Main == "" && len(m.Hooks) > 0 {
		return errors.New("native plugins cannot declare JavaScript hooks")
	}
	for _, permission := range m.Permissions.Assets {
		if permission != "read" && permission != "write" {
			return fmt.Errorf("unknown asset permission %q", permission)
		}
	}
	for _, permission := range m.Permissions.FS {
		if permission != "read" && permission != "write" {
			return fmt.Errorf("unknown fs permission %q", permission)
		}
	}
	hasMCPDecl := len(m.MCP.Tools) > 0 || len(m.MCP.Resources) > 0 || len(m.MCP.Prompts) > 0
	if hasMCPDecl && !m.Permissions.MCP {
		return errors.New("plugins declaring mcp tools/resources/prompts must request permissions.mcp")
	}
	if len(m.MCP.Tools) > 0 {
		if m.Main == "" || !seenHooks["mcpTool"] {
			return errors.New("plugins declaring mcp.tools must specify main and the 'mcpTool' hook")
		}
		seenTools := map[string]bool{}
		for i := range m.MCP.Tools {
			tool := &m.MCP.Tools[i]
			tool.Name = strings.TrimSpace(tool.Name)
			tool.Description = strings.TrimSpace(tool.Description)
			if tool.Name == "" || !validPluginIDRegex.MatchString(tool.Name) || strings.Contains(tool.Name, "..") || seenTools[tool.Name] {
				return fmt.Errorf("invalid or duplicate mcp tool name %q", tool.Name)
			}
			if tool.Description == "" {
				return fmt.Errorf("mcp tool %q requires a description", tool.Name)
			}
			seenTools[tool.Name] = true
		}
	}
	if len(m.MCP.Resources) > 0 {
		if m.Main == "" || !seenHooks["mcpResource"] {
			return errors.New("plugins declaring mcp.resources must specify main and the 'mcpResource' hook")
		}
		seenURIs := map[string]bool{}
		for i := range m.MCP.Resources {
			res := &m.MCP.Resources[i]
			res.URI = strings.TrimSpace(res.URI)
			res.Name = strings.TrimSpace(res.Name)
			if res.URI == "" || res.Name == "" || seenURIs[res.URI] {
				return fmt.Errorf("invalid or duplicate mcp resource %q", res.URI)
			}
			seenURIs[res.URI] = true
		}
	}
	if len(m.MCP.Prompts) > 0 {
		if m.Main == "" || !seenHooks["mcpPrompt"] {
			return errors.New("plugins declaring mcp.prompts must specify main and the 'mcpPrompt' hook")
		}
		seenPrompts := map[string]bool{}
		for i := range m.MCP.Prompts {
			pr := &m.MCP.Prompts[i]
			pr.Name = strings.TrimSpace(pr.Name)
			if pr.Name == "" || !validPluginIDRegex.MatchString(pr.Name) || seenPrompts[pr.Name] {
				return fmt.Errorf("invalid or duplicate mcp prompt %q", pr.Name)
			}
			seenPrompts[pr.Name] = true
		}
	}
	if len(m.Skills) > 0 {
		seenSkills := map[string]bool{}
		for i := range m.Skills {
			sk := &m.Skills[i]
			sk.ID = strings.TrimSpace(sk.ID)
			sk.Name = strings.TrimSpace(sk.Name)
			sk.Description = strings.TrimSpace(sk.Description)
			sk.Path = strings.TrimSpace(sk.Path)
			if sk.Path == "" {
				return errors.New("plugin skill path is required")
			}
			cleanPath, err := CleanRelativePluginPath(sk.Path)
			if err != nil {
				return fmt.Errorf("plugin skill path must stay inside its directory: %q", sk.Path)
			}
			sk.Path = cleanPath
			if sk.ID != "" {
				if !validPluginIDRegex.MatchString(sk.ID) || strings.Contains(sk.ID, "..") || seenSkills[sk.ID] {
					return fmt.Errorf("invalid or duplicate plugin skill id %q", sk.ID)
				}
				seenSkills[sk.ID] = true
			}
		}
	}
	for _, host := range m.Permissions.Network {
		host = strings.TrimSpace(host)
		if host == "" {
			return errors.New("empty network permission")
		}
		if host == "*" || strings.Contains(host, "://") || strings.ContainsAny(host, "/\\") {
			return fmt.Errorf("network permission must be a hostname pattern: %q", host)
		}
	}
	for _, process := range m.Permissions.Process {
		process = strings.TrimSpace(process)
		if process == "" {
			return errors.New("empty process permission")
		}
		if process == "*" {
			return errors.New("process permission cannot be a bare wildcard")
		}
	}
	return nil
}
