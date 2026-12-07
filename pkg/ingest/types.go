// Package ingest implements Bowerbird's decoupled post-drop parsing pipeline.
//
// It accepts raw dropped payloads (URIs, local paths, remote URLs, text, HTML
// fragments, and internal item IDs), runs built-in classification and plugin
// middlewares/URL resolvers, and produces a normalized Output stamped with a
// storage Destination and extended ItemMeta. It does not touch SQLite or copy
// files into a library; callers commit the resulting Output to storage.
package ingest

import (
	"maps"
	"slices"
	"strings"
)

// ItemKind identifies whether a parsed external entry originates from a local
// filesystem path or a remote URL.
type ItemKind string

const (
	KindFile ItemKind = "file"
	KindURL  ItemKind = "url"
)

// DestinationKind describes how a drop target stores or routes parsed entries.
type DestinationKind string

const (
	// DestRoot stores external entries at the library root (not in a folder).
	DestRoot DestinationKind = "root"
	// DestFolder stores external entries and internal items into FolderID.
	DestFolder DestinationKind = "folder"
	// DestPages links internal items or imports external entries as pages
	// (variants) of ParentItemID.
	DestPages DestinationKind = "pages"
	// DestTrash moves internal items to the trash; external imports are skipped.
	DestTrash DestinationKind = "trash"
	// DestReject rejects all dropped entries (for example, while viewing Trash).
	DestReject DestinationKind = "reject"
)

// Destination declares where a drop landed and what extended metadata should
// be attached to every parsed output item.
type Destination struct {
	Kind         DestinationKind `json:"kind"`
	FolderID     string          `json:"folderId,omitempty"`
	ParentItemID string          `json:"parentItemId,omitempty"`
	// FlattenDirs instructs ApplyDestination to flatten parsed directory trees
	// into Output.Items (always enabled for DestPages).
	FlattenDirs bool     `json:"flattenDirs,omitempty"`
	Meta        ItemMeta `json:"meta,omitempty"`
}

// RootDestination returns a Destination targeting the library root.
func RootDestination() Destination {
	return Destination{Kind: DestRoot}
}

// FolderDestination returns a Destination targeting folderID (or root if empty).
func FolderDestination(folderID string) Destination {
	folderID = strings.TrimSpace(folderID)
	if folderID == "" {
		return RootDestination()
	}
	return Destination{Kind: DestFolder, FolderID: folderID}
}

// PagesDestination returns a Destination targeting the page/variant group of parentItemID.
func PagesDestination(parentItemID string) Destination {
	parentItemID = strings.TrimSpace(parentItemID)
	if parentItemID == "" {
		return RejectDestination()
	}
	return Destination{Kind: DestPages, ParentItemID: parentItemID, FlattenDirs: true}
}

// TrashDestination returns a Destination that moves dropped internal items to trash.
func TrashDestination() Destination {
	return Destination{Kind: DestTrash}
}

// RejectDestination returns a Destination that rejects dropped entries.
func RejectDestination() Destination {
	return Destination{Kind: DestReject}
}

// WithMeta returns a copy of d with extra metadata merged in.
func (d Destination) WithMeta(meta ItemMeta) Destination {
	d.Meta = d.Meta.MergedWith(meta)
	return d
}

// WithTags returns a copy of d with additional tags appended.
func (d Destination) WithTags(tags ...string) Destination {
	d.Meta = d.Meta.MergedWith(ItemMeta{Tags: tags})
	return d
}

// WithFolderIDs returns a copy of d with additional folder IDs appended.
func (d Destination) WithFolderIDs(folderIDs ...string) Destination {
	d.Meta = d.Meta.MergedWith(ItemMeta{FolderIDs: folderIDs})
	return d
}

// ItemMeta carries extended metadata produced by plugins, auto-parsers, and
// drop-target destination declarations.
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

// Clone returns a deep copy of m.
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

// MergedWith returns a copy of m extended with non-empty values from ext.
// Existing scalar fields on m take precedence; Tags, FolderIDs, Headers, and
// Extra are merged additively.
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

