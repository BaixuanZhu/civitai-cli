# Execution Plan — unix packaging layer and release matrix

## Ordered Checklist

- [ ] 1. Generalize the Makefile (BIN_EXT, unix TARGET dir, zip name via
  GOOS, `zips-unix`); prove Windows outputs are byte-stable
  (`make build-dist && make zip` for windows/amd64 produces today's
  paths/names).
- [ ] 2. Write `install.sh` per design; pass `sh -n`, `dash -n` (if
  present), shellcheck (if present), and the ASCII-only grep.
- [ ] 3. Build the hermetic harness from fake `civ` shell fixtures and
  `scripts/zipfile` (no `make zips-unix`, no `internal/` compilation); make
  the four scenarios pass locally where supported: happy, tampered,
  unsupported platform, PATH guidance. Ask the parent to wire it into the
  unix CI matrix post-merge rather than editing sibling-owned ci.yml.
- [ ] 4. Restructure release.yml into build-windows / build-unix /
  publish / verify-repro / install-upgrade-smoke per design; keep the test
  gate, NSIS steps, and notes extraction semantics identical. The ubuntu and
  macOS smoke legs must install the published tag and upgrade a disposable
  same-source `VERSION=0.0.0` binary through the real release flow.
- [ ] 4b. Prerelease revision (user decision 2026-12-04, post-merge parent
  dispatch — ownership table suspended): opt-in prerelease discovery in
  internal/upgrade (`CIV_UPGRADE_PRERELEASE` + apiBaseURL test seam + unit
  tests), publish job hyphen rule (`prerelease: contains(ref_name, '-')`),
  smoke poll switched from /releases/latest to /releases/tags/<tag>, upgrade
  leg env `CIV_UPGRADE_PRERELEASE=1`, README env row + stale windows-only
  asset name fix, playbook rehearsal rewrite. Rationale: the rehearsal
  publishes as a prerelease so /releases/latest and the default install
  feeds keep serving the last stable — no post-rehearsal cleanup.
- [ ] 5. Write the README install additions and
  `docs/distribution-playbook.md`.
- [ ] 6. Report to the parent: local `make zip GOOS=linux` verification
  is deferred to post-merge (needs child 1's gates); request the post-merge
  `test-unix` step `sh scripts/test-install-sh.sh`; note anything else the
  parent must integrate (CHANGELOG, badge).

## Validation Commands

```bash
make build-dist VERSION=0.0.0-test GOARCH=amd64 && make zip VERSION=0.0.0-test GOARCH=amd64
bash -n install.sh; command -v dash >/dev/null && dash -n install.sh
command -v shellcheck >/dev/null && shellcheck install.sh
sh scripts/test-install-sh.sh
python -c "import yaml,sys; yaml.safe_load(open('.github/workflows/release.yml'))" 2>/dev/null || echo "yaml module unavailable; rely on CI parse"
```

Post-merge (parent): six-target `make build-dist` + `make zip`, full
test suite, then the rc rehearsal (user-gated).

## Parallel-Phase Rules

Sibling child owns internal/env, internal/app, internal/upgrade, main.go,
ci.yml — do not touch them; never commit; never run task.py; do not run
module-wide Go builds while the sibling edits (Makefile targets invoked
here compile the tree, so prefer Windows-only `make zip` checks during
the parallel phase and leave unix compile checks to the parent
post-merge). Report cross-boundary needs to the parent.

## Risks and Rollback

- **file:// mirror limitations** (curl file:// quirks on some platforms):
  fall back to a localhost http.server in the harness; document the
  choice.
- **Workflow yaml drift:** the restructure touches every job boundary —
  mitigate by keeping step bodies verbatim where possible and relying on
  the rc rehearsal as the real gate.
- **Rollback:** packaging-layer only; revert restores v0.7.0.

## Pre-Start Checks

- Parent prd/design/implement and this child's prd/design are present.
- implement.jsonl / check.jsonl reference existing spec/research files.
- User has approved the parent planning summary.
