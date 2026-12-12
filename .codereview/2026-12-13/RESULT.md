# 第二轮 CR 修复记录

- 版本：`v1.0.9-beta.1`（与评审同版，未升 .2）
- 更新前 → 更新后：`v1.0.9-beta.1` → `v1.0.9-beta.1`
- 基线：`14f026d`；修复后提交见 git log

## 已修

| ID | 结论 | 做法 |
|---|---|---|
| CR-024（部分） | **语义已修，扫描未做** | Gate 区分「没扫描」（`pluginRefs == nil`）与「扫描为空」（`[]`）：前者跳过 G-004/G-005 并标 `unverified`，后者正常判定。`truss build` 仍不产出引用/能力证据，因此构建产物一律 `unverified`——**宁可说不知道，也不能把空证据当可信** |
| CR-025 | **已修** | `M-013` 拒绝 publisher 中出现空段、`.`、`..`；`DataDirFor` 增加兜底：拼接结果若逃出 `.data` 就退回 `unknown/<name>` |
| CR-026 | **已修** | 安装与卸载端点校验 `X-Truss-Token`；未配置令牌（测试）时放行 |

新增测试：

```
internal/gate/observed_semantics_test.go   nil vs [] 两种语义
internal/registry/publisher_test.go        路径穿越拒绝 + 正常 publisher
internal/httpapi/auth_test.go              安装/卸载必须带令牌
```

| CR-029 | **已修** | `startOne` 在置为 running 前重新检查 `stopped`；停止后启动返回 `ErrStopped`，并补 `race_test.go` |
| CR-030 | **已修** | 阶段惩罚进入前瞻与 `Optimal`；补两条用例（穷举 8、前瞻 10） |

## 未处理（按评审优先级）

| ID | 问题 |
|---|---|
| CR-027 | 能力请求的 `plugin` 是自述字段，所有插件共用一个 token，可互相冒充 |
| CR-028 | 安装被 Gate 拒绝时返回 500，丢掉结构化 violations |
| CR-029 | `Stop` 与进行中的 `Start` 存在竞态，停止后仍可能被置为 running |
| CR-030 | stage penalty 没进入前瞻与 `Optimal`，预算口径不一致 |
| CR-031 | 插件 `/call` 端点无鉴权 |
| CR-034 | capability 读写无上限；`resolve` 注释声称拒绝符号链接但未实现 |
| 文档 | README 规则数量、manifest.md 的 M-019 坏行、wasm 可选表述、`status: verified` 语义 |

## 说明

CR-024 的完整修法需要让 `truss build` 用 AST 扫描源码，得到
`capabilitiesUsed`（可做）与 `pluginRefs`（当前没有跨插件调用 API，暂不可得）。
在扫描实现之前，构建产物保持 `unverified` 是正确状态。
