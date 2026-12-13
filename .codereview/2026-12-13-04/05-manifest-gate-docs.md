# 05 · 清单、Gate 与文档一致性

> 对应评审：[README.md](README.md) · 版本 `v1.0.9-beta.5` · 基线 `19e0f24`

---

## CR-077

**默认数据目录三处口径不一致（`%AppData%\truss` vs `./.truss`）**

- **严重度**：P3（第二轮 CR-037 存量）
- **位置**：[internal/app/app.go:50-52](../../internal/app/app.go#L50-L52)、[internal/app/app.go:71-78](../../internal/app/app.go#L71-L78)、[cmd/truss/main.go:46-49](../../cmd/truss/main.go#L46-L49)、[ROADMAP.md:126](../../ROADMAP.md#L126)

### 现象

| 位置 | 说法 |
|---|---|
| `app.Config.DataDir` 注释 | 「为空时用系统配置目录下的 truss（Linux: `~/.config/truss`，Windows: `%AppData%\truss`）」 |
| `app.Run` 实现 | `dataDir = filepath.Join(".", ".truss")`，再 `Abs` |
| `truss -data` help | 「数据目录（默认使用系统配置目录下的 truss）」 |
| ROADMAP §1.1 M4 行 | 「默认 `%AppData%\truss`；冒烟测试验证目录自动创建」 |

实现里另有一条注释（`app.go:71`）解释了为什么选 `./.truss`：「可见、可整体删除、不依赖 AppData 权限」。也就是说**实现是有意为之，三处文档没跟上**。

### 影响

- 用户按 `-h` 或 ROADMAP 去 `%AppData%\truss` 找 `admin.token`、日志、插件，什么也没有。
- M9 演示脚本若照文档写路径会直接失败；`docs/positioning.md` 的 `.truss/.data` 又暗示 CWD。
- `-h` 的输出与实际行为不符，属于「帮助文档撒谎」。

### 建议

三选一，写进 `.devnote` 并同步所有位置：

1. 保留 `./.truss`（实现不动），改注释、help、ROADMAP；
2. 改成平台默认目录（`os.UserConfigDir`），`-data` 显式覆盖；
3. 默认 `./.truss`，但 help 写清楚「默认当前目录下的 `.truss`」。

推荐 3：改动最小、与现有演示脚本/`.gitignore` 一致；同时把选择理由从代码注释提升为 `.devnote` 的一条决策。

---

## CR-080

**文档里的数字过期：release 体积与 `review-status.md` 的基线**

- **严重度**：P3
- **位置**：[ROADMAP.md:10](../../ROADMAP.md#L10)、[docs/review-status.md:1-6](../../docs/review-status.md#L1-L6)、[docs/review-status.md:37-43](../../docs/review-status.md#L37-L43)

### 现象

1. ROADMAP 顶部验收基线写「release 构建 8.12 MB」；本轮实测 `go build -trimpath -ldflags "-s -w"` 为 **8,568,832 B**（8.17 MiB / 8.57 MB 十进制）。第四轮证据自己记录的也是 8,554,496 / 8,568,832 B，8.12 从来对不上。
2. `docs/review-status.md` 头部写「对应版本：v1.0.9-beta.4（最后核对 2026-12-13）」，正文却是 2026-12-11 的快照：基线 `5300643`、177 用例、7.05 MB、未完成 6 条。文件正文明确说「这是一份带日期的快照」，但头部的「最后核对 2026-12-13」会让读者以为它是当前状态。
3. ROADMAP §3 的文档同步清单要求 M4「`docs/review-status.md`（新增快照）」，第四轮之后没有新增快照。

### 建议

- ROADMAP 基线改成实测值（建议写「约 8.17 MiB」或直接写字节数，避免 MB/MiB 歧义）。
- `review-status.md` 头部改成「快照基线：5300643（2026-12-11）」，并加一行「此后状态见 ROADMAP；第五轮另见 `.codereview/2026-12-13-04/`」。
- 若继续保留快照，按 ROADMAP §3 在 M9 前补一份新快照（含本轮 CR 编号状态）。

---

## CR-081

**`docs/manifest.md`/`repair-eval.md` 的语义漂移（8 处）**

- **严重度**：P3
- **位置**：[docs/manifest.md:113](../../docs/manifest.md#L113)、[docs/manifest.md:202](../../docs/manifest.md#L202)、[docs/manifest.md:215-223](../../docs/manifest.md#L215-L223)、[docs/manifest.md:225-236](../../docs/manifest.md#L225-L236)、[docs/manifest.md:147](../../docs/manifest.md#L147)、[docs/manifest.md:314-339](../../docs/manifest.md#L314-L339)、[docs/repair-eval.md:76](../../docs/repair-eval.md#L76)、[internal/httpapi/repair.go:31-33](../../internal/httpapi/repair.go#L31-L33)

### 现象

| # | 文档 | 实际 |
|---|---|---|
| 1 | §3「同一个插件名可能装了多个版本，依赖解析时挑选满足范围的最高版本」 | 图层支持多版本；但注册表对「同 publisher + name」的不同版本做**升级替换**，不会共存。只有不同 publisher 的同名记录能共存（而那正是 [CR-074](04-identity-auth-observability.md#cr-074) 的问题） |
| 2 | §5「触发点只有一个——**Bus 每次跨边界调用**」 | v1 没有 Bus；强制点在 `/v1/capability` 的 fs 四种能力（`capability.Host`），网络/跨插件调用尚未实现 |
| 3 | §6 代价模型只有「删硬边 > 删软边 > 改版本 > 加边 > 加能力」 | 实现另有 **stage penalty**：`Stage.Penalty()` 给删边加 1/2/3（beta/rc/release），`repair.go:154,235,270,297`、`search.go:106` 都在用。文档没有这一项，`docs/repair-eval.md:76` 还写「代价表固定 5/3/2/1/1」 |
| 4 | §7.6 手工构造示例写 `"source": "build"` | 同一节末尾又写「手工构造请写 `self-reported`，不要写 `build`」；示例自相矛盾 |
| 5 | §4.3 C-002/C-003「超出：收紧到 24h / 8 MiB」 | `DefaultCacheTTL`/`MaxCacheEntryBytes` 只在 `manifest` 包内有引用，没有任何缓存消费者；v1 没有缓存，值原样保存，不会收紧 |
| 6 | §4.1 M-021「codename ≤ 32 字符」 | 实现是 `len(d.Codename) > 32` 按**字节**；16 个汉字（48 字节）被拒 |
| 7 | `README.md:35`「24 条结构与缓存规则（`M-*` / `C-*`）」 | 按前缀数是 25（M-001~M-022 是 22 条，含批次 M-016）；正确的分解是 21 结构 + 3 缓存 + 1 批次 + 6 图 |
| 8 | `internal/httpapi/repair.go:31-33`「超预算时 Unresolved 为空但 Feasible 为 false」 | 不可达：每次操作前查预算，`Total ≤ Budget` 恒成立，预算失败必然留下未解决违规 |

另外 `internal/manifest/manifest.go:13` 的文件头写「实现 M-001~M-022 结构规则」，但 M-016 在 `internal/gate`（`gate.go:51`），应写「M-001~M-022（M-016 由 gate 实现）」。

### 建议

按上表逐条改文档/注释；第 6 条建议改代码（`utf8.RuneCountInString`），因为「32 字符」是更自然的规格；第 3 条需要在 §6 增加一行「stage penalty：删边 +0/1/2/3」，并同步 `repair-eval.md` 的实验设置，说明随机样本不设 stage 所以数字不变。

---

## CR-084

**`manifest.Parse` 的严格解析没做到：尾随垃圾、根 `null`、重复键**

- **严重度**：P3
- **位置**：[internal/manifest/manifest.go:340-361](../../internal/manifest/manifest.go#L340-L361)、[internal/httpapi/check.go:68-73](../../internal/httpapi/check.go#L68-L73)、[internal/httpapi/repair.go:59-61](../../internal/httpapi/repair.go#L59-L61)

### 现象

- `dec.More()` 只在「当前数组/对象还有下一个元素」时返回 true。`{...}]`、`{...}}` 这类尾随垃圾在探针里都能通过（`More()` 返回 false）。
- 根值 `null` 解码进 `Manifest` 结构体不报错，得到全零清单，随后 `Validate` 报 4 条违规；`Parse` 返回的 `m` 非 nil，调用方容易误用。
- 重复 JSON 键 last-wins（`{"name":"a","name":"b"}` → `b`），`encoding/json` 不提供检测。
- HTTP 的 `/v1/check`、`/v1/repair` 各自 `json.NewDecoder` + `DisallowUnknownFields`，**没有**尾随检查；`manifest.Parse` 的守卫在 HTTP 入口不存在。

### 影响

- 与 `manifest.go:342` 注释「宁可在这里直接拒绝」不符；对 LLM 生成的清单，「JSON 之后还有数据」是真实存在的失败模式。
- 重复键在「先声明后覆盖」的构造里可能让读者看到 A、程序执行 B（虽然安装时会重新序列化成结构体，但 check/repair 的输入仍是原始字节）。

### 建议

- `Parse`：`Decode` 后再 `dec.Token()` 直到 `io.EOF`（或用 `dec.Decode(&json.RawMessage{})` 期待 `io.EOF`）；显式拒绝 `null`（`bytes.Equal(trimmed, []byte("null"))`）。
- HTTP 两个端点复用 `manifest.Parse`（它们本来就要 `[]*Manifest`，可以解析成 `json.RawMessage` 数组再逐个 Parse），或至少补 EOF 检查。
- 重复键：若要检测，`json.Decoder` 不够，需要按 token 流手写；v1 可以只在文档里声明「重复键按最后一个生效」，但不要宣称「严格」。

---

## CR-085

**诊断的重复与缺失：重复清单的副本不再校验、重复边产生两条相同违规**

- **严重度**：P3
- **位置**：[internal/gate/gate.go:105-132](../../internal/gate/gate.go#L105-L132)、[internal/gate/gate.go:168-189](../../internal/gate/gate.go#L168-L189)、[internal/gate/gate.go:299-321](../../internal/gate/gate.go#L299-L321)

### 现象

1. 批次循环里，重复 `name@version` 命中 M-016 后 `continue`，副本**不再进入 `valid`**，也就不会跑 `Validate`。探针输入两份清单（第二份另有 M-003/M-004 错误）→ 输出 `M-003:1 M-004:1 M-016:1`，第二份的规则错误被吞。
2. 同一依赖在 `hard` 里重复声明两次：`graph.Build` 的边表按 from→to 去重，但 `Phantoms()` 逐条产出 → 两条完全相同的 G-002。
3. `observed.capabilitiesUsed` 里重复的能力名 → 两条相同的 G-006。

### 影响

- LLM 按诊断自修时，第 1 条会让它以为第二份清单「只剩重复问题」，修完重复仍在；
- 两条相同 G-002 会被修复循环计成两条违规（`beforeCount` 与实际不同），可能让「收益」算错，也让 API 响应显得比实际更糟。

### 建议

- 重复副本仍跑 `Validate`（`valid` 不收、但 `res.Violations` 追加），或者在文档里明确「只校验第一份」。
- 返回前按 `(RuleID, Path, Message)` 去重；`graph.Phantoms()` 本身就按 `(From, Name, Kind)` 去重。
- 补测试：重复清单 + 副本结构错误；同一幻影依赖声明两次。
