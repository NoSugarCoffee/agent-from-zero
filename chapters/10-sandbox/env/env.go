// Package env holds the execution environments the built-in tools work in.
package env

import (
	"context"
	"fmt"
	"time"
)

// ExecResult is what a finished shell command left behind.
type ExecResult struct {
	Output     string // stdout and stderr in arrival order; only the tail when the command printed more than the env keeps
	TotalLines int    // lines the command printed, kept or not
	ExitCode   int    // -1 when the command was killed
	Aborted    bool   // ctx was cancelled
	TimedOut   bool
	// StopError says why an aborted or timed-out command could not be stopped; it may still
	// be running. Empty when it was stopped or ended on its own.
	StopError string
}

// ExecutionEnv is where the tools do their work.
type ExecutionEnv interface {
	// Cwd is the working directory as the tools and the model see it.
	Cwd() string
	// ReadFile and WriteFile resolve a relative path against Cwd. WriteFile creates missing parent
	// directories and keeps the permission bits of a file that already exists.
	ReadFile(ctx context.Context, path string) ([]byte, error)
	WriteFile(ctx context.Context, path string, data []byte) error
	// Exec runs a shell command in Cwd and waits for it. A timeout of 0 means no limit.
	// The error is non-nil only when the command could not be started.
	Exec(ctx context.Context, command string, timeout time.Duration) (ExecResult, error)
}

// OutsideRootError is returned by the file methods of Local for a path that leaves its root.
type OutsideRootError struct {
	Path string // as the caller gave it
	Root string
}

// Error tells the model which path was refused and where the file tools may reach.
func (e *OutsideRootError) Error() string {
	return fmt.Sprintf("path %q is outside the working directory %s; the file tools only reach files inside it", e.Path, e.Root)
}
