# 003 · `truss plugin call` 独立调用时 `project:` 逻辑根不可用

**场景**：想试 `lienis-memory` 的读能力，在项目目录里跑 `truss plugin call lienis-memory kb_search --input ...`。

**踩到的**：
- `truss plugin call`（独立直调）下，插件进程里 `TRUSS_PROJECT_ROOT` 是**空字符串**；用它去 `read_file("project:...")` 会报：

  ```
  capability: 项目根未配置或并发运行期间不可用，无法使用 project: 逻辑根
  ```

  （`truss docs plugin` 的 Standalone 插件直调一节写的是「不解析项目、不建 workflow/run/round/journal」，但没明说此时没有 project 根、需要自己传路径。）
- 也就是说同一套能力想同时支持「workflow run 里自动拿到项目根」和「`plugin call` 手动试」，插件只能自己再收一个 `root` 参数。

**期望**：在「Standalone 插件直调」的边界里补一句：`project:` 逻辑根在 standalone 调用下不可用；或者支持 `truss plugin call --project <目录>` 之类的参数把根带上。
