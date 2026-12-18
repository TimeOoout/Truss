# Agent 工作约定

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
