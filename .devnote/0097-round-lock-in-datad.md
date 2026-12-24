# 0097 rounds.lock 迁入 dataDir，移除项目 .truss 目录

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0097",
  "title": "rounds.lock 迁入 dataDir，移除项目 .truss 目录",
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
- 状态：已定，待实现
- 相关：0088（workflow IO 与 round journal 迁入 dataDir）、0082（Host/ProjectContext 所有权）、0096（插件 Web UI 不受影响）

## 背景

0088 之后 round 的持久状态已全部放在 dataDir：

```text
<dataDir>/projects/<projectID>/
  rounds.json
  rounds/<roundId>.json
  runs/...
```

但 round 跨进程互斥锁仍使用项目目录下的 `.truss/rounds.lock`（`twc/round/lock_unix.go` / `lock_windows.go` 里的 `acquireRoundLock(root)`）。结果是每个写过 round 的项目都会留下一个空的 `.truss/` 目录，里面只有 `rounds.lock`；项目目录本身不再存放任何 round 状态，单独占一个目录没有意义，也容易让人误以为 round 数据还在项目里，或误提交该目录。

当前锁的职责只是保护 `rounds.json` / journal 的读-改-写短临界区，不承载“当前 active round”的业务语义；active round、lease、fencing token 都在 dataDir 的 `rounds.json` / journal 中。

正常入口（CLI/MCP round start/finish/renew、Goal 自动阶段、runhost journal）都经过 Host，由 Host 的单 dataDir 实例锁与项目 `ActMu` 串行；但 `twc/round` 仍是独立库，测试、`roundselfcheck` 等直接调用 `round.OpenStore` 后写 state 的路径不会被 Host 的 ActMu 覆盖，因此不能只靠“都走宿主”就完全删掉跨进程互斥。

## 备选方案

A. 保持现状 `.truss/rounds.lock`：不改代码，但项目目录多出一个无状态意义的 `.truss/`，与 0088“状态全在 dataDir”的所有权不一致，也让用户疑惑目录用途。

B. 把锁文件迁到 dataDir 的 project stateDir（采用）：锁仍在 OS 文件锁层面保证跨进程互斥，文件路径与 `rounds.json` 同级；项目目录不再创建 `.truss/`。

C. 删除文件锁，只依赖 Host 单实例锁 + `ActMu`：实现最简单，但 `twc/round` 直接调用/测试/脚本仍可能并发写 state，失去跨进程保护；若以后有独立工具直接调用 `round.Store` 会重新引入竞争。

D. 直接锁 `rounds.json` 本身：省一个文件，但 `rounds.json` 采用临时文件+rename 原子替换，锁 inode 会在 rename 后变化，不能可靠跨进程互斥；排除。

## 决策

采用 B：**锁文件跟状态文件一起放到 dataDir 的 project stateDir，项目目录不再创建 `.truss/`。**

### 1. 路径

```text
<dataDir>/projects/<projectID>/
  rounds.json
  rounds.lock          # 以前是 <projectRoot>/.truss/rounds.lock
  rounds/<roundId>.json
  runs/...
```

- `round.Store` 已有 `stateDir`（`OpenStore` 按 canonical `truss.project` 路径哈希算出），锁路径改为 `<stateDir>/rounds.lock`，不再使用 `Store.root`。
- `acquireRoundLock` 入参从项目根改为 stateDir（或接收 Store 的锁目录）；非 Windows 继续 `flock(LOCK_EX|LOCK_NB)`，Windows 继续 `LockFileEx`，语义不变：进程退出/强杀自动释放，文件残留空壳不阻塞下一次操作。
- 获取锁前确保 `stateDir` 存在（与 `saveState` 创建目录一致，权限保持现有 dataDir 目录约定）；错误信息里的锁路径也指向 dataDir。
- 锁文件与 state 文件同目录、同一所有权；`Store.root` 只用于项目语义（解析 project/workflow/context、project check），不用于持久状态与锁。

### 2. 项目目录与清理

