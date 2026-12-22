# 0037 · TWC 内核归位 `twc/`；native 插件与 SDK 执行模式（修订上一轮设计）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0037",
  "title": "TWC 内核归位 `twc/`；native 插件与 SDK 执行模式（修订上一轮设计）",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 状态：已定（代码目录已落地；SDK 新模式为设计，未实现）

## 修订上一轮的两个前提

1. **native 插件 ≠ 内核内置实现**。在本项目里，native 插件指**用 SDK 开发的插件**（Go SDK 编译成可执行产物），
   不是宿主进程内的 hard-code 后端；上一轮“native = 进程内 planner”的说法作废。
2. **TWC 是核心，不是普通插件**。L1 规则、schema 与检查（`project`/`workspace`/`workflow`）必须留在宿主可复用的
   内核包里；可替换的只是 TWC 的规划/合成层。

## TWC 内核：顶层 `twc/`

- 目录调整：`internal/project`、`internal/workspace`、`internal/workflow` → 顶层 **`twc/project` / `twc/workspace` / `twc/workflow`**；
- 用顶层 `twc/`（与 `sdk/`、`internal/` 同级）而不是 `internal/twc`：TWC 是 Truss 核心契约，应作为公开核心层，
  所有入口（app、httpapi、mcp、CLI、repocheck）统一 import 同一份 `twc/...`；
- 仍分成三个子包，避免把 `SchemaVersion` / `DirName` / `Violation` 等同名类型硬合并成一个大包（改动面大且无收益）；
- `repocheck` 的 README 包清单与 architecture 依赖表检查扩展为同时检查 `twc/` 子包；README/CONVENTIONS/docs 路径同步；
- 权威规则仍在 `twc/project` + `twc/workspace` + gate；MCP/CLI/HTTP 只调用它们，不复制规则。

## TWC 规划层（可替换接口）：用 SDK 插件

- 宿主只保留：`Planner` 调用适配 + `twc` L1 校验/反馈循环 + 写入（写之前必须通过 `project check` / `gate.Check`）；
- planner 实现**只能是 SDK 插件**（Go SDK 的 exec 或 wasm 产物，或 Python SDK 脚本），通过插件工具调用；
  不再有“宿主进程内 native planner”这个后端；
- 插件返回候选 `project.json` / `workflow.dag.json` / gap 声明；宿主不信任其自报通过，有限次把 P-*/G-* 反馈给 planner 重试；
- 插件不得直接写 `truss.project/`（写入由宿主完成）。

## SDK 执行模式（目标）

| 模式 | 形态 | 现状 |
|---|---|---|
| `exec` | Go SDK 二进制子进程，localhost HTTP（`sdk.Serve`） | **已有** |
| `wasm` | Go SDK 编为 wasip1 WASM，由宿主 wazero 加载（M10） | 未实现（SDK 文档已提，runtime 未接） |
| `python`（py 脚本） | Python SDK shim + 用户解释器/venv 执行脚本，同一工具协议（M11） | 未实现；manifest `mode` 目前仅 exec/wasm（M-004） |

- “SDK 提供 exec/wasm/py 三个执行模式”指同一套 Plugin/Tool 契约下不同的打包/加载后端；它们都是插件，不是内核分支；
- 后续落地顺序：先补 Python SDK/模式或 wasm 运行时（M10/M11），再让 TWC planner 走同一条插件调用链（依赖 M22 `sdk.Call` 的宿主侧调用代理）。

## 当前仍未做

- SDK 的 wasm/python 模式与 M10/M11；
- TWC planner 的具体接口类型/工具约定与 M22 host→plugin 调用代理；
- 仓库原文里仍有历史 devnote 提旧 `internal/...` 路径（按历史记录保留，不再指导新代码）。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
