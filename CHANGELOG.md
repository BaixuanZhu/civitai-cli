# Changelog

All notable changes to this project are documented here. The format is based on
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres
to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

Release notes are extracted from the `## [x.y.z]` section matching the tag (see
`.github/workflows/release.yml`); replace `- Unreleased` with the release date
when tagging. The `## [x.y.z]` heading format is a machine contract for that
awk extraction — do not change it casually.

## [0.8.0] - Unreleased

### Added

- macOS and Linux support. Releases now publish six deterministic archives —
  `civitai-cli-{windows,linux,darwin}-{amd64,arm64}.zip` — plus `install.sh`
  for one-line Unix installs:
  `curl -fsSL https://raw.githubusercontent.com/BaixuanZhu/civitai-cli/main/install.sh | sh`
  detects the platform via `uname`, verifies the download against
  `checksums.txt` (failing closed on a mismatch), and installs `civ`
  mode-0755 into `~/.local/bin` (`CIV_INSTALL_DIR` overrides, `CIV_VERSION`
  pins a release, `CIV_INSTALLER_MIRROR` mirrors downloads — same semantics
  as install.ps1). When the prefix is not on PATH the script prints the
  exact export line for your shell but never edits profiles.
- `civ upgrade` on macOS and Linux: the self-updater extracts the
  platform-correct archive entry (`civ`, not `civ.exe`), marks the
  replacement executable before swapping it in, and keeps the same `.bak`
  rollback and startup cleanup as Windows. Verified end-to-end on CI runners
  against the real published release (a disposable `0.0.0` build upgrades to
  the latest tag).
- `CIV_UPGRADE_PRERELEASE`: opt-in rc channel for `civ upgrade`. When
  non-empty, release discovery lists GitHub releases including prereleases
  and picks the newest by publish time (the list order is not reliable)
  instead of only the latest stable, so rc builds become
  visible to the release pipeline's install/upgrade smoke and to users who
  explicitly opt in. Default behavior is unchanged — stable users never see
  prereleases.
- Cross-platform CI guard: a six-target cross-compile build+vet matrix
  (windows/linux/darwin x amd64/arm64) and `go test ./...` on Ubuntu and
  macOS run on every push/PR, so Unix breakage fails before release.
- Release integrity now covers every platform uniformly: one `checksums.txt`
  over all eight binary assets (six zips + two Windows setup executables),
  keyless build-provenance attestations for those same eight binaries, and
  `verify-repro` rebuilding and hash-comparing all six zips.
- Windows app icon and version metadata. `civ.exe` now embeds the civ mark
  (a `c` around a prompt chevron, 16–256 px) and a `VERSIONINFO` block, so
  Explorer, Start menu search, the taskbar, and Add/Remove Programs show
  the real icon and the description
  `civitai-cli - Civitai CLI (search, inspect, vet models)` instead of the
  generic console icon and "Run command". The NSIS setup exe and
  uninstaller carry the same icon. The resource object is generated at
  build time from committed PNG frames by the standard-library-only
  `scripts/rsrc` (fixed bytes: zero timestamps, sorted entries), so
  Windows builds stay byte-reproducible and macOS/Linux binaries are
  unchanged. Windows caches icons per path: if the old icon lingers after
  `civ upgrade`, run `ie4uinit.exe -show` or sign out and back in.

### Changed

- Off Windows, PATH self-registration (bootstrap) is compiled out:
  `BootstrapEnabled()` is always false and `civ unbootstrap` prints a
  one-line "nothing to do on this platform" note to stderr and exits 0. On
  Unix, PATH setup belongs to `install.sh` and your shell profile — never
  the binary.

## [0.7.0] - 2026-12-04

### Added

- `--json=compact`: a whitespace-compacted form of every existing `--json`
  output. Values, fields, key order, number spellings, string escapes, and
  array order are identical to the default output — only formatting
  whitespace outside strings is removed, and exactly one trailing newline is
  kept. Bare `--json` and every previously accepted boolean spelling keep the
  current indented output byte-for-byte; `--view compact|full` still selects
  field detail independently. The full-search raw passthrough compacts with
  `json.Compact`, preserving upstream bytes. In captured samples (2026-12-04,
  five compact-view searches, o200k_base tokenizer) this saved 34.32% of
  input tokens; savings vary by payload. Shell completions offer the literal
  `--json=compact`, and help/README document the equals-only form
  (`--json compact` with a space is not accepted).

### Removed

