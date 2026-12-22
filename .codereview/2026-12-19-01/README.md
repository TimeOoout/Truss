# Truss Code Review · 2026-12-19-01（第八轮 CR）

> 返回评审索引：[.codereview/README.md](../README.md)

- **评审日期**：2026-12-19
- **评审版本**：`v2.2.1-beta.1`（从 `v2.2.1-alpha` 进入第八轮 CR；按 ROADMAP §0.2 `-beta.1`）
- **基线**：`main` @ `513051d`，评审开始时工作区干净
- **范围**：`adae670`（`v2.1.1-beta`）→ `513051d`，65 个文件、+2013/−279：
  M30 round stateVersion / lease / fencing / context pack / structured handoff / CLI + MCP / `runs/<round-id>` 隔离；Python dev-workflow 插件与 CI build→install→run 自举；demo token 移除、scheduler reopen、CR 剩余清理。
- **测试基线（本机）**：`go vet ./...` 通过；`gofmt -l cmd internal twc sdk plugins tools` 无输出；`go test ./...` **360 pass（285 顶层 + 75 子测试）+ 2 skip**（`TestSymlinkEscapeRejected` 无 symlink 权限、`TestPythonRuntimeCall` 无 PATH Python）；release 构建 **12,304,384 B**；`project check` / `workspace check` OK。
- **方法**：主审通读 M30 与 Python workflow 关键路径，`go test -json` / `go vet` / `gofmt` / project & workspace check / release 构建 / `tools/roundselfcheck` / `tools/repo_workflow_selfcheck.py`（用现有 Python venv，fresh data）+ 临时探针（全部删除）。
- **评审阶段不要改生产代码**；只改 ROADMAP/README 的当前版本引用、新增本目录与 bugs 台账。未做：Linux/macOS 实机、真实浏览器、`-race`（Windows + CGO_ENABLED=0）、修改源码来制造失败测试。
- **验收状态**：**通过（第八轮 CR 闭合，`v2.2.1-beta`）**；第一次不通过见 [05-acceptance.md](05-acceptance.md)，最终验收见 [06-acceptance-2.md](06-acceptance-2.md)。

> 本机 2 个 skip 与 ROADMAP 的 361 pass / 1 skip 之差是环境：本机不能创建 symlink，且 PATH 的 `python` 是 Microsoft Store alias；`tools/repo_workflow_selfcheck.py` 用现有 venv 可跑通。详见 [04-evidence.md](04-evidence.md)。

---

## 结论摘要

**P0 2 条；P1 2 条；P2 4 条；P3 2 条。**

最严重的问题不是缺少功能，而是 M30 的两个核心不变量尚未成立：

1. **CR-147（P0）**：`Finish` / `FinishWithHandoff` 只有在 `roundID` 非空、`fencing != 0` 时才检查；`Finish` 直接传 0，CLI 的 `-fencing` 默认 0，MCP schema 甚至没有 fencing 字段。**不传 round id、不传 fencing 就能结束任意 active round**（临时测试已复现）。
2. **CR-148（P0）**：`twc/round` 的 load→改→save 没有进程间锁/CAS；两个并发 `Start` **都成功**（10/10 次探针），只有一个 round 留在磁盘；并发 finish 也会丢 stateVersion 递增。原子写只保证“文件不半写”，不保证“并发的读改写不丢”。
3. **CR-149（P1）**：Python `dev-workflow` 的 `go-test` / `go-vet` / `cross-build` / `doc-sync` 在命令失败时返回 `{"ok":false,"exitCode":N}`，但 `twc/workflow` 只把非 nil error 当失败；CI 自检只数 `"status": "ok"`。**测试/vet/build 失败仍会得到 `PYTHON WORKFLOW SELF-CHECK OK`**。
4. **CR-150（P1）**：文档/开发记录说的 `truss twc context -node ...` 没有路由；`runTWC` 只接 `round` 与 `plan`，实际命令 exit 2；只有未公开的 `truss twc round context` 能跑。

## P0

