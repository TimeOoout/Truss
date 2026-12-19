# 第九轮 CR RESULT（2026-12-19-02）

- 基线：云端审查结果 + 本地修复批次 `c65db46`
- 状态说明：`已修` / `部分` / `未修` / `接受`
- 未修项保留给后续修复轮，不宣称本轮 CR 通过。

## 已修

| ID | 说明 |
|---|---|
| CR-160 | token/ctl 改为 load 时一次生成，factory 只读；重开不再并发写已发布 map。 |
| CR-161 | Scheduler.Stop 持 openMu，与 Open/StartOne 串行。 |
| CR-162 | load 先原子替换 scheduler/host/tokens 指针，再停旧栈（消除窗口；全量重开仍保留为后续优化）。 |
| CR-168 | 空 `.lock` 内容视为残锁并清理；非空非法内容仍保守保留。 |
| CR-170 | capability HTTP 请求体上限 1MiB → 24MiB。 |
| CR-175 | normalizeAddr 拒绝 `@ / ? # \\` 等字符、端口 1–65535、用 net.JoinHostPort 重建。 |
| CR-176 | lazyPythonRuntime 改状态机 + 单飞 Start；prepare 可 cancel；Health/Call 不持锁；Stop 不等待 prepare。 |
| CR-177 | bus 投递 ctx 带深度上限 MaxPluginCallDepth=3；Python SDK publish 带 X-Truss-Call-Depth。 |
| CR-179 | build pluginMeta 加 Config，写入 Declared.Config。 |
| CR-180 | AST scan 补 Stat/List/Call/Publish/Subscribe；PluginRefs 仍待补（部分）。 |

## 已补小项

- 云审查原报告 A/B 已完整编号归档到 README；本轮同时修复 README 徽章版本到 `v2.3.0-beta.1`（CR-195 部分）。

## 未修 / 部分（下一批）

- **CR-163** TOCTOU（checkReal 与 WriteFile 无原子性）— 未修。
- **CR-164** /v1/check /v1/repair 未鉴权与预算 — 未修。
- **CR-165** app.go 注释 0600 ACL 声称 — 未修。
- **CR-166** app.go/localhost.go/router.go 过期注释 — 未修。
- **CR-167** 文件头三段式校验只查版本行 — 未修。
- **CR-169** 端口顺延 20 — 未修。
- **CR-171** repair 成对操作半应用 — 未修。
- **CR-172** 安装目录原子性 — 未修。
- **CR-173** stack.start 死代码、非常量时间比较 — 未修。
- **CR-174** CR 编号自指 — 接受（流程取舍）。
- **CR-178** python.dependencies 执行不可信安装代码 — 未修（需文档安全边界/白名单）。
- **CR-180** PluginRefs 未写入 — 部分。
- **CR-181** 安装 Hash 启动/打开未校验 — 未修。
- **CR-182** 只读 GET 免鉴权 — 未修。
- **CR-183** cr/cr-fix builtin 只是记录门禁 — 未修（语义收窄/文档）。
- **CR-184** twc apply junction 守卫未复用 hasReparsePoint — 未修。
- **CR-185** 工具链 Content-Length 限额 — 未修。
- **CR-186** workflow 节点默认超时 — 未修。
- **CR-187** exec 继承宿主环境变量 — 未修。
- **CR-188** round lease 固定 1h 无续租 — 未修。
- **CR-189..CR-197** P3 细节（令牌比较、错误码、depth header、空 ID、批量安装回滚、源码目录覆盖、文档卫生、CI 强化、mcp logs 整读）— 未修；CR-195 已部分处理 README badge。

## 验证

- `go test -count=1 ./...`（TRUSS_PYTHON 完整 Python）：376 pass（296 顶层 + 80 子测试，1 skip）
- `go vet ./...` 通过；`gofmt` clean；构建 `12,372,480 B`
- 修复批次 commit：`c65db46`（DCO 已签）

