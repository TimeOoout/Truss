# 0109 内嵌 DSH 插件指南与移除内嵌 site-workflow（v2.7.8-alpha 补丁）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0109",
  "title": "内嵌 DSH 插件指南与移除内嵌 site-workflow（v2.7.8-alpha 补丁）",
  "date": "2026-12-30",
  "status": "accepted",
  "milestones": [],
  "roundId": "20261230T062126-10ff34b3",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

## 背景

`v2.7.7-alpha` 落地了 DSH 按项目/会话路由后，留下两个后续事项：

1. DSH 插件/bundle 的编写知识只散落在 `docs/agent-hooks.md`、devnote 与生成器代码里；用户要求内嵌一份指南告诉 agent 怎么编写/排查 DSH 插件（不额外导出预构建 zip）。
2. 用户要求去掉 exe 内嵌的 `site-workflow`：它只服务本仓库文档站（Pages / `page` workflow）构建，不应占据单 exe 的 `--builtin` 列表与体积。

移除内嵌后 CI/Release 又暴露两处回归：自检脚本把 `site-workflow` 从源码构建列表也删了，导致 `project.json` 声明的 `github.com/timeooout/site-workflow@1.1.8` 未安装（P-018）；`v2.7.7-alpha` 的 `main` 推送因 SSH 超时失败，Release 校验发现 tag 不在 `origin/main`。按用户指示改为 PATCH+1 发布 `v2.7.8-alpha`。

## 备选方案

- **导出预构建 DSH 插件 zip**：需要维护与 DSH 版本精确匹配的第二份产物；当前 `truss hook install --host dsh` 已现场生成两个 bundle 源码并输出安装提示，预打包容易漂移。否决，改用内嵌文档。
- **在 `docs/agent-hooks.md` 追加一节**：会与“路由/实例注册表/`hook.json`”主文档内容混杂；独立 topic 可被 `truss docs dsh-plugin` 与 MCP `truss://doc/dsh-plugin` 单独发现。采用独立 `docs/dsh-plugin.md` + `contractdocs` topic。
- **把 `site-workflow` 源码整体删除**：Pages 与 `page` workflow 仍需要它构建文档站；只从 exe 内嵌列表移除、保留仓库源码，并从源码构建安装。
- **直接删 `project.json` 中的 site-workflow**：会破坏 `page` 工作流；保持声明并按需从源码构建安装。
- **继续强推 `v2.7.7-alpha`**：用户已授权改为 PATCH+1 发布新版本，避免移动已发布版本 tag 的语义问题；采用 `v2.7.8-alpha`。

## 决策

1. **新增内嵌专题 `dsh-plugin`**：
   - 文件 `docs/dsh-plugin.md`；`contractdocs` topic `dsh-plugin`（描述“DSH 插件 / bundle 编写、安装与排查”），`Files: ["dsh-plugin.md"]`。
   - MCP `resources/list` 自动枚举 `truss://doc/dsh-plugin`；新增固定 guide `truss://guide/dsh-plugin`，`resources/read` 与 `truss docs dsh-plugin` 共用 `contractdocs.ReadTopic`。
   - 内容覆盖：bundle 目录/`package.json`（`dsh.bundle.patch`、exports、精确版本依赖、locale/icon）、`cordis.patch.yml`（覆盖/insert/`disabled`/schema 校验）、Cordis 模块契约（`name`/`inject`/`apply`/`ctx.effect`）、Agent scope（`agent/created`、`agent.ctx.plugin`、`agent/disposed`、激活时补挂、`serverName` 作用域）、`plugin_manager` 生命周期、Truss 两个 bundle 的源码/生成器与重新生成流程、排查项（依赖版本、`serverName` 冲突、更新不生效、权限、不要把本机信息写进公开文档）。
   - `truss docs` 帮助列表、`truss-dsh-setup.md`（新 exe 生成时指向 `truss docs dsh-plugin`）、`docs/mcp.md` 资源表与 topic 列表、README 文档表、`AGENTS.md` 模板同步。
