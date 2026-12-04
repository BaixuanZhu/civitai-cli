# Execution Plan

## Ordered Checklist

- [ ] **Gate 0 — planning approval:** obtain explicit user approval of the final parent/child planning summaries; do not start the parent as an implementation task.
- [ ] **Child 1:** start and complete `.trellis/tasks/12-04-external-civitai-cli-skill`, including its unit/integration checks and isolated npm installation smoke tests.
- [ ] **Child 1 review:** verify the complete tree is green, the new skill identity is consistent, legacy cleanup is explicit, and no `civ skill` surface remains.
- [ ] **Child 2:** start and complete `.trellis/tasks/12-04-compact-json-output` on top of Child 1, including default-byte and compact-semantic tests for every JSON branch.
- [ ] **Child 2 review:** verify all flag edge cases, raw passthrough compaction, completion literals, documentation, and new-skill guidance.
- [ ] **Parent integration review:** run the full validation matrix and inspect the combined diff for stale names, accidental schema changes, shared-file drift, and missing release notes.
- [ ] **Finish:** update relevant specs, commit the reviewed changes, and archive children/parent according to the repository's direct-to-main workflow.

## Validation Commands

Run from the repository root without changing into subdirectories:

```bash
gofmt -w <changed-go-files>
go vet ./...
go test ./...
go test -race ./...
bash scripts/integration-test.sh
GOOS=windows GOARCH=amd64 go build -o <external-temp>/civ-amd64.exe .
GOOS=windows GOARCH=arm64 go build -o <external-temp>/civ-arm64.exe .
```

`bash scripts/integration-test.sh` is the repository's live Civitai API smoke, not an offline test; fixture-based Go tests provide offline coverage.

Run the npm distribution smoke separately with isolated HOME/APPDATA/project directories:

```bash
CIV_TEST_SKILLS_NPM=1 bash scripts/integration-test.sh
```

For the final compact-output check, compare default and compact outputs captured from the same fixtures, not two changing live responses. Assert semantic JSON equality and exact equality with whitespace-compacted baseline bytes plus one LF.

## Review Gates and Rollback Points

- **After Child 1:** if npm discovery/install or old-copy removal fails, stop before Child 2; fix the distribution layout rather than compensating with a Go wrapper.
- **After Child 2:** if any default JSON byte changes or compact output alters values/escapes, roll back the compact child before continuing.
- **Before commit:** confirm `go.mod` is unchanged and research npm packages, captured samples, binaries, and lock files from temporary installations are outside the repository.
- **Before archive:** record any intentionally skipped network or architecture check explicitly; never report an unrun smoke test as passing.

## Parallel Integration Addendum (2026-12-04)

Approved by the user: the two children run **in parallel** with disjoint file ownership (see each child's Orchestration Note) instead of serially. The parent orchestrates and owns every shared file. Parent integration checklist after both children report:

- [x] Merge-check the combined tree: `gofmt -l`, `go vet ./...`, `go test ./...`, `go test -race ./...`; fix any cross-child friction. (One real bug found and fixed: custom `flag.Value` needed BoolVar-compatible default reset in `registerGlobalFlags`; regression test added.)
- [x] Apply parent-owned edits: combined `CHANGELOG.md` entry (breaking skill removal + `--json=compact` feature); `globalHelpBlock` compact line (+ help tests); completion `compact` candidate, four-script literal `--json=compact`, and the dedicated four-script guard test; README compact-JSON docs; `scripts/integration-test.sh` compact assertions (default-byte/compact-semantic + invalid-flag zero-output); `skills/civitai-cli` guidance preferring `--json=compact`.
- [x] Run the full validation matrix: online `bash scripts/integration-test.sh`, isolated `CIV_TEST_SKILLS_NPM=1 bash scripts/integration-test.sh`, Windows amd64/arm64 builds. (All green 2026-12-04; supplementary isolated global-scope and claude-code/codex mapping installs also verified — see child research notes.)
- [x] Dispatch `trellis-check` for both children (scoped to their owned files + parent-applied shared edits), fix findings. (compact-json: 8/8 PASS, no defects. skill: 2 MEDIUM defects fixed — README pin example now `@v0.7.0`, directory-structure.md spec updated; tag-pinned install of the new identity deferred to post-release by design.)
- [x] Spec update, scoped commits, then finish/archive children and parent per the direct-to-main workflow. (Product commit 884f0a9, spec commit 05bce10.)
