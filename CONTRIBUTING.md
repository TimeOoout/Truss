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
- Run `gofmt`, `go test ./...`, and keep documentation/architecture dependency tables in sync
  (`internal/repocheck` has checks).
- New third-party dependencies need a `.devnote` justification and license notice update
  (`THIRD_PARTY_NOTICES.md`, `docs/licenses.md`).
- License of the project: Apache-2.0. See `LICENSE`, `NOTICE`, and `THIRD_PARTY_NOTICES.md`.
