package core

import (
	"context"
	"math/rand/v2"
	"strings"

	"bowerbird/pkg/mcpserver"
)

const (
	defaultRandomItemCount = 1
	maxRandomItemCount     = 20
)

type RandomItemsOptions struct {
	Count             int
	Query             string
	Text              string
	Tags              []string
	FolderID          string
	IncludeSubfolders bool
	Types             []string
	Color             string
	Orientation       string
	Size              string
	Rating            *int
	Unrated           bool
	Untagged          bool
	Uncategorized     bool
	Has               []string
	No                []string
	InTrash           bool
	ExcludeIDs        []string
}

type RandomItemsResult struct {
	LibraryID       string
	TotalCandidates int
	Items           []Item
}

func normalizeRandomCount(count int) int {
	if count <= 0 {
		return defaultRandomItemCount
	}
	if count > maxRandomItemCount {
		return maxRandomItemCount
	}
	return count
}

func buildRandomQuerySpec(opts RandomItemsOptions) (QuerySpec, error) {
	spec := QuerySpec{}
	if strings.TrimSpace(opts.Query) != "" {
		parsed, err := ParseQuery(opts.Query)
		if err != nil {
			return QuerySpec{}, err
		}
		spec = parsed
	}
	if err := mergeSearchParams(&spec, mcpserver.SearchParams{
		Text:          opts.Text,
		Tags:          opts.Tags,
		Types:         opts.Types,
		Color:         opts.Color,
		Orientation:   opts.Orientation,
		Size:          opts.Size,
		Rating:        opts.Rating,
		Unrated:       opts.Unrated,
		Untagged:      opts.Untagged,
		Uncategorized: opts.Uncategorized,
		Has:           opts.Has,
		No:            opts.No,
	}); err != nil {
		return QuerySpec{}, err
	}
	return spec, nil
}

