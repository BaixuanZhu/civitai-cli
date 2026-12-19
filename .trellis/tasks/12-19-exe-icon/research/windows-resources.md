# Research: Windows resources in a Go binary (verified locally 2026-12-19)

All byte layouts below were checked against a `windres`-built reference
object on this machine (`windres -O coff -F pe-x86-64`, MinGW-w64 ucrt64)
and against the PE/COFF and `winuser.h` / `winver.h` definitions.

## 1. How Go picks resources up

- The go tool passes every `*.syso` file that sits **in the main package
  directory** to the linker. Filename build constraints apply:
  `rsrc_windows_amd64.syso` is linked only for `GOOS=windows GOARCH=amd64`,
  `rsrc_windows_arm64.syso` only for windows/arm64. A unix build never links
  either, even when the file exists.
- The Go linker copies the object's `.rsrc` section into the PE as the
  `.rsrc` section and adds the section RVA to every resource data entry
  offset. So the bytes we write are the bytes that ship: the generator is the
  only source of nondeterminism, and it is pure byte writing over committed
  PNG files.
- A stale `.syso` in the repo root is silently linked by any later
  `go build .` -> generate right before `go build`, delete right after.

## 2. COFF object (`.syso`) -- windres reference dump

```
COFF header (20 bytes, little-endian)
  Machine              u16  0x8664 amd64 | 0xAA64 arm64 (IMAGE_FILE_MACHINE_ARM64)
  NumberOfSections     u16  1
  TimeDateStamp        u32  0            <- must stay 0 (reproducibility)
  PointerToSymbolTable u32
  NumberOfSymbols      u32
  SizeOfOptionalHeader u16  0
  Characteristics      u16  0x0004       (windres value)
Section header (40 bytes) at offset 20
  Name[8]              ".rsrc\0\0\0"
  VirtualSize          u32  0
  VirtualAddress       u32  0
  SizeOfRawData        u32  len(.rsrc)
  PointerToRawData     u32  60
  PointerToRelocations u32
  PointerToLinenumbers u32  0
  NumberOfRelocations  u16
  NumberOfLinenumbers  u16  0
  Characteristics      u32  0x40300040  (INITIALIZED_DATA | MEM_DISCARDABLE | MEM_READ | ALIGN4BYTES)
Raw .rsrc data at offset 60
```

Two known-good shapes exist:
- windres / akavel `rsrc`: one section symbol in the symbol table and
  `IMAGE_REL_AMD64_ADDR32NB` relocations on every data-entry offset (the
  reference object: 1 symbol, 6 relocations).
- `goversioninfo`: **no** symbol table, no relocations; data-entry offsets
  are written as offsets relative to the start of `.rsrc` and the linker
  adds the RVA.

Plan was the second shape; **that premise was false on go1.27.5** (found
during implementation): the linker accepted the object but copied the
data-entry offsets verbatim, so they stayed section-relative in the PE and
pointed into the header. PowerShell still returned an icon while
`VersionInfo` read empty -- a silent, partial failure. The linker only adds
the section RVA where an `ADDR32NB` relocation says so. Shipped shape is
therefore the windres one: one static section symbol, one `ADDR32NB`
relocation per data-entry `OffsetToData` (0x0003 amd64, 0x0002 arm64),
then a 4-byte empty string table. Everything else (zero timestamps, fixed
order) is unchanged and the output is still byte-identical across runs.

## 3. `.rsrc` section content

```
IMAGE_RESOURCE_DIRECTORY (16 bytes)
  Characteristics u32 0 | TimeStamp u32 0 | MajorVersion u16 0 | MinorVersion u16 0
  NumberOfNamedEntries u16 0 | NumberOfIdEntries u16 N
IMAGE_RESOURCE_DIRECTORY_ENTRY (8 bytes) x N, sorted by ascending ID
  NameOrId u32 (id: high bit clear) | OffsetToData u32 (bit 31 set = subdirectory)
IMAGE_RESOURCE_DATA_ENTRY (16 bytes)
  OffsetToData u32 (relative to section start) | Size u32 | CodePage u32 0 | Reserved u32 0
```

Tree (directories and data entries are 4-byte aligned; data blobs may follow):

