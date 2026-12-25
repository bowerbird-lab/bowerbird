package nsapp

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode/utf16"

	"bowerbird/core"
	"bowerbird/pkg/ingest"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

var clipboardImageFormatPriority = []struct {
	kind string
	ext  string
}{
	{kind: "image/png", ext: "png"},
	{kind: "public.png", ext: "png"},
	{kind: "png", ext: "png"},
	{kind: "image/webp", ext: "webp"},
	{kind: "image/jpeg", ext: "jpg"},
	{kind: "image/jpg", ext: "jpg"},
	{kind: "public.jpeg", ext: "jpg"},
	{kind: "image/gif", ext: "gif"},
	{kind: "image/avif", ext: "avif"},
	{kind: "image/bmp", ext: "bmp"},
}

func (w *Workspace) PasteFromClipboard() {
	if w == nil || w.svc == nil || w.scope == nil || w.isDisposed() {
		return
	}
	dest := w.CurrentDropDestination()
	if dest.Kind == ingest.DestReject {
		core.LogDragTrace("clipboard-paste", "rejected: destination rejects import")
		return
	}
	cx := w.scope

	cx.ReadClipboardFiles(func(uris []string) {
		if w.isDisposed() {
			return
		}
		if len(uris) > 0 {
			core.LogDragTrace("clipboard-paste", fmt.Sprintf("files=%d dest=%v", len(uris), dest.Kind))
			w.HandleDrop(uris, nil, dest)
			return
		}

		finishRead := func(payload WebDropPayload, fileURIs []string, rawText string) {
			w.dispatchClipboardPaste(payload, fileURIs, rawText, dest)
		}
		readImageAndText := func(payload WebDropPayload, fileURIs []string) {
			readText := func(p WebDropPayload) {
				if strings.TrimSpace(p.Text) != "" {
					finishRead(p, fileURIs, p.Text)
					return
				}
				cx.ReadClipboard(func(text string) {
					if w.isDisposed() {
						return
					}
					finishRead(p, fileURIs, text)
				})
			}
			if len(payload.ImageData) > 0 {
				readText(payload)
				return
			}
			cx.ReadClipboardImage(func(img nsgocore.ClipboardImage, ok bool, err error) {
				if w.isDisposed() {
					return
				}
				if err == nil && ok && len(img.PNG) > 0 {
					payload.ImageData = img.PNG
					payload.ImageExt = "png"
				}
				readText(payload)
			})
		}

		cx.ReadClipboardItems(func(items []nsgocore.ClipboardItem, err error) {
			if w.isDisposed() {
				return
			}
			if err != nil && len(items) == 0 {
				readPlatformClipboardHTML(func(htmlBytes []byte) {
					w.postUI(func() {
						if w.isDisposed() {
							return
						}
						readImageAndText(WebDropPayload{HTML: htmlBytes}, nil)
					})
				})
				return
			}
			payload, fileURIs := buildClipboardItemsPayload(items)
			readImageAndText(payload, fileURIs)
		})
	})
}

func (w *Workspace) dispatchClipboardPaste(payload WebDropPayload, fileURIs []string, rawText string, dest ingest.Destination) {
	if w == nil || w.svc == nil || w.isDisposed() || dest.Kind == ingest.DestReject {
		return
	}

	seenURL := make(map[string]bool, len(payload.URLs)+4)
	var urls []string
	addURL := func(u string) {
		u = strings.TrimSpace(u)
		if u == "" || seenURL[u] {
			return
		}
		seenURL[u] = true
		urls = append(urls, u)
	}
	for _, u := range payload.URLs {
		addURL(u)
	}
	for _, u := range extractClipboardURLs(rawText) {
		addURL(u)
	}
	payload.URLs = urls
	payload.Text = ""

	if len(payload.URLs) > 0 || len(payload.ImageData) > 0 || clipboardHTMLHasMedia(payload.HTML) {
		if payload.Title == "" && len(payload.ImageData) > 0 && len(payload.URLs) == 0 && len(payload.HTML) == 0 {
			payload.Title = time.Now().Format("clipboard_20060102_150405")
		}
		core.LogDragTrace("clipboard-paste", fmt.Sprintf("web-drop dest=%v urls=%d html=%d image=%d ext=%s title=%q", dest.Kind, len(payload.URLs), len(payload.HTML), len(payload.ImageData), payload.ImageExt, payload.Title))
		w.HandleWebDrop(payload, dest)
		return
	}

	seenPath := make(map[string]bool, len(fileURIs)+4)
	var paths []string
	addPath := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" || seenPath[p] {
			return
		}
		seenPath[p] = true
		paths = append(paths, p)
	}
	for _, f := range fileURIs {
		addPath(f)
	}
	for _, p := range extractExistingClipboardPaths(rawText) {
		addPath(p)
	}
	if len(paths) > 0 {
		core.LogDragTrace("clipboard-paste", fmt.Sprintf("paths=%d dest=%v", len(paths), dest.Kind))
		w.HandleDrop(paths, nil, dest)
		return
	}

	core.LogDragTrace("clipboard-paste", "ignored: no importable content")
}

