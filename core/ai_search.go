package core

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"bowerbird/pkg/aisearch"

	_ "modernc.org/sqlite/vec"
)

const (
	AISearchPluginID           = "builtin.ai-search"
	AISearchStatusChangedEvent = "aisearch:status"

	AISearchStrictnessRelaxed  = "relaxed"
	AISearchStrictnessBalanced = "balanced"
	AISearchStrictnessStrict   = "strict"
)

var ErrAIModelIndexMismatch = errors.New("library vector index was built with a different AI model")

type AIModelOption struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Description   string   `json:"description"`
	Languages     []string `json:"languages"`
	Dim           int      `json:"dim"`
	ExpectedBytes int64    `json:"expectedBytes"`
	Downloaded    bool     `json:"downloaded"`
}

type AISearchStatus struct {
	ModelID            string          `json:"modelId"`
	ModelName          string          `json:"modelName"`
	ModelDim           int             `json:"modelDim"`
	AvailableModels    []AIModelOption `json:"availableModels"`
	ModelDir           string          `json:"modelDir"`
	DefaultModelDir    string          `json:"defaultModelDir"`
	CustomModelDir     bool            `json:"customModelDir"`
	VectorDBPath       string          `json:"vectorDbPath"`
	IndexModelID       string          `json:"indexModelId"`
	IndexModelDim      int             `json:"indexModelDim"`
	IndexModelMismatch bool            `json:"indexModelMismatch"`
	MirrorURL          string          `json:"mirrorUrl"`
	ActiveProxy        string          `json:"activeProxy"`
	Downloaded         bool            `json:"downloaded"`
	ModelSizeBytes     int64           `json:"modelSizeBytes"`
	ExpectedBytes      int64           `json:"expectedBytes"`
	Downloading        bool            `json:"downloading"`
	DownloadFile       string          `json:"downloadFile"`
	DownloadBytes      int64           `json:"downloadBytes"`
	DownloadTotal      int64           `json:"downloadTotal"`
	DownloadSpeedBPS   int64           `json:"downloadSpeedBps"`
	DownloadProgress   float64         `json:"downloadProgress"`
	Loading            bool            `json:"loading"`
	Loaded             bool            `json:"loaded"`
	Indexing                  bool            `json:"indexing"`
	IndexProcessed            int             `json:"indexProcessed"`
	IndexTotal                int             `json:"indexTotal"`
	IndexedCount              int             `json:"indexedCount"`
	TotalImages               int             `json:"totalImages"`
	IndexConcurrency          int             `json:"indexConcurrency"`
	EffectiveIndexConcurrency int             `json:"effectiveIndexConcurrency"`
	MaxIndexConcurrency       int             `json:"maxIndexConcurrency"`
	LastError                 string          `json:"lastError"`
}

type AISearchRequest struct {
	Text               string   `json:"text"`
	ReferenceItemID    string   `json:"referenceItemId"`
	ReferenceImagePath string   `json:"referenceImagePath"`
	FilterQuery        string   `json:"filterQuery"`
	FolderScope        []string `json:"folderScope"`
	OnlyUnrated        bool     `json:"onlyUnrated"`
	Limit              int      `json:"limit"`
	Strictness         string   `json:"strictness"`
	MinScore           float32  `json:"minScore"`
}

type AISearchResult struct {
	Items            []Item             `json:"items"`
	Scores           map[string]float32 `json:"scores"`
	Total            int                `json:"total"`
	TotalSize        int64              `json:"totalSize"`
	IndexedCount     int                `json:"indexedCount"`
	TotalImages      int                `json:"totalImages"`
	AppliedThreshold float32            `json:"appliedThreshold"`
	TopScore         float32            `json:"topScore"`
}

type aiEnqueueTask struct {
	mgr     *LibraryManager
	libPath string
	item    Item
}

type AISearchEngine struct {
	mu               sync.RWMutex
	activeSpec       aisearch.ModelSpec
	customRootDir    string
	mirrorURL        string
	activeProxy      string
	networkSettings  NetworkSettings
	model            aisearch.Embedder
	loading          bool
	downloading      bool
	downloadFile     string
	downloadBytes    int64
	downloadTotal    int64
	downloadSpeedBPS int64
	downloadCancel   context.CancelFunc
	indexing         bool
	indexProcessed   int
	indexTotal       int
	indexConcurrency int
	indexCancel      context.CancelFunc
	lastError        string
	cachedIndexed    int
	cachedTotalImgs  int
	cachedIdxModelID string
	cachedIdxDim     int
	httpClient       *http.Client
	emitFn           func(name string, payload any)

	enqueueMu      sync.Mutex
	enqueueQueue   []aiEnqueueTask
	enqueueQueued  map[string]struct{}
	enqueueRunning bool
}

func DefaultAIModelDir() string {
	return defaultModelDirForSpec(aisearch.DefaultModelSpec())
}

func defaultModelDirForSpec(spec aisearch.ModelSpec) string {
	slug := spec.Slug
	if slug == "" {
		slug = "bge-vl-base"
	}
	return filepath.Join(UserDataDir(), "models", slug)
}

func resolveModelDirForSpec(spec aisearch.ModelSpec, customRootDir string) string {
	trimmed := strings.TrimSpace(customRootDir)
	if trimmed == "" {
		return defaultModelDirForSpec(spec)
	}
	cleaned := filepath.Clean(trimmed)
	if spec.ID == aisearch.DefaultModelID {
		return cleaned
	}
	if ready, _ := aisearch.ModelSpecFilesReady(spec, cleaned); ready {
		return cleaned
	}
	return filepath.Join(cleaned, spec.Slug)
}

func NewAISearchEngine(modelDir string) *AISearchEngine {
	return NewAISearchEngineWithModel("", modelDir)
}

func NewAISearchEngineWithModel(modelID, customModelDir string) *AISearchEngine {
	spec, ok := aisearch.LookupModel(modelID)
	if !ok {
		spec = aisearch.DefaultModelSpec()
	}
	custom := strings.TrimSpace(customModelDir)
	if custom != "" {
		custom = filepath.Clean(custom)
		if custom == filepath.Clean(defaultModelDirForSpec(spec)) {
			custom = ""
		}
	}
	ns := NetworkSettings{ProxyMode: ProxyModeSystem}
	return &AISearchEngine{
		activeSpec:      spec,
		customRootDir:   custom,
		mirrorURL:       aisearch.DefaultMirrorBaseURL,
		networkSettings: ns,
		httpClient: &http.Client{
			Transport: CreateProxyTransport(ns),
		},
	}
}

func DefaultAIIndexConcurrency() int {
	n := runtime.NumCPU() / 2
	if n < 2 {
		n = 2
	}
	if n > 4 {
		n = 4
	}
	if maxC := MaxAIIndexConcurrency(); n > maxC {
		n = maxC
	}
	return n
}

func MaxAIIndexConcurrency() int {
	n := runtime.NumCPU()
	if n < 1 {
		n = 1
	}
	if n > 16 {
		n = 16
	}
	return n
}

func normalizeAIIndexConcurrency(n int) int {
	if n <= 0 {
		return 0
	}
	maxC := MaxAIIndexConcurrency()
	if n > maxC {
		return maxC
	}
	return n
}

func (e *AISearchEngine) SetInitialIndexConcurrency(n int) {
	e.mu.Lock()
	e.indexConcurrency = normalizeAIIndexConcurrency(n)
	e.mu.Unlock()
}

func (e *AISearchEngine) effectiveConcurrency() int {
	e.mu.RLock()
	cfg := e.indexConcurrency
	e.mu.RUnlock()
	if cfg <= 0 {
		return DefaultAIIndexConcurrency()
	}
	return cfg
}

func (e *AISearchEngine) SetIndexConcurrency(mgr *LibraryManager, n int) error {
	norm := normalizeAIIndexConcurrency(n)
	e.mu.Lock()
	e.indexConcurrency = norm
	e.mu.Unlock()
	if mgr != nil && mgr.userData != nil {
		if err := mgr.userData.SetAIIndexConcurrency(norm); err != nil {
			return err
		}
	}
	e.emitStatus(mgr)
	return nil
}

