# Truss

**面向 LLM 生成插件的桌面插件宿主。**

Truss 是一个 Windows 优先、可跨平台的常驻后台进程：它不提供界面，通过本机 HTTP 接收请求，按插件依赖图调度执行，返回统一的 JSON 结果。对用户而言，它的产品形态是一个**软件中心**——挑插件、装插件、用插件，不需要知道清单或依赖图是什么。

> **状态：早期开发中（v0.5）**
> 算法层（清单、依赖图、校验、修复）已完成并有测试覆盖；运行时（WASM / 子进程）尚未实现。
> 当前二进制 7.0 MB，零第三方依赖。

---

## 1. 为什么需要它

大模型正在成为一种新的"插件作者"，但它的产出不可靠。三项实测数据：

| 现象 | 数据 |
|---|---|
| 声明依赖与运行时依赖的数量差 | 实际运行时依赖约为声明数量的 **13.5 倍** |
| 生成项目能在干净环境开箱执行的比例 | 仅 **68.3%**（300 个项目、3 个主流 agent） |
| 推荐的包在仓库里根本不存在（包幻觉） | **19.7%**（闭源约 5.2%，开源约 21.7%） |

数据来源：[arXiv:2512.22387](https://arxiv.org/abs/2512.22387)、[arXiv:2406.10279](https://arxiv.org/abs/2406.10279)。

现有插件系统（VSCode、OSGi、Cordis）都隐含一个假设：**清单由人类开发者编写，出错后开发者能自己修**。当生成者是 LLM、使用者是没有技术背景的普通用户时，这个假设直接失效。

Truss 的答案是把"可信化"从运行期**前移到安装期**：

- **SDK 生成期约束** —— 插件通过 SDK 开发，LLM 只写业务函数，清单与通信路由由 SDK 生成；
- **TrussGate 安装期修复** —— 把清单校验形式化为"带预算的图编辑修复"，能修就自动修，修不了就明确拒绝；
- **依赖图调度** —— 拓扑分层、同层并发、环检测，运行期按图启动插件。

### 与 Agent 的分工

Truss **不内置大模型**，不做对话、需求理解或代码生成——那些交给 DSH、Aider 这类 agent。二者之间只传一次**交付物**：

```
Agent  ──产出──▶  插件包（业务函数 + Manifest）  ──交给──▶  Truss 承载、校验、修复、调度、运行
```

切分的理由很直接：**agent 的输出不可信，而宿主必须可信**。把"生成"和"承载"分开，两边的失败模式才能各自定位与度量。

---

## 2. 当前进度

| 模块 | 状态 | 说明 |
|---|---|---|
| `internal/manifest` | ✅ | 清单结构、版本语法、11 条结构规则 |
| `internal/graph` | ✅ | 建图、Kahn 拓扑分层、Tarjan 环检测、幻影节点 |
| `internal/gate` | ✅ | 6 条图规则，输出结构化诊断 |
| `internal/repair` | ✅ | 代价模型 + 贪心修复 + 预算判定 |
| `internal/httpapi` | ✅ | 4 个 HTTP 端点（标准库 `net/http`） |
| 运行时 / 调度 / 总线 | ⏳ | 计划中 |
| SDK / `truss build` | ⏳ | 计划中 |
| 演示前端 | ⏳ | 计划中 |

**67 个测试，`go test ./...` 约 0.1 秒跑完。**

---

## 3. 快速开始

需要 **Go 1.27+**。

```bash
git clone https://github.com/TimeOoout/truss.git
cd truss

# 构建发布版（约 7 MB）
go build -trimpath -ldflags "-s -w" -o bin/truss.exe ./cmd/truss

# 启动（默认监听 127.0.0.1:8420）
./bin/truss.exe
```

> macOS / Linux 下把 `truss.exe` 改成 `truss` 即可。

验证：

```bash
curl http://127.0.0.1:8420/healthz
# {"status":"ok","version":"dev"}
```

### 试一下校验

```bash
curl -s -X POST http://127.0.0.1:8420/v1/check \
  -H "Content-Type: application/json" \
  -d '{"manifests":[{
        "apiVersion":"truss/v1",
        "declared":{
          "name":"text-tools","version":"1.0.0","mode":"native",
          "dependencies":{"hard":[{"name":"ghost","versionRange":"1.0.0","onFailure":"abort"}]},
          "runtime":{"entry":"plugin.wasm"}
        }
      }]}'
```

```json
{
  "ok": false,
  "unverified": true,
  "violations": [{
    "ruleId": "G-002",
    "severity": "error",
    "path": "declared.dependencies.hard",
    "message": "text-tools@1.0.0 依赖的插件 \"ghost\" 不存在"
  }]
}
```

把 `/v1/check` 换成 `/v1/repair`，并加上 `"budget": 10`，就会得到一份带代价的修复计划，以及修好的清单。

---

## 4. 目录结构

```text
cmd/truss/          程序入口（只做参数解析、信号接管、调用 app.Run）
internal/app/       组装与进程生命周期
internal/httpapi/   HTTP 层：只做编解码与路由，不含业务规则
internal/manifest/  插件清单结构与结构级校验
internal/graph/     依赖图：拓扑分层、环检测、幻影节点（纯算法，零依赖）
internal/gate/      校验层：6 条图规则 + 结构化诊断
internal/repair/    修复层：代价模型 + 贪心修复 + 预算判定
docs/               规格文档与图示
scripts/            辅助脚本
```

**依赖方向是单向的**：`cmd → app → {httpapi, gate, scheduler}`，`gate → {graph, manifest}`。
`internal/graph` 与 `internal/gate` 不 import 任何网络 / 进程 / WASM 包——所以它们可以被毫秒级测试，也可以被论文实验直接引用。

---

## 5. 核心概念

### Manifest 分两段

| 段 | 谁写 | 能否被修改 | 语义 |
|---|---|---|---|
| `declared` | 插件作者（人或 LLM） | 能（这是修复对象） | 声称自己是什么、需要什么 |
| `observed` | 构建工具 | **不能**（只读证据） | 构建时实际观测到的事实 |

两段一比，就能发现**隐藏依赖**（代码用了、清单没写）和**过度声明**（清单写了、代码没用）。

### 校验规则

- **M-001 ~ M-011**：结构规则，看单个清单（版本号、模式与运行时匹配、工具名唯一……）
- **G-001 ~ G-006**：图规则，看整个依赖图（环、幻影节点、版本不满足、欠声明、过度声明、能力越权）

完整定义见 [`docs/manifest.md`](docs/manifest.md)。

### 修复代价

```
删硬依赖边 > 删软依赖边 > 改版本 > 加边 = 加能力
     5          3         2       1       1
```

数值本身不重要，重要的是相对次序——贪心策略只比较单位代价的收益。

---

## 6. HTTP 接口

| 方法 | 路径 | 说明 |
|---|---|---|
| `GET` | `/healthz` | 健康检查，返回版本号 |
| `GET` | `/v1/plugins` | 插件列表与依赖图（占位） |
| `POST` | `/v1/check` | 校验一批清单，返回结构化诊断 |
| `POST` | `/v1/repair` | 带预算的修复，返回计划与修好的清单 |

两个 `POST` 共享同一套校验规则，所以「接口里查到的」与「安装时真正执行的」永远一致。

---

## 7. 开发

```bash
go test ./...        # 67 个测试
go vet ./...
```

工程约定（分层纪律、命名、测试要求）见 [`CONVENTIONS.md`](CONVENTIONS.md)。
依赖图的直观解释见 [`docs/graph.svg`](docs/graph.svg)。

---

## 8. 路线图

- [x] 清单结构与结构级校验
- [x] 依赖图：分层 / 环 / 幻影
- [x] 图规则校验与结构化诊断
- [x] 带预算的贪心修复
- [x] HTTP 接口
- [ ] 局部搜索优化 + 与最优解的近似比
- [ ] 插件运行时（wazero WASM / 子进程）
- [ ] 调度器与消息总线（能力鉴权）
- [ ] Truss SDK 与 `truss build`
- [ ] 演示用软件中心前端

---

## 9. 命名

**Truss**（桁架）——一种用最短杆件支撑最大跨度的结构。
这个项目的目标与之同构：用尽可能小的核心，支撑尽可能多的插件。

---

## 10. License

待定（计划 MIT）。
