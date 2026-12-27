# 0102 wasm 宿主联网能力（`net.out`）与 SDK HTTP 代理

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0102",
  "title": "wasm 宿主联网能力（net.out）与 SDK HTTP 代理",
  "date": "2026-12-27",
  "status": "draft",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

- 日期：2026-12-27
- 状态：草案，仅讨论方法；**不实现、不修改现有行为**
- 相关：0050（wasm 能力桥）、0052（wasm 总线与 SDK 能力清单）、0072（WASI 句柄式 FS 与配额）、0079（运行时权限审批）、0014（可达性）、0002（`net.out` 旧称）

## 背景

wasm 插件由 wazero 以 wasip1 运行：当前没有 socket，SDK 只能通过 stdin/stdout 的 `host_id` 能力桥使用
`fs.*`、`plugin.call`、`bus.*`。这能保证 wasm 的网络不可达，但也让需要调用外部 HTTP API、下载数据或发送
Webhook 的 wasm 插件无法实现。

目标不是给 wasm 打开一个任意 socket，而是补一个**由宿主代发的 HTTP(S) 客户端能力**：

- wasm 仍然没有 socket，只把结构化的请求交给宿主；
- DNS、TLS、重定向、出口策略、超时、审计全部在宿主侧统一执行；
- 插件不能借这个能力访问宿主本机、云 metadata 或内网服务，除非项目明确授权；
- 第一版只做出站 HTTP(S) 请求；不做入站监听、任意 TCP/UDP、WebSocket 或流式响应。

仓库历史设计里已经出现过 `net.out` 这个能力名（0002 共享缓存、`docs/manifest.md` 的
`truss.Net()` 示例），但一直未实现。本稿把它作为对外能力名继续使用（实际只实现 HTTP(S)，
如果将来要支持 raw socket 应另立能力，不能复用 `net.out`）。

## 备选方案

| 方案 | 说明 | 结论 |
|---|---|---|
| A. 让 wasm 内嵌 HTTP/TLS 客户端并接入 WASI socket | 需要 wazero/WASI socket 扩展；TLS 证书校验和 SSRF 限制跑在不可信插件里，宿主难以审计或阻断；密码学与网络栈也会增大 wasm 体积 | 不采用 |
| B. 给 wasm 一个通用 TCP/UDP 代理能力 | 表达力强，但任意端口/任意目标无法用简单 host allowlist 约束，容易变成端口扫描或数据外泄通道 | 不采用 |
| C. 宿主 HTTP 代理能力 `net.out` + 带 host scope 的授权 + SDK `HTTPDo` | 与现有 fs/call/bus 能力桥同路；策略、TLS、审计、配额集中在一个可达执行点；SDK 可跨 wasm/exec 统一 | **建议采用** |
| D. 只做固定的宿主工具（如 `fetch-json`） | 第一版简单，但每个业务 API 都要新增工具/能力，SDK 无法自由构造方法、Header、Body；可作为上层便利函数，不替代 C | 不采用为底座 |

## 决策

以下为**建议稿**，尚未定稿或实现。

### 1. 能力与授权边界

能力名：`net.out`。manifest 必须显式声明：

```json
{
  "declared": {
    "capabilities": { "requires": ["net.out"] },
    "net": { "hosts": ["api.example.com"] }
  }
}
```

`net.hosts` 只是清单自述的**访问意图**，不能自我授权。真正授权在项目侧，且必须**显式限定 host**：
推荐新增项目字段（也可以讨论改成带作用域的权限字符串 `net.out:api.example.com`）：

```json
{
  "permissions": ["net.out"],
  "network": { "allow": ["api.example.com", "*.githubusercontent.com"] }
}
```

约束：

- `permissions` 允许 `net.out`、但 `network.allow` 为空 → **fail closed**，不能解释为全网；
- host scope 支持精确 hostname 与 `*.example.com`（只匹配子域，不匹配 apex，不做正则）；
- 可显式写 `host:port`；未写端口时只允许 URL 的默认 80/443；
- 只允许 `http`、`https`；拒绝 `file:`、`data:`、`gopher:`、`ftp:` 等 scheme；
- 默认拒绝 loopback、RFC1918 私网、链路本地、组播、保留地址、IPv6 ULA 与云 metadata（如
  `169.254.169.254`）；需要本地调试时，项目侧显式 `allowPrivate: true` 才能放行；
- URL 中的 `userinfo`（`https://user:pass@...`）拒绝或剥离，不作为认证机制；
- 每个实际请求（包括重定向后的目标）都按同一套能力 + host scope 重新检查。

### 2. SDK 接口

Go SDK（exec 与 wasm 共用）新增：

```go
type HTTPRequest struct {
    Method  string
    URL     string
    Headers map[string][]string
    Body    []byte
    Timeout time.Duration // 可选；宿主仍有硬上限
}

type HTTPResponse struct {
    Status   int
    Headers  map[string][]string
    Body     []byte
    FinalURL string // 跟随重定向后的最终 URL
}

func HTTPDo(ctx context.Context, req HTTPRequest) (*HTTPResponse, error)
```

