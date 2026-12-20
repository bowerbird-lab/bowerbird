package core

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"bowerbird/pkg/ingest"
)

type StageProgressCallback func(stage string, current, total int, percent float32, indeterminate bool, detail string)

type CommitIngestOptions struct {
	FromFolderID    string
	MoveOutOnRoot   bool
	EmitBatch       bool
	SuppressEvents  bool
	OnProgress      ProgressCallback
	OnStageProgress StageProgressCallback
}

type CommitIngestResult struct {
	InternalHandled int
	ImportedItems   []Item
	CreatedFolders  []Folder
	Errors          []error
}

func (m *LibraryManager) ActiveLibraryPath() string {
	if m == nil {
		return ""
	}
	m.mu.RLock()
	active := m.activeLib
	m.mu.RUnlock()
	if active == nil {
		return ""
	}
	return filepath.Clean(active.Path)
}

func (s *Service) ActiveLibraryPath() string {
	if s == nil || s.mgr == nil {
		return ""
	}
	return s.mgr.ActiveLibraryPath()
}

func (m *LibraryManager) CommitIngest(ctx context.Context, out ingest.Output, opts CommitIngestOptions) (CommitIngestResult, error) {
	var result CommitIngestResult
	if m == nil {
		return result, ErrCoreNotInitialized
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}

	m.mu.RLock()
	active := m.activeLib
	db := m.db
	m.mu.RUnlock()
	if active == nil || db == nil {
		return result, errors.New("no active library")
	}

	dest := out.Destination
	if dest.Kind == ingest.DestReject {
		return result, nil
	}

	if len(out.InternalIDs) > 0 {
		switch dest.Kind {
		case ingest.DestTrash:
			if err := m.BatchMoveToTrash(out.InternalIDs); err != nil {
				result.Errors = append(result.Errors, err)
			} else {
				result.InternalHandled = len(out.InternalIDs)
				m.emit("library-items-trashed", out.InternalIDs)
			}
			return result, firstError(result.Errors)

		case ingest.DestPages:
			if dest.ParentItemID != "" {
				variants := make([]string, 0, len(out.InternalIDs))
				for _, id := range out.InternalIDs {
					if id != "" && id != dest.ParentItemID {
						variants = append(variants, id)
					}
				}
				if len(variants) == 0 {
					break
				}
				if _, err := m.LinkVariants(dest.ParentItemID, variants); err != nil {
					result.Errors = append(result.Errors, err)
				} else {
					result.InternalHandled = len(variants)
				}
			}

		case ingest.DestFolder:
			if dest.FolderID != "" {
				var updated []Item
				for _, id := range out.InternalIDs {
					if err := m.MoveItemToFolder(id, opts.FromFolderID, dest.FolderID); err != nil {
						result.Errors = append(result.Errors, err)
						continue
					}
					result.InternalHandled++
					if it, err := m.GetItem(id); err == nil && it != nil {
						updated = append(updated, *it)
					}
				}
				if len(updated) > 0 {
					m.emit("library-items-upserted", updated)
				} else if result.InternalHandled > 0 {
					m.emit("library-items-updated", result.InternalHandled)
				}
			}

		case ingest.DestRoot:
			if opts.MoveOutOnRoot {
				var updated []Item
				for _, id := range out.InternalIDs {
					if err := m.MoveItemToFolder(id, opts.FromFolderID, ""); err != nil {
						result.Errors = append(result.Errors, err)
						continue
					}
					result.InternalHandled++
					if it, err := m.GetItem(id); err == nil && it != nil {
						updated = append(updated, *it)
					}
				}
				if len(updated) > 0 {
					m.emit("library-items-upserted", updated)
				} else if result.InternalHandled > 0 {
					m.emit("library-items-updated", result.InternalHandled)
				}
			}
		}
	}

	if dest.Kind == ingest.DestTrash {
		return result, firstError(result.Errors)
	}

	pendingPages := make(map[string][]string)
	appendPageLink := func(parentID, itemID string) {
		parentID = strings.TrimSpace(parentID)
		itemID = strings.TrimSpace(itemID)
		if parentID == "" || itemID == "" {
			return
		}
		pendingPages[parentID] = append(pendingPages[parentID], itemID)
	}

	var fileJobs []importJob
	var fileJobPageParents []string

	var walkParsedFolder func(pf ingest.ParsedFolder, parentID string, isRoot bool)
	walkParsedFolder = func(pf ingest.ParsedFolder, parentID string, isRoot bool) {
		if ctx.Err() != nil {
			return
		}
		targetParent := parentID
		if targetParent == "" {
			targetParent = pf.ParentFolderID
		}
		created, err := m.CreateFolder(pf.Name, targetParent)
		if err != nil || created == nil {
			if err != nil {
				result.Errors = append(result.Errors, err)
			}
			return
		}
		if isRoot {
			result.CreatedFolders = append(result.CreatedFolders, *created)
		}
		for _, it := range pf.Items {
			if it.Kind != ingest.KindFile || it.SourcePath == "" {
				continue
			}
			fileJobs = append(fileJobs, parsedItemToImportJob(len(fileJobs), it, created.ID))
			fileJobPageParents = append(fileJobPageParents, it.Meta.VariantParentID)
		}
		for _, child := range pf.Children {
			walkParsedFolder(child, created.ID, false)
		}
	}

	for _, pf := range out.Folders {
		walkParsedFolder(pf, pf.ParentFolderID, true)
	}

	var urlItems []ingest.ParsedItem
	for _, it := range out.Items {
		switch it.Kind {
		case ingest.KindFile:
			if it.SourcePath == "" {
				continue
			}
			fileJobs = append(fileJobs, parsedItemToImportJob(len(fileJobs), it, ""))
			fileJobPageParents = append(fileJobPageParents, it.Meta.VariantParentID)
		case ingest.KindURL:
			urlItems = append(urlItems, it)
		}
	}

	totalExternal := len(fileJobs) + len(urlItems)
	progressOffset := 0
	wrapProgress := func(offset int) ProgressCallback {
		if opts.OnProgress == nil && opts.OnStageProgress == nil {
			return nil
		}
		return func(cur, _ int, filename string) {
			done := offset + cur
			if opts.OnProgress != nil {
				opts.OnProgress(done, totalExternal, filename)
			}
			if opts.OnStageProgress != nil && totalExternal > 0 {
				pct := float32(done) / float32(totalExternal) * 100
				if pct > 100 {
					pct = 100
				}
				opts.OnStageProgress("importing", done, totalExternal, pct, false, filename)
			}
		}
	}

	if len(fileJobs) > 0 {
		if opts.OnStageProgress != nil && totalExternal > 0 {
			firstName := filepath.Base(fileJobs[0].srcPath)
			initPct := min(float32(10), 50/float32(totalExternal))
			opts.OnStageProgress("importing", 0, totalExternal, initPct, false, firstName)
		}
		_ = m.ensureCacheLoaded()
		importedFiles, err := m.runConcurrentImportJobs(fileJobs, wrapProgress(progressOffset), opts.EmitBatch)
		if err != nil {
			result.Errors = append(result.Errors, err)
		}
		for i, imp := range importedFiles {
			result.ImportedItems = append(result.ImportedItems, imp)
			if i < len(fileJobPageParents) && fileJobPageParents[i] != "" {
				appendPageLink(fileJobPageParents[i], imp.ID)
			}
		}
		progressOffset += len(fileJobs)
	}

	if len(urlItems) > 0 {
		createdNamedFolders := make(map[string]string)
		for i, it := range urlItems {
			if err := ctx.Err(); err != nil {
				result.Errors = append(result.Errors, err)
				break
			}
			name := it.Filename
			if name == "" {
				name = it.Meta.Name
			}
			if name == "" {
				name = it.URL
			}
			if opts.OnProgress != nil {
				opts.OnProgress(progressOffset+i+1, totalExternal, name)
			}
			if opts.OnStageProgress != nil && totalExternal > 0 {
				basePct := float32(progressOffset+i) / float32(totalExternal) * 100
				if basePct < 12 && progressOffset+i == 0 {
					basePct = 12
				}
				opts.OnStageProgress("downloading", progressOffset+i+1, totalExternal, basePct, false, name)
			}
			folderIDs := append([]string(nil), it.Meta.FolderIDs...)
			if folderName := strings.TrimSpace(it.Meta.FolderName); folderName != "" {
				parentID := dest.FolderID
				key := parentID + "\x00" + folderName
				fid, ok := createdNamedFolders[key]
				if !ok {
					if created, err := m.CreateFolder(folderName, parentID); err == nil && created != nil {
						fid = created.ID
						createdNamedFolders[key] = fid
						result.CreatedFolders = append(result.CreatedFolders, *created)
					}
				}
				if fid != "" {
					folderIDs = mergeUniqueStringSlice(folderIDs, []string{fid})
				}
			}
			itemIndex := progressOffset + i
			importOpts := ImportItemOptions{
				Name:      it.Meta.Name,
				URL:       it.Meta.SourceURL,
				Note:      it.Meta.Note,
				Rating:    it.Meta.Rating,
				Prompt:    it.Meta.Prompt,
				Tags:      it.Meta.Tags,
				FolderIDs: folderIDs,
				Headers:   it.Meta.Headers,
				SkipURL:   it.Meta.SkipURL,
			}
			if opts.OnStageProgress != nil && totalExternal > 0 {
				importOpts.OnDownloadProgress = func(received, totalBytes int64) {
					var frac float64
					if totalBytes > 0 {
						frac = float64(received) / float64(totalBytes)
					} else if received > 0 {
						frac = 0.15 + 0.75*(1-math.Exp(-float64(received)/262144.0))
					} else {
						frac = 0.12
					}
					if frac < 0 {
						frac = 0
					} else if frac > 1 {
						frac = 1
					}
					pct := float32((float64(itemIndex)+frac)/float64(totalExternal)) * 100
					opts.OnStageProgress("downloading", itemIndex+1, totalExternal, pct, false, name)
				}
			}
			candidates := it.Candidates
			if len(candidates) == 0 && it.URL != "" {
				candidates = []string{it.URL}
			}
			imp, err := m.importFirstURLCandidate(candidates, importOpts)
			if err != nil {
				result.Errors = append(result.Errors, err)
				continue
			}
			if imp != nil {
				result.ImportedItems = append(result.ImportedItems, *imp)
				if it.Meta.VariantParentID != "" {
					appendPageLink(it.Meta.VariantParentID, imp.ID)
				}
			}
			if opts.OnStageProgress != nil && totalExternal > 0 {
				pct := float32(itemIndex+1) / float32(totalExternal) * 100
				if pct > 100 {
					pct = 100
				}
				opts.OnStageProgress("downloading", itemIndex+1, totalExternal, pct, false, name)
			}
		}
	}

	for parentID, childIDs := range pendingPages {
		if len(childIDs) == 0 {
			continue
		}
		if _, err := m.LinkVariants(parentID, childIDs); err != nil {
			result.Errors = append(result.Errors, err)
		}
	}

	if len(pendingPages) > 0 && len(result.ImportedItems) > 0 {
		for i := range result.ImportedItems {
			if fresh, err := m.GetItem(result.ImportedItems[i].ID); err == nil && fresh != nil {
				result.ImportedItems[i] = *fresh
			}
		}
	}

	return result, firstError(result.Errors)
}

