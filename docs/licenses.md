# 许可证与第三方依赖（工作记录，2026-12-18）

> 这是工程记录，不是法律意见。项目自身采用什么开源许可证尚未由维护者决定；本文件不替代顶层 `LICENSE`。

## 现状（v2.1.0-alpha）

- **Go 模块第三方依赖：0**（`go.mod` 只有 module/go 指令，`go.sum` 为空）。引入第三方 Go 模块会改变 ROADMAP 的“零第三方依赖”验收基线，须先有 `.devnote` 论证。
- **运行时下载的外部产物**：
  - Go 工具链：由 `internal/toolchain` 按内置 SHA-256 下载官方 Go 发行包（BSD-3-Clause；包内自带 LICENSE）。
  - Python（Windows/amd64 embeddable zip，3.12.10）：由 `internal/toolchain` 按内置 SHA-256 下载官方 Python 包（PSF License；包内自带 LICENSE.txt）。Truss 不把 Python 二进制打进自己的发行物，但使用/再分发时需遵守 PSF License。
- **计划中的 wazero**（ROADMAP M10）：Apache-2.0。当前环境无网络、未引入；引入时须：
  1. 在 `.devnote` 记录选型、版本、体积/许可证/CVE 责任；
  2. 在仓库补 `THIRD_PARTY_NOTICES.md`（及 Apache-2.0 许可文本）并更新 README/ROADMAP 的“零第三方依赖”表述；
  3. `go.mod`/`go.sum` 锁定版本，依赖更新走评审。
- **项目自身许可证**：待维护者选择（如 MIT / Apache-2.0）。在决定前仓库没有顶层 `LICENSE`，不能对外声称已开源。

## 外部资产来源的规矩

- 下载哈希必须内置在代码里、来自官方发布页/Sigstore，不从下载源动态取；已存在的压缩包也要校验；不内置哈希的平台拒绝对话。
- 任何新增下载源/镜像必须与同一内置哈希匹配；新增平台先补哈希再启用。
- 记录使用的官方发布页、版本、许可证与哈希来源（见 `.devnote/0046`、`0047`）。
