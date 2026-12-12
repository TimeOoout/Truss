# 05 · 第二轮证据

本文件记录第二轮 CR 的基线、覆盖率、构建和临时探针输出。临时测试均在跑完后删除，生产源码未修改。

---

## 1. 基线

```powershell
Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass -Force
. .\env.ps1
git rev-parse --short HEAD
git status --short
go version
```

输出：

```text
14f026d
# 工作区原本干净；本轮只新增 .codereview/，未修改源码
go version go1.27.5 windows/amd64
```

评审版本：`v1.0.9-beta.1`（项目负责人选择 B：本轮不升 `.2`）。

---

## 2. 静态检查与测试

```powershell
go vet ./...
gofmt -l cmd internal
go test ./...
```

结果：

- `go vet ./...` 通过；
- `gofmt -l cmd internal` 无输出；
- `go test ./...` 全绿。

用 `go test -json ./...` 统计：

```text
test+subtest pass events: 186
top-level-ish pass events: 153
```

ROADMAP 的“186 个用例”按含子用例口径是成立的。

---

## 3. 覆盖率

```powershell
go test -count=1 -cover ./...
```

输出：

```text
internal/build       29.0%
internal/capability  67.3%
internal/gate        88.8%
internal/graph       81.4%
internal/httpapi     62.4%
internal/logging     76.3%
internal/manifest    63.7%
internal/registry    57.9%
internal/repair      84.5%
internal/runtime     70.8%
internal/scheduler   79.0%
internal/toolchain   51.4%
sdk                  27.8%
internal/app          0.0%
cmd/truss             0.0%
```

---

## 4. Release 构建

```powershell
go build -trimpath -ldflags "-s -w" -o .cache/review2/truss.exe ./cmd/truss
(Get-Item .cache/review2/truss.exe).Length
```

输出：

```text
8511488
```

约 8.12 MiB，与 ROADMAP 的验收基线一致。

---

## 5. CR-024：build 的 observed 没有 pluginRefs

临时测试 `internal/build/zz_review_test.go`（已删除）：

```go
meta := `{
  "name":"a","version":"1.0.0",
  "dependencies":{"hard":[{"name":"b","versionRange":"1.0.0","onFailure":"abort"}]},
  "tools":[{"name":"Ping","inputSchema":{"type":"object"},"outputSchema":{"type":"object"},"capabilities":[]}]
}`
mraw, _, _ := Assemble([]byte(meta), []byte("exe"), TargetExec, "go1.27.5")
m, _, _ := manifest.Parse(mraw)
t.Logf("source=%q refs=%v caps=%v imports=%v", m.Observed.Source, m.Observed.PluginRefs, m.Observed.CapabilitiesUsed, m.Observed.Imports)
```

输出：

```text
source="build" refs=[] caps=[] imports=[]
build 标记为可信，却没有写入 pluginRefs；G-004/G-005 会得到错误结论
```

---

## 6. CR-025：publisher 路径穿越

临时测试 `internal/registry/zz_review_test.go`（已删除）：

```go
r, _ := Open(t.TempDir())
d := r.DataDirFor("a/../../../../escaped", "x")
rel, _ := filepath.Rel(r.Root(), d)
t.Logf("root=%s", r.Root())
t.Logf("dataDir=%s", d)
t.Logf("rel=%s", rel)
```

输出（本机路径用 `<root>` 代替）：

```text
root=<root>\TestReviewPublisherTraversal...\001
dataDir=<root>\escaped\x
rel=..\..\escaped\x
publisher 把数据目录带出了 root: rel=..\..\escaped\x
```

---

## 7. CR-028：安装被 Gate 拒绝返回 500

临时测试 `internal/httpapi/zz_review_test.go`（已删除）：构造一个硬依赖 `ghost` 的合法 zip，POST `/v1/plugins/install`。

输出：

```text
status=500 body={"error":"registry: 拒绝安装: [G-002] a@1.0.0 依赖的插件 \"ghost\" 不存在"}
Gate 拒绝被映射成了 500，应为 4xx
```

---

## 8. CR-029：Stop/Start 竞态

临时测试 `internal/scheduler/zz_review_test.go`（已删除）：

- 启动一个 `Start`，让 fake runtime 阻塞在 `onStart`；
- 在阻塞期间调用 `Stop`；
- 释放 runtime，等待 `Start` 返回。

输出：

```text
stopErr=<nil> startErr=<nil> status=[{ID:a@1.0.0 State:running Layer:0}]
Stop 返回后插件仍被 Start 置为 running，调度器已标记 stopped
```

---

## 9. CR-030：stage penalty 漏出前瞻

临时测试 `internal/repair/zz_review_test.go`（已删除）：

- a、b 的 observed 都引用 c；
- c 硬依赖 b；
- c 的 stage = release；
- 预期：a→c(1) + b→c(1) + 删 c→b(5+3) = 10。

输出：

```text
total=7 ops=[add-edge a@1.0.0 → c cost=1, add-edge b@1.0.0 → c cost=1, drop-hard c@1.0.0 → b cost=5]
release 插件的删边惩罚没有计入前瞻计划: total=7
```

---

## 10. 工作区变化

- 新增 `.codereview/2026-12-13/`（本目录，按日期分组）；
- 构建产物 `.cache/review2/truss.exe`（`.cache/` 已忽略）；
- 所有 `zz_review_test.go` 已删除；
- **未修改**任何生产代码或现有文档；
- 当前 `git status` 只应显示 `.codereview/`（未跟踪）。

---

## 11. 第一轮参考

第一轮的完整证据在 [../2026-12-11/06-evidence.md](../2026-12-11/06-evidence.md)，处理记录在 [../2026-12-11/RESULT.md](../2026-12-11/RESULT.md)。
第二轮不再重复第一轮的探针，只复核了已修项（见本目录 [README.md](README.md#第一轮修复复核)）。
