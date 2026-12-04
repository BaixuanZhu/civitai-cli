# Externalize and rename the civitai-cli agent skill

## Goal

Move the product skill to a standard, independently distributable `skills/civitai-cli/` package, rename it from `civ-prompt` to `civitai-cli`, and remove all embedded skill lifecycle management from the Go CLI.

## User Value

The repository structure will match the architectural boundary: `civ` is a zero-dependency Go CLI, while the skill is versioned content installed and maintained through the standard agent-skills ecosystem.

## Confirmed Facts

- The current skill is embedded from `internal/skill/assets/civ-prompt` by `internal/skill/embed.go:13-20` and consists of `SKILL.md` plus two reference files.
- Its frontmatter and title use `civ-prompt`, and `metadata.version` contains the install-time placeholder `__CIV_VERSION__` (`internal/skill/assets/civ-prompt/SKILL.md:1-10`).
- `civ skill install|update|remove` is a public command with help, completion, JSON results, unit tests, and integration coverage; removal therefore requires a coordinated command-surface change.
- `skills@1.10.1` already discovers the current content and supports Claude Code, ZCode, Codex, project/global scopes, tag pinning, lock files, update, and removal on Windows.
- External installation does not render `__CIV_VERSION__`. A simulated legacy `civ-prompt` copy is listed as `untracked` and can be removed by `skills remove`.

## Requirements

- **S-R1 — standard independent layout:** move exactly the three product files to `skills/civitai-cli/SKILL.md`, `skills/civitai-cli/references/civ-commands.md`, and `skills/civitai-cli/references/prompt-patterns.md`.
- **S-R2 — consistent identity:** change frontmatter `name`, document title, installation selectors, examples, lock expectations, and current documentation to `civitai-cli`. Keep `allowed-tools: Bash(civ:*)` and the existing `civ` executable name unchanged.
- **S-R3 — valid external frontmatter:** remove `metadata.version` and its placeholder rather than shipping unreplaced text. State the need for a compatible `civ` on PATH and Civitai network access in `compatibility` or equivalent prominent documentation.
- **S-R4:** Remove the `go:embed` asset source, `internal/skill` production implementation, `internal/cmd/skill.go`, and the `civ skill` dispatch/help/completion surface. Do not replace them with an `npx` subprocess wrapper or a fake-success stub.
- **S-R5:** Preserve useful skill-content validation in tests without embedding the files into the production binary. Core commands must not import or depend on the skill package.
- **S-R6:** Document `npx skills@1.10.1` installation for project and user scopes, all three supported agents, `--copy`, release-tag pinning, update/removal, Node >=22.20.0, and npm/GitHub network requirements.
- **S-R7 — explicit legacy migration:** explain that `civ-prompt` and `civitai-cli` can coexist and otherwise produce duplicate guidance. Instruct users to install the new skill first and then remove `civ-prompt` if present; never silently delete or rewrite old copies.
- **S-R8:** Update main/help tests, completion specs and all four shell scripts, README, the new CHANGELOG section, and `scripts/integration-test.sh`. Retain `console.IsTerminal`; unrelated console consumers are not part of the removal.
- **S-R9:** Keep the core CLI standard-library-only and independent of Node/npm; existing Civitai network behavior is unchanged. Node/npm is an installation-tool prerequisite only, not a `civ` runtime dependency.

## Acceptance Criteria

- [ ] **S-AC1 (R1–R3):** The three source files exist only at the new product-skill path; frontmatter passes existing Agent Skills constraints, `name: civitai-cli` matches the directory, and neither the placeholder nor the old document title remains.
- [ ] **S-AC2 (R1, R4–R5):** `go test ./...` and Windows builds pass with no `internal/skill` production package, no embedded product asset, and no core-command dependency on skill content.
- [ ] **S-AC3 (R4, R8):** `civ help` and completions no longer advertise `skill`; `civ skill` fails as an unknown command with exit 1, empty stdout, and the normal stderr error. Help/completion drift guards pass.
- [ ] **S-AC4 (R6):** In an isolated project, `npx skills@1.10.1 add <source> --skill civitai-cli -a zcode --copy -y` installs exactly the three files and records `civitai-cli` in the lock file. A global isolated smoke and Claude Code/Codex target mapping are also verified.
- [ ] **S-AC5 (R6–R7):** A tag-pinned installation succeeds, update/remove commands work for externally managed copies, and a simulated old `civ-prompt` copy can be removed explicitly without any Go command.
- [ ] **S-AC6 (R7):** Migration documentation tells users to check for and remove the old name only after the new installation succeeds; implementation performs no automatic user-file deletion.
- [ ] **S-AC7 (R8):** Online integration smoke covers removed command/help/completion behavior and static distribution content; fixture-based unit tests remain offline. An opt-in `CIV_TEST_SKILLS_NPM=1` smoke exercises real external installation without becoming an offline-test dependency.
- [ ] **S-AC8 (R6, R9):** README/CHANGELOG distinguish the breaking command removal from retained core commands, document installation prerequisites, and contain no claim that `civ upgrade` updates external skills.

## Out of Scope

- Keeping `civ skill install|update|remove` as a compatibility wrapper or retaining a second Go-managed skill source.
- Automatically migrating, renaming, backing up, or deleting user-installed files.
- Moving development-only Trellis/ZCode skills or deleting unrelated console menu/TTY support.
- Adding compact JSON output; the following child task owns that change and will update the relocated skill's JSON examples.
- TOON support, a separate skill repository, or new Go/npm runtime dependencies for `civ`.
