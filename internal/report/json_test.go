package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// jsonWriterFixture exercises every drift-prone JSON state in one DTO:
// an integer beyond float64 precision, Unicode plus escaped control
// characters, an explicit null, a json.Number spelling, an empty array,
// an omitted field, and explicit false/zero values.
type jsonWriterFixture struct {
	ID      int64       `json:"id"`
	Name    string      `json:"name"`
	Note    *string     `json:"note"`
	Count   json.Number `json:"count"`
	Tags    []string    `json:"tags"`
	Missing *int        `json:"missing,omitempty"`
	Flag    bool        `json:"flag"`
	Zero    int         `json:"zero"`
}

func newJSONWriterFixture() jsonWriterFixture {
	return jsonWriterFixture{
		ID:    9007199254740993, // 2^53 + 1: a float64 round-trip would corrupt it
		Name:  "模型 \"quoted\"\n(tab)\t",
		Count: json.Number("1e3"),
		Tags:  []string{},
	}
}

// wantJSONWriterDefault is the hand-written pre-compact contract: the
// two-space indented layout with exactly one trailing LF. It is authored
// from the DTO definition, never captured from implementation output.
const wantJSONWriterDefault = `{
  "id": 9007199254740993,
  "name": "模型 \"quoted\"\n(tab)\t",
  "note": null,
  "count": 1e3,
  "tags": [],
  "flag": false,
  "zero": 0
}
`

// wantJSONWriterCompact is the same value without formatting whitespace.
const wantJSONWriterCompact = `{"id":9007199254740993,"name":"模型 \"quoted\"\n(tab)\t","note":null,"count":1e3,"tags":[],"flag":false,"zero":0}` + "\n"

func TestWriteJSON_DefaultBytesPinned(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteJSON(&buf, newJSONWriterFixture(), false); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	if buf.String() != wantJSONWriterDefault {
		t.Errorf("default output drifted:\n got %q\nwant %q", buf.String(), wantJSONWriterDefault)
	}
}

func TestWriteJSON_CompactBytesPinned(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteJSON(&buf, newJSONWriterFixture(), true); err != nil {
		t.Fatalf("WriteJSON compact: %v", err)
	}
	if buf.String() != wantJSONWriterCompact {
		t.Errorf("compact output drifted:\n got %q\nwant %q", buf.String(), wantJSONWriterCompact)
	}
}

// TestWriteJSON_CompactIsWhitespaceOnlyOfDefault proves the two modes carry
// the identical value: compact equals json.Compact(default) plus one LF and
// parses to the same document.
func TestWriteJSON_CompactIsWhitespaceOnlyOfDefault(t *testing.T) {
	var indented, compact bytes.Buffer
	if err := WriteJSON(&indented, newJSONWriterFixture(), false); err != nil {
		t.Fatalf("WriteJSON default: %v", err)
	}
	if err := WriteJSON(&compact, newJSONWriterFixture(), true); err != nil {
		t.Fatalf("WriteJSON compact: %v", err)
	}
	var squeezed bytes.Buffer
	if err := json.Compact(&squeezed, bytes.TrimSuffix(indented.Bytes(), []byte("\n"))); err != nil {
		t.Fatalf("json.Compact(default): %v", err)
	}
	if compact.String() != squeezed.String()+"\n" {
		t.Errorf("compact must equal json.Compact(default)+LF:\n got %q\nwant %q", compact.String(), squeezed.String()+"\n")
	}
	var a, b any
	if err := json.Unmarshal(indented.Bytes(), &a); err != nil {
		t.Fatalf("default must parse: %v", err)
	}
	if err := json.Unmarshal(compact.Bytes(), &b); err != nil {
		t.Fatalf("compact must parse: %v", err)
	}
	aj, _ := json.Marshal(a)
	bj, _ := json.Marshal(b)
	if !bytes.Equal(aj, bj) {
		t.Errorf("modes must parse to the same value:\n default %s\n compact %s", aj, bj)
	}
}

