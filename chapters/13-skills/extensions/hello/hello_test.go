package hello_test

import (
	"context"
	"slices"
	"sync"
	"testing"

	"afz/ai"
	"afz/env"
	"afz/extensions/hello"
	"afz/harness"
)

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

func TestHelloToolAndCommand(t *testing.T) {
	dir := t.TempDir()
	faux := ai.NewFaux(
		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "hello", Arguments: []byte(`{"name":"铁头"}`)}),
		ai.FauxMessage(ai.TextContent{Text: "打过招呼了"}),
	)
	local, err := env.NewLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	s, err := harness.CreateAgentSession(harness.SessionOptions{
		Cwd: dir, Stream: faux.Stream, Tools: nil, ContextCeiling: dir,
		Session: harness.InMemorySession(), Extensions: []harness.Extension{hello.Extension}, Env: local,
	})
	if err != nil {
		t.Fatalf("CreateAgentSession returned %v", err)
	}

	if err := s.Prompt(context.Background(), "跟铁头打个招呼"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	sent := faux.Calls()[1].Messages
	if got, want := sent[len(sent)-1], (ai.ToolResultMessage{ToolCallID: "call_1", ToolName: "hello", Text: "Hello, 铁头!", IsError: false}); got != want {
		t.Errorf("tool result is %#v, want %#v", got, want)
	}

	ui := &recordingUI{}
	s.BindUI(ui)
	if err := s.Prompt(context.Background(), "/hello 铁头"); err != nil {
		t.Fatalf("Prompt(/hello 铁头) returned %v", err)
	}
	if !slices.Equal(ui.notices, []string{"Hello, 铁头!"}) {
		t.Errorf("UI got %q, want [Hello, 铁头!]", ui.notices)
	}
	if n := len(faux.Calls()); n != 2 {
		t.Errorf("model called %d times, want 2: the command does not reach it", n)
	}
}
