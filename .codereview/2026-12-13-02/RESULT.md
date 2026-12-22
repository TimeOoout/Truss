# 第三轮 CR 修复记录

- 评审版本：`v1.0.9-beta.2`
- 修复后版本：`v1.0.9-beta.3`
- 基线：`037136f` → 修复提交见 git log

## 已修（P1 全部）

| ID | 做法 |
|---|---|
| CR-041 | 管理员令牌写到 `<data>/.truss/admin.token`（0600），并在日志里记路径。实测：无令牌 403、带令牌通过鉴权（随后被 Gate 以重复清单 400 拒绝，属于正常业务路径） |
| CR-042 | `checkReal` 只在 `os.IsNotExist` 时放行，其余解析错误一律拒绝；`Stat`/`List` 补上检查；`Write` 在 `MkdirAll` 之前先检查最近的已存在祖先（`checkAncestor`），防止顺着 junction 在外部建目录 |
| CR-043 | 去掉 `pluginRefs` / `capabilitiesUsed` 的 `omitempty`：nil 序列化为 `null`、空切片为 `[]`，落盘回读后语义不变 |
| CR-044 | `/v1/capability` 请求体加 `MaxBytesReader`（复用 64 MiB 上传上限） |

## 未处理

| ID | 问题 | 备注 |
|---|---|---|
（本轮已全部处理，无遗留项。）

## 补充修复（CR-045 / 048 / 049）

| ID | 做法 |
|---|---|
| CR-045 | `RejectedError.Error()` 只取 **error 级**的第一条；`violations` 里混着 warning，拿它当拒绝原因会误导 |
| CR-048 | 引用或能力证据缺失都标 `unverified`（原实现只管引用） |
| CR-049 | 调度器新增 `WithContinueOnError`：单个插件失败时记录并继续启动其余插件；app 不再因插件失败退出，改为记 `plugin.start.failed` 事件 + 警告日志 |
| CR-046 | 鉴权改为**默认拒绝**：`token` 为空、能力端点未配置身份、SDK 拿不到令牌，一律拒绝。测试与本地调试走显式 `WithInsecureNoAuth()` / `TRUSS_INSECURE=1` |
| CR-047 | 检查 `stopped` 与置为 `running` 放进同一把 `s.mu`，窗口彻底闭合 |
| CR-050 | 能力调用超时可用 `TRUSS_CALL_TIMEOUT` 覆盖（默认 30s） |

## 说明

CR-049 暴露的是一个产品取舍：**一个插件起不来，整个框架要不要退出**。
当前是"启动失败即退出"，对本地软件过于激进——建议改成"标记失败 + 记录 + 继续"，
这属于 v1 验收前必须定的行为。

补充一致性（迁移）：
round 2026-12-13-02
