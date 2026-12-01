package tools

import (
	"strings"

	"afz/agent"
	"afz/env"
)

// Coding returns the four built-in tools in the order read, bash, edit, write.
func Coding(e env.ExecutionEnv) []agent.Tool {
	return []agent.Tool{NewRead(e), NewBash(e), NewEdit(e), NewWrite(e)}
}

// withNote appends a line to a tool result after one blank line, however the text ended.
func withNote(text, note string) string {
	return strings.TrimSuffix(text, "\n") + "\n\n" + note
}
