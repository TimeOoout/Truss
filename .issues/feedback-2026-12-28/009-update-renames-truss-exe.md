# 009 · 更新后 `truss.exe` 被改名，旧命令全部找不到程序

**场景**：更新 Truss 到 v2.7.3-alpha 后，原目录的 `truss.exe` 不见了。

**踩到的**：
- 目录里只剩 `Still_Here-v2.7.3-alpha-truss.exe`，原来的 `truss.exe` 没了；
- 之前所有脚本、提醒 prompt、文档里写的都是 `..\truss.exe` 或 `.\\truss.exe`，一升级全都 `not recognized`；
- 也没看到更新时留下「入口改名」的说明。

**期望**：不管版本号/codename 怎么变，始终保留一个稳定的 `truss.exe` 入口（或更新时自动把新文件复制成 `truss.exe`）；至少更新说明里写一句「入口被改名，请改命令」。

**现状**：在下手动把新文件复制了一份叫回 `truss.exe`，两者并存，命令恢复正常。
