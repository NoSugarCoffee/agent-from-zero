// Package tools holds the tools the agent ships with.
package tools

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"afz/agent"
)

type readArgs struct {
	Path   string `json:"path"`
	Offset int    `json:"offset"` // 1-based first line; 0 means from the start
	Limit  int    `json:"limit"`  // 0 means up to the truncation limits
}

// NewRead returns the read tool. Relative paths resolve against root.
func NewRead(root string) agent.Tool {
	return agent.NewTool("read",
		"Read the contents of a file. Output is limited to 2000 lines or 50KB; use offset and limit to read large files in parts.",
		[]byte(`{"type":"object","properties":{"path":{"type":"string"},"offset":{"type":"integer"},"limit":{"type":"integer"}},"required":["path"]}`),
		func(ctx context.Context, args readArgs) (string, error) {
			if args.Offset < 0 || args.Limit < 0 {
				return "", errors.New("offset and limit must not be negative")
			}
			data, err := os.ReadFile(resolve(root, args.Path))
			if err != nil {
				return "", err
			}
			lines := splitLines(string(data))
			start := max(args.Offset, 1) - 1
			if args.Offset > len(lines) {
				unit := "lines"
				if len(lines) == 1 {
					unit = "line"
				}
				return "", fmt.Errorf("Offset %d is beyond end of file (%d %s total)", args.Offset, len(lines), unit)
			}
			end := len(lines)
			if args.Limit > 0 {
				end = min(start+args.Limit, len(lines))
			}

			cut := TruncateHead(strings.Join(lines[start:end], ""), MaxLines, MaxBytes)
			lastShown := start + cut.LastLine
			// The model cannot tell a cut file from a short one unless it is told,
			// and it may edit from content it wrongly thinks is complete.
			var notes []string
			if cut.PartialLine {
				notes = append(notes, fmt.Sprintf(
					"[Line %d is longer than 50KB; only its first 50KB is shown. Use bash to read the rest of it.]", start+1))
			}
			if lastShown < len(lines) {
				notes = append(notes, fmt.Sprintf("[Showing lines %d-%d of %d. Use offset=%d to continue.]",
					start+1, lastShown, len(lines), lastShown+1))
			}
			if len(notes) == 0 {
				return cut.Text, nil
			}
			return withNote(cut.Text, strings.Join(notes, "\n")), nil
		})
}
