# 03 · Gate 的观测语义（`nil` vs `[]`）

> 对应评审：[2026-12-13-02/README.md](README.md) · 版本：`v1.0.9-beta.2`

第二轮 CR-024 的核心修法是：**`PluginRefs == nil` 表示"没扫描过"，`[]` 表示"扫描过、确实
没有引用"**，前者跳过 G-004/G-005 并标 `unverified`，后者正常判定。这个方向是对的，
但本轮发现这个不变量有两个缺口：

1. 它**过不了 JSON 序列化**——registry 落盘、重启回读之后，`[]` 一定变成 `nil`；
2. 它只对 `PluginRefs` 生效，`CapabilitiesUsed` 缺失时 G-006 静默跳过、且不标 `unverified`。

再次强调：这不是在要求"`truss build` 产物应该被信任"。设计如此（构建产物一律 `unverified`）
本轮不报。这里说的是"当有人真的提供了扫描结果时，框架存不住它"。

---

<a id="cr-043"></a>
## CR-043 `omitempty` 抹掉空切片，`nil`/`[]` 语义在安装后失效

- **Severity**：P1（语义 / 契约）
- **Status**：已复现（内存对象 vs JSON 往返）
- **Where**：[internal/manifest/manifest.go](../../internal/manifest/manifest.go#L280-L287)、[internal/registry/registry.go](../../internal/registry/registry.go#L289-L292)、[internal/registry/registry.go `decodeManifest`](../../internal/registry/registry.go#L431-L438)、[internal/gate/gate.go](../../internal/gate/gate.go#L198-L206)、[internal/gate/gate.go `checkObserved`](../../internal/gate/gate.go#L228-L261)

### 现象

`Observed` 的两个关键字段都带 `omitempty`：

```go
PluginRefs       []string `json:"pluginRefs,omitempty"`
CapabilitiesUsed []string `json:"capabilitiesUsed,omitempty"`
```

Go 的 `encoding/json` 对**空切片**（`len == 0`，无论 nil 还是 `[]string{}`）一律省略字段。
而 registry 安装时正是把清单重新序列化存进索引：

```go
// registry.installOne
raw, err := json.Marshal(p.Manifest)   // 空切片 -> 字段消失
...
Manifest: raw,
```

下次启动 `decodeManifest` 回读时，字段缺失 → `nil` → Gate 判成"没扫描过"。

### 证据

构造一份"扫描过、没有引用"的清单（`a` 硬依赖 `b`）：

```go
a.Observed = &manifest.Observed{Source: manifest.ObservedBuild, PluginRefs: []string{}}
b.Observed = &manifest.Observed{Source: manifest.ObservedBuild, PluginRefs: []string{}}
```

```text
[内存对象]      rules=[G-005] unverified=false
[序列化 a]      {"...","observed":{"source":"build","artifact":{}}}
[回读后]        a.Observed.PluginRefs == nil ? true
[回读后再校验]  rules=[] unverified=true
```

同一份数据，只在 JSON 里走了一圈：

- 内存里：G-005（过度声明）正常报出，`unverified=false`；
- 回读后：G-005 消失，结论变成"没扫描过"，`unverified=true`。

### 影响

1. **G-005 在真实安装链路上永远不会触发**：`Install` 的第一次校验用的是内存对象（`[]` 还在），
   但**第二次启动**开始，所有已安装插件的 `PluginRefs` 都是 `nil`，G-005 全部跳过。
2. **"扫描了但没有引用"这个状态不可持久化**：未来的 AST 扫描器即使正确产出
   `pluginRefs: []`，装一次就退化成"未知"。这是一个"实现好了、但存不住"的功能。
3. **`unverified` 会被误报**：一份明确声明"我扫过了"的清单，重启后被告知"没扫描过"，
   日志与论文实验口径都会偏。
4. 第二轮新增的 `observed_semantics_test.go` 只在内存对象上测，
   所以两条用例都绿，问题在 JSON 边界上。

### 建议

按侵入性从小到大：

1. **改成指针**：`PluginRefs *[]string \`json:"pluginRefs,omitempty"\``。
   `nil` 指针 = 没扫描；`&[]string{}` = 扫描过且为空，`omitempty` 仍会省略，
   但 `nil` 与「指向空切片」在反序列化后仍可区分（字段缺失 → nil 指针；
   `[]` → 非 nil 指针）。需要同步改 `checkObserved` 与构建侧赋值。
2. **加一个显式的扫描完成标记**：`Observed.Scan *ScanInfo`（含 `Refs []string`、
   `Caps []string`、`Completed bool`）。字段整体缺失 = 没扫描，比"空切片"更不容易踩坑，
   也顺手解决 CR-048。
3. 最不推荐：去掉 `omitempty` 并固定输出 `[]`——这样 nil 与 `[]` 都写成 `[]`，
   "没扫描"和"扫描为空"彻底不可区分，等于放弃 CR-024 的语义。

无论选哪种，都补两层回归：

- 单元层：`marshal → unmarshal → gate.Check`，断言 G-005 仍然报出；
- 集成层：`registry.Install` → 重新 `registry.Open` → `gate.Check(loadInstalled(...))`，
  断言 `unverified` 与 G-005 与安装前一致。

---

<a id="cr-048"></a>
## CR-048 三个观测字段的 `nil` 语义不一致

- **Severity**：P2（语义一致性 / fail-open）
- **Status**：已复现
- **Where**：[gate.go 观测检查](../../internal/gate/gate.go#L191-L207)、[gate.go G-006](../../internal/gate/gate.go#L300-L322)、[manifest.Observed](../../internal/manifest/manifest.go#L267-L294)

### 现象

`Check` 只对 `PluginRefs` 做了 nil 判定：

```go
if obs.PluginRefs == nil {
    res.Unverified = true
}
if !obs.Trusted() {
    res.Unverified = true
}
res.Violations = append(res.Violations, checkObserved(m)...)
```

`checkObserved` 里 G-006 直接遍历 `m.Observed.CapabilitiesUsed`：

```go
for _, c := range m.Observed.CapabilitiesUsed {
    ...
}
```

字段为 `nil` 时循环 0 次，`unverified` 也不会被置位——**"没有能力证据"和
"扫描过、没有使用任何能力"被当成同一件事**。

`Imports` 字段则完全没有被 Gate 使用，也没有"是否扫描"的定义。

### 证据

```go
c.Observed = &manifest.Observed{
    Source:     manifest.ObservedBuild,
    PluginRefs: []string{}, // 声称扫描过引用
    // CapabilitiesUsed 缺失
}
```

```text
[refs=[] caps=nil] rules=[] unverified=false
```

Gate 对外说"verified"，但 G-006 从未执行。

### 影响

- 一份手工声明 `source: build` + `pluginRefs: []` 的清单，可以同时得到
  "跳过 G-005" 和 "让 G-006 空转"，而 `unverified` 为 false。
- 这与 CR-043 的来源不同：CR-043 是"有证据存不住"，这里是"没证据也不说"。
  两者叠加，就是"观测段看起来可信，实际上什么都没查"。

### 建议

- 三个字段统一按"缺失 = 没扫描"处理：任一为 `nil` 都标 `unverified`；
  或者按 CR-043 的方案 2 引入单一的 `ScanInfo`，"是否扫描"只在一个地方定义。
- G-006 在没有能力证据时不要静默通过，至少产生一条
  `severity=warning` 的"能力使用未验证"诊断，或在 `Result` 里加 `UnverifiedRules []string`，
  让调用方知道"具体哪几条没查"。
- 顺手修 `Result.Unverified` 的注释（[gate.go:59](../../internal/gate/gate.go#L59)）：
  它现在说 G-004/5/6 都无法执行，实际上 refs 缺失时 G-006 仍会跑（只是没数据）。

### 测试建议

- `refs=[]` + `caps=nil` → `unverified=true`（或 G-006 有一条"未验证"warning）；
- `refs=[]` + `caps=[]` → G-006 正常执行且无违规；
- `refs=[]` + `caps=["fs.write"]`（未声明）→ G-006 error；
- `refs=nil` + `caps=["fs.write"]` → 既报 G-006，也标 unverified。
