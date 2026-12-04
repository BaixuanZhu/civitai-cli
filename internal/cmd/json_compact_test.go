package cmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"civitai-cli/internal/api"
	"civitai-cli/internal/testutil"
)

// assertCompactJSONContract pins the --json=compact relationship for one
// command branch: the default output ends with exactly one LF, the compact
// output is a single line ending with exactly one LF, the compact bytes
// equal json.Compact(default bytes) plus that LF, and both parse to the
// same JSON value. The default bytes themselves are anchored separately —
// either by a hand-written literal or by an expectation lifted from the
// pre-existing per-command tests — never by re-running the writer.
func assertCompactJSONContract(t *testing.T, defaultOut, compactOut string) {
	t.Helper()
	if !strings.HasSuffix(defaultOut, "\n") || strings.HasSuffix(defaultOut, "\n\n") {
		t.Fatalf("default output must end with exactly one LF: %q", tail(defaultOut))
	}
	if !strings.HasSuffix(compactOut, "\n") || strings.Count(compactOut, "\n") != 1 {
		t.Fatalf("compact output must be one line with exactly one trailing LF: %q", tail(compactOut))
	}
	var squeezed bytes.Buffer
	if err := json.Compact(&squeezed, []byte(strings.TrimSuffix(defaultOut, "\n"))); err != nil {
		t.Fatalf("default output must be valid JSON: %v", err)
	}
	if compactOut != squeezed.String()+"\n" {
		t.Errorf("compact output must equal json.Compact(default)+LF:\n compact %q\n default-derived %q", tail(compactOut), tail(squeezed.String()+"\n"))
	}
	var a, b any
	if err := json.Unmarshal([]byte(defaultOut), &a); err != nil {
		t.Fatalf("default output must parse: %v", err)
	}
	if err := json.Unmarshal([]byte(compactOut), &b); err != nil {
		t.Fatalf("compact output must parse: %v", err)
	}
	aj, err := json.Marshal(a)
	if err != nil {
		t.Fatalf("re-marshal default value: %v", err)
	}
	bj, err := json.Marshal(b)
	if err != nil {
		t.Fatalf("re-marshal compact value: %v", err)
	}
	if !bytes.Equal(aj, bj) {
		t.Errorf("default and compact must parse to the same value:\n default %s\n compact %s", aj, bj)
	}
}

// tail bounds failure output so a huge payload cannot flood the log.
func tail(s string) string {
	const max = 400
	if len(s) <= max {
		return s
	}
	return "..." + s[len(s)-max:]
}

// runJSONModes runs one command twice against the same env — once with
// --json, once with --json=compact — and returns both outputs.
func runJSONModes(t *testing.T, env *testEnv, run func(args ...string) error, args ...string) (string, string) {
	t.Helper()
	env.buf.Reset()
	if err := run(append(append([]string{}, args...), "--json")...); err != nil {
		t.Fatalf("%v --json: %v", args, err)
	}
	defaultOut := env.buf.String()
	env.buf.Reset()
	if err := run(append(append([]string{}, args...), "--json=compact")...); err != nil {
		t.Fatalf("%v --json=compact: %v", args, err)
	}
	return defaultOut, env.buf.String()
}

func TestCompactJSON_SearchEnvelope(t *testing.T) {
	env := newTestEnv(t, fixtureHandler(t, map[string]string{
		"/models": "models_search_anima.json",
	}))
	def, compact := runJSONModes(t, env, func(args ...string) error {
		return runSearchCmd(t, env, args...)
	}, "anima")
	assertCompactJSONContract(t, def, compact)
	// The default stays the versioned envelope the existing tests pin.
	for _, out := range []string{def, compact} {
		if !strings.Contains(out, `"civ.search/v1"`) || !strings.Contains(out, `"modelSearch"`) {
			t.Errorf("search JSON must keep the compact envelope markers:\n%s", out)
		}
	}
}

