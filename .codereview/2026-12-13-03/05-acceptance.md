# 05 · 第四轮修复验收

> 对应评审：[2026-12-13-03/README.md](README.md)
> 评审版本 `v1.0.9-beta.4` → 验收版本 `v1.0.9-beta.4`（同轮返工，未升号）
> 验收基线：`cc7dc43`，工作区干净

## 结论

**通过（有条件）。**

- **P1 通过**：CR-051 的主路径已端到端验证——安装后插件进程启动，卸载后进程归零，list 同步。
- **P2/P3 不阻塞本轮**：CR-052/053 的修复只完成主要部分，CR-057/058/059/060/062 未处理；全部登记给第五轮，不推翻本轮 P1 结论。
- **没有发现会推翻 P1 主路径的 P0/P1 回归**；`go vet` / `gofmt` / `go test ./...` 全绿，204 个 pass 事件（171 顶层），release 8,568,832 B。

> 注意：CR-051 的“安装成功”仍不等于“插件一定健康”；失败路径和并发重建的语义见下方“新发现/残留”。

---

## 逐项验收

| ID | RESULT 声明 | 验收 | 证据/说明 |
|---|---|---|---|
| CR-051 | 安装/卸载后重建运行时栈 | **通过（主路径）** | 真机安装 `hello-tools` 后进程数 1；卸载后 0；`/v1/plugins` 同步。见下节 |
| CR-052 | admin token 写后 chmod 0600 | **部分** | `os.Chmod` 已在；README/docs 仍没有“如何取得 admin token”的说明（CR-052 的可发现性部分未完成） |
| CR-053 | 过滤敏感环境变量 | **部分** | 大写 `TRUSS_INSECURE` 已过滤；Windows 下小写 `truss_insecure` 仍被继承并可能被 SDK 读取（见探针） |
| CR-054 | 版本/规则数/定位页同步 | **通过** | 代码 32 个头 beta.4、4 份 docs beta.4；README 24+1 规则；positioning 204 用例 |
| CR-055 | `..` 前缀/叶节点检查 | **通过** | `..hidden.txt` 探针通过；Write 对目标 `checkReal` 已加 |
| CR-056 | Stop 后不再启动后续层 | **通过** | 临时测试：阻塞第 0 层后 Stop，后续层未 `start` |
| CR-061 | SDK server 补超时 | **通过** | `ReadTimeout`/`WriteTimeout`/`IdleTimeout` 已加 |

## CR-051 端到端证据

用当前 release 二进制、临时数据目录和当前 schema 的 `hello-tools` 插件包：

```text
POST /v1/plugins/install   (带 admin.token)
→ 200 {"installed":[{"name":"hello-tools","version":"1.0.0",...}]}

GET /v1/plugins
→ 200 {"plugins":[{hello-tools 1.0.0 ...}]}

进程检查（路径在 .cache/accept4/data2/.plugin/hello-tools-1.0.0/plugin.exe）
→ countAfterInstall=1

DELETE /v1/plugins/<id>   (带 admin.token)
→ 200 {"removed":"..."}

→ countAfterUninstall=0
GET /v1/plugins → 200 {"plugins":[]}
```

说明：重建策略确实是“停旧调度器 → 重新加载 → 启动新栈”，主路径符合 CR-051 的修复目标。

## 新发现/残留（归第五轮）

### R1. CR-051 的失败路径与并发重建（P2）

- `loggedStore.InstallZip` / `Uninstall` 调用 `st.reload` 后**只记录 reload 错误，不改变 HTTP 结果**；reload 失败时仍返回 200。
- `stack.load` 先 `old.Stop`，再读 registry/建新 scheduler；若 `loadInstalled`/`scheduler.New` 失败，旧栈已经停了，没有回滚。
- `stack.load` 没有 reload 互斥：两个并发 install/uninstall 可以交错地 stop/assign/start，可能留下孤儿 scheduler/进程。
- `stack.start` 吞掉 `sched.Start` 错误；新插件健康检查失败时，安装仍返回成功，调用方看不到“已安装但未运行”。

这些不推翻 CR-051 的主路径通过，但第五轮应补：
  - `reload` 错误向上返回（至少 `activationError` 字段/状态码）；
  - reload 串行化（`reloadMu`）；
  - 失败回滚旧栈，或明确“安装已写入、激活失败”；
  - 返回 `running`/`failed` 状态。

### R2. CR-052 的可发现性（P2）

`admin.token` 路径仍只出现在日志里，README/docs 没有说明。用户/演示脚本需要知道：

```text
<dataDir>/admin.token
X-Truss-Token: <内容>
```

建议在 README 增加“本地管理员令牌”一节，或提供 `truss token` 子命令（只本地输出，不写日志）。

### R3. CR-053 的大小写遗漏（P2）

临时测试 `TestReviewFilteredEnvCase`（已删除）在 Windows 上：

```text
os.Setenv("truss_insecure", "1")
os.Getenv("TRUSS_INSECURE") == "1"   // Windows 环境变量大小写不敏感
filteredEnv 未过滤小写键，输出 ["truss_insecure=1"]
```

`filteredEnv` 用精确键名匹配；Windows 下应改为 `strings.EqualFold`（至少对 `TRUSS_INSECURE` / `TRUSS_HOST_TOKEN` / `TRUSS_HOST_ADDR`）。当前宿主环境若带小写变量，SDK 仍可能关闭 `/call` 鉴权。

### R4. 未处理的评审项

| ID | 状态 | 说明 |
|---|---|---|
| CR-057 | 未处理 | 内层 recover 先吃掉 panic，`crash-*.json` 仍不会写 |
| CR-058 | 未处理 | registry 批量原子性/升级停旧/exec 0644/entryPath |
| CR-059 | 未处理 | 同名不同 publisher 的 name 键覆盖 |
| CR-060 | 未处理 | build 没有 observed 扫描器，文档仍写成已实现 |
| CR-062 | 未处理 | `NewPlan` stage penalty、lookahead forbidden |

---

## 验收基线

```text
commit              cc7dc43
go vet ./...        通过
gofmt -l cmd internal sdk   无输出
go test ./...       204 个 pass 事件（171 顶层），全绿
release 构建        8,568,832 B（约 8.17 MiB）
```

## 验收后动作

- 第四轮 CR 关闭；第五轮建议只处理 R1–R4（CR-057/058/059/060/062 + CR-051/052/053 残留）。
- 按 ROADMAP §0.2，验收通过后可由项目负责人把版本落到 `v1.0.9-beta`（去掉 `.N`）；本轮验收不自动改版本，避免与第五轮改动混在一起。
- 第五轮开始前，建议先把 `admin.token` 使用方式写进 README，否则 M9 演示脚本仍要“去数据目录找文件”。
