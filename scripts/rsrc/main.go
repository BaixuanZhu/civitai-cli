// rsrc builds the Windows resources of civ.exe from the committed icon
// frames: either a standalone .ico (NSIS input) or a COFF object (.syso)
// carrying an icon group plus a VS_VERSIONINFO block, which the go tool links
// into the main package automatically. It exists so the build needs neither
// an external tool (windres, goversioninfo) nor a committed object whose
// version metadata would drift from the build VERSION.
//
// Byte layouts follow the PE/COFF and winuser.h / winver.h definitions; the
// values used here were checked against a windres reference object (see
// .trellis/tasks/12-19-exe-icon/research/windows-resources.md).
package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// frameSizes lists the icon frame edge lengths in px, ascending. The order
// is the RT_ICON id order (1-based) and the .ico directory order.
var frameSizes = []int{16, 20, 24, 32, 48, 64, 256}

// pngFrameSize is the edge length from which on a frame is embedded as PNG
// bytes verbatim (Vista+ supports PNG icon entries) instead of a DIB. Only
// the largest frame is worth it; smaller ones stay DIB for older shell paths
// and third-party tools.
const pngFrameSize = 256

// Resource type ids (winuser.h) and the single language / code page used.
const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtVersion   = 16

	langEnUS    = 0x409 // US English (en-US)
	codePageUCS = 1200  // Unicode
)

// COFF machine ids (IMAGE_FILE_MACHINE_*) and the matching relocation type
// IMAGE_REL_<ARCH>_ADDR32NB that applies a section RVA to a 32-bit field.
const (
	machineAmd64 = 0x8664
	machineArm64 = 0xAA64

	relocAddr32NBAmd64 = 0x0003
	relocAddr32NBArm64 = 0x0002
)

// COFF record sizes: header + one section header, then a relocation entry
// (IMAGE_RELOCATION), a symbol table entry (18 bytes), and the 4-byte empty
// string table that must follow the symbol table.
const (
	coffHeaderSize = 60
	coffRelocSize  = 10
	coffSymbolSize = 18
)

// VERSIONINFO string values. Kept in one place so the resource tests quote
// a single source.
const (
	fileDescription = "civitai-cli - Civitai CLI (search, inspect, vet models)"
	productName     = "civitai-cli"
	companyName     = "BaixuanZhu"
	legalCopyright  = "Copyright (c) 2026 BaixuanZhu"
	internalName    = "civ"
	originalName    = "civ.exe"
)

// maxVersionComponent is the largest value a numeric FILEVERSION component
// can hold: the four components share two 32-bit words, 16 bits each.
const maxVersionComponent = 65535

// coffTarget describes one supported -arch value: the COFF machine id and
// the ADDR32NB relocation type of that machine.
type coffTarget struct {
	machine uint16
	reloc   uint16
}

// coffTargets maps the -arch flag to its COFF parameters. Anything not
// listed is rejected: the Go linker only accepts objects built for the
// target, and civ ships no other Windows architecture.
var coffTargets = map[string]coffTarget{
	"amd64": {machineAmd64, relocAddr32NBAmd64},
	"arm64": {machineArm64, relocAddr32NBArm64},
}

const usageText = `usage: rsrc -icons <dir> -format <syso|ico> [-arch amd64|arm64] [-version <string>] -out <file>
  -icons     directory holding civ-<N>.png for N in 16, 20, 24, 32, 48, 64, 256 (required)
  -format    syso: COFF object for the go linker; ico: standalone .ico file (required)
  -arch      amd64 | arm64 (syso only, required)
  -version   version string stored verbatim in VS_VERSIONINFO (syso only, required)
  -out       output file; written only when everything succeeded (required)`

// frame is one icon image in its embedded form: a 32-bit DIB (frames below
// 256) or the source PNG bytes verbatim (256).
type frame struct {
	size int
	data []byte
}

// fileVersion is the outcome of parsing a VERSION string: the numeric
// FIXEDFILEINFO words, whether the build is a prerelease, and the original
// string for the FileVersion / ProductVersion text fields.
type fileVersion struct {
	ms, ls     uint32
	prerelease bool
	text       string
}

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

