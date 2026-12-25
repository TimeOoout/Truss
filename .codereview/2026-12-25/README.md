# 第十九轮：工作台与周边链路外部独立 CR（CR-375～CR-383）

- 日期：2026-12-25（Asia/Shanghai）
- 轮次：`2026-12-25`
- 基线：`c9c1430`（`v2.7.0-beta`，提交说明 `feat(workbench): complete 0101 controlled console slices 2-5`；评审时工作区干净）
- 评审时版本：`v2.7.0-beta`（外部评审报告未升级版本号）
- 来源：外部独立评审会话在本机源码克隆上运行模拟 + 静态核对后产出的修复清单（原文件 `truss-cr-checklist-c9c14.md`），由本地会话按仓库 CR 归档规则导入；原始清单全文原样保留在 [00-review-checklist.md](00-review-checklist.md)，不修改其正文。
- 方法：外部评审在 Linux amd64 / Go 1.27.0 上做了全量静态门禁（`gofmt` / `go vet` / `go test ./...`）与运行模拟（quickstart、daemon、project check、default workflow、工作台 ticket/cookie/CSRF/snapshot/SSE、Hooks global/project 保存与 CLI 渲染、round 并发、内置插件 install/close/uninstall、goal start/check、浏览器页面加载）；证据等级逐条保留为「运行复现」「静态确认」「API/页面观察」。原清单剔除了经确认不立项的原第 8 项（SSE 每 2 秒全量重建快照），故为 9 条而非 10 条。
- 结论：确认 9 条 finding（**P2 ×1、P3 ×8**）：CR-375（P2）、CR-376、CR-377、CR-378、CR-379、CR-380、CR-381、CR-382、CR-383（P3，其中 CR-383 原报告级别标签为 `P3/UX`，台账/round schema 枚举统一记 `P3` 并在标题注明 UX）。评审报告本身未写入台账，本目录归档后已登记 `.codereview/ledger.json`。
- 关联 devnote：CR-375～CR-381 属 `0101` 工作台受控控制台与 Hook 模板配置的实现面（`round.json` 中以 `devnoteId: "0101"` 关联）；CR-382（`truss version`）与 CR-383（quickstart 首屏流程）为通用 CLI / 文档 UX。本轮只修 CR-375～CR-383；`0100` 的 §1.3（本地完整版/分发版 cli-only 构建分离）仅随本次更新归档设计文档，不在本轮实现。
- 去重与既有台账关系：外部评审已核对台账 CR-001～CR-374 与 `.codereview/BACKLOG.md`，无重复立项；CR-380 与已修 CR-084（manifest 尾随内容）同类、CR-381 与 CR-140 / CR-184 / CR-242（symlink/junction 路径守卫）同类、CR-383 与 CR-195（文档/仓库卫生）相邻，均非同一位置的重复条目。

## Finding 清单（编号范围 CR-375～CR-383）

- CR-375 [P2]：SSE 会话撤销/过期后不复查，继续推送工作台快照（运行复现 + 静态确认）
- CR-376 [P3]：`truss hook --event` 短横线事件 + `--host claude-code` 输出 `{}`（运行复现 + 静态确认）
- CR-377 [P3]：hook 模板参数 `{{host}}` 在自动识别/`--host` 时为空（运行复现 + 静态确认）
- CR-378 [P3]：Hooks 编辑器预览不随未保存草稿更新（静态确认）
- CR-379 [P3]：Global Hooks 混入项目 effective，且全局保存缺少影响确认（静态确认 + API 观察）
- CR-380 [P3]：`hookconfig.parseScope` 接受尾随 JSON（静态确认）
- CR-381 [P3]：`hookconfig.SaveFile/ResetFile` 未限制父路径 symlink/junction（静态确认）
- CR-382 [P3]：缺少 `truss version` / `--version` / `-version`（运行复现 + 静态确认）
- CR-383 [P3]：quickstart 输出、README、docs/quickstart 仍是旧多终端流程（UX；运行复现 + 文档检查）

## 阅读顺序

1. 本文件：范围、来源、结论与编号映射
2. [00-review-checklist.md](00-review-checklist.md)：外部评审原始清单全文（归档后不改）
3. [RESULT.md](RESULT.md)：评审时的逐条详细记录（现象、影响、修复建议、验收/测试要求；按 append-only 保留原始评审视图）
4. [round.json](round.json)：结构化 canonical 记录；修复完成后保持 `status = "open"` 等待独立验收，findings 在 `round.json` 中沿用仓库先例记 `status = "deferred"`（schema 枚举无 `open`/`pending-review`）+ disposition 指向修复报告
5. `01-fix-report.md`（修复记录）与后续独立验收文档（`01-acceptance-1.md`……，尚未产生）
