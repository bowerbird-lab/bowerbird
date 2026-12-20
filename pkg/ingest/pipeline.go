package ingest

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	weblocXMLURLRe = regexp.MustCompile(`(?is)<key>\s*URL\s*</key>\s*<string>\s*([^<\s]+)\s*</string>`)
	weblocRawURLRe = regexp.MustCompile(`https?://[^\x00-\x20\x7f"'<>\\]+`)
)

type ProgressEvent struct {
	Stage   string
	Current int
	Total   int
	Detail  string
}

type Option func(*Pipeline)

func WithURLResolver(r URLResolver) Option {
	return func(p *Pipeline) {
		p.urlResolver = r
	}
}

func WithPluginHeaders(fn func(pluginID string) map[string]string) Option {
	return func(p *Pipeline) {
		p.pluginHeaders = fn
	}
}

func WithProgress(fn func(ProgressEvent)) Option {
	return func(p *Pipeline) {
		p.onProgress = fn
	}
}

func WithMiddleware(mw ...Middleware) Option {
	return func(p *Pipeline) {
		for _, m := range mw {
			if m != nil {
				p.middlewares = append(p.middlewares, m)
			}
		}
	}
}

func WithDefaultOptions(opts ParseOptions) Option {
	return func(p *Pipeline) {
		p.defaultOpts = opts.withDefaults()
	}
}

type Pipeline struct {
	urlResolver   URLResolver
	pluginHeaders func(pluginID string) map[string]string
	middlewares   []Middleware
	defaultOpts   ParseOptions
	onProgress    func(ProgressEvent)
}

func (p *Pipeline) emitProgress(stage string, current, total int, detail string) {
	if p != nil && p.onProgress != nil {
		p.onProgress(ProgressEvent{
			Stage:   stage,
			Current: current,
			Total:   total,
			Detail:  detail,
		})
	}
}

func NewPipeline(opts ...Option) *Pipeline {
	p := &Pipeline{
		defaultOpts: DefaultParseOptions(),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(p)
		}
	}
	return p
}

func (p *Pipeline) Parse(ctx context.Context, in Input) (Output, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}

	opts := p.mergeOptions(in.Options)
	var out Output

	seenInternal := make(map[string]bool, len(in.InternalItemIDs))
	addInternal := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" || seenInternal[id] {
			return
		}
		seenInternal[id] = true
		out.InternalIDs = append(out.InternalIDs, id)
	}
	for _, id := range in.InternalItemIDs {
		addInternal(id)
	}

	rawURLs, rawPaths, splitSkipped := SplitDroppedURIs(in.URIs)
	out.Skipped = append(out.Skipped, splitSkipped...)
	if strings.TrimSpace(in.Text) != "" {
		rawURLs = append(rawURLs, NormalizeURLs([]string{in.Text})...)
	}

	activePath := ""
	if strings.TrimSpace(in.ActiveLibraryPath) != "" {
		activePath = filepath.Clean(in.ActiveLibraryPath)
	}

	seenPaths := make(map[string]bool, len(rawPaths))
	for _, path := range rawPaths {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		clean := filepath.Clean(path)
		if seenPaths[clean] {
			continue
		}
		seenPaths[clean] = true

		if activePath != "" && PathIsWithin(activePath, clean) {
			if id := ExtractInternalItemID(clean); id != "" {
				addInternal(id)
			} else {
				out.Skipped = append(out.Skipped, SkippedEntry{
					Raw:    clean,
					Reason: SkipBookkeeping,
					Detail: "active library payload or bookkeeping",
				})
			}
			continue
		}

		info, err := os.Stat(clean)
		if err != nil {
			out.Errors = append(out.Errors, EntryError{
				Raw:     clean,
				Err:     err,
				Message: err.Error(),
			})
			continue
		}

		if info.IsDir() {
			p.emitProgress("preparing", 0, 0, filepath.Base(clean))
			if *opts.ExpandDirectories {
				folder := walkDirectoryTree(clean, activePath, opts.IncludeHidden)
				out.Folders = append(out.Folders, folder)
			} else {
				flat := walkDirectoryFlat(clean, activePath, opts.IncludeHidden)
				out.Items = append(out.Items, flat...)
			}
			continue
		}

		if IsLibraryBookkeeping(clean) {
			out.Skipped = append(out.Skipped, SkippedEntry{
				Raw:    clean,
				Reason: SkipBookkeeping,
				Detail: "library bookkeeping file",
			})
			continue
		}

		if *opts.ResolveURLs && strings.EqualFold(filepath.Ext(clean), ".webloc") {
			if targetURL := ExtractWeblocURL(clean); targetURL != "" {
				rawURLs = append(rawURLs, targetURL)
				continue
			}
		}

		out.Items = append(out.Items, buildFileParsedItem(clean))
	}

	if *opts.ResolveURLs {
		urls, referer := p.selectDropURLs(rawURLs, in.HTML, in.Referer, opts.MaxHTMLCandidates)
		for i, rawURL := range urls {
			if err := ctx.Err(); err != nil {
				return out, err
			}
			if p.urlResolver != nil && p.urlResolver.CanResolve(rawURL) {
				p.emitProgress("resolving", i+1, len(urls), urlProgressDetail(rawURL))
			}
			resolved, resolverID, err := p.resolveSingleURL(ctx, rawURL, referer, *opts.RecordSourceURL)
			if err != nil {
				out.Errors = append(out.Errors, EntryError{
					Raw:        rawURL,
					ResolverID: resolverID,
					Err:        err,
					Message:    err.Error(),
				})
				continue
			}
			out.Items = append(out.Items, resolved...)
		}
	}

	for _, mw := range p.middlewares {
		if mw == nil {
			continue
		}
		if err := ctx.Err(); err != nil {
			return out, err
		}
		if err := mw.Process(ctx, in, &out); err != nil {
			return out, err
		}
	}

	normalizeOutputItems(&out)

	if in.Destination != nil {
		out.ApplyDestination(*in.Destination)
	}

	return out, nil
}

