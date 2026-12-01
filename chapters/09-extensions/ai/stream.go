package ai

import (
	"context"
	"errors"
	"iter"
)

// StreamFunc calls a model. The sequence always ends with exactly one EventDone or EventError.
type StreamFunc func(ctx context.Context, req Context) iter.Seq[AssistantEvent]

// Collect drains a stream and returns its final message.
// It returns an error when the stream ends without EventDone or EventError.
func Collect(events iter.Seq[AssistantEvent]) (AssistantMessage, error) {
	for event := range events {
		switch e := event.(type) {
		case EventDone:
			return e.Message, nil
		case EventError:
			return e.Message, nil
		}
	}
	return AssistantMessage{}, errors.New("ai: stream ended without EventDone or EventError; the model call was cut off")
}
