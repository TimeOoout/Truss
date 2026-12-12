# 04 · 文档、实验口径、测试与仓库卫生

本文件记录不属于核心逻辑、但会影响论文/答辩/维护的问题。

---

## CR-017 文档和实现的漂移

- **Severity**：P2（文档 / 契约）
- **Status**：代码与文档对照
- **Where**：[README.md](../../README.md)、[CONVENTIONS.md](../../CONVENTIONS.md)、[docs/manifest.md](../../docs/manifest.md)、[.doc/TrussProject.md](../../.doc/TrussProject.md)

### 1. README 的规则数量过期

[README.md](../../README.md#L30) 写：

> 11 条结构规则（看单个清单）+ 6 条图规则

实际代码/规格里有：

- `M-001`～`M-015`：**15 条**；
- `C-001`～`C-003`：**3 条**缓存规则；
- `G-001`～`G-006`：6 条图规则。

README 的“11”应该是加入身份字段/缓存规则之前的数字。建议改成“15 条结构规则 + 3 条缓存规则 + 6 条图规则”，或统一说“18 条结构/缓存规则”。

### 2. README 的目录结构缺 runtime

[README.md](../../README.md#L65-L75) 的结构清单只列到：

```text
cmd/truss/  internal/app/  internal/httpapi/
internal/manifest/  internal/graph/  internal/gate/  internal/repair/
```

没有 `internal/runtime`。虽然 runtime 还没有接入 app，但它已经是仓库里的真实模块，应该在结构里标注“已实现但未接入”。

### 3. “插件运行时尚未实现”与代码不完全一致

[README.md](../../README.md#L5-L6) 说“插件运行时尚未实现”。准确说法应是：

- External 子进程运行时已经有实现（[internal/runtime/exec.go](../../internal/runtime/exec.go)）；
- 但它没有接入 `app`/scheduler，Native/WASM 还没有；
- 当前产品路径不可用。

### 4. CONVENTIONS 的层次图包含不存在的层

[CONVENTIONS.md](../../CONVENTIONS.md#L13-L22) 写：

```text
internal/app → internal/{gate,scheduler,bus,runtime,tray}
internal/scheduler → ...
```

但仓库里没有 `internal/scheduler`、`internal/bus`、`internal/tray`；`app` 目前只 import `httpapi`。这不是错误，是路线图与现状混在一张图里。建议标“已实现/计划中”，避免新读者以为这些层已经存在。

另外，[CONVENTIONS.md](../../CONVENTIONS.md#L48) 说“接口只在有第二个实现时引入”，但 `Runtime` 接口当前只有 `Exec` 一个实现；设计上是为了 Native 预留，建议在注释里说明这是“已计划第二个实现”，否则与约定有张力。

### 5. `docs/manifest.md` 的规格/实现缺口

| 语义 | 文档 | 代码 |
|---|---|---|
| 依赖 `id` 强约束 | [§4.1.1](../../docs/manifest.md#L143-L155) 说可选 `id`，同时给了就必须匹配 | `Dependency` 没有 `id` 字段 |
| `requiresTruss` | 最低框架版本 | 只校验三段版本号，不比较宿主版本 |
| `publisher` 小写比较 | 大小写不敏感、统一小写 | 只有正则，没有 normalize/compare |
| `observed.artifact.sha256` | 构建期计算、可信 | 没有格式校验，也没有和实际产物比对 |
| `observed.builtAt` | RFC3339 | 没有格式校验 |
| `health.type/tool` | call/tcp/none | M-005 不校验；Runtime 固定 HTTP `/health` |
| `provides` | 能力声明 | 不校验空串/重复 |
| 依赖列表 | hard/soft | 不校验同名重复、hard/soft 同名冲突 |
| `M-011` | 只管 `versionRange` | 同时承担 `onFailure` 枚举错误 |
| `G-005` | 可修复（删边） | warning，且不自动修；静态分析有漏检 |

这些要么补实现，要么标“保留/未实现”。否则 LLM 按文档生成、Gate 按代码校验，双方会对不上。

### 6. `.doc/TrussProject.md` 已过时

`.doc/` 被 `.gitignore` 忽略，是申报书/项目书，不是仓库契约。但里面仍有：

- “演示前端 Gin 托管、`-tags demo`”（实际是标准库 + `go:embed`，无 build tag）；
- “第一版两种模式都实现”（实际只有 External 运行时实现，未接入）；
- `/v1/plugins`、`/v1/invoke`、`/v1/events` 等未实现端点。

如果论文/答辩要引用，需要单独同步；不要让它和 README/docs 形成三套说法。

---

## CR-018 实验统计口径有一个潜在错误

- **Severity**：P2（论文严谨性）
- **Status**：代码阅读 + 当前 seed 数值验证
- **Where**：[internal/repair/search_test.go](../../internal/repair/search_test.go#L121-L166)、[internal/repair/ablation_test.go](../../internal/repair/ablation_test.go#L33-L43)、[docs/repair-eval.md](../../docs/repair-eval.md#L25-L37)

### 1. `TestOptimalIsLowerBound` 的均值分母不一致

代码：

```go
comparable++
sumGreedy += g.Plan.Total

if !g.Plan.Feasible() {
    greedyGap++
    continue
}

sumImproved += im.Plan.Total
sumOptimal += opt.Plan.Total

t.Logf("可比样本 %d 组：贪心均值 %.2f，局部搜索均值 %.2f，最优均值 %.2f",
    comparable,
    float64(sumGreedy)/float64(comparable),
    float64(sumImproved)/float64(comparable),
    float64(sumOptimal)/float64(comparable))
```

`sumImproved` / `sumOptimal` 只在贪心可行时累加，但分母是包含贪心不可行样本的 `comparable`。如果 `greedyGap > 0`，局部搜索/最优的均值会被低估。

当前 seed 7 的 `greedyGap=0`，所以输出看起来没问题：

```text
可比样本 192 组：贪心均值 5.78，局部搜索均值 5.72，最优均值 5.72
```

但这是一个潜在错误，换 seed/样本就可能暴露。建议：

- 用“三者都可行”的交集做分母（和 ablation 一样），或分别报告三个均值；
- 输出 `greedyGap` 和对应样本数；
- 把均值计算抽成一个 helper，避免两处口径不一致。

### 2. Ablation 有 10 组被静默剔除

[ablation_test.go](../../internal/repair/ablation_test.go#L33-L43) 循环 200 次：

```go
opt, ok, computed := Optimal(ms, cfg, 8)
if !computed {
    skipped++
    continue
}
```

`skipped` 只自增，没有输出；最终 `rows` 是 190 组。`docs/repair-eval.md` 只写“样本 190 组”，没有写“从 200 次生成中剔除 10 次，原因是 Optimal 状态上限”。

这不是代码 bug，但会影响论文口径：

- 被剔除的样本可能更大/更复杂，存在选择偏差；
- 读者会以为样本就是 190，不知道有 10 组被排除；
- 和文档自己强调的“交集口径”原则不一致。

建议：

- `t.Logf` 输出 `skipped`；
- 文档写“200 次生成，10 次因状态上限未计入，剩余 190”；
- 如果可能，对这 10 组单独报告“无法求最优”的比例；
- 或者在 eval 构建里提高 `maxOptimalStates`/改进 Optimal，减少剔除。

### 3. `TestImproveNotWorse` 的“贪心”带前瞻

[TestImproveNotWorse](../../internal/repair/search_test.go#L63-L84) 调用的是 `Repair`（默认带 lookahead），不是 `NoLookahead:true` 的纯贪心。测试名/注释里的“贪心”容易和 ablation 的“纯贪心”混淆。建议改名为 `TestImproveNotWorseThanGreedyWithLookahead`，或在注释里写清楚。

---

## CR-019 测试缺口与覆盖率

- **Severity**：P2（质量）
- **Status**：`go test -cover`
- **Where**：全仓库

### 覆盖率现状

| 包 | 覆盖率 |
|---|---|
| `internal/gate` | 85.4% |
| `internal/graph` | 81.4% |
| `internal/httpapi` | 76.2% |
| `internal/manifest` | 64.2% |
| `internal/repair` | 85.6% |
| `internal/runtime` | 71.2% |
| `internal/app` | **0%** |
| `cmd/truss` | **0%** |

算法层覆盖率不错，但 `manifest` 和 `runtime` 偏低，`app` 完全没测。

### 建议补的用例

**manifest**
- M-001～M-011 的正常/异常表驱动用例（目前大量规则没有直接测试）；
- `Parse` 的尾随内容、未知字段、`null`；
- `ParseVersion` 的 `+1.2.3`、外层空白、超大数字；
- `M-007` 的 `{}`、`true`、`false`、`{"type":null}`；
- `observed` 字段格式（如果决定校验）。

**gate/graph**
- 复杂 SCC：多个分量、交叉边、自环+其他环；
- 软/硬同名边、重复依赖；
- 空图、单节点、幻影与环混合；
- nil manifest、重复 manifest。

**repair**
- `budget=0`、重复/`null`；
- 结构规则可修复性（按 D2 定）；
- `Op.Fixes`、hard/soft 同名 `change-version`；
- `Improve` 的 forbidden 在两步解中的行为；
- 非 canonical 版本（`+1.2.3`）。

**httpapi**
- `/healthz`、`/v1/plugins`、根路径演示页；
- 未知字段、尾随 JSON、超大 body；
- `null`/重复 manifest；
- `unverified` 透传；
- 非 `POST` 方法/404。

**runtime**
- 重启 panic；
- Health 只 accept 不响应；
- 超大响应/超长 stdout；
- Stop 与 Start 并发；
- 启动失败/进程提前退出。

**app/cmd**
- 监听失败；
- `ctx` 取消后的优雅关闭；
- 默认监听地址（配合 CR-021）。

### Fuzz

建议至少对以下入口加 `Fuzz`：

- `manifest.Parse`（JSON 输入是 LLM 生成物）；
- `manifest.ParseRange` / `ParseVersion`；
- HTTP 请求体解码（nil/重复/未知字段）。

这些测试不需要外部依赖，适合放在现有包内。

---

## CR-020 仓库卫生：脚本、环境、CI

- **Severity**：P2（工程）
- **Status**：代码阅读
- **Where**：[.scripts/format_docx.py](../../.scripts/format_docx.py#L14-L15)、[env.ps1](../../env.ps1)、仓库根目录

### 1. 申报书脚本被 git 跟踪，且含本机绝对路径

`scripts/` 下 5 个 Python 脚本是申报书排版工具，不是 Truss 核心：

- 含本机绝对路径、个人目录名、个人文档路径；
- `.doc/` 被 `.gitignore` 忽略，脚本却指向 `.doc/`；
- 换一台机器无法直接运行。

建议：

- 移到独立仓库/本地工具目录；
- 或改成命令行参数（`--input/--output`），不写死路径；
- 至少不要把个人路径提交到公开仓库。

### 2. `env.ps1` 在默认 ExecutionPolicy 下不能直接执行

README 的“怎么用”没有提到 PowerShell 执行策略。实际在默认策略下 `. .\env.ps1` 会报：

```text
running scripts is disabled on this system
```

建议在 README 或脚本注释里补：

```powershell
Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass
. .\env.ps1
```

### 3. 没有 CI、没有 LICENSE

- 没有 `.github/workflows`，`go vet` / `go test` / eval / 构建都没有自动化；
- README 写“License 待定（计划 MIT）”，但仓库没有 `LICENSE` 文件；
- 公开前建议补 CI（至少 vet + test + build）和 LICENSE。

### 4. 构建产物

`bin/` 下已有 `a.exe`、`truss.exe`、`Truss_Debug.exe` 等产物，被 `.gitignore` 忽略；不影响仓库，但演示/答辩时注意不要误用旧构建。`.cache/review/` 是本次评审的临时构建目录，未跟踪。

### 5. `.codereview/` 本身

`.codereview/` 是本次评审新增的（根 `README.md` + `2026-12-11/`），未跟踪。上一个会话可以直接读，也可以由你决定是否提交/忽略。
