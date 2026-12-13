# 第五轮 CR · 第二批修复记录（RESULT-2）

- 上一份：[RESULT.md](RESULT.md)（CR-063）
- 版本：`v1.0.9-beta.5`（同轮返工）

## 本批已修

| ID | 做法 |
|---|---|
| CR-064 | `gate.Check` 的解析类错误也包成 `ErrRejected`；HTTP 侧 `errors.Is(ErrRejected)` 时返回 **400**（带 violations 时仍给数组），不再 500 |
| CR-065 | `toolchain.Ensure` 命中磁盘上已有的压缩包时**先校验内置哈希**；不符就删掉重下。跳过校验等于相信"上次留下的东西" |
| CR-066 | `download` 在 `single/chunked` 之前 `MkdirAll`：全新目录下首次下载不再因 `os.Create(tmp)` 失败 |
| CR-073 | 去掉 `httpapi` 内层的 `recoverMiddleware`：panic 只由最外层 `withLogging` 处理，`crash-*.json` 能正常落盘 |
| CR-076 | `filteredEnv` 的键名比较改为大小写不敏感：Windows 下 `truss_insecure` 不再透传给插件 |
| CR-078 | `truss build` 不带参数时先取绝对路径再取文件名，不再产出 `-exec.zip` / `-manifest.json` |

## 未处理

| 级别 | ID |
|---|---|
| P2 | CR-067 build 无 AST 扫描、CR-068 pluginMeta 缺字段、CR-069 repair 400 次上限与无 ctx、CR-071 reload 吞错/无回滚/无互斥、CR-072 exec 0644 与升级删目录、CR-074 同名 publisher、CR-075 token 发现性 |
| P3 | CR-070、CR-077、CR-079～086 |

## 说明

CR-066 的结论与"M7 曾经跑通过一次"不矛盾：那次运气的成分是目标目录已存在。
从空目录开始（新机器、CI）会稳定失败，所以仍按缺陷修。

## 状态

```
测试    205 用例全过
vet     clean
版本    v1.0.9-beta.5（未验收）
```
