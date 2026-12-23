package toolchain

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// makePayload 构造一段可预测的字节。
func makePayload(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i * 7)
	}
	return b
}

// rangeServer 提供一个支持 Range 的静态文件服务。
func rangeServer(t *testing.T, payload []byte) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
			w.Header().Set("Accept-Ranges", "bytes")
			return
		}
		w.Header().Set("Accept-Ranges", "bytes")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(payload))
	}))
}

func TestDownloadChunked(t *testing.T) {
	payload := makePayload(2*chunkSize + 123) // 跨多个分块
	sum := sha256.Sum256(payload)
	hash := hex.EncodeToString(sum[:])

	srv := rangeServer(t, payload)
	defer srv.Close()

	dst := filepath.Join(t.TempDir(), "toolchain.zip")
	a := Archive{Version: "test", URLs: []string{srv.URL}, SHA256: hash}

	if err := Download(context.Background(), a, dst, srv.Client()); err != nil {
		t.Fatalf("Download 失败: %v", err)
	}

	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("读取下载结果失败: %v", err)
	}
	if len(got) != len(payload) {
		t.Fatalf("长度不对: %d != %d", len(got), len(payload))
	}
	for i := range payload {
		if got[i] != payload[i] {
			t.Fatalf("第 %d 字节不对", i)
		}
	}
	// 临时文件应已 rename 掉
	if _, err := os.Stat(dst + ".tmp"); !os.IsNotExist(err) {
		t.Fatal(".tmp 应已被清理")
	}
}

func TestDownloadRejectsBadHash(t *testing.T) {
	payload := makePayload(1024)
	srv := rangeServer(t, payload)
	defer srv.Close()

	dst := filepath.Join(t.TempDir(), "toolchain.zip")
	a := Archive{URLs: []string{srv.URL}, SHA256: "deadbeef"}

	err := Download(context.Background(), a, dst, srv.Client())
	if err == nil {
		t.Fatal("哈希不匹配应报错")
	}
	if _, statErr := os.Stat(dst); !os.IsNotExist(statErr) {
		t.Fatal("校验失败不应留下目标文件")
	}
}

func TestDownloadFailsClosedWithoutHash(t *testing.T) {
	a := Archive{URLs: []string{"http://example.invalid/x"}}
	if err := Download(context.Background(), a, filepath.Join(t.TempDir(), "x"), nil); err == nil {
		t.Fatal("未内置哈希时应拒绝下载")
	}
}

func TestDownloadFallbackSource(t *testing.T) {
	payload := makePayload(4096)
	sum := sha256.Sum256(payload)
	hash := hex.EncodeToString(sum[:])

	srv := rangeServer(t, payload)
	defer srv.Close()

	// 第一个源不可达，应自动退到第二个。
	dst := filepath.Join(t.TempDir(), "toolchain.zip")
	a := Archive{URLs: []string{"http://127.0.0.1:1/nope", srv.URL}, SHA256: hash}
	if err := Download(context.Background(), a, dst, srv.Client()); err != nil {
		t.Fatalf("应回退到可用源: %v", err)
	}
}
