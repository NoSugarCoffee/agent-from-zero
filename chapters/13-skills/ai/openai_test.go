package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"afz/replay"
)

// drain runs a stream to the end and returns every event.
func drain(t *testing.T, stream StreamFunc, ctx context.Context, req Context) []AssistantEvent {
	t.Helper()
	var events []AssistantEvent
	for e := range stream(ctx, req) {
		events = append(events, e)
	}
	return events
}

// finalMessage returns the message of the last event, which must be EventDone or EventError.
func finalMessage(t *testing.T, events []AssistantEvent) AssistantMessage {
	t.Helper()
	switch e := events[len(events)-1].(type) {
	case EventDone:
		return e.Message
	case EventError:
		return e.Message
	}
	t.Fatalf("last event is %T, want EventDone or EventError", events[len(events)-1])
	return AssistantMessage{}
}

func userRequest() Context {
	return Context{Messages: []Message{UserMessage{Text: "hi"}}}
}

// sseServer serves the given SSE body for every request.
func sseServer(t *testing.T, body string) OpenAIConfig {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return OpenAIConfig{BaseURL: srv.URL, APIKey: "k", Model: "m"}
}

func replayConfig(t *testing.T, fixtures ...[]byte) OpenAIConfig {
	t.Helper()
	baseURL, stop := replay.Serve(fixtures...)
	t.Cleanup(stop)
	return OpenAIConfig{BaseURL: baseURL, APIKey: "k", Model: "m"}
}

