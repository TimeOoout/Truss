# Truss

> 对应版本：v2.2.0-alpha（最后核对 2026-12-19）


**Truss 是项目治理与架构维护的脚手架 + 多插件协作运行时。**
它补四件事：用 TWC 把需求变成可校验规格，用 Gate/Repair 做确定性治理，用 Core 提供受控协作运行时，
用 MCP/轮次协议让多会话开发可治理、可交接。

当前处于 **v2 开发周期**（`2.2.0-alpha`）：v1（`1.0.9-rc.4` 收尾）已把"插件装得上、起得来、越界留痕"做稳；
v2 做治理脚手架（TWC L1）+ 多插件协作运行时（自描述目录/工作区/项目/workflow/调用/配置）。
**v2 还在开发中**，当前已落地：TWC L1 项目/工作区 schema 与 check、workspace/项目/run 逻辑根与 permissions、WorkflowDAG 执行引擎与运行目录、按需打开插件（启动依赖闭包）、插件配置合并（M23）、MCP 只读治理面、跨插件调用（plugin.call）、SDK 事件总线、TWC planner（HTTP/CLI/apply/激活检查）、exec / wasm / Python SDK 三种执行模式（含 Python toolchain 自动下载与每插件 venv）、dev-workflow 模板与 `truss project init` 可选模板接口。

定位与边界见 [docs/positioning.md](docs/positioning.md)。

> 开发中。**进度与里程碑见 [ROADMAP.md](ROADMAP.md)**——它是唯一事实来源，本文件不重复写状态。
> 当前构建约 12 MB；Go 依赖：wazero v1.12.0（Apache-2.0，M10 wasm 运行时）+ golang.org/x/sys v0.44.0（BSD-3-Clause）。

## 为什么需要 Truss

1. **AI 写小代码很强，维护大项目很弱。** 没有全局视野、上下文会压缩/失忆、决策不留痕、文档与代码漂移、
   多会话并发冲突、开发流程本身不可治理。AI 缺的不是"写代码"，而是"项目级的记忆、契约、校验和协作协议"。
