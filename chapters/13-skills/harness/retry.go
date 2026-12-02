package harness

import (
	"context"
	"errors"
	"time"

	"afz/agent"
	"afz/ai"
)

// RetrySettings decides how a session sends a failed request again.
type RetrySettings struct {
	MaxRetries int           // 0 turns automatic retry off
	BaseDelay  time.Duration // the first wait; each next one doubles
	MaxDelay   time.Duration // a wait longer than this ends the retries instead; 0 means no limit
	// Sleep waits d or until ctx is done. nil means a real timer. Demos and tests replace it.
	Sleep func(ctx context.Context, d time.Duration) error
}

// DefaultRetrySettings are pi's defaults.
var DefaultRetrySettings = RetrySettings{MaxRetries: 3, BaseDelay: 2 * time.Second, MaxDelay: 60 * time.Second}

// AutoRetryStartEvent is "auto_retry_start": a request failed in a way worth repeating, and the
// session waits Delay before attempt Attempt of MaxAttempts. AgentSession sends it; the loop never does.
type AutoRetryStartEvent struct {
	Attempt, MaxAttempts int
	Delay                time.Duration
	ErrorMessage         string
}

// Type returns "auto_retry_start".
func (AutoRetryStartEvent) Type() string { return "auto_retry_start" }

// AutoRetryEndEvent is "auto_retry_end": the retries that started with auto_retry_start are over.
// Attempt is how many were made; FinalError is set when they did not succeed.
type AutoRetryEndEvent struct {
	Success    bool
	Attempt    int
	FinalError string
}

// Type returns "auto_retry_end".
func (AutoRetryEndEvent) Type() string { return "auto_retry_end" }

// retryCancelled is the FinalError of retries that Abort or a cancelled ctx stopped.
const retryCancelled = "retry cancelled"

// retryPreempted is the FinalError of retries given up because another run started during the wait
// or the overflow compaction.
const retryPreempted = "retry cancelled: another run started"

// recoverFromFailure runs after a run of Prompt or Continue. While the transcript ends in a failed
// answer, it compacts once for a context overflow and waits and retries for a retryable error;
// any other failure stays as it is. aborted is the abort signal taken before the run, so an
// Abort that comes while the run ends, before the wait has begun, still stops the retries.
func (s *AgentSession) recoverFromFailure(ctx context.Context, aborted <-chan struct{}) error {
	// One context for the whole recovery, ended by Abort too: after the run the Agent is idle,
	// and its own Abort would reach neither the wait nor a compaction.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// An Abort that already came cancels now, not whenever the goroutine below gets to run.
	select {
	case <-aborted:
		cancel()
	default:
	}
	go func() {
		select {
		case <-aborted:
			cancel()
		case <-ctx.Done():
		}
	}()

	attempt := 0 // retries started so far
	compacted := false
	for {
		messages := s.agent.Messages()
		// The Agent is idle during the wait and the compaction, which take seconds, so a Prompt may
		// start, and even finish, a run meanwhile. Whatever it added follows the failed answer, and
		// retrying after it would answer the wrong turn, or retry a failure that run's own Prompt
		// is already recovering.
		here := position{leaf: s.session.LeafID(), messages: len(messages)}
		last, failed := lastFailure(messages)
		switch {
		case !failed:
			if attempt > 0 {
				// An aborted retry is the user stopping it, not a success.
				if last.StopReason == ai.StopReasonAborted {
					s.emit(AutoRetryEndEvent{Success: false, Attempt: attempt, FinalError: retryCancelled})
				} else {
					s.emit(AutoRetryEndEvent{Success: true, Attempt: attempt})
				}
			}
			return nil
		case ai.IsContextOverflow(last):
			// A second overflow right after compacting means the newest turn alone is too big.
			if compacted {
				s.endRetries(attempt, last.ErrorMessage)
				return nil
			}
			compacted = true
			switch s.compactForOverflow(ctx, here) {
			case overflowPreempted:
				s.endRetries(attempt, retryPreempted)
				return nil
			case overflowNotCompacted:
				s.endRetries(attempt, last.ErrorMessage)
				return nil
			}
			// The compaction moved the leaf and replaced the transcript; that is the new place to hold.
			here = position{leaf: s.session.LeafID(), messages: len(s.agent.Messages())}
		case ai.IsRetryable(last) && attempt < s.retry.MaxRetries:
			delay := retryDelay(s.retry.BaseDelay, attempt+1)
			if s.retry.MaxDelay > 0 && delay > s.retry.MaxDelay {
				s.endRetries(attempt, last.ErrorMessage)
				return nil
			}
			attempt++
			s.emit(AutoRetryStartEvent{Attempt: attempt, MaxAttempts: s.retry.MaxRetries, Delay: delay, ErrorMessage: last.ErrorMessage})
			if !s.waitToRetry(ctx, delay) {
				s.emit(AutoRetryEndEvent{Success: false, Attempt: attempt, FinalError: retryCancelled})
				return nil
			}
		default:
			s.endRetries(attempt, last.ErrorMessage)
			return nil
		}
		if s.moved(here) {
			s.endRetries(attempt, retryPreempted)
			return nil
		}
		// A new run on the same path: saved like any other, and the failed answer before it is
		// left out of the request by the model layer.
		err := s.agent.Retry(ctx)
		// A run that started right after the check above.
		if errors.Is(err, agent.ErrBusy) {
			s.endRetries(attempt, retryPreempted)
			return nil
		}
		if err := s.finishRun(err); err != nil {
			return err
		}
	}
}