func clipboardRepBaseType(raw string) string {
	base := strings.TrimSpace(raw)
	if semi := strings.IndexByte(base, ';'); semi >= 0 {
		base = base[:semi]
	}
	return strings.ToLower(strings.TrimSpace(base))
}

func buildClipboardItemsPayload(items []nsgocore.ClipboardItem) (WebDropPayload, []string) {
	var payload WebDropPayload
	var fileURIs []string

	seenURL := map[string]bool{}
	seenFile := map[string]bool{}
	addURL := func(raw string) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return
		}
		lower := strings.ToLower(trimmed)
		if strings.HasPrefix(lower, "file://") {
			if !seenFile[trimmed] {
				seenFile[trimmed] = true
				fileURIs = append(fileURIs, trimmed)
			}
			return
		}
		if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || ingest.IsDataMediaURI(trimmed) {
			if !seenURL[trimmed] {
				seenURL[trimmed] = true
				payload.URLs = append(payload.URLs, trimmed)
			}
		}
	}

	var imageCandidates []nsgocore.ClipboardRepresentation
	for _, item := range items {
		for _, rep := range item.Representations {
			if len(rep.Data) == 0 {
				continue
			}
			rawType := strings.TrimSpace(rep.Type)
			lowerType := strings.ToLower(rawType)
			baseType := clipboardRepBaseType(rawType)

			switch {
			case lowerType == "public.file-url":
				addURL(decodeClipboardTextBytes(rep.Data))
			case baseType == "text/uri-list":
				for _, line := range strings.Split(strings.ReplaceAll(strings.ReplaceAll(decodeClipboardTextBytes(rep.Data), "\r\n", "\n"), "\r", "\n"), "\n") {
					trimmed := strings.TrimSpace(line)
					if trimmed == "" || strings.HasPrefix(trimmed, "#") {
						continue
					}
					addURL(trimmed)
				}
			case lowerType == "public.url",
				lowerType == "nsurlpboardtype",
				lowerType == "uniformresourcelocator",
				lowerType == "uniformresourcelocatorw":
				for _, u := range extractClipboardURLs(decodeClipboardTextBytes(rep.Data)) {
					addURL(u)
				}
			case lowerType == "public.url-name":
				if payload.Title == "" {
					payload.Title = strings.TrimSpace(decodeClipboardTextBytes(rep.Data))
				}
			case baseType == "text/x-moz-url":
				text := strings.ReplaceAll(strings.ReplaceAll(decodeClipboardTextBytes(rep.Data), "\r\n", "\n"), "\r", "\n")
				text = strings.TrimSpace(text)
				if text != "" {
					parts := strings.SplitN(text, "\n", 2)
					addURL(parts[0])
					if len(parts) > 1 && payload.Title == "" {
						payload.Title = strings.TrimSpace(parts[1])
					}
				}
			case baseType == "text/html",
				lowerType == "public.html",
				lowerType == "apple html pasteboard type",
				lowerType == "html format":
				htmlBytes, sourceURL := decodeClipboardHTMLBytes(rep.Data)
				if len(payload.HTML) == 0 && len(htmlBytes) > 0 {
					payload.HTML = htmlBytes
				}
				if sourceURL != "" && len(payload.URLs) == 0 {
					addURL(sourceURL)
				}
			case baseType == "text/plain",
				lowerType == "public.utf8-plain-text",
				lowerType == "nsstringpboardtype",
				lowerType == "utf8_string",
				lowerType == "cf_unicodetext":
				if strings.TrimSpace(payload.Text) == "" {
					if txt := strings.TrimSpace(decodeClipboardTextBytes(rep.Data)); txt != "" {
						payload.Text = txt
					}
				}
			default:
				imageCandidates = append(imageCandidates, rep)
			}
		}
	}

	if len(payload.ImageData) == 0 && len(imageCandidates) > 0 {
		for _, pref := range clipboardImageFormatPriority {
			found := false
			for _, rep := range imageCandidates {
				base := clipboardRepBaseType(rep.Type)
				low := strings.ToLower(strings.TrimSpace(rep.Type))
				if base == pref.kind || low == pref.kind {
					payload.ImageData = bytes.Clone(rep.Data)
					payload.ImageExt = pref.ext
					found = true
					break
				}
			}
			if found {
				break
			}
		}
	}

	return payload, fileURIs
}

