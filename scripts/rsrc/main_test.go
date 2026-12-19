package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

// frameName is the file name the generator expects for a frame size.
func frameName(size int) string {
	return fmt.Sprintf("civ-%d.png", size)
}

// writeTestFrames materializes one synthetic civ-<N>.png per required size
// under dir. paint fills each frame's pixels; override, when non-nil, may
// return bytes that replace the encoded PNG for that size (corrupt data, a
// differently sized image), which is how the failure cases are built.
func writeTestFrames(t *testing.T, dir string, paint func(size int, img *image.NRGBA), override func(size int, raw []byte) []byte) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create fixture dir: %v", err)
	}
	for _, size := range frameSizes {
		img := image.NewNRGBA(image.Rect(0, 0, size, size))
		if paint != nil {
			paint(size, img)
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatalf("encode fixture frame %d: %v", size, err)
		}
		raw := buf.Bytes()
		if override != nil {
			raw = override(size, raw)
		}
		if err := os.WriteFile(filepath.Join(dir, frameName(size)), raw, 0o644); err != nil {
			t.Fatalf("write fixture frame %d: %v", size, err)
		}
	}
}

// fixturePaint paints a distinctive pattern: the top-left pixel is
// semi-transparent orange, the top-right pixel fully transparent, and every
// other pixel opaque blue with the frame size as its green component.
func fixturePaint(size int, img *image.NRGBA) {
	for i := 0; i+3 < len(img.Pix); i += 4 {
		img.Pix[i+0], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 0x10, byte(size), 0xF0, 0xFF
	}
	img.SetNRGBA(0, 0, color.NRGBA{R: 0xFF, G: 0x80, B: 0x40, A: 0x80})
	img.SetNRGBA(size-1, 0, color.NRGBA{R: 0xEE, G: 0xEE, B: 0xEE, A: 0x00})
}

// assetDir is the committed icon directory, relative to this package
// (scripts/rsrc).
const assetDir = "../../assets/icon"

