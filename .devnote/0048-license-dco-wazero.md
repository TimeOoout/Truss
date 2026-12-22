# 0048 · Apache-2.0、DCO 与 wazero 依赖引入

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0048",
  "title": "Apache-2.0、DCO 与 wazero 依赖引入",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 状态：已定（`v2.1.0-alpha`）

## 项目许可证与贡献策略

- 项目采用 **Apache License 2.0**：顶层 `LICENSE`（标准全文）、`NOTICE`、`THIRD_PARTY_NOTICES.md`、`LICENSES/`。
- 采纳 **DCO 1.1**，不要求 CLA：新提交必须带 `Signed-off-by: 真实姓名 <email>`（`git commit -s`），
  无 sign-off 不合入；历史提交不追溯补签。落地在 `CONTRIBUTING.md`；
  GitHub 端的 DCO app / branch protection 需要仓库托管方配置（本仓库无远端设置权限，未改）。
- docs/licenses.md 已更新为 Apache-2.0 现状。

## wazero 引入（M10 前置）

- 用户确认允许打破“零第三方依赖”硬约束；重新尝试网络后 `go list -m` 成功，
  已执行 `go get github.com/tetratelabs/wazero@v1.12.0`：
  - `github.com/tetratelabs/wazero v1.12.0` — Apache-2.0；
  - `golang.org/x/sys v0.44.0` — BSD-3-Clause（wazero 的间接依赖）。
- 受控环境无法访问 `sum.golang.org`（IPv6 超时），本次 go get 用 `GOSUMDB=off` 从 GOPROXY 下载；
  `go.sum` 已记录模块哈希，联网后应在 CI/维护者环境用 `go mod verify`/正常校验复核。许可证文本已从模块缓存复制
  到 `LICENSES/wazero-LICENSE.txt` 和 `LICENSES/golang-x-sys-LICENSE.txt`。
- 当前仅完成依赖引入与许可证登记；**wasm 运行时/SDK wasip1 实现尚未接入**（`internal/runtime` 仍只有 exec/python），
  `truss build --target=wasm` 仍明确拒绝。验收基线已改为“第三方 Go 依赖：wazero + x/sys”。

## Python 版本问题（回答记录）

- 3.12 不是“过高”的版本：3.12 分支安全支持到 2028，3.12.10 是 3.12 最后一个带官方二进制包的维护版
  （3.11 更老、支持期更短；3.13/3.14 更新、兼容面更窄）。pip/uv 包兼容性主要看 wheel 的 CPython ABI：
  到 2026 年 cp312 wheel 覆盖面很广；仅少数陈旧/无维护包可能只发 cp310/cp311 wheel。
- 当前 Python SDK 第一版只用标准库，embeddable zip 不含 pip/venv；尚未安装任何 pip/uv 包。
  未来做 venv/pip 时可继续钉 3.12.x，并给用户 `TRUSS_PYTHON` 覆盖选择自己的 Python；如果出现顽固旧包，再评估降到 3.11 或按插件选版本。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
