package ingest

import (
	"maps"
	"slices"
	"strings"
)

type ItemKind string

const (
	KindFile ItemKind = "file"
	KindURL  ItemKind = "url"
)

type DestinationKind string

const (
	DestRoot   DestinationKind = "root"
	DestFolder DestinationKind = "folder"
	DestPages  DestinationKind = "pages"
	DestTrash  DestinationKind = "trash"
	DestReject DestinationKind = "reject"
)

type Destination struct {
	Kind         DestinationKind `json:"kind"`
	FolderID     string          `json:"folderId,omitempty"`
	ParentItemID string          `json:"parentItemId,omitempty"`
	FlattenDirs  bool            `json:"flattenDirs,omitempty"`
	Meta         ItemMeta        `json:"meta,omitempty"`
}

func RootDestination() Destination {
	return Destination{Kind: DestRoot}
}

func FolderDestination(folderID string) Destination {
	folderID = strings.TrimSpace(folderID)
	if folderID == "" {
		return RootDestination()
	}
	return Destination{Kind: DestFolder, FolderID: folderID}
}

func PagesDestination(parentItemID string) Destination {
	parentItemID = strings.TrimSpace(parentItemID)
	if parentItemID == "" {
		return RejectDestination()
	}
	return Destination{Kind: DestPages, ParentItemID: parentItemID, FlattenDirs: true}
}

func TrashDestination() Destination {
	return Destination{Kind: DestTrash}
}

func RejectDestination() Destination {
	return Destination{Kind: DestReject}
}

func (d Destination) WithMeta(meta ItemMeta) Destination {
	d.Meta = d.Meta.MergedWith(meta)
	return d
}

func (d Destination) WithTags(tags ...string) Destination {
	d.Meta = d.Meta.MergedWith(ItemMeta{Tags: tags})
	return d
}

func (d Destination) WithFolderIDs(folderIDs ...string) Destination {
	d.Meta = d.Meta.MergedWith(ItemMeta{FolderIDs: folderIDs})
	return d
}

type ItemMeta struct {
	Name            string            `json:"name,omitempty"`
	SourceURL       string            `json:"sourceUrl,omitempty"`
	SkipURL         bool              `json:"skipUrl,omitempty"`
	Note            string            `json:"note,omitempty"`
	Prompt          string            `json:"prompt,omitempty"`
	Rating          int               `json:"rating,omitempty"`
	Tags            []string          `json:"tags,omitempty"`
	FolderIDs       []string          `json:"folderIds,omitempty"`
	FolderName      string            `json:"folderName,omitempty"`
	VariantParentID string            `json:"variantParentId,omitempty"`
	Headers         map[string]string `json:"headers,omitempty"`
	Extra           map[string]any    `json:"extra,omitempty"`
}

func (m ItemMeta) Clone() ItemMeta {
	out := m
	if len(m.Tags) > 0 {
		out.Tags = slices.Clone(m.Tags)
	}
	if len(m.FolderIDs) > 0 {
		out.FolderIDs = slices.Clone(m.FolderIDs)
	}
	if len(m.Headers) > 0 {
		out.Headers = maps.Clone(m.Headers)
	}
	if len(m.Extra) > 0 {
		out.Extra = maps.Clone(m.Extra)
	}
	return out
}

func (m ItemMeta) MergedWith(ext ItemMeta) ItemMeta {
	out := m.Clone()
	if out.Name == "" {
		out.Name = strings.TrimSpace(ext.Name)
	}
	if out.SourceURL == "" && !out.SkipURL {
		out.SourceURL = strings.TrimSpace(ext.SourceURL)
	}
	if ext.SkipURL && out.SourceURL == "" {
		out.SkipURL = true
	}
	if out.Note == "" {
		out.Note = strings.TrimSpace(ext.Note)
	}
	if out.Prompt == "" {
		out.Prompt = strings.TrimSpace(ext.Prompt)
	}
	if out.Rating <= 0 && ext.Rating > 0 {
		out.Rating = ext.Rating
	}
	if out.FolderName == "" {
		out.FolderName = strings.TrimSpace(ext.FolderName)
	}
	if out.VariantParentID == "" {
		out.VariantParentID = strings.TrimSpace(ext.VariantParentID)
	}
	out.Tags = appendUniqueStrings(out.Tags, ext.Tags...)
	out.FolderIDs = appendUniqueStrings(out.FolderIDs, ext.FolderIDs...)
	if len(ext.Headers) > 0 {
		if out.Headers == nil {
			out.Headers = make(map[string]string, len(ext.Headers))
		}
		for k, v := range ext.Headers {
			if strings.TrimSpace(k) != "" && strings.TrimSpace(v) != "" {
				if _, exists := out.Headers[k]; !exists {
					out.Headers[k] = v
				}
			}
		}
	}
	if len(ext.Extra) > 0 {
		if out.Extra == nil {
			out.Extra = make(map[string]any, len(ext.Extra))
		}
		for k, v := range ext.Extra {
			if _, exists := out.Extra[k]; !exists {
				out.Extra[k] = v
			}
		}
	}
	return out
}

