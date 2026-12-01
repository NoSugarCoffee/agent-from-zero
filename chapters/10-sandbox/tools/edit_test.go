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

func runEdit(t *testing.T, root, args string) ai.ToolResultMessage {
	t.Helper()
	return agent.RunToolCall(context.Background(), []agent.Tool{tools.NewEdit(newEnv(t, root))},
		ai.ToolCall{ID: "c", Name: "edit", Arguments: []byte(args)})
}

// writeFile creates name under root and returns its path; chmod makes the mode exact despite the umask.
func writeFile(t *testing.T, root, name, content string, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestEditReplacesTheOnlyMatch(t *testing.T) {
	root := t.TempDir()
	path := writeFile(t, root, "a.txt", "#!/bin/sh\necho old\n", 0o755)

	got := runEdit(t, root, `{"path":"a.txt","oldText":"echo old","newText":"echo new"}`)
	if got.IsError || got.Text != "Successfully replaced text in a.txt." {
		t.Fatalf("result: %+v", got)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "#!/bin/sh\necho new\n" {
		t.Fatalf("file: %q, %v", data, err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("mode: %v, %v", info.Mode(), err)
	}
}

func TestEditRejectsMissingAndAmbiguousText(t *testing.T) {
	root := t.TempDir()
	const content = "x\nx\nx\n"
	path := writeFile(t, root, "a.txt", content, 0o644)

	cases := []struct{ args, want string }{
		{`{"path":"a.txt","oldText":"y","newText":"z"}`,
			"Could not find the exact text in a.txt. The old text must match exactly, including whitespace and newlines."},
		{`{"path":"a.txt","oldText":"x","newText":"z"}`,
			"Found 3 occurrences of the text in a.txt. The text must be unique. Provide more context to make it unique."},
	}
	for _, c := range cases {
		if got := runEdit(t, root, c.args); !got.IsError || got.Text != c.want {
			t.Errorf("%s: %+v", c.args, got)
		}
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != content {
		t.Fatalf("file changed: %q, %v", data, err)
	}
}

func TestEditRejectsEmptyOldTextAndNoOp(t *testing.T) {
	root := t.TempDir()
	const content = "hello\n"
	path := writeFile(t, root, "a.txt", content, 0o644)

	if got := runEdit(t, root, `{"path":"a.txt","oldText":"","newText":"z"}`); !got.IsError || got.Text != "oldText must not be empty" {
		t.Errorf("empty oldText: %+v", got)
	}
	if got := runEdit(t, root, `{"path":"a.txt","oldText":"hello","newText":"hello"}`); !got.IsError ||
		got.Text != "No changes made to a.txt. The replacement text is identical to the original." {
		t.Errorf("no-op: %+v", got)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != content {
		t.Fatalf("file changed: %q, %v", data, err)
	}
}
