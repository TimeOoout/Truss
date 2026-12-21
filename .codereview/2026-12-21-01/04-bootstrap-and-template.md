# 04 · single-exe bootstrap 与模板往返（M31）

> 对应评审：[README.md](README.md) · 评审版本：`v2.5.6-beta.1` · 代码基线 `0a626c7`

本组检查 `new project` / `quickstart` / `workflow add` / `template export|import` 的路径安全、
名称渲染与回滚。未修复项如下。

<a id="cr-242"></a>
## CR-242 [P2] `template import --force` / `new project --force` 跟随目标树已有 symlink/junction 写入，逃出目标目录

- **Where**：[cmd/truss/newproject.go:121-135](../../cmd/truss/newproject.go#L121-L135)、[cmd/truss/newproject.go:342-359](../../cmd/truss/newproject.go#L342-L359)、[cmd/truss/template.go:573](../../cmd/truss/template.go#L573)、[cmd/truss/newproject.go:598-604](../../cmd/truss/newproject.go#L598-L604)、[cmd/truss/roadmap.go:167](../../cmd/truss/roadmap.go#L167)
- **Trigger / impact**：`writeNewFiles` 对已存在的目标目录只做 `filepath.Clean` 检查，然后用 `MkdirAll`/`WriteFile` 直写；没有 Lstat/拒绝链接。目标目录里预先放好的 symlink/junction（例如 `target/truss.project -> outside`）在 `--force` 导入/建项目时会跟随，写到目标目录外的任意路径；`workflow add` 的 `truss.project/workflows` 或 `ROADMAP.md` 若是指向外部文件的链接，也会重写外部文件（即使不带 `--force` 创建新文件）。与既有 CR-131 的链接边界问题同类。
- **Evidence**：临时 Windows 目录探针：`outside/project.json` 放 sentinel，`target/truss.project` 做成指向 `outside` 的 junction，`truss template import --force demo.zip target` 退出 0，`outside/project.json` 被替换且 `outside/workflows/default.json` 被创建。
- **Fix direction**：在写入前对目标逐组件 Lstat，拒绝符号链接/junction/非普通文件；`--force` 只能覆盖目标内的普通文件；`workflow add` 同样用安全写入 helper；补链接逃逸测试。

<a id="cr-243"></a>
## CR-243 [P2] 导出时把项目名无条件全局替换为 `{{name}}`，名称是 `truss`/`v1` 等固定文本子串时破坏 schema、命令与链接

- **Where**：[cmd/truss/template.go:263-267](../../cmd/truss/template.go#L263-L267)、[cmd/truss/template.go:514-518](../../cmd/truss/template.go#L514-L518)
- **Trigger / impact**：导出只对 `ROADMAP.md`、`AGENTS.md`、`truss.project/project.json` 做 `bytes.ReplaceAll(raw, []byte(spec.Name), "{{name}}")`，而不是只改项目名字段。项目名合法地叫 `truss`、`v1`、`name` 时，会把 `truss.project/...`、`truss quickstart`、`schemaVersion":"twc/v1"` 等无关文本也换成占位符；导入再渲染后链接/命令/schema 被破坏（如 `demo.project/workflows/default.json`、`twc/copy`），导入校验失败或文档失真。
- **Evidence**：临时用 `truss new project <tmp>/truss`（生成合法名 `truss`）导出后导入 `demo`：exit 1，`模板 ROADMAP 校验失败: [Workflow 链接不存在: demo.project/workflows/default.json ...]`。另一探针用 `quickstart v1` 得到 `"schemaVersion": "twc/{{name}}"`，导入后 P-001。
- **Fix direction**：只参数化明确的字段（JSON 的 `name`、模板文档里的专用占位符/已知标题）而不是任意子串；或使用模板专用占位符生成；对含固定关键字（truss、v1、name、default）的项目名做往返测试。

<a id="cr-244"></a>
## CR-244 [P2] `--force` 对已有 standalone 项目必失败：把自己所在的 workspace 当外层 workspace 重复登记

- **Where**：[cmd/truss/newproject.go:143-150](../../cmd/truss/newproject.go#L143-L150)、[cmd/truss/newproject.go:434-443](../../cmd/truss/newproject.go#L434-L443)、[cmd/truss/template.go:534-541](../../cmd/truss/template.go#L534-L541)
- **Trigger / impact**：`quickstart app`/`new project app` 会生成同址 `truss.workspace`；再执行 `truss new project --force app` 或 `truss template import --force template.zip app` 时，`findExistingWorkspace(abs)` 从已存在的目标自身向上找，找到的是目标自己的 `truss.workspace`，`registerInWorkspace` 发现同一 id/path 已登记 → 报 `workspace 中已存在项目 id "app"` 并退出 1。`--force` 说明承诺“允许写入非空目录（只覆盖 new 会写的文件）”，正常的覆盖刷新/模板升级路径因此不可用。
- **Evidence**：临时 `quickstart app` 后分别运行 `new project --force app`（exit 1）和模板 `import --force t.zip app`（exit 1），均报重复项目 id。
- **Fix direction**：若目标自身含 `truss.workspace` 且引用本目录，视为独立项目并直接覆盖，不重复登记；仅在真正的外层 workspace 中登记新项目；加 standalone 与已有 workspace 子项目两种 `--force` 测试。

<a id="cr-250"></a>
## CR-250 [P2] template import `--force` 后置 workspace 校验失败时只回滚 workspace.json；已覆盖目标文件不回滚，却报告“已回滚”

- **Where**：[cmd/truss/template.go:573-591](../../cmd/truss/template.go#L573-L591)、[cmd/truss/newproject.go:477-498](../../cmd/truss/newproject.go#L477-L498)；契约 [docs/quickstart.md:114](../../docs/quickstart.md#L114)
- **Trigger / impact**：`importTemplateArchive` 先 `commitNewDir` 覆盖已有目标，再写外层 `workspace.json` 并 `workspace.CheckDir`。若校验失败（例如 workspace 内另一个项目使 CheckDir 不通过），只恢复 `workspace.json`，目标目录的已覆盖/新增文件仅在 `!targetExisted` 时才被 RemoveAll。于是命令失败并打印 `已回滚`，但目标里留下了一半新模板文件，workspace 却未登记它，重试也冲突。
- **Evidence**：临时 workspace（含有效项目 + 损坏 sibling）、已有目标目录放 `.keep`，`template import --force` 退出 1 报“已回滚”，但目标内 `AGENTS.md`、`truss.project/project.json` 已存在而 workspace 没登记。
- **Fix direction**：导入到同父临时目录完成所有校验和 workspace 事务后再原子替换，或事务开始前备份目标已有文件/目录并在任意失败时完整恢复；错误文案与实际回滚一致；补失败回滚测试。

<a id="cr-251"></a>
## CR-251 [P2] template export 的插件源码匹配不做 publisher 归一化，短名/大小写合法引用会导出失败

- **Where**：[cmd/truss/template.go:147-160](../../cmd/truss/template.go#L147-L160)、[cmd/truss/template.go:228-251](../../cmd/truss/template.go#L228-L251)、对照 [internal/pluginconfig/pluginconfig.go:26-36](../../internal/pluginconfig/pluginconfig.go#L26-L36)、[docs/manifest.md:142](../../docs/manifest.md#L142)
- **Trigger / impact**：运行时 `pluginconfig.PluginID` 将 publisher 小写，publisher 为空则用插件短名；`export` 的 `readPluginManifest` 返回原始字符串，按 `pub+"/"+name+"@"+ver` 或 `pub+"/"+name` 精确匹配。`project.json` 引用 `publisher.example/myplug@1.0.0`（manifest.publisher=`Publisher.Example`）或省略 publisher 的短名时，项目可 `project check`/运行，但 `template export` 报“找不到插件源码”，丢失模板功能。
- **Evidence**：独立探针：临时项目通过 `truss project check .`，对应 `truss-plugins/myplug/plugin.json` 存在，export exit 1。
- **Fix direction**：匹配前复用 `pluginconfig.PluginID` / 同一归一化（大小写不敏感 publisher、空 publisher 用 name），并兼容 `ref` 的大小写；加导出测试覆盖这两种 id 形态。

<a id="cr-257"></a>
## CR-257 [P3] 目录形态模板没有任何大小限制（zip 形态有 1MiB/16MiB/128MiB 上限）

- **Where**：[cmd/truss/template.go:356-399](../../cmd/truss/template.go#L356-L399)、对照 [cmd/truss/template.go:437-452](../../cmd/truss/template.go#L437-L452)
- **Trigger / impact**：`template import <template-dir>` / `new project --template <template-dir>` 的目录分支对 `template.json` 和 `files/` 每个文件直接 `os.ReadFile` 全部进内存后再校验，无单文件/总量/清单大小上限。预制模板目录可把宿主 OOM（zip 分支已有防护，容易误以为两者等价）。
- **Fix direction**：目录分支复用 zip 分支的 limit（stat + LimitReader/先校验大小、文件数、总量）；两边共用加载 helper 与测试。

<a id="cr-258"></a>
## CR-258 [P3] `workflow add -force` 覆盖已有 workflow 后 ROADMAP 写失败不恢复原文件

- **Where**：[cmd/truss/newproject.go:591-619](../../cmd/truss/newproject.go#L591-L619)
- **Trigger / impact**：`existed == true` 时先 `os.WriteFile` 覆盖用户 workflow，再 `addWorkflowToRoadmap`；若后者失败（ROADMAP 只读/IO 错误等），回滚分支只在 `!existed` 时 Remove，已有文件不会恢复/删除。命令返回失败但项目已被更改，破坏“失败后原样”的预期。
- **Fix direction**：写前保存旧内容/oldExisted，任一后续失败时恢复旧文件或删除新文件；ROADMAP 也宜原子写。

<a id="cr-259"></a>
## CR-259 [P3] `filepath.Glob` 把用户路径里的 `[ ] * ?` 当通配符，合法目录下导出/安装找不到文件

- **Where**：[cmd/truss/template.go:234](../../cmd/truss/template.go#L234)、[cmd/truss/plugin.go:171](../../cmd/truss/plugin.go#L171)
- **Trigger / impact**：`filepath.Join(root, "truss-plugins", "*", "plugin.json")` 整体传给 `filepath.Glob`；项目根目录若含 `[`、`]`、`*`、`?`（例如 `proj[1]`），Glob 把路径中的字符当模式，匹配不到实际文件。`template export` 报插件源码缺失；`plugin install <含 * 的目录>` 报“没有 *.zip”。文件本身完全合法。
- **Fix direction**：用 `os.ReadDir(filepath.Join(root,"truss-plugins"))` 逐目录拼接（或 `filepath.Glob(filepath.Join(filepath.Clean(root), ...))` 不解决 meta；应转义或用 ReadDir）；pluginZipArgs 对目录直接用 ReadDir 过滤 `.zip`；加路径含 `[]` 的测试。

