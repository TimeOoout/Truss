package toolchain

import (
	"fmt"
	"runtime"
)

// 期望的 Go 版本。钉死而不是用 latest：版本漂移会让"今天能编、明天不能编"。
const PinnedVersion = "go1.27.5"

// Pinned 返回指定平台的工具链描述。
//
// 哈希表是空的——**这是刻意的**：没有真实 sha256 时，Ensure 会拒绝下载，
// 而不是下载一个无法验证的可执行文件。填入官方值后即可启用（见 docs/toolchain.md）。
func Pinned(goos, goarch string) (Archive, error) {
	a := Archive{
		Version: PinnedVersion,
		GOOS:    goos,
		GOARCH:  goarch,
		URLs: []string{
			fmt.Sprintf("https://go.dev/dl/%s.%s-%s.zip", PinnedVersion, goos, goarch),
			fmt.Sprintf("https://goproxy.cn/golang.org/toolchain/@v/%s.%s-%s.zip", PinnedVersion, goos, goarch),
		},
		SHA256: pinnedSHA[goos+"/"+goarch],
	}
	if a.SHA256 == "" {
		return a, fmt.Errorf("%w: %s/%s", ErrNotPinned, goos, goarch)
	}
	return a, nil
}

// pinnedSHA 是各平台官方压缩包的 sha256。
//
// 由发布流程填充，不要在运行时从网络获取——那等于让下载源自己证明自己。
var pinnedSHA = map[string]string{}

// HostOSArch 返回当前平台标识。
func HostOSArch() (string, string) { return runtime.GOOS, runtime.GOARCH }
