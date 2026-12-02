package harness_test

import (
	"context"
	"encoding/json"
	"iter"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"afz/agent"
	"afz/ai"
	"afz/harness"
	"afz/replay"
	"afz/tools"
)

// retrySession is a session on stream with the given retry and compaction settings.
func retrySession(t *testing.T, stream ai.StreamFunc, m *harness.SessionManager, retry harness.RetrySettings, compaction harness.CompactionSettings) *harness.AgentSession {
	t.Helper()
	dir := t.TempDir()
	local := localEnv(t, dir)
	s, err := harness.CreateAgentSession(harness.SessionOptions{
		Cwd:            dir,
		Stream:         stream,
		Tools:          tools.Coding(local),
		ContextCeiling: dir,
		Session:        m,
		Env:            local,
		Compaction:     compaction,
		Retry:          retry,
	})
	if err != nil {
		t.Fatalf("CreateAgentSession returned %v", err)
	}
	return s
}

// sleeps records every wait and returns at once.
type sleeps struct {
	mu   sync.Mutex
	got  []time.Duration
	done func(ctx context.Context) error // nil returns nil at once
}

func (s *sleeps) sleep(ctx context.Context, d time.Duration) error {
	s.mu.Lock()
	s.got = append(s.got, d)
	s.mu.Unlock()
	if s.done != nil {
		return s.done(ctx)
	}
	return nil
}

func (s *sleeps) all() []time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.got)
}

// retrySettings are the defaults with the sleep replaced.
func retrySettings(s *sleeps) harness.RetrySettings {
	settings := harness.DefaultRetrySettings
	settings.Sleep = s.sleep
	return settings
}

// retryEvents collects the auto_retry events the session sends, as their JSON lines.
func retryEvents(t *testing.T, s *harness.AgentSession) func() []string {
	var mu sync.Mutex
	var lines []string
	s.Subscribe(func(e agent.AgentEvent) {
		switch e.(type) {
		case harness.AutoRetryStartEvent, harness.AutoRetryEndEvent:
			line, err := harness.MarshalEvent(e)
			if err != nil {
				t.Errorf("MarshalEvent returned %v", err)
			}
			mu.Lock()
			lines = append(lines, string(line))
			mu.Unlock()
		}
	})
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(lines)
	}
}

func failure(message string) ai.AssistantMessage {
	return ai.AssistantMessage{StopReason: ai.StopReasonError, ErrorMessage: message}
}

// openAIServer answers each request with the next status and body, as an OpenAI-compatible
// endpoint would, and records the roles and texts of every request's messages.
func openAIServer(t *testing.T, responses ...openAIResponse) (stream ai.StreamFunc, requests func() [][]string) {
	t.Helper()
	var mu sync.Mutex
	var bodies [][]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Role    string  `json:"role"`
				Content *string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		var messages []string
		for _, m := range body.Messages {
			// The system prompt is long and the same in every request.
			if m.Role == "system" {
				continue
			}
			content := "<null>"
			if m.Content != nil {
				content = *m.Content
			}
			messages = append(messages, m.Role+": "+content)
		}
		mu.Lock()
		i := len(bodies)
		bodies = append(bodies, messages)
		mu.Unlock()
		if i >= len(responses) {
			http.Error(w, "no response left", http.StatusTeapot)
			return
		}
		w.WriteHeader(responses[i].status)
		w.Write(responses[i].body)
	}))
	t.Cleanup(srv.Close)
	return ai.NewOpenAI(ai.OpenAIConfig{BaseURL: srv.URL, APIKey: "k", Model: "m"}), func() [][]string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(bodies)
	}
}

type openAIResponse struct {
	status int
	body   []byte
}

