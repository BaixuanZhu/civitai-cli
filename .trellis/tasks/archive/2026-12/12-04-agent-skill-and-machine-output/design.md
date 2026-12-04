# Technical Design

## Architecture and Boundaries

The parent task coordinates two sequential changes rather than adding a parallel integration implementation:

1. **External skill child:** moves distribution content to the repository's public `skills/` boundary and removes the Go-owned installation lifecycle.
2. **Compact JSON child:** extends the existing global `--json` flag and shared report writers, then updates the already-relocated external skill to use the new mode.

The sequential boundary is intentional: both children touch command dispatch/help, completion data and scripts, README/CHANGELOG, and integration tests. Each child must leave a buildable, testable tree before the next begins.

## Contracts

### Skill distribution

- Public source contract: `skills/civitai-cli/{SKILL.md,references/civ-commands.md,references/prompt-patterns.md}`.
- Identity contract: directory, frontmatter `name`, document title, lock key, and `--skill` selector are all `civitai-cli`.
- Installation is owned by `skills@1.10.1`; the Go binary owns none of installation, version rendering, updating, or removal.
- Git tag/commit plus the external lock hash replace `__CIV_VERSION__` substitution.

### Compact JSON

- `--json` remains an enabled/indented boolean flag; `--json=compact` enables JSON and selects minified rendering.
- Existing boolean spellings accepted by `strconv.ParseBool` remain valid. A later JSON flag overrides the earlier mode.
- DTO outputs use `encoding/json.Marshal`; raw JSON outputs use `encoding/json.Compact`. Both retain the existing single trailing LF.
- Field selection (`--view compact|full`) and whitespace selection (`--json=compact`) are orthogonal.

## Data Flow

### External installation

`Git tag or commit -> npx skills@1.10.1 -> skills/civitai-cli discovery -> agent-specific copy -> external lock file`

Legacy `civ-prompt` directories remain untouched by `civ`. Users install the new skill first and then explicitly remove the old name if present.

### Machine output

`args -> custom global JSON flag -> {enabled, compact} -> existing command DTO/raw bytes -> report writer -> stdout`

Errors remain on stderr with existing exit-code mapping. Invalid flag values fail in `flag.Parse` before command run functions execute.

## Compatibility and Migration

- Existing scripts using bare `--json`, `--json=true`, `--json=false`, or other Go boolean spellings behave exactly as before.
- Existing installed skills are independent files and continue to call stable CLI commands. The new binary does not remove or rewrite them.
- `civ skill` removal is a breaking CLI change and must be called out in release notes; no fake-success compatibility stub is provided.
- `sync --format` remains unchanged; `--json=compact` composes with its existing JSON mode instead of introducing a competing global `--format`.

## Rollback

- Reverting the skill child restores the embedded source and command as one unit.
- Reverting the compact child restores the boolean-only flag and indented/raw writers without affecting the external skill layout.
- No user files are migrated or deleted by either implementation, so repository rollback creates no user-data rollback problem.