```
root (ids 3, 14, 16 -- ascending is required, Windows binary-searches)
  RT_ICON (3)      : N leaf entries, ids 1..N ascending, one per frame image
  RT_GROUP_ICON (14): id 1 -> subdirectory -> id 0x409 -> leaf = GRPICONDIR
  RT_VERSION (16)  : id 1 -> subdirectory -> id 0x409 -> leaf = VS_VERSIONINFO
```

```
GRPICONDIR      reserved u16 0 | type u16 1 | count u16 N
GRPICONDIRENTRY bWidth u8 (256 -> 0) | bHeight u8 (256 -> 0) | bColorCount u8 0
                | bReserved u8 0 | wPlanes u16 1 | wBitCount u16 32
                | dwBytesInRes u32 | nID u16 (1-based RT_ICON id)
```

## 4. Icon image payloads

- Frames below 256px: 32-bit DIB = `BITMAPINFOHEADER` (40 bytes:
  biSize 40, biWidth w, biHeight **2h** (XOR + AND), biPlanes 1,
  biBitCount 32, biCompression 0, biSizeImage = XOR+AND bytes, rest 0),
  then BGRA rows **bottom-up**, then the AND mask (1 bpp, all zeros,
  rows padded to 32 bits, bottom-up).
- 256px frame: PNG bytes verbatim (Vista+ supports PNG entries; keeps the
  exe small).
- `.ico` file = `ICONDIR` (reserved u16 0, type u16 1, count u16 N) +
  `ICONDIRENTRY` (same fields as GRPICONDIRENTRY, but `dwImageOffset` u32
  instead of `nID`) + image payloads. So one builder serves both outputs.

## 5. VERSIONINFO

```
VS_VERSIONINFO
  wLength u16 | wValueLength u16 52 | wType u16 0
  szKey L"VS_VERSION_INFO" (32 bytes) | pad to 4
  VS_FIXEDFILEINFO (52 bytes)
    dwSignature 0xFEEF04BD | dwStrucVersion 0x00010000
    dwFileVersionMS (maj<<16|min) | dwFileVersionLS (patch<<16|0)
    dwProductVersionMS/LS (same)
    dwFileFlagsMask 0x3F | dwFileFlags 0 or 0x2 (VS_FF_PRERELEASE)
    dwFileOS 0x40004 (VOS_NT_WINDOWS32) | dwFileType 1 (VFT_APP)
    dwFileSubtype 0 | dwFileDateMS 0 | dwFileDateLS 0
  pad to 4
  StringFileInfo (wType 1) -> StringTable L"040904b0" -> String structs
    { wLength | wValueLength (wchar count incl. NUL) | wType 1 | szKey | pad to 4 | value | pad to 4 }
  VarFileInfo (wType 1) -> Var L"Translation" { wValueLength 4 | wType 0 | pad | 0x0409 u16 | 1200 u16 }
```

All lengths are byte counts of the node including padding and children;
every node starts on a 4-byte boundary relative to the resource start.
Readers: Explorer "Details" tab, `(Get-Item x.exe).VersionInfo`, Start menu
description (FileDescription).

## 6. Build integration facts

- Command-line make variables (`GOARCH=arm64`) are exported to recipes, so a
  bare `go run ./scripts/rsrc` would be cross-compiled for arm64 and fail at
  start. Strip with `env -u GOOS -u GOARCH` (same workaround `zip` uses).
- `make` derives VERSION from `git describe --tags --always --dirty`; a
  shallow CI checkout yields a bare sha, so the generator must accept
  non-semver input (numeric 0.0.0.0 + prerelease flag).
- `makensis` is available locally via Scoop; NSIS takes `!define MUI_ICON`
  / `MUI_UNICON` and needs a real `.ico` file (cannot read a `.syso`).
- Windows caches icons per path; after an upgrade Explorer may keep the old
  image until the icon cache refreshes (`ie4uinit.exe -show` or sign out).
  Not fixable from inside the exe; document only.
- Local verification tools on this machine: PowerShell
  `[System.Drawing.Icon]::ExtractAssociatedIcon` + `(Get-Item).VersionInfo`,
  `windres`, `makensis`, Python 3.14 + Pillow (scratch only).
