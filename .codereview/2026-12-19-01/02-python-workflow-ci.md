# 02 · Python dev-workflow 插件与 CI 自检

本文件覆盖 `plugins/dev-workflow`、仓库 `truss.project/workflow.dag.json` 的 plugin 节点、以及 `tools/repo_workflow_selfcheck.py` 与 `.github/workflows/ci.yml` 的自检链路。

---

<a id="cr-149"></a>
## CR-149（P1）工具命令失败返回 `ok:false` 被当成功，CI 自检可以假绿

- **位置**：[plugins/dev-workflow/plugin.py:18-28](../../plugins/dev-workflow/plugin.py#L18-L28)（`run`）、[:38-51](../../plugins/dev-workflow/plugin.py#L38-L51)（工具）、[twc/workflow/workflow.go:129-153](../../twc/workflow/workflow.go#L129-L153)、[tools/repo_workflow_selfcheck.py:97-107](../../tools/repo_workflow_selfcheck.py#L97-L107)
- **现象**：
  - `run()` 只把 `subprocess.run` 的结果编码为 JSON，`returncode != 0` 时返回 `{"ok": false, "exitCode": N, ...}`，**不抛异常**；
  - 只有 `project_check` 手工检查 `res["exitCode"]` 并 raise；`go_test`、`go_vet`、`cross_build`、`doc_sync` 直接 `return run(...)`；
  - `twc/workflow` 的规则是 `stepErr == nil` 就把该节点标为 `status: "ok"`，不解释插件返回的 `ok`/`exitCode`；
  - `repo_workflow_selfcheck.py` 只检查 `truss run .` 返回 0、输出里有 5 个节点 id、以及 `"status": "ok"` 计数 >= 5；没有检查 `output.ok`/`exitCode`。
- **证据**：
  - 临时 Go 探针（`twc/workflow`，已删除）：一个 plugin Caller 返回 `json.RawMessage(`{"ok":false,"exitCode":1}`), nil`，`workflow.Run` 返回 nil，`res.Steps[0].Status == "ok"`：
    ```text
    plugin output ok=false 仍得到 workflow status=ok output={"ok":false,"exitCode":1}
    ```
  - 代码路径也确认：`plugin.py` 的 `go_test`/`go_vet`/`cross_build`/`doc_sync` 不检查 `res["ok"]`；`workflow.go:134-153` 只看 `stepErr`。
  - CI 里虽然有独立的 `go test ./...` / `go vet ./...` 步骤，但 M30 的“Python workflow 五节点自检 OK”本身可以在这些节点真实失败时仍返回成功，M30 自举证据不可信。
- **建议**：
  - 统一插件工具失败语义：`run()` 在非零返回时 `raise RuntimeError`/返回带错误的结果；如果继续使用 `{ok:...}` 约定，则 `twc/workflow` 必须显式解释这个字段（或新增 `failOnOutputFalse` 契约），二者选一并写进插件 API 文档；
  - `repo_workflow_selfcheck.py` 断言每个 node 的 `output.ok`/`exitCode`，不要只数 status 字符串；
  - 补负面测试：让 `go test` 失败（临时项目/注入 fake 命令即可）后，`truss run .` 与 selfcheck 必须 exit 非 0；
  - 现有五个工具的 happy path 已在 fresh data 上跑通（五个 `status: "ok"`），问题是失败语义，不是工具没启动。

---

<a id="cr-153"></a>
## CR-153（P2）`repo_workflow_selfcheck.py` 复用固定 data 目录，复跑直接 HTTP 400

- **位置**：[tools/repo_workflow_selfcheck.py:53-59](../../tools/repo_workflow_selfcheck.py#L53-L59)、[:70-96](../../tools/repo_workflow_selfcheck.py#L70-L96)
- **现象**：脚本用 `td = ROOT / ".cache" / "pywf-selfcheck"`、`data = td / "data"`，在 `data.mkdir(exist_ok=True)` 后直接启动宿主并 `POST /v1/plugins/install`。它没有清空 data、没有卸载已有插件、也没有用唯一目录；第二次运行/上一次失败留下插件后，install 返回 400，脚本以 traceback 退出。
- **证据**（本机实测）：
  - 第一次运行时 `.cache/pywf-selfcheck/data` 已有旧插件，脚本在 `http_json(.../v1/plugins/install)` 处失败：
    ```text
    urllib.error.HTTPError: HTTP Error 400: Bad Request
    ```
  - 将 data 移到 `data.prev-review`（fresh data）后运行成功，五节点 `status: ok` 并打印 `PYTHON WORKFLOW SELF-CHECK OK`；
  - 这证明固定 data 的残留是复跑失败的原因，不是插件本身不可用。评审结束已恢复原 data、删除新建的 run 目录。
- **建议**：用 `tempfile.TemporaryDirectory()` 或 `mkdtemp(prefix="truss-pywf-...")` 作为 `-data`，退出时清理；或脚本启动时卸载/删除测试 data（必须只删自己标记的目录）。同时把 host stdout/stderr 在失败时打印出来，当前 `urllib` 异常只显示 HTTP 400，没有服务端错误 body。
- **备注**：CI 每次是 fresh checkout，不会触发这个问题；但本地复跑、重试 CI job 和开发者验证会触发。`find_or_build_truss()` 还会优先使用已存在的 `bin/truss`（可能与当前源码不同），同属自检可重复性问题，建议至少记录/重新构建。
