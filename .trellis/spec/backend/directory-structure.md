# Directory Structure

> How backend code is organized in `civitai-cli` (the `civ` CLI).

---

## Overview

`civitai-cli` is a zero-third-party-dependency Go CLI (module name `civitai-cli`,
bare, no domain prefix). All Go code lives under `internal/`; `main.go` only
routes. The layering is one-directional and interfaces/seams are defined at the
consumer, so each layer is testable in isolation against `httptest` servers and
fixtures (no external network in unit tests).

Design contract: `.trellis/tasks/archive/2026-11/11-22-civitai-cli-go/design.md` (§1, D1–D9).

---

## Directory Layout

```
civitai-cli/
├── go.mod                  # module civitai-cli; go 1.27; toolchain go1.27.3; ZERO require
├── main.go                 # dispatch (switch os.Args[1]) + startup maintenance only
├── skill_distribution_test.go # guards the on-disk skill distribution (frontmatter/links/identity; no embed)
├── Makefile                # build/test/release targets, all six GOOS/GOARCH zip targets (see README "Building from source")
├── install.ps1             # one-line PowerShell installer (ASCII, no BOM)
├── install.sh              # one-line POSIX sh installer for macOS/Linux (checksum-verified, ~/.local/bin)
├── installer/civitai-cli.nsi   # per-user NSIS setup wizard (no UAC)
├── scripts/zipfile/        # deterministic zip packager (main.go + main_test.go)
├── scripts/rsrc/           # Windows icon + VERSIONINFO packager -> .syso / .ico (stdlib only; Makefile-only caller)
├── scripts/icon/           # dev-only SVG -> PNG renderer for the app icon (Node; never part of the build)
├── assets/icon/            # app icon sources (civ.svg, civ-small.svg), committed PNG frames (png/), civ.ico
├── scripts/integration-test.sh # live-API smoke (real exe; CI weekly/manual + make integration)
├── scripts/test-install-sh.sh  # hermetic install.sh harness (fake civ fixtures; unix CI legs)
├── .github/workflows/{ci,release}.yml
├── .gitattributes          # * text=auto eol=lf; exe/zip/png/ico binary; journal merge=union
├── CHANGELOG.md            # Keep-a-Changelog; "## [x.y.z]" heading is the release awk contract
├── README.md               # English user documentation
├── skills/civitai-cli/     # external Agent Skills package (SKILL.md + references/);
│                           #   installed via `npx skills`, never embedded in the binary
├── docs/plan.md            # migrated Chinese planning doc + implementation-status header
├── docs/distribution-playbook.md # packaging-layer contract + add-a-platform checklist
├── LICENSE                 # MIT, Copyright (c) 2026 BaixuanZhu
├── internal/
│   ├── app/                # leaf infra: Version, Fail, UserAgent, leveled logger, Bootstrap gate
│   │   ├── app.go          #   Version var, Fail(err), UserAgent()
│   │   ├── log.go          #   SetVerbose/Verbose, Infof/Debugf/Warnf (atomic gate)
│   │   ├── bootstrap.go    #   Bootstrap var, BootstrapEnabled() (bootstrapSupported/env/ldflags/Temp decision)
│   │   └── longpath_windows.go longpath_other.go # longPathName + bootstrapSupported const pair
│   ├── api/                # the ONLY outbound choke point + tolerant types + error classes
│   │   ├── client.go       #   Client.Get, retry loop, concurrency gate, functional options
│   │   ├── errors.go       #   ApiError/UnauthorizedError/NotFoundError/NetworkError + classify
│   │   ├── types.go        #   response structs + ParseModels/ParseModel/ParseVersion/ParseTags
│   │   ├── enums.go        #   CLI->API mapping tables (sort/period/type/baseModel whitelist)
│   │   ├── models.go       #   SearchModels, GetModel
│   │   ├── versions.go     #   GetVersion, GetVersionByHash
│   │   ├── tags.go         #   ListTags
│   │   ├── compact*.go     #   compact search/show envelopes (civ.search/v1, civ.show/v1)
│   │   ├── recipe.go       #   official recipe summary/detail + shared scalar normalizer
│   │   ├── images.go       #   bounded GET /images list + exact-image detail
│   │   ├── community.go    #   community recipe sample/detail projection
│   │   ├── community_stack.go  # community stack aggregate projection (communityStackSummary)
│   │   └── compare.go      #   presence-aware model/version/file comparison snapshots
│   ├── resolver/           # pure readiness policy: ref grammar, evidence correlation, report
│   │   ├── types.go policy.go resolve.go
│   ├── compare/            # pure comparison semantics: registries, tri-state equality, diffs
│   │   ├── compare.go diff.go
│   ├── cmd/                # command handlers: flag parse -> api -> report -> exit code
│   │   ├── globals.go      #   globals, registerGlobalFlags, execute/executeWithExitCode,
│   │   │                   #   exitCodeFor, printErrorHint, permuteArgs, newAPIClient seam
│   │   ├── help.go         #   per-command help pages: globalHelpBlock, writeCommandHelp,
│   │   │                   #   isBareHelp (stdout + exit 0 for `civ <cmd> help` / -h)
│   │   ├── search.go show.go recipe.go recipe_stack.go resolve.go compare.go vet.go vet_latest.go sync.go tags.go login.go prompts.go proxy.go
│   ├── config/             # leaf: token + scoped proxy persistence, priority resolution
│   │   └── config.go       #   token + scoped proxy slots (proxy, githubProxy); Path/Load/Save/Delete, ResolveToken/ResolveProxy(ResolveGithubProxy)
│   ├── proxy/              # leaf: outbound proxy validate/resolve/transport
│   │   └── proxy.go        #   Validate/Resolve/NewTransport (stdlib net/http + net/url only)
│   ├── hashcache/          # leaf: streaming SHA256 + size/mtime cache
│   │   ├── cache.go        #   ComputeSHA256 (M2)
│   │   └── store.go        #   Cache Load/Get/Put/Save (M3)
│   ├── report/             # leaf: rendering primitives
│   │   ├── table.go json.go format.go
│   │   └── width_windows.go width_other.go  # console width (syscall / fallback 80)
│   ├── env/                # user PATH leaf; real writes are Windows-only
│   │   ├── path_windows.go #   EnsureUserPath/Persist (HKCU\Environment + WM_SETTINGCHANGE)
│   │   └── path_other.go   #   no-op stubs (off Windows, PATH setup belongs to installer/shell profile)
│   ├── upgrade/            # self-update from GitHub Releases
│   │   ├── upgrade.go      #   Run, compareVersions, parseChecksum, replaceExeAt, CleanupStaleBak
│   │   └── exe_windows.go exe_other.go # exeName (civ.exe/civ) + prepareExtracted (0755 off Windows)
│   └── testutil/           # shared test helpers (no production import)
└── testdata/               # verbatim live fixtures + probes/ + FIXTURES.md manifest
```

