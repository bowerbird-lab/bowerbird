package nsapp

import (
	"context"
	"slices"
	"strings"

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

func (w *Workspace) IngestPipeline() *ingest.Pipeline {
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
	canDrop := func() bool {
		if spec.CanDrop != nil && !spec.CanDrop() {
			return false
		}
		if spec.Destination != nil && spec.Destination().Kind == ingest.DestReject {
			return false
		}
		return true
	}
	return appui.BindDropTarget(cx, canDrop, func(uris []string) {
		if w == nil {
			return
		}
		dest := ingest.RootDestination()
		if spec.Destination != nil {
			dest = spec.Destination()
		}
		if dest.Kind == ingest.DestReject {
			return
		}
		internalIDs := w.TakeInternalItemDrag()
		if spec.IgnoreInternalSelf && len(internalIDs) > 0 {
			return
		}
		fromFolderID := ""
		if len(internalIDs) > 0 && w.nav != nil && w.nav.Get() == NavFolder && w.folderID != nil {
			fromFolderID = w.folderID.Get()
		}
		w.HandleDropWithOrigin(uris, internalIDs, dest, fromFolderID, spec.AfterCommit)
	})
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

	pipeline := w.IngestPipeline()
	run := func() {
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

func (w *Workspace) finishIngestUI(out ingest.Output, res core.CommitIngestResult, commitErr error, after ...func(core.CommitIngestResult)) {
	if commitErr != nil && len(res.ImportedItems) == 0 && len(res.CreatedFolders) == 0 && res.InternalHandled == 0 {
		w.Toast(ui.ToastError, commitErr.Error())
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