| ID | 问题 | 位置 |
|---|---|---|
| [CR-147](01-round-protocol.md#cr-147) | fencing/round id 校验可被默认 0/空绕过，旧会话可结束当前 round | [round.go](../../twc/round/round.go#L226-L257)、[twc_round.go](../../cmd/truss/twc_round.go#L57-L69)、[tools.go](../../internal/mcp/tools.go#L299-L316) |
| [CR-148](01-round-protocol.md#cr-148) | round state 无文件锁/CAS；并发 Start 全部成功，stateVersion 可丢更新 | [round.go](../../twc/round/round.go#L74-L116)、[Start](../../twc/round/round.go#L194-L223)、[Finish](../../twc/round/round.go#L242-L290) |

## P1

| ID | 问题 | 位置 |
|---|---|---|
| [CR-149](02-python-workflow-ci.md#cr-149) | dev-workflow 工具的 `ok:false` 被 workflow 当成功；CI 五节点自检可假绿 | [plugin.py](../../plugins/dev-workflow/plugin.py#L18-L51)、[workflow.go](../../twc/workflow/workflow.go#L129-L153)、[repo_workflow_selfcheck.py](../../tools/repo_workflow_selfcheck.py#L97-L107) |
| [CR-150](01-round-protocol.md#cr-150) | `truss twc context` 子命令未接入 dispatch，exit 2 | [twc.go](../../cmd/truss/twc.go#L24-L30)、[twc_round.go](../../cmd/truss/twc_round.go#L21-L36) |

## P2

| ID | 问题 | 位置 |
|---|---|---|
| [CR-151](01-round-protocol.md#cr-151) | MCP `round_finish` schema 未声明 fencing 与 handoff 字段（代码却支持），MCP 客户端按 schema 无法用 fencing/handoff | [tools.go](../../internal/mcp/tools.go#L61)、[roundFinishTool](../../internal/mcp/tools.go#L299-L316) |
| [CR-152](01-round-protocol.md#cr-152) | `ContextPack` 忽略 `rounds.json` 解析错误，损坏状态被报告为 `stateVersion=0` | [round.go](../../twc/round/round.go#L355) |
| [CR-153](02-python-workflow-ci.md#cr-153) | `repo_workflow_selfcheck.py` 固定复用 `.cache/pywf-selfcheck/data`，复跑因已有插件 `install` 返回 HTTP 400；并非真正临时数据目录 | [repo_workflow_selfcheck.py](../../tools/repo_workflow_selfcheck.py#L53-L59)、[install](../../tools/repo_workflow_selfcheck.py#L91-L96) |
| [CR-154](03-docs-and-repo.md#cr-154) | demo token 移除后安全文档仍写“服务端注入 admin token”（`docs/demo.md`、`docs/architecture.md`） | [demo.md](../../docs/demo.md#L15-L17)、[architecture.md](../../docs/architecture.md#L242) |

## P3

| ID | 问题 | 位置 |
|---|---|---|
| [CR-155](03-docs-and-repo.md#cr-155) | M30/MCP 文档与文件头仍写“未开始/后置/只读”，与本轮实现不符 | [ROADMAP](../../ROADMAP.md#L220)、[architecture.md](../../docs/architecture.md#L12)、[localhost.go](../../internal/httpapi/localhost.go#L1-L5)、[README](../../README.md#L27) |
| [CR-156](01-round-protocol.md#cr-156) | `newID` 忽略 `crypto/rand.Read` 错误；失败时退化为同一秒内固定 ID（碰撞/可预测） | [round.go](../../twc/round/round.go#L126-L130) |

---

## 已核实无问题（节选）

- **demo token 移除**：搜索 `__TRUSS_ADMIN_TOKEN__` / `adminTokenPlaceholder` / `Token: deps.capability.Token` 已无写入路径；`GET /` 302 到 `/demo/`，`/demo/` 只注入 version/dataDir；`TestIndexPageHasNoInjectedToken` 通过。文档漂移是 CR-154。
- **scheduler reopen**：`Close` 后重新 `Open` 走 factory 重建一次性运行时，`TestOpenAfterCloseRecreatesRuntime` 通过；`ReapIdle`/`Start` 相关既有测试全绿。
- **CR-140 路径守卫**：临时 Windows junction 探针确认 `ensureNoSymlinkPath` 对 junction 经 `!IsDir()` 拒绝（没有通过 `ModeSymlink`，但结果仍 block），探针通过后已删除。
- `project check .`：OK（2 个文件）；`workspace check .`：OK（3 个文件）；`tools/roundselfcheck`：`TWC ROUND SELF-CHECK OK stateVersion=3 node=check`（随后恢复 `.truss/rounds.json` 并删除新 run 目录）。
- Python workflow 自检用 fresh data 可跑通五节点（check/test/vet/cross-build/doc-sync 均 `status: ok`）——但“失败时是否也报 ok”由 CR-149 的探针证明。

---

## 阅读顺序

1. [01-round-protocol.md](01-round-protocol.md)：CR-147/148/150/151/152/156（M30 核心）
2. [02-python-workflow-ci.md](02-python-workflow-ci.md)：CR-149/153（Python 自举与 CI 自检）
3. [03-docs-and-repo.md](03-docs-and-repo.md)：CR-154/155（demo/token 与 M30 文档）
4. [04-evidence.md](04-evidence.md)：命令、基线、临时探针输出与清理记录

---

## 建议修复顺序

1. **CR-147 + CR-148**：先让 round 协议真正安全（fencing/round id 必填；锁或 CAS），否则 M30 的 stateVersion 只是单进程顺风时的乐观并发；
2. **CR-149**：让 workflow 节点失败传播到 `truss run` 与 CI 自检；补一个失败用例；
3. **CR-150 + CR-151**：CLI/MCP 入口与 schema 对齐；
4. **CR-152/153/154/155/156**：损坏状态、自检可重入、文档同步、ID 随机错误处理。

本轮只评审，不开始修 findings。

补充一致性（迁移）：
- CR-157
- CR-158
- CR-159