func TestParseVersion(t *testing.T) {
	tests := []struct {
		in         string
		ms, ls     uint32
		prerelease bool
		wantErr    bool
	}{
		// Design D3 rows.
		{"0.8.0", 0x00000008, 0x00000000, false, false},
		{"1.22.333", 0x00010016, 0x014D0000, false, false},
		{"0.8.0-rc.1", 0x00000008, 0x00000000, true, false},
		{"0.7.0-3-gabc1234", 0x00000007, 0x00000000, true, false},
		{"0.8.0-dirty", 0x00000008, 0x00000000, true, false},
		{"f1c3d7e", 0, 0, true, false},
		{"65535.65535.65535", 0xFFFFFFFF, 0xFFFF0000, false, false},
		{"0.8.0-", 0x00000008, 0, false, false},
		// Non-semver input maps to 0.0.0.0 + VS_FF_PRERELEASE instead of a guess.
		{"", 0, 0, true, false},
		{"   ", 0, 0, true, false},
		{" 0.8.0", 0, 0, true, false},
		{"0.8.0 ", 0, 0, true, false},
		{"v0.8.0", 0, 0, true, false},
		{"1.2", 0, 0, true, false},
		{"1.2.3.4", 0, 0, true, false},
		{"a.b.c", 0, 0, true, false},
		{"0.8.x", 0, 0, true, false},
		{"+0.8.0", 0, 0, true, false},
		{"0..0", 0, 0, true, false},
		// A component that cannot be represented is a hard error, never a
		// silently wrong number.
		{"70000.0.0", 0, 0, false, true},
		{"0.65536.0", 0, 0, false, true},
		{"1.2.99999-rc.1", 0, 0, false, true},
		{"99999999999999999999.0.0", 0, 0, false, true},
		// The block is ASCII-only.
		{"0.8.0-\u00e9", 0, 0, false, true},
		{"0.8.0\t", 0, 0, false, true},
		{"0.8.0\n", 0, 0, false, true},
	}
	for _, tt := range tests {
		fv, err := parseVersion(tt.in)
		if tt.wantErr {
			if err == nil {
				t.Errorf("parseVersion(%q) = %+v, want error", tt.in, fv)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseVersion(%q): %v", tt.in, err)
			continue
		}
		if fv.ms != tt.ms || fv.ls != tt.ls || fv.prerelease != tt.prerelease {
			t.Errorf("parseVersion(%q) = %08x %08x prerelease=%v, want %08x %08x %v",
				tt.in, fv.ms, fv.ls, fv.prerelease, tt.ms, tt.ls, tt.prerelease)
		}
		if fv.text != tt.in {
			t.Errorf("parseVersion(%q).text = %q, want the input verbatim", tt.in, fv.text)
		}
	}
}

func TestEncodeDIB_TinyImage(t *testing.T) {
	// 2x2: top row (y=0) semi-transparent + transparent, bottom row opaque.
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(0, 0, color.NRGBA{R: 0x11, G: 0x22, B: 0x33, A: 0x80})
	img.SetNRGBA(1, 0, color.NRGBA{R: 0xAA, G: 0xBB, B: 0xCC, A: 0x00})
	img.SetNRGBA(0, 1, color.NRGBA{R: 0x44, G: 0x55, B: 0x66, A: 0xFF})
	img.SetNRGBA(1, 1, color.NRGBA{R: 0x77, G: 0x88, B: 0x99, A: 0xFF})
	dib := encodeDIB(img)

	// 40-byte header + 2 rows x 2 px x 4 bytes + AND mask: 2 px wide pads
	// to one 4-byte row, so 2 rows x 4 bytes.
	const wantLen = 40 + 2*2*4 + 2*4
	if len(dib) != wantLen {
		t.Fatalf("DIB length = %d, want %d", len(dib), wantLen)
	}
	le := binary.LittleEndian
	wantHeader := map[int]uint32{0: 40, 4: 2, 8: 4, 16: 0, 20: 2*2*4 + 2*4, 24: 0, 28: 0, 32: 0, 36: 0}
	for off, want := range wantHeader {
		if got := le.Uint32(dib[off:]); got != want {
			t.Errorf("header u32 at %d = %#x, want %#x", off, got, want)
		}
	}
	if got := le.Uint16(dib[12:]); got != 1 {
		t.Errorf("biPlanes = %d, want 1", got)
	}
	if got := le.Uint16(dib[14:]); got != 32 {
		t.Errorf("biBitCount = %d, want 32", got)
	}
	// biHeight is 2h because it counts the XOR and the AND image.
	if got := le.Uint32(dib[8:]); got != 4 {
		t.Errorf("biHeight = %d, want 4", got)
	}
	// Pixel rows bottom-up, each pixel BGRA with straight (not premultiplied) alpha.
	wantPixels := []byte{
		0x66, 0x55, 0x44, 0xFF, // (0,1)
		0x99, 0x88, 0x77, 0xFF, // (1,1)
		0x33, 0x22, 0x11, 0x80, // (0,0)
		0xCC, 0xBB, 0xAA, 0x00, // (1,0)
	}
	if !bytes.Equal(dib[40:56], wantPixels) {
		t.Errorf("XOR rows = % x, want % x", dib[40:56], wantPixels)
	}
	if mask := dib[56:]; !bytes.Equal(mask, make([]byte, 8)) {
		t.Errorf("AND mask = % x, want 8 zero bytes", mask)
	}
}

func TestLoadFrames_PayloadsAndPixelRoundTrip(t *testing.T) {
	dir := t.TempDir()
	writeTestFrames(t, dir, fixturePaint, nil)
	frames, err := loadFrames(dir)
	if err != nil {
		t.Fatalf("loadFrames: %v", err)
	}
	if len(frames) != len(frameSizes) {
		t.Fatalf("got %d frames, want %d", len(frames), len(frameSizes))
	}
	for i, f := range frames {
		if f.size != frameSizes[i] {
			t.Fatalf("frame %d has size %d, want %d (ascending order)", i, f.size, frameSizes[i])
		}
		if f.size == pngFrameSize {
			raw, err := os.ReadFile(filepath.Join(dir, frameName(f.size)))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(f.data, raw) {
				t.Errorf("%dpx frame is not the PNG bytes verbatim", f.size)
			}
			continue
		}
		maskRow := (f.size + 31) / 32 * 4
		if want := 40 + f.size*f.size*4 + maskRow*f.size; len(f.data) != want {
			t.Errorf("%dpx DIB length = %d, want %d", f.size, len(f.data), want)
		}
	}

	// An *image.NRGBA source must survive untouched: the top-left pixel
	// (R=FF G=80 B=40 A=80) sits in the last XOR row of the 16px DIB.
	f16 := frames[0].data
	p := 40 + 15*16*4
	if got := binary.LittleEndian.Uint32(f16[p:]); got != 0x80FF8040 {
		t.Errorf("semi-transparent pixel = %08x (BGRA), want 80FF8040", got)
	}
	// The fully transparent top-right pixel keeps its color under zero alpha.
	p = 40 + 15*16*4 + 15*4
	if got := binary.LittleEndian.Uint32(f16[p:]); got != 0x00EEEEEE {
		t.Errorf("transparent pixel = %08x (BGRA), want 00EEEEEE", got)
	}
}

func TestAsNRGBA_ConvertsOtherSourcesWithoutPremultiplying(t *testing.T) {
	// A *image.RGBA holds premultiplied values; the straight conversion of
	// (R=FF, G=00, B=00, A=80) must give back the original components.
	src := image.NewRGBA(image.Rect(0, 0, 1, 1))
	src.SetRGBA(0, 0, color.RGBA{R: 0x80, G: 0, B: 0, A: 0x80})
	dst := asNRGBA(src)
	got := dst.NRGBAAt(0, 0)
	if got.R != 0xFF || got.A != 0x80 {
		t.Errorf("converted pixel = %+v, want R=FF A=80", got)
	}
}

func TestBuildICO_DirectoryOrderAndOffsets(t *testing.T) {
	dir := t.TempDir()
	writeTestFrames(t, dir, fixturePaint, nil)
	frames, err := loadFrames(dir)
	if err != nil {
		t.Fatalf("loadFrames: %v", err)
	}
	ico := buildICO(frames)
	le := binary.LittleEndian
	if le.Uint16(ico[0:]) != 0 || le.Uint16(ico[2:]) != 1 {
		t.Errorf("ICONDIR reserved/type = %d/%d, want 0/1", le.Uint16(ico[0:]), le.Uint16(ico[2:]))
	}
	if got := int(le.Uint16(ico[4:])); got != len(frames) {
		t.Fatalf("count = %d, want %d", got, len(frames))
	}
	if len(ico) != 6+16*len(frames)+totalLen(frames) {
		t.Errorf("length = %d, want %d", len(ico), 6+16*len(frames)+totalLen(frames))
	}
	offset := 6 + 16*len(frames)
	for i, f := range frames {
		e := ico[6+16*i:]
		dim := byte(f.size)
		if f.size >= 256 {
			dim = 0
		}
		if e[0] != dim || e[1] != dim || e[2] != 0 || e[3] != 0 {
			t.Errorf("entry %d dims = %d/%d, want %d/%d", i, e[0], e[1], dim, dim)
		}
		if le.Uint16(e[4:]) != 1 || le.Uint16(e[6:]) != 32 {
			t.Errorf("entry %d planes/bitcount = %d/%d, want 1/32", i, le.Uint16(e[4:]), le.Uint16(e[6:]))
		}
		if int(le.Uint32(e[8:])) != len(f.data) {
			t.Errorf("entry %d bytesInRes = %d, want %d", i, le.Uint32(e[8:]), len(f.data))
		}
		if int(le.Uint32(e[12:])) != offset {
			t.Errorf("entry %d offset = %d, want %d", i, le.Uint32(e[12:]), offset)
		}
		offset += len(f.data)
	}
	// The 256px entry is the committed PNG verbatim.
	raw, _ := os.ReadFile(filepath.Join(dir, frameName(256)))
	if !bytes.Contains(ico, raw) {
		t.Error("ICO does not carry the 256px PNG bytes verbatim")
	}
	if !bytes.Equal(ico, buildICO(frames)) {
		t.Error("buildICO is not deterministic")
	}
}

// resNode is one parsed IMAGE_RESOURCE_DIRECTORY_ENTRY.
type resNode struct {
	id     uint32
	subdir bool
	target uint32
}

// walkResource walks the directory tree at dirOff and reports every leaf
// (its id path and its IMAGE_RESOURCE_DATA_ENTRY) through visit. It asserts
// the structural invariants on the way: 4-byte alignment of every directory
// and data entry, offsets in bounds, ids strictly ascending.
func walkResource(t *testing.T, b []byte, dirOff int, path []uint32, visit func(path []uint32, off, size uint32)) {
	t.Helper()
	if dirOff%4 != 0 {
		t.Errorf("directory at %d is not 4-byte aligned", dirOff)
	}
	if dirOff+16 > len(b) {
		t.Fatalf("directory at %d out of bounds (len %d)", dirOff, len(b))
	}
	le := binary.LittleEndian
	if le.Uint32(b[dirOff:]) != 0 || le.Uint32(b[dirOff+4:]) != 0 {
		t.Errorf("directory at %d has nonzero characteristics/timestamp", dirOff)
	}
	if le.Uint16(b[dirOff+12:]) != 0 {
		t.Errorf("directory at %d has named entries", dirOff)
	}
	n := int(le.Uint16(b[dirOff+14:]))
	if dirOff+16+8*n > len(b) {
		t.Fatalf("directory at %d: %d entries exceed the section", dirOff, n)
	}
	prev := uint32(0)
	for i := 0; i < n; i++ {
		e := dirOff + 16 + 8*i
		id := le.Uint32(b[e:])
		target := le.Uint32(b[e+4:])
		if id&subdirFlag != 0 {
			t.Errorf("entry %d in directory %d is a named entry", i, dirOff)
		}
		if i > 0 && id <= prev {
			t.Errorf("ids not ascending in directory %d: %d after %d", dirOff, id, prev)
		}
		prev = id
		child := append(append([]uint32{}, path...), id)
		if target&subdirFlag != 0 {
			walkResource(t, b, int(target&^subdirFlag), child, visit)
			continue
		}
		entry := int(target)
		if entry%4 != 0 {
			t.Errorf("data entry for %v at %d is not 4-byte aligned", child, entry)
		}
		if entry+16 > len(b) {
			t.Fatalf("data entry for %v at %d out of bounds", child, entry)
		}
		data, size := le.Uint32(b[entry:]), le.Uint32(b[entry+4:])
		if le.Uint32(b[entry+8:]) != 0 || le.Uint32(b[entry+12:]) != 0 {
			t.Errorf("data entry for %v has nonzero code page/reserved", child)
		}
		if int64(data)+int64(size) > int64(len(b)) {
			t.Errorf("data for %v [%d:%d] out of bounds (len %d)", child, data, data+size, len(b))
		}
		visit(child, data, size)
	}
}

func TestBuildResourceSection_TreeLayout(t *testing.T) {
	dir := t.TempDir()
	writeTestFrames(t, dir, fixturePaint, nil)
	frames, err := loadFrames(dir)
	if err != nil {
		t.Fatalf("loadFrames: %v", err)
	}
	ver, err := parseVersion("0.8.0-rc.1")
	if err != nil {
		t.Fatal(err)
	}
	b, dataEntries := buildResourceSection(frames, ver)
	if len(dataEntries) != len(frames)+2 {
		t.Errorf("data entries = %d, want %d", len(dataEntries), len(frames)+2)
	}

	if b[0] != 0 || binary.LittleEndian.Uint16(b[12:]) != 0 || binary.LittleEndian.Uint16(b[14:]) != 3 {
		t.Fatalf("root directory: want 0 named / 3 id entries and a zero header")
	}
	root := []uint32{binary.LittleEndian.Uint32(b[16:]), binary.LittleEndian.Uint32(b[24:]), binary.LittleEndian.Uint32(b[32:])}
	if root[0] != rtIcon || root[1] != rtGroupIcon || root[2] != rtVersion {
		t.Errorf("root ids = %v, want [3 14 16]", root)
	}
	for _, e := range []int{20, 28, 36} {
		if binary.LittleEndian.Uint32(b[e:])&subdirFlag == 0 {
			t.Errorf("root entry at %d is not a subdirectory", e)
		}
	}

	icons, groups, versions := 0, 0, 0
	var groupData, versionData []byte
	leaf := func(path []uint32, off, size uint32) {
		switch {
		case len(path) == 2 && path[0] == rtIcon:
			icons++
			if path[1] != uint32(icons) {
				t.Errorf("RT_ICON id = %d, want %d", path[1], icons)
			}
			if int(size) != len(frames[icons-1].data) {
				t.Errorf("RT_ICON %d size = %d, want %d", path[1], size, len(frames[icons-1].data))
			}
		case len(path) == 3 && path[0] == rtGroupIcon && path[1] == 1 && path[2] == langEnUS:
			groups++
			groupData = b[off : off+size]
		case len(path) == 3 && path[0] == rtVersion && path[1] == 1 && path[2] == langEnUS:
			versions++
			versionData = b[off : off+size]
		default:
			t.Errorf("unexpected leaf %v", path)
		}
	}
	walkResource(t, b, 0, nil, leaf)
	if icons != len(frames) || groups != 1 || versions != 1 {
		t.Errorf("leaves: %d icons, %d groups, %d versions; want %d/1/1", icons, groups, versions, len(frames))
	}

	// GRPICONDIR mirrors the .ico directory, with nID instead of an offset.
	le := binary.LittleEndian
	if le.Uint16(groupData[0:]) != 0 || le.Uint16(groupData[2:]) != 1 || int(le.Uint16(groupData[4:])) != len(frames) {
		t.Errorf("GRPICONDIR header = % x", groupData[:6])
	}
	for i, f := range frames {
		e := groupData[6+14*i:]
		if int(le.Uint32(e[8:])) != len(f.data) || le.Uint16(e[12:]) != uint16(i+1) {
			t.Errorf("GRPICONDIRENTRY %d: bytes=%d id=%d", i, le.Uint32(e[8:]), le.Uint16(e[12:]))
		}
	}

	checkVersionTree(t, versionData, ver)
}

// checkVersionTree validates a VS_VERSIONINFO blob: node lengths tile the
// blob exactly, every node starts 4-byte aligned, the fixed fields and the
// string table carry the expected values.
func checkVersionTree(t *testing.T, b []byte, ver fileVersion) {
	t.Helper()
	le := binary.LittleEndian
	if got := le.Uint16(b[0:]); int(got) != len(b) {
		t.Errorf("root wLength = %d, want %d", got, len(b))
	}
	if le.Uint16(b[2:]) != 52 || le.Uint16(b[4:]) != 0 {
		t.Errorf("root wValueLength/wType = %d/%d, want 52/0", le.Uint16(b[2:]), le.Uint16(b[4:]))
	}
	if key := readKey(b, 6); key != "VS_VERSION_INFO" {
		t.Errorf("root key = %q", key)
	}
	fixed := b[40:92]
	wantFixed := map[int]uint32{
		0:  0xFEEF04BD,
		4:  0x00010000,
		8:  ver.ms,
		12: ver.ls,
		16: ver.ms,
		20: ver.ls,
		24: 0x3F,
		28: ver.flags(),
		32: 0x40004,
		36: 1,
	}
	for off, want := range wantFixed {
		if got := le.Uint32(fixed[off:]); got != want {
			t.Errorf("VS_FIXEDFILEINFO +%d = %#x, want %#x", off, got, want)
		}
	}

	// Walk the container children: each child starts where the previous
	// ended (padded to 4), and nothing extends past its parent.
	var visit func(off, end int, path string)
	visit = func(off, end int, path string) {
		for off < end {
			if off%4 != 0 {
				t.Errorf("%s: child at %d is not 4-byte aligned", path, off)
			}
			length := int(le.Uint16(b[off:]))
			if length < 6 || off+length > end {
				t.Fatalf("%s: child at %d has length %d, beyond parent end %d", path, off, length, end)
			}
			valueLen := int(le.Uint16(b[off+2:]))
			typ := le.Uint16(b[off+4:])
			key := readKey(b, off+6)
			valueStart := off + 6 + 2*(len(key)+1)
			if valueStart%4 != 0 {
				valueStart += 4 - valueStart%4
			}
			switch {
			case typ == 0: // binary leaf: fixed info or Var
				if valueStart+valueLen > off+length {
					t.Errorf("%s: value overruns its node", key)
				}
			case valueLen == 0: // container
				visit(valueStart, off+length, path+"/"+key)
			default: // String: the value must end within the node (padding may follow)
				if valueStart+2*valueLen > off+length {
					t.Errorf("%s: value overruns its node", key)
				}
			}
			off += length
		}
	}
	visit(92, int(le.Uint16(b[0:])), "")

	text := decodeUTF16(b)
	for _, want := range []string{
		"FileDescription", fileDescription,
		"FileVersion", ver.text,
		"ProductVersion", ver.text,
		"ProductName", productName,
		"CompanyName", companyName,
		"LegalCopyright", legalCopyright,
		"InternalName", internalName,
		"OriginalFilename", originalName,
		"StringFileInfo", "040904b0", "VarFileInfo", "Translation",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("VERSIONINFO lacks %q", want)
		}
	}
	// Translation value: language 0x0409, code page 1200.
	if i := bytes.Index(b, []byte("T\x00r\x00a\x00n\x00s\x00l\x00a\x00t\x00i\x00o\x00n\x00\x00\x00")); i < 0 {
		t.Error("VERSIONINFO lacks the Var node")
	} else {
		value := b[i+26:] // i is the key start: 24 bytes, then padded to a 4-byte boundary
		if !bytes.Equal(value[:4], []byte{0x09, 0x04, 0xB0, 0x04}) {
			t.Errorf("Translation = % x, want 09 04 b0 04", value[:4])
		}
	}
}

