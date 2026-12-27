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
	"math"
	"mime/multipart"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	xdraw "golang.org/x/image/draw"
)

var aiVideoPollInterval = 2500 * time.Millisecond

func ResolveVideoDimensions(aspectRatio, resolution string) (string, int, int) {
	ar := strings.TrimSpace(aspectRatio)
	if ar != "16:9" && ar != "9:16" && ar != "1:1" {
		ar = "16:9"
	}
	res := strings.ToLower(strings.TrimSpace(resolution))
	if res == "1080p" {
		switch ar {
		case "9:16":
			return ar, 1080, 1920
		case "1:1":
			return ar, 1080, 1080
		default:
			return ar, 1920, 1080
		}
	}
	switch ar {
	case "9:16":
		return ar, 720, 1280
	case "1:1":
		return ar, 720, 720
	default:
		return ar, 1280, 720
	}
}

func coverCropImageToPNG(imagePath string, targetW, targetH int) ([]byte, error) {
	f, err := os.Open(imagePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return nil, errors.New("invalid source image")
	}
	if targetW <= 0 || targetH <= 0 {
		targetW, targetH = sw, sh
	}
	srcRatio := float64(sw) / float64(sh)
	dstRatio := float64(targetW) / float64(targetH)
	cropRect := b
	if srcRatio > dstRatio {
		newW := max(1, int(math.Round(float64(sh)*dstRatio)))
		dx := (sw - newW) / 2
		cropRect = image.Rect(b.Min.X+dx, b.Min.Y, b.Min.X+dx+newW, b.Max.Y)
	} else if srcRatio < dstRatio {
		newH := max(1, int(math.Round(float64(sw)/dstRatio)))
		dy := (sh - newH) / 2
		cropRect = image.Rect(b.Min.X, b.Min.Y+dy, b.Max.X, b.Min.Y+dy+newH)
	}
	dst := image.NewNRGBA(image.Rect(0, 0, targetW, targetH))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, cropRect, xdraw.Over, nil)
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (m *LibraryManager) GenerateAIVideo(ctx context.Context, req AIImageGenerateRequest) (*AIImageGenerateResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		return nil, errors.New("prompt is required")
	}
	if m.userData == nil {
		return nil, errors.New("user data store unavailable")
	}
	cfg := NormalizeAIImageSettings(m.userData.GetAIImageSettings())
	baseURL := cfg.EffectiveVideoBaseURL()
	apiKey := cfg.EffectiveVideoAPIKey()
	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = cfg.VideoModel
	}
	if model == "" && len(cfg.VideoModels) > 0 {
		model = cfg.VideoModels[0]
	}
	if baseURL == "" || apiKey == "" || model == "" {
		return nil, errors.New("AI video API is not configured (set Base URL, API Key, and Video Model)")
	}

	ar := strings.TrimSpace(req.AspectRatio)
	if ar == "" {
		ar = cfg.VideoAspectRatio
	}
	res := strings.TrimSpace(req.Resolution)
	if res == "" {
		res = cfg.VideoResolution
	}
	ar, w, h := ResolveVideoDimensions(ar, res)
	sizeStr := fmt.Sprintf("%dx%d", w, h)

	duration := req.Duration
	if duration <= 0 {
		duration = cfg.VideoDuration
	}
	if duration <= 0 {
		duration = 8
	}
	generateAudio := cfg.VideoAudioEnabled()
	if req.GenerateAudio != nil {
		generateAudio = *req.GenerateAudio
	}

	var refPNG []byte
	firstRefItemID := strings.TrimSpace(req.RefItemID)
	if firstRefItemID == "" {
		for _, r := range req.References {
			if strings.TrimSpace(r.ItemID) != "" {
				firstRefItemID = strings.TrimSpace(r.ItemID)
				break
			}
			if len(r.ItemIDs) > 0 && strings.TrimSpace(r.ItemIDs[0]) != "" {
				firstRefItemID = strings.TrimSpace(r.ItemIDs[0])
				break
			}
		}
	}
	if firstRefItemID != "" {
		imgPath, pathErr := m.resolveItemFilePath(firstRefItemID)
		if pathErr != nil {
			return nil, pathErr
		}
		pngBytes, cropErr := coverCropImageToPNG(imgPath, w, h)
		if cropErr != nil {
			return nil, fmt.Errorf("prepare video reference frame: %w", cropErr)
		}
		refPNG = pngBytes
	}

	timeoutSec := max(cfg.TimeoutSeconds, 600)
	client := m.newAIHTTPClientWithTimeout(cfg.UseProxy, time.Duration(timeoutSec)*time.Second)

	apiFormat := resolveAIAPIFormat(cfg.EffectiveVideoAPIFormat(), baseURL, model)
	var videoBytes []byte
	var err error
	if apiFormat == AIAPIFormatGemini {
		videoBytes, err = runGeminiVeoVideoGeneration(ctx, client, baseURL, apiKey, model, prompt, ar, res, duration, generateAudio, refPNG)
	} else {
		videoBytes, err = runOpenAIVideoGeneration(ctx, client, baseURL, apiKey, model, prompt, sizeStr, duration, refPNG)
	}
	if err != nil {
		return nil, err
	}
	if len(videoBytes) == 0 {
		return nil, errors.New("AI video API returned empty video")
	}

	filename := fmt.Sprintf("ai_video_%d.mp4", time.Now().UnixMilli())
	b64 := base64.StdEncoding.EncodeToString(videoBytes)
	item, err := m.ImportFromBase64WithOptions(filename, b64, ImportItemOptions{
		Name:   aiImageShortName(prompt),
		Prompt: prompt,
		Note:   fmt.Sprintf("Model: %s · Ratio: %s · %s · %ds", model, ar, res, duration),
	})
	if err != nil {
		return nil, fmt.Errorf("save generated video to library: %w", err)
	}
	return &AIImageGenerateResult{
		Item:      item,
		Model:     model,
		Size:      sizeStr,
		Prompt:    prompt,
		MediaKind: "video",
	}, nil
}

