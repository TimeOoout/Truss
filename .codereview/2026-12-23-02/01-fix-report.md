# 2026-12-23-02 修复记录（待独立复验）

- 基线：`7cafdfd`
- 状态：CR-361～CR-370 已修复并补回归测试；**未做独立复验**，本轮保持 `open`。

## 代码修复

- **CR-361**：`handleBuild` 的 Files 模式在构造 `srcDir` / `RemoveAll` / 写源码之前执行 `checkPublisherPath`（空 publisher 仍落 `unknown`）；新增 `sourceDirFor` 断言目录位于 `<data>/src/` 内；`parseIdentity` 拒绝 name `.`。新增非法 publisher 不删除 data 外哨兵目录的回归测试与 publisher 合法/非法表测。
- **CR-362**：`guardedToolEvent` 的只读命令前缀分支统一要求无 `&|;<>`$()` shell 元字符；新增 `;`、`&&`、管道、`$()` 链式写命令均触发 round guard 的回归用例。
- **CR-363**：Python SDK `do_POST` 在 `__truss_event` / tool 分流前统一从 `X-Truss-Call-Depth` 解析并写入线程局部 `_call_ctx.depth`，删除工具分支重复设置；新增真实 Python 子进程 + 假宿主 `/v1/bus/publish` 回归测试，事件 handler 发起 publish 携带深度 2。
- **CR-364**：`internal/platform/runtime` 新增 `WithoutWasmCallMarker(ctx)` 上下文视图；`busPublish` 的 `AfterCallByName` 延迟自订阅 ctx 在 `WithoutCancel` 后剥离旧 `wasmCallKey` 同时保留 depth；补上下文回归测试。
- **CR-365**：`recoverCrashState` 对 active started round 的 journal 文件存在但不能通过 `Journal()` 时，备份原字节到 `.json.corrupt-*`，写合法 `failed` 终态 journal（handoff.summary 说明损坏与备份）、推进 StateVersion 并清空 active；`writeJournal` 临时文件在 rename 前 `Sync()`。补 0/坏 JSON 的 `OpenStore` 恢复后可重新 start 的测试；原以损坏 journal 注入失败的 app 测试改为验证恢复语义（reconcile 测试）及损坏 rounds.json 注入（unregister 测试）。
- **CR-366**：`Policy.consumeApproved` 返回 Consume 的 bool；Host.prepare 只取一次 runID，根/路径验证后调用并检查 false 即 `ErrDenied`；补 32 goroutine 并发 once 文件能力仅一成功测试。
- **CR-367**：`requireAdminV1GET` 对 `/v1/` 的方法保护扩为 GET 与 HEAD；补 middleware 测试（无 token HEAD 403、带 token 放行）。
- **CR-368**：httpapi 引入 `pluginActivationMu` 与 `installSerialized` / `uninstallSerialized`，把 install/uninstall→LastActivation 读取放入同一临界区，handleBuild 安装路径也走该 helper；补并发安装/卸载 activation 窗口不重叠测试。
- **CR-369**：`AnswerRun` 先校验 `Status == "waiting"` 且 `FinishedAt == nil`；`RecoverInterruptedRuns` 恢复失败 run 时清空 `PendingDecision`；补已终止 run 的 answer 被拒且不写 answer 文件的测试，并增强 runstore recovery 断言。
- **CR-370**：`runhost.Service.Run` 在 RegisterRun 返回错误时持久化 failed run record 并立即返回错误（defer UnregisterRun 清理部分注册），不再执行 workflow 后在 journal check/decision 处改判失败；补断言 builtin 未执行、unregister 恰好调用一次、失败记录落盘的测试。

## 本地验证

- `gofmt` 无输出
- `go vet ./...` 通过
- `go test ./...` 通过（含 `sdk/python` 真实 Python 子进程测试）
- `GOOS=linux go build ./...` 通过
- default workflow run `20261223-141615-3861` 全节点通过（version `v2.5.9-alpha`）；交付提交的 CI 结果以远端检查为准。
