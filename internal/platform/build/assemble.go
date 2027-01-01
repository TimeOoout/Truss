// Package build 把插件源码编译成可直接安装的插件包。
//
// 一个插件包 = manifest.json + 一个产物文件。
// 清单由两部分合成：
//   - declared：作者写在 plugin.json 里（名称、工具、依赖、能力）；
//   - observed：构建期写入（工具链、产物哈希、大小、时间）。
//
// observed.source 在这里被写成 "build"——这是它唯一诚实的来源，
// 安装器不会替它撒谎（见 devnote 0005）。
// 本文件（assemble.go）：把作者元数据与产物字节合成清单和插件包，不跑编译器。
//
// 纯函数实现：测试只需要几十字节的假产物，不必真的编译 WASM；生成后立刻用 manifest.Parse 自检，避免产出一个装不上的包。
//
// truss: v2.7.10-alpha

package build

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// 构建目标。
const (
	TargetWASM   = "wasm"
	TargetExec   = "exec"
	TargetPython = "python"
)

// pluginMeta 是作者写在源码目录里的 plugin.json。
//
// 只有 declared 里与构建无关的部分：runtime 与 observed 由构建期决定，
// 作者写在这里也不会被采用——避免"作者声称自己在 wasm 上跑"这种不一致。
type pluginMeta struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Publisher string `json:"publisher,omitempty"`
	// plugin.json 允许写这两项（与 manifest 的 declared.requiresTruss / metadata 对应），
	// 缺了它们严格解码会把合法字段当成未知字段报错（CR-068）。
	RequiresTruss string                `json:"requiresTruss,omitempty"`
	Metadata      *manifest.Metadata    `json:"metadata,omitempty"`
	License       string                `json:"license,omitempty"`
	Dependencies  manifest.Dependencies `json:"dependencies"`
	Capabilities  manifest.Capabilities `json:"capabilities"`
	Tools         []manifest.Tool       `json:"tools"`
	UI            *manifest.UISpec      `json:"ui,omitempty"`
	Cache         *manifest.Cache       `json:"cache,omitempty"`
	Stage         manifest.Stage        `json:"stage,omitempty"`
	Codename      string                `json:"codename,omitempty"`
	Environments  []string              `json:"environments,omitempty"`
	Python        *manifest.PythonSpec  `json:"python,omitempty"`
	Config        manifest.ConfigSpec   `json:"config,omitempty"`
	// Args 是启动参数，写入成品 manifest 的 declared.runtime.args。
	// Python 追加在脚本名之后；exec 是进程参数；wasm 是 WASI 参数。
	Args []string `json:"args,omitempty"`
}

// Assemble 用作者元数据与产物字节合成清单和插件包。
//
// 纯函数：不碰文件系统、不跑编译器。这样测试只需要几十字节的假产物，
// 不必真的编译一个 WASM。
func Assemble(metaRaw, artifact []byte, target, toolchain string) (manifestJSON, archive []byte, err error) {
	return AssembleWith(metaRaw, artifact, target, toolchain, nil)
}

// AssembleWith 与 Assemble 相同，但带上构建期扫描到的能力列表。
//
// caps 为 nil 表示"没扫描"（observed 留 nil，Gate 会标 unverified）；
// 空切片表示"扫描了、没有能力调用"。
func AssembleWith(metaRaw, artifact []byte, target, toolchain string, caps []string) (manifestJSON, archive []byte, err error) {
	return AssembleWithFiles(metaRaw, artifact, target, toolchain, caps, nil)
}

// AssembleWithFiles 与 AssembleWith 相同，并允许 Python 目标带入同目录的附加 .py 脚本（如 truss_sdk.py）。
func AssembleWithFiles(metaRaw, artifact []byte, target, toolchain string, caps []string, extraFiles map[string][]byte) (manifestJSON, archive []byte, err error) {
	return AssembleWithFilesRefs(metaRaw, artifact, target, toolchain, caps, nil, extraFiles)
}

