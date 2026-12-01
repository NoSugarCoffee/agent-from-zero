package tools

import (
	"path/filepath"
	"strings"

	"afz/agent"
	"afz/env"
)

// Coding returns the four built-in tools in the order read, bash, edit, write.
func Coding(e env.ExecutionEnv) []agent.Tool {
	return []agent.Tool{NewRead(e), NewBash(e), NewEdit(e), NewWrite(e)}
}

// envPath makes a model-given path absolute against e's Cwd, the way e resolves it, so edit
// and write lock one file under one name. In Docker this is the path inside the container.
func envPath(e env.ExecutionEnv, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(e.Cwd(), path)
}

// withNote appends a line to a tool result after one blank line, however the text ended.
func withNote(text, note string) string {
	return strings.TrimSuffix(text, "\n") + "\n\n" + note
}
