package core

import (
	"context"
	"fmt"
	"path/filepath"

	"bowerbird/pkg/ingest"
)

func extractInternalItemID(filePath string) string {
	return ingest.ExtractInternalItemID(filePath)
}

type NativeDropResult struct {
	Internal  int
	External  int
	Skipped   int
	Importing bool
}

func normalizeDropPath(raw string) string {
	return ingest.NormalizeDropPath(raw)
}

func (s *Service) HandleNativeDrop(paths []string, targetType string, targetFolderID string) error {
	_, err := s.HandleNativeDropWithResult(paths, targetType, targetFolderID)
	return err
}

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
		result.External = len(out.Folders)
	}

	LogDragTrace("native-drop-routing", fmt.Sprintf("target=%s folderID=%s internal=%d external=%d skipped=%d", targetType, targetFolderID, result.Internal, result.External, result.Skipped))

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

func (s *Service) WriteClipboardText(text string) error {
	host := s.getHost()
	if host == nil {
		return ErrAppNotInitialized
	}
	return host.WriteTextToClipboard(text)
}
