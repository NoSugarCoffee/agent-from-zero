package ai

import "testing"

func TestIsRetryableAndOverflow(t *testing.T) {
	cases := []struct {
		name      string
		message   string
		retryable bool
		overflow  bool
	}{
		{"rate limit", `openai: HTTP 429: {"error":{"message":"Rate limit reached for gpt-4o-mini","type":"requests"}}`, true, false},
		{"server error", `openai: HTTP 500: {"error":{"message":"The server had an error while processing your request."}}`, true, false},
		{"bad gateway", "openai: HTTP 502: <html>Bad Gateway</html>", true, false},
		{"overloaded", `openai: HTTP 503: {"error":{"message":"The engine is currently overloaded, please try again later"}}`, true, false},
		{"gateway timeout", "openai: HTTP 504: upstream request timeout", true, false},
		{"overloaded without a status", "openai: malformed stream chunk \"model overloaded\": invalid character", true, false},
		{"connection refused", `openai: request failed: Post "http://127.0.0.1:1/v1/chat/completions": dial tcp 127.0.0.1:1: connect: connection refused`, true, false},
		{"client timeout", `openai: request failed: Post "https://api.example.com/v1/chat/completions": context deadline exceeded (Client.Timeout exceeded while awaiting headers)`, true, false},
		{"connection reset", "openai: reading the stream failed: read tcp 127.0.0.1:50000->127.0.0.1:443: read: connection reset by peer", true, false},
		{"unexpected EOF", `openai: request failed: Post "https://api.example.com/v1/chat/completions": EOF`, true, false},
		{"stream cut", errStreamCut, true, false},
		{"insufficient capacity", `openai: HTTP 503: {"error":{"message":"insufficient capacity, try again shortly"}}`, true, false},
		{"request too large", `openai: HTTP 429: {"error":{"message":"Request too large for gpt-4o in organization org-x on tokens per min (TPM): Limit 30000, Requested 45000.","type":"tokens"}}`, false, false},
		{"quota", `openai: HTTP 429: {"error":{"message":"You exceeded your current quota, please check your plan and billing details.","type":"insufficient_quota"}}`, false, false},
		{"billing", `openai: HTTP 402: {"error":{"message":"Billing hard limit has been reached"}}`, false, false},
		{"context length", `openai: HTTP 400: {"error":{"message":"This model's maximum context length is 128000 tokens. However, your messages resulted in 130000 tokens.","code":"context_length_exceeded"}}`, false, true},
		{"too large", "openai: HTTP 413: Request Entity Too Large", false, true},
		{"prompt too long", `openai: HTTP 400: {"error":{"message":"prompt is too long: 210000 tokens > 200000 maximum"}}`, false, true},
		{"too many tokens", `openai: HTTP 400: {"error":{"message":"Too many tokens in the request"}}`, false, true},
		{"window", `openai: HTTP 400: {"error":{"message":"Input exceeds the context window of this model"}}`, false, true},
		{"overflow that also says timeout", `openai: HTTP 500: {"error":{"message":"context_length_exceeded after timeout"}}`, false, true},
		{"bad request", `openai: HTTP 400: {"error":{"message":"Invalid value for 'tool_choice'"}}`, false, false},
		{"unauthorized", `openai: HTTP 401: {"error":{"message":"Incorrect API key provided"}}`, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := AssistantMessage{StopReason: StopReasonError, ErrorMessage: c.message}
			if got := IsRetryable(m); got != c.retryable {
				t.Errorf("IsRetryable = %v, want %v", got, c.retryable)
			}
			if got := IsContextOverflow(m); got != c.overflow {
				t.Errorf("IsContextOverflow = %v, want %v", got, c.overflow)
			}
		})
	}

	// Only a failed message counts: an aborted one or an answer that quotes an error is not a failure.
	for _, reason := range []StopReason{StopReasonAborted, StopReasonStop, StopReasonLength} {
		m := AssistantMessage{StopReason: reason, ErrorMessage: "openai: HTTP 429: context length"}
		if IsRetryable(m) || IsContextOverflow(m) {
			t.Errorf("StopReason %s: IsRetryable = %v, IsContextOverflow = %v, want both false", reason, IsRetryable(m), IsContextOverflow(m))
		}
	}
}
