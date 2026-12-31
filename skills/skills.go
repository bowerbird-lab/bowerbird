package skills

import (
	_ "embed"
	"path/filepath"
	"sort"
	"strings"
)

const (
	DefaultSkillName          = "bowerbird"
	DefaultSkillURI           = "bowerbird://skill/SKILL.md"
	DefaultSkillReferencesDir = "references"
	DefaultSkillReferenceBase = "bowerbird://skill/references/"
	DefaultSkillDescription   = "Usage guide and composable workflows for Bowerbird's atomic MCP tools and enabled plugins"
)

//go:embed bowerbird/SKILL.md
var DefaultSkillMarkdown string

type SkillReference struct {
	PluginID    string   `json:"pluginId"`
	PluginName  string   `json:"pluginName,omitempty"`
	SkillID     string   `json:"skillId,omitempty"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Filename    string   `json:"filename"`
	Tools       []string `json:"tools,omitempty"`
	Content     string   `json:"content"`
	Generated   bool     `json:"generated,omitempty"`
}

func (r SkillReference) RelativePath() string {
	return DefaultSkillReferencesDir + "/" + r.Filename
}

func (r SkillReference) URI() string {
	return SkillReferenceURI(r.Filename)
}

func SkillReferenceURI(filename string) string {
	return DefaultSkillReferenceBase + strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(filename)), DefaultSkillReferencesDir+"/")
}

func SanitizeReferenceStem(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "plugin"
	}
	var b strings.Builder
	prevDash := false
	for _, r := range s {
		isAlnum := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		isSafe := r == '.' || r == '_' || r == '-'
		if isAlnum || isSafe {
			b.WriteRune(r)
			prevDash = false
			continue
		}
		if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	out := strings.Trim(b.String(), ".-_")
	out = strings.ReplaceAll(out, "..", "-")
	if out == "" {
		return "plugin"
	}
	return out
}

func NormalizeSkillReferences(refs []SkillReference) []SkillReference {
	if len(refs) == 0 {
		return nil
	}
	out := make([]SkillReference, 0, len(refs))
	used := make(map[string]int, len(refs))
	for _, r := range refs {
		content := strings.TrimSpace(r.Content)
		if content == "" {
			continue
		}
		r.PluginID = strings.TrimSpace(r.PluginID)
		r.PluginName = strings.TrimSpace(r.PluginName)
		r.SkillID = strings.TrimSpace(r.SkillID)
		r.Name = strings.TrimSpace(r.Name)
		r.Description = strings.TrimSpace(r.Description)
		if r.Name == "" {
			if r.PluginName != "" {
				r.Name = r.PluginName
			} else if r.PluginID != "" {
				r.Name = r.PluginID
			} else {
				r.Name = "Plugin Reference"
			}
		}
		rawFile := strings.TrimSpace(r.Filename)
		if rawFile == "" {
			stem := SanitizeReferenceStem(r.PluginID)
			if r.SkillID != "" {
				stem += "-" + SanitizeReferenceStem(r.SkillID)
			}
			rawFile = stem + ".md"
		} else {
			base := filepath.Base(filepath.ToSlash(rawFile))
			ext := strings.ToLower(filepath.Ext(base))
			stem := SanitizeReferenceStem(strings.TrimSuffix(base, ext))
			rawFile = stem + ".md"
		}
		if count := used[rawFile]; count > 0 {
			stem := strings.TrimSuffix(rawFile, ".md")
			used[rawFile] = count + 1
			rawFile = stem + "-" + itoaSimple(count+1) + ".md"
		}
		used[rawFile] = 1
		r.Filename = rawFile
		r.Content = content + "\n"
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].PluginID != out[j].PluginID {
			return out[i].PluginID < out[j].PluginID
		}
		return out[i].Filename < out[j].Filename
	})
	return out
}

func ComposeSkillMarkdown(base string, refs []SkillReference) string {
	trimmedBase := strings.TrimRight(base, "\n") + "\n"
	normalized := NormalizeSkillReferences(refs)
	if len(normalized) == 0 {
		return trimmedBase
	}
	var b strings.Builder
	b.WriteString(trimmedBase)
	b.WriteString("\n## Plugin References\n\n")
	b.WriteString("Enabled Bowerbird plugins contribute additional tools and workflows. Read the matching reference file under `references/` (or fetch it via `get_skill(reference=...)` / its MCP resource URI) before using a plugin's tools:\n\n")
	for _, r := range normalized {
		b.WriteString("- **")
		b.WriteString(r.Name)
		b.WriteString("**")
		if r.PluginID != "" {
			b.WriteString(" (`")
			b.WriteString(r.PluginID)
			b.WriteString("`)")
		}
		b.WriteString(" — [")
		b.WriteString(r.RelativePath())
		b.WriteString("](")
		b.WriteString(r.RelativePath())
		b.WriteString(") · `")
		b.WriteString(r.URI())
		b.WriteString("`\n")
		if r.Description != "" {
			b.WriteString("  - ")
			b.WriteString(singleLine(r.Description))
			b.WriteByte('\n')
		}
		if len(r.Tools) > 0 {
			b.WriteString("  - MCP tools: ")
			for i, t := range r.Tools {
				if i > 0 {
					b.WriteString(", ")
				}
				b.WriteByte('`')
				b.WriteString(t)
				b.WriteByte('`')
			}
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func singleLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func itoaSimple(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
