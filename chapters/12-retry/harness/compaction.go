package harness

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"afz/agent"
	"afz/ai"
)

// CompactionSettings decides when a session compacts and how much it keeps verbatim.
type CompactionSettings struct {
	ContextWindow    int // tokens; 0 turns automatic compaction off
	ReserveTokens    int // compact when the estimate exceeds ContextWindow - ReserveTokens
	KeepRecentTokens int // keep at least this many tokens of the newest messages
}

// DefaultCompactionSettings are pi's defaults.
var DefaultCompactionSettings = CompactionSettings{ContextWindow: 128000, ReserveTokens: 16384, KeepRecentTokens: 20000}

// ErrNothingToCompact is returned by Compact when no turn boundary leaves enough recent context and an earlier turn to summarize.
var ErrNothingToCompact = errors.New("nothing to compact: no earlier turn to summarize while keeping the required recent context")

// ErrCompactionNotSmaller is returned by Compact when the summary would not make the context smaller.
var ErrCompactionNotSmaller = errors.New("compaction would not shrink the conversation: the summary is longer than what it replaces")

// CompactionResult is the size of the context before and after a compaction, in estimated tokens.
type CompactionResult struct{ TokensBefore, TokensAfter int }

// CompactionReason says what started a compaction.
type CompactionReason string

const (
	CompactionManual    CompactionReason = "manual"    // the user asked, with /compact
	CompactionThreshold CompactionReason = "threshold" // the context neared the window before a run
	CompactionOverflow  CompactionReason = "overflow"  // the model said the request did not fit
)

// CompactionEndEvent is "compaction_end": a compaction was recorded and the transcript replaced.
// AgentSession sends it to its subscribers; the loop never does.
type CompactionEndEvent struct {
	TokensBefore, TokensAfter int
	Reason                    CompactionReason
}

// Type returns "compaction_end".
func (CompactionEndEvent) Type() string { return "compaction_end" }

// CompactionFailedEvent is "compaction_failed": an automatic compaction failed. Nothing was
// recorded; before a run, the run went ahead without it, and after an overflow, the failed answer
// stays. A failed /compact is the error Compact returns instead.
type CompactionFailedEvent struct {
	Error string
}

// Type returns "compaction_failed".
func (CompactionFailedEvent) Type() string { return "compaction_failed" }

// EstimateContextTokens estimates what messages cost: the usage of the last assistant message that
// reported one (input plus output), plus a rune/4 estimate of every message after it. Assistant
// messages that ended in error or aborted are skipped as a usage source.
func EstimateContextTokens(messages []agent.AgentMessage) int {
	total, _ := estimateTokens(messages)
	return total
}

// estimateTokens is EstimateContextTokens; counted reports whether a usage count is part of total.
func estimateTokens(messages []agent.AgentMessage) (total int, counted bool) {
	// The model counted the whole request when it answered. That count is
	// better than any estimate, so text is estimated only after it.
	start := 0
	for i := len(messages) - 1; i >= 0; i-- {
		if m, ok := messages[i].(ai.AssistantMessage); ok && reportsUsage(m) {
			start, total, counted = i+1, m.Usage.Input+m.Usage.Output, true
			break
		}
	}
	for _, m := range messages[start:] {
		total += ai.EstimateTokens(messageText(m))
	}
	return total, counted
}

// reportsUsage reports whether m carries a count of the request it answered. A failed request
// may report nothing or only part of it.
func reportsUsage(m ai.AssistantMessage) bool {
	if m.StopReason == ai.StopReasonError || m.StopReason == ai.StopReasonAborted {
		return false
	}
	return m.Usage.Input > 0 || m.Usage.Output > 0
}

// messageText is the text of a message as the model reads it, for estimating its size.
func messageText(message agent.AgentMessage) string {
	switch m := message.(type) {
	case ai.UserMessage:
		return m.Text
	case ai.AssistantMessage:
		text := m.Text()
		for _, call := range m.ToolCalls() {
			text += call.Name + string(call.Arguments)
		}
		return text
	case ai.ToolResultMessage:
		return m.Text
	case BashExecutionMessage:
		return bashExecutionText(m)
	case CompactionSummaryMessage:
		return compactionSummaryText(m)
	}
	return ""
}

// FindCutPoint returns the index into entries of the first entry to keep: the newest user message
// such that the entries from it to the end are estimated at KeepRecentTokens or more. ok is false
// when no user message other than the first leaves anything to summarize.
//
// Only a user message can start the kept part: anywhere else it could start with a tool result
// whose call was summarized away, and a model rejects a result without its call.
func FindCutPoint(entries []SessionEntry, keepRecentTokens int) (index int, ok bool) {
	kept := 0
	for i := len(entries) - 1; i > 0; i-- {
		kept += ai.EstimateTokens(messageText(entries[i].Message))
		if _, isUser := entries[i].Message.(ai.UserMessage); isUser && kept >= keepRecentTokens {
			return i, true
		}
	}
	return 0, false
}

const summarizeSystemPrompt = "You are a context summarization assistant. Read the conversation and write a structured summary that another assistant can continue from. Do not continue the conversation."

