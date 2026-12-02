package modes

import (
	"context"
	"io"

	"afz/agent"
	"afz/harness"
)

// RunJSON sends one prompt and writes every event as one line of JSON.
// The return value follows RunPrint: an error when the run ended in error, aborted or cut off.
func RunJSON(ctx context.Context, s *harness.AgentSession, prompt string, out io.Writer) error {
	// The listener runs on the run's goroutine while RunJSON waits in Prompt, so
	// writeErr is read only after Prompt returns. Once a write fails the rest of
	// the stream is skipped: a consumer must not see events with a gap in them.
	var writeErr error
	unsubscribe := s.Subscribe(func(e agent.AgentEvent) {
		if writeErr != nil {
			return
		}
		line, err := harness.MarshalEvent(e)
		if err != nil {
			writeErr = err
			return
		}
		_, writeErr = out.Write(append(line, '\n'))
	})
	err := s.Prompt(ctx, prompt)
	unsubscribe()
	if err != nil {
		return err
	}
	if writeErr != nil {
		return writeErr
	}
	last, err := finalAnswer(s.Messages())
	if err != nil {
		return err
	}
	return cutOff(last)
}
