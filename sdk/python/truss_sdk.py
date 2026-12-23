"""Truss Python SDK（M11 第一版，仅标准库）。

用法（把本文件与你的脚本一起放进插件目录，例如 zip 里同时有 truss_sdk.py 与 plugin.py）：

    from truss_sdk import Plugin, Tool, serve

    def echo(data):
        return {"echo": data}

    serve(Plugin(name="echo-py", tools=[Tool("Echo", echo)]))

脚本作为 mode=python 的插件安装，manifest 的 runtime.command 写 "plugin.py"。
serve() 会绑定 127.0.0.1 随机端口、向 stdout 打印 TRUSS_ADDR=<host:port>（宿主协议），
并提供 /health 与 /call（X-Truss-Token 与 TRUSS_HOST_TOKEN 校验）。
能力辅助：config() / read_file(path) / write_file(path, data) / data_dir() / stat(path) / list_dir(path) /
call(plugin, tool, input) / publish(topic, data) / subscribe(topic, handler)。
"""
import json
import os
import sys
import threading
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

_event_handlers = {}
_event_lock = threading.Lock()
_call_ctx = threading.local()


class Tool:
    def __init__(self, name, run):
        self.name = name
        self.run = run


class Plugin:
    def __init__(self, name="", tools=None, startup=None):
        self.name = name
        self.tools = list(tools or [])
        # 可选：startup() 在开始服务前执行一次；异常只写 stderr，不阻止服务启动（与 Go SDK 一致）
        self.startup = startup


def config():
    """读取宿主注入的 TRUSS_PLUGIN_CONFIG（JSON 对象）；未设置返回 {}。"""
    raw = os.environ.get("TRUSS_PLUGIN_CONFIG", "")
    if not raw.strip():
        return {}
    try:
        value = json.loads(raw)
    except json.JSONDecodeError as exc:
        raise ValueError("TRUSS_PLUGIN_CONFIG 不是合法 JSON: %s" % exc)
    if not isinstance(value, dict):
        raise ValueError("TRUSS_PLUGIN_CONFIG 必须是 JSON 对象")
    return value


def _host_request(path, payload, headers=None):
    addr = os.environ.get("TRUSS_HOST_ADDR", "")
    if not addr:
        raise RuntimeError("未设置 TRUSS_HOST_ADDR")
    body = json.dumps(payload).encode("utf-8")
    hdrs = {"Content-Type": "application/json", "X-Truss-Token": os.environ.get("TRUSS_HOST_TOKEN", "")}
    if headers:
        hdrs.update(headers)
    req = urllib.request.Request(
        "http://" + addr + path,
        data=body,
        headers=hdrs,
        method="POST",
    )
    timeout = 30.0
    raw_timeout = os.environ.get("TRUSS_CALL_TIMEOUT", "")
    if raw_timeout.endswith("s"):
        try:
            timeout = max(0.1, float(raw_timeout[:-1]))
        except ValueError:
            pass
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            raw = resp.read()
    except urllib.error.HTTPError as exc:
        raw = exc.read()
    try:
        out = json.loads(raw.decode("utf-8"))
    except Exception as exc:
        raise RuntimeError("宿主响应不是合法 JSON: %s" % exc)
    if out.get("error"):
        raise RuntimeError(str(out["error"]))
    return out.get("data")


def _capability(capability, args):
    return _host_request("/v1/capability", {"capability": capability, "args": args})


def request_permission(capability, reason):
    """向宿主申请一个已被 manifest 声明但被 allowlist 拦截的能力；返回 approval dict。"""
    return _host_request("/v1/permissions/request", {"capability": capability, "reason": reason})


def read_file(path):
    """读逻辑根文件（与 Go SDK 一样统一发 fs.read；宿主按 path 前缀判根能力）。返回 bytes。"""
    data = _capability("fs.read", {"path": path})
    return data.encode("utf-8") if isinstance(data, str) else b""


def write_file(path, data):
    """写逻辑根文件（统一发 fs.write）；data 可为 str 或 bytes。"""
    text = data.decode("utf-8") if isinstance(data, (bytes, bytearray)) else str(data)
    _capability("fs.write", {"path": path, "data": text})


def data_dir():
    """返回宿主通过 TRUSS_PLUGIN_DATA 注入的插件数据目录。"""
    return os.environ.get("TRUSS_PLUGIN_DATA", "")


def stat(path):
    """返回逻辑根文件信息 dict：{"size": int, "isDir": bool}。"""
    return _capability("fs.stat", {"path": path})


