package modes_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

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

func newSession(t *testing.T, faux *ai.Faux) *harness.AgentSession {
	t.Helper()
	return newCompactingSession(t, faux, harness.CompactionSettings{})
}

// newCompactingSession is newSession with the given compaction settings.
func newCompactingSession(t *testing.T, faux *ai.Faux, compaction harness.CompactionSettings) *harness.AgentSession {
	t.Helper()
	return newSessionWith(t, faux, compaction, harness.RetrySettings{})
}

// newRetryingSession is newSession with the default retry settings and sleep in place of the timer.
func newRetryingSession(t *testing.T, faux *ai.Faux, sleep func(context.Context, time.Duration) error) *harness.AgentSession {
	t.Helper()
	retry := harness.DefaultRetrySettings
	retry.Sleep = sleep
	return newSessionWith(t, faux, harness.CompactionSettings{}, retry)
}

func noSleep(ctx context.Context, d time.Duration) error { return nil }

func newSessionWith(t *testing.T, faux *ai.Faux, compaction harness.CompactionSettings, retry harness.RetrySettings) *harness.AgentSession {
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
		Compaction:     compaction,
		Retry:          retry,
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
	if err := modes.RunPrint(context.Background(), s, "hello.sh 里是什么？", &out, io.Discard); err != nil {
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
			err := modes.RunPrint(context.Background(), s, "你好", &out, io.Discard)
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
	err := modes.RunPrint(context.Background(), s, "你好", &out, io.Discard)
	if err == nil || err.Error() != "the answer was cut off by the model's output limit" {
		t.Errorf("RunPrint returned %v, want the truncation error", err)
	}
	if out.String() != "半句\n" {
		t.Errorf("out is %q, want %q", out.String(), "半句\n")
	}
}

func TestRunPrintReportsAutoCompactionOnErrOut(t *testing.T) {
	failed := ai.AssistantMessage{StopReason: ai.StopReasonError, ErrorMessage: "openai: HTTP 500"}
	cases := []struct {
		name    string
		summary ai.AssistantMessage
		want    *regexp.Regexp
	}{
		{"success", ai.FauxMessage(ai.TextContent{Text: "## Goal\n摘要"}), regexp.MustCompile(`^auto-compaction: \d+ → \d+ tokens\n$`)},
		{"failure", failed, regexp.MustCompile(`^auto-compaction failed: summarize: openai: HTTP 500\n$`)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			faux := ai.NewFaux(
				ai.FauxMessage(ai.TextContent{Text: "第一答"}), ai.FauxMessage(ai.TextContent{Text: "第二答"}),
				c.summary, ai.FauxMessage(ai.TextContent{Text: "第三答"}),
			)
			s := newCompactingSession(t, faux, harness.CompactionSettings{ContextWindow: 50, ReserveTokens: 10, KeepRecentTokens: 1})
			for _, prompt := range []string{"第一问", "第二问"} {
				if err := s.Prompt(context.Background(), prompt); err != nil {
					t.Fatalf("Prompt returned %v", err)
				}
			}
			var out, errOut strings.Builder
			if err := modes.RunPrint(context.Background(), s, "第三问", &out, &errOut); err != nil {
				t.Fatalf("RunPrint returned %v", err)
			}
			if out.String() != "第三答\n" {
				t.Errorf("out is %q, want only the answer", out.String())
			}
			if !c.want.MatchString(errOut.String()) {
				t.Errorf("errOut is %q, want it to match %s", errOut.String(), c.want)
			}
		})
	}
}

func TestRunPrintReportsRetriesOnErrOut(t *testing.T) {
	faux := ai.NewFaux(
		ai.AssistantMessage{StopReason: ai.StopReasonError, ErrorMessage: "openai: HTTP 429: slow down"},
		ai.AssistantMessage{StopReason: ai.StopReasonError, ErrorMessage: "openai: HTTP 503: overloaded"},
		ai.FauxMessage(ai.TextContent{Text: "答案"}),
	)
	s := newRetryingSession(t, faux, noSleep)
	var out, errOut strings.Builder
	if err := modes.RunPrint(context.Background(), s, "你好", &out, &errOut); err != nil {
		t.Fatalf("RunPrint returned %v", err)
	}
	if out.String() != "答案\n" {
		t.Errorf("out is %q, want only the answer", out.String())
	}
	want := "retrying in 2s (attempt 1/3): openai: HTTP 429: slow down\nretrying in 4s (attempt 2/3): openai: HTTP 503: overloaded\n"
	if errOut.String() != want {
		t.Errorf("errOut is %q, want %q", errOut.String(), want)
	}
}

func TestRunPrintFailsWhenRetriesRunOut(t *testing.T) {
	failed := ai.AssistantMessage{StopReason: ai.StopReasonError, ErrorMessage: "openai: HTTP 503: overloaded"}
	s := newRetryingSession(t, ai.NewFaux(failed, failed, failed, failed), noSleep)
	var out, errOut strings.Builder
	err := modes.RunPrint(context.Background(), s, "你好", &out, &errOut)
	if err == nil || err.Error() != "openai: HTTP 503: overloaded" {
		t.Errorf("RunPrint returned %v, want the last error", err)
	}
	if out.Len() != 0 || strings.Count(errOut.String(), "retrying in ") != 3 {
		t.Errorf("out is %q and errOut %q, want nothing and three retry lines", out.String(), errOut.String())
	}
}
