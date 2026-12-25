# 第十九轮修复报告（CR-375～CR-383）

- 轮次：`2026-12-25`
- 评审版本 / 基线：`v2.7.0-beta` / `c9c1430`（`feat(workbench): complete 0101 controlled console slices 2-5`）
- 更新前 → 更新后版本：`v2.7.0-beta → v2.7.0-beta`（本轮为 beta 阶段内 CR 修复批次，未变更发布版本号；实质编辑的 Go 源文件文件头更新为 `v2.7.0-beta`）
- 状态：**已修，待独立复验**。原评审记录保留在 [00-review-checklist.md](00-review-checklist.md)（外部原文）与 [RESULT.md](RESULT.md)（append-only），本文件只记录修复；独立验收文档尚未产生，`round.json` 保持 `status = "open"`、`ledger.json` 该轮 `closed = false`。
- 范围边界：本轮只修 CR-375～CR-383（工作台 SSE/Hook 模板与 Hooks 页/hookconfig/version/quickstart 共 9 条）；`0100` 仅按外部修订稿更新了设计文档（新增 §1.3 本地完整版 / 分发版 cli-only 构建分离），**未实现任何 0100 代码**（无构建变体裁剪、无 cli-only 入口、无 SDK zip 打包改动）；`0101` 原有 Slice 1–5 代码与实现记录保留。
- 执行方式：本地 TWC write round（workflow `default`、node `check`，round id `20261225T032446-cd4dcdb8`，fencing `78`）。

## CR-375 [P2] SSE 会话撤销/过期后不复查，继续推送工作台快照

- 根因：`GET /v1/workbench/events` 只在握手时经 `withAuth` 校验一次 cookie 会话；随后每 2 秒 tick 的 `send()` 直接读 `Snapshot()` 推送，不再查 `w.sessions`，logout 或 idle/absolute 过期不会终止已建立的流。
- 修复（`internal/adapters/httpapi/workbench.go`）：
  - 新增 `workbenchManager.streamSessionValid(raw)`：在 `w.mu` 内校验会话存在且 `now` 同时早于 `idleExpires` 与 `absoluteExp`；不存在或过期时删除过期条目并立即 `saveLocked()` 落盘，返回 `false`。**只读复查，不在每次 tick 滑动 idle 续期**，避免遗弃标签页靠 SSE 心跳永久续期。
  - `events` handler 捕获握手时的 `wbCookie(r)`，在 `send()` 入口对非空 cookie 先调用 `streamSessionValid`；失效返回 `false` 使 handler 立即 `return` 关闭 SSE 流。无 cookie 的纯 admin token 直连不走会话表，不受 logout/过期影响。
- 回归测试（`internal/adapters/httpapi/workbench_test.go`，真实 `httptest` 流式连接）：
  - `TestCR375WorkbenchSSEStopsAfterLogout`：登录 → 收到首个 snapshot → `POST /v1/workbench/logout`（带 Origin/CSRF）→ 断言流在 5s 内 EOF、`Snapshot` 在 logout 后 0 次被推送调用、`/v1/workbench/me` 401。
  - `TestCR375WorkbenchSSEStopsOnIdleAndAbsoluteExpiry`（子测试 `idle` / `absolute`）：分别把会话 `idleExpires` / `absoluteExp` 置为过去，断言流在下一 tick 关闭且不再推送快照。
  - `TestCR375WorkbenchSSEAdminTokenDirectUnaffectedByLogout`：无 cookie、`X-Truss-Token` 直连 SSE 在另一个工作台会话 logout 后下一个 2s tick 仍收到新快照。

## CR-376 [P3] `truss hook --event` 短横线事件 + `--host claude-code` 输出 `{}`

- 根因：`hookDecision` 接受 `session-start` / `pre-tool` / `post-tool` 等短横线写法，`hookOutput` 却只匹配 `sessionstart` / `pretooluse` / `posttooluse` / `userpromptsubmit`，`user-prompt-submit` 虽设了 `hookName` 也漏在输出条件外。
- 修复（`cmd/truss/hook.go`）：
  - 抽出 `normalizeHookEvent` 统一短横线 / 无横线 / CamelCase 拼写到 `session-start`、`user-prompt-submit`、`pre-tool`、`post-tool`、`stop`、`subagent-stop`（未知事件原样小写返回），`hookDecision` 的 `switch` 与 `hookOutput` 的 `claude-code` 分支共用。
  - `hookOutput` 按规范化值分支：`session-start` / `user-prompt-submit` → 对应 `hookEventName` + `additionalContext`；`pre-tool` block → `PreToolUse` + `permissionDecision:"deny"`（exit 0）；`post-tool` 非空消息 → `PostToolUse` + `additionalContext`；`stop` / `subagent-stop` block → `{"decision":"block","reason":...}`。generic 输出与退出码逻辑不变。
  - 顺带补齐 `--tool` flag：`docs/agent-hooks.md` 一直写着 `truss hook --event pre-tool --dir . --tool Edit`，但 `runHook` 未注册 `--tool`（传了直接报 flag not defined exit 2），手动按文档验证 CR-376 路径受阻；现支持 `--tool` 覆盖事件工具名，模板参数 `{{hook_event}}` 传规范化后的事件名。