type ParseOptions struct {
	ExpandDirectories *bool `json:"expandDirectories,omitempty"`
	IncludeHidden     bool  `json:"includeHidden,omitempty"`
	RecordSourceURL   *bool `json:"recordSourceUrl,omitempty"`
	ResolveURLs       *bool `json:"resolveUrls,omitempty"`
	MaxHTMLCandidates int   `json:"maxHtmlCandidates,omitempty"`
}

func BoolPtr(v bool) *bool { return &v }

func DefaultParseOptions() ParseOptions {
	return ParseOptions{
		ExpandDirectories: BoolPtr(true),
		RecordSourceURL:   BoolPtr(true),
		ResolveURLs:       BoolPtr(true),
		MaxHTMLCandidates: 16,
	}
}

func (o ParseOptions) withDefaults() ParseOptions {
	out := o
	if out.ExpandDirectories == nil {
		out.ExpandDirectories = BoolPtr(true)
	}
	if out.RecordSourceURL == nil {
		out.RecordSourceURL = BoolPtr(true)
	}
	if out.ResolveURLs == nil {
		out.ResolveURLs = BoolPtr(true)
	}
	if out.MaxHTMLCandidates <= 0 {
		out.MaxHTMLCandidates = 16
	}
	return out
}

type Input struct {
	URIs              []string     `json:"uris,omitempty"`
	Text              string       `json:"text,omitempty"`
	HTML              []byte       `json:"html,omitempty"`
	Referer           string       `json:"referer,omitempty"`
	InternalItemIDs   []string     `json:"internalItemIds,omitempty"`
	ActiveLibraryPath string       `json:"activeLibraryPath,omitempty"`
	Options           ParseOptions `json:"options,omitempty"`
	Destination       *Destination `json:"destination,omitempty"`
}

type ParsedItem struct {
	Kind       ItemKind `json:"kind"`
	SourcePath string   `json:"sourcePath,omitempty"`
	URL        string   `json:"url,omitempty"`
	Candidates []string `json:"candidates,omitempty"`
	Filename   string   `json:"filename,omitempty"`
	Extension  string   `json:"extension,omitempty"`
	MediaKind  string   `json:"mediaKind,omitempty"`
	ResolverID string   `json:"resolverId,omitempty"`
	Meta       ItemMeta `json:"meta,omitempty"`
}

type ParsedFolder struct {
	Name           string         `json:"name"`
	SourcePath     string         `json:"sourcePath,omitempty"`
	ParentFolderID string         `json:"parentFolderId,omitempty"`
	Items          []ParsedItem   `json:"items,omitempty"`
	Children       []ParsedFolder `json:"children,omitempty"`
	Meta           ItemMeta       `json:"meta,omitempty"`
}

type SkippedReason string

const (
	SkipEmpty       SkippedReason = "empty"
	SkipInvalid     SkippedReason = "invalid"
	SkipBookkeeping SkippedReason = "bookkeeping"
	SkipInternal    SkippedReason = "internal"
	SkipPolicy      SkippedReason = "policy"
)

type SkippedEntry struct {
	Raw    string        `json:"raw"`
	Reason SkippedReason `json:"reason"`
	Detail string        `json:"detail,omitempty"`
}

type EntryError struct {
	Raw        string `json:"raw"`
	ResolverID string `json:"resolverId,omitempty"`
	Err        error  `json:"-"`
	Message    string `json:"message"`
}

type Output struct {
	InternalIDs []string       `json:"internalIds,omitempty"`
	Items       []ParsedItem   `json:"items,omitempty"`
	Folders     []ParsedFolder `json:"folders,omitempty"`
	Skipped     []SkippedEntry `json:"skipped,omitempty"`
	Errors      []EntryError   `json:"errors,omitempty"`
	Destination Destination    `json:"destination"`
}

