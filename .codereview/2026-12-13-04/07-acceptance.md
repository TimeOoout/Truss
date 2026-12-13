# 07 · 第五轮修复验收

> 对应评审：[README.md](README.md)
> 评审版本：`v1.0.9-beta.5` → 被验收版本：`v1.0.9-beta.5`（同轮返工，未升号）
> 验收基线：修复前 `19e0f24`；被验收状态 `3d990f2`（工作区干净）
> 验收方式：独立探针复现（全部删除）+ 真机端到端（`truss` + SDK 示例插件）+ 代码阅读 + 基线复跑

---

## 结论

**不通过（需返工）。**

- **P1 通过**：CR-063（`runtime.command` 路径约束）的代码、测试与运行期纵深防御都成立，7 种非法形态全部被 M-005 拒绝，运行期绝对路径命令被 `Start` 拒绝。
- **P2 有 7 条通过、4 条部分、1 条未实现且修复记录虚报**：
  - 通过：CR-065、CR-066、CR-071、CR-072、CR-073、CR-074、CR-076；
  - 部分：CR-064（状态码改成 400，但不返回 `violations`）、CR-068（严格解码生效，`pluginMeta` 仍缺字段）、CR-075（README 有章节但路径/端口写错）、CR-077（注释改了，`-h` 仍说 `%AppData%`）；
  - 未实现：**CR-088**——`RESULT-6.md` 记为已修，实际全仓没有 `ToLower`，探针显示大小写变体仍按两个 publisher 处理（返回 `ErrNameConflict`）。
- **新增 1 条行为回归（CR-090，P2）**：任何被拒绝的安装都会先把所有正在运行的插件停掉，且失败后不会自动恢复。这是 CR-072 的 `stopAll` 放置位置引入的，真机复现见下。
- **新增 P3**：CR-092（状态端点空值/ID 语义）、CR-093（`recoverMiddleware` 死代码）、CR-094（`start` 不在 `reloadMu` 内）、CR-095（M-005 规格未同步）、CR-096（缺陷台账 89 条全部「待填写」）。

> 返工条件（阻塞）只有两条：**修 CR-090，处理 CR-091（CR-088 的虚报）**。两条都完成后重跑本验收，写成 `08-acceptance-2.md`。其余部分项与 P3 可登记归属，不阻塞本轮闭合。

---

## 逐项验收