// position is where the session stood when recovery last looked. A run moves both: the leaf with
// every saved message, the transcript length even when a save failed.
type position struct {
	leaf     string
	messages int
}

// moved reports whether another run is active, or has run, since here was taken.
func (s *AgentSession) moved(here position) bool {
	return s.agent.IsStreaming() || s.session.LeafID() != here.leaf || len(s.agent.Messages()) != here.messages
}

// lastFailure returns the last message when it is an assistant message, and reports whether it ended in error.
func lastFailure(messages []agent.AgentMessage) (ai.AssistantMessage, bool) {
	if len(messages) == 0 {
		return ai.AssistantMessage{}, false
	}
	last, ok := messages[len(messages)-1].(ai.AssistantMessage)
	return last, ok && last.StopReason == ai.StopReasonError
}

// endRetries reports retries that gave up; without any started there is nothing to end.
func (s *AgentSession) endRetries(attempt int, finalError string) {
	if attempt > 0 {
		s.emit(AutoRetryEndEvent{Success: false, Attempt: attempt, FinalError: finalError})
	}
}

// retryDelay is base * 2^(attempt-1).
func retryDelay(base time.Duration, attempt int) time.Duration {
	// The cap keeps the shift from overflowing; such a wait is past any MaxDelay anyway.
	return base << min(attempt-1, 30)
}

// waitToRetry waits d and reports whether the retry should go ahead.
func (s *AgentSession) waitToRetry(ctx context.Context, d time.Duration) bool {
	// Checked first: a replaced Sleep may not look at ctx, and an Abort may already have come.
	if ctx.Err() != nil {
		return false
	}
	sleep := s.retry.Sleep
	if sleep == nil {
		sleep = sleepTimer
	}
	return sleep(ctx, d) == nil && ctx.Err() == nil
}

// sleepTimer waits d or until ctx is done.
func sleepTimer(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// overflowOutcome is how compactForOverflow ended.
type overflowOutcome int

const (
	overflowCompacted    overflowOutcome = iota // the context is smaller; retry
	overflowNotCompacted                        // off, nothing to compact, not smaller, failed or cancelled
	overflowPreempted                           // another run took over the session meanwhile
)

// compactForOverflow compacts after the model said the request did not fit; here is where the
// session stood before. A failure is reported like one before a run; a cancellation is not, and
// neither is the failure of a compaction that another run overtook: that run is no failure.
func (s *AgentSession) compactForOverflow(ctx context.Context, here position) overflowOutcome {
	if s.compaction.ContextWindow <= 0 {
		return overflowNotCompacted
	}
	_, err := s.compact(ctx, "", CompactionOverflow)
	switch {
	case err == nil:
		return overflowCompacted
	case s.moved(here) || errors.Is(err, agent.ErrBusy):
		return overflowPreempted
	case ctx.Err() == nil && !errors.Is(err, ErrNothingToCompact) && !errors.Is(err, ErrCompactionNotSmaller):
		s.emit(CompactionFailedEvent{Error: err.Error()})
	}
	return overflowNotCompacted
}
