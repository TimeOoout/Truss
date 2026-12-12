# Truss 开发约定

> 对应版本：v1.0.0-beta.1（最后核对 2026-12-13）

本文件是给人和 AI 共同遵守的工程约束。改动架构约定时先改这里，再改代码。

## 1. 技术栈

- Go 1.27，**CGO_ENABLED=0**（纯 Go，单文件交付）
- 内嵌 HTTP：标准库 `net/http`（ServeMux 方法路由），只做入口与路由，不承载业务逻辑
- wasm 运行时：wazero + Extism PDK（进程内 WASM 沙箱）
- exec 运行时：`os/exec` + localhost HTTP（进程隔离）
- 托盘：`gogpu/systray`，隔离在 `internal/tray` 单文件适配层之后，可整体替换

## 2. 分层与依赖方向

```
cmd/truss        →  internal/app        （组装、配置、生命周期）
internal/app     →  internal/{gate,scheduler,bus,runtime,tray}
internal/scheduler → internal/{graph,manifest,runtime}   （只依赖接口）
internal/gate    →  internal/{graph,manifest}
internal/graph   →  仅标准库
internal/manifest→  仅标准库
```

三条硬性纪律：

1. **调度层不 import WASM 或子进程实现包**，只依赖 `Runtime` 接口。
2. **`internal/graph` 与 `internal/gate` 不 import 任何网络 / 进程 / WASM 包**，纯数据结构 + 纯算法，`go test` 毫秒级可跑完几百用例。
3. **HTTP 层不承载业务逻辑**，handler 只做解码、调用、编码。

违反以上任一条的 PR 直接驳回。

## 3. 领域模型

插件按**对象**建模，不按配置文件建模：

| 对象概念 | 对应 |
|---|---|
| 对象身份 | `name` + `version` |
| 对象方法 | 工具定义（含 JSON Schema），唯一对外接口 |
| 对象引用 | 硬依赖 / 软依赖 |
| 生命周期 | 安装 → 实例化 → 调用 → 销毁 |
| 方法调用 | 消息 `{对象, 方法, 参数}`，经 Bus 路由 + 能力鉴权 |

Gate 的校验规则都落在对象引用图上：无环、无幻影节点、能力声明与工具定义一致。

## 4. 编码风格

- 接口只在**有第二个实现**时引入；不写 `Manager` / `Helper` / `Util` 这类空壳。
- 构造函数 `NewXxx(...) (*Xxx, error)` 负责不变式校验，不暴露裸 struct 字面量做初始化。
- 错误用 `fmt.Errorf("...: %w", err)` 包装；对用户可见的拒绝走结构化诊断（规则 ID、级别、定位路径），不返回到处拼接的字符串。
- 所有对外的入口（HTTP handler、插件调用）必须有超时与 panic 恢复。
- 日志用 `log/slog`，不引第三方日志库。

## 5. 测试要求

- `internal/graph`、`internal/gate`：表驱动单测，覆盖环、幻影节点、能力不一致、预算边界。
- 近似质量测试：小规模图上与 ILP/穷举最优解比对，记录近似比。
- 运行 `go test ./...` 必须在毫秒到秒级完成；涉及进程/WASM 的测试打 `-short` 跳过。

## 6. 提交规范

- 提交信息用祈使句，首行 ≤ 50 字符：`add phantom-edge detection to gate`
- 一个提交只做一件事；格式化与逻辑改动分开。
- 提交前必须 `go vet ./...` 与 `go test ./...` 通过。
