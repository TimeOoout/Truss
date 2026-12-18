# 03 · 模板、workflow fix、仓库卫生与文档

> 对应评审：[README.md](README.md) · 版本 `v2.1.1-beta.1` · 基线 `4201645`
> 来源：cr-templates 与 cr-hygiene 两个分片 + 主审复核。

---

## CR-131

**`fix` builtin 只按 `.go` 后缀收文件，不检普通文件/链接：硬链接/符号链接会把项目外文件交给 `gofmt -w`**

- **严重度**：P2
- **位置**：[internal/app/workflow.go:189-201](../../internal/app/workflow.go#L189-L201)、[:236](../../internal/app/workflow.go#L236)、[cmd/truss/project_init.go:70-78](../../cmd/truss/project_init.go#L70-L78)

### 现象

`runGoFmtFix` 的 `filepath.WalkDir` 只判断 `d.IsDir()`（跳过隐藏/vendor/node_modules）与 `strings.HasSuffix(d.Name(), ".go")`，**不检查 `d.Type().IsRegular()`**，然后把收集到的 `files` 直接 `gofmt -w`。`gofmt -w` 用 `os.OpenFile` 跟随链接：一个指向项目外的符号链接（或硬链接——`IsRegular` 也会判真）能让 gofmt 改写项目根之外的文件。`project init -force` 的 `os.WriteFile(target, …)` 同样跟随已存在的符号链接。

### 证据

- cr-templates 分片探针（硬链）：在 root 下放 `link.go` 硬链接到外部文件 → `runGoFmtFix` 返回 `changed:["link.go"]`，**外部文件内容被改写**；本机无 symlink 权限，符号链接未实测（gofmt 源码 `OpenFile` 会跟随）。
- 代码：`workflow.go:199-201` 无 `IsRegular`；`project_init.go:77` 直接 WriteFile。

### 建议

- 收集前 `Lstat`：只收 `Mode().IsRegular()`（硬链接仍是 regular，需要额外用 `os.SameFile`/`filepath.EvalSymlinks` 检查真实路径仍在 root 内）；
- 写前再 `Lstat` 目标、拒绝 reparse point（Windows junction/symlink 用已有的 `reparse_windows.go` 同一套判断）；或写临时文件 + rename 替换；
- `init -force` 写目标前同样拒绝链接。

---

## CR-132

**`project init` 的项目名清洗保留非 ASCII：P-002 只收 ASCII → 写完文件后校验失败、留下半成品**

- **严重度**：P2
- **位置**：[cmd/truss/project_init.go:105-119](../../cmd/truss/project_init.go#L105-L119)、[twc/project/project.go:142](../../twc/project/project.go#L142)

### 现象

`templateProjectName` 用 `unicode.IsLower(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '.'` 保留字符，**不是 ASCII 限定**：目录名 `café` 得到 `café` 作为项目名。而 `twc/project` 的 `nameRE = ^[a-z0-9][a-z0-9._-]*$` 只接受 ASCII——init 先把 `truss.project/project.json` 与 `workflow.dag.json` 写完（70-81），再 `CheckProjectDir` 报 P-002 失败并返回 1。文件已留在磁盘上；由于 `truss.project` 已存在，**不带 `-force` 重试会被拒**。

### 证据

cr-templates 分片探针：`café` 目录 `project init` → 写入 2 文件后 rc=1 报 P-002；残留、重试被拒。

### 建议

- `templateProjectName` 照 `nameRE` 收窄为 `[a-z0-9._-]`（其余字符替换为 `-`），非 ASCII 字母也变成 `-`；补表驱动用例（含中文、`café`、全符号）；
- 或者在写文件前先离线校验候选名，不合法直接报错不落盘。

---

## CR-133

**dist zip 不含 `LICENSES/`：wazero / x/sys 的许可正文缺失，`THIRD_PARTY_NOTICES.md` 却引用了它**

- **严重度**：P2
- **位置**：[tools/build_template_dist.py:18-20](../../tools/build_template_dist.py#L18-L20)、[THIRD_PARTY_NOTICES.md:10-11](../../THIRD_PARTY_NOTICES.md#L10-L11)

### 现象

分发包脚本只拷 `LICENSE`、`NOTICE`、`THIRD_PARTY_NOTICES.md`、`docs/project-templates.md`、两个模板与 `truss.exe`；**没有 `LICENSES/`**（`wazero-LICENSE.txt`、`golang-x-sys-LICENSE.txt`）。而包内 `THIRD_PARTY_NOTICES.md` 指向 `LICENSES/…` 的正文。Apache-2.0 的分发要求附带第三方许可文本；照此包对外分发不合规。

### 建议

- 脚本递归复制 `LICENSES/` 到 `out/LICENSES/`（并在 zip 里保留相对路径）；
- 脚本目前只认 `bin/truss.exe` + 版本默认 `v2.1.1-alpha`、`tools` 无入口说明；至少把默认版本从版本文件/参数取值并注明只能 Windows 生成；
- 补一条「zip 必须含 LICENSES/」的检查。

---

## CR-135

**`loadProjectTemplate`：外部模板根 `Join(root, spec)` 无校验（`../outside` 可加载）；`-list` 不去重**

- **严重度**：P3
- **位置**：[cmd/truss/project_templates.go:83-89](../../cmd/truss/project_templates.go#L83-L89)、[:92-109](../../cmd/truss/project_templates.go#L92-L109)、[cmd/truss/project_init.go:31-39](../../cmd/truss/project_init.go#L31-L39)

### 现象

`-templates-dir <root> -template ../outside` 直接 `filepath.Join(root, spec)`，没做 `Rel`/分隔符检查 → 能加载根外的目录（与 `docs/project-templates.md` 描述的「根下每个子目录是一套模板」不符）。`templateNames` 把内置名与外部根的子目录名直接合并、**不去重**（外部根有同名 `dev-workflow` 时会打印两行且都按内置描述），`-list` 也不验证是否含 `project.json`/`workflow.dag.json`。

### 建议

根模式下 `spec` 只允许单层名字（拒 `/`、`\`、`..`、盘符），并用 `filepath.Rel` 确认结果在 root 内；list 去重并对冲突标注；只列出像模板的目录。

---

## CR-136

**`gofmt -l` 用 `Output()` 丢 stderr：语法错只报 `exit status 2`，无文件名/原因**

- **严重度**：P3
- **位置**：[internal/app/workflow.go:220-224](../../internal/app/workflow.go#L220-L224)

### 现象

`out, lerr := exec.CommandContext(ctx, gofmt, args...).Output()` —— 非零退出时错误只有 `exit status 2`，stderr（gofmt 的错误信息带文件名）被丢弃。并且一旦收集到的任一 `.go` 文件语法错误，整个 fix 就在 `-l` 阶段中止，连可格式化的其它文件都不处理；项目里 `testdata` 的故意坏 `.go` 也会命中。

### 建议

用 `CombinedOutput`（或 `*exec.ExitError.Stderr`）把错误输出拼进 error；考虑跳过 `testdata`；逐文件处理或按 `gofmt -l` 的退出码分别处理。

---

## CR-137

**过期文档与文件头（本轮大改之后）**

- **严重度**：P3
- **位置/内容**：

| 位置 | 仍写着 | 实际 |
|---|---|---|
| [sdk/capability_wasip1.go:10](../../sdk/capability_wasip1.go#L10) | 「wasm 第一版只桥接 fs.read/fs.write；Call / 事件总线 / DataDir 仍是显式不支持」 | 同文件 135-205 行已实现 Call / Publish / Subscribe / DataDir；文件头还是 `v2.1.0-alpha` |
| [docs/architecture.md:14](../../docs/architecture.md#L14)、[:43](../../docs/architecture.md#L43)、[:258](../../docs/architecture.md#L258)、[:262](../../docs/architecture.md#L262) | 「工作区 / 项目运行 / 跨插件调用仍是规划」；「wasm（M10，未实现）」；「wasm 能力/FS 未支持」；「pluginRefs 构建期不可得（SDK 无跨插件调用）」 | 均已部分/全部落地（sdk.Call、wasm 能力桥） |
| [README.md:3](../../README.md#L3)、[:54](../../README.md#L54) | 对应版本 / 现在能做什么（**v2.0.0-alpha**） | 当前 `v2.1.1-alpha`（本轮 `v2.1.1-beta.1`） |
| [ROADMAP.md:218](../../ROADMAP.md#L218)、[:330](../../ROADMAP.md#L330) | 模板级 E2E 写 check→fix→**doc-sync** | `4201645` 已把默认模板改成 check→fix→test |
| [ROADMAP.md:261](../../ROADMAP.md#L261) | 「`pluginRefs` 证据缺失：**SDK 无跨插件调用 API**」 | `sdk.Call` 已存在（M22）；真实债是 `build` 的观测扫描未填 `PluginRefs` |
| [internal/app/python_venv.go:10](../../internal/app/python_venv.go#L10)、[internal/runtime/python_test.go:3](../../internal/runtime/python_test.go#L3) | 文件头 `v2.1.0-alpha` | `4201645` 实质改过这两个文件（venv 原子替换 / PATH 验证），按 §0.1 应更新到当时版本 `v2.1.1-alpha` |
| [cmd/truss/project_init.go:3](../../cmd/truss/project_init.go#L3)、[internal/app/workflow.go:3-6](../../internal/app/workflow.go#L3-L6)、[cmd/truss/project.go:45](../../cmd/truss/project.go#L45) | init 头仍写默认含 doc-sync；workflow 头旧 builtin 列表且 `workfow` 拼写；usage 缺 `-template/-templates-dir/-list` | 已同步的实际行为 |

> repocheck 只检查文件头存在/格式、build tag 顺序、文档头版本格式、包表/依赖表；**不检查内容是否过期**，所以这些都没被门禁抓到。

### 建议

按上表逐条改文案；改完把文件头升到实际编辑的版本（不批量改没动过的文件）。

---

## CR-138

**6 个 `.pyc` 被 git 跟踪；`.gitignore` 没有 `__pycache__/` 与 `*.pyc`**

- **严重度**：P3
- **位置**：[.gitignore](../../.gitignore)；`git ls-files`：
  `sdk/python/__pycache__/truss_sdk.cpython-312.pyc`、`tests/e2e/__pycache__/` 下 5 个（`e2e_python_build_smoke / e2e_python_default_toolchain / e2e_python_venv / e2e_template_workflow / e2e_wasm_smoke`）

### 现象

`4201645` 把 `tests/e2e/*.py` 移入版本库时把同目录 `__pycache__/*.pyc` 一并提交（5 个），`sdk/python/__pycache__` 此前已在库里。`.gitignore` 无 Python 字节码规则。另外 `tests/e2e` 脚本是 Windows-only 未在 README 说明；默认 toolchain 脚本会写仓库的 `.truss/`；模板 E2E 会写仓库 `runs/`；`e2e_template_workflow.py:76` 的 `'"builtin": "fix"' in out` 断言响应里不会有该字符串，永不命中（见 CR-141）。

### 建议

`git rm --cached` 6 个 `.pyc`，`.gitignore` 加 `__pycache__/`、`*.pyc`；`tests/e2e/README.md` 补平台要求与副作用说明；脚本改用临时目录。

---

## CR-139

**`busPublish` 的任何错误都回 403 并记 `bus.publish.denied`；部分投递后仍继续投给其他订阅者**

- **严重度**：P3
- **位置**：[internal/httpapi/bus.go:50-53](../../internal/httpapi/bus.go#L50-L53)、[internal/app/bus.go:66-74](../../internal/app/bus.go#L66-L74)

### 现象

`deps.BusPublish` 返回的错误（含「某订阅者投递失败」——其他订阅者已经收到事件、错误是 `errors.Join`）在 HTTP 层一律映射 403 并记 `bus.publish.denied`；上层调用方看不出「权限拒绝」还是「投递部分失败」，审计也把已发生的投递归为 denied。

### 建议

区分错误类型：`ErrDenied`/未声明能力 → 403 + denied；投递失败 → 502（或 207 部分成功）并记 `bus.publish.partial`（含成功列表）；或改成异步队列投递。

---

## CR-140

**`twc_apply`：固定文件名的 `os.WriteFile` 跟随 symlink/junction；`dir` 不限启动项目**

- **严重度**：P3
- **位置**：[internal/app/twc_apply.go:27-38](../../internal/app/twc_apply.go#L27-L38)、[:58](../../internal/app/twc_apply.go#L58)、[:101-116](../../internal/app/twc_apply.go#L101-L116)

### 现象

apply 把 `project.json` / `workflow.dag.json` / `gap-*.json` 用 `os.WriteFile` 直接写到 `dir` 下（含备份），不 `Lstat` 目标是否被换成链接；恶意仓库里的 `truss.project/project.json -> 外部文件` 会让显式 `apply=true` 覆盖项目外文件。`dir` 来自请求参数也不限定为启动项目根。需要 admin token + 显式 apply（可调性低），故 P3。

### 建议

写前用 `Lstat`/reparse-point 检查目标与父目录；用 `filepath.EvalSymlinks` 确认解析后仍在项目根内；`dir` 仅允许当前启动项目或做显式确认。

---

## CR-141

**测试缺口：`cmd/truss` 没有测试文件；fix 测试对任何错误都 `t.Skipf`；模板 E2E 的断言恒假**

- **严重度**：P3
- **位置**：`cmd/truss`（`go test ./cmd/truss` → `[no test files]`）；[internal/app/workflow_fix_test.go:28](../../internal/app/workflow_fix_test.go#L28)；[tests/e2e/e2e_template_workflow.py:76](../../tests/e2e/e2e_template_workflow.py#L76)

### 现象

- `--template`/`--templates-dir`/`-list`/外部目录/`{{name}}` 替换全部只在 `cmd/truss` 里，**没有单测**（只有手工 E2E），CR-132/CR-135 这类边界抓不到；
- `workflow_fix_test.go` 对 `gofmt != nil` 的**任何** error 都 `t.Skipf("gofmt 不可用")`，语法错误等真实问题也会被当成环境问题跳过；
- `e2e_template_workflow.py:76` `if code != 200 or '"builtin": "fix"' in out:` —— 响应里没有节点内建名，条件恒真/取决于 code；无法验证 fix 节点实际执行。

### 建议

- 把模板解析/名称清洗抽成可测函数（或 `cmd/truss` 下加 `*_test.go`），覆盖 `../`、非 ASCII、`-list` 去重；
- fix 测试只在 `errors.Is(err, exec.ErrNotFound)` 时 skip，其它失败要 `t.Fatal`；
- 修 E2E 断言（检查 `changed` 列表里的文件或 run.json 节点状态）。

---

## 已核实无问题（本分片）

- 两个内置模板在临时目录 init → `project check` 均 OK；默认 DAG = check→fix→test（无 doc-sync），与 README/docs/project-templates 一致。
- `{{name}}` 经 ASCII 化清洗：引号、反斜杠、换行、`{{` 不会注入 JSON（探针 → `a-b-c-d--x`）。
- 读模板侧只收普通文件并做 `filepath.Rel` 检查；已有 `truss.project` 无 `-force` 拒绝覆盖；`loadDirProjectTemplate` 拒非普通文件。
- `doc-sync` 只在显式节点时跑 repocheck；`go test` 各包通过。
- `dist/`、`runs/`、`shared/`、`truss.exe`、`.truss/`、`.temp/`、`.scripts/` 未跟踪且已 ignore。
- `go.mod`/`go.sum` 与 `THIRD_PARTY_NOTICES.md`/`LICENSES/` 一致（wazero v1.12.0、x/sys v0.44.0）；LICENSE Apache-2.0、NOTICE、CONTRIBUTING DCO 1.1 齐。
- `.codereview/bugs/2026-12-18.md` 的 CR-097～110 都有四段与最终状态（102/108/110 部分，其余已修）。
