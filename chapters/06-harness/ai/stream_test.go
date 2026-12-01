package ai

import (
	"iter"
	"slices"
	"testing"
)

func TestEstimateTokens(t *testing.T) {
	cases := []struct {
		text string
		want int
	}{
		{"", 0},
		{"abcd", 1},
		{"abcde", 2},
		{"你好世界啊", 2},
	}
	for _, c := range cases {
		if got := EstimateTokens(c.text); got != c.want {
			t.Errorf("EstimateTokens(%q) = %d, want %d", c.text, got, c.want)
		}
	}
}

func TestCollect(t *testing.T) {
	done := AssistantMessage{Content: []AssistantContent{TextContent{Text: "ok"}}, StopReason: StopReasonStop}
	failed := AssistantMessage{StopReason: StopReasonError, ErrorMessage: "boom"}

	t.Run("done", func(t *testing.T) {
		got, err := Collect(slices.Values([]AssistantEvent{EventStart{}, EventDone{Message: done}}))
		if err != nil || got.Text() != "ok" || got.StopReason != StopReasonStop {
			t.Fatalf("got %+v, %v", got, err)
		}
	})
	t.Run("error event", func(t *testing.T) {
		got, err := Collect(slices.Values([]AssistantEvent{EventStart{}, EventError{Message: failed}}))
		if err != nil || got.ErrorMessage != "boom" || got.StopReason != StopReasonError {
			t.Fatalf("got %+v, %v", got, err)
		}
	})
	t.Run("no terminal event", func(t *testing.T) {
		var events iter.Seq[AssistantEvent] = slices.Values([]AssistantEvent{EventStart{}, EventTextDelta{Delta: "x"}})
		if _, err := Collect(events); err == nil {
			t.Fatal("want an error for a stream without EventDone or EventError")
		}
	})
}
