package tools_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"afz/agent"
	"afz/ai"
	"afz/tools"
)

func TestRead(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "root")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "outside.txt"), []byte("outside\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	read := []agent.Tool{tools.NewRead(root)}
	run := func(args string) ai.ToolResultMessage {
		return agent.RunToolCall(context.Background(), read, ai.ToolCall{ID: "c", Name: "read", Arguments: []byte(args)})
	}

	if got := run(`{"path":"a.txt"}`); got.IsError || got.Text != "hello\n" {
		t.Fatalf("relative path: %+v", got)
	}
	if got := run(`{"path":` + quote(filepath.Join(root, "a.txt")) + `}`); got.IsError || got.Text != "hello\n" {
		t.Fatalf("absolute path: %+v", got)
	}
	// Confinement to root is added by the execution environment in a later chapter; do not add it here.
	if got := run(`{"path":"../outside.txt"}`); got.IsError || got.Text != "outside\n" {
		t.Fatalf("path leaving root: %+v", got)
	}
	if got := run(`{"path":"missing.txt"}`); !got.IsError || !strings.Contains(got.Text, "missing.txt") {
		t.Fatalf("missing file: %+v", got)
	}
	if got := run(`{}`); !got.IsError || !strings.HasPrefix(got.Text, "Invalid arguments for tool read") {
		t.Fatalf("missing path: %+v", got)
	}
}

func quote(s string) string { return `"` + strings.ReplaceAll(s, `\`, `\\`) + `"` }