// readKey reads the zero-terminated UTF-16LE key starting at off.
func readKey(b []byte, off int) string {
	var units []uint16
	for off+1 < len(b) {
		u := binary.LittleEndian.Uint16(b[off:])
		off += 2
		if u == 0 {
			break
		}
		units = append(units, u)
	}
	return string(utf16.Decode(units))
}

// decodeUTF16 renders the UTF-16LE text runs in b as ASCII (other units
// become NUL separators) so keys and values can be found by substring.
func decodeUTF16(b []byte) string {
	var sb strings.Builder
	for i := 0; i+1 < len(b); i += 2 {
		if u := binary.LittleEndian.Uint16(b[i:]); u >= 0x20 && u < 0x7f {
			sb.WriteByte(byte(u))
		} else {
			sb.WriteByte(0)
		}
	}
	return sb.String()
}

func TestBuildCOFF_HeaderFieldsAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	writeTestFrames(t, dir, fixturePaint, nil)
	frames, err := loadFrames(dir)
	if err != nil {
		t.Fatalf("loadFrames: %v", err)
	}
	ver, _ := parseVersion("0.8.0")
	section, dataEntries := buildResourceSection(frames, ver)
	le := binary.LittleEndian

	for _, tt := range []struct {
		arch    string
		machine uint16
		reloc   uint16
	}{{"amd64", machineAmd64, relocAddr32NBAmd64}, {"arm64", machineArm64, relocAddr32NBArm64}} {
		obj := buildCOFF(coffTarget{tt.machine, tt.reloc}, section, dataEntries)
		// header + section + one relocation per data entry + one symbol + the
		// 4-byte empty string table, and nothing after it.
		wantLen := coffHeaderSize + len(section) + coffRelocSize*len(dataEntries) + coffSymbolSize + 4
		if len(obj) != wantLen {
			t.Errorf("%s: file length = %d, want %d (no trailing bytes)", tt.arch, len(obj), wantLen)
		}
		if got := le.Uint16(obj[0:]); got != tt.machine {
			t.Errorf("%s: Machine = %#x, want %#x", tt.arch, got, tt.machine)
		}
		if got := le.Uint16(obj[2:]); got != 1 {
			t.Errorf("%s: NumberOfSections = %d, want 1", tt.arch, got)
		}
		if got := le.Uint32(obj[4:]); got != 0 {
			t.Errorf("%s: TimeDateStamp = %#x, want 0", tt.arch, got)
		}
		if got := le.Uint32(obj[8:]); got != uint32(coffHeaderSize+len(section)+coffRelocSize*len(dataEntries)) {
			t.Errorf("%s: PointerToSymbolTable = %#x", tt.arch, got)
		}
		if got := le.Uint32(obj[12:]); got != 1 {
			t.Errorf("%s: NumberOfSymbols = %d, want 1", tt.arch, got)
		}
		if got := le.Uint16(obj[16:]); got != 0 {
			t.Errorf("%s: SizeOfOptionalHeader = %d, want 0", tt.arch, got)
		}
		if got := le.Uint16(obj[18:]); got != 0x0004 {
			t.Errorf("%s: Characteristics = %#x, want 0x0004", tt.arch, got)
		}
		// Section header at offset 20.
		if got := string(obj[20:28]); got != ".rsrc\x00\x00\x00" {
			t.Errorf("%s: section name = %q", tt.arch, got)
		}
		if got := le.Uint32(obj[28:]); got != 0 {
			t.Errorf("%s: VirtualSize = %d, want 0", tt.arch, got)
		}
		if got := le.Uint32(obj[32:]); got != 0 {
			t.Errorf("%s: VirtualAddress = %d, want 0", tt.arch, got)
		}
		if got := le.Uint32(obj[36:]); got != uint32(len(section)) {
			t.Errorf("%s: SizeOfRawData = %d, want %d", tt.arch, got, len(section))
		}
		if got := le.Uint32(obj[40:]); got != coffHeaderSize {
			t.Errorf("%s: PointerToRawData = %d, want %d", tt.arch, got, coffHeaderSize)
		}
		if got := le.Uint32(obj[44:]); got != uint32(coffHeaderSize+len(section)) {
			t.Errorf("%s: PointerToRelocations = %#x", tt.arch, got)
		}
		if got := le.Uint32(obj[48:]); got != 0 {
			t.Errorf("%s: PointerToLinenumbers = %d, want 0", tt.arch, got)
		}
		if got := le.Uint16(obj[52:]); got != uint16(len(dataEntries)) {
			t.Errorf("%s: NumberOfRelocations = %d, want %d", tt.arch, got, len(dataEntries))
		}
		if got := le.Uint16(obj[54:]); got != 0 {
			t.Errorf("%s: NumberOfLinenumbers = %d, want 0", tt.arch, got)
		}
		if got := le.Uint32(obj[56:]); got != 0x40300040 {
			t.Errorf("%s: section Characteristics = %#x, want 0x40300040", tt.arch, got)
		}
		if !bytes.Equal(obj[coffHeaderSize:coffHeaderSize+len(section)], section) {
			t.Errorf("%s: section data does not follow the header verbatim", tt.arch)
		}
		// One relocation per data entry, each on that entry's OffsetToData
		// field, all bound to the section symbol.
		relocs := obj[coffHeaderSize+len(section):]
		for i, entry := range dataEntries {
			r := relocs[coffRelocSize*i:]
			if le.Uint32(r) != uint32(entry) || le.Uint32(r[4:]) != 0 || le.Uint16(r[8:]) != tt.reloc {
				t.Errorf("%s: relocation %d = % x, want entry %d / symbol 0 / type %#x", tt.arch, i, r[:10], entry, tt.reloc)
			}
		}
		// The symbol table: the static section symbol, then the empty string table.
		sym := obj[coffHeaderSize+len(section)+coffRelocSize*len(dataEntries):]
		if !bytes.HasPrefix(sym, []byte(".rsrc")) || le.Uint16(sym[12:]) != 1 || le.Uint16(sym[14:]) != 0 || sym[16] != 3 || sym[17] != 0 {
			t.Errorf("%s: section symbol = % x", tt.arch, sym[:coffSymbolSize])
		}
		if got := le.Uint32(sym[coffSymbolSize:]); got != 4 {
			t.Errorf("%s: string table size = %d, want 4", tt.arch, got)
		}
		// Two runs over the same input must be byte-identical.
		section2, entries2 := buildResourceSection(frames, ver)
		if !bytes.Equal(obj, buildCOFF(coffTarget{tt.machine, tt.reloc}, section2, entries2)) {
			t.Errorf("%s: two builds are not byte-identical", tt.arch)
		}
	}
}