func (p *Pipeline) mergeOptions(in ParseOptions) ParseOptions {
	base := p.defaultOpts.withDefaults()
	if in.ExpandDirectories != nil {
		base.ExpandDirectories = in.ExpandDirectories
	}
	if in.IncludeHidden {
		base.IncludeHidden = true
	}
	if in.RecordSourceURL != nil {
		base.RecordSourceURL = in.RecordSourceURL
	}
	if in.ResolveURLs != nil {
		base.ResolveURLs = in.ResolveURLs
	}
	if in.MaxHTMLCandidates > 0 {
		base.MaxHTMLCandidates = in.MaxHTMLCandidates
	}
	return base
}

func (p *Pipeline) selectDropURLs(rawURLs []string, htmlData []byte, explicitReferer string, maxHTML int) ([]string, string) {
	primary := NormalizeURLs(rawURLs)

	hasPluginMatch := false
	hasMediaURL := false
	if p.urlResolver != nil {
		for _, u := range primary {
			if p.urlResolver.CanResolve(u) {
				hasPluginMatch = true
				break
			}
		}
	}
	for _, u := range primary {
		if LooksLikeMediaURL(u) {
			hasMediaURL = true
			break
		}
	}

	referer := strings.TrimSpace(explicitReferer)
	var urls []string

	if len(htmlData) > 0 {
		media, page := extractMediaFromHTMLWithLimit("", htmlData, maxHTML)
		if referer == "" && page != "" {
			referer = page
		}
		if len(primary) == 0 || (!hasPluginMatch && !hasMediaURL) {
			if page != "" && p.urlResolver != nil && p.urlResolver.CanResolve(page) {
				urls = NormalizeURLs([]string{page})
			} else if htmlMedia := NormalizeURLs(media); len(htmlMedia) > 0 {
				urls = htmlMedia
			}
		}
	}

	if len(urls) == 0 {
		urls = primary
	}

	if referer == "" {
		for _, candidate := range urls {
			if !LooksLikeMediaURL(candidate) {
				referer = candidate
				break
			}
		}
	}
	return urls, referer
}