def list_dir(path):
    """列出逻辑根目录项名字，返回 list[str]。"""
    return _capability("fs.list", {"path": path})


def call(plugin, tool, input):
    """经宿主代理调用依赖边上的另一插件工具（plugin.call）；input 可为 dict/list/str/bytes。"""
    if isinstance(input, (bytes, bytearray)):
        input = input.decode("utf-8")
    if isinstance(input, str):
        try:
            input = json.loads(input)
        except json.JSONDecodeError:
            pass
    depth = getattr(_call_ctx, "depth", 0) + 1
    return _host_request(
        "/v1/plugin/call",
        {"target": plugin, "tool": tool, "input": input},
        headers={"X-Truss-Call-Depth": str(depth)},
    )


def publish(topic, data):
    """向宿主事件总线发布事件（要求 bus.publish）。"""
    depth = getattr(_call_ctx, "depth", 0)
    _host_request("/v1/bus/publish", {"topic": topic, "data": data}, {"X-Truss-Call-Depth": str(depth)})


def subscribe(topic, handler):
    """订阅 topic；handler(data) 在宿主 __truss_event 投递时被调用。"""
    if handler is None:
        raise ValueError("subscribe 需要 handler")
    _host_request("/v1/bus/subscribe", {"topic": topic})
    with _event_lock:
        _event_handlers.setdefault(topic, []).append(handler)


def serve(plugin):
    """绑定本地 HTTP、打印 TRUSS_ADDR、执行 startup 并开始服务（阻塞）。"""
    tools = {t.name: t for t in plugin.tools}
    token = os.environ.get("TRUSS_HOST_TOKEN", "")
    insecure = os.environ.get("TRUSS_INSECURE") == "1"

    class Handler(BaseHTTPRequestHandler):
        def log_message(self, fmt, *args):  # 不把宿主调用写进 stderr 噪声
            pass

        def _reply(self, status, body=b"", content_type="application/json"):
            self.send_response(status)
            self.send_header("Content-Type", content_type)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            if body:
                self.wfile.write(body)

        def do_GET(self):
            if self.path == "/health":
                self._reply(200, b"", "text/plain")
                return
            self._reply(404, b"not found", "text/plain")

        def do_POST(self):
            if self.path != "/call":
                self._reply(404, b"not found", "text/plain")
                return
            if not insecure and (not token or self.headers.get("X-Truss-Token") != token):
                self._reply(200, json.dumps({"error": "令牌无效"}).encode("utf-8"))
                return
            try:
                length = int(self.headers.get("Content-Length", "0"))
                req = json.loads(self.rfile.read(length).decode("utf-8") or "{}")
            except Exception as exc:
                self._reply(200, json.dumps({"error": "请求不是合法 JSON: %s" % exc}).encode("utf-8"))
                return
            method = req.get("method")
            # 每个请求都是新线程：事件与工具分支都必须先把宿主传的深度绑定到当前线程。
            try:
                _call_ctx.depth = int(self.headers.get("X-Truss-Call-Depth", "0") or "0")
            except ValueError:
                _call_ctx.depth = 0
            if method == "__truss_event":
                ev = req.get("data") or {}
                topic = ev.get("topic", "")
                data = ev.get("data")
                with _event_lock:
                    handlers = list(_event_handlers.get(topic, []))
                try:
                    for handler in handlers:
                        handler(data)
                    body = json.dumps({"data": {"delivered": len(handlers)}}).encode("utf-8")
                except Exception as exc:
                    body = json.dumps({"error": str(exc)}).encode("utf-8")
                self._reply(200, body)
                return
            tool = tools.get(method)
            if tool is None:
                self._reply(200, json.dumps({"error": "未知工具 %r" % method}).encode("utf-8"))
                return
            try:
                out = tool.run(req.get("data"))
                body = json.dumps({"data": out}).encode("utf-8")
            except Exception as exc:  # 业务错误返回 200 + error 字段（宿主协议）
                body = json.dumps({"error": str(exc)}).encode("utf-8")
            self._reply(200, body)

    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    host, port = server.server_address[0], server.server_address[1]
    print("TRUSS_ADDR=%s:%d" % (host, port), flush=True)
    if plugin.startup is not None:
        try:
            plugin.startup()
        except Exception as exc:  # 与 Go SDK 一致：启动钩子失败不阻止服务
            print("truss_sdk: 启动钩子失败: %s" % exc, file=sys.stderr)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()
