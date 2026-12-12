// 本文件（manifest.go）：内置 Go 版本与各平台压缩包哈希。
//
// 哈希写死在代码里而不是从下载源取：否则源被换掉时文件和哈希一起被换；哈希缺失时拒绝下载。
//
// truss: v1.0.9-beta.4

package toolchain

import (
	"fmt"
	"runtime"
)

// PinnedVersion 是框架内置的 Go 版本。钉死而不是用 latest：
// 版本漂移会让"今天能编、明天不能编"。
const PinnedVersion = "go1.27.5"

// pinnedSHA 是官方压缩包的 sha256，按 "os/arch" 索引。
//
// zip 与 tar.gz 都支持（extract 按扩展名分派）。哈希必须来自官方发布页：
// 镜像若重新打包过，文件就不同了，抄来的哈希会对不上。
var pinnedSHA = map[string]string{
	"linux/amd64":  "174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91",
	"linux/arm64":  "6646f0fca41f88090aef3ebbfc2b93a80b33c329f16f8a140302809eea0ebbdb",
	"darwin/amd64": "830cfc7aa9cac957f03908131bee2a0e0e5d5b22f1596e2b5dcdd8740e1ee597",
	"darwin/arm64": "fc3e42ad253316ca380b8c79650e5949a2070035240bcba14020400eef19d2b0", "windows/amd64": "d32fac0b088b92c35df5c230fd5e8a71f3b68c5196c5c53dd349cbcb989e1847",
	"windows/arm64": "b7e41817ec8dac63a69df507c489b0ea4d958e7fd14fd16e2cf3656b14abf2ef",
}

// Pinned 返回指定平台的工具链描述。
//
// 哈希缺失时返回 ErrNotPinned，调用方应退回 PATH 里的 go——
// 宁可用系统自带的不受控工具链，也不下载一个无法验证的可执行文件。
func Pinned(goos, goarch string) (Archive, error) {
	ext := ".zip"
	if goos != "windows" {
		ext = ".tar.gz"
	}
	name := fmt.Sprintf("%s.%s-%s%s", PinnedVersion, goos, goarch, ext)

	a := Archive{
		Version: PinnedVersion,
		GOOS:    goos,
		GOARCH:  goarch,
		URLs: []string{
			"https://dl.google.com/go/" + name,
			"https://mirrors.aliyun.com/golang/" + name,
		},
		SHA256: pinnedSHA[goos+"/"+goarch],
	}
	if a.SHA256 == "" {
		return a, fmt.Errorf("%w: %s/%s", ErrNotPinned, goos, goarch)
	}
	return a, nil
}

// HostOSArch 返回当前平台标识。
func HostOSArch() (string, string) { return runtime.GOOS, runtime.GOARCH }
