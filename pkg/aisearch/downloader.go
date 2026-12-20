package aisearch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	DefaultModelID       = "BAAI/BGE-VL-base"
	DefaultMirrorBaseURL = "https://huggingface.co"
	HFChinaMirrorBaseURL = "https://hf-mirror.com"

	parallelThresholdBytes = 8 << 20
	parallelChunkBytes     = 4 << 20
	parallelWorkers        = 6
)

type ModelFileSpec struct {
	Name         string
	ExpectedSize int64
}

var BGEVLBaseFiles = []ModelFileSpec{
	{Name: "config.json", ExpectedSize: 4175},
	{Name: "preprocessor_config.json", ExpectedSize: 316},
	{Name: "vocab.json", ExpectedSize: 1158777},
	{Name: "merges.txt", ExpectedSize: 524619},
	{Name: "model.safetensors", ExpectedSize: 299289098},
}

type DownloadProgress struct {
	CurrentFile     string
	DownloadedBytes int64
	TotalBytes      int64
	CompletedFiles  int
	TotalFiles      int
}

func ModelFilesReady(modelDir string) (bool, int64) {
	return ModelSpecFilesReady(DefaultModelSpec(), modelDir)
}

func ModelSpecFilesReady(spec ModelSpec, modelDir string) (bool, int64) {
	if len(spec.Files) == 0 {
		return false, 0
	}
	var total int64
	for _, f := range spec.Files {
		info, err := os.Stat(filepath.Join(modelDir, f.Name))
		if err != nil || info.IsDir() || info.Size() <= 0 {
			return false, 0
		}
		total += info.Size()
	}
	return true, total
}

func ExpectedTotalModelBytes() int64 {
	return ExpectedModelBytes(DefaultModelSpec())
}

func ExpectedModelBytes(spec ModelSpec) int64 {
	var total int64
	for _, f := range spec.Files {
		total += f.ExpectedSize
	}
	return total
}

func NormalizeMirrorBaseURL(raw string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	switch strings.ToLower(trimmed) {
	case "", "huggingface", "default", "hf":
		return DefaultMirrorBaseURL
	case "hf-mirror", "mirror", "cn":
		return HFChinaMirrorBaseURL
	default:
		if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
			return trimmed
		}
		return DefaultMirrorBaseURL
	}
}

func DownloadBGEVLBase(
	ctx context.Context,
	client *http.Client,
	modelDir string,
	mirrorBaseURL string,
	onProgress func(DownloadProgress),
) error {
	return DownloadModel(ctx, client, DefaultModelSpec(), modelDir, mirrorBaseURL, onProgress)
}

func DownloadModel(
	ctx context.Context,
	client *http.Client,
	spec ModelSpec,
	modelDir string,
	mirrorBaseURL string,
	onProgress func(DownloadProgress),
) error {
	if client == nil {
		client = http.DefaultClient
	}
	if err := os.MkdirAll(modelDir, 0o755); err != nil {
		return fmt.Errorf("create model dir: %w", err)
	}
	baseURL := NormalizeMirrorBaseURL(mirrorBaseURL)
	repoID := spec.RepoID
	if repoID == "" {
		repoID = spec.ID
	}

	var totalExpected int64
	var completedBytes int64
	for _, f := range spec.Files {
		totalExpected += f.ExpectedSize
	}

	for idx, fSpec := range spec.Files {
		destPath := filepath.Join(modelDir, fSpec.Name)
		if info, err := os.Stat(destPath); err == nil && !info.IsDir() && info.Size() > 0 {
			if fSpec.ExpectedSize < parallelThresholdBytes || info.Size() == fSpec.ExpectedSize {
				completedBytes += info.Size()
				if onProgress != nil {
					onProgress(DownloadProgress{
						CurrentFile:     fSpec.Name,
						DownloadedBytes: completedBytes,
						TotalBytes:      totalExpected,
						CompletedFiles:  idx + 1,
						TotalFiles:      len(spec.Files),
					})
				}
				continue
			}
		}

		fileURL := fmt.Sprintf("%s/%s/resolve/main/%s", baseURL, repoID, fSpec.Name)
		report := func(fileDone, fileTotal int64) {
			if onProgress != nil {
				tot := totalExpected
				if fileTotal > 0 {
					tot = totalExpected - fSpec.ExpectedSize + fileTotal
				}
				onProgress(DownloadProgress{
					CurrentFile:     fSpec.Name,
					DownloadedBytes: completedBytes + fileDone,
					TotalBytes:      tot,
					CompletedFiles:  idx,
					TotalFiles:      len(spec.Files),
				})
			}
		}

		var err error
		if fSpec.ExpectedSize >= parallelThresholdBytes {
			err = downloadFileParallelOrFallback(ctx, client, fileURL, destPath, report)
		} else {
			err = downloadSingleFile(ctx, client, fileURL, destPath, report)
		}
		if err != nil {
			return fmt.Errorf("download %s: %w", fSpec.Name, err)
		}
		if info, err := os.Stat(destPath); err == nil {
			completedBytes += info.Size()
		}
		if onProgress != nil {
			onProgress(DownloadProgress{
				CurrentFile:     fSpec.Name,
				DownloadedBytes: completedBytes,
				TotalBytes:      totalExpected,
				CompletedFiles:  idx + 1,
				TotalFiles:      len(spec.Files),
			})
		}
	}
	return nil
}

