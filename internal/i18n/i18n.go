package i18n

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
)

//go:embed en.json
var enJSON []byte

//go:embed zh.json
var zhJSON []byte

type Bundle struct {
	mu   sync.RWMutex
	lang string
	data map[string]any
}

func New(language string) *Bundle {
	b := &Bundle{}
	b.SetLanguage(language)
	return b
}

func (b *Bundle) SetLanguage(language string) {
	lang := Resolve(language)
	var raw []byte
	switch lang {
	case "zh":
		raw = zhJSON
	default:
		raw = enJSON
	}
	data := map[string]any{}
	_ = json.Unmarshal(raw, &data)
	b.mu.Lock()
	b.lang = lang
	b.data = data
	b.mu.Unlock()
}

func (b *Bundle) Language() string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.lang
}

func Resolve(language string) string {
	switch strings.ToLower(strings.TrimSpace(language)) {
	case "zh", "zh-cn", "zh-hans", "zh-hant", "zh-tw":
		return "zh"
	case "en", "en-us", "en-gb":
		return "en"
	case "", "system":
		return systemLanguage()
	default:
		return "en"
	}
}

func systemLanguage() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if lang := matchLanguage(os.Getenv(key)); lang != "" {
			return lang
		}
	}
	if lang := osLanguage(); lang != "" {
		return lang
	}
	return "en"
}

func matchLanguage(tag string) string {
	tag = strings.ToLower(strings.TrimSpace(tag))
	switch {
	case strings.HasPrefix(tag, "zh"):
		return "zh"
	case strings.HasPrefix(tag, "en"):
		return "en"
	default:
		return ""
	}
}

func (b *Bundle) T(key string) string {
	return b.Tf(key, nil)
}

func (b *Bundle) Tf(key string, args map[string]any) string {
	b.mu.RLock()
	value := lookup(b.data, key)
	b.mu.RUnlock()
	if value == "" {
		return key
	}
	for name, arg := range args {
		value = strings.ReplaceAll(value, "{{"+name+"}}", fmt.Sprint(arg))
	}
	return value
}

func lookup(data map[string]any, key string) string {
	var current any = data
	for _, part := range strings.Split(key, ".") {
		m, ok := current.(map[string]any)
		if !ok {
			return ""
		}
		current, ok = m[part]
		if !ok {
			return ""
		}
	}
	s, _ := current.(string)
	return s
}