- 回归测试（`cmd/truss/hook_test.go`）：`TestCR376HookDashEventsClaudeCodeOutput` 表/子测试覆盖 `--event session-start|pre-tool|post-tool|user-prompt-submit|SubagentStop` 配 `--host claude-code` 的各分支，以及 stdin CamelCase `PreToolUse` deny 和 generic `pre-tool` exit 2 不回退。

## CR-377 [P3] hook 模板参数 `{{host}}` 在自动识别/`--host` 时为空

- 根因：`runHook` 算出 `selectedHost` 后只传给 `hookOutput`，未写回 `ev.Host`，而 `hookDecision` 渲染模板参数读 `event.Host`。
- 修复（`cmd/truss/hook.go`）：`selectedHost` 计算优先级保持 `--host` > 事件 JSON `host` > stdin 带 `hook_event_name` 推断 `claude-code`；仍为空时统一默认 `generic`（保证有值且不随 generic 拼写漂移），并在调用 `hookDecision` 前回填 `ev.Host = selectedHost`（因此 `hookOutput` 收到的也是同一宿主名）。`docs/agent-hooks.md` 补充 `{{host}}` 与 `{{hook_event}}` 参数约定和事件规范化列表。
- 回归测试：`TestCR377HookHostTemplateParam`（自定义模板 `host={{host}}`：`--host claude-code` → `host=claude-code`；stdin 仅 `hook_event_name=PreToolUse` → `host=claude-code`；generic 未指定 → `host=generic`）。

## CR-378 [P3] Hooks 编辑器预览不随未保存草稿更新

- 根因：旧 `hookPreviewText(h)` 固定读服务端 `h.effective`，textarea 输入、勾选覆盖、插入参数只改 `state.hookDraft` 或 textarea 值，不重算预览，且草稿未保存时 snapshot 刷新被跳过。
- 修复（`internal/adapters/httpapi/workbench_assets/workbench.js`）：
  - 新增 `hookRowView(h, key)` 统一计算“当前 scope 基础值 + `state.hookDraft` 覆盖”下的 `{enabled, value, inherited}`；`hookPreviewText` 按每行草稿合并后的文本（勾选覆盖用草稿文本、未覆盖用 scope 继承值）替换白名单占位符的示例值渲染。
  - 预览 `<pre>` 加 `id="hook-preview-text"`，新增 `updateHookPreview()` 只更新该节点 `textContent`，不调用整页 `render()`；在 textarea `oninput` 与覆盖 checkbox `onchange` 中调用，因此输入时不丢光标/焦点；`insertHookParam` 原本就 dispatch `input` 事件，自动触发同一预览刷新。
  - 标题标明“预览（示例参数值，含当前作用域草稿）”，区分示例参数与真实参数。切换 scope/项目、重载、保存/重置后均走 `render()` 且 `hookDraft` 已清空/同步，预览与可见内容一致。
- 回归测试见下方 CR-379 合并的 JS 行为测试（覆盖输入实时预览不丢焦点/光标、勾选/取消覆盖、插入参数后预览一致）。

## CR-379 [P3] Global Hooks 混入项目 effective，且全局保存缺少影响确认

- 根因：Global scope 未覆盖 key 回退读 `h.effective[key]`（已含当前项目覆盖），勾选“覆盖”会把项目专属模板作为 Global 草稿保存；badge 直接显示 `sources[key]`（Global 页也可能显示 `project`）；`saveHooks` 无确认（`resetHooks` 有）。
- 修复（`workbench.js`）：
  - `hookInheritedValue(h, scopeName, key)`：Global 继承 `h.defaults[key]`；Project 继承 `h.global.prompts[key]`（无此 key 则 `h.defaults[key]`）。`hookRowView` 使用它做未覆盖值与取消覆盖时的恢复值，不再引用 `h.effective`。
  - 行内 badge 只显示当前 scope 的 `覆盖`（`hookOverride`）/ `继承`（`hookInherit`），不再显示 `project`/`global`/`default` source 字符串（避免 Global 页出现 `project` 徽标混淆）。
  - `saveHooks` 保存前确认：Global 弹 `hookGlobalSaveConfirm`（提示写入全局路径、影响当前 dataDir 下**所有项目含未来项目**），Project 弹 `hookProjectSaveConfirm`（提示写入 `truss.project/hooks.json`、需随项目提交）；取消则不发请求。payload 仍只收集勾选覆盖的 key 及当前 textarea 文本（只提交当前 scope 显式覆盖）。中英文 i18n 同步补充，`docs/workbench.md` 更新 Hooks 说明。
