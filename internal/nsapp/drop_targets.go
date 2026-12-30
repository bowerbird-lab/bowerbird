package nsapp

import (
	"context"
	"encoding/base64"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"bowerbird/core"
	"bowerbird/internal/plugin"
	"bowerbird/pkg/ingest"
	appui "bowerbird/pkg/ui"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type DropTargetSpec struct {
	Destination        func() ingest.Destination
	IgnoreInternalSelf bool
	CanDrop            func() bool
	AfterCommit        func(core.CommitIngestResult)
}

func (w *Workspace) RegisterIngestMiddleware(mw ingest.Middleware) {
	if w == nil || mw == nil {
		return
	}
	w.mu.Lock()
	w.ingestMW = append(w.ingestMW, mw)
	w.mu.Unlock()
}

func (w *Workspace) ingestMiddlewares() []ingest.Middleware {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.ingestMW)
}

func (w *Workspace) IngestPipeline(extra ...ingest.Option) *ingest.Pipeline {
	var opts []ingest.Option
	if w != nil && w.host != nil && w.host.pluginHost != nil {
		ph := w.host.pluginHost
		opts = append(opts,
			ingest.WithURLResolver(ph.AsIngestResolver()),
			ingest.WithPluginHeaders(ph.IngestPluginHeaders),
		)
	}
	if mws := w.ingestMiddlewares(); len(mws) > 0 {
		opts = append(opts, ingest.WithMiddleware(mws...))
	}
	opts = append(opts, extra...)
	return ingest.NewPipeline(opts...)
}

func (w *Workspace) CurrentDropDestination() ingest.Destination {
	if w == nil {
		return ingest.RootDestination()
	}
	nav := NavAll
	if w.nav != nil {
		nav = w.nav.Get()
	}
	switch nav {
	case NavFolder:
		if w.folderID != nil {
			if fid := strings.TrimSpace(w.folderID.Get()); fid != "" {
				return ingest.FolderDestination(fid)
			}
		}
		return ingest.RootDestination()
	case NavTrash:
		return ingest.RejectDestination()
	default:
		return ingest.RootDestination()
	}
}

func (w *Workspace) DeclareDropTarget(cx *nsgocore.Scope, spec DropTargetSpec) appui.DropBinding {
	resolveDest := func() ingest.Destination {
		if spec.Destination != nil {
			return spec.Destination()
		}
		return ingest.RootDestination()
	}
	canDrop := func() bool {
		if spec.CanDrop != nil && !spec.CanDrop() {
			return false
		}
		if resolveDest().Kind == ingest.DestReject {
			return false
		}
		return true
	}
	onFileDrop := func(uris []string) {
		if w == nil {
			return
		}
		dest := resolveDest()
		if dest.Kind == ingest.DestReject {
			return
		}
		w.HandleDropWithOrigin(uris, nil, dest, "", spec.AfterCommit)
	}
	canItemDrop := func(p appui.ItemDragPayload) bool {
		if !canDrop() || len(p.ItemIDs) == 0 {
			return false
		}
		if spec.IgnoreInternalSelf && !w.isCrossLibraryPayload(p) {
			return false
		}
		dest := resolveDest()
		if dest.Kind == ingest.DestPages && dest.ParentItemID != "" && slices.Contains(p.ItemIDs, dest.ParentItemID) {
			return false
		}
		return true
	}
	onItemDrop := func(p appui.ItemDragPayload) {
		if w == nil || len(p.ItemIDs) == 0 {
			return
		}
		dest := resolveDest()
		if dest.Kind == ingest.DestReject {
			return
		}
		if w.isCrossLibraryPayload(p) {
			targetLib := w.library.Get()
			targetPath := ""
			targetName := ""
			if targetLib != nil {
				targetPath = targetLib.Path
				targetName = targetLib.Name
			}
			if targetPath == "" && w.svc != nil {
				targetPath = w.svc.ActiveLibraryPath()
			}
			folderID := ""
			if dest.Kind == ingest.DestFolder {
				folderID = dest.FolderID
			}
			w.RequestCrossLibraryTransfer(p, targetPath, targetName, folderID)
			return
		}
		if spec.IgnoreInternalSelf {
			return
		}
		if dest.Kind == ingest.DestPages && dest.ParentItemID != "" && slices.Contains(p.ItemIDs, dest.ParentItemID) {
			return
		}
		fromFolderID := ""
		if w.nav != nil && w.nav.Get() == NavFolder && w.folderID != nil {
			fromFolderID = w.folderID.Get()
		}
		w.HandleDropWithOrigin(nil, p.ItemIDs, dest, fromFolderID, spec.AfterCommit)
	}
	return appui.BindUnifiedDropTargetWithPayload(cx, canDrop, onFileDrop, canItemDrop, onItemDrop)
}

