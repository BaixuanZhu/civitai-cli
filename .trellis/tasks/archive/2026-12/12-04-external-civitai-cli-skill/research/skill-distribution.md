# Research Notes

## Current implementation anchors

- Embed root and identity: `internal/skill/embed.go:5-20`.
- Platform roots: `internal/skill/skill.go:53-95` (`.claude`, `.zcode`, `.agents`).
- Install/update/remove and version substitution: `internal/skill/install.go`, `internal/skill/skill.go:130-175`.
- Command flags/actions/JSON: `internal/cmd/skill.go`.
- Current product assets: `internal/skill/assets/civ-prompt/` (three Markdown files).
- Completion integration: `internal/cmd/completion.go:139-143` and `internal/cmd/completion_scripts.go`.
- Integration coverage: `scripts/integration-test.sh:295-314` and `1102-1155`.

The release zip/NSIS payload contains only `civ.exe`; no release-asset list needs to carry external skill files. Existing installed skills are independent copies and do not call back into `internal/skill`.

## External CLI facts verified on 2026-12-04

Version: `skills@1.10.1`; Node requirement: >=22.20.0.

Verified with isolated Windows directories:

1. `add BaixuanZhu/civitai-cli --list` discovered only `civ-prompt` from the current repository.
2. Project installation created `.zcode/skills/civ-prompt`, both references, and `skills-lock.json` with commit and content hash.
3. Global tag-pinned installation created `~/.zcode/skills/civ-prompt` and `~/.agents/.skill-lock.json` with `ref: v0.6.1` and the corresponding commit.
4. `skills update civ-prompt --project --yes` reported the locked skill up to date.
5. A manually created legacy copy with no external lock was listed as `untracked`; `skills remove civ-prompt --global --agent zcode --yes` deleted it.
6. Installed frontmatter retained `__CIV_VERSION__`, proving the placeholder must be removed from the external source.

Official references:

- Commands and lifecycle: https://github.com/vercel-labs/skills/blob/v1.10.1/docs/commands.md
- Creation/discovery: https://github.com/vercel-labs/skills/blob/v1.10.1/docs/creating-skills.md
- Agent targets: https://github.com/vercel-labs/skills/blob/v1.10.1/docs/agents.md
- Frontmatter: https://agentskills.io/specification

## Rename implication

`civ-prompt` and `civitai-cli` have different lock keys and installation directories. Renaming therefore does not migrate or replace old copies automatically. Migration documentation must prevent duplicate loading by installing the new identity and then explicitly removing the old one.

## Testing constraint

Real installation requires npm/GitHub network access and writes agent directories. Keep it opt-in and isolated; the ordinary Go test and offline integration path must remain network-free and must not require Node.

## Pre-start standard-layout feasibility check

On 2026-12-04, a repository-external fixture using `skills/civitai-cli/SKILL.md`, the new frontmatter identity, and both references was installed with `skills@1.10.1` into an isolated ZCode project. Discovery found exactly one skill, installation selected `civitai-cli`, and the result contained exactly the three product files plus `skills-lock.json`. This validates the proposed public layout before moving product files.

## Post-implementation verification (2026-12-04, parent integration)

Supplementary isolated npm checks for the new identity (scratch HOME/USERPROFILE/APPDATA/LOCALAPPDATA/npm-cache, telemetry disabled, source = local repository path):

- Global scope: `npx skills@1.10.1 add <repo> --skill civitai-cli -a zcode --copy -g -y` installed exactly the three product files under the scratch `~/.zcode/skills/civitai-cli` and recorded `civitai-cli` in the scratch global lock `~/.agents/.skill-lock.json`.
- Agent target mapping: project-scope add with `-a claude-code -a codex` installed the same three files under `.claude/skills/civitai-cli` and `.agents/skills/civitai-cli`.
- The gated `CIV_TEST_SKILLS_NPM=1` integration run passed end to end: project add + lock record + update + remove, plus explicit removal of a simulated legacy `civ-prompt` copy (all inside scratch dirs).

Intentionally deferred: a tag-pinned install of the new identity (`BaixuanZhu/civitai-cli@v0.7.0`) is only exercisable once the v0.7.0 tag exists — verify once after release. Tags up to v0.6.1 predate the `skills/civitai-cli/` layout by design, so the README pin example references `@v0.7.0`.