// run executes the CLI with the given arguments and returns the process
// exit code: 0 on success, 2 for a usage error, 1 for a runtime failure.
// All diagnostics go to stderr; nothing is printed on success.
func run(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("rsrc", flag.ContinueOnError)
	fs.SetOutput(io.Discard) // flag's own chatter is replaced by one prefixed line
	icons := fs.String("icons", "", "directory holding civ-<N>.png")
	format := fs.String("format", "", "syso or ico")
	arch := fs.String("arch", "", "amd64 or arm64 (syso only)")
	version := fs.String("version", "", "version string (syso only)")
	out := fs.String("out", "", "output file")
	if err := fs.Parse(args); err != nil {
		return usage(stderr)
	}
	if fs.NArg() != 0 || *icons == "" || *out == "" {
		return usage(stderr)
	}
	// An ICO carries image data only: rejecting -arch / -version keeps
	// metadata from silently going nowhere; a syso needs both.
	switch *format {
	case "ico":
		if *arch != "" || *version != "" {
			return usage(stderr)
		}
	case "syso":
		if *arch == "" || *version == "" {
			return usage(stderr)
		}
	default:
		return usage(stderr)
	}

	// Everything is built in memory first; the output file is only touched
	// by finish once the complete byte image exists, so a failing run never
	// leaves a partial file or clobbers an existing one.
	data, err := build(*format, *icons, *arch, *version)
	return finish(stderr, *out, data, err)
}

// build produces the complete output for one -format. Usage-level rules
// (which flags each format accepts) are enforced by the caller; everything
// checked here is a runtime failure.
func build(format, icons, arch, version string) ([]byte, error) {
	switch format {
	case "ico":
		frames, err := loadFrames(icons)
		if err != nil {
			return nil, err
		}
		return buildICO(frames), nil
	case "syso":
		target, ok := coffTargets[arch]
		if !ok {
			return nil, fmt.Errorf("unsupported arch %q (want amd64 or arm64)", arch)
		}
		ver, err := parseVersion(version)
		if err != nil {
			return nil, err
		}
		frames, err := loadFrames(icons)
		if err != nil {
			return nil, err
		}
		section, entries := buildResourceSection(frames, ver)
		return buildCOFF(target, section, entries), nil
	default:
		return nil, fmt.Errorf("unknown format %q (want syso or ico)", format)
	}
}

// usage reports a usage error and returns the matching exit code.
func usage(stderr io.Writer) int {
	fmt.Fprintln(stderr, "rsrc: usage error")
	fmt.Fprintln(stderr, usageText)
	return 2
}

// fail reports a runtime failure and returns the matching exit code.
func fail(stderr io.Writer, err error) int {
	fmt.Fprintln(stderr, "rsrc:", err)
	return 1
}

// finish writes the fully built output and maps the outcome to an exit
// code. When err is set the output file is not touched at all.
func finish(stderr io.Writer, out string, data []byte, err error) int {
	if err == nil && len(data) == 0 {
		err = errors.New("internal error: build produced no output")
	}
	if err == nil {
		err = os.WriteFile(out, data, 0o644)
	}
	if err != nil {
		return fail(stderr, err)
	}
	return 0
}

// parseVersion derives the numeric FILEVERSION and the prerelease flag from
// a VERSION string. Only a bare major.minor.patch counts as a release build
// and contributes its numbers; anything else (a suffix such as -rc.1,
// -3-g<sha>, -dirty, a bare sha from a shallow checkout, a v prefix,
// whitespace, an empty string) yields 0.0.0.0 with VS_FF_PRERELEASE rather
// than a guess, because a wrong number would sort wrongly in upgrade
// comparisons. The text fields always carry the input verbatim. A numeric
// component above 65535 cannot be represented and is a hard error; so is a
// non-printable or non-ASCII character, since the block is ASCII-only.
func parseVersion(s string) (fileVersion, error) {
	fv := fileVersion{text: s}
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return fv, fmt.Errorf("version %q: only printable ASCII is supported", s)
		}
	}
	base, suffix, _ := strings.Cut(s, "-")
	parts := strings.Split(base, ".")
	if len(parts) != 3 {
		return fv.withPrerelease(), nil
	}
	comps := make([]uint64, 3)
	for i, p := range parts {
		n, err := strconv.ParseUint(p, 10, 32)
		if isDigits(p) && (err != nil || n > maxVersionComponent) {
			return fv, fmt.Errorf("version %q: component %q exceeds %d", s, p, maxVersionComponent)
		}
		if err != nil {
			return fv.withPrerelease(), nil
		}
		comps[i] = n
	}
	fv.ms = uint32(comps[0])<<16 | uint32(comps[1])
	fv.ls = uint32(comps[2]) << 16
	if suffix != "" {
		fv.prerelease = true
	}
	return fv, nil
}

