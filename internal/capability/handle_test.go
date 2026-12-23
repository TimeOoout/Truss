// 本文件（handle_test.go）：capability.Host 句柄式打开、分块读、单插件配额与不整文件进内存的测试。
package capability

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// TestOpenFileReadAtChunksAndEOF 验证句柄式打开、offset/limit 分块与 EOF 语义。
func TestOpenFileReadAtChunksAndEOF(t *testing.T) {
	h, root := newTestHost(t, string(Read), string(Write))
	content := []byte("0123456789abcdefghij") // 20 字节
	if err := h.Write("a", "data/chunk.bin", content); err != nil {
		t.Fatal(err)
	}
	f, err := h.OpenFile("a", "data/chunk.bin", "r")
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	defer f.Close()

	var got []byte
	var eofAt []int
	for off := 0; ; off += 7 {
		buf := make([]byte, 7)
		n, err := f.ReadAt(buf, int64(off))
		got = append(got, buf[:n]...)
		if errors.Is(err, io.EOF) {
			eofAt = append(eofAt, off+n)
			break
		}
		if err != nil {
			t.Fatalf("ReadAt(offset=%d): %v", off, err)
		}
		if n == 0 {
			t.Fatalf("offset %d 没有读满也没有 EOF", off)
		}
	}
	if !bytes.Equal(got, content) {
		t.Fatalf("分块拼接结果不对: %q want %q", got, content)
	}
	if len(eofAt) != 1 || eofAt[0] != len(content) {
		t.Fatalf("EOF 位置不对: %v", eofAt)
	}
	if _, err := os.Stat(filepath.Join(root, "data", "chunk.bin")); err != nil {
		t.Fatalf("文件落点不在插件数据目录: %v", err)
	}

	// 恰好读满时 ReadAt 返回 nil；再读一次才是 EOF。
	exact := bytes.Repeat([]byte("x"), 14)
	if err := os.WriteFile(filepath.Join(root, "exact.bin"), exact, 0o644); err != nil {
		t.Fatal(err)
	}
	ef, err := h.OpenFile("a", "exact.bin", "r")
	if err != nil {
		t.Fatal(err)
	}
	defer ef.Close()
	buf := make([]byte, 7)
	if n, err := ef.ReadAt(buf, 0); n != 7 || err != nil {
		t.Fatalf("第一块: n=%d err=%v", n, err)
	}
	if n, err := ef.ReadAt(buf, 7); n != 7 || err != nil {
		t.Fatalf("恰好读满最后一块应 err=nil: n=%d err=%v", n, err)
	}
	if n, err := ef.ReadAt(buf, 14); n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("末尾应 0+EOF: n=%d err=%v", n, err)
	}
}