// TestWriteJSON_NumberSpellingSurvives pins the json.Number contract: 1e3
// must not become 1000 and the large integer must not lose precision in
// either mode.
func TestWriteJSON_NumberSpellingSurvives(t *testing.T) {
	for _, compact := range []bool{false, true} {
		var buf bytes.Buffer
		if err := WriteJSON(&buf, newJSONWriterFixture(), compact); err != nil {
			t.Fatalf("WriteJSON(compact=%v): %v", compact, err)
		}
		for _, want := range []string{`"count":1e3`, `"id":9007199254740993`} {
			needle := want
			if !compact {
				needle = strings.Replace(want, ":", ": ", 1)
			}
			if !strings.Contains(buf.String(), needle) {
				t.Errorf("compact=%v output missing %q:\n%s", compact, needle, buf.String())
			}
		}
	}
}

func TestWriteRawJSON_VerbatimDefault(t *testing.T) {
	raw := []byte(`[{"id":1,"weird":  "spacing"}]`)
	var buf bytes.Buffer
	if err := WriteRawJSON(&buf, raw, false); err != nil {
		t.Fatalf("WriteRawJSON: %v", err)
	}
	if buf.String() != string(raw)+"\n" {
		t.Errorf("compact=false must pass raw bytes through:\n got %q\nwant %q", buf.String(), string(raw)+"\n")
	}
}

// TestWriteRawJSON_CompactPreservesSpellings proves compaction removes only
// insignificant whitespace: number spellings (0.10, 1E+3, big integers) and
// string escape sequences survive byte-for-byte (json.Compact copies string
// contents verbatim, so a unicode escape is not decoded).
func TestWriteRawJSON_CompactPreservesSpellings(t *testing.T) {
	raw := []byte("[\n  {\n    \"big\": 9007199254740993,\n    \"f\": 0.10,\n    \"e\": 1E+3,\n    \"s\": \"a,b:c\\u0041\"\n  }\n]")
	var buf bytes.Buffer
	if err := WriteRawJSON(&buf, raw, true); err != nil {
		t.Fatalf("WriteRawJSON compact: %v", err)
	}
	// "\\" + "u0041" rebuilds the six-byte escape so this source file never
	// carries a literal unicode escape that editors could normalize.
	want := `[{"big":9007199254740993,"f":0.10,"e":1E+3,"s":"a,b:c` + "\\" + `u0041"}]` + "\n"
	if buf.String() != want {
		t.Errorf("compaction must not alter spellings:\n got %q\nwant %q", buf.String(), want)
	}
}

// TestWriteRawJSON_CompactKeepsWhitespaceInsideStrings pins that whitespace
// inside string values is data, not formatting.
func TestWriteRawJSON_CompactKeepsWhitespaceInsideStrings(t *testing.T) {
	raw := []byte("{ \"prompt\": \"line1\\nline2  double  spaces\\t tab\", \"pad\" : \" , : \" }")
	var buf bytes.Buffer
	if err := WriteRawJSON(&buf, raw, true); err != nil {
		t.Fatalf("WriteRawJSON compact: %v", err)
	}
	want := `{"prompt":"line1\nline2  double  spaces\t tab","pad":" , : "}` + "\n"
	if buf.String() != want {
		t.Errorf("string contents must survive compaction:\n got %q\nwant %q", buf.String(), want)
	}
}

// TestWriteRawJSON_CompactUnicode checks multi-byte UTF-8 passes through
// uncompacted and unescaped in both modes.
func TestWriteRawJSON_CompactUnicode(t *testing.T) {
	raw := []byte(`{ "name": "模型 — naïve" }`)
	for _, compact := range []bool{false, true} {
		var buf bytes.Buffer
		if err := WriteRawJSON(&buf, raw, compact); err != nil {
			t.Fatalf("WriteRawJSON(compact=%v): %v", compact, err)
		}
		if !strings.Contains(buf.String(), "模型 — naïve") {
			t.Errorf("compact=%v must keep UTF-8 verbatim: %q", compact, buf.String())
		}
	}
}

// TestWriteRawJSON_InvalidCompactWritesNothing pins the no-partial-output
// guarantee: an invalid payload fails before any byte reaches the writer.
func TestWriteRawJSON_InvalidCompactWritesNothing(t *testing.T) {
	var buf bytes.Buffer
	err := WriteRawJSON(&buf, []byte(`{"broken": `), true)
	if err == nil {
		t.Fatalf("invalid raw JSON must fail in compact mode")
	}
	if buf.Len() != 0 {
		t.Errorf("compaction failure must write nothing, got %q", buf.String())
	}
}