---

## Module Organization

### Dependency direction (one-way)

```
main.go (dispatch + global-flag assembly + startup maintenance)
  └─ internal/cmd/*  (handler: flags -> api -> report -> exit code)
       ├─ internal/api       (Client.Get choke point + endpoint methods + types + errors)
       ├─ internal/resolver  (pure readiness policy; environment supplied as function values)
       ├─ internal/compare   (pure comparison semantics; snapshots arrive from api)
       ├─ internal/report    (tabwriter / JSON / k-M / date / truncate / console width)
       ├─ internal/hashcache (ComputeSHA256 + Cache)
       ├─ internal/config    (token/proxy read/write + ResolveToken/ResolveProxy)
       └─ internal/proxy     (outbound proxy: Validate/Resolve/NewTransport)
  infrastructure: internal/app (leaf), internal/proxy (leaf), internal/env (leaf),
                  internal/upgrade (deps: app + config + proxy)
```

- `internal/app` is a **leaf**: it imports nothing from `internal/`, so `api`,
  `cmd`, `config`, `hashcache`, and `upgrade` can all depend on it without an
  import cycle. It holds `Version`, `Fail`, `UserAgent`, the leveled logger, and
  the `Bootstrap` gate.
- `internal/resolver` and `internal/compare` are **pure policy packages**: no
  HTTP, filesystem, clock, printing, or process exit. `cmd` supplies resolver
  environment seams (lookups, stat, hash) and feeds compare snapshots decoded
  by `api`; neither package imports `cmd`, and `api` never imports them.
- `internal/env`, `internal/report`, `internal/hashcache`, `internal/config`,
  and `internal/proxy` are leaves (or depend only on other
  leaves: `config` imports `app` + `proxy`). `proxy` owns outbound proxy
  validation (`Validate`), precedence (`Resolve`), and transport construction
  (`NewTransport`) using only stdlib `net/http` + `net/url` — zero internal
  imports — so `api`, `cmd`, `config`, and `upgrade` reuse it without cycles;
  `config.Proxy` / `config.ResolveProxy` mirror the token field/resolver.
  `env`'s real PATH
  writes are Windows-only (`path_windows.go` uses hand-written `syscall`, no
  `golang.org/x/sys`, keeping the zero-dependency contract); `path_other.go`
  no-op stubs keep unix builds compiling — off Windows, PATH setup belongs to
  the installer/shell profile, never the binary.
