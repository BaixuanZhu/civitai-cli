# Research Notes

## Writer and flag inventory

DTO output currently calls `report.WriteIndent` from:

- `internal/cmd/search.go` (compact envelope)
- `internal/cmd/show.go` (model/version, compact/full)
- `internal/cmd/compare.go`
- `internal/cmd/tags.go`
- `internal/cmd/recipe.go` (all summary/detail/sample branches)
- `internal/cmd/vet.go`, `resolve.go`, `proxy.go`
- `internal/cmd/prompts.go` (shared show/vet prompt JSON)
- `internal/cmd/sync.go` (JSON rows)

Raw output is `report.WriteRaw` in `internal/cmd/search.go` for `--view full`. `internal/skill` also has JSON output today but is removed by the preceding child and needs no compact migration.

`registerGlobalFlags` currently uses `fs.BoolVar(&g.JSON, "json", ...)` (`internal/cmd/globals.go:38-44`). `syncOptions.register` owns `format`, so a global format enum is not a safe extension. A custom `flag.Value` with `IsBoolFlag` can accept bare `--json` and `--json=compact` without changing `permuteArgs`, which already preserves `--flag=value` tokens.

## Compatibility details

- Go's existing boolean flag accepts all `strconv.ParseBool` spellings, not only `true`/`false`; the custom flag must delegate to it before checking `compact`.
- `json.Marshal` and `json.MarshalIndent` invoke the same custom marshalers and differ only in layout. `json.Compact` is the appropriate raw-path operation because it avoids float conversion and preserves string escape bytes.
- `renderPrompts(w, images, jsonMode)` and `renderSync(w, rows, format)` need an explicit compact argument; tests call these helpers directly.
- Static completion scripts currently treat `--json` as a switch. The new candidate must be the literal `--json=compact`, not a space-separated value.

## Measured token evidence

Five live compact-view searches, 2026-12-04, `o200k_base`:

| Baseline / encoding | Aggregate savings |
|---|---:|
| Current indented JSON -> compact JSON | 34.32% |
| Current indented JSON -> TOON 4.4 | 38.36% |
| Compact JSON -> TOON 4.4 | 6.16% |
| Compact JSON -> TOON 4.4, unweighted sample mean | 7.44% |
| Compact JSON -> TOON 4.4 with one-space indent | 6.48% |

`cl100k_base` compact-to-TOON aggregate savings was 3.40%. Individual compact-to-TOON results ranged from -1.6% to 14.1%; show was -9.5%. Both BPE implementations matched exactly on all samples.

Full results: `G:/ZCodeData/.zcode/workspace/civitai-research-20261204/results.json` and `variant-results.json`.

These measurements justify compact JSON as the token optimization; they are not acceptance-test inputs and must not become runtime dependencies.

## Official format evidence

TOON's own benchmark documentation states that formatted JSON is its primary baseline and that mixed-structure TOON can use more tokens than compact JSON: https://github.com/toon-format/toon#token-efficiency. The TOON spec is therefore not needed for this child.

## Pre-start flag feasibility check

On 2026-12-04, a repository-external Go scratch program exercised the proposed custom `flag.Value`: bare `--json`, `--json=compact`, legacy true/false spellings, repeated-flag last-write-wins, and rejection of empty/unknown/case-variant values. All 10 cases passed. No product file was changed; the scratch source is under `G:/ZCodeData/.zcode/workspace/civitai-research-20261204/scripts/json-flag-preflight.go`.
