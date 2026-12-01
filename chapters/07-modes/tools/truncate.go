package tools

import (
	"strings"
	"unicode/utf8"
)

// The limits keep one tool result from filling the model's context window.
const (
	MaxLines = 2000
	MaxBytes = 50 * 1024
)

// Truncation is what a cut kept. Line numbers are 1-based and count lines of the input.
type Truncation struct {
	Text        string
	Truncated   bool
	TotalLines  int
	FirstLine   int // 0 when nothing was kept
	LastLine    int
	PartialLine bool // the only kept line was cut inside it
}

// TruncateHead keeps whole lines from the start until either limit would be exceeded.
// A limit of 0 or less keeps nothing.
func TruncateHead(text string, maxLines, maxBytes int) Truncation {
	lines := splitLines(text)
	total := len(lines)
	if maxLines <= 0 || maxBytes <= 0 {
		return Truncation{Truncated: total > 0, TotalLines: total}
	}
	kept, size := 0, 0
	for kept < total && kept < maxLines && size+len(lines[kept]) <= maxBytes {
		size += len(lines[kept])
		kept++
	}
	if kept == 0 && total > 0 {
		// Returning nothing would hide the file entirely; a cut first line is more useful.
		end := maxBytes
		for end > 0 && !utf8.RuneStart(lines[0][end]) {
			end--
		}
		return Truncation{Text: lines[0][:end], Truncated: true, TotalLines: total, FirstLine: 1, LastLine: 1, PartialLine: true}
	}
	result := Truncation{Text: text[:size], Truncated: kept < total, TotalLines: total}
	if kept > 0 {
		result.FirstLine, result.LastLine = 1, kept
	}
	return result
}

// TruncateTail keeps whole lines from the end until either limit would be exceeded.
// A limit of 0 or less keeps nothing.
func TruncateTail(text string, maxLines, maxBytes int) Truncation {
	lines := splitLines(text)
	total := len(lines)
	if maxLines <= 0 || maxBytes <= 0 {
		return Truncation{Truncated: total > 0, TotalLines: total}
	}
	kept, size := 0, 0
	for kept < total && kept < maxLines && size+len(lines[total-1-kept]) <= maxBytes {
		size += len(lines[total-1-kept])
		kept++
	}
	if kept == 0 && total > 0 {
		// The end of command output usually holds the error, so keep the end of the last line.
		last := lines[total-1]
		start := len(last) - maxBytes
		for start < len(last) && !utf8.RuneStart(last[start]) {
			start++
		}
		return Truncation{Text: last[start:], Truncated: true, TotalLines: total, FirstLine: total, LastLine: total, PartialLine: true}
	}
	result := Truncation{Text: text[len(text)-size:], Truncated: kept < total, TotalLines: total}
	if kept > 0 {
		result.FirstLine, result.LastLine = total-kept+1, total
	}
	return result
}

// splitLines splits after each "\n" and keeps it, so a trailing newline does not add an empty line.
func splitLines(text string) []string {
	if text == "" {
		return nil
	}
	lines := strings.SplitAfter(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}