// ParseOptions controls how Input is normalized and parsed.
type ParseOptions struct {
	// ExpandDirectories walks dropped local directories into ParsedFolder trees.
	// Defaults to true.
	ExpandDirectories *bool `json:"expandDirectories,omitempty"`
	// IncludeHidden keeps dotfiles and dot-directories when walking folders.
	IncludeHidden bool `json:"includeHidden,omitempty"`
	// RecordSourceURL retains SourceURL metadata on URL-imported items.
	// Defaults to true.
	RecordSourceURL *bool `json:"recordSourceUrl,omitempty"`
	// ResolveURLs runs registered URLResolver plugins and HTML fallback.
	// Defaults to true.
	ResolveURLs *bool `json:"resolveUrls,omitempty"`
	// MaxHTMLCandidates limits the number of candidate media URLs extracted from
	// an HTML fragment. Defaults to 16.
	MaxHTMLCandidates int `json:"maxHtmlCandidates,omitempty"`
}

// BoolPtr returns a pointer to v for ParseOptions fields.
func BoolPtr(v bool) *bool { return &v }

// DefaultParseOptions returns the standard pipeline parsing options.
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

// Input represents a raw drop or import payload entering the ingest pipeline.
type Input struct {
	URIs              []string     `json:"uris,omitempty"`
	Text              string       `json:"text,omitempty"`
	HTML              []byte       `json:"html,omitempty"`
	Referer           string       `json:"referer,omitempty"`
	InternalItemIDs   []string     `json:"internalItemIds,omitempty"`
	ActiveLibraryPath string       `json:"activeLibraryPath,omitempty"`
	Options           ParseOptions `json:"options,omitempty"`
	// Destination is optional. When provided, Pipeline.Parse applies it to Output
	// after all parsers and plugin middlewares complete.
	Destination *Destination `json:"destination,omitempty"`
}

// ParsedItem represents one external file or resolved remote URL entry ready
// to be committed into a library.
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

// ParsedFolder represents a local directory tree discovered during parsing.
type ParsedFolder struct {
	Name           string         `json:"name"`
	SourcePath     string         `json:"sourcePath,omitempty"`
	ParentFolderID string         `json:"parentFolderId,omitempty"`
	Items          []ParsedItem   `json:"items,omitempty"`
	Children       []ParsedFolder `json:"children,omitempty"`
	Meta           ItemMeta       `json:"meta,omitempty"`
}

// SkippedReason explains why an input entry was excluded from Output.
type SkippedReason string

const (
	SkipEmpty       SkippedReason = "empty"
	SkipInvalid     SkippedReason = "invalid"
	SkipBookkeeping SkippedReason = "bookkeeping"
	SkipInternal    SkippedReason = "internal"
	SkipPolicy      SkippedReason = "policy"
)

// SkippedEntry records an ignored input entry and why it was skipped.
type SkippedEntry struct {
	Raw    string        `json:"raw"`
	Reason SkippedReason `json:"reason"`
	Detail string        `json:"detail,omitempty"`
}

// EntryError records a non-fatal per-entry parsing or plugin failure.
type EntryError struct {
	Raw        string `json:"raw"`
	ResolverID string `json:"resolverId,omitempty"`
	Err        error  `json:"-"`
	Message    string `json:"message"`
}

// Output is the structured result produced by Pipeline.Parse.
type Output struct {
	InternalIDs []string       `json:"internalIds,omitempty"`
	Items       []ParsedItem   `json:"items,omitempty"`
	Folders     []ParsedFolder `json:"folders,omitempty"`
	Skipped     []SkippedEntry `json:"skipped,omitempty"`
	Errors      []EntryError   `json:"errors,omitempty"`
	Destination Destination    `json:"destination"`
}

// HasWork reports whether Output contains any internal IDs, external items,
// or external folder trees to commit.
func (o Output) HasWork() bool {
	return len(o.InternalIDs) > 0 || len(o.Items) > 0 || len(o.Folders) > 0
}

// ExternalItemCount returns the total number of external items across Items and
// all nested Folders.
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

// ApplyDestination stamps dest onto Output and merges its storage location and
// extended metadata onto every parsed item and folder tree.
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
		// Only internal items can be dropped onto Trash.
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
			// Items inside a ParsedFolder belong to that created folder, so only
			// merge non-folder extended meta (tags, note, prompt, rating, extra).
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
