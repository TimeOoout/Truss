# Manifest 规格（Truss Spec v1）

> 对应版本：v2.7.10-alpha（最后核对 2027-01-01）

> 本文是 Manifest 的唯一权威定义。`internal/contract/manifest` 的结构体、Gate 的校验规则、
> SDK 的代码生成，三者都必须与本文一致；改动先从本文改起。

## 1. 文件形态

一个插件包 = 清单 + 入口产物（外加可选的附加文件）：

```
manifest.json      （本文定义的清单）
plugin.wasm        （wasm）  或  <可执行文件>（exec）  或  plugin.py（python）
```

Python 包还会带上同目录其它 flat `.py` 与构建器自动注入的 `truss_sdk.py`；声明了 `ui` 的插件会带上入口目录内的静态文件（见 `docs/plugin-ui.md`）。

`manifest.json` 分两个顶层段：

| 段 | 谁写 | Gate 能否修改 | 语义 |
|---|---|---|---|
| `declared` | 插件作者（人或 LLM） | **能**（这就是修复对象） | 插件声称自己是什么、需要什么 |
| `observed` | 构建工具（`truss build`） | **不能**（只读证据） | 构建时实际观测到的事实（构造方式见 §7） |

`observed` 可以缺省（例如第三方 exec 插件没有构建步骤），此时 Gate 只能做声明侧校验，
并在诊断中标 `unverified`。

**为什么合在一个文件而不是拆两个**：配对完整性。拆文件会出现「wasm 是新的、
build.json 是旧的」这种无法自检的状态；合在一个文件里，二者永远同源。

## 2. 完整示例

```jsonc
{
  "apiVersion": "truss/v1",

  "declared": {
    "id": "018f4c2a-7b3e-7c9a-9f21-3d5e8a6b0c11",
    "name": "text-tools",
    "version": "0.1.0",
    "publisher": "github.com/TimeOoout",
    "license": "MIT",
    "requiresTruss": "0.7.0",
    "mode": "wasm",
    "sdk": true,

    "dependencies": {
      "hard": [
        { "name": "storage-core", "versionRange": ">=1.2.0", "onFailure": "abort" }
      ],
      "soft": [
        { "name": "logger", "versionRange": "0.3.1", "onFailure": "degrade" }
      ]
    },

    "capabilities": {
      "provides": ["text.upper"],
      "requires": ["fs.read"]
    },

    "tools": [
      {
        "name": "ToUpper",
        "description": "把文本转成大写",
        "inputSchema": {
          "type": "object",
          "properties": { "text": { "type": "string" } },
          "required": ["text"]
        },
        "outputSchema": {
          "type": "object",
          "properties": { "text": { "type": "string" } }
        },
        "capabilities": ["text.upper"]
      }
    ],

    "runtime": {
      "entry": "plugin.wasm",
      "health": { "type": "call", "tool": "ToUpper", "timeoutMs": 3000 }
    },

    "cache": {
      "mode": "shared",
      "ttl": "1h",
      "maxEntryBytes": 4194304,
      "acceptStale": false
    },

    "metadata": { "sdkVersion": "0.1.0" }
  },

  "observed": {
    "toolchain": "go1.27.5",
    "pluginRefs": ["storage-core"],
    "capabilitiesUsed": ["fs.read"],
    "imports": ["fmt", "strings"],
    "builtAt": "2026-12-09T20:00:00Z",
    "artifact": { "sha256": "…", "size": 831712 }
  }
}
```

`runtime.args` 是可选启动参数数组（`[]string`）：exec 作为可执行文件参数、python 追加在脚本名之后、wasm 作为 WASI `_start` 参数；省略或为空不传参，参数原样传递、不做 shell 展开。成品清单中的它由 `truss build` 从构建源顶层 `args` 写入（见 §8）。

## 3. 版本范围语法（v1 只支持两种）

| 形式 | 含义 | 例子 |
|---|---|---|
| 精确 | 完全相等 | `"1.2.3"` |
| 下界 | **字面**大于等于（允许跨大版本） | `">=1.2.0"` |

注意 `>=` 是**字面下界**：`">=1.2.0"` 允许解析到 `2.0.0`。v1 刻意不实现
semver 的「兼容升级」语义（即 `^` 的等价物），因为本项目插件规模小、
安装动作明确。如果某个依赖必须锁在大版本内，请写精确版本，而不是指望 `>=`。

