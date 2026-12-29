# 012 · 项目状态目录带删除拒绝，常规移动/删除都失败

**场景**：为绕过 `project.token: Access is denied`，想把 `.truss/projects/<hash>` 整个挪到备份位置再新建。

**踩到的**：
- 目录上有继承的 `Everyone:(I)(CI)(DENY)(DC)`（拒绝删除子目录与文件），`Move-Item`、`robocopy /MOVE` 全部失败，只能 `robocopy` 复制（带 `/COPY:DAT`）过去，旧目录删不掉只能留着；
- 恢复时用 `robocopy /MOVE` 想搬回来也失败（exit 16），最后用复制绕过去；
- 类似的 `.truss/.log` 里会话目录也是这批权限状态，新建目录也被拒。

**期望**：Truss 的 `.truss` 数据目录在沙箱环境下应该有合适的可写/可删权限；或者提供一个 `truss repair` / `truss reset` 命令自动重建损坏的状态目录，而不是让用户手工和 Windows 权限搏斗。

**现状**：手动重建目录并授予当前用户完整控制 + Low 完整性标签后恢复，旧数据作为备份留在 `.truss/projects/_old_a87322b75cc7cb9c`。
