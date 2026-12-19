# 2026-12-19 · WASI 句柄式 FS：为什么旧上限挡不住大文件与配额

## 现象

wasm 的 `ReadFile` 走 `fs.read {path}`，宿主必须 `os.ReadFile` 整个文件；`maxIOSize` 只把单次
上限定在 16 MiB，而 wasm NDJSON 输出单行上限是 8 MiB。插件既不能分块读大文件，也可以反复
`fs.read` / `fs.write` 把 16 MiB 的额度无限次用掉，宿主没有任何按插件的累计计量。

## 排查

- **单次上限 ≠ 资源上限**：`maxIOSize` 只拒绝单个大请求；64 次 1 MiB 的请求仍然合法，且
  wasm 里请求时间、并发与句柄数量都没有约束。
- **只校验路径不够**：句柄若只有数字，没有「哪个插件、哪次实例、是否已关闭」的归属，就可能
  被其它插件复用或跨实例重放。把表放在 `runtime.Wasm` 实例内，天然随实例隔离和回收；
  `openedBy`/owner 再核对一次。
- **二进制不能塞 JSON string**：旧 `fs.read` 对非法 UTF-8 会变成替换字符（实测 10000 字节
  变 19760 字节）。新协议把块放 base64，SDK 解码还原原始字节。
- **清理不能依赖插件自觉**：清理点必须在宿主的 `shutdown` / `_start` 返回路径上，而不是
  `fs.close` 工具；否则插件超时或崩溃后 fd 仍被占用（Windows 上文件删不掉）。

## 结论（可执行做法）

- 句柄表放 `runtime.Wasm`，`shutdown`（Stop/超时/失败）与 `_start` 返回都调用
  `closeAllHandles`，并置 `handlesClosing` 阻止并发 `fs.open` 再插入。
- `fs.open` 仍走 `capability.Host.OpenFile`：`prepare`（逻辑根能力 + 白名单）→ `checkReal`
  （symlink/junction）→ 普通文件 → 只读 `os.Open`；不读内容、不受旧 16 MiB 整文件限制。
- 单插件配额放 `capability.Host`（`quotaMu` 保护）：32 句柄、总读 64 MiB、总写 64 MiB；
  单次读取 1 MiB 在运行时分配缓冲区前检查。超限统一包 `ErrQuota`，不截断。
- 测试必须覆盖：分块+EOF、非法/关闭/跨插件句柄、超时/Stop/崩溃清理、超配额、
  `TotalAlloc` 证明大文件首块不整文件进内存、旧 `ReadFile/WriteFile` 回归。
