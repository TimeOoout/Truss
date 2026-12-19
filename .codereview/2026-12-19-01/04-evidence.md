# 04 · 第八轮证据

本文件记录基线、执行结果、临时探针与清理状态。所有临时探针文件在评审结束后删除；未提交任何生产代码修改。

---

## 1. 基线

```powershell
git status --short      # 开始为空
git rev-parse --short HEAD   # 513051d
git diff --stat adae670..513051d
```

范围统计：

```text
adae670..513051d  65 files changed, 2013 insertions(+), 279 deletions(-)
```

基线 HEAD 为 `513051d`；上一验收基线 `adae670`（`v2.1.1-beta`）。评审版本 `v2.2.1-alpha → v2.2.1-beta.1`（只改 ROADMAP/README 当前版本引用，未改生产代码）。

---

## 2. 静态检查与测试

```powershell
go vet ./...
gofmt -l cmd internal twc sdk plugins tools
go test -json ./...
```

结果：

- `go vet ./...`：通过，exit 0；
- `gofmt`：无输出；
- `go test ./...`：**360 pass（285 顶层 + 75 子测试）+ 2 skip**，无 fail。
  - skip 1：`internal/capability.TestSymlinkEscapeRejected`（本机无创建 symlink 权限）；
  - skip 2：`internal/runtime.TestPythonRuntimeCall`（本机 PATH 无可用 Python）。
  - ROADMAP 顶部写 361 pass / 1 skip，是包含 symlink 用例的基线；本机环境差的 1 个顶层用例正是 `TestSymlinkEscapeRejected`。

---

## 3. 构建与自检

```powershell
go build -trimpath -ldflags "-s -w" -o .cache/review-v222/truss.exe ./cmd/truss
# size=12304384
go run ./cmd/truss project check .
# project check: OK（E:\TimeOoout\.Projects\Truss\truss.project，2 个文件）
go run ./cmd/truss workspace check .
# workspace check: OK（E:\TimeOoout\.Projects\Truss\truss.workspace，3 个文件）
```

`tools/roundselfcheck`（运行前后备份 `.truss/rounds.json` 并恢复、删除新建 runs 目录）：

```text
TWC ROUND SELF-CHECK OK stateVersion=3 node=check runDir=...\runs\...
exit=0
```

### Python workflow self-check

本机 PATH 的 `python` 是 Microsoft Store alias，改用已有 3.12 venv 的 `Scripts` 目录加入 PATH；首次使用已有 data 时失败，fresh data 后成功：

```text
# 已有 .cache/pywf-selfcheck/data（含旧 install）
urllib.error.HTTPError: HTTP Error 400: Bad Request
# 将 data 重命名为 data.prev-review、使用 fresh data 后：
{"ok": true, "result": {"runId": "...", "steps": [
  {"id":"check","status":"ok",...},
  {"id":"test","status":"ok",...},
  {"id":"vet","status":"ok",...},
  {"id":"cross-build","status":"ok",...},
  {"id":"doc-sync","status":"ok",...}
]}}
PYTHON WORKFLOW SELF-CHECK OK
exit=0
```

评审结束已恢复原 `data` 目录并删除新的 run 目录。

---

## 4. 临时探针（均已删除）

### 4.1 CR-147：finish 绕过

临时文件 `twc/round/zz_review_test.go`：

```go
root := mkProject(t)
start, err := Start(root, "build")
_, err = FinishWithHandoff(root, "", "ok", "", 0, Handoff{})
// expected error; observed nil
```

输出：

```text
空 roundID + fencing=0 竟然结束了 active round 20261219T075950-2c0b7764（绕过 roundID/fencing）
--- FAIL: TestReviewFinishBypass
```

### 4.2 CR-148：并发 Start

临时文件 `twc/round/zz_review_test.go`，两个 goroutine 在 barrier 后同时 `Start(root, "build")`：

```text
go test -count=10 -run TestReviewConcurrentStarts -v ./twc/round
10/10:
两个并发 Start 都成功（succ=2）；active round 唯一性被破坏: [<nil> <nil>]
```

### 4.3 CR-149：plugin output ok=false 仍 status=ok

临时文件 `twc/workflow/zz_review_test.go`，Caller 返回 `{"ok":false,"exitCode":1}`：

```text
plugin output ok=false 仍得到 workflow status=ok output={"ok":false,"exitCode":1}
```

（code path 另见 `plugins/dev-workflow/plugin.py` 与 `twc/workflow/workflow.go:129-153`。）

### 4.4 CR-150：CLI twc context

使用当前 release 二进制执行：

```text
truss.exe twc context -node check        → usage（exit=2）
truss.exe twc round context -node check  → 输出 context JSON
```

### 4.5 CR-152：ContextPack 遇到损坏 state

临时文件 `twc/round/zz_review_test.go`，将 `.truss/rounds.json` 写为 `{broken`：

```text
损坏 rounds.json 时 ContextPack 静默返回 stateVersion=0，err=nil
```

### 4.6 junction 守卫复核

临时文件 `internal/app/zz_review_test.go`，Windows 下用 `mklink /J` 建立 junction 后调用 `ensureNoSymlinkPath`：

```text
junction mode=?rw-rw-rw- isSymlink=false
--- PASS: TestReviewJunctionGuard
```

结果：guard 返回 error（由 `!IsDir()` 分支拒绝），未发现 CR-140 残留绕过。

---

## 5. 清理与工作区

- 临时文件已删除：
  - `twc/round/zz_review_test.go`
  - `twc/workflow/zz_review_test.go`
  - `internal/app/zz_review_test.go`
- `.truss/rounds.json`：备份后恢复为评审前内容；
- `runs/`：仅删除本次 `roundselfcheck` 新建的 `20261219T080239-...` 目录与 workflow 新建目录；
- `.cache/pywf-selfcheck/data.prev-review` 已恢复回 `data`；
- 评审开始后只修改了 `ROADMAP.md`、`README.md` 的当前版本引用，并新增 `.codereview/2026-12-19-01/` 与 bugs 台账；生产代码未改。

```text
git status --short（评审提交前）
 M README.md
 M ROADMAP.md
?? .codereview/2026-12-19-01/
?? .codereview/bugs/2026-12-19.md
```

评审提交：见最终回复中的 commit hash（DCO `git commit -s`）。