func TestRun_ExitCodesAndOutputFile(t *testing.T) {
	tests := []struct {
		name     string
		args     func(icons, out string) []string
		prepare  func(t *testing.T, dir string) string // returns the -icons value
		wantCode int
		wantErr  string
		wantFile bool
	}{
		{name: "ico", wantCode: 0, wantFile: true,
			args:    func(icons, out string) []string { return []string{"-icons", icons, "-format", "ico", "-out", out} },
			prepare: goodFrames},
		{name: "syso amd64", wantCode: 0, wantFile: true,
			args: func(icons, out string) []string {
				return []string{"-icons", icons, "-format", "syso", "-arch", "amd64", "-version", "0.8.0", "-out", out}
			},
			prepare: goodFrames},
		{name: "syso arm64 bare sha", wantCode: 0, wantFile: true,
			args: func(icons, out string) []string {
				return []string{"-icons", icons, "-format", "syso", "-arch", "arm64", "-version", "f1c3d7e", "-out", out}
			},
			prepare: goodFrames},
		// Usage errors (exit 2).
		{name: "no args", wantCode: 2,
			args:    func(icons, out string) []string { return nil },
			prepare: goodFrames},
		{name: "missing icons", wantCode: 2,
			args:    func(icons, out string) []string { return []string{"-format", "ico", "-out", out} },
			prepare: goodFrames},
		{name: "missing format", wantCode: 2,
			args:    func(icons, out string) []string { return []string{"-icons", icons, "-out", out} },
			prepare: goodFrames},
		{name: "unknown format", wantCode: 2,
			args:    func(icons, out string) []string { return []string{"-icons", icons, "-format", "rc", "-out", out} },
			prepare: goodFrames},
		{name: "missing out", wantCode: 2,
			args:    func(icons, out string) []string { return []string{"-icons", icons, "-format", "ico"} },
			prepare: goodFrames},
		{name: "ico rejects arch", wantCode: 2,
			args: func(icons, out string) []string {
				return []string{"-icons", icons, "-format", "ico", "-arch", "amd64", "-out", out}
			},
			prepare: goodFrames},
		{name: "ico rejects version", wantCode: 2,
			args: func(icons, out string) []string {
				return []string{"-icons", icons, "-format", "ico", "-version", "0.8.0", "-out", out}
			},
			prepare: goodFrames},
		{name: "syso without arch", wantCode: 2,
			args: func(icons, out string) []string {
				return []string{"-icons", icons, "-format", "syso", "-version", "0.8.0", "-out", out}
			},
			prepare: goodFrames},
		{name: "syso without version", wantCode: 2,
			args: func(icons, out string) []string {
				return []string{"-icons", icons, "-format", "syso", "-arch", "amd64", "-out", out}
			},
			prepare: goodFrames},
		{name: "positional arg", wantCode: 2,
			args: func(icons, out string) []string {
				return []string{"-icons", icons, "-format", "ico", "-out", out, "extra"}
			},
			prepare: goodFrames},
		{name: "unknown flag", wantCode: 2,
			args: func(icons, out string) []string {
				return []string{"-icons", icons, "-format", "ico", "-out", out, "-bogus"}
			},
			prepare: goodFrames},
		// Runtime failures (exit 1).
		{name: "arch 386", wantCode: 1, wantErr: `unsupported arch "386"`,
			args: func(icons, out string) []string {
				return []string{"-icons", icons, "-format", "syso", "-arch", "386", "-version", "0.8.0", "-out", out}
			},
			prepare: goodFrames},
		{name: "arch unknown", wantCode: 1, wantErr: `unsupported arch "mips"`,
			args: func(icons, out string) []string {
				return []string{"-icons", icons, "-format", "syso", "-arch", "mips", "-version", "0.8.0", "-out", out}
			},
			prepare: goodFrames},
		{name: "arch wrong case", wantCode: 1, wantErr: "unsupported arch",
			args: func(icons, out string) []string {
				return []string{"-icons", icons, "-format", "syso", "-arch", "AMD64", "-version", "0.8.0", "-out", out}
			},
			prepare: goodFrames},
		{name: "version component overflow", wantCode: 1, wantErr: "exceeds 65535",
			args: func(icons, out string) []string {
				return []string{"-icons", icons, "-format", "syso", "-arch", "amd64", "-version", "70000.0.0", "-out", out}
			},
			prepare: goodFrames},
		{name: "version non-ascii", wantCode: 1, wantErr: "printable ASCII",
			args: func(icons, out string) []string {
				return []string{"-icons", icons, "-format", "syso", "-arch", "amd64", "-version", "0.8.0-\u00e9", "-out", out}
			},
			prepare: goodFrames},
		{name: "icons path is a file", wantCode: 1, wantErr: "civ-16.png",
			args: func(icons, out string) []string { return []string{"-icons", icons, "-format", "ico", "-out", out} },
			prepare: func(t *testing.T, dir string) string {
				p := filepath.Join(dir, "not-a-dir")
				os.WriteFile(p, []byte("x"), 0o644)
				return p
			}},
		{name: "icons dir missing", wantCode: 1, wantErr: "civ-16.png",
			args:    func(icons, out string) []string { return []string{"-icons", icons, "-format", "ico", "-out", out} },
			prepare: func(t *testing.T, dir string) string { return filepath.Join(dir, "nope") }},
		{name: "missing size", wantCode: 1, wantErr: "civ-24.png",
			args: func(icons, out string) []string { return []string{"-icons", icons, "-format", "ico", "-out", out} },
			prepare: func(t *testing.T, dir string) string {
				d := goodFrames(t, dir)
				os.Remove(filepath.Join(d, "civ-24.png"))
				return d
			}},
		{name: "wrong dimensions", wantCode: 1, wantErr: "decoded as 32x32, want 48x48",
			args: func(icons, out string) []string {
				return []string{"-icons", icons, "-format", "syso", "-arch", "amd64", "-version", "0.8.0", "-out", out}
			},
			prepare: func(t *testing.T, dir string) string {
				return writeFramesWith(t, dir, func(size int) []byte {
					if size != 48 {
						return nil
					}
					var buf bytes.Buffer
					png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 32, 32)))
					return buf.Bytes()
				})
			}},
		{name: "non-square frame", wantCode: 1, wantErr: "decoded as 64x63, want 64x64",
			args: func(icons, out string) []string { return []string{"-icons", icons, "-format", "ico", "-out", out} },
			prepare: func(t *testing.T, dir string) string {
				return writeFramesWith(t, dir, func(size int) []byte {
					if size != 64 {
						return nil
					}
					var buf bytes.Buffer
					png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 64, 63)))
					return buf.Bytes()
				})
			}},
		{name: "corrupt png", wantCode: 1, wantErr: "civ-32.png",
			args: func(icons, out string) []string { return []string{"-icons", icons, "-format", "ico", "-out", out} },
			prepare: func(t *testing.T, dir string) string {
				return writeFramesWith(t, dir, func(size int) []byte {
					if size != 32 {
						return nil
					}
					return []byte("\x89PNG\r\n\x1a\nnot a png")
				})
			}},
		{name: "out dir missing", wantCode: 1, wantErr: "out",
			args: func(icons, out string) []string {
				return []string{"-icons", icons, "-format", "ico", "-out", filepath.Join(filepath.Dir(out), "missing", "x.ico")}
			},
			prepare: goodFrames},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base := t.TempDir()
			icons := tt.prepare(t, base)
			out := filepath.Join(base, "out.bin")
			// A failing run must leave an existing output untouched.
			if err := os.WriteFile(out, []byte("keep me"), 0o644); err != nil {
				t.Fatal(err)
			}
			var stderr bytes.Buffer
			code := run(tt.args(icons, out), &stderr)
			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d (stderr: %s)", code, tt.wantCode, stderr.String())
			}
			got, readErr := os.ReadFile(out)
			switch {
			case tt.wantFile:
				if readErr != nil || bytes.Equal(got, []byte("keep me")) {
					t.Errorf("output file was not written (err %v)", readErr)
				}
			case readErr != nil:
				t.Errorf("output file was touched: %v", readErr)
			case string(got) != "keep me":
				t.Errorf("failed run clobbered the existing output: %q", got)
			}
			if tt.wantCode != 0 {
				if !strings.HasPrefix(stderr.String(), "rsrc:") {
					t.Errorf("stderr %q lacks the rsrc: prefix", stderr.String())
				}
				if tt.wantErr != "" && !strings.Contains(stderr.String(), tt.wantErr) {
					t.Errorf("stderr %q lacks %q", stderr.String(), tt.wantErr)
				}
			} else if stderr.Len() != 0 {
				t.Errorf("success printed to stderr: %q", stderr.String())
			}
		})
	}
}