可选便利函数：`GetJSON` / `PostJSON`。第一版不直接暴露 `net/http.Transport` 或自定义 socket；
标准 `net/http` 在 wasip1 下没有可用 socket，直接给一个 `RoundTripper` 也容易让重定向、cookie、
超时由 SDK 侧的 `http.Client` 偷偷决定，策略语义不透明。

语义：

- 网络失败、超时、策略拒绝返回 `error`；HTTP 404/500 是**正常响应**，`Status=404/500`，不能当 error；
- 请求/响应体二进制安全；wasm stdio 桥用 base64 或带长度的二进制帧，不能用字符串拼 JSON；
- 响应第一版整包读入并受大小上限约束；不做 chunk/SSE 流式，若要流式再设计类似
  `fs.open/read/close` 的 `net.open/read/close` 句柄；
- 插件只能设置普通请求头和请求体；`Host`、`Connection`、`Transfer-Encoding`、`Upgrade`、
  `Proxy-*` 等由宿主保留或拒绝；
- 不读取宿主环境变量里的 `HTTP_PROXY` / `HTTPS_PROXY`，不自动带宿主 cookie/认证信息；
  插件需要认证头就自己显式设置，但审计必须脱敏。

### 3. wasm 传输与宿主调用链

沿用现有 `host_id` 请求/应答协议，新增一个 wire 操作（例如 `net.http`）；manifest 能力与授权仍叫
`net.out`。请求包含 `method/url/headers/body(base64)/timeoutMs`，响应包含
`status/headers/body(base64)/finalUrl`。由 `runtime.Wasm` 的 `Capability` 回调转给
`capability.Host` 的 HTTP 执行入口，策略检查、审计、配额都在宿主完成。

exec/Python SDK 也能走 `/v1/capability` 的同名能力；但 exec 进程本身不受 wasm 那种网络不可达
约束，直接 `net/http` 仍可绕过 SDK，这点必须在文档里如实说明。

### 4. 宿主侧执行边界

用独立的 `netclient`（或等价包），不能复用 `http.DefaultClient`：

- `http.Transport{Proxy: nil}`，强制 TLS 校验（插件不能传 `InsecureSkipVerify`）；
- 自定义 `DialContext`：宿主解析域名，检查解析出的每个 IP；固定 IP 拨号防 DNS rebinding；
  TLS `ServerName` 仍用原 hostname；
- `CheckRedirect`：最多 3–5 跳；每一跳重新检查 scheme/host/IP/端口；跨 origin 时剥离
  `Authorization`、`Cookie` 等敏感头；
- 默认上限：请求体 1 MiB、响应体 4–8 MiB（解压后也检查）、响应头 64 KiB、单请求 total timeout
  30 秒（宿主硬上限 60 秒）、连接/TLS 抖动各自超时；
- 单插件并发请求上限（例如 4）和每个 Host 生命周期的总响应字节配额（与 fs 的 64 MiB 配额同风格）；
- 超时、工具取消、插件 Stop 时取消 in-flight 请求；
- 审计事件记录 `plugin`、`method`、`host`、`path`（query 可脱敏）、`status`、`bytes`、
  `durationMs`、`redirects`；**不记录** `Authorization`、Cookie、完整 body 或含 token 的 query；
- 需要区分：策略拒绝（403/能力错误）、目标被禁（SSRF/私网）、超时、响应过大、以及上游 HTTP 状态。

### 5. 审批与配额策略

现有运行时审批 key 是 `(plugin, capability, runID)` 粒度，没有 host scope。第一版建议先做静态项目
allowlist，`net.out` 的每个请求都过 allowlist；per-host 的 `RequestPermission` / 审批扩展留到后续
（否则会把现有审批模型和 UI 一起改动）。审批通过前请求仍必须被拒绝，不能靠审批绕过静态策略。

### 6. 扫描与文档

`truss build` 的 AST 观测扫描把 `sdk.HTTPDo`（以及便利函数）映射为 `observed.capabilitiesUsed += net.out`；
G-006 继续只对显式通过 SDK 的调用负责。manifest/project schema、`docs/sdk-capabilities.md`、
`docs/manifest.md` 与 ROADMAP 需要同步；`net.out` 不进入现有 `workspace.*`/`run.*` 逻辑根命名。

## 后果

- 本文只是设计稿；当前代码没有 `net.out`、没有 `HTTPDo`、没有新 schema 字段，也没有为 wasm 打开 socket。
- 若采纳，最小第一版涉及：`capability` 与 project schema 的 host scope、安全 HTTP client、wasm host_id
  wire、Go SDK `HTTPDo`、manifest 扫描与审计、wasm 真宿主 E2E + SSRF/DNS/重定向/大小/超时/取消回归测试。
- 主要风险：SSRF 与 DNS rebinding、重定向泄露凭据、私网访问、响应炸弹/大文件占用内存、审计日志泄露
  URL 中 token、配额被长期 Host 耗尽。以上都必须在宿主执行点处理，不能只靠文档约定。
- 待拍板：host allowlist 落在 `network.allow` 还是 scoped `permissions`；是否允许显式私网；第一版是否
  需要 SSE 流式；exec/Python 是否走同一代理；per-host 审批的模型和 UI。
