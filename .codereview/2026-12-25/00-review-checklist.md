# Truss CR 清单（基线 `c9c1430` / `v2.7.0-beta`）

- 基线：`c9c1430`（`feat(workbench): complete 0101 controlled console slices 2-5`，`v2.7.0-beta`）
- 日期：2026-12-25
- 用途：转交本地修复使用；**未写入仓库 `.codereview/` 台账**。
- 编号：按现有台账（截至 CR-374）顺延为 **CR-375～CR-383**，共 9 条（P2 ×1、P3 ×8）。若本地台账编号已变化，应用前先核对最大编号。
- 已移除：原清单第 8 项（SSE 每 2 秒全量重建快照）经确认问题不大，不立项。

## 验证基线

- 清缓存：删除 Go 工具链缓存与构建缓存后重新下载 `go1.27.0`。
- 静态：`gofmt -l .` 无输出；`go vet ./...` 通过；`go test ./...` 全部包通过。
- 运行模拟（Linux amd64 / Go 1.27.0）：`quickstart` → `serve -daemon` → `project check` → `run -workflow default` 成功 → 工作台 ticket/cookie/CSRF/snapshot → Hooks global/project 保存与 CLI 渲染 → write/read round 并发与 workbench journal/finish → 内置插件 install/close/uninstall → goal start/check → 浏览器打开工作台/Hooks 页面无可见错误。
- 证据等级：
  - **运行复现**：本次模拟中实际触发并观测到结果。
  - **静态确认**：逐行核对代码确认存在性与触发路径，未做运行态复现。
  - **API/页面观察**：通过 HTTP 响应或浏览器页面加载确认相关表现。

## 总览

| 编号 | 级别 | 主题 | 位置 | 证据 |
|---|---|---|---|---|
| [ ] CR-375 | P2 | SSE 会话撤销/过期后不复查，继续推送快照 | `internal/adapters/httpapi/workbench.go` | 运行复现 + 静态确认 |
| [ ] CR-376 | P3 | `truss hook --event` 短横线事件 + `--host claude-code` 输出 `{}` | `cmd/truss/hook.go` | 运行复现 + 静态确认 |
| [ ] CR-377 | P3 | hook 模板 `{{host}}` 在自动识别/`--host` 时为空 | `cmd/truss/hook.go` | 运行复现 + 静态确认 |
| [ ] CR-378 | P3 | Hooks 编辑器预览不随未保存草稿更新 | `workbench.js` | 静态确认 |
| [ ] CR-379 | P3 | Global Hooks 混入项目 effective，且全局保存缺少影响确认 | `workbench.js` | 静态确认 + API 观察 |
| [ ] CR-380 | P3 | `hookconfig.parseScope` 接受尾随 JSON | `internal/services/hookconfig/hookconfig.go` | 静态确认 |
| [ ] CR-381 | P3 | `hookconfig.SaveFile/ResetFile` 未限制父路径 symlink/junction | `internal/services/hookconfig/hookconfig.go` | 静态确认 |
| [ ] CR-382 | P3 | 缺少 `truss version` / `--version` / `-version` | `cmd/truss/main.go`、`cmd/truss/help.go` | 运行复现 + 静态确认 |
| [ ] CR-383 | P3/UX | quickstart 输出、README、docs/quickstart 仍是旧多终端流程 | `cmd/truss/newproject.go`、`README.md`、`docs/quickstart.md` | 运行复现 + 文档检查 |

建议修复顺序：**CR-375**（唯一 P2）→ **CR-376/377**（hook 行为正确性）→ **CR-378/379**（Hooks UI）→ **CR-380/381**（配置严格性与路径安全）→ **CR-382/383**（版本与文档 UX）。

---

## CR-375 [P2] SSE 会话撤销/过期后不复查，继续推送工作台快照

- **位置**：`internal/adapters/httpapi/workbench.go:418-481`（`GET /v1/workbench/events`）、`:226-280`（`withAuth`）、`:186-204`（`lookupSession`）
- **证据等级**：运行复现 + 静态确认

**现象**

`withAuth` 只在 SSE 握手时执行一次校验；进入 `events` handler 后，`send()` 直接调用 `deps.workbench.Snapshot()`，ticker 每 2 秒循环一次，循环内没有再次检查 cookie 会话是否仍存在/未过期。

实测：用一次性 ticket 换取会话并建立 SSE 连接，随后调用 `POST /v1/workbench/logout`：

