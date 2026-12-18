# 05 · 第七轮修复验收（v2 第二轮 CR）

> 对应评审：[README.md](README.md) · 修复记录：[RESULT.md](RESULT.md)
> 评审版本 `v2.1.1-beta.1` → 被验收版本 **`v2.1.1-beta.2`**
> 验收基线：`fadd885`（工作区干净）
> 方法：独立探针（临时、已删）+ 代码核对 + 基线复跑；未修改生产代码

---

## 结论

**通过（有条件）。**

- **3 条 P1 全部实测通过**——CR-120/CR-121 用独立的最小 wasip1 探针（非 SDK，不依赖本轮新增测试）复现了「死循环超时」「不读 stdin 阻塞」两条路径；CR-119 的重入经 `TryLock` 变成立刻报错，不再死锁。
- **P2 已修 6 条、部分 4 条、未修 2 条**；**P3 已修 6 条、部分 2 条、未修 4 条**（均与 RESULT 声明一致）。
- **但本轮修复引入了 1 条新回归（CR-143，P2）**：`TryLock` 把**正常的并发调用**也当作「重入」立即拒绝（修复前这些调用会排队等待）。同时 **3 条 P1 没有任何回归测试**（CR-144），**台账 24 条状态未同步**（CR-145），**CR-121 的能力应答失败路径仍漏了 `setFailed`**（CR-146）。
- 未修的 P2（CR-122 审计、CR-127 venv eager）与 4 条部分项（CR-126/129/130/131）**按 RESULT 如实登记**，归下一轮 / 对应里程碑，不推翻本次 P1 通过。

> 闭合条件（都是小项）：**CR-143 返工**、补齐 P1 回归测试、同步台账。CR-146 可同批。

---

## P1 逐条

| ID | RESULT | 验收 | 独立探针证据（临时 `zz_acc_*_test.go`，已删） |
|---|---|---|---|
| **CR-119** | 已修（TryLock） | **通过（有回归，见 CR-143）** | 并发慢调用进行中发起第二个 Call → 第二个立刻返回 `runtime: wasm 实例正被占用（重入调用被拒）`（0s），不再等锁；重入路径因此不再死锁 |
| **CR-120** | 已修 | **通过** | wasm 内死循环 + `CallTimeout=300ms` → `ErrTimeout`，**elapsed=303ms**；返回后 1.5s 内 `done` 已关闭；再次 Call → `ErrNotRestartable`；Stop 0s。与修复前 5.151s 对比 |
| **CR-121** | 已修 | **通过（主路径）** | wasm ready 后不读 stdin + `CallTimeout=300ms` → `ErrTimeout`「wasm 写请求超时（300ms）」，**elapsed=305ms**；Stop 0s（修复前 >120s）。能力应答写超时路径仍有缺（CR-146） |

---

## 逐项验收（P2 / P3）

