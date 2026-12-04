# Execution Plan

## Ordered Checklist

- [x] 1. Confirm the external-skill child is complete and the tree is green. Inventory every `WriteIndent`/`WriteRaw` call and existing JSON test before editing. (Re-scoped: parallel run; inventory done 2026-12-04.)
- [x] 2. Add hard-coded default-byte contract tests for all existing JSON branches, including raw full search, prompt views, compare custom states, proxy, resolve, and sync. (`internal/cmd/json_compact_test.go`, `internal/cmd/json_compact_cmds_test.go`)
- [x] 3. Implement `WriteJSON`/`WriteRawJSON` and focused writer tests for DTO/raw compact output, trailing LF, strings/Unicode/numbers, invalid raw JSON, and writer errors. (`internal/report/json.go`, `internal/report/json_test.go`)
- [x] 4. Implement the custom global JSON flag; table-test bare and all legacy boolean spellings, compact, repeated flags, empty/unknown/case variants, and pre-run failure side effects. (`internal/cmd/globals.go` `jsonFlag`, `internal/cmd/globals_jsonflag_test.go`)
- [x] 5. Migrate every DTO/raw call site and the `renderPrompts`/`renderSync` signatures; update all callers and negative/edge command tests without changing human renderers.
- [x] 6. Update shared help, `completionGlobalFlags`, all four static shell scripts, and explicit `--json=compact` script guards. (Parent-owned; already present in the working tree — verified by this child, snippet confirmed in the completion report.)
- [ ] 7. Update `scripts/integration-test.sh` with default-byte/compact-semantic assertions and invalid-flag zero-output checks across representative commands and raw/full/sync paths. (Parent-owned; ready-to-paste snippet in the child's completion report.)
- [x] 8. Update `skills/civitai-cli` examples and key facts to prefer `--json=compact` for agent consumption; distinguish it from `--view compact|full` and pipeline behavior. (Parent-owned; already present in `skills/civitai-cli/SKILL.md` Key facts — verified by this child.)
- [ ] 9. Update README and the current new CHANGELOG section with the flag contract and measured token context; do not add TOON claims or runtime dependencies. (Parent-owned; ready-to-paste snippets in the child's completion report.)
- [ ] 10. Run full offline unit validation, online integration smoke, Windows builds, and a compact-output review against captured real samples. Inspect the final diff for missed writer branches and accidental default changes. (Parent runs after merge; this child ran only the allowed `go test/vet ./internal/report/` + `gofmt`.)

## Validation Commands

```bash
gofmt -w <changed-go-files>
go vet ./...
go test ./...
go test -race ./...
bash scripts/integration-test.sh
GOOS=windows GOARCH=amd64 go build -o <external-temp>/civ-amd64.exe .
GOOS=windows GOARCH=arm64 go build -o <external-temp>/civ-arm64.exe .
```

The integration script calls the live Civitai API; fixture-based Go tests remain the offline layer. Use existing research tooling outside the repository only for optional token re-measurement. It must not modify `go.mod` or become a test dependency.

## Risk and Rollback Points

- **Legacy compatibility:** if a pre-change default-byte test fails, stop and fix the rendering path before adding more call-site changes.
- **Raw-data integrity:** if compact full search changes numbers or escapes, revert that path to raw bytes and correct it before continuing.
- **Flag regression:** if any old boolean spelling changes meaning, fix the custom `flag.Value` before command migration.
- **Coverage drift:** grep for remaining direct `WriteIndent`/`WriteRaw` calls and classify each one before reporting completion.
- **Rollback:** revert the compact child only; do not roll back the already-reviewed external skill migration.

## Pre-Start Checks

- External skill child is complete and its changes are available in the working tree.
- PRD/design/implementation artifacts and non-empty context manifests are present.
- The user has explicitly approved the latest planning summary.

## Orchestration Note (2026-12-04) — parallel execution re-scope

Approved by the user: this child runs **in parallel** with `12-04-external-civitai-cli-skill` (not after it). The pre-start check "external skill child complete" is waived; disjoint ownership replaces sequencing.

This child owns:

- `internal/report/json.go` + `json_test.go` (`WriteJSON`/`WriteRawJSON`; keep legacy wrappers).
- `internal/cmd/globals.go` + flag tests (custom `jsonFlag`, `JSONCompact`).
- JSON call sites and their tests: `internal/cmd/{search,show,compare,tags,recipe,vet,resolve,proxy,prompts,sync}.go`; new test files with fresh names are allowed.

Parent owns after both children merge (steps 6–9's shared-file portions): help `globalHelpBlock`, completion spec/scripts/guards, `scripts/integration-test.sh` compact assertions, README/CHANGELOG, and `skills/civitai-cli` guidance. This child delivers ready-to-paste snippet text for those in its completion report.

Parallel-phase rules: no `git commit`, no `task.py`, no module-wide `go build/test/vet` (the sibling is editing package `cmd` concurrently); `go test ./internal/report/`, `go vet ./internal/report/`, and `gofmt -w` on own files are allowed. The parent runs the full validation matrix (step 10) after merge.

Baseline strategy adjustment: default-byte preservation holds by construction (the non-compact path keeps the identical `json.MarshalIndent` / raw-passthrough calls) plus existing byte-exact tests. New contract tests lift expected bytes from existing test expectations and must never regenerate expectations from new implementation output; if an existing expectation would need to change, stop and report (legacy-contract rollback trigger).
