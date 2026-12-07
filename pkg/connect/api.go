package connect

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// List returns one page for a filter, preferring POST /api/v1/query and
// falling back to GET /api/v1/items when only legacy filters are active.
func (c *Client) List(ctx context.Context, spec QuerySpec, sort string, offset, limit int) (ItemsPage, error) {
	if sort != SortAsc && sort != SortDesc {
		sort = SortDesc
	}
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = DefaultPageSize
	}
	probeErr := c.ProbeQuery(ctx)
	if probeErr == nil {
		page, err := c.Query(ctx, spec.String(), sort, offset, limit)
		if err == nil {
			return page, nil
		}
		if !IsUnsupported(err) {
			return page, err
		}
	} else if KindOf(probeErr) != KindUnsupported {
		return ItemsPage{}, probeErr
	}

	if missing := spec.Unsupported(); len(missing) > 0 {
		return ItemsPage{}, &APIError{
			Kind:    KindUnsupported,
			Message: "peer does not support these filters: " + strings.Join(missing, ", "),
		}
	}
	return c.LegacyItems(ctx, spec, offset, limit)
}

// Query executes POST /api/v1/query.
func (c *Client) Query(ctx context.Context, queryString, sort string, offset, limit int) (ItemsPage, error) {
	if limit > MaxQueryPage {
		limit = MaxQueryPage
	}
	if limit <= 0 {
		limit = DefaultPageSize
	}
	body := map[string]any{"query": queryString, "sort": sort, "offset": offset, "limit": limit}
	var page ItemsPage
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/query", nil, body, &page)
	if err != nil {
		if api, ok := err.(*APIError); ok && (api.Status == http.StatusNotFound || api.Status == http.StatusMethodNotAllowed) {
			c.setQuerySupport(false)
			api.Kind = KindUnsupported
		}
		return page, err
	}
	normalizePage(&page, offset, limit)
	return page, nil
}

// LegacyItems executes GET /api/v1/items with the filters it understands.
func (c *Client) LegacyItems(ctx context.Context, spec QuerySpec, offset, limit int) (ItemsPage, error) {
	if limit > MaxLegacyPage {
		limit = MaxLegacyPage
	}
	if limit <= 0 {
		limit = DefaultPageSize
	}
	params := spec.LegacyParams()
	params.Set("offset", strconv.Itoa(offset))
	params.Set("limit", strconv.Itoa(limit))
	var page ItemsPage
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/items", params, nil, &page)
	if err == nil {
		normalizePage(&page, offset, limit)
	}
	return page, err
}

func normalizePage(page *ItemsPage, offset, limit int) {
	if page.Items == nil {
		page.Items = []ItemSummary{}
	}
	if page.Offset == 0 {
		page.Offset = offset
	}
	if page.Limit == 0 {
		page.Limit = limit
	}
}

// Stats returns sidebar aggregates from the peer.
func (c *Client) Stats(ctx context.Context) (Stats, error) {
	var out Stats
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/stats", nil, nil, &out)
	if api, ok := err.(*APIError); ok && (api.Status == http.StatusNotFound || api.Status == http.StatusMethodNotAllowed) {
		api.Kind = KindUnsupported
	}
	return out, err
}

// Collection returns one page of a virtual collection (trash, untagged, uncategorized).
func (c *Client) Collection(ctx context.Context, name string, offset, limit int) (ItemsPage, error) {
	if limit > MaxQueryPage {
		limit = MaxQueryPage
	}
	if limit <= 0 {
		limit = DefaultPageSize
	}
	params := url.Values{}
	params.Set("name", name)
	params.Set("offset", strconv.Itoa(offset))
	params.Set("limit", strconv.Itoa(limit))
	var page ItemsPage
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/items/collection", params, nil, &page)
	if err == nil {
		normalizePage(&page, offset, limit)
	}
	return page, err
}

// EmptyTrash permanently deletes every item in the peer's trash.
func (c *Client) EmptyTrash(ctx context.Context) error {
	params := url.Values{}
	params.Set("name", CollectionTrash)
	return c.doJSON(ctx, http.MethodDelete, "/api/v1/items/collection", params, nil, nil)
}

// Item returns full metadata for one item.
func (c *Client) Item(ctx context.Context, id string) (ItemDetail, error) {
	var out ItemDetail
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/items/"+url.PathEscape(id), nil, nil, &out)
	return out, err
}

