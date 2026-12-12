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
| CR-045 | `RejectedError.Error()` 可能取到 warning 而不是阻塞项 | 文本问题，不影响 `violations` 数组 |
| CR-046 | 三处鉴权 fail-open（token 为空时放行） | 测试依赖该行为；需先定"未配置 = 拒绝"还是"未配置 = 开发模式" |
| CR-047 | `Stop`/`Start` 窗口收窄未闭合 | 20k 压测未复现 |
| CR-048 | `CapabilitiesUsed` 缺失不标 unverified | 语义待定：能力证据是否会单独缺失 |
| CR-049 | 装一个合法 wasm 插件后框架下次启动退出 | 因为 wasm 运行时未实现（M10）；应在启动时跳过并记日志，而不是整体失败 |
| CR-050 | 注释/文档漂移、SDK 超时、测试缺口 | 收尾项 |

## 说明

CR-049 暴露的是一个产品取舍：**一个插件起不来，整个框架要不要退出**。
当前是"启动失败即退出"，对本地软件过于激进——建议改成"标记失败 + 记录 + 继续"，
这属于 v1 验收前必须定的行为。
