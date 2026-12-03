package drag

import (
	"net/url"
	"path/filepath"
	"strings"
)

// NormalizeDropPath turns a shell drop path or file:// URI into a cleaned
// local filesystem path. Non-file URLs return "".
func NormalizeDropPath(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.Contains(raw, "://") || strings.HasPrefix(strings.ToLower(raw), "file:") {
		u, err := url.Parse(raw)
		if err != nil || !strings.EqualFold(u.Scheme, "file") {
			return ""
		}
		p := u.Path
		if p == "" {
			p = u.Opaque
		}
		if p == "" {
			return ""
		}
		raw = p
	}
	return filepath.Clean(raw)
}

// ExtractDropPaths normalizes a slice of dropped URIs/paths into non-empty
// local filesystem paths.
func ExtractDropPaths(uris []string) []string {
	if len(uris) == 0 {
		return nil
	}
	paths := make([]string, 0, len(uris))
	for _, u := range uris {
		if p := NormalizeDropPath(u); p != "" {
			paths = append(paths, p)
		}
	}
	return paths
}
