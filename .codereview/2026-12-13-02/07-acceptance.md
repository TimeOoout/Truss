# 07 · 第三轮修复验收

> 对应评审：[2026-12-13-02/README.md](README.md) · 评审版本 `v1.0.9-beta.2` → 验收版本 `v1.0.9-beta.3`
> 验收基线：`037136f`（评审）→ `53d47c3`（修复后，工作区干净）

## 结论

**不通过，需返工 2 项 P1。**

- **通过**：CR-041、CR-043、CR-044、CR-045、CR-048、CR-046 的 HTTP 部分；
  CR-047 的"实例停留在 running"问题。
- **未通过**：
  - **CR-042**：Windows junction 逃逸**仍然成立**，与修复前表现一致（Read 读到 `SECRET`、
    Write 写穿 `outside/newdir`、Stat/List 仍可见）。修复依赖的 `os.IsNotExist` 判定
    对 junction 的错误为 `true`，所以新分支没有挡住它。
  - **CR-049**：装了 wasm 插件的框架**仍然启动即退出** `exit=1`。失败点在
    `scheduler.New` 的 factory，`WithContinueOnError` 只覆盖 `Start`，没有覆盖构造阶段。
- **部分通过**：
  - **CR-046**：`httpapi` 默认拒绝已生效；但 SDK 的 `/call` 在 `TRUSS_HOST_TOKEN` 为空且
    请求不带 header 时**仍然放行**（实测返回 `{"data":"ABC"}`），与 RESULT 的
    "SDK 拿不到令牌，一律拒绝"不符。
  - **CR-047**：原竞态已闭合；但 `Stop` 返回后，进行中的 `Start` 仍会为**后续层**启动进程
    （实测 `b.Start` 在 Stop 返回后被调用），只是随后被停掉。属残留窗口，不阻塞。
  - **CR-050**：只加了 `TRUSS_CALL_TIMEOUT`（这不是 CR-050 要求的 SDK server 超时），
    注释漂移、测试缺口、版本头/文档同步都没做。

---

## 逐项验收