func TestOpenAIRequestShape(t *testing.T) {
	var gotRequest *http.Request
	var gotBody struct {
		Model         string `json:"model"`
		Stream        bool   `json:"stream"`
		StreamOptions struct {
			IncludeUsage bool `json:"include_usage"`
		} `json:"stream_options"`
		Messages []struct {
			Role       string  `json:"role"`
			Content    *string `json:"content"`
			ToolCallID string  `json:"tool_call_id"`
			ToolCalls  []struct {
				ID       string `json:"id"`
				Type     string `json:"type"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"messages"`
		Tools []struct {
			Type     string `json:"type"`
			Function struct {
				Name string `json:"name"`
			} `json:"function"`
		} `json:"tools"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRequest = r
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode body: %v", err)
		}
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	call := ToolCall{ID: "call_1", Name: "read", Arguments: json.RawMessage(`{"path":"a.txt"}`)}
	req := Context{
		SystemPrompt: "be brief",
		Messages: []Message{
			UserMessage{Text: "read a.txt"},
			AssistantMessage{Content: []AssistantContent{call}, StopReason: StopReasonToolUse},
			ToolResultMessage{ToolCallID: "call_1", ToolName: "read", Text: "hello"},
		},
		Tools: []ToolDeclaration{{Name: "read", Description: "read a file", Parameters: json.RawMessage(`{"type":"object"}`)}},
	}
	stream := NewOpenAI(OpenAIConfig{BaseURL: srv.URL, APIKey: "k", Model: "test-model"})
	drain(t, stream, context.Background(), req)

	if gotRequest.Method != http.MethodPost || gotRequest.URL.Path != "/chat/completions" {
		t.Errorf("got %s %s, want POST /chat/completions", gotRequest.Method, gotRequest.URL.Path)
	}
	if got := gotRequest.Header.Get("Authorization"); got != "Bearer k" {
		t.Errorf("Authorization = %q, want %q", got, "Bearer k")
	}
	if got := gotRequest.Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	if gotBody.Model != "test-model" || !gotBody.Stream || !gotBody.StreamOptions.IncludeUsage {
		t.Errorf("got model=%q stream=%v include_usage=%v", gotBody.Model, gotBody.Stream, gotBody.StreamOptions.IncludeUsage)
	}
	var roles []string
	for _, m := range gotBody.Messages {
		roles = append(roles, m.Role)
	}
	if want := []string{"system", "user", "assistant", "tool"}; !slices.Equal(roles, want) {
		t.Fatalf("roles = %v, want %v", roles, want)
	}
	assistant := gotBody.Messages[2]
	if assistant.Content != nil {
		t.Errorf("assistant content = %q, want null", *assistant.Content)
	}
	if got := assistant.ToolCalls[0]; got.ID != "call_1" || got.Type != "function" || got.Function.Name != "read" || got.Function.Arguments != `{"path":"a.txt"}` {
		t.Errorf("assistant tool call = %+v", got)
	}
	if got := gotBody.Messages[3].ToolCallID; got != "call_1" {
		t.Errorf("tool_call_id = %q, want call_1", got)
	}
	if len(gotBody.Tools) != 1 || gotBody.Tools[0].Type != "function" || gotBody.Tools[0].Function.Name != "read" {
		t.Errorf("tools = %+v", gotBody.Tools)
	}
}

func TestOpenAILeavesOutAbortedAssistantMessages(t *testing.T) {
	var gotBody struct {
		Messages []struct {
			Role    string  `json:"role"`
			Content *string `json:"content"`
		} `json:"messages"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode body: %v", err)
		}
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	partial := ToolCall{ID: "call_1", Name: "read", Arguments: json.RawMessage(`{"pa`)}
	req := Context{Messages: []Message{
		UserMessage{Text: "read a.txt"},
		AssistantMessage{Content: []AssistantContent{partial}, StopReason: StopReasonAborted, ErrorMessage: "Request aborted"},
		UserMessage{Text: "never mind, say hi"},
	}}
	drain(t, NewOpenAI(OpenAIConfig{BaseURL: srv.URL, APIKey: "k", Model: "m"}), context.Background(), req)

	var got []string
	for _, m := range gotBody.Messages {
		content := "<null>"
		if m.Content != nil {
			content = *m.Content
		}
		got = append(got, m.Role+": "+content)
	}
	want := []string{"user: read a.txt", "user: never mind, say hi"}
	if !slices.Equal(got, want) {
		t.Errorf("messages:\n got %q\nwant %q", got, want)
	}
}

func TestOpenAIOmitsToolsWhenThereAreNone(t *testing.T) {
	var raw map[string]json.RawMessage
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&raw)
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	drain(t, NewOpenAI(OpenAIConfig{BaseURL: srv.URL}), context.Background(), userRequest())
	if _, ok := raw["tools"]; ok {
		t.Error("request has a tools field, want it omitted")
	}
}

func TestOpenAIMaxTokens(t *testing.T) {
	for _, c := range []struct {
		maxTokens int
		want      string // the raw max_tokens field; "" for absent
	}{{0, ""}, {512, "512"}} {
		var raw map[string]json.RawMessage
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			json.NewDecoder(r.Body).Decode(&raw)
			io.WriteString(w, "data: [DONE]\n\n")
		}))
		drain(t, NewOpenAI(OpenAIConfig{BaseURL: srv.URL, MaxTokens: c.maxTokens}), context.Background(), userRequest())
		srv.Close()
		if got, ok := raw["max_tokens"]; string(got) != c.want || ok != (c.want != "") {
			t.Errorf("MaxTokens %d: max_tokens = %q (present %v), want %q", c.maxTokens, got, ok, c.want)
		}
	}
}

func TestOpenAITextReply(t *testing.T) {
	events := drain(t, NewOpenAI(replayConfig(t, replay.TextReply)), context.Background(), userRequest())

	if _, ok := events[0].(EventStart); !ok {
		t.Errorf("first event is %T, want EventStart", events[0])
	}
	deltas := 0
	for _, e := range events[1 : len(events)-1] {
		if _, ok := e.(EventTextDelta); !ok {
			t.Errorf("middle event is %T, want EventTextDelta", e)
		}
		deltas++
	}
	if deltas < 2 {
		t.Errorf("got %d text deltas, want several", deltas)
	}
	done, ok := events[len(events)-1].(EventDone)
	if !ok {
		t.Fatalf("last event is %T, want EventDone", events[len(events)-1])
	}
	if done.Message.StopReason != StopReasonStop {
		t.Errorf("StopReason = %q, want stop", done.Message.StopReason)
	}
	if done.Message.Usage != (Usage{Input: 12, Output: 9}) {
		t.Errorf("Usage = %+v, want {12 9}", done.Message.Usage)
	}
	if got, want := done.Message.Text(), "你好，我是一个编程助手。"; got != want {
		t.Errorf("Text() = %q, want %q", got, want)
	}
}