func (w *Workspace) HandleDrop(uris []string, internalIDs []string, dest ingest.Destination, after ...func(core.CommitIngestResult)) {
	fromFolderID := ""
	if len(internalIDs) > 0 && w != nil && w.nav != nil && w.nav.Get() == NavFolder && w.folderID != nil {
		fromFolderID = w.folderID.Get()
	}
	w.HandleDropWithOrigin(uris, internalIDs, dest, fromFolderID, after...)
}

func (w *Workspace) HandleDropWithOrigin(uris []string, internalIDs []string, dest ingest.Destination, fromFolderID string, after ...func(core.CommitIngestResult)) {
	if w == nil || w.svc == nil || dest.Kind == ingest.DestReject {
		return
	}
	if len(uris) == 0 && len(internalIDs) == 0 {
		return
	}
	if len(uris) > 0 {
		core.LogDragTrace("file-drop", fmt.Sprintf("dest=%v folder=%s parent=%s uris=%d internal=%d", dest.Kind, dest.FolderID, dest.ParentItemID, len(uris), len(internalIDs)))
	}
	recordURL := true
	if w.prefs != nil {
		recordURL = w.prefs.Get().RecordImportURL
	}
	in := ingest.Input{
		URIs:              uris,
		InternalItemIDs:   internalIDs,
		ActiveLibraryPath: w.svc.ActiveLibraryPath(),
		Options: ingest.ParseOptions{
			ExpandDirectories: ingest.BoolPtr(dest.Kind != ingest.DestPages),
			RecordSourceURL:   ingest.BoolPtr(recordURL),
			ResolveURLs:       ingest.BoolPtr(true),
		},
		Destination: &dest,
	}
	w.HandleDropInput(in, dest, fromFolderID, after...)
}

func (w *Workspace) HandleDropInput(in ingest.Input, dest ingest.Destination, fromFolderID string, after ...func(core.CommitIngestResult)) {
	if w == nil || w.svc == nil || dest.Kind == ingest.DestReject {
		return
	}
	if in.ActiveLibraryPath == "" {
		in.ActiveLibraryPath = w.svc.ActiveLibraryPath()
	}
	in.Destination = &dest

	hasExternal := len(in.URIs) > 0 || len(in.HTML) > 0 || strings.TrimSpace(in.Text) != ""
	var progressToken uint64
	if hasExternal {
		initPhase := ImportPhasePreparing
		for _, u := range in.URIs {
			lu := strings.ToLower(strings.TrimSpace(u))
			if strings.HasPrefix(lu, "http://") || strings.HasPrefix(lu, "https://") {
				initPhase = ImportPhaseResolving
				break
			}
		}
		if len(in.HTML) > 0 {
			initPhase = ImportPhaseResolving
		}
		progressToken = w.beginImportProgress(ImportProgressState{
			Active:  true,
			Phase:   initPhase,
			Total:   len(in.URIs),
			Percent: 8,
		})
	}

	pipeline := w.IngestPipeline(ingest.WithProgress(func(ev ingest.ProgressEvent) {
		if progressToken == 0 {
			return
		}
		w.updateImportProgressFromIngest(progressToken, ev)
	}))
	run := func() {
		if progressToken != 0 {
			defer w.endImportProgress(progressToken)
		}
		out, parseErr := pipeline.Parse(context.Background(), in)
		if parseErr != nil {
			w.postUI(func() { w.Toast(ui.ToastError, parseErr.Error()) })
			return
		}
		if !out.HasWork() {
			if len(out.Errors) > 0 {
				msg := out.Errors[0].Message
				w.postUI(func() { w.Toast(ui.ToastError, msg) })
			}
			return
		}

		res, commitErr := w.svc.CommitIngest(context.Background(), out, core.CommitIngestOptions{
			FromFolderID:  fromFolderID,
			MoveOutOnRoot: dest.Kind == ingest.DestRoot && fromFolderID != "",
			EmitBatch:     true,
			OnStageProgress: func(stage string, current, total int, percent float32, indeterminate bool, detail string) {
				if progressToken == 0 {
					return
				}
				w.updateImportProgress(progressToken, ImportProgressState{
					Active:        true,
					Phase:         importPhaseFromStage(stage),
					Current:       current,
					Total:         total,
					Percent:       percent,
					Indeterminate: indeterminate,
					Detail:        detail,
				})
			},
		})
		w.postUI(func() {
			w.finishIngestUI(out, res, commitErr, after...)
		})
	}

	if w.syncLoad {
		run()
		return
	}
	go run()
}

