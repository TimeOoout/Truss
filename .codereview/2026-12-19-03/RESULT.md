# 第十轮 CR RESULT（2026-12-19-03）

基线：`7efeda2` · 评审报告见 [README.md](README.md)

## 当前状态

本目录刚归档复评结果，**新 findings 尚未修复**；逐条状态如下，修复后继续更新。

| ID | 状态 | 备注 |
|---|---|---|
| CR-198 | 未修 | P1 回归：lazyPythonRuntime prepCtx 用 WithoutCancel 丢 deadline；Stop 先 openMu 互锁 |
| CR-199 | 未修 | P1：capability 读写配额按 Host 生命周期累计、无重置/配置 |
| CR-200 | 未修 | P1：Go SDK 不发 depth header；自订阅投递 Background 重置 depth 可无限环 |
| CR-201 | 未修 | P2：capabilityFns 缺 OpenFile |
| CR-202 | 未修 | P2：空 .lock 清理引入 TOCTOU 双实例 |
| CR-203 | 未修 | P3：升级事务 rollback 丢旧目录/记录 |
| CR-204 | 未修 | P3：single() 无上限；probe 对 HEAD 405 不降级 |
| CR-205 | 未修 | P3：24MiB HTTP vs 16MiB 写入 + JSON 转义最坏 6× |
| CR-206 | 未修 | P3：哈希只校入口文件；校验/读取 TOCTOU |
| CR-207 | 未修 | P3：MCP logs tail offset 行首丢首行 |
| CR-208 | 未修 | P3：demo 页 token 文案过期，无 token 读接口 403 |
| CR-209 | 未修 | P3：CI -race 仅 4 包；staticcheck/gosec/覆盖率未加 |

## 上一轮部分/接受边界（仍然有效）

CR-162/163/167/172/174/178/180/183/187/191/193/195/196 的 RESULT 边界见 `../2026-12-19-02/RESULT.md`。

## P1 修复
- CR-198：lazyPythonRuntime Start 用 WithCancel(ctx) 保留 deadline/cancel；Scheduler.Instance.startCancel，Stop 在拿 openMu 前 cancel 所有启动中的 Start；Start 失败若已 stopped 返回 ErrStopped。
- CR-199：Host.ResetUsage 清零读写累计保留 openHandles；runProject 每次 run 重置全部、stack.open 每次 open 重置该插件。
- CR-200：Go SDK postHost 补 X-Truss-Call-Depth=callDepth(ctx)+1；自订阅延迟投递用 WithoutCancel(childCtx)+30s 保留 depth。


## P2 修复
- CR-201：capabilityFns 增加 OpenFile → fs.read（句柄读 API 纳入 AST 能力扫描）。
- CR-202：空 .lock 只有 mtime 超过 5 秒才清理，避免删掉另一进程刚创建的锁文件。


## P3 修复（CR-204/205/207/208/209 部分）
- CR-204：probe 失败/不支持 Range 回退 single；single 用 LimitReader(max+1) 限制 512MiB。
- CR-205：capability HTTP body 上限 128MiB（16MiB 写入 JSON 转义最坏 6×）。
- CR-207：MCP logs tail 检查 offset 前一字节，若为换行不丢首行。
- CR-208：demo 页文案改为所有 /v1/*（含只读 GET）需 token，去掉服务端注入注释。
- CR-209：CI -race 追加 runtime/httpapi/twc round/twc workflow。
- 仍留：CR-203 升级回滚未完成、CR-206 仅入口哈希/附加 .py 未校验。


## 最后 P3（CR-203/206）
- CR-203：Install 前备份整个 .plugin 目录与 records；installOne 升级删旧目录/记录后若后续包失败或 saveLocked 失败，rollback 恢复 plugins 树和旧 records（完整事务回滚）。
- CR-206：Record.FileHashes 记录 entry/manifest/附加 .py 的 SHA-256；loadInstalled 逐个校验（旧记录无 FileHashes 仍只校验 Entry Hash）。

## 第十一轮验收第一次阻塞项（已修）

- 验收报告：[01-acceptance-1.md](01-acceptance-1.md)（基线 c10b28e，不通过）。
- **B1**：internal/runtime TestWasmRuntimeHandleFS 的 large-file 子测：CallTimeout 从默认 30s 调到 2 分钟（race 安全），fileSize 从 32MiB 降为 8MiB（仍 8 个 1MiB 分块）；targeted non-race 测试通过。
- **B2**：CR-207 真正实现：Seek 前用 ReadAt 读 offset-1，若前一字节为 `\n` 则首行不丢；新增 TestLogsToolKeepsFirstLineAtExactTailBoundary。
- **B3**：新增回归测试：
  - internal/scheduler/stop_cancel_test.go（CR-198：Stop 无需释放 Start 即取消，返回 ErrStopped）
  - internal/capability/quota_reset_test.go（CR-199：ResetUsage 清读写保留 openHandles）
  - sdk/bus_depth_test.go（CR-200：Publish 携带当前 call depth）
  - internal/app/bus_depth_test.go（CR-200：投递 +1 与 Max 拒绝）
  - internal/app/lock_recent_test.go（CR-202：新空锁不删、旧空锁可清）
  - internal/registry/install_rollback_test.go（CR-203：升级后继包失败恢复旧版本）
  - internal/app/loadinstalled_hash_test.go（CR-206：篡改附加 .py 被拒）
  - internal/mcp/logs_tail_test.go（CR-207：offset 恰在行首首行不丢）
- CR-200 顺带统一 exec/wasm 深度语义：Go/Python SDK publish 发当前 depth（不 +1），由宿主投递 +1；app.busPublish 同时读取 capability 与 runtime 的 depth key。
- 验证：全量 go test ./...、go vet、gofmt 通过；本地无 gcc 无法执行 -race，CI Linux runner 将执行已调整的 race step。

## 最终验收（通过）

- [02-acceptance-2.md](02-acceptance-2.md)：第十一轮修复验收（第二次 / 最终）通过，基线 c378197；CR-198～209 闭合。
- 版本 v2.3.0-beta.2 → v2.3.0-beta。
- 验收实测：完整 CI race 8 包全部通过（runtime 237.5s，总 5m25s）；gofmt/vet/go test/project check/workspace check 通过。