func (p *Pipeline) resolveSingleURL(ctx context.Context, rawURL, referer string, recordSourceURL bool) ([]ParsedItem, string, error) {
	var resolverID string
	var resolution *URLResolution

	if p.urlResolver != nil && p.urlResolver.CanResolve(rawURL) {
		res, id, err := p.urlResolver.Resolve(ctx, rawURL)
		if err != nil {
			return nil, id, err
		}
		resolution, resolverID = res, id
	}

	baseHeaders := map[string]string{}
	if referer != "" {
		baseHeaders["Referer"] = referer
	}
	if resolverID != "" && p.pluginHeaders != nil {
		baseHeaders = mergeStringMaps(baseHeaders, p.pluginHeaders(resolverID))
	}

	if resolution != nil && len(resolution.Items) > 0 {
		baseHeaders = mergeStringMaps(baseHeaders, resolution.Headers)
		folderName := strings.TrimSpace(resolution.FolderName)
		out := make([]ParsedItem, 0, len(resolution.Items))
		for _, entry := range resolution.Items {
			candidates := uniqueNonEmpty(append([]string{entry.URL}, entry.Candidates...))
			if len(candidates) == 0 {
				continue
			}
			itemHeaders := mergeStringMaps(baseHeaders, entry.Headers)
			meta := ItemMeta{
				Name:       firstNonEmpty(entry.Name, resolution.Name),
				Note:       firstNonEmpty(entry.Note, resolution.Note),
				Prompt:     firstNonEmpty(entry.Prompt, resolution.Prompt),
				Tags:       appendUniqueStrings(appendUniqueStrings(nil, resolution.Tags...), entry.Tags...),
				FolderName: folderName,
				Headers:    cloneStringMap(itemHeaders),
			}
			if recordSourceURL {
				meta.SourceURL = firstNonEmpty(entry.SourceURL, resolution.SourceURL, rawURL)
			} else {
				meta.SkipURL = true
			}
			if len(resolution.Extra) > 0 || len(entry.Extra) > 0 {
				meta = meta.MergedWith(ItemMeta{Extra: resolution.Extra})
				if len(entry.Extra) > 0 {
					if meta.Extra == nil {
						meta.Extra = make(map[string]any, len(entry.Extra))
					}
					for k, v := range entry.Extra {
						meta.Extra[k] = v
					}
				}
			}
			ext, kind := ClassifyExtensionAndMediaKind(candidates[0])
			out = append(out, ParsedItem{
				Kind:       KindURL,
				URL:        candidates[0],
				Candidates: candidates,
				Filename:   filenameFromURL(candidates[0]),
				Extension:  ext,
				MediaKind:  kind,
				ResolverID: resolverID,
				Meta:       meta,
			})
		}
		if len(out) == 0 {
			return nil, resolverID, errors.New("plugin returned no media URLs")
		}
		return out, resolverID, nil
	}

	candidates := []string{rawURL}
	meta := ItemMeta{
		Headers: cloneStringMap(baseHeaders),
	}
	if recordSourceURL {
		meta.SourceURL = rawURL
	} else {
		meta.SkipURL = true
	}

	if resolution != nil {
		candidates = uniqueNonEmpty(append([]string{resolution.URL}, resolution.Candidates...))
		if len(candidates) == 0 {
			return nil, resolverID, errors.New("plugin returned no media URL")
		}
		meta.Name = strings.TrimSpace(resolution.Name)
		meta.Note = strings.TrimSpace(resolution.Note)
		meta.Prompt = strings.TrimSpace(resolution.Prompt)
		meta.FolderName = strings.TrimSpace(resolution.FolderName)
		meta.Tags = appendUniqueStrings(nil, resolution.Tags...)
		meta.Headers = mergeStringMaps(meta.Headers, resolution.Headers)
		if len(resolution.Extra) > 0 {
			meta = meta.MergedWith(ItemMeta{Extra: resolution.Extra})
		}
		if recordSourceURL {
			meta.SourceURL = firstNonEmpty(resolution.SourceURL, rawURL)
		}
	}

	ext, kind := ClassifyExtensionAndMediaKind(candidates[0])
	return []ParsedItem{{
		Kind:       KindURL,
		URL:        candidates[0],
		Candidates: candidates,
		Filename:   filenameFromURL(candidates[0]),
		Extension:  ext,
		MediaKind:  kind,
		ResolverID: resolverID,
		Meta:       meta,
	}}, resolverID, nil
}