// goodFrames writes a complete valid frame set under dir/frames.
func goodFrames(t *testing.T, dir string) string {
	d := filepath.Join(dir, "frames")
	writeTestFrames(t, d, fixturePaint, nil)
	return d
}

// writeFramesWith writes a complete frame set, replacing individual sizes
// with the bytes replacement returns (nil keeps the valid frame).
func writeFramesWith(t *testing.T, dir string, replacement func(size int) []byte) string {
	t.Helper()
	d := filepath.Join(dir, "frames")
	writeTestFrames(t, d, fixturePaint, func(size int, raw []byte) []byte {
		if r := replacement(size); r != nil {
			return r
		}
		return raw
	})
	return d
}

// Staleness guard: the committed civ.ico must be exactly what the
// generator produces from the committed frames.
func TestCommittedICO_MatchesGenerator(t *testing.T) {
	frames, err := loadFrames(filepath.Join(assetDir, "png"))
	if err != nil {
		t.Fatalf("committed frames do not load: %v", err)
	}
	committed, err := os.ReadFile(filepath.Join(assetDir, "civ.ico"))
	if err != nil {
		t.Fatalf("read committed civ.ico: %v", err)
	}
	if want := buildICO(frames); !bytes.Equal(committed, want) {
		t.Error("assets/icon/civ.ico is stale: run `make icon` (or go run ./scripts/rsrc -icons assets/icon/png -format ico -out assets/icon/civ.ico) after changing the frames")
	}
}

// Staleness guard: every committed PNG frame decodes and has the size its
// file name promises.
func TestCommittedFrames_DecodeAtNamedSize(t *testing.T) {
	for _, size := range frameSizes {
		t.Run(fmt.Sprintf("%d", size), func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(assetDir, "png", frameName(size)))
			if err != nil {
				t.Fatalf("read committed frame: %v", err)
			}
			img, err := png.Decode(bytes.NewReader(raw))
			if err != nil {
				t.Fatalf("decode committed frame: %v", err)
			}
			if b := img.Bounds(); b.Dx() != size || b.Dy() != size {
				t.Errorf("committed frame decodes as %dx%d, want %dx%d", b.Dx(), b.Dy(), size, size)
			}
		})
	}
}
