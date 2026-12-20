package core

import (
	"bytes"
	"mime"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"
)

func SniffMediaBytes(data []byte) (ext string, mimeType string) {
	n := len(data)
	if n == 0 {
		return "", ""
	}

	if n >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		return "png", "image/png"
	}

	if n >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff {
		return "jpg", "image/jpeg"
	}

	if n >= 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a") {
		return "gif", "image/gif"
	}

	if n >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return "webp", "image/webp"
	}

	if n >= 12 && string(data[4:8]) == "ftyp" {
		brand := strings.ToLower(strings.TrimSpace(string(data[8:12])))
		if brand == "avif" || brand == "avis" {
			return "avif", "image/avif"
		}
		if brand == "isom" || brand == "iso2" || brand == "mp41" || brand == "mp42" {
			return "mp4", "video/mp4"
		}
		if brand == "qt" {
			return "mov", "video/quicktime"
		}
	}

	if n >= 4 && data[0] == 0x1a && data[1] == 0x45 && data[2] == 0xdf && data[3] == 0xa3 {
		checkLen := min(n, 4096)
		if bytes.Contains(data[:checkLen], []byte("webm")) {
			return "webm", "video/webm"
		}
		return "mkv", "video/x-matroska"
	}

	if n >= 2 && data[0] == 'B' && data[1] == 'M' {
		return "bmp", "image/bmp"
	}

	if n >= 4 && data[0] == 0x00 && data[1] == 0x00 && data[2] == 0x01 && data[3] == 0x00 {
		return "ico", "image/x-icon"
	}

	if n >= 4 && ((data[0] == 'I' && data[1] == 'I' && data[2] == 0x2a && data[3] == 0x00) ||
		(data[0] == 'M' && data[1] == 'M' && data[2] == 0x00 && data[3] == 0x2a)) {
		return "tiff", "image/tiff"
	}

	if n >= 5 && string(data[:5]) == "%PDF-" {
		return "pdf", "application/pdf"
	}

	checkLen := min(n, 1024)
	chunk := strings.ToLower(string(data[:checkLen]))
	if strings.Contains(chunk, "<svg") && (strings.Contains(chunk, "xmlns=") || strings.Contains(chunk, "http://www.w3.org/2000/svg") || strings.HasPrefix(strings.TrimSpace(chunk), "<svg")) {
		return "svg", "image/svg+xml"
	}

	sniffed := http.DetectContentType(data)
	if sniffed != "" && sniffed != "application/octet-stream" {
		extFromMime := MimeToExtension(sniffed)
		if extFromMime != "" {
			return extFromMime, sniffed
		}
	}

	return "", ""
}

func MimeToExtension(mimeType string) string {
	clean := strings.ToLower(strings.TrimSpace(strings.Split(mimeType, ";")[0]))
	switch clean {
	case "image/jpeg":
		return "jpg"
	case "image/png":
		return "png"
	case "image/webp":
		return "webp"
	case "image/avif":
		return "avif"
	case "image/gif":
		return "gif"
	case "image/svg+xml":
		return "svg"
	case "image/x-icon", "image/vnd.microsoft.icon":
		return "ico"
	case "image/bmp":
		return "bmp"
	case "image/tiff":
		return "tiff"
	case "video/mp4":
		return "mp4"
	case "video/webm":
		return "webm"
	case "video/quicktime":
		return "mov"
	case "application/pdf":
		return "pdf"
	default:
		return ""
	}
}

func SanitizeFilename(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return ""
	}

	var sb strings.Builder
	for _, r := range trimmed {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			sb.WriteRune('_')
		default:
			if r < 32 {
				sb.WriteRune('_')
			} else {
				sb.WriteRune(r)
			}
		}
	}

	result := strings.Trim(sb.String(), " ._")
	return result
}

func ResolveMediaInfo(rawURL string, respHeader http.Header, data []byte, customName string) (finalFilename string, finalExt string, finalMime string) {
	sniffExt, sniffMime := SniffMediaBytes(data)

	var headerExt string
	var headerMime string
	if respHeader != nil {
		ct := respHeader.Get("Content-Type")
		if ct != "" {
			if medType, _, err := mime.ParseMediaType(ct); err == nil {
				headerMime = medType
				headerExt = MimeToExtension(medType)
			}
		}
	}

	var dispositionFilename string
	if respHeader != nil {
		cd := respHeader.Get("Content-Disposition")
		if cd != "" {
			if _, params, err := mime.ParseMediaType(cd); err == nil {
				if fn, ok := params["filename*"]; ok && fn != "" {
					dispositionFilename = fn
				} else if fn, ok := params["filename"]; ok && fn != "" {
					dispositionFilename = fn
				}
			}
		}
	}

	var urlFilename string
	var urlExt string
	if parsed, err := url.Parse(rawURL); err == nil && parsed.Path != "" {
		if unescaped, uErr := url.PathUnescape(parsed.Path); uErr == nil {
			base := filepath.Base(unescaped)
			if base != "" && base != "/" && base != "." {
				urlFilename = base
				if ext := filepath.Ext(base); ext != "" {
					urlExt = strings.ToLower(strings.TrimPrefix(ext, "."))
				}
			}
		}
	}

	switch {
	case sniffExt != "":
		finalExt = sniffExt
		finalMime = sniffMime
	case headerExt != "":
		finalExt = headerExt
		finalMime = headerMime
	case dispositionFilename != "" && filepath.Ext(dispositionFilename) != "":
		finalExt = strings.ToLower(strings.TrimPrefix(filepath.Ext(dispositionFilename), "."))
		finalMime = DetectMimeType("", finalExt)
	case urlExt != "":
		finalExt = urlExt
		finalMime = DetectMimeType("", finalExt)
	default:
		finalExt = "png"
		finalMime = "image/png"
	}

	var baseName string
	cleanCustom := strings.TrimSpace(customName)
	if cleanCustom != "" {
		baseName = SanitizeFilename(strings.TrimSuffix(cleanCustom, filepath.Ext(cleanCustom)))
	}

	if baseName == "" && dispositionFilename != "" {
		baseName = SanitizeFilename(strings.TrimSuffix(dispositionFilename, filepath.Ext(dispositionFilename)))
	}

	if baseName == "" && urlFilename != "" {
		candidate := strings.TrimSuffix(urlFilename, filepath.Ext(urlFilename))
		lower := strings.ToLower(candidate)
		if lower != "index" && lower != "default" && lower != "image" && lower != "media" && lower != "view" && lower != "download" && lower != "file" {
			baseName = SanitizeFilename(candidate)
		}
	}

	if baseName == "" {
		baseName = SanitizeFilename(time.Now().Format("web_20060102_150405"))
	}
	if runes := []rune(baseName); len(runes) > 120 {
		baseName = strings.TrimRight(string(runes[:120]), " ._")
	}

	finalFilename = baseName + "." + finalExt
	return finalFilename, finalExt, finalMime
}
