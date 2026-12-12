# 02 · 能力网关的文件边界

> 对应评审：[2026-12-13-02/README.md](README.md) · 版本：`v1.0.9-beta.2`

本轮重点验证 [internal/capability/capability.go](../../internal/capability/capability.go)
新增的 `maxIOSize` 与 `checkReal`，以及 [internal/httpapi/capability.go](../../internal/httpapi/capability.go)
的请求入口。结论：**读写上限生效；符号链接防线在 Windows 上不成立；请求体仍然无上限。**

先重复一条边界，避免误读：本轮**不要求**对 exec 插件做强制文件隔离（devnote 0009 已说明
exec 与框架同权限）。下面两条针对的是"代码与注释宣称的检查"，以及 M10 wasm 会直接复用的
那一层——如果这道检查本身不成立，wasm 上线时会把洞一起继承过去。

---

<a id="cr-042"></a>
## CR-042 符号链接检查被 Windows junction 绕过，`Stat`/`List` 完全没有检查

- **Severity**：P1（安全边界 / 跨平台）
- **Status**：已复现（Windows 10/11，junctions 不需要管理员权限）
- **Where**：[Read](../../internal/capability/capability.go#L105-L125)、[Write](../../internal/capability/capability.go#L128-L147)、[checkReal](../../internal/capability/capability.go#L149-L171)、[Stat](../../internal/capability/capability.go#L173-L183)、[List](../../internal/capability/capability.go#L185-L195)

### 现象一：`checkReal` 把 `EvalSymlinks` 的所有错误都当成"文件不存在"

```go
real, err := filepath.EvalSymlinks(full)
if err != nil {
    return nil // 文件还不存在（写入新文件的情况），交给 MkdirAll/WriteFile
}
```

注释只考虑了 `os.IsNotExist`，但 `EvalSymlinks` 还会因为权限、reparse point 形式、
路径过长等原因失败。**任何非"不存在"的错误都会让检查直接跳过。**

### 现象二：Windows junction 正好落进这个分支

`mklink /J` 创建目录 junction **不需要管理员权限**。实测（临时目录，已删除）：

```text
mklink /J  root\link  outside             -> 创建成功
Lstat(link)                               -> ?rw-rw-rw-  isDir=false
Readlink(link)                            -> \\?\Global\...\outside
EvalSymlinks(link)                        -> "root\link"   (err=nil，未解析)
EvalSymlinks(link\secret.txt)             -> ""  err=The system cannot find the path specified.

Host.Read("a","link/secret.txt")          -> "SECRET"  err=<nil>      # 读到 root 外
Host.Stat("a","link/secret.txt")          -> name=secret.txt size=6    # root 外
Host.List("a","link")                     -> names=[secret.txt]        # root 外
Host.Write("a","link/newdir/x.txt","pwn") -> err=<nil>                  # 写到 root 外
outside/newdir 已创建? true
```

三条独立的绕过点：

1. **错误被吞**：`EvalSymlinks(link\secret.txt)` 返回 `ERROR_PATH_NOT_FOUND`，
   `checkReal` 返回 nil，`os.ReadFile` 随后照常跟随 junction。
2. **link 本身也被放过**：`EvalSymlinks(link)` 返回未解析的原路径（nil error），
   前缀检查看到"仍在 root 内"，通过。
3. **`Write` 只检查父目录**：`os.MkdirAll` 在 `checkReal` **之前**执行，
   即使检查生效，目录已经在 root 外建好了；而且叶节点若是符号链接，
   `os.WriteFile` 会跟随它——这条在 Linux 上是经典写法，本机无法用文件 symlink 实测，
   但代码路径是明确的。

### 现象三：`Stat` / `List` 不调用 `checkReal`

```go
func (h *Host) Stat(plugin, path string) (os.FileInfo, error) {
	... resolve ...
	return os.Stat(full)       // 没有 checkReal
}
func (h *Host) List(plugin, path string) ([]os.DirEntry, error) {
	... resolve ...
	return os.ReadDir(full)    // 没有 checkReal
}
```

`List("a","link")` 能枚举 root 外的目录（实测），`Stat` 能读到外部文件大小/类型。
`resolve` 的注释说"拒绝绝对路径、`..` 与符号链接逃逸"——但 `resolve` 只做了字符串层面，
符号链接这一条在 `Read`/`Write` 之外根本没有接上。

### 为什么测试没发现

`internal/capability/limits_test.go` 的 `TestSymlinkEscapeRejected`：

- 只测 `Read`，不测 `Write`/`Stat`/`List`；
- 用 `os.Symlink`，Windows 上没权限 → `t.Skipf`；
- 即使有权限，symlink 与 junction 是**两种不同的 reparse point**，`EvalSymlinks` 的行为也不同。

所以"本机 skip"掩盖的是"换一种等价攻击面就能打穿"。

### 影响

- 对当前 exec 插件：不是权限升级（它本来就能直接读文件），但 16 MiB 上限、
  审计日志、数据目录隔离这三件事都被绕开——能力网关从"可审计的约定"退化成"可以静默越界的约定"。
- 对 M10 wasm：宿主执行所有文件操作，这道检查就是唯一防线；以当前实现上线，
  `wasm` 插件可以通过预置 junction 读写任意路径。
- 代码注释与 `resolve` 的文档都宣称"拒绝符号链接逃逸"，与实际行为不符。

### 建议

1. **区分错误类型**：`if err != nil { if errors.Is(err, fs.ErrNotExist) { ... } else { return err } }`。
   只有"叶节点不存在且父目录在 root 内"才允许继续。
2. **不要只信 `EvalSymlinks`**：Windows 上用 `os.Open` + `GetFinalPathNameByHandle`
   取真实路径，或逐段 `os.Lstat` 检查 reparse point（junction 的 `Readlink` 返回值带
   `\\?\Global\C:` 前缀，需要专门处理）。
3. **`Stat` / `List` 也走同一套检查**，不要只保护 `Read`。
4. **`Write` 先检查父目录，再 `MkdirAll`**；叶节点存在时 `Lstat` 一次，是链接就拒绝；
   写入用 `O_EXCL`/`O_NOFOLLOW`（平台允许时）或"写完再核对真实路径"。
5. **测试改用 junction**（`cmd /c mklink /J`，无需管理员），并覆盖 Read/Stat/List/Write；
   没有权限的平台跳过时，至少把"Windows 用 junction"作为显式用例而不是整条 skip。
6. 修好之前，把 `resolve` 与 `checkReal` 的注释改成"尽力而为，Windows junction 未覆盖"，
   不要宣称已经拒绝。

### 最小复现代码（评审探针，已删除）

```go
root, outside := t.TempDir()+`\root`, t.TempDir()
os.MkdirAll(root, 0o755)
os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("SECRET"), 0o600)
exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(root, "link"), outside).Run()

h := capability.NewHost(policyAllCaps("a"), func(string) (string, error) { return root, nil })
b, err := h.Read("a", "link/secret.txt") // b == "SECRET", err == nil
```

---

<a id="cr-044"></a>
## CR-044 `/v1/capability` 请求体没有上限（第二轮 CR-034.3 未闭环）

- **Severity**：P1（资源 / DoS）
- **Status**：代码阅读（同一模式的 `/v1/check`、`/v1/repair` 都有上限，可直接对比确认）
- **Where**：[internal/httpapi/capability.go](../../internal/httpapi/capability.go#L53-L57)、[internal/httpapi/check.go](../../internal/httpapi/check.go#L18-L22)、[sdk/capability.go](../../sdk/capability.go#L81-L95)

### 现象

```go
var req capabilityRequest
if err := json.NewDecoder(r.Body).Decode(&req); err != nil { ... }
```

没有 `http.MaxBytesReader`。`Write` 的 16 MiB 上限在**解码之后**才检查：

```go
args map[string]string   // 任意大的 data 字符串
...
if len(data) > maxIOSize { ... }   // 内存已经分配完了
```

`/v1/check` 与 `/v1/repair` 都用了 `http.MaxBytesReader(w, r.Body, maxBody)`（1 MiB），
只有能力端点漏了。

第二轮 `01-build-and-trust.md` 的 CR-034 第 3 条已经明确写了这一点：

> **HTTP body 无上限**：`handleCapability` 用 `json.NewDecoder(r.Body)`，没有 `http.MaxBytesReader`。

但 `RESULT.md` 的 CR-034 条目只写了"单次读写上限 16 MiB；检查符号链接"，
这一条既没做、也没记录为未处理。

### 影响

- 本机任意进程、以及任何已启动的插件，都可以 POST 一个 1 GiB 的 JSON body，
  让宿主在一次 `Decode` 里分配等量内存；`ReadTimeout` 只限制时间，不限制内存峰值。
- 与 CR-042 结合：exec 插件本来就能吃内存，但"通过能力接口吃"会让日志里只看到一次
  `capability.*`，更容易被忽略。

### 建议

- handler 第一行加 `r.Body = http.MaxBytesReader(w, r.Body, maxBody)`（复用 1 MiB，
  或单独定义 `maxCapabilityBody`，但要大于单次写入上限 + JSON 转义开销，例如 32 MiB）。
- `http.MaxBytesReader` 触发的错误应映射成 **413**，不要和 400 / 403 混在一起。
- SDK 侧 `callHost` 也建议限制请求体（目前它把 `data` 原样编码，没有上限），
  避免把"宿主保护"变成"只有外部攻击者受保护"。
- 测试：传一个 `maxCapabilityBody+x` 的 body，断言 413 且宿主不落盘。

---

## 附：能力端点的错误语义（P3，归入 [CR-050](05-docs-and-tests.md#cr-050)）

`handleCapability` 把 `deps.exec` 的**所有**错误都映射成 403：

```go
data, err := deps.exec(req)
if err != nil { writeJSON(w, 403, {"error": err.Error()}) }
```

`ErrDenied`（没声明能力）用 403 是对的；但"文件不存在"、"磁盘权限不足"、
"未知插件"也都是 403，调用方无法区分"我不被允许"和"操作失败了"。
建议至少给响应加一个稳定的 `code` 字段（`denied` / `not_found` / `io_error`），
或按 `errors.Is` 分类状态码。这和 CR-028 修安装链路时定的原则一致：
**结构化诊断，而不是一段字符串。**