type WebDropPayload struct {
	URLs      []string
	HTML      []byte
	Text      string
	Title     string
	ImageData []byte
	ImageExt  string
}

func (p WebDropPayload) HasContent() bool {
	return len(p.URLs) > 0 || len(p.HTML) > 0 || strings.TrimSpace(p.Text) != "" || len(p.ImageData) > 0
}

func (w *Workspace) HandleWebDrop(payload WebDropPayload, dest ingest.Destination, after ...func(core.CommitIngestResult)) {
	if w == nil || w.svc == nil || dest.Kind == ingest.DestReject || !payload.HasContent() {
		return
	}
	core.LogDragTrace("web-drop", fmt.Sprintf("start dest=%v folder=%s parent=%s urls=%d html=%d text=%d image=%d ext=%s title=%q", dest.Kind, dest.FolderID, dest.ParentItemID, len(payload.URLs), len(payload.HTML), len(strings.TrimSpace(payload.Text)), len(payload.ImageData), payload.ImageExt, strings.TrimSpace(payload.Title)))
	recordURL := true
	if w.prefs != nil {
		recordURL = w.prefs.Get().RecordImportURL
	}
	in := ingest.Input{
		URIs:              payload.URLs,
		Text:              payload.Text,
		HTML:              payload.HTML,
		ActiveLibraryPath: w.svc.ActiveLibraryPath(),
		Options: ingest.ParseOptions{
			ExpandDirectories: ingest.BoolPtr(false),
			RecordSourceURL:   ingest.BoolPtr(recordURL),
			ResolveURLs:       ingest.BoolPtr(true),
		},
		Destination: &dest,
	}

	progressToken := w.beginImportProgress(ImportProgressState{
		Active:  true,
		Phase:   ImportPhaseResolving,
		Total:   len(payload.URLs),
		Percent: 10,
		Detail:  strings.TrimSpace(payload.Title),
	})

	pipeline := w.IngestPipeline(ingest.WithProgress(func(ev ingest.ProgressEvent) {
		w.updateImportProgressFromIngest(progressToken, ev)
	}))
	run := func() {
		defer w.endImportProgress(progressToken)
		out, parseErr := pipeline.Parse(context.Background(), in)
		if parseErr != nil {
			core.LogDragTrace("web-drop", fmt.Sprintf("parse error: %v", parseErr))
		}
		var commitRes core.CommitIngestResult
		var commitErr error
		if parseErr == nil && out.HasWork() {
			commitRes, commitErr = w.svc.CommitIngest(context.Background(), out, core.CommitIngestOptions{
				EmitBatch: true,
				OnStageProgress: func(stage string, current, total int, percent float32, indeterminate bool, detail string) {
					w.updateImportProgress(progressToken, ImportProgressState{
						Active:        true,
						Phase:         importPhaseFromStage(stage),
						Current:       current,
						Total:         total,
						Percent:       percent,
						Indeterminate: indeterminate,
						Detail:        detail,
					})
				},
			})
			if len(commitRes.ImportedItems) > 0 || len(commitRes.CreatedFolders) > 0 || commitRes.InternalHandled > 0 {
				core.LogDragTrace("web-drop", fmt.Sprintf("committed imported=%d folders=%d internal=%d err=%v", len(commitRes.ImportedItems), len(commitRes.CreatedFolders), commitRes.InternalHandled, commitErr))
				w.postUI(func() {
					w.finishIngestUI(out, commitRes, commitErr, after...)
				})
				return
			}
		}

		if len(payload.ImageData) > 0 {
			core.LogDragTrace("web-drop", fmt.Sprintf("fallback image import bytes=%d ext=%s", len(payload.ImageData), payload.ImageExt))
			w.updateImportProgress(progressToken, ImportProgressState{
				Active:  true,
				Phase:   ImportPhaseImporting,
				Current: 1,
				Total:   1,
				Percent: 75,
				Detail:  strings.TrimSpace(payload.Title),
			})
			imp, imgErr := w.importWebDropImageFallback(payload, dest, recordURL)
			var fallbackRes core.CommitIngestResult
			if imp != nil {
				fallbackRes.ImportedItems = []core.Item{*imp}
			}
			core.LogDragTrace("web-drop", fmt.Sprintf("fallback result imported=%d err=%v", len(fallbackRes.ImportedItems), imgErr))
			fallbackOut := ingest.Output{Destination: dest}
			w.postUI(func() {
				w.finishIngestUI(fallbackOut, fallbackRes, imgErr, after...)
			})
			return
		}

		if parseErr != nil {
			w.postUI(func() { w.Toast(ui.ToastError, parseErr.Error()) })
			return
		}
		if commitErr != nil {
			core.LogDragTrace("web-drop", fmt.Sprintf("commit error: %v", commitErr))
			w.postUI(func() { w.finishIngestUI(out, commitRes, commitErr, after...) })
			return
		}
		if len(out.Errors) > 0 {
			msg := out.Errors[0].Message
			core.LogDragTrace("web-drop", fmt.Sprintf("ingest error: %s", msg))
			w.postUI(func() { w.Toast(ui.ToastError, msg) })
			return
		}
		core.LogDragTrace("web-drop", fmt.Sprintf("no importable items urls=%d html=%d text=%d", len(payload.URLs), len(payload.HTML), len(strings.TrimSpace(payload.Text))))
	}

	if w.syncLoad {
		run()
		return
	}
	go run()
}

