# 004 · 同版本重装插件报 M-016

**场景**：改了一版 `build-exp` 的代码，重新 `truss build` 后再 `truss plugin install <zip>`。

**踩到的**：
- 直接重装报错：

  ```
  registry: 安装被拒绝: [M-016] 清单 github.com/timeooout/build-exp@0.1.0 与 manifests[0] 重复
  ```

- 只能先把 `plugin.json` 的 `version` 升一版（0.1.0 → 0.1.1）才装得进去。文档没提「重装需要升版本」这件事，也没说有没有强制替换/升级参数。

**期望**：`plugin install` 加 `--replace` 或者文档写清楚：更新本地插件要升 `version`；重复安装时的错误提示也可以直接带一句「请升版本后重试」。
