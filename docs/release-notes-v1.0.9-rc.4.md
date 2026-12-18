# Truss v1.0.9-rc.4 · Where_the_expedition_starts

> 发布阶段：**rc.4（候选版）**，用于跨机验证与演示。
> 相对 rc.3 的改动见文末「rc.4 变更」。
> 不是正式版：`v1.0.9-release` 要等验证通过后再打。

## 这是什么

Truss 是面向 LLM 生成插件的**架构维护层**：

- **安装期**：把不可信的清单当图来看，用带预算的图编辑修复成可调度对象；
- **运行期**：用能力网关约束插件行为，并记录每一次越界操作。

一句话：**让 AI 负责微观的代码生成，让微内核负责宏观的架构维护。**

## 这个版本能做什么

| 能力 | 说明 |
|---|---|
| 清单校验 | 22 条结构规则（`M-000`~`M-022`）+ 3 条缓存规则 + 6 条图规则 |
| 依赖图修复 | 贪心 + 一步前瞻 + 局部搜索；190 组随机样本中 183 组与穷举最优完全一致 |
| 插件安装 | zip → Gate 校验 → 落盘 → 调度启动；失败返回 400 + 结构化 violations |
| 分层调度 | Kahn 拓扑分层，同层并发，失败回滚；支持运行时重载 |
| 能力网关 | 每插件独立令牌；身份由令牌解析；路径约束含符号链接/Windows junction 拦截 |
| 审计 | 每次 `capability.call` 落事件日志，可在页面查看 |
| 单文件交付 | 8.65 MiB，零第三方依赖，`CGO_ENABLED=0` |
| 演示页 | 概览 / 校验修复 / 插件 / 构建 / 事件 五个视图，令牌自动注入 |

## 快速开始

Windows x64 解压即用：

```powershell
.\truss.exe
# 浏览器打开 http://127.0.0.1:7777/
```

首次运行会创建 `./.truss`（数据目录）并写入 `admin.token`。
完整演示动线见 `demo.md`，验证清单见 `CHECKLIST.md`。

从源码构建插件需要 Go：没装也能用——`truss build` 会自动下载并校验固定版本（go1.27.5）。

## 包里有什么

```
rc/
├── truss.exe              主程序
├── plugins/               三个已编好的示例插件（装完即用）
├── sources/               对应源码（测「构建」功能）
├── demo.md                七步演示动线
└── CHECKLIST.md           跨机验证清单
```

## 与上一版的变化（自 v1.0.8 起）

- **能力网关**：从"能调用"变成"可鉴权、可审计、可追责"
  - 每插件独立令牌，身份不再取自请求体
  - 默认拒绝：未配置令牌即 403，不再静默放行
  - 文件访问限制在插件数据目录内，含符号链接与 junction
- **安装**：安装/卸载后重建运行时栈（清单、策略、令牌、调度器），装完即生效
- **构建**：`observed.capabilitiesUsed` 由 AST 扫描产生；支持 `SOURCE_DATE_EPOCH` 可复现构建
- **可靠性**：数据目录单实例锁；端口占用自动顺延；崩溃现场与日志轮转修复
- **演示页**：新增概览、插件管理、从源码构建、事件日志

## 已知边界（不要当成缺陷）

| 项 | 现状 |
|---|---|
| wasm 运行时 | 未实现（M10）；`--target=wasm` 明确拒绝 |
| 强制文件隔离 | 只有 wasm 能强制；exec 是"约定 + 审计" |
| 同名不同 publisher | v1 安装期拒绝；身份键重构在 v1.1 |
| repair 口径加固 | 押后 v2（论文实验数据需要固定口径） |
| 跨平台 | 只验证了 Windows x64；Linux/macOS 未验证 |
| 代码签名 | 未签名，SmartScreen 可能拦一次 |

## 验证状态

- `go test ./...`：223 个用例全过（1 个环境 skip）
- `go vet` / `gofmt`：干净
- 消融实验：`go test -tags eval -run TestAblation -v ./internal/repair` 可复现
- 跨机验证：**进行中**（见 `CHECKLIST.md`）

## 反馈

发现问题请附：

1. 终端最后 20 行输出；
2. `rc/.truss/.log/<会话>/events-*.jsonl` 的末尾几行；
3. 页面截图（如果是界面问题）。

## rc.2 变更（相对 rc.1）

- `index.json` 的 `version` 改为记录**当前 truss 版本**（如 `v1.0.9-rc.2`），不再写 schema 整数
- 页面粘贴构建的源码留在 `<data>/src/<插件名>/`；构建临时产物在 `<data>/.temp/`，**安装成功后只清除本次构建的目录**（并发安全），源码不删
- 页面构建加互斥，避免并发构建互删源码目录
- 演示页案例更新到当前清单结构（11 个），新增结构/命令/wasm/能力越权等
- 文档：新增文档地图，重写技术债清单

## rc.3 变更（相对 rc.2）

审计（`.codereview/audit-2026-12-17.md`）后的修复：

- **P0**：Linux 测试的平台假设修正（A1）；11 个文件补齐三段式头、build tag 顺序规则（A2）；
  `architecture.md` 依赖表与 README 包清单校正（A3/A4）；devnote 状态字段语义（A5）；
  新增 `internal/repocheck` 机器门禁（A6）
- **P1**：`newToken` 改 fail-closed（B1）；令牌/演示页边界写入 positioning（B2/B3）；TOCTOU 注释（B4）；
  进程树终止优先级上调为高（B6，尚未修复）
- 规划：ROADMAP 按 TWC 重排（v2 加 TWC L1 / dev-workflow 模板；v3 = TWC L2/L2.5；v4 = 原 v3）；
  devnote 0017/0018 入库
- 版本：`v1.0.9-rc.3`

## rc.4 变更（相对 rc.3）

- **B6 修复：进程树终止**——`Stop` 不再只杀直接子进程：
  - Windows 用 Job Object（`KILL_ON_JOB_CLOSE`）结束整棵树；挂 Job 失败退回 `taskkill /T /F`；
  - Unix 用独立进程组 + `SIGKILL`；
  - 新增回归测试 `TestExecStopKillsProcessTree`（父假插件派生孙进程，Stop 后断言孙进程退出）。
- 版本：`v1.0.9-rc.4`
