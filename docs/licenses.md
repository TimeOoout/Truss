# 许可证与第三方依赖（工作记录，2026-12-18）

> 这是工程记录，不是法律意见。项目自身采用什么开源许可证尚未由维护者决定；本文件不替代顶层 `LICENSE`。

## 现状（v2.1.0-alpha）

- **项目许可证：Apache License 2.0**（顶层 `LICENSE`、`NOTICE`、`THIRD_PARTY_NOTICES.md`、`LICENSES/`）；贡献采用 **DCO 1.1**（`CONTRIBUTING.md`），不要求 CLA。
- **Go 模块第三方依赖**：`github.com/tetratelabs/wazero v1.12.0`（Apache-2.0）与 `golang.org/x/sys v0.44.0`（BSD-3-Clause，间接依赖）。wazero 已论证（`.devnote/0048`）并写入 `go.mod`/`go.sum`，已用于 wasm 运行时第一版（`.devnote/0049`）。
- **运行时下载的外部产物**：
  - Go 工具链：由 `internal/platform/toolchain` 按内置 SHA-256 下载官方 Go 发行包（BSD-3-Clause；包内自带 LICENSE）。
  - Python（Windows/amd64 embeddable zip，3.12.10）：由 `internal/platform/toolchain` 按内置 SHA-256 下载官方 Python 包（PSF License；包内自带 LICENSE.txt）。Truss 不把 Python 二进制打进自己的发行物，但使用/再分发时需遵守 PSF License。
- **wazero（ROADMAP M10）**：v1.12.0，Apache-2.0；已写入 go.mod/go.sum 并在 THIRD_PARTY_NOTICES 登记，许可文本在 LICENSES/。引入限已论证；后续升级走评审与 CVE 关注。

## 外部资产来源的规矩

- 下载哈希必须内置在代码里、来自官方发布页/Sigstore，不从下载源动态取；已存在的压缩包也要校验；不内置哈希的平台拒绝对话。
- 任何新增下载源/镜像必须与同一内置哈希匹配；新增平台先补哈希再启用。
- 记录使用的官方发布页、版本、许可证与哈希来源（见 `.devnote/0046`、`0047`）。
