# Truss 演示动线

> 一份可以照着做、也能当答辩讲稿的演示脚本。
> 对应版本：v2.7.11-alpha（最后核对 2027-01-02）

> v2 的工作台 `/workbench/` 已替换旧演示页：`/demo/`（301）与 `/`（302）都重定向到 `/workbench/`。
> 工作台是本地管理控制台（只读看板 + 审批 / run / round / 插件等受控操作），不再提供「校验与修复」页面；
> 结构校验与图修复走 `truss check` / `truss repair`（即 `/v1/check`、`/v1/repair`）。界面说明见 [workbench.md](workbench.md)。

下面以仓库内构建出的 `.\bin\truss.exe` 为例；单 exe 场景把路径换成 `.\truss.exe` 即可。

## 0. 准备

```powershell
# 构建（只需一次；本机已有可执行文件时跳过；版本号按实际发布版本填写）
go build -trimpath -ldflags "-s -w -X main.version=v2.7.11-alpha" -o bin\truss.exe .\cmd\truss

# 启动宿主：默认监听 127.0.0.1:7777
# 数据目录默认是 exe 同级的 .truss（这里是 bin\.truss），可用 -data / TRUSS_DATA 覆盖
.\bin\truss.exe
```

另开浏览器直接打开 `http://127.0.0.1:7777/`（302 到 `/workbench/`）即可进入工作台——本机默认免登录，不需要登录页或 ticket，也不必先运行 `truss workbench`。

如果宿主以 `-require-local-auth` 启动（严格模式，`truss -require-local-auth` 或 `truss serve -require-local-auth`）、从非本机访问，或需要兼容旧流程，仍可用一次性 ticket 快捷打开（读 `<data>/admin.token` 申请）：

```powershell
.\bin\truss.exe workbench
```

严格模式/非本机下，也可直接打开 `http://127.0.0.1:7777/` 后在登录页粘贴 `<data>/admin.token` 的内容；
token 只用于换 HttpOnly 的 `truss_workbench` cookie，不写浏览器 storage。

> 端口被占用会自动顺延（日志里会写 `端口被占用，已自动顺延` 与实际端口，最多顺延 2 个）；
> 同一数据目录只允许一个实例，第二个会拒绝启动并给出锁文件路径与 PID；用 `truss status` 查、`truss stop` 停，不要删除活锁。

## 1. 结构校验：清单本身就是不可信输入

把下面的清单存成 `struct.json`（`truss check` 接受 `{"manifests":[...]}`、清单数组或单个清单文件）：

```json
{"manifests":[{"apiVersion":"truss/v1","declared":{"name":"Bad_Name","version":"1.0.0","mode":"exec","sdk":true,"publisher":"../evil","stage":"stable","environments":["windows/amd64/x"],"runtime":{"command":"plugin.exe"}}}]}
```

```powershell
.\bin\truss.exe check struct.json
```

预期（退出码 1，`ok=false`，`unverified=true`）：

```text
M-002  declared.name            名字必须非空且只含小写字母、数字、连字符
M-013  declared.publisher       只能含字母、数字、点、斜杠与连字符；每一段不能为空、. 或 ..
M-021  declared.stage           stage 必须是 alpha / beta / rc / release 之一，实际是 "stable"
M-022  declared.environments[0] 环境标签 "windows/amd64/x" 不合法（应形如 windows 或 linux/amd64）
```

**讲什么**：LLM 生成的清单会把字段编得很像真的，但结构上是错的。
这些规则在**安装之前**就拦住，不依赖插件作者自觉。

## 2. 图校验与自动修复

存成 `ring.json`：

```json
{"manifests":[
 {"apiVersion":"truss/v1","declared":{"name":"a","version":"1.0.0","mode":"exec","sdk":true,"dependencies":{"hard":[{"name":"b","versionRange":"1.0.0","onFailure":"abort"}]},"runtime":{"command":"plugin.exe"}}},
 {"apiVersion":"truss/v1","declared":{"name":"b","version":"1.0.0","mode":"exec","sdk":true,"dependencies":{"hard":[{"name":"a","versionRange":"1.0.0","onFailure":"abort"}]},"runtime":{"command":"plugin.exe"}}}
]}
```

```powershell
.\bin\truss.exe repair -budget 10 ring.json
```

预期（退出码 0）：

```text
feasible: true
plan.ops: [{"kind":"drop-hard","plugin":"a@1.0.0","target":"b","cost":5}]
plan.total: 5
beforeViolations: [G-001 依赖成环: a@1.0.0 → b@1.0.0]
afterViolations: []
```

`status` 为 `structural_only`：这两份样例没有 `observed` 段，G-004/G-005/G-006 未执行、`unverified=true`；
补上 `observed` 才是 `verified`。

**讲什么**：修复不是拍脑袋，是带代价的图编辑；算法含前瞻与局部搜索。
[repair-eval.md](repair-eval.md) 的 190 组随机样本中有 183 组三策略交集，局部搜索在交集上与穷举最优同代价（6.262），0 组劣于最优。

## 3. 能力越权：代码说了算

存成 `g6.json`：

```json
{"manifests":[{"apiVersion":"truss/v1","declared":{"name":"reader","version":"1.0.0","mode":"exec","sdk":true,"capabilities":{"provides":["fs.read"],"requires":["fs.read"]},"runtime":{"command":"plugin.exe"}},"observed":{"source":"build","pluginRefs":[],"capabilitiesUsed":["fs.read","fs.write"]}}]}
```

```powershell
.\bin\truss.exe check g6.json
```

预期（退出码 1）：

