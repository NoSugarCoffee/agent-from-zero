package harness_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"afz/harness"
)

func TestSessionDir(t *testing.T) {
	if filepath.Separator != '/' {
		t.Skip("the expected path is written with slashes")
	}
	if got, want := harness.SessionDir("/home/u", "/work/my app"), "/home/u/.afz/sessions/--work-my app--"; got != want {
		t.Errorf("SessionDir = %q, want %q", got, want)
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
