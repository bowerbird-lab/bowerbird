package ingest

import (
	"html"
	"net/url"
	"regexp"
	"strings"
)

var (
	htmlTagRe     = regexp.MustCompile(`(?is)<(meta|img|link|source|a|base)\b[^>]*>`)
	htmlAttrRe    = regexp.MustCompile(`(?is)([a-zA-Z_:][-a-zA-Z0-9_:.]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	htmlCommentRe = regexp.MustCompile(`(?s)<!--.*?-->`)
	htmlScriptRe  = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>`)
	htmlStyleRe   = regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style>`)
)

var mediaMetaKeys = []string{
	"og:image",
	"og:image:url",
	"og:image:secure_url",
	"twitter:image",
	"twitter:image:src",
	"image_src",
	"thumbnail",
	"og:video",
	"og:video:url",
	"og:video:secure_url",
	"twitter:player:stream",
}

func LooksLikeHTML(contentType string, data []byte) bool {
	ct := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	if ct == "text/html" || ct == "application/xhtml+xml" {
		return true
	}
	if ct != "" && ct != "application/octet-stream" && ct != "text/plain" {
		return false
	}
	head := data
	if len(head) > 1024 {
		head = head[:1024]
	}
	lower := strings.ToLower(string(head))
	return strings.Contains(lower, "<!doctype html") || strings.Contains(lower, "<html") ||
		strings.Contains(lower, "<head") || strings.Contains(lower, "<body")
}

func ExtractMediaFromHTML(pageURL string, data []byte) ([]string, string) {
	return extractMediaFromHTMLWithLimit(pageURL, data, 16)
}

func extractMediaFromHTMLWithLimit(pageURL string, data []byte, maxCandidates int) ([]string, string) {
	if len(data) == 0 {
		return nil, pageURL
	}
	if maxCandidates <= 0 {
		maxCandidates = 16
	}
	base := resolveHTMLURL(pageURL, pageURL)
	body := html.UnescapeString(string(data))
	body = htmlCommentRe.ReplaceAllString(body, " ")
	body = htmlScriptRe.ReplaceAllString(body, " ")
	body = htmlStyleRe.ReplaceAllString(body, " ")

	meta := map[string]string{}
	var imgCandidates []string
	var dataCandidates []string
	var anchorReferer string
	foundBase := ""

	for _, tag := range htmlTagRe.FindAllString(body, -1) {
		name := strings.ToLower(tagName(tag))
		attrs := htmlAttrs(tag)
		switch name {
		case "base":
			if href := firstAttr(attrs, "href"); href != "" && foundBase == "" {
				foundBase = resolveHTMLURL(base, href)
			}
		case "meta":
			key := strings.ToLower(firstAttr(attrs, "property", "name", "itemprop"))
			content := firstAttr(attrs, "content")
			if key != "" && content != "" {
				if _, exists := meta[key]; !exists {
					meta[key] = content
				}
			}
		case "link":
			rel := strings.ToLower(firstAttr(attrs, "rel"))
			if strings.Contains(rel, "image_src") {
				if href := firstAttr(attrs, "href"); href != "" {
					imgCandidates = append(imgCandidates, resolveHTMLURL(base, href))
				}
			}
		case "img", "source":
			for _, key := range []string{"src", "data-src", "data-original", "data-lazy-src", "data-url"} {
				if v := firstAttr(attrs, key); v != "" {
					if IsDataMediaURI(v) {
						if comma := strings.IndexByte(v, ','); comma > 0 && len(v)-comma-1 >= 64 {
							dataCandidates = append(dataCandidates, strings.TrimSpace(v))
						}
					} else {
						imgCandidates = append(imgCandidates, resolveHTMLURL(base, v))
					}
				}
			}
			if srcset := firstAttr(attrs, "srcset", "data-srcset"); srcset != "" {
				if v := largestSrcsetURL(srcset); v != "" {
					imgCandidates = append(imgCandidates, resolveHTMLURL(base, v))
				}
			}
		case "a":
			if href := firstAttr(attrs, "href"); href != "" && anchorReferer == "" {
				resolved := resolveHTMLURL(base, href)
				if IsHTTPURL(resolved) && !LooksLikeMediaURL(resolved) {
					anchorReferer = resolved
				}
			}
		}
	}

	referer := anchorReferer
	if referer == "" {
		referer = base
	}
	if referer == "" {
		referer = pageURL
	}

	seen := map[string]bool{}
	var out []string
	add := func(raw string) {
		u := strings.TrimSpace(raw)
		if u == "" || seen[u] || !IsHTTPURL(u) {
			return
		}
		seen[u] = true
		out = append(out, u)
	}
	for _, key := range mediaMetaKeys {
		if v := meta[key]; v != "" {
			add(resolveHTMLURL(base, v))
		}
	}
	for _, v := range imgCandidates {
		add(v)
	}
	if len(out) == 0 {
		for _, v := range dataCandidates {
			if !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
	}
	if len(out) > maxCandidates {
		out = out[:maxCandidates]
	}
	return out, referer
}

func IsHTTPURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	return (strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "https")) && u.Host != ""
}

func LooksLikeMediaURL(raw string) bool {
	if IsDataMediaURI(raw) {
		return true
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	p := strings.ToLower(u.Path)
	for _, ext := range []string{
		".jpg", ".jpeg", ".png", ".gif", ".webp", ".avif", ".bmp", ".svg",
		".mp4", ".webm", ".mov", ".m4v", ".pdf",
	} {
		if strings.HasSuffix(p, ext) {
			return true
		}
	}
	if q := u.Query(); len(q) > 0 {
		for _, key := range []string{"format", "fm", "ext"} {
			switch strings.ToLower(strings.TrimSpace(q.Get(key))) {
			case "jpg", "jpeg", "png", "gif", "webp", "avif", "bmp", "svg", "mp4", "webm", "mov", "pdf":
				return true
			}
		}
	}
	return false
}

func tagName(tag string) string {
	tag = strings.TrimSpace(tag)
	if !strings.HasPrefix(tag, "<") {
		return ""
	}
	tag = tag[1:]
	end := 0
	for end < len(tag) {
		c := tag[end]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '/' || c == '>' {
			break
		}
		end++
	}
	return tag[:end]
}

func htmlAttrs(tag string) map[string]string {
	out := map[string]string{}
	for _, m := range htmlAttrRe.FindAllStringSubmatch(tag, -1) {
		if len(m) < 5 {
			continue
		}
		value := m[2]
		if value == "" {
			value = m[3]
		}
		if value == "" {
			value = m[4]
		}
		out[strings.ToLower(m[1])] = strings.TrimSpace(html.UnescapeString(value))
	}
	return out
}

func firstAttr(attrs map[string]string, keys ...string) string {
	for _, key := range keys {
		if v := attrs[strings.ToLower(key)]; v != "" {
			return v
		}
	}
	return ""
}

func largestSrcsetURL(srcset string) string {
	var best string
	for _, part := range strings.Split(srcset, ",") {
		fields := strings.Fields(strings.TrimSpace(part))
		if len(fields) == 0 {
			continue
		}
		best = fields[0]
	}
	return best
}

func resolveHTMLURL(base, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	ref = strings.Trim(ref, `"'`)
	if strings.HasPrefix(strings.ToLower(ref), "url(") {
		ref = strings.TrimSuffix(strings.TrimPrefix(ref, "url("), ")")
		ref = strings.Trim(ref, `"' `)
	}
	u, err := url.Parse(ref)
	if err != nil {
		return ""
	}
	if u.Scheme != "" {
		if strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "https") {
			return u.String()
		}
		return ""
	}
	if base == "" {
		return ""
	}
	b, err := url.Parse(base)
	if err != nil {
		return ""
	}
	return b.ResolveReference(u).String()
}