// withPrerelease marks fv as a non-release version (numeric 0.0.0.0).
func (fv fileVersion) withPrerelease() fileVersion {
	fv.ms, fv.ls, fv.prerelease = 0, 0, true
	return fv
}

// isDigits reports whether s is non-empty and consists of ASCII digits only.
func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// loadFrames reads civ-<N>.png for every required size from dir. A missing
// size, an undecodable PNG, or a frame whose decoded dimensions disagree
// with its file name is an error: Windows selects icon frames by declared
// size, so a mislabeled frame would render stretched or clipped.
func loadFrames(dir string) ([]frame, error) {
	frames := make([]frame, 0, len(frameSizes))
	for _, size := range frameSizes {
		name := fmt.Sprintf("civ-%d.png", size)
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("icon frame %s: %w", name, err)
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			return nil, fmt.Errorf("icon frame %s: %w", name, err)
		}
		if b := img.Bounds(); b.Dx() != size || b.Dy() != size {
			return nil, fmt.Errorf("icon frame %s: decoded as %dx%d, want %dx%d", name, b.Dx(), b.Dy(), size, size)
		}
		if size == pngFrameSize {
			frames = append(frames, frame{size, raw})
			continue
		}
		frames = append(frames, frame{size, encodeDIB(asNRGBA(img))})
	}
	return frames, nil
}

// asNRGBA returns img as straight (non-premultiplied) RGBA without touching
// pixel values. An *image.NRGBA -- the type image/png yields for 8-bit RGBA
// files, i.e. every committed frame -- is returned as is, so a
// semi-transparent pixel round-trips exactly; only other source types are
// converted pixel by pixel through color.NRGBAModel.
func asNRGBA(img image.Image) *image.NRGBA {
	if src, ok := img.(*image.NRGBA); ok {
		return src
	}
	b := img.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			dst.Set(x-b.Min.X, y-b.Min.Y, color.NRGBAModel.Convert(img.At(x, y)))
		}
	}
	return dst
}

// encodeDIB writes img as a 32-bit icon DIB: BITMAPINFOHEADER, then BGRA
// rows bottom-up, then the 1-bpp AND mask. biHeight counts both images (2h)
// and the mask rows are padded to 32 bits; the mask is all zeros because the
// alpha channel already carries transparency (a set mask bit would force a
// pixel transparent regardless of alpha).
func encodeDIB(img *image.NRGBA) []byte {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	maskRow := (w + 31) / 32 * 4
	maskLen := maskRow * h
	buf := make([]byte, 40+w*h*4+maskLen)
	le := binary.LittleEndian
	le.PutUint32(buf[0:], 40)                     // biSize
	le.PutUint32(buf[4:], uint32(w))              // biWidth
	le.PutUint32(buf[8:], uint32(2*h))            // biHeight (XOR + AND)
	le.PutUint16(buf[12:], 1)                     // biPlanes
	le.PutUint16(buf[14:], 32)                    // biBitCount
	le.PutUint32(buf[20:], uint32(w*h*4+maskLen)) // biSizeImage (XOR + AND)
	i := 40
	for y := h - 1; y >= 0; y-- {
		for x := 0; x < w; x++ {
			p := img.PixOffset(x, y)
			buf[i], buf[i+1], buf[i+2], buf[i+3] = img.Pix[p+2], img.Pix[p+1], img.Pix[p], img.Pix[p+3]
			i += 4
		}
	}
	return buf
}

