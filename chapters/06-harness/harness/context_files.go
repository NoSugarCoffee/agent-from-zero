// Package harness turns an Agent into a coding agent: it finds the project's
// instruction files, writes the system prompt and owns the session every
// interface talks to.
package harness

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// ContextFile is one project instruction file.
type ContextFile struct {
	Path    string // absolute
	Content string
}

const contextFileName = "AGENTS.md"

// LoadContextFiles returns the AGENTS.md of cwd and of each directory above it, outermost first.
// The walk stops after the directory ceiling; an empty ceiling means the filesystem root.
func LoadContextFiles(cwd, ceiling string) ([]ContextFile, error) {
	dir, err := filepath.Abs(cwd)
	if err != nil {
		return nil, fmt.Errorf("harness: resolve cwd %q: %w", cwd, err)
	}
	stop := ""
	if ceiling != "" {
		if stop, err = filepath.Abs(ceiling); err != nil {
			return nil, fmt.Errorf("harness: resolve context ceiling %q: %w", ceiling, err)
		}
	}

	var files []ContextFile
	for {
		path := filepath.Join(dir, contextFileName)
		data, err := os.ReadFile(path)
		switch {
		case err == nil:
			files = append(files, ContextFile{Path: path, Content: string(data)})
		case !errors.Is(err, fs.ErrNotExist):
			// A file that exists but cannot be read would silently drop instructions the user wrote.
			return nil, fmt.Errorf("harness: load context file: %w", err)
		}
		parent := filepath.Dir(dir)
		if dir == stop || parent == dir {
			break
		}
		dir = parent
	}
	// Outer files are more general; putting them first lets the closer file have the last word.
	slices.Reverse(files)
	return files, nil
}
