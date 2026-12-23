# CR-331 backlog 清理记录（待独立复验）

- 开始清理时 main：`d64c6e9`
- Finding：CR-331 P3 — `goalProjectDigest` 扫描不可靠：任意层级跳过 `runs`/`shared`/`.git`/`.truss`，忽略错误，全量扫描
- 责任轮次：`template-and-usage-optimization`

## 修复

- **只排除项目根相对路径**：`GoalProjectDigest` 先对每个条目求 `filepath.Rel(root, path)`，仅当相对路径精确为 `.git` / `.truss` / `runs` / `shared` 时才 `SkipDir`；`docs/runs/keep.txt` 等嵌套同名目录不再被误排除。
- **不再吞错误**：签名改为 `GoalProjectDigest(root string) (string, error)`；项目根不存在/不是目录、WalkDir 遍历错误、相对路径错误、打开/读取/关闭源文件错误全部带路径返回，不返回部分树的摘要。
- **扫描边界与内存**：只扫描项目根内常规文件（不跟随 symlink），根级生成目录不扫；大文件由 `os.ReadFile` 改为 `io.Copy` 流式写入 SHA-256，避免一次性读入内存。保留完整内容摘要，不加入会漏检真实进展的任意大小阈值。
- **Start**：在 `StartRound` 之前计算初始 digest；失败直接返回错误，不创建 round、不保存 active goal。
- **Check**：阶段 run 完成后 digest 失败时，把 runID 计入 `RunIDs`、`Attempts++`、写 `LastError`，将 goal 置 `blocked`/`FinishReason=goal 项目进展摘要失败`，以 failed 收口阶段 round、保存并发 activity，同时向调用方返回错误；不会用空摘要误判 NoProgress 或进入成功推进分支。

## 回归测试

- `domain_test.go`：根级四个排除目录不改变 digest；`docs/{runs,shared,.git,.truss}/keep.txt` 各嵌套同名路径必须改变 digest；缺失项目根与文件作为项目根必须返回错误。
- `service_test.go`：`TestServiceStartRejectsDigestErrorBeforeRound`（digest 失败不调用 StartRound、无 active goal）；`TestServiceCheckDigestErrorBlocksWithAuditState`（返回错误、Attempts/LastError 持久化、阶段 round failed 收口、PublishActivity、goal blocked）。

## 验证

- `gofmt`、`go test ./...`、`go vet ./...`、`GOOS=linux go build ./...` 通过。
- default workflow 全节点通过：代码/文档提交前 run `20261223-145702-5044`，台账/记录收口后最终 run `20261223-145738-6061`。

台账状态：CR-331 标为 `fixed`（待独立复验），`BACKLOG.md` 中移除；原 `2026-12-22-01` 轮原始 finding 记录保留不改。