| ID | RESULT | 验收 | 依据 |
|---|---|---|---|
| CR-122 | 未修 | 接受（未修） | wasm 桥接仍无审计事件（代码未动） |
| CR-123 | 已修 | **通过（代码级）** | `scheduler.go:519-529` 只允许目标 `declared.tools` 里的名字并拒绝 `__truss_event` |
| CR-124 | 已修 | **通过（代码级）** | `app/bus.go:68` 投递前 `h.Allow(sub, BusSubscribe)` |
| CR-125 | 已修 | **通过（代码级）** | `stack.go:215` `depth := runtime.CallDepth(ctx)+1`（忽略 args）；`sdk/serve_wasip1.go` 的 `__truss_event` 分支补设 `wasmCurrentDepth` |
| CR-126 | 部分 | 接受（部分） | `WithMemoryLimitPages(1024)`（64MiB）+ `lockedBuffer` 64KiB 截断已加；stdout `ReadBytes` 无行上限仍在 |
| CR-127 | 未修 | 接受（未修） | venv 仍 eager（代码未动，RESULT 如实） |
| CR-128 | 已修 | **通过** | `pythonEnvWithTemp` 过滤 `TRUSS_INSECURE` / `TRUSS_HOST_TOKEN` / `TRUSS_HOST_ADDR` / `TRUSS_PLUGIN_CONFIG` |
| CR-129 | 部分 | 接受（部分） | 裸命令名 `LookPath` 已修（`python.go:86-91`）；app 的 `py -3` 回退与「每个名字多命中」仍缺 |
| CR-130 | 部分 | 接受（部分） | 未改（RESULT 如实） |
| CR-131 | 部分 | 接受（部分） | `runGoFmtFix` 已跳过非普通文件（`!d.Type().IsRegular()`）；硬链接未处理（RESULT 如实） |
| CR-132 | 已修 | **通过** | 探针：`café`→`caf`、`中文项目`→`project`、`---`→`project`，只含 ASCII `[a-z0-9._-]` |
| CR-133 | 已修 | **通过** | `dist/v2.1.1-alpha.zip` 内含 `LICENSES/wazero-LICENSE.txt` 与 `golang-x-sys-LICENSE.txt` |
| CR-134 | 已修 | **通过** | `preparePythonRuntime` 拒绝空项 / 换行 / `-` 开头的依赖项 |
| CR-135 | 部分 | 接受（部分） | 探针：`-templates-dir root -template ../outside` 被拒（`未知模板`）；`-list` 只列含 project.json 的目录；**未去重** |
| CR-136 | 已修 | **通过** | `gofmt -l` 改 `CombinedOutput` 并拼进 error |
| CR-137 | 部分 | 接受（部分） | 只改了 `sdk/capability_wasip1.go:10` 注释；该文件头仍 `v2.1.0-alpha`，docs/README/ROADMAP 过期处在（与评审时相同） |
| CR-138 | 已修 | **通过** | `.gitignore` 加 `__pycache__/`、`*.py[cod]`；`git ls-files` 中 `.pyc` 数 = 0 |
| CR-139 | 未修 | 接受（未修） | 未改 |
| CR-140 | 未修 | 接受（未修） | 未改 |
| CR-141 | 未修 | 接受（未修） | 未改 |
| CR-142 | 未修 | 接受（未修） | 未改 |

---

## 本次验收新增

### CR-143（P2）`Wasm.Call` 的 `TryLock` 把正常并发调用也当作「重入」立即拒绝