type parallelRangeState struct {
	TotalSize int64  `json:"totalSize"`
	ChunkSize int64  `json:"chunkSize"`
	Completed []bool `json:"completed"`
}

func probeRangeSupport(ctx context.Context, client *http.Client, rawURL string) (int64, string, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, "", false
	}
	req.Header.Set("User-Agent", "Bowerbird-AI-Search/1.0")
	req.Header.Set("Range", "bytes=0-0")
	resp, err := client.Do(req)
	if err != nil {
		return 0, "", false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusPartialContent {
		return 0, "", false
	}
	cr := resp.Header.Get("Content-Range")
	slash := strings.LastIndex(cr, "/")
	if slash < 0 {
		return 0, "", false
	}
	total, err := strconv.ParseInt(strings.TrimSpace(cr[slash+1:]), 10, 64)
	if err != nil || total < parallelThresholdBytes {
		return 0, "", false
	}
	finalURL := rawURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	return total, finalURL, true
}

func downloadFileParallelOrFallback(
	ctx context.Context,
	client *http.Client,
	rawURL string,
	destPath string,
	onProgress func(done, total int64),
) error {
	totalSize, resolvedURL, ok := probeRangeSupport(ctx, client, rawURL)
	if !ok {
		return downloadSingleFile(ctx, client, rawURL, destPath, onProgress)
	}

	partPath := destPath + ".part"
	statePath := partPath + ".ranges"
	numChunks := int((totalSize + parallelChunkBytes - 1) / parallelChunkBytes)

	state := parallelRangeState{
		TotalSize: totalSize,
		ChunkSize: parallelChunkBytes,
		Completed: make([]bool, numChunks),
	}
	if rawState, err := os.ReadFile(statePath); err == nil {
		var saved parallelRangeState
		if json.Unmarshal(rawState, &saved) == nil &&
			saved.TotalSize == totalSize &&
			saved.ChunkSize == parallelChunkBytes &&
			len(saved.Completed) == numChunks {
			if info, sErr := os.Stat(partPath); sErr == nil && info.Size() == totalSize {
				state = saved
			}
		}
	}

	f, err := os.OpenFile(partPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	if info, sErr := f.Stat(); sErr != nil || info.Size() != totalSize {
		if err := f.Truncate(totalSize); err != nil {
			_ = f.Close()
			return err
		}
		state.Completed = make([]bool, numChunks)
	}

	var doneBytes atomic.Int64
	pending := make([]int, 0, numChunks)
	for i := 0; i < numChunks; i++ {
		cStart := int64(i) * parallelChunkBytes
		cEnd := min(cStart+parallelChunkBytes, totalSize)
		if state.Completed[i] {
			doneBytes.Add(cEnd - cStart)
		} else {
			pending = append(pending, i)
		}
	}
	if onProgress != nil {
		onProgress(doneBytes.Load(), totalSize)
	}

	if len(pending) > 0 {
		runCtx, cancel := context.WithCancel(ctx)
		defer cancel()

		jobs := make(chan int, len(pending))
		for _, idx := range pending {
			jobs <- idx
		}
		close(jobs)

		var stateMu sync.Mutex
		var reportMu sync.Mutex
		lastReport := time.Now()
		var firstErr error
		var errOnce sync.Once

		saveStateLocked := func() {
			if b, mErr := json.Marshal(state); mErr == nil {
				_ = os.WriteFile(statePath, b, 0o644)
			}
		}

		workers := min(parallelWorkers, len(pending))
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				buf := make([]byte, 128*1024)
				for chunkIdx := range jobs {
					if runCtx.Err() != nil {
						return
					}
					cStart := int64(chunkIdx) * parallelChunkBytes
					cEnd := min(cStart+parallelChunkBytes, totalSize) - 1
					expected := cEnd - cStart + 1

					var chunkErr error
					for attempt := 0; attempt < 3; attempt++ {
						if attempt > 0 {
							select {
							case <-runCtx.Done():
								return
							case <-time.After(time.Duration(attempt) * 500 * time.Millisecond):
							}
						}
						targetURL := resolvedURL
						if attempt >= 2 {
							targetURL = rawURL
						}
						var attemptWritten int64
						chunkErr = downloadChunkToFile(runCtx, client, targetURL, f, cStart, cEnd, buf, func(n int64) {
							attemptWritten += n
							cur := doneBytes.Add(n)
							if onProgress != nil {
								reportMu.Lock()
								if time.Since(lastReport) >= 150*time.Millisecond {
									lastReport = time.Now()
									reportMu.Unlock()
									onProgress(cur, totalSize)
								} else {
									reportMu.Unlock()
								}
							}
						})
						if chunkErr == nil {
							break
						}
						if attemptWritten > 0 {
							doneBytes.Add(-attemptWritten)
						}
						if errors.Is(chunkErr, context.Canceled) {
							break
						}
					}
					if chunkErr != nil {
						errOnce.Do(func() {
							firstErr = chunkErr
							cancel()
						})
						return
					}
					_ = expected
					stateMu.Lock()
					state.Completed[chunkIdx] = true
					saveStateLocked()
					stateMu.Unlock()
				}
			}()
		}
		wg.Wait()
		if firstErr != nil {
			_ = f.Close()
			return firstErr
		}
		if err := ctx.Err(); err != nil {
			_ = f.Close()
			return err
		}
	}

	if err := f.Close(); err != nil {
		return err
	}
	_ = os.Remove(statePath)
	if err := os.Rename(partPath, destPath); err != nil {
		return err
	}
	if onProgress != nil {
		onProgress(totalSize, totalSize)
	}
	return nil
}

