package core

import (
	"bytes"
	"net/url"
	"strings"

	"bowerbird/pkg/ingest"
)

func LooksLikeHTML(contentType string, data []byte) bool {
	return ingest.LooksLikeHTML(contentType, data)
}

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

func originReferer(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host + "/"
}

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