func buildFileParsedItem(path string) ParsedItem {
	filename := filepath.Base(path)
	ext, kind := ClassifyExtensionAndMediaKind(filename)
	name := strings.TrimSuffix(filename, filepath.Ext(filename))
	return ParsedItem{
		Kind:       KindFile,
		SourcePath: path,
		Filename:   filename,
		Extension:  ext,
		MediaKind:  kind,
		Meta: ItemMeta{
			Name: name,
		},
	}
}

func walkDirectoryTree(dirPath, activeLibPath string, includeHidden bool) ParsedFolder {
	folder := ParsedFolder{
		Name:       filepath.Base(dirPath),
		SourcePath: dirPath,
	}
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return folder
	}
	for _, entry := range entries {
		name := entry.Name()
		if !includeHidden && strings.HasPrefix(name, ".") {
			continue
		}
		fullPath := filepath.Join(dirPath, name)
		if activeLibPath != "" && PathIsWithin(activeLibPath, fullPath) {
			continue
		}
		if entry.IsDir() {
			folder.Children = append(folder.Children, walkDirectoryTree(fullPath, activeLibPath, includeHidden))
			continue
		}
		if IsLibraryBookkeeping(fullPath) {
			continue
		}
		folder.Items = append(folder.Items, buildFileParsedItem(fullPath))
	}
	return folder
}

func walkDirectoryFlat(dirPath, activeLibPath string, includeHidden bool) []ParsedItem {
	var items []ParsedItem
	_ = filepath.WalkDir(dirPath, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			if activeLibPath != "" && PathIsWithin(activeLibPath, path) {
				return filepath.SkipDir
			}
			if !includeHidden && path != dirPath && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !includeHidden && strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		if IsLibraryBookkeeping(path) || (activeLibPath != "" && PathIsWithin(activeLibPath, path)) {
			return nil
		}
		items = append(items, buildFileParsedItem(path))
		return nil
	})
	return items
}

func normalizeOutputItems(out *Output) {
	if out == nil {
		return
	}
	norm := func(it *ParsedItem) {
		if it.Kind == KindFile && it.Filename == "" && it.SourcePath != "" {
			it.Filename = filepath.Base(it.SourcePath)
		}
		if it.Kind == KindURL {
			if it.URL == "" && len(it.Candidates) > 0 {
				it.URL = it.Candidates[0]
			}
			if len(it.Candidates) == 0 && it.URL != "" {
				it.Candidates = []string{it.URL}
			}
			if it.Filename == "" && it.URL != "" {
				it.Filename = filenameFromURL(it.URL)
			}
		}
		if it.Extension == "" || it.MediaKind == "" {
			ref := it.Filename
			if ref == "" {
				ref = it.URL
			}
			ext, kind := ClassifyExtensionAndMediaKind(ref)
			if it.Extension == "" {
				it.Extension = ext
			}
			if it.MediaKind == "" {
				it.MediaKind = kind
			}
		}
		if it.Meta.Name == "" && it.Filename != "" {
			it.Meta.Name = strings.TrimSuffix(it.Filename, filepath.Ext(it.Filename))
		}
	}
	for i := range out.Items {
		norm(&out.Items[i])
	}
	var walk func(f *ParsedFolder)
	walk = func(f *ParsedFolder) {
		for i := range f.Items {
			norm(&f.Items[i])
		}
		for i := range f.Children {
			walk(&f.Children[i])
		}
	}
	for i := range out.Folders {
		walk(&out.Folders[i])
	}
}

func ExtractWeblocURL(path string) string {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return ""
	}
	if m := weblocXMLURLRe.FindSubmatch(data); len(m) >= 2 {
		if u := strings.TrimSpace(string(m[1])); IsHTTPURL(u) {
			return u
		}
	}
	if m := weblocRawURLRe.Find(data); len(m) > 0 {
		if u := strings.TrimSpace(string(m)); IsHTTPURL(u) {
			return u
		}
	}
	return ""
}

func urlProgressDetail(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if IsDataMediaURI(trimmed) {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return trimmed
	}
	if u.Host != "" {
		return u.Host
	}
	return trimmed
}

func filenameFromURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if IsDataMediaURI(trimmed) {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return ""
	}
	base := filepath.Base(u.Path)
	if base == "" || base == "." || base == "/" {
		return ""
	}
	return base
}

func uniqueNonEmpty(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		out = append(out, trimmed)
	}
	return out
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
