# 06 · 复现与证据

本文件记录评审期间的命令、输出和临时探针。所有命令都在仓库根目录执行。

> 证据对应 HEAD `5fb673d` + 工作区未提交修改 `cmd/truss/main.go`。
> 所有 HTTP 探针都显式使用 `-addr 127.0.0.1:<port>`，因此不受默认监听改动影响。

---

## 1. 环境与基线

```powershell
Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass -Force
. .\env.ps1
go version
git rev-parse --short HEAD
git status --short
```

输出（节选）：

```text
go version go1.27.5 windows/amd64
5fb673d
 M cmd/truss/main.go
```

`cmd/truss/main.go` 的未提交 diff：

```diff
-	addr := flag.String("addr", "127.0.0.1:8420", "HTTP 监听地址")
+	addr := flag.String("addr", "0.0.0.0:7777", "HTTP 监听地址")
```

---

## 2. 静态检查与测试

```powershell
go vet ./...
gofmt -l cmd internal
go test ./...
```

输出（节选）：

```text
# go vet ./... 无输出
# gofmt -l cmd internal 无输出
ok  github.com/TimeOoout/truss/internal/gate     0.015s
ok  github.com/TimeOoout/truss/internal/graph    0.014s
ok  github.com/TimeOoout/truss/internal/httpapi  0.026s
ok  github.com/TimeOoout/truss/internal/manifest 0.024s
ok  github.com/TimeOoout/truss/internal/repair   0.963s
ok  github.com/TimeOoout/truss/internal/runtime  0.166s
```

73 个顶层 `func Test`（README 的“73 个用例”指的是顶层测试；`t.Run` 子用例另算）。

---

## 3. 覆盖率

```powershell
go test -count=1 -cover ./...
```

输出（节选）：

```text
cmd/truss               coverage: 0.0%
internal/app            coverage: 0.0%
internal/gate           coverage: 85.4%
internal/graph          coverage: 81.4%
internal/httpapi        coverage: 76.2%
internal/manifest       coverage: 64.2%
internal/repair         coverage: 85.6%
internal/runtime        coverage: 71.2%
```

---

## 4. 消融实验

```powershell
go test -tags eval -run TestAblation -v ./internal/repair
```

输出：

```text
=== RUN   TestAblation
    ablation_test.go:118: 样本 190 组；三种策略都可行的交集 183 组（均值在交集上计算）
    ablation_test.go:119: 纯贪心          : 不可行  7 组，交集均值 6.311，劣于最优 4 组
    ablation_test.go:121: 贪心 + 前瞻     : 不可行  0 组，交集均值 6.311，劣于最优 4 组
    ablation_test.go:123: + 局部搜索      : 不可行  0 组，交集均值 6.262，劣于最优 0 组
--- PASS: TestAblation (0.43s)
```

与 [docs/repair-eval.md](../../docs/repair-eval.md) 的数字一致。

另外，`TestOptimalIsLowerBound` 的日志：

```text
可比样本 192 组：贪心均值 5.78，局部搜索均值 5.72，最优均值 5.72
劣于最优：贪心 4 组，局部搜索 0 组；最大近似比 1.27；贪心不可行（覆盖缺口）0 组
```

当前 seed 下 `greedyGap=0`，所以 CR-018 的分母问题没有暴露；代码逻辑仍有潜在口径错误。

---

## 5. Release 构建

```powershell
go build -trimpath -ldflags "-s -w" -o .cache/review/truss.exe ./cmd/truss
Get-Item .cache/review/truss.exe | Select-Object Length
```

输出：

```text
7,383,552
```

约 7.04 MiB，与 README 的“约 7 MB”一致。

---

## 6. HTTP 探针

### 6.1 启动方式

```powershell
$exe = (Resolve-Path .cache/review/truss.exe).Path
$p = Start-Process -FilePath $exe -ArgumentList '-addr','127.0.0.1:18424' -PassThru
Start-Sleep -Milliseconds 800
# ... curl ...
Stop-Process -Id $p.Id -Force
```

在 Windows PowerShell 里，`curl.exe -d '{"a":"b"}'` 的引号会被剥掉；建议把请求体写入文件，再用：

```powershell
curl.exe -s --max-time 10 -X POST -H 'Content-Type: application/json' --data-binary "@req.json" "http://127.0.0.1:18424/v1/check"
```

### 6.2 CR-001：`budget` 省略

请求：

```json
{"manifests":[{"apiVersion":"truss/v1","declared":{
  "name":"a","version":"1.0.0","mode":"native",
  "dependencies":{"hard":[{"name":"ghost","versionRange":"1.0.0","onFailure":"abort"}]},
  "runtime":{"entry":"plugin.wasm"}}}]}
```

`POST /v1/repair` 响应（节选）：

```json
{"feasible":false,
 "plan":{"ops":[{"kind":"drop-hard","plugin":"a@1.0.0","target":"ghost","cost":5}],
         "budget":0,"total":5},
 "afterViolations":[]}
```

### 6.3 CR-003：重复清单

