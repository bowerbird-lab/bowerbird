package core

import (
	"bytes"
	"net/url"
	"strings"

	"bowerbird/pkg/ingest"
)

// LooksLikeHTML reports whether a response body is a web page. Callers check
// for a sniffed media type first, so an SVG or an XML feed is not treated as a
// page just because it starts with a "<".
func LooksLikeHTML(contentType string, data []byte) bool {
	return ingest.LooksLikeHTML(contentType, data)
}

// ExtractMediaFromHTML returns media URLs advertised by the page, best first,
// and a referer value (the page URL) for downloading them.
func ExtractMediaFromHTML(pageURL string, data []byte) ([]string, string) {
	return ingest.ExtractMediaFromHTML(pageURL, data)
}

func hasHeaderFold(headers map[string]string, key string) bool {
	for k, v := range headers {
		if strings.EqualFold(strings.TrimSpace(k), key) && strings.TrimSpace(v) != "" {
			return true
		}
	}
	return false
}

// originReferer is the fallback Referer used when a CDN rejects a direct
// image download. Hotlink protection commonly accepts the media host itself.
func originReferer(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host + "/"
}

// isHTMLPayload reports whether the downloaded payload is a web page rather
// than media, using both the header and the sniffed magic bytes.
func isHTMLPayload(contentType string, data []byte) bool {
	if ext, _ := SniffMediaBytes(data); ext != "" {
		return false
	}
	if LooksLikeHTML(contentType, data) {
		return true
	}
	head := data
	if len(head) > 512 {
		head = head[:512]
	}
	return bytes.HasPrefix(bytes.TrimSpace(head), []byte("<"))
}