func (e *AISearchEngine) ActiveModelSpec() aisearch.ModelSpec {
	e.mu.RLock()
	spec := e.activeSpec
	e.mu.RUnlock()
	return spec
}

func (e *AISearchEngine) SetActiveModel(mgr *LibraryManager, modelID string) error {
	spec, ok := aisearch.LookupModel(modelID)
	if !ok {
		return fmt.Errorf("unknown AI model: %s", modelID)
	}
	e.mu.Lock()
	if e.downloading {
		e.mu.Unlock()
		return errors.New("cannot switch AI model while downloading")
	}
	if e.loading {
		e.mu.Unlock()
		return errors.New("cannot switch AI model while loading")
	}
	if e.activeSpec.ID != spec.ID {
		if e.indexCancel != nil {
			e.indexCancel()
		}
		if e.model != nil {
			_ = e.model.Close()
			e.model = nil
		}
		e.activeSpec = spec
		e.lastError = ""
	}
	e.mu.Unlock()

	if mgr != nil && mgr.userData != nil {
		persist := ""
		if spec.ID != aisearch.DefaultModelID {
			persist = spec.ID
		}
		if err := mgr.userData.SetAIModelID(persist); err != nil {
			return err
		}
	}
	e.emitStatus(mgr)
	return nil
}

func (e *AISearchEngine) SetModelDir(mgr *LibraryManager, dir string) error {
	cleaned := strings.TrimSpace(dir)
	var custom string
	if cleaned != "" {
		custom = filepath.Clean(cleaned)
		if info, err := os.Stat(custom); err == nil && !info.IsDir() {
			return fmt.Errorf("model path is not a directory: %s", custom)
		}
	}

	e.mu.Lock()
	if e.downloading {
		e.mu.Unlock()
		return errors.New("cannot change model directory while downloading")
	}
	if e.loading {
		e.mu.Unlock()
		return errors.New("cannot change model directory while loading")
	}
	defaultDir := filepath.Clean(defaultModelDirForSpec(e.activeSpec))
	if custom == defaultDir {
		custom = ""
	}
	if e.customRootDir != custom {
		if e.indexCancel != nil {
			e.indexCancel()
		}
		if e.model != nil {
			_ = e.model.Close()
			e.model = nil
		}
		e.customRootDir = custom
		e.lastError = ""
	}
	e.mu.Unlock()

	if mgr != nil && mgr.userData != nil {
		if err := mgr.userData.SetAIModelDir(custom); err != nil {
			return err
		}
	}
	e.emitStatus(mgr)
	return nil
}

func (e *AISearchEngine) SetEmitter(fn func(name string, payload any)) {
	e.mu.Lock()
	e.emitFn = fn
	e.mu.Unlock()
}

func (e *AISearchEngine) UpdateNetworkSettings(settings NetworkSettings) {
	InvalidateOSProxyCache()
	e.mu.Lock()
	e.networkSettings = settings
	e.httpClient = &http.Client{
		Transport: CreateProxyTransport(settings),
	}
	e.mu.Unlock()
}

func (e *AISearchEngine) SetModelForTest(model aisearch.Embedder) {
	e.mu.Lock()
	e.model = model
	e.loading = false
	e.lastError = ""
	if model != nil {
		if spec, ok := aisearch.LookupModel(model.ModelID()); ok {
			e.activeSpec = spec
		} else {
			e.activeSpec = aisearch.ModelSpec{
				ID:         model.ModelID(),
				Slug:       "test-model",
				Name:       model.ModelID(),
				Dim:        model.Dim(),
				Thresholds: aisearch.DefaultModelSpec().Thresholds,
			}
		}
	}
	e.mu.Unlock()
}

func (e *AISearchEngine) IsModelLoaded() bool {
	if e == nil {
		return false
	}
	e.mu.RLock()
	loaded := e.model != nil
	e.mu.RUnlock()
	return loaded
}

func (e *AISearchEngine) emitStatus(mgr *LibraryManager) {
	e.emitStatusMode(mgr, true)
}

func (e *AISearchEngine) emitStatusMode(mgr *LibraryManager, refreshCounts bool) {
	e.mu.RLock()
	fn := e.emitFn
	e.mu.RUnlock()
	st := e.statusSnapshot(mgr, refreshCounts)
	if fn != nil {
		fn(AISearchStatusChangedEvent, st)
	} else if mgr != nil {
		mgr.emit(AISearchStatusChangedEvent, st)
	}
}

func (e *AISearchEngine) Status(mgr *LibraryManager) AISearchStatus {
	return e.statusSnapshot(mgr, true)
}

func (e *AISearchEngine) statusSnapshot(mgr *LibraryManager, refreshCounts bool) AISearchStatus {
	e.mu.RLock()
	spec := e.activeSpec
	customRoot := e.customRootDir
	modelDir := resolveModelDirForSpec(spec, customRoot)
	defaultDir := defaultModelDirForSpec(spec)
	st := AISearchStatus{
		ModelID:          spec.ID,
		ModelName:        spec.Name,
		ModelDim:         spec.Dim,
		ModelDir:         modelDir,
		DefaultModelDir:  defaultDir,
		CustomModelDir:   customRoot != "",
		MirrorURL:        e.mirrorURL,
		ActiveProxy:      e.activeProxy,
		ExpectedBytes:    aisearch.ExpectedModelBytes(spec),
		Downloading:      e.downloading,
		DownloadFile:     e.downloadFile,
		DownloadBytes:    e.downloadBytes,
		DownloadTotal:    e.downloadTotal,
		DownloadSpeedBPS: e.downloadSpeedBPS,
		Loading:          e.loading,
		Loaded:           e.model != nil,
		Indexing:                  e.indexing,
		IndexProcessed:            e.indexProcessed,
		IndexTotal:                e.indexTotal,
		IndexedCount:              e.cachedIndexed,
		TotalImages:               e.cachedTotalImgs,
		IndexConcurrency:          e.indexConcurrency,
		EffectiveIndexConcurrency: func() int {
			if e.indexConcurrency <= 0 {
				return DefaultAIIndexConcurrency()
			}
			return e.indexConcurrency
		}(),
		MaxIndexConcurrency: MaxAIIndexConcurrency(),
		IndexModelID:        e.cachedIdxModelID,
		IndexModelDim:       e.cachedIdxDim,
		LastError:           e.lastError,
	}
	ns := e.networkSettings
	mirror := e.mirrorURL
	e.mu.RUnlock()

	catalog := aisearch.AvailableModels()
	opts := make([]AIModelOption, 0, len(catalog))
	for _, mSpec := range catalog {
		mDir := resolveModelDirForSpec(mSpec, customRoot)
		ready, size := aisearch.ModelSpecFilesReady(mSpec, mDir)
		opts = append(opts, AIModelOption{
			ID:            mSpec.ID,
			Name:          mSpec.Name,
			Description:   mSpec.Description,
			Languages:     append([]string(nil), mSpec.Languages...),
			Dim:           mSpec.Dim,
			ExpectedBytes: aisearch.ExpectedModelBytes(mSpec),
			Downloaded:    ready,
		})
		if mSpec.ID == spec.ID && !st.Downloading && ready {
			st.Downloaded = true
			st.ModelSizeBytes = size
		}
	}
	st.AvailableModels = opts

	if st.ActiveProxy == "" {
		if resolved, err := ResolveActiveProxy(ns, aisearch.NormalizeMirrorBaseURL(mirror)); err == nil {
			st.ActiveProxy = resolved
		}
	}
	if st.DownloadTotal > 0 {
		p := float64(st.DownloadBytes) / float64(st.DownloadTotal)
		if p > 1 {
			p = 1
		}
		st.DownloadProgress = p
	}
	if mgr != nil {
		if lib := mgr.GetActiveLibrary(); lib != nil {
			st.VectorDBPath = filepath.Join(lib.Path, libraryVectorsDBName)
		}
		if refreshCounts {
			idx, tot, boundID, boundDim := mgr.aiIndexState(spec.ID)
			st.IndexedCount = idx
			st.TotalImages = tot
			st.IndexModelID = boundID
			st.IndexModelDim = boundDim
			e.mu.Lock()
			e.cachedIndexed = idx
			e.cachedTotalImgs = tot
			e.cachedIdxModelID = boundID
			e.cachedIdxDim = boundDim
			e.mu.Unlock()
		}
	}
	st.IndexModelMismatch = st.IndexModelID != "" && st.IndexModelID != st.ModelID
	return st
}

