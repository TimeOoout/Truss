# 06 · 第六轮修复验收（v2 第一轮 CR）

> 对应评审：[2026-12-18/README.md](README.md) · 修复记录：[RESULT.md](RESULT.md)
> 评审版本 `v2.0.3-beta.1` → 验收版本 **`v2.0.3-beta.2`**
> 验收基线：`2e91fe9`，工作区干净

## 结论

**通过。**

P1 ×1（CR-097）、P2 ×3（CR-098/099/100）全部实测通过；P3 10 条中 7 条已修并经复核，
3 条（CR-102/108/110）为**部分**——均已在 RESULT 里如实写明做到哪一步、剩下归谁/归哪个里程碑，
不影响本轮验收。v2 第一轮 CR 到此闭合。

---

## 逐项验收

| ID | RESULT | 验收 | 证据 |
|---|---|---|---|
| CR-097 | 已修 | **通过** | 独立探针：`fs.read` + `workspace:x.txt` → 200 `WS-DATA`；`fs.write` + `workspace:y.txt` → 200；新 E2E `TestReadWriteLogicalRootsThroughHTTP` 通过（真实 router + Host，三条根读写 + 未声明拒绝） |
| CR-098 | 已修 | **通过** | 独立探针：调用进行中 `ReapIdle -> []`（Stop 次数 0）；调用结束后 `ReapIdle -> [slow@1.0.0]`（Stop 1）；`TestReapIdleSkipsInFlightCall` 通过 |
| CR-099 | 已修 | **通过** | `runProject` 改用 `pluginconfig.PluginID(m)` + `EqualFold`；`TestRunProjectPublisherlessPlugin` 通过（裸名插件被调用一次） |
| CR-100 | 已修 | **通过** | `TestProjectRunClearsWriteDeadlineForLongRun`：WriteTimeout 50ms、runner 睡 150ms 仍 200 |
| CR-101 | 已修 | **通过** | `TestLoadReappliesActiveRunRoots`：活动 run 中 `load` 后 `run:r.txt` 仍可读 |
| CR-102 | **部分** | 接受 | 只在 `docs/twc-schemas.md` §6 标明"仅 schema/校验、运行时不消费"，归 M25；行为未变 |
| CR-103 | 已修 | **通过** | `effectiveAllowlist`/`WithAllowlist` 改 nil vs 非 nil 空切片；`TestEmptyProjectPermissionsDenyAll`、`TestEmptyAllowlistDeniesAll`、`TestProjectPermissionsElementValidation`（P-019）全过 |
| CR-104 | 已修 | **通过** | `registry.ListReadOnly` 替代 `registry.Open`；`TestStatusDoesNotCreatePluginDir` 通过（`.plugin` 未建）；`Serve` 改 `bufio.Scanner`，单行上限 2 MiB |
| CR-105 | 已修 | **通过** | `build.go` 头改回 `v1.0.9-rc.4`；`headerRE` 收紧为合法阶段后缀；`go test ./internal/repocheck` 通过 |
| CR-106 | 已修 | **通过** | `Plugin` 注释改为"以 X-Truss-Token 解析为准"；`CapabilityDeps.Token` 补管理员令牌说明；旧台账 CR-061 补注 |
| CR-107 | 已修 | **通过** | `docs/twc-schemas.md` §6 改为已实现 builtin / MCP，并列出 retry/slots/inputs 真正未覆盖项 |
| CR-108 | **部分** | 接受 | 新增 10 条用例（见下）；仍缺 plugin.call HTTP E2E、build 体限、MCP 超大消息专项与覆盖率提升 |
| CR-109 | 已修 | **通过** | `project_run` 严格解码 + `MaxBytesReader(1MiB)`，`TestProjectRunRejectsInvalidJSON` 通过；`build` 请求体加 16 MiB 上限（超限测试未补） |
| CR-110 | **部分** | 接受 | 只在 `sdk.Call` / `scheduler.Open` 注释写明 Startup 钩子自阻塞限制；锁范围未重构 |

