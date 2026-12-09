# Manifest 规格（Truss Spec v1）

> 本文是 Manifest 的唯一权威定义。`internal/manifest` 的结构体、Gate 的校验规则、
> SDK 的代码生成，三者都必须与本文一致；改动先从本文改起。

## 1. 文件形态

一个插件包 = 两个文件：

```
plugin.wasm        （native）  或  <可执行文件>（external）
manifest.json      （本文定义的清单）
```

`manifest.json` 分两个顶层段：

| 段 | 谁写 | Gate 能否修改 | 语义 |
|---|---|---|---|
| `declared` | 插件作者（人或 LLM） | **能**（这就是修复对象） | 插件声称自己是什么、需要什么 |
| `observed` | 构建工具（`truss build`） | **不能**（只读证据） | 构建时实际观测到的事实 |

`observed` 可以缺省（例如 external 插件没有构建步骤），此时 Gate 只能做声明侧校验，
并在诊断中标 `unverified`。

**为什么合在一个文件而不是拆两个**：配对完整性。拆文件会出现「wasm 是新的、
build.json 是旧的」这种无法自检的状态；合在一个文件里，二者永远同源。

## 2. 完整示例

```jsonc
{
  "apiVersion": "truss/v1",

  "declared": {
    "name": "text-tools",
    "version": "0.1.0",
    "mode": "native",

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

### 4.1 结构规则（`internal/manifest` 负责）

| ID | 规则 | 可修复 |
|---|---|---|
| `M-001` | `apiVersion` 必须是 `truss/v1` | 否 |
| `M-002` | `name` 非空，只含 `[a-z0-9-]` | 否 |
| `M-003` | `version` 是合法三段版本号 | 否 |
| `M-004` | `mode` ∈ {`native`, `external`} | 否 |
| `M-005` | native 必须有 `runtime.entry`；external 必须有 `runtime.command` | 否 |
| `M-006` | 工具名在插件内唯一 | 否 |
| `M-007` | 每个工具的 `inputSchema` / `outputSchema` 必须是合法 JSON Schema | 否 |
| `M-008` | `tools[].capabilities` ⊆ `declared.capabilities.provides` | 是（改声明） |
| `M-009` | `declared.capabilities.requires` 中不得出现空串 | 是（删除） |
| `M-010` | 依赖名不得与本插件同名 | 是（删边） |
| `M-011` | `versionRange` 语法合法 | 是（改版本） |

### 4.2 图规则（`internal/gate` 负责）

| ID | 规则 | 可修复 |
|---|---|---|
| `G-001` | 依赖图无环 | 是（删边） |
| `G-002` | 依赖指向的插件存在（无幻影节点） | 是（删边 / 补装） |
| `G-003` | 版本范围可被目标版本满足 | 是（改版本） |
| `G-004` | `observed.pluginRefs` ⊆ 声明的依赖（发现欠声明） | 是（加边） |
| `G-005` | 声明的依赖 ⊆ `observed.pluginRefs`（发现过度声明） | 是（删边） |
| `G-006` | `observed.capabilitiesUsed` ⊆ `requires` ∪ `provides` | 是（加能力） |

`G-004` 与 `G-005` 就是「隐藏依赖」与「过度声明」的落点。两者都只在 `observed`
存在时才有意义；缺失时 Gate 跳过并在结果里标 `unverified`。

## 5. 能力鉴权模型

`declared.capabilities` 不是装饰，是**运行时强制的白名单**：

- `requires`：本插件可以调用的宿主能力（文件、网络、其他插件）；
- `provides`：本插件对外提供的能力，供其他插件 `requires`。

触发点只有一个——**Bus 每次跨边界调用**：
把 `{调用方, 目标, 能力}` 交给鉴权表，调用方没有声明该能力就拒绝。

设计上有意做成**最小信息量**：只看「有没有声明」，不做细粒度参数校验（那是 v2 的事）。

## 6. 修复代价模型

Gate 的图编辑修复需要给每种操作定价。v1 的次序（从贵到便宜）：

```
删硬依赖边  >  删软依赖边  >  改版本  >  加边  >  加能力
```

依据：硬依赖缺失会直接导致启动失败，所以删它最冒险；加边和加能力是「补声明」，
只要目标存在，代价接近于零。

这个次序是贪心策略的核心输入，也是论文里「为什么这个问题有结构可利用」的论据。
