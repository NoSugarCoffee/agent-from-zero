// Package modes holds the interfaces a user reaches an AgentSession through.
package modes

import (
	"context"
	"errors"
	"fmt"
	"io"

	"afz/ai"
	"afz/harness"
)

// RunPrint sends one prompt and writes the text of the last assistant message to out, followed by a newline.
// It returns an error when the run ended in error or aborted (nothing is written), or was cut off
// by the output limit (the text is written first).
func RunPrint(ctx context.Context, s *harness.AgentSession, prompt string, out io.Writer) error {
	if err := s.Prompt(ctx, prompt); err != nil {
		return err
	}
	last, ok := lastAssistant(s.Messages())
	if !ok {
		return errors.New("the run ended without an assistant message")
	}
	switch last.StopReason {
	case ai.StopReasonError, ai.StopReasonAborted:
		return errors.New(last.ErrorMessage)
	}
	if _, err := fmt.Fprintln(out, last.Text()); err != nil {
		return err
	}
	// A cut-off answer is still worth showing, but a script must be able to tell it from a complete one.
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