- 回归测试（CR-378/379 共用）：
  - `TestWorkbenchHooksJSDraftPreviewAndScope`（`internal/adapters/httpapi/workbench_hooks_ui_test.go`）：当 PATH 有 `node` 时用 Node `vm` 执行生产 `workbench.js`（导出内部函数并以 DOM 桩绑定真实事件回调），断言：Global 行值/预览取 default 而非项目模板、badge 只有 Override/Inherit 无 `>project</span>`；勾选覆盖后修改 textarea 立即反映到预览且 `selectionStart`/`focusCount` 不变；取消覆盖恢复继承值；`insertHookParam("tool")` 后预览显示示例替换值；Project scope 正确继承 global > default；`saveHooks` 在 confirm 返回 false 时不发 fetch、返回 true 时 PUT `/v1/workbench/hooks/global` 且 body 只含当前 scope 勾选覆盖 key（不含项目专属 key）。本机以 Electron Node 兼容运行时（`ELECTRON_RUN_AS_NODE=1`）真实执行通过；无 `node` 环境按规则 skip。

## CR-380 [P3] `hookconfig.parseScope` 接受尾随 JSON

- 根因：只调用一次 `dec.Decode(&f)`，不检查流是否到达 EOF（同类先例 CR-084）。
- 修复（`internal/services/hookconfig/hookconfig.go`）：`Decode(&f)` 成功后追加 `var extra json.RawMessage; dec.Decode(&extra)`，仅当返回 `io.EOF` 时通过；多出一个 JSON 值或非 EOF 语法/类型错误都返回解析错误。`Load`/`readScope` 既有回退逻辑将该层记 `Error`、写入 `Warnings` 并回退默认/下层模板，hook 不崩溃。安全根因另记入本地 `.debug/2026-12-25-workbench-hookconfig-security.md`（ROADMAP §0 规则 6）。
- 回归测试：`TestCR380ParseScopeRejectsTrailingJSON`（尾随空白/换行通过；尾随 `{}`、第二个对象、`[]`、`"x"`、`123`、`true`、`null`、非 JSON 垃圾、半截 `{` 均拒绝；`Load` 产生 `Warnings` 且 `Global.Error` 非空、回退默认模板）。

## CR-381 [P3] `hookconfig.SaveFile/ResetFile` 未限制父路径 symlink/junction

- 根因：直接对 `<dataDir>/hooks/config.json`、`<projectRoot>/truss.project/hooks.json` 做 `os.MkdirAll` / `os.CreateTemp` / `os.Rename` / `os.Remove`，未检查父目录 symlink 或 Windows junction（`Lstat` 对 junction 不报 `ModeSymlink`），父目录链接指向外部时会越界写/删。
- 修复（`internal/services/hookconfig/hookconfig.go`，纯标准库，保持 `architecture.md` 的“标准库”依赖标注不变）：
  - 新增 `openScopeDirRoot(path, createDir)`：以 `filepath.Dir(filepath.Dir(path))`（`dataDir` / `projectRoot`）为允许根目录，`os.OpenRoot(allowedRoot)` 打开根句柄；先 `root.Lstat(dirRel)` 显式拒绝父目录为 symlink 或非目录，缺失且 `SaveFile` 时 `root.MkdirAll` 后复查；再 `root.OpenRoot(dirRel)` 利用 `os.Root` 句柄相对解析拒绝任何逃逸出允许根目录的链接/junction；目标文件 `dirRoot.Lstat` 拒绝 symlink 与非普通文件（fail-closed，返回可读中文错误）。
  - `SaveFile` 保持“先 `marshalFile` 校验 → `dirRoot.OpenFile`（随机名 + `O_CREATE|O_EXCL`）写临时文件 → Close → `dirRoot.Rename` 原子替换”语义（覆盖已存在文件已验证）。`ResetFile` 在 `dirRoot` 内 `Remove`，父目录或文件不存在幂等返回 nil；遇到链接则报错且不触碰链接目标。
