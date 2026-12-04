package main

import (
	"bytes"
	"errors"
	"log"
	"strings"
	"testing"
)

// wantUsageGroups is the ordered task-oriented inventory the top-level help
// must present. Every public top-level command appears in exactly one group;
// unbootstrap is internal and stays hidden (task 11-24-grouped-help H1/H4).
var wantUsageGroups = []struct {
	name     string
	commands []string
}{
	{"Discover", []string{"search", "show", "compare", "tags"}},
	{"Recipes", []string{"recipe"}},
	{"Local models", []string{"vet", "sync", "resolve"}},
	{"Utilities", []string{"login", "logout", "proxy", "upgrade", "completion", "version", "help"}},
}

// usageCommandList isolates the Commands block from the rendered overview so
// the structural assertions cannot accidentally match reference-section text.
func usageCommandList(t *testing.T, out string) []string {
	t.Helper()
	start := strings.Index(out, "Commands:\n")
	end := strings.Index(out, "\n\nRun \"civ <command> help\"")
	if start < 0 || end < 0 || end <= start {
		t.Fatalf("usage output does not contain the expected Commands block:\n%s", out)
	}
	return strings.Split(out[start+len("Commands:\n"):end], "\n")
}

// TestUsageGroupedCommandList pins the task-oriented grouping: the four
// headings in order, each command under its reviewed group exactly once, and
// no hidden or excluded command advertised (AC1/AC2/AC4).
func TestUsageGroupedCommandList(t *testing.T) {
	var buf bytes.Buffer
	usage(&buf)
	lines := usageCommandList(t, buf.String())

	var gotGroups []string
	got := map[string][]string{}
	current := ""
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "    "):
			fields := strings.Fields(line)
			if len(fields) == 0 || current == "" {
				t.Fatalf("command row outside a group: %q", line)
			}
			got[current] = append(got[current], fields[0])
		case strings.HasPrefix(line, "  ") && strings.HasSuffix(line, ":"):
			current = strings.TrimSuffix(strings.TrimSpace(line), ":")
			gotGroups = append(gotGroups, current)
			if _, seen := got[current]; seen {
				t.Errorf("duplicate group heading %q", current)
			}
			got[current] = nil
		case strings.TrimSpace(line) == "":
			// Blank separators between groups are allowed.
		default:
			t.Fatalf("unexpected line inside the Commands block: %q", line)
		}
	}

	if len(gotGroups) != len(wantUsageGroups) {
		t.Fatalf("group order = %v, want %d groups", gotGroups, len(wantUsageGroups))
	}
	for i, want := range wantUsageGroups {
		if gotGroups[i] != want.name {
			t.Errorf("group %d = %q, want %q", i, gotGroups[i], want.name)
		}
		if strings.Join(got[want.name], " ") != strings.Join(want.commands, " ") {
			t.Errorf("%s commands = %v, want %v", want.name, got[want.name], want.commands)
		}
	}

	seen := map[string]string{}
	for group, commands := range got {
		for _, command := range commands {
			if prev, ok := seen[command]; ok {
				t.Errorf("command %q appears in both %q and %q", command, prev, group)
			}
			seen[command] = group
		}
	}
	for _, forbidden := range []string{"unbootstrap", "export", "library", "index", "doctor", "outdated", "pack", "workflow", "context"} {
		if _, ok := seen[forbidden]; ok {
			t.Errorf("grouped help must not advertise %q", forbidden)
		}
	}
}

// TestUsageSectionsPreserved pins the non-command-list overview structure the
// grouping task must leave intact (H2/AC3): title, usage, grouped commands,
// the help pointer, then the reference sections in their existing order.
func TestUsageSectionsPreserved(t *testing.T) {
	var buf bytes.Buffer
	usage(&buf)
	out := buf.String()

	markers := []string{
		"civ - Civitai CLI",
		"\nUsage:\n  civ <command> [flags]\n",
		"\nCommands:\n",
		"\nRun \"civ <command> help\"",
		"\nGlobal flags (after the command name):\n",
		"\nLogin:\n",
		"\nProxy:\n",
		"\nEnvironment:\n",
		"\nExit codes:\n",
		"\n  0 success   1 usage error   2 network failure   3 hash not registered (vet)   4 token rejected   5 not ready (resolve)\n",
	}
	last := -1
	for _, marker := range markers {
		idx := strings.Index(out, marker)
		if idx < 0 {
			t.Fatalf("usage output missing %q:\n%s", marker, out)
		}
		if idx <= last {
			t.Errorf("section %q appears out of order", marker)
		}
		last = idx
	}
}

// TestRunUnbootstrap_OffWindowsNote pins the off-Windows contract (task
// 12-04-unix-portability-ci-guard): with PATH self-registration unsupported,
// the hook prints the one-line note to stderr, never invokes the removal
// function, and exits 0. The platform gate is injected, so this runs on any
// host without a real unix run.
func TestRunUnbootstrap_OffWindowsNote(t *testing.T) {
	var buf bytes.Buffer
	removed := false
	code := runUnbootstrap(false, func() error {
		removed = true
		return nil
	}, &buf)

	if code != 0 {
		t.Errorf("runUnbootstrap off Windows = exit %d, want 0", code)
	}
	if removed {
		t.Error("the removal function must not run when the platform is unsupported")
	}
	want := "civ: nothing to do on this platform (PATH self-registration is Windows-only)\n"
	if got := buf.String(); got != want {
		t.Errorf("stderr note = %q, want %q", got, want)
	}
}

// TestRunUnbootstrap_Supported pins the Windows path: removal runs, success
// exits 0 silently, and a removal failure warns on the standard logger and
// exits 1. The removal function is injected, so the registry stays untouched.
func TestRunUnbootstrap_Supported(t *testing.T) {
	var buf bytes.Buffer
	called := false
	code := runUnbootstrap(true, func() error {
		called = true
		return nil
	}, &buf)
	if code != 0 || !called {
		t.Errorf("supported success: exit %d, removal called %v; want 0, true", code, called)
	}
	if buf.Len() != 0 {
		t.Errorf("supported success must be silent on stderr, got %q", buf.String())
	}

	// The failure branch warns through the standard logger (as before); capture
	// it the way the upgrade tests do.
	var logBuf bytes.Buffer
	oldOut, oldFlags := log.Writer(), log.Flags()
	log.SetOutput(&logBuf)
	log.SetFlags(0)
	t.Cleanup(func() { log.SetOutput(oldOut); log.SetFlags(oldFlags) })

	code = runUnbootstrap(true, func() error { return errors.New("boom") }, &buf)
	if code != 1 {
		t.Errorf("supported failure = exit %d, want 1", code)
	}
	if !strings.Contains(logBuf.String(), "[WARN] PATH removal failed: boom") {
		t.Errorf("expected a [WARN] PATH removal failure line, got log %q", logBuf.String())
	}
}
