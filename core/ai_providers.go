package core

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	xdraw "golang.org/x/image/draw"
)

const (
	AIProtocolOpenAI    = "openai"
	AIProtocolGemini    = "gemini"
	AIProtocolAnthropic = "anthropic"

	AICapChat      = "chat"
	AICapVision    = "vision"
	AICapImage     = "image"
	AICapVideo     = "video"
	AICapEmbedding = "embedding"

	AIProvidersChangedEvent = "ai-providers-changed"
)

type AIModelConfig struct {
	ID           string   `json:"id"`
	Name         string   `json:"name,omitempty"`
	Capabilities []string `json:"capabilities,omitempty"`
	Enabled      bool     `json:"enabled"`
}

type AIProviderConfig struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	Protocol       string            `json:"protocol"`
	BaseURL        string            `json:"baseUrl"`
	APIKey         string            `json:"apiKey"`
	UseProxy       bool              `json:"useProxy,omitempty"`
	TimeoutSeconds int               `json:"timeoutSeconds,omitempty"`
	Enabled        bool              `json:"enabled"`
	Headers        map[string]string `json:"headers,omitempty"`
	Models         []AIModelConfig   `json:"models,omitempty"`
}

type AIDefaultModels struct {
	Chat      string `json:"chat,omitempty"`
	Image     string `json:"image,omitempty"`
	Video     string `json:"video,omitempty"`
	Embedding string `json:"embedding,omitempty"`
}

type AIProviderRegistry struct {
	Providers []AIProviderConfig `json:"providers"`
	Defaults  AIDefaultModels    `json:"defaults,omitempty"`
}

type AIProviderSummary struct {
	ID             string          `json:"id"`
	Name           string          `json:"name"`
	Protocol       string          `json:"protocol"`
	BaseURL        string          `json:"baseUrl"`
	Configured     bool            `json:"configured"`
	Enabled        bool            `json:"enabled"`
	UseProxy       bool            `json:"useProxy,omitempty"`
	TimeoutSeconds int             `json:"timeoutSeconds,omitempty"`
	Models         []AIModelConfig `json:"models"`
}

type AIModelSummary struct {
	Ref          string   `json:"ref"`
	ProviderID   string   `json:"providerId"`
	ProviderName string   `json:"providerName"`
	Protocol     string   `json:"protocol"`
	ModelID      string   `json:"modelId"`
	Name         string   `json:"name"`
	Capabilities []string `json:"capabilities"`
	IsDefault    bool     `json:"isDefault,omitempty"`
}

type AIModelsListResponse struct {
	Models   []AIModelSummary `json:"models"`
	Defaults AIDefaultModels  `json:"defaults"`
}

type AIInlineImage struct {
	Base64   string `json:"base64"`
	MIMEType string `json:"mimeType,omitempty"`
}

type AIChatMessage struct {
	Role    string          `json:"role"`
	Content string          `json:"content"`
	ItemIDs []string        `json:"itemIds,omitempty"`
	Images  []AIInlineImage `json:"images,omitempty"`
}

type AIChatRequest struct {
	ProviderID  string          `json:"providerId,omitempty"`
	Model       string          `json:"model,omitempty"`
	System      string          `json:"system,omitempty"`
	Messages    []AIChatMessage `json:"messages"`
	Temperature *float64        `json:"temperature,omitempty"`
	MaxTokens   int             `json:"maxTokens,omitempty"`
}

type AIChatResponse struct {
	Text       string         `json:"text"`
	ProviderID string         `json:"providerId"`
	Model      string         `json:"model"`
	Usage      map[string]any `json:"usage,omitempty"`
}

type AIProviderImageRequest struct {
	ProviderID       string          `json:"providerId,omitempty"`
	Model            string          `json:"model,omitempty"`
	Prompt           string          `json:"prompt"`
	AspectRatio      string          `json:"aspectRatio,omitempty"`
	Resolution       string          `json:"resolution,omitempty"`
	Size             string          `json:"size,omitempty"`
	Quality          string          `json:"quality,omitempty"`
	Background       string          `json:"background,omitempty"`
	OutputFormat     string          `json:"outputFormat,omitempty"`
	InputFidelity    string          `json:"inputFidelity,omitempty"`
	ReferenceItemIDs []string        `json:"referenceItemIds,omitempty"`
	ReferenceImages  []AIInlineImage `json:"referenceImages,omitempty"`
	SaveToLibrary    bool            `json:"saveToLibrary,omitempty"`
	Name             string          `json:"name,omitempty"`
	Note             string          `json:"note,omitempty"`
	Tags             []string        `json:"tags,omitempty"`
}

type AIProviderImageResponse struct {
	ProviderID string `json:"providerId"`
	Model      string `json:"model"`
	Size       string `json:"size,omitempty"`
	MIMEType   string `json:"mimeType"`
	Base64     string `json:"base64,omitempty"`
	ItemID     string `json:"itemId,omitempty"`
	Item       *Item  `json:"item,omitempty"`
}

type AIProviderVideoRequest struct {
	ProviderID       string          `json:"providerId,omitempty"`
	Model            string          `json:"model,omitempty"`
	Prompt           string          `json:"prompt"`
	AspectRatio      string          `json:"aspectRatio,omitempty"`
	Resolution       string          `json:"resolution,omitempty"`
	Duration         int             `json:"duration,omitempty"`
	GenerateAudio    *bool           `json:"generateAudio,omitempty"`
	ReferenceItemIDs []string        `json:"referenceItemIds,omitempty"`
	ReferenceImages  []AIInlineImage `json:"referenceImages,omitempty"`
	SaveToLibrary    bool            `json:"saveToLibrary,omitempty"`
	Name             string          `json:"name,omitempty"`
	Note             string          `json:"note,omitempty"`
	Tags             []string        `json:"tags,omitempty"`
}

type AIProviderVideoResponse struct {
	ProviderID string `json:"providerId"`
	Model      string `json:"model"`
	Size       string `json:"size,omitempty"`
	MIMEType   string `json:"mimeType"`
	Base64     string `json:"base64,omitempty"`
	ItemID     string `json:"itemId,omitempty"`
	Item       *Item  `json:"item,omitempty"`
}

