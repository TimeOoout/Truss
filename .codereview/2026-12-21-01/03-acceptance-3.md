# 第十三轮 CR 修复验收（第三次）

> 对应：[01-acceptance-1.md](01-acceptance-1.md)（不通过）· [02-acceptance-2.md](02-acceptance-2.md)（不通过）· [RESULT.md](RESULT.md) · [README.md](README.md)
> 被验收提交：`e5f56e7` → **`19a1b40`**（`c0c9f05`、`e383879`、`19a1b40`）
> 评审版本：`v2.5.6-beta.1`（版本保持，未去 `.1`）
> 验收基线：`19a1b40`（开始时工作区干净）
> 方法：逐项核对三个修复提交 diff + gofmt / go vet / `go test ./...` + project/workspace check + `truss run -workflow default .`（runId `20261221-103510-02d7`，全部节点 ok）+ 临时 overlay/CLI/junction 探针（已清理）
> TWC round：`20261221T103341-db852f36`（workflow `default`，node `check`）

## 结论

**不通过（暂缓闭合）。** 第二次验收的 P1 CR-278 及绝大多数 P2 已正确修复并通过复核：

- CR-278 runtime generation 重试与锁内 Approvals snapshot 到位；
- CR-279 active run 期间不再替换 ApprovalManager；
- CR-280 `-project` 优先级恢复、REPL `.` 正确映射会话项目；
- CR-281/282/283/284/285/286/288/289/290/291 通过本轮复核（CR-287 的 HTTP 停止本身可用）。

但独立探针仍发现 **2 个新 P2 回归**（以及 3 个 P3 残余）：

1. **CR-293 [P2] 目标根目录为 Windows junction 时绕过逐组件安全写**：`writeNewFiles` 只对
   `root` 检查 `ModeSymlink`，junction 在 `os.Lstat` 不置该标志，`safeWriteNewFile` 又不 Lstat
   `root` 本身；`new project --force <root-junction>` / `template import --force` 会把整棵项目
   写到外部目录并 exit 0。内部 junction 已拒绝，但根 junction 仍漏检。
2. **CR-294 [P2] 重复 `truss serve -daemon` 会删掉正在运行 daemon 的 `truss.addr`**：
   `startDaemon` 在检测已有健康 daemon 之前无条件 `os.Remove(truss.addr)`；随后返回
   “已有宿主运行”，但原 daemon 仍在运行且 `truss stop` 因缺少 `truss.addr` 永久失败（CR-287 回归）。
3. **CR-295 [P3]** 模板导出 description 的 `strings.ReplaceAll(spec.Name, "{{name}}")`
   对短项目名（如 `a`）会误改普通单词：`a workspace` → `b workspbce`。
4. **CR-296 [P3]** `project use` 只把会话项目注入 `run`/`approval`；`workflow list/add` 等
   仍从进程 cwd 查找（CR-248 残余范围）。
5. **CR-297 [P3]** CR-292/277 的测试覆盖仍不足，本轮两个 P2 回归均在 `go test ./...` 全绿时仍存在。

按政策，新 P2 未修不能通过；本轮不闭合。

## 逐项复核

| 项目 | 结果 | 说明 |
|---|---|---|
| CR-278 | 通过 | `RuntimeGen` build 前后比对，失效则丢弃并重试；`buildProjectRuntime` 用锁内 snapshot.Approvals，无锁外读。 |
| CR-279 | 通过 | `ensureProjectApprovals` 仅在 `RunMu.TryLock` 成功时刷新 manager；active run 保留旧 manager，run 重建按配置同步。 |
| CR-280 | 通过 | `-project` 重新优先于位置参数；REPL `project use A; run .` 用 `-project A`，显式 `run B` 不被覆盖。 |
| CR-281 | 通过 | 分词器反斜杠全部字面保留；UNC、尾反斜杠、引号内空格均保留。 |
| CR-282 | 通过 | 外层 workspace 中 id/path 都匹配自身时复用条目；child `--force` 可用。 |
| CR-283 | 通过 | `workflow add` 不再先 `MkdirAll`，统一安全写 helper 逐组件检查。 |
| CR-284 | 通过（自身路径） | 内部 junction 的备份/恢复/删除走 Lstat 安全 helper；根 junction 的新绕过见 CR-293。 |
| CR-285 | 通过 | `listenWithFallback` 返回真实可拨号地址（unspecified→127.0.0.1）；port 0 可 daemon ready。 |
| CR-286 | 通过 | `stopAll`/`stopPlugin` Stop 前 invalidate + RuntimeGen++；build 冲突会重试。 |
| CR-287 | 部分（新增 CR-294） | `/v1/admin/stop` + PID 校验 + 取消 context 替换 Kill；但 `startDaemon` 提前删 `truss.addr` 导致重复启动后 `stop` 不可用。 |
| CR-288 | 部分（新增 CR-295） | 正常名称已结构化参数化；短名称 description 全局子串替换仍破坏文本。 |
| CR-289 | 通过 | 目标存在即备份；新建目录清理；workspace 写失败恢复 old。 |
| CR-290 | 通过 | 文档/CLI help/MCP `by` 行为统一为服务端凭据派生。 |
| CR-291 | 通过 | devnote 明确 `/v1/logs` admin-only；`run list/get` 支持项目 token 过滤。 |
| CR-292 | 部分（CR-297） | 新增 actor/spec refresh/UNC/listen/generation 测试，但仍有大量 P0–P2 路径无回归测试。 |
| CR-248 | 部分（CR-296） | `project use` 对 run/approval 生效；workflow list/add 等本地项目命令仍按 cwd。 |
| CR-242 / CR-284 边界 | 新增 CR-293 | 根目标为 Windows junction 时整目录穿越写入外部。 |

