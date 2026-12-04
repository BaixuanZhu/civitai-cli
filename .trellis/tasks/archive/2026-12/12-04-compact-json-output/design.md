# Technical Design

## Flag Parsing

Extend `globals` with `JSONCompact bool` while retaining `JSON bool`. Register `json` through an unexported custom `flag.Value` instead of `BoolVar`:

- `IsBoolFlag() bool` returns true, so bare `--json` calls `Set("true")` and existing argument permutation still treats it as a switch.
- `Set` first delegates to `strconv.ParseBool`, preserving every previously accepted boolean spelling. Boolean input sets `JSON` accordingly and resets `JSONCompact` to false.
- The exact additional string `compact` sets both `JSON=true` and `JSONCompact=true`; all other inputs return a parse error.
- Repeated flags naturally implement last-write-wins. `--json compact` is not a supported value form; `compact` remains positional as it would have been before.

This preserves existing `g.JSON` command branches while making compact mode available globally. Invalid values fail in `FlagSet.Parse` before `run*`, network access, or filesystem work.

## Report Writers

Add two mode-aware entry points in `internal/report`:

```go
func WriteJSON(w io.Writer, v any, compact bool) error
func WriteRawJSON(w io.Writer, raw []byte, compact bool) error
```

- `WriteJSON(false)` retains `json.MarshalIndent(v, "", "  ")`; `WriteJSON(true)` uses `json.Marshal(v)`. Both write through the existing trailing-LF path.
- `WriteRawJSON(false)` retains raw passthrough; `WriteRawJSON(true)` applies `json.Compact` to a buffer before writing, preserving raw number spellings and string escapes and avoiding partial output on compaction errors.
- Keep `WriteIndent` and `WriteRaw` as legacy wrappers so existing package contracts and focused tests remain meaningful; update their comments to describe current usage accurately.

`encoding/json` invokes existing custom marshalers in both DTO modes and provides deterministic map-key ordering. No reflection-based intermediate representation is introduced.

## Command Migration

Replace DTO `WriteIndent` calls with `WriteJSON(..., g.JSONCompact)` and full-search `WriteRaw` with `WriteRawJSON(..., g.JSONCompact)` across:

- search/show/compare/tags
- all recipe detail/summary/sample branches
- vet/resolve/proxy
- sync JSON rows
- shared prompt rendering

Add an explicit compact parameter to `renderPrompts` and `renderSync` rather than hiding mode in a package global. Table, CSV, and text paths ignore the parameter.

Commands such as `completion` that currently accept `--json` without producing JSON retain that documented behavior; this task creates no new output contract for them.

## Help and Completion

Shared help describes `--json` as machine output and `--json=compact` as whitespace compaction. In `completionGlobalFlags`, associate `json` with the candidate `compact` for specification/documentation purposes.

Because the CLI requires equals syntax, static scripts offer the literal `--json=compact` alongside bare `--json`; they do not configure a space-separated enum value. Add a dedicated four-script guard for the literal rather than relying only on flag-name drift checks.

## Test Strategy

1. **Default-byte fixtures:** capture hard-coded pre-change expected output for each existing JSON branch before modifying production code.
2. **Compact derivation:** for the same fixture, assert exact equality with `json.Compact(default)` plus LF and semantic equality after parsing.
3. **Raw and custom cases:** pin raw number spellings/escapes and compare's `Optional.MarshalJSON` missing/null/value states.
4. **Flag matrix:** bare/legacy booleans/compact/repeated/empty/unknown/case variants, with request and filesystem call counts for failures.
5. **Edges:** empty arrays, null, missing, false, zero, large integers, Unicode, and strings containing whitespace/punctuation; include writer failure and no-partial-output checks.
6. **Integration:** compare default and compact output from identical httptest fixtures or captured live responses, never two independently changing API calls.

## Documentation and Token Evidence

README and the external skill recommend `--json=compact` for machine/agent consumption and explain that `--view` controls fields independently. Any percentage quotes the 2026-12-04 captured-sample method; runtime output contains no estimates or benchmarking annotations.

## Rollback

The change is isolated to flag parsing, report writers, call-site plumbing, completion, and docs. Revert it as a unit if any legacy byte contract changes; the external skill migration remains intact.