同一个插件名可能装了多个版本，依赖解析时挑选**满足范围的最高版本**，保证行为确定。

不支持 `^`、`~`、区间、通配。理由：本项目的插件生态规模小，完整 semver 范围的
表达力用不上，而解析器和边界测试的成本是实打实的。**如果将来确实需要，再扩语法，
不改数据结构。**

版本号本身必须是 `MAJOR.MINOR.PATCH` 三段数字。

## 4. 校验规则

规则分两层：**结构规则**（本层，只看单个 Manifest）和**图规则**（Gate 层，看整个依赖图）。

### 4.1 结构规则（`internal/contract/manifest` 负责）

| ID | 规则 | 可修复 |
|---|---|---|
| `M-000` | 清单无法解析（JSON 语法错误、未知字段、顶层不是对象） | 否（不可自动修复，需改清单） |
| `M-001` | `apiVersion` 必须是 `truss/v1` | 否 |
| `M-002` | `name` 非空，只含 `[a-z0-9-]` | 否 |
| `M-003` | `version` 是合法三段版本号 | 否 |
| `M-004` | `mode` ∈ {`wasm`, `exec`, `python`}（python 为 M11 第一版） | 否 |
| `M-005` | wasm 必须有 `runtime.entry`；exec / python 必须有 `runtime.command`，且**只能是插件目录内的纯文件名**（python 为脚本文件名；不能含 `/`、`\`、盘符，也不能是 `.` 或 `..`；`plugin.exe`/`plugin.py` 这类文件名合法） | 否 |
| `M-006` | 工具名在插件内唯一 | 否 |
| `M-007` | 每个工具的 `inputSchema` / `outputSchema` 必须是 JSON 对象且带 `type` 字段（当前只做浅校验，不验证完整 JSON Schema） | 否 |
| `M-008` | `tools[].capabilities` ⊆ `declared.capabilities.provides` | 否（v1 未实现自动补 provides） |
| `M-009` | `declared.capabilities.requires` 中不得出现空串 | 否（v1 未实现自动删除） |
| `M-010` | 依赖名不得与本插件同名 | 是（删边） |
| `M-011` | `versionRange` 语法合法 | 否（无法推断作者意图，需重新生成） |
| `M-012` | `id` 若给出，必须是合法 UUIDv7 | 否（v1 未实现自动清除） |
| `M-013` | `publisher` 若给出，只含字母、数字、`.` `/` `-` 且以字母数字开头，按 `/` 分段后每段不能为空、`.` 或 `..`（大小写不敏感，比较时统一小写） | 否 |
| `M-014` | `license` 若给出，形如 SPDX 标识符（以字母数字开头，只含字母数字与 `.` `-` `+`，长度 ≤ 64） | 否 |
| `M-015` | `requiresTruss` 若给出，必须是三段版本号 | 否（v1 未实现自动清除） |
| `M-017` | `hard` 依赖只能 `abort`；`soft` 依赖只能 `degrade` / `ignore`（省略等价于 `abort` / `degrade`） | 否 |
| `M-018` | `observed.source` ∈ {`build`, `runtime`, `self-reported`}，可省略 | 否 |
| `M-020` | `mode=wasm` 时 `sdk` 必须为 true | 否 |
| `M-021` | `stage` ∈ {`alpha`, `beta`, `rc`, `release`}（省略按 alpha）；`codename` ≤ 32 字符 | 否 |
| `M-022` | `environments` 每项形如 `os` 或 `os/arch`（如 `windows`、`linux/amd64`） | 否 |
| `M-023` | `config` 配置项名非空、`type` ∈ string/number/boolean/object/array、`default` 与 `type` 一致（M23） | 否 |
| `M-019` | `runtime.health.type` ∈ {`http`, `call`, `tcp`, `none`}；`call` 必须指定存在的 `tool` | 否（v1 未实现自动补全） |
| `M-UI-001` | 声明 `ui` 时 `ui.entry` 必须是包内独立子目录下的干净相对路径（不能为空、绝对路径、反斜杠、盘符或 `..` 穿越） | 否 |
| `M-UI-002` | `ui.tools` 的每一项必须非空、不是 `__truss_event`，且引用已声明的普通工具 | 否 |
| `M-UI-003` | `ui.tools` 不能重复 | 否 |

> **「可修复」只列实现过的。** 早期版本把 M-008/M-009/M-011/M-012/M-015 标成可修复，
> 但 `repair` 根本没有对应的操作原语——文档承诺了代码没做的事，比不承诺更糟。
> 这些规则在 v1 一律走「诊断 + 提示重新生成」，等原语补齐后再改回「是」。

**插件配置声明（M23）**：`declared.config.<name>` = `{type, description, default, required}`；`type` ∈ string/number/boolean/object/array，`default` 必须与 type 一致。宿主合并顺序为 插件默认 < 项目 `plugins.<id>.config`（workspace `pluginDefaults` 已按 devnote 0082 解绑，运行时忽略），通过 `TRUSS_PLUGIN_CONFIG` 交付给插件（`sdk.Config()` 读取）；密钥 / 令牌不能写进项目或工作区配置。

### 4.1.1 身份字段与可信度

清单里的身份信息分两类，**可信度完全不同**：

| 字段 | 谁产生 | 可信吗 |
|---|---|---|
| `id` | **安装时由 Truss 分配**（UUIDv7，含时间戳、按时间有序） | 可信。生成方自带的 `id` 只作建议，不一致时以框架分配为准 |
| `publisher` | 生成方自述 | **不可信**。v2 引入签名之前，它只是一行字 |
| `name` / `version` | 生成方自述 | 不可信，但可读，用于展示与依赖引用 |
| `observed.artifact.sha256` | 构建期计算 | 可信（由构建工具写入） |

之所以不让 LLM 生成 `id`：它会重复、会编造。依赖引用仍以 `name` 为主（可读、不易写错），
`id` 作为可选的强约束——同时给了就必须匹配，用于防同名冒用。

#### 4.1.2 同名插件与身份键（v2.7.1-alpha）

插件身份是 `publisher/name`（`publisher` 为空时退回 `name`）。不同发布者可以安装同名插件：

- 同一短名不同发布者可以共存（同版本也可以）；同一 `publisher/name` 的其它版本视为升级并沿用记录 ID，同版本算重复。
- 产物目录为 `<data>/.plugin/<publisher>/<name>-<version>/`（无 publisher 的旧记录保持原来的扁平原路径，升级时迁到发布者目录）；数据目录仍按 `<data>/.data/<publisher>/<name>/` 隔离。
- 运行时节点 ID 为 `publisher/name@version`；插件令牌、能力策略、事件总线 caller 和生命周期都按 `publisher/name` 区分。
- 项目 `plugins` key 与 plugin 配置继续用 `publisher/name`；依赖 `name` 仍支持短名，也可写 `publisher/name` 精确指向某个发布者。同名发布者存在时，需要确定性就写完整身份，不要依赖短名查询。
- 插件 UI 的路径和 cookie path 使用 URL 转义的完整身份（例如 `/ui/acme.test%2Fdup/`）；`truss plugin ui` 接受 `publisher/name`。

### 4.2 图规则（`internal/contract/gate` 负责）

| ID | 规则 | 可修复 |
|---|---|---|
| `G-001` | 依赖图无环 | 是（删边） |
| `G-002` | 依赖指向的插件存在（无幻影节点） | 是（删边 / 补装） |
| `G-003` | 版本范围可被目标版本满足 | 是（改版本） |
| `G-004` | `observed.pluginRefs` ⊆ 声明的依赖（发现欠声明） | 是（加边） |
| `G-005` | 声明的依赖 ⊆ `observed.pluginRefs`（发现过度声明） | 是（删边） |
| `G-006` | `observed.capabilitiesUsed` ⊆ `requires` | 是（加能力到 `requires`） |

**严重级别由依赖强度决定（D1：`Kind` 权威）**：

| 情况 | 级别 |
|---|---|
| 硬依赖缺失 / 版本不满足 | `error` |
| 软依赖缺失 + `degrade` | `warning`（可降级，但要让人看见） |
| 软依赖缺失 + `ignore` | 不报 |
| 依赖成环（含纯软环） | `error`（环是结构缺陷，与依赖强度无关） |

`G-004` 与 `G-005` 就是「隐藏依赖」与「过度声明」的落点。两者都只在 `observed`
存在时才有意义；缺失时 Gate 跳过并在结果里标 `unverified`。`observed.source`
不是 `build` 时同样标 `unverified`——结论仍然给出，但必须让人知道它建立在自述数据上。

**批次级规则**（`M-016`，由 Gate 在入口处理）：同一批清单里出现重复的
`publisher/name@version`（无 publisher 时为 `name@version`），或出现 `null` 元素。两者都会产生带 `path`（`manifests[i]`）
的诊断，而不是让 `graph.Build` 报一个调用方无法处理的错误。

### 4.3 缓存规则（`internal/contract/manifest` 负责）

| ID | 规则 | 处理 |
|---|---|---|
| `C-001` | `cache.mode` ∈ {`shared`, `off`} | 其它值（含 `private`）报 error |
| `C-002` | `cache.ttl` 可被 `time.ParseDuration` 解析，且不超过全局默认 24h | 超出：收紧到 24h 并给 warning |
| `C-003` | `cache.maxEntryBytes` 不超过全局上限 8 MiB | 超出：收紧并给 warning |

`cache` 段可选，缺省等价于 `{ "mode": "shared" }`。

三条设计原则：

1. **插件只能收紧，不能放宽**——存储位置、总配额、淘汰策略由宿主决定。否则一个插件就能把磁盘写满。
2. **`mode: off`** 用于处理敏感数据的插件：其请求不走缓存、不写盘。
3. **`private`（私有命名空间）** 需要隔离与配额治理，v1 不支持，v2 再评估。

## 5. 能力鉴权模型

`declared.capabilities` 不是装饰，是**运行时强制的白名单**：

- `requires`：本插件可以调用的宿主能力（文件、网络、其他插件）；**只有它授予运行时调用权限**（`internal/platform/capability.NewPolicy` 只读取 `requires`）。
- `provides`：本插件对外提供的能力，供其他插件 `requires`；它只用于对外声明，**不授予本插件的运行时调用权限**，也不能用来满足 `G-006`。

触发点只有一个——**插件每次调用宿主能力**（`/v1/capability`）：
把 `{调用方, 目标, 能力}` 交给鉴权表，调用方没有在 `requires` 中声明该能力就拒绝。

因此 `G-006` 的公式是 `observed.capabilitiesUsed ⊆ requires`：某个能力只出现在 `provides`、
却被本插件实际调用时仍算越权，修复器会把它补进 `requires`（不会补 `provides`）。

设计上有意做成**最小信息量**：只看「有没有声明」，不做细粒度参数校验（那是 v2 的事）。

v2 的能力名与逻辑根：SDK 的 `ReadFile`/`WriteFile` 统一以 `capability=fs.read/fs.write` 调宿主；宿主按 path 的逻辑根前缀要求对应声明与白名单：`plugin:`（缺省，插件数据目录）用 `fs.*`，`project:` 用 `project.read/write`，`run:` 用 `run.read/write`。路径可带逻辑根前缀。通用 capability API 仍支持 `workspace:` / `workspace.*`，但生产 `NewCapabilityHost` 已按 0082 解绑、不配置 workspace 根，显式调用 fail closed。

可选能力 `plugin.call`：声明后插件可用 SDK `Call` 经宿主代理调用其**已声明依赖边**上的插件工具；不声明就只能靠编排注入数据。

可选能力 `bus.publish` / `bus.subscribe`：声明后插件可用 `sdk.Publish` / `sdk.Subscribe` 走 SDK 事件总线（宿主 `internal/support/bus` 维护 topic → 订阅插件并在投递时调用订阅进程的保留工具 `__truss_event`）。

## 6. 修复代价模型

Gate 的图编辑修复需要给每种操作定价。v1 的次序（从贵到便宜）：

```
删硬依赖边  >  删软依赖边  >  改版本  >  加边  >  加能力
```

依据：硬依赖缺失会直接导致启动失败，所以删它最冒险；加边和加能力是「补声明」，
只要目标存在，代价接近于零。

这个次序是贪心策略的核心输入，也是论文里「为什么这个问题有结构可利用」的论据。

## 7. `observed` 段的构造

`observed` 不是作者写的，是**构建工具从源码里扫出来的**。它承担一个不可替代的职责：
发现「代码实际做了什么」与「清单声称做了什么」之间的偏差。

### 7.1 为什么必须由构建期产生

如果在安装期才去分析，会遇到两个问题：

1. WASM 产物里只剩被链接进去的代码，符号已被裁剪，反查「调用了哪个插件」不可靠；
2. 第三方 exec 插件是任意语言的二进制，根本没法分析。

所以要在**还有源码、且工具链可控**的时候记录下来，作为事实固化进清单。

### 7.2 三个字段的来源

| 字段 | 来源 | 用途 |
|---|---|---|
| `pluginRefs` | AST 扫描 `sdk.Call` 的静态字符串目标（见 `internal/platform/build/scan.go`） | G-004 欠声明 / G-005 过度声明 |
| `capabilitiesUsed` | AST 扫描：`sdk.ReadFile` / `sdk.WriteFile` / `sdk.OpenFile` / `sdk.Stat` / `sdk.List` / `sdk.Call` / `sdk.Publish` / `sdk.Subscribe` 等入口，查「函数 → 能力名」映射表 | G-006 能力越权 |
| `imports` | 预留字段；当前 `truss build` 不填充（可缺省） | 排查依赖污染（v1 只记录，不参与判定） |
| `toolchain` | `go version` | 实验可复现性 |
| `builtAt` | 构建时间（RFC3339） | 实验可复现性 |
| `artifact` | 产物的 sha256 与字节数 | 校验「清单与二进制是一对」 |

Python 目标（`--target=python`）目前不扫描 Go 源码，也不生成 `capabilitiesUsed`/`pluginRefs`；`observed` 只有 `source/toolchain/builtAt/artifact`，Gate 会据此标 `unverified`。

### 7.3 扫描算法

接口约定写在 SDK 里，扫描器只认这几个形状：

```go
// 跨插件调用：目标插件名必须是字符串字面量
raw, err := sdk.Call(ctx, "storage-core", "Read", req)   // → plugin.call

