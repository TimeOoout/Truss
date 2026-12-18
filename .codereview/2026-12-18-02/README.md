# Truss Code Review · 2026-12-18-02（v2 第二轮 / 第七轮 CR）

> 返回评审索引：[.codereview/README.md](../README.md)

- **评审日期**：2026-12-18
- **评审版本**：`v2.1.1-beta.1`（进入本轮 CR）
- **基线**：代码基线 `3e59cd2`（评审开始时工作区干净）
- **范围**：自上一轮验收（`v2.0.3-beta`，`2a9d1aa`）以来的全部改动：
  M22 收尾（CLI / provider / 激活检查 / 事件总线）、wasm 运行时与 SDK wasip1、
  Python 模式 / 自动下载 / build 目标 / 附加脚本安装 / venv 依赖自检、
  Go toolchain 新路径、Apache-2.0 + DCO、M25 fix builtin / project init 模板 / 可选模板接口。
- **方法**：阅读新代码与文档 + `gofmt -l`（clean）+ `go vet ./...`（通过）+
  `go test -count=1 ./...`（**349 pass = 274 顶层 + 75 子测试，另 1 skip**）；
  结合已跑过的本地 E2E 记录（devnote 0054/0055/0056/0057/0058/0062）；本轮评审阶段不改源码。
- **未做**：`-race`（Windows + CGO_ENABLED=0 无 gcc）、多会话 M30、真实浏览器交互。

## 结论摘要

**P0 无；P1 无；P2 5 条；P3 3 条。** 新功能的单元测试与手工 E2E 都通过，但问题集中在
**“超时/失败路径”“默认环境假设”“可重复测试资产”** 三处：

1. `Wasm.Call` 超时后读 goroutine 泄漏并可能并发读同一个 `bufio.Reader`（CR-111）；
2. Windows 上 PATH 的 Microsoft Store `python` alias 会挡住托管 Python 自动下载（CR-112）；
3. 默认自动下载的 embeddable Python 不含 venv/pip，声明 dependencies 的插件默认失败（CR-113）；
4. 5 条关键 E2E 脚本都在 gitignore 的 `.scripts/`，库里没有可重复回归保护（CR-114）；
5. 默认 dev-workflow 模板的 `doc-sync` 是 Truss 专属 repocheck，新项目照模板跑会失败（CR-115）。

P3：wasm/python 关键文件头与注释在大改后仍是旧说法/旧版本（CR-116）、
`dist/` 分发包在模板接口改动后未更新且构建脚本不入库（CR-117）、
venv 在 `stack.load/每次 install` 就 eager 创建并在失败前删除旧 venv（CR-118）。

## 阅读顺序

1. [01-sdk-wasm-python.md](01-sdk-wasm-python.md) —— CR-111 ~ CR-113
2. [02-template-toolchain-tests.md](02-template-toolchain-tests.md) —— CR-114 ~ CR-118
3. 证据与命令：本文顶部基线；E2E 详细输出见 `.devnote/0054`~`0062` 与 `.scripts/` 下脚本

## 后续

本轮尚未进入修复；下一步按 finding 逐条修复并写 `RESULT.md`（预计修 CR-111/112/114/115，CR-113/117/118 部分接受或留后续）。
