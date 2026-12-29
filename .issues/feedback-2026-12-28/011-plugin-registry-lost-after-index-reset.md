# 011 · 插件注册表索引丢失后不会自动重扫，插件全变 pending

**场景**：升级排障时把 `.truss/index.json` 挪走/重建，四个插件包文件都还在 `.truss/.plugin/github.com/timeooout/` 下。

**踩到的**：
- 启动宿主后 `truss plugin list` 返回 `{"plugins": []}`，`truss status` 显示 `plugins: (none)`；
- 把旧的 `index.json` 写回、重启宿主后，四个插件只显示 `pending`，过一会儿状态变成 `running`（需要等）；
- 折腾过程中一度 `lienis-site` 一直 pending 不 running，重启并修好权限后才恢复。

**期望**：
1. 启动时若发现 `.plugin/` 有包但 `index.json` 缺失/为空，能自动重新登记；
2. `pending` 状态卡住时 `truss status` / `plugin status` 给出更明确的说明或错误，而不是一直 pending。

**现状**：靠事先备份的 `index.json` 写回恢复，四个插件现在都 running。
