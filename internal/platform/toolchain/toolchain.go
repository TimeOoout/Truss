// Package toolchain 负责按需获取 Go 工具链。
//
// 这是全项目最高风险的环节：下载的是**可执行文件**。因此三条底线：
//   - 哈希内置在本包里，不从下载源取（否则源被换掉时哈希一起被换）；
//   - 先写 .tmp，校验通过再 rename（半截文件不会留在磁盘上）；
//   - 分块下载 + 单块重试，弱网下不必整包重来。
//
// 本文件（toolchain.go）：工具链下载器：分块并发、校验、原子落盘。
//
// truss: v1.0.9-beta.5
package toolchain

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

// chunkSize 是单个分块大小。太小会放大请求开销，太大则单块重试代价高。
const chunkSize = 4 << 20

// Archive 描述一个平台上的工具链压缩包。
type Archive struct {
	Version string
	GOOS    string
	GOARCH  string

	// URLs 按优先级排列（官方 → 镜像）。每个源都必须匹配同一个 SHA256。
	URLs []string

	// SHA256 是**内置**的校验值。为空表示还没有收录，Ensure 会拒绝下载。
	SHA256 string
}

// ErrNotPinned 表示该平台的工具链哈希尚未内置。
var ErrNotPinned = errors.New("toolchain: 该平台的工具链哈希未内置，拒绝下载")

// Download 下载并校验一个压缩包到 dst。
const maxToolchainDownload = 512 << 20 // 512 MiB：工具链下载上限，防恶意 Content-Length 造成稀疏文件/海量 goroutine

func Download(ctx context.Context, a Archive, dst string, client *http.Client) error {
	if a.SHA256 == "" {
		return ErrNotPinned
	}
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Minute}
	}

	var lastErr error
	for _, u := range a.URLs {
		if err := download(ctx, client, u, dst, a.SHA256); err != nil {
			lastErr = fmt.Errorf("%s: %w", u, err)
			continue
		}
		return nil
	}
	if lastErr == nil {
		lastErr = errors.New("没有可用的下载地址")
	}
	return fmt.Errorf("toolchain: 全部下载源失败: %w", lastErr)
}

func download(ctx context.Context, client *http.Client, url, dst, wantHash string) error {
	tmp := dst + ".tmp"
	_ = os.Remove(tmp)

	// 先建好目录：single/chunked 会直接 os.Create(tmp)，
	// 目录不存在时全新环境下首次下载必然失败（CR-066）。
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}

	size, ranged, perr := probe(ctx, client, url)
	if perr != nil || size <= 0 || !ranged {
		// HEAD 不支持/被拒（如 405）或不支持分段：退化单流，single 内部仍有 512 MiB 上限。
		if err := single(ctx, client, url, tmp); err != nil {
			return err
		}
	} else if err := chunked(ctx, client, url, tmp, size); err != nil {
		return err
	}

	if err := verify(tmp, wantHash); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// probe 用 HEAD 拿长度与是否支持 Range。
func probe(ctx context.Context, client *http.Client, url string) (int64, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
	if err != nil {
		return 0, false, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0, false, fmt.Errorf("HEAD 状态码 %d", resp.StatusCode)
	}
	size, err := strconv.ParseInt(resp.Header.Get("Content-Length"), 10, 64)
	if err != nil || size <= 0 || size > maxToolchainDownload {
		return 0, false, fmt.Errorf("Content-Length 非法或超过上限 %d: %q", maxToolchainDownload, resp.Header.Get("Content-Length"))
	}
	return size, resp.Header.Get("Accept-Ranges") == "bytes", nil
}

// single 单流下载。
func single(ctx context.Context, client *http.Client, url, tmp string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("状态码 %d", resp.StatusCode)
	}

	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	defer f.Close()
	n, err := io.Copy(f, io.LimitReader(resp.Body, maxToolchainDownload+1))
	if err != nil {
		return err
	}
	if n > maxToolchainDownload {
		return fmt.Errorf("下载超过上限 %d 字节", maxToolchainDownload)
	}
	return nil
}

// chunked 分块并发下载，每块独立重试。
func chunked(ctx context.Context, client *http.Client, url, tmp string, size int64) error {
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := f.Truncate(size); err != nil {
		return err
	}

	type piece struct{ start, end int64 }
	var pieces []piece
	for start := int64(0); start < size; start += chunkSize {
		end := start + chunkSize - 1
		if end >= size {
			end = size - 1
		}
		pieces = append(pieces, piece{start, end})
	}

	errs := make([]error, len(pieces))
	var wg sync.WaitGroup
	for i, p := range pieces {
		wg.Add(1)
		go func(i int, p piece) {
			defer wg.Done()
			errs[i] = fetchRange(ctx, client, url, f, p.start, p.end)
		}(i, p)
	}
	wg.Wait()
	return errors.Join(errs...)
}

// fetchRange 下载一个区间并写入文件对应偏移，失败重试三次。
func fetchRange(ctx context.Context, client *http.Client, url string, f *os.File, start, end int64) error {
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))

		resp, err := client.Do(req)
		if err != nil {
			last = err
			continue
		}
		if resp.StatusCode != http.StatusPartialContent {
			_ = resp.Body.Close()
			last = fmt.Errorf("期望 206，实际 %d", resp.StatusCode)
			continue
		}

		buf := make([]byte, end-start+1)
		_, err = io.ReadFull(resp.Body, buf)
		_ = resp.Body.Close()
		if err != nil {
			last = err
			continue
		}
		if _, err := f.WriteAt(buf, start); err != nil {
			return err
		}
		return nil
	}
	return fmt.Errorf("区间 %d-%d 下载失败: %w", start, end, last)
}

// verify 校验文件哈希。
func verify(path, want string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if !equalFold(got, want) {
		return fmt.Errorf("toolchain: 哈希不匹配: 期望 %s，实际 %s", want, got)
	}
	return nil
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if 'A' <= ca && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if 'A' <= cb && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}
