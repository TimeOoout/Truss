# 08 · 第五轮修复验收（第二次）

> 对应：[07-acceptance.md](07-acceptance.md)（第一次验收：不通过）
> 被验收状态：`c0a6a2c`（工作区干净；含 `RESULT.md`～`RESULT-10.md`）
> 验收方式：独立探针复现（全部删除）+ 代码阅读 + 基线复跑；未做新的真机端到端（第一次验收已覆盖主链路）

---

## 结论

**通过（有条件）。**

- 第一次验收的两条阻塞项**都已修复并独立复现**：
  - **CR-090**：被拒绝的安装不再停掉运行中的插件（探针：坏包被拒后 `stops=0`；升级时才 `stops=1`，新实例正常启动）；
  - **CR-091/CR-088**：publisher 真正归一（探针：`"  GitHub.com/Foo  "` → `github.com/foo`，大小写变体升级成功、不再 409）。
- 上一轮部分/未修项中，**15 条已修并验证**；全部 P1/P2 主路径闭合，**没有发现新回归**。
- 剩余 4 条**收尾条件**（都小，见文末）：CR-064 的 gate 校验错误仍丢 `violations`、CR-077 的 ROADMAP 行、CR-080 的数字、CR-093 的残留注释。
- 另：`.codereview/bugs` 台账有 **27 行状态错标 / 2 行等级错标 / 23 行描述损坏**，未完成项的 RESULT 标注有 6 处缺口，详见 [09-ledger-audit.md](09-ledger-audit.md)。台账修正列为本次验收的文档条件。

> 版本仍为 `v1.0.9-beta.5`；按 ROADMAP §0.2，「一轮 CR 结束 + 验收通过」后可落 `v1.0.9-beta`，由项目负责人执行。本轮收尾条件完成后即可落版。

---

## 上一轮阻塞项复核

| ID | 上一轮结论 | 本次验收 |
|---|---|---|
| **CR-090**（P2 回归） | 失败安装停掉全部插件 | **通过**。`stopAll` 从安装入口移到 `installOne` 的「删除旧版本目录之前」（`Registry.SetBeforeRemove`）。探针：先让一个实例 `running`，再装坏包 → `stops=0`、实例仍在跑；同一 publisher 升级 → `stops=1`、新实例启动。首次安装不触发 |
| **CR-091**（P2 记录虚报） | CR-088 记已修但无代码 | **通过**。`Install` 在进 Gate 前 `ToLower(TrimSpace(publisher))`，`installOne` 再归一一次；`RESULT-7` 已如实说明原因（改的是副本）。探针：归一后的记录为 `github.com/foo`，大小写变体升级成功 |

---

## 本轮修复项逐条

| ID | 记录 | 验收 | 依据（探针/代码） |
|---|---|---|---|
| CR-064（P2） | 已修（RESULT-9 列已修） | **部分** | 坏 JSON → 400 + `violations:[M-000]`（新）；**版本号/版本范围非法仍只返回 400 文本**：`gate.Check` 的建图错误路径仍是 `fmt.Errorf("%w: %v", ErrRejected, err)`，`res.Violations` 被丢弃。探针两条都复现 |
| CR-067（P2） | 已修（RESULT-8） | **通过（范围）** | `ScanCapabilities` 独立探针：别名导入 `sdk.ReadFile/WriteFile` → `[fs.read fs.write]`；`AssembleWith` 写入 `capabilitiesUsed`。`pluginRefs` 仍 nil 是 v1 SDK 无跨插件调用所致的既有限制，RESULT-8 与文档均已说明 |
| CR-068（P2） | 已修（RESULT-10） | **通过** | 探针：`plugin.json` 的 `requiresTruss`/`metadata.sdkVersion` 进入产出的 `declared`；未知键仍报错 |
| CR-075（P2） | 已修 | **通过** | README 令牌章节：`<data>/admin.token`（默认 `./.truss/admin.token`）、端口 `7777`，与实现一致 |
| CR-077（P3） | 已修 | **部分** | `-h` 文案与 `app.Config` 注释已改；**ROADMAP §1.1 M4 表第 128 行仍写「默认 `%AppData%\truss`」** |
| CR-080（P3） | 已修 | **部分** | ROADMAP 用例数改为 220（拆分数已去掉）；但 release 体积仍写 8,568,832 B（本次实测 **8,939,008 B**）；`docs/review-status.md` 仍写 209 用例 / 7.05 MB / `5300643` |
| CR-081（P3） | 已修（RESULT-9） | **通过** | 文档里的 `Bus`/`truss.FS` 已改成 `/v1/capability` 与 `sdk.ReadFile`；`codename` 改为按字符（`utf8.RuneCountInString`） |
| CR-083（P3） | 已修（RESULT-8） | **通过** | 探针：zip 条目 `manifest.json` 0644、`plugin.exe` 0755；`SOURCE_DATE_EPOCH` 固定后两次构建字节完全相同 |
| CR-084（P3） | 已修 | **通过（声明范围）** | `null`、尾随 `]`/`}` 均报错；重复键仍最后值生效（RESULT-6 已声明不做） |
| CR-086（P3） | 已修 | **通过** | 能力端点 1 MiB；2 MiB 请求（带令牌）→ 400 |
| CR-087（P3） | 已修 | **通过** | 探针：3 次 `Crash` → 3 个 `crash-*.json`；轮转失败置 nil 后下一条重试 |
| CR-088（P3） | 已修（返工） | **通过** | 见上（CR-091 同一条） |
| CR-089（P3） | 已修 | **通过** | CLI 用 `signal.NotifyContext`；`-buildvcs=false`；wasm 死分支删除；错误前缀去重 |
| CR-092（P3） | 已修 | **通过** | 探针：空状态 → `{"plugins":[]}` |
| CR-093（P3） | 已修 | **部分** | `recoverMiddleware` 函数已删；但 `router.go:160-163` 的注释残留，并与 `writeJSON` 的文档注释连在一起，读起来像是 `writeJSON` 的说明 |
| CR-095（P3） | 已修 | **通过** | `docs/manifest.md` M-005 已补「纯文件名」约束；与代码一致 |
| CR-096（P3） | 已修 | **部分** | 台账「状态口径」已加；但台账本身仍有 27 行状态错标（见 09），口径未被执行 |

