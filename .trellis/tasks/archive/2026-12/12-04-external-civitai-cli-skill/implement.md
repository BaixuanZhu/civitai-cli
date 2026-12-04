# Execution Plan

## Ordered Checklist

- [ ] 1. Run baseline unit tests and capture current help/completion behavior. Verify the working tree contains only intended Trellis planning changes before product edits. (Deferred to parent: module-wide `go test` is forbidden during the parallel phase.)
- [x] 2. Move the three Markdown assets to `skills/civitai-cli/`; rename identity/title/references, remove the version placeholder, and add compatibility text.
- [x] 3. Migrate frontmatter/resource validation to root `skill_distribution_test.go`; include invalid-name, missing-reference, placeholder, and stale-`civ-prompt` guards.
- [x] 4. Remove embedded skill production code and `internal/cmd/skill.go`; remove dispatch, usage, help registration, and obsolete command/package tests.
- [x] 5. Remove skill entries from completion specs and all four shell scripts; update main/help/completion tests and retain `console.IsTerminal` consumers.
- [x] 6. Replace README's bundled-skill section with project/global external installation, release pinning, update/removal, prerequisites, and explicit old-name migration. ~~Add a new CHANGELOG entry~~ (CHANGELOG portion moved to the parent per the Orchestration Note).
- [x] 7. Update `scripts/integration-test.sh`: remove old install/update assertions, add unknown-command/help/completion/static-distribution checks, and add isolated `CIV_TEST_SKILLS_NPM=1` external install/update/remove smoke coverage.
- [ ] 8. Run formatting, offline unit checks, and online integration validation; inspect the binary/repository for remaining embedded assets and stale command references. (Parent runs the full validation matrix after merge; this child ran `gofmt -w` on its own files and `bash -n` on the script only.)
- [ ] 9. Run isolated npm project/global smoke tests, tag-pinned installation, all-agent mapping, and simulated legacy cleanup. Record actual outcomes. (Parent, after merge.)
- [ ] 10. Review the complete child diff and leave a buildable tree for the compact JSON child. (Parent, after merge.)

## Validation Commands

```bash
gofmt -w <changed-go-files>
go vet ./...
go test ./...
go test -race ./...
bash scripts/integration-test.sh
CIV_TEST_SKILLS_NPM=1 bash scripts/integration-test.sh
GOOS=windows GOARCH=amd64 go build -o <external-temp>/civ-amd64.exe .
GOOS=windows GOARCH=arm64 go build -o <external-temp>/civ-arm64.exe .
```

The integration script calls the live Civitai API; fixture-based Go tests remain the offline layer. The npm-gated run must use temporary project/HOME/APPDATA paths and `skills@1.10.1`; do not use or modify real user agent directories.

## Risk and Rollback Points

- **Discovery risk:** if the new standard path is not discovered exactly once, stop and fix layout/frontmatter rather than adding fallback discovery flags.
- **Compatibility risk:** if main/help/completion tests still reference `skillOptions` or `skillHelp`, complete the removal before documentation work.
- **User-data risk:** any test that points at a real home or deletes a non-temporary skill is a hard stop.
- **Rollback:** revert the child as one change; no user-installed file has been modified by product code.

## Pre-Start Checks

- Parent and child PRD/design/implementation artifacts are present.
- `implement.jsonl` and `check.jsonl` contain real spec/research entries.
- The user has explicitly approved the latest planning summary.

## Orchestration Note (2026-12-04) — parallel execution re-scope

Approved by the user: this child runs **in parallel** with `12-04-compact-json-output` in one working tree, with disjoint file ownership. Shared files move to the parent's integration checklist.

This child owns:

- Delete: `internal/skill/` (entire production package, assets, tests), `internal/cmd/skill.go` and its command tests.
- Create: `skills/civitai-cli/` (three Markdown files, renamed identity), root `skill_distribution_test.go`.
- Edit: `main.go`, root `main_test.go` (skill references only), `internal/cmd/help.go` + help tests (remove the `skill` page only — do not touch `globalHelpBlock`), `internal/cmd/completion.go` / `completion_scripts.go` / `completion_test.go` (remove skill entries only — add nothing), `scripts/integration-test.sh` (remove old skill assertions; add unknown-command/help/completion/static-distribution checks and the `CIV_TEST_SKILLS_NPM=1` hook), `README.md` (skill section rewrite).

Parent owns after both children merge: `CHANGELOG.md` (one combined entry), the `globalHelpBlock` `--json=compact` line, completion compact literals + guards, README compact-JSON docs, integration-test.sh compact assertions, and `skills/civitai-cli` compact guidance.

Parallel-phase rules: no `git commit`, no `task.py start/finish`, no module-wide `go build/test/vet` (the sibling is editing package `cmd` concurrently); `gofmt -w` on own files only. The parent runs the full validation matrix (checklist steps 8–9, including the isolated npm smoke) after merge. Step 6's CHANGELOG portion moves to the parent.
