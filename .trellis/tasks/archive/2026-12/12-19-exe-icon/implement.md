# Implementation plan

Work is split by file ownership: the main session owns the artwork
(`assets/icon/**`), the implement sub-agent owns everything else. The
generator's staleness tests need the committed frames, so step 2 lands
before step 3 starts.

## 0. Pre-flight (main session)

- [ ] Record baseline hashes for AC4: `make build-dist VERSION=0.0.0
      GOOS=linux GOARCH=amd64` and `GOOS=darwin GOARCH=amd64` on the
      pre-change tree; keep the two binaries in a scratch dir.

## 1. Artwork (main session)

- [ ] Create `assets/icon/civ.svg` and `assets/icon/civ-small.svg` from
      `research/icon-design.md`; inspect both at 256px.
- [ ] Add `scripts/icon/render.mjs` + `package.json` (pins
      `@resvg/resvg-js`); render `assets/icon/png/civ-{16,20,24,32,48,64,256}.png`.
- [ ] Inspect a contact sheet (all sizes, light + dark) before moving on.

## 2. Generator `scripts/rsrc` (implement sub-agent)

- [ ] `main.go`: flag parsing (usage exit 2), frame loading/validation, DIB
      encoder, ICO writer, `.rsrc` tree + VERSIONINFO builder, COFF writer.
- [ ] `main_test.go`, table-driven, positive + expected-failure cases:
  - `parseVersion` table (design D3 rows + overflow + empty + whitespace).
  - DIB: header fields, bottom-up BGRA order, AND-mask padding, size formula.
  - ICO: directory order/offsets, PNG frame stored verbatim.
  - COFF: header fields for amd64 and arm64, section header, sizes
    consistent, no trailing bytes, two runs byte-identical.
  - `.rsrc` tree walker in the test: root ids `[3 14 16]`, RT_ICON leaf
    count = frames, every offset in bounds, directories/data entries
    4-byte aligned, VERSIONINFO node lengths sum to the node size.
  - Staleness guards: committed `assets/icon/civ.ico` equals
    `-format ico` output; every committed PNG frame decodes with the size
    in its name.
  - Failures: missing size, wrong dimensions, corrupt PNG, non-directory,
    unknown arch, `386`, component > 65535, `-format ico` with `-arch`,
    `-format syso` without `-version`; assert no output file exists.
- [ ] Generate `assets/icon/civ.ico` with the tool.

## 3. Build integration (implement sub-agent)

- [ ] Makefile: resource step for `GOOS=windows` in `build` / `build-dist`
      (generate -> build -> delete, exit status preserved), `icon` target,
      help lines.
- [ ] `.gitignore`: `/rsrc_windows_*.syso`, `scripts/icon/node_modules/`.
- [ ] `.gitattributes`: `*.png binary`, `*.ico binary`.

## 4. Installer + CI (implement sub-agent)

- [ ] `installer/civitai-cli.nsi`: `MUI_ICON` / `MUI_UNICON`.
- [ ] `.github/workflows/ci.yml`: resource-guard step (design D7).

## 5. Verification (main session, with the check sub-agent)

- [ ] `go vet ./... && go test ./... && go test -race ./...`
- [ ] AC1: `make build`; PowerShell reads VersionInfo and extracts the icon
      at 16/32/256; view the extracted PNGs.
- [ ] AC2: `make build GOARCH=arm64`; parse PE header (machine, sections).
- [ ] AC3: `make build-dist VERSION=0.8.0` twice, compare SHA-256; `git
      status` shows no `.syso`.
- [ ] AC4: rebuild linux/darwin at `VERSION=0.0.0`, compare with step 0.
- [ ] AC5: `make installer-only VERSION=0.8.0` with local makensis.
- [ ] Optional: Linux-host rebuild through Docker (`golang` image) to prove
      the `verify-repro` cross-host contract before tagging.

## 6. Docs + changelog (main session integrates)

- [ ] README: icon at the top, "Building from source" note, icon-cache note
      under the upgrade section.
- [ ] CHANGELOG `[0.8.0]` Added entry.
- [ ] `docs/distribution-playbook.md`: table rows + integrity note.
- [ ] Spec update (`.trellis/spec/backend/*`): resource step joins the
      reproducible-build contract; `scripts/rsrc` + `assets/` in the
      directory map.

## Rollback points

- After step 2: `scripts/rsrc` is inert until the Makefile calls it.
- After step 3: revert the Makefile block to return to resource-less
  builds; nothing else depends on it.
