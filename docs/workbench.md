# Truss Workbench（0099）

`/workbench/` 是内嵌在单 exe 里的只读管理控制台，替换 `/demo/`（旧地址 301 到 `/workbench/`）。原型来自 `docs/workbench/prototypes/` 的 18 张 light/dark 静态导出（按用户要求去掉 sign-in 两张；登录引导仍由工作台页面提供）。

## 登录

```bash
truss workbench                 # 读 <data>/admin.token，申请一次性 ticket，打开 /workbench/#ticket=...
truss workbench -no-open        # 只打印 URL
```

1. CLI POST `/v1/workbench/tickets`（admin token），ticket 随机、一次性、TTL 60 秒、仅内存；Host 重启后失效。
2. 浏览器打开 `/workbench/#ticket=...`；页面 POST `/v1/workbench/session` 原子消费 ticket，换 `truss_workbench` cookie（HttpOnly、SameSite=Strict、Path=/，30 天滑动/90 天绝对上限，loopback HTTP 不设 Secure），清空 fragment。
3. 已有有效 cookie 直接进入；无 cookie/ticket 显示引导页，不自动签发 ticket。手动 token 兜底走 `/v1/workbench/session/token`，提交后清空输入框，不写 storage。
4. 会话按 dataDir 持久化在 `workbench_sessions.json`（只存 sessionID 哈希 + CSRF/过期时间；admin token 轮换后失效）。POST `/v1/workbench/logout` 退出。

`truss_workbench`（Path=/）与 `truss_ui`（Path=/ui/<plugin>/）互不复用。工作台内点“Open UI”用 cookie + `X-Truss-CSRF` 申请插件 ticket 并新 tab 打开，不把 admin token 交给页面。管理 API 的 cookie 写请求必须同源 Origin + CSRF，拒绝 `Origin: null`；插件 UI 路由不读取 workbench cookie。

## 当前只读页面

- Overview：项目/插件/run/round 计数、活动 run、最近 round、dataDir
- Projects：已注册项目 id/name/root/source
- Workflow runs：run 列表与详情 JSON
- Log viewer：最近宿主事件与过滤
- Rounds & journal：各项目 rounds.json 当前/最近 round 摘要
- Plugin manager：已安装插件；有 UI 的插件可申请 ticket 打开
- Goals & approvals：从各项目 goals/*.json 读取目标；从已加载的项目 runtime 读取 pending/历史审批
- Workflow choreographer：只读读取已注册项目的 truss.project/workflows/*.json 与节点列表
- Build plugins：原型入口已留，构建仍走 `truss build`，交互是后续切片

页面只用嵌入的 `/workbench/workbench.css`、`/workbench/workbench.js`，无 CDN/外链；CSP `default-src 'self'`，no-store/no-referrer/nosniff。支持 light/dark。