func TestOpenAIToolCallReply(t *testing.T) {
	events := drain(t, NewOpenAI(replayConfig(t, replay.ToolCallReply)), context.Background(), userRequest())

	var ends []EventToolCallEnd
	deltas := 0
	for _, e := range events {
		switch e := e.(type) {
		case EventToolCallEnd:
			ends = append(ends, e)
		case EventToolCallDelta:
			deltas++
		}
	}
	if deltas < 3 {
		t.Errorf("got %d argument deltas, want at least 3", deltas)
	}
	if len(ends) != 1 {
		t.Fatalf("got %d EventToolCallEnd, want 1", len(ends))
	}
	want := ToolCall{ID: "call_abc", Name: "read", Arguments: json.RawMessage(`{"path":"package.json"}`)}
	if got := ends[0].ToolCall; got.ID != want.ID || got.Name != want.Name || string(got.Arguments) != string(want.Arguments) {
		t.Errorf("ToolCall = %+v, want %+v", got, want)
	}
	if got := finalMessage(t, events).StopReason; got != StopReasonToolUse {
		t.Errorf("StopReason = %q, want toolUse", got)
	}
}

func TestOpenAITwoToolCalls(t *testing.T) {
	body := `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c0","function":{"name":"read","arguments":"{\"a\":1}"}}]}}]}

data: {"choices":[{"delta":{"tool_calls":[{"index":1,"id":"c1","function":{"name":"ls","arguments":"{}"}}]}}]}

data: {"choices":[{"delta":{},"finish_reason":"tool_calls"}]}

data: [DONE]

`
	events := drain(t, NewOpenAI(sseServer(t, body)), context.Background(), userRequest())

	var ends []EventToolCallEnd
	for _, e := range events {
		if end, ok := e.(EventToolCallEnd); ok {
			ends = append(ends, end)
		}
	}
	if len(ends) != 2 {
		t.Fatalf("got %d EventToolCallEnd, want 2", len(ends))
	}
	for i, want := range []struct{ id, name string }{{"c0", "read"}, {"c1", "ls"}} {
		if ends[i].ContentIndex != i || ends[i].ToolCall.ID != want.id || ends[i].ToolCall.Name != want.name {
			t.Errorf("end %d = index %d %+v", i, ends[i].ContentIndex, ends[i].ToolCall)
		}
	}
	if got := len(finalMessage(t, events).ToolCalls()); got != 2 {
		t.Errorf("final message has %d tool calls, want 2", got)
	}
}

// eventLines prints each event the way the demo does, without the Partial.
func eventLines(events []AssistantEvent) []string {
	var lines []string
	for _, e := range events {
		switch e := e.(type) {
		case EventStart:
			lines = append(lines, "start")
		case EventTextDelta:
			lines = append(lines, fmt.Sprintf("text_delta %d %q", e.ContentIndex, e.Delta))
		case EventToolCallStart:
			lines = append(lines, fmt.Sprintf("toolcall_start %d", e.ContentIndex))
		case EventToolCallDelta:
			lines = append(lines, fmt.Sprintf("toolcall_delta %d %q", e.ContentIndex, e.Delta))
		case EventToolCallEnd:
			lines = append(lines, fmt.Sprintf("toolcall_end %d %s %s %s", e.ContentIndex, e.ToolCall.ID, e.ToolCall.Name, e.ToolCall.Arguments))
		case EventDone:
			lines = append(lines, fmt.Sprintf("done %s", e.Message.StopReason))
		case EventError:
			lines = append(lines, fmt.Sprintf("error %s", e.Message.ErrorMessage))
		}
	}
	return lines
}

