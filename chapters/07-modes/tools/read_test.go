package tools_test

import (
	"context"
	"fmt"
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

func TestReadOffsetAndLimit(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "five.txt"), []byte("行1\n行2\n行3\n行4\n行5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "empty.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	read := []agent.Tool{tools.NewRead(root)}
	run := func(args string) ai.ToolResultMessage {
		return agent.RunToolCall(context.Background(), read, ai.ToolCall{ID: "c", Name: "read", Arguments: []byte(args)})
	}

	got := run(`{"path":"five.txt","offset":2,"limit":2}`)
	if got.IsError || !strings.HasPrefix(got.Text, "行2\n行3") ||
		!strings.HasSuffix(got.Text, "[Showing lines 2-3 of 5. Use offset=4 to continue.]") {
		t.Fatalf("offset=2 limit=2: %+v", got)
	}
	if got := run(`{"path":"five.txt","offset":4}`); got.IsError || got.Text != "行4\n行5\n" {
		t.Fatalf("offset=4: %+v", got)
	}
	if got := run(`{"path":"five.txt","offset":9}`); !got.IsError || got.Text != "Offset 9 is beyond end of file (5 lines total)" {
		t.Fatalf("offset=9: %+v", got)
	}
	for _, offset := range []int{0, 1} {
		if got := run(fmt.Sprintf(`{"path":"empty.txt","offset":%d}`, offset)); got.IsError || got.Text != "" {
			t.Errorf("empty file offset=%d: %+v", offset, got)
		}
	}
}

func TestReadTruncatesLongFiles(t *testing.T) {
	root := t.TempDir()
	var content strings.Builder
	for i := 1; i <= 2500; i++ {
		content.WriteString("line\n")
	}
	if err := os.WriteFile(filepath.Join(root, "long.txt"), []byte(content.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	got := agent.RunToolCall(context.Background(), []agent.Tool{tools.NewRead(root)},
		ai.ToolCall{ID: "c", Name: "read", Arguments: []byte(`{"path":"long.txt"}`)})
	if got.IsError || !strings.HasSuffix(got.Text, "[Showing lines 1-2000 of 2500. Use offset=2001 to continue.]") {
		t.Fatalf("got error=%v, tail %q", got.IsError, got.Text[max(0, len(got.Text)-80):])
	}
}

func TestReadFlagsACutLine(t *testing.T) {
	root := t.TempDir()
	huge := strings.Repeat("a", 200*1024)
	const cutNote = "[Line 1 is longer than 50KB; only its first 50KB is shown. Use bash to read the rest of it.]"
	if err := os.WriteFile(filepath.Join(root, "one.txt"), []byte(huge), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "three.txt"), []byte(huge+"\nb\nc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	read := []agent.Tool{tools.NewRead(root)}
	run := func(args string) ai.ToolResultMessage {
		return agent.RunToolCall(context.Background(), read, ai.ToolCall{ID: "c", Name: "read", Arguments: []byte(args)})
	}

	prefix := huge[:tools.MaxBytes]
	if got := run(`{"path":"one.txt"}`); got.IsError || got.Text != prefix+"\n\n"+cutNote {
		t.Fatalf("one line: error=%v tail %q", got.IsError, got.Text[max(0, len(got.Text)-150):])
	}
	want := prefix + "\n\n" + cutNote + "\n[Showing lines 1-1 of 3. Use offset=2 to continue.]"
	if got := run(`{"path":"three.txt"}`); got.IsError || got.Text != want {
		t.Fatalf("three lines: error=%v tail %q", got.IsError, got.Text[max(0, len(got.Text)-200):])
	}
}

func TestReadRejectsNegativeOffsetAndLimit(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	read := []agent.Tool{tools.NewRead(root)}
	for _, args := range []string{`{"path":"a.txt","offset":-1}`, `{"path":"a.txt","limit":-1}`} {
		got := agent.RunToolCall(context.Background(), read, ai.ToolCall{ID: "c", Name: "read", Arguments: []byte(args)})
		if !got.IsError || got.Text != "offset and limit must not be negative" {
			t.Errorf("%s: %+v", args, got)
		}
	}
}
