package ai

import (
	"bytes"
	"context"
	"fmt"
	"iter"
	"slices"
	"sync"
)

// Faux replays scripted assistant messages, one per call.
type Faux struct {
	ChunkRunes int // runes per delta; NewFaux sets 4

	mu        sync.Mutex // Stream may be called from several goroutines
	responses []AssistantMessage
	calls     []Context
}

func NewFaux(responses ...AssistantMessage) *Faux {
	return &Faux{ChunkRunes: 4, responses: responses}
}

// FauxMessage builds a scripted response. StopReason is toolUse when content has a ToolCall, else stop.
func FauxMessage(content ...AssistantContent) AssistantMessage {
	m := AssistantMessage{Content: content, StopReason: StopReasonStop}
	if len(m.ToolCalls()) > 0 {
		m.StopReason = StopReasonToolUse
	}
	return m
}

// Calls returns the requests received so far.
func (f *Faux) Calls() []Context {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

// Stream is a StreamFunc.
func (f *Faux) Stream(ctx context.Context, req Context) iter.Seq[AssistantEvent] {
	return func(yield func(AssistantEvent) bool) {
		// The abort check comes first so a cancelled call neither records the
		// request nor consumes a scripted response.
		if ctx.Err() != nil {
			yield(EventError{Message: abortedMessage(nil)})
			return
		}
		script, call, ok := f.next(req)
		if !ok {
			yield(EventError{Message: AssistantMessage{
				StopReason:   StopReasonError,
				ErrorMessage: fmt.Sprintf("faux: no scripted response left (call %d)", call),
			}})
			return
		}
		if script.StopReason == StopReasonError || script.StopReason == StopReasonAborted {
			yield(EventError{Message: script})
			return
		}
		f.replay(ctx, req, script, yield)
	}
}

// next records the request and takes the scripted response for this call.
func (f *Faux) next(req Context) (script AssistantMessage, call int, ok bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, req)
	call = len(f.calls)
	if call > len(f.responses) {
		return AssistantMessage{}, call, false
	}
	return f.responses[call-1], call, true
}

// replay yields the events of one scripted response, building the partial message as it goes.
func (f *Faux) replay(ctx context.Context, req Context, script AssistantMessage, yield func(AssistantEvent) bool) {
	var content []AssistantContent

	// aborted reports whether the call was cancelled, and if so ends the stream
	// with the content delivered so far. It runs before the content changes, so
	// the partial never holds a chunk the consumer has not seen.
	aborted := func() bool {
		if ctx.Err() == nil {
			return false
		}
		yield(EventError{Message: abortedMessage(content)})
		return true
	}
	// snapshot deep-copies the content so no event shares memory with a later one.
	snapshot := func() AssistantMessage {
		return AssistantMessage{Content: cloneContent(content)}
	}

	if aborted() {
		return
	}
	if !yield(EventStart{Partial: snapshot()}) {
		return
	}

	usage := Usage{Input: inputTokens(req)}
	for i, block := range script.Content {
		switch b := block.(type) {
		case TextContent:
			usage.Output += EstimateTokens(b.Text)
			if aborted() {
				return
			}
			content = append(content, TextContent{})
			text := ""
			for _, chunk := range f.chunks(b.Text) {
				if aborted() {
					return
				}
				text += chunk
				content[i] = TextContent{Text: text}
				if !yield(EventTextDelta{ContentIndex: i, Delta: chunk, Partial: snapshot()}) {
					return
				}
			}
		case ToolCall:
			usage.Output += EstimateTokens(string(b.Arguments))
			if aborted() {
				return
			}
			partial := ToolCall{ID: b.ID, Name: b.Name}
			content = append(content, partial)
			if !yield(EventToolCallStart{ContentIndex: i, Partial: snapshot()}) {
				return
			}
			for _, chunk := range f.chunks(string(b.Arguments)) {
				if aborted() {
					return
				}
				partial.Arguments = append(partial.Arguments, chunk...)
				content[i] = partial
				if !yield(EventToolCallDelta{ContentIndex: i, Delta: chunk, Partial: snapshot()}) {
					return
				}
			}
			if aborted() {
				return
			}
			finished := ToolCall{ID: b.ID, Name: b.Name, Arguments: bytes.Clone(b.Arguments)}
			content[i] = finished
			// The event gets its own copy: the consumer may modify what it receives.
			end := ToolCall{ID: b.ID, Name: b.Name, Arguments: bytes.Clone(b.Arguments)}
			if !yield(EventToolCallEnd{ContentIndex: i, ToolCall: end, Partial: snapshot()}) {
				return
			}
		}
	}

	if aborted() {
		return
	}
	done := script
	done.Content = cloneContent(content)
	done.Usage = usage
	yield(EventDone{Message: done})
}

// chunks splits text into pieces of ChunkRunes runes. A non-positive size
// would never advance, so it counts as one rune.
func (f *Faux) chunks(text string) []string {
	size := max(f.ChunkRunes, 1)
	var out []string
	runes := []rune(text)
	for len(runes) > 0 {
		n := min(size, len(runes))
		out = append(out, string(runes[:n]))
		runes = runes[n:]
	}
	return out
}

func abortedMessage(content []AssistantContent) AssistantMessage {
	return AssistantMessage{
		Content:      cloneContent(content),
		StopReason:   StopReasonAborted,
		ErrorMessage: "Request aborted",
	}
}

// cloneContent copies the blocks and the argument bytes of every tool call.
func cloneContent(content []AssistantContent) []AssistantContent {
	out := slices.Clone(content)
	for i, block := range out {
		if call, ok := block.(ToolCall); ok {
			call.Arguments = bytes.Clone(call.Arguments)
			out[i] = call
		}
	}
	return out
}

// inputTokens estimates the request size from the text of the system prompt and messages.
func inputTokens(req Context) int {
	total := EstimateTokens(req.SystemPrompt)
	for _, m := range req.Messages {
		switch m := m.(type) {
		case UserMessage:
			total += EstimateTokens(m.Text)
		case AssistantMessage:
			total += EstimateTokens(m.Text())
		case ToolResultMessage:
			total += EstimateTokens(m.Text)
		}
	}
	return total
}
