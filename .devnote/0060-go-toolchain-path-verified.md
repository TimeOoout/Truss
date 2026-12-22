# 0060 · 新 Go toolchain 路径实测 + 版本升到 v2.1.1-alpha

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0060",
  "title": "新 Go toolchain 路径实测 + 版本升到 v2.1.1-alpha",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18

## Go toolchain 实测

- 删除旧 `.truss/.toolchain/go`；在项目根不设 `TRUSS_PYTHON`/`TRUSS_TOOLCHAIN_DIR`、不传 `--go` 运行真实 CLI：
  `truss.exe build --target=wasm --out … --work … .cache/e2e-wasm-smoke/plugin`
- 宿主自动下载 Go 归档，成功构建 wasm zip（sha256 `f9984e87…`，与之前用显式 Go 路径构建一致）；
- 新路径确实存在：`.truss/.toolchain/go/1.27.5/go/bin/go.exe` → `go version go1.27.5 windows/amd64`；
- 期间修正：`a.Version` 原为 `go1.27.5`，目录名带 `go` 会变成 `go/go1.27.5`；现在 `GoBinary`/解压目录剥离 `go` 前缀，与 Python 的 `python/3.12.10` 对齐；归档文件仍为 `<root>/go/go1.27.5.zip`。

## 版本

按 ROADMAP §0.2「完成一个小 milestone → PATCH +1」：M22 已完成后当前开发周期版本升为 **v2.1.1-alpha**（文件头不批量追平，后续实质编辑文件使用新版本）。release 构建改用 `-X main.version=v2.1.1-alpha`。

全量 **348 pass（273 顶层 + 75 子测试，1 skip）**，release 12,182,016 B。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
