package ai

import (
	"bufio"
	"errors"
	"io"
	"iter"
	"strings"
)

// readSSE yields the payload of each "data:" line. It stops after "[DONE]" or at EOF.
// A read error is yielded once, then the sequence ends.
func readSSE(r io.Reader) iter.Seq2[string, error] {
	return func(yield func(string, error) bool) {
		// ReadString instead of bufio.Scanner: a data line can exceed Scanner's token limit.
		br := bufio.NewReader(r)
		for {
			line, err := br.ReadString('\n')
			if err != nil {
				// A line without its newline is an incomplete event: the SSE spec discards it.
				if !errors.Is(err, io.EOF) {
					yield("", err)
				}
				return
			}
			if payload, ok := dataPayload(line); ok {
				if payload == "[DONE]" || !yield(payload, nil) {
					return
				}
			}
		}
	}
}

// dataPayload returns the value of a "data:" line. The spec drops one leading space.
func dataPayload(line string) (string, bool) {
	line = strings.TrimRight(line, "\r\n")
	value, ok := strings.CutPrefix(line, "data:")
	if !ok {
		return "", false
	}
	return strings.TrimPrefix(value, " "), true
}
