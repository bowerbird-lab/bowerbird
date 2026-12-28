package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/MoeForge/moejs"
)

const (
	TaskStatusRunning   = "running"
	TaskStatusCompleted = "completed"
	TaskStatusFailed    = "failed"
	TaskStatusCancelled = "cancelled"

	maxFinishedTasksPerPlugin = 64
)

type PluginTask struct {
	ID             string         `json:"id"`
	PluginID       string         `json:"pluginId"`
	Kind           string         `json:"kind"`
	Status         string         `json:"status"`
	Label          string         `json:"label,omitempty"`
	Meta           map[string]any `json:"meta,omitempty"`
	Result         any            `json:"result,omitempty"`
	Error          string         `json:"error,omitempty"`
	OnCompleteHook string         `json:"onCompleteHook,omitempty"`
	Applied        bool           `json:"applied,omitempty"`
	Acked          bool           `json:"acked,omitempty"`
	CreatedAt      int64          `json:"createdAt"`
	UpdatedAt      int64          `json:"updatedAt"`
	FinishedAt     int64          `json:"finishedAt,omitempty"`
}

type TaskStartRequest struct {
	Kind           string         `json:"kind"`
	Label          string         `json:"label,omitempty"`
	Args           map[string]any `json:"args,omitempty"`
	Meta           map[string]any `json:"meta,omitempty"`
	OnCompleteHook string         `json:"onCompleteHook,omitempty"`
}

type taskEntry struct {
	task   PluginTask
	cancel context.CancelFunc
}

type taskSubscriber struct {
	id uint64
	fn func(PluginTask) bool
}

type taskManager struct {
	host        *Host
	mu          sync.Mutex
	seq         atomic.Uint64
	subSeq      atomic.Uint64
	tasks       map[string]*taskEntry
	subscribers map[string][]taskSubscriber
	rootCtx     context.Context
	rootCancel  context.CancelFunc
}

func newTaskManager(h *Host) *taskManager {
	ctx, cancel := context.WithCancel(context.Background())
	return &taskManager{
		host:        h,
		tasks:       make(map[string]*taskEntry),
		subscribers: make(map[string][]taskSubscriber),
		rootCtx:     ctx,
		rootCancel:  cancel,
	}
}

func (tm *taskManager) closeAll() {
	if tm == nil {
		return
	}
	tm.rootCancel()
	tm.mu.Lock()
	for _, e := range tm.tasks {
		if e.cancel != nil {
			e.cancel()
		}
	}
	tm.subscribers = make(map[string][]taskSubscriber)
	tm.mu.Unlock()
}

func cloneTask(t PluginTask) PluginTask {
	cp := t
	if len(t.Meta) > 0 {
		cp.Meta = make(map[string]any, len(t.Meta))
		maps.Copy(cp.Meta, t.Meta)
	}
	return cp
}

func (h *Host) SubscribeTasks(pluginID string, fn func(PluginTask) bool) func() {
	if h == nil || h.taskMgr == nil || fn == nil {
		return func() {}
	}
	pluginID = strings.TrimSpace(pluginID)
	if pluginID == "" {
		return func() {}
	}
	id := h.taskMgr.subSeq.Add(1)
	h.taskMgr.mu.Lock()
	h.taskMgr.subscribers[pluginID] = append(h.taskMgr.subscribers[pluginID], taskSubscriber{id: id, fn: fn})
	h.taskMgr.mu.Unlock()
	return func() {
		h.taskMgr.mu.Lock()
		subs := h.taskMgr.subscribers[pluginID]
		next := make([]taskSubscriber, 0, len(subs))
		for _, s := range subs {
			if s.id != id {
				next = append(next, s)
			}
		}
		if len(next) == 0 {
			delete(h.taskMgr.subscribers, pluginID)
		} else {
			h.taskMgr.subscribers[pluginID] = next
		}
		h.taskMgr.mu.Unlock()
	}
}

func (tm *taskManager) notify(pluginID string, snap PluginTask) int {
	tm.mu.Lock()
	subs := append([]taskSubscriber(nil), tm.subscribers[pluginID]...)
	tm.mu.Unlock()
	delivered := 0
	for _, s := range subs {
		if s.fn != nil && s.fn(cloneTask(snap)) {
			delivered++
		}
	}
	return delivered
}