2. **移除 exe 内嵌 `site-workflow`**：
   - `cmd/truss/builtin_bundles.go` 的 `builtinBundleDirs` 只保留 `dev-workflow`、`cr-ledger`；`truss-plugins/embed.go` 的 `go:embed` 收窄为 `timeooout-dev-workflow`/`timeooout-cr-ledger` 的 `plugin.json` 与顶层 `.py`（不再匹配 `timeooout-*`）。
   - `plugin install --builtin site-workflow` 报错并列出可用 `cr-ledger, dev-workflow`；测试断言内嵌数量为 2 且该 id 报错。
   - 帮助/`plugin.go` 文案、`docs/quickstart.md`、README、`CONTRIBUTING.md`、`truss-plugins/timeooout-site-workflow/README.md` 同步说明“仅用于本站构建、需从源码构建安装”。
   - 自检脚本 `repo_workflow_selfcheck.py` 保留 `timeooout-site-workflow` 的**源码构建并安装**步骤（不依赖内嵌），修复 P-018；仓库 `truss.project/project.json` 与 `page.json` 保持对 `site-workflow` 的引用。
3. **发布修复**：
   - 修复 `cr_ledger` 与 ROADMAP 生成块不同步：ledger 升到 `v2.7.8-alpha`（版本/stageNote/acceptanceBaseline/readmeStatus），执行 `cr_ledger.py render`，`check` 通过。
   - 新增 `.github/release-notes/v2.7.8-alpha.md`（只写通用行为与验证，不含本机路径/实例 ID/PID/具体项目名）。
   - 推送 `main` 与 `v2.7.8-alpha` tag，由 Release workflow 构建 prerelease。（`v2.7.7-alpha` 的 main 推送曾因 SSH 超时失败，Release 因此校验失败；本次先确保 main 到达再推 tag。）
4. **版本**：`v2.7.7-alpha → v2.7.8-alpha`（PATCH +1）；不重写 `v2.7.7-alpha` 的已有 Release 记录，以新版本为准。

## 后果

- `truss docs dsh-plugin` 与 MCP `truss://doc/dsh-plugin` 成为 DSH 插件编写/排查的单入口；安装提示指向它，agent 无需翻仓库源码即可按规范编写 bundle。
- exe 不再包含 `site-workflow` 源码；`--builtin` 只剩 `dev-workflow`、`cr-ledger`。单 exe 体积略减，`site-workflow` 的消费方需从仓库源码构建安装（Pages 与 `page` 流程在仓库内仍可用）。
- 自检脚本重新从源码构建 `site-workflow`，CI/Release 的 P-018 回归消除；`main`/tag 同步与 CR ledger 版本块一致，Release 可正常发布。
- 新版本 `v2.7.8-alpha` 包含 `v2.7.7-alpha` 的全部 DSH 路由能力，外加内嵌 DSH 插件指南与内嵌 `site-workflow` 移除；升级旧 exe 后即可用 `truss docs dsh-plugin`。

## 验证

- `truss run -workflow default .`：run `20261230-071140-fd28` 通过（check / test / vet / cross-build / doc-sync / cr / cr-fix / consolidate 全 ok；随后以 `v2.7.8-alpha` 重新构建并复验）。
- `truss run -workflow devnote .`：run `20261230-072106-b86f` 通过（records-validate：109 份 devnote、120 份 journal；index-build changed 2；recheck OK）。
- `cr_ledger.py check` 通过（rounds=20, findings=375, fixed=321, p3_backlog=22, policy_blockers=0）。
- `truss docs dsh-plugin` 正常输出；`truss docs` 列出 `dsh-plugin`；MCP `truss://doc/dsh-plugin` / `truss://guide/dsh-plugin` 资源由 `resources/list` 枚举（测试覆盖）。
- `truss plugin install --builtin site-workflow` 报错并列出 `cr-ledger, dev-workflow`；`repo_workflow_selfcheck.py` 从源码构建安装 `dev-workflow` / `site-workflow` / `cr-ledger`。
