# 005 · `twc context` 报 project.token Access is denied（但 `round start` 能成）

**场景**：按 AGENTS.md 的流程在 `lienis-assistant` 里跑
`truss twc context -workflow default -node project-check -dir .`。

**踩到的**：
- 报：

  ```
  truss twc round context: 项目 token 不可用且无法重建: open D:\...\Bot-Lienis\.truss\projects\a87322b75cc7cb9c\project.token: Access is denied.
  ```

- 紧接着在下跑 `twc round start ... --access write` 却成功返回了 round（说明 token 其实后来被重建了 / 或者 start 走了另一条路）。
- 感觉是沙箱低完整性令牌 + `.truss` 目录权限的老问题（之前也遇到过 `.truss` 写不进去）；但一开始给用户的报错像「token 不可用」，有点吓人。

**期望**：这种「环境/权限」错误和「项目不存在」明确分开；或者 `twc context` 在拿不到 token 时自动重试/提示是杀 sandbox 权限问题。