// iconEntryHeader writes the 12 leading bytes shared by ICONDIRENTRY (.ico)
// and GRPICONDIRENTRY (RT_GROUP_ICON): dimensions, planes, bit depth and
// payload size. The caller appends its locator (4-byte dwImageOffset or
// 2-byte nID). A 256px edge is encoded as 0, the format's convention.
func iconEntryHeader(entry []byte, size, bytesInRes int) {
	dim := byte(0)
	if size < 256 {
		dim = byte(size)
	}
	entry[0] = dim // bWidth
	entry[1] = dim // bHeight
	// entry[2] bColorCount and entry[3] bReserved stay 0
	binary.LittleEndian.PutUint16(entry[4:], 1)  // wPlanes
	binary.LittleEndian.PutUint16(entry[6:], 32) // wBitCount
	binary.LittleEndian.PutUint32(entry[8:], uint32(bytesInRes))
}

// buildICO assembles a standalone .ico: ICONDIR, one ICONDIRENTRY per frame
// (ascending size), then the payloads in the same order.
func buildICO(frames []frame) []byte {
	buf := make([]byte, 0, 6+16*len(frames)+totalLen(frames))
	le := binary.LittleEndian
	buf = le.AppendUint16(buf, 0) // reserved
	buf = le.AppendUint16(buf, 1) // type: icon
	buf = le.AppendUint16(buf, uint16(len(frames)))
	offset := 6 + 16*len(frames)
	for _, f := range frames {
		var entry [16]byte
		iconEntryHeader(entry[:], f.size, len(f.data))
		le.PutUint32(entry[12:], uint32(offset))
		buf = append(buf, entry[:]...)
		offset += len(f.data)
	}
	for _, f := range frames {
		buf = append(buf, f.data...)
	}
	return buf
}

// buildGroupIcon writes GRPICONDIR: the icon directory Windows keeps in
// RT_GROUP_ICON, whose entries point at RT_ICON ids instead of offsets.
func buildGroupIcon(frames []frame) []byte {
	buf := make([]byte, 0, 6+14*len(frames))
	le := binary.LittleEndian
	buf = le.AppendUint16(buf, 0) // reserved
	buf = le.AppendUint16(buf, 1) // type: icon
	buf = le.AppendUint16(buf, uint16(len(frames)))
	for i, f := range frames {
		var entry [14]byte
		iconEntryHeader(entry[:], f.size, len(f.data))
		le.PutUint16(entry[12:], uint16(i+1)) // nID: 1-based RT_ICON id
		buf = append(buf, entry[:]...)
	}
	return buf
}

// totalLen sums the payload sizes of all frames.
func totalLen(frames []frame) int {
	n := 0
	for _, f := range frames {
		n += len(f.data)
	}
	return n
}

// resource layout constants: IMAGE_RESOURCE_DIRECTORY is 16 bytes followed
// by 8-byte entries; IMAGE_RESOURCE_DATA_ENTRY is 16 bytes.
const (
	resDirLen       = 16
	resEntryLen     = 8
	resDataEntryLen = 16
	// subdirFlag in OffsetToData marks a directory instead of a data entry.
	subdirFlag = 1 << 31
)