func (w *Workspace) importWebDropImageFallback(payload WebDropPayload, dest ingest.Destination, recordURL bool) (*core.Item, error) {
	ext, _ := core.SniffMediaBytes(payload.ImageData)
	if ext == "" {
		ext = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(payload.ImageExt), "."))
	}
	if ext == "" {
		ext = "png"
	}
	baseName := core.SanitizeFilename(strings.TrimSuffix(strings.TrimSpace(payload.Title), filepath.Ext(strings.TrimSpace(payload.Title))))
	if baseName == "" {
		baseName = time.Now().Format("web_20060102_150405")
	}
	if runes := []rune(baseName); len(runes) > 120 {
		baseName = strings.TrimRight(string(runes[:120]), " ._")
	}
	filename := baseName + "." + ext

	opts := core.ImportItemOptions{
		Name:    baseName,
		SkipURL: !recordURL,
	}
	if recordURL {
		for _, u := range ingest.NormalizeURLs(append(slices.Clone(payload.URLs), payload.Text)) {
			if ingest.IsHTTPURL(u) {
				opts.URL = u
				break
			}
		}
	}
	if dest.Kind == ingest.DestFolder && dest.FolderID != "" {
		opts.FolderIDs = []string{dest.FolderID}
	}

	imp, err := w.svc.ImportFromBase64WithOptions(filename, base64.StdEncoding.EncodeToString(payload.ImageData), opts)
	if err != nil || imp == nil {
		return nil, err
	}
	if dest.Kind == ingest.DestPages && dest.ParentItemID != "" {
		if _, linkErr := w.svc.LinkVariants(dest.ParentItemID, []string{imp.ID}); linkErr == nil {
			if fresh, getErr := w.svc.GetItem(imp.ID); getErr == nil && fresh != nil {
				return fresh, nil
			}
		}
	}
	return imp, nil
}

func (w *Workspace) finishIngestUI(out ingest.Output, res core.CommitIngestResult, commitErr error, after ...func(core.CommitIngestResult)) {
	if commitErr != nil && len(res.ImportedItems) == 0 && len(res.CreatedFolders) == 0 && res.InternalHandled == 0 {
		w.Toast(ui.ToastError, commitErr.Error())
		return
	}
	if commitErr == nil && len(res.ImportedItems) == 0 && len(res.CreatedFolders) == 0 && res.InternalHandled == 0 && len(out.Errors) == 0 {
		return
	}

	w.RefreshAll()

	if w.host != nil {
		tr := w.host.Translator()
		dest := out.Destination
		switch {
		case len(res.ImportedItems) > 0 && dest.Kind == ingest.DestPages:
			w.Toast(ui.ToastSuccess, tr.T("variants.added"))
		case len(res.ImportedItems) > 0:
			if len(res.ImportedItems) == 1 {
				w.Toast(ui.ToastSuccess, tr.Tf("importing.importedAssets_one", map[string]any{"count": 1}))
			} else {
				w.Toast(ui.ToastSuccess, tr.Tf("importing.importedAssets_other", map[string]any{"count": len(res.ImportedItems)}))
			}
		case len(res.CreatedFolders) > 0:
			w.Toast(ui.ToastSuccess, tr.Tf("importing.importedAssets_other", map[string]any{"count": len(res.CreatedFolders)}))
		case res.InternalHandled > 0 && dest.Kind == ingest.DestPages:
			w.Toast(ui.ToastSuccess, tr.T("variants.grouped"))
		case len(out.Errors) > 0:
			w.Toast(ui.ToastError, out.Errors[0].Message)
		}
	}

	for _, fn := range after {
		if fn != nil {
			fn(res)
		}
	}
}

