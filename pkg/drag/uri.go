package drag

import (
	"net/url"
	"path/filepath"
	"strings"
)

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