func TestAgentSessionRetriesWithBackoff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	stream, requests := openAIServer(t,
		openAIResponse{http.StatusTooManyRequests, []byte(`{"error":{"message":"Rate limit reached"}}`)},
		openAIResponse{http.StatusServiceUnavailable, []byte(`{"error":{"message":"overloaded"}}`)},
		openAIResponse{http.StatusOK, replay.TextReply},
	)
	var slept sleeps
	s := retrySession(t, stream, openSession(t, path), retrySettings(&slept), harness.CompactionSettings{})
	events := retryEvents(t, s)
	promptAll(t, s, "你好")

	if got, want := slept.all(), []time.Duration{2 * time.Second, 4 * time.Second}; !slices.Equal(got, want) {
		t.Errorf("waits = %v, want %v", got, want)
	}
	want := []string{
		`{"type":"auto_retry_start","attempt":1,"maxAttempts":3,"delayMs":2000,"errorMessage":"openai: HTTP 429: {\"error\":{\"message\":\"Rate limit reached\"}}"}`,
		`{"type":"auto_retry_start","attempt":2,"maxAttempts":3,"delayMs":4000,"errorMessage":"openai: HTTP 503: {\"error\":{\"message\":\"overloaded\"}}"}`,
		`{"type":"auto_retry_end","success":true,"attempt":2}`,
	}
	if got := events(); !slices.Equal(got, want) {
		t.Errorf("events:\n got %q\nwant %q", got, want)
	}
	// Every request carries the prompt alone: the endpoint never sees the failed answers.
	if got, want := requests(), [][]string{{"user: 你好"}, {"user: 你好"}, {"user: 你好"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("requests carried %q, want %q", got, want)
	}

	// The file keeps the failed answers on one path, and the reopened context ends in the answer.
	for name, messages := range map[string][]agent.AgentMessage{"Messages()": s.Messages(), "reopened BuildContext()": openSession(t, path).BuildContext()} {
		if got, want := roleList(messages), []ai.Role{ai.RoleUser, ai.RoleAssistant, ai.RoleAssistant, ai.RoleAssistant}; !slices.Equal(got, want) {
			t.Errorf("%s roles = %v, want %v", name, got, want)
			continue
		}
		last := messages[3].(ai.AssistantMessage)
		if last.StopReason != ai.StopReasonStop || last.Text() != "你好，我是一个编程助手。" {
			t.Errorf("%s ends with %#v, want the answer", name, last)
		}
	}
}

func roleList(messages []agent.AgentMessage) []ai.Role {
	var roles []ai.Role
	for _, m := range messages {
		roles = append(roles, m.Role())
	}
	return roles
}

func TestAgentSessionGivesUpAfterMaxRetries(t *testing.T) {
	t.Run("out of attempts", func(t *testing.T) {
		faux := ai.NewFaux(failure("openai: HTTP 503: a"), failure("openai: HTTP 503: b"), failure("openai: HTTP 503: c"), failure("openai: HTTP 503: d"))
		var slept sleeps
		s := retrySession(t, faux.Stream, harness.InMemorySession(), retrySettings(&slept), harness.CompactionSettings{})
		events := retryEvents(t, s)
		promptAll(t, s, "你好")

		if got, want := slept.all(), []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second}; !slices.Equal(got, want) {
			t.Errorf("waits = %v, want %v", got, want)
		}
		want := []string{
			`{"type":"auto_retry_start","attempt":1,"maxAttempts":3,"delayMs":2000,"errorMessage":"openai: HTTP 503: a"}`,
			`{"type":"auto_retry_start","attempt":2,"maxAttempts":3,"delayMs":4000,"errorMessage":"openai: HTTP 503: b"}`,
			`{"type":"auto_retry_start","attempt":3,"maxAttempts":3,"delayMs":8000,"errorMessage":"openai: HTTP 503: c"}`,
			`{"type":"auto_retry_end","success":false,"attempt":3,"finalError":"openai: HTTP 503: d"}`,
		}
		if got := events(); !slices.Equal(got, want) {
			t.Errorf("events:\n got %q\nwant %q", got, want)
		}
		if n := len(faux.Calls()); n != 4 {
			t.Errorf("model was called %d times, want 4", n)
		}
	})

	t.Run("wait longer than MaxDelay", func(t *testing.T) {
		faux := ai.NewFaux(failure("openai: HTTP 503: a"), failure("openai: HTTP 503: b"), failure("openai: HTTP 503: c"))
		var slept sleeps
		settings := retrySettings(&slept)
		settings.MaxDelay = 5 * time.Second
		s := retrySession(t, faux.Stream, harness.InMemorySession(), settings, harness.CompactionSettings{})
		events := retryEvents(t, s)
		promptAll(t, s, "你好")

		// The third wait would be 8s.
		if got, want := slept.all(), []time.Duration{2 * time.Second, 4 * time.Second}; !slices.Equal(got, want) {
			t.Errorf("waits = %v, want %v", got, want)
		}
		if got := events(); len(got) != 3 || got[2] != `{"type":"auto_retry_end","success":false,"attempt":2,"finalError":"openai: HTTP 503: c"}` {
			t.Errorf("events = %q, want two starts and a failed end after attempt 2", got)
		}
		if n := len(faux.Calls()); n != 3 {
			t.Errorf("model was called %d times, want 3", n)
		}
	})
}