func (w *Workspace) RegisterMobileURLImporter() {
	if w == nil || w.svc == nil {
		return
	}
	if h := w.host; h != nil {
		w.svc.SetMobileURLImporter(func(rawURL, folderID string) ([]core.Item, error) {
			dest := ingest.FolderDestination(folderID)
			recordURL := h.PrefsSnapshot().RecordImportURL
			var (
				pipeline *ingest.Pipeline
				svc      *core.Service
			)
			if _, activeWS := h.activeWorkspace(); activeWS != nil && activeWS.svc != nil && !activeWS.isDisposed() {
				pipeline = activeWS.IngestPipeline()
				svc = activeWS.svc
			} else {
				svc = h.svc
				var opts []ingest.Option
				if h.pluginHost != nil {
					opts = append(opts,
						ingest.WithURLResolver(h.pluginHost.AsIngestResolver()),
						ingest.WithPluginHeaders(h.pluginHost.IngestPluginHeaders),
					)
				}
				pipeline = ingest.NewPipeline(opts...)
			}
			if svc == nil {
				return nil, core.ErrCoreNotInitialized
			}
			out, err := pipeline.Parse(context.Background(), ingest.Input{
				URIs: []string{rawURL},
				Options: ingest.ParseOptions{
					ExpandDirectories: ingest.BoolPtr(false),
					RecordSourceURL:   ingest.BoolPtr(recordURL),
					ResolveURLs:       ingest.BoolPtr(true),
				},
				Destination: &dest,
			})
			if err != nil {
				return nil, err
			}
			if len(out.Errors) > 0 && !out.HasWork() {
				if out.Errors[0].Err != nil {
					return nil, out.Errors[0].Err
				}
				return nil, core.ErrCoreNotInitialized
			}
			res, err := svc.CommitIngest(context.Background(), out, core.CommitIngestOptions{
				SuppressEvents: true,
			})
			if err != nil && len(res.ImportedItems) == 0 {
				return nil, err
			}
			return res.ImportedItems, nil
		})
		return
	}
	w.svc.SetMobileURLImporter(func(rawURL, folderID string) ([]core.Item, error) {
		dest := ingest.FolderDestination(folderID)
		recordURL := true
		if w.prefs != nil {
			recordURL = w.prefs.Get().RecordImportURL
		}
		out, err := w.IngestPipeline().Parse(context.Background(), ingest.Input{
			URIs: []string{rawURL},
			Options: ingest.ParseOptions{
				ExpandDirectories: ingest.BoolPtr(false),
				RecordSourceURL:   ingest.BoolPtr(recordURL),
				ResolveURLs:       ingest.BoolPtr(true),
			},
			Destination: &dest,
		})
		if err != nil {
			return nil, err
		}
		if len(out.Errors) > 0 && !out.HasWork() {
			if out.Errors[0].Err != nil {
				return nil, out.Errors[0].Err
			}
			return nil, core.ErrCoreNotInitialized
		}
		res, err := w.svc.CommitIngest(context.Background(), out, core.CommitIngestOptions{
			SuppressEvents: true,
		})
		if err != nil && len(res.ImportedItems) == 0 {
			return nil, err
		}
		return res.ImportedItems, nil
	})
}

func IngestPathsWithPluginHost(svc *core.Service, pluginHost *plugin.Host, uris []string, dest ingest.Destination) (core.CommitIngestResult, error) {
	if svc == nil {
		return core.CommitIngestResult{}, core.ErrCoreNotInitialized
	}
	var opts []ingest.Option
	if pluginHost != nil {
		opts = append(opts,
			ingest.WithURLResolver(pluginHost.AsIngestResolver()),
			ingest.WithPluginHeaders(pluginHost.IngestPluginHeaders),
		)
	}
	out, err := ingest.NewPipeline(opts...).Parse(context.Background(), ingest.Input{
		URIs:              uris,
		ActiveLibraryPath: svc.ActiveLibraryPath(),
		Destination:       &dest,
	})
	if err != nil {
		return core.CommitIngestResult{}, err
	}
	if !out.HasWork() {
		return core.CommitIngestResult{}, nil
	}
	return svc.CommitIngest(context.Background(), out, core.CommitIngestOptions{
		EmitBatch: true,
	})
}