- `round.OpenStore` / `Start` / `Finish` / `Renew` 等不再 `MkdirAll(<root>/.truss)`，也不再创建 `.truss/rounds.lock`。
- 项目目录只保留 `truss.project/`、`.devnote/`、`.codereview/`、`ROADMAP.md`、`AGENTS.md` 等项目产物，不因 round 产生 `.truss/`。
- 旧开发项目里已有的 `.truss/rounds.lock`（空文件/旧目录）不自动删除，也不做兼容读取；可在文档说明手动删除残留 `.truss/`。尚未正式发布，不保留旧锁路径 fallback。
- 检查 `.gitignore` / quickstart 模板里 `.truss/` 条目：若项目内已无任何 `.truss` 写入者则从模板移除，避免继续暗示项目里会生成该目录；如仍保留给用户手放临时文件则注明与 Truss 无关。

### 3. 文档与注释

- 更新 `projects.go`“项目目录只由 round Store 创建 `.truss/rounds.lock`”的注释；
- 更新 `twc/round` 文件头、`round_service`/`twc_round` 里提到 `.truss` 的路径说明；
- 更新 README / `docs/architecture.md` / `docs/quickstart.md` 中出现的项目 `.truss/rounds.lock` 描述（历史 devnote / `.codereview` 归档不追溯改写）。

### 4. 测试

- 锁文件路径测试：执行 start/finish 后断言 `<dataDir>/projects/<id>/rounds.lock` 存在；
- 断言项目目录下没有 `.truss/`（新项目全程不创建）；
- 并发 Start 仍只有一个成功；跨进程/锁占用时返回原有超时错误；
- 预先放一个空的 `<stateDir>/rounds.lock` 仍能正常 Start（OS 锁不因文件存在而阻塞）；
- 更新直接断言 `.truss/rounds.lock` 的现有测试、`roundselfcheck` 及相关测试辅助路径；
- 验证 `gofmt`、`go vet ./...`、`go test ./...`、`go test -race ./internal/... ./twc/... ./cmd/truss`、Linux/Windows 编译。

### 5. 实施切片

1. **Store/锁路径**：修改 `twc/round` 的 `Store.lock` 与 `acquireRoundLock` 使用 `stateDir`；补状态目录创建与锁路径测试。
2. **测试/工具/注释**：更新现有 round 测试、`roundselfcheck`、`projects.go` 注释与 `.truss` 相关说明；确认新项目不再产生 `.truss/`。
3. **文档与收口**：更新 quickstart/architecture/README 当前路径说明与 `.gitignore` 模板；跑全量测试与 race，记录到 ROADMAP。

## 后果

- 项目目录不再出现只含 `rounds.lock` 的 `.truss/`；round 状态与锁统一归 dataDir 的 `projects/<projectID>/` 管理，所有权清晰。
- 锁的临界区语义、fencing/lease/active round 逻辑、Host 的 `ActMu` 与单 dataDir 锁都不变；正常入口行为不变。
- 直接调用 `round.Store` 的测试/脚本仍享有跨进程互斥；锁随进程自动释放，dataDir 中残留空 `rounds.lock` 无害。
- 旧本地开发项目里的 `.truss/` 不会被自动清理；重新跑 round 时新锁写到 dataDir，旧文件可手动删。
- 删除旧锁路径无兼容层（尚未正式发布）；如果未来有外部工具依赖项目 `.truss/rounds.lock`，需要另行说明或迁移。

## 实施记录（2026-12-24）

- 已实现：`twc/round` 的 Unix `flock` 与 Windows `LockFileEx` 都以 `<dataDir>/projects/<projectID>/rounds.lock` 为锁路径；`Store.lock()` 改用 `stateDir`，round Start/Finish 不再创建项目 `.truss/`。
- 回归：新增 `TestRoundLockLivesInStateDirNotProject`（含预先存在空锁文件仍可 Start），并扩展 `TestProjectRoundActionDoesNotWriteLegacyRoundMirror` 断言无项目 `.truss/`、`stateDir/rounds.lock` 存在。
- 模板 `.gitignore` 的 `.truss/` 条目**保留**：`truss build` 的 `-out` / `-work` 默认仍是 cwd 下的 `.truss/.temp`，项目目录仍可能因 build 产生 `.truss/`（与 round 无关）；待 build 输出路径单独收口后再考虑移除模板条目。
