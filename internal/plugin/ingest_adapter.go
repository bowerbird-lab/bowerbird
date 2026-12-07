package plugin

import (
	"context"
	"strings"

	"bowerbird/pkg/ingest"
)

// IngestResolver adapts Host into an ingest.URLResolver for the post-drop
// parsing pipeline.
type IngestResolver struct {
	Host *Host
}

// AsIngestResolver returns an ingest.URLResolver backed by h, or nil when h is nil.
func (h *Host) AsIngestResolver() ingest.URLResolver {
	if h == nil {
		return nil
	}
	return IngestResolver{Host: h}
}

// CanResolve reports whether an enabled plugin claims rawURL.
func (r IngestResolver) CanResolve(rawURL string) bool {
	if r.Host == nil {
		return false
	}
	return r.Host.CanResolve(rawURL)
}

// Resolve runs the matching plugin's resolveUrl hook and translates its output
// into ingest.URLResolution.
func (r IngestResolver) Resolve(ctx context.Context, rawURL string) (*ingest.URLResolution, string, error) {
	if r.Host == nil {
		return nil, "", ErrNoURLResolver
	}
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
	}
	res, pluginID, err := r.Host.Resolve(rawURL)
	if err != nil || res == nil {
		return nil, pluginID, err
	}
	out := &ingest.URLResolution{
		URL:        res.URL,
		Candidates: append([]string(nil), res.Candidates...),
		SourceURL:  res.SourceURL,
		Name:       res.Name,
		Tags:       append([]string(nil), res.Tags...),
		FolderName: res.FolderName,
	}
	if len(res.Items) > 0 {
		out.Items = make([]ingest.URLResolveItem, 0, len(res.Items))
		for _, item := range res.Items {
			out.Items = append(out.Items, ingest.URLResolveItem{
				URL:        item.URL,
				Candidates: append([]string(nil), item.Candidates...),
				SourceURL:  item.SourceURL,
				Name:       item.Name,
				Tags:       append([]string(nil), item.Tags...),
			})
		}
	}
	return out, pluginID, nil
}

// IngestPluginHeaders returns saved plugin headers (such as Cookie) for pluginID.
func (h *Host) IngestPluginHeaders(pluginID string) map[string]string {
	if h == nil || strings.TrimSpace(pluginID) == "" {
		return nil
	}
	p, ok := h.Get(pluginID)
	if !ok || p.Settings == nil {
		return nil
	}
	cookie := strings.TrimSpace(p.Settings["cookie"])
	if cookie == "" {
		return nil
	}
	return map[string]string{"Cookie": cookie}
}
