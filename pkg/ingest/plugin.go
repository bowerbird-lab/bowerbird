package ingest

import (
	"context"
	"maps"
	"strings"
)

// URLResolveItem describes one resolved media entry inside a multi-item URL
// resolution returned by a plugin.
type URLResolveItem struct {
	URL        string            `json:"url"`
	Candidates []string          `json:"candidates,omitempty"`
	SourceURL  string            `json:"sourceUrl,omitempty"`
	Name       string            `json:"name,omitempty"`
	Tags       []string          `json:"tags,omitempty"`
	Note       string            `json:"note,omitempty"`
	Prompt     string            `json:"prompt,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	Extra      map[string]any    `json:"extra,omitempty"`
}

// URLResolution describes media resolved from a dropped page/short URL by a
// resolver plugin.
type URLResolution struct {
	URL        string            `json:"url,omitempty"`
	Candidates []string          `json:"candidates,omitempty"`
	SourceURL  string            `json:"sourceUrl,omitempty"`
	Name       string            `json:"name,omitempty"`
	Tags       []string          `json:"tags,omitempty"`
	FolderName string            `json:"folderName,omitempty"`
	Note       string            `json:"note,omitempty"`
	Prompt     string            `json:"prompt,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	Extra      map[string]any    `json:"extra,omitempty"`
	Items      []URLResolveItem  `json:"items,omitempty"`
}

// URLResolver is the plugin interface used by Pipeline to claim and resolve
// dropped remote URLs into concrete media entries and metadata.
type URLResolver interface {
	CanResolve(rawURL string) bool
	Resolve(ctx context.Context, rawURL string) (*URLResolution, string, error)
}

// Middleware transforms or enriches Output between built-in parsing and final
// destination/metadata stamping. Plugins and custom auto-parsers implement this.
type Middleware interface {
	Name() string
	Process(ctx context.Context, in Input, out *Output) error
}

// MiddlewareFunc adapts a plain function into a Middleware.
type MiddlewareFunc struct {
	MiddlewareName string
	Fn             func(ctx context.Context, in Input, out *Output) error
}

// Name returns the middleware identifier.
func (m MiddlewareFunc) Name() string { return m.MiddlewareName }

// Process invokes Fn if non-nil.
func (m MiddlewareFunc) Process(ctx context.Context, in Input, out *Output) error {
	if m.Fn == nil {
		return nil
	}
	return m.Fn(ctx, in, out)
}

// NewItemMiddleware wraps a per-item parser/enricher function into a Middleware
// that visits both top-level Items and all items nested inside Folders.
func NewItemMiddleware(name string, fn func(ctx context.Context, item *ParsedItem) error) Middleware {
	return MiddlewareFunc{
		MiddlewareName: name,
		Fn: func(ctx context.Context, _ Input, out *Output) error {
			if fn == nil || out == nil {
				return nil
			}
			for i := range out.Items {
				if err := fn(ctx, &out.Items[i]); err != nil {
					return err
				}
			}
			var visitFolder func(f *ParsedFolder) error
			visitFolder = func(f *ParsedFolder) error {
				for i := range f.Items {
					if err := fn(ctx, &f.Items[i]); err != nil {
						return err
					}
				}
				for i := range f.Children {
					if err := visitFolder(&f.Children[i]); err != nil {
						return err
					}
				}
				return nil
			}
			for i := range out.Folders {
				if err := visitFolder(&out.Folders[i]); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

func cloneStringMap(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		if strings.TrimSpace(k) != "" && strings.TrimSpace(v) != "" {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func mergeStringMaps(base, override map[string]string) map[string]string {
	if len(base) == 0 && len(override) == 0 {
		return nil
	}
	out := maps.Clone(base)
	if out == nil {
		out = make(map[string]string, len(override))
	}
	for k, v := range override {
		if strings.TrimSpace(k) != "" && strings.TrimSpace(v) != "" {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