// AssembleWithFilesRefs 增加构建期扫描到的 pluginRefs（observed.pluginRefs）。
func AssembleWithFilesRefs(metaRaw, artifact []byte, target, toolchain string, caps, refs []string, extraFiles map[string][]byte) (manifestJSON, archive []byte, err error) {
	metaRaw = bytes.TrimPrefix(metaRaw, []byte{0xEF, 0xBB, 0xBF})
	var meta pluginMeta
	dec := json.NewDecoder(bytes.NewReader(metaRaw))
	// 拼错的键必须报错：静默忽略会让作者以为配置生效了（CR-068）。
	dec.DisallowUnknownFields()
	if err := dec.Decode(&meta); err != nil {
		return nil, nil, fmt.Errorf("build: plugin.json 解析失败: %w", err)
	}

	sum := sha256.Sum256(artifact)
	hash := hex.EncodeToString(sum[:])

	m := manifest.Manifest{
		APIVersion: manifest.APIVersionV1,
		Declared: manifest.Declared{
			Name:          meta.Name,
			Version:       meta.Version,
			SDK:           true,
			Publisher:     meta.Publisher,
			License:       meta.License,
			Dependencies:  meta.Dependencies,
			Capabilities:  meta.Capabilities,
			Tools:         meta.Tools,
			UI:            meta.UI,
			Cache:         meta.Cache,
			Stage:         meta.Stage,
			Codename:      meta.Codename,
			Environments:  meta.Environments,
			RequiresTruss: meta.RequiresTruss,
			Python:        meta.Python,
			Config:        meta.Config,
		},
		Observed: &manifest.Observed{
			Source:    manifest.ObservedBuild,
			Toolchain: toolchain,
			BuiltAt:   buildTime(),
			Artifact:  manifest.Artifact{SHA256: hash, Size: int64(len(artifact))},
			// 构建期扫描的结果：安装期补不回来（CR-067）。
			CapabilitiesUsed: caps,
			PluginRefs:       refs,
		},
	}

	if meta.Metadata != nil {
		m.Declared.Metadata = *meta.Metadata
	}
	m.Declared.Runtime.Args = append([]string(nil), meta.Args...)

	var entry string
	switch target {
	case TargetWASM:
		m.Declared.Mode = manifest.ModeWasm
		entry = "plugin.wasm"
		m.Declared.Runtime.Entry = entry
	case TargetExec:
		m.Declared.Mode = manifest.ModeExec
		entry = "plugin.exe"
		m.Declared.Runtime.Command = entry
	case TargetPython:
		m.Declared.Mode = manifest.ModePython
		entry = "plugin.py"
		m.Declared.Runtime.Command = entry
	default:
		return nil, nil, fmt.Errorf("build: 未知构建目标 %q（应为 wasm、exec 或 python）", target)
	}

	manifestJSON, err = json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, nil, fmt.Errorf("build: 序列化清单失败: %w", err)
	}

	// 顺带自检：生成的清单必须能通过结构校验，否则装上去也是废的。
	// manifest.Parse 的 warning（C-002 ttl 超过默认值、C-003 maxEntryBytes 超过全局上限）
	// 只表示运行时会收紧，不阻塞构建；只有 error 级违规才说明这个包装不上（CR-386）。
	if _, vs, err := manifest.Parse(manifestJSON); err != nil {
		return nil, nil, fmt.Errorf("build: 生成的清单无法解析: %w", err)
	} else {
		for _, v := range vs {
			if v.Severity == manifest.SeverityError {
				return nil, nil, fmt.Errorf("build: 生成的清单不合法: %s", v.Message)
			}
		}
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	if err := addFile(zw, "manifest.json", manifestJSON, 0o644); err != nil {
		return nil, nil, err
	}
	// exec 产物在包里要带可执行位：解压后能否直接运行（CR-083）。
	artifactMode := os.FileMode(0o644)
	if target == TargetExec {
		artifactMode = 0o755
	}
	if err := addFile(zw, entry, artifact, artifactMode); err != nil {
		return nil, nil, err
	}
	if len(extraFiles) > 0 {
		names := make([]string, 0, len(extraFiles))
		for name := range extraFiles {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			if name == "manifest.json" || name == entry || strings.Contains(name, `\`) || strings.HasPrefix(name, "/") {
				return nil, nil, fmt.Errorf("build: 附加文件路径非法 %q", name)
			}
			flatPython := target == TargetPython && strings.HasSuffix(name, ".py") && !strings.Contains(name, "/")
			if !flatPython && (meta.UI == nil || !meta.UI.AllowsFile(name)) {
				return nil, nil, fmt.Errorf("build: 附加文件不在 ui.entry 目录或不是 flat Python 脚本 %q", name)
			}
			if err := addFile(zw, name, extraFiles[name], 0o644); err != nil {
				return nil, nil, err
			}
		}
	}
	if err := zw.Close(); err != nil {
		return nil, nil, fmt.Errorf("build: 打包失败: %w", err)
	}

	return manifestJSON, buf.Bytes(), nil
}

// buildTime 返回写进 observed.builtAt 的时间。
//
// 设了 SOURCE_DATE_EPOCH 就用它：同一份源码可以产出字节相同的清单（CR-083）。
func buildTime() string {
	if v := os.Getenv("SOURCE_DATE_EPOCH"); v != "" {
		if sec, err := strconv.ParseInt(v, 10, 64); err == nil {
			return time.Unix(sec, 0).UTC().Format(time.RFC3339)
		}
	}
	return time.Now().UTC().Format(time.RFC3339)
}

func addFile(zw *zip.Writer, name string, data []byte, mode os.FileMode) error {
	h := &zip.FileHeader{Name: name, Method: zip.Deflate}
	h.SetMode(mode)
	w, err := zw.CreateHeader(h)
	if err != nil {
		return fmt.Errorf("build: 创建 %s 失败: %w", name, err)
	}
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("build: 写入 %s 失败: %w", name, err)
	}
	return nil
}
