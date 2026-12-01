package harness

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// SessionDir is where the sessions of cwd live: <home>/.afz/sessions/--<cwd with every path separator turned into a dash, leading separator dropped>--
func SessionDir(home, cwd string) string {
	isSeparator := func(r rune) bool { return r < utf8.RuneSelf && os.IsPathSeparator(uint8(r)) }
	if r, size := utf8.DecodeRuneInString(cwd); isSeparator(r) {
		cwd = cwd[size:]
	}
	name := strings.Map(func(r rune) rune {
		if isSeparator(r) {
			return '-'
		}
		return r
	}, cwd)
	return filepath.Join(home, ".afz", "sessions", "--"+name+"--")
}

// NewSessionPath names a new file in dir after the moment it is created, in UTC: 20261201T030405.000000000Z.jsonl
func NewSessionPath(dir string, now time.Time) string {
	// Nanoseconds keep two sessions started in the same second apart, and the
	// names sort in the order the sessions began.
	return filepath.Join(dir, now.UTC().Format("20060102T150405.000000000")+"Z.jsonl")
}

// MostRecentSession returns the .jsonl file in dir that was modified last.
func MostRecentSession(dir string) (path string, found bool, err error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("harness: list sessions: %w", err)
	}
	var newest time.Time
	for _, entry := range entries {
		if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".jsonl" {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return "", false, fmt.Errorf("harness: list sessions: %w", err)
		}
		// ReadDir sorts by name, and names are start times, so on equal times the later start wins.
		if !found || !info.ModTime().Before(newest) {
			path, newest, found = filepath.Join(dir, entry.Name()), info.ModTime(), true
		}
	}
	return path, found, nil
}