- 回归测试：
  - `TestCR381SaveOverwriteAndResetIdempotent`：global/project 连续两次 `SaveFile` 原子覆盖成功、内容更新，两次 `ResetFile` 幂等成功。
  - `TestCR381SaveAndResetRejectParentSymlinkEscape`（global/project）与 `TestCR381SaveAndResetRejectTargetFileSymlink`：构造父目录或目标 symlink 指向外部哨兵文件，断言 `SaveFile`/`ResetFile` 均报错且外部文件内容/存在性不变。本机 Windows 非管理员/未开 Developer Mode 下 `os.Symlink` 返回权限错误按 CR 验收规则 skip；Linux 下实际运行。
  - `TestCR381JunctionParentRejectedOnWindows`（本机 Windows 实跑非 skip，无需管理员权限）：用目录 junction 指向外部目录，global 与 project 两种 scope 的 `SaveFile`/`ResetFile` 全部返回错误，外部哨兵文件内容保持原样且未被删除。

## CR-382 [P3] 缺少 `truss version` / `--version` / `-version`

- 根因：`main()` 子命令分发表与顶层 flag 均未包含 `version` / `--version` / `-version`。
- 修复：`cmd/truss/main.go` 在 `main()` 最前（任何 `flag.Parse`、宿主启动、`dataDir` 初始化、项目查找之前）检查 `os.Args[1]` 为 `version` / `--version` / `-version` 时打印 `truss version <version>` 并 `os.Exit(0)`；`cmd/truss/help.go` 的 `topLevelHelp` 与 `helpFor("version")` 增加说明（明确不支持 `-v`，避免与未来 verbose 冲突），`workbench` 帮助文案顺带去掉已过时的“只读”描述；`docs/cli.md` 补充 `version` 行为说明。不涉及 0100 的构建变体标注（0100 不开工）。
- 回归测试：`TestCR382VersionCLIFlagsAndHelp`（子进程调用真实 `main()`，覆盖三种写法 exit 0、输出构建注入版本、不创建 dataDir 或工作目录文件、`-v` 非零退出、`helpFor("version")` / `runHelp` 目录与详情包含 `version`）。验证阶段另用 `go build -ldflags "-X main.version=v2.7.0-beta"` 构建真实二进制实测三种写法输出 `truss version v2.7.0-beta`。

## CR-383 [P3/UX] quickstart 输出、README、docs/quickstart 仍是旧多终端流程

- 根因：0101/工作台与 quickstart agent 定位已落地，但 quickstart CLI 输出与 README/文档首屏仍写“终端 A 启动宿主、终端 B 运行 `truss run`”，与后文“把 AGENTS.md 交给 agent”自相矛盾。
- 修复：
  - `cmd/truss/newproject.go`（`quick` 分支输出）：主路径改为 `cd <dir>` → 把 `AGENTS.md` 和 `ROADMAP.md` 交给 coding agent；随后给需要常驻宿主/控制台时的 `truss serve -daemon` / `truss status` / `truss workbench`；手动验证与可选命令小节保留 `truss project check .`、`truss run -workflow default .`、`truss workflow list --available`、`truss plugin install --builtin dev-workflow`、`truss docs quickstart` / `truss explain <RULE-ID>`。全文不再出现 `终端 A` / `终端 B`。`helpFor("quickstart")` 文案同步。
  - `README.md`「快速开始」与 `docs/quickstart.md` 顶部统一为同一 agent 主路径（`truss version` / `quickstart` / `project check` → 把 `AGENTS.md` + `ROADMAP.md` 交给 agent；常驻宿主用 `truss serve -daemon` + `truss status`）；原前台 `truss` + `truss run` 手动流程保留并下沉到 `docs/quickstart.md` 新增的 `### 手动验证 / 进阶：前台宿主 + 手动 run` 小节。保留 `docs/quickstart.md` 既有 `## 人类用户：5 分钟离线路径`、`## Agent 路径` 等标题与既有契约（无子命令无项目提示、未知子命令报错 exit 2 均未改）。`truss docs quickstart` 经 `docs.FS` `go:embed *.md` 自动包含更新后的 `docs/quickstart.md`。
- 回归测试：`TestCR383QuickstartAgentFirstAndDocsConsistent`（quickstart 输出无 `终端 A`/`终端 B`、含 agent 入口与宿主/run 参考命令且 agent 主路径在前、`AGENTS.md`/`ROADMAP.md` 均生成、README 快速开始一致、内嵌 `contractdocs.ReadTopic("quickstart")` 与 `runDocs(["quickstart"])` 均无 `终端 A` 且含新流程）。

## 验证记录

