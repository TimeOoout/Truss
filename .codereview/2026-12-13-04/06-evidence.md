# 06 · 第五轮证据

本文件记录第五轮 CR 的基线、覆盖率、构建、探针输出与工作区状态。**生产代码未修改**；全部临时探针已删除。

---

## 1. 基线

```text
commit                 19e0f24  (chore: 第四轮 P2/P3 未清完，版本回到 v1.0.9-beta.4)
工作区                 干净（评审开始时）
go version             go1.27.5 windows/amd64
评审版本               v1.0.9-beta.5（进入第五轮 CR，同轮 N+1）
```

环境注意：本机 `ExecutionPolicy` 禁止运行 `.ps1`（`.\env.ps1` 会被拒绝），所有命令改为在每条 shell 里显式设置 `GOROOT/GOCACHE/GOTMPDIR/GOPATH/GOMODCACHE/GOENV/GOFLAGS/CGO_ENABLED`，用 `$root\.goSDK\go1.27.5` 里的 go。

---

## 2. 静态检查与测试

```text
go vet ./...                        exit 0
gofmt -l cmd internal sdk           无输出
go test ./... -count=1 -v           204 个 PASS 行（171 顶层 + 33 子测试），0 FAIL，1 SKIP
```

唯一的 skip 是环境限制，不是回归：

```text
--- SKIP: TestSymlinkEscapeRejected (0.00s)
    limits_test.go:31: 当前环境不允许创建符号链接: A required privilege is not held by the client.
```

与 ROADMAP 的「204 个用例全过」一致（本轮按 `--- PASS` 行计数，含子测试）。

### 覆盖率

```text
go test ./... -count=1 -cover
```

| 包 | 本轮 | 第四轮 |
|---|---|---|
| internal/app | **0.0%** | 0.0% |
| cmd/truss | 0.0% | 0.0% |
| internal/build | 29.0% | 29.0% |
| internal/capability | 77.6% | 76.2% |
| internal/gate | 89.4% | 89.4% |
| internal/graph | 81.4% | 81.4% |
| internal/httpapi | 75.8% | 75.9% |
| internal/logging | 76.3% | 76.3% |
| internal/manifest | 63.6% | 63.6% |
| internal/registry | 57.5% | 57.5% |
| internal/repair | 84.5% | 84.5% |
| internal/runtime | 70.5% | 70.0% |
| internal/scheduler | 80.1% | 80.1% |
| internal/toolchain | 51.4% | 51.4% |
| sdk | 30.3% | 30.3% |

