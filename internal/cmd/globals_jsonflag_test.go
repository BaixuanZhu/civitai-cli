package cmd

import (
	"flag"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

// parseGlobalFlags mirrors execute's parse step (register + permute +
// Parse) without os.Exit, returning the parsed globals, the leftover
// positionals, and the parse error.
func parseGlobalFlags(args []string) (*globals, []string, error) {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var g globals
	registerGlobalFlags(fs, &g)
	if err := fs.Parse(permuteArgs(fs, args)); err != nil {
		return &g, nil, err
	}
	return &g, fs.Args(), nil
}

// TestJSONFlag_AcceptedSpellings pins the full accepted matrix: bare
// --json, every strconv.ParseBool spelling with its legacy meaning, and
// the exact "compact" value. Boolean inputs always reset compact mode.
func TestJSONFlag_AcceptedSpellings(t *testing.T) {
	cases := []struct {
		name        string
		args        []string
		wantJSON    bool
		wantCompact bool
	}{
		{"bare json", []string{"--json"}, true, false},
		{"bare double dash json", []string{"-json"}, true, false},
		{"compact", []string{"--json=compact"}, true, true},
		{"true", []string{"--json=true"}, true, false},
		{"True", []string{"--json=True"}, true, false},
		{"TRUE", []string{"--json=TRUE"}, true, false},
		{"t", []string{"--json=t"}, true, false},
		{"T", []string{"--json=T"}, true, false},
		{"one", []string{"--json=1"}, true, false},
		{"false", []string{"--json=false"}, false, false},
		{"False", []string{"--json=False"}, false, false},
		{"FALSE", []string{"--json=FALSE"}, false, false},
		{"f", []string{"--json=f"}, false, false},
		{"F", []string{"--json=F"}, false, false},
		{"zero", []string{"--json=0"}, false, false},
		{"compact then bare resets", []string{"--json=compact", "--json"}, true, false},
		{"bare then compact", []string{"--json", "--json=compact"}, true, true},
		{"false then compact", []string{"--json=false", "--json=compact"}, true, true},
		{"compact then false", []string{"--json=compact", "--json=false"}, false, false},
		{"compact then 0", []string{"--json=compact", "--json=0"}, false, false},
		{"compact twice", []string{"--json=compact", "--json=compact"}, true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g, _, err := parseGlobalFlags(tc.args)
			if err != nil {
				t.Fatalf("parse %v: %v", tc.args, err)
			}
			if g.JSON != tc.wantJSON || g.JSONCompact != tc.wantCompact {
				t.Errorf("parse %v = JSON:%v compact:%v, want JSON:%v compact:%v",
					tc.args, g.JSON, g.JSONCompact, tc.wantJSON, tc.wantCompact)
			}
		})
	}
}

// TestJSONFlag_DefaultOff pins the no-flag default: both fields false.
func TestJSONFlag_DefaultOff(t *testing.T) {
	g, _, err := parseGlobalFlags(nil)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if g.JSON || g.JSONCompact {
		t.Errorf("defaults = JSON:%v compact:%v, want both false", g.JSON, g.JSONCompact)
	}
}

// TestJSONFlag_RegistrationResetsState pins the BoolVar-compatible default
// assignment: registering the global flags on a fresh FlagSet resets both
// JSON fields, so a globals struct reused across parses (the command test
// helpers do exactly this) never leaks a previous parse's --json state
// into the next command.
func TestJSONFlag_RegistrationResetsState(t *testing.T) {
	var g globals
	first := flag.NewFlagSet("first", flag.ContinueOnError)
	first.SetOutput(io.Discard)
	registerGlobalFlags(first, &g)
	if err := first.Parse([]string{"--json=compact"}); err != nil {
		t.Fatalf("first parse: %v", err)
	}
	if !g.JSON || !g.JSONCompact {
		t.Fatalf("first parse = JSON:%v compact:%v, want both true", g.JSON, g.JSONCompact)
	}
	second := flag.NewFlagSet("second", flag.ContinueOnError)
	second.SetOutput(io.Discard)
	registerGlobalFlags(second, &g)
	if err := second.Parse(nil); err != nil {
		t.Fatalf("second parse: %v", err)
	}
	if g.JSON || g.JSONCompact {
		t.Errorf("after re-registration = JSON:%v compact:%v, want both false", g.JSON, g.JSONCompact)
	}
}

