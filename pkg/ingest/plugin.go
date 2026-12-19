package ingest

import (
	"context"
	"maps"
	"strings"
)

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

type URLResolver interface {
	CanResolve(rawURL string) bool
	Resolve(ctx context.Context, rawURL string) (*URLResolution, string, error)
}

type Middleware interface {
	Name() string
	Process(ctx context.Context, in Input, out *Output) error
}

type MiddlewareFunc struct {
	MiddlewareName string
	Fn             func(ctx context.Context, in Input, out *Output) error
}

func (m MiddlewareFunc) Name() string { return m.MiddlewareName }

func (m MiddlewareFunc) Process(ctx context.Context, in Input, out *Output) error {
	if m.Fn == nil {
		return nil
	}
	return m.Fn(ctx, in, out)
}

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