其余原 CR（230–233、234、235–241、243、244、245、246、247、249、250–276 中无上述残留者）本轮复核通过；CR-234 的 human-only 保留 ROADMAP 威胁模型下的同用户凭据边界。

## 新增 CR 详情

### CR-293 [P2] 目标根为 Windows junction 时 `writeNewFiles` 绕过逐组件安全写，整项目写到外部目录

- **Where**：[cmd/truss/newproject.go:121-171](../../cmd/truss/newproject.go#L121-L171)、[cmd/truss/template.go:587-620](../../cmd/truss/template.go#L587-L620)
- **Trigger / impact**：`rootlink` 是指向外部空目录的 Windows junction；`truss new project --force <rootlink>` / `truss template import --force <tpl> <rootlink>`。`writeNewFiles` 只对 `root` 做 `os.Lstat` + `ModeSymlink` 检查，但 Windows junction 的 Lstat 不置 `ModeSymlink`（内部 junction 靠 `!fi.IsDir()` 拒绝）；随后 `safeWriteNewFile` 从 root 的子路径开始逐段，从不 Lstat root 本身，于是全部文件穿过 root junction 写到外部目录并 exit 0。
- **Evidence**：临时探针 `new project --force rootlink` exit 0，外部目录出现完整 `.codereview/.devnote/truss.project/truss.workspace/AGENTS.md/ROADMAP.md/.gitignore`；`template import --force` 共用 `writeNewFiles` 同样受影响。
- **Fix direction**：`writeNewFiles`/`safeWriteNewFile` 对 root 本身用目录重解析点检测（Windows `GetFileAttributes` 的 `FILE_ATTRIBUTE_REPARSE_POINT` 或 `os.Lstat` 的 `ModeIrregular`/`IsDir` 组合，不能只查 ModeSymlink），并在任意逐组件路径中拒绝 junction；根目录也应作为组件检查；加 root-junction 负样例测试。

### CR-294 [P2] 重复 `truss serve -daemon` 在健康检查前删除 `truss.addr`，使运行中的 daemon 无法 `truss stop`

- **Where**：[cmd/truss/serve.go:95-104](../../cmd/truss/serve.go#L95-L104)、[cmd/truss/serve.go:176-182](../../cmd/truss/serve.go#L176-L182)
- **Trigger / impact**：先正常启动 daemon，再次执行相同 `truss serve -daemon -data <dir>`。`startDaemon` 在检测已有 PID/健康 daemon 之前无条件 `os.Remove(truss.addr)`；随后 `hostHealthy(addr)` 为 true，打印“已有宿主运行”并返回 1。原 daemon 继续运行且 PID 文件还在，但 `truss.addr` 已丢失；CR-287 后 `stopHost` 强依赖 `truss.addr`，于是 `truss stop` 永久返回“缺少 truss.addr”，只能手工杀进程。
- **Evidence**：独立探针：正常 daemon 启动后重复 startDaemon（exit 1 提示已运行），随后 `truss stop` 报缺少 truss.addr。
- **Fix direction**：在确认无存活 daemon 前不要删除/覆盖 `truss.addr` 与 pid；把“已在运行”检查放在删除之前；stop 缺失 addr 时可从 PID/实例状态恢复或给出明确修复方式；加重复 daemon 启动后 stop 的回归测试。

### CR-295 [P3] 模板导出对 description 的全局子串替换在短项目名时破坏普通单词

- **Where**：[cmd/truss/template.go:284-302](../../cmd/truss/template.go#L284-L302)、[cmd/truss/template.go:305-335](../../cmd/truss/template.go#L305-L335)
- **Trigger / impact**：项目名 `a`（合法）→ 默认 workspace description `a workspace（由 truss new 创建）`；导出时 `strings.ReplaceAll(desc, "a", "{{name}}")` 把 `workspace` 中的 `a` 也替换；导入为 `b` 后得到 `b workspbce（由 truss new 创建）`。project.json description 同样存在子串误替换。
- **Evidence**：临时 `new project a` → export → import `b`，两文件 check 通过但描述文本错误。
- **Fix direction**：不要对自由文本做全名子串替换；只参数化结构化字段（name/title/id/path），description 保持原样或使用模板专用占位符。

### CR-296 [P3] REPL `project use` 不覆盖 `workflow list/add` 等其他项目作用域命令

- **Where**：[cmd/truss/repl.go:136-137](../../cmd/truss/repl.go#L136-L137)、[cmd/truss/newproject.go:600-608](../../cmd/truss/newproject.go#L600-L608)
- **Trigger / impact**：cwd 不在项目里，REPL `project use <projA>` 成功后 `workflow list` / `workflow add ...` 仍调 `runWorkflowCommand(args)`，其 `-dir` 默认 `"."`；报找不到 truss.project 或操作 cwd 的项目。`pwd` 却显示 projA，与“切换当前项目”的文档语义不一致。CR-248 的 cwd/interference 主项已修，但此残留仍在。
- **Fix direction**：让 REPL 会话项目作为这些命令的默认 `-dir`（或仅 cwd 不在项目时注入 `-dir replCurrentProject`），逐项列明受影响范围；加 `project use` 后 workflow list/add 的测试。

### CR-297 [P3] 测试覆盖仍未覆盖多数 P0–P2 回归路径

- **Where**：[internal/app/projects_test.go:226-284](../../internal/app/projects_test.go#L226-L284)、[internal/httpapi/cr13_regression_test.go:69-98](../../internal/httpapi/cr13_regression_test.go#L69-L98)、[cmd/truss/cr13_regression_test.go:59-65](../../cmd/truss/cr13_regression_test.go#L59-L65)
- **Trigger / impact**：CR-292 新增 5 个测试（actor、approval refresh、UNC、listen fallback、generation 递增），但仍缺：build×reload 并发真实测试（只有 generation 单测）、CR-264/266 lifecycle、CR-282 workspace child `--force`、CR-283/284 junction/rollback、CR-293 root junction、CR-294 重复 daemon + stop、CR-273 claim 清理、CR-292 自身清单中多数路径；这两个 P2 回归均在 `go test ./...` 全绿时存在。
- **Fix direction**：为每个 P0–P2 至少补一条旧代码失败、新代码通过的回归测试；优先 root junction、重复 daemon+stop、build×reload。

## 验证基线（19a1b40）

```text
go test ./...                                      全包 ok，0 fail（修复说明称 439 pass）
go vet ./...                                       clean
gofmt -l cmd internal twc sdk truss-plugins        无输出
truss project check .                              OK（4 个文件）
truss workspace check .                            OK（5 个文件）
truss run -workflow default .                      全部 ok（check/test/vet/cross-build/doc-sync/cr/cr-fix/consolidate；runId 20261221-103510-02d7）
cr_ledger.py check                                 OK（审计前 284 findings，全部 fixed）
```

- 本机 CGO 关闭，`go test -race` 未运行；并发/目录边界结论来自锁序/源码 + 临时探针，探针已清理。
- 新增两个 P2 回归均为真实探针复现，而非推测。

## 阻塞项与验收后动作

**B1（P2，必须修）**：CR-293 root junction 目标根绕过，整项目写到外部目录。

**B2（P2，必须修）**：CR-294 重复 `serve -daemon` 删除运行中 daemon 的 `truss.addr`，`truss stop` 失效。

**B3（P3）**：CR-295～CR-297；可在 B1/B2 后作为 P3 记录 ownerRound/backlog 或随修。

**验收后动作**：仍 **不通过、不闭合**；版本保持 `v2.5.6-beta.1`。修完 B1/B2 后发起第四次验收；不改写之前验收/RESULT 的既有结论。
