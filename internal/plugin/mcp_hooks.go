package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"bowerbird/core"
	"bowerbird/pkg/mcpserver"
	"bowerbird/skills"
)

func (h *Host) CallMCPTool(ctx context.Context, pluginID, toolName string, args map[string]any) (*mcpserver.DynamicToolResult, error) {
	p, ok := h.Get(pluginID)
	if !ok || !p.Enabled {
		return nil, fmt.Errorf("plugin %q is not enabled", pluginID)
	}
	if !p.Manifest.Permissions.MCP {
		return nil, fmt.Errorf("plugin %q does not have mcp permission", pluginID)
	}
	payload := map[string]any{
		"name":      toolName,
		"arguments": args,
	}
	var raw any
	if err := h.callContext(ctx, p, "mcpTool", payload, &raw); err != nil {
		return nil, err
	}
	return normalizeDynamicToolResult(raw), nil
}

func (h *Host) CallMCPResource(ctx context.Context, pluginID, uri string) (*mcpserver.DynamicResourceResult, error) {
	p, ok := h.Get(pluginID)
	if !ok || !p.Enabled {
		return nil, fmt.Errorf("plugin %q is not enabled", pluginID)
	}
	if !p.Manifest.Permissions.MCP {
		return nil, fmt.Errorf("plugin %q does not have mcp permission", pluginID)
	}
	var res mcpserver.DynamicResourceResult
	if err := h.callContext(ctx, p, "mcpResource", map[string]any{"uri": uri}, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

func (h *Host) CallMCPPrompt(ctx context.Context, pluginID, promptName string, args map[string]string) (*mcpserver.DynamicPromptResult, error) {
	p, ok := h.Get(pluginID)
	if !ok || !p.Enabled {
		return nil, fmt.Errorf("plugin %q is not enabled", pluginID)
	}
	if !p.Manifest.Permissions.MCP {
		return nil, fmt.Errorf("plugin %q does not have mcp permission", pluginID)
	}
	var res mcpserver.DynamicPromptResult
	if err := h.callContext(ctx, p, "mcpPrompt", map[string]any{"name": promptName, "arguments": args}, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

func (h *Host) BuildMCPRegistrations() []mcpserver.PluginMCPRegistration {
	plugins := h.Plugins()
	regs := make([]mcpserver.PluginMCPRegistration, 0)
	for _, rawP := range plugins {
		p := rawP
		if !p.Enabled || !p.Manifest.Permissions.MCP {
			continue
		}
		if len(p.Manifest.MCP.Tools) == 0 && len(p.Manifest.MCP.Resources) == 0 && len(p.Manifest.MCP.Prompts) == 0 {
			continue
		}
		pluginID := p.Manifest.ID
		reg := mcpserver.PluginMCPRegistration{
			PluginID: pluginID,
		}
		for _, rawTool := range p.Manifest.MCP.Tools {
			t := rawTool
			toolName := strings.TrimSpace(t.Name)
			if toolName == "" {
				continue
			}
			reg.Tools = append(reg.Tools, mcpserver.DynamicToolSpec{
				Name:          toolName,
				Title:         t.Title,
				Description:   t.Description,
				InputSchema:   t.InputSchema,
				ReadOnly:      t.ReadOnly,
				Destructive:   t.Destructive,
				Idempotent:    t.Idempotent,
				RequiresWrite: t.RequiresWrite,
				RequiresTrash: t.RequiresTrash,
				Handler: func(ctx context.Context, args map[string]any) (*mcpserver.DynamicToolResult, error) {
					return h.CallMCPTool(ctx, pluginID, toolName, args)
				},
			})
		}
		for _, rawRes := range p.Manifest.MCP.Resources {
			r := rawRes
			uri := strings.TrimSpace(r.URI)
			if uri == "" {
				continue
			}
			reg.Resources = append(reg.Resources, mcpserver.DynamicResourceSpec{
				URI:         uri,
				Name:        r.Name,
				Title:       r.Title,
				Description: r.Description,
				MIMEType:    r.MIMEType,
				Handler: func(ctx context.Context, reqURI string) (*mcpserver.DynamicResourceResult, error) {
					return h.CallMCPResource(ctx, pluginID, reqURI)
				},
			})
		}
		for _, rawPrompt := range p.Manifest.MCP.Prompts {
			pr := rawPrompt
			promptName := strings.TrimSpace(pr.Name)
			if promptName == "" {
				continue
			}
			argsSpec := make([]mcpserver.DynamicPromptArgument, 0, len(pr.Arguments))
			for _, a := range pr.Arguments {
				argsSpec = append(argsSpec, mcpserver.DynamicPromptArgument{
					Name:        a.Name,
					Description: a.Description,
					Required:    a.Required,
				})
			}
			reg.Prompts = append(reg.Prompts, mcpserver.DynamicPromptSpec{
				Name:        promptName,
				Title:       pr.Title,
				Description: pr.Description,
				Arguments:   argsSpec,
				Handler: func(ctx context.Context, args map[string]string) (*mcpserver.DynamicPromptResult, error) {
					return h.CallMCPPrompt(ctx, pluginID, promptName, args)
				},
			})
		}
		regs = append(regs, reg)
	}
	return regs
}

func (h *Host) CallSearchHook(ctx context.Context, pluginID string, input map[string]any) (map[string]any, error) {
	p, ok := h.Get(pluginID)
	if !ok || !p.Enabled {
		return nil, errors.New("search plugin is not enabled")
	}
	var out map[string]any
	if err := h.callContext(ctx, p, "search", input, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (h *Host) CallIndexItemHook(ctx context.Context, pluginID string, item map[string]any) error {
	p, ok := h.Get(pluginID)
	if !ok || !p.Enabled {
		return nil
	}
	if !hasHook(p.Manifest, "indexItem") {
		return nil
	}
	return h.callContext(ctx, p, "indexItem", map[string]any{"item": item}, nil)
}

func normalizeDynamicToolResult(raw any) *mcpserver.DynamicToolResult {
	if raw == nil {
		return &mcpserver.DynamicToolResult{
			Content: []mcpserver.DynamicContentBlock{{Type: "text", Text: "{}"}},
		}
	}
	if s, ok := raw.(string); ok {
		return &mcpserver.DynamicToolResult{
			Content: []mcpserver.DynamicContentBlock{{Type: "text", Text: s}},
		}
	}
	if m, ok := raw.(map[string]any); ok {
		if _, hasContent := m["content"]; hasContent {
			if b, err := json.Marshal(m); err == nil {
				var parsed mcpserver.DynamicToolResult
				if err := json.Unmarshal(b, &parsed); err == nil {
					return &parsed
				}
			}
		}
		if errStr, ok := m["error"].(string); ok && strings.TrimSpace(errStr) != "" {
			return &mcpserver.DynamicToolResult{IsError: true, Error: errStr}
		}
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return &mcpserver.DynamicToolResult{IsError: true, Error: err.Error()}
	}
	return &mcpserver.DynamicToolResult{
		Content: []mcpserver.DynamicContentBlock{{Type: "text", Text: string(b)}},
	}
}

const maxPluginSkillBytes = 512 << 10

func (h *Host) BuildSkillReferences() []skills.SkillReference {
	plugins := h.Plugins()
	refs := make([]skills.SkillReference, 0)
	for _, p := range plugins {
		if !p.Enabled {
			continue
		}
		pluginID := strings.TrimSpace(p.Manifest.ID)
		pluginName := strings.TrimSpace(p.Manifest.Name)
		if pluginName == "" {
			pluginName = pluginID
		}
		toolNames := collectPluginMCPToolNames(p.Manifest)
		pluginRefs := make([]skills.SkillReference, 0)

		if len(p.Manifest.Skills) > 0 && strings.TrimSpace(p.Dir) != "" {
			for idx, sk := range p.Manifest.Skills {
				content, ok := readPluginSkillFile(p.Dir, sk.Path)
				if !ok {
					continue
				}
				name := strings.TrimSpace(sk.Name)
				if name == "" {
					name = pluginName
				}
				desc := strings.TrimSpace(sk.Description)
				if desc == "" {
					desc = strings.TrimSpace(p.Manifest.Description)
				}
				skillID := strings.TrimSpace(sk.ID)
				if skillID == "" && len(p.Manifest.Skills) > 1 {
					skillID = fmt.Sprintf("skill-%d", idx+1)
				}
				var refTools []string
				if len(pluginRefs) == 0 && len(toolNames) > 0 {
					refTools = toolNames
				}
				pluginRefs = append(pluginRefs, skills.SkillReference{
					PluginID:    pluginID,
					PluginName:  pluginName,
					SkillID:     skillID,
					Name:        name,
					Description: desc,
					Tools:       refTools,
					Content:     content,
				})
			}
		} else if strings.TrimSpace(p.Dir) != "" {
			if content, ok := readPluginSkillFile(p.Dir, "SKILL.md"); ok {
				pluginRefs = append(pluginRefs, skills.SkillReference{
					PluginID:    pluginID,
					PluginName:  pluginName,
					Name:        pluginName,
					Description: strings.TrimSpace(p.Manifest.Description),
					Tools:       toolNames,
					Content:     content,
				})
			}
		}

		if len(pluginRefs) == 0 && p.Manifest.Permissions.MCP && (len(p.Manifest.MCP.Tools) > 0 || len(p.Manifest.MCP.Resources) > 0 || len(p.Manifest.MCP.Prompts) > 0) {
			generated := renderPluginMCPSkillMarkdown(p.Manifest)
			pluginRefs = append(pluginRefs, skills.SkillReference{
				PluginID:    pluginID,
				PluginName:  pluginName,
				Name:        pluginName,
				Description: strings.TrimSpace(p.Manifest.Description),
				Tools:       toolNames,
				Content:     generated,
				Generated:   true,
			})
		}

		refs = append(refs, pluginRefs...)
	}
	return skills.NormalizeSkillReferences(refs)
}

func collectPluginMCPToolNames(m core.PluginManifest) []string {
	if !m.Permissions.MCP || len(m.MCP.Tools) == 0 {
		return nil
	}
	names := make([]string, 0, len(m.MCP.Tools))
	for _, t := range m.MCP.Tools {
		if name := strings.TrimSpace(t.Name); name != "" {
			names = append(names, name)
		}
	}
	return names
}

func readPluginSkillFile(pluginDir, relPath string) (string, bool) {
	cleanRel, err := core.CleanRelativePluginPath(relPath)
	if err != nil {
		return "", false
	}
	baseAbs, err := filepath.Abs(pluginDir)
	if err != nil {
		return "", false
	}
	targetAbs := filepath.Join(baseAbs, filepath.FromSlash(cleanRel))
	if realBase, err := filepath.EvalSymlinks(baseAbs); err == nil {
		realTarget, tErr := filepath.EvalSymlinks(targetAbs)
		if tErr != nil {
			return "", false
		}
		if !strings.HasPrefix(realTarget, realBase+string(os.PathSeparator)) {
			return "", false
		}
		targetAbs = realTarget
	} else if !strings.HasPrefix(targetAbs, baseAbs+string(os.PathSeparator)) {
		return "", false
	}
	info, err := os.Stat(targetAbs)
	if err != nil || info.IsDir() || info.Size() <= 0 || info.Size() > maxPluginSkillBytes {
		return "", false
	}
	raw, err := os.ReadFile(targetAbs)
	if err != nil {
		return "", false
	}
	content := strings.TrimSpace(string(raw))
	if content == "" {
		return "", false
	}
	return content, true
}

func renderPluginMCPSkillMarkdown(m core.PluginManifest) string {
	var b strings.Builder
	name := strings.TrimSpace(m.Name)
	if name == "" {
		name = m.ID
	}
	fmt.Fprintf(&b, "# %s\n\n", name)
	fmt.Fprintf(&b, "- **Plugin ID**: `%s`\n", m.ID)
	if v := strings.TrimSpace(m.Version); v != "" {
		fmt.Fprintf(&b, "- **Version**: `%s`\n", v)
	}
	if d := strings.TrimSpace(m.Description); d != "" {
		fmt.Fprintf(&b, "\n%s\n", d)
	}
	if len(m.MCP.Tools) > 0 {
		b.WriteString("\n## MCP Tools\n\n")
		for _, t := range m.MCP.Tools {
			mode := "write"
			if t.RequiresTrash {
				mode = "trash permission required"
			} else if t.ReadOnly {
				mode = "read-only"
			}
			title := strings.TrimSpace(t.Title)
			if title != "" && title != t.Name {
				fmt.Fprintf(&b, "### `%s` — %s (%s)\n\n", t.Name, title, mode)
			} else {
				fmt.Fprintf(&b, "### `%s` (%s)\n\n", t.Name, mode)
			}
			if d := strings.TrimSpace(t.Description); d != "" {
				fmt.Fprintf(&b, "%s\n", d)
			}
			if props, ok := t.InputSchema["properties"].(map[string]any); ok && len(props) > 0 {
				required := map[string]bool{}
				if reqList, ok := t.InputSchema["required"].([]any); ok {
					for _, item := range reqList {
						if s, ok := item.(string); ok {
							required[s] = true
						}
					}
				}
				keys := make([]string, 0, len(props))
				for k := range props {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				b.WriteString("\nParameters:\n")
				for _, k := range keys {
					propMap, _ := props[k].(map[string]any)
					pType, _ := propMap["type"].(string)
					pDesc, _ := propMap["description"].(string)
					reqTag := ""
					if required[k] {
						reqTag = ", required"
					}
					if pType != "" {
						fmt.Fprintf(&b, "- `%s` (%s%s)", k, pType, reqTag)
					} else {
						fmt.Fprintf(&b, "- `%s`", k)
					}
					if strings.TrimSpace(pDesc) != "" {
						fmt.Fprintf(&b, ": %s", strings.TrimSpace(pDesc))
					}
					b.WriteByte('\n')
				}
			}
			b.WriteByte('\n')
		}
	}
	if len(m.MCP.Resources) > 0 {
		b.WriteString("## MCP Resources\n\n")
		for _, r := range m.MCP.Resources {
			fmt.Fprintf(&b, "- `%s` — %s", r.URI, r.Name)
			if strings.TrimSpace(r.Description) != "" {
				fmt.Fprintf(&b, ": %s", strings.TrimSpace(r.Description))
			}
			b.WriteByte('\n')
		}
		b.WriteByte('\n')
	}
	if len(m.MCP.Prompts) > 0 {
		b.WriteString("## MCP Prompts\n\n")
		for _, pr := range m.MCP.Prompts {
			fmt.Fprintf(&b, "- `%s`", pr.Name)
			if strings.TrimSpace(pr.Description) != "" {
				fmt.Fprintf(&b, ": %s", strings.TrimSpace(pr.Description))
			}
			b.WriteByte('\n')
		}
		b.WriteByte('\n')
	}
	return strings.TrimSpace(b.String()) + "\n"
}
