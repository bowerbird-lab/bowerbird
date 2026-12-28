package nsapp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/plugin"
	"bowerbird/pkg/mcpserver"
)

type nsappLibraryBridge struct {
	host *Host
	svc  *core.Service
}

func (b *nsappLibraryBridge) ActiveLibraryPath() string {
	if b.svc == nil {
		return ""
	}
	lib, err := b.svc.GetActiveLibrary()
	if err != nil || lib == nil {
		return ""
	}
	return lib.Path
}

func (b *nsappLibraryBridge) ListItems(limit, offset int, query string) ([]core.Item, int, error) {
	if b.svc == nil {
		return nil, 0, errors.New("service unavailable")
	}
	if limit <= 0 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	items, err := b.svc.GetItems(strings.TrimSpace(query), "desc")
	if err != nil {
		return nil, 0, err
	}
	total := len(items)
	if offset >= total {
		return []core.Item{}, total, nil
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return items[offset:end], total, nil
}

func (b *nsappLibraryBridge) GetItem(id string) (*core.Item, error) {
	if b.svc == nil {
		return nil, errors.New("service unavailable")
	}
	return b.svc.GetItem(id)
}

func (b *nsappLibraryBridge) ImportItem(req plugin.LibraryImportRequest) (*core.Item, error) {
	if b.svc == nil {
		return nil, errors.New("service unavailable")
	}
	filename := strings.TrimSpace(req.Filename)
	if filename == "" {
		filename = "generated.png"
	}
	item, err := b.svc.ImportFromBase64WithOptions(filename, strings.TrimSpace(req.Base64), core.ImportItemOptions{
		Name:   strings.TrimSpace(req.Name),
		Note:   strings.TrimSpace(req.Note),
		Prompt: strings.TrimSpace(req.Prompt),
		Tags:   req.Tags,
	})
	if err != nil || item == nil {
		return nil, err
	}
	return item, nil
}

func (b *nsappLibraryBridge) GetLegacyAIImageSettings() core.AIImageSettings {
	if b.svc == nil {
		return core.DefaultAIImageSettings()
	}
	return core.NormalizeAIImageSettings(b.svc.GetAIImageSettings())
}

func (b *nsappLibraryBridge) ListCanvases() ([]core.CanvasSummary, error) {
	if b.svc == nil {
		return nil, errors.New("service unavailable")
	}
	return b.svc.ListCanvases()
}

func (b *nsappLibraryBridge) GetCanvas(id string) (*core.Canvas, error) {
	if b.svc == nil {
		return nil, errors.New("service unavailable")
	}
	return b.svc.GetCanvas(id)
}

func (b *nsappLibraryBridge) CreateCanvas(name string, itemIDs []string) (*core.Canvas, error) {
	if b.svc == nil {
		return nil, errors.New("service unavailable")
	}
	return b.svc.CreateCanvas(name, itemIDs...)
}

func (b *nsappLibraryBridge) SaveCanvasData(id string, data core.CanvasData) (*core.Canvas, error) {
	if b.svc == nil {
		return nil, errors.New("service unavailable")
	}
	if err := b.svc.SaveCanvasData(id, data); err != nil {
		return nil, err
	}
	return b.svc.GetCanvas(id)
}

func (b *nsappLibraryBridge) DeleteCanvas(id string) error {
	if b.svc == nil {
		return errors.New("service unavailable")
	}
	return b.svc.DeleteCanvas(id)
}

func (b *nsappLibraryBridge) RenderCanvasHeadless(ctx context.Context, args map[string]any) (*mcpserver.DynamicToolResult, error) {
	if b.svc == nil {
		return nil, errors.New("service unavailable")
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	var params mcpserver.RenderCanvasParams
	if err := json.Unmarshal(raw, &params); err != nil {
		return nil, err
	}
	res, err := b.svc.RenderCanvasHeadless(ctx, params)
	if err != nil {
		return nil, err
	}
	metaJSON, err := json.Marshal(res.Manifest)
	if err != nil {
		return nil, err
	}
	blocks := []mcpserver.DynamicContentBlock{
		{Type: "text", Text: string(metaJSON)},
	}
	if len(res.Data) > 0 {
		mime := strings.TrimSpace(res.MimeType)
		if mime == "" {
			mime = "image/png"
		}
		blocks = append(blocks, mcpserver.DynamicContentBlock{
			Type:     "image",
			Data:     base64.StdEncoding.EncodeToString(res.Data),
			MIMEType: mime,
		})
	}
	return &mcpserver.DynamicToolResult{Content: blocks}, nil
}

type nsappMLBridge struct {
	svc *core.Service
}

func (b *nsappMLBridge) Status() core.AISearchStatus {
	if b.svc == nil {
		return core.AISearchStatus{}
	}
	return b.svc.GetAISearchStatus()
}

func (b *nsappMLBridge) SelectModel(modelID string) error {
	if b.svc == nil {
		return errors.New("service unavailable")
	}
	return b.svc.SetAIModel(modelID)
}

func (b *nsappMLBridge) DownloadModel(mirrorURL string) error {
	if b.svc == nil {
		return errors.New("service unavailable")
	}
	return b.svc.DownloadAIModel(mirrorURL)
}

func (b *nsappMLBridge) CancelDownload() {
	if b.svc != nil {
		b.svc.CancelAIModelDownload()
	}
}

func (b *nsappMLBridge) DeleteModel() error {
	if b.svc == nil {
		return errors.New("service unavailable")
	}
	return b.svc.DeleteAIModel()
}

func (b *nsappMLBridge) EnsureLoaded() error {
	if b.svc == nil {
		return errors.New("service unavailable")
	}
	return b.svc.LoadAIModel()
}

func (b *nsappMLBridge) EmbedText(text string) ([]float32, error) {
	if b.svc == nil {
		return nil, errors.New("service unavailable")
	}
	return b.svc.EmbedAIText(text)
}

func (b *nsappMLBridge) EmbedImage(imagePath string) ([]float32, error) {
	if b.svc == nil {
		return nil, errors.New("service unavailable")
	}
	return b.svc.EmbedAIImage(imagePath)
}

func (b *nsappMLBridge) EmbedComposed(imagePath, text string) ([]float32, error) {
	if b.svc == nil {
		return nil, errors.New("service unavailable")
	}
	return b.svc.EmbedAIComposed(imagePath, text)
}

type nsappAIBridge struct {
	svc *core.Service
}

func (b *nsappAIBridge) ListProviders() []core.AIProviderSummary {
	if b.svc == nil {
		return []core.AIProviderSummary{}
	}
	return b.svc.ListAIProviders()
}

func (b *nsappAIBridge) ListModels(capability, providerID string) core.AIModelsListResponse {
	if b.svc == nil {
		return core.AIModelsListResponse{Models: []core.AIModelSummary{}}
	}
	return b.svc.ListAIModels(capability, providerID)
}

func (b *nsappAIBridge) Chat(ctx context.Context, req core.AIChatRequest) (*core.AIChatResponse, error) {
	if b.svc == nil {
		return nil, errors.New("service unavailable")
	}
	return b.svc.AIChat(ctx, req)
}

func (b *nsappAIBridge) GenerateImage(ctx context.Context, req core.AIProviderImageRequest) (*core.AIProviderImageResponse, error) {
	if b.svc == nil {
		return nil, errors.New("service unavailable")
	}
	return b.svc.AIGenerateImageViaProvider(ctx, req)
}

func (b *nsappAIBridge) GenerateVideo(ctx context.Context, req core.AIProviderVideoRequest) (*core.AIProviderVideoResponse, error) {
	if b.svc == nil {
		return nil, errors.New("service unavailable")
	}
	return b.svc.AIGenerateVideoViaProvider(ctx, req)
}

func (b *nsappAIBridge) ProxyRequest(ctx context.Context, req core.AIProxyRequest) (*core.AIProxyResponse, error) {
	if b.svc == nil {
		return nil, errors.New("service unavailable")
	}
	return b.svc.AIProxyRequest(ctx, req)
}