新增用例（全部单独跑过 PASS）：`TestReadWriteLogicalRootsThroughHTTP`、`TestReapIdleSkipsInFlightCall`、
`TestProjectRunRejectsInvalidJSON`、`TestProjectRunClearsWriteDeadlineForLongRun`、
`TestRunProjectPublisherlessPlugin`、`TestLoadReappliesActiveRunRoots`、`TestEmptyProjectPermissionsDenyAll`、
`TestStatusDoesNotCreatePluginDir`、`TestEmptyAllowlistDeniesAll`、`TestProjectPermissionsElementValidation`。

---

## 独立探针（验收自带，已删除）

### CR-097 修好后的 SDK 请求形状

```text
SDK 现在发的形状: fs.read + workspace:x.txt          -> 200 {"data":"WS-DATA"}
旧 SDK 的形状（不再发送）: workspace.read                -> 403 {"error":"capability: 能力未声明"}
SDK 现在发的写形状: fs.write + workspace:y.txt        -> 200 {"data":null}
```

SDK 源码里 `capabilityForPath` 已删除，`ReadFile` 固定发 `fs.read`、`WriteFile` 固定发 `fs.write`；
`capability.Host.prepare → capForRoot` 按 path 前缀要求 `workspace.read` / `project.read` / `run.read`。
旧形状 403 是预期（已经没有客户端再发这种形状；能力名现在只有宿主一处事实来源）。

### CR-098 修好后的 ReapIdle

```text
调用进行中 ReapIdle -> []（Stop 次数=0）
调用结束后 ReapIdle -> [slow@1.0.0]（Stop 次数=1）
```

`scheduler.Call` 现在 `beginCall()` + `defer endCall(); touch()`；`ReapIdle` 候选条件加了 `!inst.busy()`。

---

## 基线复核

- HEAD `2e91fe9`，工作区干净；`go vet ./...`、`gofmt -l cmd internal sdk twc` 无输出；
- `go test ./...`：全部 ok（`-count=1` 重跑）。
- 实测 **pass = 323（顶层 248 + 子测试 75）+ 1 skip**（`capability.TestSymlinkEscapeRejected`，环境限制）。
  - RESULT 顶部写"325 个 PASS（251 顶层 + 74 子测试，1 环境 skip）"、ROADMAP 顶部也是 325。
    在干净 worktree 里对 `fc78c04` 实测是 **313 pass（238 + 75）+ 1 skip**（不是上一轮记录里的 315）；
    加 10 条新用例正好 = 323。**建议把 RESULT/ROADMAP 的用例数改成实测口径 323 / 248 / 75**
    （不影响验收结论，是计数口径/笔误）。
- 新测试没有删除或改名；测试函数集合 = 评审基线 244 个 + 新增 10 个 = 254 个。

---

## 非阻塞残留（记录，供后续排期）

| 项 | 说明 |
|---|---|
| CR-102 / 108 / 110 | 按 RESULT 的"部分"接受；归属 M25 / 后续 CR |
| CR-099 附带 | `pluginconfig.Resolve` 仍用 `proj.Plugins[id]` 精确查表（`id` 已 lower publisher），混合大小写的 `project.json` plugin 键仍会查不到 config（本轮只修了 `runProject` 的匹配） |
| CR-104 附带 | `registry.ListReadOnly` 不校验 `index.version`、也不按 `List()` 的 name/version 排序（MCP status 的展示顺序变回文件顺序） |
| 计数 | RESULT/ROADMAP 的 325 与实测 323 不一致（见上） |
| 文件头 | 本轮改过的非测试 Go 文件头仍写 `v2.0.0-alpha`（按"最后实质编辑版本"口径可在下一轮统一审计；非阻塞） |

## 下一步

1. 按 ROADMAP §0.2：本轮 CR 结束 + 验收通过 → 去掉 `.N`，版本落到 **`v2.0.3-beta`**，
   同步 ROADMAP 顶部（当前版本 / 发布阶段 / 变更记录）；
2. 遗留项按 RESULT 的归属继续：CR-102 → M25（retry/slots）；CR-108 → 后续 CR 的测试补齐；
   CR-110 → 后续 Open 锁范围重构；以及 CR-099/104 的两个附带小项。
