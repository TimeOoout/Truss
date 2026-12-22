# 0071 · M30 第一片：project 级 stateVersion + round start/finish

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0071",
  "title": "M30 第一片：project 级 stateVersion + round start/finish",
  "date": "2026-12-19",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-19 · 版本 `v2.2.0-alpha`

- 状态存 `<projectRoot>/.truss/rounds.json`（运行时，不提交；不放进可提交的 `truss.project/`）。
- `twc/round`：`State{stateVersion, round, last}`；同一项目同时只允许一个 active round；`Finish` 校验 round id 与 `baseVersion==stateVersion`（不变则 `stateVersion+1`），原子写（临时文件 + rename）。
- CLI：`truss twc round start -node <id> [-dir]` 输出 round + context（节点、stateVersion、项目/工作流原文）；`finish -round <id> -outcome ok|failed -summary ...`。
- 本片不含：lease/fencing、MCP 工具、run 目录隔离、context pack 裁剪、workflow 节点存在性校验；后续再补。
## 后续补充（同片）
- Start 校验 node 存在于 workflow.dag.json，并在 context 返回 nodeSpec。
- Finish 运行 project.CheckProjectDir：未通过且 outcome!=failed 时拒绝；通过/失败都记录 checksPassed/checkViolations。


## MCP 工具
- 	russ mcp 现在暴露 
ound_start / 
ound_finish，参数与 CLI 对齐（node/dir；round/outcome/summary/dir），复用 twc/round 的 stateVersion 与 project.CheckProjectDir 门禁。


## Lease / fencing
- Start 生成 1h lease + 递增 fencingToken；lease 过期后新 Start 可接管并把旧 round 标记 expired；Finish 校验 lease 未过期且 fencingToken 匹配（旧会话写被拒绝）。CLI -fencing、MCP 
encing。


## run 隔离
- round start 在项目根创建 runs/<round-id>/{input,shared,output,tmp}，Context.runDir 返回绝对路径；run 目录为运行时状态（gitignored）。


## context pack 裁剪
- round start 的 context 只保留 brief（项目名/描述）、acceptance、upstream 节点 id 闭包、nodeSpec（当前节点原文）、runDir；不再返回完整 project/workflow 原文。


## twc context / MCP
- 新增只读 
ound.ContextPack：	russ twc context -node <id> [-dir] 和 MCP 	wc_context，返回裁剪后的 brief/acceptance/upstream/nodeSpec，不创建 round；MCP tools/list 现为 8 个。


## 结构化 handoff
- Round.Handoff：artifacts/next/openQuestions；CLI -artifact / -next / -open-question（后两者可重复），MCP 
ound_finish 支持同名字段；随 round 写入 state.last。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