- `/v1/workbench/me` 立即返回 `401`；
- 已建立的 SSE 连接在 logout 后仍在 `+1.0s / +3.0s / +5.0s` 各收到一次 `event: snapshot`。

页面自身 logout 会经 `showSignIn` → `stopLive()` 关闭 EventSource（`internal/adapters/httpapi/workbench_assets/workbench.js:208-213,466-467`），所以正常页面操作不易察觉；但服务端没有主动终止流，其他客户端/脚本/异常标签页保留连接时会继续收到快照。idle/absolute 过期同理。

**影响**

已撤销或已过期的会话仍可在已打开的 SSE 流中持续读取项目列表、round、run、插件、日志等快照，违背 0099 工作台会话撤销与过期边界。

**修复建议**

- 在 SSE 循环每次发送前（或每次 tick 时）按 cookie 重新校验会话存在且未过期；失效立即返回并关闭流。
- 可给 `workbenchManager` 增加只读校验方法（或在 logout 时登记/取消该会话的连接），避免在 SSE 里重复走完整 `withAuth`。
- 如果希望 SSE 本身也滑动续期，明确复用 `withAuth` 的 touch + 节流落盘逻辑；纯 admin token 直连（无 cookie）不受 logout 影响，应保持可用。

**验收/测试**

- `httptest` 流式用例：登录 → 打开 `/v1/workbench/events` 收到首个 snapshot → logout → 断言后续 tick 不再发送 snapshot 且流关闭。
- 过期会话（可注入时钟/fake）同样在下一 tick 终止。
- 正常会话、并发 logout 与 tick、无 cookie 的 token 访问均不回归。

---

## CR-376 [P3] `truss hook --event` 短横线事件 + `--host claude-code` 输出 `{}`

- **位置**：`cmd/truss/hook.go:638-682`（`hookOutput`）、`cmd/truss/hook.go:374-528`（`hookDecision`）
- **证据等级**：运行复现 + 静态确认

**现象**

`hookDecision` 的事件分支同时接受短横线写法（`session-start`、`pre-tool`、`post-tool` 等）和无横线/CamelCase 写法；但 `hookOutput` 只匹配 `sessionstart`、`pretooluse`、`posttooluse`、`userpromptsubmit`，且 `user-prompt-submit` 虽在 `switch` 里映射了 `hookName`，后续输出条件仍漏掉它。

实测：

- `truss hook --event session-start --dir <project> --host claude-code` → `{}`（同参数不带 `--host` 的 generic 输出完整 `context`）；
- stdin 传 `{"hook_event_name":"PreToolUse",...}` 的已安装 hook 路径正常返回 `permissionDecision=deny`。

按代码路径，`--event pre-tool --host claude-code` 触发 block 时也会因为条件不匹配落到末尾 `return "{}"`，`--event post-tool --host claude-code` 会丢失 `additionalContext`。

**影响**

按 `truss hook` 帮助中的 `--event` 用法做手动验证、脚本调用或外部宿主集成时，Claude Code 适配输出静默变为空对象；已安装 hook 走 stdin `hook_event_name`，不受影响，但契约不一致且容易误判。

**修复建议**

抽一个统一的事件规范化函数（如 `normalizeHookEvent`），把 `session-start/SessionStart/sessionstart` 等统一成规范值，`hookDecision` 与 `hookOutput` 共用；或让 `hookOutput` 的条件覆盖 `hookDecision` 接受的所有拼写。

**验收/测试**

- 表驱动测试覆盖：
  - `--event session-start --host claude-code` 输出 `hookSpecificOutput.additionalContext`；
  - `--event pre-tool --host claude-code` 在无 write round 时输出 `permissionDecision=deny`；
  - `--event post-tool --host claude-code` 在受保护工具后输出 `additionalContext`；
  - `user-prompt-submit`、`SubagentStop` 等映射正确。
- 现有 stdin CamelCase 与 generic 测试不回退。

---

## CR-377 [P3] hook 模板参数 `{{host}}` 在自动识别/`--host` 时为空

- **位置**：`cmd/truss/hook.go:609-615`（`selectedHost` 计算）、`:357-362`（`params["host"] = event.Host`）
- **证据等级**：运行复现 + 静态确认

**现象**

`runHook` 计算了 `selectedHost`（`--host` 优先，其次 stdin `host`，再次由 `hook_event_name` 推断 `claude-code`），但该值只传给 `hookOutput(selectedHost, res)`，没有写回 `ev.Host`；`hookDecision` 填充模板参数时读取的是 `event.Host`。

