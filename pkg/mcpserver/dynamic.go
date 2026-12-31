package mcpserver

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type DynamicContentBlock struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	Data     string `json:"data,omitempty"`
	MIMEType string `json:"mimeType,omitempty"`
}

type DynamicToolResult struct {
	Content []DynamicContentBlock `json:"content,omitempty"`
	IsError bool                  `json:"isError,omitempty"`
	Error   string                `json:"error,omitempty"`
}

type DynamicResourceResult struct {
	Text     string `json:"text,omitempty"`
	Blob     string `json:"blob,omitempty"`
	MIMEType string `json:"mimeType,omitempty"`
}

type DynamicPromptMessage struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

type DynamicPromptResult struct {
	Description string                 `json:"description,omitempty"`
	Messages    []DynamicPromptMessage `json:"messages,omitempty"`
}

type DynamicToolHandler func(ctx context.Context, args map[string]any) (*DynamicToolResult, error)
type DynamicResourceHandler func(ctx context.Context, uri string) (*DynamicResourceResult, error)
type DynamicPromptHandler func(ctx context.Context, args map[string]string) (*DynamicPromptResult, error)

type DynamicToolSpec struct {
	Name          string
	Title         string
	Description   string
	InputSchema   map[string]any
	ReadOnly      bool
	Destructive   bool
	Idempotent    bool
	RequiresWrite bool
	RequiresTrash bool
	Handler       DynamicToolHandler
}

type DynamicResourceSpec struct {
	URI         string
	Name        string
	Title       string
	Description string
	MIMEType    string
	Handler     DynamicResourceHandler
}

type DynamicPromptArgument struct {
	Name        string
	Description string
	Required    bool
}

type DynamicPromptSpec struct {
	Name        string
	Title       string
	Description string
	Arguments   []DynamicPromptArgument
	Handler     DynamicPromptHandler
}

type PluginMCPRegistration struct {
	PluginID  string
	Tools     []DynamicToolSpec
	Resources []DynamicResourceSpec
	Prompts   []DynamicPromptSpec
}

type DynamicToolSummary struct {
	PluginID    string `json:"pluginId"`
	Name        string `json:"name"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description"`
	ReadOnly    bool   `json:"readOnly,omitempty"`
}

type dynamicRegistry struct {
	mu              sync.Mutex
	pluginTools     map[string][]string
	pluginResources map[string][]string
	pluginPrompts   map[string][]string
	toolSummaries   map[string]DynamicToolSummary
}

func newDynamicRegistry() *dynamicRegistry {
	return &dynamicRegistry{
		pluginTools:     make(map[string][]string),
		pluginResources: make(map[string][]string),
		pluginPrompts:   make(map[string][]string),
		toolSummaries:   make(map[string]DynamicToolSummary),
	}
}

func (s *Server) RegisterPluginMCP(reg PluginMCPRegistration) {
	if s == nil || s.mcpServer == nil {
		return
	}
	pluginID := strings.TrimSpace(reg.PluginID)
	if pluginID == "" {
		return
	}
	s.dynamic.mu.Lock()
	defer s.dynamic.mu.Unlock()
	s.unregisterPluginLocked(pluginID)
	s.registerPluginLocked(pluginID, reg)
}

func (s *Server) UnregisterPluginMCP(pluginID string) {
	if s == nil || s.mcpServer == nil {
		return
	}
	pluginID = strings.TrimSpace(pluginID)
	if pluginID == "" {
		return
	}
	s.dynamic.mu.Lock()
	defer s.dynamic.mu.Unlock()
	s.unregisterPluginLocked(pluginID)
}

func (s *Server) SyncPluginMCP(regs []PluginMCPRegistration) {
	if s == nil || s.mcpServer == nil {
		return
	}
	s.dynamic.mu.Lock()
	defer s.dynamic.mu.Unlock()

	active := make(map[string]PluginMCPRegistration, len(regs))
	for _, r := range regs {
		id := strings.TrimSpace(r.PluginID)
		if id != "" {
			active[id] = r
		}
	}

	for id := range s.dynamic.pluginTools {
		if _, ok := active[id]; !ok {
			s.unregisterPluginLocked(id)
		}
	}
	for id := range s.dynamic.pluginResources {
		if _, ok := active[id]; !ok {
			s.unregisterPluginLocked(id)
		}
	}
	for id := range s.dynamic.pluginPrompts {
		if _, ok := active[id]; !ok {
			s.unregisterPluginLocked(id)
		}
	}

	for id, reg := range active {
		s.unregisterPluginLocked(id)
		s.registerPluginLocked(id, reg)
	}
}

