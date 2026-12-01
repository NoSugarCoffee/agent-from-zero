package tools

import (
	"path/filepath"
	"strings"

	"afz/agent"
)

// Coding returns the four built-in tools in the order read, bash, edit, write.
func Coding(root string) []agent.Tool {
	return []agent.Tool{NewRead(root), NewBash(root), NewEdit(root), NewWrite(root)}
}

// resolve makes a model-given path absolute. Confinement to root is added by a later chapter.
func resolve(root, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(root, path)
}

// withNote appends a line to a tool result after one blank line, however the text ended.
func withNote(text, note string) string {
	return strings.TrimSuffix(text, "\n") + "\n\n" + note
}
