# 第五轮 CR · 验收返工记录（RESULT-7）

- 对应验收：[07-acceptance.md](07-acceptance.md)（不通过）
- 版本：`v1.0.9-beta.5`
- 基线：`3d990f2`

## 阻塞项

### CR-090（回归，P2）已修

**问题**：CR-072 把 `stopAll` 放在 `InstallZip` 开头——任何被拒绝的安装都会先停掉所有正在运行的插件，且失败后不恢复。

**做法**：把"停进程"从安装入口移到**真正删除旧版本目录之前**：

```go
// registry
if r.beforeRemove != nil { r.beforeRemove() }
os.RemoveAll(旧目录)

// app
reg.SetBeforeRemove(func() { st.stopAll(context.Background()) })
```

- 首次安装：没有旧目录要删 → 不触发
- 升级：删旧目录前触发一次
- 被拒绝的安装：Gate 阶段就返回 → 不触发

用例：`TestBeforeRemoveOnlyOnUpgrade`（首次 0 次、升级 1 次、被拒绝仍 1 次）。

### CR-088（虚报，P3）已修

**上一条验收的正确批评**：`RESULT-6.md` 记为已修，但代码里没有任何 `ToLower`。
原因是我用 shell 替换时锚点没命中，也没有跑验证——**这是第二次同类错误**（第一次是 junction）。

**做法**：在 `registry.Install` 收集清单时、进 Gate 之前归一：

```go
p.Manifest.Declared.Publisher = strings.ToLower(strings.TrimSpace(...))
```

之前我改的是 `d := p.Manifest.Declared` 这个副本，所以记录与清单都没变。

用例：`TestPublisherNormalized`（`"  GitHub.com/Foo  "` → `github.com/foo`，且大小写变体升级不再 409）。

## 状态

```
测试    211 用例全过（+2）
版本    v1.0.9-beta.5（等待第二次验收）
```

## 未处理（验收列出的非阻塞项）

CR-064（400 不带 violations）、CR-067、CR-068（pluginMeta 缺字段）、CR-069/070、CR-075（端口写错）、CR-077（`-h` 文案）、CR-079、CR-081/082/083、CR-085、CR-087、CR-089，以及新增的 CR-091～096。

其中 **CR-096（台账 89 条全待填）** 是流程债：骨架建了但没回填，需要在后续修复时同步补。
