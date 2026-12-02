// Package modes holds the interfaces a user reaches an AgentSession through.
package modes

import (
	"context"
	"errors"
	"fmt"
	"io"

	"afz/agent"
	"afz/ai"
	"afz/harness"
)

// RunPrint sends one prompt and writes the text of the last assistant message to out, followed by a newline.
// It returns an error when the run ended in error or aborted (nothing is written), or was cut off
// by the output limit (the text is written first). An automatic compaction before the run and
// every automatic retry are reported on errOut, one line each, so out holds only the answer.
func RunPrint(ctx context.Context, s *harness.AgentSession, prompt string, out, errOut io.Writer) error {
	unsubscribe := s.Subscribe(func(e agent.AgentEvent) {
		// A line on stderr that cannot be written is not worth failing the answer for.
		switch e := e.(type) {
		case harness.CompactionEndEvent:
			// A manual compaction is its caller's own request, so it is not reported as automatic.
			if e.Reason != harness.CompactionManual {
				fmt.Fprintf(errOut, "auto-compaction: %d → %d tokens\n", e.TokensBefore, e.TokensAfter)
			}
		case harness.CompactionFailedEvent:
			fmt.Fprintln(errOut, "auto-compaction failed: "+e.Error)
		case harness.AutoRetryStartEvent:
			fmt.Fprintf(errOut, "retrying in %s (attempt %d/%d): %s\n", e.Delay, e.Attempt, e.MaxAttempts, e.ErrorMessage)
		}
	})
	err := s.Prompt(ctx, prompt)
	unsubscribe()
	if err != nil {
		return err
	}
	last, err := finalAnswer(s.Messages())
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(out, last.Text()); err != nil {
		return err
	}
	return cutOff(last)
}

// finalAnswer returns the last assistant message, or an error when the run ended in error or aborted.
func finalAnswer(messages []ai.Message) (ai.AssistantMessage, error) {
	last, ok := lastAssistant(messages)
	if !ok {
		return ai.AssistantMessage{}, errors.New("the run ended without an assistant message")
	}
	switch last.StopReason {
	case ai.StopReasonError, ai.StopReasonAborted:
		return ai.AssistantMessage{}, errors.New(last.ErrorMessage)
	}
	return last, nil
}

// cutOff reports an answer the output limit ended. Such an answer is still worth
// showing, but a script must be able to tell it from a complete one.
func cutOff(last ai.AssistantMessage) error {
	if last.StopReason == ai.StopReasonLength {
		return errors.New("the answer was cut off by the model's output limit")
	}
	return nil
}

func lastAssistant(messages []ai.Message) (ai.AssistantMessage, bool) {
	for i := len(messages) - 1; i >= 0; i-- {
		if m, ok := messages[i].(ai.AssistantMessage); ok {
			return m, true
		}
	}
	return ai.AssistantMessage{}, false
}