2. **AI 生成的插件/项目声明系统性不可信。** 幻影依赖、依赖环、版本冲突、隐藏依赖、能力越权；
   外部实证显示实际运行时依赖平均约为声明数量的 **13.5 倍**、仅 **68.3%** 的生成项目能在干净环境开箱执行
   （[arXiv:2512.22387](https://arxiv.org/abs/2512.22387)）。同一研究里 52.6% 的失败来自代码生成错误、
   10.5% 来自依赖缺失——所以 Truss 不承诺"修好依赖就能跑"，只承诺**依赖与结构问题是最容易被系统化修复的那类**。
3. **多插件协作缺一个受控运行时。** 插件之间没有跨插件调用、没有工作流、没有共享工作区，
   "多插件"只是"很多互不说话的进程"；生成插件的人不懂 Manifest/DAG，外部 Agent 又把状态散在会话里。

## Truss 的回答

```text
TWC（规格 / 契约 / 检查）
      ↓
Gate / Repair（确定性校验 / 修复）
      ↓
Core（工作区 / 调度 / 能力网关 / 运行时）
```

- **TWC（Truss Workflow Composer）**：项目规划前端与规格编译器——把模糊需求收敛成 `ProjectSpec` +
  `WorkflowDAG` + `GapPluginSpec`；L1 是确定性契约（schema + `project check` + 自举），
  L2 是有限澄清 + 模板化合成，L2.5 是受约束缺口展开；**所有候选图必须过 Gate**。
- **Gate / Repair**：安装期用图算法 + 代价模型把不可信声明修成可调度对象
  （183/183 达到穷举最优，`docs/repair-eval.md`）；能力越权、环、幻影依赖都在这里被确定性拦截。
- **Core**：自描述目录（`truss.workspace/`、`truss.project/`）、工作区/项目/workflow、跨插件调用、
  插件配置、能力网关、调度与隔离；`.truss/` 只做运行时（插件、令牌、数据）。
- **MCP / 多会话协议**：Truss 不做编排者，而是提供 context pack、`round start/finish`、`stateVersion`、
  可选 lease、handoff——每轮工作开始确认状态、结束跑检查并交接。**这些是 v2 规划，尚未实现。**
- **dev-workflow 自举**：用 TWC 描述 Truss 自己的开发流程（check → fix → test → doc-sync → CR → consolidate），
  规则归 L1、动作归 workflow、概率归 LLM——先管住自己，再证明能管别人。

它不是：代码生成器、通用 Agent 平台 / 会话编排者、聊天机器人。

## 现在能做什么（v2.2.0-alpha）

| 能力 | 入口 |
|---|---|
| 校验一批插件能否共存 | `POST /v1/check` |
| 带预算修复并返回修好的清单 | `POST /v1/repair` |
| 健康检查 / 插件列表 | `GET /healthz`、`GET /v1/plugins` |
| 插件运行状态 | `GET /v1/plugins/status`（`running` / `failed` / `stopped`） |
| 查看插件清单原文 | `GET /v1/plugins/{id}/manifest` |
| 最近事件（含能力调用审计） | `GET /v1/logs?lines=50` |
| 插件调用宿主能力 | `POST /v1/capability`（需插件令牌） |
| 从源码构建（页面用） | `POST /v1/build`（需管理员令牌） |
| 项目规格离线校验（TWC L1） | `truss project check [-json] [目录]`（`twc/v1`；见 [docs/twc-schemas.md](docs/twc-schemas.md)） |
| 项目激活闭包检查 | `truss project activate [-data 目录] [目录]`（引用插件已装、硬依赖闭包满足） |
| 按需打开 / 关闭插件（启动硬依赖闭包；关闭含依赖它的插件） | `POST /v1/plugins/{id}/open`、`POST /v1/plugins/{id}/close`（页面按钮） |
| 只读 MCP 治理面 | `truss mcp`（stdio JSON-RPC：`project_check` / `check` / `repair` dry-run / `status` / `logs`） |
| 跨插件调用（宿主代理） | `sdk.Call` → `POST /v1/plugin/call`；需声明 `plugin.call` 能力且目标在已声明依赖边内 |
| TWC planner 规划入口 | `truss twc plan -provider ... -intent ... [-apply]` / `POST /v1/twc/plan`（候选经 `twc/project` L1 校验；`-apply` 写回先备份） |
| SDK 事件总线 | `sdk.Publish` / `sdk.Subscribe`（需 `bus.publish` / `bus.subscribe` 能力；topic 精确匹配，同步投递） |
| SDK 执行模式 | Go SDK：exec / `mode=python`（`sdk/python/truss_sdk.py`，用户 Python 解释器）/ `mode=wasm`（wasip1 stdio NDJSON + ReadFile/WriteFile、sdk.Call、事件总线桥，wazero；能力清单见 docs/sdk-capabilities.md） |
| 运行项目工作流 / 运行历史 | `truss run [目录]`（宿主需运行中）；页面「项目工作流」；`GET /v1/runs`、`GET /v1/runs/{id}` |
| 工作区配置离线校验（TWC L1） | `truss workspace check [-json] [目录]`（`twc/v1`；级联检查引用项目） |
| 浏览器演示页（内嵌，无需前端构建） | `GET /` |

v1 的校验规则分三层：25 条结构与缓存规则（看单个清单，`M-*` / `C-*`）+ 1 条批次规则（`M-016`：重复清单、`null`）+ 6 条图规则（看整个依赖图：环、幻影节点、版本不满足、隐藏依赖、过度声明、能力越权）。规格见 [docs/manifest.md](docs/manifest.md)。

**严重级别按依赖强度决定**：硬依赖缺失是 `error`，软依赖缺失 + `degrade` 是 `warning`，软依赖 + `ignore` 不报错；依赖成环无论软硬都是 `error`。

v2 的工作区、项目工作流、插件配置、跨插件调用与事件总线、TWC planner、exec/wasm/Python SDK 与 dev-workflow 模板已落地；M10/M11 的收尾项（WASI 句柄式 FS/资源配额、Python Call/总线 E2E、embeddable Python 无 venv 等）与 M30 多会话协议仍在进行，**v2.0.0 尚未发布**。

## 怎么用

需要 Go 1.27+。

```bash
go build -trimpath -ldflags "-s -w" -o bin/truss.exe ./cmd/truss
./bin/truss.exe            # 默认监听 127.0.0.1:7777，可用 -addr 改
```

打开 <http://127.0.0.1:7777> 可以直接在页面上选案例、改清单、点校验与修复。

校验一份清单：

```bash
curl -s -X POST http://127.0.0.1:7777/v1/check \
  -H "Content-Type: application/json" \
  -d '{"manifests":[{
        "apiVersion":"truss/v1",
        "declared":{
          "name":"text-tools","version":"1.0.0","mode":"wasm",
          "dependencies":{"hard":[{"name":"ghost","versionRange":"1.0.0","onFailure":"abort"}]},
          "runtime":{"entry":"plugin.wasm"}
        }
      }]}'
```

```json
{"ok":false,"unverified":true,
 "violations":[{"ruleId":"G-002","severity":"error",
   "path":"declared.dependencies.hard",
   "message":"text-tools@1.0.0 依赖的插件 \"ghost\" 不存在"}]}
```

把 `/v1/check` 换成 `/v1/repair` 并加上 `"budget": 10`，会返回修复计划与修好的清单。`budget` 省略或为 `0` 表示不限预算。

校验项目规格（TWC L1；目录里有 `truss.project/` 即可，向上查找）：

```bash
bin/truss.exe project check [目录]          # 文本诊断
bin/truss.exe project check -json [目录]    # Report JSON
bin/truss.exe workspace check .             # 仓库自举工作区（含引用项目级联检查）
```

`project.json` / `workflow.dag.json` / `gap-plugins/*.json` / `templates/*.json` 的字段与 `P-*` 规则见 [docs/twc-schemas.md](docs/twc-schemas.md)。

## 结构

```
cmd/truss/          程序入口
internal/app/       组装与生命周期
internal/httpapi/   HTTP 层与内嵌演示页
internal/manifest/  清单结构、身份字段与校验
internal/graph/     依赖图算法（纯函数，零依赖）
internal/gate/      图规则与批次规则
internal/repair/    代价模型、贪心 / 前瞻 / 局部搜索
internal/runtime/   插件运行时接口与 exec 实现
internal/scheduler/ 按拓扑分层启停插件（同层并发、失败回滚）
internal/registry/  安装记录、哈希、zip 解析
internal/capability/ 能力网关（策略、路径约束）
internal/bus/        事件总线注册表（topic → 订阅插件，M22）
internal/logging/   会话日志与崩溃现场
internal/build/     编译、AST 能力扫描、打包
internal/toolchain/ 工具链下载与解压
twc/project/   TWC 内核：项目规格 / WorkflowDAG 契约 + project check + 激活检查 P-018
twc/workspace/ TWC 内核：WorkspaceSpec + workspace check + 默认工作区 / runs
internal/pluginconfig/ 插件有效配置合并（默认 < 工作区 < 项目）
twc/workflow/  TWC 内核：WorkflowDAG 执行引擎（拓扑顺序、输出绑定、运行目录）
twc/planner/   TWC 规划层契约：TwcPlan 请求/响应类型与 Planner 接口（可替换 SDK 插件）
internal/mcp/        只读 MCP 治理面（stdio JSON-RPC；project_check/check/repair/status/logs）
```

依赖方向单向（逐包依赖表见 [docs/architecture.md](docs/architecture.md) §3）：上层依赖下层，算法层不 import 任何网络/进程/WASM 包，所以能在毫秒级跑完测试。

TWC 内核（`twc/`）是 Truss 的核心层：项目 / 工作区 / workflow 的契约与检查都在这里，宿主、CLI、MCP 复用同一套规则。
目录与配置模型（自描述 `truss.project/`、逻辑根权限、项目配置 `plugins.<id>.config`）见 [docs/architecture.md](docs/architecture.md) §4.2 与 `.devnote/0019`。

## 开发

```bash
go test ./...    # 用例数与耗时见 ROADMAP.md
go vet ./...
bin/truss.exe project check .   # 仓库自举规格（truss.project/）

# 修复质量的消融实验（较慢，单独跑）
go test -tags eval -run TestAblation -v ./internal/repair
```

工程约定见 [CONVENTIONS.md](CONVENTIONS.md)，依赖图图示见 [docs/graph.svg](docs/graph.svg)，
修复质量实验见 [docs/repair-eval.md](docs/repair-eval.md)。

## 路线图

见 [ROADMAP.md](ROADMAP.md)：里程碑、验收标准、技术债与文档地图都在那里。

## SDK 能力

见 [docs/sdk-capabilities.md](docs/sdk-capabilities.md)：Go exec / wasm / Python 三种运行时的工具、能力、Call、事件总线与构建矩阵。

## License

[Apache License 2.0](LICENSE)。贡献需带 DCO 1.1 `Signed-off-by`（见 [CONTRIBUTING.md](CONTRIBUTING.md)）；第三方许可见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) 与 [docs/licenses.md](docs/licenses.md)。

## 管理员令牌

> `admin.token` 是本机全权凭证：持有它可调用 install/build/project/run/twc/plan apply 等管理端点，且 `dir` 参数可指向任意项目目录（这是本地工具的信任边界，请勿把端口暴露到局域网/公网）。

安装/卸载端点需要 `X-Truss-Token`。令牌写在 `<data>/admin.token`（默认 `./.truss/admin.token`，权限 0600；
**Windows 上 0600 不是 ACL 隔离**，见 `.codereview/audit-2026-12-17.md` B3），每次启动重新生成：

```bash
TOKEN=$(cat .truss/admin.token)
curl -H "X-Truss-Token: $TOKEN" \
     --data-binary @plugin.zip \
     http://127.0.0.1:7777/v1/plugins/install
```