- **Breaking:** `civ skill install|update|remove` and the embedded skill
  assets. The agent skill moved to the standard, independently distributed
  `skills/civitai-cli/` package (renamed from `civ-prompt`) and is installed
  with the external skills CLI, e.g. `npx skills@1.10.1 add
  BaixuanZhu/civitai-cli --skill civitai-cli -a claude-code -a zcode -a codex
  --copy` (see README). `civ skill` is now an unknown command. To migrate,
  install `civitai-cli` first, then remove the old copy if present
  (`npx skills@1.10.1 remove civ-prompt`); neither `civ` nor the installer
  deletes or rewrites existing user skill files. Node.js >= 22.20.0 is an
  install-tool prerequisite only — `civ` itself still needs no Node/npm.

## [0.6.1] - 2026-12-03

### Fixed

- The startup bootstrap guard now covers every volatile Go build location,
  not just the system Temp dir. A hot-cache `go run` executes the binary
  straight from the build cache (`%LocalAppData%\go-build\<hash>-d\`), which
  the Temp-only check missed, so the exe's ephemeral directory could be
  registered into the user PATH as a dead link. The guard now evaluates the
  full volatile root set — system Temp, `GOTMPDIR`, `GOCACHE`, and the
  default `{UserCacheDir}\go-build` root — resolving `GOCACHE`/`GOTMPDIR`
  with the Go toolchain's own precedence (environment variable > go env file
  > default), including `go env -w`-persisted values from `%AppData%\go\env`.

## [0.6.0] - 2026-11-27

### Added

- `civ recipe <versionId> --source community --stack-summary`: opt-in
  aggregate-only view over the same single bounded `/images` response (no
  extra request). Reports top-5 resource stacks by distinct images with
  conservative modelVersionId/hash/name identity, per-LoRA valid-weight
  medians with coverage, steps/cfgScale/sampler/scheduler distributions with
  per-field observed denominators, and prompt/negative-prompt availability as
  status counts. JSON kind `communityStackSummary` (`civ.recipe/v1`); never
  emits prompt text, raw metadata, workflows, media URLs, per-image
  observations, or cursor values, and stays bounded/descriptive — no
  rankings, scores, or recommendations.
- `civ search` result summary: human output appends a returned-page footer
  and the compact `civ.search/v1` envelope gains a `summary` object with
  `returned`, non-exclusive `baseCoverage` (model-level bases win, all-version
  fallback, exact per-model dedup), `modelsWithMultipleBases`, and
  `modelsWithoutBase`. No match totals, percentages, or primary-base
  inference; `--view full` raw output is unchanged.
- `civ vet` latest-published context: normal human reports gain one
  informational `LATEST` line and normal `--json` gains `latestPublished` —
  the unique maximum valid RFC3339 `publishedAt` among visible versions, the
  vetted version's relationship (`currentLatest`/`newerPublished`/
  `tiedLatest`/`unknown`), and an exact base-model comparison, derived from
  the owning-model response vet already fetches (no extra request).
  Descriptive only; `vet --prompts --json` stays the focused
  `{prompts, skipped}` view.

### Fixed

- Human `civ search` output written to a pipe, redirect, or other non-TTY now
  prints model NAME values in full instead of the 12-rune console truncation;
  interactive consoles keep width-based truncation, other columns keep their
  limits, and JSON output is unchanged.

## [0.5.0] - 2026-11-24

### Added

- `civ recipe <versionId>`: compact, read-only generation context for a
  model version — prompt-free summary by default (3 example summaries,
  `--examples 0-10`), singular explicit detail via `--example <sourceIndex>`,
  and an optional bounded community source (`--source community`,
  `--limit 1-100`, `--sort most-reactions|newest`). `civ recipe image
  <imageId>` returns one exact community image detail. JSON is versioned as
  `civ.recipe/v1`; official and community projections share one scalar
  normalizer (numeric strings become numbers, seeds stay exact decimal
  strings, invalid shapes become null plus a structured issue). No list or
  summary contains prompts, description HTML, raw metadata, or
  ComfyUI/workflow payloads.
- `civ resolve <ref>...`: read-only readiness evaluation for an explicitly
  declared resource set, accepting local paths, full SHA256, versioned AIR,
  and `version:<id>` only. Reports `READY`/`NOT READY` with evidence and
  findings; unknown compatibility blocks readiness. Adds exit code `5` for a
  completed not-ready result (report on stdout). No downloads, scanning,
  caching, or library writes.
- `civ compare models|versions <id>...`: field-by-field comparison of 2–5
  unique exact IDs with the first subject as baseline, `--diff` to hide
  confirmed-equal fields, and stable schema-1 JSON. Includes exact
  file-pairing (ID → SHA256 → name/type), trigger/resource/recipe deltas, and
  explicit missing/null/empty states; no prompts, descriptions, raw image
  payloads, scores, or recommendations.

### Changed

- **Breaking (pre-1.0):** `civ search --json` and `civ show --json` now
  default to compact, versioned envelopes (`civ.search/v1`,
  `civ.show/v1`) that retain selection identifiers, all versions/files/
  hashes/scans, and drop description/prompt/raw-metadata blobs. The legacy
  shapes are available with `--view full`; `--view` requires `--json` and
  `show --view` conflicts with `--prompts`. Human tables and the
  `show -v --prompts --json` compatibility view are unchanged.

## [0.4.0] - 2026-11-23

### Added

- GitHub-only proxy slot: `civ proxy set --github <url>` persists a proxy
  that routes only `civ upgrade` traffic, independently of the civitai slot
  used by the data commands; `civ proxy unset --github` clears just that
  slot, and the status report (text and `--json`) shows both scopes.
- TTY download progress for `civ upgrade`: the release zip fetch shows live
  percent, sizes, and speed on an interactive terminal and stays quiet in
  scripts.
- `civ help <command>` routes to the same curated page as
  `civ <command> help` (and `civ help upgrade` to upgrade's page); unknown
  targets exit 1 with the unknown-command error.
- New `civ completion` subcommand printing a static completion script for
  bash, zsh, fish, or PowerShell (`civ completion <shell>`); bare
  `civ completion` prints the command's help page.

### Changed

- `civ upgrade` no longer honors the civitai proxy slot (GitHub
  rate-limits shared proxy IPs with 403): it connects directly by default
  and resolves `--proxy` flag > saved GitHub slot > `HTTP(S)_PROXY` env.
- `civ skill help` Notes section removed (its content is covered by the
  Options/Examples sections).

## [0.3.0] - 2026-11-23

### Added

- Built-in per-command help: `civ <command> help` and `civ <command>
  -h/--help` print a curated page (usage with positional arguments, the
  command's flags with legal values and defaults, examples, and the shared
  global-flags section) to stdout with exit 0 — for every command including
  `upgrade`. This replaces the Go default flag dump that previously went to
  stderr with no synopsis or examples. The `help` keyword is only
  intercepted as a single argument, so `civ search help me` still searches
  the query "help me", and `civ login help` returns immediately without
  touching stdin. `civ help` now points at the per-command pages, and
  unknown-flag errors no longer print the noisy default usage dump.

### Changed

- `civ skill install` without `--platform` now asks through arrow-key menus
  on a terminal: a platform multi-select (up/down move, Space toggles, `a`
  toggles all, Enter accepts; detected platforms pre-toggled), a scope
  single-select, and an overwrite/skip/backup single-select for conflicts
  (default `skip`). `q`, `Esc`, or `Ctrl+C` cancels with the existing
  `skill: canceled by user` error (exit 1); canceling the conflict menu
  resolves to the safe `skip`. The final `Proceed? [y/N]` confirmation is
  removed everywhere: the resolved target paths print once as a record and
  the action runs immediately. Non-terminal stdin (pipes, CI) keeps the
  text prompt flow, minus the confirmation. The menus live in a new
  `internal/console` leaf package built on hand-written kernel32 syscalls
  (GetStdHandle/GetConsoleMode/SetConsoleMode), preserving the
  stdlib-only dependency contract; non-Windows and VT-less terminals fall
  back to the text prompts automatically.

## [0.2.0] - 2026-11-22

### Added

- `civ login` accepts the API key non-interactively: `civ login --key <token>`
  (short `-t`), a single positional `civ login <token>`, or the global
  `--token` flag — in that precedence, with the interactive prompt kept as the
  fallback. `--key -` / `-t -` reads the key from stdin (gh/curl convention)
  for a history-safe one-liner. Saving is load-modify-save, so other config
  fields survive a login; empty or whitespace candidates exit 1 before any
  probe or save. Help and README document the history-exposure tradeoff.
- Proxy support: `civ proxy set <url>` validates and persists an outbound
  proxy (`http` / `https` / `socks5` / `socks5h`, non-empty `host:port`) to
  the config file next to the token; `civ proxy get` (or bare `civ proxy`)
  reports the persisted and effective proxy plus its source, with `--json`;
  `civ proxy unset` clears it idempotently while preserving the token.
  Malformed `set` input exits 1 without saving.
- `--proxy <url>` global flag overrides the saved proxy for a single
  invocation on every API command. Precedence: `--proxy` flag > saved config >
  `HTTP_PROXY`/`HTTPS_PROXY` (env keeps applying unchanged when nothing
  explicit is set). The resolved proxy covers all civ outbound traffic,
  including `civ upgrade` (GitHub release check and asset download — upgrade
  honors the saved config proxy and env but does not parse the `--proxy`
  flag). With an explicit proxy, `NO_PROXY` is not consulted (civ targets
  exactly civitai.com and github.com). A persisted proxy that fails
  validation at runtime warns and degrades to env/direct instead of failing
  the command.

## [0.1.1] - 2026-11-22

### Fixed

- Uninstall now removes the install directory from the user `PATH`. The NSIS
  uninstaller previously left a dead `PATH` entry behind; it now runs the
  internal `civ unbootstrap` command (`env.RemoveUserPath`) before deleting the
  exe, reusing the same safe registry write path as the install bootstrap
  (no `setx`/NSIS string truncation of long `PATH` values).

## [0.1.0] - 2026-11-22

### Added

- `civ search <query>`: search Civitai models with `--type`, `--base`, `--sort`,
  `--period`, `--tag`, `--user`, and `--limit` filters; human-readable table or
  `--json` (raw items array). Anonymous by default; an optional API token
  (`--token` / `CIVITAI_API_KEY` / config) unlocks personal queries.
- `civ show <modelId>`: model header plus a version table; `-v <versionId>`
  drills into a single version (files, stats, and trigger words / prompts).
- `civ tags <query>`: tag-name completion with `--limit`.
- `civ vet <hash|file>`: vet a local file or a known hash against the Civitai
  registry. Streams SHA256 for file inputs (with an on-disk hash cache),
  resolves auto-v2 hashes, and maps results to exit codes (0 hit, 3 not found,
  2 network failure, 4 token rejected).
- `civ sync <dir>`: walk a directory for model files, hash them (cached,
  concurrent), batch-look-up each against the registry, and report matches /
  duplicates / `not_found` rows as CSV, JSON, or a table.
- `civ login` / `civ logout`: store and clear the API token under
  `%APPDATA%\civ\config.json`; token precedence is `--token` >
  `CIVITAI_API_KEY` > config.
- `civ skill install|remove|update`: install, remove, and update the bundled
  **civ-prompt** Agent Skill across claude (`~/.claude/skills`), zcode
  (`~/.zcode/skills`), and codex (`~/.agents/skills`, never `.codex/skills`).
  Interactive platform/scope selection with detected-platform preselect, or
  non-interactive `--platform claude,zcode,codex|all --scope user|project --force`;
  conflict overwrite/skip/backup, version-aware update, `--json` results, and real
  per-platform copies (no symlinks). The skill tree is embedded via `go:embed`, so
  every installed civ carries it. civ-prompt grounds text-to-image prompts in real
  Civitai trigger words and example-image recipes (`civ vet/show/search --prompts`).
- Resilient API client: a single outbound chokepoint with bounded retry
  (5xx / network / 429, `Retry-After` honored), a concurrency gate, shrunken
  error bodies, and tolerant JSON decoding for upstream schema drift.
- `civ upgrade`: self-update from GitHub Releases — version comparison
  (never downgrades a newer local build), streamed download with linear
  backoff, SHA256 verification against `checksums.txt`, and a same-volume
  `.bak` rename swap with rollback. Leftover `.bak` files are cleaned on
  every startup.
- PATH self-bootstrap: release builds silently register their own directory
  into the user PATH (`HKCU\Environment` + `WM_SETTINGCHANGE` broadcast, no
  `setx`). Disabled for dev builds (`Bootstrap=off`), when `CIV_NO_BOOTSTRAP`
  is set, or when the exe runs from the system Temp dir.
- Windows distribution: a per-user NSIS setup wizard (no UAC) and an ASCII
  one-line PowerShell installer (`install.ps1`), both verifying SHA256 and
  delegating PATH registration to the exe. The uninstaller removes the binary,
  registry entries, the cache (`%LOCALAPPDATA%\civ`), and the config/token
  (`%APPDATA%\civ`).
- Reproducible builds: pinned Go toolchain, `CGO_ENABLED=0`, `-trimpath`,
  `-buildvcs=false`, and a deterministic zip helper (`scripts/zipfile`) keyed
  to `SOURCE_DATE_EPOCH`.
- GitHub Actions CI (unit tests on every push/PR; a weekly + manual online
  smoke against the live API) and tag-triggered release (dual-arch setup exes
  and portable zips, `checksums.txt`, keyless build-provenance attestation, and
  a Linux cross-rebuild `verify-repro` job that compares published zip hashes).