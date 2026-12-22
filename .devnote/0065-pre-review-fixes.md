# 0065 · 预审 findings 修复（CR 由另一会话开启）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0065",
  "title": "预审 findings 修复（CR 由另一会话开启）",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 版本保持 `v2.1.1-alpha`

本会话原本误开了 v2 第二轮 CR（版本切到 beta.1、新增 `.codereview/2026-12-18-02/`）；已按用户要求撤销（`c919b80` revert；版本回 `v2.1.1-alpha`，CR 索引/台账恢复，**本轮 CR 留给另一会话开启**）。下面是据此前 findings 做的修复：

- **CR-111（wasm 超时读 goroutine）**：`Wasm.Call` 超时/ctx 取消时 `setFailed()` + `shutdown`（关闭管道，旧读回合并使后续调用显式失败），避免两个 goroutine 并发读同一 `bufio.Reader`。
- **CR-112（Windows Store python alias）**：`runtime.PythonOnPath` 对 LookPath 命中的 `python3/python` 实际试跑 `-c "import sys; sys.exit(0)"`（3s 超时）；失败跳过，让 app 继续走托管 toolchain/自动下载。`TestPythonRuntimeCall` 的 PATH 查找也改用 `PythonOnPath`。
- **CR-113（embeddable 无 venv）**：**部分接受/未完全修**——仍是已知限制（声明 dependencies 需要完整 Python + TRUSS_PYTHON）；本轮不伪装解决；venv 路径已在文档/sdk-capabilities 注明。
- **CR-114（E2E 脚本被忽略）**：6 个 E2E 脚本移到仓库 `tests/e2e/`（含 README，动态 ROOT；`TRUSS_TEST_BIN`/`TRUSS_TEST_GO`，模板 E2E 不再依赖 dummy repocheck），不再是 gitignore 的 `.scripts/`；仍为手工脚本，不随 `go test` 自动跑。
- **CR-115（默认模板 doc-sync 专属）**：默认 dev-workflow 模板改为 `check → fix → test`（移除 Truss 专属 `doc-sync` 节点），README/docs/project-templates.md 同步；模板 E2E 在**普通 Go module** 上重跑通过（runId `20261218-151231-5355`，check/fix/test 全 ok，bad.go 被 gofmt）。
- **CR-116（过期注释/头）**：`internal/runtime/wasm.go`、`sdk/serve_wasip1.go` 头注释改为已支持 ReadFile/WriteFile/Stat/List/Call/事件总线/DataDir，文件头改 `v2.1.1-alpha`。
- **CR-117（dist 未刷新/脚本忽略）**：新增 tracker `tools/build_template_dist.py`（portable，含 dev-workflow+minimal 模板与 docs/project-templates.md）；刷新 `dist/v2.1.1-alpha(.zip)`（zip 4,927,622 B）。
- **CR-118（venv 失败删旧）**：**部分修**——新 venv 先建在 `<venv>.new`，pip/pip check 成功后用 rename 切换并恢复/保留旧环境（`.old`）；eager 准备（load 时）仍未改，留后续。

全量 **349 pass（274 顶层 + 75 子测试，1 skip）**，release 12,212,224 B。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