- **位置**：[internal/runtime/wasm.go:353-355](../../internal/runtime/wasm.go#L353-L355)
- **现象**：`if !w.callMu.TryLock() { return fmt.Errorf("…正被占用（重入调用被拒）") }`。`TryLock` 不区分「同一调用栈里重入」与「另一个调用者正在并发调用」；后者在修复前是 `Lock()` 排队等待。
- **探针**：一个 wasm 慢调用进行中（约 400ms+），另一个 goroutine 发起第二个 Call → 第二个 **0s 立即失败**：`runtime: wasm 实例正被占用（重入调用被拒）`。修复前它会等待第一个完成。
- **影响**：wasm 插件不再支持并发调用。可能同时打到一个 wasm 实例的路径：并发 HTTP 请求 / `/v1/plugin/call`、并行 workflow 节点、事件总线投递给正在处理别的调用的 wasm 订阅者、工具 A 调 B 时 B 又在处理请求。它们现在全是「一错一」（错误还提示"重入"，会误导排查）。
- **建议**：只对**同一调用栈的重入**报错，对正常并发排队：
  - 在 `Wasm` 上标记「正在处理宿主能力回调」（例如 `replyCapability` 期间置 `inCapability=true`）—— `TryLock` 失败且 `inCapability` 为真才判重入；否则用带 ctx 的等待（`select` 一个容量 1 的 channel / `Lock` 前 `ctx.Err` 检查）排队；
  - 或者把能力处理移出 `callMu`（单读 goroutine + 每 id channel 的模型），从根本上消除重入。
- **备注**：这是修复 CR-119 引入的回归；不推翻 P1「不再死锁」的结论，但应在下一批修掉。

### CR-144（P3）本轮修复没有任何回归测试

- **位置**：`git show fadd885 --name-only` 无 `*_test.go`；RESULT.md 末尾自认「P1 修复未新增专门回归测试（后续轮次补）」。
- **现象/影响**：三条 P1 的修复（TryLock、CloseOnContextDone + runCancel、writePipe）与 CR-123/124/125/128/132/134/136 等修改**都没有测试守住**；CR-143 这种副作用正是没有「并发/重入」用例的直接结果。CONVENTIONS §5 要求提交前有测试；现有 `go test` 348 pass 全是修复前就有的用例。
- **建议**：至少补 3 条 wasm 回归（死循环超时在 ~超时返回且 done 关闭；不读 stdin 写超时；重入被拒 + 并发调用排队），加 CR-123/124 的越权/撤权用例。

### CR-145（P3）台账没有随 RESULT 更新

- **位置**：[`.codereview/bugs/2026-12-18.md`](../bugs/2026-12-18.md) 的 CR-119～142 各行仍写 `**状态**：待修（第七轮 CR-xxx）`，`修复` 列为空；而 [RESULT.md](RESULT.md) 已给出已修/部分/未修。`.codereview/README.md` 索引与 ROADMAP 已更新（`v2.1.1-beta.2`），台账没有。
- **建议**：按 RESULT 把 24 条的「状态 / 修复」两列补齐（含本次新增的 CR-143～146 待修项）。

### CR-146（P3）CR-121 残余：能力应答写超时后不 `setFailed`/`shutdown`

- **位置**：[internal/runtime/wasm.go:447-449](../../internal/runtime/wasm.go#L447-L449)（`replyCapability` 返回错误后直接 `return nil, err`）
- **探针**：wasm 在 ready 后读一条请求、发一行 `host_id` 能力请求、然后死循环不读应答；`CallTimeout=300ms` → Call 300ms 后返回 `runtime: 写 wasm 能力应答失败: context deadline exceeded`，但 `w.failed=false`、`w.stopped=false`；Stop 0s（能清掉）。
- **影响**：`writePipe` 超时留下的写 goroutine 仍阻塞在该 PipeWriter 上；实例被标记为仍可用，后续 Call 会再次进入同一路径，每次泄漏一个 goroutine 直到 Stop/下次超时清理。不像 CR-121 主路径那样永久阻塞宿主，但状态不一致。
- **建议**：`replyCapability` 的 error 分支与请求写超时分支一致：`setFailed` + 有界 `shutdown`。

---

## 基线（`fadd885`）

```text
go test ./... -count=1 -v       348 PASS（273 顶层 + 75 子测试），2 SKIP，0 FAIL
go vet ./...                    exit 0
gofmt -l cmd internal twc sdk   clean
release (-trimpath -s -w -X main.version=v2.1.1-beta.2)  12,219,392 B（与 ROADMAP 一致）
dist/v2.1.1-alpha.zip           含 LICENSES/（wazero、golang-x-sys）
```

- 2 个 SKIP 与评审时一致：`TestSymlinkEscapeRejected`（无权限）、`TestPythonRuntimeCall`（本机无可用 Python）。RESULT/ROADMAP 的 349 pass / 1 skip 是 `TRUSS_PYTHON=完整 Python` 的口径，本机 348/2，不是回归。
- 本轮没有新增 `_test.go`（见 CR-144）；评审用的 `zz_acc_*` 探针已全部删除，`git status` 干净。

---

## 条件与后续

1. **CR-143**：把「重入拒绝」与「并发排队」分开（或彻底移出 callMu）——这是 P2 回归，闭合前必须处理；
2. **CR-144**：补 P1 回归测试（至少 3 条 wasm）；
3. **CR-145**：台账按 RESULT 回填 24 条状态 + 新增 CR-143～146；
4. **CR-146**：`replyCapability` 失败路径补 `setFailed`/`shutdown`（可同批）；
5. 未修的 P2/P3（CR-122、CR-127、CR-139～142 与部分项 126/129/130/131/135/137）按 RESULT 登记，留下一轮或对应里程碑；不阻断本轮 P1 验收。

> 上述 1–4 完成后可写 `06-acceptance-2.md` 做最终确认，并按 §0.2 落 `v2.1.1-beta`。
