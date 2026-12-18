# 04 · 第七轮 CR 证据

本文件记录第七轮 CR（v2 第二轮）的基线、命令、探针输出、清理与未做项。评审阶段**未修改生产代码**；所有临时探针已删除。

---

## 1. 基线

```text
commit                 4201645  fix: 预审 findings——wasm 超时失效、PATH python 验证、E2E 入 tests/e2e、
                                 默认模板移除 doc-sync、注释/版本、dist 脚本、venv 原子替换
上一轮验收基线          553f6a6  （v2.0.3-beta；之后 122 文件 +6293 −70）
工作区                  干净（评审开始时）
go version              go1.27.5 windows/amd64
评审版本                v2.1.1-alpha → v2.1.1-beta.1（进入 v2 第二轮 CR）
```

环境：`ExecutionPolicy` 禁止 `.ps1`，每条命令显式设 `GOROOT/GOCACHE/GOTMPDIR/GOPATH/GOMODCACHE/GOENV/GOFLAGS/CGO_ENABLED`，用 `.goSDK/go1.27.5`。

---

## 2. 静态检查、测试与构建

| 项 | 结果 |
|---|---|
| `go vet ./...` | exit 0 |
| `gofmt -l cmd internal twc sdk tests tools` | 无输出 |
| `go test ./... -count=1 -v` | **348 PASS（273 顶层 + 75 子测试），2 SKIP，0 FAIL** |
| `go test ./internal/repocheck` | ok（6/6 通过） |
| `go build -trimpath -ldflags "-s -w" -o .temp/truss-cr7.exe ./cmd/truss` | **12,212,224 B**（与 ROADMAP / dist 一致） |

两个 skip：

```text
--- SKIP: TestSymlinkEscapeRejected     （本机无符号链接权限，同 v1）
--- SKIP: TestPythonRuntimeCall          （本机 PATH 的 python 是 Microsoft Store alias，无可用解释器）
```

`ROADMAP.md:10` 写 **349 pass（274 顶层 + 75 子）/ 1 skip**；本机是 **348（273 + 75）/ 2 skip**，差的就是 `TestPythonRuntimeCall` 那一条（需要一台有可用 Python 的机器）。属环境口径差，不是回归；本轮未改 ROADMAP 基线数字。

---

## 3. 探针与复现（分片汇总，全部已删除）

| 编号 | 探针/方法 | 输出（摘） | 对应 |
|---|---|---|---|
| 1 | cr-wasm：wasm 内死循环 + `CallTimeout=150ms` | `Call` **5.151s** 才返回 `ErrTimeout`；`done` 仍开、`failed=true` | CR-120 |
| 2 | cr-hygiene：wasm 忙等 `1<<35` + `CallTimeout=300ms` | `Call` **5.30s** 返回；后续调用立即 `ErrNotRestartable` | CR-120 |
| 3 | cr-wasm：wasm ready 后不读 stdin，`CallTimeout=150ms` | Call **>700ms 不返回**；加 `Stop` 版本 **>120s** 超时 | CR-121 |
| 4 | cr-wasm / pc-bus：wasm 工具 `Subscribe("t")` 后 `Publish("t")` | `sched.Call` 等 **5s 仍未返回**；模拟同一链路（150ms 超时 >700ms） | CR-119 |
| 5 | cr-wasm：wasm 自报 `args.depth="1"` | 宿主采信，`MaxPluginCallDepth=3` 未生效（代码+探针） | CR-125 |
| 6 | cr-pcall-bus：`CallDependency(ctx,"b","a","__truss_event",…)` | 成功，`a` 收到该方法 | CR-123 |
| 7 | cr-pcall-bus：订阅 → 升级到不声明 `bus.subscribe` 的版本 → 发布 | 仍投给该插件 | CR-124 |
| 8 | cr-wasm / 代码：`stack.go:211-233` 无任何 `lg`/`deps.log` 调用 | 审计缺失（对照 httpapi 路径有） | CR-122 |
| 9 | cr-python：`pip 26.2.1` + `dependencies:["wheel","--no-index"]` | pip 接受 `--no-index` 行，venv 重建成功 | CR-134 |
| 10 | cr-python：`TRUSS_PYTHON=python`（非绝对） | `Exec.Start` 拼成 `<pluginDir>\python` → 找不到 | CR-129 |
| 11 | cr-python：PATH 上坏 exe 在前、好 python 在后 | `PythonOnPath` 报错（只取每名首个）；本机 `py -3`=3.14.0 可用但 app 不用 | CR-129 |
| 12 | cr-python：Python 3.12.14 + 本地 wheel 实跑 venv | 建 17.0s、stamp 复用 2.15s、换 deps 重建成功、`.old` 清理 | CR-130 正常路径成立 |
| 13 | cr-templates：硬链 `link.go` → 外部文件 → `runGoFmtFix` | `changed:["link.go"]`，**外部文件被改写** | CR-131 |
| 14 | cr-templates：`café` 目录 `project init` | 写 2 文件后 rc=1 报 P-002；残留；再跑被拒 | CR-132 |
| 15 | cr-templates：`-templates-dir root -template ../outside` | 加载成功（id=outside）；`-list` 重复两行 | CR-135 |
| 16 | cr-templates：`{{name}}` 注入（引号/反斜杠/换行/`{{`） | 清洗成 `a-b-c-d--x`，无 JSON 注入 | 已核实 |
| 17 | cr-hygiene：`git ls-files \| grep pycache` | 6 个 `.pyc` 被跟踪 | CR-138 |
| 18 | cr-hygiene：`e2e_template_workflow.py` 实跑 | PASS（runId `20261218-152400-0719`，check/fix/test 全 ok）；但 L76 断言永不命中 | CR-141 |
| 19 | cr-hygiene：`tools/build_template_dist.py` 产出 | zip 4,927,622 B；缺 `LICENSES/` | CR-133 |
| 20 | 主审：`Select-String` 过期文档/头（见 03 表） | 多处命中 | CR-137 |

> 分片各自建过 `zz_probe_*`（`internal/runtime`、`internal/app`、`internal/httpapi` 等），均已在收尾时删除；`git status --short` 为空。

---

## 4. 未做 / 局限

- `-race`：Windows + `CGO_ENABLED=0` 无 gcc，未跑。
- 真实 `go test` 中 wasm/Python 的联网/真实安装：本机无可用 Python 解释器；venv 实测由 cr-python 分片用本机 Python 3.12.14 + 本地 wheel 完成（不联网），其余 Python E2E 未跑。
- wasm CLI build→install→run 的 E2E 本轮未重跑（上一轮 devnote 0054/0062 有记录）。
- Linux/macOS 实机、浏览器交互未做。

---

## 5. 编号说明

- 本轮 findings 从 **CR-119** 起（上轮台账最大 CR-110）。
- **CR-111～CR-118 留空**：`1c1b8f8` 曾误开 CR 轮次并写入这些编号，随后被 `c919b80` revert（台账/索引恢复），但 `.devnote/0065-pre-review-fixes.md` 仍按这些编号记录预审修复。按「编号不复用、撤销留空号」处理，已在 `.codereview/bugs/2026-12-18.md` 顶部注明；本轮的 CR-119 起与之无冲突。
