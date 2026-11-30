package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const wantGoMod = "module afz\n\ngo 1.23\n"

// CheckGoMod reports a problem unless go.mod is exactly "module afz\n\ngo 1.23\n".
func CheckGoMod(ch Chapter) []string {
	data, err := os.ReadFile(filepath.Join(ch.Dir, "go.mod"))
	if err != nil {
		return []string{fmt.Sprintf("go.mod cannot be read: %v", err)}
	}
	if string(data) != wantGoMod {
		return []string{fmt.Sprintf("go.mod must be exactly %q (no dependencies), got %q", wantGoMod, string(data))}
	}
	return nil
}

// CheckGofmt reports every file `gofmt -l .` lists.
func CheckGofmt(ch Chapter) []string {
	out, err := runIn(ch, "gofmt", "-l", ".")
	if err != nil {
		return []string{fmt.Sprintf("gofmt failed: %v\n%s", err, out)}
	}
	var problems []string
	for _, file := range strings.Fields(out) {
		problems = append(problems, fmt.Sprintf("%s is not gofmt-formatted; run gofmt -w", file))
	}
	return problems
}

// CheckVet reports the output of a failing `go vet ./...`.
func CheckVet(ch Chapter) []string {
	out, err := runIn(ch, "go", "vet", "./...")
	if err != nil {
		return []string{"go vet failed:\n" + strings.TrimSpace(out)}
	}
	return nil
}

// RunTests runs `go test -race ./...` in the chapter and reports its output on failure.
func RunTests(ch Chapter) []string {
	out, err := runIn(ch, "go", "test", "-race", "./...")
	if err != nil {
		return []string{"go test failed:\n" + strings.TrimSpace(out)}
	}
	return nil
}

// runIn runs a command in the chapter directory and returns stdout and stderr combined.
func runIn(ch Chapter, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = ch.Dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}