type AIProxyRequest struct {
	ProviderID string            `json:"providerId"`
	Path       string            `json:"path"`
	Method     string            `json:"method,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	Body       any               `json:"body,omitempty"`
}

type AIProxyResponse struct {
	Status  int               `json:"status"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body"`
	JSON    any               `json:"json,omitempty"`
}

func DefaultAIProviderRegistry() AIProviderRegistry {
	return AIProviderRegistry{
		Providers: []AIProviderConfig{},
	}
}

func NormalizeAIProtocol(protocol, baseURL string) string {
	switch strings.ToLower(strings.TrimSpace(protocol)) {
	case AIProtocolOpenAI:
		return AIProtocolOpenAI
	case AIProtocolGemini:
		return AIProtocolGemini
	case AIProtocolAnthropic:
		return AIProtocolAnthropic
	}
	lu := strings.ToLower(strings.TrimSpace(baseURL))
	if strings.Contains(lu, "generativelanguage.googleapis.com") || strings.Contains(lu, "aiplatform.googleapis.com") {
		return AIProtocolGemini
	}
	if strings.Contains(lu, "anthropic.com") {
		return AIProtocolAnthropic
	}
	return AIProtocolOpenAI
}

func InferModelCapabilities(modelID string) []string {
	m := strings.ToLower(strings.TrimSpace(modelID))
	if m == "" {
		return []string{AICapChat}
	}
	if strings.Contains(m, "embedding") || strings.Contains(m, "embed-") || strings.HasPrefix(m, "embed") || strings.Contains(m, "bge-") || strings.Contains(m, "text-embedding") {
		return []string{AICapEmbedding}
	}
	if strings.Contains(m, "veo") || strings.Contains(m, "sora") || strings.Contains(m, "kling") || strings.Contains(m, "runway") || strings.Contains(m, "video") || strings.Contains(m, "wan2") || strings.Contains(m, "luma") {
		return []string{AICapVideo}
	}
	if strings.Contains(m, "dall-e") || strings.Contains(m, "gpt-image") || strings.Contains(m, "imagen") || strings.Contains(m, "flux") || strings.Contains(m, "stable-diffusion") || strings.Contains(m, "sdxl") || strings.Contains(m, "midjourney") || strings.Contains(m, "recraft") || strings.Contains(m, "ideogram") || strings.Contains(m, "seedream") || strings.Contains(m, "kolors") {
		return []string{AICapImage}
	}
	if strings.Contains(m, "-image") || strings.HasSuffix(m, "image") || strings.Contains(m, "image-preview") {
		return []string{AICapImage, AICapChat}
	}
	if strings.Contains(m, "gpt-4o") || strings.Contains(m, "gpt-4.1") || strings.Contains(m, "gpt-5") || strings.Contains(m, "gemini") || strings.Contains(m, "claude-3") || strings.Contains(m, "claude-4") || strings.Contains(m, "claude-sonnet") || strings.Contains(m, "claude-opus") || strings.Contains(m, "claude-haiku") || strings.Contains(m, "vision") || strings.Contains(m, "-vl") || strings.Contains(m, "qwen-vl") || strings.Contains(m, "pixtral") {
		return []string{AICapChat, AICapVision}
	}
	return []string{AICapChat}
}

func normalizeCapabilities(caps []string, modelID string) []string {
	valid := map[string]bool{
		AICapChat:      true,
		AICapVision:    true,
		AICapImage:     true,
		AICapVideo:     true,
		AICapEmbedding: true,
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(caps))
	for _, raw := range caps {
		c := strings.ToLower(strings.TrimSpace(raw))
		if valid[c] && !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return InferModelCapabilities(modelID)
	}
	return out
}

func sanitizeProviderID(raw string, idx int) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if r == ' ' || r == '.' {
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-_")
	if out == "" {
		out = fmt.Sprintf("provider-%d", idx+1)
	}
	return out
}

func NormalizeAIProviderRegistry(reg AIProviderRegistry) AIProviderRegistry {
	seenIDs := map[string]bool{}
	providers := make([]AIProviderConfig, 0, len(reg.Providers))
	for i, p := range reg.Providers {
		id := sanitizeProviderID(p.ID, i)
		if id == "" {
			id = sanitizeProviderID(p.Name, i)
		}
		baseID := id
		suffix := 2
		for seenIDs[id] {
			id = fmt.Sprintf("%s-%d", baseID, suffix)
			suffix++
		}
		seenIDs[id] = true

		p.ID = id
		p.Name = strings.TrimSpace(p.Name)
		if p.Name == "" {
			p.Name = id
		}
		p.BaseURL = strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
		p.APIKey = strings.TrimSpace(p.APIKey)
		p.Protocol = NormalizeAIProtocol(p.Protocol, p.BaseURL)
		if p.TimeoutSeconds <= 0 {
			p.TimeoutSeconds = 180
		} else if p.TimeoutSeconds < 15 {
			p.TimeoutSeconds = 15
		} else if p.TimeoutSeconds > 900 {
			p.TimeoutSeconds = 900
		}

		if len(p.Headers) > 0 {
			cleanHeaders := make(map[string]string, len(p.Headers))
			for k, v := range p.Headers {
				k = strings.TrimSpace(k)
				v = strings.TrimSpace(v)
				if k != "" && v != "" {
					cleanHeaders[k] = v
				}
			}
			p.Headers = cleanHeaders
		} else {
			p.Headers = nil
		}

		seenModels := map[string]bool{}
		models := make([]AIModelConfig, 0, len(p.Models))
		for _, m := range p.Models {
			mid := strings.TrimSpace(m.ID)
			if mid == "" || seenModels[mid] {
				continue
			}
			seenModels[mid] = true
			name := strings.TrimSpace(m.Name)
			if name == "" {
				name = mid
			}
			models = append(models, AIModelConfig{
				ID:           mid,
				Name:         name,
				Capabilities: normalizeCapabilities(m.Capabilities, mid),
				Enabled:      m.Enabled,
			})
		}
		p.Models = models
		providers = append(providers, p)
	}
	reg.Providers = providers
	reg.Defaults.Chat = strings.TrimSpace(reg.Defaults.Chat)
	reg.Defaults.Image = strings.TrimSpace(reg.Defaults.Image)
	reg.Defaults.Video = strings.TrimSpace(reg.Defaults.Video)
	reg.Defaults.Embedding = strings.TrimSpace(reg.Defaults.Embedding)
	return reg
}

