# 第五轮 CR · 第四批修复记录（RESULT-4）

- 上一份：[RESULT-3.md](RESULT-3.md)
- 版本：`v1.0.9-beta.5`（同轮返工）

## 已修

| ID | 做法 |
|---|---|
| **CR-072** | ① exec 产物按 `0755` 落盘（wasm/其他仍 `0644`）——Linux/macOS 上 0644 会让插件永远起不来；② 升级前先 `stack.stopAll()`：旧进程占着产物文件时 Windows 删不掉旧目录；安装失败时随后的 `reload` 会按注册表把旧插件拉起来；③ 升级清理旧版本目录的 `RemoveAll` 错误不再丢弃，直接返回 |

### 升级实测

```
安装前  lifecycle-test@1.0.0  running
POST /v1/plugins/install (1.0.1)
  → {"activated":true,"installed":[{"id":"01a26d6e-...","version":"1.0.1","hash":"b32df3..."}]}
GET /v1/plugins         → 只剩 1.0.1，ID 不变
GET /v1/plugins/status  → lifecycle-test@1.0.1 running
```

ID 沿用了升级前的值（`01a26d6e-...`），说明"升级沿用 ID、引用稳定"的约定仍然成立。

## 未处理

| 级别 | ID |
|---|---|
| P2 | CR-067、CR-068、CR-074、CR-075 |
| P3 | CR-069/070/077/079～090 |

## 状态

```
测试    207 用例全过
vet     clean
版本    v1.0.9-beta.5（未验收）
```
