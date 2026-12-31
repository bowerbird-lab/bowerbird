package mcpserver

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"bowerbird/skills"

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

func TestDynamicPluginSkillsAggregation(t *testing.T) {
	ctx := context.Background()
	srv := New(&fakeBackend{settings: DefaultSettings()})

	client := mcp.NewClient(&mcp.Implementation{Name: "skill-client", Version: "1.0.0"}, nil)
	ct, st := mcp.NewInMemoryTransports()
	if _, err := srv.MCPServer().Connect(ctx, st, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	sess, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer sess.Close()

	srv.SyncPluginSkills([]skills.SkillReference{
		{
			PluginID:    "example.canvas",
			PluginName:  "Example Canvas",
			Name:        "Example Canvas",
			Description: "Canvas workflow guide",
			Tools:       []string{"canvas_list", "canvas_create"},
			Content:     "# Example Canvas Skill\nUse canvas_list first.",
		},
	})

	mainRes, err := sess.ReadResource(ctx, &mcp.ReadResourceParams{URI: skills.DefaultSkillURI})
	if err != nil || len(mainRes.Contents) != 1 {
		t.Fatalf("read main skill resource: err=%v res=%+v", err, mainRes)
	}
	mainText := mainRes.Contents[0].Text
	if !strings.Contains(mainText, "## Plugin References") || !strings.Contains(mainText, "references/example.canvas.md") || !strings.Contains(mainText, "canvas_list") {
		t.Fatalf("expected main skill to include plugin reference section, got:\n%s", mainText)
	}

	refURI := skills.SkillReferenceURI("example.canvas.md")
	refRes, err := sess.ReadResource(ctx, &mcp.ReadResourceParams{URI: refURI})
	if err != nil || len(refRes.Contents) != 1 || !strings.Contains(refRes.Contents[0].Text, "Use canvas_list first.") {
		t.Fatalf("read plugin skill resource: err=%v res=%+v", err, refRes)
	}

	callMain, err := sess.CallTool(ctx, &mcp.CallToolParams{Name: "get_skill", Arguments: map[string]any{}})
	if err != nil || callMain.IsError {
		t.Fatalf("get_skill main failed: err=%v res=%+v", err, callMain)
	}
	var mainOut getSkillOutput
	if err := json.Unmarshal([]byte(callMain.Content[0].(*mcp.TextContent).Text), &mainOut); err != nil {
		t.Fatalf("decode get_skill main: %v", err)
	}
	if len(mainOut.References) != 1 || mainOut.References[0].Path != "references/example.canvas.md" {
		t.Fatalf("unexpected get_skill references: %+v", mainOut.References)
	}

	callRef, err := sess.CallTool(ctx, &mcp.CallToolParams{Name: "get_skill", Arguments: map[string]any{"reference": "example.canvas"}})
	if err != nil || callRef.IsError {
		t.Fatalf("get_skill reference failed: err=%v res=%+v", err, callRef)
	}
	var refOut getSkillOutput
	if err := json.Unmarshal([]byte(callRef.Content[0].(*mcp.TextContent).Text), &refOut); err != nil {
		t.Fatalf("decode get_skill ref: %v", err)
	}
	if !strings.Contains(refOut.Content, "Use canvas_list first.") {
		t.Fatalf("unexpected get_skill reference content: %+v", refOut)
	}

	srv.SyncPluginSkills(nil)
	if _, err := sess.ReadResource(ctx, &mcp.ReadResourceParams{URI: refURI}); err == nil {
		t.Fatalf("expected removed plugin skill resource to fail reading")
	}
	afterMain, err := sess.ReadResource(ctx, &mcp.ReadResourceParams{URI: skills.DefaultSkillURI})
	if err != nil || strings.Contains(afterMain.Contents[0].Text, "example.canvas.md") {
		t.Fatalf("expected plugin reference removed from main skill: err=%v text=%s", err, afterMain.Contents[0].Text)
	}
}
