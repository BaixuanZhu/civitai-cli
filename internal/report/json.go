package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// WriteRaw writes raw JSON bytes verbatim followed by a newline. It is the
// shared low-level path every JSON writer funnels through, so both layouts
// end with exactly one trailing LF; callers that need whitespace compaction
// use WriteRawJSON instead of pre-processing the payload themselves.
func WriteRaw(w io.Writer, raw []byte) error {
	if _, err := w.Write(raw); err != nil {
		return fmt.Errorf("report: write json: %w", err)
	}
	if _, err := io.WriteString(w, "\n"); err != nil {
		return fmt.Errorf("report: write json newline: %w", err)
	}
	return nil
}

// WriteJSON marshals v and writes it plus a trailing newline. compact
// selects the layout only: false keeps the two-space indented default
// (json.MarshalIndent), true emits the same value without formatting
// whitespace (json.Marshal). Both layouts invoke the same custom
// marshalers with the same key order and number spellings, so the two
// outputs differ only in whitespace outside strings.
func WriteJSON(w io.Writer, v any, compact bool) error {
	var b []byte
	var err error
	if compact {
		b, err = json.Marshal(v)
	} else {
		b, err = json.MarshalIndent(v, "", "  ")
	}
	if err != nil {
		return fmt.Errorf("report: encode json: %w", err)
	}
	return WriteRaw(w, b)
}

// WriteRawJSON writes raw JSON bytes followed by a newline, for payloads
// that must not be re-serialized (full-search upstream items).
// compact=false passes the payload through verbatim; compact=true first
// removes formatting whitespace with json.Compact into a buffer, which
// preserves raw number spellings and string escapes (no float64
// round-trip) and guarantees a compaction failure writes nothing.
func WriteRawJSON(w io.Writer, raw []byte, compact bool) error {
	if compact {
		var buf bytes.Buffer
		if err := json.Compact(&buf, raw); err != nil {
			return fmt.Errorf("report: compact json: %w", err)
		}
		raw = buf.Bytes()
	}
	return WriteRaw(w, raw)
}

// WriteIndent marshals v with two-space indentation and writes it plus a
// trailing newline. It is the legacy spelling of WriteJSON(w, v, false),
// kept so existing contracts and focused tests stay meaningful; new code
// should call WriteJSON with an explicit compact mode.
func WriteIndent(w io.Writer, v any) error {
	return WriteJSON(w, v, false)
}