func (o Output) HasWork() bool {
	return len(o.InternalIDs) > 0 || len(o.Items) > 0 || len(o.Folders) > 0
}

func (o Output) ExternalItemCount() int {
	total := len(o.Items)
	var countFolder func(f ParsedFolder)
	countFolder = func(f ParsedFolder) {
		total += len(f.Items)
		for _, child := range f.Children {
			countFolder(child)
		}
	}
	for _, f := range o.Folders {
		countFolder(f)
	}
	return total
}

func (o *Output) ApplyDestination(dest Destination) {
	if o == nil {
		return
	}
	o.Destination = dest

	switch dest.Kind {
	case DestReject:
		for _, id := range o.InternalIDs {
			o.Skipped = append(o.Skipped, SkippedEntry{Raw: id, Reason: SkipPolicy, Detail: "destination rejected"})
		}
		for _, it := range o.Items {
			o.Skipped = append(o.Skipped, SkippedEntry{Raw: itemRawRef(it), Reason: SkipPolicy, Detail: "destination rejected"})
		}
		for _, f := range o.Folders {
			o.Skipped = append(o.Skipped, SkippedEntry{Raw: f.SourcePath, Reason: SkipPolicy, Detail: "destination rejected"})
		}
		o.InternalIDs = nil
		o.Items = nil
		o.Folders = nil
		return

	case DestTrash:
		for _, it := range o.Items {
			o.Skipped = append(o.Skipped, SkippedEntry{Raw: itemRawRef(it), Reason: SkipPolicy, Detail: "trash only accepts library items"})
		}
		for _, f := range o.Folders {
			o.Skipped = append(o.Skipped, SkippedEntry{Raw: f.SourcePath, Reason: SkipPolicy, Detail: "trash only accepts library items"})
		}
		o.Items = nil
		o.Folders = nil
		return
	}

	if dest.Kind == DestPages || dest.FlattenDirs {
		o.flattenFoldersIntoItems()
	}

	var applyFolder func(f *ParsedFolder, isRoot bool)
	applyFolder = func(f *ParsedFolder, isRoot bool) {
		if isRoot && dest.Kind == DestFolder && dest.FolderID != "" && f.ParentFolderID == "" {
			f.ParentFolderID = dest.FolderID
		}
		f.Meta = f.Meta.MergedWith(dest.Meta)
		for i := range f.Items {
			metaNoFolder := dest.Meta.Clone()
			metaNoFolder.FolderIDs = nil
			f.Items[i].Meta = f.Items[i].Meta.MergedWith(metaNoFolder)
		}
		for i := range f.Children {
			applyFolder(&f.Children[i], false)
		}
	}
	for i := range o.Folders {
		applyFolder(&o.Folders[i], true)
	}

	for i := range o.Items {
		o.Items[i].Meta = o.Items[i].Meta.MergedWith(dest.Meta)
		if dest.Kind == DestFolder && dest.FolderID != "" {
			o.Items[i].Meta.FolderIDs = appendUniqueStrings(o.Items[i].Meta.FolderIDs, dest.FolderID)
		}
		if dest.Kind == DestPages && dest.ParentItemID != "" {
			o.Items[i].Meta.VariantParentID = dest.ParentItemID
		}
	}
}

func (o *Output) flattenFoldersIntoItems() {
	if len(o.Folders) == 0 {
		return
	}
	var walk func(f ParsedFolder)
	walk = func(f ParsedFolder) {
		o.Items = append(o.Items, f.Items...)
		for _, child := range f.Children {
			walk(child)
		}
	}
	for _, f := range o.Folders {
		walk(f)
	}
	o.Folders = nil
}

func itemRawRef(it ParsedItem) string {
	if it.SourcePath != "" {
		return it.SourcePath
	}
	if it.URL != "" {
		return it.URL
	}
	return it.Filename
}

func appendUniqueStrings(dst []string, items ...string) []string {
	if len(items) == 0 {
		return dst
	}
	seen := make(map[string]bool, len(dst)+len(items))
	for _, s := range dst {
		if t := strings.TrimSpace(s); t != "" {
			seen[t] = true
		}
	}
	for _, s := range items {
		t := strings.TrimSpace(s)
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		dst = append(dst, t)
	}
	return dst
}