实测：项目级模板设为 `host={{host}}`，通过 stdin 传 `PreToolUse` 自动识别 claude-code 时，deny 消息为 `... host=`；显式 `--host claude-code` 同样为空（只有在 stdin JSON 里显式带 `"host"` 才有值）。

**影响**

自定义 hook 模板中的 `{{host}}` 无法反映实际宿主；默认模板未使用 `{{host}}`，因此默认使用不受影响。

**修复建议**

调用 `hookDecision` 前将 `selectedHost` 回填到 `ev.Host`；对 generic/未指定宿主定义明确值（保持空或统一为 `generic`，并写入 `truss docs agent-hooks` 的参数说明）。

**验收/测试**

- 自定义模板 `host={{host}}`：
  - `--host claude-code` → `host=claude-code`；
  - stdin 仅含 `hook_event_name=PreToolUse` → `host=claude-code`；
  - generic 默认行为符合文档约定。

---

## CR-378 [P3] Hooks 编辑器预览不随未保存草稿更新

- **位置**：`internal/adapters/httpapi/workbench_assets/workbench.js:373-376`（`hookPreviewText`）、`:377-408`（`renderHooks`，预览区在 `:407`）、`:443-452`（textarea/checkbox draft 更新）、`:533-542`（`insertHookParam`）
- **证据等级**：静态确认（浏览器仅验证了页面加载与展示，未做交互编辑）

**现象**

`hookPreviewText(h)` 固定读取服务端 `h.effective` 与固定示例参数生成预览；textarea 的 `oninput`、覆盖勾选、点击参数按钮只更新 `state.hookDraft` 或 textarea 内容，没有触发预览重算，且 `state.hookDirty` 时 snapshot 刷新被跳过。用户在保存前看到的是上一次服务端 effective，而不是当前草稿的渲染结果。

**影响**

编辑模板、插入 `{{param}}` 时无法即时看到真实效果，容易保存错误模板；“预览”实际上只是 effective 只读展示。

**修复建议**

- 预览按当前 scope 的继承值 + 草稿覆盖计算（与 CR-379 的 scope 继承规则一致）：草稿中 checked 的 key 用草稿文本，未覆盖的用继承值。
- 在 `oninput`、checkbox 变更、`insertHookParam` 后只更新预览节点文本，避免整页 `render()` 导致 textarea 失焦；或 render 后恢复焦点/选区。
- 固定参数示例保持明确标注。

**验收/测试**

- 在任意模板 textarea 输入字符，预览立即更新且光标不丢。
- 点击参数按钮插入 `{{tool}}` 后，预览显示示例值。
- 勾选/取消覆盖、加载项目/切换 scope、保存/重置后，预览均与当前可见编辑内容一致。

---

## CR-379 [P3] Global Hooks 混入项目 effective，且全局保存缺少影响确认

- **位置**：`workbench.js:384-395`（scope/raw/effective 回退与 source badge）、`:407`（预览）、`:508-523`（`saveHooks`）、`:524-532`（`resetHooks`）
- **证据等级**：静态确认 + API 观察

**现象**

- Global 作用域下 `raw = h.global.prompts`；未覆盖的 key 回退显示 `effective[key]`，而 `effective` 是 `default < global < project` 的合并结果，包含当前选中项目的覆盖。勾选“覆盖”时会用 textarea 中这个项目值创建草稿，保存即把项目专属模板写入 global。
- 同时 badge 显示 `sources[key]`，Global 页面可能显示 `project`，进一步混淆来源。
- `saveHooks` 对 global 写入没有确认/影响提示；`resetHooks` 已有通用 confirm（`:526`），但保存没有对应保护。Global 改动会影响所有项目（含未来项目）。
- API 观察：`GET /v1/workbench/hooks?project=<id>` 的 `effective` 含项目覆盖、`sources` 标 `project` 属预期；问题在 UI 把该 `effective` 当作 Global 的继承值/草稿来源。

**影响**

用户在 Global 页面编辑时可能把某个项目的专属模板误存为全局默认，污染其他项目；也很难从 UI 判断当前值来自默认、全局还是项目。

**修复建议**

- 继承值按 scope 计算：
  - Global：未覆盖时继承 `defaults`；
  - Project：未覆盖时继承 `global.prompts[key] ?? defaults[key]`。
