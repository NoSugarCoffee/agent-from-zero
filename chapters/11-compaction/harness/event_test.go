package harness_test

import (
	"testing"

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
