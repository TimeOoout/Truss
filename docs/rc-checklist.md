# Truss v1.0.9-rc.4 · 跨机验证清单

> 目标：在**另一台干净的 Windows x64** 上确认「拷过去就能跑」。
> 环境要求：Windows 10/11 x64、有写权限的目录、7777 端口空闲。
> **不需要安装 Go**——插件 zip 已经编好。

## 0. 准备

把整个 `rc/` 目录拷到目标机器，例如 `D:\truss-test\`：

```
rc/
├── truss.exe
├── plugins/hello-exec.zip
├── plugins/reader-exec.zip
├── plugins/writer-exec.zip
├── demo.md
└── CHECKLIST.md      ← 本文件
```

在该目录打开 PowerShell，运行：

```powershell
.\truss.exe
```

看到两行日志即启动成功：

```text
INFO registry opened root=...\rc\.truss installed=0
INFO truss started addr=127.0.0.1:7777
```

## 1. 页面与概览

- [ ] 浏览器打开 `http://127.0.0.1:7777/`，能看到顶部「版本 v1.0.9-rc.4 · 数据目录 ...」
- [ ] 「概览」标签显示：已安装 0、运行中 0、能力调用 0

## 2. 校验与修复

- [ ] 选 **结构错误合集** → 校验 → 出现 M-002 / M-013 / M-021 / M-022
- [ ] 选 **互为依赖（环）** → 修复 → 计划里是 `drop-hard`，`feasible=true`
- [ ] 选 **能力越权（G-006）** → 校验 → 出现 `G-006 代码使用了未声明的能力 "fs.write"`

## 3. 安装插件

- [ ] 「插件」→ 选 `plugins/hello-exec.zip` → 安装
- [ ] 响应里 `activated: true`
- [ ] 列表出现 `hello 1.0.0`，状态 `running`
- [ ] 点「详情」→ 能看到清单原文，`observed.capabilitiesUsed` 为 `[]`

## 4. 能力与审计

- [ ] 安装 `reader-exec.zip` → 状态 `running`
- [ ] 安装 `writer-exec.zip` → 状态 `running`（它的启动钩子会写 `boot.txt`）
- [ ] 「事件」→ 刷新日志 → 能看到 `capability.call`，`plugin` 字段是 `writer`
- [ ] 数据目录里确实出现 `boot.txt`：
      `.truss\.data\github.com\timeooout\writer\boot.txt`

## 5. 卸载

- [ ] 不勾「同时删除数据」→ 卸载 `writer` → 插件消失，但 `writer` 数据目录**还在**
- [ ] 勾选它 → 卸载 `reader` → 数据目录**被删除**

## 6. 异常路径（可选，但建议试）

- [ ] 另开一个终端，在**同一目录**再启动一次 `truss.exe` → 应报「数据目录已被另一个 truss 进程占用」
- [ ] 关掉第一个进程，再启动 → 能正常起来（说明残留锁被自动清理）
- [ ] 把 `7777` 占用后再启动 → 日志出现「端口被占用，已自动顺延」，页面换端口

## 7. 收尾

- [ ] 关闭进程后删除 `rc\.truss` 整个目录
- [ ] 再次启动，确认能重新初始化（`installed=0`）

## 8. 从源码构建（可选，需要联网）

`sources/` 里放了三个插件的源码（`plugin.json` + `main.go`）：

```
sources/hello/   sources/reader/   sources/writer/
```

在页面「构建」页的「源码目录」里填绝对路径，例如
`D:\truss-test\rc\sources\hello`，点「构建」。

- [ ] 首次构建会**自动下载 Go 工具链**（go1.27.5，约 100 MB）到 `<data>\.toolchain\`（默认 exe 同级 `.truss`，可用 `-data` / `TRUSS_DATA` 指定）
- [ ] 下载完成后构建成功，插件包出现在 `<data>\.temp\<publisher>\<name>\`
- [ ] 勾选「构建后立即安装」，列表出现新插件

**关于自动下载**：

| 情况 | 行为 |
|---|---|
| 本机没有 Go、有网络 | 自动下载并校验 sha256，之后复用 |
| 本机 PATH 里有 Go | 托管工具链不可用时退回 PATH 的 `go` |
| 没有网络、也没有 Go | 构建失败，错误里会说明取不到工具链 |
| 想指定位置 | 环境变量 `TRUSS_TOOLCHAIN_DIR`（优先于 dataDir） |

> `python` 目标只打包 `plugin.py` 与 SDK，不调用 Go 编译器，也不会解析或下载 Go 工具链；只有 `exec` / `wasm` 目标才需要 Go。

> 只想验证「安装 + 运行」的话可以跳过本节——`plugins/` 里的 zip 已经编好。

## 结果记录

请回填：

| 项 | 结果 | 备注 |
|---|---|---|
| 启动 | ✅ / ❌ | |
| 页面 | | |
| 校验/修复 | | |
| 安装 hello | | |
| 审计日志 | | |
| 卸载（保留 / purge） | | |
| 单实例 / 端口顺延 | | |

如果失败，请附上：

1. 终端里最后 20 行输出；
2. `rc\.truss\.log\<会话>\events-*.jsonl` 的最后几行；
3. 出错时的页面截图。

## 已知限制

- 只验证 **Windows x64**；Linux/macOS 未验证（交叉编译需要单独处理插件产物）。
- 页面「构建」功能需要本机有 Go（或联网下载工具链）；只做安装演示时用不到。
- 程序未签名，首次运行可能被 SmartScreen 拦一次，选「仍要运行」。
- 托管 Go 工具链目录跟随 Truss 数据目录的 `<data>\.toolchain`（`truss build` 新增 `-data`，默认与宿主相同的 `defaultDataDir`；REPL 内也会转发宿主 `-data`）；
  `TRUSS_TOOLCHAIN_DIR` 仍可显式覆盖。