func (e *AISearchEngine) StartDownload(mgr *LibraryManager, mirrorURL string) error {
	if mgr != nil {
		ns := mgr.GetNetworkSettings()
		e.UpdateNetworkSettings(ns)
	}

	e.mu.Lock()
	if e.downloading {
		e.mu.Unlock()
		return nil
	}
	if strings.TrimSpace(mirrorURL) != "" {
		e.mirrorURL = aisearch.NormalizeMirrorBaseURL(mirrorURL)
	}
	spec := e.activeSpec
	modelDir := resolveModelDirForSpec(spec, e.customRootDir)
	ns := e.networkSettings
	mirror := e.mirrorURL
	resolvedProxy, _ := ResolveActiveProxy(ns, mirror)
	ctx, cancel := context.WithCancel(context.Background())
	e.downloading = true
	e.downloadFile = ""
	e.downloadBytes = 0
	e.downloadTotal = aisearch.ExpectedModelBytes(spec)
	e.downloadSpeedBPS = 0
	e.activeProxy = resolvedProxy
	e.downloadCancel = cancel
	e.lastError = ""
	client := e.httpClient
	e.mu.Unlock()

	RecordLog("info", "aisearch", fmt.Sprintf("Starting model download %s from %s", spec.ID, mirror), fmt.Sprintf("proxy=%s dir=%s", resolvedProxy, modelDir), 0)
	e.emitStatus(mgr)

	go func() {
		defer cancel()
		var (
			lastEmitTime  = time.Now()
			lastSampleAt  = time.Now()
			lastSampleByt int64
			lastFile      string
		)
		err := aisearch.DownloadModel(ctx, client, spec, modelDir, mirror, func(p aisearch.DownloadProgress) {
			now := time.Now()
			dt := now.Sub(lastSampleAt).Seconds()
			var speed int64
			if dt >= 0.4 {
				delta := p.DownloadedBytes - lastSampleByt
				if delta >= 0 {
					speed = int64(float64(delta) / dt)
				}
				lastSampleAt = now
				lastSampleByt = p.DownloadedBytes
			}

			e.mu.Lock()
			e.downloadFile = p.CurrentFile
			e.downloadBytes = p.DownloadedBytes
			e.downloadTotal = p.TotalBytes
			if speed > 0 {
				if e.downloadSpeedBPS == 0 {
					e.downloadSpeedBPS = speed
				} else {
					e.downloadSpeedBPS = (e.downloadSpeedBPS*2 + speed) / 3
				}
			}
			e.mu.Unlock()

			fileChanged := p.CurrentFile != lastFile
			if fileChanged || now.Sub(lastEmitTime) >= 200*time.Millisecond || p.DownloadedBytes >= p.TotalBytes {
				lastFile = p.CurrentFile
				lastEmitTime = now
				e.emitStatusMode(mgr, false)
			}
		})
		e.mu.Lock()
		e.downloading = false
		e.downloadSpeedBPS = 0
		e.downloadCancel = nil
		if err != nil {
			if !errors.Is(err, context.Canceled) {
				e.lastError = err.Error()
				RecordLog("error", "aisearch", "Model download failed: "+err.Error(), fmt.Sprintf("proxy=%s mirror=%s", resolvedProxy, mirror), 0)
			}
		} else {
			e.lastError = ""
			RecordLog("info", "aisearch", "Model download completed", fmt.Sprintf("model=%s dir=%s", spec.ID, modelDir), 0)
		}
		e.mu.Unlock()
		e.emitStatus(mgr)
	}()
	return nil
}

func (e *AISearchEngine) CancelDownload(mgr *LibraryManager) {
	e.mu.Lock()
	cancel := e.downloadCancel
	e.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	e.emitStatus(mgr)
}

func (e *AISearchEngine) LoadModel(mgr *LibraryManager) error {
	e.mu.Lock()
	if e.model != nil {
		e.mu.Unlock()
		return nil
	}
	if e.loading {
		e.mu.Unlock()
		return errors.New("model is already loading")
	}
	spec := e.activeSpec
	modelDir := resolveModelDirForSpec(spec, e.customRootDir)
	if ready, _ := aisearch.ModelSpecFilesReady(spec, modelDir); !ready {
		e.mu.Unlock()
		return errors.New("AI model is not downloaded yet")
	}
	if spec.Load == nil {
		e.mu.Unlock()
		return fmt.Errorf("model %s has no loader", spec.ID)
	}
	e.loading = true
	e.lastError = ""
	e.mu.Unlock()
	e.emitStatus(mgr)

	model, err := spec.Load(modelDir)

	e.mu.Lock()
	e.loading = false
	if err != nil {
		e.lastError = err.Error()
		e.mu.Unlock()
		e.emitStatus(mgr)
		return err
	}
	e.model = model
	e.lastError = ""
	e.mu.Unlock()
	e.emitStatus(mgr)
	return nil
}

func (e *AISearchEngine) UnloadModel(mgr *LibraryManager) error {
	e.CancelIndexing(mgr)
	e.clearEnqueueQueue()
	e.mu.Lock()
	if e.model != nil {
		_ = e.model.Close()
		e.model = nil
	}
	e.lastError = ""
	e.mu.Unlock()
	e.emitStatus(mgr)
	return nil
}

func (e *AISearchEngine) DeleteModel(mgr *LibraryManager) error {
	e.CancelDownload(mgr)
	e.CancelIndexing(mgr)
	e.clearEnqueueQueue()
	e.mu.Lock()
	if e.model != nil {
		_ = e.model.Close()
		e.model = nil
	}
	spec := e.activeSpec
	modelDir := resolveModelDirForSpec(spec, e.customRootDir)
	e.lastError = ""
	e.mu.Unlock()

	if err := aisearch.DeleteModelSpecFiles(spec, modelDir); err != nil {
		e.mu.Lock()
		e.lastError = err.Error()
		e.mu.Unlock()
		e.emitStatus(mgr)
		return err
	}
	e.emitStatus(mgr)
	return nil
}

func (e *AISearchEngine) currentModel() aisearch.Embedder {
	e.mu.RLock()
	m := e.model
	e.mu.RUnlock()
	return m
}

func (e *AISearchEngine) StartIndexing(mgr *LibraryManager) error {
	return e.startIndexingMode(mgr, false)
}

func (e *AISearchEngine) RebuildIndexing(mgr *LibraryManager) error {
	return e.startIndexingMode(mgr, true)
}

