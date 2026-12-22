# 0041 · TWC planner 的 CLI 入口、provider 默认值与候选写回

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0041",
  "title": "TWC planner 的 CLI 入口、provider 默认值与候选写回",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 状态：已定（已实现于 `v2.1.0-alpha`）

## CLI：`truss twc plan`

```bash
truss twc plan -provider planner -intent "加一个背单词插件" \
    [-dir 项目目录] [-apply] [-max-attempts 2] [-addr 127.0.0.1:7777] [-data .truss]
```

- 是 `POST /v1/twc/plan` 的终端 HTTP 客户端（不是第二个运行时）：读 `<data>/admin.token`，发请求，打印返回 JSON；
- `-provider` 可留空 → 宿主侧用环境变量 **`TRUSS_TWC_PLANNER`** 作为默认 provider（HTTP 入口同样支持该回退）；
- `-apply` 显式要求写回；`-dir` 指定项目目录，留空时宿主用启动时的项目根；
- 退出码：HTTP 200 → 0，否则 1；参数错误 2。

## 写回（`app.applyTWCCandidate`）

仅在候选已通过 `stack.planTWC` 的 L1 校验且调用方显式 `apply=true` 时：

1. 找到 `truss.project/`（`-dir` 或宿主启动项目根）；先把待覆盖的 `project.json` / `workflow.dag.json` / 各 `gap-plugins/gap-N.json` 备份到系统临时目录 `truss-twc-backup-*`；
2. 写入候选：`project.json`、`workflow.dag.json`、`gap-plugins/gap-N.json`（N 为候选顺序，与临时校验一致）；
3. 写入后重新跑 `project.CheckProjectDir`；失败则用备份回滚并返回错误（带备份目录）；
4. 返回 `projectDir` / `backupDir`；响应结果 `applyResult`。
- **不做** `gate.Check` / `project activate` 的安装闭包校验；不删除候选之外已存在的旧 gap-plugins；未使用真正的原子 rename（备份 + 写后校验 + 回滚是当前的安全网）；
- HTTP 响应：`apply` 成功时 `{ok:true,result:{response,violations,applied:true,applyResult:{...}}}`。

## provider 默认配置

- 当前只有**环境变量** `TRUSS_TWC_PLANNER`（宿主侧读取）；请求体显式 provider 优先；
- workspace/项目 schema 的 provider 字段尚未加入（避免未经评审的 schema 扩展）。

## 测试

- `TestTWCPlanHandler`：extends 断言 apply/dir 透传；
- `TestApplyTWCCandidateWritesAndBacksUp`：写入项目、返回并生成备份目录、写后 `CheckProjectDir` 通过；
- `TestApplyTWCCandidateRejectsInvalidWithoutWrite`：非法候选被拒绝且旧文件不动。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
