# demo-web 演示模板

独立静态演示页；**不内嵌 admin token**。用浏览器打开 `index.html`（或任意静态服务器），把 API 地址默认指向
`http://127.0.0.1:7777`；只有写操作才需要在页面手动粘贴管理员令牌（仅存 `sessionStorage`）。

当前内置的 `/` 页面已去掉 token 注入，但仍是一个内联的控制台页面；本目录是后续独立演示模板的起点
（可由 `tools/build_template_dist.py` 打进分发包）。