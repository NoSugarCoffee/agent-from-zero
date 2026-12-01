package tools

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"afz/agent"
)

// CommandResult is what a finished shell command left behind.
type CommandResult struct {
	Output     string // stdout and stderr in arrival order; only the tail when the command printed more than the buffer holds
	TotalLines int    // lines the command printed, kept or not
	ExitCode   int    // -1 when the command was killed
	Aborted    bool   // ctx was cancelled
	TimedOut   bool
}

// RunCommand runs `bash -c command` in dir and waits for it. A timeout of 0 means no limit.
// The error is non-nil only when bash could not be started.
func RunCommand(ctx context.Context, dir, command string, timeout time.Duration) (CommandResult, error) {
	runCtx := ctx
	if timeout > 0 {
		var cancel context.CancelFunc
		runCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	output := &tailBuffer{limit: 2 * MaxBytes}
	cmd := exec.CommandContext(runCtx, "bash", "-c", command)
	cmd.Dir = dir
	// One writer for both streams makes exec use a single pipe, so lines keep their arrival order.
	cmd.Stdout = output
	cmd.Stderr = output
	// Children such as `sleep 30 &` would outlive a kill of bash alone; their own
	// process group lets one signal reach all of them.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	// A background child keeps the pipe open after bash exits; do not wait for it forever.
	cmd.WaitDelay = time.Second

	if err := cmd.Start(); err != nil {
		return CommandResult{}, err
	}
	// Wait's error repeats what ProcessState and the contexts already say:
	// a non-zero exit, a kill after cancellation, or ErrWaitDelay for a lingering child.
	_ = cmd.Wait()

	return CommandResult{
		Output:     string(output.data),
		TotalLines: output.lines(),
		ExitCode:   cmd.ProcessState.ExitCode(),
		Aborted:    ctx.Err() != nil,
		TimedOut:   ctx.Err() == nil && runCtx.Err() != nil,
	}, nil
}

// tailBuffer keeps only the last limit bytes written, so endless output cannot exhaust memory,
// and counts every line that passed through.
type tailBuffer struct {
	limit    int
	data     []byte
	newlines int
	written  int
	last     byte
}

// Write is called by a single goroutine: exec copies one shared pipe for Stdout and Stderr.
func (b *tailBuffer) Write(p []byte) (int, error) {
	for _, c := range p {
		if c == '\n' {
			b.newlines++
		}
	}
	if len(p) > 0 {
		b.written += len(p)
		b.last = p[len(p)-1]
	}
	b.data = append(b.data, p...)
	if extra := len(b.data) - b.limit; extra > 0 {
		b.data = append(b.data[:0], b.data[extra:]...)
	}
	return len(p), nil
}

// lines counts like splitLines: a final line without "\n" still counts.
func (b *tailBuffer) lines() int {
	if b.written > 0 && b.last != '\n' {
		return b.newlines + 1
	}
	return b.newlines
}

type bashArgs struct {
	Command string `json:"command"`
	Timeout int    `json:"timeout"` // seconds; 0 means no limit
}

// NewBash returns the bash tool. Commands run in root.
func NewBash(root string) agent.Tool {
	return agent.NewTool("bash",
		"Execute a bash command in the working directory. Returns stdout and stderr together, limited to the last 2000 lines or 50KB. Optionally give a timeout in seconds.",
		[]byte(`{"type":"object","properties":{"command":{"type":"string"},"timeout":{"type":"integer"}},"required":["command"]}`),
		func(ctx context.Context, args bashArgs) (string, error) {
			if args.Timeout < 0 {
				return "", errors.New("timeout must not be negative")
			}
			result, err := RunCommand(ctx, root, args.Command, time.Duration(args.Timeout)*time.Second)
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
				return "", errors.New(withNote(text, "Command aborted"))
			case result.TimedOut:
				return "", errors.New(withNote(text, fmt.Sprintf("Command timed out after %d seconds", args.Timeout)))
			case result.ExitCode != 0:
				return "", errors.New(withNote(text, fmt.Sprintf("Command exited with code %d", result.ExitCode)))
			}
			return text, nil
		})
}