func TestCompactJSON_SearchEmptyItems(t *testing.T) {
	env := newTestEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"items":[],"metadata":{}}`))
	})
	def, compact := runJSONModes(t, env, func(args ...string) error {
		return runSearchCmd(t, env, args...)
	}, "nothingmatches")
	assertCompactJSONContract(t, def, compact)
	if !strings.Contains(def, `"items": []`) || !strings.Contains(compact, `"items":[]`) {
		t.Errorf("empty items must stay [] in both modes:\ndef %s\ncompact %s", def, compact)
	}
}

// TestCompactJSON_SearchFullRawVerbatim lifts the pre-existing full-view
// byte expectation (the verbatim upstream items array) and proves compact
// mode only removes whitespace from those same bytes.
func TestCompactJSON_SearchFullRawVerbatim(t *testing.T) {
	fixture := testutil.LoadFixture(t, "models_search_anima.json")
	env := newTestEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write(fixture)
	})
	def, compact := runJSONModes(t, env, func(args ...string) error {
		return runSearchCmd(t, env, args...)
	}, "anima", "--view", "full")
	wantItems, err := api.ModelsRawItems(fixture)
	if err != nil {
		t.Fatalf("extract expected items: %v", err)
	}
	// Expectation lifted from TestSearch_JSONViewFullVerbatim.
	if def != string(wantItems)+"\n" {
		t.Errorf("--view full default must stay the verbatim items array")
	}
	assertCompactJSONContract(t, def, compact)
}

// TestCompactJSON_SearchFullRawPreservesSpellings drives the raw path with
// a synthetic body whose number spellings and escapes a float64 round-trip
// would destroy; compact mode must preserve them byte-for-byte.
func TestCompactJSON_SearchFullRawPreservesSpellings(t *testing.T) {
	body := `{"items":[{"id":1,"score":0.10,"big":9007199254740993,` +
		`"name":"line1\nline2,\"quoted\"","uni":"模型"}],"metadata":{}}`
	env := newTestEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(body))
	})
	def, compact := runJSONModes(t, env, func(args ...string) error {
		return runSearchCmd(t, env, args...)
	}, "q", "--view", "full")
	// Default is the verbatim items slice of the synthetic body.
	wantItems, err := api.ModelsRawItems([]byte(body))
	if err != nil {
		t.Fatalf("extract expected items: %v", err)
	}
	if def != string(wantItems)+"\n" {
		t.Errorf("full default must be the verbatim items array:\n got %q\nwant %q", def, string(wantItems)+"\n")
	}
	for _, want := range []string{`"score":0.10`, `"big":9007199254740993`, `"name":"line1\nline2,\"quoted\""`, `"uni":"模型"`} {
		if !strings.Contains(compact, want) {
			t.Errorf("compact full search must preserve %q:\n%s", want, compact)
		}
	}
	assertCompactJSONContract(t, def, compact)
}

func TestCompactJSON_ShowModel(t *testing.T) {
	env := newTestEnv(t, fixtureHandler(t, map[string]string{
		"/models/2458426": "models_2458426.json",
	}))
	def, compact := runJSONModes(t, env, func(args ...string) error {
		return runShowCmd(t, env, args...)
	}, "2458426")
	assertCompactJSONContract(t, def, compact)
	if !strings.Contains(compact, `"civ.show/v1"`) {
		t.Errorf("compact show must keep the envelope:\n%s", compact)
	}
}

// TestCompactJSON_ShowModelFull lifts the existing full-view byte
// expectation (stdlib MarshalIndent of the decoded model) for the default
// and derives compact from it.
func TestCompactJSON_ShowModelFull(t *testing.T) {
	fixture := testutil.LoadFixture(t, "models_2458426.json")
	env := newTestEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write(fixture)
	})
	def, compact := runJSONModes(t, env, func(args ...string) error {
		return runShowCmd(t, env, args...)
	}, "2458426", "--view", "full")
	// Expectation lifted from TestShow_JSONViewFullModel.
	m, err := api.ParseModel(fixture)
	if err != nil {
		t.Fatalf("legacy parse: %v", err)
	}
	want, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatalf("marshal legacy model: %v", err)
	}
	if def != string(want)+"\n" {
		t.Errorf("--view full default must reproduce the legacy decoded model exactly")
	}
	assertCompactJSONContract(t, def, compact)
}

func TestCompactJSON_ShowVersion(t *testing.T) {
	env := newTestEnv(t, fixtureHandler(t, map[string]string{
		"/model-versions/3263843": "version_3263843.json",
	}))
	def, compact := runJSONModes(t, env, func(args ...string) error {
		return runShowCmd(t, env, args...)
	}, "2458426", "-v", "3263843")
	assertCompactJSONContract(t, def, compact)
}

// TestCompactJSON_ShowVersionFull lifts the existing full-view byte
// expectation for the version drill-down.
func TestCompactJSON_ShowVersionFull(t *testing.T) {
	fixture := testutil.LoadFixture(t, "version_3263843.json")
	env := newTestEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write(fixture)
	})
	def, compact := runJSONModes(t, env, func(args ...string) error {
		return runShowCmd(t, env, args...)
	}, "2458426", "-v", "3263843", "--view", "full")
	// Expectation lifted from TestShow_JSONViewFullVersion.
	v, err := api.ParseVersion(fixture)
	if err != nil {
		t.Fatalf("legacy parse: %v", err)
	}
	want, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatalf("marshal legacy version: %v", err)
	}
	if def != string(want)+"\n" {
		t.Errorf("--view full default must reproduce the legacy decoded version exactly")
	}
	assertCompactJSONContract(t, def, compact)
}

// TestCompactJSON_ShowPrompts covers the shared show/vet prompt view; the
// default is anchored by the existing renderPrompts equality expectation.
func TestCompactJSON_ShowPrompts(t *testing.T) {
	env := newTestEnv(t, fixtureHandler(t, map[string]string{
		"/model-versions/3263843": "version_3263843.json",
	}))
	def, compact := runJSONModes(t, env, func(args ...string) error {
		return runShowCmd(t, env, args...)
	}, "2458426", "-v", "3263843", "--prompts")
	// Expectation lifted from TestVet_PromptsJSON's equality pattern: the
	// default output equals the shared focused renderer's non-compact result.
	raw := testutil.LoadFixture(t, "version_3263843.json")
	v, err := api.ParseVersion(raw)
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	var want bytes.Buffer
	if err := renderPrompts(&want, v.Images, true, false); err != nil {
		t.Fatalf("renderPrompts: %v", err)
	}
	if def != want.String() {
		t.Errorf("show --prompts --json default must equal the focused renderPrompts output")
	}
	assertCompactJSONContract(t, def, compact)
}

func TestCompactJSON_CompareModels(t *testing.T) {
	env := newTestEnv(t, compareRoutingHandler(&compareRouteCounter{}, map[string]string{
		"/models/1": `{"id":1,"name":"One","type":"Checkpoint","creator":{"username":"a"},"modelVersions":[]}`,
		"/models/2": `{"id":2,"name":"Two","type":"LORA","creator":{"username":"b"},"modelVersions":[]}`,
	}))
	def, compact := runJSONModes(t, env, func(args ...string) error {
		return compareRunCmd(t, env, args...)
	}, "models", "1", "2")
	assertCompactJSONContract(t, def, compact)
	if !strings.Contains(compact, `"schemaVersion":1`) {
		t.Errorf("compact compare must keep schemaVersion:\n%s", compact)
	}
}

// TestCompactJSON_CompareOptionalStates proves compare's custom
// Optional.MarshalJSON missing/null/value states survive compaction
// unchanged in both layouts.
func TestCompactJSON_CompareOptionalStates(t *testing.T) {
	env := newTestEnv(t, compareRoutingHandler(&compareRouteCounter{}, map[string]string{
		"/model-versions/1": `{"id":1,"modelId":7,"name":"v1","baseModel":"A","trainedWords":[],"files":[` +
			`{"id":11,"name":"a.safetensors","type":"Model","primary":true,"sizeKB":10.5,` +
			`"metadata":{"format":"SafeTensor","fp":"fp16"},"pickleScanResult":"Success","virusScanResult":"Success",` +
			`"hashes":{"SHA256":"AA"}}]}`,
		"/model-versions/2": `{"id":2,"modelId":7,"name":"v2","baseModel":"A","trainedWords":[],"files":[` +
			`{"id":12,"name":null,"type":"Model","primary":false,"sizeKB":10.5,` +
			`"metadata":{"format":"SafeTensor"},"pickleScanResult":null,"hashes":{}}]}`,
		"/models/7": `{"id":7,"name":"Parent","type":"Checkpoint","creator":{"username":"u"},` +
			`"allowNoCredit":true,"allowCommercialUse":["Image"],"allowDerivatives":true,"allowDifferentLicense":false}`,
	}))
	def, compact := runJSONModes(t, env, func(args ...string) error {
		return compareRunCmd(t, env, args...)
	}, "versions", "1", "2")
	assertCompactJSONContract(t, def, compact)
	for _, state := range []string{"value", "null", "missing"} {
		if !strings.Contains(def, `"state": "`+state+`"`) {
			t.Errorf("default compare output must carry an Optional %q state:\n%s", state, def)
		}
		if !strings.Contains(compact, `"state":"`+state+`"`) {
			t.Errorf("compact compare output must carry an Optional %q state:\n%s", state, compact)
		}
	}
}

// TestCompactJSON_Tags pins the whole default byte sequence by hand (the
// smallest JSON branch) and derives compact from it.
func TestCompactJSON_Tags(t *testing.T) {
	env := newTestEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(tagsBody))
	})
	def, compact := runJSONModes(t, env, func(args ...string) error {
		return runTagsCmd(t, env, args...)
	}, "ani")
	const wantDefault = "[\n  \"anime\",\n  \"anima\"\n]\n"
	if def != wantDefault {
		t.Errorf("tags default bytes drifted:\n got %q\nwant %q", def, wantDefault)
	}
	const wantCompact = `["anime","anima"]` + "\n"
	if compact != wantCompact {
		t.Errorf("tags compact bytes drifted:\n got %q\nwant %q", compact, wantCompact)
	}
	assertCompactJSONContract(t, def, compact)
}

func TestCompactJSON_RecipeSummary(t *testing.T) {
	env, _ := newRecipeFixtureEnv(t)
	def, compact := runJSONModes(t, env, func(args ...string) error {
		return runRecipeCmd(t, env, args...)
	}, "3263843")
	assertCompactJSONContract(t, def, compact)
	if !strings.Contains(compact, `"civ.recipe/v1"`) {
		t.Errorf("compact recipe summary must keep the envelope:\n%s", compact)
	}
}

func TestCompactJSON_RecipeExampleDetail(t *testing.T) {
	env, _ := newRecipeFixtureEnv(t)
	def, compact := runJSONModes(t, env, func(args ...string) error {
		return runRecipeCmd(t, env, args...)
	}, "3263843", "--example", "1")
	assertCompactJSONContract(t, def, compact)
}

func TestCompactJSON_RecipeCommunitySample(t *testing.T) {
	env, _ := newRecipeTestEnv(t, nil, map[string]string{recipeImagesPath: testCommunityFixtureBody()})
	def, compact := runJSONModes(t, env, func(args ...string) error {
		return runRecipeCmd(t, env, args...)
	}, "3263843", "--source", "community")
	assertCompactJSONContract(t, def, compact)
}

func TestCompactJSON_RecipeCommunityStackSummary(t *testing.T) {
	env, _ := newRecipeTestEnv(t, nil, map[string]string{recipeImagesPath: testCommunityStackBody()})
	def, compact := runJSONModes(t, env, func(args ...string) error {
		return runRecipeCmd(t, env, args...)
	}, "3263843", "--source", "community", "--stack-summary")
	assertCompactJSONContract(t, def, compact)
}

func TestCompactJSON_RecipeImageDetail(t *testing.T) {
	env, _ := newRecipeTestEnv(t, nil, map[string]string{recipeImagesPath: testCommunityDetailBody(1001)})
	def, compact := runJSONModes(t, env, func(args ...string) error {
		return runRecipeCmd(t, env, args...)
	}, "image", "1001")
	assertCompactJSONContract(t, def, compact)
}
