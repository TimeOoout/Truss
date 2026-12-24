# Truss Workbench（0099 / 0101）

`/workbench/` 是内嵌在单 exe 里的本地管理控制台，替换 `/demo/`（旧地址 301 到 `/workbench/`）。0099 首版为只读看板，0101 Slice 1 起补齐审批与 run 控制的受控操作；原型来自 `docs/workbench/prototypes/` 的 20 张 light/dark 静态导出（含 sign-in light/dark 两张，按用户要求恢复）。

这些原型在仓库中保留原始导出；文档站构建时会给站点副本注入统一的 SEO/分享元数据，并移除 Google Fonts 外链后回退到系统字体，原始文件不改。

## 登录

```bash
truss workbench                 # 读 <data>/admin.token，申请一次性 ticket，打开 /workbench/#ticket=...
truss workbench -no-open        # 只打印 URL
```

1. CLI POST `/v1/workbench/tickets`（admin token），ticket 随机、一次性、TTL 60 秒、仅内存；Host 重启后失效。
2. 浏览器打开 `/workbench/#ticket=...`；页面 POST `/v1/workbench/session` 原子消费 ticket，换 `truss_workbench` cookie（HttpOnly、SameSite=Strict、Path=/，30 天滑动/90 天绝对上限，loopback HTTP 不设 Secure），清空 fragment。
3. 已有有效 cookie 直接进入；无 cookie/ticket 显示引导页，不自动签发 ticket。手动 token 兜底走 `/v1/workbench/session/token`，提交后清空输入框，不写 storage。
4. 会话按 dataDir 持久化在 `workbench_sessions.json`（只存 sessionID 哈希 + CSRF/过期时间；admin token 轮换后失效）。宿主启动时已有非空 `admin.token` 会复用，只有停宿主后删除/替换它再启动才会轮换并使旧 session 失效。POST `/v1/workbench/logout` 退出。例行已认证请求的 `lastSeen`/滑动期限最多每分钟落盘一次；登录、logout 与过期清理立即落盘。

`truss_workbench`（Path=/）与 `truss_ui`（Path=/ui/<plugin>/）互不复用。工作台内点“Open UI”用 cookie + `X-Truss-CSRF` 申请插件 ticket 并新 tab 打开，不把 admin token 交给页面。管理 API 的 cookie 写请求必须同源 Origin + CSRF，拒绝 `Origin: null`；插件 UI 路由不读取 workbench cookie。

## 当前页面

- Overview：项目/插件/run/round 计数、活动 run、最近 round、dataDir
- Projects：已注册项目 id/name/root/source
- Workflow runs：run 列表与详情 JSON；`starting` / `running` / `waiting` 的 run 可点 Stop run 取消
- Log viewer：最近宿主事件与过滤
- Rounds & journal：各项目 rounds.json 当前/最近 round 摘要
- Plugin manager：已安装插件；有 UI 的插件可申请 ticket 打开
- Goals & approvals：从各项目 goals/*.json 读取目标；从已加载的项目 runtime 读取 pending/历史审批；pending approval 可 Approve once / Approve for run / Reject
- Workflow choreographer：只读读取已注册项目的 truss.project/workflows/*.json 与节点列表
- Build plugins：只读显示 `<dataDir>/src` 源码目录、CLI 构建步骤与相关 build 日志；实际构建仍走 `truss build`

页面只用嵌入的 `/workbench/workbench.css`、`/workbench/workbench.js`，无 CDN/外链；CSP `default-src 'self'`，no-store/no-referrer/nosniff。支持 light/dark 与 English/中文切换（默认跟随浏览器语言，选择保存在 `localStorage`，不保存任何 token）；页面内所有导航、表格、空状态、提示和 sign-in 文本均随语言切换。

## 受控操作（0101 Slice 1）

- Approve once / Approve for run / Reject 调用既有 `POST /v1/approvals/{id}/decision`；工作台 cookie 请求带 `X-Truss-Project: <projectRoot>` 指向 snapshot 中该审批所属项目，服务端从工作台认证派生 `decidedBy=human`（请求体里的 by 自报不生效）。工作台仍不接触 admin token。
- Stop run 调用 `POST /v1/runs/{id}/cancel`（admin token、拥有该 run 的项目 token 或工作台 cookie 均可）。活动 run 使用可取消 context；运行中的节点会收到取消，排队等待项目 RunMu 的 starting run 也会被 context 唤醒，终态记录以 failed + context canceled 记录；已完成/不存在 run 返回 409，不再伪装成功。后台取消在下一轮刷新显示。
- 页面默认每 2 秒自动刷新，页面不可见时暂停；顶栏 Auto-refresh 按钮可手动暂停/恢复，Refresh 可立即刷新。操作按钮请求中禁用，成功/失败以 toast 提示；401 回到登录引导。Stop run 与 Reject approval 需确认。
- Slice 1 只覆盖审批与 run 控制；Rounds finish/abort、插件安装/卸载、Hooks 配置、Goals 控制、SSE 等仍按 0101 §6 后续切片。
