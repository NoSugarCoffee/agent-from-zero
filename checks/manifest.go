package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Change is one line of a chapter README's ```changes block.
type Change struct {
	Op   byte   // 'A', 'M' or 'D'
	Path string // relative to the chapter directory, slash-separated
}

// ParseManifest reads the ```changes block. A README without one is an error.
func ParseManifest(readme []byte) ([]Change, error) {
	block, found := fencedBlock(readme, "changes")
	if !found {
		return nil, fmt.Errorf("README.md has no ```changes block; list the chapter's files there as A, M or D lines")
	}
	var changes []Change
	for _, line := range strings.Split(strings.TrimSuffix(block, "\n"), "\n") {
		if line == "" {
			continue
		}
		op, path, ok := strings.Cut(line, " ")
		if !ok || len(op) != 1 || !strings.Contains("AMD", op) || path == "" {
			return nil, fmt.Errorf("bad line %q in the changes block; write A, M or D, a space, then the path", line)
		}
		changes = append(changes, Change{Op: op[0], Path: path})
	}
	return changes, nil
}

// fencedBlock returns the content of the first code block whose info string is info.
func fencedBlock(markdown []byte, info string) (content string, found bool) {
	var body strings.Builder
	inside := false
	for _, line := range strings.SplitAfter(string(markdown), "\n") {
		trimmed := strings.TrimRight(line, "\r\n")
		switch {
		case !inside && trimmed == "```"+info:
			inside = true
		case inside && trimmed == "```":
			return body.String(), true
		case inside:
			body.WriteString(line)
		}
	}
	return "", false
}

// CheckSnapshot compares a chapter with the one before it.
func CheckSnapshot(prevDir, curDir string, changes []Change) []string {
	prev, err := readChapterFiles(prevDir)
	if err != nil {
		return []string{err.Error()}
	}
	cur, err := readChapterFiles(curDir)
	if err != nil {
		return []string{err.Error()}
	}

	listed := map[string]byte{}
	var problems []string
	for _, c := range changes {
		listed[c.Path] = c.Op
		problems = append(problems, checkListedChange(c, prev, cur)...)
	}
	for path, content := range cur {
		if _, ok := listed[path]; ok {
			continue
		}
		if before, had := prev[path]; !had || !bytes.Equal(before, content) {
			problems = append(problems, path+": differs from previous chapter but is not listed")
		}
	}
	for path := range prev {
		_, stillThere := cur[path]
		if _, ok := listed[path]; !stillThere && !ok {
			problems = append(problems, path+": removed but not listed")
		}
	}
	sort.Strings(problems)
	return problems
}

func checkListedChange(c Change, prev, cur map[string][]byte) []string {
	before, inPrev := prev[c.Path]
	after, inCur := cur[c.Path]
	switch c.Op {
	case 'A':
		if inPrev {
			return []string{c.Path + ": listed as A but the previous chapter already has it"}
		}
		if !inCur {
			return []string{c.Path + ": listed as A but missing from this chapter"}
		}
	case 'M':
		if !inPrev || !inCur {
			return []string{c.Path + ": listed as M but it is not in both chapters"}
		}
		if bytes.Equal(before, after) {
			return []string{c.Path + ": listed as M but its content is identical to the previous chapter"}
		}
	case 'D':
		if !inPrev {
			return []string{c.Path + ": listed as D but the previous chapter does not have it"}
		}
		if inCur {
			return []string{c.Path + ": listed as D but this chapter still has it"}
		}
	}
	return nil
}

// CheckFirstManifest requires every line of the first code chapter's manifest to be an A.
func CheckFirstManifest(changes []Change) []string {
	var problems []string
	for _, c := range changes {
		if c.Op != 'A' {
			problems = append(problems, fmt.Sprintf("%s: the first chapter has no previous chapter, so it must be listed as A, not %c", c.Path, c.Op))
		}
	}
	return problems
}

// readChapterFiles maps slash-separated relative paths to contents, leaving out README.md
// and the README's pictures (diagram/, illustration/), which differ in every chapter by design,
// and the files a reader's machine creates that .gitignore names (.DS_Store, .env, *.test), at any depth.
func readChapterFiles(dir string) (map[string][]byte, error) {
	files := map[string][]byte{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == "diagram" || rel == "illustration" {
				return filepath.SkipDir
			}
			return nil
		}
		if rel == "README.md" || isIgnoredLocalFile(d.Name()) {
			return nil
		}
		data, err := os.ReadFile(path)
		files[rel] = data
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("read chapter files in %s: %w", dir, err)
	}
	return files, nil
}

// isIgnoredLocalFile reports whether name is one of the files .gitignore names.
func isIgnoredLocalFile(name string) bool {
	return name == ".DS_Store" || name == ".env" || strings.HasSuffix(name, ".test")
}
