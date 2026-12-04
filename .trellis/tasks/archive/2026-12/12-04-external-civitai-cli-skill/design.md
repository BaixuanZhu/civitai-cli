# Technical Design

## Target Layout

```text
civitai-cli/
├── skills/
│   └── civitai-cli/
│       ├── SKILL.md
│       └── references/
│           ├── civ-commands.md
│           └── prompt-patterns.md
├── internal/
│   └── ...                  # no product skill assets or installer package
└── skill_distribution_test.go
```

The root test file validates public distribution content without placing Go test files inside the installable skill or embedding Markdown in `civ.exe`.

## Removal Boundaries

Remove as one coherent command-surface change:

- `internal/skill/` production files and old assets.
- `internal/cmd/skill.go` and command-specific tests.
- `main.go` dispatch/usage and `internal/cmd/help.go` registration.
- `skillOptions` references, `completionSpec` entries, and skill actions/flags in Bash/Zsh/Fish/PowerShell scripts.
- Install/update/version-rendering tests; migrate the still-relevant frontmatter/reference checks to the root distribution test.

Retain `internal/console`; `IsTerminal` has report/upgrade consumers. Menu cleanup is unnecessary for this migration.

## Frontmatter and Content Contract

Target frontmatter retains `name`, `description`, `license`, and `allowed-tools`, removes `metadata.version`, and adds a concise `compatibility` statement. The title and body use `civitai-cli`; the executable remains `civ`.

The source of version truth is the Git ref plus external lock metadata. The implementation must not edit installed files after `skills add`, because doing so invalidates their content hash.

## Installation and Migration Flow

Normal global installation:

```bash
npx skills@1.10.1 add BaixuanZhu/civitai-cli --skill civitai-cli -a claude-code -a zcode -a codex --copy -g -y
```

Release documentation substitutes `BaixuanZhu/civitai-cli@vX.Y.Z` when version matching or reproducibility is required. Project installation omits `-g` and commits `skills-lock.json`; CI restores with `install --frozen-lockfile`.

Legacy migration is two explicit steps: install `civitai-cli`, verify it, then run `npx skills@1.10.1 remove civ-prompt` with the matching scope if the old name exists. Installing first preserves a working skill if the network operation fails.

## Test Design

- Root distribution tests read `skills/civitai-cli` from disk and validate frontmatter fields, allowed tools, resource links, body limits, and absence of placeholders/TODOs.
- Main/help/completion tests assert that `skill` is absent and no removed option symbols remain.
- Command tests assert unknown-command exit behavior and empty stdout.
- Fixture-based unit tests stay offline; online integration smoke validates static content and the removed command surface.
- `CIV_TEST_SKILLS_NPM=1` enables an isolated npm smoke using temporary project/HOME/APPDATA directories, `--copy`, and an explicit installer version. It must never write to the developer's real agent directories.
- Existing old-copy removal is tested against a temporary `civ-prompt` directory, not a real user installation.

## Rollback

Revert the complete child change to restore the embedded installer and old identity. Because the implementation never mutates existing user copies, rollback requires no user-data restoration.
