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

---

## 2026-12-29 增补：009–014（v2.7.4-alpha）

- 归档日期：2026-12-29；归档目录：`.issues/feedback-2026-12-28/`（沿用与 001–008 相同的实际目录名）
- 新增原文：`009`–`014` 共 6 个文件，逐字复制（SHA-256 与来源一致）；本目录 `README.md` 索引补 009–014
- 来源：`D:\TimeOoout@outlook.com\.Projects\Bot-Lienis\lienis-assistant\issues\`
- 处理基线：`33228d9`（`feat(feedback): implement 009-014 fixes, UI hints and hook docs; bump v2.7.4-alpha (PATCH +1)`）；随后 0104/0105 与归档修正、release.ps1 Go 校验补齐也在 tag `v2.7.4-alpha` 内
- 决策记录：[0104](../../.devnote/0104-plugin-runtime-state-feedback.md) / [0105](../../.devnote/0105-dsh-per-project-hook-config.md)
- 性质：用户使用反馈，**不是**独立 CR finding，不写入 `.codereview/ledger.json`；009 归项目侧（Bot-Lienis 更新脚本/入口管理），Truss 不改代码
- 发布：tag `v2.7.4-alpha`（prerelease）；本地 Go 1.27.5 构建 `Still_Here-v2.7.4-alpha-truss.exe` `14,296,576` B（SHA-256 `dba849bc585cff206b05b29847b218cf83beb76bcdcea53eebc3c1ae43573296`）、`v2.7.4-alpha.zip` `5,738,548` B（SHA-256 `59015219cb283c11cdcd91cd93ee80d5b95ee9ec077a450f90103136630a732b`）；校验和见 Release `SHA256SUMS.txt`

| 编号 | 状态 | 处理与位置 | 回归 |
|---|---|---|---|
| [009](009-update-renames-truss-exe.md) | 项目侧（不改 Truss） | 由 Bot-Lienis 维护稳定 `truss.exe` 入口；README 说明下载后重命名为 `truss.exe` | — |
| [010](010-state-files-access-denied-after-update.md) | 已修（提示 + 预检） | 新增 `internal/platform/datadir`：启动前 `Ensure`/`Preflight`，统一 `Access is denied` 提示并覆盖锁、日志、管理员/审批/项目 token、CLI/MCP 读令牌；README 补低权限/受限环境排查 | `internal/platform/datadir` 测试、`cmd/truss` 文档/测试断言、`go test ./...` |
| [011](011-plugin-registry-lost-after-index-reset.md) | 已修 | `internal/storage/registry/recover.go`：`index.json` 缺失或 records 为空时从 `.plugin/**/manifest.json` 校验重建并原子写回，非法/半装目录跳过并告警，损坏索引不覆盖；`pending` 增加按需启动 `note` 并在状态 API/CLI 透出 | `recover_test.go`、`installed_recovery_test.go`、`status_note_test.go` |
| [012](012-project-state-dir-delete-denied.md) | 已修（Windows 权限自保） | `internal/platform/datadir`：Windows 新建 dataDir 带保护 DACL + Low 标签（当前用户/登录 SID/restricted capability SID/SYSTEM/Administrators）；已有目录只读审计并 best-effort 修复；拒绝 ACE 修不了时清晰报错；只处理 Truss 自有 dataDir 树，不碰 exe/项目源码/工作区根 ACL | `datadir` Windows 测试、`ensure_windows_test.go`、本机 Windows 冒烟与 CI windows-latest |
| [013](013-python-plugin-console-windows.md) | 已修 | Windows 下 Truss 拉起的插件主进程、Python 探活、venv/pip 子进程统一 `HideWindow + CREATE_NO_WINDOW` | `console_windows_test.go`、runtime/pythonenv 既有测试 |
| [014](014-no-custom-plugin-launch-args.md) | 已修 | 构建源 `plugin.json` 顶层 `args` → 成品 `declared.runtime.args`（Python 追加在脚本后，exec/wasm 按各自语义）；manifest/SDK 文档同步；暂不引入 `python.interpreter` | `assemble_test.go`（args 生效 + runtime 对象仍被拒） |

### 验证（v2.7.4-alpha）

- `truss run -workflow default .`：`20261229-063137-a1bb`（版本升版后）通过；`cr_ledger.py check`、`roadmap check`、`project check` 通过
- 本机 `scripts/release.ps1 -Tag v2.7.4-alpha -NoTag`：`go vet ./...`、`go test -count=1 ./...`（含 Windows 测试）、single-exe smoke、Linux cross-build 全部通过；Go 工具链校验为 go1.27.5
- tag `v2.7.4-alpha` 推送后由 `release.yml` 在 windows-latest 重建并发布 prerelease，产物校验和见 Release `SHA256SUMS.txt`