// 宿主能力：按 SDK 入口函数映射到能力名
data, err := sdk.ReadFile(ctx, "plugin:data/a.txt")     // → fs.read
err = sdk.WriteFile(ctx, "plugin:data/b.txt", data)     // → fs.write
```

扫描骨架（`truss build` 的一部分）：

```
for each .go 文件（递归子目录，跳过隐藏目录与 _test.go）:
    ast.Inspect:
        若节点是 sdk 别名包的 CallExpr:
            按 capabilityFns 映射函数名 → capabilitiesUsed += 能力名
            （ReadFile/WriteFile/OpenFile/Stat/List/Call/Publish/Subscribe）
            Call 的字符串字面量目标 → pluginRefs += 插件名
```

### 7.4 已知限制

**只认字面量。** 下面这种写法扫不出来：

```go
target := pickFromConfig()             // 插件名来自配置
sdk.Call(ctx, target, "Read", req)     // AST 看不到具体值
```

后果是 `pluginRefs` 里缺这一项，于是 `declared - refs` 会把它误判成「过度声明」。
**这正是 G-005 只给 warning、不给 error 的原因**：静态分析有漏检，把漏检当错误会误伤合法插件。

同理，`capabilitiesUsed` 也只看得到通过 SDK 入口直接调用的能力；绕过 SDK 直接 `os.Open` 的代码扫不出来——但那种代码本来也过不了 WASI 编译（WASI 没有 `os` 包），所以实际影响有限。

### 7.5 第三方 exec 插件：没有 observed

第三方 exec 插件是任意语言的独立进程，没有 Go 源码可扫，也没有构建步骤。它的 `observed` 只能是 `null`。

此时 Gate 跳过 G-004 / G-005 / G-006，并把结果标为：

```json
{"ok": true, "unverified": true, "violations": []}
```

**如实标注「这几条查不了」，好过假装查过。** 覆盖第三方 exec 插件的观测需要安装期试跑记录，属于 v2 的范畴。

### 7.6 手工构造（实验阶段可用）

扫描器属于第三阶段（SDK 与 `truss build`）的工作。在那之前，实验样本里的
`observed` 可以**手工构造**——这不影响论文结论，因为论文研究的是「已知偏差时，
Gate 能否检出并修复」，而不是「扫描器有多准」。

最小示例：

```json
{
  "observed": {
    "source": "build",
    "toolchain": "go1.27.5",
    "pluginRefs": ["storage-core"],
    "capabilitiesUsed": ["fs.read"],
    "imports": ["fmt", "strings"],
    "builtAt": "2026-12-09T22:00:00+08:00",
    "artifact": {"sha256": "0000…", "size": 831712}
  }
}
```

**`source` 决定可信度**：只有 `build`（由 `truss build` 写入）会被当作可信来源；
省略或 `self-reported` 时 Gate 仍然执行 G-004/5/6，但结果会标 `unverified`——
统计结论照样能用，只是要明确标注「数据是手工构造的」。
实验阶段手工构造 `observed` 时请写 `"source": "self-reported"`，不要写 `build`。

## 8. 构建源 `plugin.json`（`truss build` 的输入）

源码目录里的 `plugin.json` 是**作者写的构建源清单**，不是成品包里的 `manifest.json`：
没有 `apiVersion` / `declared` / `observed` 分层，由 `truss build --target=python|wasm|exec`
读取并生成真正的 `manifest.json`。字段按 `pluginMeta` 严格解码（未知字段会报
`json: unknown field ...`）。

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `name` | string | 是 | 插件名 |
| `version` | string | 是 | 插件版本；同一 `publisher/name@version` 重装会被 M-016 拒绝（见 `plugin install --replace`） |
| `publisher` | string | 建议 | 发布者；多发布者同名共存时必需 |
| `tools` | array | 工具插件需要 | 与成品 `manifest.declared.tools` 同结构（`name`/`description`/`inputSchema`/`outputSchema`/`capabilities`） |
| `dependencies` / `capabilities` | object | 否 | 与成品 `manifest.declared` 同结构 |
| `ui` | object | 否 | 插件 Web UI：`{entry, instances?, tools?}`；见 `docs/plugin-ui.md` |
| `python` | object | 否 | Python 依赖与版本约束：`{requiresPython?, dependencies?}` |
| `config` | object | 否 | 插件配置声明：`name -> {type, description?, default?, required?}` |
| `args` | array[string] | 否 | 启动参数，写入成品 `declared.runtime.args`；Python 追加在脚本名之后，exec 为进程参数，wasm 为 WASI 参数 |
| `cache` / `stage` / `codename` / `environments` | — | 否 | 与成品 `manifest.declared` 对应字段同义 |
| `requiresTruss` | string | 否 | 兼容的 Truss 版本约束 |
| `metadata` | object | 否 | 作者、许可证等元数据 |
| `license` | string | 否 | 许可证标识 |

**不要写** `mode`、`sdk`、`runtime`、`observed`、`id`、`apiVersion`：它们由构建器决定或只在
成品 manifest 中出现，写进构建源会被严格解码拒绝。`mode` 来自 `--target`，`runtime`（入口
命令/健康检查）和 `observed` 由构建器写入；需要启动参数时写顶层 `args`（映射到
`declared.runtime.args`），不要写 `runtime` 对象。

最小 Python 构建源（源码目录 `my-plugin/`）：

```json
{
  "name": "memory-tools",
  "version": "0.1.0",
  "publisher": "github.com/alice",
  "tools": [
    {
      "name": "Ping",
      "description": "健康检查",
      "inputSchema": {"type": "object"},
      "outputSchema": {"type": "object"},
      "capabilities": []
    }
  ]
}
```

同目录放 `plugin.py` 作为入口，然后运行 `truss build --target=python my-plugin`。
需要启动参数时，在 `plugin.json` 顶层加 `"args": ["--flag", "value"]`；成品清单会写入
`declared.runtime.args`，Python 下等效于 `python plugin.py --flag value`。exec / wasm 目标同样
从顶层 `args` 取值，分别作为进程参数 / WASI 参数。
`truss_sdk.py` **不需要手动准备**：Python 目标会自动注入 exe 内嵌的 SDK（源码副本在仓库
`sdk/python/truss_sdk.py`，仅标准库）；只有显式自定义同目录 `truss_sdk.py` 时才会覆盖内嵌版本。
构建前请确认 `plugin.json` 是 UTF-8（PowerShell 5 的 `Set-Content -Encoding UTF8` 会写 BOM；
当前构建器会剥离 UTF-8 BOM，但仍建议用无 BOM 的 UTF-8）。
