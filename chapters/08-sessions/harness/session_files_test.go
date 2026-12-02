package harness_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"afz/harness"
)

func TestSessionDirsKeepDistinctProjectsApart(t *testing.T) {
	home := t.TempDir()
	for _, pair := range [][2]string{
		{"/work/a-b", "/work/a/b"},
		{"/work/猫-狗", "/work/猫/狗"},
		{"/work/Case", "/work/case"},
	} {
		dir := harness.SessionDir(home, pair[0])
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, "first.jsonl"), "")
		path, found, err := harness.MostRecentSession(harness.SessionDir(home, pair[1]))
		if err != nil || found {
			t.Errorf("looking up %q after saving in %q found %q, %v; want no session", pair[1], pair[0], path, err)
		}
	}
}

func TestSessionDirMatchesDocumentedPath(t *testing.T) {
	home := t.TempDir()
	want := filepath.Join(home, ".afz", "sessions", "812eaaeb954ad14b8dc93eec80cd38196f84eea8f6007ca945063020b6af5933")
	if got := harness.SessionDir(home, "/work/a-b"); got != want {
		t.Errorf("session directory = %q, want %q", got, want)
	}
}

func TestMostRecentProjectSessionPrefersCurrentLayout(t *testing.T) {
	home := t.TempDir()
	current := filepath.Join(harness.SessionDir(home, "/work"), "current.jsonl")
	legacy := filepath.Join(home, ".afz", "sessions", "--work--", "legacy.jsonl")
	writeFile(t, current, "")
	writeFile(t, legacy, "")
	earlier := time.Unix(1, 0)
	if err := os.Chtimes(current, earlier, earlier); err != nil {
		t.Fatal(err)
	}
	got, found, err := harness.MostRecentProjectSession(home, "/work")
	if err != nil || !found || got != current {
		t.Errorf("continuing with both layouts present = %q, %t, %v; want %q", got, found, err, current)
	}
}

func TestNewSessionPath(t *testing.T) {
	dir := t.TempDir()
	want := filepath.Join(dir, "20261201T030405.000000006Z.jsonl")
	utc := time.Date(2026, 12, 1, 3, 4, 5, 6, time.UTC)
	if got := harness.NewSessionPath(dir, utc); got != want {
		t.Errorf("NewSessionPath(UTC) = %q, want %q", got, want)
	}
	local := utc.In(time.FixedZone("UTC+8", 8*60*60))
	if got := harness.NewSessionPath(dir, local); got != want {
		t.Errorf("NewSessionPath(UTC+8) = %q, want %q", got, want)
	}
}

func TestMostRecentSession(t *testing.T) {
	dir := t.TempDir()
	if path, found, err := harness.MostRecentSession(filepath.Join(dir, "missing")); found || err != nil {
		t.Errorf("MostRecentSession(missing dir) = %q, %v, %v; want not found and no error", path, found, err)
	}

	base := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	times := map[string]time.Time{
		"a.jsonl": base.Add(2 * time.Hour),
		"b.jsonl": base.Add(1 * time.Hour),
		"c.txt":   base.Add(3 * time.Hour),
	}
	for name, mtime := range times {
		path := filepath.Join(dir, name)
		writeFile(t, path, "")
		if err := os.Chtimes(path, mtime, mtime); err != nil {
			t.Fatal(err)
		}
	}
	path, found, err := harness.MostRecentSession(dir)
	if err != nil || !found {
		t.Fatalf("MostRecentSession = %q, %v, %v; want a.jsonl", path, found, err)
	}
	if want := filepath.Join(dir, "a.jsonl"); path != want {
		t.Errorf("MostRecentSession = %q, want %q", path, want)
	}
}