---

## 未修 / 押后（与记录一致性）

| 项 | 状态 | 标注情况 |
|---|---|---|
| CR-069/070/079/082（repair 口径） | 押后 v2 | RESULT-8/9 与 ROADMAP §4 均已登记，标注一致 |
| CR-085（重复诊断） | 不做（v2） | RESULT-9 给出理由（`.devnote/0014` 的可达性论证） |
| CR-094（`start` 不在 `reloadMu` 内） | 未修（低风险） | RESULT-9 已登记；代码确认仍未改动 |
| CR-064 残余（gate 校验错误不带 violations） | 部分 | **记录未体现**：RESULT-9 把它列进「已修」，与实际不符 |
| CR-077/080 残余 | 部分 | 无 RESULT 说明；台账也未标 |
| CR-093 残余注释 | 部分 | RESULT-9 记为已修，未提残留 |

---

## 基线（`c0a6a2c`）

```text
go test ./... -count=1 -v     220 PASS（187 顶层 + 33 子测试），1 SKIP，0 FAIL
go vet ./...                  exit 0
committed tree gofmt           clean（git -c core.autocrlf=false archive 后 gofmt -l 无输出）
release 构建 (-trimpath -s -w) 8,939,008 B
覆盖率                        app 32.8%、build 48.7%、registry 70.7%、manifest 65.3%、logging 71.8%、httpapi 76.0%
```

- SKIP 仍是 `TestSymlinkEscapeRejected`（无符号链接权限）；
- 工作区里 `internal/gate/gate.go` 依旧是 CRLF 本地副本（提交内容 LF、goformat 干净），不影响仓库。

---

## 收尾条件（建议同批完成）

1. **CR-064 残余**：`gate.Check` 的 `res.Violations` 附进 `RejectedError`（或 `ErrRejected` 包装里带上），使 `version:"1.x"` / `versionRange:"^1.0.0"` 的 400 响应与坏 JSON 一样带 `violations`；补一条 HTTP 用例。
2. **CR-077**：ROADMAP §1.1 M4 行改为 `./.truss`（或与文档统一）。
3. **CR-080**：ROADMAP 体积改成 8,939,008 B；`docs/review-status.md` 要么更新为当前快照，要么在头部标明「历史快照（5300643 / 7.05 MB）」。
4. **CR-093**：删掉 `router.go:160-163` 的残留注释。
5. **台账**：按 [09-ledger-audit.md](09-ledger-audit.md) 修正 27 行状态、2 行等级、23 行描述。

> 完成后可落版本 `v1.0.9-beta` 并进入 M9；本验收不覆盖收尾条件本身，落版前建议留一份 `10-acceptance-3.md` 做最终确认。