func (e *AISearchEngine) startIndexingMode(mgr *LibraryManager, forceReset bool) error {
	if mgr == nil {
		return ErrCoreNotInitialized
	}
	model := e.currentModel()
	if model == nil {
		return errors.New("AI model is not loaded")
	}
	spec := e.ActiveModelSpec()
	dim := model.Dim()
	if dim <= 0 {
		dim = spec.Dim
	}

	if !forceReset {
		if vdb := mgr.openExistingVectorDB(); vdb != nil {
			boundID, _ := readVectorDBBinding(vdb)
			if boundID != "" && boundID != spec.ID {
				return fmt.Errorf("%w: indexed with %s, active model is %s", ErrAIModelIndexMismatch, boundID, spec.ID)
			}
		}
	}

	e.mu.Lock()
	if e.indexing {
		e.mu.Unlock()
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	e.indexing = true
	e.indexProcessed = 0
	e.indexTotal = 0
	e.indexCancel = cancel
	e.lastError = ""
	e.mu.Unlock()
	e.emitStatus(mgr)

	go func() {
		defer cancel()
		err := e.runLibraryIndexing(ctx, mgr, model, spec.ID, dim, forceReset)
		e.mu.Lock()
		e.indexing = false
		e.indexCancel = nil
		if err != nil && !errors.Is(err, context.Canceled) {
			e.lastError = err.Error()
		}
		e.mu.Unlock()
		e.emitStatus(mgr)
	}()
	return nil
}

func (e *AISearchEngine) CancelIndexing(mgr *LibraryManager) {
	e.mu.Lock()
	cancel := e.indexCancel
	e.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	e.emitStatus(mgr)
}

func (e *AISearchEngine) clearEnqueueQueue() {
	if e == nil {
		return
	}
	e.enqueueMu.Lock()
	clear(e.enqueueQueue)
	e.enqueueQueue = nil
	e.enqueueQueued = nil
	e.enqueueMu.Unlock()
}

func (e *AISearchEngine) EnqueueItems(mgr *LibraryManager, items []Item) {
	if e == nil || mgr == nil || len(items) == 0 {
		return
	}
	if e.currentModel() == nil {
		return
	}
	libPath := mgr.GetActiveLibraryPath()
	if libPath == "" {
		return
	}

	const maxEnqueuePending = 4096

	e.enqueueMu.Lock()
	if e.enqueueQueued == nil {
		e.enqueueQueued = make(map[string]struct{})
	}
	added := 0
	for _, it := range items {
		if it.InTrash || !isAIIndexableItem(it) || it.ID == "" {
			continue
		}
		if len(e.enqueueQueue) >= maxEnqueuePending {
			break
		}
		key := libPath + "\x00" + it.ID
		if _, exists := e.enqueueQueued[key]; exists {
			continue
		}
		e.enqueueQueued[key] = struct{}{}
		e.enqueueQueue = append(e.enqueueQueue, aiEnqueueTask{
			mgr:     mgr,
			libPath: libPath,
			item:    it,
		})
		added++
	}
	shouldStart := added > 0 && !e.enqueueRunning
	if shouldStart {
		e.enqueueRunning = true
	}
	e.enqueueMu.Unlock()

	if shouldStart {
		go e.drainEnqueueQueue()
	}
}

func (e *AISearchEngine) drainEnqueueQueue() {
	for {
		model := e.currentModel()
		if model == nil {
			e.enqueueMu.Lock()
			clear(e.enqueueQueue)
			e.enqueueQueue = nil
			e.enqueueQueued = nil
			e.enqueueRunning = false
			e.enqueueMu.Unlock()
			return
		}

		e.enqueueMu.Lock()
		if len(e.enqueueQueue) == 0 {
			e.enqueueRunning = false
			e.enqueueMu.Unlock()
			return
		}
		targetMgr := e.enqueueQueue[0].mgr
		targetPath := e.enqueueQueue[0].libPath
		batch := make([]Item, 0, min(32, len(e.enqueueQueue)))
		rest := e.enqueueQueue[:0]
		for _, task := range e.enqueueQueue {
			if len(batch) < 32 && task.mgr == targetMgr && task.libPath == targetPath {
				batch = append(batch, task.item)
				delete(e.enqueueQueued, task.libPath+"\x00"+task.item.ID)
			} else {
				rest = append(rest, task)
			}
		}
		for i := len(rest); i < len(e.enqueueQueue); i++ {
			e.enqueueQueue[i] = aiEnqueueTask{}
		}
		e.enqueueQueue = rest
		if len(e.enqueueQueue) == 0 {
			e.enqueueQueue = nil
		}
		e.enqueueMu.Unlock()

		e.indexEnqueuedBatch(targetMgr, targetPath, model, batch)
	}
}

func (e *AISearchEngine) indexEnqueuedBatch(mgr *LibraryManager, libPath string, model aisearch.Embedder, candidates []Item) {
	if mgr == nil || model == nil || len(candidates) == 0 {
		return
	}
	mgr.mu.RLock()
	active := mgr.activeLib
	mgr.mu.RUnlock()
	if active == nil || active.Path != libPath {
		return
	}
	spec := e.ActiveModelSpec()
	dim := model.Dim()
	if dim <= 0 {
		dim = spec.Dim
	}
	if existingDB := mgr.openExistingVectorDB(); existingDB != nil {
		boundID, _ := readVectorDBBinding(existingDB)
		if boundID != "" && boundID != spec.ID {
			return
		}
	}
	vdb, err := mgr.ensureVectorDBForModel(spec.ID, dim)
	if err != nil || vdb == nil {
		return
	}
	workers := min(e.effectiveConcurrency(), len(candidates))
	if workers < 1 {
		workers = 1
	}
	jobs := make(chan Item, len(candidates))
	for _, it := range candidates {
		jobs <- it
	}
	close(jobs)
	results := make(chan pendingEmbedding, min(len(candidates), workers*2))
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for it := range jobs {
				if e.currentModel() != model {
					return
				}
				imgPath := resolveItemAIImagePath(active.Path, it)
				if imgPath == "" {
					continue
				}
				vec, encErr := model.EncodeImageFile(imgPath)
				if encErr != nil {
					continue
				}
				results <- pendingEmbedding{itemID: it.ID, contentHex: it.Hex, vec: vec}
			}
		}()
	}
	go func() {
		wg.Wait()
		close(results)
	}()
	batch := make([]pendingEmbedding, 0, 16)
	for rec := range results {
		batch = append(batch, rec)
		if len(batch) >= 16 {
			_ = upsertItemEmbeddingsBatch(vdb, spec.ID, batch)
			batch = batch[:0]
		}
	}
	if len(batch) > 0 {
		_ = upsertItemEmbeddingsBatch(vdb, spec.ID, batch)
	}
	e.emitStatus(mgr)
}

func (e *AISearchEngine) runLibraryIndexing(
	ctx context.Context,
	mgr *LibraryManager,
	model aisearch.Embedder,
	modelID string,
	dim int,
	forceReset bool,
) error {
	mgr.mu.RLock()
	active := mgr.activeLib
	mgr.mu.RUnlock()
	if active == nil {
		return errors.New("no active library")
	}

	var vdb *sql.DB
	var err error
	if forceReset {
		vdb, err = mgr.resetVectorDBForModel(modelID, dim)
	} else {
		vdb, err = mgr.ensureVectorDBForModel(modelID, dim)
	}
	if err != nil {
		return err
	}

	existing := make(map[string]string)
	if !forceReset {
		rows, qErr := vdb.Query("SELECT item_id, content_hex FROM item_embeddings_meta WHERE model_id = ?", modelID)
		if qErr == nil {
			for rows.Next() {
				var id, hexVal string
				if rows.Scan(&id, &hexVal) == nil {
					existing[id] = hexVal
				}
			}
			rows.Close()
		}
	}

	allItems, err := mgr.GetItems("", "desc")
	if err != nil {
		return err
	}
	pending := make([]Item, 0, len(allItems))
	for _, it := range allItems {
		if it.InTrash || !isAIIndexableItem(it) {
			continue
		}
		if prevHex, ok := existing[it.ID]; ok && (prevHex == it.Hex || it.Hex == "") {
			continue
		}
		pending = append(pending, it)
	}

	e.mu.Lock()
	e.indexTotal = len(pending)
	e.indexProcessed = 0
	e.mu.Unlock()
	e.emitStatus(mgr)

	if len(pending) == 0 {
		return nil
	}

	workers := min(e.effectiveConcurrency(), len(pending))
	if workers < 1 {
		workers = 1
	}
	jobs := make(chan Item, min(len(pending), workers*4))
	results := make(chan pendingEmbedding, workers*4)

	var processed atomic.Int64
	var emitMu sync.Mutex
	lastEmit := time.Now()
	reportProgress := func(force bool) {
		done := int(processed.Load())
		e.mu.Lock()
		e.indexProcessed = done
		e.mu.Unlock()
		emitMu.Lock()
		shouldEmit := force || time.Since(lastEmit) >= 200*time.Millisecond
		if shouldEmit {
			lastEmit = time.Now()
		}
		emitMu.Unlock()
		if shouldEmit {
			e.emitStatus(mgr)
		}
	}

	var workerWG sync.WaitGroup
	for w := 0; w < workers; w++ {
		workerWG.Add(1)
		go func() {
			defer workerWG.Done()
			for it := range jobs {
				if ctx.Err() != nil {
					return
				}
				imgPath := resolveItemAIImagePath(active.Path, it)
				if imgPath != "" {
					if vec, encErr := model.EncodeImageFile(imgPath); encErr == nil {
						select {
						case results <- pendingEmbedding{itemID: it.ID, contentHex: it.Hex, vec: vec}:
						case <-ctx.Done():
							return
						}
					}
				}
				processed.Add(1)
				reportProgress(false)
			}
		}()
	}

	go func() {
		defer close(jobs)
		for _, it := range pending {
			select {
			case <-ctx.Done():
				return
			case jobs <- it:
			}
		}
	}()

	go func() {
		workerWG.Wait()
		close(results)
	}()

	const batchSize = 16
	batch := make([]pendingEmbedding, 0, batchSize)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		_ = upsertItemEmbeddingsBatch(vdb, modelID, batch)
		batch = batch[:0]
	}

	flushTicker := time.NewTicker(300 * time.Millisecond)
	defer flushTicker.Stop()

	for {
		select {
		case rec, ok := <-results:
			if !ok {
				flush()
				reportProgress(true)
				return ctx.Err()
			}
			batch = append(batch, rec)
			if len(batch) >= batchSize {
				flush()
			}
		case <-flushTicker.C:
			flush()
		}
	}
}

