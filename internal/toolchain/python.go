// 本文件（python.go）：Python 解释器归档与托管下载（M11 第一版）。
//
// 只支持已内置 SHA-256 的平台；Windows 使用官方 embeddable zip（stdlib，无 pip/venv），
// 落在 <toolchain-root>/python/<version>/python.exe。哈希写死，不从下载源获取；缺哈希拒绝下载。
// 其他平台未收录（ErrNotPinned，调用方应回退 TRUSS_PYTHON 或 PATH 的 python3）。
//
// truss: v2.1.0-alpha
package toolchain

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
)

// PinnedPythonVersion 是内置的 Python 版本（3.12 最后一个带官方二进制安装包的维护版）。
const PinnedPythonVersion = "3.12.10"

// pinnedPythonSHA 是官方 python.org embeddable zip 的 SHA-256（按 "os/arch" 索引）。
// windows/amd64: python-3.12.10-embed-amd64.zip（SHA-256 与 python.org 的 sigstore messageDigest 一致）。
var pinnedPythonSHA = map[string]string{
	"windows/amd64": "4acbed6dd1c744b0376e3b1cf57ce906f9dc9e95e68824584c8099a63025a3c3",
}

// PythonArchive 描述一个平台的 Python 归档。
type PythonArchive struct {
	Version string
	GOOS    string
	GOARCH  string
	URLs    []string
	SHA256  string
}

// PythonPinned 返回指定平台的 Python 归档；未收录返回 ErrNotPinned。
func PythonPinned(goos, goarch string) (PythonArchive, error) {
	sha := pinnedPythonSHA[goos+"/"+goarch]
	if sha == "" {
		return PythonArchive{}, fmt.Errorf("%w: python %s/%s", ErrNotPinned, goos, goarch)
	}
	if goos != "windows" || goarch != "amd64" {
		return PythonArchive{}, fmt.Errorf("%w: python %s/%s", ErrNotPinned, goos, goarch)
	}
	name := fmt.Sprintf("python-%s-embed-amd64.zip", PinnedPythonVersion)
	return PythonArchive{
		Version: PinnedPythonVersion,
		GOOS:    goos,
		GOARCH:  goarch,
		URLs:    []string{"https://www.python.org/ftp/python/" + PinnedPythonVersion + "/" + name},
		SHA256:  sha,
	}, nil
}

// PythonBinary 返回托管 Python 解释器路径（不保证存在）。
func PythonBinary(root, version string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(root, "python", version, "python.exe")
	}
	return filepath.Join(root, "python", version, "bin", "python3")
}

// EnsurePython 保证托管 Python 可用，返回解释器路径。本地已有直接返回；否则下载、校验、解压。
func EnsurePython(ctx context.Context, root string, a PythonArchive, client *http.Client) (string, error) {
	if a.SHA256 == "" {
		return "", ErrNotPinned
	}
	bin := filepath.Join(root, "python", a.Version, "python.exe")
	if _, err := os.Stat(bin); err == nil {
		return bin, nil
	}
	archivePath := filepath.Join(root, "python", "download", fmt.Sprintf("python-%s-%s-%s.zip", a.Version, a.GOOS, a.GOARCH))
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
	if err := extract(archivePath, filepath.Join(root, "python", a.Version)); err != nil {
		return "", err
	}
	if _, err := os.Stat(bin); err != nil {
		return "", fmt.Errorf("toolchain: 解压后仍找不到 %s", bin)
	}
	return bin, nil
}

var _ = errors.Is