func (tm *taskManager) pruneLocked(pluginID string) {
	var finished []*taskEntry
	for _, e := range tm.tasks {
		if e.task.PluginID == pluginID && e.task.Status != TaskStatusRunning {
			finished = append(finished, e)
		}
	}
	if len(finished) <= maxFinishedTasksPerPlugin {
		return
	}
	sort.Slice(finished, func(i, j int) bool {
		if finished[i].task.Acked != finished[j].task.Acked {
			return finished[i].task.Acked
		}
		return finished[i].task.FinishedAt < finished[j].task.FinishedAt
	})
	excess := len(finished) - maxFinishedTasksPerPlugin
	for i := 0; i < excess; i++ {
		delete(tm.tasks, finished[i].task.ID)
	}
}

func (h *Host) StartPluginTask(pl *Plugin, req TaskStartRequest) (PluginTask, error) {
	if h == nil || h.taskMgr == nil {
		return PluginTask{}, errors.New("task manager unavailable")
	}
	if pl == nil {
		return PluginTask{}, errors.New("plugin is required")
	}
	kind := strings.TrimSpace(req.Kind)
	switch kind {
	case "ai.chat", "ai.generateImage", "ai.generateVideo", "ai.request":
		if !pl.Manifest.Permissions.AI {
			return PluginTask{}, errors.New("ai permission not granted")
		}
		if (kind == "ai.generateImage" || kind == "ai.generateVideo") && req.Args != nil {
			if save, _ := req.Args["saveToLibrary"].(bool); save && !hasAssetPermission(pl.Manifest, "write") {
				return PluginTask{}, errors.New("asset write permission denied for saveToLibrary")
			}
		}
	case "service":
		if !pl.Manifest.Permissions.Plugins && !hasHook(pl.Manifest, "service") {
			return PluginTask{}, errors.New("plugins permission or service hook required")
		}
	default:
		return PluginTask{}, fmt.Errorf("unsupported background task kind %q", kind)
	}

	hookName := strings.TrimSpace(req.OnCompleteHook)
	if hookName == "" && hasHook(pl.Manifest, "taskCompleted") {
		hookName = "taskCompleted"
	}
	if hookName != "" && !hasHook(pl.Manifest, hookName) {
		return PluginTask{}, fmt.Errorf("task onCompleteHook %q is not declared in plugin hooks", hookName)
	}

	id := fmt.Sprintf("task_%d", h.taskMgr.seq.Add(1))
	now := time.Now().UnixMilli()
	meta := make(map[string]any, len(req.Meta))
	maps.Copy(meta, req.Meta)

	taskCtx, cancel := context.WithCancel(h.taskMgr.rootCtx)
	entry := &taskEntry{
		task: PluginTask{
			ID:             id,
			PluginID:       pl.Manifest.ID,
			Kind:           kind,
			Status:         TaskStatusRunning,
			Label:          strings.TrimSpace(req.Label),
			Meta:           meta,
			OnCompleteHook: hookName,
			CreatedAt:      now,
			UpdatedAt:      now,
		},
		cancel: cancel,
	}

	h.taskMgr.mu.Lock()
	h.taskMgr.tasks[id] = entry
	snap := cloneTask(entry.task)
	h.taskMgr.mu.Unlock()

	h.logPlugin("info", pl, "task.start", fmt.Sprintf("id=%s kind=%s hook=%s", id, kind, hookName), 0)
	h.taskMgr.notify(pl.Manifest.ID, snap)

	argsCopy := make(map[string]any, len(req.Args))
	maps.Copy(argsCopy, req.Args)

	go h.runPluginTask(taskCtx, pl, id, kind, argsCopy)
	return snap, nil
}

