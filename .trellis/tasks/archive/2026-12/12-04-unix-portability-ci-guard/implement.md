# Execution Plan — unix portability gates and CI guard

## Ordered Checklist

- [ ] 1. Add `internal/env/path_other.go` (no-op trio) and split
  `longPathName` into `longpath_windows.go` / `longpath_other.go`;
  add the `bootstrapSupported` const pair and the `BootstrapEnabled()`
  early-false gate; gofmt.
- [ ] 2. Add the `unbootstrap` off-Windows note in main.go (+ main_test
  coverage via the seam); keep Windows behavior pinned.
- [ ] 3. Add unit tests: `BootstrapEnabled()` false off Windows (build-tag
  gated test file), unbootstrap note path, longpath stub behavior.
- [ ] 4. Add the upgrade executable-name/mode platform pair (`civ.exe` /
  `civ`; unix chmod `0755`, Windows no-op) and tests for extraction name,
  executable bits, replaceExeAt swap, .bak rollback, and CleanupStaleBak.
  They must pass on Windows locally and on unix runners after step 6.
- [ ] 5. Add the ci.yml `cross-build` (6-leg) and `test-unix` (2-leg)
  jobs; yaml-lint by inspection; keep existing jobs byte-identical.
- [ ] 6. Push-gated verification happens at parent integration; locally
  run the six-target build+vet loop and the full Windows suite. Fix any
  unix test failures reported by the first CI run (C1-R5) as a follow-up
  commit on this child before check.
- [ ] 7. Grep audit: no packaging knowledge in internal/; no stale
  PATH-registration claims applying to unix.

## Validation Commands

```bash
gofmt -w <changed files>
for t in windows/amd64 windows/arm64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do
  GOOS=${t%/*} GOARCH=${t#*/} go build ./... && \
    GOOS=${t%/*} GOARCH=${t#*/} go vet ./... || exit 1
done
go test ./... && go test -race ./...   # Windows local; unix via CI
```

## Parallel-Phase Rules

Sibling child owns Makefile/install.sh/release.yml/README — do not touch
them, do not run module-wide builds if the sibling is mid-edit in a
shared package (here: none expected, file sets are disjoint), never
commit, never run task.py. Report cross-boundary needs to the parent.

## Risks and Rollback

- **First unix test run may fail** in unexpected places: budget a
  fix-forward loop via CI; anything non-mechanical goes to the parent.
- **bootstrapSupported placement:** if a future OS family needs a third
  value, the const pair pattern extends by adding one file — note this in
  the playbook (child 2 references it).
- **Rollback:** additive platform files plus small bootstrap/main/upgrade
  edits; revert restores v0.7.0.

## Pre-Start Checks

- Parent prd/design/implement and this child's prd/design are present.
- implement.jsonl / check.jsonl reference existing spec/research files.
- User has approved the parent planning summary.