func (m *LibraryManager) ensureVectorDB() (*sql.DB, error) {
	spec := aisearch.DefaultModelSpec()
	if m != nil && m.aiSearch != nil {
		spec = m.aiSearch.ActiveModelSpec()
	}
	return m.ensureVectorDBForModel(spec.ID, spec.Dim)
}

func (m *LibraryManager) ensureVectorDBForModel(modelID string, dim int) (*sql.DB, error) {
	if m == nil {
		return nil, ErrCoreNotInitialized
	}
	if dim <= 0 {
		dim = aisearch.EmbeddingDim
	}
	m.mu.RLock()
	vdb := m.vecDB
	active := m.activeLib
	m.mu.RUnlock()
	if vdb != nil {
		boundID, boundDim := readVectorDBBinding(vdb)
		if boundID == "" && modelID != "" {
			if boundDim != 0 && boundDim != dim {
				return m.resetVectorDBForModel(modelID, dim)
			}
			_ = writeVectorDBBinding(vdb, modelID, dim)
		}
		return vdb, nil
	}
	if active == nil {
		return nil, errors.New("no active library")
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.vecDB != nil {
		return m.vecDB, nil
	}
	if m.activeLib == nil {
		return nil, errors.New("no active library")
	}
	vecPath := filepath.Join(m.activeLib.Path, libraryVectorsDBName)
	opened, err := openLibraryDB(vecPath)
	if err != nil {
		return nil, err
	}
	if err := initAISearchSchemaForModel(opened, modelID, dim); err != nil {
		_ = opened.Close()
		return nil, err
	}
	m.vecDB = opened
	return opened, nil
}

func (m *LibraryManager) resetVectorDBForModel(modelID string, dim int) (*sql.DB, error) {
	if m == nil {
		return nil, ErrCoreNotInitialized
	}
	if dim <= 0 {
		dim = aisearch.EmbeddingDim
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.activeLib == nil {
		return nil, errors.New("no active library")
	}
	if m.vecDB == nil {
		vecPath := filepath.Join(m.activeLib.Path, libraryVectorsDBName)
		opened, err := openLibraryDB(vecPath)
		if err != nil {
			return nil, err
		}
		m.vecDB = opened
	}
	if err := recreateVectorTablesForModel(m.vecDB, modelID, dim); err != nil {
		return nil, err
	}
	return m.vecDB, nil
}

func (m *LibraryManager) openExistingVectorDB() *sql.DB {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	vdb := m.vecDB
	active := m.activeLib
	m.mu.RUnlock()
	if vdb != nil {
		return vdb
	}
	if active == nil {
		return nil
	}
	vecPath := filepath.Join(active.Path, libraryVectorsDBName)
	if _, err := os.Stat(vecPath); err != nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.vecDB != nil {
		return m.vecDB
	}
	if m.activeLib == nil {
		return nil
	}
	opened, err := openLibraryDB(vecPath)
	if err != nil {
		return nil
	}
	_, _ = opened.Exec(`CREATE TABLE IF NOT EXISTS vector_meta (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`)
	m.vecDB = opened
	return opened
}

func (m *LibraryManager) deleteItemEmbeddingsIfPresent(ids ...string) {
	if len(ids) == 0 {
		return
	}
	if vdb := m.openExistingVectorDB(); vdb != nil {
		deleteItemEmbeddings(vdb, ids...)
	}
}

func initAISearchSchemaForModel(db *sql.DB, modelID string, dim int) error {
	if db == nil {
		return nil
	}
	if dim <= 0 {
		dim = aisearch.EmbeddingDim
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS vector_meta (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`); err != nil {
		return err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS item_embeddings_meta (
		rowid INTEGER PRIMARY KEY AUTOINCREMENT,
		item_id TEXT NOT NULL UNIQUE,
		model_id TEXT NOT NULL,
		content_hex TEXT DEFAULT '',
		indexed_at INTEGER NOT NULL
	)`); err != nil {
		return err
	}
	_, _ = db.Exec(`CREATE INDEX IF NOT EXISTS idx_item_embeddings_meta_model ON item_embeddings_meta(model_id)`)

	existingID, existingDim := readVectorDBBinding(db)
	tableDim := dim
	if existingDim > 0 {
		tableDim = existingDim
	}
	if _, err := db.Exec(fmt.Sprintf(`CREATE VIRTUAL TABLE IF NOT EXISTS item_embeddings_vec USING vec0(
		embedding float[%d] distance_metric=cosine
	)`, tableDim)); err != nil {
		return err
	}
	if existingID == "" && modelID != "" {
		var rowCount int
		_ = db.QueryRow("SELECT COUNT(*) FROM item_embeddings_meta").Scan(&rowCount)
		if rowCount == 0 {
			_ = writeVectorDBBinding(db, modelID, tableDim)
		}
	}
	return nil
}

func recreateVectorTablesForModel(db *sql.DB, modelID string, dim int) error {
	if db == nil {
		return nil
	}
	if dim <= 0 {
		dim = aisearch.EmbeddingDim
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS vector_meta (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`); err != nil {
		return err
	}
	if _, err := db.Exec(`DROP TABLE IF EXISTS item_embeddings_vec`); err != nil {
		return err
	}
	if _, err := db.Exec(`DROP TABLE IF EXISTS item_embeddings_meta`); err != nil {
		return err
	}
	if _, err := db.Exec(`CREATE TABLE item_embeddings_meta (
		rowid INTEGER PRIMARY KEY AUTOINCREMENT,
		item_id TEXT NOT NULL UNIQUE,
		model_id TEXT NOT NULL,
		content_hex TEXT DEFAULT '',
		indexed_at INTEGER NOT NULL
	)`); err != nil {
		return err
	}
	_, _ = db.Exec(`CREATE INDEX idx_item_embeddings_meta_model ON item_embeddings_meta(model_id)`)
	if _, err := db.Exec(fmt.Sprintf(`CREATE VIRTUAL TABLE item_embeddings_vec USING vec0(
		embedding float[%d] distance_metric=cosine
	)`, dim)); err != nil {
		return err
	}
	return writeVectorDBBinding(db, modelID, dim)
}

func readVectorDBBinding(db *sql.DB) (string, int) {
	if db == nil {
		return "", 0
	}
	var modelID string
	var dimStr string
	_ = db.QueryRow("SELECT value FROM vector_meta WHERE key = 'model_id'").Scan(&modelID)
	_ = db.QueryRow("SELECT value FROM vector_meta WHERE key = 'embedding_dim'").Scan(&dimStr)
	dim, _ := strconv.Atoi(strings.TrimSpace(dimStr))

	if modelID == "" {
		var legacyModel string
		if db.QueryRow("SELECT model_id FROM item_embeddings_meta LIMIT 1").Scan(&legacyModel) == nil && legacyModel != "" {
			modelID = legacyModel
			if dim <= 0 {
				if spec, ok := aisearch.LookupModel(legacyModel); ok {
					dim = spec.Dim
				} else {
					dim = aisearch.EmbeddingDim
				}
			}
			_ = writeVectorDBBinding(db, modelID, dim)
		}
	}
	return modelID, dim
}

func writeVectorDBBinding(db *sql.DB, modelID string, dim int) error {
	if db == nil {
		return nil
	}
	if _, err := db.Exec("INSERT OR REPLACE INTO vector_meta(key, value) VALUES ('model_id', ?)", modelID); err != nil {
		return err
	}
	if dim > 0 {
		if _, err := db.Exec("INSERT OR REPLACE INTO vector_meta(key, value) VALUES ('embedding_dim', ?)", strconv.Itoa(dim)); err != nil {
			return err
		}
	}
	return nil
}

func clearVectorDBBinding(db *sql.DB) error {
	if db == nil {
		return nil
	}
	_, err := db.Exec("DELETE FROM vector_meta WHERE key = 'model_id'")
	return err
}

func encodeFloat32Vector(vec []float32) []byte {
	buf := make([]byte, len(vec)*4)
	for i, v := range vec {
		binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(v))
	}
	return buf
}

func decodeFloat32Vector(raw []byte) []float32 {
	if len(raw) == 0 || len(raw)%4 != 0 {
		return nil
	}
	out := make([]float32, len(raw)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
	}
	return out
}

type pendingEmbedding struct {
	itemID     string
	contentHex string
	vec        []float32
}

func upsertItemEmbedding(db *sql.DB, itemID, modelID, contentHex string, vec []float32) error {
	if db == nil || itemID == "" || len(vec) == 0 {
		return nil
	}
	return upsertItemEmbeddingsBatch(db, modelID, []pendingEmbedding{
		{itemID: itemID, contentHex: contentHex, vec: vec},
	})
}

func upsertItemEmbeddingsBatch(db *sql.DB, modelID string, batch []pendingEmbedding) error {
	if db == nil || len(batch) == 0 {
		return nil
	}
	now := time.Now().Unix()

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	var lastDim int
	for _, rec := range batch {
		if rec.itemID == "" || len(rec.vec) == 0 {
			continue
		}
		blob := encodeFloat32Vector(rec.vec)
		lastDim = len(rec.vec)

		var rowID int64
		scanErr := tx.QueryRow("SELECT rowid FROM item_embeddings_meta WHERE item_id = ?", rec.itemID).Scan(&rowID)
		switch {
		case scanErr == nil:
			if _, err = tx.Exec("DELETE FROM item_embeddings_vec WHERE rowid = ?", rowID); err != nil {
				return err
			}
			if _, err = tx.Exec(
				"UPDATE item_embeddings_meta SET model_id = ?, content_hex = ?, indexed_at = ? WHERE rowid = ?",
				modelID, rec.contentHex, now, rowID,
			); err != nil {
				return err
			}
			if _, err = tx.Exec("INSERT INTO item_embeddings_vec(rowid, embedding) VALUES (?, ?)", rowID, blob); err != nil {
				return err
			}
		case errors.Is(scanErr, sql.ErrNoRows):
			res, execErr := tx.Exec(
				"INSERT INTO item_embeddings_meta(item_id, model_id, content_hex, indexed_at) VALUES (?, ?, ?, ?)",
				rec.itemID, modelID, rec.contentHex, now,
			)
			if execErr != nil {
				err = execErr
				return err
			}
			rowID, err = res.LastInsertId()
			if err != nil {
				return err
			}
			if _, err = tx.Exec("INSERT INTO item_embeddings_vec(rowid, embedding) VALUES (?, ?)", rowID, blob); err != nil {
				return err
			}
		default:
			err = scanErr
			return err
		}
	}

	if lastDim > 0 {
		if _, err = tx.Exec("INSERT OR REPLACE INTO vector_meta(key, value) VALUES ('model_id', ?)", modelID); err != nil {
			return err
		}
		if _, err = tx.Exec("INSERT OR REPLACE INTO vector_meta(key, value) VALUES ('embedding_dim', ?)", strconv.Itoa(lastDim)); err != nil {
			return err
		}
	}

	err = tx.Commit()
	return err
}

func loadItemEmbedding(db *sql.DB, itemID, modelID string) ([]float32, bool) {
	if db == nil || itemID == "" {
		return nil, false
	}
	var raw []byte
	err := db.QueryRow(
		`SELECT v.embedding
		 FROM item_embeddings_meta m
		 JOIN item_embeddings_vec v ON v.rowid = m.rowid
		 WHERE m.item_id = ? AND m.model_id = ?`,
		itemID, modelID,
	).Scan(&raw)
	if err != nil {
		return nil, false
	}
	vec := decodeFloat32Vector(raw)
	return vec, len(vec) > 0
}

func deleteItemEmbeddings(db *sql.DB, ids ...string) {
	if db == nil || len(ids) == 0 {
		return
	}
	tx, err := db.Begin()
	if err != nil {
		return
	}
	for _, id := range ids {
		var rowID int64
		if tx.QueryRow("SELECT rowid FROM item_embeddings_meta WHERE item_id = ?", id).Scan(&rowID) == nil {
			_, _ = tx.Exec("DELETE FROM item_embeddings_vec WHERE rowid = ?", rowID)
			_, _ = tx.Exec("DELETE FROM item_embeddings_meta WHERE rowid = ?", rowID)
		}
	}
	_ = tx.Commit()
}

func clearAllItemEmbeddings(db *sql.DB) error {
	if db == nil {
		return nil
	}
	if _, err := db.Exec("DELETE FROM item_embeddings_vec"); err != nil {
		return err
	}
	if _, err := db.Exec("DELETE FROM item_embeddings_meta"); err != nil {
		return err
	}
	return clearVectorDBBinding(db)
}

type vecSearchHit struct {
	ItemID   string
	Distance float32
}

func searchVectorsKNN(db *sql.DB, queryVec []float32, modelID string, k int) ([]vecSearchHit, error) {
	if db == nil || len(queryVec) == 0 {
		return nil, nil
	}
	if k <= 0 {
		k = 100
	}
	blob := encodeFloat32Vector(queryVec)
	rows, err := db.Query(
		`SELECT m.item_id, v.distance
		 FROM (
			SELECT rowid, distance
			FROM item_embeddings_vec
			WHERE embedding MATCH ?
			  AND k = ?
		 ) v
		 JOIN item_embeddings_meta m ON m.rowid = v.rowid
		 WHERE m.model_id = ?
		 ORDER BY v.distance ASC`,
		blob, k, modelID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	hits := make([]vecSearchHit, 0, min(k, 128))
	for rows.Next() {
		var h vecSearchHit
		if err := rows.Scan(&h.ItemID, &h.Distance); err != nil {
			continue
		}
		hits = append(hits, h)
	}
	return hits, rows.Err()
}

func isAIIndexableItem(it Item) bool {
	if it.HasThumbnail {
		return true
	}
	return isDirectAIEncodableExt(it.Extension)
}

func isDirectAIEncodableExt(ext string) bool {
	switch strings.ToLower(strings.TrimPrefix(strings.TrimSpace(ext), ".")) {
	case "jpg", "jpeg", "png", "webp", "gif", "bmp":
		return true
	default:
		return false
	}
}

func resolveItemAIImagePath(libPath string, it Item) string {
	itemDir := it.ItemPath
	if itemDir == "" && libPath != "" && it.ID != "" {
		itemDir = filepath.Join(libPath, "items", it.ID)
	}
	if itemDir != "" {
		thumbPath := ResolveThumbnailPath(itemDir)
		if info, err := os.Stat(thumbPath); err == nil && !info.IsDir() && info.Size() > 0 {
			return thumbPath
		}
		if it.Filename != "" && isDirectAIEncodableExt(it.Extension) {
			orig := filepath.Join(itemDir, it.Filename)
			if info, err := os.Stat(orig); err == nil && !info.IsDir() && info.Size() > 0 {
				return orig
			}
		}
	}
	if it.FilePath != "" && isDirectAIEncodableExt(it.Extension) {
		if info, err := os.Stat(it.FilePath); err == nil && !info.IsDir() && info.Size() > 0 {
			return it.FilePath
		}
	}
	return ""
}

func (m *LibraryManager) aiIndexCounts() (indexed int, totalImages int) {
	modelID := aisearch.DefaultModelID
	if m != nil && m.aiSearch != nil {
		modelID = m.aiSearch.ActiveModelSpec().ID
	}
	idx, tot, _, _ := m.aiIndexState(modelID)
	return idx, tot
}

func (m *LibraryManager) aiIndexState(activeModelID string) (indexed int, totalImages int, boundModelID string, boundDim int) {
	if m == nil {
		return 0, 0, "", 0
	}
	m.mu.RLock()
	db := m.db
	m.mu.RUnlock()
	if db == nil {
		return 0, 0, "", 0
	}
	rows, err := db.Query(
		`SELECT id
		 FROM items
		 WHERE COALESCE(in_trash, 0) = 0
		   AND (
			   COALESCE(has_thumbnail, 0) = 1
			   OR LOWER(REPLACE(extension, '.', '')) IN ('jpg', 'jpeg', 'png', 'webp', 'gif', 'bmp')
		   )`,
	)
	if err != nil {
		return 0, 0, "", 0
	}
	activeIDs := make(map[string]struct{}, 256)
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			activeIDs[id] = struct{}{}
		}
	}
	rows.Close()
	totalImages = len(activeIDs)

	vdb := m.openExistingVectorDB()
	if vdb == nil {
		return 0, totalImages, "", 0
	}
	boundModelID, boundDim = readVectorDBBinding(vdb)
	if totalImages == 0 {
		return 0, 0, boundModelID, boundDim
	}

	targetModel := boundModelID
	if targetModel == "" {
		targetModel = activeModelID
	}
	vRows, err := vdb.Query("SELECT item_id FROM item_embeddings_meta WHERE model_id = ?", targetModel)
	if err != nil {
		return 0, totalImages, boundModelID, boundDim
	}
	defer vRows.Close()
	for vRows.Next() {
		var id string
		if vRows.Scan(&id) == nil {
			if _, ok := activeIDs[id]; ok {
				indexed++
			}
		}
	}
	if indexed == 0 && boundModelID != "" {
		var anyRow int
		if vdb.QueryRow("SELECT COUNT(*) FROM item_embeddings_meta").Scan(&anyRow) == nil && anyRow == 0 {
			boundModelID = ""
		}
	}
	return indexed, totalImages, boundModelID, boundDim
}

func (m *LibraryManager) AISearchWorkspace(req AISearchRequest) (*AISearchResult, error) {
	if m == nil {
		return nil, ErrCoreNotInitialized
	}
	m.mu.RLock()
	db := m.db
	active := m.activeLib
	engine := m.aiSearch
	m.mu.RUnlock()
	if db == nil || active == nil {
		return &AISearchResult{Items: []Item{}, Scores: map[string]float32{}}, nil
	}
	if engine == nil {
		return nil, errors.New("AI search engine is not initialized")
	}

	spec := engine.ActiveModelSpec()
	text := strings.TrimSpace(req.Text)
	refID := strings.TrimSpace(req.ReferenceItemID)
	refPath := strings.TrimSpace(req.ReferenceImagePath)
	if text == "" && refID == "" && refPath == "" {
		return nil, errors.New("search query or reference image is required")
	}

	if vdb := m.openExistingVectorDB(); vdb != nil {
		boundID, _ := readVectorDBBinding(vdb)
		if boundID != "" && boundID != spec.ID {
			return nil, fmt.Errorf("%w: indexed with %s, active model is %s", ErrAIModelIndexMismatch, boundID, spec.ID)
		}
	}

	var queryVec []float32
	var err error
	model := engine.currentModel()

	if refID != "" && text == "" && refPath == "" {
		if vdb := m.openExistingVectorDB(); vdb != nil {
			if cached, ok := loadItemEmbedding(vdb, refID, spec.ID); ok {
				queryVec = cached
			}
		}
		if len(queryVec) == 0 {
			if model == nil {
				return nil, errors.New("AI model is not loaded")
			}
			it, getErr := m.GetItem(refID)
			if getErr != nil || it == nil {
				return nil, errors.New("reference item not found")
			}
			imgPath := resolveItemAIImagePath(active.Path, *it)
			if imgPath == "" {
				return nil, errors.New("reference item has no decodable image")
			}
			queryVec, err = model.EncodeImageFile(imgPath)
			if err != nil {
				return nil, err
			}
			dim := model.Dim()
			if dim <= 0 {
				dim = spec.Dim
			}
			if vdb, vErr := m.ensureVectorDBForModel(spec.ID, dim); vErr == nil {
				_ = upsertItemEmbedding(vdb, it.ID, spec.ID, it.Hex, queryVec)
			}
		}
	} else {
		if model == nil {
			return nil, errors.New("AI model is not loaded")
		}
		if refPath == "" && refID != "" {
			it, getErr := m.GetItem(refID)
			if getErr != nil || it == nil {
				return nil, errors.New("reference item not found")
			}
			refPath = resolveItemAIImagePath(active.Path, *it)
			if refPath == "" {
				return nil, errors.New("reference item has no decodable image")
			}
		}
		queryVec, err = model.EncodeComposedFile(refPath, text)
		if err != nil {
			return nil, err
		}
	}

	indexedCount, totalImages, boundID, _ := m.aiIndexState(spec.ID)
	if boundID != "" && boundID != spec.ID {
		return nil, fmt.Errorf("%w: indexed with %s, active model is %s", ErrAIModelIndexMismatch, boundID, spec.ID)
	}
	if indexedCount == 0 {
		return &AISearchResult{
			Items:        []Item{},
			Scores:       map[string]float32{},
			IndexedCount: 0,
			TotalImages:  totalImages,
		}, nil
	}

	vdb := m.openExistingVectorDB()
	if vdb == nil {
		return &AISearchResult{
			Items:        []Item{},
			Scores:       map[string]float32{},
			IndexedCount: 0,
			TotalImages:  totalImages,
		}, nil
	}

	limit := req.Limit
	if limit <= 0 {
		limit = 200
	}
	knnK := limit
	hasFilter := strings.TrimSpace(req.FilterQuery) != "" || len(req.FolderScope) > 0 || req.OnlyUnrated
	if hasFilter {
		knnK = min(indexedCount, max(limit*4, 500))
	} else {
		knnK = min(indexedCount, limit)
	}

	hits, err := searchVectorsKNN(vdb, queryVec, spec.ID, knnK)
	if err != nil {
		return nil, err
	}

	var allowed map[string]Item
	if hasFilter {
		specQuery, parseErr := ParseQuery(req.FilterQuery)
		if parseErr != nil {
			return nil, parseErr
		}
		page, qErr := m.QueryPage(specQuery, "desc", 0, 100000, req.FolderScope, req.OnlyUnrated)
		if qErr != nil {
			return nil, qErr
		}
		allowed = make(map[string]Item, len(page.Items))
		for _, it := range page.Items {
			allowed[it.ID] = it
		}
	}

	items := make([]Item, 0, min(len(hits), limit))
	scores := make(map[string]float32, min(len(hits), limit))
	var totalSize int64

	mode := "text"
	hasRef := refID != "" || refPath != ""
	if hasRef && text != "" {
		mode = "composed"
	} else if hasRef {
		mode = "image"
	}

	type scoredCandidate struct {
		item Item
		sim  float32
	}
	candidates := make([]scoredCandidate, 0, len(hits))
	var topScore float32 = -1
	var topForRel float32 = -1

	for _, hit := range hits {
		var it Item
		if hasFilter {
			found, ok := allowed[hit.ItemID]
			if !ok {
				continue
			}
			it = found
		} else {
			fetched, getErr := m.GetItem(hit.ItemID)
			if getErr != nil || fetched == nil || fetched.InTrash {
				continue
			}
			it = *fetched
		}
		sim := float32(1.0) - hit.Distance
		if sim > topScore {
			topScore = sim
		}
		if !(mode == "image" && refID != "" && it.ID == refID) {
			if sim > topForRel {
				topForRel = sim
			}
		}
		candidates = append(candidates, scoredCandidate{item: it, sim: sim})
	}

	if topForRel < 0 {
		topForRel = topScore
	}
	threshold := computeAISearchThresholdForProfile(spec.Thresholds, mode, req.Strictness, topForRel, req.MinScore)

	for _, cand := range candidates {
		if len(items) >= limit {
			break
		}
		if cand.sim < threshold {
			continue
		}
		sim := cand.sim
		if sim < 0 {
			sim = 0
		}
		items = append(items, cand.item)
		scores[cand.item.ID] = sim
		totalSize += cand.item.Size
	}

	if topScore < 0 {
		topScore = 0
	}
	RecordLog(
		"info",
		"aisearch",
		fmt.Sprintf("Search completed: model=%s mode=%s matched=%d/%d", spec.ID, mode, len(items), len(candidates)),
		fmt.Sprintf("strictness=%s topScore=%.4f threshold=%.4f", normalizeAIStrictness(req.Strictness), topScore, threshold),
		0,
	)

	return &AISearchResult{
		Items:            items,
		Scores:           scores,
		Total:            len(items),
		TotalSize:        totalSize,
		IndexedCount:     indexedCount,
		TotalImages:      totalImages,
		AppliedThreshold: threshold,
		TopScore:         topScore,
	}, nil
}

func normalizeAIStrictness(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case AISearchStrictnessRelaxed:
		return AISearchStrictnessRelaxed
	case AISearchStrictnessStrict:
		return AISearchStrictnessStrict
	default:
		return AISearchStrictnessBalanced
	}
}

func computeAISearchThresholdForProfile(profile aisearch.ThresholdProfile, mode, strictness string, topScore, explicitMin float32) float32 {
	if explicitMin > 0 {
		return explicitMin
	}
	level := normalizeAIStrictness(strictness)
	var mod aisearch.ModalityThresholds
	switch mode {
	case "image":
		mod = profile.Image
	case "composed":
		mod = profile.Composed
	default:
		mod = profile.Text
	}
	var pair aisearch.ThresholdPair
	switch level {
	case AISearchStrictnessRelaxed:
		pair = mod.Relaxed
	case AISearchStrictnessStrict:
		pair = mod.Strict
	default:
		pair = mod.Balanced
	}
	threshold := pair.AbsFloor
	if topScore > 0 {
		relFloor := topScore * pair.RelRatio
		if relFloor > threshold {
			threshold = relFloor
		}
	}
	return threshold
}

func (s *Service) GetAISearchStatus() AISearchStatus {
	root := s.root()
	if root == nil || root.aiSearch == nil {
		spec := aisearch.DefaultModelSpec()
		return AISearchStatus{
			ModelID:       spec.ID,
			ModelName:     spec.Name,
			ModelDim:      spec.Dim,
			ExpectedBytes: aisearch.ExpectedModelBytes(spec),
		}
	}
	return root.aiSearch.Status(s.mgr)
}

func (s *Service) SetAIModel(modelID string) error {
	root := s.root()
	if root == nil || root.aiSearch == nil {
		return ErrCoreNotInitialized
	}
	return root.aiSearch.SetActiveModel(root, modelID)
}

func (s *Service) DownloadAIModel(mirrorURL string) error {
	root := s.root()
	if root == nil || root.aiSearch == nil {
		return ErrCoreNotInitialized
	}
	return root.aiSearch.StartDownload(s.mgr, mirrorURL)
}

func (s *Service) CancelAIModelDownload() {
	root := s.root()
	if root == nil || root.aiSearch == nil {
		return
	}
	root.aiSearch.CancelDownload(s.mgr)
}

func (s *Service) LoadAIModel() error {
	root := s.root()
	if root == nil || root.aiSearch == nil {
		return ErrCoreNotInitialized
	}
	return root.aiSearch.LoadModel(s.mgr)
}

func (s *Service) UnloadAIModel() error {
	root := s.root()
	if root == nil || root.aiSearch == nil {
		return ErrCoreNotInitialized
	}
	return root.aiSearch.UnloadModel(s.mgr)
}

func (s *Service) DeleteAIModel() error {
	root := s.root()
	if root == nil || root.aiSearch == nil {
		return ErrCoreNotInitialized
	}
	return root.aiSearch.DeleteModel(s.mgr)
}

func (s *Service) SetAIModelDir(dir string) error {
	root := s.root()
	if root == nil || root.aiSearch == nil {
		return ErrCoreNotInitialized
	}
	return root.aiSearch.SetModelDir(root, dir)
}

func (s *Service) SetAIIndexConcurrency(n int) error {
	root := s.root()
	if root == nil || root.aiSearch == nil {
		return ErrCoreNotInitialized
	}
	return root.aiSearch.SetIndexConcurrency(root, n)
}

func (s *Service) StartLibraryAIIndex() error {
	root := s.root()
	if root == nil || root.aiSearch == nil || s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return root.aiSearch.StartIndexing(s.mgr)
}

func (s *Service) RebuildLibraryAIIndex() error {
	root := s.root()
	if root == nil || root.aiSearch == nil || s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return root.aiSearch.RebuildIndexing(s.mgr)
}

func (s *Service) CancelLibraryAIIndex() {
	root := s.root()
	if root == nil || root.aiSearch == nil {
		return
	}
	root.aiSearch.CancelIndexing(s.mgr)
}

func (s *Service) ClearLibraryAIIndex() error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	vdb := s.mgr.openExistingVectorDB()
	if vdb != nil {
		if err := clearAllItemEmbeddings(vdb); err != nil {
			return err
		}
	}
	if root := s.root(); root != nil && root.aiSearch != nil {
		root.aiSearch.emitStatus(s.mgr)
	}
	return nil
}

func (s *Service) AISearchWorkspace(req AISearchRequest) (*AISearchResult, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.AISearchWorkspace(req)
}

func (s *Service) EmbedAIText(text string) ([]float32, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	root := s.root()
	if root == nil || root.aiSearch == nil {
		return nil, errors.New("ai search engine unavailable")
	}
	if err := root.aiSearch.LoadModel(s.mgr); err != nil {
		return nil, err
	}
	model := root.aiSearch.currentModel()
	if model == nil {
		return nil, errors.New("ai model not loaded")
	}
	return model.EncodeText(text)
}

func (s *Service) EmbedAIImage(imagePath string) ([]float32, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	root := s.root()
	if root == nil || root.aiSearch == nil {
		return nil, errors.New("ai search engine unavailable")
	}
	if err := root.aiSearch.LoadModel(s.mgr); err != nil {
		return nil, err
	}
	model := root.aiSearch.currentModel()
	if model == nil {
		return nil, errors.New("ai model not loaded")
	}
	return model.EncodeImageFile(imagePath)
}

func (s *Service) EmbedAIComposed(imagePath, text string) ([]float32, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	root := s.root()
	if root == nil || root.aiSearch == nil {
		return nil, errors.New("ai search engine unavailable")
	}
	if err := root.aiSearch.LoadModel(s.mgr); err != nil {
		return nil, err
	}
	model := root.aiSearch.currentModel()
	if model == nil {
		return nil, errors.New("ai model not loaded")
	}
	return model.EncodeComposedFile(imagePath, text)
}

func (s *Service) ResolveActiveProxyForURL(targetURL string) string {
	ns := s.GetNetworkSettings()
	if strings.TrimSpace(targetURL) == "" {
		targetURL = aisearch.DefaultMirrorBaseURL
	}
	resolved, err := ResolveActiveProxy(ns, targetURL)
	if err != nil {
		return "direct"
	}
	return resolved
}
