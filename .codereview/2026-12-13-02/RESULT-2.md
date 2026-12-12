# 第三轮 CR · 第二次修复记录（RESULT-2）

- 对应验收：[08-acceptance-2.md](08-acceptance-2.md)
- 更新前 → 更新后：`v1.0.9-beta.3` → `v1.0.9-beta.3`（同一版本内返工，未升号）
- 基线：`4403f8c`

## 本轮只处理 1 项 P1

| ID | 上轮验收 | 做法 |
|---|---|---|
| CR-049 | 不通过（panic） | **这是我上一轮引入的回归**：`New` 里 factory 失败时只往 `failures` 记一条，没有创建 `Instance`；而 `layers` 仍保留该节点，`Start` 按 ID 取实例得到 nil，`startOne` 解引用 panic。修法：失败时仍创建 `state=failed` 的实例（`Runtime=nil`），`startOne` 对 nil 运行时直接跳过 |

回归用例：`internal/scheduler/factory_test.go`
——a 的 factory 失败、b 正常：`Start` 返回 a 的原因、不 panic、a=`failed`、b=`running`。

## 未处理的非阻塞项（验收已同意不展开）

- CR-047 残留窗口：`Stop` 返回后进行中的 `Start` 仍会拉起后续层（随后被停掉）
- `Write` 叶节点若是文件符号链接仍可能被跟随（本机无法实测）
- `..` 前缀的正常文件名会被误判为越界
- 版本头与部分文档未同步到 `beta.3`
- CR-050 的注释漂移与测试缺口

## 状态

等待第三次验收。若通过，第三轮闭合，版本按规则落到 `v1.0.9-beta`。
