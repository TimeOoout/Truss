# 0075 · runs 缓存上限 runsCacheMaxBytes 与旧 runs 归档

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0075",
  "title": "runs 缓存上限 runsCacheMaxBytes 与旧 runs 归档",
  "date": "2026-12-20",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

- 日期：2026-12-20
- 状态：已定（已落地）
- 对应里程碑：M21

## 背景

M30/M21 将 runs 拆为 `runs/workflows/<run-id>/` 与 `runs/rounds/<round-id>/` 后，旧顶层混合目录仍留在 `runs/` 下；同时长期运行会无限累积运行目录，占用磁盘并混淆归档。

## 决策

- `truss.project/project.json` 新增可选字段 `runsCacheMaxBytes`（int64，字节）；0/省略表示不自动清理；仓库自身设为 `268435456`（256 MiB）。
- 负数为 P-025 校验错误。
- 每次成功创建 workflow run（注册并写 run.json 后）清理 `runs/workflows/`；每次 round start 成功后清理 `runs/rounds/`。两类命名空间分别独立计算容量。
- `twc/workspace.CleanRunCache` 按目录 ModTime 最旧优先删除直接子目录，直到总文件字节 <= 上限；活动 run/round 的 id 在 preserve 集合中，不删除正在使用的目录。
- 不后台定时扫描；缓存只在创建新运行/round 时收紧。清理失败不阻塞新 run/round（workflow 记日志），但会保留旧缓存直到下次成功清理。
- 旧顶层混合目录（34 个，83,137 B）人工移到 `runs/archive/legacy-20261220/`，不自动参与新配额清理，也不删除。

## 后果

- 新 runs 命名空间容量有界；旧归档保留。
- 当所有目录都是活动项或单个超大目录时可能暂时超过上限；下次无活动时会被清理。
- 清理是删除而非压缩，旧运行内容不可恢复；需要保留的结果应先导出。

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
