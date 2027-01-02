# 项目工作流模板接口（`truss project init`）

> 对应版本：v2.7.12-alpha（最后核对 2027-01-02）
>
> 本文只描述 **`truss project init` 的模板接口**（如何用模板生成 `truss.project/`）。
> 它不是 `truss.project/templates/<id>.json` 的 TemplateContract（那是项目内的缺口模板契约，见 `docs/twc-schemas.md`），也不是插件模板。

## 1. 命令

```bash
truss project init [-template 名称|目录] [-templates-dir 根目录] [-mode framework|embedded|governance] [-list] [-force] [项目目录]
```

- 不写 `[项目目录]` 时为当前目录；生成的目录固定为 `<项目目录>/truss.project/`；
- `-force`：允许覆盖已存在的 `truss.project`；没有它时若目标已存在则报错退出；
- `-mode`（可选）：写入 `project.json#developmentMode` 并确保项目根 `AGENTS.md` 托管块（块外内容保留，不存在则创建）；framework 同时生成 `architecture.json` 预设，embedded 同时生成 `embed.json` 预设，并在模板 default workflow 末尾补齐缺失的门禁/边界节点（framework：arch-check 等；embedded/governance：mode-boundary；保留原节点、inputs、description）；不传 `-mode` 保持模板原样；
- 写完后调用 `twc/project.CheckProjectDir` 校验，不通过则打印规则诊断并返回失败；
- 不执行模板里的任何命令或代码，只读文件。

示例：

```bash
truss project init ./my-app
truss project init -template minimal ./my-app
truss project init -template ./my-template ./my-app
truss project init -templates-dir ./templates -template team-dev ./my-app
truss project init -mode framework ./my-app
truss project init -list
```

开发模式（`framework` / `embedded` / `governance`）与 `AGENTS.md` 公共底座+overlay、`architecture.json`、决策记录/大改 CR 门禁的关系见 [docs/development-modes.md](development-modes.md)。`truss project init` 只负责 `truss.project/` 与（传了 `-mode` 时）根 AGENTS 托管块；模式迁移的决策记录与 CR 记录不由该命令替代。

## 2. 模板契约

一个模板是**目录**，其中至少包含：

| 相对路径（相对 `truss.project/`） | 必需 | 说明 |
|---|---|---|
| `project.json` | 是 | `twc/v1` ProjectSpec；必填字段与 P-* 规则按 `docs/twc-schemas.md` |
| `workflows/<id>.json` | 是（至少一个） | `twc/v1` WorkflowDAG；节点是 builtin 或 plugin+tool |
| 其他文件 | 否 | 如 `gap-plugins/*.json`、`templates/*.json`；按原相对路径复制 |

规则：

- 模板目录可以是「含 `truss.project/` 的包目录」，也可以直接指向「含 `project.json` 的项目目录」；
- 文件必须是普通文件（拒绝符号链接等）；按相对路径复制，路径必须留在 `truss.project/` 内；
- 所有文件按 UTF-8/字节读取，内容中的 `{{name}}` 替换为项目名（从目标项目目录 basename 清洗：小写、保留字母数字 `-_.`、其余替换为 `-`、去掉首尾 `-._`、空则 `project`）；
- 输出文件权限统一 0644，目录 0755；
- 模板不参与任何 workflow 执行；写入后仍由 `twc/project.CheckProjectDir` 校验。

最小模板目录示例：

```text
my-template/
└── truss.project/
    ├── project.json
    └── workflows/
        └── default.json
```

`my-template/truss.project/project.json`：

```json
{
  "schemaVersion": "twc/v1",
  "name": "{{name}}",
  "description": "my template",
  "acceptance": ["truss project check 通过"]
}
```

`my-template/truss.project/workflows/default.json`：

```json
{
  "schemaVersion": "twc/v1",
  "nodes": [
    {"id": "check", "builtin": "project-check"}
  ]
}
```

## 3. 模板来源与优先级

`truss project init` 解析 `-template` 的顺序：

1. **直接目录**：若该参数是一个存在的目录 → 从该目录加载（`<目录>/truss.project/` 或目录本身）；
2. **内置模板**：`dev-workflow`、`minimal`（用 `go:embed` 内嵌在 `truss.exe`，单文件即可用）；
3. **外部模板根**：`-templates-dir <根>`，或环境变量 `TRUSS_TEMPLATES_DIR`（`-templates-dir` 优先）；取 `<根>/<模板名>/`；
4. 都不匹配 → 报错，并在错误中列出可选名称。

- 同名时，存在的目录路径优先于内置；内置优先于 `<根>/<名称>`；
- `-list` 列出内置模板（带描述）+ 外部根下含 `project.json`（或 `truss.project/project.json`）的子目录（标 `external`）；
- 外部模板根不会递归扫描；目录名即模板名。

## 4. 内置模板

| ID | 节点（按顺序） | 说明 |
|---|---|---|
| `dev-workflow`（默认） | `check` → `fix` → `test` | builtin：project-check / fix(gofmt) / go-test；通用 Go 项目模板 |
| `minimal` | `check` | 只有 project-check，适合作为自定义模板的起点 |

内置模板源文件在 `cmd/truss/templates/<id>/truss.project/`；`project_templates.go` 用 `go:embed` 内嵌；
`project.json.tmpl` 中 `{{name}}` 是占位符。`dist/<version>/templates/{dev-workflow,minimal}/` 放独立可读副本（由 `truss-plugins/timeooout-dev-workflow/scripts/build_template_dist.py` 从同源复制）。

> `doc-sync` 是 Truss 自举项目专用的 builtin（跑 `go test ./internal/support/repocheck`），**不在默认模板里**；独立项目需要时可手工加节点或替换成自己的任务。
> 模板的节点/`inputs`/schema 变更属于 TWC L1 规则，先按 `docs/twc-schemas.md` 校验。

## 5. 失败与边界

- 模板缺 `project.json` 或 `workflows/<id>.json` → 失败；缺其他文件不要求；
- 模板文件不合法（P-* 规则；`project init` 只跑 `project.CheckProjectDir`）→ 写入后校验失败，打印违规；不自动清理半成品，修正或重试 `-force`；
- 不覆盖已有 `truss.project`（除非 `-force`）；`-force` 不清除目标目录里模板没有的旧文件；
- 不支持：远程模板仓库、模板版本/依赖声明、参数化变量（除 `{{name}}`）、模板内脚本/构建步骤；这些留待后续，不要依赖未声明行为。
