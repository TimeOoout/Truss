# 0064 · 可选模板接口（内置 + 外部目录模板）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0064",
  "title": "可选模板接口（内置 + 外部目录模板）",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 状态：已落地（`v2.1.1-alpha`）

## `truss project init` 的模板选择

```bash
truss project init [-template 名称|目录] [-templates-dir 根目录] [-list] [-force] [项目目录]
```

- **内置**（go:embed，随 exe）：`dev-workflow`（默认，check→fix→test→doc-sync）、`minimal`（只有 project-check）；
- **目录模板**：`-template <目录>`，目录可以是含 `truss.project/` 的模板包，或直接是含 `project.json` 的项目目录；
- **模板根**：`-templates-dir <根>`（或环境变量 `TRUSS_TEMPLATES_DIR`）下按名字查 `<根>/<name>/`；`-list` 列出内置 + 根下的目录；
- 模板契约：必须有 `project.json`、`workflow.dag.json`；其他相对路径文件（如 `gap-plugins/*.json`）原样/按 `{{name}}` 替换后复制；
- 写入后仍经过 `project.CheckProjectDir` 校验；非法模板报错；
- 不执行模板中的任何代码，只读文件；`-template` 目录优先级高于同名内置（只有目录存在时）。

## 文件

- 模板源/embed：`cmd/truss/templates/{dev-workflow,minimal}/truss.project/`；
- 实现：`cmd/truss/project_templates.go`（内置注册表、目录加载、名称/描述）、`project_init.go`（CLI/写文件/校验）；
- 模板内嵌 + 分发副本的上一轮机制保持。

## 已跑冒烟

- `truss project init -list` → dev-workflow / minimal；
- `-template minimal` → `truss project check` OK；
- 外部模板目录（含 `truss.project/`）→ init → check OK；
- `-templates-dir` 列目录也工作。

全量 **349 pass（274 顶层 + 75 子测试，1 skip）**，release 12,209,664 B。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
