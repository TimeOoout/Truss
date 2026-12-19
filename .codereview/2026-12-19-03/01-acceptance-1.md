# 第十一轮修复验收（第一次）

> 对应：[RESULT.md](RESULT.md)（CR-198～209）· 修复提交：`3e693a7..c10b28e`
> 评审版本 `v2.3.0-beta.1` → 被验收版本 **`v2.3.0-beta.2`**
> 验收基线：`c10b28e`（工作区干净；上一验收基线 `7efeda2`）
> 方法：代码核对 + `gofmt` / `go vet` / `go test ./...` / `go test -race`（按新 CI step 范围）+ 单测计时复现

## 结论

**不通过（暂缓闭合）。** 第十轮 P1 三条（CR-198/199/200）与 P2/P3 的主要修复方向正确、代码到位，但存在两个阻塞项与一个验收缺口：

1. **CI 必红**：本轮把 `./internal/runtime` 加入 `-race` step（`ci.yml:31`），实测 `TestWasmRuntimeHandleFS/large-file-chunks-without-whole-file-memory` 在 race 下必超时失败（62.5s，超过 `CallTimeout` 30s；非 race 16.0s 通过）。
2. **状态不实**：RESULT 标 CR-207"已修"，但 `internal/mcp/tools.go` 自 `7efeda2` 起无任何提交，代码仍是 `first := offset > 0` 无条件丢首行。
3. **零回归测试**：`7efeda2..HEAD` 变更文件里 `_test.go` 数量为 0，CR-198～206 全部只能靠阅读验证；阻塞项 1 正是新 CI step 未实跑的后果。

## 逐项验收

| ID | 结果 | 证据/说明 |
|---|---|---|
| CR-198 | 通过（有备注） | python_lazy.go 恢复 WithCancel(ctx) 保留 deadline/cancel；scheduler.Instance.startCancel，Stop 在拿 openMu 前 cancel；startOne 失败且已 stopped 返回 ErrStopped。备注：cancel 扫描若早于 startCancel 写入会退化为等 10 分钟，有界不挂死。 |
| CR-199 | 通过（有缺口） | Host.ResetUsage 保留 openHandles；runProject 每次 run 全量重置，stack.open 每次 open 重置目标插件。缺口：plugin.call CallDependency 自动 Open 不走 stack.open 不重置；open 不重置被顺带拉起的硬依赖（P3 可接受需记录）。 |
| CR-200 | 通过（语义偏差） | Go SDK postHost 补 X-Truss-Call-Depth；自订阅延迟投递用 WithoutCancel(childCtx)+30s 保留深度。遗留：exec publish SDK +1、宿主投递再 +1 只允许 1 跳，wasm 允许 3 跳；建议 SDK publish 不 +1 并补 A→B→C 转发测试。 |
| CR-201 | 通过 | capabilityFns 增加 OpenFile → fs.read |
| CR-202 | 通过 | 空 .lock 仅 mtime > 5s 清理，双实例窗口关闭。 |
| CR-203 | 通过（性能备注） | 安装前整树备份 .plugin + oldRecords，升级/批量/save 失败完整恢复。备注：每次复制整个 .plugin；崩溃残留 .install-backup-* 未清理是小问题。 |
| CR-204 | 通过 | probe 失败/不支持 Range 回退 single；single LimitReader 封顶 512 MiB。 |
| CR-205 | 通过（风险备注） | 能力端点 body 128 MiB 覆盖最坏 6× JSON 转义；持有插件令牌可发 128 MiB 放大内存，后续可改 base64。 |
| CR-206 | 通过 | Record.FileHashes 覆盖 entry / manifest.json / 附加 .py；loadInstalled 逐个校验；旧记录兼容只校 entry。 |
| CR-207 | **未通过** | 代码未改：internal/mcp/tools.go:280 仍为 `first := offset > 0`，无前一字节判断；git log 无提交；RESULT 状态不实。 |
| CR-208 | 通过（部分） | demo 页文案与注释已改；无 token 首次打开只读接口 403 属设计取舍，接受。 |
| CR-209 | 部分 | -race 覆盖扩至 runtime/httpapi/twc；runtime 失败导致 CI 必红；staticcheck/gosec/覆盖率未加（已声明边界）。 |

## 阻塞项（闭合前必须处理）

- **B1（CI）**：`go test -race -run 'TestWasmRuntimeHandleFS/large-file' ./internal/runtime` 实测超时 30s（总 62.5s）；非 race 16.0s 通过。修法：测试内调高 CallTimeout（≥120s）或 race 下缩小 fileSize/块数，或 testing.Short 并在 race step 加 -short。
- **B2（CR-207）**：补实现（Seek 前检查 offset-1 字节是否为 \n，是则不丢首行）并更新测试/台账；或更正 RESULT 状态。
- **B3（测试）**：为 CR-198（并发 Stop 取消启动中插件）、CR-199（quota reset）、CR-200（bus depth + 自订阅）、CR-202（锁 mtime）、CR-203（安装回滚）、CR-206（FileHashes）各补至少一条回归测试。

## 未修/残留（接受，不阻塞闭合）

- CR-162/163/167/172/174/178/180/183/187/191/193/195/196：沿用 2026-12-19-02/RESULT.md 的接受边界。
- 本轮新增残项（P3，记录不阻塞）：CR-199 自动 Open 路径不重置配额；CR-200 exec/wasm 事件深度语义不一致；CR-205 128 MiB 内存放大；CR-203 安装备份性能。

## 基线（c10b28e）

```text
gofmt -l cmd internal twc sdk                无输出
go vet ./...                                 通过
go test ./...                                全通过（internal/runtime 39.9s，其余均快，0 fail）
go test -race ./internal/capability          通过
go test -race ./internal/bus                 通过（缓存）
go test -race ./internal/scheduler           通过
go test -race ./internal/app                 通过
go test -race ./internal/httpapi             通过
go test -race ./internal/runtime             失败：TestWasmRuntimeHandleFS/large-file 30s 超时（62.5s）
go test -race ./twc/round ./twc/workflow     本次未跑（CI step 已包含）
变更中 _test.go 数量                          0
```

- 所有检查在干净工作区执行；验收阶段未改生产代码。
- 阻塞项 1 的失败已在单测级复现两次（全量 race 一次 + -run 单测一次），非偶发抖动。

## 验收后动作

- 本轮（第十轮 CR，CR-198～209）**暂不闭合**，版本维持 `v2.3.0-beta.2`；修掉 B1/B2/B3 后发起第十一轮第二次验收。
- 复验只需重跑：go test -race（含 runtime/httpapi/twc 完整 CI 范围）+ go test ./... + CR-207 行为验证 + 新增回归测试确认。
- 验收通过后再在 ROADMAP.md / .codereview/README.md 登记闭合与版本号变更。
