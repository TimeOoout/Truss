# 02 · 工具链与 `truss build`

> 对应评审：[README.md](README.md) · 版本 `v1.0.9-beta.5` · 基线 `19e0f24`

---

## CR-065

**工具链 `Ensure` 命中已有压缩包后直接解压，不校验内置哈希**

- **严重度**：P2
- **位置**：[internal/toolchain/ensure.go:26-46](../../internal/toolchain/ensure.go#L26-L46)

### 现象

```go
if _, err := os.Stat(archivePath); err != nil {
    if err := Download(ctx, a, archivePath, client); err != nil { ... }   // 只有这里 verify
}
if err := extract(archivePath, filepath.Join(root, a.Version)); err != nil { ... }
```

哈希校验只发生在 `Download → download → verify`（`toolchain.go:88-91`）。`archivePath` 已存在时 `Ensure` 跳过 `Download`，直接解压；解压本身不校验，解压后只 `os.Stat(bin)`。同样地，`<root>/<version>/go/bin/go.exe` 已存在时直接返回，也不校验。

`.devnote/0011` 的决策是「内置哈希，失败关闭」（§1）与「下到 `.tmp`，校验通过才 rename」（§3），`toolchain.go` 的包注释也把「哈希内置、不从下载源取」列为三条底线之一。当前实现对「磁盘上已有的东西」完全信任，恰好绕开这条底线。

### 影响

- 只要 `.truss/.toolchain/` 里出现一个被替换过的 `go1.27.5.zip`，`truss build` 就会解压并执行它。攻击面包括：clone 下来的插件仓库自带的缓存文件、同机其它进程/脚本的写入、以及用户手动拷贝的「离线包」。
- 注意：`Download` 的 `.tmp + rename` 顺序本身是对的，所以「下载中断留下半个 zip」**不会**通过本代码路径变成 `<version>.zip`；问题是「已经以最终名字存在的文件」从未被校验。
- 与 v1 的「同用户进程都可信」边界叠加后，这不是新增的权限（exec 插件本来就能写任何用户可写文件），但它使 `.devnote/0011` 的决策在实现上不成立——一旦 M10 的 wasm 沙箱把「插件不能任意写文件」变成真的，这条就是沙箱逃逸链的一环。

### 证据

`cr-build` 分片的探针（`internal/toolchain/zz_probe_ensure_test.go`，已删除）：在 `root` 下放置内容为 `TAMPERED` 的 `go1.27.5.zip`，把 `Archive.SHA256` 设为全零，`Ensure` 返回解压出的 `go.exe` 且 `err == nil`。真实下载路径（79,174,232 B）的哈希与内置值一致，说明「下载时校验」本身是对的。

### 建议

- `Ensure` 命中已有压缩包时先 `verify(archivePath, a.SHA256)`；失败则删除并重新下载（失败关闭，不要「用着再说」）。
- 命中已有 `bin` 时，至少在解压目录写一个 `.verified` 标记（记录哈希与版本），启动时比对，避免「解压到一半」被当成完整工具链。
- 补测试：篡改 zip、零哈希、半截 zip 三条路径都必须报错。

---

## CR-066

**全新目录下首次下载必然失败：`os.Create(tmp)` 早于 `MkdirAll`**

- **严重度**：P2
- **位置**：[internal/toolchain/toolchain.go:70-96](../../internal/toolchain/toolchain.go#L70-L96)、[internal/toolchain/toolchain.go:129-131](../../internal/toolchain/toolchain.go#L129-L131)

### 现象

`download()` 先 `tmp := dst + ".tmp"`，然后 `single()`/`chunked()` 直接 `os.Create(tmp)`。`MkdirAll(filepath.Dir(dst))` 在**下载与校验完成之后**（`toolchain.go:92-94`）。首次使用时 `<root>`（默认 `./.truss/.toolchain`，见 `cmd/truss/build.go:76-79`）不存在，`os.Create` 返回 `The system cannot find the path specified`；两个下载源得到同一个错误，`Download` 只保留最后一个源的错误。

`cmd/truss/build.go:42-49` 捕获这个错误后打印「提示: 托管工具链不可用，改用 PATH 中的 go」，于是：

- M7 的「工具链按需下载 + 校验」在全新环境里**从未真正跑通**；
- 失败原因被降级成提示，用户以为只是「没网/没镜像」。

### 影响

- 依赖托管工具链的可复现性叙事不成立：实际总是在用 PATH 里的 go；`.devnote/0011` 的「按需下载」验收没有覆盖首启场景。
- 下载 79 MB 后才发现目录不可写的情况也被这个顺序掩盖（先 Create 会立刻失败，反而是好事；但错误信息指向下载源）。

### 证据

`cr-build` 分片的真实 CLI 探针输出：

```text
提示: 托管工具链不可用…（toolchain: 全部下载源失败:
  https://mirrors.aliyun.com/…: open …\.truss\.toolchain\go1.27.5.zip.tmp:
  The system cannot find the path specified.）
```

### 建议

- 在 `download()` 开头 `os.MkdirAll(filepath.Dir(dst), 0o755)`（或 `Ensure` 在调用 `Download` 前建目录）。
- `Download` 汇总**所有**源的错误（`errors.Join`），不要只留最后一个。
- 补一个端到端测试：空的临时 `root` 下 `Ensure` 能走到「下载」分支（可用 `httptest` 假源）。

---

## CR-067

**`truss build` 标 `observed.source = "build"`，但没有任何扫描**

- **严重度**：P2（第四轮 CR-060 本体）
- **位置**：[internal/build/assemble.go:83-89](../../internal/build/assemble.go#L83-L89)、[internal/gate/gate.go:191-206](../../internal/gate/gate.go#L191-L206)、[docs/manifest.md:238-339](../../docs/manifest.md#L238-L339)

### 现象

`Assemble` 只写四个 observed 字段：

```go
Observed: &manifest.Observed{
    Source:    manifest.ObservedBuild,
    Toolchain: toolchain,
    BuiltAt:   time.Now().UTC().Format(time.RFC3339),
    Artifact:  manifest.Artifact{SHA256: hash, Size: int64(len(artifact))},
}
```

`PluginRefs`、`CapabilitiesUsed`、`Imports` 全是 `nil`。全仓 `grep 'go/ast'` 在 `internal/build` 与 `sdk` 无命中——文档 §7.2/§7.3 描述的 AST 扫描（`truss.Call` 首参、`truss.FS()/Net()` 映射、`go list -deps`）一条都没有实现。而 `Source: "build"` 的语义（`manifest.go:268-275`、`docs/manifest.md` §7.1/§7.2）正是「这些事实由构建期观测得到，最可信」。

有意思的是 Gate 的兜底是**对的**：`PluginRefs == nil || CapabilitiesUsed == nil` 会置 `Unverified = true`（`gate.go:198-204`），`checkObserved` 在 refs 为 nil 时把声明集合当作引用集合（`gate.go:231, 248-250`），所以 G-004/G-005 不会误报，G-006 因 `CapabilitiesUsed` 为 nil 而静默。危害不是「静默放过」，而是：

- 对外证据等级虚高：清单写 `source=build`，实际是「构建时间 + 产物哈希」两项观测；
- `status=verified` 永远不可达：build 产物恒为 `structural_only`（`httpapi/repair.go:100-107` 的三档语义），M9 论文里「observed 由构建期产生」的样本只能手工构造；
- 文档（§7.3「扫描骨架（`truss build` 的一部分）」、§7.6「扫描器属于第三阶段」）自相矛盾：一处写成已实现，一处写成未实现。

### 证据

真实 CLI 产物（`cr-build` 分片）：

```text
observed=map[source:build toolchain:go1.27.5 builtAt:… artifact:map[sha256:… size:…]
              pluginRefs:<nil> capabilitiesUsed:<nil>]
```

`/v1/check` 对这份清单返回 `unverified: true`（Gate 的 nil 兜底），`/v1/repair` 的 `status` 只能是 `structural_only`。

### 建议

二选一，并同步文档：

- **A（推荐，M9 前成本低）**：`truss build` 明确打印「本次未扫描源码，Gate 将标记 unverified」；`observed` 增加 `scanned: false`（或把 `source` 改成 `self-reported` 的语义分支，但那会让 build 产物与手工产物不可区分），`docs/manifest.md` §7.2/§7.3 改成「计划中，M9 后实现」，§7.6 示例的 `source` 改成 `self-reported`；
- **B**：实现扫描器（`go/ast` + `go list -deps`），并把 §7.4 的「只认字面量」限制补进测试。工作量约 1–2 天，收益是 G-004/G-006 在演示里真的跑起来。

无论选哪条，都要补 `internal/build` 的端到端测试：当前 `Build`、`envFor`、`artifactName`、`sha256Hex` 均为 0% 覆盖，只有 `Assemble` 有测试。

---

## CR-068

**`truss build` 丢失 `requiresTruss`/`metadata`，宽松解析吞掉拼错的键**

- **严重度**：P2
- **位置**：[internal/build/assemble.go:40-62](../../internal/build/assemble.go#L40-L62)

### 现象

`pluginMeta` 只声明了 `name/version/publisher/license/dependencies/capabilities/tools/cache/stage/codename/environments`；`RequiresTruss`、`ID`、`Metadata` 没有字段。`json.Unmarshal` 又是宽松的（`assemble.go:60`），`plugin.json` 里出现的 `requiresTruss`、`metadata`、以及任何拼写错误（`capabilites`、`depedencies`）都被静默丢弃。

`manifest.Parse` 的路线恰好相反：`DisallowUnknownFields` + `dec.More()` 拒绝拼错与尾随内容（`manifest.go:345-358`）。build 是清单的「官方生产者」，却比 `Manifest` 的解析更宽松。

### 影响

- 作者在 `plugin.json` 里写的 `requiresTruss` 不会出现在产出的清单里，M-015 的声明凭空消失；`metadata.sdkVersion` 等辅助信息丢失。
- 拼错的 `capabilities` 会生成一个 `requires: null` 的清单，随后被 G-006 判定成「代码用了未声明的能力」，错误指向错误的层；作者只看到 install/check 报错，看不到「你拼错了键」。
- 与项目主张（「LLM 最常拼错字段名，必须严格解析」）相反。

### 证据

`cr-build` 分片探针：`plugin.json` 带 `requiresTruss`、`metadata`、拼错的 `capabilites`，产出清单中 `declared.requiresTruss` 不存在、`metadata={}`、`capabilities={provides:null,requires:null}`。

### 建议

- `pluginMeta` 补 `RequiresTruss string`、`ID string`、`Metadata manifest.Metadata`。
- 改用 `json.Decoder` + `DisallowUnknownFields`，并在 `Decode` 后检查 `io.EOF`；错误信息里带 JSON 字段路径。
- 补测试：未知键报错、`requiresTruss` 透传。

---

## CR-078

**`truss build` 不带参数时输出名被削成 `-exec.zip`**

- **严重度**：P3
- **位置**：[internal/build/build.go:117-118](../../internal/build/build.go#L117-L118)、[cmd/truss/build.go:32-39](../../cmd/truss/build.go#L32-L39)

### 现象

`base := strings.TrimSuffix(filepath.Base(opts.Dir), filepath.Ext(opts.Dir))`。CLI 默认 `dir = "."`（`cmd/truss/build.go:32-35`），于是 `filepath.Base(".") == "."`、`filepath.Ext(".") == "."`，`base` 变成空串；输出文件是 `.truss/.bundle/-exec.zip` 与 `-manifest.json`。目录名本身带点（`my.plugin`）时被截成 `my`，两个插件会互相覆盖。

### 证据

`cr-build` 分片真实 CLI 输出：

```text
插件包: .truss\.bundle\-exec.zip
清单:   .truss\.bundle\-manifest.json
```

### 建议

先把 `Dir` 转成绝对路径再 `Base`（`filepath.Abs` + `Clean`，`Base(".")` 对绝对路径返回真实目录名）；只裁剪已知源码后缀，或干脆不裁剪（`<dir>-<target>.zip` 已足够区分）。

---

## CR-083

**build 产物的 zip 条目没有 mode；构建不可复现**

- **严重度**：P3
- **位置**：[internal/build/assemble.go:132-139](../../internal/build/assemble.go#L132-L139)、[internal/build/assemble.go:86](../../internal/build/assemble.go#L86)、[internal/build/build.go:73](../../internal/build/build.go#L73)

### 现象

`zw.Create(name)` 不设 header，`archive/zip` 默认 `0666`；`plugin.exe` 在包内不是可执行文件。即使安装侧修复了 [CR-072](01-install-command-and-reload.md#cr-072) 的 `0644`，也没有 mode 可沿用。

可复现性方面：`BuiltAt: time.Now()` 让同源两次打包字节不同（跨秒）；`go build` 未加 `-buildvcs=false`，`go version -m` 实测产物含 `vcs.revision`、`vcs.modified`，与「同源码同产物」矛盾。`imports` 字段在这种情况下永远为空（§7.2 承诺的字段，见 [CR-067](02-toolchain-and-build.md#cr-067)）。

### 证据

`cr-build` 分片探针：包内条目 `mode=-rw-rw-rw-`；跨秒两次 `Assemble` 的 archive `identical=false`；`go version -m` 显示 vcs 信息。

### 建议

- `CreateHeader` 设 mode：exec `0o755`、wasm `0o644`。
- `go build` 加 `-buildvcs=false`；`builtAt` 支持 `SOURCE_DATE_EPOCH` 固定（或从 `observed` 里去掉，改为构建日志字段）。

---

## CR-089

**`build` 的 wasm 分支是死代码；取消信号传不进去；错误前缀重复**

- **严重度**：P3
- **位置**：[internal/build/build.go:51-79](../../internal/build/build.go#L51-L79)、[cmd/truss/build.go:42-56](../../cmd/truss/build.go#L42-L56)

### 现象

- `Build` 在 `opts.Target == TargetWASM` 时直接返回错误（`build.go:51-53`），后面 `if opts.Target == TargetWASM` 的两个分支（`build.go:74-79`）永远不可达，且两个分支内容完全相同（都是 `append(args, ".")`）。
- `managedGo` 与 `build.Build` 都用 `context.Background()`（`cmd/truss/build.go:43,51`），Ctrl+C 中断不了 79 MB 下载/编译。
- `runBuild` 打印 `"truss build: " + err`，而 `build.Build` 的错误本身以 `build:` 开头，输出成 `truss build: build: 读取 plugin.json 失败: ...`（`cmd/truss/build.go:57-60`）。

### 建议

- 删除 wasm 死分支；若保留占位，用 `switch` + `default: return error`。
- CLI 把 `signal.NotifyContext` 的 ctx 传进 `Build`/`Ensure`。
- 统一错误前缀：`internal/build` 的错误不带包名前缀，或 CLI 只打印 `err`。

---

## 已核实（正面结论，供修复时不要改坏）

- 产物一致性：`Result.Hash` = 清单 `observed.artifact.sha256` = zip 内产物的 sha256（三处相同）；`artifact.size` 与字节数一致。
- 内置哈希真实有效：真实源下载 windows/amd64（79,174,232 B）后校验值 `d32fac0b…e1847` 与 `internal/toolchain/manifest.go` 一致；`ErrNotPinned` 失败关闭；坏哈希拒绝有测试。
- zip 结构：只有 `manifest.json` + 单一产物；条目名是常量，`plugin.json` 的 name/version 不进路径；`safePath` 拒绝 `..` 与绝对路径（对 `..foo` 偏严，与 CR-055 同类，无实际影响）。
- `-trimpath`、`CGO_ENABLED=0`、清 `GOROOT` 保留 `GOPATH/GOCACHE` 与 `.devnote/0011` 一致；`-target=wasm` 明确报错（exit 1）、未知 target exit 1、flag 错误 exit 2。
- 零第三方依赖成立：`go list -m all` 只有本模块。
