// Command checks runs the per-chapter checks of the tutorial repository.
package main

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: checks <check|test> --root <dir>")
		os.Exit(2)
	}
	command := os.Args[1]
	flags := flag.NewFlagSet(command, flag.ExitOnError)
	root := flags.String("root", "..", "repository root")
	flags.Parse(os.Args[2:])

	var run func(Chapter) []string
	var runOnce func(root string) []string
	switch command {
	case "check":
		var prev *Chapter // chapters arrive in order, so this is the previous one with code
		run = func(ch Chapter) []string {
			problems := CheckGoMod(ch)
			problems = append(problems, CheckGofmt(ch)...)
			problems = append(problems, CheckVet(ch)...)
			problems = append(problems, checkReadme(prev, ch)...)
			prev = &ch
			return problems
		}
		runOnce = checkPiLinks
	case "test":
		run = RunTests
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q; use check or test\n", command)
		os.Exit(2)
	}
	os.Exit(runAll(*root, run, runOnce))
}

// runAll applies run to every chapter with code, then runOnce (when not nil) to the whole
// repository, and returns the process exit code.
func runAll(root string, run func(Chapter) []string, runOnce func(root string) []string) int {
	chapters, err := FindChapters(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	failed := false
	count := 0
	for _, ch := range chapters {
		if !ch.HasCode {
			continue
		}
		count++
		for _, p := range run(ch) {
			fmt.Printf("%s: %s\n", ch.Name, p)
			failed = true
		}
	}
	if runOnce != nil {
		for _, p := range runOnce(root) {
			fmt.Println(p)
			failed = true
		}
	}
	if failed {
		return 1
	}
	fmt.Printf("ok: %d chapters\n", count)
	return 0
}

func readReadme(ch Chapter) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(ch.Dir, "README.md"))
	if os.IsNotExist(err) {
		return nil, fmt.Errorf("README.md is missing")
	}
	return data, err
}

// checkReadme runs the checks driven by the chapter README: manifest, snapshot and demo output.
func checkReadme(prev *Chapter, ch Chapter) []string {
	readme, err := readReadme(ch)
	if err != nil {
		return []string{err.Error()}
	}
	changes, err := ParseManifest(readme)
	if err != nil {
		return append([]string{err.Error()}, CheckDemoOutput(ch)...)
	}
	var problems []string
	if prev == nil {
		problems = CheckFirstManifest(changes)
	} else {
		problems = CheckSnapshot(prev.Dir, ch.Dir, changes)
	}
	return append(problems, CheckDemoOutput(ch)...)
}

// checkPiLinks checks every pi link in the Markdown files of the repository root and chapters/.
// docs/ is not scanned: design notes may quote other refs.
func checkPiLinks(root string) []string {
	piRepo := os.Getenv("PI_REPO")
	if piRepo == "" {
		fmt.Printf("skip: PI_REPO is not set, pi links were only checked to point at %s\n", PinnedPiTag)
	}
	files, err := markdownFiles(root)
	if err != nil {
		return []string{err.Error()}
	}
	var problems []string
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", file, err))
			continue
		}
		refs := FindPiRefs(data)
		if len(refs) == 0 {
			continue
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			rel = file
		}
		for _, p := range CheckPiRefs(refs, piRepo) {
			problems = append(problems, fmt.Sprintf("%s: %s", filepath.ToSlash(rel), p))
		}
	}
	return problems
}

func markdownFiles(root string) ([]string, error) {
	var files []string
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", root, err)
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
			files = append(files, filepath.Join(root, e.Name()))
		}
	}
	chaptersDir := filepath.Join(root, "chapters")
	err = filepath.WalkDir(chaptersDir, func(path string, d fs.DirEntry, err error) error {
		if os.IsNotExist(err) && path == chaptersDir {
			return nil
		}
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".md") {
			files = append(files, path)
		}
		return err
	})
	return files, err
}
