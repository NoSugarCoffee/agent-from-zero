package harness_test

import (
	"testing"
	"time"

	"afz/agent"
	"afz/harness"
)

func TestMarshalEvent(t *testing.T) {
	cases := []struct {
		event agent.AgentEvent
		want  string
	}{
		{harness.CompactionEndEvent{TokensBefore: 1234, TokensAfter: 321, Reason: harness.CompactionThreshold},
			`{"type":"compaction_end","tokensBefore":1234,"tokensAfter":321,"reason":"threshold"}`},
		{harness.CompactionFailedEvent{Error: "summarize: openai: HTTP 500 <x> & y"},
			`{"type":"compaction_failed","error":"summarize: openai: HTTP 500 <x> & y"}`},
		{harness.AutoRetryStartEvent{Attempt: 1, MaxAttempts: 3, Delay: 2 * time.Second, ErrorMessage: "openai: HTTP 429: <slow down> & wait"},
			`{"type":"auto_retry_start","attempt":1,"maxAttempts":3,"delayMs":2000,"errorMessage":"openai: HTTP 429: <slow down> & wait"}`},
		{harness.AutoRetryEndEvent{Success: false, Attempt: 3, FinalError: "openai: HTTP 503"},
			`{"type":"auto_retry_end","success":false,"attempt":3,"finalError":"openai: HTTP 503"}`},
		// A success has no finalError.
		{harness.AutoRetryEndEvent{Success: true, Attempt: 2, FinalError: ""},
			`{"type":"auto_retry_end","success":true,"attempt":2}`},
		{harness.CompactionEndEvent{TokensBefore: 900, TokensAfter: 300, Reason: harness.CompactionOverflow},
			`{"type":"compaction_end","tokensBefore":900,"tokensAfter":300,"reason":"overflow"}`},
		// Every other event is the agent's, encoded as agent.MarshalEvent does.
		{agent.AgentStart{}, `{"type":"agent_start"}`},
	}
	for _, c := range cases {
		got, err := harness.MarshalEvent(c.event)
		if err != nil {
			t.Fatalf("MarshalEvent(%#v) returned %v", c.event, err)
		}
		if string(got) != c.want {
			t.Errorf("MarshalEvent(%#v) = %s, want %s", c.event, got, c.want)
		}
	}
}
