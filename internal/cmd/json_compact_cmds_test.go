package cmd

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"civitai-cli/internal/api"
	"civitai-cli/internal/config"
)

func TestCompactJSON_VetReport(t *testing.T) {
	env := newTestEnv(t, fixtureHandler(t, vetRoutes()))
	def, compact := runJSONModes(t, env, func(args ...string) error {
		return runVetCmd(t, env, args...)
	}, animaSHA256)
	assertCompactJSONContract(t, def, compact)
	for _, out := range []string{def, compact} {
		if !strings.Contains(out, animaSHA256) || !strings.Contains(out, "latestPublished") {
			t.Errorf("vet JSON must keep hash and latestPublished context:\n%s", out)
		}
	}
}

func TestCompactJSON_VetPrompts(t *testing.T) {
	env := newTestEnv(t, fixtureHandler(t, vetRoutes()))
	def, compact := runJSONModes(t, env, func(args ...string) error {
		return runVetCmd(t, env, args...)
	}, animaSHA256, "--prompts")
	assertCompactJSONContract(t, def, compact)
	// The focused prompt view keeps exactly {prompts,skipped} in both modes.
	for _, out := range []string{def, compact} {
		var keys map[string]json.RawMessage
		if err := json.Unmarshal([]byte(out), &keys); err != nil {
			t.Fatalf("prompt JSON must parse: %v", err)
		}
		if len(keys) != 2 || keys["prompts"] == nil || keys["skipped"] == nil {
			t.Errorf("focused prompt JSON must carry exactly {prompts,skipped}:\n%s", out)
		}
	}
}

func TestCompactJSON_ResolveReport(t *testing.T) {
	dir := t.TempDir()
	ckptPath, ckptHash := writeResolveFile(t, dir, "ckpt.safetensors", []byte("checkpoint bytes"))
	loraPath, loraHash := writeResolveFile(t, dir, "detail.safetensors", []byte("lora bytes"))
	versions, byHash := resolveFixture(ckptHash, loraHash)
	env, _ := resolveServer(t, versions, byHash)
	def, compact := runJSONModes(t, env, func(args ...string) error {
		return runResolveCmd(t, env, args...)
	}, ckptPath, loraPath)
	assertCompactJSONContract(t, def, compact)
	if !strings.Contains(compact, `"ready":true`) {
		t.Errorf("compact resolve report must keep the verdict:\n%s", compact)
	}
}

func TestCompactJSON_ProxyStatus(t *testing.T) {
	g, buf := newProxyTestGlobals(t)
	if err := config.Save(config.Config{Token: "t", Proxy: "http://p:1", GithubProxy: "http://gh:2"}); err != nil {
		t.Fatalf("seed config: %v", err)
	}
	if err := runProxyCmd(t, g, "--json", "get"); err != nil {
		t.Fatalf("json get: %v", err)
	}
	def := buf.String()
	buf.Reset()
	if err := runProxyCmd(t, g, "--json=compact", "get"); err != nil {
		t.Fatalf("json=compact get: %v", err)
	}
	assertCompactJSONContract(t, def, buf.String())
}

// TestCompactJSON_ProxySet pins the set result bytes against the stdlib
// MarshalIndent of the same result DTO (the repo's established byte-anchor
// pattern) and derives compact from them.
func TestCompactJSON_ProxySet(t *testing.T) {
	g, buf := newProxyTestGlobals(t)
	const raw = "http://127.0.0.1:7890"
	if err := runProxyCmd(t, g, "--json", "set", raw); err != nil {
		t.Fatalf("json set: %v", err)
	}
	def := buf.String()
	want, err := json.MarshalIndent(proxyResultJSON{Status: "set", Proxy: raw, Config: config.Path()}, "", "  ")
	if err != nil {
		t.Fatalf("marshal expected result: %v", err)
	}
	if def != string(want)+"\n" {
		t.Errorf("proxy set default bytes drifted:\n got %q\nwant %q", def, string(want)+"\n")
	}
	buf.Reset()
	if err := runProxyCmd(t, g, "--json=compact", "set", raw); err != nil {
		t.Fatalf("json=compact set: %v", err)
	}
	assertCompactJSONContract(t, def, buf.String())
}

func TestCompactJSON_ProxyUnset(t *testing.T) {
	g, buf := newProxyTestGlobals(t)
	if err := config.Save(config.Config{Token: "t", Proxy: "http://p:1"}); err != nil {
		t.Fatalf("seed config: %v", err)
	}
	if err := runProxyCmd(t, g, "--json", "unset"); err != nil {
		t.Fatalf("json unset: %v", err)
	}
	def := buf.String()
	buf.Reset()
	if err := runProxyCmd(t, g, "--json=compact", "unset"); err != nil {
		t.Fatalf("json=compact unset: %v", err)
	}
	assertCompactJSONContract(t, def, buf.String())
}

