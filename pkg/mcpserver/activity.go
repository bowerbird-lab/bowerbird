package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	ActivityKindTool     = "tool"
	ActivityKindResource = "resource"
	ActivityKindPrompt   = "prompt"

	ActivityStatusRunning = "running"
	ActivityStatusDone    = "done"
	ActivityStatusError   = "error"

	maxRecentActivityCalls = 8
)

type ActivityCall struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	ClientName string `json:"clientName,omitempty"`
	Summary    string `json:"summary,omitempty"`
	Status     string `json:"status"`
	Error      string `json:"error,omitempty"`
	StartedAt  int64  `json:"startedAt"`
	EndedAt    int64  `json:"endedAt,omitempty"`
	DurationMs int64  `json:"durationMs,omitempty"`
}

type ActivitySnapshot struct {
	ActiveCount   int            `json:"activeCount"`
	Active        []ActivityCall `json:"active,omitempty"`
	Recent        []ActivityCall `json:"recent,omitempty"`
	LastUpdatedAt int64          `json:"lastUpdatedAt,omitempty"`
}

type activityTracker struct {
	mu            sync.Mutex
	seq           uint64
	active        []ActivityCall
	recent        []ActivityCall
	lastUpdatedAt int64
	observer      func(ActivitySnapshot)
}

func newActivityTracker() *activityTracker {
	return &activityTracker{}
}

func (t *activityTracker) setObserver(fn func(ActivitySnapshot)) {
	t.mu.Lock()
	t.observer = fn
	t.mu.Unlock()
}

func (t *activityTracker) snapshot() ActivitySnapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.snapshotLocked()
}

func (t *activityTracker) snapshotLocked() ActivitySnapshot {
	active := make([]ActivityCall, len(t.active))
	copy(active, t.active)
	recent := make([]ActivityCall, len(t.recent))
	copy(recent, t.recent)
	return ActivitySnapshot{
		ActiveCount:   len(active),
		Active:        active,
		Recent:        recent,
		LastUpdatedAt: t.lastUpdatedAt,
	}
}

func (t *activityTracker) begin(kind, name, clientName, summary string) string {
	now := time.Now().UnixMilli()
	t.mu.Lock()
	t.seq++
	id := "mcp-" + strconv.FormatUint(t.seq, 10)
	call := ActivityCall{
		ID:         id,
		Kind:       kind,
		Name:       name,
		ClientName: clientName,
		Summary:    summary,
		Status:     ActivityStatusRunning,
		StartedAt:  now,
	}
	t.active = append([]ActivityCall{call}, t.active...)
	t.lastUpdatedAt = now
	snap := t.snapshotLocked()
	obs := t.observer
	t.mu.Unlock()
	if obs != nil {
		obs(snap)
	}
	return id
}

func (t *activityTracker) finish(id, errMsg string) {
	now := time.Now().UnixMilli()
	t.mu.Lock()
	idx := -1
	for i := range t.active {
		if t.active[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.mu.Unlock()
		return
	}
	call := t.active[idx]
	t.active = append(t.active[:idx], t.active[idx+1:]...)
	call.EndedAt = now
	if now >= call.StartedAt {
		call.DurationMs = now - call.StartedAt
	}
	if errMsg != "" {
		call.Status = ActivityStatusError
		call.Error = truncateActivityText(errMsg, 120)
	} else {
		call.Status = ActivityStatusDone
	}
	t.recent = append([]ActivityCall{call}, t.recent...)
	if len(t.recent) > maxRecentActivityCalls {
		t.recent = t.recent[:maxRecentActivityCalls]
	}
	t.lastUpdatedAt = now
	snap := t.snapshotLocked()
	obs := t.observer
	t.mu.Unlock()
	if obs != nil {
		obs(snap)
	}
}

func (s *Server) SetActivityObserver(fn func(ActivitySnapshot)) {
	if s == nil || s.activity == nil {
		return
	}
	s.activity.setObserver(fn)
}

func (s *Server) ActivitySnapshot() ActivitySnapshot {
	if s == nil || s.activity == nil {
		return ActivitySnapshot{}
	}
	return s.activity.snapshot()
}

func (s *Server) activityMiddleware() mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			kind, name, summary, tracked := describeMCPRequest(method, req)
			if !tracked || s.activity == nil {
				return next(ctx, method, req)
			}
			clientName := extractClientName(req)
			id := s.activity.begin(kind, name, clientName, summary)
			res, err := next(ctx, method, req)
			errMsg := extractMCPError(res, err)
			s.activity.finish(id, errMsg)
			return res, err
		}
	}
}

