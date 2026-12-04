# Research Summary

## TOON and compact JSON measurements

Measured on 2026-12-04 at repository revision `2b2d1e2` using ten live captured outputs and official `@toon-format/toon@4.4.0`:

- Across five compact-view searches, removing JSON formatting whitespace saved **34.32% o200k tokens** relative to current output.
- TOON saved **38.36%** relative to current output, leaving only **6.16% aggregate** or **7.44% unweighted-mean** marginal savings over compact JSON.
- `search-100` used 1.6% more o200k tokens as TOON than compact JSON; `show` used 9.5% more.
- Single-space indentation improved the search aggregate only to 6.48%; tab/pipe delimiters were worse.
- `js-tiktoken@1.0.21` and `gpt-tokenizer@4.1.2` produced identical o200k counts on all samples. Official strict decode passed 10/10 samples and 40/40 encoding variants.

Research artifacts are outside the repository at `G:/ZCodeData/.zcode/workspace/civitai-research-20261204/results.json` and `variant-results.json`.

Sources:

- https://github.com/toon-format/spec/blob/main/SPEC.md — spec 4.4 is marked Working Draft.
- https://github.com/toon-format/toon#token-efficiency — official benchmarks primarily compare against formatted JSON; mixed-structure TOON can lose to compact JSON.
- https://github.com/toon-format/toon-go — official Go implementation exists, but adding it would violate this task's zero-new-module constraint and does not change the measured marginal-value decision.

## External skill verification

Using `skills@1.10.1` on Windows:

- The existing deep asset path was already discoverable without modification.
- Project and global ZCode installations copied `SKILL.md` and both references and wrote commit/hash-based lock metadata.
- Tag-pinned source `BaixuanZhu/civitai-cli@v0.6.1` and project update checks succeeded.
- A simulated legacy `civ-prompt` installation was listed as `untracked` and successfully removed by the external CLI.
- The installer does not replace `metadata.version: "__CIV_VERSION__"`; this placeholder must not survive migration.

Sources:

- https://github.com/vercel-labs/skills/tree/v1.10.1
- https://agentskills.io/specification

## Codebase facts driving the split

- Skill assets are embedded by `internal/skill/embed.go`; the command and completion/tests form a separate public surface.
- JSON DTOs share `report.WriteIndent`, while full search uses `report.WriteRaw`; compact support must handle both.
- Existing `--json` is a Go boolean flag, and `sync` already owns `--format`; extending `--json` with an optional `compact` value avoids a collision and covers all existing JSON branches without adding a second output selector.
