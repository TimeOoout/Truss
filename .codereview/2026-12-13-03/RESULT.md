# 第四轮 CR 修复记录（RESULT）

- 评审版本：`v1.0.9-beta.4` → 修复后：`v1.0.9-beta.4`（同一轮内返工）
- 基线：`ea527e5`

## 已修

| ID | 做法 |
|---|---|
| **CR-051**（P1） | 引入 `internal/app/stack.go`：把清单、能力策略、令牌映射、调度器收进一个可重建的 `stack`。安装/卸载成功后调用 `reload()`（停旧调度器 → 重新加载 → 重建 token/policy → 启动）。HTTP 层通过 `hostProxy` + `PluginsFn` 每次请求读当前值，不再用启动时的快照。卸载后旧令牌随即失效 |

### CR-051 端到端验证

```
DELETE /v1/plugins/<id> → {"removed":...}
  卸载后 plugin 进程数: 0        ← 旧实例被停掉
POST /v1/plugins/install → {"installed":[...]}
  安装后 plugin 进程数: 1        ← 新实例被启动
  data/.../test.txt 行数: 6      ← 新令牌 + 新策略下能力调用成功
```

## 未处理（评审 P2/P3）

| ID | 说明 |
|---|---|
| CR-052 | `admin.token` 权限沿用旧文件、缺少取得方式的文档 |
| CR-053 | `TRUSS_INSECURE` 从宿主环境透传给插件 |
| CR-054 | 版本号/规则数/文档头不同步（beta.4 vs beta.2 等） |
| CR-055 | `..hidden.txt` 误拒、Write 叶节点 symlink |
| CR-056 | Stop 后 Start 仍会拉起后续层 |
| CR-057 | 内层 recover 先吃掉 panic，崩溃现场不写 |
| CR-058 | 批量安装不回滚、升级不停旧实例、exec 产物权限 |
| CR-059 | 同名不同 publisher 的映射覆盖 |
| CR-060 | build 不写 observed 证据，文档却写成已实现 |
| CR-061 / CR-062 | SDK server 超时、`NewPlan` 未计 stage penalty 等 |

## 说明

CR-051 的修法选择"整体重建"而不是"热插拔单实例"：
安装/卸载是低频操作，重建比并发安全的增量更新简单，也不容易引入新的竞态。

补充一致性（迁移）：
round 2026-12-13-03