func (h *Host) runPluginTask(ctx context.Context, pl *Plugin, id, kind string, args map[string]any) {
	started := time.Now()
	var res any
	var err error

	switch kind {
	case "ai.chat", "ai.generateImage", "ai.generateVideo", "ai.request":
		res, err = h.handleAIHostCall(ctx, pl, kind, args)
	case "service":
		target, _ := args["target"].(string)
		if strings.TrimSpace(target) == "" {
			target = pl.Manifest.ID
		}
		method, _ := args["method"].(string)
		svcArgs, _ := args["args"].(map[string]any)
		res, err = h.CallPluginService(ctx, target, method, svcArgs)
	}

	var normalizedRes any
	if err == nil && res != nil {
		if raw, mErr := json.Marshal(res); mErr == nil {
			_ = json.Unmarshal(raw, &normalizedRes)
		} else {
			normalizedRes = res
		}
	}

	now := time.Now().UnixMilli()
	tm := h.taskMgr
	tm.mu.Lock()
	entry, ok := tm.tasks[id]
	if !ok {
		tm.mu.Unlock()
		return
	}
	if entry.task.Status == TaskStatusCancelled {
		tm.mu.Unlock()
		return
	}
	if err != nil {
		if errors.Is(err, context.Canceled) || ctx.Err() != nil {
			entry.task.Status = TaskStatusCancelled
			entry.task.Error = "cancelled"
		} else {
			entry.task.Status = TaskStatusFailed
			entry.task.Error = err.Error()
		}
	} else {
		entry.task.Status = TaskStatusCompleted
		entry.task.Result = normalizedRes
	}
	entry.task.UpdatedAt = now
	entry.task.FinishedAt = now
	entry.cancel = nil
	snap := cloneTask(entry.task)
	tm.pruneLocked(pl.Manifest.ID)
	tm.mu.Unlock()

	if snap.Status == TaskStatusFailed {
		h.logPlugin("error", pl, "task.failed", fmt.Sprintf("id=%s kind=%s err=%s", id, kind, snap.Error), time.Since(started).Milliseconds())
	} else {
		h.logPlugin("info", pl, "task."+snap.Status, fmt.Sprintf("id=%s kind=%s", id, kind), time.Since(started).Milliseconds())
	}

	delivered := tm.notify(pl.Manifest.ID, snap)
	if delivered == 0 && snap.Status != TaskStatusCancelled && snap.OnCompleteHook != "" {
		h.invokeHeadlessTaskComplete(pl, snap)
	}
}

func (h *Host) invokeHeadlessTaskComplete(pl *Plugin, snap PluginTask) {
	if h == nil || pl == nil || snap.OnCompleteHook == "" {
		return
	}
	livePl, ok := h.Get(pl.Manifest.ID)
	if !ok || !livePl.Enabled {
		return
	}
	var hookRes map[string]any
	err := h.callContext(h.taskMgr.rootCtx, livePl, snap.OnCompleteHook, map[string]any{
		"task": snap,
	}, &hookRes)
	if err != nil {
		h.logPlugin("error", livePl, "task.headlessComplete", fmt.Sprintf("id=%s hook=%s err=%s", snap.ID, snap.OnCompleteHook, err.Error()), 0)
		return
	}
	applied := false
	acked := false
	if hookRes != nil {
		if v, ok := hookRes["applied"].(bool); ok {
			applied = v
		}
		if v, ok := hookRes["ack"].(bool); ok {
			acked = v
		}
	}
	if !applied && !acked {
		return
	}
	h.taskMgr.mu.Lock()
	if e, exists := h.taskMgr.tasks[snap.ID]; exists {
		if applied {
			e.task.Applied = true
		}
		if acked {
			e.task.Acked = true
		}
		e.task.UpdatedAt = time.Now().UnixMilli()
	}
	h.taskMgr.mu.Unlock()
}

func (h *Host) ListPluginTasks(pluginID, statusFilter string, includeAcked bool) []PluginTask {
	if h == nil || h.taskMgr == nil {
		return []PluginTask{}
	}
	statusFilter = strings.ToLower(strings.TrimSpace(statusFilter))
	h.taskMgr.mu.Lock()
	out := make([]PluginTask, 0)
	for _, e := range h.taskMgr.tasks {
		if e.task.PluginID != pluginID {
			continue
		}
		if !includeAcked && e.task.Acked {
			continue
		}
		if statusFilter != "" && e.task.Status != statusFilter {
			continue
		}
		out = append(out, cloneTask(e.task))
	}
	h.taskMgr.mu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt < out[j].CreatedAt
	})
	return out
}

func (h *Host) GetPluginTask(pluginID, id string) (PluginTask, bool) {
	if h == nil || h.taskMgr == nil {
		return PluginTask{}, false
	}
	h.taskMgr.mu.Lock()
	defer h.taskMgr.mu.Unlock()
	e, ok := h.taskMgr.tasks[strings.TrimSpace(id)]
	if !ok || e.task.PluginID != pluginID {
		return PluginTask{}, false
	}
	return cloneTask(e.task), true
}

func (h *Host) UpdatePluginTaskMeta(pluginID, id string, patch map[string]any) (PluginTask, bool) {
	if h == nil || h.taskMgr == nil {
		return PluginTask{}, false
	}
	h.taskMgr.mu.Lock()
	defer h.taskMgr.mu.Unlock()
	e, ok := h.taskMgr.tasks[strings.TrimSpace(id)]
	if !ok || e.task.PluginID != pluginID {
		return PluginTask{}, false
	}
	if e.task.Meta == nil {
		e.task.Meta = make(map[string]any, len(patch))
	}
	for k, v := range patch {
		e.task.Meta[k] = v
	}
	e.task.UpdatedAt = time.Now().UnixMilli()
	return cloneTask(e.task), true
}

