package main

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestFindPiRefs(t *testing.T) {
	md := "[a](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L172)\n" +
		"[b](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/x.ts#L390-L479)\n" +
		"[c](https://github.com/earendil-works/pi/blob/v1.7.0/package.json)\n" +
		"[d](https://github.com/earendil-works/pi/blob/main/README.md)\n"
	want := []PiRef{
		{Ref: "v1.7.0", Path: "packages/agent/src/agent-loop.ts", Line: 172},
		{Ref: "v1.7.0", Path: "packages/ai/src/x.ts", Line: 390, EndLine: 479},
		{Ref: "v1.7.0", Path: "package.json"},
		{Ref: "main", Path: "README.md"},
	}
	if got := FindPiRefs([]byte(md)); !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	// The -c flags keep the reader's global signing and hook settings out of the test repository.
	isolated := []string{"-C", dir, "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false", "-c", "core.hooksPath=/dev/null"}
	out, err := exec.Command("git", append(isolated, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestCheckPiRefs(t *testing.T) {
	repo := t.TempDir()
	git(t, repo, "init")
	git(t, repo, "config", "user.name", "test")
	git(t, repo, "config", "user.email", "test@example.com")
	writeTree(t, repo, map[string]string{"src/f.ts": "1\n2\n3\n"})
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-m", "init")
	git(t, repo, "tag", "v9.9.9")
	commit := git(t, repo, "rev-parse", "v9.9.9^{commit}")

	ref := func(r, path string, line int) []PiRef { return []PiRef{{Ref: r, Path: path, Line: line}} }
	tests := []struct {
		name   string
		refs   []PiRef
		repo   string
		commit string
		want   string // substring of the single expected problem; empty means none
	}{
		{"valid", ref("v9.9.9", "src/f.ts", 3), repo, commit, ""},
		{"no line", ref("v9.9.9", "src/f.ts", 0), repo, commit, ""},
		{"wrong ref", ref("main", "src/f.ts", 3), repo, commit, "link does not point at v9.9.9"},
		{"missing file", ref("v9.9.9", "src/nope.ts", 0), repo, commit, "src/nope.ts"},
		{"line past end", ref("v9.9.9", "src/f.ts", 4), repo, commit, "line 4"},
		{"end line past end", []PiRef{{Ref: "v9.9.9", Path: "src/f.ts", Line: 2, EndLine: 5}}, repo, commit, "line 5"},
		{"tag moved", ref("v9.9.9", "src/f.ts", 3), repo, strings.Repeat("0", 40), strings.Repeat("0", 40)},
		{"empty repo checks only ref", ref("main", "src/nope.ts", 99), "", commit, "link does not point at v9.9.9"},
		{"empty repo valid ref", ref("v9.9.9", "src/nope.ts", 99), "", commit, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			problems := checkPiRefsAt(tc.refs, tc.repo, "v9.9.9", tc.commit)
			if tc.want == "" {
				if len(problems) != 0 {
					t.Fatalf("want no problems, got %v", problems)
				}
				return
			}
			if len(problems) != 1 || !strings.Contains(problems[0], tc.want) {
				t.Fatalf("want one problem containing %q, got %v", tc.want, problems)
			}
			if tc.name == "tag moved" && !strings.Contains(problems[0], commit) {
				t.Fatalf("problem must name the actual commit %s: %v", commit, problems)
			}
		})
	}
}
