# 01 · M30 round 协议

本文件覆盖 M30 的核心状态机、CLI/MCP 入口与 context pack。所有临时探针均已在评审后删除。

---

<a id="cr-147"></a>
## CR-147（P0）`Finish` 的 fencing / round id 校验可被 0 与空串绕过

- **位置**：[twc/round/round.go:226-257](../../twc/round/round.go#L226-L257)、[cmd/truss/twc_round.go:57-69](../../cmd/truss/twc_round.go#L57-L69)、[internal/mcp/tools.go:299-316](../../internal/mcp/tools.go#L299-L316)
- **现象**：
  - `FinishWithHandoff` 的 round id 检查是 `if strings.TrimSpace(roundID) != "" && ...`，空 round id 直接跳过；
  - fencing 检查是 `if fencing != 0 && ...`，`0` 直接跳过；
  - `Finish` 这个导出 API 自己调用 `FinishFenced(..., 0)`，注释还写着“等价 fencing=0 不校验 token”；CLI 的 `-fencing` 默认也是 `0`。
- **证据**：
  - 临时 Go 测试（`twc/round`，已删除）：
    ```go
    _, err := FinishWithHandoff(root, "", "ok", "", 0, Handoff{})
    ```
    返回 `err == nil`，并输出：
    ```text
    空 roundID + fencing=0 竟然结束了 active round 20261219T075950-2c0b7764（绕过 roundID/fencing）
    ```
  - 既有测试 `TestRoundStartFinish` 本身使用 `Finish(root, start.Round.ID, ...)`（即无 fencing），说明当前测试口径也接受“不传 token”。
  - 空 round id + fencing 0 的组合可以结束**任意**当前 active round；知道节点名但不拥有该 round 的会话也能提交 finish 并把 stateVersion+1。
- **触发机制**：`twc/round` 把 fencing 当作可选参数而不是协议不变量；CLI/MCP 的默认值又把可选字段放大成默认路径。
- **建议**：
  - `FinishWithHandoff` 无条件要求非空 `roundID` 精确匹配、`fencing > 0` 且等于当前 `FencingToken`；
  - 删除或收紧 `Finish`（至少改签名要求 fencing；旧 API 不应再能以 0 结束）；
  - CLI `-round` / `-fencing` 标成必填（或从 start 输出强制捕获）；MCP schema 一并补字段（见 CR-151）；
  - 加回归：空/错 round id、0/错 fencing、旧 session token、过期 lease 全部拒绝。

---

<a id="cr-148"></a>
## CR-148（P0）round state 无进程间锁或 CAS，并发 Start 都成功

- **位置**：[twc/round/round.go:74-116](../../twc/round/round.go#L74-L116)（load/save）、[194-223](../../twc/round/round.go#L194-L223)（Start 状态读改写）、[242-290](../../twc/round/round.go#L242-L290)（Finish 状态读改写）
- **现象**：`load` 读 `rounds.json`，`Start`/`Finish` 在内存中修改，再用 `CreateTemp + Rename` 整体替换。`Rename` 只保证文件不是半写，**不保证两个并发 load→save 的读改写串行**：
  - 两个 `Start` 同时读到“无 active round”，都生成不同 round ID、都 `save` 成功；最后写入者覆盖另一个；两个调用的返回值都是成功；
  - 两个 `Finish` 也可能都读到同一个 `BaseVersion`，都递增到同一个 `stateVersion` 并保存，后者覆盖前者；
  - 代码没有 `flock`、`LockFileEx`、`O_EXCL` 锁，也没有比较文件版本并重试的 CAS。
- **证据**：
  - 临时测试 `twc/round/zz_review_test.go`（已删除）并发启动两个 goroutine，`go test -count=10 -run TestReviewConcurrentStarts -v ./twc/round` 10/10 次都输出：
    ```text
    两个并发 Start 都成功（succ=2）；active round 唯一性被破坏: [<nil> <nil>]
    ```
  - 代码搜索全部仓库没有 round state 的锁文件/文件锁（`rounds.json` 只在 `round.go`、MCP test、selfcheck 出现）。
- **触发机制**：把“原子文件替换”误当成“原子读改写”；`stateVersion` 的乐观检查只在加载后的内存里比较，不是文件级 CAS。多会话同时调用 CLI 或 MCP 时正是目标场景。
- **建议**：
  - 在项目 `.truss/rounds.lock` 上取得跨进程互斥（Windows 用 `LockFileEx`，Unix 用 `flock`/独立锁文件；或 `O_CREATE|O_EXCL` + 过期清理），锁内完成 load→validate→save；
  - 或者实现真正的 CAS 循环：读取时记录文件版本/内容，save 时先写临时文件再原子替换前验证版本，冲突则重试/返回可识别的 conflict；
  - `Start`/`Finish` 都要覆盖；lock 不能只包 `save`；
  - 测试要包含并发 Start/Start、Start/Finish、Finish/Finish，并断言仅一个成功、stateVersion 单调。

---

<a id="cr-150"></a>
## CR-150（P1）文档承诺的 `truss twc context` 没有 dispatch

- **位置**：[cmd/truss/twc.go:24-30](../../cmd/truss/twc.go#L24-L30)、[cmd/truss/twc_round.go:21-36](../../cmd/truss/twc_round.go#L21-L36)
- **现象**：`runTWC` 只处理 `args[0] == "round"` 与 `args[0] == "plan"`；`runTWCRound` 内部虽有 `case "context"`，但必须从 `truss twc round context` 进入。`truss twc context -node ...` 落入 usage 分支并返回 2。
- **证据**（当前 release 二进制）：
  ```text
  truss.exe twc context -node check
  → 用法: truss twc plan ...
  exit=2
  truss.exe twc round context -node check
  → 输出 JSON context（roundId=""、runDir=""）
  ```
  ROADMAP 的 M30 记录和 `.devnote/0071` 都写的是 `truss twc context`，且用户本轮范围也明确要求该命令。
- **建议**：在 `runTWC` 增加 `context` 分发（直接调用 `runTWCRound(append([]string{"context"}, args[1:]...))`），或把 context 做成独立函数并统一 help；补 `cmd/truss` 路由测试，避免只测 `round` 分支。
- **备注**：`truss twc round context` 的 `runDir` 为空是只读 ContextPack 的现有语义（见 CR-152 的说明）；如果产品要求 context 返回 active round 的 runDir，需另行设计。

---

<a id="cr-151"></a>
## CR-151（P2）MCP `round_finish` schema 未声明 fencing 与 handoff 字段

- **位置**：[internal/mcp/tools.go:61](../../internal/mcp/tools.go#L61)（tools/list schema）、[299-316](../../internal/mcp/tools.go#L299-L316)（实际 decode 结构）
- **现象**：`roundFinishTool` 的 Go 参数结构支持 `fencing`、`artifacts`、`next`、`openQuestions`，`decodeStrict` 也接受它们；但 `toolDefinitions()` 给 MCP 客户端的 `inputSchema.properties` 只有 `round`、`outcome`、`summary`、`dir`。
  - 按 MCP schema 生成的客户端不会发送 fencing/handoff；
  - 没有 `required` 列表；`round` 与 `fencing` 都可省略（与 CR-147 叠加，直接走 0 校验）；
  - `.devnote/0071` 明确写“MCP round_finish 支持同名字段”，`round_finish` 描述说“校验 round id/stateVersion、写 handoff 摘要”，但 schema 没有暴露 handoff；
  - 该 schema 也不可能发现 `fencing` 被默认 0 的问题。
- **建议**：在 `toolDefinition` 的 `properties` 补 `fencing`（integer、>=1）、`artifacts`（array string）、`next`（string）、`openQuestions`（array string），并把 `round`/`fencing` 加入 required；增加一个 `tools/list` schema 断言测试和一个 MCP 端到端 round_finish（带 token/拒绝 0）测试。
- **Related**：`internal/mcp/tools.go:1` 仍把整个 MCP 工具面称“只读治理工具”，但 round_start/finish 会写 `.truss/rounds.json`（CR-155）。

---

<a id="cr-152"></a>
## CR-152（P2）`ContextPack` 静默吞掉损坏的 round state

- **位置**：[twc/round/round.go:293-356](../../twc/round/round.go#L293-L356)，错误点在第 355 行：`st, _ := load(root)`
- **现象**：`.truss/rounds.json` 被截断/不是合法 JSON 时，`load` 返回错误，但 `ContextPack` 丢弃错误，返回 `stateVersion: 0` 和完整 node context；调用方/agent 无法知道当前状态损坏。
- **证据**（临时测试，已删除）：将 `.truss/rounds.json` 写为 `{broken` 后调用 `ContextPack(root,"build")`：
  ```text
  损坏 rounds.json 时 ContextPack 静默返回 stateVersion=0，err=nil
  ```
- **触发机制**：读路径为了只读容错把 error 用了 `_` 忽略；而 `Start`/`Finish` 会正确拒绝损坏状态，造成 read（给 agent 的版本号）与 write 路径不一致。
- **建议**：`st, err := load(root); if err != nil { return Context{}, fmt.Errorf("读取 round 状态失败: %w", err) }`；补损坏状态测试。若确实希望无状态时返回 0，也要区分 `os.IsNotExist` 与解析错误（当前 `load` 已区分，保留即可）。
- **补充**：只读 `ContextPack` 不创建 round/runDir，因此 `roundId`/`runDir` 为空是当前设计的自然结果；问题只在**损坏状态被当作合法 0 版本**。

---

<a id="cr-156"></a>
## CR-156（P3）`newID` 忽略 `crypto/rand.Read` 错误

- **位置**：[twc/round/round.go:126-130](../../twc/round/round.go#L126-L130)
- **现象**：
  ```go
  b := make([]byte, 4)
  _, _ = rand.Read(b)
  return time.Now().UTC().Format("20060102T150405") + "-" + hex.EncodeToString(b)
  ```
  `rand.Read` 的错误被丢弃；失败时 `b` 全 0，同一秒内的 round ID 碰撞，且熵从 32 bit 降到时间戳可预测值。
- **触发机制**：把安全随机源当作“永远成功”；该 ID 同时用于 `runs/<round-id>` 与 round id 语义。
- **建议**：让 `newID` 返回 `(string,error)` 并在 `Start` 传播错误（或失败时用 `crypto/rand` 再试/拒绝），别用退化的时间戳；加注入随机源失败的测试。
- **备注**：4 字节随机本身碰撞概率低，此条为低风险卫生项，不阻塞验收。
