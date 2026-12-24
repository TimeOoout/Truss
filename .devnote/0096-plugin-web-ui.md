# 0096 插件 Web UI：包内静态页面、实例下拉与 UI token

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0096",
  "title": "插件 Web UI：包内静态页面、实例下拉与 UI token",
  "date": "2026-12-24",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

- 日期：2026-12-24
- 状态：设计已定，待实现
- 相关：0089（Standalone 插件直调契约）、0081（多项目共享宿主）
- 范围：Truss 插件可选的 Web 界面挂载；不改 DSH hook，也不做 DSH 原生 Client 插件

## 背景

Truss 插件已经有 manifest、工具协议和项目无关的 standalone 直调（0089）：`POST /v1/plugins/call` 走主 stack 的 scheduler，按插件名/版本解析目标，不建 run/round/journal，只记宿主审计。Gloss 这类只需收数据、调工具、返回结果的插件就是 root/standalone 用法。

但插件目前只有工具清单，没有自己的界面。若想给插件加 GUI，又要求另发一个前端包，会让插件的分享、安装和版本管理都变成两份：插件 zip 与 GUI 包要分别安装、分别升级，还容易版本不匹配。

目标：**一个插件包既能带工具，也能按需带一个 Web 界面，不需要第二个包，也不需要额外服务器。**

## 备选方案

A：每个插件写一个 DSH 原生 Client 插件。能复用 DSH 主题/槽位，但每个插件都要再带一份 JavaScript/Client bundle，强绑定 DSH API 和版本，也让纯 Go/wasm/Python 插件作者必须写 DSH 前端；不符合“插件包只要能复用”的方向。

B：插件自己启动 HTTP 服务器，在 Truss 界面里链接过去。进程生命周期、端口、反向代理、鉴权、开机/并发都要 Truss 另外管理，插件作者负担也大；排除。

C：由 Truss Host 直接托管插件 zip 里的静态页面，页面通过 Truss 的插件作用域 API 调用自己的工具；选 C。页面只是 UI 外壳，状态和真正的逻辑仍在 Truss 和插件工具里。

实例上下文方面：曾考虑让页面从 DSH session/cwd 自动绑定项目，但这会把 standalone Web UI 重新绑回项目解析、round 和宿主上下文；用户明确选择了更简单的模型：**页面顶部一个下拉框，显式选实例**。实例只是逻辑数据命名空间，不新建 runtime，也不要求项目或 round。

## 决策

### 1. Manifest 增加可选 `ui`

`plugin.json` 增加可选段（没有 `ui` 的插件行为完全不变）：

```json
{
  "ui": {
    "entry": "ui/index.html",
    "instances": true
  }
}
```

- `entry`：插件 zip 内静态 HTML 入口，使用相对路径；同一目录下的 JS/CSS/图片随包分发。校验必须限制在包内，拒绝绝对路径、`..` 和指向包外的符号链接。
- `instances`：可选布尔值；`true` 表示该插件的 UI 显示实例下拉框。无状态插件可以省略或写 `false`，页面直接用 global。
- `ui` 是插件包的一部分：`truss build` 只负责把它打进原来的 zip，`truss plugin install` 只校验/安装一份包，不产生“插件包 + GUI 包”。
- `truss build --target=python|exec|wasm` 都适用；UI 是静态文件，与插件运行语言无关。
- 第一版可有可选的 `ui.tools` allowlist（省略=该插件声明的全部工具，但始终不允许 `__truss_event` 等保留工具）。

### 2. Host 托管静态页面并且只暴露小型 UI API

Host 根据已安装插件的 `<ui.entry>` 提供三个入口（路径为设计约定，实现可按路由表落定）：

```text
GET  /ui/<plugin>/...             静态 HTML / JS / CSS / 图片
GET  /ui/<plugin>/api/instances   实例列表（下拉菜单数据）
POST /ui/<plugin>/api/call        调用本插件的工具
```

- `<plugin>` 固定解析已安装插件（默认同 standalone：最高版本；不允许闭门路径跨插件）。
- 静态页面普通相对路径 `fetch('./api/call')` 即可访问同一挂载点下的 UI API，不需要 CORS。
- `GET /api/instances` 第一版由 Host 给列表：固定 `global` 加已注册项目实例（`id` 用 projectId，`label` 用项目名）。实例只是逻辑选择项，不解析/不启动项目 runtime。
- `POST /api/call` 请求体：

  ```json
  {"instance":"global","tool":"SomeTool","input":{}}
  ```

  `instance` 省略时按 `global`；`tool` 必须是该插件已声明的工具（且命中 `ui.tools` allowlist，如有）；`input` 必须是 JSON 对象。
- Host 校验后固定插件名并调用现有主 stack 的 `callStandalonePlugin`（0089），响应保持 `{plugin, version, data}`。**不创建 run/workflow/round/journal**，不要求项目 token，不经过 round 准入。
- 没有 `ui` 的插件不注册页面；插件列表里不显示“打开界面”。有 `ui` 的插件在安装记录/插件详情中标记，并可由内置页面或后续 DSH Workbench 给出入口。

### 3. 实例：显式下拉选择的状态命名空间

