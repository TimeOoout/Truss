# 03 · Registry、build 与文档一致性

本文件覆盖第四轮的版本/文档同步、registry 存量问题、build 观测缺口，以及两个低优先级实现细节。

---

<a id="cr-054"></a>
## CR-054 版本头、规则数量与定位页仍未同步

- **Severity**：P2（验收 / 文档）
- **Status**：代码与文档对照
- **Where**：[README.md](../../README.md#L3-L35)、[docs/positioning.md](../../docs/positioning.md#L3-L31)、[ROADMAP.md](../../ROADMAP.md#L6-L10)

### 现象

第四轮已把顶层版本改为 `v1.0.9-beta.4`（ROADMAP / README / CONVENTIONS），但：

- **代码头仍全部是 `beta.2`**（32 个文件）；
- `docs/manifest.md`、`docs/positioning.md`、`docs/repair-eval.md`、`docs/review-status.md` 仍写 `v1.0.9-beta.2`；
- `docs/positioning.md` 仍写“186 个用例”，当前是 **204 个 pass 事件（171 顶层）**；
- README 规则数量写“25 条结构与缓存规则 + 1 条批次规则”，实际是：
  - `M-001`～`M-015`：15；
  - `M-017`～`M-022`：6；
  - `C-001`～`C-003`：3；
  - 合计 **24 条**结构/缓存规则；
  - `M-016` 才是那 1 条批次规则。
  README 的“25 + 1”把批次规则重复计算了一次。

这不是代码 bug，但会让验收/论文口径直接对不上。第三轮验收已经把“版本头未同步”列为非阻塞，第四轮仍存在。

### 建议

- 做一次机械同步：顶层三个文件 → `beta.4`；实际修改过的代码/文档头 → 对应版本（按“最后更新于此版本”规则，不要求全部追平）；
- README 规则数量改为“24 条结构与缓存规则 + 1 条批次规则 + 6 条图规则”，或干脆指向 `docs/manifest.md`；
- `docs/positioning.md` 的 186 改为 204（或写“见 ROADMAP 当前基线”）；
- 加一个文档检查脚本：规则 ID 计数、版本头计数、测试数量，避免每轮手改。

### 测试/检查

- `grep -c '// truss: v1.0.9-beta.2'` 与当前版本对比；
- 规则 ID 计数与 README 数字一致；
- ROADMAP 基线用例数与 `go test -json` 的 pass 事件一致。

---

<a id="cr-058"></a>
## CR-058 Registry 的原子性、升级与 exec 产物权限

- **Severity**：P2（一致性 / 跨平台）
- **Status**：代码阅读
- **Where**：[internal/registry/registry.go](../../internal/registry/registry.go#L239-L339)、[entryPath](../../internal/registry/registry.go#L390-L406)、[runtime.Start](../../internal/runtime/exec.go#L205-L225)

### 1. 批量安装不是原子的

`Install` 在锁内循环 `installOne`；任一失败直接返回，前面已写入的目录和 `r.records` 不回滚，`saveLocked` 也不会执行。当前 `InstallZip` 只装一个包，所以 HTTP 路径不会触发；`Registry.Install([]Package{...})` 是导出的，M13 组件包会踩到。

### 2. 升级不停止旧实例

`installOne` 在 `existingID != ""` 时直接 `os.RemoveAll(oldDir)` 并替换记录；`loggedStore.InstallZip` 不调用 `sched.StopOne`。Windows 上旧 exe 被占用时删除会失败（错误被 `_ =` 忽略），旧进程继续跑，`/v1/plugins` 已显示新版本。

### 3. exec 产物写 0644

```go
os.WriteFile(filepath.Join(pluginDir, entry), p.Entry, 0o644)
```

Unix 上 exec 插件没有执行位，`exec.Command` 会 permission denied。Windows 冒烟测试发现不了。

### 4. `entryPath` 与 `Start` 的路径口径

`entryPath` 对 exec 用 `filepath.Base(command)`，安装只接受根目录下的产物；`Exec.Start` 用原始 command 拼 `workDir`。`runtime.command = "bin/plugin.exe"` 时安装/启动对不上（第二轮 CR-032 存量）。

### 5. 索引路径未校验

`Open` 直接信任 `Record.Dir`；`Uninstall` 用 `filepath.Join(root, pluginsDir, rec.Dir)` 删除。索引被篡改时可能 RemoveAll 任意目录。

### 建议

- 安装写 staging 目录，全部成功后再提交；失败清理 staging 并回滚 records；
- 升级前 `sched.StopOne`，失败则拒绝升级；
- exec 用 `0o755`，wasm 用 `0o644`；
- 用安装记录里的 `Entry` 启动，或明确规定 command 只能是单层文件名；
- `Open` 校验 `Dir`/`Entry` 是单层相对路径、无 `..`/绝对路径；
- 测试：批量第二个失败后 `List()` 为空；升级运行中的插件不会“列表新、进程旧”；Unix exec 有执行位。

---

<a id="cr-060"></a>
## CR-060 build 仍没有 observed 扫描器

- **Severity**：P2（功能 / 文档）
- **Status**：代码阅读 + 覆盖率
- **Where**：[internal/build/assemble.go](../../internal/build/assemble.go#L77-L82)、[internal/build/build.go](../../internal/build/build.go#L39-L128)、[docs/manifest.md](../../docs/manifest.md#L237-L285)

### 现象

`Assemble` 写入：

```go
Observed: &manifest.Observed{
    Source:    manifest.ObservedBuild,
    Toolchain: toolchain,
    BuiltAt:   ...,
    Artifact:  ...,
}
```

`PluginRefs`/`CapabilitiesUsed`/`Imports` 仍为空，构建链没有 AST 扫描器；`grep 'go/ast|ast\.'` 在 `internal/build`/`sdk` 无命中。但 [docs/manifest.md](../../docs/manifest.md#L237-L285) §7.3 仍把扫描算法写成 `truss build` 的一部分。

第三轮已经确认 Gate 现在会把“refs/caps 缺失”标为 `unverified`，所以不会再把空证据当成“查过了”；但：

- build 产物的 G-004/G-006 永远无法检测隐藏依赖/能力；
- 这会让“隐藏依赖检测”只能靠手工构造 observed 的论文样本，M9 演示无法用真实 build 产物展示；
- build 覆盖率只有 29%，没有扫描器测试。

### 建议

- 要么在 build 里实现 `go/ast` 扫描（并补 SDK 的跨插件/能力入口，当前 `sdk` 没有 `Call`/`FS`/`Net`）；
- 要么把 docs/manifest §7.3 改成“计划中/实验阶段手工构造”，并明确 build 产物只标 `unverified`；
- 在 `docs/positioning.md` 的“能证明/不能证明”表里同步这一边界；
- 测试：build 产物带依赖/能力时，`pluginRefs`/`capabilitiesUsed` 与源码一致，或 source 不为 build。

---

<a id="cr-061"></a>
## CR-061 SDK server 超时与注释漂移

- **Severity**：P3（健壮性 / 文档）
- **Status**：第三轮 CR-050 未完成
- **Where**：[sdk/serve.go](../../sdk/serve.go#L53-L56)、[internal/httpapi/capability.go](../../internal/httpapi/capability.go#L33-L40)、[internal/gate/gate.go](../../internal/gate/gate.go#L55-L64)

### 现象

- `sdk.Serve` 的 `http.Server` 只有 `ReadHeaderTimeout`，没有 Read/Write/Idle 超时。插件本地服务虽然只绑 loopback，但一个慢客户端可以长期占用连接/goroutine。
- `httpapi/capability.go` 的 `capabilityRequest.Plugin` 注释仍写“令牌是全局的……名字只是自述”，而实现已经用 per-plugin token 解析身份并覆盖 body。
- `gate.Result.Unverified` 注释仍只提“缺少 observed 段”，实际还包含 nil refs/caps 与 `!Trusted()`。

### 建议

- SDK server 补 `ReadTimeout`/`WriteTimeout`/`IdleTimeout`（与宿主 HTTP 层同口径）；
- 修注释，避免下一轮评审再按旧实现判断；
- 测试：慢请求/空闲连接不会无限占用。

---

<a id="cr-062"></a>
## CR-062 `NewPlan` 与 lookahead 的代价口径

- **Severity**：P3（实验 / 计划契约）
- **Status**：第二/三轮存量，低风险
- **Where**：[internal/repair/plan.go](../../internal/repair/plan.go#L244-L255)、[internal/repair/repair.go](../../internal/repair/repair.go#L293-L315)

### 现象

- `NewPlan` 仍只算 `model.Cost(op.Kind)`，不计算 stage penalty；生产路径没调用它（只有测试），但它是导出函数，外部使用会与 `Repair` 的 `Plan.Total` 不一致。
- `pickLookahead` 的 `seconds := candidates(mid, cfg.Cost)` 没有应用 `forbidden`；`Improve` 想禁用某条操作时，它仍可能作为两步解的第二出现。
- `Op.Fixes` 仍永远为空（CR-014 存量）。

### 建议

- `NewPlan` 接受 `ms`/stage 或把 penalty 预写进 `Op.Cost`；
- `pickLookahead` 增加 `forbidden` 参数，second 也过滤；
- `Op.Fixes` 要么填，要么删字段/改注释；
- 测试：stage 计划总价、forbidden 不出现在最终计划、Fixes 与违规对应。

---

## 小结

CR-054 是 M9 验收前最该做的一次性清理；CR-058/060 是“实现与文档/平台假设不一致”的存量；CR-061/062 是低风险但会被下一轮评审反复问到的细节。

建议把 CR-054 与 CR-058 的机械项放在同一个提交里（版本/文档/权限），把 CR-060 单独作为功能或文档决策，不要混在 M9 演示脚本里。
