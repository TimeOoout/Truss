# Third-party notices

Truss is licensed under the Apache License, Version 2.0 (`LICENSE`).
This file records third-party components and license texts. See `docs/licenses.md` for the policy.

## Go module dependencies (as of `v2.7.9-alpha`)

| Module | Version | License | License copy |
|---|---|---|---|
| `github.com/tetratelabs/wazero` | v1.12.0 | Apache-2.0 | `LICENSES/wazero-LICENSE.txt` |
| `golang.org/x/sys` | v0.44.0 | BSD-3-Clause | `LICENSES/golang-x-sys-LICENSE.txt` |

- wazero: <https://github.com/tetratelabs/wazero> — WebAssembly runtime (M10); added to `go.mod`/`go.sum`.
Used by the wasm runtime (`internal/platform/runtime/wasm.go`).
- `golang.org/x/sys` is a direct dependency (Windows ACL, process/lock and terminal helpers), also required transitively by wazero.

## Downloaded toolchains / runtimes (not bundled in the Truss binary)

| Component | Version | License | Source |
|---|---|---|---|
| Go toolchain | go1.27.5 (pinned in `internal/platform/toolchain`) | BSD-3-Clause (license in archive) | <https://go.dev/dl/> |
| Python (python-build-standalone `install_only` tar.gz) | 3.12.10, release 20250409 (pinned in `internal/platform/toolchain`) | PSF License (LICENSE.txt in archive) | <https://github.com/astral-sh/python-build-standalone/releases/tag/20250409> |

These are fetched on demand with built-in SHA-256 pins; Truss does not distribute their binaries.