func TestOpenAIInterleavedToolCalls(t *testing.T) {
	body := `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c0","function":{"name":"read","arguments":"{\"path\":"}},{"index":1,"id":"c1","function":{"name":"ls","arguments":"{\"dir\":"}}]}}]}

data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"a.go\"}"}}]}}]}

data: {"choices":[{"delta":{"tool_calls":[{"index":1,"function":{"arguments":"\".\"}"}}]}}]}

data: {"choices":[{"delta":{},"finish_reason":"tool_calls"}]}

data: [DONE]

`
	got := eventLines(drain(t, NewOpenAI(sseServer(t, body)), context.Background(), userRequest()))
	want := []string{
		"start",
		"toolcall_start 0",
		`toolcall_delta 0 "{\"path\":"`,
		"toolcall_start 1",
		`toolcall_delta 1 "{\"dir\":"`,
		`toolcall_delta 0 "\"a.go\"}"`,
		`toolcall_delta 1 "\".\"}"`,
		`toolcall_end 0 c0 read {"path":"a.go"}`,
		`toolcall_end 1 c1 ls {"dir":"."}`,
		"done toolUse",
	}
	if !slices.Equal(got, want) {
		t.Errorf("events:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestOpenAILateToolCallIDAndName(t *testing.T) {
	body := `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{"}}]}}]}

data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c0","function":{"name":"read","arguments":"}"}}]}}]}

data: {"choices":[{"delta":{},"finish_reason":"tool_calls"}]}

data: [DONE]

`
	calls := finalMessage(t, drain(t, NewOpenAI(sseServer(t, body)), context.Background(), userRequest())).ToolCalls()
	if len(calls) != 1 || calls[0].ID != "c0" || calls[0].Name != "read" || string(calls[0].Arguments) != "{}" {
		t.Errorf("tool calls = %+v, want one c0 read {}", calls)
	}
}

func TestOpenAITextBetweenToolCallDeltas(t *testing.T) {
	body := `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c0","function":{"name":"read","arguments":"{\"a\":"}}]}}]}

data: {"choices":[{"delta":{"content":"hi"}}]}

data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"1}"}}]}}]}

data: {"choices":[{"delta":{},"finish_reason":"tool_calls"}]}

data: [DONE]

`
	got := eventLines(drain(t, NewOpenAI(sseServer(t, body)), context.Background(), userRequest()))
	want := []string{
		"start",
		"toolcall_start 0",
		`toolcall_delta 0 "{\"a\":"`,
		`text_delta 1 "hi"`,
		`toolcall_delta 0 "1}"`,
		`toolcall_end 0 c0 read {"a":1}`,
		"done toolUse",
	}
	if !slices.Equal(got, want) {
		t.Errorf("events:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestOpenAIErrorWithToolCallsOpen(t *testing.T) {
	open := `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c0","function":{"name":"read","arguments":"{\"a\":"}},{"index":1,"id":"c1","function":{"name":"ls","arguments":"{\"b\":"}}]}}]}

`
	tests := []struct {
		name, body, messagePrefix string
	}{
		{"stream cut", open, errStreamCut},
		{"malformed chunk", open + "data: {oops\n\n", `openai: malformed stream chunk "{oops"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events := drain(t, NewOpenAI(sseServer(t, tt.body)), context.Background(), userRequest())
			for _, e := range events {
				if _, ok := e.(EventToolCallEnd); ok {
					t.Errorf("got %+v, want no EventToolCallEnd", e)
				}
			}
			last, ok := events[len(events)-1].(EventError)
			if !ok {
				t.Fatalf("last event is %T, want EventError", events[len(events)-1])
			}
			if !strings.HasPrefix(last.Message.ErrorMessage, tt.messagePrefix) || last.Message.StopReason != StopReasonError {
				t.Errorf("message = %+v", last.Message)
			}
			calls := last.Message.ToolCalls()
			if len(calls) != 2 || string(calls[0].Arguments) != `{"a":` || string(calls[1].Arguments) != `{"b":` {
				t.Errorf("tool calls = %+v, want c0 {\"a\": and c1 {\"b\":", calls)
			}
		})
	}
}

func TestOpenAIReplayEvents(t *testing.T) {
	tests := []struct {
		name    string
		fixture []byte
		want    []string
	}{
		{"text", replay.TextReply, []string{
			"start",
			`text_delta 0 "你好"`,
			`text_delta 0 "，我是"`,
			`text_delta 0 "一个编程助手。"`,
			"done stop",
		}},
		{"tool call", replay.ToolCallReply, []string{
			"start",
			"toolcall_start 0",
			`toolcall_delta 0 "{\"path\":"`,
			`toolcall_delta 0 "\"package"`,
			`toolcall_delta 0 ".json\"}"`,
			`toolcall_end 0 call_abc read {"path":"package.json"}`,
			"done toolUse",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := eventLines(drain(t, NewOpenAI(replayConfig(t, tt.fixture)), context.Background(), userRequest()))
			if !slices.Equal(got, tt.want) {
				t.Errorf("events:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

func TestOpenAIEmptyAndInvalidArguments(t *testing.T) {
	tests := []struct {
		name      string
		fragments []string
		want      string
	}{
		{"all fragments empty", []string{"", ""}, `{}`},
		{"truncated JSON is kept as sent", []string{`{"path"`, `:`}, `{"path":`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var body strings.Builder
			for i, fragment := range tt.fragments {
				call := map[string]any{"index": 0, "function": map[string]any{"arguments": fragment}}
				if i == 0 {
					call["id"] = "c0"
					call["function"].(map[string]any)["name"] = "read"
				}
				chunk, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"tool_calls": []any{call}}}}})
				body.WriteString("data: " + string(chunk) + "\n\n")
			}
			body.WriteString(`data: {"choices":[{"delta":{},"finish_reason":"tool_calls"}]}` + "\n\ndata: [DONE]\n\n")

			events := drain(t, NewOpenAI(sseServer(t, body.String())), context.Background(), userRequest())
			done, ok := events[len(events)-1].(EventDone)
			if !ok {
				t.Fatalf("last event is %T, want EventDone", events[len(events)-1])
			}
			calls := done.Message.ToolCalls()
			if len(calls) != 1 || string(calls[0].Arguments) != tt.want {
				t.Errorf("tool calls = %+v, want one with Arguments %s", calls, tt.want)
			}
		})
	}
}

func TestOpenAILengthStop(t *testing.T) {
	body := `data: {"choices":[{"delta":{"content":"abc"}}]}

data: {"choices":[{"delta":{},"finish_reason":"length"}]}

data: [DONE]

`
	events := drain(t, NewOpenAI(sseServer(t, body)), context.Background(), userRequest())
	done, ok := events[len(events)-1].(EventDone)
	if !ok || done.Message.StopReason != StopReasonLength {
		t.Errorf("last event = %+v, want EventDone with StopReason length", events[len(events)-1])
	}
}

func TestOpenAIUnexpectedFinishReason(t *testing.T) {
	body := `data: {"choices":[{"delta":{"content":"abc"}}]}

data: {"choices":[{"delta":{},"finish_reason":"content_filter"}]}

data: [DONE]

`
	msg := finalMessage(t, drain(t, NewOpenAI(sseServer(t, body)), context.Background(), userRequest()))
	if msg.StopReason != StopReasonError || msg.ErrorMessage != `openai: unexpected finish_reason "content_filter"` || msg.Text() != "abc" {
		t.Errorf("message = %+v", msg)
	}
}

func TestOpenAIHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		io.WriteString(w, `{"error":{"message":"rate limited"}}`)
	}))
	defer srv.Close()

	events := drain(t, NewOpenAI(OpenAIConfig{BaseURL: srv.URL}), context.Background(), userRequest())
	if len(events) != 1 {
		t.Fatalf("got %d events, want 1", len(events))
	}
	msg := finalMessage(t, events)
	if msg.StopReason != StopReasonError || !strings.Contains(msg.ErrorMessage, "HTTP 429") || !strings.Contains(msg.ErrorMessage, "rate limited") {
		t.Errorf("message = %+v", msg)
	}
}

func TestOpenAIStreamCutShort(t *testing.T) {
	body := `data: {"choices":[{"delta":{"content":"ab"}}]}

data: {"choices":[{"delta":{"content":"cd"}}]}

`
	events := drain(t, NewOpenAI(sseServer(t, body)), context.Background(), userRequest())
	last, ok := events[len(events)-1].(EventError)
	if !ok {
		t.Fatalf("last event is %T, want EventError", events[len(events)-1])
	}
	if last.Message.ErrorMessage != "openai: stream ended before the model finished" || last.Message.StopReason != StopReasonError {
		t.Errorf("message = %+v", last.Message)
	}
	if got := last.Message.Text(); got != "abcd" {
		t.Errorf("Text() = %q, want abcd", got)
	}
}

// blockingServer sends one text chunk, then holds the response open until the client goes away.
func blockingServer(t *testing.T, gone chan<- struct{}) OpenAIConfig {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ab\"}}]}\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(gone)
	}))
	t.Cleanup(srv.Close)
	return OpenAIConfig{BaseURL: srv.URL}
}

func TestOpenAIAbort(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	gone := make(chan struct{})
	stream := NewOpenAI(blockingServer(t, gone))

	var events []AssistantEvent
	for e := range stream(ctx, userRequest()) {
		events = append(events, e)
		if _, ok := e.(EventTextDelta); ok {
			cancel()
		}
	}
	last, ok := events[len(events)-1].(EventError)
	if !ok {
		t.Fatalf("last event is %T, want EventError", events[len(events)-1])
	}
	if last.Message.StopReason != StopReasonAborted || last.Message.ErrorMessage != "Request aborted" || last.Message.Text() != "ab" {
		t.Errorf("message = %+v", last.Message)
	}
}

func TestOpenAIEarlyBreakClosesConnection(t *testing.T) {
	gone := make(chan struct{})
	stream := NewOpenAI(blockingServer(t, gone))

	for range stream(context.Background(), userRequest()) {
		break
	}
	select {
	case <-gone:
	case <-time.After(2 * time.Second):
		t.Fatal("the server still sees the connection 2s after the consumer stopped")
	}
}

func TestOpenAIConfigFromEnv(t *testing.T) {
	env := func(vars map[string]string) func(string) string {
		return func(name string) string { return vars[name] }
	}

	cfg, err := OpenAIConfigFromEnv(env(map[string]string{"AFZ_BASE_URL": "http://x/v1", "AFZ_API_KEY": "key", "AFZ_MODEL": "mod"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != "http://x/v1" || cfg.APIKey != "key" || cfg.Model != "mod" {
		t.Errorf("cfg = %+v", cfg)
	}

	_, err = OpenAIConfigFromEnv(env(nil))
	if err == nil {
		t.Fatal("want an error when no variable is set")
	}
	for _, name := range []string{"AFZ_BASE_URL", "AFZ_API_KEY", "AFZ_MODEL"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not name %s", err, name)
		}
	}
}

func TestOpenAIStreamCutMidLine(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, buf, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		// Content-Length promises more than is sent, so the client sees io.ErrUnexpectedEOF.
		buf.WriteString("HTTP/1.1 200 OK\r\nContent-Type: text/event-stream\r\nContent-Length: 1000\r\n\r\n")
		buf.WriteString("data: {\"choices\":[{\"delta\":{\"content\":\"ab\"}}]}\n\ndata: {\"choi")
		buf.Flush()
	}))
	defer srv.Close()

	events := drain(t, NewOpenAI(OpenAIConfig{BaseURL: srv.URL}), context.Background(), userRequest())
	msg := finalMessage(t, events)
	if _, ok := events[len(events)-1].(EventError); !ok {
		t.Fatalf("last event is %T, want EventError", events[len(events)-1])
	}
	if msg.ErrorMessage != errStreamCut || msg.StopReason != StopReasonError || msg.Text() != "ab" {
		t.Errorf("message = %+v", msg)
	}
}

func TestOpenAISkipsEmptyDataLine(t *testing.T) {
	body := "data: {\"choices\":[{\"delta\":{\"content\":\"ab\"}}]}\n\ndata:\n\n" +
		"data: {\"choices\":[{\"delta\":{\"content\":\"cd\"}}]}\n\n" +
		"data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"
	events := drain(t, NewOpenAI(sseServer(t, body)), context.Background(), userRequest())
	done, ok := events[len(events)-1].(EventDone)
	if !ok || done.Message.Text() != "abcd" {
		t.Errorf("last event = %+v, want EventDone with text abcd", events[len(events)-1])
	}
}

func TestOpenAIMalformedChunk(t *testing.T) {
	body := "data: {\"choices\":[{\"delta\":{\"content\":\"ab\"}}]}\n\ndata: not json\n\ndata: [DONE]\n\n"
	events := drain(t, NewOpenAI(sseServer(t, body)), context.Background(), userRequest())
	errorEvents := 0
	for _, e := range events {
		if _, ok := e.(EventError); ok {
			errorEvents++
		}
	}
	msg := finalMessage(t, events)
	if errorEvents != 1 || msg.StopReason != StopReasonError || !strings.Contains(msg.ErrorMessage, "malformed stream chunk") || msg.Text() != "ab" {
		t.Errorf("errorEvents=%d message=%+v", errorEvents, msg)
	}
}
