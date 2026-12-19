# 第九轮 CR RESULT（2026-12-19-02，最终汇总）

基线：云端审查结果（原报告 A P-01..P-15 → CR-160..174；原报告 B 1..23 → CR-175..197）
修复 commits：`c65db46` → `542b313`（逐批记录见下方批次；每批均跑 go test / go vet，最终构建通过）

## 状态总表

| ID | 状态 | 说明 |
|---|---|---|
| CR-160 | 已修 | token/ctl map 在 load 时一次生成，factory 只读，重开不并发写 |
| CR-161 | 已修 | Scheduler.Stop 持 openMu，与 Open 串行 |
| CR-162 | 部分 | load 先原子换 scheduler/host/tokens 再停旧栈；一次安装仍全机重开（设计尾项） |
| CR-163 | 接受边界 | capability checkReal 与 WriteFile 非内核级原子（TOCTOU）；文档保留限制 |
| CR-164 | 已修 | /v1/check /v1/repair requireAdmin；repair budget=0 封顶 2000 |
| CR-165 | 已修 | app.go 不再声称 0600=用户 ACL 隔离 |
| CR-166 | 已修 | app.go/localhost.go/router.go 过期注释清理 |
| CR-167 | 接受边界 | 三段式文件头门禁仍只强制版本行；旧文件大量缺技术路线段，未批量补 |
| CR-168 | 已修 | 空 .lock 清理 |
| CR-169 | 已修 | 端口顺延最多 2 个（原 20） |
| CR-170 | 已修 | capability HTTP 请求体 1MiB→24MiB |
| CR-171 | 已修 | repair 前瞻 pair applyOp 失败返回错误，不留半套 ops |
| CR-172 | 部分 | installOne 失败清理半装目录；升级旧目录完全回滚未做 |
| CR-173 | 已修 | 删除 stack.start 死代码；令牌常量时间比较已在 CR-189 |
| CR-174 | 接受 | CR 编号自指/引用密集（流程取舍） |
| CR-175 | 已修 | normalizeAddr 拒绝 @/?/#/反斜杠，端口 1..65535，net.JoinHostPort |
| CR-176 | 已修 | lazyPythonRuntime 状态机/单飞/可取消/不持锁 I/O |
| CR-177 | 已修 | bus 投递深度上限 MaxPluginCallDepth=3，Python publish 带 depth header |
| CR-178 | 接受边界（文档） | pip 构建钩子/不可信依赖源风险写入 docs/sdk-capabilities.md；仍未做依赖白名单 |
| CR-179 | 已修 | build pluginMeta Config 写入 Declared.Config |
| CR-180 | 部分 | AST scan 补 5 个能力；新增 sdk.Call 静态字面量 ScanPluginRefs→observed.pluginRefs；动态目标无法静态提取 |
| CR-181 | 已修 | loadInstalled 重算产物 SHA256 对比 Record.Hash，不匹配拒绝加载 |
| CR-182 | 已修 | GET /v1/* 只读接口 requireAdmin；healthz/demo 公开 |
| CR-183 | 接受边界（文档） | cr/cr-fix builtin 明确是记录门禁，不是 LLM 质量审核 |
| CR-184 | 已修 | twc_apply 复用 capability.HasReparsePoint 拒绝 junction/重解析点 |
| CR-185 | 已修 | 工具链 probe 校验 HTTP 200 + Content-Length 1..512MiB |
| CR-186 | 已修 | workflow 节点无 timeoutSeconds 默认 10 分钟 |
| CR-187 | 接受边界（文档） | README 安全模型注明 exec/Python 继承环境变量与 pip 构建钩子风险；未缩窄继承 |
| CR-188 | 已修 | round.Renew + `truss twc round renew` 续租 1 小时 |
| CR-189 | 已修 | httpapi authorized / sdk serve 令牌比较 ConstantTimeCompare |
| CR-190 | 已修 | capability/plugin.call 仅 ErrDenied→403，其余→502+*.error |
| CR-191 | 接受边界 | plugin.call 深度仍采信客户端 header（依赖图无环兜底）；服务端 call-stack 尚未做 |
| CR-192 | 已修 | runProject 项目插件未安装/版本不匹配立即明确报错 |
| CR-193 | 部分 | Install 新增记录/目录失败回滚；升级旧目录删除后无法恢复 |
| CR-194 | 已修 | build src 改 `<data>/src/<publisher>/<name>` 防同名覆盖 |
| CR-195 | 部分 | README badge 修正；删除过期 review-status/release-notes；.debug/codereview 入库与历史文档仍保留 |
| CR-196 | 部分 | CI Linux 增加 -race（capability/bus/scheduler/app）；staticcheck/gosec/覆盖率未加 |
| CR-197 | 已修 | MCP logs 只读尾部 256KiB（起始半行丢弃） |

## 修复批次（逐批验证）

1. `c65db46`：CR-160/161/162/168/170/175/176/177/179/180(部分)
2. `8807693`：CR-184/185/186/192
3. `496061d`：CR-165/166/189
4. `45ee531`：CR-164 鉴权
5. `093b162`：CR-181 + CR-178 文档
6. `ff28c76`：CR-190 + CR-164 预算 + CR-173 死代码
7. `cd1eb2e`：CR-171/188/194
8. `4241cfd`：CR-169/183/187文档/195/196
9. `918cd80`：CR-182/197
10. `c7ac774`：CR-172/193 部分
11. `542b313`：CR-180 PluginRefs

## 最终验证

- `go test -count=1 ./...`（TRUSS_PYTHON 完整 Python）：全通过；`go vet ./...` 通过
- 构建：`bin/truss.exe`（v2.3.0-beta.1，-trimpath -s -w）成功
- CI：Linux/Windows + DCO，后续会跑新增的 -race core step

## 剩余边界（已接受，不再作为本轮阻塞）

CR-162 reload 全量重开、CR-163 TOCTOU、CR-167 文件头三段式、CR-172/193 升级事务、CR-178 依赖白名单、CR-183 记录门禁语义、CR-187 env 继承、CR-191 服务端 depth、CR-195 仓库卫生、CR-196 静态分析/覆盖率、CR-180 动态 PluginRefs。
