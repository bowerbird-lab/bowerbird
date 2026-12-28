package mcpserver

import (
	"context"
	"encoding/base64"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestDynamicMCPPluginRouting(t *testing.T) {
	ctx := context.Background()
	backend := &fakeBackend{settings: DefaultSettings()}
	srv := New(backend)

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	ct, st := mcp.NewInMemoryTransports()
	if _, err := srv.MCPServer().Connect(ctx, st, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	sess, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer sess.Close()

	srv.RegisterPluginMCP(PluginMCPRegistration{
		PluginID: "official.ai-search",
		Tools: []DynamicToolSpec{
			{
				Name:        "plugin_vector_search",
				Title:       "Plugin Vector Search",
				Description: "Search library images using plugin SQLite vector index",
				ReadOnly:    true,
				InputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"query": map[string]any{"type": "string"},
					},
					"required": []string{"query"},
				},
				Handler: func(_ context.Context, args map[string]any) (*DynamicToolResult, error) {
					q, _ := args["query"].(string)
					return &DynamicToolResult{
						Content: []DynamicContentBlock{
							{Type: "text", Text: "matched:" + q},
							{Type: "image", Data: base64.StdEncoding.EncodeToString([]byte{0x89, 0x50, 0x4E, 0x47}), MIMEType: "image/png"},
						},
					}, nil
				},
			},
			{
				Name:          "plugin_reindex",
				Description:   "Write-gated dynamic tool",
				RequiresWrite: true,
				Handler: func(_ context.Context, _ map[string]any) (*DynamicToolResult, error) {
					return &DynamicToolResult{Content: []DynamicContentBlock{{Type: "text", Text: "ok"}}}, nil
				},
			},
		},
	})

	listRes, err := sess.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	found := false
	for _, tool := range listRes.Tools {
		if tool.Name == "plugin_vector_search" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected dynamically registered tool plugin_vector_search in ListTools")
	}

	callRes, err := sess.CallTool(ctx, &mcp.CallToolParams{
		Name:      "plugin_vector_search",
		Arguments: map[string]any{"query": "cyberpunk"},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if callRes.IsError || len(callRes.Content) != 2 {
		t.Fatalf("unexpected call result: isError=%v len=%d", callRes.IsError, len(callRes.Content))
	}
	tc, ok := callRes.Content[0].(*mcp.TextContent)
	if !ok || tc.Text != "matched:cyberpunk" {
		t.Fatalf("unexpected text content: %#v", callRes.Content[0])
	}
	if _, ok := callRes.Content[1].(*mcp.ImageContent); !ok {
		t.Fatalf("expected ImageContent as second block")
	}

	backend.settings.AllowWrite = false
	writeRes, err := sess.CallTool(ctx, &mcp.CallToolParams{Name: "plugin_reindex"})
	if err != nil {
		t.Fatalf("CallTool write-gated: %v", err)
	}
	if !writeRes.IsError {
		t.Fatalf("expected write-gated tool to return error when AllowWrite is false")
	}

	srv.UnregisterPluginMCP("official.ai-search")
	listAfter, err := sess.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools after unregister: %v", err)
	}
	for _, tool := range listAfter.Tools {
		if tool.Name == "plugin_vector_search" {
			t.Fatalf("expected plugin_vector_search to be removed after UnregisterPluginMCP")
		}
	}
}
