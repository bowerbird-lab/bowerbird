package connect

import (
	"net/url"
	"strings"
)

type QuerySpec struct {
	Search      string
	Tag         string
	FolderID    string
	Type        string
	Color       string
	Orientation string
	Size        string
	Untagged    bool
}

func (s QuerySpec) String() string {
	var parts []string
	if q := strings.TrimSpace(s.Search); q != "" {
		parts = append(parts, q)
	}
	if s.Tag != "" {
		parts = append(parts, "tag:"+QuoteQueryValue(s.Tag))
	}
	if s.FolderID != "" {
		parts = append(parts, "folder:"+QuoteQueryValue(s.FolderID))
	}
	if s.Type != "" {
		parts = append(parts, "type:"+QuoteQueryValue(s.Type))
	}
	if s.Color != "" {
		parts = append(parts, "color:"+QuoteQueryValue(s.Color))
	}
	if s.Orientation != "" {
		parts = append(parts, "orientation:"+QuoteQueryValue(s.Orientation))
	}
	if s.Size != "" {
		parts = append(parts, "size:"+QuoteQueryValue(s.Size))
	}
	if s.Untagged {
		parts = append(parts, "untagged:true")
	}
	return strings.Join(parts, " ")
}

func QuoteQueryValue(value string) string {
	if value == "" {
		return `""`
	}
	if strings.ContainsAny(value, " \t\"") {
		return `"` + strings.ReplaceAll(value, `"`, `\"`) + `"`
	}
	return value
}

func (s QuerySpec) LegacyParams() url.Values {
	v := url.Values{}
	if q := strings.TrimSpace(s.Search); q != "" {
		v.Set("search", q)
	}
	if s.Tag != "" {
		v.Set("tag", s.Tag)
	}
	if s.FolderID != "" {
		v.Set("folderId", s.FolderID)
	}
	if s.Color != "" {
		v.Set("color", s.Color)
	}
	return v
}

func (s QuerySpec) Unsupported() []string {
	var missing []string
	if s.Type != "" {
		missing = append(missing, "类型")
	}
	if s.Orientation != "" {
		missing = append(missing, "方向")
	}
	if s.Size != "" {
		missing = append(missing, "尺寸")
	}
	if s.Untagged {
		missing = append(missing, "未打标签")
	}
	return missing
}
