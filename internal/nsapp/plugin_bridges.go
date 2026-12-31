package nsapp

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/plugin"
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
	return b.svc.ListLibraryItems(strings.TrimSpace(query), "desc", offset, limit)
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
	opts := core.ImportItemOptions{
		Name:   strings.TrimSpace(req.Name),
		Note:   strings.TrimSpace(req.Note),
		Prompt: strings.TrimSpace(req.Prompt),
		Tags:   req.Tags,
	}
	var (
		item *core.Item
		err  error
	)
	if len(req.Bytes) > 0 {
		item, err = b.svc.ImportFromBytesWithOptions(filename, req.Bytes, opts)
	} else {
		item, err = b.svc.ImportFromBase64WithOptions(filename, strings.TrimSpace(req.Base64), opts)
	}
	if err != nil || item == nil {
		return nil, err
	}
	return item, nil
}

func (b *nsappLibraryBridge) CreateItemVersion(itemID string, req plugin.LibraryImportRequest) (*core.Item, error) {
	if b.svc == nil {
		return nil, errors.New("service unavailable")
	}
	var data []byte
	if len(req.Bytes) > 0 {
		data = req.Bytes
	} else {
		raw := strings.TrimSpace(req.Base64)
		if idx := strings.Index(raw, ","); strings.HasPrefix(raw, "data:") && idx >= 0 {
			raw = raw[idx+1:]
		}
		var err error
		data, err = base64.StdEncoding.DecodeString(raw)
		if err != nil {
			return nil, err
		}
	}
	ext := ""
	if dot := strings.LastIndex(req.Filename, "."); dot >= 0 {
		ext = strings.TrimPrefix(req.Filename[dot:], ".")
	}
	return b.svc.ReplaceItemWithBackup(itemID, data, core.ReplaceItemOptions{
		Extension: ext,
		Prompt:    strings.TrimSpace(req.Prompt),
		Note:      strings.TrimSpace(req.Note),
		Source:    strings.TrimSpace(req.Source),
	})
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