// buildResourceSection lays out the .rsrc section as Windows expects it:
// root -> types [3, 14, 16] ascending (the loader binary-searches on id),
// RT_ICON with one leaf per frame (ids 1..N ascending), RT_GROUP_ICON and
// RT_VERSION each under id 1 -> language 0x409. Directories and data
// entries come first -- each a multiple of 4 bytes, hence aligned -- and
// the data blobs follow. Every offset is relative to the section start and
// every timestamp is zero, so identical frames and version always yield
// identical bytes (the reproducible-build contract).
func buildResourceSection(frames []frame, ver fileVersion) (section []byte, dataEntries []int) {
	n := len(frames)
	group := buildGroupIcon(frames)
	version := buildVersionInfo(ver)

	// Fixed layout, so every node's offset is known before serialization.
	dirLen := func(entries int) int { return resDirLen + resEntryLen*entries }
	root := 0
	iconDir := root + dirLen(3)
	groupDir := iconDir + dirLen(n)
	groupLang := groupDir + dirLen(1)
	verDir := groupLang + dirLen(1)
	verLang := verDir + dirLen(1)
	entries := verLang + dirLen(1)
	groupEntry := entries + resDataEntryLen*n
	verEntry := groupEntry + resDataEntryLen
	iconData := entries + resDataEntryLen*(n+2)
	groupData := iconData + totalLen(frames)
	verData := groupData + len(group)

	buf := make([]byte, 0, verData+len(version))
	// Root: the three resource types.
	buf = appendDir(buf, 3)
	buf = appendSubdir(buf, rtIcon, iconDir)
	buf = appendSubdir(buf, rtGroupIcon, groupDir)
	buf = appendSubdir(buf, rtVersion, verDir)
	// RT_ICON: one leaf per frame image, ids ascending.
	buf = appendDir(buf, n)
	for i := range frames {
		buf = appendLeaf(buf, uint32(i+1), entries+resDataEntryLen*i)
	}
	// RT_GROUP_ICON id 1 -> language 0x409 -> leaf.
	buf = appendDir(buf, 1)
	buf = appendSubdir(buf, 1, groupLang)
	buf = appendDir(buf, 1)
	buf = appendLeaf(buf, langEnUS, groupEntry)
	// RT_VERSION id 1 -> language 0x409 -> leaf.
	buf = appendDir(buf, 1)
	buf = appendSubdir(buf, 1, verLang)
	buf = appendDir(buf, 1)
	buf = appendLeaf(buf, langEnUS, verEntry)
	// Data entries. Their offsets are returned so the COFF writer can place
	// a relocation on every OffsetToData field.
	dataOff := iconData
	for _, f := range frames {
		dataEntries = append(dataEntries, len(buf))
		buf = appendDataEntry(buf, dataOff, len(f.data))
		dataOff += len(f.data)
	}
	dataEntries = append(dataEntries, len(buf))
	buf = appendDataEntry(buf, groupData, len(group))
	dataEntries = append(dataEntries, len(buf))
	buf = appendDataEntry(buf, verData, len(version))
	if len(buf) != iconData {
		panic("rsrc: .rsrc header layout mismatch")
	}
	// Data blobs: icons back to back, then the group directory, then
	// VS_VERSIONINFO. Nothing follows the last blob, so no trailing padding.
	for _, f := range frames {
		buf = append(buf, f.data...)
	}
	buf = append(buf, group...)
	return append(buf, version...), dataEntries
}

// appendDir appends an IMAGE_RESOURCE_DIRECTORY header for idCount entries;
// named entries and all header fields (characteristics, timestamp,
// versions) are zero.
func appendDir(buf []byte, idCount int) []byte {
	le := binary.LittleEndian
	buf = le.AppendUint32(buf, 0) // Characteristics
	buf = le.AppendUint32(buf, 0) // TimeStamp: nothing from the clock
	buf = le.AppendUint16(buf, 0) // MajorVersion
	buf = le.AppendUint16(buf, 0) // MinorVersion
	buf = le.AppendUint16(buf, 0) // NumberOfNamedEntries
	return le.AppendUint16(buf, uint16(idCount))
}

// appendSubdir appends a directory entry whose target is a subdirectory at
// offset dirOff (bit 31 of OffsetToData is the subdirectory marker).
func appendSubdir(buf []byte, id uint32, dirOff int) []byte {
	return appendDirEntry(buf, id, uint32(dirOff)|subdirFlag)
}

// appendLeaf appends a directory entry whose target is an IMAGE_RESOURCE_
// DATA_ENTRY at entryOff.
func appendLeaf(buf []byte, id uint32, entryOff int) []byte {
	return appendDirEntry(buf, id, uint32(entryOff))
}

// appendDirEntry appends an IMAGE_RESOURCE_DIRECTORY_ENTRY: the id with the
// high bit clear (numeric, not named) and the target offset.
func appendDirEntry(buf []byte, id, target uint32) []byte {
	le := binary.LittleEndian
	buf = le.AppendUint32(buf, id)
	return le.AppendUint32(buf, target)
}

// appendDataEntry appends an IMAGE_RESOURCE_DATA_ENTRY: the data offset is
// relative to the section start; code page and reserved are zero.
func appendDataEntry(buf []byte, dataOff, size int) []byte {
	le := binary.LittleEndian
	buf = le.AppendUint32(buf, uint32(dataOff))
	buf = le.AppendUint32(buf, uint32(size))
	buf = le.AppendUint32(buf, 0)  // CodePage
	return le.AppendUint32(buf, 0) // Reserved
}