func downloadChunkToFile(
	ctx context.Context,
	client *http.Client,
	rawURL string,
	f *os.File,
	start int64,
	end int64,
	buf []byte,
	onBytes func(int64),
) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Bowerbird-AI-Search/1.0")
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusPartialContent {
		return fmt.Errorf("unexpected range HTTP %d", resp.StatusCode)
	}

	offset := start
	expected := end - start + 1
	var totalRead int64
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if totalRead+int64(n) > expected {
				n = int(expected - totalRead)
			}
			if n > 0 {
				if _, wErr := f.WriteAt(buf[:n], offset); wErr != nil {
					return wErr
				}
				offset += int64(n)
				totalRead += int64(n)
				if onBytes != nil {
					onBytes(int64(n))
				}
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return readErr
		}
		if totalRead >= expected {
			break
		}
	}
	if totalRead != expected {
		return fmt.Errorf("short chunk read: got %d, want %d", totalRead, expected)
	}
	return nil
}

func downloadSingleFile(
	ctx context.Context,
	client *http.Client,
	rawURL string,
	destPath string,
	onProgress func(done, total int64),
) error {
	partPath := destPath + ".part"
	var existing int64
	if info, err := os.Stat(partPath); err == nil && !info.IsDir() && info.Size() > 0 {
		existing = info.Size()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Bowerbird-AI-Search/1.0")
	if existing > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", existing))
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	var startOffset int64
	var total int64
	switch resp.StatusCode {
	case http.StatusPartialContent:
		flags = os.O_CREATE | os.O_WRONLY | os.O_APPEND
		startOffset = existing
		if resp.ContentLength > 0 {
			total = existing + resp.ContentLength
		}
	case http.StatusOK:
		startOffset = 0
		total = resp.ContentLength
	case http.StatusRequestedRangeNotSatisfiable:
		_ = os.Remove(partPath)
		return downloadSingleFile(ctx, client, rawURL, destPath, onProgress)
	default:
		return fmt.Errorf("HTTP %d from %s", resp.StatusCode, rawURL)
	}

	f, err := os.OpenFile(partPath, flags, 0o644)
	if err != nil {
		return err
	}

	buf := make([]byte, 256*1024)
	written := startOffset
	var lastReported int64
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := f.Write(buf[:n]); wErr != nil {
				_ = f.Close()
				return wErr
			}
			written += int64(n)
			if onProgress != nil && (written-lastReported >= 256*1024 || readErr == io.EOF) {
				lastReported = written
				onProgress(written, total)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			_ = f.Close()
			return readErr
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(partPath, destPath); err != nil {
		return err
	}
	if onProgress != nil {
		onProgress(written, total)
	}
	return nil
}

func DeleteModelFiles(modelDir string) error {
	return DeleteModelSpecFiles(DefaultModelSpec(), modelDir)
}

func DeleteModelSpecFiles(spec ModelSpec, modelDir string) error {
	if strings.TrimSpace(modelDir) == "" {
		return nil
	}
	var firstErr error
	for _, fSpec := range spec.Files {
		for _, p := range []string{
			filepath.Join(modelDir, fSpec.Name),
			filepath.Join(modelDir, fSpec.Name+".part"),
			filepath.Join(modelDir, fSpec.Name+".part.ranges"),
		} {
			if err := os.Remove(p); err != nil && !os.IsNotExist(err) && firstErr == nil {
				firstErr = err
			}
		}
	}
	_ = os.Remove(modelDir)
	return firstErr
}
