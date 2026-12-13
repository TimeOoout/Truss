# 第五轮 CR · 第六批修复记录（RESULT-6）

- 上一份：[RESULT-5.md](RESULT-5.md)
- 版本：`v1.0.9-beta.5`

## 已修

| ID | 做法 |
|---|---|
| CR-084 | `manifest.Parse` 改为解码到 `*Manifest`：**顶层 `null` 直接报错**；尾随检查从 `dec.More()` 换成读到 `io.EOF`（`{...}]` 这类不再能过） |
| CR-086 | 能力端点请求体上限从 64 MiB 收到 **1 MiB**——它只传路径与少量内容，复用安装包上限等于开了个口子 |
| CR-088 | `publisher` 在安装入口统一 `TrimSpace + ToLower`：Windows 上大小写变体不再落到不同目录、升级也能匹配 |

## 未处理

| 级别 | ID |
|---|---|
| P2 | CR-067（build 无 AST 扫描） |
| P3 | CR-069（repair 迭代上限/无 ctx）、CR-070（Optimal 不标 computed）、CR-079（NewPlan 口径）、CR-080/081（文档数字与语义）、CR-082（repair 400 语义、CostModel 校验）、CR-083（zip mode、可复现构建）、CR-085（诊断去重）、CR-087（日志轮转与崩溃文件）、CR-089（build 死代码/信号/错误前缀） |

## 说明

CR-084 只覆盖了「顶层 null」和「尾随内容」；**重复键**（JSON 里同一个键出现两次）仍会被 Go 取最后一个值。
要检出它需要自写 token 扫描器，成本不低，本轮未做。

## 状态

```
测试    209 用例全过
版本    v1.0.9-beta.5（未验收）
```
