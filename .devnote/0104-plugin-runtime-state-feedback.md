# 0104 009–014 反馈：插件运行时、数据目录与注册表恢复

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0104",
  "title": "009–014 反馈：插件运行时、数据目录与注册表恢复",
  "date": "2026-12-29",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

## 背景

Bot-Lienis 在 v2.7.3-alpha 上运行多个 Python 插件，并在更新 Truss 后集中提交了
009–014 六条反馈：

- 009：更新脚本重命名 `truss.exe`，导致依赖固定 exe 路径的外部入口失效。
- 010：在低权限/沙箱环境下，宿主和 CLI 写 `.truss` 状态文件报 `Access is denied`，
  报错散落且容易误判为项目损坏。
- 011：`index.json` 丢失/被清空后，已安装插件在列表里全部消失，尽管 `.plugin`
  产物和 manifest 仍在。
- 012：`projects/<id>` 等状态目录被子项拒绝删除的 ACL 挡住，缺一个能恢复或自保的入口。
- 013：Windows 下每个 Python 插件子进程都弹出控制台黑框。
- 014：无法在构建源里为插件声明启动参数/解释器，`TRUSS_PYTHON` 只能全局设置。

同时确认了一个产品侧的空缺：带 Web UI 的插件装好后，agent 不会主动告诉用户
如何打开插件 UI。

## 备选方案

- **009**：A. Truss 更新/启动逻辑兼容旧 exe 名；B. 由项目侧更新脚本和入口管理维护
  稳定 `truss.exe`。采用 B——这是部署方式问题，不是 Truss 运行时缺陷；README 已说明
  下载后重命名为 `truss.exe`。
- **010**：A. 只改报错文案；B. 统一权限错误识别与提示 + 启动可写预检 + README 排查；
  C. 自动修改/撤销沙箱 ACL。采用 B；不做 C，沙箱 ACL 属于宿主环境，Truss 不应越过边界。
- **011**：A. 要求用户手动重装；B. `index.json` 缺失或为空、且 `.plugin` 下存在
  `manifest.json` 时自动重扫并原子写回；C. 对损坏的 `index.json` 也自动备份重建。
  采用 B；C 留待另行确认，默认仍报错并保留现场。
- **012**：A. 新增 `truss state reset`，新建数据目录并保留旧目录；B. Truss 负责自有
  数据目录的权限自保：创建时确保当前用户可写可删，启动时 best-effort 自检/修复，
  无法修复时清晰报错。采用 B（用户明确倾向），不新增 reset 命令。
- **013**：A. 改用 `pythonw.exe` 或让用户配 `TRUSS_PYTHON`；B. 所有由 Truss 拉起的
  子进程默认隐藏窗口（`CREATE_NO_WINDOW` + `HideWindow`）。采用 B，覆盖主进程、
  Python 探活、venv/pip 辅助进程。
- **014**：A. 同时引入 `python.interpreter` 和启动参数；B. 只把构建源 `args` 暴露到
  `declared.runtime.args`，解释器字段暂缓。采用 B；013 已消除用 `pythonw.exe`
  避黑框的主要动机。
- **UI 提示**：A. 只写在文档里等用户自己查；B. README 与 agent 协议明确要求 agent
  在装好带 UI 插件后主动告知打开方式。采用 B。

## 决策

1. **009 不改 Truss**。由 Bot-Lienis 维护稳定的 `truss.exe` 入口；Truss README 保留
   “下载后重命名为 `truss.exe`”说明。反馈归档时标注为项目侧。
2. **010**：统一识别 `Access is denied` 等权限错误，错误信息附上数据目录、
   `-data`/`TRUSS_DATA` 指向建议、普通终端/可写目录排查提示；宿主启动做数据目录
   可写预检，覆盖管理员令牌、项目令牌、日志会话目录、实例锁与 `serve -daemon`
   的 PID/日志写入；README 补“低权限/受限目录”一节。不自动改沙箱 ACL。
3. **011**：`registry.Open` 在 `index.json` 缺失或 `records` 为空且
   `.plugin/**/manifest.json` 存在时，扫描重建记录（目录、entry、产物哈希、
   fileHashes、installedAt；缺 ID 重新生成 UUIDv7）并原子写回；非法/半装目录跳过
   并记警告；已有非空合法索引不动；损坏索引不自动覆盖。启动日志记录从 `.plugin`
   恢复的数量；插件 `pending` 状态补充“等待首次打开（按需启动）”说明，启动失败
   保留真实错误。
