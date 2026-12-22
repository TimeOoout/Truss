# 0047 · Python 解释器自动下载进 toolchain（Windows/amd64 第一版）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0047",
  "title": "Python 解释器自动下载进 toolchain（Windows/amd64 第一版）",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 状态：已实现（`v2.1.0-alpha`）；wasm/wazero 因当前环境无网络未引入

## Python

- `internal/toolchain/python.go`：
  - `PinnedPythonVersion = "3.12.10"`（3.12 最后一个带官方二进制包的维护版）；
  - `PythonPinned("windows","amd64")` 返回 URL `https://www.python.org/ftp/python/3.12.10/python-3.12.10-embed-amd64.zip` 与内置 SHA-256 `4acbed6dd1c744b0376e3b1cf57ce906f9dc9e95e68824584c8099a63025a3c3`（与公开的 python.org sigstore messageDigest 引用一致；本环境无外网，未实际下载验证，联网环境发布前应复核）；
  - `EnsurePython(ctx, toolchainRoot, archive, client)`：已有 `python.exe` 直接返回；压缩包不存在或哈希不符则下载（`Download` 的哈希/分块/重试复用）；`extract` 解压防路径穿越；落盘 `<toolchainRoot>/python/3.12.10/python.exe`；
  - 其他平台 `ErrNotPinned`（不下载未验证哈希）；只支持 stdlib 的 embeddable zip（无 pip/venv）。
- app 解析顺序（`stack.pythonInterpreter`）：**`TRUSS_PYTHON` → 托管 toolchain → PATH 的 python3/python → 自动下载**；
  - 下载失败会明确报错并提示设置 `TRUSS_PYTHON` 或安装 python；
  - `runtime.NewPythonFromManifestWithInterpreter`（app 用）与 `PythonOnPath`；`py` 启动器仍支持 `-3`。
- 测试：`TestPythonPinned`、`TestEnsurePythonDownloadsAndVerifies`（本地 httptest 假 zip + SHA-256）、`TestPythonInterpreterPriority`（TRUSS_PYTHON > managed）。本机全量 **345 pass（270 顶层 + 75 子测试，skip 1；需设置 TRUSS_PYTHON）**，release 9,453,056 B。
- 未做：Linux/macOS Python 归档；venv/pip；联网实测 hash/下载（本机网络被沙箱阻断，`go get` 与 python.org 下载都超时）。

## wazero / 许可证（重要：本轮未引入依赖）

- `go list -m github.com/tetratelabs/wazero@latest` 与 curl 访问 python.org/proxy.golang.org 均连接超时；**本地模块缓存没有 wazero**。因此本轮**没有**修改 `go.mod`/`go.sum`，没有伪造 wasm 运行时或依赖；引入 wazero 的代码留待有网络/拿到模块后做。
- 新增 `docs/licenses.md` 记录许可证约束：当前 Go 依赖=0；Python 归档运行时不随 Truss 分发（由 toolchain 下载官方包，包内含 PSF LICENSE.txt）；计划引入的 wazero 为 Apache-2.0，引入时必须补 `THIRD_PARTY_NOTICES` 并更新“零第三方依赖”验收基线；项目自身的开源许可证仍需维护者决定（本轮未擅自添加顶层 LICENSE）。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
