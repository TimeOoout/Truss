# Truss

> 对应版本：v2.0.0-alpha（最后核对 2026-12-17）

项目期望：让 LLM 生成的插件能**安全、可组合地协作**，完成单个插件做不到的事。

**当前版本（v1）**是面向 LLM 生成插件的架构维护层：安装期用图算法把不可信声明修成可调度对象，
运行期用能力网关约束插件行为。**v2 主线**是多插件异构协作运行时（工作区、项目与工作流、跨插件调用），规划前端是 TWC L1（项目规格与 `project check`）；
概率规划（TWC L2/L2.5）属于 v3。
定位与边界见 [docs/positioning.md](docs/positioning.md)。

> 开发中。**进度与里程碑见 [ROADMAP.md](ROADMAP.md)**——它是唯一事实来源，本文件不重复写状态。
> 当前构建约 8 MB，零第三方依赖。

## 是什么

LLM 正在成为新的"插件作者"，但它生成的依赖声明并不可靠——外部实证研究显示，生成代码的实际运行时依赖数量平均约为声明数量的 13.5 倍，且仅 68.3% 的生成项目能在干净环境开箱执行（[arXiv:2512.22387](https://arxiv.org/abs/2512.22387)）。

现有插件系统都默认"清单是人写的、坏了人能修"。当生成者是 LLM、使用者是普通用户时，这个前提不成立。

Truss 是一个常驻后台的插件宿主（对用户而言就是个**软件中心**），它不生成代码，专门负责承载：

- 校验插件清单，把缺陷变成结构化诊断；
- 在预算内自动修复能修的问题，修不了就明确拒绝；
- 按依赖图调度插件，同层并发、环检测；
- 把插件跑起来：SDK 开发的插件目前编译为独立进程（exec）；wasm 沙箱在 M10 提供；第三方插件同样以子进程接入。

生成插件的大模型/agent 在框架之外，二者只通过"插件包"交接。

## 能做什么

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
| 浏览器演示页（内嵌，无需前端构建） | `GET /` |

校验规则分三层：24 条结构与缓存规则（看单个清单，`M-*` / `C-*`）+ 1 条批次规则（`M-016`：重复清单、`null`）+ 6 条图规则（看整个依赖图：环、幻影节点、版本不满足、隐藏依赖、过度声明、能力越权）。规格见 [docs/manifest.md](docs/manifest.md)。

**严重级别按依赖强度决定**：硬依赖缺失是 `error`，软依赖缺失 + `degrade` 是 `warning`，软依赖 + `ignore` 不报错；依赖成环无论软硬都是 `error`。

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

修复结果的 `status` 字段说明结论强度：`verified`（全部**静态**校验跑完且可行，不含运行期验证）、`structural_only`（有清单缺可信的 `observed`，G-004/5/6 未真正校验）、`unverified`（方案不可行）。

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
internal/logging/   会话日志与崩溃现场
internal/build/     编译、AST 能力扫描、打包
internal/toolchain/ 工具链下载与解压
internal/project/   项目规格与 workflow 契约（TWC L1 schema + project check）
```

依赖方向单向（逐包依赖表见 [docs/architecture.md](docs/architecture.md) §3）：上层依赖下层，算法层不 import 任何网络/进程/WASM 包，所以能在毫秒级跑完测试。

## 开发

```bash
go test ./...    # 用例数与耗时见 ROADMAP.md
go vet ./...

# 项目规格离线校验（TWC L1；读取 truss.project/)
bin/truss.exe project check [目录]

# 修复质量的消融实验（较慢，单独跑）
go test -tags eval -run TestAblation -v ./internal/repair
```

工程约定见 [CONVENTIONS.md](CONVENTIONS.md)，依赖图图示见 [docs/graph.svg](docs/graph.svg)，
修复质量实验见 [docs/repair-eval.md](docs/repair-eval.md)。

## 路线图

见 [ROADMAP.md](ROADMAP.md)：里程碑、验收标准、技术债与技术文档同步清单都在那里。

## License

待定（计划 MIT）。

## 管理员令牌

安装/卸载端点需要 `X-Truss-Token`。令牌写在 `<data>/admin.token`（默认 `./.truss/admin.token`，权限 0600；
**Windows 上 0600 不是 ACL 隔离**，见审计 B3），每次启动重新生成：

```bash
TOKEN=$(cat .truss/admin.token)
curl -H "X-Truss-Token: $TOKEN" \
     --data-binary @plugin.zip \
     http://127.0.0.1:7777/v1/plugins/install
```