func buildExcludeSet(ids []string) map[string]struct{} {
	if len(ids) == 0 {
		return nil
	}
	out := make(map[string]struct{}, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, stripped, err := mcpserver.ResolveItemRef("", id); err == nil && stripped != "" {
			id = stripped
		}
		out[id] = struct{}{}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func pickRandomIndices(n, k int) []int {
	if n <= 0 || k <= 0 {
		return nil
	}
	if k >= n {
		out := make([]int, n)
		for i := range n {
			out[i] = i
		}
		rand.Shuffle(n, func(i, j int) {
			out[i], out[j] = out[j], out[i]
		})
		return out
	}
	picked := make([]int, 0, k)
	swapped := make(map[int]int, k)
	for i := range k {
		j := i + rand.IntN(n-i)
		vj, ok := swapped[j]
		if !ok {
			vj = j
		}
		vi, ok := swapped[i]
		if !ok {
			vi = i
		}
		swapped[j] = vi
		picked = append(picked, vj)
	}
	return picked
}

func (m *LibraryManager) RandomItems(opts RandomItemsOptions) (RandomItemsResult, error) {
	return m.RandomItemsContext(context.Background(), opts)
}

func (m *LibraryManager) RandomItemsContext(ctx context.Context, opts RandomItemsOptions) (RandomItemsResult, error) {
	count := normalizeRandomCount(opts.Count)
	spec, err := buildRandomQuerySpec(opts)
	if err != nil {
		return RandomItemsResult{}, err
	}

	var folderScope []string
	if fid := strings.TrimSpace(opts.FolderID); fid != "" {
		if opts.IncludeSubfolders {
			folders, err := m.GetFolders()
			if err != nil {
				return RandomItemsResult{}, err
			}
			folderScope = collectFolderSubtreeIDs(folders, fid)
		} else {
			folderScope = []string{fid}
		}
	}

	exclude := buildExcludeSet(opts.ExcludeIDs)
	res := RandomItemsResult{
		LibraryID: managerLibraryID(m),
		Items:     []Item{},
	}

	if opts.InTrash {
		items, err := m.GetTrashItems("", "desc")
		if err != nil {
			return RandomItemsResult{}, err
		}
		text := strings.ToLower(strings.TrimSpace(spec.Text))
		scopeSet := make(map[string]struct{}, len(folderScope))
		for _, id := range folderScope {
			if id != "" {
				scopeSet[id] = struct{}{}
			}
		}
		candidates := make([]Item, 0, len(items))
		for i := range items {
			it := &items[i]
			if _, skip := exclude[it.ID]; skip {
				continue
			}
			if text != "" && !itemMatchesFreeText(it, text) {
				continue
			}
			if !spec.matches(it) {
				continue
			}
			if opts.Unrated && it.Rating != 0 {
				continue
			}
			if len(scopeSet) > 0 && !itemInFolderScope(it, scopeSet) {
				continue
			}
			candidates = append(candidates, *it)
		}
		res.TotalCandidates = len(candidates)
		for _, idx := range pickRandomIndices(len(candidates), count) {
			res.Items = append(res.Items, candidates[idx])
		}
		return res, nil
	}

	m.mu.RLock()
	db := m.db
	active := m.activeLib
	m.mu.RUnlock()
	if db == nil || active == nil {
		return res, nil
	}

	if idx, ok := m.acquireDerivedRLock(); ok {
		defer m.cacheMu.RUnlock()

		text := strings.ToLower(strings.TrimSpace(spec.Text))
		cq := compileQuery(spec)
		if !cq.colorValid {
			return res, nil
		}

		var candidates []int
		if !opts.Unrated && len(folderScope) == 0 && simpleWorkspaceQuery(spec) {
			candidates = make([]int, 0, len(m.itemsDesc))
			for i := range m.itemsDesc {
				if _, skip := exclude[m.itemsDesc[i].ID]; skip {
					continue
				}
				candidates = append(candidates, i)
			}
		} else {
			candList, hasCand, exactCand, _ := selectCandidateList(idx, spec, text, folderScope, opts.Unrated)
			if exactCand {
				candidates = make([]int, 0, len(candList))
				for _, pos := range candList {
					if _, skip := exclude[m.itemsDesc[pos].ID]; skip {
						continue
					}
					candidates = append(candidates, pos)
				}
			} else {
				var scope map[string]struct{}
				if len(folderScope) > 0 {
					scope = make(map[string]struct{}, len(folderScope))
					for _, id := range folderScope {
						if id != "" {
							scope[id] = struct{}{}
						}
					}
				}
				sourceLen := len(m.itemsDesc)
				if hasCand {
					sourceLen = len(candList)
				}
				candidates = make([]int, 0, min(sourceLen, 256))
				if hasCand {
					for _, pos := range candList {
						it := &m.itemsDesc[pos]
						if _, skip := exclude[it.ID]; skip {
							continue
						}
						if text != "" && !strings.Contains(m.searchIndex[it.ID], text) {
							continue
						}
						if !cq.matchesIndexed(it, idx, pos) {
							continue
						}
						if opts.Unrated && it.Rating != 0 {
							continue
						}
						if len(scope) > 0 && !itemInFolderScope(it, scope) {
							continue
						}
						candidates = append(candidates, pos)
					}
				} else {
					for pos := range m.itemsDesc {
						it := &m.itemsDesc[pos]
						if _, skip := exclude[it.ID]; skip {
							continue
						}
						if text != "" && !strings.Contains(m.searchIndex[it.ID], text) {
							continue
						}
						if !cq.matchesIndexed(it, idx, pos) {
							continue
						}
						if opts.Unrated && it.Rating != 0 {
							continue
						}
						if len(scope) > 0 && !itemInFolderScope(it, scope) {
							continue
						}
						candidates = append(candidates, pos)
					}
				}
			}
		}

		res.TotalCandidates = len(candidates)
		isActive := func(id string) bool {
			ref, exists := m.itemsByID[id]
			return exists && !ref.InTrash
		}
		for _, pick := range pickRandomIndices(len(candidates), count) {
			it := m.itemsDesc[candidates[pick]]
			filterItemActiveVariants(&it, isActive)
			res.Items = append(res.Items, it)
		}
		return res, nil
	}
	m.cacheMu.RUnlock()

	reservoir := make([]string, 0, count)
	seen := 0
	if err := m.diskQueryContext(ctx, spec, "desc", folderScope, opts.Unrated, false, true, func(it Item) {
		if _, skip := exclude[it.ID]; skip {
			return
		}
		seen++
		if len(reservoir) < count {
			reservoir = append(reservoir, it.ID)
			return
		}
		j := rand.IntN(seen)
		if j < count {
			reservoir[j] = it.ID
		}
	}); err != nil {
		return RandomItemsResult{}, err
	}
	res.TotalCandidates = seen
	if len(reservoir) == 0 {
		return res, nil
	}
	rand.Shuffle(len(reservoir), func(i, j int) {
		reservoir[i], reservoir[j] = reservoir[j], reservoir[i]
	})
	items, err := m.WorkspaceItems(reservoir)
	if err != nil {
		return RandomItemsResult{}, err
	}
	byID := make(map[string]Item, len(items))
	for _, it := range items {
		byID[it.ID] = it
	}
	for _, id := range reservoir {
		if it, ok := byID[id]; ok {
			res.Items = append(res.Items, it)
		}
	}
	return res, nil
}

func (s *Service) GetRandomItems(opts RandomItemsOptions) (RandomItemsResult, error) {
	if s.mgr == nil {
		return RandomItemsResult{Items: []Item{}}, nil
	}
	return s.mgr.RandomItems(opts)
}

func (s *Service) GetRandomItemsFromLibrary(library string, opts RandomItemsOptions) (RandomItemsResult, error) {
	root := s.root()
	if root == nil {
		return RandomItemsResult{Items: []Item{}}, mcpserver.ErrNoActiveLibrary
	}
	var bridge mcpserver.WorkspaceBridge
	if h := s.getHost(); h != nil {
		if provider, ok := h.(WorkspaceStateProvider); ok {
			bridge = provider
		}
	}
	mgr, release, err := resolveLibraryManager(s.mgr, root, bridge, library)
	if err != nil {
		return RandomItemsResult{}, err
	}
	defer release()
	return mgr.RandomItems(opts)
}

func (s *Service) GetRandomItemFromLibrary(library string, opts RandomItemsOptions) (*Item, error) {
	opts.Count = 1
	res, err := s.GetRandomItemsFromLibrary(library, opts)
	if err != nil {
		return nil, err
	}
	if len(res.Items) == 0 {
		return nil, nil
	}
	it := res.Items[0]
	return &it, nil
}
