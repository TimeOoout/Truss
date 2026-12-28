# 006 · `truss run --inputs-file` 不接受带 BOM 的 JSON

**场景**：在 PowerShell 5 里用 `Set-Content -Encoding UTF8` 写 workflow 的 inputs 文件，再 `truss run -workflow kb-write --inputs-file ...`。

**踩到的**：
- 报错：

  ```
  truss run inputs-file 必须是 JSON 对象: invalid character '\ufeff' looking for beginning of value
  ```

- PowerShell 5 的 `-Encoding UTF8` 会写 BOM；Truss 的 JSON 解析不剥 BOM。要改用无 BOM 的 UTF-8（在编辑工具里写，或 `[IO.File]::WriteAllText(path, text, [Text.UTF8Encoding]::new($false))`）。
- 同一个坑 `truss build` 的 `plugin.json` 也踩过（见 001）。

**期望**：读取 JSON 时容忍 UTF-8 BOM（`bytes.TrimPrefix(b, []byte{0xEF,0xBB,0xBF})`），或者在报错里直接提示「含 BOM」。