func MigrateLegacyAIImageSettings(legacy AIImageSettings) AIProviderRegistry {
	norm := NormalizeAIImageSettings(legacy)
	reg := DefaultAIProviderRegistry()
	if norm.BaseURL == "" && norm.APIKey == "" && len(norm.Models) == 0 && len(norm.VideoModels) == 0 {
		return reg
	}
	sameVideo := norm.VideoBaseURL == "" && norm.VideoAPIKey == ""
	if norm.BaseURL != "" || norm.APIKey != "" || len(norm.Models) > 0 {
		proto := NormalizeAIProtocol(norm.APIFormat, norm.BaseURL)
		pName := "OpenAI Compatible"
		if proto == AIProtocolGemini {
			pName = "Google Gemini"
		}
		models := make([]AIModelConfig, 0, len(norm.Models)+len(norm.VideoModels))
		for _, mid := range norm.Models {
			models = append(models, AIModelConfig{
				ID:           mid,
				Name:         mid,
				Capabilities: []string{AICapImage},
				Enabled:      true,
			})
		}
		if sameVideo {
			for _, vid := range norm.VideoModels {
				models = append(models, AIModelConfig{
					ID:           vid,
					Name:         vid,
					Capabilities: []string{AICapVideo},
					Enabled:      true,
				})
			}
		}
		reg.Providers = append(reg.Providers, AIProviderConfig{
			ID:             "default",
			Name:           pName,
			Protocol:       proto,
			BaseURL:        norm.BaseURL,
			APIKey:         norm.APIKey,
			UseProxy:       norm.UseProxy,
			TimeoutSeconds: norm.TimeoutSeconds,
			Enabled:        true,
			Models:         models,
		})
		if norm.Model != "" {
			reg.Defaults.Image = "default/" + norm.Model
		}
		if sameVideo && norm.VideoModel != "" {
			reg.Defaults.Video = "default/" + norm.VideoModel
		}
	}
	if !sameVideo && (norm.VideoBaseURL != "" || norm.VideoAPIKey != "" || len(norm.VideoModels) > 0) {
		vBase := norm.EffectiveVideoBaseURL()
		vKey := norm.EffectiveVideoAPIKey()
		vProto := NormalizeAIProtocol(norm.EffectiveVideoAPIFormat(), vBase)
		vModels := make([]AIModelConfig, 0, len(norm.VideoModels))
		for _, vid := range norm.VideoModels {
			vModels = append(vModels, AIModelConfig{
				ID:           vid,
				Name:         vid,
				Capabilities: []string{AICapVideo},
				Enabled:      true,
			})
		}
		reg.Providers = append(reg.Providers, AIProviderConfig{
			ID:             "video",
			Name:           "Video Provider",
			Protocol:       vProto,
			BaseURL:        vBase,
			APIKey:         vKey,
			UseProxy:       norm.UseProxy,
			TimeoutSeconds: max(norm.TimeoutSeconds, 600),
			Enabled:        true,
			Models:         vModels,
		})
		if norm.VideoModel != "" {
			reg.Defaults.Video = "video/" + norm.VideoModel
		}
	}
	return NormalizeAIProviderRegistry(reg)
}

func (p AIProviderConfig) Configured() bool {
	return strings.TrimSpace(p.BaseURL) != "" && (strings.TrimSpace(p.APIKey) != "" || isLocalProviderURL(p.BaseURL))
}

func isLocalProviderURL(u string) bool {
	lu := strings.ToLower(strings.TrimSpace(u))
	return strings.Contains(lu, "://localhost") || strings.Contains(lu, "://127.0.0.1") || strings.Contains(lu, "://[::1]")
}

func (p AIProviderConfig) Summary() AIProviderSummary {
	models := make([]AIModelConfig, len(p.Models))
	for i, m := range p.Models {
		models[i] = AIModelConfig{
			ID:           m.ID,
			Name:         m.Name,
			Capabilities: slices.Clone(m.Capabilities),
			Enabled:      m.Enabled,
		}
	}
	return AIProviderSummary{
		ID:             p.ID,
		Name:           p.Name,
		Protocol:       p.Protocol,
		BaseURL:        p.BaseURL,
		Configured:     p.Configured(),
		Enabled:        p.Enabled,
		UseProxy:       p.UseProxy,
		TimeoutSeconds: p.TimeoutSeconds,
		Models:         models,
	}
}

func FormatAIModelRef(providerID, modelID string) string {
	return strings.TrimSpace(providerID) + "/" + strings.TrimSpace(modelID)
}

func ParseAIModelRef(ref string) (providerID, modelID string) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", ""
	}
	if p, m, ok := strings.Cut(ref, "/"); ok && strings.TrimSpace(p) != "" && strings.TrimSpace(m) != "" {
		return strings.TrimSpace(p), strings.TrimSpace(m)
	}
	return "", ref
}

func (r AIProviderRegistry) DefaultForCapability(capName string) string {
	switch strings.ToLower(strings.TrimSpace(capName)) {
	case AICapChat, AICapVision:
		return r.Defaults.Chat
	case AICapImage:
		return r.Defaults.Image
	case AICapVideo:
		return r.Defaults.Video
	case AICapEmbedding:
		return r.Defaults.Embedding
	default:
		return ""
	}
}

func (r AIProviderRegistry) ListProviderSummaries() []AIProviderSummary {
	out := make([]AIProviderSummary, 0, len(r.Providers))
	for _, p := range r.Providers {
		out = append(out, p.Summary())
	}
	return out
}

func (r AIProviderRegistry) ListModels(capability, providerID string) AIModelsListResponse {
	capFilter := strings.ToLower(strings.TrimSpace(capability))
	provFilter := strings.TrimSpace(providerID)
	defRef := r.DefaultForCapability(capFilter)
	out := make([]AIModelSummary, 0)
	for _, p := range r.Providers {
		if !p.Enabled || !p.Configured() {
			continue
		}
		if provFilter != "" && p.ID != provFilter {
			continue
		}
		for _, m := range p.Models {
			if !m.Enabled {
				continue
			}
			if capFilter != "" && !slices.Contains(m.Capabilities, capFilter) {
				continue
			}
			ref := FormatAIModelRef(p.ID, m.ID)
			isDef := defRef != "" && (defRef == ref || defRef == m.ID)
			out = append(out, AIModelSummary{
				Ref:          ref,
				ProviderID:   p.ID,
				ProviderName: p.Name,
				Protocol:     p.Protocol,
				ModelID:      m.ID,
				Name:         m.Name,
				Capabilities: slices.Clone(m.Capabilities),
				IsDefault:    isDef,
			})
		}
	}
	return AIModelsListResponse{
		Models:   out,
		Defaults: r.Defaults,
	}
}