func (s *Service) CommitIngest(ctx context.Context, out ingest.Output, opts CommitIngestOptions) (CommitIngestResult, error) {
	if s == nil || s.mgr == nil {
		return CommitIngestResult{}, ErrCoreNotInitialized
	}

	totalExternal := out.ExternalItemCount()
	if !opts.SuppressEvents && totalExternal > 0 {
		s.emit("import-started", map[string]any{"total": totalExternal})
	}

	userProgress := opts.OnProgress
	opts.OnProgress = func(current, total int, filename string) {
		if !opts.SuppressEvents {
			s.emit("import-progress", map[string]any{
				"current":  current,
				"total":    total,
				"filename": filename,
			})
		}
		if userProgress != nil {
			userProgress(current, total, filename)
		}
	}

	res, err := s.mgr.CommitIngest(ctx, out, opts)
	if !opts.SuppressEvents && totalExternal > 0 {
		if err != nil && len(res.ImportedItems) == 0 && len(res.CreatedFolders) == 0 {
			s.emit("import-error", err.Error())
		} else {
			ids := make([]string, 0, len(res.ImportedItems))
			for _, it := range res.ImportedItems {
				ids = append(ids, it.ID)
			}
			s.emit("import-completed", map[string]any{
				"count": len(res.ImportedItems) + len(res.CreatedFolders),
				"ids":   ids,
				"items": res.ImportedItems,
			})
			if len(res.CreatedFolders) > 0 && len(res.ImportedItems) == 0 {
				s.emit("library-items-updated", len(res.CreatedFolders))
			}
		}
	}
	return res, err
}

func parsedItemToImportJob(idx int, it ingest.ParsedItem, folderID string) importJob {
	return importJob{
		index:     idx,
		srcPath:   it.SourcePath,
		folderID:  folderID,
		folderIDs: append([]string(nil), it.Meta.FolderIDs...),
		tags:      append([]string(nil), it.Meta.Tags...),
		name:      it.Meta.Name,
		note:      it.Meta.Note,
		url:       it.Meta.SourceURL,
		rating:    it.Meta.Rating,
		prompt:    it.Meta.Prompt,
	}
}

func (m *LibraryManager) importFirstURLCandidate(candidates []string, opts ImportItemOptions) (*Item, error) {
	if len(candidates) == 0 {
		return nil, errors.New("no media URL candidate")
	}
	var lastErr error
	for _, candidate := range candidates {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		item, err := m.ImportFromURLWithOptions(candidate, opts)
		if err == nil && item != nil {
			return item, nil
		}
		if err != nil {
			lastErr = err
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("failed to import URL candidate")
	}
	return nil, lastErr
}

func firstError(errs []error) error {
	if len(errs) == 0 {
		return nil
	}
	return errs[0]
}