// TestCompactJSON_SyncRows covers both compact spellings: the global
// --json=compact and the explicit --format json combination must emit the
// identical compact row array (C-AC4).
func TestCompactJSON_SyncRows(t *testing.T) {
	setCacheDir(t, t.TempDir())
	t.Setenv("CIV_NO_CACHE", "")
	dataDir := t.TempDir()
	writeSyncFile(t, dataDir, "a.safetensors", "registered")
	writeSyncFile(t, dataDir, "b.safetensors", "unknown")
	env := newTestEnv(t, syncRouteHandler(map[string]string{hashOf("registered"): syncVersionBody}))

	if err := runSyncCmd(t, env, dataDir, "--json"); err != nil {
		t.Fatalf("sync --json: %v", err)
	}
	def := env.buf.String()
	env.buf.Reset()
	if err := runSyncCmd(t, env, dataDir, "--json=compact"); err != nil {
		t.Fatalf("sync --json=compact: %v", err)
	}
	compact := env.buf.String()
	assertCompactJSONContract(t, def, compact)

	env.buf.Reset()
	if err := runSyncCmd(t, env, dataDir, "--format", "json", "--json=compact"); err != nil {
		t.Fatalf("sync --format json --json=compact: %v", err)
	}
	if env.buf.String() != compact {
		t.Errorf("--format json --json=compact must equal --json=compact output:\n got %q\nwant %q", env.buf.String(), compact)
	}
}

// TestRenderSync_JSONBytes pins the sync JSON row contract with a
// hand-written literal for the default and its compaction for the compact
// mode, independent of any filesystem or network state.
func TestRenderSync_JSONBytes(t *testing.T) {
	rows := []syncRow{{
		File: "a.safetensors", Status: "found", Model: "M", Version: "v1",
		Base: "SD 1.5", Triggers: 2, Pickle: "Success", Virus: "Success",
		ModelURL: "https://civitai.com/models/1", VersionID: 9,
	}}
	const wantDefault = `[
  {
    "file": "a.safetensors",
    "status": "found",
    "model": "M",
    "version": "v1",
    "base": "SD 1.5",
    "triggers": 2,
    "pickle": "Success",
    "virus": "Success",
    "modelUrl": "https://civitai.com/models/1",
    "versionId": 9
  }
]
`
	const wantCompact = `[{"file":"a.safetensors","status":"found","model":"M","version":"v1","base":"SD 1.5","triggers":2,"pickle":"Success","virus":"Success","modelUrl":"https://civitai.com/models/1","versionId":9}]` + "\n"
	var def, compact bytes.Buffer
	if err := renderSync(&def, rows, "json", false); err != nil {
		t.Fatalf("renderSync default: %v", err)
	}
	if err := renderSync(&compact, rows, "json", true); err != nil {
		t.Fatalf("renderSync compact: %v", err)
	}
	if def.String() != wantDefault {
		t.Errorf("sync JSON default bytes drifted:\n got %q\nwant %q", def.String(), wantDefault)
	}
	if compact.String() != wantCompact {
		t.Errorf("sync JSON compact bytes drifted:\n got %q\nwant %q", compact.String(), wantCompact)
	}
	assertCompactJSONContract(t, def.String(), compact.String())
}

// TestRenderSync_TableCSVIgnoreCompact pins that the human and CSV
// renderers produce identical bytes regardless of the compact parameter.
func TestRenderSync_TableCSVIgnoreCompact(t *testing.T) {
	rows := []syncRow{{
		File: "a.safetensors", Status: "found", Model: "M", Version: "v1",
		Base: "SD 1.5", Triggers: 2, Pickle: "Success", Virus: "Success",
		ModelURL: "https://civitai.com/models/1", VersionID: 9,
	}}
	for _, format := range []string{"table", "csv"} {
		var a, b bytes.Buffer
		if err := renderSync(&a, rows, format, false); err != nil {
			t.Fatalf("renderSync %s: %v", format, err)
		}
		if err := renderSync(&b, rows, format, true); err != nil {
			t.Fatalf("renderSync %s compact: %v", format, err)
		}
		if a.String() != b.String() {
			t.Errorf("%s output must ignore the compact parameter:\n false %q\n true %q", format, a.String(), b.String())
		}
	}
}

// TestRenderPrompts_Compact pins the shared prompt view: hand-written
// default and compact bytes for a minimal image set, and a text mode that
// ignores the compact parameter.
func TestRenderPrompts_Compact(t *testing.T) {
	images := []api.Image{
		{URL: "u1", Meta: &api.ImageMeta{Prompt: "p1", Steps: json.Number("20")}},
		{URL: "u2", Meta: nil},
	}
	const wantDefault = `{
  "prompts": [
    {
      "index": 1,
      "url": "u1",
      "prompt": "p1",
      "steps": 20
    }
  ],
  "skipped": 1
}
`
	const wantCompact = `{"prompts":[{"index":1,"url":"u1","prompt":"p1","steps":20}],"skipped":1}` + "\n"
	var def, compact bytes.Buffer
	if err := renderPrompts(&def, images, true, false); err != nil {
		t.Fatalf("renderPrompts default: %v", err)
	}
	if err := renderPrompts(&compact, images, true, true); err != nil {
		t.Fatalf("renderPrompts compact: %v", err)
	}
	if def.String() != wantDefault {
		t.Errorf("prompt JSON default bytes drifted:\n got %q\nwant %q", def.String(), wantDefault)
	}
	if compact.String() != wantCompact {
		t.Errorf("prompt JSON compact bytes drifted:\n got %q\nwant %q", compact.String(), wantCompact)
	}
	assertCompactJSONContract(t, def.String(), compact.String())

	var textA, textB bytes.Buffer
	if err := renderPrompts(&textA, images, false, false); err != nil {
		t.Fatalf("renderPrompts text: %v", err)
	}
	if err := renderPrompts(&textB, images, false, true); err != nil {
		t.Fatalf("renderPrompts text compact: %v", err)
	}
	if textA.String() != textB.String() {
		t.Errorf("text mode must ignore the compact parameter:\n false %q\n true %q", textA.String(), textB.String())
	}
}
