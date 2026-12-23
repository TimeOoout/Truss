# Third-party notices

Truss is licensed under the Apache License, Version 2.0 (`LICENSE`).
This file records third-party components and license texts. See `docs/licenses.md` for the policy.

## Go module dependencies (as of `v2.1.0-alpha`)

| Module | Version | License | License copy |
|---|---|---|---|
| `github.com/tetratelabs/wazero` | v1.12.0 | Apache-2.0 | `LICENSES/wazero-LICENSE.txt` |
| `golang.org/x/sys` | v0.44.0 | BSD-3-Clause | `LICENSES/golang-x-sys-LICENSE.txt` |

- wazero: <https://github.com/tetratelabs/wazero> — WebAssembly runtime (M10); added to `go.mod`/`go.sum`.
Used by the wasm runtime (`internal/platform/runtime/wasm.go`).
- `golang.org/x/sys` is an indirect dependency of wazero.

## Downloaded toolchains / runtimes (not bundled in the Truss binary)

| Component | Version | License | Source |
|---|---|---|---|
| Go toolchain | go1.27.5 (pinned in `internal/platform/toolchain`) | BSD-3-Clause (license in archive) | <https://go.dev/dl/> |
| Python (Windows embeddable zip) | 3.12.10 (pinned in `internal/platform/toolchain`) | PSF License (LICENSE.txt in archive) | <https://www.python.org/downloads/release/python-31210/> |

These are fetched on demand with built-in SHA-256 pins; Truss does not distribute their binaries.
