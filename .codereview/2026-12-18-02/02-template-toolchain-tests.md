# 本轮 findings（二）：模板 / toolchain / 测试资产

## CR-114（P2）关键 E2E 脚本在 gitignore 的 `.scripts/`，库内不可重复回归

- **位置**：`.gitignore:27`（`/.scripts/`）；`.scripts/e2e_wasm_smoke.py`、`e2e_python_smoke.py`、`e2e_python_build_smoke.py`、
  `e2e_python_default_toolchain.py`、`e2e_python_venv.py`、`e2e_template_workflow.py`。
- **现象**：新增链路（wasm CLI build→install→run、Python build/install/run、Python toolchain 下载、venv、模板 workflow）
  的 E2E 只存在于本地忽略目录；`go test ./...` 中唯一真正启动 wasm 的测试是 runtime 层的
  `TestWasmRuntimeEcho`（不含 CLI/registry/workflow）；Python 真宿主 E2E、venv E2E、模板 E2E 都不在自动测试里。
  后续改动/新机器 clone 后无回归保护；本轮验证只能靠人工记忆。
- **另**：`TRUSS_UV` 的 uv 路径、Python Call/事件总线 E2E 未覆盖。
- **建议**：把至少 3 条冒烟脚本移到仓库测试目录（或 `cmd/truss`/app 的 Go integration test，按环境 skip），
  并在 README/测试说明里给出运行命令。

## CR-115（P2）默认 dev-workflow 模板在普通 Go 项目上会失败

- **位置**：`cmd/truss/templates/dev-workflow/truss.project/workflow.dag.json` 有 `doc-sync`；
  `internal/app/workflow.go:170-173` 的 `doc-sync` builtin 固定跑 `go test ./internal/repocheck`（Truss 自己的 repocheck）。
- **现象**：`truss project init` 在任意普通 Go 项目生成默认模板后，`project/run` 的 `doc-sync` 会因没有
  `internal/repocheck` 包/测试而失败。我的模板 E2E 必须人为创建一个空的 `internal/repocheck` 测试才跑通；
  模板 README 只写“可按需替换/删除该节点”，默认路径仍是开箱失败。
- **建议**：默认模板不要把 Truss 专属 builtin 作为无条件节点；或在模板里去掉 doc-sync，
  把 Truss 自举项目单独保留一条 dev-workflow 配置；或给 doc-sync 提供项目内可配置目标。

## CR-116（P3）wasm/python 文件头与注释在能力补齐后过期

- **位置**：`internal/runtime/wasm.go:4-6` 仍写“第一版只支持工具调用… ReadFile/Call/事件总线…不可用”；
  `sdk/serve_wasip1.go:14` 仍写“Call/事件总线/DataDir 暂不支持”；两者实际已支持 ReadFile/WriteFile/Stat/List/Call/事件总线/DataDir。
  多份新改文件头仍是 `v2.1.0-alpha`（如 `wasm.go`、`serve_wasip1.go`），与 §0.1 的“最后实质编辑版本”规则不符（当前 v2.1.1-alpha→beta.1）。
- **建议**：修实际能力时同步头注释；新编辑文件按当时版本更新文件头。

## CR-117（P3）dist 分发包在模板接口改动后未刷新，且分发构建脚本不在库里

- **位置**：`dist/v2.1.1-alpha/`（gitignore）；`.scripts/build_template_dist.py`（忽略）。
- **现象**：`dist/v2.1.1-alpha.zip` 是在模板接口（`-template`/minimal）之前构建的（旧 truss.exe）；
  刷新时 Python 的 rmtree 被沙箱拒绝；脚本本身也不入库；dist 版本号仍旧且非正式 release 命名。
- **建议**：把 dist 构建脚本迁移到仓库（如 `.scripts` 之外的工具或 cmd），修权限/覆盖逻辑；
  在分发说明写清如何重建；不要把旧 dist 当验收证据。

## CR-118（P3）venv 准备是 eager 的，且重建前先删旧 venv（失败无回滚）

- **位置**：`internal/app/python_venv.go`（`preparePythonRuntime`）被 `stack` factory 调用于 `scheduler.New`
  （`internal/app/stack.go`），即 stack.load/每次 install/卸载重载时对所有 Python 插件执行；
  先 `os.RemoveAll(venvDir)`，pip 失败/网络失败会丢掉旧可用 venv。
- **建议**：按需在 `Open` 时准备/校验；或保留旧 venv 到新安装成功后再替换（类似临时目录 + rename）；
  至少在失败时不要删除已有可用环境。

---

## 证据

- `gofmt -l cmd internal twc sdk`：clean；`go vet ./...`：exit 0。
- `go test -count=1 ./...`（`TRUSS_PYTHON` 指向完整 Python 3.12.14）：349 pass（274 顶层 + 75 子测试），1 skip。
- 基准 HEAD：`3e59cd2`；评审开始工作区干净。
- 本地 E2E：0062 模板 workflow（含 dummy repocheck）、0058 默认 toolchain（PATH 去 WindowsApps）、0054 wasm CLI 等
  已记录在 `.devnote`；`TestPythonRuntimeCall` 在未设 `TRUSS_PYTHON` 时复现 Microsoft Store alias 报错。