func (r AIProviderRegistry) ResolveModel(capability, providerID, model string) (AIProviderConfig, string, error) {
	providerID = strings.TrimSpace(providerID)
	model = strings.TrimSpace(model)
	if providerID == "" && strings.Contains(model, "/") {
		pid, mid := ParseAIModelRef(model)
		for _, p := range r.Providers {
			if p.ID == pid {
				providerID = pid
				model = mid
				break
			}
		}
	}

	if providerID != "" {
		for _, p := range r.Providers {
			if p.ID != providerID {
				continue
			}
			if !p.Enabled {
				return AIProviderConfig{}, "", fmt.Errorf("AI provider %q is disabled", p.Name)
			}
			if !p.Configured() {
				return AIProviderConfig{}, "", fmt.Errorf("AI provider %q is not configured (missing Base URL or API Key)", p.Name)
			}
			if model != "" {
				return p, model, nil
			}
			for _, m := range p.Models {
				if m.Enabled && (capability == "" || slices.Contains(m.Capabilities, capability)) {
					return p, m.ID, nil
				}
			}
			for _, m := range p.Models {
				if m.Enabled {
					return p, m.ID, nil
				}
			}
			return AIProviderConfig{}, "", fmt.Errorf("AI provider %q has no enabled models", p.Name)
		}
		return AIProviderConfig{}, "", fmt.Errorf("AI provider %q not found", providerID)
	}

	if model != "" {
		for _, p := range r.Providers {
			if !p.Enabled || !p.Configured() {
				continue
			}
			for _, m := range p.Models {
				if m.Enabled && m.ID == model {
					return p, m.ID, nil
				}
			}
		}
		for _, p := range r.Providers {
			if p.Enabled && p.Configured() {
				return p, model, nil
			}
		}
		return AIProviderConfig{}, "", errors.New("no configured AI provider available; add one in Settings -> AI Providers")
	}

	if defRef := r.DefaultForCapability(capability); defRef != "" {
		dp, dm := ParseAIModelRef(defRef)
		if p, mid, err := r.ResolveModel(capability, dp, dm); err == nil {
			return p, mid, nil
		}
	}

	for _, p := range r.Providers {
		if !p.Enabled || !p.Configured() {
			continue
		}
		for _, m := range p.Models {
			if m.Enabled && (capability == "" || slices.Contains(m.Capabilities, capability)) {
				return p, m.ID, nil
			}
		}
	}
	return AIProviderConfig{}, "", fmt.Errorf("no configured %s model available; configure one in Settings -> AI Providers", capability)
}

