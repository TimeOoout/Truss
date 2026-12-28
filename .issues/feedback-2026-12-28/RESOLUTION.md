# 使用反馈归档与处理结果（2026-12-28）

- 来源：`D:\TimeOoout@outlook.com\.Projects\Bot-Lienis\lienis-assistant\issues\`
- 归档目录：`.issues/feedback-2026-12-28/`
- 归档日期：2026-12-28
- 原文：`README.md` 与 `001`–`008` 共 9 个文件，逐字复制（SHA-256 与来源一致），原文件未修改
- 处理基线：`083e8f5`；修复提交：`76186a0`（`fix(workbench,cli): surface recent runs, readable logs and feedback fixes`，已推 `main/main`）
- 产物：`v2.7.2-alpha` exe `14,210,048` bytes，SHA-256 `37619410A810E178F5F6130AF61AD99BD1B6DE7BE3A0B482D3894789A64BA11E`
- 性质：用户使用反馈，**不是**独立 CR finding，不写入 `.codereview/ledger.json`；第十九轮验收另行闭合（[01-acceptance-1.md](../../.codereview/2026-12-25/01-acceptance-1.md)）

## 逐条处理

| 编号 | 状态 | 处理与位置 | 回归 |
|---|---|---|---|
| [001](001-plugin-json-source-schema.md) | 已修（文档） | [docs/manifest.md](../../docs/manifest.md) §8 增加构建源 `plugin.json` 字段表、最小 Python 示例，明确不能写 `mode`/`sdk`/`runtime`/`observed`；BOM 提示同步 | `TestBuildSourceAcceptsUTF8BOMMeta` |
| [002](002-truss-sdk-file-location.md) | 已修（文档） | [docs/sdk-capabilities.md](../../docs/sdk-capabilities.md) 与 manifest §8 写明 `truss build --target=python` 自动注入内嵌 `truss_sdk.py`，无需从已安装插件复制；源码副本在 `sdk/python/truss_sdk.py`。自动注入本身沿用既有构建逻辑 | 既有 Python build/E2E |
| [003](003-plugin-call-project-root-unavailable.md) | 已修（文档边界） | [docs/sdk-capabilities.md](../../docs/sdk-capabilities.md)、[docs/quickstart.md](../../docs/quickstart.md) 明确 standalone `truss plugin call` 下 `TRUSS_PROJECT_ROOT` 为空、`project:` / `run:` 根不可用，需走 workflow run 或显式传 root；未新增 `--project` | 文档检查 |
| [004](004-reinstall-same-version-M016.md) | 已修（CLI） | 新增 `truss plugin install --replace`：仅对同 `publisher/name@version` 先卸载再重装，数据保留；未带 `--replace` 的 M-016 增加升版本 / `--replace` 提示。见 `cmd/truss/plugin_replace.go` | `TestPluginInstallCLIReplaceSameVersion` |
| [005](005-twc-context-project-token-access-denied.md) | 已修（CLI 回退 + 提示） | `cmd/truss/projectctx.go`：宿主已签发 token 但 `project.token` 因权限/沙箱无法落盘时，输出权限警告并使用本次内存 token 继续，下次调用重新 ensure；不再混成“项目不存在”。不改变外部沙箱 ACL | `TestEnsureCLIProjectTokenUsesMemoryTokenWhenPersistFails` |
| [006](006-inputs-file-bom.md) | 已修 | `cmd/truss/jsonutil.go` + `run.go` / `plugin_call.go` 容忍 `--inputs-file` 的 UTF-8 BOM；`internal/platform/build/{build,assemble}.go` 容忍构建源 `plugin.json` 的 BOM | `TestTrimUTF8BOMForJSONInputs`、`TestBuildSourceAcceptsUTF8BOMMeta` |
| [007](007-plugin-uninstall-needs-uuid.md) | 已修（CLI + 文档） | `cmd/truss/plugin_resolve.go` 让 `open`/`close`/`uninstall` 接受 UUID、`publisher/name`、唯一短名、`name@version`；歧义时列出候选；help/docs 同步 | `TestResolvePluginSelector` |
| [008](008-workflow-input-name-regex.md) | 已修（报错 + 文档） | `twc/project/project.go` 的 P-030 报错给出正则与 `display_name` 示例；[docs/twc-schemas.md](../../docs/twc-schemas.md) inputs 行补 `^[a-z0-9][a-z0-9._-]*$` | `TestWorkflowInputNameMessageIncludesRule` |

## 同批工作台反馈

- 概览此前只渲染活动 run，已改为显示最近运行的已完成 run，并可点击 runId 进入 Runs 对应详情（`workbench.js` 的 `renderOverview`/`runItem` 与 `go-run` 处理）。
- 日志从宽表格改为条目卡片：级别、事件、时间、内联字段摘要（长值截断），原始 JSON 折叠保留（`renderLogs` + CSS）。
- 回归：`workbench_details_ui_test.go` 的 Node harness 断言概览最近运行、run 详情打开和日志可读结构。

## 验证

- `truss run -workflow default .`：`20261228-151702-ed89` 通过
- `truss run -workflow page .`：`20261228-151832-7b68` 通过
- 归档变更复核：`truss run -workflow default .`：`20261228-152441-1c42` 通过
- `truss roadmap check`、`records-validate`、`cr_ledger.py check` 通过
- 修复与验收记录：[76186a0](https://github.com/TimeOoout/Truss/commit/76186a0)、[01-acceptance-1.md](../../.codereview/2026-12-25/01-acceptance-1.md)
