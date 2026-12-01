package modes_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"afz/agent"
	"afz/ai"
	"afz/harness"
	"afz/modes"
)

func TestRunJSONWritesOneEventPerLine(t *testing.T) {
	s := newSession(t, ai.NewFaux(
		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"hello.sh"}`)}),
		ai.FauxMessage(ai.TextContent{Text: "它打印 hello"}),
	))
	var seen []string
	s.Subscribe(func(e agent.AgentEvent) { seen = append(seen, e.Type()) })

	var out strings.Builder
	if err := modes.RunJSON(context.Background(), s, "hello.sh 里是什么？", &out); err != nil {
		t.Fatalf("RunJSON returned %v", err)
	}
	if !strings.HasSuffix(out.String(), "\n") {
		t.Fatalf("output does not end with a newline: %q", out.String())
	}
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if lines[0] != `{"type":"agent_start"}` {
		t.Errorf("first line is %s, want {\"type\":\"agent_start\"}", lines[0])
	}
	var types []string
	for i, line := range lines {
		var event struct{ Type string }
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatalf("line %d is not JSON: %v\n%s", i+1, err, line)
		}
		types = append(types, event.Type)
	}
	if !slices.Equal(types, seen) {
		t.Errorf("event types in the output:\n got %v\nwant %v", types, seen)
	}
}

func TestRunJSONReportsError(t *testing.T) {
	s := newSession(t, ai.NewFaux(ai.AssistantMessage{StopReason: ai.StopReasonError, ErrorMessage: "boom"}))
	var out strings.Builder
	err := modes.RunJSON(context.Background(), s, "你好", &out)
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("RunJSON returned %v, want an error containing boom", err)
	}
	// The events are the whole output, the failed run's included: a consumer sees the error in message_end.
	if !strings.Contains(out.String(), `"errorMessage":"boom"`) {
		t.Errorf("output lacks the error message:\n%s", out.String())
	}
}

func TestRunJSONWritesCompactionEnd(t *testing.T) {
	faux := ai.NewFaux(longText("第一答"), longText("第二答"), text("## Goal\n摘要"), text("第三答"))
	s := newCompactingSession(t, faux, harness.CompactionSettings{ContextWindow: 50, ReserveTokens: 10, KeepRecentTokens: 1})
	for _, prompt := range []string{"第一问", "第二问"} {
		if err := s.Prompt(context.Background(), prompt); err != nil {
			t.Fatalf("Prompt returned %v", err)
		}
	}
	var compacted harness.CompactionEndEvent
	s.Subscribe(func(e agent.AgentEvent) {
		if end, ok := e.(harness.CompactionEndEvent); ok {
			compacted = end
		}
	})

	var out strings.Builder
	if err := modes.RunJSON(context.Background(), s, "第三问", &out); err != nil {
		t.Fatalf("RunJSON returned %v", err)
	}
	lines := strings.Split(out.String(), "\n")
	want := fmt.Sprintf(`{"type":"compaction_end","tokensBefore":%d,"tokensAfter":%d,"reason":"threshold"}`, compacted.TokensBefore, compacted.TokensAfter)
	if compacted.TokensBefore == 0 || lines[0] != want {
		t.Errorf("first line is\n%s\nwant\n%s", lines[0], want)
	}
	if lines[1] != `{"type":"agent_start"}` {
		t.Errorf("second line is %s, want the run's agent_start", lines[1])
	}
}

func TestRunJSONWritesCompactionFailed(t *testing.T) {
	failed := ai.AssistantMessage{StopReason: ai.StopReasonError, ErrorMessage: "openai: HTTP 500"}
	faux := ai.NewFaux(text("第一答"), text("第二答"), failed, text("第三答"))
	s := newCompactingSession(t, faux, harness.CompactionSettings{ContextWindow: 50, ReserveTokens: 10, KeepRecentTokens: 1})
	for _, prompt := range []string{"第一问", "第二问"} {
		if err := s.Prompt(context.Background(), prompt); err != nil {
			t.Fatalf("Prompt returned %v", err)
		}
	}
	var out strings.Builder
	if err := modes.RunJSON(context.Background(), s, "第三问", &out); err != nil {
		t.Fatalf("RunJSON returned %v", err)
	}
	lines := strings.Split(out.String(), "\n")
	if want := `{"type":"compaction_failed","error":"summarize: openai: HTTP 500"}`; lines[0] != want {
		t.Errorf("first line is\n%s\nwant\n%s", lines[0], want)
	}
	if lines[1] != `{"type":"agent_start"}` {
		t.Errorf("second line is %s, want the run's agent_start", lines[1])
	}
}

func TestRunJSONWritesRetryEvents(t *testing.T) {
	faux := ai.NewFaux(ai.AssistantMessage{StopReason: ai.StopReasonError, ErrorMessage: "openai: HTTP 429: slow down"}, text("答案"))
	s := newRetryingSession(t, faux, noSleep)
	var out strings.Builder
	if err := modes.RunJSON(context.Background(), s, "你好", &out); err != nil {
		t.Fatalf("RunJSON returned %v", err)
	}
	var retries []string
	for _, line := range strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n") {
		if strings.HasPrefix(line, `{"type":"auto_retry_`) {
			retries = append(retries, line)
		}
	}
	want := []string{
		`{"type":"auto_retry_start","attempt":1,"maxAttempts":3,"delayMs":2000,"errorMessage":"openai: HTTP 429: slow down"}`,
		`{"type":"auto_retry_end","success":true,"attempt":1}`,
	}
	if !slices.Equal(retries, want) {
		t.Errorf("retry lines:\n got %q\nwant %q", retries, want)
	}
	// The retry is a run of its own: its agent_start comes after auto_retry_start.
	if !strings.Contains(out.String(), want[0]+"\n"+`{"type":"agent_start"}`) {
		t.Errorf("auto_retry_start is not followed by the retry's agent_start:\n%s", out.String())
	}
}