// Delete moves an item to the peer's trash.
func (c *Client) Delete(ctx context.Context, id string) error {
	err := c.doJSON(ctx, http.MethodDelete, "/api/v1/items/"+url.PathEscape(id), nil, nil, nil)
	if api, ok := err.(*APIError); ok {
		switch api.Status {
		case http.StatusNotFound:
			api.Kind = KindNotFound
		case http.StatusConflict:
			api.Kind = KindConflict
		case http.StatusServiceUnavailable:
			api.Kind = KindUnavailable
		}
	}
	return err
}

// Restore brings an item back from the peer's trash.
func (c *Client) Restore(ctx context.Context, id string) error {
	return c.doJSON(ctx, http.MethodPost, "/api/v1/items/"+url.PathEscape(id)+"/restore", nil, struct{}{}, nil)
}

// AddTag adds one tag to an item.
func (c *Client) AddTag(ctx context.Context, id, tag string) error {
	return c.doJSON(ctx, http.MethodPost, "/api/v1/items/"+url.PathEscape(id)+"/tags", nil, map[string]string{"tag": tag}, nil)
}

// AddFolder assigns an item to a folder.
func (c *Client) AddFolder(ctx context.Context, id, folderID string) error {
	return c.doJSON(ctx, http.MethodPost, "/api/v1/items/"+url.PathEscape(id)+"/folders", nil, map[string]string{"folderId": folderID}, nil)
}

// Tags returns the peer's tag taxonomy.
func (c *Client) Tags(ctx context.Context) ([]Tag, error) {
	var out []Tag
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/tags", nil, nil, &out)
	if out == nil {
		out = []Tag{}
	}
	return out, err
}

// Folders returns the peer's folder tree.
func (c *Client) Folders(ctx context.Context) ([]Folder, error) {
	var out []Folder
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/folders", nil, nil, &out)
	if out == nil {
		out = []Folder{}
	}
	return out, err
}

// Colors returns the peer's aggregated dominant colors.
func (c *Client) Colors(ctx context.Context) ([]string, error) {
	var out []string
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/colors", nil, nil, &out)
	if out == nil {
		out = []string{}
	}
	return out, err
}

// Libraries lists the peer's libraries and which is active.
func (c *Client) Libraries(ctx context.Context) ([]Library, error) {
	var out LibrariesResponse
	if err := c.doJSON(ctx, http.MethodGet, "/api/v1/libraries", nil, nil, &out); err != nil {
		return nil, err
	}
	if out.Libraries == nil {
		out.Libraries = []Library{}
	}
	return out.Libraries, nil
}

// SwitchLibrary changes the peer's active library.
func (c *Client) SwitchLibrary(ctx context.Context, req SwitchLibraryRequest) error {
	return c.doJSON(ctx, http.MethodPost, "/api/v1/libraries/switch", nil, req, nil)
}

// MediaURL resolves a relative media path against the origin and appends the token.
func (c *Client) MediaURL(path string) string {
	if path == "" {
		return ""
	}
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path
	}
	u, err := url.Parse(c.BaseURL() + path)
	if err != nil {
		return ""
	}
	q := u.Query()
	if token := c.Token(); token != "" {
		q.Set("token", token)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// ThumbURL returns the authenticated thumbnail URL for an item.
func (c *Client) ThumbURL(id string) string {
	return c.MediaURL("/api/v1/thumbs/" + url.PathEscape(id))
}

// OriginalURL returns the authenticated original file URL for an item.
func (c *Client) OriginalURL(id string) string {
	return c.MediaURL("/api/v1/originals/" + url.PathEscape(id))
}

// OpenOriginal opens a streaming response for an item's original file.
func (c *Client) OpenOriginal(ctx context.Context, id string) (*http.Response, error) {
	req, err := c.newRequest(ctx, http.MethodGet, "/api/v1/originals/"+url.PathEscape(id), nil, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, networkError(err)
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		defer resp.Body.Close()
		return nil, decodeError(resp)
	}
	return resp, nil
}

// Download copies an original file to dest atomically via a .part file.
func (c *Client) Download(ctx context.Context, id, dest string, progress func(loaded, total int64)) (int64, error) {
	resp, err := c.OpenOriginal(ctx, id)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return 0, err
	}
	tmp := dest + ".part"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	defer func() {
		_ = f.Close()
		_ = os.Remove(tmp)
	}()
	reader := io.Reader(resp.Body)
	if progress != nil {
		reader = &progressReader{r: resp.Body, total: resp.ContentLength, report: progress}
	}
	written, err := io.Copy(f, reader)
	if err != nil {
		return written, networkError(err)
	}
	if err := f.Sync(); err != nil {
		return written, err
	}
	if err := f.Close(); err != nil {
		return written, err
	}
	if err := os.Rename(tmp, dest); err != nil {
		return written, err
	}
	return written, nil
}