// buildVersionInfo writes the VS_VERSIONINFO tree: the root node with
// VS_FIXEDFILEINFO, a StringFileInfo holding one en-US string table, and a
// VarFileInfo declaring the Translation (language 0x0409, code page 1200).
// All strings are ASCII; they are stored as UTF-16LE as the format requires.
func buildVersionInfo(ver fileVersion) []byte {
	// VS_FIXEDFILEINFO (52 bytes).
	le := binary.LittleEndian
	fixed := make([]byte, 52)
	le.PutUint32(fixed[0:], 0xFEEF04BD)   // dwSignature
	le.PutUint32(fixed[4:], 0x00010000)   // dwStrucVersion
	le.PutUint32(fixed[8:], ver.ms)       // dwFileVersionMS
	le.PutUint32(fixed[12:], ver.ls)      // dwFileVersionLS
	le.PutUint32(fixed[16:], ver.ms)      // dwProductVersionMS
	le.PutUint32(fixed[20:], ver.ls)      // dwProductVersionLS
	le.PutUint32(fixed[24:], 0x3F)        // dwFileFlagsMask
	le.PutUint32(fixed[28:], ver.flags()) // dwFileFlags
	le.PutUint32(fixed[32:], 0x40004)     // dwFileOS: VOS_NT_WINDOWS32
	le.PutUint32(fixed[36:], 1)           // dwFileType: VFT_APP
	// dwFileSubtype, dwFileDateMS, dwFileDateLS stay 0.

	// StringTable "040904b0" = language 0x0409, code page 1200 (0x04B0).
	var table []byte
	for _, kv := range [][2]string{
		{"FileDescription", fileDescription},
		{"FileVersion", ver.text},
		{"ProductVersion", ver.text},
		{"ProductName", productName},
		{"CompanyName", companyName},
		{"LegalCopyright", legalCopyright},
		{"InternalName", internalName},
		{"OriginalFilename", originalName},
	} {
		table = appendChild(table, stringNode(kv[0], kv[1]))
	}

	root := binaryNode("VS_VERSION_INFO", len(fixed), fixed)
	root = appendChild(root, textNode("StringFileInfo", textNode("040904b0", table)))
	// Var "Translation": its value is binary, so wValueLength counts bytes.
	translation := make([]byte, 4)
	le.PutUint16(translation[0:], langEnUS)
	le.PutUint16(translation[2:], codePageUCS)
	root = appendChild(root, textNode("VarFileInfo", binaryNode("Translation", 4, translation)))
	setLength(root)
	return root
}

// flags returns dwFileFlags: VS_FF_PRERELEASE (0x2) for a non-release
// build, 0 otherwise.
func (fv fileVersion) flags() uint32 {
	if fv.prerelease {
		return 0x2
	}
	return 0
}

// nodeHeader writes the fields every version node starts with -- wLength
// (a placeholder, patched once the node is complete), wValueLength, wType --
// followed by szKey as UTF-16LE with its terminator and padding to a 4-byte
// boundary. key must be ASCII.
func nodeHeader(valueLen int, typ uint16, key string) []byte {
	le := binary.LittleEndian
	buf := make([]byte, 0, 6+2*(len(key)+1)+3)
	buf = le.AppendUint16(buf, 0) // wLength, patched by setLength
	buf = le.AppendUint16(buf, uint16(valueLen))
	buf = le.AppendUint16(buf, typ)
	for i := 0; i < len(key); i++ {
		buf = le.AppendUint16(buf, uint16(key[i]))
	}
	buf = le.AppendUint16(buf, 0) // szKey terminator
	return pad4(buf)
}

// setLength patches wLength to the node's total byte count.
func setLength(node []byte) {
	binary.LittleEndian.PutUint16(node[0:], uint16(len(node)))
}

// binaryNode writes a node whose value is raw bytes (wType 0): wValueLength
// counts bytes. Used for the root (VS_FIXEDFILEINFO) and for Var.
func binaryNode(key string, valueLen int, value []byte) []byte {
	node := append(nodeHeader(valueLen, 0, key), value...)
	setLength(node)
	return node
}

// stringNode writes a String struct: wType 1 and wValueLength counting the
// value's UTF-16 code units including the terminator. The node is padded to
// a 4-byte boundary and the padding is included in wLength (the resource
// compiler's convention), so consecutive strings in a table tile it exactly.
func stringNode(key, value string) []byte {
	node := nodeHeader(len(value)+1, 1, key)
	le := binary.LittleEndian
	for i := 0; i < len(value); i++ {
		node = le.AppendUint16(node, uint16(value[i]))
	}
	node = le.AppendUint16(node, 0)
	node = pad4(node)
	setLength(node)
	return node
}

