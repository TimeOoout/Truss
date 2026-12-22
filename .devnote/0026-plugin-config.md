# 0026 · M23 插件配置：声明、优先级合并与 SDK 交付

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0026",
  "title": "M23 插件配置：声明、优先级合并与 SDK 交付",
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
> 前置：`.devnote/0019-multi-session-state.md` §1（插件配置迁到项目配置）、
> `.devnote/0024-workspace-config.md`（workspace pluginDefaults）

## 决定

### 1. 插件声明配置项（manifest）

`declared.config`：配置名 → `{type, description, default, required}`；`type` ∈
string/number/boolean/object/array；`default` 必须与 type 一致（新规则 **M-023**）。
插件默认值来自这里。

### 2. 有效配置的优先级与合并

`pluginconfig.Resolve(manifest, workspace, project)`：

```
插件默认（manifest.declared.config.*.default）
    < 工作区 pluginDefaults[<publisher>/<name>].config
    < 项目 project.json plugins.<publisher>/<name>.config
```

- 顶层键**浅合并**（后者覆盖前者；未覆盖的默认值保留）；
- 密钥 / 令牌**不进配置**：`project` 的插件 config 与 `workspace` 的 pluginDefaults config 都会校验
  JSON 对象，且拒绝疑似密钥字段（`token`/`secret`/`password`/`apiKey`/`privateKey` 等，含嵌套）——
  项目里报 P-005、工作区里报 W-007。
- 结果始终是 JSON 对象（无配置时为 `{}`）。

### 3. 交付给插件

- 宿主在 stack 构造子进程时计算有效配置，通过环境变量 `TRUSS_PLUGIN_CONFIG` 传入；
- SDK 新增 `sdk.Config()`：读该环境变量，返回原始 JSON；非法 JSON 或非对象报错；未设置为 `{}`；
- 继承环境里的同名变量被宿主过滤掉，插件只能看到宿主注入的那份（runtime filter）。

### 4. 工作区 / 项目的来源（当前切片）

- 工作区：M20 的发现结果（cwd 向上找 `truss.workspace/`，否则默认 `workspace/`）；
- 项目：启动时从 cwd 向上找 `truss.project/`，读取 `project.json`（ProjectSpec）；
  **项目只作为配置来源**——项目运行 / per-project 插件实例属于 M21/M30；
- 项目规格解析/校验有 error 时本次不应用其配置（不阻断启动；M21 会把项目检查变成运行时前置）。

### 5. 本切片不做

- 插件配置的 UI / API 编辑；
- 宿主解释配置语义（如「随框架自动启动」「默认只读」的具体行为）——插件自行读取 `sdk.Config()` 处理；
- 多项目同时运行时的按项目区分配置（当前一次运行一个有效项目来源）。

### 6. 兼容性

- `.data/<publisher>/<name>/config.json` 从未作为 v1 正式配置落地，本切片不读取它；
- 旧清单没有 `declared.config` 时行为不变（配置为 `{}` 或仅工作区/项目给出的键）。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
