# 09 · 第三轮修复验收（第三次）

> 对应评审：[2026-12-13-02/README.md](README.md) · 验收版本 `v1.0.9-beta.3`
> 上一份验收：[08-acceptance-2.md](08-acceptance-2.md)（`233375e`）
> 本次基线：`78974ab`，工作区干净

## 结论

**通过。第三轮 CR 闭合。**

CR-049 的返工把"构造失败"从"不建实例 → Start 空指针"改成"建一个 `Runtime=nil`、
`state=failed` 的实例 → `startOne` 跳过"，并补了回归用例。真机装 wasm 插件后：

- 框架**正常启动并持续服务**（`/healthz` 200）；
- 失败插件被记录（`ERROR plugin.start.failed` + `WARN 部分插件启动失败`），
  其余插件照常启动；
- 不再 panic。

上一轮已通过的 CR-042（junction 拦截）与 CR-046（SDK 默认拒绝）没有回归。

---

## 验收证据

### 1. 回归用例

```text
$ go test ./internal/scheduler -run TestFactoryFailureDoesNotPanic -v
=== RUN   TestFactoryFailureDoesNotPanic
--- PASS: TestFactoryFailureDoesNotPanic (0.00s)
```

用例断言：factory 对 a 失败、b 正常 → `New` 不失败、`Start` 返回 a 的原因、
a=`failed`、b=`running`，并调用 `Stop` 覆盖停止路径。

### 2. 真机：装一个合法 wasm 插件后启动

```text
$ truss -addr 127.0.0.1:18085 -data <tmp-with-wasm-record>
INFO  registry opened root=<tmp> installed=1
INFO  truss started addr=127.0.0.1:18085 version=dev
ERROR plugin.start.failed error=为 wasmplug@1.0.0 创建运行时失败:
      runtime: 清单模式是 "wasm"，不是 exec
WARN  部分插件启动失败 error="为 wasmplug@1.0.0 创建运行时失败: ..."

GET /healthz    -> 200 {"status":"ok","version":"dev"}   （进程持续存活）
GET /v1/plugins -> 200 {"plugins":[{wasmplug 1.0.0 ...}]}
```

没有 panic、没有非零退出；服务在失败插件存在的情况下仍然可用。

### 3. 代码检查

- 失败实例带 `ID/Manifest/state=StateFailed/err/layer`，`Runtime` 为 nil
  （[scheduler.go:180-189](../../internal/scheduler/scheduler.go#L180-L189)）；
- `startOne` 对 `inst == nil || inst.Runtime == nil` 直接返回
  （[scheduler.go:266-268](../../internal/scheduler/scheduler.go#L266-L268)）；
- `Stop`/`StopOne` 只对 `StateRunning` 调 `Runtime.Stop`，失败实例走不到 nil 运行时；
- `Status()` 能列出失败实例并带错误信息（用例已断言）。

### 4. 基线

```text
go vet ./...        无输出
gofmt -l cmd internal sdk   无输出
go test ./...       13 个包全绿，204 个用例（含子用例，171 个顶层）
git status          干净
```

---

## 上一轮遗留项：按非阻塞接受

以下问题在 [08-acceptance-2.md](08-acceptance-2.md) 中已判为非阻塞，本轮确认仍未处理，
**不影响本次通过**，留到 M9 前后排期：

| 项 | 现状 |
|---|---|
| CR-047 残留 | `Stop` 返回后，进行中的 `Start` 仍会为后续层拉起进程（随后停掉） |
| `Write` 叶节点 | 文件符号链接仍可能被 `os.WriteFile` 跟随（本机无法建 symlink 实测） |
| `..` 前缀文件名 | `..hidden.txt` 这类名字 Write 成功、Read 误拒（`HasPrefix(rel,"..")`） |
| 版本同步 | 代码头仍 30 个 `beta.2`、0 个 `beta.3`；CONVENTIONS 与 4 份 docs 仍 `beta.2`；ROADMAP 顶部"186 用例"未更新 |
| CR-050 | 仍只做了 `TRUSS_CALL_TIMEOUT`；`httpapi/capability.go:35-36`、`gate.go:59` 注释未改，SDK server 超时未补 |

`RESULT-2.md` 已如实记录这些"未处理（非阻塞）"，符合新增的 ROADMAP 流程第 7 条
（评审/验收/修复文档只追加编号，不覆盖历史）。

---

## 验收后动作（由项目负责人执行）

1. 按 ROADMAP §0.2：一轮 CR 结束 + 验收通过 → 版本去掉 `.N`，落到 **`v1.0.9-beta`**；
   同步 ROADMAP 顶部的版本与"发布阶段"（当前还写"待验收"）。
2. 顺手做一次文件头/文档头同步（`beta.2` / `beta.3` → `beta`），并把 ROADMAP
   "验收基线 186 个用例"更新为当前口径。
3. 之后进入 **M9 验收**（演示脚本、文档同步、论文实验数据），版本规则允许在
   `1.0.9-beta` 上继续修；发布前再进 `-rc` → `-release`。

> 第三轮 CR 至此结束：P0 无、P1 全部通过、P2/P3 的非阻塞项已登记归属。
