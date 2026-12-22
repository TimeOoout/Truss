# 0068 · 第七轮 CR 剩余项清理（非 P1）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0068",
  "title": "第七轮 CR 剩余项清理（非 P1）",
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

本轮继续清 CR-119～146 中未修/部分项：

- **CR-122 已修**：wasm 能力桥的 `plugin.call` / `bus.subscribe` / `bus.publish` 在 app 闭包内写审计事件
  （成功 `plugin.call` / `bus.*`，失败 `*.denied`，带 `via:"wasm"`）。
- **CR-139 已修**：`/v1/bus/publish` 只有 `capability.ErrDenied` 才回 403 + `bus.publish.denied`；
  其它投递/参数错误回 502 + `bus.publish.error`（不再把部分订阅失败伪装成权限拒绝）。
- **CR-135 已修**：模板外部根 `-list` 结果去重。
- **CR-142 已修**：新增 `sdk/python/embed.go`（`//go:embed truss_sdk.py`）；`buildPython` 在作者目录没有
  `truss_sdk.py` 时自动把 SDK shim 作为附件打包（作者同名文件优先）。
- **CR-130 部分改进**：`preparePythonRuntime` 入口检测 `venvDir` 缺失而 `.old` 存在时恢复旧 venv；
  回滚 rename 失败不再被忽略。崩溃窗口/与旧调度器 Stop 的顺序仍未完全改。
- **CR-141 部分改进**：`workflow_fix_test` 对 gofmt 错误从 `t.Skipf` 改为 `t.Fatalf`（不再掩盖）；
  `cmd/truss` 测试与 E2E 断言仍未补。
- **CR-129** 仍为部分（裸命令名已修，PATH 多命中/`py -3` 未改）；**CR-126/131/137** 仍为部分；
  **CR-127**（venv eager）、**CR-140**（twc_apply symlink）、**CR-141 其余**仍未修。

全量 **353 pass（278 顶层 + 75 子测试，1 skip）**，构建 12,238,848 B（新增内嵌 Python SDK shim）。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
