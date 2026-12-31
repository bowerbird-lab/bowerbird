package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"bowerbird/core"

	"github.com/MoeForge/moejs"
	"github.com/MoeForge/moejs/eventloop"
)

type AIBridge interface {
	ListProviders() []core.AIProviderSummary
	ListModels(capability, providerID string) core.AIModelsListResponse
	Chat(ctx context.Context, req core.AIChatRequest) (*core.AIChatResponse, error)
	GenerateImage(ctx context.Context, req core.AIProviderImageRequest) (*core.AIProviderImageResponse, error)
	GenerateVideo(ctx context.Context, req core.AIProviderVideoRequest) (*core.AIProviderVideoResponse, error)
	ProxyRequest(ctx context.Context, req core.AIProxyRequest) (*core.AIProxyResponse, error)
}

func (h *Host) SetAIBridge(b AIBridge) {
	h.bridgeMu.Lock()
	h.aiBridge = b
	h.bridgeMu.Unlock()
}

func (h *Host) currentAIBridge() AIBridge {
	h.bridgeMu.RLock()
	b := h.aiBridge
	h.bridgeMu.RUnlock()
	return b
}

func (h *Host) handleAIHostCall(ctx context.Context, p *Plugin, method string, args map[string]any) (any, error) {
	if p == nil || !p.Manifest.Permissions.AI {
		return nil, errors.New("ai permission not granted")
	}
	b := h.currentAIBridge()
	if ctx == nil {
		ctx = context.Background()
	}

	switch method {
	case "ai.listProviders":
		if b == nil {
			return []core.AIProviderSummary{}, nil
		}
		return b.ListProviders(), nil

	case "ai.listModels":
		if b == nil {
			return core.AIModelsListResponse{Models: []core.AIModelSummary{}}, nil
		}
		capability, _ := args["capability"].(string)
		providerID, _ := args["providerId"].(string)
		return b.ListModels(strings.TrimSpace(capability), strings.TrimSpace(providerID)), nil
	}
	if b == nil {
		return nil, errors.New("AI provider bridge unavailable")
	}

	switch method {

	case "ai.chat":
		raw, err := json.Marshal(args)
		if err != nil {
			return nil, err
		}
		var req core.AIChatRequest
		if err := json.Unmarshal(raw, &req); err != nil {
			return nil, err
		}
		return b.Chat(ctx, req)

	case "ai.generateImage":
		raw, err := json.Marshal(args)
		if err != nil {
			return nil, err
		}
		var req core.AIProviderImageRequest
		if err := json.Unmarshal(raw, &req); err != nil {
			return nil, err
		}
		if req.SaveToLibrary && !hasAssetPermission(p.Manifest, "write") {
			return nil, errors.New("asset write permission denied for saveToLibrary")
		}
		return b.GenerateImage(ctx, req)

	case "ai.generateVideo":
		raw, err := json.Marshal(args)
		if err != nil {
			return nil, err
		}
		var req core.AIProviderVideoRequest
		if err := json.Unmarshal(raw, &req); err != nil {
			return nil, err
		}
		if req.SaveToLibrary && !hasAssetPermission(p.Manifest, "write") {
			return nil, errors.New("asset write permission denied for saveToLibrary")
		}
		return b.GenerateVideo(ctx, req)

	case "ai.request":
		raw, err := json.Marshal(args)
		if err != nil {
			return nil, err
		}
		var req core.AIProxyRequest
		if err := json.Unmarshal(raw, &req); err != nil {
			return nil, err
		}
		return b.ProxyRequest(ctx, req)
	}
	return nil, fmt.Errorf("unknown ai method %q", method)
}

func (h *Host) buildAIBinding(callCtx context.Context, rt *moejs.Runtime, loop *eventloop.Loop, pl *Plugin) map[string]any {
	if pl == nil || !pl.Manifest.Permissions.AI {
		return nil
	}
	if callCtx == nil {
		callCtx = context.Background()
	}

	makeAsyncCall := func(method string) moejs.NativeFunc {
		return moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			params := map[string]any{}
			if len(args) > 0 && args[0].IsObject() {
				if raw, err := rt.ToGo(args[0]); err == nil {
					if m, ok := raw.(map[string]any); ok {
						params = m
					}
				}
			}
			if loop == nil {
				res, err := h.handleAIHostCall(callCtx, pl, method, params)
				if err != nil {
					return moejs.Undefined(), err
				}
				return rt.FromGo(res)
			}
			p, settle := loop.NewPromise()
			go func() {
				res, err := h.handleAIHostCall(callCtx, pl, method, params)
				settle(func(rt *moejs.Runtime) (moejs.Value, error) {
					if err != nil {
						return moejs.Undefined(), err
					}
					return rt.FromGo(res)
				})
			}()
			return p, nil
		})
	}

	listProvidersFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		res, err := h.handleAIHostCall(callCtx, pl, "ai.listProviders", nil)
		if err != nil {
			return moejs.Undefined(), err
		}
		return rt.FromGo(res)
	})

	listModelsFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		params := map[string]any{}
		if len(args) > 0 {
			if args[0].IsString() {
				params["capability"] = strings.TrimSpace(args[0].String())
			} else if args[0].IsObject() {
				if raw, err := rt.ToGo(args[0]); err == nil {
					if m, ok := raw.(map[string]any); ok {
						params = m
					}
				}
			}
		}
		res, err := h.handleAIHostCall(callCtx, pl, "ai.listModels", params)
		if err != nil {
			return moejs.Undefined(), err
		}
		return rt.FromGo(res)
	})

	return map[string]any{
		"listProviders": listProvidersFn,
		"listModels":    listModelsFn,
		"chat":          makeAsyncCall("ai.chat"),
		"generateImage": makeAsyncCall("ai.generateImage"),
		"generateVideo": makeAsyncCall("ai.generateVideo"),
		"request":       makeAsyncCall("ai.request"),
	}
}