func describeMCPRequest(method string, req mcp.Request) (kind, name, summary string, tracked bool) {
	if req == nil {
		return "", "", "", false
	}
	switch method {
	case "tools/call":
		if p, ok := req.GetParams().(*mcp.CallToolParamsRaw); ok && p != nil {
			toolName := strings.TrimSpace(p.Name)
			if toolName == "" {
				toolName = "tool"
			}
			return ActivityKindTool, toolName, summarizeToolArguments(p.Arguments), true
		}
		return ActivityKindTool, "tool", "", true
	case "resources/read":
		if p, ok := req.GetParams().(*mcp.ReadResourceParams); ok && p != nil {
			uri := strings.TrimSpace(p.URI)
			if uri == "" {
				uri = "resource"
			}
			return ActivityKindResource, uri, "", true
		}
		return ActivityKindResource, "resource", "", true
	case "prompts/get":
		if p, ok := req.GetParams().(*mcp.GetPromptParams); ok && p != nil {
			promptName := strings.TrimSpace(p.Name)
			if promptName == "" {
				promptName = "prompt"
			}
			return ActivityKindPrompt, promptName, "", true
		}
		return ActivityKindPrompt, "prompt", "", true
	default:
		return "", "", "", false
	}
}

func extractClientName(req mcp.Request) string {
	if req == nil {
		return ""
	}
	ss, ok := req.GetSession().(*mcp.ServerSession)
	if !ok || ss == nil {
		return ""
	}
	init := ss.InitializeParams()
	if init == nil || init.ClientInfo == nil {
		return ""
	}
	if title := strings.TrimSpace(init.ClientInfo.Title); title != "" {
		return title
	}
	return strings.TrimSpace(init.ClientInfo.Name)
}

func extractMCPError(res mcp.Result, err error) string {
	if err != nil {
		return strings.TrimSpace(err.Error())
	}
	ctr, ok := res.(*mcp.CallToolResult)
	if !ok || ctr == nil || !ctr.IsError {
		return ""
	}
	for _, c := range ctr.Content {
		if tc, ok := c.(*mcp.TextContent); ok && tc != nil {
			if txt := strings.TrimSpace(tc.Text); txt != "" {
				return txt
			}
		}
	}
	return "tool call failed"
}

func summarizeToolArguments(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil || len(m) == 0 {
		return ""
	}
	keys := []string{
		"query",
		"text",
		"name",
		"item_id",
		"canvas_id",
		"folder_id",
		"nav",
		"window_key",
		"library",
		"kind",
		"tags",
		"item_ids",
		"items",
		"updates",
		"count",
		"file_path",
		"url",
	}
	parts := make([]string, 0, 2)
	for _, k := range keys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		part := formatSummaryField(k, v)
		if part == "" {
			continue
		}
		parts = append(parts, part)
		if len(parts) >= 2 {
			break
		}
	}
	return strings.Join(parts, " · ")
}

func formatSummaryField(key string, val any) string {
	switch v := val.(type) {
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return ""
		}
		if key == "file_path" {
			s = filepath.Base(s)
		}
		return truncateActivityText(s, 36)
	case float64:
		if v == float64(int64(v)) {
			return fmt.Sprintf("%s=%d", key, int64(v))
		}
		return fmt.Sprintf("%s=%.2f", key, v)
	case []any:
		if len(v) == 0 {
			return ""
		}
		if key == "tags" {
			names := make([]string, 0, min(len(v), 3))
			for _, elem := range v {
				if s, ok := elem.(string); ok && strings.TrimSpace(s) != "" {
					names = append(names, strings.TrimSpace(s))
					if len(names) >= 3 {
						break
					}
				}
			}
			if len(names) > 0 {
				suffix := ""
				if len(v) > len(names) {
					suffix = fmt.Sprintf(" +%d", len(v)-len(names))
				}
				return truncateActivityText("#"+strings.Join(names, ", #")+suffix, 36)
			}
		}
		return fmt.Sprintf("%d items", len(v))
	default:
		return ""
	}
}

func truncateActivityText(s string, maxRunes int) string {
	s = strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	if maxRunes <= 1 {
		return string(runes[:maxRunes])
	}
	return string(runes[:maxRunes-1]) + "…"
}
