# 0032 · MCP 只读治理面（M24 / M14 第一步）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0032",
  "title": "MCP 只读治理面（M24 / M14 第一步）",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 状态：已定（已实现于 `v2.0.0-alpha`）

## 决定

- 新增 `truss mcp`（stdio，JSON-RPC 2.0）：`initialize` / `ping` / `tools/list` / `tools/call`；stdout 只写协议消息，诊断走 stderr；
  通知（无 id，如 `notifications/initialized`）不回复；支持协议版本 2024-11-05 / 2025-03-26 / 2025-06-18 / 2025-11-25（回显客户端请求的受支持版本）。
- **只读工具 5 个**：
  - `project_check {dir?}`：走 `project.CheckProjectDir`（向上找 `truss.project/`）；
  - `check {manifests}`：走 `gate.Check`（最多 512 份，与 `/v1/check` 同一套规则）；
  - `repair {manifests, budget?}`：`repair.Repair` 的 **dry-run**，只返回计划与修复后的清单，不写回任何项目文件；
  - `status {}`：读取数据目录（`-data`，默认 `.truss`）注册表的**离线快照**（已安装记录）；不查询运行中宿主的实时状态；
  - `logs {lines?}`：读数据目录 `.log` 下最近一个会话的 `events.jsonl` 尾部（默认 50，最多 500）。
- 不在 MCP 里新增规则：规则唯一执行点仍是 project / gate / repair；MCP 只做参数编解码。
- 写操作（apply / install / run）、插件工具暴露、多会话 `context/state/handoff/lease` 不在本次；留给后续单独授权 / M30。
- 依赖：`internal/mcp` 仅依赖 gate, manifest, project, registry, repair。

## 使用

```bash
truss mcp [-data .truss]
```

stdio 客户端（如宿主）把它作为子进程启动，按 MCP stdio 传输交换换行分隔的 JSON-RPC 消息。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