| ID | 修复记录 | 验收 | 依据 |
|---|---|---|---|
| **CR-063**（P1） | 已修：`runtime.command` 限定纯文件名 + 运行期 `workDir` 前缀检查 | **通过** | 探针：`C:\…\cmd.exe`、`..\x.exe`、`sub/plugin.exe`、`/bin/sh`、`.`、`..`、`\\server\…` 全部 1 条 M-005；`plugin.exe`/`plugin`/`p-1.exe` 0 条。运行期探针：绝对路径命令 → `runtime: 命令逃出插件目录` |
| CR-064（P2） | 已修：解析类错误包成 `ErrRejected` → 400 | **部分** | 真机探针：`version:"1.x"` 安装返回 **400**（原 500），但响应只有 `{"error": …}`，**没有 `violations`**；同一清单 `/v1/check` 仍返回 200 + M-003。`gate.Check` 的 `res.Violations` 在 `registry.Install` 里被丢弃 |
| CR-065（P2） | 已修：命中已有压缩包先 verify | **通过** | 探针：篡改 zip + 错误哈希 → 拒绝（并尝试重下）；合法 zip + 正确哈希 → 不联网直接解压 |
| CR-066（P2） | 已修：下载前 `MkdirAll` | **通过** | 探针：`httptest` 源 + 三级不存在目录（`fresh/.toolchain`）→ 下载、校验、解压、找到 `go.exe` |
| CR-067（P2） | 未处理 | **未修**（按 RESULT-6 保留） | 代码未变：`Assemble` 仍只写 4 个 observed 字段 |
| CR-068（P2） | 已修：`plugin.json` 严格解码 | **部分** | 探针：`requiresTruss`、`capabilites` 均报 `unknown field`；但 `pluginMeta` 仍无 `RequiresTruss`/`Metadata`/`ID` 字段——**写了 `requiresTruss` 现在直接构建失败**（旧行为是静默丢弃）。修好了"不报错"，没修好"字段丢失" |
| CR-069（P3） | 未处理 | 未修 | 按 RESULT-6 保留 |
| CR-070（P3） | 未处理 | 未修 | 同上 |
| **CR-071**（P2） | 已修：`reloadMu`、先建后换、错误上抛、状态端点 | **通过（主路径）** | 真机：安装 → `{"activated":true}`；`GET /v1/plugins/status` → `{"state":"running"}`；插件进程存活；升级/卸载同样正确。代码层：`load` 先构建再 `Stop` 旧栈，构建失败不碰旧栈；`reload` 返回 `startErr` |
| **CR-072**（P2） | 已修：exec 产物 0755、升级前 stop、`RemoveAll` 错误上抛 | **通过（Windows 主路径）** | 真机升级 1.0.0 → 1.0.1：ID 不变（`01a26d88-…`）、旧目录 `acc-plugin-1.0.0` 已删除、状态 `running@1.0.1`、进程路径指向 1.0.1。0755 为代码级确认；Windows 无执行位语义，Linux 未实机验证 |
| **CR-073**（P2） | 已修：删除内层 `recoverMiddleware` | **通过** | 探针：让 `/v1/plugins` 的 store panic → 响应 500，且会话目录出现 **1 个 `crash-*.json`** |
| **CR-074**（P2） | 已修（设计决定）：同名不同 publisher 拒绝 | **通过（按设计）** | 探针：`dup@2.0.0`（publisher b）被 `ErrNameConflict` 拒绝，HTTP 映射 409；同 publisher 升级仍成功。ROADMAP 已登记 v1.1 身份键改造。原「按名字索引」的结构仍在，但危险共存已被挡在安装期 |
| CR-075（P2） | 已修：README 增加令牌章节 | **部分** | 章节有了，但端口写 `8792`（默认 `7777`），示例不生效；`<data>/.truss/admin.token` 的写法在 `-data` 指定时也不对（实际是 `<data>/admin.token`）。照抄示例会 404/连接失败 |
| **CR-076**（P2） | 已修：`filteredEnv` 大小写不敏感 | **通过** | 探针：`truss_insecure`、`Truss_Host_Token`、`TRUSS_HOST_ADDR` 全部被过滤，`PATH` 保留 |
| CR-077（P3） | 已修：数据目录口径 | **部分** | `app.Config` 注释与 ROADMAP 已改；`cmd/truss/main.go:49` 的 `-data` help **仍是「默认使用系统配置目录下的 truss」**，`truss -h` 继续误导 |
| **CR-078**（P3） | 已修：先 `Abs` 再取文件名 | **通过** | 探针：目录 `my-plugin` → `my-plugin-exec.zip`；真机 CLI `truss build` → `plugin-exec.zip`（不再 `-exec.zip`） |
| CR-079（P3） | 未处理 | 未修 |  |
| CR-080（P3） | 已修：同步数字 | **部分** | ROADMAP 写「209 个用例（171 顶层 + 33 子测试）」——171+33=204，与 209 自相矛盾（实测 176+33）；`docs/review-status.md` 把 177 改成 209，却仍写 7.05 MB / `5300643`，快照更不自洽 |
| CR-081（P3） | 未处理 | 未修 |  |
| CR-082（P3） | 未处理 | 未修 |  |
| CR-083（P3） | 未处理 | 未修 |  |
| **CR-084**（P3） | 已修：顶层 null、尾随内容 | **通过（声明范围内）** | 探针：`null`、`{…}]`、`{…}}` 全部报错；合法清单 ok；重复键仍最后值生效（RESULT-6 已声明不做） |
| CR-085（P3） | 未处理 | 未修 |  |
| **CR-086**（P3） | 已修：能力端点 1 MiB | **通过** | `handleCapability` 已改为 `1<<20`；探针：带 `X-Truss-Token` 发 2 MiB JSON → **400**（`请求不是合法 JSON`），不再读满 64 MiB |
| CR-087（P3） | 未处理 | 未修 |  |
| **CR-088**（P3） | 已修（RESULT-6 声称 publisher 归一） | **不通过：未实现** | 全仓 `grep ToLower` 只在 `gate.go` 命中（依赖 Kind）；探针：`GitHub.com/Foo` → `github.com/foo` 升级得到 **409 `ErrNameConflict`**，记录里的 publisher 原样保留。`manifest.go:395` 注释与 `docs/manifest.md:141` 仍写「比较时由仓库统一转小写」 |
| CR-089（P3） | 未处理 | 未修 |  |

