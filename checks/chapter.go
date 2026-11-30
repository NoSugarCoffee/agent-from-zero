package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
)

// Chapter is one directory under chapters/. HasCode means it contains a go.mod.
type Chapter struct {
	Name    string // "01-messages"
	Dir     string // absolute path
	HasCode bool
}

var chapterName = regexp.MustCompile(`^\d\d-`)

// FindChapters lists chapters/NN-* under root, sorted by name.
func FindChapters(root string) ([]Chapter, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve root %q: %w", root, err)
	}
	chaptersDir := filepath.Join(absRoot, "chapters")
	entries, err := os.ReadDir(chaptersDir)
	if os.IsNotExist(err) {
		// A fresh checkout has no chapters yet; that is not a failure.
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", chaptersDir, err)
	}

	var chapters []Chapter
	for _, e := range entries {
		if !e.IsDir() || !chapterName.MatchString(e.Name()) {
			continue
		}
		dir := filepath.Join(chaptersDir, e.Name())
		_, statErr := os.Stat(filepath.Join(dir, "go.mod"))
		chapters = append(chapters, Chapter{Name: e.Name(), Dir: dir, HasCode: statErr == nil})
	}
	sort.Slice(chapters, func(i, j int) bool { return chapters[i].Name < chapters[j].Name })
	return chapters, nil
}