```text
G-006  declared.capabilities  代码使用了未在 requires 中声明的能力 "fs.write"
```

**讲什么**：`observed.capabilitiesUsed` 是构建期扫源码得到的**证据**，不是作者自述；
`truss build` 对 Go 源码做 AST 扫描（Python 目标不扫描，不会生成这项证据）。安装包里没有源码，所以证据只能在构建时产生。

## 4. 构建并安装一个真插件

工作台「构建插件」页现在是只读视图；实际构建走 CLI。以带两个工具、读写插件数据的 `reader`（Python）为例，
建 `reader/plugin.json` 与 `reader/plugin.py`：

```json
{
  "name": "reader", "version": "1.0.0", "publisher": "github.com/me",
  "capabilities": {"requires": ["fs.read", "fs.write"]},
  "tools": [
    {"name": "WriteNote", "description": "write note.txt", "inputSchema": {"type": "object"}, "outputSchema": {"type": "object"}},
    {"name": "ReadNote", "description": "read note.txt", "inputSchema": {"type": "object"}, "outputSchema": {"type": "object"}}
  ]
}
```

```python
from truss_sdk import Plugin, Tool, read_file, write_file, serve


def write_note(_data):
    write_file("plugin:note.txt", "hello from note")
    return {"ok": True}


def read_note(_data):
    return {"text": read_file("plugin:note.txt").decode("utf-8")}


serve(Plugin(name="reader", tools=[Tool("WriteNote", write_note), Tool("ReadNote", read_note)]))
```

```powershell
# 默认打包到当前目录的 .truss/.temp/reader-python.zip；python 目标不需要 Go 工具链
.\bin\truss.exe build --target=python reader

# 方式 A：工作台「插件管理」→「安装本地 zip」选 reader-python.zip
# 方式 B：CLI 安装
.\bin\truss.exe plugin install .truss\.temp\reader-python.zip
```

安装响应带 `activated: true`（表示宿主运行时栈已 reload，**不是**插件进程已启动）。
刷新插件列表后状态为 `pending`；点该行「启动」（或 `.\bin\truss.exe plugin open reader`）后变为 `running`。
工作台的内嵌插件（`dev-workflow`、`cr-ledger`）可在「插件管理」页直接安装，不需要 zip。

**讲什么**：安装走完整链路——zip 解析 → Gate 校验 → 落盘 → reload；启动是按需的（打开时才启动依赖闭包）。
Gate 拒绝时返回 400 + 结构化 `violations`，调用方可以按规则 ID 自修。

## 5. 能力调用审计

```powershell
.\bin\truss.exe plugin call reader WriteNote   # → {"ok": true}
.\bin\truss.exe plugin call reader ReadNote    # → {"text": "hello from note"}

# 工作台「日志查看」页，或：
.\bin\truss.exe logs -lines 20
```

预期事件（字段顺序可能不同）：

```text
capability.call {"cap":"fs.write","path":"plugin:note.txt","plugin":"github.com/me/reader"}
capability.call {"cap":"fs.read","path":"plugin:note.txt","plugin":"github.com/me/reader"}
plugin.standalone_call {"plugin":"reader","status":"ok","tool":"ReadNote",...}
```

**讲什么**：每一次能力操作都被宿主记录，身份由令牌解析而不是请求体自报。
**这是能力网关与审计链路最直接的证据**：不是禁止插件做所有事，而是让它做的每件事都留痕。

## 6. 卸载：默认保留数据，显式清空

工作台「插件管理」→ 该行「卸载」，或：

```powershell
.\bin\truss.exe plugin uninstall reader
```

默认删除插件记录与产物，但**保留** `<data>/.data/<publisher>/<name>/`（升级复用数据；standalone 实例数据在 `instances/standalone/` 下）。
要连数据目录一起删，必须显式 purge（`<id>` 从 `truss plugin list` 取）：

```powershell
.\bin\truss.exe api DELETE "/v1/plugins/<id>?purge=1"
```

**讲什么**：升级要复用数据目录，所以默认不删；要“清干净”必须显式表达。

## 7. 收尾

```powershell
# 先停宿主（前台 Ctrl+C，或在另一终端执行 truss stop），再删除数据目录
.\bin\truss.exe stop
Remove-Item -Recurse -Force .\bin\.truss
```

数据目录删掉后，下次启动会重新初始化。若用 `-data` / `TRUSS_DATA`，请清理对应目录。

## 常见问题

| 现象 | 原因 | 处理 |
|---|---|---|
| `数据目录已被另一个 truss 进程占用` | 已有实例在跑 | 用 `truss status` 查看、`truss stop` 停止该实例，不要删除活锁；PID 已死的残留锁会自动回收 |
| 端口顺延 | 7777 被占用 | 看日志里的 `端口被占用，已自动顺延` 与 `actual=` 实际端口（最多顺延 2 个） |
| `Access is denied` | 数据目录 / 构建缓存所在位置在受限环境不可写 | 确认宿主与 CLI 用同一个可写 `-data` / `TRUSS_DATA`；设置可写 `GOCACHE`，`truss build` 可用 `-out` / `-work` 指定输出与临时目录 |
| 403 `令牌无效` | CLI 与宿主的 dataDir 不一致，或工作台会话 / CSRF 失效 | 让宿主与 CLI 用同一个 `-data` / `TRUSS_DATA`；工作台本机默认直接访问 `/workbench/` 即可，严格模式/会话失效时用 `truss workbench` 重新申请一次性 ticket 登录。`admin.token` 在 `<data>/admin.token`，宿主重启会复用，不会自动轮换 |
