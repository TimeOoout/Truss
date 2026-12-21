# 05 · 验证证据与复现记录

> 对应评审：[README.md](README.md) · 评审版本：`v2.5.6-beta.1` · 代码基线 `0a626c7`

## 环境与基线

- 评审开始时 `git status --short --branch` 为干净 `main...main/main`。
- 评审范围代码为上一轮验收 `8f4e151`（tag `v2.4.0-beta`）到 `0a626c7`；本轮的 `0a626c7..HEAD` 只有 `.codereview/` 和文档改动（7 文件，无源码改动）。
- `git diff --stat v2.4.0-beta..0a626c7`：113 files changed, 11,687 insertions, 211 deletions（含 ledger）；重点是 M31–M35 的 CLI/template、approvals、REPL/daemon、多项目 runtime、项目级并发。
- 未修改生产源码；评审临时 overlay 测试文件只用于复现，结束后删除，`git status` 恢复干净（本轮归档文件除外）。

## 验证命令

```text
go test ./...                                     全包 ok，0 fail
go vet ./...                                      clean
gofmt -l cmd internal twc sdk truss-plugins       无输出
truss project check .                             OK（4 个文件）
truss workspace check .                           OK（5 个文件）
```

Go 使用工作区工具链 `.truss/.toolchain/go/1.27.5/go/bin/go`（构建缓存设在 `.cache/go-build`）。
本机 CGO 不可用，`go test -race` 无法运行；并发类 CR 以源码锁序分析 + 非 race overlay 探针为证。
未运行真实 MkDocs/Python venv 网络 E2E 与浏览器交互（本轮不涉及它们的改动）。

## 临时探针（均已清理，未留测试到仓库）

1. **模板名称子串（CR-243）**：在系统临时目录用 `bin/truss.exe new project <tmp>/truss` 生成合法项目，`template export` 后 `template import` 到 `demo`；import `exit=1`，报 `模板 ROADMAP 校验失败: [Workflow 链接不存在: demo.project/workflows/default.json ...]`。`quickstart v1` 的导出 JSON 也出现 `"schemaVersion": "twc/{{name}}"`。已实跑。
2. **已有 standalone 项目 `--force`（CR-244）**：`quickstart app` 后 `new project --force app` 与 `template import --force t.zip app` 均 `exit=1`，报 `workspace 中已存在项目 id "app"`。已实跑。
3. **审批 CLI 参数顺序（CR-245）**：`bin/truss.exe approval approve apr-1 -scope run -by agent -reason test -data ...` 返回 `exit=2` 并打印 usage，未到达 HTTP；只有 flags 在 id 之前才可解析。REPL 的注入顺序由 `hostFlagsForREPL` 输出验证为 `-addr ... -data ... list`，`runApproval` 的 `args[0]` 为 `-addr`。
4. **跨 workspace decision 回答（CR-237）**：临时 Go overlay 在项目自有 workspace 建立 waiting decision，`answerRun` 返回 nil，answer 文件只落在主 stack 的 `runsRoot`；2 秒后 run 以 `等待 decision 节点 ask 回答超时/取消: context deadline exceeded` 失败。
5. **同项目 builtin-only 并发（CR-238）**：临时 Go overlay 连续启动同项目两个 decision workflow，两者同时 `waiting`（`countWaitingRuns=2`），且 `ensureProjectContext` 的 `ctx.Spec` 写与另一个 fork 读取存在 data race。
6. **capability Host 串路由（CR-230）**：临时 in-package overlay 用两个带 tag 的 fake Host、两个 token，各 50,000 次并发 `POST /v1/capability`；7 次 HTTP 200 返回了另一 host 的 tag（token-A 得到 B，或反之）。未启用 race detector 的情况下仍出现实际错误结果。
7. **reload 锁反转（CR-231）**：临时 overlay 锁住 `rt.runMu` 后启动 `refreshProjectRuntimes`，再调 `st.pluginsNow()`：400ms 内不返回，释放 `runMu` 后立即完成；决定等待 run 的 `answerRun → getRun → runRoots` 同锁链可无限互等。
8. **项目 runtime 生命周期（CR-232）**：临时 overlay 在项目 runtime 运行插件后触发宿主关闭，项目 scheduler 的 Stop 调用次数为 0 且仍为运行态；`close`/`reapIdle`/`stopAll` 的代码路径也只引用 main `schedNow()`。
9. **陈旧 runtime/policy（CR-235）**：临时 overlay 把项目 `permissions` 从 `["project.write"]` 改为 `[]` 再 run；`pc.Spec.Permissions` 长度已 0，旧 runtime 的 `proj.Permissions` 长度仍 1，`Host.Allow("itest", project.write)` 仍返回 nil（允许）。
10. **Startup hook 审批 runId（CR-241）**：按 `sched.Open` 先于 `registerRun` 的调用顺序核查；`sdk/serve.go` 的 Startup hook 持有 host context，`Host.RequestApproval` 用 `currentRunID()`，当 runID 为空时 `Allow` 的精确匹配与 `RevokeRun` 的非空匹配都不覆盖它。
11. **template 链接逃逸（CR-242）**：临时 Windows 目录用 junction 做 `target/truss.project -> outside`；`template import --force demo.zip target` 退出 0，`outside/project.json` 被替换并创建了 `outside/workflows/default.json`。
12. **模板导入失败回滚（CR-250）**：临时 workspace 含一个损坏 sibling，已有目标有 `.keep`；`template import --force` 退出 1 打印“已回滚”，但目标内新模板文件仍在，`workspace.json` 已回滚。
13. **TRUSS_DATA 相对路径（已评估，不报）**：同机不同 cwd 的 host/CLI 对相对 `TRUSS_DATA` 解析不同，但环境变量本身按调用进程 cwd 解析属预期，不列为本轮缺陷。
14. **`truss stop` 陈旧 PID（CR-246）**：临时安全探针写无关 `powershell Start-Sleep` 的 PID 到临时 `truss.pid`，`stop` 返回 0 且该无关进程已终止。

## 备注

- 以上只证明源码可达性/局部触发，不代表完整生产环境的全部调用链；所有问题均保持 `open`，等待修复轮复验。
- 本轮不自行宣称验收通过；版本仍为 `v2.5.6-beta.1`，CR round 结束后由后续修复/验收流程闭合。