func (h *Host) AckPluginTask(pluginID, id string) bool {
	if h == nil || h.taskMgr == nil {
		return false
	}
	h.taskMgr.mu.Lock()
	defer h.taskMgr.mu.Unlock()
	e, ok := h.taskMgr.tasks[strings.TrimSpace(id)]
	if !ok || e.task.PluginID != pluginID {
		return false
	}
	e.task.Acked = true
	e.task.Applied = true
	e.task.UpdatedAt = time.Now().UnixMilli()
	h.taskMgr.pruneLocked(pluginID)
	return true
}

func (h *Host) CancelPluginTask(pluginID, id string) bool {
	if h == nil || h.taskMgr == nil {
		return false
	}
	h.taskMgr.mu.Lock()
	e, ok := h.taskMgr.tasks[strings.TrimSpace(id)]
	if !ok || e.task.PluginID != pluginID {
		h.taskMgr.mu.Unlock()
		return false
	}
	cancel := e.cancel
	if e.task.Status == TaskStatusRunning {
		e.task.Status = TaskStatusCancelled
		e.task.Error = "cancelled"
		e.task.Acked = true
		e.task.FinishedAt = time.Now().UnixMilli()
		e.task.UpdatedAt = e.task.FinishedAt
		e.cancel = nil
	}
	snap := cloneTask(e.task)
	h.taskMgr.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	h.taskMgr.notify(pluginID, snap)
	return true
}

func (h *Host) handleTasksHostCall(pl *Plugin, method string, args map[string]any) (any, error) {
	if pl == nil {
		return nil, errors.New("plugin is required")
	}
	switch method {
	case "tasks.start":
		raw, err := json.Marshal(args)
		if err != nil {
			return nil, err
		}
		var req TaskStartRequest
		if err := json.Unmarshal(raw, &req); err != nil {
			return nil, err
		}
		return h.StartPluginTask(pl, req)

	case "tasks.list":
		status, _ := args["status"].(string)
		includeAcked, _ := args["includeAcked"].(bool)
		return h.ListPluginTasks(pl.Manifest.ID, status, includeAcked), nil

	case "tasks.get":
		id, _ := args["id"].(string)
		t, ok := h.GetPluginTask(pl.Manifest.ID, id)
		if !ok {
			return nil, nil
		}
		return t, nil

	case "tasks.updateMeta":
		id, _ := args["id"].(string)
		meta, _ := args["meta"].(map[string]any)
		t, ok := h.UpdatePluginTaskMeta(pl.Manifest.ID, id, meta)
		if !ok {
			return map[string]any{"ok": false}, nil
		}
		return t, nil

	case "tasks.ack":
		id, _ := args["id"].(string)
		return map[string]any{"ok": h.AckPluginTask(pl.Manifest.ID, id)}, nil

	case "tasks.cancel":
		id, _ := args["id"].(string)
		return map[string]any{"ok": h.CancelPluginTask(pl.Manifest.ID, id)}, nil
	}
	return nil, fmt.Errorf("unknown tasks method %q", method)
}

func (h *Host) buildTasksBinding(rt *moejs.Runtime, pl *Plugin) map[string]any {
	if pl == nil {
		return nil
	}
	call := func(method string) moejs.NativeFunc {
		return moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			params := map[string]any{}
			if len(args) > 0 {
				if args[0].IsString() {
					if method == "tasks.list" {
						params["status"] = strings.TrimSpace(args[0].String())
					} else {
						params["id"] = strings.TrimSpace(args[0].String())
					}
					if method == "tasks.updateMeta" && len(args) > 1 && args[1].IsObject() {
						if raw, err := rt.ToGo(args[1]); err == nil {
							if m, ok := raw.(map[string]any); ok {
								params["meta"] = m
							}
						}
					}
				} else if args[0].IsObject() {
					if raw, err := rt.ToGo(args[0]); err == nil {
						if m, ok := raw.(map[string]any); ok {
							params = m
						}
					}
				}
			}
			res, err := h.handleTasksHostCall(pl, method, params)
			if err != nil {
				return moejs.Undefined(), err
			}
			return rt.FromGo(res)
		})
	}
	return map[string]any{
		"start":      call("tasks.start"),
		"list":       call("tasks.list"),
		"get":        call("tasks.get"),
		"updateMeta": call("tasks.updateMeta"),
		"ack":        call("tasks.ack"),
		"cancel":     call("tasks.cancel"),
	}
}
