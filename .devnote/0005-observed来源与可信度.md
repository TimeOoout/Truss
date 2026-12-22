# 0005 observed 的来源与可信度

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0005",
  "title": "observed 的来源与可信度",
  "date": "2026-12-11",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

- 日期：2026-12-11
- 状态：已定（已落地：source + unverified；签名方案留后续）

## 背景

`observed`（插件代码的实际引用、能力使用）被 Gate 当作"事实"用于 G-004/5/6，
但它其实是清单里的一段 JSON：写它的人（或 LLM）想写什么就写什么。

后果有两个：

1. 恶意或随意的插件把 `observed` 写成空对象，G-004/G-006 直接变哑巴；
2. 抓不到缺陷时，结果看起来和"真的没问题"一模一样。

## 备选

| 方案 | 优劣 |
|---|---|
| 不做处理 | 省事，但"没报错"与"没查过"无法区分 |
| 加来源标记 + 不可信降级 | 成本低，把"数据从哪来"变成显式信息 |
| 构建期签名（HMAC） | 真正能防伪造；需要 truss build 与密钥管理，v2 再做 |

## 决策

v1 采用**来源标记**：

```jsonc
"observed": { "source": "build" | "runtime" | "self-reported", ... }
```

- `M-018` 校验取值合法；
- 省略按 `self-reported` 处理——不能因为不写字段就白得一份"可信"；
- 非 `build` 来源时，G-004/5/6 **照常执行**，但结果标 `unverified: true`；
- 规则严重级别不变：宁可多报一条可能不准的错，也不要因为"数据不可信"就放过真实缺陷。

## 后果

- 在 `truss build` 落地之前，所有清单都会被标 `unverified`——这是**诚实的现状**，
  不是回归；
- `docs/manifest.md` 明确要求实验样本写 `"source": "self-reported"`，不许写 `build`；
- v2 的签名方案有明确落点：给 `observed` 加 `signature` 字段，由构建工具用宿主密钥签，
  安装器验签通过才升级为可信。

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
