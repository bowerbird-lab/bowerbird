package ingest

import (
	"net/url"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/owocc/bowerbird/drag"
)

func ExtractInternalItemID(filePath string) string {
	clean := filepath.Clean(filePath)
	parts := strings.Split(clean, string(filepath.Separator))
	for i, part := range parts {
		if part == "items" && i+1 < len(parts) {
			id := parts[i+1]
			if id != "" && !strings.HasPrefix(id, ".") {
				return id
			}
		}
	}
	return ""
}

func PathIsWithin(base, target string) bool {
	if base == "" || target == "" {
		return false
	}
	base = filepath.Clean(base)
	target = filepath.Clean(target)
	if runtime.GOOS == "windows" {
		base = strings.ToLower(base)
		target = strings.ToLower(target)
	}
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func IsLibraryBookkeeping(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	switch base {
	case "library.json", "index.db", "index.db-wal", "index.db-shm", "metadata.json", "library-icon.png":
		return true
	}
	return false
}

func NormalizeDropPath(raw string) string {
	return drag.NormalizeDropPath(raw)
}

func IsDataMediaURI(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if !strings.HasPrefix(lower, "data:") {
		return false
	}
	comma := strings.IndexByte(lower, ',')
	if comma <= 5 || comma+1 >= len(lower) {
		return false
	}
	header := lower[5:comma]
	return strings.HasPrefix(header, "image/") || strings.HasPrefix(header, "video/") || strings.HasPrefix(header, "audio/")
}

func NormalizeURLs(raw []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, candidate := range raw {
		for _, line := range strings.Split(candidate, "\n") {
			line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "\ufeff"))
			if line == "" {
				continue
			}
			if IsDataMediaURI(line) {
				if !seen[line] {
					seen[line] = true
					out = append(out, line)
				}
				continue
			}
			lowerLine := strings.ToLower(line)
			if !strings.HasPrefix(lowerLine, "http://") && !strings.HasPrefix(lowerLine, "https://") {
				if idx := strings.Index(lowerLine, "https://"); idx > 0 {
					line = line[idx:]
				} else if idx := strings.Index(lowerLine, "http://"); idx > 0 {
					line = line[idx:]
				}
			}
			line = strings.TrimRight(line, ".,;:!?)]}>\"'")
			if !strings.Contains(line, "://") && strings.Contains(line, ".") && !strings.HasPrefix(line, "/") && !strings.HasPrefix(line, `\`) {
				if len(line) < 2 || line[1] != ':' {
					line = "https://" + line
				}
			}
			u, err := url.Parse(line)
			if err != nil || (!strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https")) || u.Host == "" {
				continue
			}
			key := u.String()
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, key)
		}
	}
	return out
}

func SplitDroppedURIs(raw []string) (urls, paths []string, skipped []SkippedEntry) {
	for _, entry := range raw {
		trimmed := strings.TrimSpace(entry)
		if trimmed == "" {
			skipped = append(skipped, SkippedEntry{Raw: entry, Reason: SkipEmpty})
			continue
		}
		lower := strings.ToLower(trimmed)
		if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || IsDataMediaURI(trimmed) {
			urls = append(urls, trimmed)
			continue
		}
		if p := NormalizeDropPath(trimmed); p != "" {
			paths = append(paths, p)
			continue
		}
		skipped = append(skipped, SkippedEntry{Raw: entry, Reason: SkipInvalid, Detail: "unsupported URI scheme"})
	}
	return urls, paths, skipped
}

func ClassifyExtensionAndMediaKind(nameOrPath string) (string, string) {
	clean := strings.TrimSpace(nameOrPath)
	if u, err := url.Parse(clean); err == nil && u.Scheme != "" && u.Path != "" {
		clean = u.Path
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(clean), "."))
	switch ext {
	case "jpg", "jpeg", "png", "gif", "webp", "avif", "bmp", "svg", "ico", "tif", "tiff", "heic", "heif", "psd", "psb", "hsj", "ipv", "pntr":
		return ext, "image"
	case "mp4", "webm", "mov", "m4v", "mkv", "avi":
		return ext, "video"
	case "mp3", "wav", "flac", "aac", "ogg", "m4a", "opus":
		return ext, "audio"
	case "pdf", "md", "markdown", "mdown", "mkd", "mdwn", "mdt", "txt", "json", "prompt":
		return ext, "document"
	default:
		return ext, "other"
	}
}