- badge 只显示当前 scope 是否覆盖（覆盖/继承即可）；如需展示最终 effective，可单独放“最终生效预览”并标明明细。
- Global 保存前增加确认或变更影响提示（说明影响所有项目）；payload 只提交当前 scope 的显式覆盖。

**验收/测试**

- 给项目设置 override 后切到 Global：未覆盖项显示 default 而非项目值，badge 不显示 `project`。
- 在 Global 勾选覆盖并保存，得到 default/空而不是项目模板；其他项目不被项目模板污染。
- Project scope 继续正确继承 global；Global 保存有确认/影响提示。

---

## CR-380 [P3] `hookconfig.parseScope` 接受尾随 JSON

- **位置**：`internal/services/hookconfig/hookconfig.go:162-185`（`parseScope` 只调用一次 `dec.Decode(&f)`）
- **证据等级**：静态确认

**现象**

`json.Decoder.Decode` 只读取第一个 JSON 值，之后不检查输入是否到达 EOF。配置文件在合法对象后追加第二个 JSON 对象/数组/字符串甚至非 JSON 垃圾时，仍会被解析成功并作为有效覆盖层加载；`DisallowUnknownFields` 只作用于第一个对象内部。`Load` 不会产生 warning。

**影响**

手工编辑、工具拼接或损坏的 `hooks/config.json` / `truss.project/hooks.json` 可能带尾随内容但被静默接受，与严格配置契约不一致；同类问题在台账 CR-084（manifest 尾随内容）已被认定为缺陷并修复。

**修复建议**

`Decode` 后追加一次 `dec.Decode(&struct{}{})`，仅当返回 `io.EOF` 时通过；任何尾随 token 均拒绝（保留尾随空白合法）。同步补测试。

**验收/测试**

- 合法单对象 + 尾随空白/换行：通过。
- 合法对象后追加 `{}`、`[]`、`"x"`、数字、非 JSON 垃圾：均被拒绝，`readScope` 记录 error 并进入 warnings。
- 现有 hooks 配置测试不回退。

---

## CR-381 [P3] `hookconfig.SaveFile/ResetFile` 未限制父路径 symlink/junction

- **位置**：`internal/services/hookconfig/hookconfig.go:290-329`（`SaveFile` 的 `MkdirAll`/`CreateTemp`/`Rename` 与 `ResetFile` 的 `os.Remove`）；调用方 `internal/app/workbench_hooks.go:64-111`
- **证据等级**：静态确认

**现象**

`SaveFile` 直接对 `GlobalPath(dataDir)` / `ProjectPath(root)` 执行创建目录、临时文件写入和 rename；`ResetFile` 直接 `os.Remove(path)`，都没有检查 `hooks/`、`truss.project/`、目标文件是否是 symlink/junction。

- 若 `<dataDir>/hooks` 或 `<projectRoot>/truss.project` 是指向项目外的链接，保存会把文件写到外部目录；
- 目标文件本身是 symlink 时，POSIX rename 通常会替换链接本身，但父目录为链接时仍会越界；`ResetFile` 会沿父目录链接删除外部文件。

**影响**

普通仓库携带目录链接/Windows junction、工作区误配置或跨平台迁移时，工作台保存/重置 Hooks 可能越界写/删项目外文件。恶意同用户进程虽不在威胁模型内，但这是普通路径安全缺口，和既有台账 CR-140（`twc_apply` 跟随 symlink/junction）、CR-184/CR-242 同类。

**修复建议**

以允许根目录（`dataDir` 或 canonical `projectRoot`）为边界进行受限路径操作：使用 `os.OpenRoot`（Go 1.24+）或逐段 `Lstat` 拒绝父目录 symlink/junction 后再写入/删除；出错 fail-closed，返回可读错误。保持现有原子写（临时文件 + rename）语义。

**验收/测试**

- 构造父目录为 symlink/junction 的 global 与 project 场景，`SaveFile` / `ResetFile` 均拒绝且外部文件不被创建/修改/删除。
- 正常 global/project 保存与重置、0101 现有测试不回归；平台相关测试按运行平台 skip 或提供等价保护。

---

## CR-382 [P3] 缺少 `truss version` / `--version` / `-version`

- **位置**：`cmd/truss/main.go:31`（`var version = "dev"`）、`:33-155`（子命令分发与宿主 flag 解析）、`cmd/truss/help.go`（命令目录/帮助）
- **证据等级**：运行复现 + 静态确认

**现象**

实测：

