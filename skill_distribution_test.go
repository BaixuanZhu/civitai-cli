package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

// skillRoot is the on-disk location of the externally distributed product
// skill (task 12-04-external-civitai-cli-skill): the standard agent-skills
// layout that `npx skills add` discovers. The binary no longer embeds the
// skill, so these tests validate the public distribution content straight
// from the repository tree instead of from a go:embed FS.
const skillRoot = "skills/civitai-cli"

// skillManifest is the exact file set the distribution must carry — the
// three product files an external install copies (prd S-R1). A missing file
// breaks the install; an extra file would ship unreviewed content.
var skillManifest = []string{
	"SKILL.md",
	"references/civ-commands.md",
	"references/prompt-patterns.md",
}

// skillFrontmatterFields are the only frontmatter keys the agentskills.io
// portable contract allows; anything else is not portable across agents.
var skillFrontmatterFields = map[string]bool{
	"name": true, "description": true, "license": true,
	"compatibility": true, "metadata": true, "allowed-tools": true,
}

// skillNamePattern is the agentskills.io name grammar: kebab-case, at most
// 64 characters, and (checked separately) equal to the parent directory name.
var skillNamePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// referenceLinkPattern captures the backtick-quoted references/... resource
// links the SKILL.md Resources section carries.
var referenceLinkPattern = regexp.MustCompile("`(references/[A-Za-z0-9._/-]+)`")

// parseSkillFrontmatter splits content into its --- delimited frontmatter
// (top-level keys only; indented lines are nested values and skipped) and
// the Markdown body. ok is false when either delimiter is missing.
func parseSkillFrontmatter(content string) (fields map[string]string, body string, ok bool) {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(content, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return nil, "", false
	}
	end := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		return nil, "", false
	}
	fields = map[string]string{}
	for _, line := range lines[1:end] {
		if line != strings.TrimSpace(line) || !strings.Contains(line, ":") {
			continue
		}
		key, val, _ := strings.Cut(line, ":")
		fields[strings.TrimSpace(key)] = strings.TrimSpace(val)
	}
	return fields, strings.Join(lines[end+1:], "\n"), true
}

// validateSkillFrontmatter enforces the agentskills.io portable contract on
// the product skill's frontmatter plus the product pins of prd S-R2/S-R3:
// only the standard six fields; a kebab-case name of at most 64 characters
// equal to the directory name; a single-line description of at most 1024
// characters without angle brackets; the pinned license and allowed-tools
// values; a compatibility statement (required here — the skill is useless
// without a compatible civ executable, so the requirement must ship in the
// frontmatter) of at most 500 characters; and no metadata block, because
// version truth now lives in the Git ref plus the external lock file, not in
// install-time rendering. Every violation found is returned; empty means
// valid.
func validateSkillFrontmatter(fields map[string]string, dirName string) []string {
	var problems []string
	for key := range fields {
		if !skillFrontmatterFields[key] {
			problems = append(problems, "non-standard frontmatter field "+key)
		}
	}

	name := fields["name"]
	if name == "" {
		problems = append(problems, "name is required")
	} else {
		if name != dirName {
			problems = append(problems, "name "+name+" must equal the directory name "+dirName)
		}
		if !skillNamePattern.MatchString(name) || len(name) > 64 {
			problems = append(problems, "name "+name+" is not kebab-case within 64 chars")
		}
	}

	description := fields["description"]
	if description == "" {
		problems = append(problems, "description is required")
	} else {
		if n := utf8.RuneCountInString(description); n > 1024 {
			problems = append(problems, "description exceeds 1024 chars")
		}
		if strings.ContainsAny(description, "<>") {
			problems = append(problems, "description must not contain angle brackets")
		}
	}

	if fields["license"] != "MIT" {
		problems = append(problems, "license must stay MIT")
	}
	if fields["allowed-tools"] != "Bash(civ:*)" {
		problems = append(problems, "allowed-tools must stay Bash(civ:*) — the executable keeps the civ name")
	}

	compatibility := fields["compatibility"]
	if compatibility == "" {
		problems = append(problems, "compatibility is required: the civ-on-PATH and network prerequisites must ship in the frontmatter")
	} else {
		if n := utf8.RuneCountInString(compatibility); n > 500 {
			problems = append(problems, "compatibility exceeds 500 chars")
		}
		if !strings.Contains(compatibility, "civ") {
			problems = append(problems, "compatibility must name the civ executable prerequisite")
		}
	}

	if _, ok := fields["metadata"]; ok {
		problems = append(problems, "metadata must not be present: version truth is the Git ref plus the external lock file, never install-time rendering")
	}
	return problems
}

