# 0027 · M21 第一片：工作流执行引擎与运行目录

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0027",
  "title": "M21 第一片：工作流执行引擎与运行目录",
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
> 前置：`.devnote/0022-twc-l1-schemas.md`（WorkflowDAG / builtin 节点）、
> `.devnote/0025-workspace-runtime.md`（共享区与逻辑根）

## 决定

### 1. 引擎（`twc/workflow`）

- 按 `after` 依赖的**确定性拓扑顺序**执行（同一层按原清单顺序，暂不并行）；
- 节点类型：
  - **插件节点**：通过 `Caller.Call(ctx, plugin, tool, input)` 调用（`plugin` 是项目里的插件 id）；
  - **builtin 节点**：通过 `Options.Builtins[name]` 钩子执行（宿主内置任务，未注册即报错）；
- **输入绑定**：`inputs` 的值整段形如 `${<node>.output}` 时替换为上游输出的原始 JSON；
  其它值作为字面量字符串；不支持引用的输出 → 报错；
- **失败策略**：`onFailure=abort`（默认）立即中断并返回错误；`onFailure=skip` 记录 skipped，
  并连带跳过依赖它的下游节点；
- **超时**：`timeoutSeconds` 设置单节点 context 超时；
- **结果**：`Result{runId, runDir, steps[{id,status,output,error,durationMs}]}`，可直接作为后续
  round handoff / 事件的输入。

### 2. 运行目录

`workspace.NewRunDir(wsRoot, runID)` 创建 `runs/<run-id>/{input,shared,output,tmp}`；
`run-id` 限制为小写 slug；`workspace.NewRunID()` 生成时间戳 + 随机后缀。
引擎在 `Options.WorkspaceRoot` 非空时自动创建该目录，并把 `RunDir` 传给 builtin 的 `Env`。

### 3. 尚未接入

- 宿主调用入口（HTTP/CLI）与 scheduler 的插件调用桥（`scheduler.Call`）还未接；
- builtin 任务执行器（project-check / go-test / …）属于 M25 dev-workflow 模板；
- `project:` / `run:` 逻辑根、激活时的依赖闭包检查（M21 剩余）；
- 同一层节点并行执行（当前串行，行为确定）。

## 影响

- 新增 `twc/workflow`（依赖 project, workspace）；`workspace` 增加运行目录助手；
- 包依赖表 / README 包清单 / CONVENTIONS 已加 `twc/workflow`；
- ROADMAP M21 进入「进行中」。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