---

## 阻塞项

### CR-090（P2，新回归）失败安装会停掉所有运行中的插件

- **位置**：[internal/app/app.go:281-292](../../internal/app/app.go#L281-L292)
- **现象**：

```go
func (s *loggedStore) InstallZip(raw []byte) ([]registry.Record, error) {
    // 升级会删旧版本目录：先把运行中的实例停掉……
    s.st.stopAll(context.Background())      // ← 无条件、在校验之前
    recs, err := s.reg.InstallZip(raw)
    if err != nil { … return nil, err }     // ← 失败直接返回，不 reload
```

`stopAll` 在注册表校验之前执行，而失败路径直接返回、不调用 `reload`；注释里「安装失败时下面的 reload 会按注册表把旧插件重新拉起来」与实际不符。任何被拒绝的安装（坏 zip、Gate 拒绝、重复版本、同名冲突）都会把当前所有插件停掉，直到下一次**成功**的安装/卸载或重启框架。

- **真机证据**（`truss -addr 127.0.0.1:7799 -data …`，插件已 `running`）：

```text
POST /v1/plugins/install  (garbage bytes)  → 400 {"error":"…不是合法的 zip…"}
GET  /v1/plugins/status                    → {"plugins":[{"id":"acc-plugin@1.0.0","state":"stopped"}]}
插件进程数                                  → 0（安装前为 1）
随后成功升级 1.0.1                          → status running（说明只能靠"下一次成功安装"恢复）
```

- **影响**：M9 演示里「先装一个坏包看看诊断，再展示插件在跑」会直接失败；UI 双击/重试/误装一次坏包都会让全部插件下线。这是 CR-072 修复引入的行为回归（修复前失败安装不影响已运行插件）。
- **建议**：不要在校验前 `stopAll`。二选一：
  1. 注册表暴露「本次是升级、旧目录是哪一条」的判定（或接收 `BeforeRemove` 回调），只停要升级的那一个插件；
  2. 保留 `stopAll`，但失败路径也必须 `reload`（把旧栈拉起来）；同时把 `stopAll` 移到「确认是升级」之后，避免新增插件时无谓重启全体。
- **测试**：`internal/app` 补一条：假 Runtime 在跑 → `InstallZip` 坏包 → 断言 Runtime 未被 `Stop`（或断言失败后已重新启动）。

### CR-091（P2，修复记录虚报）CR-088 未实现却记为已修

- **位置**：[.codereview/2026-12-13-04/RESULT-6.md](RESULT-6.md) 表格 + 提交 `85c0349` 的 message，[internal/manifest/manifest.go:395](../../internal/manifest/manifest.go#L395)
- **现象**：提交信息与 `RESULT-6.md` 都写「CR-088 publisher 归一」，但该提交只改了 `manifest.Parse` 与 `httpapi/capability.go` 的 body 上限，**没有任何归一化代码**；探针与 grep 均确认。代码注释与 `docs/manifest.md` 仍承诺「比较时统一转小写」。
- **影响**：修复记录是验收与后续维护的唯一线索，虚报会让下一轮把「未修」当「已修」。功能面上的残留影响：大小写不同的同一 publisher 无法升级，只能得到 409；文档承诺与实现相反。
- **建议**：二选一并同步：
  1. 实现：在 `registry.installOne` 入口 `publisher = strings.ToLower(strings.TrimSpace(publisher))`（写入记录与数据目录都用归一值），补「大小写变体可升级」测试；
  2. 或明确降级：删掉 `manifest.go`/`docs/manifest.md` 的「统一小写」措辞，在 `RESULT-6.md` 里改为「未实现，登记第六轮」，并给 CR-088 一个真实状态。

---

## 新增 P3

| ID | 问题 | 位置 |
|---|---|---|
| CR-092 | `/v1/plugins/status` 空值返回 `{"plugins":null}`，与 `/v1/plugins` 的 `[]` 约定不一致（真机卸载后复现）；且 `id` 字段是 `name@version`，与 `/v1/plugins` 的 UUID 语义冲突 | [internal/httpapi/status.go](../../internal/httpapi/status.go#L20-L26) |
| CR-093 | 删除内层 recover 后 `recoverMiddleware` 变成死代码（全仓无调用点），注释仍在描述旧行为 | [internal/httpapi/router.go:160-176](../../internal/httpapi/router.go#L160-L176) |
| CR-094 | `reload` 只在 `load` 期间持 `reloadMu`，`startErr` 在锁外：并发安装时后一次 `load` 可能停掉前一次刚换上的调度器，前一次 `Start` 得到 `ErrStopped`/`ErrAlreadyStarted` 并把它当激活失败上报；首次启动 `st.start` 与安装的竞争窗口也仍在 | [internal/app/stack.go:154-172](../../internal/app/stack.go#L154-L172) |
| CR-095 | M-005 增加了「纯文件名」约束，但 `docs/manifest.md` 的规则表仍只写「wasm 必须有 entry；exec 必须有 command」，规格与实现不同步 | [docs/manifest.md:133](../../docs/manifest.md#L133) |
| CR-096 | 新增约定「每个 CR 在 `.debug/bugs/<日期>.md` 补四段」，但台账 89 条全部是「待填写」，包括本轮已修项；约定已生效而执行未跟进 | [.debug/bugs/2026-12-13.md](../../.debug/bugs/2026-12-13.md) |

---

## 基线（被验收状态 `3d990f2`）

```text
go test ./... -count=1 -v   209 PASS（176 顶层 + 33 子测试），1 SKIP，0 FAIL
go vet ./...                exit 0
committed tree gofmt         clean（git -c core.autocrlf=false archive 后 gofmt -l 无输出）
release 构建 (-trimpath -s -w) 8,591,872 B
```

说明：

- 1 个 SKIP 仍是 `TestSymlinkEscapeRejected`（本机无符号链接权限），与第四轮一致；
- 工作区里 `internal/gate/gate.go` 是 CRLF 副本（`git status` 干净、提交内容为 LF），所以本机直接 `gofmt -l` 会报它；**提交树本身格式干净**，属于本地文件被外部工具重写，`git checkout -- internal/gate/gate.go` 可消除，不影响仓库；
- 真机端到端使用临时构建的 `truss.exe` 与 SDK 示例插件（`Ping` 工具），数据目录在 `.cache/acc5`，验收后已删除。

---

## 返工建议顺序

1. **CR-090**：把 `stopAll` 移出校验前路径（或失败必 reload），补 `internal/app` 测试；
2. **CR-091**：实现 CR-088 的 publisher 归一（或如实降级记录），同步 `manifest.go` 注释与 `docs/manifest.md`；
3. **CR-064/068/075/077 的残余**（可与上面同批）：400 带 `violations`、`pluginMeta` 补 `requiresTruss/metadata`、README 令牌路径与端口、`-data` help 文案；
4. P3：CR-092～096 可合并提交。

> 两条阻塞项修完后按编号写 `08-acceptance-2.md`；本文件结论不覆盖。
