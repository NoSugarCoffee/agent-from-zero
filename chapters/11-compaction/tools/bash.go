package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"afz/agent"
	"afz/env"
)

type bashArgs struct {
	Command string `json:"command"`
	Timeout int    `json:"timeout"` // seconds; 0 means no limit
}

// NewBash returns the bash tool. Commands run through e.
func NewBash(e env.ExecutionEnv) agent.Tool {
	return agent.NewTool("bash",
		"Execute a bash command in the working directory. Returns stdout and stderr together, limited to the last 2000 lines or 50KB. Optionally give a timeout in seconds.",
		[]byte(`{"type":"object","properties":{"command":{"type":"string"},"timeout":{"type":"integer"}},"required":["command"]}`),
		func(ctx context.Context, args bashArgs) (string, error) {
			if args.Timeout < 0 {
				return "", errors.New("timeout must not be negative")
			}
			result, err := e.Exec(ctx, args.Command, time.Duration(args.Timeout)*time.Second)
			if err != nil {
				return "", err
			}

			cut := TruncateTail(result.Output, MaxLines, MaxBytes)
			text := cut.Text
			if text == "" {
				text = "(no output)"
			}
			var notes []string
			// The buffer may already have dropped lines that the cut never saw, so count from the command's total.
			if shown := cut.LastLine - cut.FirstLine + 1; cut.FirstLine > 0 && shown < result.TotalLines {
				notes = append(notes, fmt.Sprintf("[Showing lines %d-%d of %d.]",
					result.TotalLines-shown+1, result.TotalLines, result.TotalLines))
			}
			if cut.PartialLine {
				notes = append(notes, "[The last line of the output is longer than 50KB; only its end is shown.]")
			}
			if len(notes) > 0 {
				text = withNote(text, strings.Join(notes, "\n"))
			}

			switch {
			case result.Aborted:
				return "", errors.New(withNote(text, stopNote("Command aborted", result.StopError)))
			case result.TimedOut:
				return "", errors.New(withNote(text, stopNote(fmt.Sprintf("Command timed out after %d seconds", args.Timeout), result.StopError)))
			case result.ExitCode != 0:
				return "", errors.New(withNote(text, fmt.Sprintf("Command exited with code %d", result.ExitCode)))
			}
			return text, nil
		})
}

// stopNote is the note for a command that was stopped, followed by why stopping it failed, if it did.
func stopNote(note, stopError string) string {
	if stopError == "" {
		return note
	}
	return note + "\n" + stopError
}
