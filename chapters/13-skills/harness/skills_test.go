package harness_test

import (
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"afz/harness"
)

func TestParseFrontmatter(t *testing.T) {
	cases := []struct {
		name       string
		text       string
		wantFields map[string]string
		wantBody   string
	}{
		{
			name:       "plain values",
			text:       "---\nname: release-notes\ndescription:   Write release notes.  \n---\n# 步骤\n",
			wantFields: map[string]string{"name": "release-notes", "description": "Write release notes."},
			wantBody:   "# 步骤\n",
		},
		{
			name:       "quoted value keeps its colon and spaces",
			text:       "---\ndescription: \" Review: typos and links \"\n---\nbody",
			wantFields: map[string]string{"description": " Review: typos and links "},
			wantBody:   "body",
		},
		{
			name:       "blank lines and CRLF",
			text:       "---\r\nname: a\r\n\r\n---\r\nbody\r\n",
			wantFields: map[string]string{"name": "a"},
			wantBody:   "body\n",
		},
		{
			name:       "no frontmatter",
			text:       "Review $1.\n",
			wantFields: map[string]string{},
			wantBody:   "Review $1.\n",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fields, body, err := harness.ParseFrontmatter(c.text)
			if err != nil {
				t.Fatalf("ParseFrontmatter returned %v", err)
			}
			if !maps.Equal(fields, c.wantFields) {
				t.Errorf("fields are %v, want %v", fields, c.wantFields)
			}
			if body != c.wantBody {
				t.Errorf("body is %q, want %q", body, c.wantBody)
			}
		})
	}
}