func (m *LibraryManager) FetchAIProviderModels(ctx context.Context, protocol, baseURL, apiKey string, useProxy bool) ([]AIModelConfig, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	apiKey = strings.TrimSpace(apiKey)
	if baseURL == "" {
		return nil, errors.New("base URL is required")
	}
	proto := NormalizeAIProtocol(protocol, baseURL)
	client := m.newAIImageHTTPClient(useProxy)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/models", nil)
	if err != nil {
		return nil, err
	}
	switch proto {
	case AIProtocolGemini:
		if apiKey != "" {
			httpReq.Header.Set("x-goog-api-key", apiKey)
		}
	case AIProtocolAnthropic:
		if apiKey != "" {
			httpReq.Header.Set("x-api-key", apiKey)
		}
		httpReq.Header.Set("anthropic-version", "2023-06-01")
	default:
		if apiKey != "" {
			httpReq.Header.Set("Authorization", "Bearer "+apiKey)
		}
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("fetch models HTTP %d: %s", resp.StatusCode, strings.TrimSpace(extractAPIErrorMessage(body)))
	}
	var parsed struct {
		Data []struct {
			ID          string `json:"id"`
			DisplayName string `json:"display_name"`
		} `json:"data"`
		Models []json.RawMessage `json:"models"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("decode models response: %w", err)
	}
	seen := make(map[string]bool)
	out := make([]AIModelConfig, 0, len(parsed.Data)+len(parsed.Models))
	addModel := func(id, name string) {
		id = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(id), "models/"))
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		name = strings.TrimSpace(name)
		if name == "" {
			name = id
		}
		out = append(out, AIModelConfig{
			ID:           id,
			Name:         name,
			Capabilities: InferModelCapabilities(id),
			Enabled:      true,
		})
	}
	for _, d := range parsed.Data {
		addModel(d.ID, d.DisplayName)
	}
	for _, raw := range parsed.Models {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			addModel(s, s)
			continue
		}
		var obj struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			DisplayName string `json:"displayName"`
		}
		if json.Unmarshal(raw, &obj) == nil {
			id := obj.ID
			if id == "" {
				id = obj.Name
			}
			addModel(id, obj.DisplayName)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (m *LibraryManager) loadItemAsInlineImage(itemID string, maxDim int) (AIInlineImage, error) {
	itemPath, err := m.resolveItemFilePath(itemID)
	if err != nil {
		return AIInlineImage{}, err
	}
	f, err := os.Open(itemPath)
	if err != nil {
		return AIInlineImage{}, err
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	if err != nil {
		return AIInlineImage{}, err
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if maxDim > 0 && (w > maxDim || h > maxDim) {
		scale := float64(maxDim) / float64(max(w, h))
		nw := max(1, int(float64(w)*scale))
		nh := max(1, int(float64(h)*scale))
		dst := image.NewNRGBA(image.Rect(0, 0, nw, nh))
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, b, xdraw.Over, nil)
		src = dst
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		return AIInlineImage{}, err
	}
	return AIInlineImage{
		Base64:   base64.StdEncoding.EncodeToString(buf.Bytes()),
		MIMEType: "image/png",
	}, nil
}

func applyProviderAuthHeaders(req *http.Request, p AIProviderConfig) {
	for k, v := range p.Headers {
		if strings.TrimSpace(k) != "" && strings.TrimSpace(v) != "" {
			req.Header.Set(k, v)
		}
	}
	switch p.Protocol {
	case AIProtocolGemini:
		if p.APIKey != "" {
			req.Header.Set("x-goog-api-key", p.APIKey)
		}
	case AIProtocolAnthropic:
		if p.APIKey != "" {
			req.Header.Set("x-api-key", p.APIKey)
		}
		if req.Header.Get("anthropic-version") == "" {
			req.Header.Set("anthropic-version", "2023-06-01")
		}
	default:
		if p.APIKey != "" {
			req.Header.Set("Authorization", "Bearer "+p.APIKey)
		}
	}
}

func (m *LibraryManager) AIChat(ctx context.Context, req AIChatRequest) (*AIChatResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if m.userData == nil {
		return nil, errors.New("user data store unavailable")
	}
	if len(req.Messages) == 0 {
		return nil, errors.New("messages is required")
	}
	reg := m.userData.GetAIProviderRegistry()
	prov, model, err := reg.ResolveModel(AICapChat, req.ProviderID, req.Model)
	if err != nil {
		return nil, err
	}

	resolvedMsgs := make([]AIChatMessage, len(req.Messages))
	for i, msg := range req.Messages {
		cp := AIChatMessage{
			Role:    strings.ToLower(strings.TrimSpace(msg.Role)),
			Content: msg.Content,
			Images:  append([]AIInlineImage(nil), msg.Images...),
		}
		if cp.Role == "" {
			cp.Role = "user"
		}
		for _, itemID := range msg.ItemIDs {
			itemID = strings.TrimSpace(itemID)
			if itemID == "" {
				continue
			}
			if img, imgErr := m.loadItemAsInlineImage(itemID, 1280); imgErr == nil {
				cp.Images = append(cp.Images, img)
			}
		}
		resolvedMsgs[i] = cp
	}

	client := m.newAIHTTPClientWithTimeout(prov.UseProxy, time.Duration(prov.TimeoutSeconds)*time.Second)

	switch prov.Protocol {
	case AIProtocolGemini:
		return runGeminiChat(ctx, client, prov, model, req.System, resolvedMsgs, req.Temperature, req.MaxTokens)
	case AIProtocolAnthropic:
		return runAnthropicChat(ctx, client, prov, model, req.System, resolvedMsgs, req.Temperature, req.MaxTokens)
	default:
		return runOpenAIChat(ctx, client, prov, model, req.System, resolvedMsgs, req.Temperature, req.MaxTokens)
	}
}

func runOpenAIChat(ctx context.Context, client *http.Client, prov AIProviderConfig, model, system string, msgs []AIChatMessage, temp *float64, maxTokens int) (*AIChatResponse, error) {
	apiMsgs := make([]map[string]any, 0, len(msgs)+1)
	if strings.TrimSpace(system) != "" {
		apiMsgs = append(apiMsgs, map[string]any{"role": "system", "content": system})
	}
	for _, msg := range msgs {
		if len(msg.Images) == 0 {
			apiMsgs = append(apiMsgs, map[string]any{"role": msg.Role, "content": msg.Content})
			continue
		}
		parts := make([]map[string]any, 0, len(msg.Images)+1)
		if strings.TrimSpace(msg.Content) != "" {
			parts = append(parts, map[string]any{"type": "text", "text": msg.Content})
		}
		for _, img := range msg.Images {
			mime := strings.TrimSpace(img.MIMEType)
			if mime == "" {
				mime = "image/png"
			}
			parts = append(parts, map[string]any{
				"type": "image_url",
				"image_url": map[string]any{
					"url": fmt.Sprintf("data:%s;base64,%s", mime, img.Base64),
				},
			})
		}
		apiMsgs = append(apiMsgs, map[string]any{"role": msg.Role, "content": parts})
	}
	payload := map[string]any{
		"model":    model,
		"messages": apiMsgs,
	}
	if temp != nil {
		payload["temperature"] = *temp
	}
	if maxTokens > 0 {
		payload["max_tokens"] = maxTokens
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, prov.BaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	applyProviderAuthHeaders(httpReq, prov)

	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("OpenAI chat HTTP %d: %s", resp.StatusCode, strings.TrimSpace(extractAPIErrorMessage(respBody)))
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content any `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage map[string]any `json:"usage"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, fmt.Errorf("decode chat response: %w", err)
	}
	text := ""
	if len(parsed.Choices) > 0 {
		switch v := parsed.Choices[0].Message.Content.(type) {
		case string:
			text = v
		case []any:
			var parts []string
			for _, item := range v {
				if pm, ok := item.(map[string]any); ok {
					if t, ok := pm["text"].(string); ok && t != "" {
						parts = append(parts, t)
					}
				}
			}
			text = strings.Join(parts, "\n")
		}
	}
	return &AIChatResponse{
		Text:       text,
		ProviderID: prov.ID,
		Model:      model,
		Usage:      parsed.Usage,
	}, nil
}

func runGeminiChat(ctx context.Context, client *http.Client, prov AIProviderConfig, model, system string, msgs []AIChatMessage, temp *float64, maxTokens int) (*AIChatResponse, error) {
	contents := make([]map[string]any, 0, len(msgs))
	var sysParts []string
	if strings.TrimSpace(system) != "" {
		sysParts = append(sysParts, system)
	}
	for _, msg := range msgs {
		if msg.Role == "system" {
			if strings.TrimSpace(msg.Content) != "" {
				sysParts = append(sysParts, msg.Content)
			}
			continue
		}
		role := "user"
		if msg.Role == "assistant" || msg.Role == "model" {
			role = "model"
		}
		parts := make([]map[string]any, 0, len(msg.Images)+1)
		if strings.TrimSpace(msg.Content) != "" {
			parts = append(parts, map[string]any{"text": msg.Content})
		}
		for _, img := range msg.Images {
			mime := strings.TrimSpace(img.MIMEType)
			if mime == "" {
				mime = "image/png"
			}
			parts = append(parts, map[string]any{
				"inlineData": map[string]any{
					"mimeType": mime,
					"data":     img.Base64,
				},
			})
		}
		if len(parts) > 0 {
			contents = append(contents, map[string]any{"role": role, "parts": parts})
		}
	}
	payload := map[string]any{"contents": contents}
	if len(sysParts) > 0 {
		payload["systemInstruction"] = map[string]any{
			"parts": []map[string]any{{"text": strings.Join(sysParts, "\n\n")}},
		}
	}
	genCfg := map[string]any{}
	if temp != nil {
		genCfg["temperature"] = *temp
	}
	if maxTokens > 0 {
		genCfg["maxOutputTokens"] = maxTokens
	}
	if len(genCfg) > 0 {
		payload["generationConfig"] = genCfg
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	cleanModel := strings.TrimPrefix(strings.TrimSpace(model), "models/")
	endpoint := fmt.Sprintf("%s/models/%s:generateContent", prov.BaseURL, cleanModel)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	applyProviderAuthHeaders(httpReq, prov)

	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Gemini chat HTTP %d: %s", resp.StatusCode, strings.TrimSpace(extractAPIErrorMessage(respBody)))
	}
	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		UsageMetadata map[string]any `json:"usageMetadata"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, fmt.Errorf("decode Gemini chat response: %w", err)
	}
	var parts []string
	if len(parsed.Candidates) > 0 {
		for _, p := range parsed.Candidates[0].Content.Parts {
			if p.Text != "" {
				parts = append(parts, p.Text)
			}
		}
	}
	return &AIChatResponse{
		Text:       strings.Join(parts, ""),
		ProviderID: prov.ID,
		Model:      model,
		Usage:      parsed.UsageMetadata,
	}, nil
}