- “实例”不是新的进程、runtime 或 scheduler；所有 standalone UI 调用仍落到主 stack 的同一个插件实例/调度器。
- `global` 是默认实例；项目实例用 Truss 的 projectId（不是可读项目名/路径，避免路径穿越与改名）。
- 有状态插件把每个实例的数据写到自己的插件 dataDir 下：

  ```text
  <data>/.data/<publisher>/<name>/instances/<instanceId>/...
  ```

  不需要 Truss 为每个实例建目录结构；`instanceId` 只能来自 Host 校验过的列表。
- UI 切换下拉框时改 URL（例如 `?instance=<id>`）并重新加载/请求；所有 call 显式带当前 instance，页面不根据 host/session/cwd 自行猜项目。
- 同一实例可能同时被 root standalone 与项目 workflow 的插件实例使用（它们共享同一 dataDir）；跨进程并发写需要插件自己用原子写/锁或 SQLite。不同实例天然按目录隔离。
- 无状态插件不显示下拉框，也不关心 instance；有实例划分的插件必须在每个工具里稳定使用这个 instance id。

### 4. UI token：不把 admin token 交给页面

现有 `POST /v1/plugins/call` 只认 admin token，所以 UI 不能直接拿它。为 UI 增加单独的短时插件作用域授权：

1. 用户在 Truss 管理页/插件详情点“打开界面”时，用已有 admin 身份向 Host 申请一次性 UI ticket；
2. Host 生成短时随机 ticket，绑定插件（name@version）和允许的工具范围，只存内存；
3. 浏览器用 ticket 打开 `/ui/<plugin>/`，Host 验证后设置 `HttpOnly; SameSite=Strict; Path=/ui/<plugin>/` 的 `truss_ui` cookie 并跳回不带 ticket 的地址；
4. `/ui/<plugin>/api/*` 只认这个 UI cookie；Host 校验通过后直接调用 `callStandalonePlugin`，**不向页面暴露 admin token、project token 或插件运行时 token**；
5. ticket/cookie 默认短过期（例如 30 分钟），可撤销；卸载/升级插件或重启 Host 后失效，用户重新打开界面即可。

UI token 只允许该插件自己的 UI API，不等于 admin：它不能安装/卸载插件、停宿主、调用 `/v1/admin/*` 或其他插件工具。所有 UI 调用仍走 root stack 的 standalone 审计（`plugin.standalone_call`）。

同源风险必须写清：当前 `/demo/` 把 admin token 存在浏览器 `sessionStorage`，如果插件页面与它同源，任意插件 JS 都能读到 admin token。**在允许非内置/不可信插件 UI 前，插件 UI 必须与 admin 页面隔离**（独立 loopback origin/端口最直接，或等价的沙箱 origin）；第一版只能用于仓库自带的受信任示例时也要在文档标明。长期建议把 UI 静态资源做成独立 origin，同样设置 scoped cookie，而不是把插件 JS 与 `/demo/` 放同一 origin。

## 实施切片

1. **Manifest/构建**：`plugin.json` 增加 `ui.entry`、`ui.instances`（可选 `ui.tools`）；`truss build` 复制静态 UI 进同一个插件 zip；补入口存在、路径穿越、拒绝 symlink、旧插件兼容测试。
2. **Host 静态托管**：注册 `/ui/<plugin>/...`，MIME/Cache/404、防止越权；插件列表/详情显示“打开界面”。先只读演示一个 `ui/index.html`。
3. **UI token**：管理页“打开界面”申请 ticket → scoped cookie → `/api/instances`、`/api/call`；补过期、跨插件、错误 token、admin token 不可替代 UI token 的测试。
4. **实例与 standalone 调用**：`GET /api/instances` 返回 `global` + 已注册项目；`POST /api/call` 校验实例/tool/input 后调用 `callStandalonePlugin`；补无项目、无 run/round/journal、无 projectToken 的测试。
5. **示例与文档**：给 hello/演示插件放一个最小 `ui/index.html`，演示从下拉框选实例 → 调工具 → 显示返回数据；文档写插件数据目录 `instances/<id>/` 与并发写约束。
6. **安全收口**：把 UI 静态资源隔离到独立 origin（或等价隔离方案），明确 admin 页面不再共享可被插件 JS 读取的凭据；之后再开放给可分享的第三方插件。

## 后果

- 插件只有一个 zip：带 `ui` 的包同时也含页面，分享/安装/升级/卸载都是一份；无 `ui` 的旧插件完全不受影响。
- Web UI 不依赖项目、workflow、round、project token；它复用 0089 的 standalone 调用与主 stack，实例只是显式的逻辑数据命名空间。
- 页面无需自己的后端，调用链只有 `静态页 → Truss UI API → 插件 tool`；所有数据读写仍由 Truss Host 校验并审计。
- 安全增量是必须的：UI token 的签发/过期/作用域、静态文件路径、插件工具 allowlist、跨 origin 隔离都要有测试，不能把 admin token 暴露给浏览器脚本。
- 本决策不做 DSH 原生 slot Client 插件，也不做每个插件自定义服务器；DSH 若未来提供入口，只是打开同一个 `/ui/<plugin>/`（或用独立 origin URL），不是另一套 UI 包。