| ID | RESULT 声明 | 验收 | 证据 |
|---|---|---|---|
| CR-041 | 管理员令牌落盘，带令牌可安装 | **通过** | `admin.token` 64 字节；无令牌 403；带令牌 `POST /v1/plugins/install` → 200，`/v1/plugins` 可见 |
| CR-042 | 只在 NotExist 放行，Stat/List 补检查，Write 先查祖先 | **不通过** | junction 下 `EvalSymlinks` 错误满足 `os.IsNotExist`；四条路径仍逃逸（见下） |
| CR-043 | 去掉 omitempty，nil→null、[]→[] | **通过** | 回读后 `refs nil? false`，G-005 仍报出 |
| CR-044 | 能力端点加 MaxBytesReader | **通过（代码）** | [capability.go:58](../../internal/httpapi/capability.go#L58)；无专项测试 |
| CR-045 | 只取 error 级 | **通过** | warning+error 混合 → `Error()` 返回 G-006 |
| CR-046 | 鉴权默认拒绝 | **部分** | httpapi 403/403/200 符合预期；SDK `/call` 空令牌仍 200 |
| CR-047 | 检查与置位同锁 | **通过** | 20k 压测 0 次；逻辑已闭合。"后续层仍启动"为残留 |
| CR-048 | 引用或能力缺失都标 unverified | **通过** | `refs=[] caps=nil` → `unverified=true` |
| CR-049 | 单插件失败不阻断启动 | **不通过** | wasm 记录 → `truss: 构造调度器失败 ... exit=1` |
| CR-050 | 超时可配 | **部分** | 只做了 `TRUSS_CALL_TIMEOUT`；其余未动 |

### CR-042 为什么没修好

[capability.go:174-186](../../internal/capability/capability.go#L174-L186)：

```go
real, err := filepath.EvalSymlinks(full)
if err != nil {
    if os.IsNotExist(err) { return nil }   // <-- junction 的错误也满足这一条
    return fmt.Errorf(...)
}
```

实测：

```text
mklink /J  root\link  outside           -> 成功（无需管理员）
EvalSymlinks(link\secret.txt)           -> ""  err=The system cannot find the path specified.
  os.IsNotExist(err) = true / errors.Is(fs.ErrNotExist) = true

Read  link/secret.txt  : data="SECRET" err=<nil>
Stat  link/secret.txt  : size=6
List  link             : names=[secret.txt]
Write link/newdir/x.txt: err=<nil> | outside/newdir 已创建? true
```

Go 在 Windows 上把 `ERROR_PATH_NOT_FOUND` 映射为 `fs.ErrNotExist`，所以"只有不存在才放行"
恰好把 junction 放行了。另有两个叠加点：`EvalSymlinks(link)` 对 junction 本身返回原路径
（nil error），`checkAncestor` 因此通过；`Write` 仍只检查父目录，叶节点如果是文件符号链接
仍会被 `os.WriteFile` 跟随（本机无权限建文件 symlink，未实测）。

**返工方向**：不要用 `EvalSymlinks` 判 junction。可选：

1. 逐段 `os.Lstat`，遇到 `ModeSymlink` / reparse point 就解析并重新确认在 root 内
   （junction 的 `Readlink` 返回 `\\?\Global\...`，需要专门处理）；
2. 打开后用 `GetFinalPathNameByHandle` 取真实路径再比较；
3. 测试改用 `mklink /J`，覆盖 Read/Stat/List/Write 四条路径——普通 `os.Symlink` 在
   Windows 上要么被 skip，要么行为不同。

### CR-049 为什么没修好

[scheduler.go:167-175](../../internal/scheduler/scheduler.go#L167-L175) 的 `New` 里：

```go
rt, err := f(m)
if err != nil {
    return nil, fmt.Errorf("scheduler: 为 %s 创建运行时失败: %w", id, err)
}
```

`WithContinueOnError` 改的是 `Start` 的分层循环，构造阶段仍然"一个失败、整体失败"。
实测（合法 wasm 记录）：

```text
INFO registry opened root=<tmp> installed=1
truss: 构造调度器失败: scheduler: 为 wasmplug@1.0.0 创建运行时失败: runtime: 清单模式是 "wasm"，不是 exec
exit=1
```

**返工方向**：在 M10 之前，让 `registry.Install`/`gate.Check` 明确拒绝 `mode=wasm`
（400 + 一条"wasm 运行时未实现"诊断），或在 `New` 里把 factory 失败降级为
`StateFailed` 实例。前者更早失败、诊断更清楚。

### CR-046 残留（SDK）

[sdk/serve.go:89-95](../../sdk/serve.go#L89-L95)：

```go
if want := os.Getenv("TRUSS_HOST_TOKEN"); os.Getenv("TRUSS_INSECURE") != "1" &&
    r.Header.Get("X-Truss-Token") != want {
```

`want == ""` 且请求不带 header 时，`header != want` 为 false，鉴权通过。实测
（`TRUSS_HOST_TOKEN=""`、`TRUSS_INSECURE=0`）：

```text
无 token 环境 + 无 header: status=200 body={"data":"ABC"}
```

生产装配下 `app` 总会注入 `TRUSS_HOST_TOKEN`，所以不是活体漏洞；但"默认拒绝"的承诺
在这一处不成立。**返工方向**：先判 `want == ""` → 拒绝（除非显式 Insecure）。

### CR-047 残留

```text
Stop 返回后 b 是否又启动了进程: true（b.Start 次数=1）
  a@1.0.0 state=stopped
  b@1.0.0 state=stopped
```

`Start` 的分层循环在 `Stop` 之后仍会继续，把后续层的 runtime `Start` 起来再停掉。
实例不会停留在 running（原缺陷已闭合），但"Stop 返回后不再拉起进程"不成立。
可在每层循环开头检查 `s.stopped` 并提前返回。

### 版本与文档同步

- **代码头**：修改过的 8 个包仍写 `// truss: v1.0.9-beta.2`，全仓库 `beta.3` 头为 0 个。
  按 CONVENTIONS §7"代码头记最后更新于此版本"，本轮改过的文件应改为 `beta.3`。
- **文档头**：`CONVENTIONS.md`、`docs/manifest.md`、`docs/positioning.md`、
  `docs/repair-eval.md`、`docs/review-status.md` 仍是 `v1.0.9-beta.2`。
- **ROADMAP**：版本已改 `beta.3`，但顶部"验收基线 186 个用例"未更新（当前 202 个用例）。
- **RESULT.md**：第 12、20、28 行等表述与实测不符（CR-042/CR-049/"全部处理"），
  建议补一节「验收复核」或在验收后修正。

---

## 验收方法

- 基线：`53d47c3`，工作区干净；`go vet` / `gofmt -l` 无输出；
  `go test ./...` 全绿，202 个用例（含子用例，169 个顶层）；
- 阅读 `037136f..HEAD` 的全部源码 diff（8 个包）+ ROADMAP/RESULT 变更；
- 临时探针（已删除）：junction 逃逸、Gate JSON 往返、`RejectedError`、
  默认拒绝、Stop/Start 后续层、wasm 启动、真机安装（`admin.token` → 200）；
- 未修改任何源码；探针与临时数据目录已删除，`git status` 干净。

## 返工清单（按优先级）

1. **CR-042**：Windows junction 检测（逐段 Lstat / 最终路径句柄），补 junction 测试；
2. **CR-049**：M10 前拒绝 wasm 安装（或在 `scheduler.New` 降级 factory 失败）；
3. **CR-046**：SDK `/call` 的 `want == ""` 默认拒绝；
4. **CR-047 残留**：每层开始检查 `stopped`；
5. **CR-050 / 版本同步**：注释漂移、SDK server 超时、测试缺口、代码头/文档头/ROADMAP 基线。

> 验收结论：**本轮修复不能验收**。P1 返工完成后再做一次定向复核即可，不需要重开一轮完整 CR。
