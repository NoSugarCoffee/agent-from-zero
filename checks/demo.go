package main

import (
	"bytes"
	"fmt"
	"os/exec"
)

// ParseDemoBlock returns the content of the ```demo block.
func ParseDemoBlock(readme []byte) (output string, found bool) {
	return fencedBlock(readme, "demo")
}

// CheckDemoOutput runs `go run ./demo` in the chapter and compares stdout with the block.
func CheckDemoOutput(ch Chapter) []string {
	readme, err := readReadme(ch)
	if err != nil {
		return []string{err.Error()}
	}
	want, found := ParseDemoBlock(readme)
	if !found {
		return []string{"README.md has no ```demo block; paste the full output of `go run ./demo` there"}
	}

	var stdout, stderr bytes.Buffer
	cmd := exec.Command("go", "run", "./demo")
	cmd.Dir = ch.Dir
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return []string{fmt.Sprintf("go run ./demo failed: %v\n%s", err, stderr.String())}
	}
	if stdout.String() != want {
		return []string{fmt.Sprintf("demo output differs from the README demo block\nexpected:\n%s\nactual:\n%s", want, stdout.String())}
	}
	return nil
}
