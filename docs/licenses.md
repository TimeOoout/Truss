# 许可证与第三方依赖（工作记录）

> 对应版本：v2.7.11-alpha（最后核对 2027-01-02）

> 这是工程记录，不是法律意见；不替代顶层 `LICENSE`。

## 现状（v2.7.11-alpha）

- **项目许可证：Apache License 2.0**（顶层 `LICENSE`、`NOTICE`、`THIRD_PARTY_NOTICES.md`、`LICENSES/`）；贡献采用 **DCO 1.1**（`CONTRIBUTING.md`），不要求 CLA。
- **Go 模块第三方依赖**：`github.com/tetratelabs/wazero v1.12.0`（Apache-2.0，wasm 运行时）与 `golang.org/x/sys v0.44.0`（BSD-3-Clause；直接依赖，用于 Windows ACL、进程/锁与终端实现）。wazero 已论证（`.devnote/0048`）并写入 `go.mod`/`go.sum`，用于 wasm 运行时（`.devnote/0049`）；许可证文本在 `LICENSES/`。后续升级走评审与 CVE 关注。
- **运行时下载的外部产物**：
  - Go 工具链（`go1.27.5`）：由 `internal/platform/toolchain` 按内置 SHA-256 下载官方 Go 发行包（BSD-3-Clause；包内自带 LICENSE）。覆盖 linux/amd64、linux/arm64、darwin/amd64、darwin/arm64、windows/amd64、windows/arm64；来源为官方 `dl.google.com` 与同哈希镜像。
  - Python（3.12.10）：托管默认使用 astral-sh/python-build-standalone `20250409` 的 `install_only` tar.gz，覆盖 Windows/amd64、Linux/amd64、Linux/arm64（SHA-256 固定，带 venv/pip）；CPython 为 PSF License，归档内附许可证。旧的 python.org embeddable zip 已不再作为托管默认。Truss 不把 Python 二进制打进自己的发行物，但使用/再分发时需遵守 PSF License。

## 外部资产来源的规矩

- 下载哈希必须内置在代码里、来自官方发布页/Sigstore，不从下载源动态取；已存在的压缩包也要校验；不内置哈希的平台拒绝下载。
- 任何新增下载源/镜像必须与同一内置哈希匹配；新增平台先补哈希再启用。
- 记录使用的官方发布页、版本、许可证与哈希来源（历史取舍见 `.devnote/0011`、`0046`–`0048`；Python 托管发行版现状见 `docs/sdk-capabilities.md`）。
