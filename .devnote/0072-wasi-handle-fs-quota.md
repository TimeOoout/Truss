# 0072 · WASI 句柄式只读 FS 与资源配额

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0072",
  "title": "WASI 句柄式只读 FS 与资源配额",
  "date": "2026-12-19",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

- 日期：2026-12-19
- 状态：已落地（`v2.3.0-alpha`）
- 对应里程碑：M10

## 背景

M10 还缺 ROADMAP 里点名的 `fs.open/read/close` 句柄式接口与资源配额。现有的 wasm
`ReadFile` 每次发 `fs.read {path}`，宿主 `capability.Host.Read` 必须把整个文件读进内存
（上限 16 MiB），而 wasm 应答 NDJSON 单行上限是 8 MiB——大文件既读不了，也没有 offset/limit
分块能力。同时 `fs.read/fs.write` 没有字节总量控制，插件可以反复调用耗尽宿主。

这是一次 host ↔ SDK 的协议级改动：既要新增 wire op，又要把「当前插件、本次 wasm 实例」绑定到
句柄上，并且不能在插件里放宽任何限制。

## 备选方案

- **A：句柄表放 `capability.Host`，按 `(plugin, instance)` 全局管理**。审计/校验最集中，
  但句柄生命周期散落在宿主层，Stop/超时/实例退出时需要额外通知，且不满足「wasm 实例内维护表」。
- **B：句柄表放 `runtime.Wasm`，打开/校验/配额放 `capability.Host`（采用）**。
  句柄天然只在本次实例内有效、实例清理即关闭；路径/白名单/字节配额仍只有一个宿主执行点。
- **C：wasm 里直接 open 文件系统**。绕过能力网关，破掉「谁在什么时候读什么」的单一事实来源，
  也违反不 preopen 的沙箱边界，拒绝。

## 决策

### 协议（host ↔ SDK）

| op | 请求 args | 应答 data |
|---|---|---|
| `fs.open` | `{path, mode}`；`mode` 目前只接受 `"r"` | `{handle}`（非 0 的 uint64 十进制字符串） |
| `fs.read`（新，带 `handle`） | `{handle, offset, limit}` | `{data, eof}`；`data` 是块的 base64 |
| `fs.close` | `{handle}` | `{ok:true}` |

旧的 `fs.read {path}` 仍然是字符串应答、一次返回整个文件；`fs.write` / `fs.stat` / `fs.list` 不变。
新旧 `fs.read` 以是否带 `handle` 字段区分。

`data` 用 base64 是为了二进制安全（旧协议把字节塞进 JSON string 会丢非法 UTF-8）；
代价是 chunk 应答约 4/3 膨胀，因此单次块上限 1 MiB 也留在 8 MiB 行上限内。

### 句柄表

- `runtime.Wasm` 内维护 `map[uint64]*fileHandle{id, path, openedBy, mode, file, ...}`；
  `openedBy = manifest.Declared.Name`。表随 `Wasm` 实例创建，所以另一个插件实例拿同一个 handle
  号也查不到；读取/关闭还会核对 `openedBy` 与 owner。
- handle 从 1 单调递增、不复用；找不到/已关闭/不是本插件的 handle 一律明确报错。
- `fs.open` 经 `CapabilityDeps.OpenFileForPlugin` → `capability.Host.OpenFile`：
  仍走 `prepare` 的逻辑根能力（`fs.read` / `workspace.read` / `project.read` / `run.read`）
  与 permissions 白名单，仍走 `checkReal` 的符号链接/junction 拦截；只允许普通文件、只读打开。
  审计事件仍是 `capability.call` / `capability.denied`（`cap:"fs.open"`，带 path）；
  句柄读取/关闭在 `runtime.Wasm` 用同一个 `Audit` 回调记录（带 path/handle/offset/limit）。
- `fs.read` 用 `ReadAt(buf, offset)` 分块读，读到 `io.EOF` 才置 `eof:true`；恰好读满最后一块时
  `eof:false`，下一次读空块得到 `eof:true`。请求 `limit <= 0` 或超过单次上限是错误，不截断。
- 清理：`shutdown`（Stop、超时、上下文取消、启动/协议失败）先清空表并关文件；
  `_start` 返回（实例自然退出/崩溃）也在 close(done) 前清理；清理后 `closing` 阻止再插入新句柄。

### 资源配额（宿主常量，插件不可设置）

| 配额 | 值 | 执行点 |
|---|---|---|
| 单插件同时打开 handle 数 | 32 | `capability.Host` 计数（跨实例，随 Host 生命周期） |
| 单次句柄读取上限 | 1 MiB | `runtime.Wasm` 解析后、分配缓冲区前；超出明确报错 |
| 单插件总读取字节上限 | 64 MiB | `capability.Host`：旧 `fs.read` 与新 `fs.read(handle)` 都累计实际返回字节 |
| 单插件总写入字节上限 | 64 MiB | `capability.Host.Write`：写前预占，失败退款 |

另有既有上限不变：wasm NDJSON 输出行 8 MiB、stderr 64 KiB、wazero 内存 64 MiB、
能力/工具调用超时。句柄数量/读写字节配额按插件名记在 Host 上，实例重启/超时不会重置累计值；
只有管理员 reload 重建 Host 生命周期才归零。配额错误统一包 `capability.ErrQuota` 并带明确数字。

## 后果

- SDK 新增 `sdk.OpenFile` / `FileHandle.ReadAt` / `FileHandle.Close`（仅 `wasip1` 构建提供）；
  旧 `ReadFile/WriteFile` 的 wire 协议不动，回归由已有 wasm E2E 继续覆盖。
- 句柄式 FS 初版只读；写仍走 `fs.write`。以后要句柄写需另开 `fs.write(handle)` 协议与配额口径。
- 总字节配额是 Host 生命周期（并非磁盘持久）计量；reload 归零是管理员动作，不是插件可触发。
- 大文件测试只需持有 ≤1 MiB 的缓冲区；打开本身不再受旧的 16 MiB 整文件上限约束。
