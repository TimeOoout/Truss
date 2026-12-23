// 本文件（ensure.go）：按需获取工具链并解压。
//
// 本地已有就直接用（离线优先）；解压按扩展名分派 zip / tar.gz，两者都检查路径穿越，符号链接直接跳过。
//
// truss: v1.0.9-beta.5

package toolchain

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Ensure 保证工具链可用，返回 go 可执行文件路径。
//
// 本地已有就直接用（离线场景很重要）；没有才下载、校验、解压。
func Ensure(ctx context.Context, root string, a Archive, client *http.Client) (string, error) {
	// 与 Python 托管布局对齐：<toolchainRoot>/go/<version>/go/bin/go（以前是 <root>/<version>/go/bin/go）。
	bin := GoBinary(root, a.Version)
	if _, err := os.Stat(bin); err == nil {
		return bin, nil
	}
	goRoot := filepath.Join(root, "go")
	if err := os.MkdirAll(goRoot, 0o755); err != nil {
		return "", err
	}
	goVer := strings.TrimPrefix(a.Version, "go") // Go 版本号带 "go" 前缀；目录名与 Python 对齐用纯版本号（1.27.5）
	archivePath := filepath.Join(goRoot, archiveName(a))
	_, statErr := os.Stat(archivePath)
	if statErr != nil {
		if err := Download(ctx, a, archivePath, client); err != nil {
			return "", err
		}
	} else if err := verify(archivePath, a.SHA256); err != nil {
		// 磁盘上已有的包也要校验：跳过校验等于相信"上次留下的东西"（CR-065）。
		_ = os.Remove(archivePath)
		if err := Download(ctx, a, archivePath, client); err != nil {
			return "", err
		}
	}

	if err := extract(archivePath, filepath.Join(goRoot, goVer)); err != nil {
		return "", err
	}
	if _, err := os.Stat(bin); err != nil {
		return "", fmt.Errorf("toolchain: 解压后仍找不到 %s", bin)
	}
	return bin, nil
}

func goBinaryName() string {
	if runtime.GOOS == "windows" {
		return "go.exe"
	}
	return "go"
}

func archiveName(a Archive) string {
	if a.GOOS == "windows" {
		return a.Version + ".zip"
	}
	return a.Version + ".tar.gz"
}

// extract 按扩展名分派解压。两种格式都必须拒绝路径穿越。
func extract(path, dest string) error {
	if strings.HasSuffix(path, ".tar.gz") {
		return extractTarGz(path, dest)
	}
	return extractZip(path, dest)
}

// safePath 把压缩包内的名字映射到目标路径，拒绝穿越与绝对路径。
func safePath(dest, name string) (string, error) {
	clean := filepath.Clean(name)
	if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
		return "", fmt.Errorf("toolchain: 压缩包含非法路径 %q", name)
	}
	return filepath.Join(dest, clean), nil
}

func extractZip(path, dest string) error {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return fmt.Errorf("toolchain: 打开压缩包失败: %w", err)
	}
	defer zr.Close()

	for _, f := range zr.File {
		target, err := safePath(dest, f.Name)
		if err != nil {
			return err
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		if err := writeTo(target, rc, f.Mode()); err != nil {
			_ = rc.Close()
			return err
		}
		_ = rc.Close()
	}
	return nil
}

func extractTarGz(path, dest string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("toolchain: gzip 解析失败: %w", err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("toolchain: tar 解析失败: %w", err)
		}

		target, err := safePath(dest, h.Name)
		if err != nil {
			return err
		}

		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			if err := writeTo(target, tr, os.FileMode(h.Mode)); err != nil {
				return err
			}
		case tar.TypeSymlink:
			// Python standalone 的 bin/python3 -> python3.12 是必要链接；只允许解压目录内相对链接。
			if filepath.IsAbs(h.Linkname) {
				return fmt.Errorf("toolchain: 拒绝绝对符号链接 %q", h.Linkname)
			}
			resolved := filepath.Clean(filepath.Join(filepath.Dir(target), h.Linkname))
			root := filepath.Clean(dest)
			if resolved != root && !strings.HasPrefix(resolved, root+string(os.PathSeparator)) {
				return fmt.Errorf("toolchain: 符号链接逃逸 %q -> %q", h.Name, h.Linkname)
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			_ = os.Remove(target)
			if err := os.Symlink(h.Linkname, target); err != nil {
				return fmt.Errorf("toolchain: 创建符号链接 %q 失败: %w", h.Name, err)
			}
		default:
			// 其他类型（硬链接/设备文件）跳过：不需要且可能成为路径穿越入口。
		}
	}
}

func writeTo(target string, r io.Reader, mode os.FileMode) error {
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, r)
	return err
}

// GoBinary 返回托管 Go 工具链的 go 可执行文件路径（<root>/go/<version>/go/bin/go）。
func GoBinary(root, version string) string {
	return filepath.Join(root, "go", strings.TrimPrefix(version, "go"), "go", "bin", goBinaryName())
}
