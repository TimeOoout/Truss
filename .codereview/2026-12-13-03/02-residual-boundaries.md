# 02 · 存量边界：文件、调度、崩溃日志与同名身份

本文件收口第三轮验收列为“非阻塞”但第四轮仍未闭合的项，以及它们与第二轮存量的关系。

---

<a id="cr-055"></a>
## CR-055 `..` 前缀文件名误拒与 Write 叶节点 symlink

- **Severity**：P2（文件边界 / 可用性）
- **Status**：`..` 前缀已用临时测试确认；Write 叶节点为代码阅读
- **Where**：[internal/capability/capability.go](../../internal/capability/capability.go#L174-L211)、[Write](../../internal/capability/capability.go#L145-L168)

### 现象一：`..hidden.txt` 被当成越界

`checkReal`：

```go
rel, err := filepath.Rel(root, full)
if err != nil || strings.HasPrefix(rel, "..") {
    return fmt.Errorf("capability: 路径不在数据目录内: %q", full)
}
```

`filepath.Rel(root, root/"..hidden.txt")` 返回 `..hidden.txt`，`HasPrefix(rel,"..")` 为真，于是合法的普通文件被拒绝。

临时测试 `TestReviewDotDotPrefixName`（已删除）：

```text
正常文件名 "..hidden.txt" 被误拒: capability: 路径不在数据目录内: <root>\..hidden.txt
```

应改成精确判断“父目录段”：

```go
if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) { ... }
```

### 现象二：Write 的叶节点仍可能是 symlink

`Write` 只检查了父目录：

```go
if err := h.checkAncestor(plugin, filepath.Dir(full)); err != nil { ... }
if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil { ... }
if err := h.checkReal(plugin, filepath.Dir(full)); err != nil { ... }
return os.WriteFile(full, data, 0o644)
```

如果 `full` 本身是一个已存在的符号链接（或 junction），`os.WriteFile` 会跟随它写到外部。第三轮验收已把这条列为“本机无法实测”，代码上仍然成立。

### 建议

- 修正 `..` 前缀判断；
- `Write` 在写入前对 `full` 做 `os.Lstat`：如果存在且是 symlink/重解析点，拒绝；不存在则用 `O_CREATE|O_EXCL` 或“先 Lstat 再写”的方式缩小窗口；
- `Stat`/`List` 的 `checkReal` 已经检查完整路径，保持；
- 测试：`..hidden.txt` 可读写；叶节点 symlink 指向外部时 Write 拒绝；普通新文件正常。

### 备注

exec 插件本来就有用户权限，这不是“exec 沙箱逃逸”；但 `capability` 在 M10 会被 wasm 直接复用，所以这层检查必须自身成立。

---

<a id="cr-056"></a>
## CR-056 Stop 残留窗口仍未闭合

- **Severity**：P2（生命周期）
- **Status**：第三轮验收已确认残留；第四轮代码复核仍在
- **Where**：[internal/scheduler/scheduler.go](../../internal/scheduler/scheduler.go#L210-L244)、[startOne](../../internal/scheduler/scheduler.go#L264-L298)

### 现象

第三轮已经修了“`startOne` 检查 stopped 与置 running 在同一把锁”的窗口；但 `Start` 的层循环没有在每层前后检查 `stopped`：

```go
for _, layer := range layers {
    if err := s.startLayer(ctx, layer); err != nil { ... }
}
```

如果 `Stop` 在 `Start` 启动第 0 层期间返回：

1. `Stop` 把 `stopped=true`，停掉已 running 的实例；
2. `Start` 的循环继续进入第 1 层；
3. `startOne` 启动第 1 层的进程，健康检查通过，然后在锁里发现 `stopped`，立即 Stop 并返回 `ErrStopped`；
4. 但“启动后再停止”已经发生了——第三轮验收记录为“后续层仍会在 Stop 后拉起进程”。

这不是崩溃，但会在关闭/卸载时产生短暂的进程拉起，Windows 上可能和文件删除竞态。

### 建议

- `Start` 每层开始前检查 `s.stopped`，已停止就直接返回 `ErrStopped`；
- 或者 `startLayer` 在启动每个实例前检查 `stopped`，不要先启动再回滚；
- 最好把 `Start` 的启动代次与 `Stop` 的取消接入同一个 context，彻底消除“Stop 返回后还有 Start 工作”；
- 测试：阻塞第 0 层启动，调用 Stop，释放；断言第 1 层 `Start` 从未被调用，或最终无 running。

---

<a id="cr-057"></a>
## CR-057 HTTP 崩溃现场仍不会被写

- **Severity**：P2（可观测性）
- **Status**：第三轮 CR-033/050 未处理，代码复核仍在
- **Where**：[internal/app/app.go](../../internal/app/app.go#L327-L347)、[internal/httpapi/router.go](../../internal/httpapi/router.go#L147-L163)

### 现象

`app` 的 `withLogging` 是最外层，defer 里 `recover` 并调用 `l.Crash(v, debug.Stack())`；但 `httpapi.NewRouter` 返回的 handler 已经包了 `recoverMiddleware`。

handler panic 时：

1. 内层 `recoverMiddleware` 捕获，写 JSON 500，正常返回；
2. 外层 `withLogging` 不会看到 panic；
3. `crash-*.json` 不会产生，只有 `httpapi: handler panic` 的 slog 一行。

### 建议

- 只保留一层 recover：让 `httpapi` 不 recover，由 `app` 统一写 crash；或者让 `httpapi` 的 recover 把 panic 重新抛给外层（注意响应已写）；
- 推荐 `app` 最外层负责 crash，`httpapi` 只负责写入 500 JSON；
- 测试：一个故意 panic 的 handler，请求后断言 `crash-*.json` 存在，且进程不退出。

---

<a id="cr-059"></a>
## CR-059 同名不同 publisher 仍然会互相覆盖

- **Severity**：P2（身份 / 数据隔离）
- **Status**：第二轮 CR-038 存量；第三轮记录仍扩散到能力身份
- **Where**：[internal/app/app.go](../../internal/app/app.go#L258-L277)、[internal/capability/capability.go](../../internal/capability/capability.go#L44-L54)、[internal/registry/registry.go](../../internal/registry/registry.go#L281-L290)

### 现象

`loadInstalled` 按**插件名**建 map：

```go
dirs[rec.Name] = reg.DataDir(rec)
pluginDirs[rec.Name] = filepath.Join(reg.Root(), ".plugin", rec.Dir)
```

`NewPolicy` 也按 `Declared.Name`：

```go
p.declared[m.Declared.Name] = set
```

Gate 的批次规则只拒绝 `name@version` 重复，不拒绝同名不同 publisher；`installOne` 的升级判断只在同 publisher 下复用 ID。因此两个同名不同 publisher 的版本可以同时存在，但：

- 数据目录映射、产物目录映射互相覆盖；
- 能力策略取最后一份；
- `pluginTokens` 也按 name 覆盖；
- capability 请求按 name 查策略，无法区分 publisher/version。

### 建议

- 内部身份统一用 `manifest.NodeID` 或安装 ID，不要用 name 做 map key；
- `capability.Policy` 以 NodeID 为 key；token 映射到 NodeID；
- 安装时拒绝同名不同 publisher 的共存（新增规则或 registry 检查），或明确数据目录必须按 publisher 隔离且不能用覆盖式 map；
- 测试：同名不同 publisher 同时安装 → 明确拒绝，或两个数据目录/能力策略互不覆盖。

---

## 小结

这四条都不是新 P0，但都是“第三轮已经看见、验收同意延后”的项。第四轮把它们重新列出，是因为 M9 验收会做端到端演示：

- `..hidden.txt` 可能在真实文件操作里被撞到；
- Write 叶节点 symlink 是 wasm M10 会继承的边界；
- Stop 残留窗口会在“安装/卸载后关闭框架”的路径里出现；
- 崩溃现场缺失会让验收阶段的偶发 panic 无法定位。
