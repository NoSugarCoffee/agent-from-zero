package harness_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"afz/harness"
)

func TestExpandTemplate(t *testing.T) {
	cases := []struct{ name, body, args, want string }{
		{"positional", "Review $1 for $2.", "ch3 typos", "Review ch3 for typos."},
		{"all arguments", "[$@] [$ARGUMENTS]", "a  b   c", "[a b c] [a b c]"},
		{"double quotes group words", "1=$1 2=$2", `第3章 "错别字和链接"`, "1=第3章 2=错别字和链接"},
		{"single quotes group words", "1=$1 2=$2", `'a b' "c 'd'"`, "1=a b 2=c 'd'"},
		{"quotes inside a word", "$1|$2", `x"y z"w v`, "xy zw|v"},
		{"missing arguments become empty", "<$1><$2><$9><$@>", "", "<><><><>"},
		{"only one digit", "$10", "a", "a0"},
		{"other dollars stay", "$ $x $0 $", "a", "$ $x $0 $"},
		{"arguments are not expanded again", "$1", "$2 b", "$2"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := harness.ExpandTemplate(c.body, c.args); got != c.want {
				t.Errorf("ExpandTemplate(%q, %q) = %q, want %q", c.body, c.args, got, c.want)
			}
		})
	}
}

func writeTemplate(t *testing.T, cwd, name, content string) {
	t.Helper()
	writeFile(t, filepath.Join(cwd, ".afz", "prompts", name), content)
}

func TestLoadPromptTemplates(t *testing.T) {
	cwd := t.TempDir()
	writeTemplate(t, cwd, "review.md", "---\ndescription: Review a chapter.\n---\nReview $1, focusing on $2.\n")
	writeTemplate(t, cwd, "explain.md", "\n\n  "+strings.Repeat("解", 70)+"  \nsecond line\n")
	writeTemplate(t, cwd, "short.md", "Say hi.")
	writeTemplate(t, cwd, "broken.md", "---\nnope\n---\nbody\n")
	writeTemplate(t, cwd, "notes.txt", "not a template")
	for _, filename := range []string{".md", "book review.md", "wide　space.md"} {
		writeTemplate(t, cwd, filename, "Review.")
	}

	templates, diagnostics, err := harness.LoadPromptTemplates(cwd)
	if err != nil {
		t.Fatalf("LoadPromptTemplates returned %v", err)
	}
	want := []harness.PromptTemplate{
		{Name: "explain", Description: strings.Repeat("解", 60), Body: strings.Repeat("解", 70) + "  \nsecond line"},
		{Name: "review", Description: "Review a chapter.", Body: "Review $1, focusing on $2."},
		{Name: "short", Description: "Say hi.", Body: "Say hi."},
	}
	if !reflect.DeepEqual(templates, want) {
		t.Errorf("templates are\n%#v\nwant\n%#v", templates, want)
	}
	wantDiagnostics := []harness.SkillDiagnostic{
		{Path: ".afz/prompts/.md", Message: "template name must be nonempty and contain no whitespace; skipped"},
		{Path: ".afz/prompts/book review.md", Message: "template name must be nonempty and contain no whitespace; skipped"},
		{Path: ".afz/prompts/broken.md", Message: `frontmatter line 2: want "key: value", got "nope"; skipped`},
		{Path: ".afz/prompts/wide　space.md", Message: "template name must be nonempty and contain no whitespace; skipped"},
	}
	if !reflect.DeepEqual(diagnostics, wantDiagnostics) {
		t.Errorf("diagnostics are %#v, want %#v", diagnostics, wantDiagnostics)
	}
}

func TestLoadPromptTemplatesSkipsBuiltinNames(t *testing.T) {
	cwd := t.TempDir()
	for _, name := range harness.BuiltinCommands {
		writeTemplate(t, cwd, name+".md", "x")
	}
	writeTemplate(t, cwd, "review.md", "Review.")

	templates, diagnostics, err := harness.LoadPromptTemplates(cwd)
	if err != nil {
		t.Fatalf("LoadPromptTemplates returned %v", err)
	}
	if len(templates) != 1 || templates[0].Name != "review" {
		t.Errorf("templates are %#v, want only review", templates)
	}
	if len(diagnostics) != len(harness.BuiltinCommands) {
		t.Fatalf("diagnostics are %#v, want one per built-in command", diagnostics)
	}
	if want := (harness.SkillDiagnostic{Path: ".afz/prompts/branch.md", Message: "/branch is a built-in command; skipped"}); diagnostics[0] != want {
		t.Errorf("first diagnostic is %#v, want %#v", diagnostics[0], want)
	}
}

// A template is sent to the model, so one that resolves outside the working directory must not
// carry a file from there into the prompt.
func TestLoadPromptTemplatesSymlinks(t *testing.T) {
	cwd := tempDir(t)
	outside := tempDir(t)
	writeFile(t, filepath.Join(outside, "secret.md"), "outside")
	writeFile(t, filepath.Join(cwd, "docs", "inside.md"), "inside")
	writeTemplate(t, cwd, "plain.md", "plain")
	links := map[string]string{
		filepath.Join(cwd, ".afz", "prompts", "inside.md"): filepath.Join(cwd, "docs", "inside.md"),
		filepath.Join(cwd, ".afz", "prompts", "secret.md"): filepath.Join(outside, "secret.md"),
	}
	for link, target := range links {
		if err := os.Symlink(target, link); err != nil {
			t.Skipf("cannot create symlinks here: %v", err)
		}
	}

	templates, diagnostics, err := harness.LoadPromptTemplates(cwd)
	if err != nil {
		t.Fatalf("LoadPromptTemplates returned %v", err)
	}
	want := []harness.PromptTemplate{
		{Name: "inside", Description: "inside", Body: "inside"},
		{Name: "plain", Description: "plain", Body: "plain"},
	}
	if !reflect.DeepEqual(templates, want) {
		t.Errorf("templates are %#v, want %#v", templates, want)
	}
	wantDiagnostics := []harness.SkillDiagnostic{
		{Path: ".afz/prompts/secret.md", Message: "the file resolves outside the working directory; skipped"},
	}
	if !reflect.DeepEqual(diagnostics, wantDiagnostics) {
		t.Errorf("diagnostics are %#v, want %#v", diagnostics, wantDiagnostics)
	}
}

func TestLoadPromptTemplatesWithoutDirectory(t *testing.T) {
	templates, diagnostics, err := harness.LoadPromptTemplates(t.TempDir())
	if err != nil || len(templates) != 0 || len(diagnostics) != 0 {
		t.Errorf("LoadPromptTemplates returned %v, %v, %v; want nothing and no error", templates, diagnostics, err)
	}
}