4. **012**：Truss 只管理**自有 dataDir 树**：默认 exe 同级 `.truss`，或
   `-data`/`TRUSS_DATA` 指定目录，以及其下 `projects/<id>`、`.log`、`.plugin`
   等。Windows 上新建 dataDir 时直接带**保护 DACL + Low 完整性标签**（当前用户、登录
   SID、restricted capability SID、SYSTEM、Administrators）；已存在的数据树做审计与
   best-effort 修复，检测到拒绝 ACE 且当前令牌无法修复时清晰报错（其他问题在目录仍可用时
   不阻塞）。**不碰** exe 安装目录、项目源码目录、工作区根 ACL，不撤销工作区根的
   deny-delete 规则。不新增 `truss state reset`。
5. **013**：Windows 下 Truss 拉起的插件主进程、Python 解释器探活命令、venv/pip
   辅助进程统一设置 `HideWindow` + `CREATE_NO_WINDOW`；本轮不新增显示控制台的配置项。
6. **014**：构建源 `plugin.json` 增加顶层 `args`（字符串数组），构建时写入
   `declared.runtime.args`；`runtime.command` 仍由构建器写入并遵守 M-005 纯文件名规则。
   Python 插件的 `args` 追加在脚本名之后，exec/wasm 按各自进程/WASI 参数语义传递。
   同步补 `docs/manifest.md` 与 `docs/sdk-capabilities.md`。暂不引入
   `python.interpreter`，解释器仍由 `TRUSS_PYTHON`/托管 toolchain/PATH 决定。
7. **UI 提示**：README 快速开始与进阶开发补 `truss plugin ui <插件>`（或
   `publisher/name`）、`-no-open` 一次性 URL（60 秒内有效）、工作台插件页 Open UI，
   并明确 agent 装好带 UI 插件后要主动告知用户；`AGENTS.md.tmpl` 与
   `docs/plugin-ui.md` 已随本次改动更新。

## 后果

- 011/010/012/013/014 与 UI 提示已随 `v2.7.4-alpha` 实施并补测试；`v2.7.3-alpha`
  标签不移动。0105（每项目 hook 配置 + dispatcher）仍只是设计，未实现。
- 发布：`v2.7.4-alpha` 为 prerelease（tag `v2.7.4-alpha`）；本地 Go 1.27.5 构建
  `Still_Here-v2.7.4-alpha-truss.exe` `14,296,576` B（SHA-256
  `dba849bc585cff206b05b29847b218cf83beb76bcdcea53eebc3c1ae43573296`）、
  `v2.7.4-alpha.zip` `5,738,548` B（SHA-256
  `59015219cb283c11cdcd91cd93ee80d5b95ee9ec077a450f90103136630a732b`）；校验和以
  GitHub Release 的 `SHA256SUMS.txt` 为准。
- 测试重点：注册表缺失/空/损坏/无效目录/重复重启恢复；权限错误提示与启动预检；
  数据目录自保在可写与无权限两种令牌下的行为；Windows 子进程 `SysProcAttr` 与隐藏
  控制台；构建源 `args` 保留且未知 runtime 字段仍拒绝；README 断言从 `## 进阶使用`
  更新为 `## 进阶开发`。
- 012 的 Windows 自保只作用于 Truss 自有 dataDir 树；新建路径带保护 DACL/Low 标签，
  已有路径审计修复，拒绝 ACE 修不了时清晰报错。Windows 行为由本机 Windows 测试与 CI
  `windows-latest` 覆盖（本机测试在本轮实现时已实际运行）；本地 `release.ps1` 已校验 Go
  工具链版本与 CI 固定值 `1.27.5` 一致，用于严格复现 exe 哈希。
- 009 归项目侧，不在 Truss 代码中处理；反馈 009–014 原文已归档到
  `.issues/feedback-2026-12-28/`（实际归档目录，与 001–008 同目录），处理记录在同目录
  `RESOLUTION.md`。
- 本批反馈暴露的 DSH 全局 hook 与便携/嵌入式 Truss 的冲突，另见
  [0105](0105-dsh-per-project-hook-config.md)。
