package tools_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"afz/agent"
	"afz/ai"
	"afz/tools"
)

func runWrite(t *testing.T, root, args string) ai.ToolResultMessage {
	t.Helper()
	return agent.RunToolCall(context.Background(), []agent.Tool{tools.NewWrite(newEnv(t, root))},
		ai.ToolCall{ID: "c", Name: "write", Arguments: []byte(args)})
}

func TestWriteCreatesParentDirs(t *testing.T) {
	root := t.TempDir()
	got := runWrite(t, root, `{"path":"a/b/c.txt","content":"你好"}`)
	if got.IsError || got.Text != "Successfully wrote 6 bytes to a/b/c.txt" {
		t.Fatalf("result: %+v", got)
	}
	data, err := os.ReadFile(filepath.Join(root, "a", "b", "c.txt"))
	if err != nil || string(data) != "你好" {
		t.Fatalf("file: %q, %v", data, err)
	}
}

func TestWriteOverwrites(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "a.txt")
	if err := os.WriteFile(path, []byte("a much longer old content\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := runWrite(t, root, `{"path":"a.txt","content":"new"}`); got.IsError || got.Text != "Successfully wrote 3 bytes to a.txt" {
		t.Fatalf("result: %+v", got)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "new" {
		t.Fatalf("file: %q, %v", data, err)
	}
}

func TestWriteAbsolutePath(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "abs.txt")
	if got := runWrite(t, root, `{"path":`+quote(path)+`,"content":"x"}`); got.IsError || got.Text != "Successfully wrote 1 bytes to "+path {
		t.Fatalf("result: %+v", got)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "x" {
		t.Fatalf("file: %q, %v", data, err)
	}
}
