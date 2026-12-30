## Summary

<!-- What changed and why. -->

## Checks

- [ ] `go test ./...` passes (both Linux and Windows where possible); coverage baseline passes (`go test -cover ./... > coverage.txt` + `python scripts/coverage_baseline.py coverage.txt`)
- [ ] `go vet ./...` and `gofmt -l cmd internal twc sdk truss-plugins` are clean
- [ ] `go run ./cmd/truss project check .`, `roadmap check .`, `workspace check .`, and `python truss-plugins/timeooout-cr-ledger/cr_ledger.py check` pass
- [ ] Every commit has DCO 1.1 sign-off (`git commit -s`, `Signed-off-by:` trailer)

## Notes

<!-- Breaking changes, follow-ups, or related ROADMAP/devnote links. -->
