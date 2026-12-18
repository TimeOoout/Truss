# v2 第二轮 CR 修复轮 2（验收条件闭合）

> 对应验收：[05-acceptance.md](05-acceptance.md) · 被验收版本 `v2.1.1-beta.2` → **`v2.1.1-beta.3`**
> 基线 `fadd885`；本轮修复后 `go test -count=1 ./...` = **350 pass（275 顶层 + 75 子测试）+ 1 skip**，`go vet` 0，gofmt clean；release 12,219,904 B。

## 闭合条件

| ID | 状态 | 修复 |
|---|---|---|
| **CR-143（P2）** | **已修** | `Wasm.Call` 不再用 `TryLock` 拒绝并发：改用容量 1 的 `callSem` 信号量（`select` ctx 等待，正常并发排队）；用 context 值 `wasmCallKey{}=*Wasm` 标记调用栈，只有同调用栈的重入（能力回调里 Publish 回自订阅）才立即报 `wasm 重入调用被拒`。 |
| **CR-144（P3）** | **已修** | `wasm_test.go` 扩展：`Slow` 并发两个 goroutine 调用应都成功（验证排队、旧 TryLock 会失败）；`Pub` 能力回调重入 `w.Call` 应被拒；`Spin` 死循环 + `CallTimeout=200ms` 应返回 `ErrTimeout`（<2s）且后续 `ErrNotRestartable`；另加 `TestWritePipeTimeout`（无读方管道写超时）。 |
| **CR-145（P3）** | **已修** | `.codereview/bugs/2026-12-18.md` 的 CR-119～146 状态/修复列已按 RESULT/RESULT-2 回填。 |
| **CR-146（P3）** | **已修** | `replyCapability` 的 error 分支（Call 与 Start 两处）现在 `setFailed()` + 500ms 上限 `shutdown`，与请求写超时分支一致；超时写 goroutine 随管道关闭释放并阻止后续调用。 |

## 其他

- 未修/部分项（CR-122/127/139/140/141/142 与 126/129/130/131/135/137）按 RESULT.md 记录，留后续。
- 最终验收由评审会话复核（可写 `06-acceptance-2.md`）；本会话不改验收结论。
