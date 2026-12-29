# 017 · 插件 UI 的 sandbox iframe 加载外部 CSS/JS 被 SameSite cookie 拦截

**场景**：2026-12-29 给 `lienis-site` 做 Web UI，按 `docs/plugin-ui.md` 的说法把样式和脚本放成 `ui/style.css`、`ui/app.js`，在 `ui/index.html` 里用相对路径 `<link>` / `<script src>` 引用。

**踩到的**：
- shell 把 UI 放进 `sandbox="allow-scripts"` 的 iframe；浏览器把不透明源当跨源，请求 `assets/style.css` / `assets/app.js` 时不带 `truss_ui` cookie（抓包见 `Sec-Fetch-Site: cross-site`、没有 Cookie 头），宿主返回 401 → 页面只剩裸 HTML，样式和脚本都不加载；
- 但 `docs/plugin-ui.md` 写的是「包内相对资源可以直接引用」，还在 CSP 一节说相对资源可加载；这个限制文档没写；
- 同一次还发现 `docs/plugin-ui.md` 没写：项目 runtime 冷启动时第一次 `/api/call` 会返回 503 `starting`（需要重试）；`/api/call` 返回 `{ok,data}`，插件结果又是 `{plugin,version,data}`，要解两层；实例列表 `/api/instances` 的形状与 `project:<id>` 的选择方式也只从源码里看到。

**期望**：
- 修一下宿主，让文档里说的「包内相对资源直接引用」在 sandbox iframe 里真的可用（例如对外部资源换一种不依赖 SameSite cookie 的鉴权方式）；
- 不行的话就把「CSS/JS 必须内联」、503 starting 重试、返回体层级、instances 结构补进 `docs/plugin-ui.md`。
