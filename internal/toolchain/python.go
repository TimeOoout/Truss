// 本文件（python.go）：Python 解释器归档与托管下载（M11 第一版 + Linux standalone）。
//
// Windows 使用 python.org embeddable zip（stdlib，无 pip/venv），
// Linux 使用 astral-sh/python-build-standalone 的 install_only tar.gz（带 venv/pip）。
// 只支持已内置 SHA-256 的平台；哈希写死，不从下载源获取；缺哈希拒绝下载。
//
// truss: v2.3.1-alpha
package toolchain

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// PinnedPythonVersion 是内置的 Python 版本（3.12 最后一个带官方二进制安装包的维护版）。
const PinnedPythonVersion = "3.12.10"

// PinnedPythonStandaloneRelease 是 python-build-standalone 的发布 tag。
const PinnedPythonStandaloneRelease = "20250409"

// pinnedPythonSHA 是归档的 SHA-256（按 "os/arch" 索引）。
// windows: python.org embeddable amd64；linux: astral-sh/python-build-standalone 20250409 install_only。
var pinnedPythonSHA = map[string]string{
	"windows/amd64": "4acbed6dd1c744b0376e3b1cf57ce906f9dc9e95e68824584c8099a63025a3c3",
	"linux/amd64":   "e9cf6f7da499a4400ba30ae1da8f7ef25ce97827bd8c1084717aa05438035186",
	"linux/arm64":   "91557c4bc1f65c65c2bf1d0fc7a2816d21b1128f11d2d421af7bd5f6ce07232a",
}

// PythonArchive 描述一个平台的 Python 归档。
type PythonArchive struct {
	Version string
	GOOS    string
	GOARCH  string
	// Name 是归档文件名（决定 zip/tar.gz 解压方式）；为空时兼容旧调用方的自定义 zip。
	Name   string
	URLs   []string
	SHA256 string
}

// PythonPinned 返回指定平台的 Python 归档；未收录返回 ErrNotPinned。
func PythonPinned(goos, goarch string) (PythonArchive, error) {
	sha := pinnedPythonSHA[goos+"/"+goarch]
	if sha == "" {
		return PythonArchive{}, fmt.Errorf("%w: python %s/%s", ErrNotPinned, goos, goarch)
	}
	var name, url string
	if goos == "windows" {
		name = fmt.Sprintf("python-%s-embed-amd64.zip", PinnedPythonVersion)
		url = "https://www.python.org/ftp/python/" + PinnedPythonVersion + "/" + name
	} else {
		arch := goarch
		if goarch == "amd64" {
			arch = "x86_64"
		} else if goarch == "arm64" {
			arch = "aarch64"
		}
		name = fmt.Sprintf("cpython-%s+%s-%s-unknown-linux-gnu-install_only.tar.gz", PinnedPythonVersion, PinnedPythonStandaloneRelease, arch)
		url = fmt.Sprintf("https://github.com/astral-sh/python-build-standalone/releases/download/%s/%s", PinnedPythonStandaloneRelease, strings.ReplaceAll(name, "+", "%2B"))
	}
	return PythonArchive{
		Version: PinnedPythonVersion,
		GOOS:    goos,
		GOARCH:  goarch,
		Name:    name,
		URLs:    []string{url},
		SHA256:  sha,
	}, nil
}

func pythonBinary(root, version, goos string) string {
	if goos == "windows" {
		return filepath.Join(root, "python", version, "python.exe")
	}
	return filepath.Join(root, "python", version, "bin", "python3")
}

// PythonBinary 返回当前宿主平台的托管 Python 解释器路径（不保证存在）。
func PythonBinary(root, version string) string {
	return pythonBinary(root, version, runtime.GOOS)
}

// EnsurePython 保证托管 Python 可用，返回解释器路径。本地已有直接返回；否则下载、校验、解压。
func EnsurePython(ctx context.Context, root string, a PythonArchive, client *http.Client) (string, error) {
	if a.SHA256 == "" {
		return "", ErrNotPinned
	}
	bin := pythonBinary(root, a.Version, a.GOOS)
	if _, err := os.Stat(bin); err == nil {
		return bin, nil
	}
	name := a.Name
	if name == "" {
		name = fmt.Sprintf("python-%s-%s-%s.zip", a.Version, a.GOOS, a.GOARCH)
	}
	archivePath := filepath.Join(root, "python", "download", name)
	if err := os.MkdirAll(filepath.Dir(archivePath), 0o755); err != nil {
		return "", err
	}
	_, statErr := os.Stat(archivePath)
	if statErr != nil {
		if err := Download(ctx, Archive{Version: a.Version, GOOS: a.GOOS, GOARCH: a.GOARCH, URLs: a.URLs, SHA256: a.SHA256}, archivePath, client); err != nil {
			return "", err
		}
	} else if err := verify(archivePath, a.SHA256); err != nil {
		_ = os.Remove(archivePath)
		if err := Download(ctx, Archive{Version: a.Version, GOOS: a.GOOS, GOARCH: a.GOARCH, URLs: a.URLs, SHA256: a.SHA256}, archivePath, client); err != nil {
			return "", err
		}
	}
	dest := filepath.Join(root, "python", a.Version)
	if err := extract(archivePath, dest); err != nil {
		return "", err
	}
	normalizePythonLayout(dest)
	if _, err := os.Stat(bin); err != nil {
		return "", fmt.Errorf("toolchain: 解压后仍找不到 %s", bin)
	}
	return bin, nil
}

// normalizePythonLayout 把 python-build-standalone install_only 归档顶层 python/ 合并到 dest，
// 使其布局与其他平台一致（dest/bin/python3）。只移动直接子项，不跟随链接。
func normalizePythonLayout(dest string) {
	inner := filepath.Join(dest, "python")
	ents, err := os.ReadDir(inner)
	if err != nil {
		return
	}
	for _, e := range ents {
		target := filepath.Join(dest, e.Name())
		_ = os.RemoveAll(target)
		_ = os.Rename(filepath.Join(inner, e.Name()), target)
	}
	_ = os.Remove(inner)
}
