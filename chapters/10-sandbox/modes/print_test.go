package modes_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"afz/ai"
	"afz/env"
	"afz/harness"
	"afz/modes"
	"afz/tools"
)

// localEnv is an env.Local rooted at dir.
func localEnv(t *testing.T, dir string) *env.Local {
	t.Helper()
	local, err := env.NewLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	return local
}

func newSession(t *testing.T, faux *ai.Faux, extensions ...harness.Extension) *harness.AgentSession {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hello.sh"), []byte("echo hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	local := localEnv(t, dir)
	s, err := harness.CreateAgentSession(harness.SessionOptions{
		Cwd:            dir,
		Stream:         faux.Stream,
		Tools:          tools.Coding(local),
		ContextCeiling: dir,
		Session:        harness.InMemorySession(),
		Env:            local,
		Extensions:     extensions,
	})
	if err != nil {
		t.Fatalf("CreateAgentSession returned %v", err)
	}
	return s
}

func TestRunPrintWritesTheLastAnswer(t *testing.T) {
	s := newSession(t, ai.NewFaux(
		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"hello.sh"}`)}),
		ai.FauxMessage(ai.TextContent{Text: "答案"}),
	))
	var out strings.Builder
	if err := modes.RunPrint(context.Background(), s, "hello.sh 里是什么？", &out); err != nil {
		t.Fatalf("RunPrint returned %v", err)
	}
	if out.String() != "答案\n" {
		t.Errorf("out is %q, want %q", out.String(), "答案\n")
	}
}

func TestRunPrintReportsErrorAndAbort(t *testing.T) {
	for _, reason := range []ai.StopReason{ai.StopReasonError, ai.StopReasonAborted} {
		t.Run(string(reason), func(t *testing.T) {
			s := newSession(t, ai.NewFaux(ai.AssistantMessage{StopReason: reason, ErrorMessage: "boom"}))
			var out strings.Builder
			err := modes.RunPrint(context.Background(), s, "你好", &out)
			if err == nil || !strings.Contains(err.Error(), "boom") {
				t.Errorf("RunPrint returned %v, want an error containing boom", err)
			}
			if out.Len() != 0 {
				t.Errorf("out is %q, want empty", out.String())
			}
		})
	}
}

func TestRunPrintReportsTruncation(t *testing.T) {
	s := newSession(t, ai.NewFaux(ai.AssistantMessage{
		Content:    []ai.AssistantContent{ai.TextContent{Text: "半句"}},
		StopReason: ai.StopReasonLength,
	}))
	var out strings.Builder
	err := modes.RunPrint(context.Background(), s, "你好", &out)
	if err == nil || err.Error() != "the answer was cut off by the model's output limit" {
		t.Errorf("RunPrint returned %v, want the truncation error", err)
	}
	if out.String() != "半句\n" {
		t.Errorf("out is %q, want %q", out.String(), "半句\n")
	}
}

func TestRunPrintDoesNotReuseAnAnswerFromBeforeACommand(t *testing.T) {
	noop := func(api *harness.ExtensionAPI) {
		api.RegisterCommand(harness.Command{
			Name: "noop",
			Run:  func(context.Context, string, harness.ExtensionContext) error { return nil },
		})
	}
	s := newSession(t, ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "旧回答"})), noop)
	if err := s.Prompt(context.Background(), "第一问"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	var out strings.Builder
	err := modes.RunPrint(context.Background(), s, "/noop", &out)
	if err == nil || err.Error() != "the run ended without an assistant message" {
		t.Errorf("RunPrint returned %v, want no assistant message error", err)
	}
	if out.Len() != 0 {
		t.Errorf("out is %q, want empty", out.String())
	}
}
