package mcpserver

import (
	"context"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestActivityTrackingMiddleware(t *testing.T) {
	backend := &fakeBackend{settings: DefaultSettings()}
	srv := New(backend)

	var (
		mu        sync.Mutex
		snapshots []ActivitySnapshot
	)
	srv.SetActivityObserver(func(snap ActivitySnapshot) {
		mu.Lock()
		snapshots = append(snapshots, snap)
		mu.Unlock()
	})

	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	if _, err := srv.MCPServer().Connect(ctx, st, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	client := mcp.NewClient(&mcp.Implementation{
		Name:    "claude-code",
		Title:   "Claude Code",
		Version: "1.0.0",
	}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer func() { _ = cs.Close() }()

	if _, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "search_items",
		Arguments: map[string]any{"query": "sunset", "tags": []string{"photo", "warm"}},
	}); err != nil {
		t.Fatalf("CallTool search_items: %v", err)
	}

	mu.Lock()
	got := append([]ActivitySnapshot(nil), snapshots...)
	mu.Unlock()

	if len(got) != 2 {
		t.Fatalf("expected 2 activity snapshots (begin + finish), got %d", len(got))
	}
	begin := got[0]
	if begin.ActiveCount != 1 || len(begin.Active) != 1 {
		t.Fatalf("begin snapshot ActiveCount=%d len=%d, want 1", begin.ActiveCount, len(begin.Active))
	}
	if begin.Active[0].Name != "search_items" || begin.Active[0].Status != ActivityStatusRunning {
		t.Fatalf("begin call = %+v", begin.Active[0])
	}
	if begin.Active[0].ClientName != "Claude Code" {
		t.Fatalf("begin ClientName = %q, want Claude Code", begin.Active[0].ClientName)
	}
	if begin.Active[0].Summary != "sunset · #photo, #warm" {
		t.Fatalf("begin Summary = %q", begin.Active[0].Summary)
	}

	end := got[1]
	if end.ActiveCount != 0 || len(end.Recent) != 1 {
		t.Fatalf("end snapshot ActiveCount=%d recent=%d, want 0 and 1", end.ActiveCount, len(end.Recent))
	}
	if end.Recent[0].Status != ActivityStatusDone || end.Recent[0].Name != "search_items" {
		t.Fatalf("end recent call = %+v", end.Recent[0])
	}
}
