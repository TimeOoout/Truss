# 第十三轮 CR 修复验收（第五次 / 最终）

> 对应：[01-acceptance-1.md](01-acceptance-1.md) · [02-acceptance-2.md](02-acceptance-2.md) · [03-acceptance-3.md](03-acceptance-3.md) · [04-acceptance-4.md](04-acceptance-4.md)（此前均不通过）· [RESULT.md](RESULT.md) · [README.md](README.md)
> 被验收提交：`2c503e3` → **`f832e5b`**（CR-294 最终修复）
> 评审版本：`v2.5.6-beta.1` → 验收版本：**`v2.5.6-beta`**
> 验收基线：`f832e5b`（开始时工作区干净）
> 方法：核对 `f832e5b` diff + gofmt / go vet / `go test ./...` + project/workspace check + `truss run -workflow default .`（runId `20261221-105127-31c2`，全部节点 ok）+ `cr_ledger.py check`
> TWC round：`20261221T105055-bfc7b595`（workflow `default`，node `check`）

## 结论

**通过。第十三轮 CR 闭合（CR-230～CR-297，共 68 条本轮 finding 全部处理完毕）。**

最后一次阻塞项 **CR-294** 已修完：

- [cmd/truss/serve.go:97-118](../../cmd/truss/serve.go#L97-L118) 的 `startDaemon` 现在先通过 `daemonAddrHealthy(addrPath)` 检查 `truss.addr` 指向的**真实/fallback 地址**是否健康，再检查 PID 是否仍是 truss（`processImageMatches(pid)`）；只有确认 PID 失效/非 truss 才清理 PID 文件，不再预先删除 `truss.addr`，也不再用当前请求的 `-addr` 作为唯一存活判据。
- 因此 `-addr 127.0.0.1:0`、端口占用后的 fallback 地址、以及重复启动时传入不同 `-addr` 都会先命中实际 daemon 的健康检查并保留 PID/addr 文件；`truss stop` 继续可用。
- 回归测试 `TestCR294RepeatedDaemonDoesNotRemoveAddr` 扩展为相同与不同请求 `-addr` 两种重复启动，均验证 `truss.addr` 保留；全量测试通过。

此前验收通过的 CR-293（root junction 拒绝）、CR-295（短名描述边界替换）、CR-296（REPL workflow 会话项目）、CR-297（新增回归）保持有效。之前各次验收的阻断项（原未修 P2、CR-234 边界、CR-263/278 锁与 generation、CR-240/244/246/247/250/268/271 等）均已在对应验收记录中逐项处理；本轮 68 条台账状态均为 `fixed`。

## 验证基线（f832e5b）

```text
go test ./...                                      全包 ok，0 fail（说明称 442 pass：360 顶层 + 82 子测试，3 环境 skip）
go vet ./...                                       clean
gofmt -l cmd internal twc sdk truss-plugins        无输出
truss project check .                              OK（4 个文件）
truss workspace check .                            OK（5 个文件）
truss run -workflow default .                      全部 ok（check/test/vet/cross-build/doc-sync/cr/cr-fix/consolidate；runId 20261221-105127-31c2）
cr_ledger.py check                                 OK
```

- 本机 CGO 关闭，`go test -race` 未运行；本轮是最后增量（serve.go + 回归）的定向复核，前四轮的并发/边界探针与结果见 01～04。
- 剩余历史 legacy P3/接受边界沿用既有记录；本轮无 P0–P2 未修 blocker。

## 验收后动作

- 第十三轮 CR（CR-230～CR-297）闭合；版本按 ROADMAP §0.2 由 `v2.5.6-beta.1` 落为 **`v2.5.6-beta`**。
- `.codereview/ledger.json` 中本轮 `closed: true`，全部 68 条补 `acceptanceText`/`acceptanceEvidence`；由 `cr` 流重新 render/check。
- 不改写历史验收文档；后续新改动进入新的 alpha 周期。