// TestOpenFileModeAndLogicalRootPolicy 验证 mode 只收 "r"、逻辑根白名单与路径检查沿用 Host。
func TestOpenFileModeAndLogicalRootPolicy(t *testing.T) {
	pluginRoot, wsRoot := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(pluginRoot, "x.txt"), []byte("local"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wsRoot, "x.txt"), []byte("shared"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := NewPolicy([]*manifest.Manifest{
		testManifest("a", string(Read)),
		testManifest("ws", string(WorkspaceRead)),
	})
	h := NewHost(p, func(plugin string) (string, error) { return pluginRoot, nil }, WithWorkspaceRoot(wsRoot))

	if _, err := h.OpenFile("a", "x.txt", "w"); err == nil {
		t.Fatal("fs.open 非只读 mode 应被拒绝")
	}
	if _, err := h.OpenFile("a", "x.txt", ""); err == nil {
		t.Fatal("fs.open 缺少 mode 应被拒绝")
	}
	if _, err := h.OpenFile("a", "workspace:x.txt", "r"); !errors.Is(err, ErrDenied) {
		t.Fatalf("未声明 workspace.read 应 ErrDenied，实际: %v", err)
	}
	wsFile, err := h.OpenFile("ws", "workspace:x.txt", "r")
	if err != nil {
		t.Fatalf("声明 workspace.read 后应能打开: %v", err)
	}
	if err := wsFile.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := h.OpenFile("a", "../x.txt", "r"); err == nil {
		t.Fatal("路径逃逸应被拒绝")
	}
	if _, err := h.OpenFile("a", "missing.txt", "r"); err == nil {
		t.Fatal("缺失文件应报错")
	}
}

// TestOpenFileHandleQuotaAndCloseReleases 验证单插件句柄上限，且关闭只释放一次名额。
func TestOpenFileHandleQuotaAndCloseReleases(t *testing.T) {
	h, root := newTestHost(t, string(Read))
	if err := os.WriteFile(filepath.Join(root, "x.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	opened := make([]*OpenedFile, 0, MaxOpenHandlesPerPlugin)
	for i := 0; i < MaxOpenHandlesPerPlugin; i++ {
		f, err := h.OpenFile("a", "x.txt", "r")
		if err != nil {
			t.Fatalf("第 %d 个句柄打开失败: %v", i+1, err)
		}
		opened = append(opened, f)
	}
	if _, err := h.OpenFile("a", "x.txt", "r"); !errors.Is(err, ErrQuota) {
		t.Fatalf("超过同时打开句柄上限应 ErrQuota，实际: %v", err)
	}
	if err := opened[0].Close(); err != nil {
		t.Fatal(err)
	}
	if err := opened[0].Close(); err != nil {
		t.Fatalf("重复 Close 应幂等返回: %v", err)
	}
	again, err := h.OpenFile("a", "x.txt", "r")
	if err != nil {
		t.Fatalf("关闭一个句柄后应能再打开: %v", err)
	}
	if _, err := h.OpenFile("a", "x.txt", "r"); !errors.Is(err, ErrQuota) {
		t.Fatalf("重复 Close 不能多释放名额，第二次打开应 ErrQuota，实际: %v", err)
	}
	if _, err := opened[0].ReadAt(make([]byte, 1), 0); err == nil {
		t.Fatal("已关闭的 OpenedFile.ReadAt 应报错")
	}
	_ = again.Close()
	for _, f := range opened[1:] {
		_ = f.Close()
	}
}

// TestPerPluginReadQuotaIncludesLegacyRead 验证总读取配额（新句柄读 + 旧 fs.read 共用）。
func TestPerPluginReadQuotaIncludesLegacyRead(t *testing.T) {
	h, root := newTestHost(t, string(Read))
	chunk := make([]byte, MaxReadBytesPerCall)
	if err := os.WriteFile(filepath.Join(root, "chunk.bin"), chunk, 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := h.OpenFile("a", "chunk.bin", "r")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	reads := int(MaxReadBytesPerPlugin / MaxReadBytesPerCall)
	buf := make([]byte, MaxReadBytesPerCall)
	for i := 0; i < reads; i++ {
		n, err := f.ReadAt(buf, 0)
		if err != nil || n != len(buf) {
			t.Fatalf("第 %d 次读: n=%d err=%v", i, n, err)
		}
	}
	if n, err := f.ReadAt(buf[:1], 0); n != 0 || !errors.Is(err, ErrQuota) {
		t.Fatalf("超过总读取配额应 ErrQuota 且不返回数据: n=%d err=%v", n, err)
	}
	if _, err := h.Read("a", "chunk.bin"); !errors.Is(err, ErrQuota) {
		t.Fatalf("旧 fs.read 共用同一总读取配额，应 ErrQuota: %v", err)
	}
}

// TestPerPluginWriteQuota 验证总写入配额：用满后拒绝且不静默截断。
func TestPerPluginWriteQuota(t *testing.T) {
	h, _ := newTestHost(t, string(Write))
	data := make([]byte, maxIOSize)
	writes := int(MaxWriteBytesPerPlugin / int64(maxIOSize))
	for i := 0; i < writes; i++ {
		if err := h.Write("a", "big.bin", data); err != nil {
			t.Fatalf("第 %d 次写失败: %v", i, err)
		}
	}
	if err := h.Write("a", "big.bin", []byte("x")); !errors.Is(err, ErrQuota) {
		t.Fatalf("超过总写入配额应 ErrQuota，实际: %v", err)
	}
}

// TestOpenFileLargeFileChunkDoesNotReadWholeFile 验证大文件只读首块时不会整文件进内存。
// 32 MiB 文件大于旧 maxIOSize（16 MiB）；若实现走 os.ReadFile，TotalAlloc 会超过阈值。
func TestOpenFileLargeFileChunkDoesNotReadWholeFile(t *testing.T) {
	h, root := newTestHost(t, string(Read))
	const fileSize = int64(maxIOSize) * 2
	path := filepath.Join(root, "large.bin")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(fileSize); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if _, err := f.WriteAt([]byte("tail"), fileSize-4); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	of, err := h.OpenFile("a", "large.bin", "r")
	if err != nil {
		t.Fatalf("大于旧整文件上限的文件应能只读打开: %v", err)
	}
	defer of.Close()
	buf := make([]byte, MaxReadBytesPerCall)
	n, err := of.ReadAt(buf, 0)
	if err != nil || n != len(buf) {
		t.Fatalf("首块读取失败: n=%d err=%v", n, err)
	}
	runtime.ReadMemStats(&after)
	if delta := after.TotalAlloc - before.TotalAlloc; delta > 8<<20 {
		t.Fatalf("只读 %d 字节首块却分配了 %d 字节（疑似整文件进内存）", len(buf), delta)
	}
	tail := make([]byte, 4)
	n, err = of.ReadAt(tail, fileSize-4)
	if err != nil || string(tail[:n]) != "tail" {
		t.Fatalf("尾部读失败: n=%d data=%q err=%v", n, tail[:n], err)
	}
}
