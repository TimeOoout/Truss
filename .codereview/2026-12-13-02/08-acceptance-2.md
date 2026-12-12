# 08 · 第三轮修复验收（第二次）

> 对应评审：[2026-12-13-02/README.md](README.md) · 验收版本 `v1.0.9-beta.3`
> 上一份验收：[07-acceptance.md](07-acceptance.md)（`1eda064`）
> 本次基线：`4403f8c`，工作区干净

## 结论

**不通过，剩 1 项 P1 返工（CR-049）。**

- **CR-042 通过**：junction 的四条逃逸路径全部被拒，正常读写不受影响；仓库里新增的
  `TestJunctionEscapeRejected` 在本机真实执行并通过。
- **CR-046（SDK）通过**：空令牌 + 无 header、有令牌 + 无 header、错误令牌都拒绝；
  正确令牌放行。
- **CR-049 不通过**：`WithContinueOnError` 在 `New` 里遇到 factory 失败时只记了一条
  `failures`，**没有创建 Instance**，但 `layers` 里仍保留该节点；`Start` 走到它时
  `s.instances[id]` 为 nil，`startOne` 直接解引用 → **panic，进程退出码 2**。
  比上一版的"清晰报错 + exit 1"更糟。

非阻塞残留（不建议这轮继续展开）：CR-047 后续层仍会在 Stop 后拉起进程、Write 叶节点
不检查、`..` 前缀文件名 Read 误拒、版本头/文档未同步、RESULT 未更新验收结论。

---

## 逐项

| ID | 上一轮 | 本次验收 | 证据 |
|---|---|---|---|
| CR-042 | 不通过 | **通过** | 四路径全部返回"路径经过重解析点"；`outside/newdir` 未创建；正常 `sub/x.txt` 写入正常 |
| CR-046 SDK | 部分 | **通过** | 四种组合（空/缺 header/错/对）全部符合预期 |
| CR-049 | 不通过 | **不通过（panic）** | wasm 记录 → `panic: nil pointer dereference` at `scheduler.go:258`，exit 2 |

### CR-042 证据

```text
mklink /J  root\link  outside  -> 成功

Read  link/secret.txt  : err=capability: 路径经过重解析点（junction / symlink）
Stat  link/secret.txt  : err=同上
List  link             : err=同上
Write link/newdir/x.txt: err=同上 | outside/newdir 已创建? false

正常 Read  ok.txt      : "ok"
正常 Write sub/x.txt   : <nil>
```

实现改为逐段检查：`Lstat` 的 `ModeSymlink` + Win32 `GetFileAttributesW` 的
`FILE_ATTRIBUTE_REPARSE_POINT`（[reparse_windows.go](../../internal/capability/reparse_windows.go)）。
这条路线是对的，junction 与 symlink 都被覆盖。`.debug/2026-12-13-junction.md` 也把
"三道防线为什么都失效"讲清楚了，符合新增的 ROADMAP 流程第 6 条。

### CR-049 证据

```text
$ truss -addr 127.0.0.1:18084 -data <tmp-with-wasm-record>
INFO registry opened root=<tmp> installed=1
INFO truss started addr=127.0.0.1:18084 version=dev
panic: runtime error: invalid memory address or nil pointer dereference
[signal 0xc0000005 code=0x0 addr=0x18 pc=...]
goroutine 19 [running]:
  internal/scheduler.(*Scheduler).startOne(...)   scheduler.go:258
  internal/scheduler.(*Scheduler).startLayer.func1(...)  scheduler.go:245
exit=2
```

代码路径：

```go
// New：factory 失败时只记录，不建实例
if s.continueOnErr {
    s.failures = append(s.failures, ...)
    continue                       // s.instances[id] 不存在
}
...
// Start：layers 里仍有该 id
errs[i] = s.startOne(ctx, s.instances[id])   // nil
...
// startOne
inst.Runtime.Start(runCtx)                   // nil deref
```

`stopLayer` / `StopOne` 对缺失实例也有同样的空指针风险；`Status()` 则不会列出失败插件。

### 为什么测试没抓到

`internal/scheduler` 没有任何"factory 失败 + `WithContinueOnError` + `Start`"的用例；
`go test ./...` 全绿，但这条路径只有真机装 wasm 才会走到。`app` 覆盖率仍是 0%。

---

## 返工建议（CR-049）

最小改法（三选一）：

1. **给失败节点建一个占位 Instance**：`Runtime` 用一个返回 `ErrNotStarted` 的 stub，
   `state=StateFailed`；`startOne` 对 `StateFailed` 直接返回已有错误，不再调用 Runtime。
   这样 `Stop`/`Status` 也能看到它。
2. **在 `startLayer` 里判空**：`inst := s.instances[id]; if inst == nil { errs[i] = ...; continue }`，
   同时给 `stopLayer`/`StopOne` 加同样的守卫。
3. **从 layers 里移除失败节点**：构造时把失败的 id 从 `layers` 中过滤掉，
   并把依赖它的插件标成"依赖失败"（改动最大，但语义最完整）。

无论选哪种，补一条 scheduler 测试：
`New` 的 factory 返回错误 + `WithContinueOnError` → `Start` 不 panic、返回的 error
包含"创建运行时失败"。再补一条 app 级用例（可以只测 `newScheduler` 的构造结果）。

## 非阻塞残留（记录，供后续排期）

| 项 | 说明 |
|---|---|
| CR-047 残留 | `Stop` 返回后，进行中的 `Start` 仍为后续层拉起进程（实测 `b.Start` 被调用），随后停掉 |
| Write 叶节点 | `checkReal` 只查父目录，文件符号链接仍可被 `os.WriteFile` 跟随（Windows 需权限，Linux 可建） |
| `..` 前缀文件名 | `strings.HasPrefix(rel, "..")` 把 `..hidden.txt` 判成越界：Write 成功、Read 报"路径不在数据目录内" |
| 版本同步 | 改过的包仍写 `beta.2`（全仓库 `beta.3` 头 0 个）；CONVENTIONS 与 4 份 docs 仍是 `beta.2`；ROADMAP 顶部"186 用例"未更新（现 204） |
| CR-050 | 仍只做了 `TRUSS_CALL_TIMEOUT`；`httpapi/capability.go:35-36`、`gate.go:59` 注释未改，SDK server 超时未补 |
| RESULT.md | 未记录本次验收；CR-049 行仍写"单插件失败不阻断启动" |

## 验收方法

- 基线 `4403f8c`；`go vet` / `gofmt -l` 无输出；`go test ./...` 全绿，**204 个用例**
  （含子用例，171 个顶层）；`TestJunctionEscapeRejected` 在本机真实执行（非 skip）。
- 阅读 `1eda064..HEAD`：`capability.go`、`reparse_windows.go`、`reparse_other.go`、
  `junction_test.go`、`scheduler.go`、`sdk/serve.go`、ROADMAP 与 `.debug`。
- 临时探针（已删除）：独立 junction 复现、正常读写、Stop/Start 后续层、wasm 启动、
  SDK 四种令牌组合。
- 未修改源码；`git status` 干净。

> 结论：CR-042 与 SDK 的默认拒绝可以判为通过；**CR-049 的修复引入了一个启动 panic，
> 必须返工后才能验收**。修好后只需要复跑 wasm 启动 + scheduler 测试，不必重开评审。
