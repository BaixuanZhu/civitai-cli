package upgrade

import (
	"archive/zip"
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"civitai-cli/internal/config"
)

func TestParseChecksum(t *testing.T) {
	const asset = "civitai-cli-windows-amd64.zip"
	tests := []struct {
		name string
		text string
		file string
		want string
		ok   bool
	}{
		{"text mode (two spaces)", "abc123  " + asset + "\n", asset, "abc123", true},
		{"binary mode (*prefix)", "abc123 *" + asset + "\n", asset, "abc123", true},
		{"CRLF line ending", "abc123  " + asset + "\r\n", asset, "abc123", true},
		{"multi-line hit", "dead00  other.zip\nabc123  " + asset + "\n", asset, "abc123", true},
		{"filename mismatch", "abc123  other.zip\n", asset, "", false},
		{"wrong field count", "abc123\n", asset, "", false},
		{"empty text", "", asset, "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseChecksum(tt.text, tt.file)
			if ok != tt.ok || got != tt.want {
				t.Errorf("parseChecksum = (%q, %v), want (%q, %v)", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"0.2.0", "0.2.0", 0},
		{"0.1.0", "0.2.0", -1},
		{"0.3.0", "0.2.9", 1},
		{"0.2", "0.2.0", 0}, // missing segments count as 0
		{"0.2.0", "0.2", 0},
		{"0.10.0", "0.9.0", 1}, // numeric segment compare, not string compare
		{"0.1.0-dev", "0.2.0", -1},
		{"0.2.0", "0.1.0-dev", 1},
	}

	for _, tt := range tests {
		t.Run(tt.a+"_vs_"+tt.b, func(t *testing.T) {
			if got := compareVersions(tt.a, tt.b); got != tt.want {
				t.Errorf("compareVersions(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
			}
		})
	}
}

func TestExpectedAssetName(t *testing.T) {
	want := "civitai-cli-" + runtime.GOOS + "-" + runtime.GOARCH + ".zip"
	if got := expectedAssetName(); got != want {
		t.Errorf("expectedAssetName() = %q, want %q", got, want)
	}
}

func TestCleanupBakAt(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "civ.exe")

	if cleanupBakAt(exe) {
		t.Fatal("no .bak exists, should report false")
	}

	if err := os.WriteFile(exe+".bak", []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !cleanupBakAt(exe) {
		t.Fatal("expected .bak to be removed")
	}
	if _, err := os.Stat(exe + ".bak"); !os.IsNotExist(err) {
		t.Fatal(".bak still exists after cleanup")
	}
}

func TestReplaceExeAt(t *testing.T) {
	dir := t.TempDir()
	cur := filepath.Join(dir, "civ.exe")
	newExe := filepath.Join(dir, "new.exe")
	if err := os.WriteFile(cur, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newExe, []byte("new"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := replaceExeAt(cur, newExe); err != nil {
		t.Fatalf("replaceExeAt failed: %v", err)
	}

	got, err := os.ReadFile(cur)
	if err != nil || string(got) != "new" {
		t.Errorf("current exe content = %q (err: %v), want \"new\"", got, err)
	}
	if _, err := os.Stat(newExe); !os.IsNotExist(err) {
		t.Error("new exe should have been moved away")
	}
	if _, err := os.Stat(cur + ".bak"); !os.IsNotExist(err) {
		t.Error(".bak should be cleaned up after successful replace")
	}
}

func TestReplaceExeAt_CurrentMissing(t *testing.T) {
	dir := t.TempDir()
	newExe := filepath.Join(dir, "new.exe")
	if err := os.WriteFile(newExe, []byte("new"), 0o755); err != nil {
		t.Fatal(err)
	}

	err := replaceExeAt(filepath.Join(dir, "missing.exe"), newExe)
	if err == nil {
		t.Fatal("expected error when current exe does not exist")
	}
	// on failure the new exe must be untouched (rollback semantics)
	if _, statErr := os.Stat(newExe); statErr != nil {
		t.Error("new exe should remain untouched on failure")
	}
}

// TestReplaceExeAt_RollbackOnMoveFailure pins the rollback path: when the new
// exe cannot be moved into place (here the source is missing), the old exe must
// be restored from .bak so the install is never left without a binary.
func TestReplaceExeAt_RollbackOnMoveFailure(t *testing.T) {
	dir := t.TempDir()
	cur := filepath.Join(dir, "civ.exe")
	if err := os.WriteFile(cur, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}

	// newExe does not exist: step 1 (old -> .bak) succeeds, step 2 (new -> cur)
	// fails, so the rollback must restore cur from .bak.
	err := replaceExeAt(cur, filepath.Join(dir, "missing-new.exe"))
	if err == nil {
		t.Fatal("expected error when the new exe cannot be moved into place")
	}
	got, readErr := os.ReadFile(cur)
	if readErr != nil || string(got) != "old" {
		t.Errorf("old exe must be restored on rollback, got %q (err: %v)", got, readErr)
	}
	if _, statErr := os.Stat(cur + ".bak"); !os.IsNotExist(statErr) {
		t.Error(".bak should be gone after rollback restores the old exe")
	}
}

// writeTestZip builds a zip with the given entries in dir, returns the zip path.
func writeTestZip(t *testing.T, dir string, files map[string]string) string {
	t.Helper()
	zipPath := filepath.Join(dir, "test.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for name, content := range files {
		fw, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return zipPath
}

func TestExtractSingleExe(t *testing.T) {
	dir := t.TempDir()
	zipPath := writeTestZip(t, dir, map[string]string{
		"readme.txt":      "hi",
		"civitai-cli/bin": "skip", // directory prefix should still match by base name
		exeName:           "PAYLOAD",
	})

	out, err := extractSingleExe(zipPath, dir)
	if err != nil {
		t.Fatalf("extractSingleExe failed: %v", err)
	}
	defer os.Remove(out)

	got, err := os.ReadFile(out)
	if err != nil || string(got) != "PAYLOAD" {
		t.Errorf("extracted content = %q (err: %v), want \"PAYLOAD\"", got, err)
	}
}

// TestExeName_MatchesPlatform pins the exe_windows.go / exe_other.go pair:
// the agreed archive entry is "civ.exe" on Windows and "civ" on every other
// GOOS (task 12-04-unix-portability-ci-guard C1-R3).
func TestExeName_MatchesPlatform(t *testing.T) {
	want := "civ"
	if runtime.GOOS == "windows" {
		want = "civ.exe"
	}
	if exeName != want {
		t.Errorf("exeName = %q on %s, want %q", exeName, runtime.GOOS, want)
	}
}

// TestExtractSingleExe_SelectsPlatformExeName proves archive-entry selection:
// a zip carrying BOTH names with distinct payloads must yield the one exeName
// declares for this platform, so a unix upgrade never extracts a civ.exe and
// a Windows upgrade never extracts a civ.
func TestExtractSingleExe_SelectsPlatformExeName(t *testing.T) {
	dir := t.TempDir()
	zipPath := writeTestZip(t, dir, map[string]string{
		"civ":     "UNIX-PAYLOAD",
		"civ.exe": "WINDOWS-PAYLOAD",
	})

	out, err := extractSingleExe(zipPath, dir)
	if err != nil {
		t.Fatalf("extractSingleExe failed: %v", err)
	}
	defer os.Remove(out)

	want := "UNIX-PAYLOAD"
	if runtime.GOOS == "windows" {
		want = "WINDOWS-PAYLOAD"
	}
	got, err := os.ReadFile(out)
	if err != nil || string(got) != want {
		t.Errorf("extracted content = %q (err: %v), want %q on %s", got, err, want, runtime.GOOS)
	}
}

func TestExtractSingleExe_MissingExe(t *testing.T) {
	dir := t.TempDir()
	zipPath := writeTestZip(t, dir, map[string]string{
		"readme.txt": "hi",
	})

	_, err := extractSingleExe(zipPath, dir)
	if err == nil || !strings.Contains(err.Error(), "does not contain") {
		t.Fatalf("expected 'does not contain' error, got: %v", err)
	}
}

func TestDownloadOnce(t *testing.T) {
	var gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		w.Write([]byte("hello"))
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "asset.zip")
	if err := downloadOnce(srv.URL, dest, 0); err != nil {
		t.Fatalf("downloadOnce failed: %v", err)
	}
	got, _ := os.ReadFile(dest)
	if string(got) != "hello" {
		t.Errorf("downloaded content = %q, want \"hello\"", got)
	}
	if !strings.HasPrefix(gotUA, "civ/") {
		t.Errorf("User-Agent = %q, want civ/* prefix", gotUA)
	}
}

func TestDownloadOnce_Non200(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "asset.zip")
	err := downloadOnce(srv.URL, dest, 0)
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("expected 404 error, got: %v", err)
	}
}

// isolateAPIBaseURL points apiBaseURL at the test server and restores the
// production default afterwards, so discovery tests never leak state into
// each other (same idiom as isolateDownloadClient).
func isolateAPIBaseURL(t *testing.T, base string) {
	t.Helper()
	old := apiBaseURL
	apiBaseURL = base
	t.Cleanup(func() { apiBaseURL = old })
}

// TestReleaseDiscoveryURL pins the URL construction for both discovery
// modes: the single-object /releases/latest endpoint by default, the
// /releases list endpoint (a page of 10; the newest entry is selected
// client-side) when prereleases are included.
func TestReleaseDiscoveryURL(t *testing.T) {
	tests := []struct {
		name               string
		includePrereleases bool
		want               string
	}{
		{"default latest", false, "https://api.github.com/repos/o/r/releases/latest"},
		{"prerelease list", true, "https://api.github.com/repos/o/r/releases?per_page=10"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := releaseDiscoveryURL("https://api.github.com", "o/r", tt.includePrereleases); got != tt.want {
				t.Errorf("releaseDiscoveryURL = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestFetchLatestRelease_DefaultPath pins the default (stable) discovery
// contract: with CIV_UPGRADE_PRERELEASE unset, discovery requests
// /releases/latest and NEVER touches the prerelease-inclusive list endpoint,
// so stable users cannot see an rc rehearsal.
func TestFetchLatestRelease_DefaultPath(t *testing.T) {
	t.Setenv("CIV_UPGRADE_PRERELEASE", "") // guard against a polluted environment
	isolateDownloadClient(t)

	latestPath := "/repos/" + githubRepo + "/releases/latest"
	var paths []string
	var gotUA, gotAccept string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path != latestPath {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		gotUA = r.Header.Get("User-Agent")
		gotAccept = r.Header.Get("Accept")
		w.Write([]byte(`{"tag_name":"v9.9.9","name":"stable","html_url":"https://example.com","assets":[]}`))
	}))
	defer srv.Close()
	isolateAPIBaseURL(t, srv.URL)

	rel, err := fetchLatestRelease()
	if err != nil {
		t.Fatalf("fetchLatestRelease: %v", err)
	}
	if rel.TagName != "v9.9.9" {
		t.Errorf("TagName = %q, want %q", rel.TagName, "v9.9.9")
	}
	if len(paths) != 1 || paths[0] != latestPath {
		t.Errorf("requested paths = %v, want exactly [%s] (the list endpoint must NOT be hit)", paths, latestPath)
	}
	if !strings.HasPrefix(gotUA, "civ/") {
		t.Errorf("User-Agent = %q, want civ/* prefix", gotUA)
	}
	if gotAccept != "application/vnd.github+json" {
		t.Errorf("Accept = %q, want application/vnd.github+json", gotAccept)
	}
}

// TestFetchLatestRelease_PrereleaseOptIn (CIV_UPGRADE_PRERELEASE non-empty):
// discovery switches to the list endpoint and selects the newest entry by
// published_at CLIENT-SIDE — the list order is not trustworthy (observed
// 2026-12-04: GitHub returned v0.7.0 ahead of the newer v0.0.1-rc.1, and a
// first-entry pick resolved the rc rehearsal to the older stable). The
// fixture reproduces that exact ordering: older release first, newer second.
func TestFetchLatestRelease_PrereleaseOptIn(t *testing.T) {
	t.Setenv("CIV_UPGRADE_PRERELEASE", "1")
	isolateDownloadClient(t)

	listPath := "/repos/" + githubRepo + "/releases"
	var paths []string
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path != listPath {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		gotQuery = r.URL.RawQuery
		w.Write([]byte(`[` +
			`{"tag_name":"v0.7.0","published_at":"2026-12-04T08:35:47Z"},` +
			`{"tag_name":"v0.0.1-rc.1","published_at":"2026-12-04T10:55:24Z"}` +
			`]`))
	}))
	defer srv.Close()
	isolateAPIBaseURL(t, srv.URL)

	rel, err := fetchLatestRelease()
	if err != nil {
		t.Fatalf("fetchLatestRelease: %v", err)
	}
	if rel.TagName != "v0.0.1-rc.1" {
		t.Errorf("TagName = %q, want the newest-by-published_at entry %q", rel.TagName, "v0.0.1-rc.1")
	}
	if len(paths) != 1 || paths[0] != listPath {
		t.Errorf("requested paths = %v, want exactly [%s]", paths, listPath)
	}
	if gotQuery != "per_page=10" {
		t.Errorf("query = %q, want per_page=10", gotQuery)
	}
}

// TestFetchLatestRelease_PrereleaseEmptyList: an empty release list is a
// clear error, not a zero-value release (expected-failure coverage).
func TestFetchLatestRelease_PrereleaseEmptyList(t *testing.T) {
	t.Setenv("CIV_UPGRADE_PRERELEASE", "1")
	isolateDownloadClient(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[]`))
	}))
	defer srv.Close()
	isolateAPIBaseURL(t, srv.URL)

	_, err := fetchLatestRelease()
	if err == nil || !strings.Contains(err.Error(), "no published releases") {
		t.Fatalf("expected a clear empty-list error, got: %v", err)
	}
}

// TestFetchLatestRelease_MalformedJSON: an undecodable body is an error on
// both discovery paths (expected-failure coverage).
func TestFetchLatestRelease_MalformedJSON(t *testing.T) {
	tests := []struct {
		name        string
		prereleases string
		body        string
	}{
		{"default object path", "", `{not json`},
		{"prerelease list path", "1", `[{not json`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("CIV_UPGRADE_PRERELEASE", tt.prereleases)
			isolateDownloadClient(t)

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Write([]byte(tt.body))
			}))
			defer srv.Close()
			isolateAPIBaseURL(t, srv.URL)

			_, err := fetchLatestRelease()
			if err == nil || !strings.Contains(err.Error(), "failed to parse") {
				t.Fatalf("expected a parse error, got: %v", err)
			}
		})
	}
}

// TestFetchLatestRelease_Non200: a non-200 discovery response is an error
// naming the status (expected-failure coverage).
func TestFetchLatestRelease_Non200(t *testing.T) {
	t.Setenv("CIV_UPGRADE_PRERELEASE", "")
	isolateDownloadClient(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	isolateAPIBaseURL(t, srv.URL)

	_, err := fetchLatestRelease()
	if err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("expected a 403 error, got: %v", err)
	}
}

// setConfigDir points os.UserConfigDir at dir for the duration of the test so
// applyProxy reads a config file the test controls, never a real user
// profile. Windows resolves the config dir from %AppData%; linux from
// $XDG_CONFIG_HOME; darwin IGNORES XDG and derives the dir from
// $HOME/Library/Application Support, so HOME is pointed at the scratch dir
// too (XDG still wins on linux — mirrors internal/config's isolation helper).
func setConfigDir(t *testing.T, dir string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Setenv("AppData", dir)
	} else {
		t.Setenv("XDG_CONFIG_HOME", dir)
		t.Setenv("HOME", dir)
	}
}

// isolateDownloadClient clears downloadClient's Transport before the test and
// restores the cleared state afterwards, so tests mutating the shared client
// never leak transport state into each other.
func isolateDownloadClient(t *testing.T) {
	t.Helper()
	downloadClient.Transport = nil
	t.Cleanup(func() { downloadClient.Transport = nil })
}

// proxyURLOf returns the URL tr's Proxy function resolves to ("" when nil).
func proxyURLOf(t *testing.T, tr *http.Transport) string {
	t.Helper()
	u, err := tr.Proxy(&http.Request{})
	if err != nil {
		t.Fatalf("Transport.Proxy() error: %v", err)
	}
	if u == nil {
		return ""
	}
	return u.String()
}

// TestRun_CivitaiSlotIgnored (prd AC1): a valid proxy in the civitai slot
// must NOT route upgrade traffic — after run setup downloadClient.Transport
// stays nil, so the GitHub check would go direct (subject only to env).
func TestRun_CivitaiSlotIgnored(t *testing.T) {
	setConfigDir(t, t.TempDir())
	isolateDownloadClient(t)

	const civProxy = "http://127.0.0.1:7890"
	if err := config.Save(config.Config{Proxy: civProxy}); err != nil {
		t.Fatal(err)
	}

	if err := applyProxy(nil); err != nil {
		t.Fatalf("applyProxy: %v", err)
	}
	if downloadClient.Transport != nil {
		t.Errorf("downloadClient.Transport = %T, want nil (civitai slot %q must be ignored)", downloadClient.Transport, civProxy)
	}
}

// TestRun_GithubSlotConsumed (prd AC1b, valid slot): a valid githubProxy saved
// via `civ proxy set --github` is consumed when no --proxy flag is given: the
// transport's Proxy resolves to the slot URL.
func TestRun_GithubSlotConsumed(t *testing.T) {
	setConfigDir(t, t.TempDir())
	isolateDownloadClient(t)

	const slotURL = "http://127.0.0.1:7890"
	if err := config.Save(config.Config{GithubProxy: slotURL}); err != nil {
		t.Fatal(err)
	}

	if err := applyProxy(nil); err != nil {
		t.Fatalf("applyProxy: %v", err)
	}
	tr, ok := downloadClient.Transport.(*http.Transport)
	if !ok || tr == nil {
		t.Fatalf("downloadClient.Transport = %T, want *http.Transport", downloadClient.Transport)
	}
	if got := proxyURLOf(t, tr); got != slotURL {
		t.Errorf("Transport.Proxy = %q, want slot URL %q", got, slotURL)
	}
}

// TestRun_GithubSlotInvalidDegrades (prd AC1b, invalid slot): a hand-edited
// config can hold an invalid proxy (config.Save does not validate), and the
// apply step must warn on stderr and keep the nil Transport — falling back to
// env/direct — instead of failing the run.
func TestRun_GithubSlotInvalidDegrades(t *testing.T) {
	setConfigDir(t, t.TempDir())
	isolateDownloadClient(t)

	if err := config.Save(config.Config{GithubProxy: "ftp://127.0.0.1:21"}); err != nil {
		t.Fatal(err)
	}

	// captureLog redirects the standard logger (app.Warnf writes to it).
	var buf bytes.Buffer
	old := log.Writer()
	oldFlags := log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	t.Cleanup(func() { log.SetOutput(old); log.SetFlags(oldFlags) })

	if err := applyProxy(nil); err != nil {
		t.Fatalf("applyProxy must not fail on an invalid slot: %v", err)
	}
	if downloadClient.Transport != nil {
		t.Errorf("downloadClient.Transport = %T, want nil after invalid github slot", downloadClient.Transport)
	}
	if !strings.Contains(buf.String(), "[WARN]") {
		t.Errorf("expected a [WARN] degrade line on stderr, got log %q", buf.String())
	}
}

// TestRun_ProxyFlagWinsOverSlot (prd AC2): an explicit --proxy flag beats a
// saved github slot — the installed transport's Proxy resolves to the flag
// URL, not the slot URL.
func TestRun_ProxyFlagWinsOverSlot(t *testing.T) {
	setConfigDir(t, t.TempDir())
	isolateDownloadClient(t)

	const slotURL = "http://127.0.0.1:7890"
	const flagURL = "http://127.0.0.1:1080"
	if err := config.Save(config.Config{GithubProxy: slotURL}); err != nil {
		t.Fatal(err)
	}

	if err := applyProxy([]string{"--proxy", flagURL}); err != nil {
		t.Fatalf("applyProxy: %v", err)
	}
	tr, ok := downloadClient.Transport.(*http.Transport)
	if !ok || tr == nil {
		t.Fatalf("downloadClient.Transport = %T, want *http.Transport", downloadClient.Transport)
	}
	if got := proxyURLOf(t, tr); got != flagURL {
		t.Errorf("Transport.Proxy = %q, want flag URL %q (must win over slot %q)", got, flagURL, slotURL)
	}
}

// TestRun_ProxyFlagInstallsTransport (prd AC2): the flag installs a transport
// on downloadClient, the single client both fetchLatestRelease (API check)
// and downloadOnce (asset download) ride — so one flag routes both.
func TestRun_ProxyFlagInstallsTransport(t *testing.T) {
	setConfigDir(t, t.TempDir()) // empty dir: no config file
	isolateDownloadClient(t)

	const flagURL = "http://127.0.0.1:7890"
	if err := applyProxy([]string{"--proxy", flagURL}); err != nil {
		t.Fatalf("applyProxy: %v", err)
	}
	tr, ok := downloadClient.Transport.(*http.Transport)
	if !ok || tr == nil {
		t.Fatalf("downloadClient.Transport = %T, want *http.Transport", downloadClient.Transport)
	}
	if got := proxyURLOf(t, tr); got != flagURL {
		t.Errorf("Transport.Proxy = %q, want %q", got, flagURL)
	}
}

// TestRun_InvalidProxyFlagExitsBeforeNetwork (prd AC3): an invalid --proxy
// value is a usage error — Run maps the returned error to exit 1 via app.Fail
// before any network dial. applyProxy never touches the network, so calling
// it directly proves the pre-network contract; the error must name the
// validation problem for the stderr line.
func TestRun_InvalidProxyFlagExitsBeforeNetwork(t *testing.T) {
	setConfigDir(t, t.TempDir())
	isolateDownloadClient(t)

	err := applyProxy([]string{"--proxy", "not-a-url"})
	if err == nil {
		t.Fatal("expected a usage error for --proxy not-a-url")
	}
	if !strings.Contains(err.Error(), "invalid --proxy value") || !strings.Contains(err.Error(), "not-a-url") {
		t.Errorf("error must name the validation problem, got: %v", err)
	}
	if downloadClient.Transport != nil {
		t.Errorf("no route may be installed for an invalid flag, got %T", downloadClient.Transport)
	}
}

// TestRun_BadArgsUsageError (prd AC4): --proxy with a missing value, unknown
// flags, and extra positionals are all usage errors — exit 1 (via Run's
// app.Fail) before any network access.
func TestRun_BadArgsUsageError(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"--proxy missing value", []string{"--proxy"}},
		{"unknown flag", []string{"--bogus"}},
		{"extra positional", []string{"extra"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setConfigDir(t, t.TempDir())
			isolateDownloadClient(t)
			if err := applyProxy(tt.args); err == nil {
				t.Errorf("args %v: expected a usage error", tt.args)
			}
			if downloadClient.Transport != nil {
				t.Errorf("args %v: transport must stay nil (no network)", tt.args)
			}
		})
	}
}

// TestHelp pins the curated `civ upgrade help` page contract: main prints
// the string verbatim (so it must carry its own "civ upgrade -" title,
// unlike the runner-routed command pages), the Usage and Examples sections
// of the shared layout, the upgrade-specific notes (exit codes, the .bak
// swap), the new Options section with --proxy, and the honest Proxy
// paragraph (direct default; no stale "the --proxy flag does not apply"
// wording).
func TestHelp(t *testing.T) {
	page := Help()
	for _, want := range []string{
		"civ upgrade - ",
		"Usage:\n  civ upgrade",
		"What it does:",
		"Options:\n  --proxy <url>",
		"Examples:\n  civ upgrade\n",
		".bak",
		"0 success",
		"intentionally NOT consulted",
		"civ proxy set --github <url>",
		"CIV_UPGRADE_PRERELEASE",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("upgrade help page missing %q", want)
		}
	}
	if strings.Contains(page, "the --proxy flag does not apply") {
		t.Errorf("upgrade help page must not keep the stale '--proxy flag does not apply' wording")
	}
	if !strings.HasSuffix(page, "\n") {
		t.Errorf("upgrade help page must end with a newline")
	}
}

// TestHelp_SectionOrder applies the cross-all-pages layout audit (task
// 11-22 prd AC8) to the tenth page: Help is printed verbatim by main — no
// runner, so no appended global block — and must keep the shared order on
// the sections it does have (Usage < Options < Examples < Exit codes),
// document json (un)availability itself (the Output section states --json
// does not apply), and embed no copy of any global flag row (the --proxy row
// below is upgrade's OWN flag, so only the other global rows are checked).
func TestHelp_SectionOrder(t *testing.T) {
	page := Help()
	u := strings.Index(page, "Usage:")
	o := strings.Index(page, "Options:")
	e := strings.Index(page, "Examples:")
	x := strings.Index(page, "Exit codes:")
	if u < 0 || o < 0 || e < 0 || x < 0 {
		t.Fatalf("upgrade help: missing section(s): Usage=%d Options=%d Examples=%d ExitCodes=%d", u, o, e, x)
	}
	if !(u < o && o < e && e < x) {
		t.Errorf("upgrade help: section order must be Usage(%d) < Options(%d) < Examples(%d) < Exit codes(%d)", u, o, e, x)
	}
	if !strings.Contains(page, "--json") {
		t.Errorf("upgrade help: must document json (un)availability — the global --json row never reaches this page")
	}
	for _, row := range []string{"Global flags", "--token <key>", "--timeout <dur>"} {
		if strings.Contains(page, row) {
			t.Errorf("upgrade help: must not embed the global flag row %q (main prints the page without the shared block)", row)
		}
	}
}
