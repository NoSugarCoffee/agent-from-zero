package main

import (
	"os"
	"path/filepath"
	"testing"
)

// writeFile creates path (and parents) under root with the given content.
func writeFile(t *testing.T, root, path, content string) {
	t.Helper()
	full := filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

const validGoMod = "module afz\n\ngo 1.23\n"

func TestFindChaptersSortsAndDetectsCode(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "chapters/02-b/go.mod", validGoMod)
	writeFile(t, root, "chapters/00-map/README.md", "# map\n")
	writeFile(t, root, "chapters/01-a/go.mod", validGoMod)
	writeFile(t, root, "chapters/notes/go.mod", validGoMod)

	got, err := FindChapters(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d chapters, want 3: %+v", len(got), got)
	}
	wantNames := []string{"00-map", "01-a", "02-b"}
	wantCode := []bool{false, true, true}
	for i := range got {
		if got[i].Name != wantNames[i] || got[i].HasCode != wantCode[i] {
			t.Errorf("chapter %d = %+v, want name %s HasCode %v", i, got[i], wantNames[i], wantCode[i])
		}
		if !filepath.IsAbs(got[i].Dir) {
			t.Errorf("chapter %s Dir %q is not absolute", got[i].Name, got[i].Dir)
		}
	}
}