func runAnthropicChat(ctx context.Context, client *http.Client, prov AIProviderConfig, model, system string, msgs []AIChatMessage, temp *float64, maxTokens int) (*AIChatResponse, error) {
	if maxTokens <= 0 {
		maxTokens = 2048
	}
	var sysParts []string
	if strings.TrimSpace(system) != "" {
		sysParts = append(sysParts, system)
	}
	apiMsgs := make([]map[string]any, 0, len(msgs))
	for _, msg := range msgs {
		if msg.Role == "system" {
			if strings.TrimSpace(msg.Content) != "" {
				sysParts = append(sysParts, msg.Content)
			}
			continue
		}
		role := "user"
		if msg.Role == "assistant" {
			role = "assistant"
		}
		if len(msg.Images) == 0 {
			apiMsgs = append(apiMsgs, map[string]any{"role": role, "content": msg.Content})
			continue
		}
		blocks := make([]map[string]any, 0, len(msg.Images)+1)
		for _, img := range msg.Images {
			mime := strings.TrimSpace(img.MIMEType)
			if mime == "" {
				mime = "image/png"
			}
			blocks = append(blocks, map[string]any{
				"type": "image",
				"source": map[string]any{
					"type":       "base64",
					"media_type": mime,
					"data":       img.Base64,
				},
			})
		}
		if strings.TrimSpace(msg.Content) != "" {
			blocks = append(blocks, map[string]any{"type": "text", "text": msg.Content})
		}
		apiMsgs = append(apiMsgs, map[string]any{"role": role, "content": blocks})
	}
	payload := map[string]any{
		"model":      model,
		"max_tokens": maxTokens,
		"messages":   apiMsgs,
	}
	if len(sysParts) > 0 {
		payload["system"] = strings.Join(sysParts, "\n\n")
	}
	if temp != nil {
		payload["temperature"] = *temp
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, prov.BaseURL+"/messages", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	applyProviderAuthHeaders(httpReq, prov)

	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Anthropic chat HTTP %d: %s", resp.StatusCode, strings.TrimSpace(extractAPIErrorMessage(respBody)))
	}
	var parsed struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Usage map[string]any `json:"usage"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, fmt.Errorf("decode Anthropic response: %w", err)
	}
	var texts []string
	for _, b := range parsed.Content {
		if b.Type == "text" && b.Text != "" {
			texts = append(texts, b.Text)
		}
	}
	return &AIChatResponse{
		Text:       strings.Join(texts, ""),
		ProviderID: prov.ID,
		Model:      model,
		Usage:      parsed.Usage,
	}, nil
}

func (m *LibraryManager) AIGenerateImageViaProvider(ctx context.Context, req AIProviderImageRequest) (*AIProviderImageResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if m.userData == nil {
		return nil, errors.New("user data store unavailable")
	}
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		return nil, errors.New("prompt is required")
	}
	reg := m.userData.GetAIProviderRegistry()
	prov, model, err := reg.ResolveModel(AICapImage, req.ProviderID, req.Model)
	if err != nil {
		return nil, err
	}
	ar, size := ResolveImageAspectAndSize(req.AspectRatio, req.Resolution, req.Size, model)
	resTier := normalizeImageResolution(req.Resolution)
	quality := strings.TrimSpace(req.Quality)
	if quality == "" {
		quality = "auto"
	}
	bg := strings.TrimSpace(req.Background)
	if bg == "" {
		bg = "auto"
	}
	outFmt := strings.TrimSpace(req.OutputFormat)
	if outFmt == "" {
		outFmt = "png"
	}
	fidelity := strings.TrimSpace(req.InputFidelity)
	if fidelity == "" {
		fidelity = "auto"
	}

	var refImages [][]byte
	for _, itemID := range req.ReferenceItemIDs {
		itemID = strings.TrimSpace(itemID)
		if itemID == "" {
			continue
		}
		if img, imgErr := m.loadItemAsInlineImage(itemID, 2048); imgErr == nil {
			if raw, decErr := base64.StdEncoding.DecodeString(img.Base64); decErr == nil && len(raw) > 0 {
				refImages = append(refImages, raw)
			}
		}
	}
	for _, inline := range req.ReferenceImages {
		rawStr := strings.TrimSpace(inline.Base64)
		if idx := strings.Index(rawStr, ";base64,"); idx >= 0 {
			rawStr = rawStr[idx+len(";base64,"):]
		}
		if raw, decErr := base64.StdEncoding.DecodeString(rawStr); decErr == nil && len(raw) > 0 {
			refImages = append(refImages, raw)
		}
	}

	client := m.newAIHTTPClientWithTimeout(prov.UseProxy, time.Duration(prov.TimeoutSeconds)*time.Second)
	compatCfg := AIImageSettings{
		BaseURL:   prov.BaseURL,
		APIKey:    prov.APIKey,
		APIFormat: prov.Protocol,
	}
	callOpts := aiImageCallOptions{
		Size:          size,
		AspectRatio:   ar,
		Resolution:    resTier,
		Quality:       quality,
		Background:    bg,
		OutputFormat:  outFmt,
		InputFidelity: fidelity,
		Moderation:    "auto",
	}

	var imgBytes []byte
	var mimeType string
	if prov.Protocol == AIProtocolGemini {
		imgBytes, mimeType, err = postGeminiImageGenerate(ctx, client, compatCfg, model, prompt, callOpts, refImages)
		if err != nil {
			return nil, err
		}
	} else {
		var respBody []byte
		if len(refImages) > 0 {
			respBody, err = postAIImageEditMulti(ctx, client, compatCfg, model, prompt, callOpts, refImages, true)
			if err != nil {
				respBody, err = postAIImageEditMulti(ctx, client, compatCfg, model, prompt, callOpts, refImages, false)
			}
		} else {
			respBody, err = postAIImageGeneration(ctx, client, compatCfg, model, prompt, callOpts, true, true)
			if err != nil {
				respBody, err = postAIImageGeneration(ctx, client, compatCfg, model, prompt, callOpts, false, false)
			}
		}
		if err != nil {
			return nil, err
		}
		var parsed struct {
			Data []struct {
				B64JSON string `json:"b64_json"`
				URL     string `json:"url"`
			} `json:"data"`
		}
		if err := json.Unmarshal(respBody, &parsed); err != nil {
			return nil, fmt.Errorf("decode image response: %w", err)
		}
		if len(parsed.Data) == 0 {
			return nil, errors.New("image provider returned empty data")
		}
		first := parsed.Data[0]
		if first.B64JSON != "" {
			imgBytes, err = base64.StdEncoding.DecodeString(first.B64JSON)
			if err != nil {
				return nil, fmt.Errorf("decode image base64: %w", err)
			}
		} else if first.URL != "" {
			dlReq, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, first.URL, nil)
			if reqErr != nil {
				return nil, reqErr
			}
			dlResp, dlErr := client.Do(dlReq)
			if dlErr != nil {
				return nil, dlErr
			}
			defer dlResp.Body.Close()
			mimeType = dlResp.Header.Get("Content-Type")
			imgBytes, err = io.ReadAll(io.LimitReader(dlResp.Body, 64<<20))
			if err != nil {
				return nil, err
			}
		}
	}
	if len(imgBytes) == 0 {
		return nil, errors.New("image provider returned empty image")
	}
	ext := detectGeneratedImageExt(imgBytes, mimeType)
	if mimeType == "" {
		switch ext {
		case ".jpg":
			mimeType = "image/jpeg"
		case ".webp":
			mimeType = "image/webp"
		default:
			mimeType = "image/png"
		}
	}

	out := &AIProviderImageResponse{
		ProviderID: prov.ID,
		Model:      model,
		Size:       size,
		MIMEType:   mimeType,
	}
	if req.SaveToLibrary {
		name := strings.TrimSpace(req.Name)
		if name == "" {
			name = aiImageShortName(prompt)
		}
		note := strings.TrimSpace(req.Note)
		if note == "" {
			note = fmt.Sprintf("Model: %s · Ratio: %s · %s", model, ar, resTier)
		}
		tags := req.Tags
		if len(tags) == 0 {
			tags = []string{"ai-generated"}
		}
		filename := fmt.Sprintf("ai_%d%s", time.Now().UnixMilli(), ext)
		item, impErr := m.ImportFromBytesWithOptions(filename, imgBytes, ImportItemOptions{
			Name:   name,
			Prompt: prompt,
			Note:   note,
			Tags:   tags,
		})
		if impErr != nil {
			return nil, fmt.Errorf("save generated image to library: %w", impErr)
		}
		out.ItemID = item.ID
		out.Item = item
	} else {
		out.Base64 = base64.StdEncoding.EncodeToString(imgBytes)
	}
	return out, nil
}

func (m *LibraryManager) AIGenerateVideoViaProvider(ctx context.Context, req AIProviderVideoRequest) (*AIProviderVideoResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if m.userData == nil {
		return nil, errors.New("user data store unavailable")
	}
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		return nil, errors.New("prompt is required")
	}
	reg := m.userData.GetAIProviderRegistry()
	prov, model, err := reg.ResolveModel(AICapVideo, req.ProviderID, req.Model)
	if err != nil {
		return nil, err
	}
	ar, w, h := ResolveVideoDimensions(req.AspectRatio, req.Resolution)
	resTier := strings.TrimSpace(req.Resolution)
	if resTier == "" {
		resTier = "720p"
	}
	sizeStr := fmt.Sprintf("%dx%d", w, h)
	duration := req.Duration
	if duration <= 0 {
		duration = 8
	}
	generateAudio := true
	if req.GenerateAudio != nil {
		generateAudio = *req.GenerateAudio
	}

	var refPNG []byte
	for _, itemID := range req.ReferenceItemIDs {
		itemID = strings.TrimSpace(itemID)
		if itemID == "" {
			continue
		}
		if imgPath, pathErr := m.resolveItemFilePath(itemID); pathErr == nil {
			if pngBytes, cropErr := coverCropImageToPNG(imgPath, w, h); cropErr == nil {
				refPNG = pngBytes
				break
			}
		}
	}
	if len(refPNG) == 0 && len(req.ReferenceImages) > 0 {
		rawStr := strings.TrimSpace(req.ReferenceImages[0].Base64)
		if idx := strings.Index(rawStr, ";base64,"); idx >= 0 {
			rawStr = rawStr[idx+len(";base64,"):]
		}
		if raw, decErr := base64.StdEncoding.DecodeString(rawStr); decErr == nil {
			refPNG = raw
		}
	}

	timeoutSec := max(prov.TimeoutSeconds, 600)
	client := m.newAIHTTPClientWithTimeout(prov.UseProxy, time.Duration(timeoutSec)*time.Second)

	var videoBytes []byte
	if prov.Protocol == AIProtocolGemini {
		videoBytes, err = runGeminiVeoVideoGeneration(ctx, client, prov.BaseURL, prov.APIKey, model, prompt, ar, resTier, duration, generateAudio, refPNG)
	} else {
		videoBytes, err = runOpenAIVideoGeneration(ctx, client, prov.BaseURL, prov.APIKey, model, prompt, sizeStr, duration, refPNG)
	}
	if err != nil {
		return nil, err
	}
	if len(videoBytes) == 0 {
		return nil, errors.New("video provider returned empty video")
	}
	out := &AIProviderVideoResponse{
		ProviderID: prov.ID,
		Model:      model,
		Size:       sizeStr,
		MIMEType:   "video/mp4",
	}
	if req.SaveToLibrary {
		name := strings.TrimSpace(req.Name)
		if name == "" {
			name = aiImageShortName(prompt)
		}
		note := strings.TrimSpace(req.Note)
		if note == "" {
			note = fmt.Sprintf("Model: %s · Ratio: %s · %s · %ds", model, ar, resTier, duration)
		}
		tags := req.Tags
		if len(tags) == 0 {
			tags = []string{"ai-generated"}
		}
		filename := fmt.Sprintf("ai_video_%d.mp4", time.Now().UnixMilli())
		item, impErr := m.ImportFromBytesWithOptions(filename, videoBytes, ImportItemOptions{
			Name:   name,
			Prompt: prompt,
			Note:   note,
			Tags:   tags,
		})
		if impErr != nil {
			return nil, fmt.Errorf("save generated video to library: %w", impErr)
		}
		out.ItemID = item.ID
		out.Item = item
	} else {
		out.Base64 = base64.StdEncoding.EncodeToString(videoBytes)
	}
	return out, nil
}

func (m *LibraryManager) AIProxyRequest(ctx context.Context, req AIProxyRequest) (*AIProxyResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if m.userData == nil {
		return nil, errors.New("user data store unavailable")
	}
	pid := strings.TrimSpace(req.ProviderID)
	if pid == "" {
		return nil, errors.New("providerId is required")
	}
	reg := m.userData.GetAIProviderRegistry()
	var prov *AIProviderConfig
	for i := range reg.Providers {
		if reg.Providers[i].ID == pid {
			prov = &reg.Providers[i]
			break
		}
	}
	if prov == nil {
		return nil, fmt.Errorf("AI provider %q not found", pid)
	}
	if !prov.Enabled || !prov.Configured() {
		return nil, fmt.Errorf("AI provider %q is disabled or not configured", prov.Name)
	}
	relPath := strings.TrimSpace(req.Path)
	if relPath == "" {
		return nil, errors.New("path is required")
	}
	if strings.Contains(relPath, "://") || strings.Contains(relPath, "..") {
		return nil, errors.New("path must be relative to provider base URL")
	}
	if !strings.HasPrefix(relPath, "/") {
		relPath = "/" + relPath
	}
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		method = http.MethodPost
	}
	var bodyReader io.Reader
	if req.Body != nil {
		switch b := req.Body.(type) {
		case string:
			bodyReader = strings.NewReader(b)
		default:
			raw, err := json.Marshal(b)
			if err != nil {
				return nil, err
			}
			bodyReader = bytes.NewReader(raw)
		}
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, prov.BaseURL+relPath, bodyReader)
	if err != nil {
		return nil, err
	}
	if bodyReader != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	for k, v := range req.Headers {
		lk := strings.ToLower(strings.TrimSpace(k))
		if lk == "authorization" || lk == "x-api-key" || lk == "x-goog-api-key" || lk == "host" {
			continue
		}
		if strings.TrimSpace(k) != "" {
			httpReq.Header.Set(k, v)
		}
	}
	applyProviderAuthHeaders(httpReq, *prov)

	client := m.newAIHTTPClientWithTimeout(prov.UseProxy, time.Duration(prov.TimeoutSeconds)*time.Second)
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	headers := make(map[string]string, len(resp.Header))
	for k, vals := range resp.Header {
		if len(vals) > 0 {
			headers[k] = vals[0]
		}
	}
	out := &AIProxyResponse{
		Status:  resp.StatusCode,
		Headers: headers,
		Body:    string(respBody),
	}
	var parsedJSON any
	if json.Unmarshal(respBody, &parsedJSON) == nil {
		out.JSON = parsedJSON
	}
	return out, nil
}

func (s *Service) GetAIProviderRegistry() AIProviderRegistry {
	if s.mgr == nil || s.mgr.userData == nil {
		return DefaultAIProviderRegistry()
	}
	return s.mgr.userData.GetAIProviderRegistry()
}

func (s *Service) SetAIProviderRegistry(reg AIProviderRegistry) error {
	if s.mgr == nil || s.mgr.userData == nil {
		return ErrCoreNotInitialized
	}
	norm := NormalizeAIProviderRegistry(reg)
	if err := s.mgr.userData.SetAIProviderRegistry(norm); err != nil {
		return err
	}
	s.emit(AIProvidersChangedEvent, norm)
	return nil
}

func (s *Service) FetchAIProviderModels(ctx context.Context, protocol, baseURL, apiKey string, useProxy bool) ([]AIModelConfig, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.FetchAIProviderModels(ctx, protocol, baseURL, apiKey, useProxy)
}

func (s *Service) ListAIProviders() []AIProviderSummary {
	return s.GetAIProviderRegistry().ListProviderSummaries()
}

func (s *Service) ListAIModels(capability, providerID string) AIModelsListResponse {
	return s.GetAIProviderRegistry().ListModels(capability, providerID)
}

func (s *Service) AIChat(ctx context.Context, req AIChatRequest) (*AIChatResponse, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.AIChat(ctx, req)
}

func (s *Service) AIGenerateImageViaProvider(ctx context.Context, req AIProviderImageRequest) (*AIProviderImageResponse, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.AIGenerateImageViaProvider(ctx, req)
}

func (s *Service) AIGenerateVideoViaProvider(ctx context.Context, req AIProviderVideoRequest) (*AIProviderVideoResponse, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.AIGenerateVideoViaProvider(ctx, req)
}

func (s *Service) AIProxyRequest(ctx context.Context, req AIProxyRequest) (*AIProxyResponse, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.AIProxyRequest(ctx, req)
}
