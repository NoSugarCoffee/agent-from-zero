package harness

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"afz/agent"
	"afz/ai"
)

// RoleBashExecution is the role of a BashExecutionMessage.
const RoleBashExecution ai.Role = "bashExecution"

// BashExecutionMessage records a command the user ran themselves with "!".
type BashExecutionMessage struct {
	Command  string
	Output   string
	ExitCode int
}

// Role returns RoleBashExecution.
func (BashExecutionMessage) Role() ai.Role { return RoleBashExecution }

type bashExecutionWire struct {
	Role     ai.Role `json:"role"`
	Command  string  `json:"command"`
	Output   string  `json:"output"`
	ExitCode int     `json:"exitCode"`
}

// MarshalJSON writes {"role":"bashExecution","command":…,"output":…,"exitCode":…}.
func (m BashExecutionMessage) MarshalJSON() ([]byte, error) {
	return encodeUnescaped(bashExecutionWire{Role: RoleBashExecution, Command: m.Command, Output: m.Output, ExitCode: m.ExitCode})
}

// encodeUnescaped is json.Marshal without HTML escaping and without the encoder's newline.
// Commands and summaries are full of > and &; escaped as \u003e they would be unreadable in the files.
func encodeUnescaped(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// RoleCompactionSummary is the role of a CompactionSummaryMessage.
const RoleCompactionSummary ai.Role = "compactionSummary"

// CompactionSummaryMessage stands for every message a compaction replaced. It lives only in the
// transcript: the session file holds the compaction entry it is built from.
type CompactionSummaryMessage struct {
	Summary      string
	TokensBefore int
}

// Role returns RoleCompactionSummary.
func (CompactionSummaryMessage) Role() ai.Role { return RoleCompactionSummary }

type compactionSummaryWire struct {
	Role         ai.Role `json:"role"`
	Summary      string  `json:"summary"`
	TokensBefore int     `json:"tokensBefore"`
}

// MarshalJSON writes {"role":"compactionSummary","summary":…,"tokensBefore":…}.
func (m CompactionSummaryMessage) MarshalJSON() ([]byte, error) {
	return encodeUnescaped(compactionSummaryWire{Role: RoleCompactionSummary, Summary: m.Summary, TokensBefore: m.TokensBefore})
}

// ConvertToLLM is what the session gives the loop: a BashExecutionMessage or a CompactionSummaryMessage
// becomes a user message, the three message types of package ai pass through, anything else is dropped.
func ConvertToLLM(messages []agent.AgentMessage) []ai.Message {
	converted := make([]ai.Message, 0, len(messages))
	for _, m := range messages {
		switch m := m.(type) {
		case BashExecutionMessage:
			// The model knows only user, assistant and tool result; the user ran
			// the command, so it is the user who tells the model about it.
			converted = append(converted, ai.UserMessage{Text: bashExecutionText(m)})
		case CompactionSummaryMessage:
			// Summaries read best as context the user hands over, ahead of the kept messages.
			converted = append(converted, ai.UserMessage{Text: compactionSummaryText(m)})
		case ai.UserMessage, ai.AssistantMessage, ai.ToolResultMessage:
			converted = append(converted, m)
		}
	}
	return converted
}

func compactionSummaryText(m CompactionSummaryMessage) string {
	return "The conversation history before this point was compacted into the following summary:\n\n<summary>\n" + m.Summary + "\n</summary>"
}

func bashExecutionText(m BashExecutionMessage) string {
	output := strings.TrimSuffix(m.Output, "\n")
	if output == "" {
		output = "(no output)"
	}
	text := fmt.Sprintf("Ran `%s`\n```\n%s\n```", m.Command, output)
	if m.ExitCode != 0 {
		text += fmt.Sprintf("\n\nCommand exited with code %d", m.ExitCode)
	}
	return text
}

// UnmarshalMessage decodes a message written by this harness: its own types first, then ai.UnmarshalMessage.
func UnmarshalMessage(data []byte) (agent.AgentMessage, error) {
	var head struct {
		Role ai.Role `json:"role"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, fmt.Errorf("harness: decode message: %w", err)
	}
	if head.Role != RoleBashExecution {
		return ai.UnmarshalMessage(data)
	}
	var w bashExecutionWire
	if err := json.Unmarshal(data, &w); err != nil {
		return nil, fmt.Errorf("harness: decode bashExecution message: %w", err)
	}
	return BashExecutionMessage{Command: w.Command, Output: w.Output, ExitCode: w.ExitCode}, nil
}