func (s *Server) ListDynamicTools() []DynamicToolSummary {
	if s == nil || s.dynamic == nil {
		return nil
	}
	s.dynamic.mu.Lock()
	defer s.dynamic.mu.Unlock()
	out := make([]DynamicToolSummary, 0, len(s.dynamic.toolSummaries))
	for _, summary := range s.dynamic.toolSummaries {
		out = append(out, summary)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].PluginID != out[j].PluginID {
			return out[i].PluginID < out[j].PluginID
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func (s *Server) unregisterPluginLocked(pluginID string) {
	if tools := s.dynamic.pluginTools[pluginID]; len(tools) > 0 {
		s.mcpServer.RemoveTools(tools...)
		for _, name := range tools {
			delete(s.dynamic.toolSummaries, name)
		}
		delete(s.dynamic.pluginTools, pluginID)
	}
	if resources := s.dynamic.pluginResources[pluginID]; len(resources) > 0 {
		s.mcpServer.RemoveResources(resources...)
		delete(s.dynamic.pluginResources, pluginID)
	}
	if prompts := s.dynamic.pluginPrompts[pluginID]; len(prompts) > 0 {
		s.mcpServer.RemovePrompts(prompts...)
		delete(s.dynamic.pluginPrompts, pluginID)
	}
}

func (s *Server) registerPluginLocked(pluginID string, reg PluginMCPRegistration) {
	toolNames := make([]string, 0, len(reg.Tools))
	for _, rawSpec := range reg.Tools {
		spec := rawSpec
		name := strings.TrimSpace(spec.Name)
		if name == "" || spec.Handler == nil {
			continue
		}
		schema := spec.InputSchema
		if schema == nil {
			schema = map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			}
		}
		title := strings.TrimSpace(spec.Title)
		if title == "" {
			title = name
		}
		annotations := &mcp.ToolAnnotations{
			Title:           title,
			ReadOnlyHint:    spec.ReadOnly,
			DestructiveHint: boolPtr(spec.Destructive),
			IdempotentHint:  spec.Idempotent,
			OpenWorldHint:   boolPtr(false),
		}
		s.mcpServer.AddTool(&mcp.Tool{
			Name:        name,
			Title:       title,
			Description: strings.TrimSpace(spec.Description),
			InputSchema: schema,
			Annotations: annotations,
		}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			if spec.RequiresTrash {
				if err := s.requireTrash(); err != nil {
					return toolError(err), nil
				}
			} else if spec.RequiresWrite {
				if err := s.requireWrite(); err != nil {
					return toolError(err), nil
				}
			}
			args := map[string]any{}
			if req != nil && req.Params != nil && len(req.Params.Arguments) > 0 {
				if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
					return toolError(fmt.Errorf("invalid arguments: %w", err)), nil
				}
			}
			res, err := spec.Handler(ctx, args)
			if err != nil {
				return toolError(err), nil
			}
			return convertDynamicToolResult(res), nil
		})
		toolNames = append(toolNames, name)
		s.dynamic.toolSummaries[name] = DynamicToolSummary{
			PluginID:    pluginID,
			Name:        name,
			Title:       title,
			Description: strings.TrimSpace(spec.Description),
			ReadOnly:    spec.ReadOnly,
		}
	}
	if len(toolNames) > 0 {
		s.dynamic.pluginTools[pluginID] = toolNames
	}

	resourceURIs := make([]string, 0, len(reg.Resources))
	for _, rawSpec := range reg.Resources {
		spec := rawSpec
		uri := strings.TrimSpace(spec.URI)
		if uri == "" || spec.Handler == nil {
			continue
		}
		mimeType := strings.TrimSpace(spec.MIMEType)
		if mimeType == "" {
			mimeType = "text/plain"
		}
		s.mcpServer.AddResource(&mcp.Resource{
			URI:         uri,
			Name:        strings.TrimSpace(spec.Name),
			Title:       strings.TrimSpace(spec.Title),
			Description: strings.TrimSpace(spec.Description),
			MIMEType:    mimeType,
		}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			targetURI := uri
			if req != nil && req.Params != nil && strings.TrimSpace(req.Params.URI) != "" {
				targetURI = req.Params.URI
			}
			res, err := spec.Handler(ctx, targetURI)
			if err != nil {
				return nil, err
			}
			rc := &mcp.ResourceContents{
				URI:      targetURI,
				MIMEType: mimeType,
			}
			if res != nil {
				if strings.TrimSpace(res.MIMEType) != "" {
					rc.MIMEType = res.MIMEType
				}
				rc.Text = res.Text
				if res.Blob != "" {
					if decoded, decErr := base64.StdEncoding.DecodeString(res.Blob); decErr == nil {
						rc.Blob = decoded
					}
				}
			}
			return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{rc}}, nil
		})
		resourceURIs = append(resourceURIs, uri)
	}
	if len(resourceURIs) > 0 {
		s.dynamic.pluginResources[pluginID] = resourceURIs
	}

	promptNames := make([]string, 0, len(reg.Prompts))
	for _, rawSpec := range reg.Prompts {
		spec := rawSpec
		name := strings.TrimSpace(spec.Name)
		if name == "" || spec.Handler == nil {
			continue
		}
		promptArgs := make([]*mcp.PromptArgument, 0, len(spec.Arguments))
		for _, a := range spec.Arguments {
			promptArgs = append(promptArgs, &mcp.PromptArgument{
				Name:        a.Name,
				Description: a.Description,
				Required:    a.Required,
			})
		}
		s.mcpServer.AddPrompt(&mcp.Prompt{
			Name:        name,
			Title:       strings.TrimSpace(spec.Title),
			Description: strings.TrimSpace(spec.Description),
			Arguments:   promptArgs,
		}, func(ctx context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
			argMap := map[string]string{}
			if req != nil && req.Params != nil && req.Params.Arguments != nil {
				argMap = req.Params.Arguments
			}
			res, err := spec.Handler(ctx, argMap)
			if err != nil {
				return nil, err
			}
			out := &mcp.GetPromptResult{
				Description: spec.Description,
			}
			if res != nil {
				if res.Description != "" {
					out.Description = res.Description
				}
				for _, m := range res.Messages {
					role := mcp.Role(strings.TrimSpace(m.Role))
					if role == "" {
						role = "user"
					}
					out.Messages = append(out.Messages, &mcp.PromptMessage{
						Role:    role,
						Content: &mcp.TextContent{Text: m.Text},
					})
				}
			}
			return out, nil
		})
		promptNames = append(promptNames, name)
	}
	if len(promptNames) > 0 {
		s.dynamic.pluginPrompts[pluginID] = promptNames
	}
}

func convertDynamicToolResult(res *DynamicToolResult) *mcp.CallToolResult {
	if res == nil {
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: "{}"}},
		}
	}
	if res.IsError || strings.TrimSpace(res.Error) != "" {
		msg := strings.TrimSpace(res.Error)
		if msg == "" && len(res.Content) > 0 {
			msg = res.Content[0].Text
		}
		if msg == "" {
			msg = "plugin tool failed"
		}
		return toolError(errors.New(msg))
	}
	contents := make([]mcp.Content, 0, len(res.Content))
	for _, block := range res.Content {
		switch strings.ToLower(strings.TrimSpace(block.Type)) {
		case "image":
			raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(block.Data))
			if err != nil {
				continue
			}
			mime := strings.TrimSpace(block.MIMEType)
			if mime == "" {
				mime = "image/png"
			}
			contents = append(contents, &mcp.ImageContent{
				Data:     raw,
				MIMEType: mime,
			})
		default:
			contents = append(contents, &mcp.TextContent{
				Text: block.Text,
			})
		}
	}
	if len(contents) == 0 {
		contents = append(contents, &mcp.TextContent{Text: "{}"})
	}
	return &mcp.CallToolResult{Content: contents}
}
