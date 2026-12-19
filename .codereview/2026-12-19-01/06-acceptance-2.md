# 06 · 第八轮修复验收（第二次 / 最终）

> 对应：[05-acceptance.md](05-acceptance.md)（第一次，不通过）· 修复提交：`897a6a8`
> 评审版本 `v2.2.1-beta.1` → 被验收版本 **`v2.2.1-beta`**（按 ROADMAP §0.2 去 `.N`）
> 验收基线：`897a6a8`（工作区干净；上一验收基线 `501eb98`）
> 方法：代码核对 + `go test` / `go vet` / `gofmt` / project & workspace check / release 构建 + 独立临时探针（已删除）

## 结论

**通过。第八轮 CR（v2 第三轮 CR）闭合。**

上次不通过的唯一原因是 **CR-157**（O_EXCL 锁文件无 stale-lock 恢复）。修复提交把 `O_EXCL` 换成 OS 文件锁（Unix `flock` / Windows `LockFileEx`）：锁随进程退出/强杀自动释放，遗留的 `.truss/rounds.lock` 文件不再阻塞下一轮。独立探针确认：

- 预先写入一个 `.truss/rounds.lock`（旧实现留下的 stale 文件）后，`Start` 成功；
- 正常 `FinishFenced` 后第二轮 `Start` 成功（文件存在但 OS 锁已释放）；
- `TestConcurrentStartOnlyOneSucceeds` 仍通过（8 并发只 1 成功）；
- `GOOS=linux GOARCH=amd64 go build ./...` 通过（`lock_unix.go` `syscall.Flock` 可编译）。

## 逐项验收

| ID | 结果 | 证据/说明 |
|---|---|---|
| CR-147 | **通过** | 空 round id / fencing 0 / `Finish` 旧入口均不再绕过；CLI/MCP 使用带 token 的 finish；MCP schema required round+fencing |
| CR-148 | **通过** | `TestConcurrentStartOnlyOneSucceeds` 通过；OS 锁（`lock_unix.go`/`lock_windows.go`）替代 O_EXCL，锁文件存在不再阻塞（stale 探针） |
| CR-149 | **通过** | `checked()` 对五个工具非零退出抛错；fresh Python selfcheck 通过五节点；`go test` 全绿 |
| CR-150 | **通过** | `truss ... twc context -node check` exit 0 输出 JSON |
| CR-151 | **通过** | `round_finish` schema 补 fencing/artifacts/next/openQuestions，required round+fencing；`TestMCPRoundTools` 通过 |
| CR-152 | **通过** | `ContextPack` 传播 `load` 错误 |
| CR-153 | **通过** | `repo_workflow_selfcheck.py` 使用 per-pid cache；fresh 运行成功（临时 cache 已清理） |
| CR-154 | **通过** | `docs/demo.md`、`docs/architecture.md` 安全表已改为用户手填 token / Host 白名单 |
| CR-155 | **部分（P3，接受）** | 主要文档已修；仍有 `ROADMAP.md:220` M30 行旧词（lease/fencing 后置、context pack 裁剪待做）、`internal/httpapi/localhost.go:3` 旧注释（首页注入 token）等；不影响功能 |
| CR-156 | **通过** | `newID` 传播 `rand.Read` 错误 |
| CR-157 | **通过** | OS 文件锁（`flock`/`LockFileEx`）；stale 文件探针通过；并发 Start 测试通过；Linux 交叉编译通过 |
| CR-158 | **通过** | `bugs/2026-12-19.md` 的 CR-147～159 已回填修复/状态（CR-155 标部分） |
| CR-159 | **通过** | 删除废弃的导出 `Finish` 包装；无残留调用；`go test` 通过 |

## 未修/残留（接受，不阻塞闭合）

- **CR-155（P3，部分）**：`ROADMAP.md:220` 仍保留 M30 旧描述；`internal/httpapi/localhost.go:3` 注释仍写“首页会注入 admin.token”；这些是文档/注释漂移，不影响代码/安全行为。
- 其余原评审 P2/P3 已修或被接受；CR-155 的剩余项留待下一次文档清理。

## 基线（`897a6a8`）

```text
go vet ./...                         通过
gofmt -l cmd internal twc sdk plugins tools   无输出
go test ./...                        361 pass（286 顶层 + 75 子测试）+ 2 skip，0 fail
release (-trimpath -s -w)            12,313,088 B
project check .                      OK（2 个文件）
workspace check .                    OK（3 个文件）
tools/roundselfcheck                 TWC ROUND SELF-CHECK OK
GOOS=linux GOARCH=amd64 go build ./...   通过
```

- 2 skip：`TestSymlinkEscapeRejected`（本机无 symlink 权限）、`TestPythonRuntimeCall`（本机 PATH 无可用 Python）；ROADMAP/RESULT 的 362 pass + 1 skip 是本机差异。
- Python selfcheck：用当前源码构建的二进制 + per-pid fresh data 运行，五节点 `status: ok` 并打印 `PYTHON WORKFLOW SELF-CHECK OK`；临时 cache 目录已删除。
- 所有临时探针文件已删除；`.truss/rounds.json` 恢复评审前内容；验收阶段未改生产代码。

## 验收后动作

- 第八轮 CR 闭合；版本按 ROADMAP §0.2 去掉 `.N`，落到 **`v2.2.1-beta`**（本验收 commit 同步更新 ROADMAP 顶部、§0.2.1 与 README 版本引用）。
- 下一轮 CR 或文档维护可处理 CR-155 剩余的 P3。
- 后续若在 `v2.2.1-beta` 上继续改代码，先进入新的 alpha 周期，不覆盖本次验收版本。