// missingSkillReferences returns the body's references/... links that do not
// resolve to regular files under root, so a renamed or deleted resource
// fails loudly instead of shipping a dead link.
func missingSkillReferences(root, body string) []string {
	var missing []string
	for _, m := range referenceLinkPattern.FindAllStringSubmatch(body, -1) {
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(m[1])))
		if err != nil || !info.Mode().IsRegular() {
			missing = append(missing, m[1])
		}
	}
	return missing
}

// readSkillFile reads one distribution file as LF-normalized text.
func readSkillFile(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(skillRoot, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

// TestSkillDistribution_Manifest pins the exact distribution file set (prd
// S-R1): the three product files exist, are non-empty, and nothing else
// hides under the skill root.
func TestSkillDistribution_Manifest(t *testing.T) {
	got := map[string]bool{}
	err := filepath.WalkDir(skillRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			rel, err := filepath.Rel(skillRoot, path)
			if err != nil {
				return err
			}
			got[filepath.ToSlash(rel)] = true
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", skillRoot, err)
	}

	want := map[string]bool{}
	for _, rel := range skillManifest {
		want[rel] = true
		if info, err := os.Stat(filepath.Join(skillRoot, filepath.FromSlash(rel))); err != nil || info.Size() == 0 {
			t.Errorf("manifest file %s missing or empty", rel)
		}
	}
	for rel := range want {
		if !got[rel] {
			t.Errorf("manifest file %s not found under %s", rel, skillRoot)
		}
	}
	for rel := range got {
		if !want[rel] {
			t.Errorf("unexpected file %s under %s (the distribution carries exactly the three product files)", rel, skillRoot)
		}
	}
}

// TestSkillDistribution_Frontmatter validates the real SKILL.md against the
// agentskills.io portable contract and the product pins (prd S-AC1).
func TestSkillDistribution_Frontmatter(t *testing.T) {
	fields, body, ok := parseSkillFrontmatter(readSkillFile(t, "SKILL.md"))
	if !ok {
		t.Fatalf("SKILL.md must open and close its frontmatter with --- delimiters")
	}
	for _, problem := range validateSkillFrontmatter(fields, filepath.Base(skillRoot)) {
		t.Errorf("frontmatter: %s", problem)
	}
	if lines := strings.Split(strings.TrimRight(body, "\n"), "\n"); len(lines) >= 500 {
		t.Errorf("body is %d lines, must be < 500", len(lines))
	}
}

// TestValidateSkillFrontmatter_RejectsInvalid is the negative guard: the
// validator must actually reject an invalid name, an overlong or
// angle-bracketed description, a non-standard field, a resurrected metadata
// block, and a missing compatibility statement — otherwise the contract
// test above proves nothing.
func TestValidateSkillFrontmatter_RejectsInvalid(t *testing.T) {
	valid := map[string]string{
		"name":          "civitai-cli",
		"description":   "Craft prompts with real Civitai data.",
		"license":       "MIT",
		"compatibility": "Requires a compatible civ executable on PATH.",
		"allowed-tools": "Bash(civ:*)",
	}
	if problems := validateSkillFrontmatter(valid, "civitai-cli"); len(problems) != 0 {
		t.Fatalf("valid frontmatter rejected: %v", problems)
	}

	cases := []struct {
		name   string
		mutate func(map[string]string)
	}{
		{"name mismatch", func(f map[string]string) { f["name"] = "civ-prompt" }},
		{"name not kebab-case", func(f map[string]string) { f["name"] = "civitai_cli" }},
		{"description angle brackets", func(f map[string]string) { f["description"] = "uses <lora:...> syntax" }},
		{"description too long", func(f map[string]string) { f["description"] = strings.Repeat("x", 1025) }},
		{"non-standard field", func(f map[string]string) { f["version"] = "1.0.0" }},
		{"metadata resurrected", func(f map[string]string) { f["metadata"] = "" }},
		{"compatibility missing", func(f map[string]string) { delete(f, "compatibility") }},
		{"allowed-tools drifted", func(f map[string]string) { f["allowed-tools"] = "Bash(civitai-cli:*)" }},
	}
	for _, tc := range cases {
		fields := map[string]string{}
		for k, v := range valid {
			fields[k] = v
		}
		tc.mutate(fields)
		if problems := validateSkillFrontmatter(fields, "civitai-cli"); len(problems) == 0 {
			t.Errorf("%s: validator accepted invalid frontmatter %v", tc.name, fields)
		}
	}
}

// TestSkillDistribution_References pins the Resources contract: the SKILL.md
// body links both reference files, and every references/... link resolves to
// a real file on disk (prd S-AC1).
func TestSkillDistribution_References(t *testing.T) {
	_, body, ok := parseSkillFrontmatter(readSkillFile(t, "SKILL.md"))
	if !ok {
		t.Fatalf("SKILL.md frontmatter delimiters missing")
	}
	links := referenceLinkPattern.FindAllStringSubmatch(body, -1)
	if len(links) != len(skillManifest)-1 {
		t.Errorf("SKILL.md links %d reference files, want %d", len(links), len(skillManifest)-1)
	}
	if missing := missingSkillReferences(skillRoot, body); len(missing) != 0 {
		t.Errorf("dead reference links: %v", missing)
	}
}

// TestMissingSkillReferences_DetectsDeadLinks is the negative guard for the
// resolver: a body linking a file that does not exist under the root must be
// reported, or the dead-link check above proves nothing.
func TestMissingSkillReferences_DetectsDeadLinks(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "references"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "references", "real.md"), []byte("x"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	body := "- `references/real.md` — present.\n- `references/gone.md` — missing.\n"
	missing := missingSkillReferences(root, body)
	if len(missing) != 1 || missing[0] != "references/gone.md" {
		t.Errorf("missingSkillReferences = %v, want exactly [references/gone.md]", missing)
	}
}

// TestSkillDistribution_NoStaleIdentity pins the rename and the external
// distribution contract (prd S-R2/S-R3): the old civ-prompt identity, the
// install-time __CIV_VERSION__ placeholder, and TODO residue must not
// survive in any distributed file, and the document title carries the new
// identity.
func TestSkillDistribution_NoStaleIdentity(t *testing.T) {
	for _, rel := range skillManifest {
		content := readSkillFile(t, rel)
		if strings.Contains(content, "civ-prompt") {
			t.Errorf("%s: stale civ-prompt identity remains", rel)
		}
		if strings.Contains(content, "__CIV_VERSION__") {
			t.Errorf("%s: __CIV_VERSION__ placeholder remains (external installs never render it)", rel)
		}
		if strings.Contains(content, "TODO") {
			t.Errorf("%s: TODO residue must not ship", rel)
		}
	}

	_, body, ok := parseSkillFrontmatter(readSkillFile(t, "SKILL.md"))
	if !ok {
		t.Fatalf("SKILL.md frontmatter delimiters missing")
	}
	title, _, _ := strings.Cut(strings.TrimLeft(body, "\n"), "\n")
	if title != "# civitai-cli" {
		t.Errorf("document title = %q, want %q", title, "# civitai-cli")
	}
}