`internal/app` 仍是 **0 覆盖**，而本轮 P2 里的 [CR-071](01-install-command-and-reload.md#cr-071)（reload 生命周期）、[CR-073](04-identity-auth-observability.md#cr-073)（崩溃现场）、[CR-074](04-identity-auth-observability.md#cr-074)（同名映射）、[CR-075](04-identity-auth-observability.md#cr-075)（令牌）全部落在这一层。

`internal/build` 内部更细：`Build`、`envFor`、`artifactName`、`sha256Hex` 均为 0%，只有 `Assemble` 有测试（`cr-build` 分片实测）。

---

## 3. Release 构建

```powershell
go build -trimpath -ldflags "-s -w" -o .temp/truss-cr5.exe ./cmd/truss
(Get-Item .temp/truss-cr5.exe).Length
```

```text
8568832   # 8.17 MiB / 8.57 MB；ROADMAP 顶部写 8.12 MB（见 CR-080）
```

---

## 4. 探针与命令级证据

所有探针文件名统一 `zz_probe_*_test.go`，跑完即删；下表列出每个探针验证的结论。

| 编号 | 探针/命令 | 输出（摘） | 对应 finding |
|---|---|---|---|
| 1 | `internal/runtime/zz_probe_cmdpath_test.go`：清单 `runtime.command` 指向插件目录外的 `os.Executable()` | `executed "…\runtime.test.exe" (outside workDir …), reported addr="127.0.0.1:9"`；`join(workDir, ..\..\Windows\System32\cmd.exe)` 两级逃逸 | CR-063 |
| 2 | `internal/registry/zz_probe_entry_test.go`：`entryPath` 对 7 种 command/entry 形态 | `sub/plugin.exe → entry="plugin.exe"`、`..\x.exe → entry="x.exe"`、`C:\Windows\System32\calc.exe → entry="calc.exe"`、`/bin/sh → entry="sh"`；wasm 的 `sub/plugin.wasm` 报 `ErrInvalidEntry` | CR-063 |
| 3 | `internal/manifest/zz_probe_cr_test.go`：M-005/M-021/M-003 边界、尾随 JSON、根 null、重复键、codename 字节数 | 6 种命令形态全过 Validate；`{...}]`/`{...}}` 被接受；`null → ok`；16 汉字触发 M-021 | CR-063、CR-084、CR-081 |
| 4 | `internal/gate/zz_probe_gate_test.go`：重复清单、重复依赖、重复能力 | `M-003:1 M-004:1 M-016:1`；`G-002 条数=2`；`G-006 条数=2` | CR-085 |
| 5 | `internal/graph/zz_probe_graph_test.go`：400 组随机图 vs 暴力解 | 分层/环/最高满足版本全部一致 | 已核实 |
| 6 | `internal/toolchain/zz_probe_ensure_test.go`：篡改的 zip + 全零哈希 | `Ensure` 返回解压出的 `go.exe`，`err=nil` | CR-065 |
| 7 | `internal/toolchain/zz_probe_hash_test.go` + 真实下载 | 79,174,232 B / 11 s / `d32fac0b…e1847` 与内置值一致 | 已核实（下载路径本身正确） |
| 8 | 真实 CLI：全新 `.truss/.toolchain` 下 `truss build` | `全部下载源失败: … open …go1.27.5.zip.tmp: The system cannot find the path specified.` | CR-066 |
| 9 | 真实 CLI：`truss build`（无参数） | `插件包: .truss\.bundle\-exec.zip`、`清单: .truss\.bundle\-manifest.json` | CR-078 |
| 10 | `internal/build/zz_probe_build_test.go`：`Assemble` 产物检查 | `observed=map[source:build toolchain:go1.27.5 builtAt:… artifact:…]`，`pluginRefs:<nil>`、`capabilitiesUsed:<nil>`；zip 条目 `mode=-rw-rw-rw-`；跨秒两次 archive `identical=false` | CR-067、CR-083 |
| 11 | `internal/build/zz_probe_vcs_test.go`：`go version -m` | 产物含 `vcs.revision`/`vcs.modified` | CR-083 |
| 12 | `internal/repair/zz_probe_cr_test.go`：401 条幻影、`maxOps`=8/9、`NewPlan` 预算、forbidden 泄漏、负代价 | `ops=400, unresolved=1, feasible=false`（401 条）/`feasible=true`（400 条），401 候选 37.8 s；`Optimal(maxOps=8) → ok=false, computed=true`；`Repair total=8` vs `NewPlan total=5, feasible=true`；禁用操作仍出现在计划里；`CostModel{DropHard:-10} → total=-10` | CR-069、CR-070、CR-079、CR-082 |
| 13 | `internal/httpapi/zz_probe_http_test.go`：`/v1/check` vs `/v1/repair` 同一错误清单 | check → `200 {ok:false,"M-003"…}`；repair → `400 {"error":"无法修复: repair: …gate: …"}` | CR-082 |
| 14 | `go test -tags eval -run TestAblation -v ./internal/repair` | `样本 190 组；交集 183 组`；纯贪心 7/6.311/4，前瞻 0/6.311/4，局部搜索 0/6.262/0，与 `docs/repair-eval.md` §2 一致 | 已核实（实验可复现） |

---

## 5. 与第四轮基线的差异

| 项 | 第四轮（`cc7dc43`） | 第五轮（`19e0f24`） | 说明 |
|---|---|---|---|
| 用例 | 204 pass 事件（171 顶层） | 204 PASS 行（171 顶层 + 33 子） | 同一口径，未回归 |
| skip | 未记录 | 1（`TestSymlinkEscapeRejected`） | 环境无符号链接权限 |
| release | 8,568,832 B | 8,568,832 B | 完全一致（`19e0f24` 只改文档） |
| 版本串 | 39 文件 / 41 处 | 39 文件 / 41 处 | 全部 `v1.0.9-beta.4`，无漂移 |
| app 覆盖 | 0% | 0% | 未变 |

---

## 6. 工作区状态

```text
git status --short     # 评审与探针阶段：空
```

- 生产代码未修改；
- 探针文件（`zz_probe_*`）全部删除，`.cache/cli`、`.cache/release`、`.temp/truss-cr5.exe` 为临时产物，均已清理或位于被忽略目录；
- 本轮对仓库的改动只有：新增 `.codereview/2026-12-13-04/`、更新根索引、以及版本头/阶段（`v1.0.9-beta.5`）。

> 说明：`.codereview/` 在 `.gitignore` 出现前就已被跟踪（37 个文件），所以新增评审目录会以未跟踪文件出现，是否提交由项目负责人决定。