- `internal/upgrade` depends on `app`, `config`, and `proxy` — `Run` parses
  its own `--proxy` flag and resolves `--proxy` flag > saved github slot >
  env for its one shared download client via `proxy.NewTransport` (the
  upgrade→GitHub call is the accepted exception to the `Client.Get` choke
  point); `main` calls `upgrade.Run(os.Args[2:])` for the `upgrade` command
  and `upgrade.CleanupStaleBak()` at startup.

### Interfaces / seams at the consumer

The `cmd` layer never constructs an API client inline. It depends on replaceable
factory seams so tests redirect the same command code at an `httptest` server:

```go
// internal/cmd/globals.go
var newAPIClient = func(g *globals) *api.Client { ... }   // tests replace this
// internal/cmd/sync.go
var newSyncClient = func(g *globals, concurrency int) *api.Client { ... }
var computeHash = hashcache.ComputeSHA256                  // tests wrap to count calls
```

Both client factories build their shared options (token + timeout + proxy)
through one `clientOptions(g)` helper, so the proxy resolved by
`config.ResolveProxy(g.Proxy)` cannot drift between the single-shot and sync
paths.

Command logic lives in **pure `run*` functions** that return `error` and never
call `os.Exit`; the shared `execute`/`executeWithExitCode` runner owns flag
parsing, verbose mode, the error line + hint, help-page interception
(`civ <cmd> help` / `-h` → stdout, exit 0, before any run work), and
`os.Exit`. This is what makes exit-code and rendering behavior table-testable
offline.

> Note vs the reference project: `danbooru-tag-mcp` keeps response structs in the
> consumer (`service`). Here the response structs and `Parse*` decoders live in
> `internal/api/types.go` (design D4); endpoint methods return **raw bodies** so
> `--json` can pass through untouched (`ModelsRawItems`) while human output uses
> the parsed structs. The consumer-side seam is the client factory, not a
> separately declared interface.

### Where things go

| Concern | Package | Rule |
|---|---|---|
| New outbound endpoint | `internal/api` | MUST funnel through `Client.Get`; never use `net/http` directly elsewhere |
| New subcommand | `internal/cmd` | own `FlagSet` via `register`, pure `run*`, render via `report`, map exit via `execute*` |
| Response struct / decode | `internal/api/types.go` | tolerant decode; `json.Number` for drift-prone numerics |
| CLI->API enum mapping | `internal/api/enums.go` | pinned tables + "verified live" comment |
| Rendering primitive | `internal/report` | no API knowledge |
| Cross-cutting infra | `internal/app` | leaf, no `internal/` imports |
| Token / proxy persistence | `internal/config` | leaf (imports `app` + `proxy`); `Config.Proxy` + `ResolveProxy` mirror the token pattern; `cmd` calls `ResolveToken`/`ResolveProxy` at the seams |
| Outbound proxy URL | `internal/proxy` | leaf, stdlib `net/http`+`net/url` only; owns `Validate`/`Resolve`/`NewTransport`; `api`/`upgrade` install transports via `NewTransport`, `cmd`/`config` resolve precedence via `Resolve` |
| Agent skill content | `skills/civitai-cli/` | standard Agent Skills layout (SKILL.md + references/), installed/updated externally via `npx skills`; never embedded in the binary; root `skill_distribution_test.go` guards frontmatter, links, and identity |
| Command help page | `internal/cmd` | `<name>Help` const beside the command + `help` param on `execute*`; shared `globalHelpBlock` in `cmd/help.go` is the ONLY copy of global-flag rows; `upgrade` (outside `cmd`) exposes `upgrade.Help()` routed by `main.go` |

---

## Naming Conventions

- Files: lowercase, one concern per file (`client.go`, `errors.go`, `types.go`,
  `enums.go`); command files named after the command (`search.go`, `vet.go`).
- Platform-specific files use the Go suffix convention: `path_windows.go`,
  `width_windows.go` / `width_other.go`.
- Tests: `<file>_test.go` beside the code; test names `TestXxx_Behavior`
  (e.g. `TestVet_NotFoundMapsToExit3`, `TestLogin_Rejected401Exit4NoSave`).
- Exported symbols: `// Symbol ...` GoDoc required (see quality-guidelines).
- Fixtures: `testdata/*.json` verbatim API bodies; fetch dates/URLs recorded in
  `testdata/FIXTURES.md` (JSON has no comment syntax). Probe evidence under
  `testdata/probes/`.

---

## Examples

- Well-organized command: `internal/cmd/vet.go` — pure `runVet`, command-level
  exit override (`vetExitCode`/`vetErrorHint`), best-effort degraded model fetch
  (`fetchVetModel` warns, never turns a hit into exit 3).
- Choke point: `internal/api/client.go` — `Get` -> `doWithRetry` -> `doOnce`,
  functional options, `fetchOutcome` intermediate struct, `transientError`
  marker.
- Leaf infra: `internal/app/log.go` — atomic verbose gate, stderr-only leveled
  logging.