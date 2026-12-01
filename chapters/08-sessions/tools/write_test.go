package tools_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"afz/agent"
	"afz/ai"
	"afz/tools"
)

func runWrite(root, args string) ai.ToolResultMessage {
	return agent.RunToolCall(context.Background(), []agent.Tool{tools.NewWrite(root)},
		ai.ToolCall{ID: "c", Name: "write", Arguments: []byte(args)})
}

func TestWriteCreatesParentDirs(t *testing.T) {
	root := t.TempDir()
	got := runWrite(root, `{"path":"a/b/c.txt","content":"你好"}`)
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
	if got := runWrite(root, `{"path":"a.txt","content":"new"}`); got.IsError || got.Text != "Successfully wrote 3 bytes to a.txt" {
		t.Fatalf("result: %+v", got)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "new" {
		t.Fatalf("file: %q, %v", data, err)
	}
}

func TestWriteAbsolutePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "abs.txt")
	if got := runWrite(t.TempDir(), `{"path":`+quote(path)+`,"content":"x"}`); got.IsError || got.Text != "Successfully wrote 1 bytes to "+path {
		t.Fatalf("result: %+v", got)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "x" {
		t.Fatalf("file: %q, %v", data, err)
	}
}

// A write that lands between an edit's read and its write back would be overwritten by the
// edit's copy of the old content; with edit and write taking turns per file it never is.
func TestWriteAndEditsOfOneFileTakeTurns(t *testing.T) {
	root := t.TempDir()
	const n = 50
	var original strings.Builder
	for i := range n {
		fmt.Fprintf(&original, "<%d>\n", i)
	}
	path := filepath.Join(root, "a.txt")
	if err := os.WriteFile(path, []byte(original.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			agent.RunToolCall(context.Background(), []agent.Tool{tools.NewEdit(root)},
				ai.ToolCall{ID: "c", Name: "edit", Arguments: []byte(fmt.Sprintf(`{"path":"a.txt","oldText":"<%d>","newText":"<%d done>"}`, i, i))})
		}()
	}
	content, err := json.Marshal(original.String() + "tail\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := runWrite(root, `{"path":"a.txt","content":`+string(content)+`}`); got.IsError {
		t.Fatalf("write: %+v", got)
	}
	wg.Wait()
	if data, err := os.ReadFile(path); err != nil || !strings.HasSuffix(string(data), "tail\n") {
		t.Fatalf("the write was lost:\n%s\nerr: %v", data, err)
	}
}
