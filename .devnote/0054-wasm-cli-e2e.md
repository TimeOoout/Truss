# 0054 · wasm CLI 端到端冒烟通过

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0054",
  "title": "wasm CLI 端到端冒烟通过",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 状态：已通过（`v2.1.0-alpha`）

脚本（本地）：`.scripts/e2e_wasm_smoke.py`。真实链路：

1. 临时 Go 插件（module replace 到本仓库 `truss/sdk`，`plugin.json` 声明 `Echo` 工具）→
   `truss.exe build --target=wasm --go <go> --out … --work … <pluginDir>`
   → 生成 `plugin-wasm.zip`（1,324,585 B，sha256 `f9984e87…`）与 manifest；
2. 启动真实 `truss.exe -addr 127.0.0.1:17919 -data <temp> -idle-timeout 0`，等待 `/healthz` 与 `admin.token`；
3. 用管理员令牌 `POST /v1/plugins/install` 原始 zip → `200 activated:true`（id `01a2898f…`，plugin `e2e-wasm@1.0.0`）；
4. 写临时项目 `truss.project/project.json` + `workflow.dag.json`（插件节点 `echo` → `Echo`，输入 `{"x":"hello"}`），
   `POST /v1/project/run` → `200`，步骤输出：
   ```json
   {"id":"echo","status":"ok","output":{"echo":{"x":"hello"},"from":"wasm"}}
   ```
   （runId `20261218-142955-ef13`）。

这覆盖了 **build CLI → zip/manifest → host HTTP/registry → 调度器/工作流 → wasm runtime/auth 插件调用** 的完整路径。
本轮只做了这条手工冒烟脚本，尚未固化成常驻自动测试；Python SDK 的新 API 也还没有跑真宿主 E2E。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
