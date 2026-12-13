# 第五轮 CR · 第七批修复记录（RESULT-8）

- 上一份：[RESULT-7.md](RESULT-7.md)
- 版本：`v1.0.9-beta.5`

## CR-067（P2）：构建期扫描能力，引用仍留 nil

**改动**：新增 `internal/build/scan.go`。

- `ScanCapabilities(dir)` 用 `go/parser` 遍历源码，识别 `sdk.ReadFile` / `sdk.WriteFile`
  （支持导入别名），映射为 `fs.read` / `fs.write`，排序去重
- `Build` 调用它，通过新的 `AssembleWith(..., caps)` 写进 `observed.capabilitiesUsed`
- 扫描失败时 `caps = nil`，保持"未扫描"，Gate 会标 `unverified`

**实测**（样例插件用了 `sdk.ReadFile` + `sdk.WriteFile`）：

```jsonc
"capabilitiesUsed": ["fs.read", "fs.write"],
"pluginRefs": null
```

用例：`TestScanCapabilities`、`TestScanCapabilitiesAlias`、`TestScanCapabilitiesEmpty`（215 用例）。

### 为什么 pluginRefs 仍是 null

`pluginRefs` 表示"代码里引用到了哪些**其它插件**"。v1 的 SDK 没有跨插件调用 API
（`sdk.Call` 之类），源码里不存在可扫描的调用点。因此：

- 能力证据（caps）→ 构建期能产出
- 引用证据（refs）→ **只能等 SDK 提供跨插件调用，或运行期观测**

结论：构建产物仍是 `unverified`，但原因从"什么都没扫"变成"只缺引用证据"。
这条要写进验收口径，避免被当成"CR-067 没修"。

## 同批：CR-083（可复现构建）

见提交 `2bdb086`：

- zip 产物条目带 `0755`（exec）/ `0644`（其余）
- `SOURCE_DATE_EPOCH` 控制 `observed.builtAt`
- `go build` 加 `-buildvcs=false`

实测：同一 epoch 两次构建，zip 哈希完全相同。

## 已押后

repair 口径（CR-069/070/079/082）→ **v2**，已记入 ROADMAP（论文需要固定口径）。

## 状态

```
测试    215 用例全过
版本    v1.0.9-beta.5（等待第二次验收）
```
