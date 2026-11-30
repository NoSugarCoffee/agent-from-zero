package main

import (
	"strings"
	"testing"
)

func TestParseDemoBlock(t *testing.T) {
	got, found := ParseDemoBlock([]byte("text\n```demo\nline 1\nline 2\n```\nmore\n"))
	if !found || got != "line 1\nline 2\n" {
		t.Fatalf("got %q, %v", got, found)
	}
	if got, found := ParseDemoBlock([]byte("```go\nx\n```\n")); found || got != "" {
		t.Fatalf("got %q, %v; want empty, false", got, found)
	}
}

func demoChapter(t *testing.T, block string) Chapter {
	t.Helper()
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"go.mod":       validGoMod,
		"demo/main.go": "package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(\"hello\") }\n",
		"README.md":    "```demo\n" + block + "\n```\n",
	})
	return Chapter{Name: "01-x", Dir: dir, HasCode: true}
}

func TestCheckDemoOutput(t *testing.T) {
	if problems := CheckDemoOutput(demoChapter(t, "hello")); len(problems) != 0 {
		t.Fatalf("want no problems, got %v", problems)
	}
	problems := CheckDemoOutput(demoChapter(t, "bye"))
	if len(problems) != 1 || !strings.Contains(problems[0], "bye") || !strings.Contains(problems[0], "hello") {
		t.Fatalf("want one problem with expected and actual output, got %v", problems)
	}
}
