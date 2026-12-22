# 0069 · 第七轮 CR 剩余项清理（二）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0069",
  "title": "第七轮 CR 剩余项清理（二）",
  "date": "2026-12-19",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-19 · 版本 `v2.2.0-alpha`

- **CR-126 已修**：`readWasmLine` 使用 `ReadSlice` 累积读取，单行上限 8 MiB；超长输出返回错误，不再让 unbounded `ReadBytes` 吃宿主内存。
- **CR-127 主要已修**：新增 `lazyPythonRuntime`；`stack.load` factory 只解析解释器，首次 `Open/Start` 才运行 `preparePythonRuntime`（venv/pip）。调度器支持 `StartTimeout()` 接口，Python 首次启动给 10 分钟，其它插件仍默认 10s；`preparePythonRuntime` 仍使用调用方 ctx。（解释器自动下载仍在 factory 的 pythonInterpreter 里，属于剩余尾项。）
- **CR-129 已修**：`PythonOnPath` 遍历 PATH 上所有 `python3`/`python` 候选（Windows 按 PATHEXT 枚举扩展名），逐个试跑；app 解释器解析在 PATH 之后补 `py` 启动器（runtime 追加 `-3`）。
- **CR-140 已修**：`applyTWCCandidate` 写项目/工作流/gap 文件前用 `ensureNoSymlinkPath` 逐段检查根目录与路径组件，拒绝 symlink/junction 及非普通文件目标。
- **CR-141 已修**：新增 `cmd/truss/project_templates_test.go`（ASCII 名称清洗、builtin minimal/dev-workflow 加载、`-list` 去重/过滤）；模板 E2E 的恒假 `"builtin": "fix"` 条件改为只检查 200；fix 测试对 gofmt 错误不再 Skip。
- **CR-137 已修**：更新 `sdk/capability_wasip1.go`、`docs/architecture.md` 三处已落地能力描述、`python_venv.go`/`python_test.go`/`workflow.go` 文件头版本、`project_init.go` 默认模板说明、`project.go` init/模板 flags usage、ROADMAP M25 E2E 与 pluginRefs 债描述。
- **CR-131 仍部分**：symlink 已跳过；硬链接仍可指向项目外（未处理）。
- **CR-130 仍部分**：已有 `.old` 入口恢复、回滚报错；崩溃状态机/旧调度器 Stop 顺序未彻底重构。

全量 **356 pass（281 顶层 + 75 子测试，1 skip）**，vet 0，构建 12,252,160 B。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