func runOpenAIVideoGeneration(ctx context.Context, client *http.Client, baseURL, apiKey, model, prompt, size string, duration int, refPNG []byte) ([]byte, error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("model", model)
	_ = mw.WriteField("prompt", prompt)
	_ = mw.WriteField("size", size)
	_ = mw.WriteField("seconds", strconv.Itoa(duration))
	if len(refPNG) > 0 {
		part, err := mw.CreateFormFile("input_reference", "reference.png")
		if err != nil {
			return nil, err
		}
		if _, err := part.Write(refPNG); err != nil {
			return nil, err
		}
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}

	endpoint := baseURL + "/videos"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &body)
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", mw.FormDataContentType())
	httpReq.Header.Set("Authorization", "Bearer "+apiKey)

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
		return nil, fmt.Errorf("AI video API HTTP %d: %s", resp.StatusCode, strings.TrimSpace(extractAPIErrorMessage(respBody)))
	}

	type videoJobResp struct {
		ID       string `json:"id"`
		Status   string `json:"status"`
		URL      string `json:"url"`
		VideoURL string `json:"video_url"`
		Error    *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	var job videoJobResp
	if err := json.Unmarshal(respBody, &job); err != nil {
		return nil, fmt.Errorf("decode AI video response: %w", err)
	}
	if job.Error != nil && job.Error.Message != "" {
		return nil, errors.New(job.Error.Message)
	}
	if job.ID == "" {
		return nil, errors.New("AI video API returned missing job id")
	}

	status := strings.ToLower(strings.TrimSpace(job.Status))
	directURL := strings.TrimSpace(job.URL)
	if directURL == "" {
		directURL = strings.TrimSpace(job.VideoURL)
	}

	for status != "completed" && status != "succeeded" {
		if status == "failed" || status == "cancelled" || status == "canceled" {
			return nil, fmt.Errorf("AI video generation %s", status)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(aiVideoPollInterval):
		}
		pollReq, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/videos/"+job.ID, nil)
		if reqErr != nil {
			return nil, reqErr
		}
		pollReq.Header.Set("Authorization", "Bearer "+apiKey)
		pollResp, pollErr := client.Do(pollReq)
		if pollErr != nil {
			return nil, pollErr
		}
		pollBody, readErr := io.ReadAll(io.LimitReader(pollResp.Body, 16<<20))
		_ = pollResp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if pollResp.StatusCode < 200 || pollResp.StatusCode >= 300 {
			return nil, fmt.Errorf("AI video status HTTP %d: %s", pollResp.StatusCode, strings.TrimSpace(extractAPIErrorMessage(pollBody)))
		}
		var next videoJobResp
		if err := json.Unmarshal(pollBody, &next); err != nil {
			return nil, fmt.Errorf("decode AI video status: %w", err)
		}
		if next.Error != nil && next.Error.Message != "" {
			return nil, errors.New(next.Error.Message)
		}
		status = strings.ToLower(strings.TrimSpace(next.Status))
		if u := strings.TrimSpace(next.URL); u != "" {
			directURL = u
		} else if u := strings.TrimSpace(next.VideoURL); u != "" {
			directURL = u
		}
	}

	dlURL := directURL
	useAuth := false
	if dlURL == "" {
		dlURL = fmt.Sprintf("%s/videos/%s/content?variant=video", baseURL, job.ID)
		useAuth = true
	}
	dlReq, err := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
	if err != nil {
		return nil, err
	}
	if useAuth {
		dlReq.Header.Set("Authorization", "Bearer "+apiKey)
	}
	dlResp, err := client.Do(dlReq)
	if err != nil {
		return nil, fmt.Errorf("download generated video: %w", err)
	}
	defer dlResp.Body.Close()
	if dlResp.StatusCode < 200 || dlResp.StatusCode >= 300 {
		return nil, fmt.Errorf("download generated video failed: HTTP %d", dlResp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(dlResp.Body, 256<<20))
}

func runGeminiVeoVideoGeneration(ctx context.Context, client *http.Client, baseURL, apiKey, model, prompt, aspectRatio, resolution string, duration int, generateAudio bool, refPNG []byte) ([]byte, error) {
	instance := map[string]any{
		"prompt": prompt,
	}
	if len(refPNG) > 0 {
		instance["image"] = map[string]any{
			"bytesBase64Encoded": base64.StdEncoding.EncodeToString(refPNG),
			"mimeType":           "image/png",
		}
	}
	params := map[string]any{
		"aspectRatio":     aspectRatio,
		"resolution":      resolution,
		"durationSeconds": duration,
		"sampleCount":     1,
		"generateAudio":   generateAudio,
	}
	payload := map[string]any{
		"instances":  []map[string]any{instance},
		"parameters": params,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	cleanModel := strings.TrimPrefix(strings.TrimSpace(model), "models/")
	endpoint := fmt.Sprintf("%s/models/%s:predictLongRunning", baseURL, cleanModel)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", apiKey)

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
		return nil, fmt.Errorf("Gemini video API HTTP %d: %s", resp.StatusCode, strings.TrimSpace(extractAPIErrorMessage(respBody)))
	}

	var opResp struct {
		Name  string `json:"name"`
		Done  bool   `json:"done"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
		Response *struct {
			GenerateVideoResponse *struct {
				GeneratedSamples []struct {
					Video struct {
						URI                string `json:"uri"`
						BytesBase64Encoded string `json:"bytesBase64Encoded"`
					} `json:"video"`
				} `json:"generatedSamples"`
			} `json:"generateVideoResponse"`
		} `json:"response"`
	}
	if err := json.Unmarshal(respBody, &opResp); err != nil {
		return nil, fmt.Errorf("decode Gemini video operation: %w", err)
	}
	if opResp.Error != nil && opResp.Error.Message != "" {
		return nil, errors.New(opResp.Error.Message)
	}
	opName := strings.TrimPrefix(strings.TrimSpace(opResp.Name), "/")
	if opName == "" && !opResp.Done {
		return nil, errors.New("Gemini video API returned missing operation name")
	}

	for !opResp.Done {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(aiVideoPollInterval):
		}
		pollURL := fmt.Sprintf("%s/%s", baseURL, opName)
		pollReq, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, pollURL, nil)
		if reqErr != nil {
			return nil, reqErr
		}
		pollReq.Header.Set("x-goog-api-key", apiKey)
		pollResp, pollErr := client.Do(pollReq)
		if pollErr != nil {
			return nil, pollErr
		}
		pollBody, readErr := io.ReadAll(io.LimitReader(pollResp.Body, 16<<20))
		_ = pollResp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if pollResp.StatusCode < 200 || pollResp.StatusCode >= 300 {
			return nil, fmt.Errorf("Gemini video poll HTTP %d: %s", pollResp.StatusCode, strings.TrimSpace(extractAPIErrorMessage(pollBody)))
		}
		opResp.Error = nil
		opResp.Response = nil
		if err := json.Unmarshal(pollBody, &opResp); err != nil {
			return nil, fmt.Errorf("decode Gemini video poll: %w", err)
		}
		if opResp.Error != nil && opResp.Error.Message != "" {
			return nil, errors.New(opResp.Error.Message)
		}
	}

	if opResp.Response == nil || opResp.Response.GenerateVideoResponse == nil || len(opResp.Response.GenerateVideoResponse.GeneratedSamples) == 0 {
		return nil, errors.New("Gemini video operation completed with no video samples")
	}
	sample := opResp.Response.GenerateVideoResponse.GeneratedSamples[0].Video
	if sample.BytesBase64Encoded != "" {
		return base64.StdEncoding.DecodeString(sample.BytesBase64Encoded)
	}
	if sample.URI == "" {
		return nil, errors.New("Gemini video sample missing uri and bytes")
	}
	dlReq, err := http.NewRequestWithContext(ctx, http.MethodGet, sample.URI, nil)
	if err != nil {
		return nil, err
	}
	dlReq.Header.Set("x-goog-api-key", apiKey)
	dlResp, err := client.Do(dlReq)
	if err != nil {
		return nil, fmt.Errorf("download Gemini video: %w", err)
	}
	defer dlResp.Body.Close()
	if dlResp.StatusCode < 200 || dlResp.StatusCode >= 300 {
		return nil, fmt.Errorf("download Gemini video failed: HTTP %d", dlResp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(dlResp.Body, 256<<20))
}