type progressReader struct {
	r      io.Reader
	total  int64
	loaded int64
	last   int64
	report func(int64, int64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.loaded += int64(n)
	if p.loaded-p.last >= 256<<10 || (err == io.EOF && p.loaded != p.last) {
		p.last = p.loaded
		p.report(p.loaded, p.total)
	}
	return n, err
}

// Upload streams one file as multipart field "file" to /api/v1/upload.
func (c *Client) Upload(ctx context.Context, filename string, r io.Reader, size int64) (UploadResult, error) {
	return c.UploadToFolder(ctx, filename, r, size, "")
}

// UploadToFolder streams one file to /api/v1/upload, optionally assigning it to folderID.
func (c *Client) UploadToFolder(ctx context.Context, filename string, r io.Reader, size int64, folderID string) (UploadResult, error) {
	var out UploadResult
	if size > 500<<20 {
		return out, &APIError{Kind: KindInvalid, Message: "file exceeds the 500 MB upload limit"}
	}
	base := c.BaseURL()
	if base == "" {
		return out, &APIError{Kind: KindInvalid, Message: "no peer address configured"}
	}
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	contentType := mw.FormDataContentType()
	go func() {
		var err error
		if folderID != "" {
			err = mw.WriteField("folderId", folderID)
		}
		var part io.Writer
		if err == nil {
			part, err = mw.CreateFormFile("file", filepath.Base(filename))
		}
		if err == nil {
			_, err = io.Copy(part, io.LimitReader(r, 500<<20))
		}
		if closeErr := mw.Close(); err == nil {
			err = closeErr
		}
		_ = pw.CloseWithError(err)
	}()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/v1/upload", pr)
	if err != nil {
		return out, err
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Accept", "application/json")
	if token := c.Token(); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return out, networkError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return out, decodeError(resp)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&out); err != nil {
		return out, &APIError{Status: resp.StatusCode, Kind: KindServer, Message: "invalid upload reply", Err: err}
	}
	return out, nil
}

// UploadFile opens path and uploads it.
func (c *Client) UploadFile(ctx context.Context, path string) (UploadResult, error) {
	return c.UploadFileToFolder(ctx, path, "")
}

// UploadFileToFolder opens path and uploads it, optionally assigning it to folderID.
func (c *Client) UploadFileToFolder(ctx context.Context, path, folderID string) (UploadResult, error) {
	f, err := os.Open(path)
	if err != nil {
		return UploadResult{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return UploadResult{}, err
	}
	return c.UploadToFolder(ctx, info.Name(), f, info.Size(), folderID)
}

// ShareText sends shared text or URLs to a peer.
func (c *Client) ShareText(ctx context.Context, text, subject, folderID string) (UploadResult, error) {
	var out UploadResult
	body := map[string]string{"text": text}
	if subject != "" {
		body["subject"] = subject
	}
	if folderID != "" {
		body["folderId"] = folderID
	}
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/share/text", nil, body, &out)
	return out, err
}

// BatchItemError describes one item failure in a batch operation.
type BatchItemError struct {
	ID  string
	Err error
}

// BatchResult summarizes per-item batch execution.
type BatchResult struct {
	Total     int
	Succeeded int
	Failures  []BatchItemError
}

// Summary formats a brief outcome summary.
func (r BatchResult) Summary(action string) string {
	if len(r.Failures) == 0 {
		return fmt.Sprintf("Succeeded %d (%s)", r.Succeeded, action)
	}
	return fmt.Sprintf("%s: %d succeeded, %d failed", action, r.Succeeded, len(r.Failures))
}
