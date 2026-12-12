# 04 · 第四轮证据

本文件记录第四轮 CR 的基线、覆盖率、构建、版本改动与临时探针输出。临时测试已删除，生产代码未修改。

---

## 1. 基线

```powershell
Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass -Force
. .\env.ps1
git rev-parse --short HEAD
git status --short
go version
```

评审开始时：

```text
ea527e5
# 工作区干净
go version go1.27.5 windows/amd64
```

评审版本：`v1.0.9-beta.4`（按 ROADMAP §0.2 同轮 `N+1`；第三轮验收后的“去 .N 落 beta”尚未执行）。
基线提交：`ea527e5`（第三轮验收通过后的提交）。

---

## 2. 版本改动

本轮只改了三个顶层文档的版本头/阶段/基线：

```text
ROADMAP.md      当前版本 v1.0.9-beta.4；阶段“第四轮 CR 进行中”；基线 204 用例
README.md       对应版本 v1.0.9-beta.4
CONVENTIONS.md  对应版本 v1.0.9-beta.4
```

未改代码头和其他 docs 头；这导致 CR-054 的版本同步问题仍然存在：

```text
internal/* + cmd/* + sdk/*  // truss: v1.0.9-beta.2   （32 个文件）
docs/*.md                   > 对应版本：v1.0.9-beta.2 （4 份）
```

---

## 3. 静态检查与测试

```powershell
go vet ./...
gofmt -l cmd internal sdk
go test ./...
```

结果：

- `go vet ./...` 通过；
- `gofmt -l cmd internal sdk` 无输出；
- `go test ./...` 全绿。

`go test -json` 统计：

```text
pass events: 204
top-level-ish: 171
```

与第三轮验收的 204 个用例一致。

---

## 4. 覆盖率

```powershell
go test -count=1 -cover ./...
```

输出：

```text
internal/build       29.0%
internal/capability  76.2%
internal/gate        89.4%
internal/graph       81.4%
internal/httpapi     75.9%
internal/logging     76.3%
internal/manifest    63.6%
internal/registry    57.5%
internal/repair      84.5%
internal/runtime     70.0%
internal/scheduler   80.1%
internal/toolchain   51.4%
sdk                  30.3%
internal/app          0.0%
cmd/truss             0.0%
```

---

## 5. Release 构建

```powershell
go build -trimpath -ldflags "-s -w" -o .cache/review4/truss.exe ./cmd/truss
(Get-Item .cache/review4/truss.exe).Length
```

输出：

```text
8554496
```

约 8.16 MiB（8.55 MB 十进制），与 ROADMAP 的 8.12 MB 口径接近。

---

## 6. CR-055：`..hidden.txt` 误拒

临时测试 `internal/capability/zz_review4_test.go`（已删除）：

```go
h, root := newTestHost(t, string(Read), string(Write))
name := "..hidden.txt"
os.WriteFile(filepath.Join(root, name), []byte("x"), 0o644)
_, err := h.Read("a", name)
```

输出：

```text
正常文件名 "..hidden.txt" 被误拒: capability: 路径不在数据目录内: <root>\..hidden.txt
```

代码位置：[capability.go `checkReal`](../../internal/capability/capability.go#L174-L211)。

---

## 7. 第三轮验收参考

第三轮评审与三次验收在 [../2026-12-13-02/README.md](../2026-12-13-02/README.md)：

- [07-acceptance.md](../2026-12-13-02/07-acceptance.md)：第一次不通过；
- [08-acceptance-2.md](../2026-12-13-02/08-acceptance-2.md)：CR-049 panic；
- [09-acceptance-3.md](../2026-12-13-02/09-acceptance-3.md)：**通过**，第三轮闭合。

第三轮验收明确列为“非阻塞”的残留：

- CR-047 Stop 残留窗口；
- Write 叶节点 symlink；
- `..` 前缀文件名误拒；
- 版本头/文档未同步；
- CR-050 注释漂移、SDK server 超时。

第四轮继续跟踪其中 4 条（CR-055/056/061 与 CR-054），并把 CR-047 的残留归到 CR-056。

---

## 8. 第四轮新增探针/验证

除 `..hidden.txt` 外，其余为代码级确认：

| 项 | 证据 |
|---|---|
| CR-051 安装不激活 | `loggedStore.InstallZip` 只调 `reg.InstallZip`，不调 `sched`；`scheduler` 无 Add/Remove；policy/token 在 `app.Run` 启动时构建 |
| CR-052 admin token | `os.WriteFile(..., 0o600)` 不改已存在文件权限；README/docs 无 admin token 说明 |
| CR-053 `TRUSS_INSECURE` | `Exec.Start` 全量 `os.Environ()`；`sdk.Serve` 读 `TRUSS_INSECURE` 跳过鉴权 |
| CR-054 版本/计数 | 32 个代码头 beta.2；4 份 docs beta.2；README 规则数 25 vs 实际 24 |
| CR-056 Stop 残留 | 第三轮 09-acceptance-3 已记录；`Start` 层循环未检查 `stopped` |
| CR-057 崩溃现场 | 内层 `recoverMiddleware` 先于外层 `withLogging` 捕获 panic |
| CR-058 registry | `installOne` 0644、无 staging、升级不停旧、`Open` 不校验 Dir |
| CR-059 同名映射 | `loadInstalled`/`Policy`/`pluginTokens` 均按 name |
| CR-060 build 扫描 | `grep 'go/ast|ast\.'` 在 build/sdk 无命中；docs §7.3 仍写 build 扫描 |
| CR-061/062 | 代码阅读（见 03 文档） |

---

## 9. 工作区状态

- 生产代码未修改；
- 版本头改动：`README.md`、`ROADMAP.md`、`CONVENTIONS.md`；
- `.codereview/2026-12-13-03/` 为新增未跟踪目录（是否提交由项目负责人决定）；
- 临时测试 `internal/capability/zz_review4_test.go` 已删除。

```text
git status --short
 M CONVENTIONS.md
 M README.md
 M ROADMAP.md
```

（如果 `.codereview` 之前被跟踪，则还会显示评审文档的修改；新增日期目录默认被忽略。）
