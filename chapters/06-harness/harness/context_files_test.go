package harness_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"afz/harness"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadContextFilesOutermostFirst(t *testing.T) {
	r := t.TempDir()
	writeFile(t, filepath.Join(r, "AGENTS.md"), "外层")
	writeFile(t, filepath.Join(r, "a", "b", "AGENTS.md"), "内层")

	files, err := harness.LoadContextFiles(filepath.Join(r, "a", "b"), r)
	if err != nil {
		t.Fatalf("LoadContextFiles returned %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("got %d files, want 2: %#v", len(files), files)
	}
	want := []harness.ContextFile{
		{Path: filepath.Join(r, "AGENTS.md"), Content: "外层"},
		{Path: filepath.Join(r, "a", "b", "AGENTS.md"), Content: "内层"},
	}
	for i, f := range files {
		if f != want[i] {
			t.Errorf("files[%d] = %#v, want %#v", i, f, want[i])
		}
		if !filepath.IsAbs(f.Path) {
			t.Errorf("files[%d].Path %q is not absolute", i, f.Path)
		}
	}
}

func TestLoadContextFilesStopsAtCeiling(t *testing.T) {
	r := t.TempDir()
	writeFile(t, filepath.Join(r, "AGENTS.md"), "外层")
	writeFile(t, filepath.Join(r, "a", "AGENTS.md"), "内层")

	files, err := harness.LoadContextFiles(filepath.Join(r, "a"), filepath.Join(r, "a"))
	if err != nil {
		t.Fatalf("LoadContextFiles returned %v", err)
	}
	if len(files) != 1 || files[0].Content != "内层" {
		t.Fatalf("got %#v, want only the AGENTS.md of the ceiling", files)
	}
}

func TestLoadContextFilesNoneFound(t *testing.T) {
	r := t.TempDir()
	files, err := harness.LoadContextFiles(r, r)
	if err != nil {
		t.Fatalf("LoadContextFiles returned %v", err)
	}
	if len(files) != 0 {
		t.Fatalf("got %#v, want none", files)
	}
}

func TestLoadContextFilesUnreadable(t *testing.T) {
	r := t.TempDir()
	path := filepath.Join(r, "AGENTS.md")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := harness.LoadContextFiles(r, r)
	if err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("LoadContextFiles returned %v, want an error naming %s", err, path)
	}
}
