# 第五轮 CR · 验收前补充记录（RESULT-10）

- 上一份：[RESULT-9.md](RESULT-9.md)
- 版本：`v1.0.9-beta.5`
- 基线：`3d990f2`（第一次验收）→ 本轮结束 `98410d7`

## 1. 阻塞项返工（第一次验收不通过）

见 [RESULT-7.md](RESULT-7.md)：

- **CR-090**：`stopAll` 从安装入口移到"删除旧版本目录之前"，被拒绝的安装不再打断运行中的插件
- **CR-088**：`publisher` 在 `Install` 收集清单时归一（之前改的是副本，等于没改——这是第二次"替换未命中却报已修"）

## 2. 能力扫描（CR-067）

见 [RESULT-8.md](RESULT-8.md)：`internal/build/scan.go` 用 `go/parser` 扫 `sdk.ReadFile` / `sdk.WriteFile`，
写入 `observed.capabilitiesUsed`。`pluginRefs` 仍为 nil——v1 没有跨插件调用 API，源码里无可扫点。

## 3. 边角修复

| ID | 内容 |
|---|---|
| CR-087 | 崩溃文件改用 `os.CreateTemp`（Windows 时钟精度 15ms，纳秒不够）；轮转失败后置 nil 让下一条日志重试 |
| CR-092 | 状态端点空列表返回 `[]` |
| CR-081 | 文档里的 `Bus` / `truss.FS` 等不存在的 API 改成实际实现；`codename` 改为按字符计数 |
| CR-068 | `plugin.json` 支持 `requiresTruss` / `metadata` |
| CR-093/095 | 删死代码、同步 M-005 文档 |

## 4. 覆盖率（CR-040，部分）

`internal/app` 0% → **32.8%**，三个集成测试：

- `TestStackLoadsAndActivates`：安装 → 重建 → 实例 running + 令牌生成
- `TestStackUninstallRevokes`：卸载 → 令牌撤销 + 实例消失 + 旧运行时停止
- `TestStackStartFailureIsReported`：启动失败被上报，但加载不失败、实例标 failed

做法：`stack` 增加可注入的 `newRuntime`，测试用假运行时（不产生子进程）。

## 5. 台账

`.codereview/bugs/` 下两份（按日期），**96 条全部有编号 / P 级 / 问题 / 状态**，零空项。
状态来源优先级：验收报告 > `RESULT*.md` > 手工补录（11 条）。

## 状态

```
测试    220 用例全过（1 个环境 skip）
覆盖率  app 32.8%，其余见 CR-040
版本    v1.0.9-beta.5
待验收  第二次验收（第八份记录）
```
