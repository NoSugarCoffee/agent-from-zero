package harness

import (
	"fmt"

	"afz/agent"
)

// MarshalEvent encodes an event as one JSON object whose first field is "type": the session's
// own events here, every other event through agent.MarshalEvent. The output has no newline.
func MarshalEvent(e agent.AgentEvent) ([]byte, error) {
	var wire any
	switch e := e.(type) {
	case CompactionEndEvent:
		wire = compactionEndWire{Type: e.Type(), TokensBefore: e.TokensBefore, TokensAfter: e.TokensAfter, Reason: e.Reason}
	case CompactionFailedEvent:
		wire = compactionFailedWire{Type: e.Type(), Error: e.Error}
	default:
		return agent.MarshalEvent(e)
	}
	data, err := encodeUnescaped(wire)
	if err != nil {
		return nil, fmt.Errorf("harness: encode %s event: %w", e.Type(), err)
	}
	return data, nil
}

type compactionEndWire struct {
	Type         string           `json:"type"`
	TokensBefore int              `json:"tokensBefore"`
	TokensAfter  int              `json:"tokensAfter"`
	Reason       CompactionReason `json:"reason"`
}

type compactionFailedWire struct {
	Type  string `json:"type"`
	Error string `json:"error"`
}