// TestJSONFlag_InvalidValues pins the rejected matrix: empty, case
// variants of compact, and unknown words all fail during FlagSet.Parse —
// before any run work — with a message naming the offending value.
func TestJSONFlag_InvalidValues(t *testing.T) {
	for _, args := range [][]string{
		{"--json="},
		{"--json=COMPACT"},
		{"--json=Compact"},
		{"--json=cOMPACT"},
		{"--json=yaml"},
		{"--json=yes"},
		{"--json=2"},
		{"--json= compact"},
		{"--json=compact "},
	} {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			g, _, err := parseGlobalFlags(args)
			if err == nil {
				t.Fatalf("parse %v must fail, got JSON:%v compact:%v", args, g.JSON, g.JSONCompact)
			}
			if !strings.Contains(err.Error(), "json") {
				t.Errorf("error must name the flag, got %v", err)
			}
		})
	}
}

// TestJSONFlag_InvalidValueZeroSideEffects mirrors execute's flow for a
// rejected value on a real command line: the parse error aborts before
// run, so no request is made and stdout stays empty.
func TestJSONFlag_InvalidValueZeroSideEffects(t *testing.T) {
	var requests atomic.Int64
	env := newTestEnv(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Write([]byte(`{"items":[]}`))
	})
	for _, args := range [][]string{
		{"anima", "--json="},
		{"anima", "--json=COMPACT"},
		{"anima", "--json=yaml"},
	} {
		env.buf.Reset()
		fs := flag.NewFlagSet("search", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		var g globals
		registerGlobalFlags(fs, &g)
		var o searchOptions
		o.register(fs)
		if err := fs.Parse(permuteArgs(fs, args)); err == nil {
			t.Fatalf("parse %v must fail before run", args)
		}
		// execute calls app.Fail here; run and the client are never reached.
		if env.buf.Len() != 0 {
			t.Errorf("%v: stdout must stay empty, got %q", args, env.buf.String())
		}
	}
	if got := requests.Load(); got != 0 {
		t.Errorf("invalid --json values must make zero requests, got %d", got)
	}
}

// TestJSONFlag_BareCompactStaysPositional pins the equals-only contract:
// "--json compact" parses as bare --json plus a positional "compact"
// token, exactly as before the value existed.
func TestJSONFlag_BareCompactStaysPositional(t *testing.T) {
	g, pos, err := parseGlobalFlags([]string{"query", "--json", "compact"})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !g.JSON || g.JSONCompact {
		t.Errorf("bare --json = JSON:%v compact:%v, want true/false", g.JSON, g.JSONCompact)
	}
	if len(pos) != 2 || pos[0] != "query" || pos[1] != "compact" {
		// permuteArgs moves flags first; both words stay positional.
		t.Errorf("positionals = %v, want [query compact]", pos)
	}
}

// TestJSONFlag_PermuteKeepsEqualsForm pins that permuteArgs treats
// --json=compact as one flag token even after the positional query.
func TestJSONFlag_PermuteKeepsEqualsForm(t *testing.T) {
	var g globals
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	registerGlobalFlags(fs, &g)
	got := permuteArgs(fs, []string{"anima", "--json=compact"})
	want := []string{"--json=compact", "anima"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("permuteArgs = %v, want %v", got, want)
	}
	if err := fs.Parse(got); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !g.JSON || !g.JSONCompact {
		t.Errorf("permuted parse = JSON:%v compact:%v, want true/true", g.JSON, g.JSONCompact)
	}
}
