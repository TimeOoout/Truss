# Truss Code Review · 2026-12-19-03（第十轮 CR，复评 7efeda2）

- **日期**：2026-12-19
- **评审版本**：`v2.3.0-beta.1` → 本轮归档进入 `v2.3.0-beta.2`
- **基线**：`7efeda2`（上一轮基线 `69afc29` 之后 17 个提交）
- **范围**：第九轮 CR 修复（CR-160～197）复评 + M10 WASI 句柄式 FS 新代码
- **验证**：gofmt / go vet / go test ./... / go test -race 4 core packages 均通过
- **来源**：用户在另一会话执行的复评报告

## 复评结论

上一轮绝大多数 P1/P2 已实际落地并有测试；WASI 句柄 FS 与配额实现测试充分。但复评发现 **3 个 P1**（其中 CR-198 是上一轮修复引入的回归）、2 个 P2、7 个 P3/一致性细节。

| 新 ID | 原编号 | 级别 | 主题 |
|---|---|---|---|
| CR-198 | P1-1 | P1 | lazyPythonRuntime 用 WithoutCancel 去掉调用方 deadline → Open 10 分钟也不超时，且 Stop 先拿 openMu 互锁卡死 |
| CR-199 | P1-2 | P1 | capability 读写配额按 Host 生命周期只增不减、无重置/配置，长驻使用 64MiB 后永久 ErrQuota |
| CR-200 | P1-3 | P1 | Go exec SDK callHost 不发 X-Truss-Call-Depth → bus 深度检查失效；自订阅延迟投递用 Background 重置 depth → 发布环无限 |
| CR-201 | P2-4 | P2 | AST capabilityFns 缺 OpenFile → 新句柄读 API 漏扫 fs.read |
| CR-202 | P2-5 | P2 | 空 .lock 清理 TOCTOU（A 刚建空文件，B 删除并抢锁 → 双实例） |
| CR-203 | 6 | P3 | 升级批量安装 rollback 丢旧版本目录/记录，事务不完整 |
| CR-204 | 7 | P3 | 工具链 single() 无大小上限；probe 要求 HEAD 200 会让 405 但 GET 可用的镜像失败 |
| CR-205 | 8 | P3 | capability HTTP 24MiB 与 16MiB 写入上限 JSON 转义最坏 6× 不匹配，合法写入可能报 400 |
| CR-206 | 9 | P3 | 启动哈希只校验入口文件，Python 附加 .py 未校验；校验与读文件 TOCTOU |
| CR-207 | 10 | P3 | MCP logs 尾部读取 offset 恰在行首时会丢首行 |
| CR-208 | 11 | P3 | Demo 页文案仍写只有安装/卸载需要 token，读接口 403 体验过期 |
| CR-209 | 12 | P3 | CI -race 只覆盖 4 个包（runtime/httpapi/twc 未加）；staticcheck/gosec/覆盖率未加 |

## 建议修复顺序

1. CR-198、CR-199、CR-200 三个 P1；
2. CR-201、CR-202；
3. CR-203～209 与之前已接受边界。

修复状态见 [RESULT.md](RESULT.md)；上一轮：[../2026-12-19-02/README.md](../2026-12-19-02/README.md)。

## 修订记录

- 2026-12-19：归档 [第十一轮修复验收（第一次）](01-acceptance-1.md)（基线 c10b28e，不通过：B1 race 超时 / B2 CR-207 未实现 / B3 零回归测试）。
- 2026-12-19：归档 [第十一轮修复验收（第二次 / 最终）](02-acceptance-2.md)（基线 c378197，通过）；第十轮 CR-198～209 闭合，版本去 `.2` 为 `v2.3.0-beta`。
