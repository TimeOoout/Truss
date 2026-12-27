# 随笔：未规划的想法

> 对应版本：v2.7.2-alpha（最后核对 2026-12-27）
>
> 这里只记录**临时、尚未规划**的想法，不代表承诺路线，也不进入 [ROADMAP.md](../ROADMAP.md)。
> 想法成熟后，先写 `.devnote` 记录取舍，再升级为 ROADMAP 里的里程碑。

## 候选

### 插件自动打包 / 导出

- `truss plugin export`：从已安装记录重建可直接安装的标准 zip；支持 `publisher/name`、`-o` / `--all`、哈希校验与可复现打包。
- `truss build --target=auto`：按源码自动识别 Python / wasm / exec，减少手工参数。
- 边界：已安装包只能导出产物与随包文件，不包含 Go 源码；源码打包仍走 `truss build` / `template export`。
- 状态：方案已讨论，**未排期、未实现**。

### wasm 宿主 HTTP 代理（`net.out`）

- 方向见 `.devnote/0102-wasm-host-network.md`：宿主代理出站 HTTP(S)、项目级 allowlist、SDK `HTTPDo`。
- 状态：设计草案（draft），**未排期、未实现**。

### 文档旧口径对齐

- `docs/positioning.md` 仍停留在 v2.0.0-alpha 的定位，并写着“不做官方 UI”；需要同步到 v2.7 的插件 Web UI / 工作台事实。
- 状态：待整理。
