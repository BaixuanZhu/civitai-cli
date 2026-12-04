# Execution Plan — cross-platform distribution (parent)

## Ordered Checklist

- [ ] **Gate 0 — planning approval:** explicit user approval of the final
  planning summary; do not start children before it.
- [ ] **Start both children in parallel** with disjoint file ownership
  (table below), same orchestration rules as the 12-04 wave: agents never
  run module-wide builds/tests during the parallel phase, never commit,
  never run task.py; the parent integrates and validates.
- [ ] **Child 1:** `12-04-unix-portability-ci-guard` — portability gates,
  bootstrap GOOS gate, upgrade executable-name/mode portability plus POSIX
  mechanics tests, ci.yml matrix, unix test fixes.
- [ ] **Child 2:** `12-04-unix-packaging-release` — Makefile/zip
  generalization, install.sh + hermetic harness, release.yml restructure,
  README + playbook.
- [ ] **Parent integration:** CHANGELOG entry; README top badge/platform
  line review; merge-check the combined tree; wire
  `sh scripts/test-install-sh.sh` into the unix CI matrix (post-merge ci.yml
  edit only); full validation matrix; dispatch trellis-check for both
  children; fix findings.
- [ ] **Spec update:** directory-structure (new files), design-principles
  (packaging-layer boundary as a recorded seam), quality-guidelines
  (cross-platform matrix as the regression guard).
- [ ] **Commits + archive** per the direct-to-main workflow.
- [ ] **Release rehearsal (user-approved 2026-12-04, outward):** push the
  `v0.0.1-rc.1` tag → verify pipeline, assets, checksums, attestations,
  install.sh from the rc on real runners, and the old-version (`0.0.0`) →
  published-rc upgrade smoke on ubuntu/macOS (discovery via
  `CIV_UPGRADE_PRERELEASE=1`) → report. The hyphenated tag publishes as a
  GitHub prerelease, so `/releases/latest` and the default install feeds
  keep serving v0.7.0 — no post-rehearsal cleanup. The real release (plain
  tag → full release) is NOT approved in this wave; it follows the user's
  normal flow later (date the CHANGELOG, tag, watch, verify).

## File Ownership (parallel phase)

| Owner | Files |
|---|---|
| Child 1 | `internal/env/**`, `internal/app/**`, `internal/upgrade/**`, `main.go` (unbootstrap note only), `main_test.go`, `.github/workflows/ci.yml`, any `*_test.go` it must fix for unix |
| Child 2 | `Makefile`, `install.sh` (new), `scripts/zipfile/**` (expected untouched), `.github/workflows/release.yml`, `README.md`, `docs/distribution-playbook.md` (new) |
| Parent | `CHANGELOG.md`, spec files, post-merge ci.yml installer-harness wiring, cross-child review, commits |

Shared-file rule: if a child needs a change in the other child's files, it
reports the need instead of editing. README belongs to child 2; the parent
reviews the badge line during integration.

## Validation Commands

```bash
# portability matrix (parent, post-merge; seconds per target)
for t in windows/amd64 windows/arm64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do
  GOOS=${t%/*} GOARCH=${t#*/} go build ./... && \
    GOOS=${t%/*} GOARCH=${t#*/} go vet ./... || exit 1
done
go test ./... && go test -race ./...
bash -n install.sh && (command -v dash >/dev/null && dash -n install.sh || true)
command -v shellcheck >/dev/null && shellcheck install.sh || echo "shellcheck not installed; CI covers it"
make zip GOOS=linux GOARCH=amd64 VERSION=0.0.0-test   # needs child 1+2 merged
```

CI is the real gate: cross-build matrix, unix test jobs, and (at rehearsal)
the restructured release pipeline.

## Risks and Rollback Points

- **Workflow restructure risk:** release.yml only runs on tags, so a broken
  pipeline surfaces at tag time — mitigated by the rc rehearsal gate; do
  not tag the real release until the rc pipeline is green.
- **install.sh portability:** POSIX sh only, validated by sh/dash -n,
  shellcheck, and the hermetic mirror harness; curl|sh is the documented
  invocation.
- **upgrade on macOS:** expected to work (POSIX rename; no quarantine on
  curl downloads) but is proven at rehearsal, not assumed.
- **Rollback:** changes are confined to small portability edits, additive
  platform files, packaging scripts, and workflows; revert restores v0.7.0
  behavior exactly.

## Pre-Start Checks

- prd.md (D-1..D-5 resolved), design.md, implement.md present.
- Both children carry prd/design/implement + non-empty implement.jsonl /
  check.jsonl referencing existing files.
- The user has explicitly approved the final planning summary.