func TestParseFrontmatterRejectsBadLines(t *testing.T) {
	cases := []struct{ name, text, want string }{
		{"not key: value", "---\nname: a\n- item\n---\n", `line 3: want "key: value", got "- item"`},
		{"empty key", "---\n: a\n---\n", `line 2: want "key: value", got ": a"`},
		{"unclosed", "---\nname: a\n", `no closing "---"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, _, err := harness.ParseFrontmatter(c.text)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("ParseFrontmatter returned %v, want an error containing %q", err, c.want)
			}
		})
	}
}

func writeSkill(t *testing.T, cwd, dir, content string) {
	t.Helper()
	writeFile(t, filepath.Join(cwd, ".afz", "skills", dir, "SKILL.md"), content)
}

func TestLoadSkillsRules(t *testing.T) {
	cwd := t.TempDir()
	writeSkill(t, cwd, "zeta", "---\ndescription: \" Last by name. \"\n---\nZ\n")
	writeSkill(t, cwd, "alpha", "---\nname: alpha\ndescription: First by name.\n---\nA\n")
	writeSkill(t, cwd, "renamed", "---\nname: other\ndescription: Name differs from the directory.\n---\n")
	writeSkill(t, cwd, "Bad_Name", "---\ndescription: Invalid name.\n---\n")
	writeSkill(t, cwd, "no-description", "---\nname: no-description\n---\nbody\n")
	writeSkill(t, cwd, "blank", "---\ndescription: \" 　\"\n---\nbody\n")
	writeSkill(t, cwd, "broken", "---\nnot a field\n---\n")
	writeSkill(t, cwd, "long", "---\ndescription: "+strings.Repeat("x", 1025)+"\n---\n")
	// Sorted after "alpha", so it is the duplicate that is dropped.
	writeSkill(t, cwd, "beta", "---\nname: alpha\ndescription: Duplicate.\n---\n")
	// A directory without SKILL.md and a loose file are not skills.
	writeFile(t, filepath.Join(cwd, ".afz", "skills", "empty", "notes.md"), "x")
	writeFile(t, filepath.Join(cwd, ".afz", "skills", "README.md"), "x")

	skills, diagnostics, err := harness.LoadSkills(cwd)
	if err != nil {
		t.Fatalf("LoadSkills returned %v", err)
	}
	want := []harness.Skill{
		{Name: "Bad_Name", Description: "Invalid name.", Location: ".afz/skills/Bad_Name/SKILL.md", Dir: ".afz/skills/Bad_Name"},
		{Name: "alpha", Description: "First by name.", Location: ".afz/skills/alpha/SKILL.md", Dir: ".afz/skills/alpha"},
		{Name: "long", Description: strings.Repeat("x", 1025), Location: ".afz/skills/long/SKILL.md", Dir: ".afz/skills/long"},
		{Name: "other", Description: "Name differs from the directory.", Location: ".afz/skills/renamed/SKILL.md", Dir: ".afz/skills/renamed"},
		{Name: "zeta", Description: " Last by name. ", Location: ".afz/skills/zeta/SKILL.md", Dir: ".afz/skills/zeta"},
	}
	if !reflect.DeepEqual(skills, want) {
		t.Errorf("skills are\n%#v\nwant\n%#v", skills, want)
	}
	wantDiagnostics := []harness.SkillDiagnostic{
		{Path: ".afz/skills/Bad_Name/SKILL.md", Message: "name must be lowercase letters, digits and hyphens"},
		{Path: ".afz/skills/beta/SKILL.md", Message: `name "alpha" differs from the directory name "beta"`},
		{Path: ".afz/skills/beta/SKILL.md", Message: `name "alpha" is already used by .afz/skills/alpha/SKILL.md; skipped`},
		{Path: ".afz/skills/blank/SKILL.md", Message: "description is required; skipped"},
		{Path: ".afz/skills/broken/SKILL.md", Message: `frontmatter line 2: want "key: value", got "not a field"; skipped`},
		{Path: ".afz/skills/long/SKILL.md", Message: "description is longer than 1024 characters (1025)"},
		{Path: ".afz/skills/no-description/SKILL.md", Message: "description is required; skipped"},
		{Path: ".afz/skills/renamed/SKILL.md", Message: `name "other" differs from the directory name "renamed"`},
	}
	if !reflect.DeepEqual(diagnostics, wantDiagnostics) {
		t.Errorf("diagnostics are\n%#v\nwant\n%#v", diagnostics, wantDiagnostics)
	}
}

func TestLoadSkillsNameRules(t *testing.T) {
	cases := []struct{ name, want string }{
		{"-lead", "name must not start or end with a hyphen"},
		{"trail-", "name must not start or end with a hyphen"},
		{"two--hyphens", "name must not contain two hyphens in a row"},
		{strings.Repeat("a", 65), "name is longer than 64 characters (65)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cwd := t.TempDir()
			writeSkill(t, cwd, "skill", "---\nname: "+c.name+"\ndescription: d\n---\n")
			skills, diagnostics, err := harness.LoadSkills(cwd)
			if err != nil {
				t.Fatalf("LoadSkills returned %v", err)
			}
			if len(skills) != 1 || skills[0].Name != c.name {
				t.Errorf("skills are %#v, want the one skill loaded with its name", skills)
			}
			var messages []string
			for _, d := range diagnostics {
				messages = append(messages, d.Message)
			}
			if len(messages) == 0 || messages[0] != c.want {
				t.Errorf("diagnostics are %q, want %q first", messages, c.want)
			}
		})
	}
}

func TestLoadSkillsWithoutDirectory(t *testing.T) {
	skills, diagnostics, err := harness.LoadSkills(t.TempDir())
	if err != nil || len(skills) != 0 || len(diagnostics) != 0 {
		t.Errorf("LoadSkills returned %v, %v, %v; want nothing and no error", skills, diagnostics, err)
	}
}

func TestParseFrontmatterStripsBOM(t *testing.T) {
	fields, body, err := harness.ParseFrontmatter("\uFEFF---\ndescription: d\n---\nbody")
	if err != nil || fields["description"] != "d" || body != "body" {
		t.Errorf("ParseFrontmatter returned %v, %q, %v; want the description and the body", fields, body, err)
	}
}

// Review Focus 5: a skill is listed only if read, which resolves symlinks and stays inside the
// working directory, can open its file.
func TestLoadSkillsSymlinks(t *testing.T) {
	cwd := tempDir(t)
	outside := tempDir(t)
	writeFile(t, filepath.Join(outside, "shared", "SKILL.md"), "---\ndescription: Outside.\n---\n")
	writeFile(t, filepath.Join(cwd, "docs", "inside", "SKILL.md"), "---\ndescription: Inside.\n---\n")
	writeFile(t, filepath.Join(cwd, ".afz", "skills", "plain", "SKILL.md"), "---\ndescription: Plain.\n---\n")
	writeFile(t, filepath.Join(outside, "file", "SKILL.md"), "---\ndescription: Outside file.\n---\n")
	writeFile(t, filepath.Join(cwd, ".afz", "skills", "file", "notes.md"), "x")
	links := map[string]string{
		filepath.Join(cwd, ".afz", "skills", "inside"):           filepath.Join(cwd, "docs", "inside"),
		filepath.Join(cwd, ".afz", "skills", "shared"):           filepath.Join(outside, "shared"),
		filepath.Join(cwd, ".afz", "skills", "file", "SKILL.md"): filepath.Join(outside, "file", "SKILL.md"),
	}
	for link, target := range links {
		if err := os.Symlink(target, link); err != nil {
			t.Skipf("cannot create symlinks here: %v", err)
		}
	}

	skills, diagnostics, err := harness.LoadSkills(cwd)
	if err != nil {
		t.Fatalf("LoadSkills returned %v", err)
	}
	var names []string
	for _, s := range skills {
		names = append(names, s.Name)
	}
	if want := []string{"inside", "plain"}; !slices.Equal(names, want) {
		t.Errorf("skills are %v, want %v", names, want)
	}
	want := []harness.SkillDiagnostic{
		{Path: ".afz/skills/file/SKILL.md", Message: "SKILL.md resolves outside the working directory; skipped"},
		{Path: ".afz/skills/shared/SKILL.md", Message: "SKILL.md resolves outside the working directory; skipped"},
	}
	if !reflect.DeepEqual(diagnostics, want) {
		t.Errorf("diagnostics are %#v, want %#v", diagnostics, want)
	}
}

func TestLoadSkillsSymlinkedSkillsDirectoryOutside(t *testing.T) {
	cwd := tempDir(t)
	outside := tempDir(t)
	writeFile(t, filepath.Join(outside, "release-notes", "SKILL.md"), "---\ndescription: d\n---\n")
	writeFile(t, filepath.Join(cwd, ".afz", "keep"), "")
	if err := os.Symlink(outside, filepath.Join(cwd, ".afz", "skills")); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}
	skills, diagnostics, err := harness.LoadSkills(cwd)
	if err != nil || len(skills) != 0 || len(diagnostics) != 1 ||
		diagnostics[0].Message != "SKILL.md resolves outside the working directory; skipped" {
		t.Errorf("LoadSkills returned %v, %v, %v; want no skill and one outside diagnostic", skills, diagnostics, err)
	}
}
