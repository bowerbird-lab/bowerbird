package plugin

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/MoeForge/moejs"
)

type pluginCallDepthKey struct{}

const maxPluginInteropDepth = 4

func pluginCallDepth(ctx context.Context) int {
	if ctx == nil {
		return 0
	}
	if v, ok := ctx.Value(pluginCallDepthKey{}).(int); ok {
		return v
	}
	return 0
}

func (h *Host) resolveInteropTarget(idOrCap string) (*Plugin, bool) {
	target := strings.TrimSpace(idOrCap)
	if target == "" {
		return nil, false
	}
	if p, ok := h.Get(target); ok && p != nil && p.Enabled {
		return p, true
	}
	for _, p := range h.Plugins() {
		if p == nil || !p.Enabled || !hasHook(p.Manifest, "service") {
			continue
		}
		for _, capName := range p.Manifest.Capabilities {
			if strings.EqualFold(strings.TrimSpace(capName), target) {
				return p, true
			}
		}
	}
	return nil, false
}

func (h *Host) CallPluginService(ctx context.Context, idOrCap, method string, args map[string]any) (any, error) {
	depth := pluginCallDepth(ctx)
	if depth >= maxPluginInteropDepth {
		return nil, errors.New("plugin service call depth limit exceeded")
	}
	target, ok := h.resolveInteropTarget(idOrCap)
	if !ok {
		return nil, fmt.Errorf("no enabled plugin found for %q", idOrCap)
	}
	if !hasHook(target.Manifest, "service") {
		return nil, fmt.Errorf("plugin %q does not expose a service hook", target.Manifest.ID)
	}
	nextCtx := context.WithValue(ctx, pluginCallDepthKey{}, depth+1)
	var out any
	err := h.callContext(nextCtx, target, "service", map[string]any{
		"method":    strings.TrimSpace(method),
		"arguments": args,
	}, &out)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (h *Host) buildPluginsBinding(callCtx context.Context, rt *moejs.Runtime, pl *Plugin) map[string]any {
	if pl == nil || !pl.Manifest.Permissions.Plugins {
		return nil
	}
	listFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		filterCap := ""
		if len(args) > 0 && args[0].IsString() {
			filterCap = strings.TrimSpace(args[0].String())
		}
		out := make([]map[string]any, 0)
		for _, p := range h.Plugins() {
			if p == nil || !p.Enabled {
				continue
			}
			if filterCap != "" {
				matched := false
				for _, c := range p.Manifest.Capabilities {
					if strings.EqualFold(strings.TrimSpace(c), filterCap) {
						matched = true
						break
					}
				}
				if !matched {
					continue
				}
			}
			out = append(out, map[string]any{
				"id":           p.Manifest.ID,
				"name":         p.Manifest.Name,
				"version":      p.Manifest.Version,
				"capabilities": p.Manifest.Capabilities,
				"hasService":   hasHook(p.Manifest, "service"),
			})
		}
		return rt.FromGo(out)
	})

	hasFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		target := strings.TrimSpace(moejs.Arg(args, 0).String())
		_, ok := h.resolveInteropTarget(target)
		return moejs.Bool(ok), nil
	})

	callFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		target := strings.TrimSpace(moejs.Arg(args, 0).String())
		method := strings.TrimSpace(moejs.Arg(args, 1).String())
		if target == "" || method == "" {
			return moejs.Undefined(), errors.New("plugins.call requires target and method")
		}
		params := map[string]any{}
		if len(args) > 2 && args[2].IsObject() {
			if raw, err := rt.ToGo(args[2]); err == nil {
				if m, ok := raw.(map[string]any); ok {
					params = m
				}
			}
		}
		res, err := h.CallPluginService(callCtx, target, method, params)
		if err != nil {
			return moejs.Undefined(), err
		}
		return rt.FromGo(res)
	})

	return map[string]any{
		"list": listFn,
		"has":  hasFn,
		"call": callFn,
	}
}
