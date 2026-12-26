package nsapp

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"bowerbird/core"
	"bowerbird/pkg/mcpserver"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestHeaderMCPActivityIndicator(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "StatusLib"); err != nil {
		t.Fatalf("create library: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)

	ws := NewWorkspace(host, svc)
	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1280, 820))
	ws.RefreshAll()
	app.Settle()

	if nodes := app.Query("id:header-mcp-status-btn"); len(nodes) != 0 {
		t.Fatalf("expected MCP status indicator to be hidden when idle")
	}

	now := time.Now().UnixMilli()
	host.Emit(core.MCPActivityChangedEvent, mcpserver.ActivitySnapshot{
		ActiveCount: 1,
		Active: []mcpserver.ActivityCall{
			{
				ID:         "mcp-1",
				Kind:       mcpserver.ActivityKindTool,
				Name:       "search_items",
				ClientName: "Claude Code",
				Summary:    "blue landscape",
				Status:     mcpserver.ActivityStatusRunning,
				StartedAt:  now,
			},
		},
		LastUpdatedAt: now,
	})
	app.Settle()

	btn := app.Find("id:header-mcp-status-btn")
	if btn == nil {
		t.Fatalf("expected MCP status indicator to be visible when agent calls MCP")
	}
	if app.Find("id:header-mcp-wave-canvas") == nil {
		t.Fatalf("expected MCP wave matrix canvas to be rendered")
	}
	if btn.Frame.Size.Width != 32 || btn.Frame.Size.Height != 32 {
		t.Fatalf("MCP status button size = %vx%v, want 32x32", btn.Frame.Size.Width, btn.Frame.Size.Height)
	}

	app.Hover("id:header-mcp-status-trigger")
	app.Settle()

	if app.Find("id:header-mcp-status-popover") == nil {
		t.Fatalf("expected MCP status detail popover to open on hover")
	}
	texts := app.Texts()
	if !slices.Contains(texts, "search_items") {
		t.Fatalf("expected popover to display active tool name search_items, got %v", texts)
	}
	hasClient := false
	for _, txt := range texts {
		if strings.Contains(txt, "Claude Code") {
			hasClient = true
			break
		}
	}
	if !hasClient {
		t.Fatalf("expected popover to display client name Claude Code, got %v", texts)
	}

	updateSettingsPrefs(host, ws, func(p *Prefs) { p.MotionMode = MotionEnabled })
	app.Settle()

	app.HoverOut()
	app.Settle()

	host.Emit(core.MCPActivityChangedEvent, mcpserver.ActivitySnapshot{
		ActiveCount: 0,
		Recent: []mcpserver.ActivityCall{
			{
				ID:         "mcp-1",
				Kind:       mcpserver.ActivityKindTool,
				Name:       "search_items",
				ClientName: "Claude Code",
				Status:     mcpserver.ActivityStatusDone,
				StartedAt:  now,
				EndedAt:    now + 25,
				DurationMs: 25,
			},
		},
		LastUpdatedAt: time.Now().UnixMilli(),
	})
	app.Settle()

	canvas1 := app.Find("id:header-mcp-wave-canvas")
	if canvas1 == nil || len(canvas1.Ops) == 0 {
		t.Fatalf("expected MCP wave canvas drawing ops during linger window")
	}
	ops1 := canvas1.Ops

	app.Advance(300 * time.Millisecond)
	canvas2 := app.Find("id:header-mcp-wave-canvas")
	if canvas2 == nil || len(canvas2.Ops) == 0 {
		t.Fatalf("expected MCP wave canvas after 300ms")
	}
	if reflect.DeepEqual(ops1, canvas2.Ops) {
		t.Fatalf("expected MCP wave canvas ops to animate after 300ms")
	}
	ops2 := canvas2.Ops

	app.Advance(1300 * time.Millisecond)
	canvas3 := app.Find("id:header-mcp-wave-canvas")
	if canvas3 == nil || len(canvas3.Ops) == 0 {
		t.Fatalf("expected MCP wave canvas to keep looping across cycles")
	}
	if reflect.DeepEqual(ops2, canvas3.Ops) {
		t.Fatalf("expected MCP wave canvas ops to continue looping across cycles")
	}

	updateSettingsPrefs(host, ws, func(p *Prefs) { p.MotionMode = MotionReduced })
	app.Settle()
	canvasReduced1 := app.Find("id:header-mcp-wave-canvas")
	if canvasReduced1 == nil {
		t.Fatalf("expected MCP wave canvas in reduced motion mode")
	}
	reducedOps := canvasReduced1.Ops
	app.Advance(300 * time.Millisecond)
	canvasReduced2 := app.Find("id:header-mcp-wave-canvas")
	if canvasReduced2 == nil {
		t.Fatalf("expected MCP wave canvas in reduced motion mode after advance")
	}
	if !reflect.DeepEqual(reducedOps, canvasReduced2.Ops) {
		t.Fatalf("expected MCP wave canvas to remain static when MotionReduced is set")
	}
}
