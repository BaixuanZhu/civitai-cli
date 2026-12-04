# Add opt-in compact JSON output

## Goal

Add `--json=compact` as a global opt-in mode that emits the same JSON values without formatting whitespace, while preserving every existing default `--json` contract and byte sequence.

## User Value

Agents and other machine consumers can substantially reduce input tokens with a standard, zero-dependency JSON representation that works with existing parsers and does not introduce a TOON contract or encoder.

## Confirmed Facts

- Existing decoded DTO output uses two-space `json.MarshalIndent` through `report.WriteIndent` (`internal/report/json.go:22-30`); full search passes raw upstream items through `report.WriteRaw` (`internal/cmd/search.go:185-199`).
- `--view compact|full` selects payload detail, not whitespace; the new mode must not overload that meaning.
- `sync` already owns `--format table|csv|json`, so a new global `--format` would collide and is not required for this feature.
- Existing JSON branches cover search, show, compare, tags, recipe, vet, resolve, proxy, sync, and the shared show/vet prompt view. Commands without a JSON result do not need a new contract.
- Live measurements found compact JSON saved 34.32% aggregate o200k tokens across five captured compact-view searches; TOON added only 6.16% marginal savings over compact JSON.
- The preceding child relocates and renames the skill to `skills/civitai-cli`; this task updates that skill after its layout exists.

## Requirements

- **C-R1 — flag contract:** support exactly `--json=compact` (equals required). Bare `--json` remains indented, and all boolean spellings previously accepted by Go's `strconv.ParseBool` retain their meaning. A later `--json` occurrence overrides the earlier enabled/compact state.
- **C-R2 — semantic identity:** compact output must contain the same values, fields, key order, number representation, string escapes, null/missing distinctions, and array order as the corresponding default JSON, differing only in formatting whitespace outside strings.
- **C-R3 — complete existing coverage:** support every existing JSON result in search, show, compare, tags, recipe, vet, resolve, proxy, sync, and shared show/vet prompt rendering, including compact/full views and `sync --format json`.
- **C-R4 — raw passthrough:** compact full-search raw items with `json.Compact` or equivalent byte-preserving semantics; do not decode numbers into `float64` or re-marshal the upstream payload.
- **C-R5:** Produce exactly one trailing LF in both modes. Do not change human tables, CSV, plain-text recipes, exit codes, stderr messages, or stdout/stderr routing.
- **C-R6 — help and completion:** document `--json=compact` in shared help/README, associate `compact` with the JSON flag in `completionSpec`, and offer the literal `--json=compact` form in all four shell scripts. Do not suggest a space-separated `--json compact` form.
- **C-R7 — regression coverage:** add default-byte and compact-semantic tests for every JSON branch, plus raw input, custom compare marshaling, `json.Number`/large integers, Unicode, embedded whitespace, empty arrays, null/missing values, and writer errors.
- **C-R8 — negative inputs:** reject empty, unknown, and case-variant compact values during flag parsing before network/filesystem work; assert zero requests/side effects and empty stdout. Cover repeated flags and boolean compatibility.
- **C-R9:** Update `scripts/integration-test.sh`, the new CHANGELOG entry, and `skills/civitai-cli` guidance. Document measured token data with its sample/date/tokenizer context rather than promising a universal percentage.
- **C-R10:** Keep `go.mod` unchanged and use only the Go standard library. No tokenizer, TOON package, or runtime benchmarking dependency enters the binary.

## Acceptance Criteria

- [ ] **C-AC1 (R1, R8):** `--json=compact` enables compact machine output; bare `--json`, legacy boolean values, and repeated-flag last-write behavior pass table-driven tests. `--json=`, `--json=COMPACT`, and unknown values fail before command work with empty stdout.
- [ ] **C-AC2 (R2–R4):** For each JSON branch, default output equals its hard-coded pre-change baseline byte-for-byte; compact output equals `json.Compact(default bytes)` plus one LF and parses to the same value.
- [ ] **C-AC3 (R2, R4, R7):** Raw full search preserves number spellings and string escapes, compare preserves custom missing/null/value states, and strings containing newlines, tabs, quotes, commas, colon, and Unicode round-trip without whitespace removal inside strings.
- [ ] **C-AC4 (R3, R5):** `sync --format json --json=compact` and `sync --json=compact` both emit compact rows; table/CSV and non-JSON command output are unchanged. Existing exit codes and stderr behavior pass unchanged tests.
- [ ] **C-AC5 (R6):** Help and all four generated completion scripts contain `--json=compact`, do not advertise `--format json-compact`, and pass command/flag drift guards.
- [ ] **C-AC6 (R7–R8):** Unit and integration tests cover success, invalid flags, empty results, writer failures, and no-partial-stdout behavior; no test derives its expected default output by calling the implementation under test.
- [ ] **C-AC7 (R9):** The relocated `civitai-cli` skill uses `--json=compact` for agent-consumed JSON and explains its independence from `--view compact|full`; README/CHANGELOG describe the feature and measured evidence accurately.
- [ ] **C-AC8 (R10):** `go vet ./...`, `go test ./...`, `go test -race ./...`, online integration smoke tests, and Windows amd64/arm64 builds pass with no new module requirement.

## Out of Scope

- Changing default JSON whitespace or any JSON schema/field-selection behavior.
- Adding `--format`, TOON, YAML, or a new JSON result to commands that currently lack one.
- Runtime token counting, tokenizer dependencies, or claims about model-specific accuracy/latency.
- Reintroducing the removed `civ skill` command or changing the external installation design.
