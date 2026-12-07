package core

import (
	"context"
	"fmt"
	"path/filepath"

	"bowerbird/pkg/ingest"
)

// extractInternalItemID reports the item id of a path inside a library's
// items/<id> directory, or "" for an external path.
func extractInternalItemID(filePath string) string {
	return ingest.ExtractInternalItemID(filePath)
}

// NativeDropResult summarizes the routing decision for one native drop.
type NativeDropResult struct {
	// Internal is the number of paths recognized as items of a library.
	Internal int
	// External is the number of paths accepted for import.
	External int
	// Skipped is the number of paths rejected because they already belong to
	// the active library or are empty.
	Skipped int
	// Importing reports whether an external import was started in the
	// background.
	Importing bool
}

// normalizeDropPath turns a shell drop path into a filesystem path. Some
// platforms hand over file:// URLs (percent-encoded), while native UI drops
// usually hand over plain paths.
func normalizeDropPath(raw string) string {
	return ingest.NormalizeDropPath(raw)
}

// HandleNativeDrop routes files dropped on a window by the desktop shell.
// targetType and targetFolderID come from the DOM element under the drop,
// resolved by the host (data-file-drop-target / data-folder-id); empty values
// mean a drop on the main workspace.
//
// It returns once routing starts: imports run in the background and report
// through the import-* events.
func (s *Service) HandleNativeDrop(paths []string, targetType string, targetFolderID string) error {
	_, err := s.HandleNativeDropWithResult(paths, targetType, targetFolderID)
	return err
}

// HandleNativeDropWithResult is HandleNativeDrop with the routing counts the
// caller uses to avoid showing an import toast for an ignored self-drop.
func (s *Service) HandleNativeDropWithResult(paths []string, targetType string, targetFolderID string) (NativeDropResult, error) {
	var result NativeDropResult
	if s.mgr == nil {
		return result, ErrCoreNotInitialized
	}

	activePath := s.mgr.ActiveLibraryPath()
	dest := destinationForNativeDrop(targetType, targetFolderID)
	expandDirs := targetType == "sidebar" || targetType == "folder" || targetType == "subfolder"

	out, err := ingest.NewPipeline().Parse(context.Background(), ingest.Input{
		URIs:              paths,
		ActiveLibraryPath: activePath,
		Options: ingest.ParseOptions{
			ExpandDirectories: ingest.BoolPtr(expandDirs),
			ResolveURLs:       ingest.BoolPtr(false),
		},
		Destination: &dest,
	})
	if err != nil {
		return result, err
	}

	result.Internal = len(out.InternalIDs)
	result.Skipped = len(out.Skipped) + len(out.Errors)
	result.External = out.ExternalItemCount()
	if (targetType == "sidebar" || targetType == "folder") && result.External == 0 && len(out.Folders) > 0 {
		// Empty folders dropped onto sidebar still start a folder-creation pass.
		result.External = len(out.Folders)
	}

	LogDragTrace("native-drop-routing", fmt.Sprintf("target=%s folderID=%s internal=%d external=%d skipped=%d", targetType, targetFolderID, result.Internal, result.External, result.Skipped))

	// 1. Internal items: move to a folder, the trash, or the root synchronously.
	if len(out.InternalIDs) > 0 {
		internalOnly := ingest.Output{
			InternalIDs: out.InternalIDs,
			Destination: out.Destination,
		}
		if dest.Kind == ingest.DestRoot && targetType != "all" {
			LogDragTrace("native-drop", fmt.Sprintf("internal items dropped on non-folder target (%s), ignored", targetType))
			return result, nil
		}
		_, _ = s.mgr.CommitIngest(context.Background(), internalOnly, CommitIngestOptions{
			MoveOutOnRoot: targetType == "all",
		})
		return result, nil
	}

	if len(out.Items) == 0 && len(out.Folders) == 0 {
		return result, nil
	}

	result.Importing = true
	go s.commitNativeDrop(out, targetType)
	return result, nil
}

func (s *Service) commitNativeDrop(out ingest.Output, targetType string) {
	if targetType == "sidebar" || targetType == "folder" {
		if len(out.Folders) == 0 {
			LogDragTrace("native-drop", "sidebar drop rejected: no folders in dropped files")
			s.emit("import-error", "The sidebar only accepts dropped folders")
			return
		}
		// Sidebar/folder drop accepts dropped directories only.
		out.Items = nil
	}

	if _, err := s.CommitIngest(context.Background(), out, CommitIngestOptions{
		EmitBatch: true,
	}); err != nil {
		LogDragTrace("native-drop", fmt.Sprintf("error committing drop: %v", err))
	}
}

func destinationForNativeDrop(targetType, targetFolderID string) ingest.Destination {
	switch {
	case targetType == "trash":
		return ingest.TrashDestination()
	case (targetType == "folder" || targetType == "subfolder" || targetType == "sidebar") && targetFolderID != "":
		return ingest.FolderDestination(filepath.Clean(targetFolderID))
	default:
		return ingest.RootDestination()
	}
}

// WriteClipboardText puts text on the system clipboard through the host.
func (s *Service) WriteClipboardText(text string) error {
	host := s.getHost()
	if host == nil {
		return ErrAppNotInitialized
	}
	return host.WriteTextToClipboard(text)
}