## 第二批（CR-184/185/186/192）
- CR-184：twc_apply 的 ensureNoSymlinkPath 补 capability.HasReparsePoint（Windows junction/重解析点）检查。
- CR-185：toolchain probe 校验 HTTP 200 + Content-Length 1..512MiB，防稀疏文件/海量 chunk goroutine DoS。
- CR-186：workflow 节点无 timeoutSeconds 时默认 10 分钟超时。
- CR-192：runProject 项目插件未安装/版本不匹配时立即返回明确错误，不再留下空 ID。


## 第三批（CR-165/166/189）
- CR-165：app.go 管理员 token 注释不再声称 0600=同用户 ACL 隔离。
- CR-166：app.go/localhost.go/router.go 过期注释修正（registry/bus 已实现；演示页不注入 token；只有最外层 withLogging recover）。
- CR-189：httpapi install 与 sdk serve 的令牌比较改 crypto/subtle.ConstantTimeCompare。


## 第四批（CR-164 鉴权部分）
- /v1/check 与 /v1/repair 改为 requireAdmin（Token/Insecure 校验）；测试 helper 显式 WithInsecureNoAuth；repair budget=0 的 CPU 工作量预算封顶仍未做。


## 第五批（CR-181）
- loadInstalled 读已安装产物并算 sha256，与 registry Record.Hash 比对；不匹配返回错误并拒绝加载（防装后被替换）。


## 第六批（CR-190/164 预算/173 死代码）
- CR-190：capability / plugin.call 不再把所有错误当 403；仅 capability.ErrDenied 403，其它 I/O/执行错误 502 并写 *.error 审计。
- CR-164：/v1/repair 的 budget=0 不再无限，封顶 2000（防 CPU 指数级修复）。
- CR-173：删除无调用方的 stack.start 死代码（常量时间比较已在 CR-189 修）。


## 第七批（CR-171/188/194）
- CR-171：repair 前瞻成对操作 applyOp 失败时直接返回错误并回滚，不再 break 留半套。
- CR-188：新增 round.Renew +  	russ twc round renew -round <id> -fencing <token>，lease 未过期时续租 1 小时。
- CR-194：/v1/build 粘贴源码目录改为 <data>/src/<publisher>/<name>/，避免不同 publisher 同名覆盖。


## 第八批（CR-169/183/187文档/195/196）
- CR-169：端口顺延从 20 个降为最多 2 个。
- CR-183：cr/cr-fix builtin 注释明确为记录门禁而非质量门禁（仍非语义审核）。
- CR-187：README 安全边界补 exec/Python 继承 env 与 pip 构建钩子风险提示（文档级，未缩窄继承）。
- CR-195：删除过期 docs/review-status.md 与 docs/release-notes-v1.0.9-rc.4.md；README badge 已在归档时更新。
- CR-196：CI Linux 核心包增加 go test -race（capability/bus/scheduler/app）。


## 第九批（CR-182/197）
- CR-182：GET /v1/* 统一 requireAdmin（插件列表/状态/清单、logs、runs）；测试 helper 显式 WithInsecureNoAuth。
- CR-197：mcp logs 只读 events.jsonl 尾部 256KiB（丢弃起始半行），不再 os.ReadFile 整文件；800 行扫描缓冲足够 lines<=500。


## 第十批（CR-172/193 部分）
- installOne 写入中途失败时 defer 清理半装 pluginDir；Install 循环/ saveLocked 失败 rollback 本批新增记录（删除目录、移出 records）。升级时旧版本目录已删除的完全事务回滚仍未做（保留标注）。


## 第十一批（CR-180 PluginRefs）
- 新增 ScanPluginRefs 扫描 sdk.Call 的静态字符串目标；build exec/wasm 路径调用 AssembleWithFilesRefs 写入 observed.pluginRefs。非字面量/动态目标仍无法静态提取（保留 unverified 边界）。

