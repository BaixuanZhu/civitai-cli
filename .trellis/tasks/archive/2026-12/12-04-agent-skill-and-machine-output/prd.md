# Decouple agent skill distribution and optimize machine output

## Goal

Deliver two coordinated but independently verifiable changes: distribute the agent skill as a standard external `npx skills` package named `civitai-cli`, and add an opt-in whitespace-compacted JSON mode without changing existing machine-output contracts.

## User Value

- The repository layout will reflect the skill's independence from the Go binary, while installation gains standard discovery, locking, update, and removal behavior.
- Agents can request semantically identical JSON with substantially fewer formatting tokens, without paying the complexity and compatibility cost of a TOON encoder.

## Confirmed Product Decisions

- **D1:** Move the product skill out of `internal/` to `skills/civitai-cli/`; rename both the directory and frontmatter `name` from `civ-prompt` to `civitai-cli`.
- **D2:** Do not embed the skill in `civ` and do not wrap `npx` from Go. Remove the existing `civ skill` management command as a documented breaking change.
- **D3:** Treat old `civ-prompt` and new `civitai-cli` installations as distinct skills. Provide an explicit migration/cleanup path; never delete old user files silently.
- **D4:** Add compact JSON through `--json=compact`. Bare `--json` and all previously accepted boolean forms retain their current behavior and output bytes.
- **D5:** Compact mode changes formatting whitespace only. It does not change JSON schemas, selected fields, values, key order, string escapes, human tables, or error routing.
- **D6:** Do not implement TOON in this task tree. Live measurements did not meet the adopted token-saving threshold relative to compact JSON.

## Task Map and Ordering

| Child | Deliverable | Ordering |
|---|---|---|
| `12-04-external-civitai-cli-skill` | Standard external skill layout, rename, binary/command removal, migration documentation, and installation tests | Implement first |
| `12-04-compact-json-output` | Global `--json=compact` parsing, all existing JSON rendering branches, completion, documentation, and contract tests | Implement after the skill child because both touch main/help, completion, README, CHANGELOG, skill references, and `scripts/integration-test.sh` |

Each child owns a complete, reviewable change with updated tests and documentation. The parent owns the source requirement set and final cross-child integration review, not a third implementation stream.

## Cross-Child Requirements

- **P-R1:** Preserve the pure-Go, standard-library-only runtime; `go.mod` must not gain a dependency.
- **P-R2:** Preserve existing default `--json` bytes and human result rendering. Only the documented help/completion updates and removal of the `civ skill` command surface are allowed presentation changes.
- **P-R3:** Update help, completion specifications and all four shell scripts whenever the corresponding command surface changes.
- **P-R4:** Update `scripts/integration-test.sh` for both the removed skill manager and the new compact mode; retain negative-path and empty-stdout assertions.
- **P-R5:** The final external skill must recommend `--json=compact` where it reduces agent input tokens, while documenting that field-selection semantics such as `--view compact|full` are independent.
- **P-R6:** README and the new CHANGELOG entry must describe the breaking command removal, old-skill migration, Node/network prerequisite for external installation, and measured compact-token claims without overgeneralization.

## Cross-Child Acceptance Criteria

- [ ] **P-AC1:** The final repository contains `skills/civitai-cli/SKILL.md` plus its two references; no product skill remains embedded under `internal/`, and current documentation uses `civitai-cli` except in explicit migration/history sections.
- [ ] **P-AC2:** `npx skills@1.10.1` discovers and installs exactly `civitai-cli` in isolated project and global tests; old `civ-prompt` copies can be removed without any Go helper.
- [ ] **P-AC3:** For every existing JSON branch, default output is byte-identical to its pre-change baseline and `--json=compact` parses to the same value with formatting whitespace removed and exactly one trailing LF.
- [ ] **P-AC4:** `--json=compact` works with raw full-search passthrough, custom compare marshaling, prompt views, and `sync --format json`; invalid values fail before network/filesystem work with empty stdout.
- [ ] **P-AC5:** Help and all four completion scripts reflect both removal of `skill` and the compact form; no stale `civ-prompt` installation instructions remain.
- [ ] **P-AC6:** `go vet ./...`, `go test ./...`, `go test -race ./...`, online integration smoke tests, and Windows amd64/arm64 builds pass. External npm smoke tests are run explicitly and recorded separately from offline checks.
- [ ] **P-AC7:** The final diff contains no TOON implementation, Go module dependency, generated research tooling, or automatic deletion of user-installed skills.

## Out of Scope

- TOON encoding, vendoring a TOON library, or relaxing the zero-dependency policy.
- A Go wrapper around `npx`, automatic skill updates during `civ upgrade`, or automatic legacy-file deletion.
- A separate skill repository, new JSON envelopes, field renaming, or new JSON output for commands that do not already have a JSON result.
- Changing default JSON whitespace, human tables, CSV, exit-code mappings, or stdout/stderr separation.
