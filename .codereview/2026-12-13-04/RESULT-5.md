# 第五轮 CR · 第五批修复记录（RESULT-5）

- 上一份：[RESULT-4.md](RESULT-4.md)
- 版本：`v1.0.9-beta.5`

## CR-074：按「v1 不支持多发布者同名」处理

**问题**：`loadInstalled`、能力策略、令牌映射都按插件名索引，
同名不同 publisher 的两个插件会共用产物目录与数据目录，
其中一个运行的是另一个的二进制。

**做法**：安装期直接拒绝，返回 `ErrNameConflict`（HTTP 409）：

```go
if rec.Name == d.Name && rec.Publisher != d.Publisher {
    return Record{}, fmt.Errorf("%w: %s 已由 %q 发布", ErrNameConflict, d.Name, rec.Publisher)
}
```

**为什么不改成 `publisher/name` 键**：那要同时改注册表目录、能力策略、
令牌映射与 SDK 侧的 `TRUSS_PLUGIN_NAME`，是 v2 级别的身份模型改动。
v1 的选择是**明确拒绝 > 静默覆盖**——至少不会出现"跑的是别人的二进制"。

新增用例：`TestSameNameDifferentPublisherRejected`、`TestSamePublisherUpgradeAllowed`（209 用例）。

> 这条严格说没有实现"多发布者共存"，而是消除了它的危险后果。
> 验收时若要按原判据复核，应视为"设计决定，非缺陷修复"。

## 未处理

| 级别 | ID |
|---|---|
| P2 | CR-067、CR-068、CR-075 |
| P3 | CR-069/070/077/079～090 |

## 状态

```
测试    209 用例全过
版本    v1.0.9-beta.5（未验收）
```
