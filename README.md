# Truss

面向 LLM 生成插件的桌面插件宿主。

> 早期开发中：算法层（清单校验、依赖图、修复）已完成，插件运行时尚未实现。
> 当前构建约 7 MB，零第三方依赖。

## 是什么

LLM 正在成为新的"插件作者"，但它生成的依赖声明并不可靠——实测中，生成代码的实际运行时依赖数量可达声明数量的 13.5 倍，只有 68.3% 的项目能在干净环境跑通。

现有插件系统都默认"清单是人写的、坏了人能修"。当生成者是 LLM、使用者是普通用户时，这个前提不成立。

Truss 是一个常驻后台的插件宿主（对用户而言就是个**软件中心**），它不生成代码，专门负责承载：

- 校验插件清单，把缺陷变成结构化诊断；
- 在预算内自动修复能修的问题，修不了就明确拒绝；
- 按依赖图调度插件，同层并发、环检测。

生成插件的大模型/agent 在框架之外，二者只通过"插件包"交接。

## 能做什么

| 能力 | 入口 |
|---|---|
| 校验一批插件能否共存 | `POST /v1/check` |
| 带预算修复并返回修好的清单 | `POST /v1/repair` |
| 健康检查 / 插件列表 | `GET /healthz`、`GET /v1/plugins` |

校验规则分两层：11 条结构规则（看单个清单）+ 6 条图规则（看整个依赖图：环、幻影节点、版本不满足、隐藏依赖、过度声明、能力越权）。规格见 [docs/manifest.md](docs/manifest.md)。

## 怎么用

需要 Go 1.27+。

```bash
go build -trimpath -ldflags "-s -w" -o bin/truss.exe ./cmd/truss
./bin/truss.exe
```

校验一份清单：

```bash
curl -s -X POST http://127.0.0.1:8420/v1/check \
  -H "Content-Type: application/json" \
  -d '{"manifests":[{
        "apiVersion":"truss/v1",
        "declared":{
          "name":"text-tools","version":"1.0.0","mode":"native",
          "dependencies":{"hard":[{"name":"ghost","versionRange":"1.0.0","onFailure":"abort"}]},
          "runtime":{"entry":"plugin.wasm"}
        }
      }]}'
```

```json
{"ok":false,"unverified":true,
 "violations":[{"ruleId":"G-002","severity":"error",
   "path":"declared.dependencies.hard",
   "message":"text-tools@1.0.0 依赖的插件 \"ghost\" 不存在"}]}
```

把 `/v1/check` 换成 `/v1/repair` 并加上 `"budget": 10`，会返回修复计划与修好的清单。

## 结构

```
cmd/truss/          程序入口
internal/app/       组装与生命周期
internal/httpapi/   HTTP 层
internal/manifest/  清单结构与校验
internal/graph/     依赖图算法（纯函数，零依赖）
internal/gate/      图规则校验
internal/repair/    代价模型与修复
```

依赖方向单向：`cmd → app → {httpapi, gate}`，`gate → {graph, manifest}`。算法层不 import 任何网络/进程/WASM 包，所以能在毫秒级跑完测试。

## 开发

```bash
go test ./...    # 73 个用例，约 1.5 秒
go vet ./...

# 修复质量的消融实验（较慢，单独跑）
go test -tags eval -run TestAblation -v ./internal/repair
```

工程约定见 [CONVENTIONS.md](CONVENTIONS.md)，依赖图图示见 [docs/graph.svg](docs/graph.svg)，
修复质量实验见 [docs/repair-eval.md](docs/repair-eval.md)。

## 路线图

- [x] 清单校验、依赖图、规则校验、贪心修复、HTTP 接口
- [x] 前瞻与局部搜索，以及最优解对照
- [ ] 插件运行时（wazero WASM / 子进程）
- [ ] 调度器与能力网关
- [ ] SDK 与 `truss build`
- [ ] 演示前端

## License

待定（计划 MIT）。
