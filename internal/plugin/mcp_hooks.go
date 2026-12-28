package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"bowerbird/pkg/mcpserver"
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
