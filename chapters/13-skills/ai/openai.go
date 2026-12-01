package ai

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"maps"
	"net/http"
	"slices"
	"strings"
)

// OpenAIConfig points NewOpenAI at an OpenAI-compatible Chat Completions endpoint.
type OpenAIConfig struct {
	BaseURL    string // includes /v1
	APIKey     string
	Model      string
	HTTPClient *http.Client // nil means http.DefaultClient
	MaxTokens  int          // the most tokens one answer may have; 0 leaves the limit to the endpoint
}

// OpenAIConfigFromEnv reads AFZ_BASE_URL, AFZ_API_KEY and AFZ_MODEL through getenv.
// The error names every missing variable and shows an example export line for each.
func OpenAIConfigFromEnv(getenv func(string) string) (OpenAIConfig, error) {
	vars := []struct{ name, example string }{
		{"AFZ_BASE_URL", "https://api.openai.com/v1"},
		{"AFZ_API_KEY", "sk-..."},
		{"AFZ_MODEL", "gpt-4o-mini"},
	}
	var missing []string
	for _, v := range vars {
		if getenv(v.name) == "" {
			missing = append(missing, fmt.Sprintf("  export %s=%s", v.name, v.example))
		}
	}
	if len(missing) > 0 {
		return OpenAIConfig{}, fmt.Errorf("openai: missing environment variables; set them, for example:\n%s", strings.Join(missing, "\n"))
	}
	return OpenAIConfig{
		BaseURL: getenv("AFZ_BASE_URL"),
		APIKey:  getenv("AFZ_API_KEY"),
		Model:   getenv("AFZ_MODEL"),
	}, nil
}

// NewOpenAI returns a StreamFunc for an OpenAI-compatible Chat Completions endpoint.
func NewOpenAI(cfg OpenAIConfig) StreamFunc {
	return func(ctx context.Context, req Context) iter.Seq[AssistantEvent] {
		return func(yield func(AssistantEvent) bool) {
			streamOpenAI(ctx, cfg, req, yield)
		}
	}
}

type openAIRequest struct {
	Model         string          `json:"model"`
	Stream        bool            `json:"stream"`
	StreamOptions openAIStreamOpt `json:"stream_options"`
	Messages      []openAIMessage `json:"messages"`
	Tools         []openAITool    `json:"tools,omitempty"`
	MaxTokens     int             `json:"max_tokens,omitempty"`
}

type openAIStreamOpt struct {
	IncludeUsage bool `json:"include_usage"`
}

