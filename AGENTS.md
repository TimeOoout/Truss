# Agent 工作约定

## 会话启动：先选定并进入 TWC workflow

新会话在改代码或文档前，先按以下顺序做，不要凭记忆直接开工：

1. 读 `ROADMAP.md` 顶部（当前版本、阶段、验收基线）与对应 workflow 定义：`truss.project/workflows/<id>.json` 或旧的 `truss.project/workflow.dag.json`；有多个 workflow 时先按任务选择 id（普通推进、CR、页面编辑等），无法判断就问用户。
2. 用 `truss twc context -workflow <id> -node <node>` 读取该节点的 context（brief / acceptance / upstream / nodeSpec）；没有指定节点时先选该流的入口节点。
3. 开始工作前运行 `truss twc round start -workflow <id> -node <node> [-dir .]`，保留返回的 round id 与 fencingToken。
4. 完成修改后运行 `truss run -workflow <id> .`，按该流的结果修到通过，再按协议完成 round finish / handoff。

说明：`truss run` 只执行 DAG 内的确定性 builtin 或插件节点，不会自动新建 LLM 会话；CI 的 `roundselfcheck` 也只验证仓库默认 workflow。新会话的“自动选流/起会话”由本文件的启动约定与宿主调度负责，不能假定 `truss run` 替你做。

## 提交身份与 DCO 签名

本仓库的维护者提交身份（也是 DCO 1.1 `Signed-off-by`）：

```
Hang Jiayu (TimeOoout) <TimeOoout@outlook.com>
```

- 每次提交都必须带 DCO sign-off：优先用 **`git commit -s`**（自动追加 `Signed-off-by`）。
- 如果 `git config user.name` / `user.email` 未设置或不一致，先在本仓库设置：

  ```powershell
  git config user.name 'Hang Jiayu (TimeOoout)'
  git config user.email 'TimeOoout@outlook.com'
  ```

- 仓库本地配置在 `.git/config`（不随 git 版本化、不跨 clone 共享）；换机器/重新 clone 时需重新设置。
- 历史上未签的旧提交不追溯；新提交（含 amend）按上述规则执行。
- 项目许可证：Apache-2.0（见 `LICENSE`、`CONTRIBUTING.md`、`THIRD_PARTY_NOTICES.md`）。