// Summarize asks the model for a summary of messages. previous is the summary of an earlier
// compaction ("" when there is none); instructions are extra words from /compact.
func Summarize(ctx context.Context, stream ai.StreamFunc, messages []agent.AgentMessage, previous, instructions string) (string, error) {
	// The conversation goes in as text, not as messages: as messages the model
	// would answer the last one instead of describing them all, and without
	// tools it could not take up a tool call it sees.
	req := ai.Context{
		SystemPrompt: summarizeSystemPrompt,
		Messages:     []ai.Message{ai.UserMessage{Text: summaryRequest(messages, previous, instructions)}},
	}
	reply, err := ai.Collect(stream(ctx, req))
	if err != nil {
		return "", fmt.Errorf("summarize: %w", err)
	}
	switch reply.StopReason {
	case ai.StopReasonError:
		return "", fmt.Errorf("summarize: %s", reply.ErrorMessage)
	case ai.StopReasonAborted:
		return "", errors.New("summarize: aborted before the summary was complete")
	case ai.StopReasonLength:
		// Half a summary would silently lose whatever its missing sections held.
		return "", errors.New("summarize: the summary was cut off at the model's output limit")
	}
	summary := strings.TrimSpace(reply.Text())
	if summary == "" {
		return "", errors.New("summarize: the model returned an empty summary")
	}
	return summary, nil
}

// summaryRequest is the text of the one user message Summarize sends.
func summaryRequest(messages []agent.AgentMessage, previous, instructions string) string {
	var b strings.Builder
	if previous != "" {
		b.WriteString("<previous-summary>\n" + previous + "\n</previous-summary>\n\n")
	}
	b.WriteString("<conversation>\n")
	for _, m := range messages {
		writeConversation(&b, m)
	}
	b.WriteString("</conversation>\n\n")
	if previous != "" {
		b.WriteString("Update the previous summary with the conversation above: keep what still holds, add what is new.\n")
	} else {
		b.WriteString("Summarize the conversation above.\n")
	}
	b.WriteString("Write the summary in four sections: ## Goal, ## Progress, ## Key Decisions, ## Next Steps. Be concise: keep file names, commands and decisions; drop small talk.")
	if instructions != "" {
		b.WriteString("\nAdditional focus: " + instructions)
	}
	return b.String()
}

// writeConversation writes message as lines that each start with who said it.
func writeConversation(b *strings.Builder, message agent.AgentMessage) {
	line := func(tag, text string) {
		b.WriteString("[" + tag + "] " + strings.TrimSuffix(text, "\n") + "\n")
	}
	switch m := message.(type) {
	case ai.UserMessage:
		line("User", m.Text)
	case ai.AssistantMessage:
		if text := m.Text(); text != "" {
			line("Assistant", text)
		}
		for _, call := range m.ToolCalls() {
			line("Tool call "+call.Name, string(call.Arguments))
		}
	case ai.ToolResultMessage:
		line("Tool result "+m.ToolName, m.Text)
	case BashExecutionMessage:
		line("Bash", bashExecutionText(m))
	}
}

// compactionPlan is what Compact needs from the session tree, taken in one look.
type compactionPlan struct {
	leafID       string // the compaction hangs here, if the leaf has not moved meanwhile
	previous     string // the summary of the last compaction on the path; "" for none
	summarize    []agent.AgentMessage
	kept         []SessionEntry // the message entries from the cut on
	firstKeptID  string
	tokensBefore int
}

// tokensAfter estimates the context the plan leaves when summary replaces what it summarizes.
func (p compactionPlan) tokensAfter(summary string, promptTokens int) int {
	// Every kept entry comes before the new compaction entry, so all their usage is stale.
	c := pathContext{compaction: &Compaction{Summary: summary, TokensBefore: p.tokensBefore}, entries: p.kept, stale: len(p.kept)}
	return estimatePathContext(c, promptTokens)
}

// planCompaction cuts the context of the leaf; ok is false when there is nothing to summarize.
// promptTokens is the estimate of the system prompt, see estimatePathContext.
func (m *SessionManager) planCompaction(keepRecentTokens, promptTokens int) (plan compactionPlan, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := contextEntries(m.pathLocked(m.leafID))
	cut, ok := FindCutPoint(c.entries, keepRecentTokens)
	if !ok {
		return compactionPlan{}, false
	}
	plan = compactionPlan{leafID: m.leafID, kept: c.entries[cut:], firstKeptID: c.entries[cut].ID, tokensBefore: estimatePathContext(c, promptTokens)}
	if c.compaction != nil {
		plan.previous = c.compaction.Summary
	}
	for _, entry := range c.entries[:cut] {
		plan.summarize = append(plan.summarize, entry.Message)
	}
	return plan, true
}

// contextTokens estimates the context of the leaf; promptTokens is the estimate of the system prompt.
func (m *SessionManager) contextTokens(promptTokens int) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return estimatePathContext(contextEntries(m.pathLocked(m.leafID)), promptTokens)
}

// estimatePathContext is EstimateContextTokens of the context c builds, with two corrections.
// The usage of messages kept from before the compaction is ignored: it counted the conversation
// before it was compacted, and would make the compacted context look as large as before. And
// when no usage count is left, promptTokens is added: a count includes the system prompt and a
// text estimate of the messages does not, so a compaction would seem to save the system prompt too.
func estimatePathContext(c pathContext, promptTokens int) int {
	messages := c.messages()
	// The summary, when there is one, comes before the entries.
	offset := len(messages) - len(c.entries)
	for i := offset; i < offset+c.stale; i++ {
		if m, ok := messages[i].(ai.AssistantMessage); ok {
			m.Usage = ai.Usage{}
			messages[i] = m
		}
	}
	total, counted := estimateTokens(messages)
	if !counted {
		total += promptTokens
	}
	return total
}