```json
{"manifests":[
  {"apiVersion":"truss/v1","declared":{"name":"a","version":"1.0.0","mode":"native","runtime":{"entry":"plugin.wasm"}}},
  {"apiVersion":"truss/v1","declared":{"name":"a","version":"1.0.0","mode":"native","runtime":{"entry":"plugin.wasm"}}}
]}
```

`POST /v1/check`：

```json
{"ok":false,"unverified":false,"violations":[]}
```

### 6.4 CR-003：`null` 清单

```json
{"manifests":[null]}
```

`POST /v1/check`：

```json
{"error":"internal error"}
```

HTTP 500。说明 `gate.Check` 的 nil 指针 panic 被 `recoverMiddleware` 兜住了。

### 6.5 CR-006：external 无 observed

```json
{"manifests":[{"apiVersion":"truss/v1","declared":{
  "name":"a","version":"1.0.0","mode":"external",
  "runtime":{"command":"a.exe","health":{"type":"none"}}}}]}
```

`POST /v1/check`：

```json
{"ok":true,"unverified":true,"violations":[]}
```

`POST /v1/repair`：

```json
{"feasible":true,"plan":{"ops":[],"budget":0,"total":0},
 "beforeViolations":[],"afterViolations":[]}
```

### 6.6 CR-004：M-008

清单包含一个工具，`tools[0].capabilities = ["x.read"]`，但 `declared.capabilities.provides` 为空。

`POST /v1/repair`（节选）：

```json
{"feasible":false,
 "plan":{"ops":[],"total":0,
          "unresolved":["M-008 能力 \"x.read\" 未在 declared.capabilities.provides 中声明"]},
 "afterViolations":[{"ruleId":"M-008","severity":"error","path":"declared.tools[0].capabilities"}]}
```

### 6.7 CR-004：M-011 非法 range

清单依赖 `b` 的 `versionRange: "^1.0.0"`。

`POST /v1/check`：

```json
{"ok":false,"unverified":false,
 "violations":[{"ruleId":"M-011","severity":"error",
                "path":"declared.dependencies.hard[0].versionRange",
                "message":"版本范围 \"^1.0.0\" 使用了不支持的语法..."}]}
```

`POST /v1/repair`：

```json
{"error":"无法修复: repair: 初始校验失败: gate: 构建依赖图失败: ... 版本范围非法 ..."}
```

HTTP 400。说明“M-011 可修复”的文档承诺没有落地。

### 6.8 CR-005：soft + onFailure=ignore

```json
{"manifests":[{"apiVersion":"truss/v1","declared":{
  "name":"a","version":"1.0.0","mode":"native",
  "dependencies":{"soft":[{"name":"ghost","versionRange":"1.0.0","onFailure":"ignore"}]},
  "runtime":{"entry":"plugin.wasm"}}}]}
```

`POST /v1/check`：

```json
{"ok":false,"unverified":true,
 "violations":[{"ruleId":"G-002","severity":"error",
                "path":"declared.dependencies.soft",
                "message":"a@1.0.0 依赖的插件 \"ghost\" 不存在"}]}
```

`onFailure:"ignore"` 没有影响 severity；软依赖仍然阻塞。

---

## 7. CR-002 重启 panic 的临时测试

**该测试未提交，已删除。** 复现方式：在 `internal/runtime` 下临时加一个测试文件：

```go
package runtime

import (
    "context"
    "errors"
    "os"
    "testing"
    "time"
)

func TestReviewRestart(t *testing.T) {
    e, _ := NewExec(os.Args[0], []string{"-test.run=^$"},
        WithEnv("TRUSS_TEST_PLUGIN=1", "TRUSS_TEST_PLUGIN_DELAY_MS=1500"),
        WithTimeouts(100*time.Millisecond, 0, 0),
    )
    if err := e.Start(context.Background()); !errors.Is(err, ErrTimeout) {
        t.Fatalf("first start: %v", err)
    }
    e.startupTimeout = 5 * time.Second
    if err := e.Start(context.Background()); err != nil {
        t.Fatalf("second start: %v", err)
    }
    _ = e.Stop(context.Background())
    time.Sleep(100 * time.Millisecond)
}
```

运行：

```powershell
go test -count=1 -run TestReviewRestart -v ./internal/runtime
```

输出：

```text
=== RUN   TestReviewRestart
panic: close of closed channel

goroutine ... [running]:
github.com/TimeOoout/truss/internal/runtime.(*Exec).Start.func1()
    internal/runtime/exec.go:171
created by ...(*Exec).Start in goroutine ...
    internal/runtime/exec.go:169
FAIL    github.com/TimeOoout/truss/internal/runtime
```

---

## 8. 评审期间的工作区变化

- 新增 `.codereview/`（根 `README.md` + `2026-12-11/`，未跟踪）；
- 构建产物 `.cache/review/truss.exe`（`.cache/` 已在 `.gitignore`）；
- 临时测试 `internal/runtime/zz_review_test.go` 已删除；
- **未修改**任何源码或现有文档；
- `git status --short` 当前仍显示 `M cmd/truss/main.go`（评审开始前就存在）。

```powershell
git status --short
#  M cmd/truss/main.go
# ?? .codereview/
```
