# 第五轮 CR · 第三批修复记录（RESULT-3）

- 上一份：[RESULT-2.md](RESULT-2.md)
- 版本：`v1.0.9-beta.5`（同轮返工）

## 已修

| ID | 做法 |
|---|---|
| **CR-071** | ① `stack.reloadMu` 串行化重建，并发安装不会同时停旧栈；② 改为**先构建后替换**——`loadInstalled`/`scheduler.New`/`Policy` 全部成功后才停旧调度器并交换，构建失败时旧插件继续运行；③ `reload` 把 `Start` 的错误向上返回，不再只记日志；④ 新增 `GET /v1/plugins/status` 与安装响应的 `activated` / `activationError` 字段 |

### 实测

```
卸载后  GET /v1/plugins/status  → {"plugins":null}
重新安装 POST /v1/plugins/install → {"activated":true,"installed":[...]}
安装后  GET /v1/plugins/status  → {"plugins":[{"id":"lifecycle-test@1.0.0","state":"running","layer":0}]}
```

用例：`TestPluginStatusEndpoint`、`TestInstallReportsActivationError`（207 用例）。

## 与报告顺序的偏差（已核对）

报告「建议处理顺序」为：CR-063 → **CR-064 + CR-071** → CR-065/066 → CR-072/074/073 → CR-067/068/075/076/077 → repair 口径 → P3。

实际执行：CR-063 → CR-064 → CR-065/066 → CR-073/076/078 → **CR-071（本批）**。
**CR-072 与 CR-074 仍未处理**，它们是报告第 4 步的内容，应在文档批次之前完成。

另：CR-063 我用了扩展 `M-005` 而非新开 `M-023`，运行期用"路径必须在 workDir 内"而非"以 `record.Entry` 解析"。效果等价（command 必须是纯文件名），但机制不同，记录备查。

## 未处理

| 级别 | ID |
|---|---|
| P2 | CR-067、CR-068、CR-072、CR-074、CR-075 |
| P3 | CR-069/070/077/079～090 |

## 状态

```
测试    207 用例全过
vet     clean
版本    v1.0.9-beta.5（未验收）
```