func decodeClipboardTextBytes(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	if len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE {
		return decodeClipboardUTF16(raw[2:], binary.LittleEndian)
	}
	if len(raw) >= 2 && raw[0] == 0xFE && raw[1] == 0xFF {
		return decodeClipboardUTF16(raw[2:], binary.BigEndian)
	}
	if clipboardLooksUTF16(raw, true) {
		return decodeClipboardUTF16(raw, binary.LittleEndian)
	}
	if clipboardLooksUTF16(raw, false) {
		return decodeClipboardUTF16(raw, binary.BigEndian)
	}
	return strings.ReplaceAll(string(raw), "\x00", "")
}

func clipboardLooksUTF16(raw []byte, little bool) bool {
	if len(raw) < 4 || len(raw)%2 != 0 {
		return false
	}
	zerosOdd := 0
	zerosEven := 0
	pairs := min(len(raw)/2, 64)
	for i := range pairs {
		if raw[2*i] == 0 {
			zerosEven++
		}
		if raw[2*i+1] == 0 {
			zerosOdd++
		}
	}
	if little {
		return zerosOdd > 0 && zerosEven == 0 && zerosOdd*2 >= pairs
	}
	return zerosEven > 0 && zerosOdd == 0 && zerosEven*2 >= pairs
}

func decodeClipboardUTF16(raw []byte, order binary.ByteOrder) string {
	n := len(raw) / 2
	if n == 0 {
		return ""
	}
	units := make([]uint16, 0, n)
	for i := range n {
		u := order.Uint16(raw[2*i : 2*i+2])
		if u == 0 {
			continue
		}
		units = append(units, u)
	}
	return string(utf16.Decode(units))
}

func decodeClipboardHTMLBytes(raw []byte) ([]byte, string) {
	if len(raw) == 0 {
		return nil, ""
	}
	text := decodeClipboardTextBytes(raw)
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, ""
	}

	var sourceURL string
	norm := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	if strings.HasPrefix(strings.ToLower(norm), "version:") && strings.Contains(strings.ToLower(norm), "starthtml:") {
		for _, line := range strings.Split(norm, "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "<") {
				break
			}
			if idx := strings.IndexByte(trimmed, ':'); idx > 0 {
				if strings.EqualFold(trimmed[:idx], "SourceURL") {
					candidate := strings.TrimSpace(trimmed[idx+1:])
					lower := strings.ToLower(candidate)
					if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
						sourceURL = candidate
					}
				}
			}
		}
		if tagIdx := strings.IndexByte(text, '<'); tagIdx >= 0 {
			text = strings.TrimSpace(text[tagIdx:])
		}
	}

	if text == "" {
		return nil, sourceURL
	}
	return []byte(text), sourceURL
}

func extractClipboardURLs(text string) []string {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	seen := map[string]bool{}
	var out []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "\ufeff"))
		if line == "" {
			continue
		}
		if ingest.IsDataMediaURI(line) {
			if !seen[line] {
				seen[line] = true
				out = append(out, line)
			}
			continue
		}
		for _, field := range strings.Fields(line) {
			tok := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(field), "\ufeff"))
			if ingest.IsDataMediaURI(tok) {
				if !seen[tok] {
					seen[tok] = true
					out = append(out, tok)
				}
				continue
			}
			tok = strings.TrimLeft(tok, "<([{\"'")
			tok = strings.TrimRight(tok, ".,;:!?)]}>\"'")
			lower := strings.ToLower(tok)
			if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
				continue
			}
			u, err := url.Parse(tok)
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

func extractExistingClipboardPaths(text string) []string {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	seen := map[string]bool{}
	var out []string
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "\ufeff"))
		if len(trimmed) >= 2 && ((trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"') || (trimmed[0] == '\'' && trimmed[len(trimmed)-1] == '\'')) {
			trimmed = strings.TrimSpace(trimmed[1 : len(trimmed)-1])
		}
		if trimmed == "" {
			continue
		}
		p := ingest.NormalizeDropPath(trimmed)
		if p == "" || seen[p] {
			continue
		}
		if _, err := os.Stat(p); err != nil {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

func clipboardHTMLHasMedia(raw []byte) bool {
	if len(raw) == 0 {
		return false
	}
	media, _ := ingest.ExtractMediaFromHTML("", raw)
	if len(media) > 0 {
		return true
	}
	lower := strings.ToLower(string(raw))
	return strings.Contains(lower, "<img") || strings.Contains(lower, "<source") || strings.Contains(lower, "data:image/")
}
