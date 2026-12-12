# 04 · 文档、构建工具链与测试

本文件记录第二轮 CR 中不影响算法正确性、但会影响验收/论文/维护的问题。

---

## CR-035 文档与代码的规则数量与能力表述不一致

- **Severity**：P2（文档 / 验收口径）
- **Status**：代码与文档对照
- **Where**：[README.md](../../README.md#L26-L37)、[docs/manifest.md](../../docs/manifest.md#L125-L150)、[docs/positioning.md](../../docs/positioning.md#L22-L43)、[ROADMAP.md](../../ROADMAP.md#L64-L78)

### 1. README 的规则数量过期

[README.md](../../README.md#L35) 写：

> 17 条结构与缓存规则 + 1 条批次规则（M-016）+ 6 条图规则

实际 `Validate` 里有：

- `M-001`～`M-015`：15 条；
- `M-017`～`M-022`：6 条；
- `C-001`～`C-003`：3 条；
- 合计 **24 条**结构/缓存规则，再加 1 条批次 `M-016`，共 25 条规则 ID。

`17` 是加入 M-017～M-022/C 之前的旧数字。建议改成“24 条结构与缓存规则 + 1 条批次规则 + 6 条图规则”，或干脆不在 README 写数字，指向 [docs/manifest.md](../../docs/manifest.md)。

### 2. M-019 表格行是坏的，而且“可修复”写错

[docs/manifest.md](../../docs/manifest.md#L144-L148) 的末尾：

```text
| `M-022` | ... | 否 |`n| `M-019` | `runtime.health.type` ... | 是（补 tool / 改 type） |
```

有字面量 `` `n| `` 插入，表格会渲染错。并且 M-019 被标成“是（补 tool / 改 type）”，但 [repair.candidates](../../internal/repair/repair.go#L314-L396) 没有 M-019 的候选操作：

- 不会补 `health.tool`；
- 不会改 `health.type`；
- `Repair` 遇到 M-019 只能是 unresolved。

这和第一轮 CR-004 的错误是同一类：**文档承诺了代码没做的修复**。应改成“否（v1 未实现）”，并把表格行修好。

### 3. wasm 的可用性表述

[README.md](../../README.md#L22) 说：

> SDK 开发的插件可选 wasm 沙箱或独立进程（exec）

但 [internal/build/build.go](../../internal/build/build.go#L43-L47) 明确拒绝 wasm：

```go
if opts.Target == TargetWASM {
    return Result{}, fmt.Errorf("build: wasm 目标暂不可用 ... 请使用 --target=exec")
}
```

[docs/positioning.md](../../docs/positioning.md#L39) 也把 wasm 列为“尚不能声称”。README 应改为“exec 已实现；wasm 计划 M10”，否则验收时会被直接问穿。

### 4. `status: verified` 的语义

[README.md](../../README.md#L74) 说 `verified` 是“全部校验跑完且可行”。当前 `verified` 只表示 Gate 的全部规则执行完且结构可行，**不包含运行期 Health/启动验证**；`docs/positioning.md` 也明确运行期没有自愈/验证。

建议把文案改成“结构校验通过（不含运行期启动验证）”，或把 `status` 拆成 `structural_verified` / `runtime_verified`。否则“verified”会被理解为“插件能跑”。

### 5. 能力鉴权的表述

[docs/positioning.md](../../docs/positioning.md#L30) 把“能力调用可被宿主鉴权与审计”列为“现在能证明的”。但如 [CR-027](01-build-and-trust.md#cr-027-能力网关的插件身份是自述的) 所述，当前身份是自述的、token 是全局的，A 可以冒充 B。

建议在 CR-027 修完前改成：“能力声明可被检查、调用可被记录；per-plugin 身份绑定待补”。否则这条会被安全评审直接挑战。

### 6. 版本/阶段状态

[ROADMAP.md](../../ROADMAP.md#L6-L9) 当前仍是 `v1.0.9-beta.1`、阶段 `beta（本轮 CR 结束、待验收）`。既然第二轮 CR 已经开始，阶段文字应改为“第二轮 CR 进行中”；版本按项目负责人决定 B 保持 `beta.1`，不要动数字。

另外 `cmd/truss/main.go` 的版本注入示例仍是 `-X main.version=0.1.0`，与当前 `v1.0.9-beta.1` 不一致；属于低优先级注释。

### 测试

- 文档中的规则数量用脚本从 `manifest.go` 的 `add("M-...")` 计数生成，避免再漂移；
- M-019 行加一个 markdown 表格 lint（或至少人工检查）；
- README 的 wasm/status/能力表述和 `docs/positioning` 的“能证明/不能证明”表做一次对照；
- ROADMAP 阶段文字在每次 CR 开始时更新（流程规则里已有“先改本文件”）。

---

## CR-039 构建与工具链的边界没有测试

- **Severity**：P2（构建可靠性）
- **Status**：代码阅读 + 覆盖率
- **Where**：[internal/build/build.go](../../internal/build/build.go#L39-L128)、[internal/toolchain/ensure.go](../../internal/toolchain/ensure.go#L20-L40)、[internal/toolchain/toolchain.go](../../internal/toolchain/toolchain.go#L46-L93)

### 现象

- `internal/build` 覆盖率只有 **29.0%**；现有测试主要覆盖纯函数 `Assemble`，没有覆盖真实 `go build`、工具链下载、失败清理、env 过滤。
- `toolchain.Ensure` 如果目标 `go/bin/go` 已存在，直接返回，不校验它是否来自固定版本/哈希；`.truss/.toolchain` 被本地篡改时不会发现。
- `Ensure` 没有跨进程锁；两个 `truss build` 并发时可能同时下载/解压同一目录。
- `Download` 的临时文件在 `chunked`/`verify` 失败路径上不一定删除；重试可能读到半截 archive。
- `build.envFor` 只清 `GOROOT`，其余宿主环境（包括代理、token）会传给编译器；这属于构建环境边界，至少应在文档里说明。

### 建议

- `Ensure` 至少校验已存在工具链的 `go version` 输出是否等于 `PinnedVersion`；或在 `bin` 旁记录 `.sha256` 并校验；
- 给 toolchain root 加文件锁（跨进程）；
- `Download` 用 defer 清理 `.tmp`，失败重试前删除；
- 增加 `Build` 的集成测试：临时目录 + 最小 `main.go` + 失败编译 + 无 `plugin.json`；
- 评估 `envFor` 是否需要白名单（`PATH`、`HOME`、`GOCACHE`、`GOPROXY`），而不是全量透传。

### 测试

- 已有 `bin/go` 但版本不对 → 拒绝/重新下载；
- 两个并发 `Ensure` 不产生半截文件；
- 编译失败后临时目录清理、不留下半成品；
- 没有 `plugin.json`、`plugin.json` 非法、目标未知。

---

## CR-040 第二轮新增路径的测试缺口

- **Severity**：P2（质量）
- **Status**：`go test -cover` + 现有测试清单
- **Where**：全仓库

### 覆盖率

```text
internal/build       29.0%
internal/capability  67.3%
internal/gate        88.8%
internal/graph       81.4%
internal/httpapi     62.4%
internal/logging     76.3%
internal/manifest    63.7%
internal/registry    57.9%
internal/repair      84.5%
internal/runtime     70.8%
internal/scheduler   79.0%
internal/toolchain   51.4%
sdk                  27.8%
internal/app          0.0%
cmd/truss             0.0%
```

算法层仍然不错；新接入的 build/registry/sdk/httpapi 覆盖偏低，且恰好是 P0/P1 集中的区域。

### 必须补的测试（按本轮 findings）

1. **CR-024**：build 产物必须包含 `pluginRefs`/`capabilitiesUsed`，或 `source` 不得为 `build`。
2. **CR-025**：`publisher` 路径穿越安装必须失败；`DataDirFor` 必须在 root 下。
3. **CR-026**：无 token/错误 token/跨站 Origin 的 install/uninstall 必须拒绝。
4. **CR-027**：A 用 B 的名字调用 capability 必须 403。
5. **CR-028**：Gate 拒绝安装返回 400 + 结构化 violations，不是 500。
6. **CR-029**：阻塞 Start 中调用 Stop，最终不能 running。
7. **CR-030**：release 插件 + 两步骤修复，`Plan.Total` 必须包含 stage penalty；`Optimal` 与 `Repair` 同代价。
8. **CR-031**：插件 `/call` 无 token/错误 token 必须 401。
9. **CR-032**：Unix exec 产物有执行位；command 子目录/绝对路径明确拒绝或统一解析。
10. **CR-033**：handler panic 后 `crash-*.json` 必须存在。
11. **CR-034**：capability 超限 read/write/body、symlink 逃逸。
12. **CR-036/037/038**：批量失败回滚、升级停旧实例、同名不同 publisher 冲突。
13. **CR-039**：build/toolchain 集成测试。

### 建议加 fuzz

- `manifest.Parse`、`ParseRange`、`ParseVersion`；
- zip 包解析（`registry.parsePackage`）；
- capability 路径解析（`resolve`）。

这些入口都直接面对 LLM 生成物，fuzz 成本低、收益高。

### 当前基线

- `go vet ./...` 通过；`gofmt -l cmd internal` 无输出；
- `go test ./...` 全绿；`go test -json` 统计 **186 个 pass 事件（含子用例）**，与 ROADMAP 的“186 个用例”一致；
- release 构建 **8,511,488 B ≈ 8.12 MiB**，与 ROADMAP 一致。

---

## 小结

文档层面最急的是 **CR-035**：规则数量、M-019 的坏表格和错误“可修复”、wasm/`verified`/能力鉴权的表述，都会直接影响验收和论文措辞。
测试层面最急的是 **CR-024/025/026/027/028/029/030** 的回归用例；这些不是“覆盖率数字”，而是本轮 P0/P1 的证明链。