// TestWriteRawJSON_InvalidVerbatimPassesThrough documents the asymmetry:
// compact=false stays a byte pipe and never validates (the pre-compact
// contract), so upstream garbage reaches the writer unchanged.
func TestWriteRawJSON_InvalidVerbatimPassesThrough(t *testing.T) {
	var buf bytes.Buffer
	raw := []byte(`{"broken": `)
	if err := WriteRawJSON(&buf, raw, false); err != nil {
		t.Fatalf("verbatim mode must not validate: %v", err)
	}
	if buf.String() != string(raw)+"\n" {
		t.Errorf("verbatim mode must pass bytes through: %q", buf.String())
	}
}

// failAfterWriter accepts n bytes then fails, for writer-error propagation.
type failAfterWriter struct {
	n   int
	err error
}

func (w *failAfterWriter) Write(p []byte) (int, error) {
	if w.n <= 0 {
		return 0, w.err
	}
	if len(p) > w.n {
		p = p[:w.n]
	}
	w.n -= len(p)
	return len(p), w.err
}

func TestJSONWriters_WriterErrorsPropagate(t *testing.T) {
	boom := errors.New("disk full")
	writers := map[string]func(w *failAfterWriter) error{
		"WriteJSON default":    func(w *failAfterWriter) error { return WriteJSON(w, newJSONWriterFixture(), false) },
		"WriteJSON compact":    func(w *failAfterWriter) error { return WriteJSON(w, newJSONWriterFixture(), true) },
		"WriteRawJSON default": func(w *failAfterWriter) error { return WriteRawJSON(w, []byte(`{"a":1}`), false) },
		"WriteRawJSON compact": func(w *failAfterWriter) error { return WriteRawJSON(w, []byte(`{"a":1}`), true) },
		"WriteIndent legacy":   func(w *failAfterWriter) error { return WriteIndent(w, newJSONWriterFixture()) },
		"WriteRaw legacy":      func(w *failAfterWriter) error { return WriteRaw(w, []byte(`{"a":1}`)) },
	}
	for name, write := range writers {
		w := &failAfterWriter{n: 0, err: boom}
		if err := write(w); !errors.Is(err, boom) {
			t.Errorf("%s: error = %v, want it to wrap %v", name, err, boom)
		}
	}
}

// TestWriteJSON_MarshalErrorWritesNothing pins that an unencodable value
// fails before any byte is written, in both modes.
func TestWriteJSON_MarshalErrorWritesNothing(t *testing.T) {
	for _, compact := range []bool{false, true} {
		var buf bytes.Buffer
		err := WriteJSON(&buf, func() {}, compact)
		if err == nil {
			t.Fatalf("compact=%v: unencodable value must fail", compact)
		}
		if buf.Len() != 0 {
			t.Errorf("compact=%v: marshal failure must write nothing, got %q", compact, buf.String())
		}
	}
}

// TestJSONWriters_SingleTrailingLF pins the exactly-one-LF contract for
// every writer and mode.
func TestJSONWriters_SingleTrailingLF(t *testing.T) {
	cases := map[string]func(*bytes.Buffer) error{
		"WriteJSON default":    func(b *bytes.Buffer) error { return WriteJSON(b, newJSONWriterFixture(), false) },
		"WriteJSON compact":    func(b *bytes.Buffer) error { return WriteJSON(b, newJSONWriterFixture(), true) },
		"WriteRawJSON default": func(b *bytes.Buffer) error { return WriteRawJSON(b, []byte(`{"a":1}`), false) },
		"WriteRawJSON compact": func(b *bytes.Buffer) error { return WriteRawJSON(b, []byte("{ \"a\": 1 }"), true) },
		"WriteIndent legacy":   func(b *bytes.Buffer) error { return WriteIndent(b, newJSONWriterFixture()) },
		"WriteRaw legacy":      func(b *bytes.Buffer) error { return WriteRaw(b, []byte(`{"a":1}`)) },
	}
	for name, write := range cases {
		var buf bytes.Buffer
		if err := write(&buf); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		out := buf.Bytes()
		if len(out) == 0 || out[len(out)-1] != '\n' {
			t.Errorf("%s: output must end with LF: %q", name, out)
		}
		if len(out) > 1 && out[len(out)-2] == '\n' {
			t.Errorf("%s: output must end with exactly one LF: %q", name, out)
		}
	}
}
