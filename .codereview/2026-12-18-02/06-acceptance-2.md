# 06 · 第七轮修复验收（第二次 / 最终）

> 对应：[05-acceptance.md](05-acceptance.md)（通过，有条件）· 修复记录：[RESULT.md](RESULT.md)、[RESULT-2.md](RESULT-2.md)
> 评审版本 `v2.1.1-beta.1` → 被验收版本 **`v2.1.1-beta.3`**
> 被验收基线：`97d8209`（工作区干净；上一验收 `5a91ab3` / `v2.1.1-beta.2`）
> 方法：独立最小 wasip1 探针（临时、已删）+ 代码核对 + 基线复跑；未修改生产代码

---

## 结论

**通过。第七轮 CR（v2 第二轮）闭合。**

上一轮验收的 4 条条件全部落实，并用独立探针复核：

| 条件 | 结果 | 证据 |
|---|---|---|
| **CR-143**（P2 回归）TryLock 拒绝正常并发 | **通过** | `Wasm.Call` 改为容量 1 的 `callSem`：正常并发用 `select` 排队；用 ctx 值 `wasmCallKey{}=*Wasm` 只标记同调用栈的重入。独立探针：慢调用进行中第二个 Call **排队 700ms 后成功**（修复前 0s 报错），两个调用都返回 `{"ok":true}` |
| **CR-144**（P3）P1 无回归测试 | **通过** | `wasm_test.go` 新增：`Slow` 并发排队、`Pub` 回调重入被拒（含"重入"字样）、`Spin` 死循环 200ms 超时 + `ErrNotRestartable`、`TestWritePipeTimeout`；实跑 `TestWasmRuntimeEcho` 2.73s PASS、`TestWritePipeTimeout` 0.05s PASS（`go test ./...` 349 pass / 本机 2 skip） |
| **CR-145**（P3）台账未同步 | **通过** | `.codereview/bugs/2026-12-18.md` 的 CR-119～146 已按 RESULT/RESULT-2 回填（119/120/121/123/124/125/128/132/133/134/136/138 已修；122/127/139～142 未修；126/129/130/131/135/137 部分；143～146 已修） |
| **CR-146**（P3）replyCapability 失败路径 | **通过** | `wasm.go` 的 Call 与 Start 两条 replyCapability error 分支都 `setFailed()` + 500ms 上限 `shutdown`。独立探针：wasm 发 host_id 后不读应答 → Call 300ms 返回错误，**`failed=true`**，Stop 0s |

没有发现新的回归。

---

## 未修 / 部分（按 RESULT 接受，归后续轮次 / 里程碑）

| 状态 | 条目 |
|---|---|
| 未修 P2 | CR-122（wasm 桥接无审计）、CR-127（venv eager） |
| 部分 P2 | CR-126（stdout 行未限）、CR-129（py -3/多命中）、CR-130（venv 切换窗口）、CR-131（硬链接） |
| 部分 P3 | CR-135（-list 未去重）、CR-137（其余过期文档/头） |
| 未修 P3 | CR-139（busPublish 错误码）、CR-140（twc_apply 链接）、CR-141（测试缺口）、CR-142（buildPython 不注入 SDK） |

这些均已在 RESULT / RESULT-2 / 台账中如实登记，本轮不再开新 ID；后续在下一轮 CR 或 M10/M11 对应里程碑处理。

---

## 基线（`97d8209`）

```text
go test ./... -count=1 -v       349 PASS（274 顶层 + 75 子测试），2 SKIP，0 FAIL
go vet ./...                    exit 0
gofmt -l cmd internal twc sdk   clean
release (-trimpath -s -w -X main.version=v2.1.1-beta.3)  12,219,904 B
internal/repocheck              ok
```

- 2 个 SKIP：`TestSymlinkEscapeRejected`（无权限）、`TestPythonRuntimeCall`（本机 PATH 只有 Microsoft Store alias）。
  RESULT-2 / ROADMAP 的 **350 pass（275 + 75）/ 1 skip** 是 `TRUSS_PYTHON=完整 Python` 的口径，本机 349 / 2 skip，不是回归。
- 本轮新增测试后顶层用例 +1（`TestWritePipeTimeout`），`TestWasmRuntimeEcho` 内新增三条回归断言。

---

## 验收勘误（本次一并修正，只动文档）

| 位置 | 原值 | 改为 |
|---|---|---|
| `ROADMAP.md` 顶部版本/阶段 | `v2.1.1-beta.3` /「最终验收待评审会话」 | **`v2.1.1-beta`** /「v2 第二轮 CR 已验收通过并闭合」 |
| `ROADMAP.md` §0.2.1 第 125 行 | 「当前 `v2.1.0-alpha`」 | 「当前 `v2.1.1-beta`」 |

---

## 后续

- 第七轮 CR 至此闭合，版本按 §0.2 去掉 `.N` 落到 **`v2.1.1-beta`**；此后新的问题进入下一轮 CR（或 M10/M11/M25 收尾）。
- 没有「必须先修才能闭合」的条目；上面列出的未修/部分项是下一轮的输入。
