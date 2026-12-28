package core

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func makeTinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: 255, G: 120, B: 40, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestAIProviderLegacyMigrationAndSanitization(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	store, err := NewUserDataStore()
	if err != nil {
		t.Fatalf("NewUserDataStore: %v", err)
	}
	if err := store.SetAIImageSettings(AIImageSettings{
		BaseURL:     "https://api.openai.com/v1",
		APIKey:      "sk-secret-value-123",
		APIFormat:   AIAPIFormatOpenAI,
		Model:       "gpt-image-1",
		Models:      []string{"gpt-image-1", "dall-e-3"},
		VideoModel:  "sora-2",
		VideoModels: []string{"sora-2"},
	}); err != nil {
		t.Fatalf("SetAIImageSettings: %v", err)
	}

	reg := store.GetAIProviderRegistry()
	if len(reg.Providers) != 1 {
		t.Fatalf("expected 1 migrated provider, got %d", len(reg.Providers))
	}
	if reg.Defaults.Image != "default/gpt-image-1" {
		t.Fatalf("unexpected default image model: %q", reg.Defaults.Image)
	}
	if reg.Defaults.Video != "default/sora-2" {
		t.Fatalf("unexpected default video model: %q", reg.Defaults.Video)
	}

	summaries := reg.ListProviderSummaries()
	rawJSON, _ := json.Marshal(summaries)
	if strings.Contains(string(rawJSON), "sk-secret-value-123") {
		t.Fatalf("provider summary leaked API key: %s", string(rawJSON))
	}
	if !summaries[0].Configured {
		t.Fatalf("expected migrated provider to report Configured=true")
	}

	imgList := reg.ListModels(AICapImage, "")
	if len(imgList.Models) != 2 {
		t.Fatalf("expected 2 image models, got %d", len(imgList.Models))
	}
}

func TestAIProviderGatewayChatImageAndProxy(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	tinyPNG := makeTinyPNG(t)
	tinyB64 := base64.StdEncoding.EncodeToString(tinyPNG)

	var seenOpenAIAuth, seenGeminiKey, seenAnthropicKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/openai/v1/chat/completions":
			seenOpenAIAuth = r.Header.Get("Authorization")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"hello from openai"}}],"usage":{"total_tokens":12}}`))
		case r.URL.Path == "/openai/v1/images/generations":
			seenOpenAIAuth = r.Header.Get("Authorization")
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{{"b64_json": tinyB64}},
			})
		case r.URL.Path == "/openai/v1/custom/echo":
			seenOpenAIAuth = r.Header.Get("Authorization")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true,"echo":"proxy"}`))
		case strings.HasPrefix(r.URL.Path, "/gemini/v1beta/models/") && strings.HasSuffix(r.URL.Path, ":generateContent"):
			seenGeminiKey = r.Header.Get("x-goog-api-key")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"hello from gemini"}]}}]}`))
		case r.URL.Path == "/anthropic/v1/messages":
			seenAnthropicKey = r.Header.Get("x-api-key")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"hello from claude"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	mgr := NewLibraryManager()
	t.Cleanup(func() { _ = mgr.CloseLibrary() })
	svc := NewService(mgr)

	if err := svc.SetAIProviderRegistry(AIProviderRegistry{
		Providers: []AIProviderConfig{
			{
				ID:       "openai",
				Name:     "OpenAI",
				Protocol: AIProtocolOpenAI,
				BaseURL:  srv.URL + "/openai/v1",
				APIKey:   "sk-openai",
				Enabled:  true,
				Models: []AIModelConfig{
					{ID: "gpt-4o", Capabilities: []string{AICapChat, AICapVision}, Enabled: true},
					{ID: "gpt-image-1", Capabilities: []string{AICapImage}, Enabled: true},
				},
			},
			{
				ID:       "gemini",
				Name:     "Gemini",
				Protocol: AIProtocolGemini,
				BaseURL:  srv.URL + "/gemini/v1beta",
				APIKey:   "gem-key",
				Enabled:  true,
				Models: []AIModelConfig{
					{ID: "gemini-2.5-flash", Capabilities: []string{AICapChat, AICapVision}, Enabled: true},
				},
			},
			{
				ID:       "anthropic",
				Name:     "Anthropic",
				Protocol: AIProtocolAnthropic,
				BaseURL:  srv.URL + "/anthropic/v1",
				APIKey:   "ant-key",
				Enabled:  true,
				Models: []AIModelConfig{
					{ID: "claude-sonnet-4", Capabilities: []string{AICapChat}, Enabled: true},
				},
			},
		},
		Defaults: AIDefaultModels{
			Chat:  "openai/gpt-4o",
			Image: "openai/gpt-image-1",
		},
	}); err != nil {
		t.Fatalf("SetAIProviderRegistry: %v", err)
	}

	chatRes, err := svc.AIChat(context.Background(), AIChatRequest{
		Messages: []AIChatMessage{{Role: "user", Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("AIChat openai: %v", err)
	}
	if chatRes.Text != "hello from openai" || seenOpenAIAuth != "Bearer sk-openai" {
		t.Fatalf("unexpected openai chat res=%+v auth=%q", chatRes, seenOpenAIAuth)
	}

	gemRes, err := svc.AIChat(context.Background(), AIChatRequest{
		Model:    "gemini/gemini-2.5-flash",
		Messages: []AIChatMessage{{Role: "user", Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("AIChat gemini: %v", err)
	}
	if gemRes.Text != "hello from gemini" || seenGeminiKey != "gem-key" {
		t.Fatalf("unexpected gemini chat res=%+v key=%q", gemRes, seenGeminiKey)
	}

	antRes, err := svc.AIChat(context.Background(), AIChatRequest{
		ProviderID: "anthropic",
		Model:      "claude-sonnet-4",
		Messages:   []AIChatMessage{{Role: "user", Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("AIChat anthropic: %v", err)
	}
	if antRes.Text != "hello from claude" || seenAnthropicKey != "ant-key" {
		t.Fatalf("unexpected anthropic chat res=%+v key=%q", antRes, seenAnthropicKey)
	}

	imgRes, err := svc.AIGenerateImageViaProvider(context.Background(), AIProviderImageRequest{
		Prompt: "orange sunset",
	})
	if err != nil {
		t.Fatalf("AIGenerateImageViaProvider: %v", err)
	}
	if imgRes.Base64 == "" || imgRes.MIMEType != "image/png" {
		t.Fatalf("expected inline png response, got mime=%q len=%d", imgRes.MIMEType, len(imgRes.Base64))
	}

	proxyRes, err := svc.AIProxyRequest(context.Background(), AIProxyRequest{
		ProviderID: "openai",
		Path:       "/custom/echo",
		Method:     "POST",
		Headers:    map[string]string{"Authorization": "Bearer spoofed"},
		Body:       map[string]any{"hello": "world"},
	})
	if err != nil {
		t.Fatalf("AIProxyRequest: %v", err)
	}
	if proxyRes.Status != 200 || seenOpenAIAuth != "Bearer sk-openai" {
		t.Fatalf("proxy auth override failed: status=%d auth=%q", proxyRes.Status, seenOpenAIAuth)
	}
}
