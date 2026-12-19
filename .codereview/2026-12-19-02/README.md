# Truss Code Review · 2026-12-19-02（第九轮 CR，本地归档云端审查结果）

- **日期**：2026-12-19（Asia/Shanghai）
- **评审版本**：`v2.3.0-alpha` → `v2.3.0-beta.1`（本地归档并进入 CR）
- **基线**：`c65db46` 之前/之后：云端审查针对 `09733e7` + 后续本地修复批次 `c65db46`
- **来源**：用户在另一会话/云端执行的两份审查结果（源码通读 + 克隆实测），本目录将其编号归档并记录修复状态
- **说明**：原报告的 `P-01..P-15`（仅编号）与另一份 `P1/P2/P3`（数字编号）合并为连续 `CR-160..CR-197`。`P-01` 等原编号只作定位用。

## 结论摘要

- 高严重度：令牌表并发写、Open/Stop 竞争、normalizeAddr 回环绕过、lazyPythonRuntime 长锁、bus 递归无上限、Python embedding 依赖执行不可信代码。
- 中严重度：TOCTOU、未鉴权 check/repair、reload 窗口、build 缺 config、AST 扫描不完整、安装哈希未校验、只读 GET 免鉴权、若干文档/规范漂移等。
- 本批已修：`CR-160/161/162(部分)/168/170/175/176/177/179/180(部分)`，见 [RESULT.md](RESULT.md)。
- 本目录只归档结果；不覆盖之前 `.codereview/2026-12-19-01` 的验收记录。

## 原报告 A（编号 P-01..P-15）

| ID | 原编号 | 级别 | 主题 |
|---|---|---|---|
| CR-160 | P-01 | 高 | token/ctl map 被 factory 在 Open 重建时无锁写（并发读写） |
| CR-161 | P-02 | 高 | Scheduler Open 与 Stop 不互斥 |
| CR-162 | P-03 | 中高 | reload 先停旧栈再换指针 |
| CR-163 | P-04 | 中高 | capability checkReal→WriteFile TOCTOU |
| CR-164 | P-05 | 中 | /v1/check /v1/repair 无鉴权、无工作量预算 |
| CR-165 | P-06 | 中 | app.go 注释声称 0600=同用户 ACL |
| CR-166 | P-07 | 中 | app.go/localhost.go/router.go 过期注释 |
| CR-167 | P-08 | 中 | 三段式文件头只校验了版本行 |
| CR-168 | P-09 | 中低 | 空 .lock 永不清锁 |
| CR-169 | P-10 | 中低 | 端口顺延 20 个可能让客户端误连 |
| CR-170 | P-11 | 中低 | capability HTTP 1MiB 与内部 16MiB 上限矛盾 |
| CR-171 | P-12 | 低 | repair 成对操作只应用一半 |
| CR-172 | P-13 | 低 | 安装目录逐文件写非原子 |
| CR-173 | P-14 | 低 | stack.start 死代码、令牌非常量时间比较 |
| CR-174 | P-15 | 低 | CR 编号自指/引用密集（流程取舍） |

## 原报告 B（编号 1..23）

| ID | 原编号 | 级别 | 主题 |
|---|---|---|---|
| CR-175 | 1 | P1 | normalizeAddr @ 绕过回环检查把 /call 与令牌发往外部主机 |
| CR-176 | 2 | P1 | lazyPythonRuntime Start/Call 长期持锁，Stop 无法取消 |
| CR-177 | 3 | P1 | bus.publish 无递归/环路防护 |
| CR-178 | 4 | P1 | python.dependencies pip 安装执行不可信 setup.py/VCS 代码 |
| CR-179 | 5 | P2 | build plugin.json 缺 config 字段（M23） |
| CR-180 | 6 | P2 | AST 能力扫描只覆盖 fs.read/write；PluginRefs 未写 |
| CR-181 | 7 | P2 | 安装记录 Hash 不在启动/打开时校验 |
| CR-182 | 8 | P2 | 只读 GET 端点全部免鉴权 |
| CR-183 | 9 | P2 | cr/cr-fix builtin 只检查非空文件，是空壳门禁 |
| CR-184 | 10 | P2 | twc apply symlink 守卫不覆盖 Windows junction |
| CR-185 | 11 | P2 | 工具链下载信任 HEAD Content-Length（DoS） |
| CR-186 | 12 | P2 | workflow 节点无默认超时 |
| CR-187 | 13 | P2 | exec 插件继承宿主全部环境变量 |
| CR-188 | 14 | P2 | round lease 固定 1h 无续租 |
| CR-189 | 15 | P3 | 令牌比较非常量时间 |
| CR-190 | 16 | P3 | capability/plugin_call 所有错误都映射 403 |
| CR-191 | 17 | P3 | plugin.call 深度依赖客户端 header |
| CR-192 | 18 | P3 | runProject 插件未安装时留空 ID、报错不明确 |
| CR-193 | 19 | P3 | registry 批量安装 I/O 失败不回收 |
| CR-194 | 20 | P3 | handleBuild 粘贴源码只用插件名，不同 publisher 同名覆盖 |
| CR-195 | 21 | P3 | 文档/仓库卫生（README 徽章旧版本、过期 review-status/release-notes 等） |
| CR-196 | 22 | P3 | CI 缺 -race/staticcheck/gosec/覆盖率门槛 |
| CR-197 | 23 | P3 | mcp logs 工具一次性读完整 events.jsonl |

## 相关

- 修复状态与逐条说明：[RESULT.md](RESULT.md)
- 之前轮次：[../2026-12-19-01/README.md](../2026-12-19-01/README.md)
