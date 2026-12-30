# Contributing to Truss

## License of contributions

By submitting a contribution (commit, patch, or pull request) you agree that it is your original work
or that you have the right to submit it, and you license it to the project under the
**Apache License, Version 2.0** (`LICENSE`). No separate Contributor License Agreement (CLA) is required.

## Developer Certificate of Origin (DCO)

All new commits must include a **DCO 1.1 sign-off** in the commit message trailer:

```
Signed-off-by: Your Real Name <you@example.com>
```

- Create commits with `git commit -s` (or amend with `git commit --amend -s`).
- The sign-off name/email must be able to identify you and should match the commit author.
- A commit without sign-off must be amended (rebase with `--signoff` for a series) before merge.
- History before this policy was adopted is not retroactively signed.
- DCO text: <https://developercertificate.org/>. Maintainers should enable branch protection or a
  DCO check when the repository is hosted; do not merge PRs with missing sign-offs.

## Development basics

- Version and test rules: see `ROADMAP.md` and `CONVENTIONS.md`.
- Run `gofmt`, `go vet ./...`, `go test ./...`, and keep documentation/architecture dependency tables in sync
  (`internal/support/repocheck` has checks).
- New third-party dependencies need a `.devnote` justification and license notice update
  (`THIRD_PARTY_NOTICES.md`, `docs/licenses.md`).
- License of the project: Apache-2.0. See `LICENSE`, `NOTICE`, and `THIRD_PARTY_NOTICES.md`.

## Documentation site

The GitHub Pages site is built from the tracked `ROADMAP.md`, `.codereview/`,
`.devnote/` and `docs/` files. `.site-src/` and `site/` are generated and
git-ignored — edit the source documents, not their generated copies. To build and
validate locally:

```powershell
python -m venv .venv
.venv\Scripts\python.exe -m pip install -r requirements-docs.txt
.venv\Scripts\python.exe truss-plugins\timeooout-site-workflow\build_site.py
.venv\Scripts\python.exe -m mkdocs build --strict
.venv\Scripts\python.exe truss-plugins\timeooout-site-workflow\check_site.py
.venv\Scripts\python.exe -m mkdocs serve   # local preview after generation
```

页面会话也可以通过已安装的 `site-workflow` 插件跑同一组检查：启动 Truss 宿主后执行
`truss run -workflow page .`，该流依次运行
`project-check → doc-sync → site-build → site-check`。`site-workflow` 只用于本仓库
文档站构建，**不再随 exe 内嵌**；需先从 `truss-plugins/timeooout-site-workflow` 源码构建
安装，构建与安装说明见 `truss-plugins/timeooout-site-workflow/README.md`。

On Linux/macOS use `.venv/bin/python` and the same arguments. The
`.github/workflows/pages.yml` workflow runs the same generation/build/validation steps
and deploys the `site/` artifact with `actions/upload-pages-artifact` +
`actions/deploy-pages`. The repository's **Settings → Pages → Build and deployment →
Source** must be **GitHub Actions**.

`truss-plugins/timeooout-site-workflow/build_site.py` only writes the generated landing pages and `.pages`
navigation metadata into `.site-src/`. The original `ROADMAP.md`, `.codereview/`,
`.devnote/` and `docs/` files stay in place and are added to MkDocs as virtual
pages by the `truss-plugins/timeooout-site-workflow/site_sources.py` hook — they are never copied into the docs
directory.

## CR ledger

CR bookkeeping has one machine-readable source: `.codereview/ledger.json`. It
records each review round, the findings and their severity, round/baseline,
fixed state, verification evidence and P3 owner. Do not hand-edit the
`CR-LEDGER` blocks in `README.md`, `ROADMAP.md` or `.codereview/README.md`, nor
`.codereview/STATUS.md` and `.codereview/BACKLOG.md`.

After changing the ledger, render and validate the views directly (or call the
cr-ledger plugin's `render`/`check` tools). The current `cr` workflow is the
records-contract flow (`review → records-validate → human-accept → cr-result →
index-build → doc-sync → recheck`); it does **not** run cr-ledger render/check.
For a direct local invocation:

```powershell
.venv\Scripts\python.exe truss-plugins\timeooout-cr-ledger\cr_ledger.py render
.venv\Scripts\python.exe truss-plugins\timeooout-cr-ledger\cr_ledger.py check
.venv\Scripts\python.exe truss-plugins\timeooout-cr-ledger\cr_ledger.py show CR-220
```

CI runs `cr_ledger.py check`; the default developer workflow's `doc-sync` also
runs the Go `repocheck` gate. Read `.codereview/STATUS.md` first (the hot layer),
then the current round's `RESULT.md` and latest acceptance. Use `show CR-xxx`
or `grep -rn 'CR-xxx' .codereview` for historical details instead of loading
whole review rounds. P0–P2 or promised-contract findings must be fixed before
acceptance; an unfixed P3 is allowed only when listed in `BACKLOG.md` with an
`ownerRound`. Rounds migrated from the old ledgers are marked `legacy: true`
and are not retroactively reclassified.
