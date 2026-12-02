package harness

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// SessionDir keys new sessions by the full working directory. A fixed-width hex
// digest also fits one directory entry when cwd itself is hundreds of bytes long.
func SessionDir(home, cwd string) string {
	digest := sha256.Sum256([]byte(filepath.Clean(cwd)))
	return filepath.Join(home, ".afz", "sessions", fmt.Sprintf("%x", digest))
}

// MostRecentProjectSession prefers the current layout. Older session headers
// contain no working directory, so an ambiguous legacy name cannot identify a project.
func MostRecentProjectSession(home, cwd string) (string, bool, error) {
	dir := SessionDir(home, cwd)
	path, found, err := MostRecentSession(dir)
	if found || err != nil {
		return path, found, err
	}

	name := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(cwd)), "/")
	if strings.Contains(name, "/") || !utf8.ValidString(name) || strings.ContainsRune(name, utf8.RuneError) {
		return "", false, nil
	}
	for i := range name {
		if name[i] == '-' {
			// A dash could have been the separator between two real path components.
			other := "/" + name[:i] + "/" + name[i+1:]
			if filepath.Clean(other) == other {
				return "", false, nil
			}
		}
	}

	parent := filepath.Dir(dir)
	entries, err := os.ReadDir(parent)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("harness: list session directories: %w", err)
	}
	// Compare the stored spelling even on a case-insensitive filesystem.
	for _, entry := range entries {
		if entry.IsDir() && entry.Name() == "--"+name+"--" {
			return MostRecentSession(filepath.Join(parent, entry.Name()))
		}
	}
	return "", false, nil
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