- `truss version` → `truss: 未知命令 "version"`，exit 2；
- `truss --version` / `truss -version` → 进入宿主 flag 解析，报 `flag provided but not defined: -version`，exit 2；
- 版本目前只能通过 `truss status` 的 `host: ok version: ...` 或工作台快照看到。

说明：`version` 由构建时 `-ldflags "-X main.version=..."` 注入；本地普通 `go build` 默认为 `dev`（源码构建说明见 `README.md:66-80`）。

**影响**

发布包、故障排查、脚本/CI 校验无法用标准命令读取版本；用户第一反应命令失败，影响单 exe 分发体验。

**修复建议**

在子命令分发最前处理 `version`、`--version`、`-version`：打印版本并 exit 0，不启动宿主、不初始化 dataDir/不读项目；把 `version` 加入 `truss help` 命令列表；保留 `status` 的版本字段。是否支持 `-v` 需明确（避免与未来 verbose 冲突）。

**验收/测试**

- 三种写法均输出注入的版本（构建时 `-X main.version=v2.7.0-beta` 生效），exit 0，不监听端口/不创建数据目录。
- `truss help` 与 `truss help version` 有说明。
- 现有 `--help`、无参数宿主启动、未知命令行为不变。

---

## CR-383 [P3/UX] quickstart 输出、README、docs/quickstart 仍是旧多终端流程

- **位置**：`cmd/truss/newproject.go:633-639`（quickstart 下一步输出）、`README.md:43-56`（快速开始）、`docs/quickstart.md:9-16`（开头流程）、对照 `docs/quickstart.md:98-102`（已写“把 AGENTS.md 交给 agent”）
- **证据等级**：运行复现 + 文档检查

**现象**

实测 `truss quickstart` 成功后的输出仍是：

```text
truss                 # 终端 A：启动宿主
truss run -workflow default .   # 终端 B
```

README 快速开始和 `docs/quickstart.md` 顶部同样要求手动启动宿主、再开第二个终端运行 `truss run`；但同一份 `docs/quickstart.md` 后文已经描述 `quickstart → 把 AGENTS.md/ROADMAP.md 交给 agent` 的流程，前后不一致。`docs/quickstart.md` 还会嵌入为 `truss docs quickstart`（`internal/support/contractdocs/contractdocs.go:29`），文档漂移会同时影响 CLI 内嵌文档。

**影响**

新手第一屏被多终端步骤拦住，弱化“quickstart 后交给 coding agent”的主要易用性卖点；文档与当前定位不一致，且会被后续文档同步检查反复暴露。

**修复建议**

- 统一主路径为：`truss quickstart my-app` → `cd my-app` → 把 `AGENTS.md` + `ROADMAP.md` 交给 agent（需要时用 `truss serve -daemon` 常驻宿主 / `truss status` 检查）。
- 把 `truss` 前台 + `truss run` 的手动流程下沉到“手动验证/进阶”小节，不作为快速开始的主体。
- 同步修改 `newproject.go` 输出、`README.md` 快速开始、`docs/quickstart.md` 顶部；修改文档后按仓库流程运行文档同步/检查。
- 保留首次启动无项目提示、未知子命令报错、宿主/run 参考命令等既有契约，避免误删功能说明。

**验收/测试**

- `truss quickstart <新目录>` 输出以“交给 agent”为主路径，且不再出现 `终端 A` / `终端 B` 文案。
- README 快速开始与 `docs/quickstart.md` 顶部一致；`truss docs quickstart` 返回更新后的内容。
- 文档相关检查/工作流通过。

---

## 与既有台账的关系

- CR-380 与已修 **CR-084**（manifest 尾随内容）属于同一类严格解析问题，应用时注意引用先例、避免重复计数。
- CR-381 与 **CR-140**（`twc_apply` 跟随 symlink/junction，deferred）、**CR-184/CR-242**（路径守卫/junction 修复）同类但位置不同，可共用路径安全测试方法。
- CR-383 与 **CR-195**（文档/仓库卫生，partial）相邻；本项聚焦“quickstart 定位变更后的首屏流程漂移”。
- 其余条目在 `.codereview/ledger.json`（截至 CR-374）与 `.codereview/BACKLOG.md` 中未检索到重复项。

## 建议回归命令

```bash
gofmt -l .
go vet ./...
go test ./...
go test ./cmd/truss ./internal/services/hookconfig ./internal/adapters/httpapi ./internal/app
```

涉及 SSE/session 与 hook 输出修改时，建议额外运行对应包的 `-race` 测试；CR-383 修改后跑文档同步/检查相关 workflow。