type openAIMessage struct {
	Role       string           `json:"role"`
	Content    *string          `json:"content"`
	ToolCalls  []openAIToolCall `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
}

type openAIToolCall struct {
	ID       string             `json:"id"`
	Type     string             `json:"type"`
	Function openAIFunctionCall `json:"function"`
}

type openAIFunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type openAITool struct {
	Type     string         `json:"type"`
	Function openAIFunction `json:"function"`
}

type openAIFunction struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

type openAIChunk struct {
	Choices []struct {
		Delta struct {
			Content   string `json:"content"`
			ToolCalls []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
}

func buildOpenAIRequest(cfg OpenAIConfig, req Context) openAIRequest {
	body := openAIRequest{
		Model:         cfg.Model,
		Stream:        true,
		StreamOptions: openAIStreamOpt{IncludeUsage: true},
		MaxTokens:     cfg.MaxTokens,
	}
	text := func(s string) *string { return &s }

	if req.SystemPrompt != "" {
		body.Messages = append(body.Messages, openAIMessage{Role: "system", Content: text(req.SystemPrompt)})
	}
	for _, m := range req.Messages {
		switch m := m.(type) {
		case UserMessage:
			body.Messages = append(body.Messages, openAIMessage{Role: "user", Content: text(m.Text)})
		case AssistantMessage:
			if m.StopReason == StopReasonError || m.StopReason == StopReasonAborted {
				continue // an unfinished turn may hold a half-arrived tool call, which the endpoint rejects
			}
			msg := openAIMessage{Role: "assistant"}
			if s := m.Text(); s != "" {
				msg.Content = text(s)
			}
			for _, call := range m.ToolCalls() {
				msg.ToolCalls = append(msg.ToolCalls, openAIToolCall{
					ID:       call.ID,
					Type:     "function",
					Function: openAIFunctionCall{Name: call.Name, Arguments: string(call.Arguments)},
				})
			}
			body.Messages = append(body.Messages, msg)
		case ToolResultMessage:
			body.Messages = append(body.Messages, openAIMessage{Role: "tool", ToolCallID: m.ToolCallID, Content: text(m.Text)})
		}
	}
	for _, tool := range req.Tools {
		body.Tools = append(body.Tools, openAITool{
			Type:     "function",
			Function: openAIFunction{Name: tool.Name, Description: tool.Description, Parameters: tool.Parameters},
		})
	}
	return body
}

// streamOpenAI sends the request and yields the events of the response.
func streamOpenAI(ctx context.Context, cfg OpenAIConfig, req Context, yield func(AssistantEvent) bool) {
	fail := func(format string, args ...any) {
		yield(EventError{Message: AssistantMessage{StopReason: StopReasonError, ErrorMessage: fmt.Sprintf(format, args...)}})
	}

	payload, err := json.Marshal(buildOpenAIRequest(cfg, req))
	if err != nil {
		fail("openai: cannot encode the request: %v", err)
		return
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.BaseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		fail("openai: cannot build the request for BaseURL %q: %v", cfg.BaseURL, err)
		return
	}
	httpReq.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	httpReq.Header.Set("Content-Type", "application/json")

	client := cfg.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			yield(EventError{Message: abortedMessage(nil)})
			return
		}
		fail("openai: request failed: %v", err)
		return
	}
	// Runs when the consumer breaks out early too, which frees the connection.
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		head, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
		fail("openai: HTTP %d: %s", resp.StatusCode, head)
		return
	}
	parseOpenAIStream(ctx, resp.Body, yield)
}

// openAIStream builds the assistant message from chunks. Content changes right
// before the event that announces the change, so a Partial holds nothing the
// consumer has not seen. The exception is an id or name that arrives late with
// no arguments: it first shows in the next event's Partial and at toolcall_end.
type openAIStream struct {
	content    []AssistantContent
	usage      Usage
	started    bool
	calls      map[int]int // wire "index" -> content index, for every tool call not ended yet
	finishWire string
}

func parseOpenAIStream(ctx context.Context, body io.Reader, yield func(AssistantEvent) bool) {
	s := &openAIStream{calls: map[int]int{}}
	for data, err := range readSSE(body) {
		if ctx.Err() != nil {
			yield(EventError{Message: abortedMessage(s.content)})
			return
		}
		if err != nil {
			message := fmt.Sprintf("openai: reading the stream failed: %v", err)
			if errors.Is(err, io.ErrUnexpectedEOF) {
				message = errStreamCut
			}
			yield(EventError{Message: s.errorMessage(message)})
			return
		}
		if data == "" {
			continue // an empty data line carries nothing; keep reading
		}
		var chunk openAIChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			yield(EventError{Message: s.errorMessage(fmt.Sprintf("openai: malformed stream chunk %q: %v", data, err))})
			return
		}
		if !s.apply(chunk, yield) {
			return
		}
	}
	if ctx.Err() != nil {
		yield(EventError{Message: abortedMessage(s.content)})
		return
	}
	if s.finishWire == "" {
		yield(EventError{Message: s.errorMessage(errStreamCut)})
		return
	}
	// The usage chunk follows the finish_reason chunk, so Done waits for the end of the stream.
	yield(EventDone{Message: AssistantMessage{
		Content:    cloneContent(s.content),
		StopReason: stopReasons[s.finishWire],
		Usage:      s.usage,
	}})
}

const errStreamCut = "openai: stream ended before the model finished"

var stopReasons = map[string]StopReason{
	"stop":       StopReasonStop,
	"tool_calls": StopReasonToolUse,
	"length":     StopReasonLength,
}

func (s *openAIStream) errorMessage(message string) AssistantMessage {
	return AssistantMessage{Content: cloneContent(s.content), StopReason: StopReasonError, ErrorMessage: message, Usage: s.usage}
}

func (s *openAIStream) snapshot() AssistantMessage {
	return AssistantMessage{Content: cloneContent(s.content)}
}

// apply turns one chunk into events. It returns false when the stream is over.
func (s *openAIStream) apply(chunk openAIChunk, yield func(AssistantEvent) bool) bool {
	if !s.started {
		s.started = true
		if !yield(EventStart{Partial: s.snapshot()}) {
			return false
		}
	}
	if chunk.Usage != nil {
		s.usage = Usage{Input: chunk.Usage.PromptTokens, Output: chunk.Usage.CompletionTokens}
	}
	if len(chunk.Choices) == 0 {
		return true
	}
	choice := chunk.Choices[0]

	if delta := choice.Delta.Content; delta != "" {
		if !s.applyText(delta, yield) {
			return false
		}
	}
	for _, tc := range choice.Delta.ToolCalls {
		if !s.applyToolCall(tc.Index, tc.ID, tc.Function.Name, tc.Function.Arguments, yield) {
			return false
		}
	}
	if choice.FinishReason == "" {
		return true
	}
	if _, ok := stopReasons[choice.FinishReason]; !ok {
		yield(EventError{Message: s.errorMessage(fmt.Sprintf("openai: unexpected finish_reason %q", choice.FinishReason))})
		return false
	}
	s.finishWire = choice.FinishReason
	return s.endToolCalls(yield)
}

func (s *openAIStream) applyText(delta string, yield func(AssistantEvent) bool) bool {
	last := len(s.content) - 1
	if last < 0 {
		s.content = append(s.content, TextContent{})
		last = 0
	}
	text, ok := s.content[last].(TextContent)
	if !ok {
		s.content = append(s.content, TextContent{})
		last++
	}
	s.content[last] = TextContent{Text: text.Text + delta}
	return yield(EventTextDelta{ContentIndex: last, Delta: delta, Partial: s.snapshot()})
}

// applyToolCall adds one tool_calls item. Items of several calls can interleave,
// so every call stays open until finish_reason.
func (s *openAIStream) applyToolCall(wireIndex int, id, name, arguments string, yield func(AssistantEvent) bool) bool {
	index, ok := s.calls[wireIndex]
	if !ok {
		s.content = append(s.content, ToolCall{ID: id, Name: name})
		index = len(s.content) - 1
		s.calls[wireIndex] = index
		if !yield(EventToolCallStart{ContentIndex: index, Partial: s.snapshot()}) {
			return false
		}
	}
	call := s.content[index].(ToolCall)
	// Usually only the first item carries the id and the name, but some endpoints send them later.
	call.ID, call.Name = cmp.Or(call.ID, id), cmp.Or(call.Name, name)
	call.Arguments = append(call.Arguments, arguments...)
	s.content[index] = call
	if arguments == "" {
		return true
	}
	return yield(EventToolCallDelta{ContentIndex: index, Delta: arguments, Partial: s.snapshot()})
}

// endToolCalls ends every open tool call in content order. It returns false when the consumer stopped.
func (s *openAIStream) endToolCalls(yield func(AssistantEvent) bool) bool {
	open := slices.Sorted(maps.Values(s.calls))
	clear(s.calls)
	for _, index := range open {
		call := s.content[index].(ToolCall)
		if len(call.Arguments) == 0 {
			call.Arguments = json.RawMessage("{}")
			s.content[index] = call
		}
		end := ToolCall{ID: call.ID, Name: call.Name, Arguments: bytes.Clone(call.Arguments)}
		if !yield(EventToolCallEnd{ContentIndex: index, ToolCall: end, Partial: s.snapshot()}) {
			return false
		}
	}
	return true
}
