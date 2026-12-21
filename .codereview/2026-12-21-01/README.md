# Truss Code Review · 2026-12-21-01（第十三轮 / v2.5.6-beta.1 · 独立评审）

- **评审日期**：2026-12-21
- **评审版本**：`v2.5.6-beta.1`
- **基线**：`0a626c7`（评审开始时工作区干净）
- **范围**：M31–M35 功能面收口增量评审——quickstart / template / roadmap check、M32 权限申请与审批（wasm 桥、runId、审计）、M33 REPL 与后台宿主、M34 多项目共享宿主（全局 data、项目 token/上下文/审批隔离）、M35 项目级 runtime 与跨项目插件 workflow 并发，以及项目 runtime 缓存刷新修复 `0a626c7`。
- **来源**：独立评审待提交（本文件为开局模板）
- **验证**：待评审填写

## 评审重点

- M31：quickstart 单 exe 路径、template export/import、workflow add / ROADMAP 同步、first-party builtin bundle、docs/explain
- M32：manifest 上限、approvals enabled/approver、once/run scope、runId 关联与撤销、审计事件、Go/Python/wasm SDK 请求路径
- M33：REPL 与 CLI 复用/参数注入、EOF 与 quit、`serve -daemon` 的 PID/日志/停止、Windows/Linux 脱离终端
- M34：exe 同级 global data、`-data`/`TRUSS_DATA`、项目 token 文件与权限、admin vs project token、项目上下文切换、CLI `--project`、REPL `project use`、运行历史
- M35：项目级 runtime stack、按插件 token 路由 capability/plugin.call/bus/permission、跨项目并发、同项目串行、插件安装/卸载后的 runtime 重建
- 文档与版本：ROADMAP SSOT、ledger 版本/基线、devnote 索引、CI/site check、DCO

## 结论摘要

待独立评审后填写：P0 / P1 / P2 / P3 与 CR findings。

## 修订记录

- 2026-12-21：开启第十三轮 CR（`v2.5.6-beta.1`），基线 `0a626c7`；等待独立评审。