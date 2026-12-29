# 010 · 升级后状态文件写入 `Access is denied`，错误却提示「项目 token 不可用」

**场景**：更新到 v2.7.3-alpha 后启动宿主 / 跑 workflow。

**踩到的**：
- 启动宿主先后报：
  - `truss serve -daemon: open ...\.truss\truss.log: Access is denied.`
  - `打开日志失败: 创建会话目录失败: mkdir ...\.truss\.log\2026-12-29T12-43-41: Access is denied.`
  - `写管理员令牌失败: open ...\.truss\admin.token: Access is denied.`
- 插件能起来、`plugin call` 能查，但 `truss run` 报 `项目 token 不可用且无法重建: ensure 项目 token 失败: 写项目 token 失败: open ...\project.token: Access is denied.`
- 排查发现：新宿主是沙箱里以**低完整性令牌**启动的，而旧的 `.truss` 目录/文件没有可写标签（对比能写的 `lienis-assistant/plan` 带有 `Mandatory Label\Low Mandatory Level:(NW)`），所以写不进去。

**期望**：
1. 错误信息直接说清是「Windows 文件权限 / 完整性级别被拒」，并给出检查方法（`icacls`），别只报「token 不可用」让人以为是项目坏了；
2. 宿主启动时若发现自己的令牌/目录权限写不了状态文件，提前给可读的提示；
3. 或者 daemon 启动时不继承沙箱的低权限标签。

**现状**：在下手动给 `.truss` 及其子目录加回完整控制 + Low 完整性标签后恢复。诊断脚本对这种情况会判 `PRECONDITION`（缺 WRITE_OWNER）而跳过修复，没能自动解决。
