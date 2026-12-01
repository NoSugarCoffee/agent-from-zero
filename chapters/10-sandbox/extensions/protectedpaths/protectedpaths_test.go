package protectedpaths_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"afz/ai"
	"afz/env"
	"afz/extensions/protectedpaths"
	"afz/harness"
	"afz/tools"
)

// guardedSession works in a fresh directory with the coding tools and protectedpaths.New(patterns...).
func guardedSession(t *testing.T, faux *ai.Faux, patterns ...string) (*harness.AgentSession, string) {
	t.Helper()
	dir := t.TempDir()
	local, err := env.NewLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	s, err := harness.CreateAgentSession(harness.SessionOptions{
		Cwd: dir, Stream: faux.Stream, Tools: tools.Coding(local), ContextCeiling: dir,
		Session: harness.InMemorySession(), Extensions: []harness.Extension{protectedpaths.New(patterns...)}, Env: local,
	})
	if err != nil {
		t.Fatalf("CreateAgentSession returned %v", err)
	}
	return s, dir
}

func call(id, name, args string) ai.ToolCall {
	return ai.ToolCall{ID: id, Name: name, Arguments: []byte(args)}
}

func writeCall(id, path string) ai.ToolCall {
	return call(id, "write", fmt.Sprintf(`{"path":%q,"content":"KEY=1\n"}`, path))
}

// results returns the tool results that the request of call n (1-based) ends with, by tool call ID.
func results(faux *ai.Faux, n int) map[string]ai.ToolResultMessage {
	byID := map[string]ai.ToolResultMessage{}
	for _, m := range faux.Calls()[n-1].Messages {
		if r, ok := m.(ai.ToolResultMessage); ok {
			byID[r.ToolCallID] = r
		}
	}
	return byID
}

func exists(dir, path string) bool {
	_, err := os.Stat(filepath.Join(dir, path))
	return err == nil
}

func TestProtectedPathsBlocksWriteAndEdit(t *testing.T) {
	faux := ai.NewFaux(
		ai.FauxMessage(
			writeCall("call_1", ".env"),
			call("call_2", "edit", `{"path":"sub/.git/config","oldText":"a","newText":"b"}`),
			writeCall("call_3", "node_modules/x.js"),
			writeCall("call_4", "notes.txt"),
			writeCall("call_6", ".ENV"),
			writeCall("call_7", "sub/.GIT/config"),
		),
		ai.FauxMessage(ai.TextContent{Text: "好"}),
		ai.FauxMessage(call("call_5", "read", `{"path":".env"}`)),
		ai.FauxMessage(ai.TextContent{Text: "好"}),
	)
	s, dir := guardedSession(t, faux)
	if err := s.Prompt(context.Background(), "写几个文件"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	got := results(faux, 2)
	for id, path := range map[string]string{
		"call_1": ".env", "call_2": "sub/.git/config", "call_3": "node_modules/x.js",
		"call_6": ".ENV", "call_7": "sub/.GIT/config",
	} {
		want := `Path "` + path + `" is protected`
		if r := got[id]; !r.IsError || r.Text != want {
			t.Errorf("%s on %s: result %#v, want the error %q", r.ToolName, path, r, want)
		}
		if exists(dir, path) {
			t.Errorf("%s exists: the blocked call ran", path)
		}
	}
	if r := got["call_4"]; r.IsError || !exists(dir, "notes.txt") {
		t.Errorf("write notes.txt: result %#v, want it written", r)
	}

	// Reading a protected path is allowed.
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("KEY=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.Prompt(context.Background(), "读 .env"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if r := results(faux, 4)["call_5"]; r.IsError || !strings.Contains(r.Text, "KEY=1") {
		t.Errorf("read .env: result %#v, want its content", r)
	}
}

func TestProtectedPathsCustomPatterns(t *testing.T) {
	faux := ai.NewFaux(
		ai.FauxMessage(writeCall("call_1", "secrets/a"), writeCall("call_2", ".env")),
		ai.FauxMessage(ai.TextContent{Text: "好"}),
	)
	s, dir := guardedSession(t, faux, "secrets/")
	if err := s.Prompt(context.Background(), "写两个文件"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	got := results(faux, 2)
	if r := got["call_1"]; !r.IsError || exists(dir, "secrets/a") {
		t.Errorf("write secrets/a: result %#v, want it blocked", r)
	}
	if r := got["call_2"]; r.IsError || !exists(dir, ".env") {
		t.Errorf("write .env: result %#v, want it written: only the given patterns are protected", r)
	}
}

type recordingUI struct {
	mu      sync.Mutex
	notices []string
}

func (u *recordingUI) Notify(message string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.notices = append(u.notices, message)
}

func (u *recordingUI) Confirm(context.Context, string, string) bool { return false }

func TestProtectedPathsNotifiesOnlyWithUI(t *testing.T) {
	faux := ai.NewFaux(
		ai.FauxMessage(writeCall("call_1", ".env")),
		ai.FauxMessage(ai.TextContent{Text: "好"}),
		ai.FauxMessage(writeCall("call_2", "a/.env")),
		ai.FauxMessage(ai.TextContent{Text: "好"}),
	)
	s, _ := guardedSession(t, faux)
	// Without a UI the block still happens; there is just nobody to tell.
	if err := s.Prompt(context.Background(), "写 .env"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if r := results(faux, 2)["call_1"]; !r.IsError {
		t.Errorf("write .env without a UI: result %#v, want it blocked", r)
	}
	ui := &recordingUI{}
	s.BindUI(ui)
	if err := s.Prompt(context.Background(), "写 a/.env"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if want := []string{"Blocked write to protected path: a/.env"}; !slices.Equal(ui.notices, want) {
		t.Errorf("UI got %q, want %q", ui.notices, want)
	}
}
