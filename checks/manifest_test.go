package main

import (
	"slices"
	"strings"
	"testing"
)

func TestParseManifest(t *testing.T) {
	readme := "## 8. 本章改动的文件\n\n```changes\nA ai/openai.go\nM demo/main.go\nD old.go\n```\n"
	got, err := ParseManifest([]byte(readme))
	if err != nil {
		t.Fatal(err)
	}
	want := []Change{{'A', "ai/openai.go"}, {'M', "demo/main.go"}, {'D', "old.go"}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	if _, err := ParseManifest([]byte("# no block\n")); err == nil {
		t.Fatal("a README without a changes block must be an error")
	}
	_, err = ParseManifest([]byte("```changes\nX bad/line.go\n```\n"))
	if err == nil || !strings.Contains(err.Error(), "X bad/line.go") {
		t.Fatalf("want an error quoting the bad line, got %v", err)
	}
}

func writeTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		writeFile(t, dir, name, content)
	}
}

func TestCheckSnapshot(t *testing.T) {
	tests := []struct {
		name    string
		prev    map[string]string
		cur     map[string]string
		changes []Change
		want    string // substring of the single expected problem; empty means none
	}{
		{"unlisted and identical", map[string]string{"a.go": "x"}, map[string]string{"a.go": "x"}, nil, ""},
		{"unlisted but different", map[string]string{"a.go": "x"}, map[string]string{"a.go": "y"}, nil,
			"a.go: differs from previous chapter but is not listed"},
		{"M with identical content", map[string]string{"a.go": "x"}, map[string]string{"a.go": "x"},
			[]Change{{'M', "a.go"}}, "a.go"},
		{"M with different content", map[string]string{"a.go": "x"}, map[string]string{"a.go": "y"},
			[]Change{{'M', "a.go"}}, ""},
		{"A but previous has it", map[string]string{"a.go": "x"}, map[string]string{"a.go": "y"},
			[]Change{{'A', "a.go"}}, "a.go"},
		{"A and really new", nil, map[string]string{"a.go": "x"}, []Change{{'A', "a.go"}}, ""},
		{"A but current lacks it", nil, nil, []Change{{'A', "a.go"}}, "a.go"},
		{"removed but not listed", map[string]string{"a.go": "x"}, nil, nil, "a.go: removed but not listed"},
		{"D and really deleted", map[string]string{"a.go": "x"}, nil, []Change{{'D', "a.go"}}, ""},
		{"D but still present", map[string]string{"a.go": "x"}, map[string]string{"a.go": "x"},
			[]Change{{'D', "a.go"}}, "a.go"},
		{"README differs", map[string]string{"README.md": "1"}, map[string]string{"README.md": "2"}, nil, ""},
		{"pictures differ", map[string]string{"diagram/a.svg": "1", "illustration/01-a.png": "1"},
			map[string]string{"diagram/b.svg": "2", "illustration/01-a.png": "2"}, nil, ""},
		{"local files .gitignore names", map[string]string{"a.go": "x"},
			map[string]string{"a.go": "x", ".DS_Store": "1", "ai/.env": "K=v", "demo.test": "bin"}, nil, ""},
		{"nested paths", map[string]string{"ai/a.go": "x"}, map[string]string{"ai/a.go": "x", "ai/b.go": "y"},
			[]Change{{'A', "ai/b.go"}}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			prev, cur := t.TempDir(), t.TempDir()
			writeTree(t, prev, tc.prev)
			writeTree(t, cur, tc.cur)
			problems := CheckSnapshot(prev, cur, tc.changes)
			if tc.want == "" {
				if len(problems) != 0 {
					t.Fatalf("want no problems, got %v", problems)
				}
				return
			}
			if len(problems) != 1 || !strings.Contains(problems[0], tc.want) {
				t.Fatalf("want one problem containing %q, got %v", tc.want, problems)
			}
		})
	}
}
