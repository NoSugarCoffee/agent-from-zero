package ai

import "strings"

// IsRetryable reports whether a failed assistant message is worth sending again: rate limits,
// overloads, server errors, network errors and a stream cut short. Quota and billing errors and
// context overflow are not.
func IsRetryable(m AssistantMessage) bool {
	if m.StopReason != StopReasonError || IsContextOverflow(m) {
		return false
	}
	text := strings.ToLower(m.ErrorMessage)
	// An exhausted quota often comes as HTTP 429 too, but waiting a minute does not refill it; nor
	// does it shrink a request larger than the per-minute token limit.
	if containsAny(text, notRetryable) {
		return false
	}
	return containsAny(text, retryable)
}

// IsContextOverflow reports whether a failed assistant message says the request did not fit the
// model's context window.
func IsContextOverflow(m AssistantMessage) bool {
	return m.StopReason == StopReasonError && containsAny(strings.ToLower(m.ErrorMessage), overflow)
}

var (
	// "insufficient" alone would also catch "insufficient capacity", an overload worth retrying.
	notRetryable = []string{"insufficient_quota", "quota", "billing", "request too large"}
	retryable    = []string{
		"http 429", "http 500", "http 502", "http 503", "http 504",
		"rate limit", "overloaded", "timeout", "connection reset", "connection refused", "eof",
		strings.ToLower(errStreamCut),
	}
	// Providers word this differently; 413 is a body too large for the endpoint to accept at all.
	overflow = []string{
		"http 413", "context length", "context_length_exceeded", "maximum context",
		"too many tokens", "prompt is too long", "exceeds the context window",
	}
)

func containsAny(text string, needles []string) bool {
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}