// textNode writes a container node (StringFileInfo, StringTable,
// VarFileInfo) holding text-typed children: wType 1, no value of its own.
// children is the already serialized child sequence.
func textNode(key string, children []byte) []byte {
	parent := appendChild(nodeHeader(0, 1, key), children)
	setLength(parent)
	return parent
}

// appendChild appends child to parent on a 4-byte boundary. It does not
// touch the parent's wLength: the caller seals the node with setLength once
// every child is in (children built here start at offset 0 and the resource
// node itself starts aligned, so every node lands 4-byte aligned).
func appendChild(parent, child []byte) []byte {
	parent = pad4(parent)
	return append(parent, child...)
}

// pad4 appends zero bytes until len(b) is a multiple of 4.
func pad4(b []byte) []byte {
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

// buildCOFF wraps the .rsrc section into a COFF object in the shape windres
// emits -- the shape the Go linker relocates. One static section symbol and
// an IMAGE_REL_<arch>_ADDR32NB relocation on every data entry's OffsetToData
// field make the linker add the section RVA there, which is what Windows
// expects in the final PE. (An object without symbol table and relocations
// is accepted by the linker too, but the offsets are then copied verbatim
// and point into the PE header.) TimeDateStamp is 0, so the object never
// depends on the clock; file layout is header, section, relocations, symbol
// table, empty string table -- and nothing after it.
func buildCOFF(target coffTarget, section []byte, dataEntries []int) []byte {
	le := binary.LittleEndian
	symbolTable := coffHeaderSize + len(section) + coffRelocSize*len(dataEntries)
	buf := make([]byte, 0, symbolTable+coffSymbolSize+4)
	// COFF header (20 bytes).
	buf = le.AppendUint16(buf, target.machine)
	buf = le.AppendUint16(buf, 1)                   // NumberOfSections
	buf = le.AppendUint32(buf, 0)                   // TimeDateStamp
	buf = le.AppendUint32(buf, uint32(symbolTable)) // PointerToSymbolTable
	buf = le.AppendUint32(buf, 1)                   // NumberOfSymbols
	buf = le.AppendUint16(buf, 0)                   // SizeOfOptionalHeader
	buf = le.AppendUint16(buf, 0x0004)              // Characteristics
	// Section header (40 bytes).
	var hdr [40]byte
	copy(hdr[0:8], ".rsrc")
	le.PutUint32(hdr[16:], uint32(len(section)))                // SizeOfRawData
	le.PutUint32(hdr[20:], coffHeaderSize)                      // PointerToRawData
	le.PutUint32(hdr[24:], uint32(coffHeaderSize+len(section))) // PointerToRelocations
	le.PutUint16(hdr[32:], uint16(len(dataEntries)))            // NumberOfRelocations
	le.PutUint32(hdr[36:], 0x40300040)                          // INITIALIZED_DATA | DISCARDABLE | READ | ALIGN4BYTES
	buf = append(buf, hdr[:]...)
	// Section data.
	buf = append(buf, section...)
	// Relocations: VirtualAddress is the patched field's offset inside the
	// section; the symbol index refers to the symbol table (0 = the section).
	for _, entry := range dataEntries {
		buf = le.AppendUint32(buf, uint32(entry)) // VirtualAddress
		buf = le.AppendUint32(buf, 0)             // SymbolTableIndex
		buf = le.AppendUint16(buf, target.reloc)  // Type
	}
	// Symbol table: the section symbol (IMAGE_SYM_CLASS_STATIC, no auxiliary
	// record), followed by the 4-byte empty string table.
	var sym [coffSymbolSize]byte
	copy(sym[0:8], ".rsrc")
	le.PutUint16(sym[12:], 1) // SectionNumber: the one and only section
	sym[16] = 3               // StorageClass: IMAGE_SYM_CLASS_STATIC
	sym[17] = 0               // NumberOfAuxSymbols
	buf = append(buf, sym[:]...)
	return le.AppendUint32(buf, 4) // string table size in bytes (itself only)
}
