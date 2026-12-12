package toolchain

import (
	"archive/zip"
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
	bin := filepath.Join(root, a.Version, "bin", goBinaryName())
	if _, err := os.Stat(bin); err == nil {
		return bin, nil
	}

	zipPath := filepath.Join(root, a.Version+".zip")
	if _, err := os.Stat(zipPath); err != nil {
		if err := Download(ctx, a, zipPath, client); err != nil {
			return "", err
		}
	}

	if err := extract(zipPath, filepath.Join(root, a.Version)); err != nil {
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

// extract 解压工具链，拒绝路径穿越。
//
// 与安装包同一类问题：zip 里的名字是攻击面，必须在写入前校验。
func extract(zipPath, dest string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("toolchain: 打开压缩包失败: %w", err)
	}
	defer zr.Close()

	for _, f := range zr.File {
		clean := filepath.Clean(f.Name)
		if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
			return fmt.Errorf("toolchain: 压缩包含非法路径 %q", f.Name)
		}
		target := filepath.Join(dest, clean)

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := writeEntry(f, target); err != nil {
			return err
		}
	}
	return nil
}

func writeEntry(f *zip.File, target string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, f.Mode())
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, rc)
	return err
}