func TestAgentSessionDoesNotRetryQuotaErrors(t *testing.T) {
	for name, message := range map[string]string{
		"quota":    `openai: HTTP 429: {"error":{"message":"You exceeded your current quota","type":"insufficient_quota"}}`,
		"bad key":  `openai: HTTP 401: {"error":{"message":"Incorrect API key provided"}}`,
		"overflow": `openai: HTTP 400: {"error":{"code":"context_length_exceeded"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			faux := ai.NewFaux(failure(message), answer("不会用到"))
			var slept sleeps
			// ContextWindow 0: no compaction either, so an overflow stays as it is.
			s := retrySession(t, faux.Stream, harness.InMemorySession(), retrySettings(&slept), harness.CompactionSettings{})
			events := retryEvents(t, s)
			promptAll(t, s, "你好")
			if got := events(); len(got) != 0 {
				t.Errorf("events = %q, want none", got)
			}
			if n := len(faux.Calls()); n != 1 || len(slept.all()) != 0 {
				t.Errorf("model was called %d times and waited %v, want one call and no wait", n, slept.all())
			}
		})
	}
}

func TestAgentSessionRetryOff(t *testing.T) {
	faux := ai.NewFaux(failure("openai: HTTP 503: a"), answer("不会用到"))
	var slept sleeps
	settings := retrySettings(&slept)
	settings.MaxRetries = 0
	s := retrySession(t, faux.Stream, harness.InMemorySession(), settings, harness.CompactionSettings{})
	events := retryEvents(t, s)
	promptAll(t, s, "你好")
	if got := events(); len(got) != 0 {
		t.Errorf("events = %q, want none", got)
	}
	if n := len(faux.Calls()); n != 1 || len(slept.all()) != 0 {
		t.Errorf("model was called %d times and waited %v, want one call and no wait", n, slept.all())
	}
}

func TestAgentSessionAbortDuringBackoff(t *testing.T) {
	cases := map[string]func(s *harness.AgentSession, cancel context.CancelFunc){
		"Abort":         func(s *harness.AgentSession, cancel context.CancelFunc) { s.Abort() },
		"ctx cancelled": func(s *harness.AgentSession, cancel context.CancelFunc) { cancel() },
	}
	for name, stop := range cases {
		t.Run(name, func(t *testing.T) {
			faux := ai.NewFaux(failure("openai: HTTP 503: a"), answer("不会用到"))
			waiting := make(chan struct{})
			slept := sleeps{done: func(ctx context.Context) error {
				close(waiting)
				<-ctx.Done()
				return ctx.Err()
			}}
			s := retrySession(t, faux.Stream, harness.InMemorySession(), retrySettings(&slept), harness.CompactionSettings{})
			events := retryEvents(t, s)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- s.Prompt(ctx, "你好") }()

			<-waiting
			stop(s, cancel)
			select {
			case err := <-done:
				if err != nil {
					t.Errorf("Prompt returned %v, want nil: how the run ended is in the transcript", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("Prompt did not return within 5 seconds of the stop")
			}
			if n := len(faux.Calls()); n != 1 {
				t.Errorf("model was called %d times, want 1: no retry after the stop", n)
			}
			want := []string{
				`{"type":"auto_retry_start","attempt":1,"maxAttempts":3,"delayMs":2000,"errorMessage":"openai: HTTP 503: a"}`,
				`{"type":"auto_retry_end","success":false,"attempt":1,"finalError":"retry cancelled"}`,
			}
			if got := events(); !slices.Equal(got, want) {
				t.Errorf("events:\n got %q\nwant %q", got, want)
			}
		})
	}

	// Abort while the failed run ends, before the wait has begun, still counts.
	t.Run("Abort before the wait", func(t *testing.T) {
		faux := ai.NewFaux(failure("openai: HTTP 503: a"), answer("不会用到"))
		var slept sleeps
		s := retrySession(t, faux.Stream, harness.InMemorySession(), retrySettings(&slept), harness.CompactionSettings{})
		events := retryEvents(t, s)
		s.Subscribe(func(e agent.AgentEvent) {
			if e.Type() == "agent_end" {
				s.Abort()
			}
		})
		promptAll(t, s, "你好")
		if n := len(faux.Calls()); n != 1 || len(slept.all()) != 0 {
			t.Errorf("model was called %d times and waited %v, want one call and no wait", n, slept.all())
		}
		if got := events(); len(got) != 2 || got[1] != `{"type":"auto_retry_end","success":false,"attempt":1,"finalError":"retry cancelled"}` {
			t.Errorf("events = %q, want a start and a cancelled end", got)
		}
	})

	// An Abort from an earlier run does not cancel the next one's retries.
	t.Run("Abort while idle", func(t *testing.T) {
		faux := ai.NewFaux(failure("openai: HTTP 503: a"), answer("好了"))
		var slept sleeps
		s := retrySession(t, faux.Stream, harness.InMemorySession(), retrySettings(&slept), harness.CompactionSettings{})
		s.Abort()
		promptAll(t, s, "你好")
		if n := len(faux.Calls()); n != 2 {
			t.Errorf("model was called %d times, want 2", n)
		}
	})
}

func TestAgentSessionOverflowCompactsOnceAndRetries(t *testing.T) {
	const overflow = `openai: HTTP 400: {"error":{"message":"This model's maximum context length is 128000 tokens.","code":"context_length_exceeded"}}`
	window := harness.CompactionSettings{ContextWindow: 100000, ReserveTokens: 0, KeepRecentTokens: 1}

	t.Run("compact and retry", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "s.jsonl")
		faux := ai.NewFaux(longAnswer("第一答"), longAnswer("第二答"), failure(overflow), answer("## Goal\n摘要"), answer("第三答"))
		var slept sleeps
		s := retrySession(t, faux.Stream, openSession(t, path), retrySettings(&slept), window)
		compactions := compactionEvents(s)
		retries := retryEvents(t, s)
		promptAll(t, s, "第一问", "第二问", "第三问")

		got := compactions()
		if len(got) != 1 || got[0].Reason != harness.CompactionOverflow {
			t.Fatalf("compactions = %+v, want one for the overflow", got)
		}
		if r := retries(); len(r) != 0 || len(slept.all()) != 0 {
			t.Errorf("retry events %q and waits %v; an overflow is retried at once, without the backoff", r, slept.all())
		}
		calls := faux.Calls()
		if len(calls) != 5 || len(calls[3].Tools) != 0 {
			t.Fatalf("model calls: %d, want 5 with the summary request fourth", len(calls))
		}
		if first := calls[4].Messages[0]; first != (ai.UserMessage{Text: summaryPrefix + "## Goal\n摘要\n</summary>"}) {
			t.Errorf("the retry starts with %#v, want the summary", first)
		}
		for name, messages := range map[string][]agent.AgentMessage{"Messages()": s.Messages(), "reopened BuildContext()": openSession(t, path).BuildContext()} {
			want := []ai.Role{harness.RoleCompactionSummary, ai.RoleUser, ai.RoleAssistant, ai.RoleAssistant}
			if roles := roleList(messages); !slices.Equal(roles, want) || messages[3].(ai.AssistantMessage).Text() != "第三答" {
				t.Errorf("%s = %v ending with %#v, want the summary, 第三问, the overflow and 第三答", name, roles, messages[len(messages)-1])
			}
		}
	})

	t.Run("second overflow stays", func(t *testing.T) {
		faux := ai.NewFaux(longAnswer("第一答"), longAnswer("第二答"), failure(overflow), answer("## Goal\n摘要"), failure(overflow), answer("不会用到"))
		var slept sleeps
		s := retrySession(t, faux.Stream, harness.InMemorySession(), retrySettings(&slept), window)
		compactions := compactionEvents(s)
		promptAll(t, s, "第一问", "第二问", "第三问")
		if got := compactions(); len(got) != 1 {
			t.Errorf("compactions = %+v, want exactly one", got)
		}
		if n := len(faux.Calls()); n != 5 {
			t.Errorf("model was called %d times, want 5", n)
		}
		messages := s.Messages()
		if last := messages[len(messages)-1].(ai.AssistantMessage); last.ErrorMessage != overflow {
			t.Errorf("the transcript ends with %#v, want the second overflow", last)
		}
	})

	t.Run("the next prompt may compact again", func(t *testing.T) {
		faux := ai.NewFaux(longAnswer("第一答"), longAnswer("第二答"), failure(overflow), answer("摘要一"), answer("第三答"),
			failure(overflow), answer("摘要二"), answer("第四答"))
		s := retrySession(t, faux.Stream, harness.InMemorySession(), retrySettings(&sleeps{}), window)
		compactions := compactionEvents(s)
		promptAll(t, s, "第一问", "第二问", "第三问", "第四问")
		if got := compactions(); len(got) != 2 {
			t.Errorf("compactions = %+v, want one per prompt", got)
		}
	})

	t.Run("window 0", func(t *testing.T) {
		faux := ai.NewFaux(longAnswer("第一答"), longAnswer("第二答"), failure(overflow), answer("不会用到"))
		s := retrySession(t, faux.Stream, harness.InMemorySession(), retrySettings(&sleeps{}), harness.CompactionSettings{})
		compactions := compactionEvents(s)
		promptAll(t, s, "第一问", "第二问", "第三问")
		if got := compactions(); len(got) != 0 || len(faux.Calls()) != 3 {
			t.Errorf("compactions = %+v after %d calls, want none after 3", got, len(faux.Calls()))
		}
	})
}

func TestAgentSessionRetriesAfterContinue(t *testing.T) {
	faux := ai.NewFaux(answer("第一答"), failure("openai: HTTP 502: bad gateway"), answer("排队的回答"))
	var slept sleeps
	s := retrySession(t, faux.Stream, harness.InMemorySession(), retrySettings(&slept), harness.CompactionSettings{})
	promptAll(t, s, "第一问")
	s.FollowUp("排队")
	if err := s.Continue(context.Background()); err != nil {
		t.Fatalf("Continue returned %v", err)
	}
	messages := s.Messages()
	if last := messages[len(messages)-1].(ai.AssistantMessage); last.Text() != "排队的回答" {
		t.Errorf("the transcript ends with %#v, want the retried answer", last)
	}
}

func TestAgentSessionAbortDuringTheRetriedRun(t *testing.T) {
	faux := ai.NewFaux(failure("openai: HTTP 503: a"), answer("不会用到"))
	s := retrySession(t, faux.Stream, harness.InMemorySession(), retrySettings(&sleeps{}), harness.CompactionSettings{})
	events := retryEvents(t, s)
	retrying := false
	s.Subscribe(func(e agent.AgentEvent) {
		switch e.Type() {
		case "auto_retry_start":
			retrying = true
		case "agent_start":
			if retrying {
				s.Abort()
			}
		}
	})
	promptAll(t, s, "你好")
	want := []string{
		`{"type":"auto_retry_start","attempt":1,"maxAttempts":3,"delayMs":2000,"errorMessage":"openai: HTTP 503: a"}`,
		`{"type":"auto_retry_end","success":false,"attempt":1,"finalError":"retry cancelled"}`,
	}
	if got := events(); !slices.Equal(got, want) {
		t.Errorf("events:\n got %q\nwant %q", got, want)
	}
	messages := s.Messages()
	if last := messages[len(messages)-1].(ai.AssistantMessage); last.StopReason != ai.StopReasonAborted {
		t.Errorf("the transcript ends with %#v, want the aborted retry", last)
	}
}

func TestAgentSessionRetriesInsufficientCapacity(t *testing.T) {
	faux := ai.NewFaux(failure(`openai: HTTP 503: {"error":{"message":"insufficient capacity, try again shortly"}}`), answer("好了"))
	var slept sleeps
	s := retrySession(t, faux.Stream, harness.InMemorySession(), retrySettings(&slept), harness.CompactionSettings{})
	promptAll(t, s, "你好")
	if n := len(faux.Calls()); n != 2 || len(slept.all()) != 1 {
		t.Errorf("model was called %d times after %d waits, want 2 after 1", n, len(slept.all()))
	}
}

func TestAgentSessionPromptDuringTheWaitPreemptsTheRetry(t *testing.T) {
	faux := ai.NewFaux(failure("openai: HTTP 503: a"), answer("第二问的回答"))
	release := make(chan struct{})
	// The second prompt's request waits for release, so its run is active when the retry would start.
	stream := func(ctx context.Context, req ai.Context) iter.Seq[ai.AssistantEvent] {
		if len(req.Messages) > 1 {
			<-release
		}
		return faux.Stream(ctx, req)
	}
	var s *harness.AgentSession
	second := make(chan error, 1)
	slept := sleeps{done: func(ctx context.Context) error {
		go func() { second <- s.Prompt(context.Background(), "第二问") }()
		for !s.IsStreaming() {
			time.Sleep(time.Millisecond)
		}
		return nil
	}}
	s = retrySession(t, stream, harness.InMemorySession(), retrySettings(&slept), harness.CompactionSettings{})
	events := retryEvents(t, s)
	if err := s.Prompt(context.Background(), "第一问"); err != nil {
		t.Fatalf("the first Prompt returned %v, want nil: its retry gave up", err)
	}
	want := []string{
		`{"type":"auto_retry_start","attempt":1,"maxAttempts":3,"delayMs":2000,"errorMessage":"openai: HTTP 503: a"}`,
		`{"type":"auto_retry_end","success":false,"attempt":1,"finalError":"retry cancelled: another run started"}`,
	}
	if got := events(); !slices.Equal(got, want) {
		t.Errorf("events:\n got %q\nwant %q", got, want)
	}
	close(release)
	if err := <-second; err != nil {
		t.Fatalf("the second Prompt returned %v", err)
	}
	if n := len(faux.Calls()); n != 2 {
		t.Errorf("model was called %d times, want 2: the failed request and the second prompt", n)
	}
}

// A second Prompt that starts and finishes during the wait takes over: the first gives up, and
// does not retry a failure of the second run that the second Prompt recovers itself.
func TestAgentSessionPromptFinishedDuringTheWaitPreemptsTheRetry(t *testing.T) {
	for name, c := range map[string]struct {
		script    []ai.AssistantMessage
		calls     int
		lastText  string
		secondEnd string
	}{
		"second run answers": {
			script: []ai.AssistantMessage{failure("openai: HTTP 503: a"), answer("第二问的回答")},
			calls:  2, lastText: "第二问的回答",
		},
		"second run fails and retries itself": {
			script: []ai.AssistantMessage{failure("openai: HTTP 503: a"), failure("openai: HTTP 503: b"), answer("第二问重试后的回答"), answer("不会用到")},
			calls:  3, lastText: "第二问重试后的回答",
			secondEnd: `{"type":"auto_retry_end","success":true,"attempt":1}`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			faux := ai.NewFaux(c.script...)
			var s *harness.AgentSession
			// Not a sync.Once: the second Prompt's own wait comes back here while the first call runs.
			var started atomic.Bool
			slept := sleeps{done: func(ctx context.Context) error {
				// Only the first Prompt's wait runs the second one; the second Prompt's own waits return at once.
				if started.CompareAndSwap(false, true) {
					if err := s.Prompt(context.Background(), "第二问"); err != nil {
						t.Errorf("the second Prompt returned %v", err)
					}
				}
				return nil
			}}
			s = retrySession(t, faux.Stream, harness.InMemorySession(), retrySettings(&slept), harness.CompactionSettings{})
			events := retryEvents(t, s)
			if err := s.Prompt(context.Background(), "第一问"); err != nil {
				t.Fatalf("the first Prompt returned %v, want nil: its retry gave up", err)
			}
			if n := len(faux.Calls()); n != c.calls {
				t.Errorf("model was called %d times, want %d", n, c.calls)
			}
			got := events()
			preempted := `{"type":"auto_retry_end","success":false,"attempt":1,"finalError":"retry cancelled: another run started"}`
			if len(got) == 0 || got[len(got)-1] != preempted {
				t.Errorf("events = %q, want them to end with %s", got, preempted)
			}
			if c.secondEnd != "" && !slices.Contains(got, c.secondEnd) {
				t.Errorf("events = %q, want the second Prompt's own %s", got, c.secondEnd)
			}
			messages := s.Messages()
			if last := messages[len(messages)-1].(ai.AssistantMessage); last.Text() != c.lastText {
				t.Errorf("the transcript ends with %#v, want %q", last, c.lastText)
			}
		})
	}
}

// The same during the summary of an overflow compaction: the compaction is dropped, not reported
// as a failure, and nothing is retried.
func TestAgentSessionPromptDuringOverflowCompactionPreemptsTheRetry(t *testing.T) {
	const overflow = `openai: HTTP 400: {"error":{"code":"context_length_exceeded"}}`
	faux := ai.NewFaux(answer("第一答"), answer("第二答"), failure(overflow), answer("第四问的回答"), answer("## Goal\n摘要"), answer("不会用到"))
	var s *harness.AgentSession
	var once sync.Once
	stream := func(ctx context.Context, req ai.Context) iter.Seq[ai.AssistantEvent] {
		// The summary request is the one without tools.
		if len(req.Tools) == 0 {
			once.Do(func() {
				if err := s.Prompt(context.Background(), "第四问"); err != nil {
					t.Errorf("the second Prompt returned %v", err)
				}
			})
		}
		return faux.Stream(ctx, req)
	}
	s = retrySession(t, stream, harness.InMemorySession(), retrySettings(&sleeps{}),
		harness.CompactionSettings{ContextWindow: 100000, ReserveTokens: 0, KeepRecentTokens: 1})
	compactions := compactionEvents(s)
	failures := failureEvents(s)
	retries := retryEvents(t, s)
	promptAll(t, s, "第一问", "第二问", "第三问")

	if n := len(faux.Calls()); n != 5 {
		t.Errorf("model was called %d times, want 5: no retry after the summary", n)
	}
	if got := compactions(); len(got) != 0 {
		t.Errorf("compactions = %+v, want none: the session moved on during the summary", got)
	}
	if got := failures(); len(got) != 0 {
		t.Errorf("compaction failures = %+v, want none: another run is no failure", got)
	}
	if got := retries(); len(got) != 0 {
		t.Errorf("retry events = %q, want none: no retry had started", got)
	}
	messages := s.Messages()
	if last := messages[len(messages)-1].(ai.AssistantMessage); last.Text() != "第四问的回答" {
		t.Errorf("the transcript ends with %#v, want the second Prompt's answer", last)
	}
}