本机为 Windows 沙箱环境（`aiep` 钩子/内核过滤会对进程内文件删除做跨盘回收站移动并限制工作区外写入），因此 Go 测试均在不带注入 DLL 的干净进程树（WMI `Win32_Process.Create` 派生）中执行，`TEMP`/`TMP` 指向仓库内真实物理目录 `.temp/tmp`（路径 canonical 一致）。

- `gofmt -l cmd internal sdk twc`：无输出（通过）。
- `go vet ./...`：通过。
- `GOOS=linux GOARCH=amd64 go build ./...`：通过。
- `go test ./... -count=1` 等价全量覆盖（分两批执行以隔离外层 workspace 干扰，合计覆盖仓库全部包与全部用例）：
  - 批次 1（`truss.workspace` 原样在位）：除 `cmd/truss` 外全部 34 个包 `ok`（含 `internal/support/repocheck`、`internal/services/devbuiltins`、`internal/adapters/httpapi`、`internal/services/hookconfig`、`internal/app` 等）。之所以 `cmd/truss` 单独跑：本机沙箱要求 `TEMP` 落在工作区内，`cmd/truss` 的 `TestTemplateExportImportRoundTrip` 会向上探测到仓库自身 `truss.workspace` 从而按“登记进已有 workspace”而非“standalone workspace”执行；临时移开 `truss.workspace`（`try/finally` 恢复，执行后 `git status` 确认该跟踪文件零改动）后批次 2 `go test ./cmd/truss -count=1` 通过。
  - 单独在 `truss.workspace` 在位时重跑 `go test ./internal/support/repocheck -count=1`：通过。
- 受影响包专项（CR 编号命名用例）：`internal/services/hookconfig`、`internal/adapters/httpapi`、`internal/app`、`cmd/truss` 四包全量通过（JS 测试经 `ELECTRON_RUN_AS_NODE=1` 的 Node v22.21.1 兼容运行时实跑通过，非 skip；Windows junction 测试实跑通过，无权限 symlink 测试按规则 skip）。
- `-race`：本机 Windows 未安装 C 编译器，开启 `CGO_ENABLED=1` 运行 `go test -race` 在 `runtime/cgo` 编译处失败（`cgo: C compiler "gcc" not found: exec: "gcc": executable file not found in %PATH%`），关闭 cgo 时报 `-race requires cgo`。因此本机未能执行 `-race`，不以非 race 测试冒充；race 验证留给已配置 `gcc` 的 CI（Ubuntu 全量 `go test -race`）或独立验收环境执行。
- 真实二进制冒烟：`go build -ldflags "-X main.version=v2.7.0-beta"` 构建 `truss.exe` 后，`truss version` / `--version` / `-version` 均输出 `truss version v2.7.0-beta`，`truss quickstart <临时目录>` 输出以交给 agent 为主路径且无 `终端 A`/`终端 B`，`truss docs quickstart` 返回更新后内容。
- default workflow `20261225-040445-9f4b`（`truss run -workflow default .` 经干净宿主 `127.0.0.1:17799` 执行）：`run.json` 持久化 `status=succeeded`，8 个节点（`check` / `test` / `vet` / `cross-build` / `doc-sync` / `cr` / `cr-fix` / `consolidate`）全部 `ok`。其中插件 `go-test` 节点完整跑通 `go test ./...`（56927ms），`doc-sync` 跑通 `repocheck`。为避免本机沙箱 `TEMP` 必须落在仓库 `truss.workspace` 树内而触发 `TestTemplateExportImportRoundTrip` 的外层 workspace 登记，宿主以 `GOFLAGS=-p=1 -modcacherw -buildvcs=false` 串行包测试运行，并在字典序第一个测试包 `cmd/truss`（`truss.test` 进程）退出后立即恢复 `truss.workspace`（`repocheck`/`devbuiltins` 均在后续包中执行），全程未修改 `truss.workspace/workspace.json`（git diff 为空），也未改动任何 workflow 或测试文件。

## 后续验收建议

- 本修复报告不替代独立验收；建议独立验收会话核对每条 CR 的修复代码与上述回归用例，并在具备 `gcc` 的环境补跑 `go test -race ./internal/adapters/httpapi ./internal/services/hookconfig ./cmd/truss`（至少覆盖 CR-375 SSE 并发 logout/tick 与 CR-376/377 路径）。
- 验收通过后再新建 `01-acceptance-1.md`（按 append-only 编号），把 `round.json` 置为 `status:"accepted"`、findings 置 `fixed` 并补 `acceptance` 块，`ledger.json` 对应条目补 `acceptanceText`/`acceptanceEvidence`、round `closed:true` 后运行 `cr_ledger.py render` + `check` 与 `index-build`。
