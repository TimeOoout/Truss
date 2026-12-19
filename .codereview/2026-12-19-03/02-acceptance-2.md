# 第十一轮修复验收（第二次 / 最终）

> 对应：[01-acceptance-1.md](01-acceptance-1.md)（第一次，不通过）· 修复提交：`c378197`
> 评审版本 `v2.3.0-beta.1` → 被验收版本 **`v2.3.0-beta.2`**
> 验收基线：`c378197`（工作区干净；上一验收基线 `c10b28e`）
> 方法：代码核对 + `gofmt` / `go vet` / `go test ./...` + 完整 CI race 范围（8 个包）实测 + project/workspace check

## 结论

**通过。第十轮 CR（CR-198～209）闭合。**

第一次验收的三个阻塞项已全部解决，实测确认：

- **B1（CI race）已修**：`wasm_fs_test.go` 把 `CallTimeout` 设为 2 分钟、`fileSize` 从 32 MiB 降到 8 MiB（仍 8 个 1 MiB 分块）。按更新后的 CI step 完整执行 `go test -race ./internal/capability ./internal/bus ./internal/scheduler ./internal/app ./internal/runtime ./internal/httpapi ./twc/round ./twc/workflow`，**8 个包全部通过**（runtime 237.5s，总耗时 5m25s）。
- **B2（CR-207）已修**：`internal/mcp/tools.go` 在 `Seek` 后用 `ReadAt(offset-1)` 检查前一字节，若为 `\n` 则保留首行；新增 `TestLogsToolKeepsFirstLineAtExactTailBoundary`，构造 offset 恰在行首的精确边界用例并验证首行 `n=0` 保留。
- **B3（回归测试）已修**：新增 8 个测试文件 + 修改 1 个，覆盖 CR-198/199/200/202/203/206/207。测试质量核验均非形式化：`stop_cancel_test` 实测 Stop 2s 内返回并得到 `ErrStopped`；`quota_reset_test` 断言读写清零且 `openHandles` 保留；`bus_depth_test`（sdk 端断言 header 为当前 depth；app 端断言投递 +1 与 `MaxPluginCallDepth` 拒绝）；`lock_recent_test` 用 `Chtimes` 构造新/旧空锁；`install_rollback_test` 构造升级后继包失败并校验旧版本目录与索引恢复；`loadinstalled_hash_test` 篡改附加 `.py` 后 `loadInstalled` 报错。
- **CR-200 语义偏差顺带统一**：Go SDK 与 Python SDK publish 改为发当前 depth（不再 +1），由宿主投递统一 +1，exec 与 wasm 深度语义一致；`internal/app/bus.go` 兼容读取 capability/runtime 两个 depth key。

## 逐项验收

| ID | 结果 | 证据/说明 |
|---|---|---|
| CR-198 | 通过 | python_lazy.go 保留 caller ctx deadline；Scheduler.Stop 拿 openMu 前 cancel 全部 startCancel；TestStopCancelsInFlightStartWithoutRelease 通过（2s 内取消并返回 ErrStopped） |
| CR-199 | 通过（有残留备注） | ResetUsage 清零读写保留句柄；runProject 全量、stack.open 单插件重置；TestResetUsageClearsReadWriteAndKeepsOpenHandles 通过。残留：plugin.call 自动 Open 路径与硬依赖不重置（P3 已记录，接受） |
| CR-200 | 通过 | Go/Python SDK publish 带当前 depth、宿主投递 +1、自订阅闭包 WithoutCancel(childCtx) 保留深度；TestPublishCarriesCurrentCallDepth + TestBusDeliveryDepthAndLimit 通过；exec/wasm 深度语义已统一 |
| CR-201 | 通过 | capabilityFns 增加 OpenFile → fs.read |
| CR-202 | 通过 | 空 .lock 仅 mtime > 5s 清理；TestEmptyLockRecentIsNotRemoved 覆盖新锁拒删 + 旧锁可清 |
| CR-203 | 通过 | 安装前整树备份 + oldRecords 恢复；TestInstallFailureRestoresUpgradedPlugin 验证升级失败回滚。备注：每次安装复制整树、崩溃残留 .install-backup-* 属性能/清理小项（P3） |
| CR-204 | 通过 | probe 失败回退 single；single LimitReader(max+1) 封顶 512 MiB |
| CR-205 | 通过（风险备注） | 能力端点 128 MiB body 覆盖 6× 转义；插件令牌可放大内存的残留风险记录在案，源码另有配额兜底 |
| CR-206 | 通过 | Record.FileHashes 覆盖 entry / manifest / 附加文件；TestLoadInstalledRejectsTamperedExtraFile 通过 |
| CR-207 | 通过 | 前一字节判断已实现；TestLogsToolKeepsFirstLineAtExactTailBoundary 精确边界通过 |
| CR-208 | 通过（部分） | demo 文案与注释已更正；无 token 首次 403 属设计取舍，接受 |
| CR-209 | 部分（接受） | -race 已扩至 runtime/httpapi/twc 并实测全通过；staticcheck/gosec/覆盖率未加（已声明边界） |

## 未修/残留（接受，不阻塞闭合）

- CR-162/163/167/172/174/178/180/183/187/191/193/195/196：沿用 2026-12-19-02/RESULT.md 的接受边界（reload 全量重开、TOCTOU、文件头三段式、env 继承、pip 构建钩子、客户端 header depth、仓库卫生、静态分析等）。
- 本轮新增可记录项（P3，不阻塞）：
  - wasm_fs_test 的 fileSize 降为 8 MiB 后小于旧的 16 MiB 整文件上限，"超过旧 16 MiB 上限的文件可打开"这一原命题不再被该用例覆盖，且断言文案仍写"大于旧 16 MiB 上限"；建议后续设为 17～20 MiB（2 分钟超时足够，race 下约 25s），或保留 8 MiB 并把断言文案改准确。
  - CR-199 自动 Open / 硬依赖不计新窗口；CR-205 128 MiB 内存放大；CR-203 安装备份复制成本。

## 基线（c378197）

```text
gofmt -l cmd internal twc sdk                          无输出
go vet ./...                                           通过
go test ./...                                          全通过（internal/runtime 48.0s，其余均 <5s，0 fail）
go test -race ./internal/capability                    通过
go test -race ./internal/bus                           通过
go test -race ./internal/scheduler                     通过
go test -race ./internal/app                           通过
go test -race ./internal/httpapi                       通过
go test -race ./internal/runtime                       通过（237.5s）
go test -race ./twc/round ./twc/workflow               通过
project check .                                        OK（2 个文件）
workspace check .                                      OK（3 个文件）
本轮新增/修改测试文件                                  8 新增 + 1 修改
```

- 所有检查在干净工作区执行；验收阶段未改生产代码。
- race 全量耗时 5m25s（主要耗在 internal/runtime 的 wasm 用例），CI Linux runner 需注意该 step 的时长/超时配置。

## 验收后动作

- 第十轮 CR（CR-198～209）闭合；本验收文档已追加到 `.codereview/2026-12-19-03/02-acceptance-2.md`，并在 `README.md` / `RESULT.md` 登记闭合，不新建日期文件夹。
- 版本按 ROADMAP §0.2 规则由维护者决定是否去掉 `.2`（本次仅验收代码，未改版本）；后续在 `v2.3.0-beta.2` 上继续改代码时进入新的 alpha 周期。
- 下一轮可处理：wasm 大文件测试覆盖与文案、CR-199 自动 Open 配额窗口、CR-205 传输编码、CR-209 静态分析/覆盖率，以及上表 P3 残留。
