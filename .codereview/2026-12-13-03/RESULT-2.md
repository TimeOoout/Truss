# 第四轮 CR · 第二批修复记录（RESULT-2）

- 上一份：[RESULT.md](RESULT.md)（CR-051）
- 评审版本：`v1.0.9-beta.4` → 修复后仍为 `v1.0.9-beta.4`（同一轮内返工）
- 基线：`ea527e5`

## 本批已修

| ID | 做法 |
|---|---|
| CR-052 | `admin.token` 写完后再 `os.Chmod(0600)`——`WriteFile` 不会收紧已存在文件的权限 |
| CR-053 | 子进程环境过滤 `TRUSS_INSECURE` / `TRUSS_HOST_TOKEN` / `TRUSS_HOST_ADDR`，插件不再继承宿主的敏感变量 |
| CR-054 | 版本统一到 `v1.0.9-beta.4`（36 个文件）；README 规则数 `25 → 24`；positioning 用例数 `186 → 204`、体积 `8.12 → 8.1 MB` |
| CR-055 | 路径越界判定改为 `rel == ".." \|\| HasPrefix(".." + 分隔符)`，`..hidden.txt` 不再误拒；写入时对目标文件本身再查一次（符号链接叶节点） |
| CR-056 | `Start` 在每层开始前检查 `stopped`，`Stop` 返回后不再拉起后续层 |
| CR-061 | SDK server 补齐 `ReadTimeout` / `WriteTimeout` / `IdleTimeout`，与宿主侧口径一致 |

## 未处理（5 条，全部 P2/P3）

| ID | 问题 | 建议 |
|---|---|---|
| CR-057 | 内层 `recoverMiddleware` 先吃掉 panic，外层 `withLogging` 的 `Crash` 看不到 | 把 panic 恢复只留在最外层，或内层记录后重新抛出 |
| CR-058 | 批量安装失败不回滚；升级不停旧实例；exec 产物 0644 | 涉及注册表原子性，单独一轮 |
| CR-059 | `loadInstalled` / Policy / token 映射按插件名索引，同名不同 publisher 覆盖 | 键改为 `publisher/name` 或 `id`，改动面大 |
| CR-060 | `truss build` 标 `source=build` 但不写 refs/caps，文档却写成已实现 | 要么补 AST 扫描，要么把文档改成"未扫描" |
| CR-062 | `NewPlan` 不计算 stage penalty；`pickLookahead` 的 second 未应用 forbidden | 修复算法口径，需要连带更新实验数据 |

## 状态

```
测试    204 用例全过
vet     clean
gofmt   clean
构建    release 约 8.1 MB
版本    v1.0.9-beta.4（第四轮未验收）
```

**建议下一步**：先跑第四轮验收，再开第五轮 CR 专门处理 CR-057～062。
CR-058 / CR-059 动的是注册表与映射语义，改错不会立刻暴露，需要单独的验证时间。
