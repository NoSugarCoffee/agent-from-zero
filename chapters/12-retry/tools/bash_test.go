package tools_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"afz/agent"
	"afz/ai"
	"afz/env"
	"afz/tools"
)

func runBash(t *testing.T, ctx context.Context, root, args string) ai.ToolResultMessage {
	t.Helper()
	return agent.RunToolCall(ctx, []agent.Tool{tools.NewBash(newEnv(t, root))},
		ai.ToolCall{ID: "c", Name: "bash", Arguments: []byte(args)})
}

// bashWithin fails the test when the call takes longer than limit.
func bashWithin(t *testing.T, ctx context.Context, limit time.Duration, args string) ai.ToolResultMessage {
	t.Helper()
	start := time.Now()
	got := runBash(t, ctx, t.TempDir(), args)
	if elapsed := time.Since(start); elapsed > limit {
		t.Fatalf("%s took %v, want under %v", args, elapsed, limit)
	}
	return got
}

func TestBashReturnsCombinedOutput(t *testing.T) {
	got := runBash(t, context.Background(), t.TempDir(), `{"command":"echo out; echo err >&2"}`)
	if got.IsError || !strings.Contains(got.Text, "out") || !strings.Contains(got.Text, "err") {
		t.Fatalf("%+v", got)
	}
}

func TestBashNonZeroExitIsAnErrorResult(t *testing.T) {
	got := runBash(t, context.Background(), t.TempDir(), `{"command":"echo boom; exit 2"}`)
	if !got.IsError || got.Text != "boom\n\nCommand exited with code 2" {
		t.Fatalf("%+v", got)
	}
}

func TestBashNoOutput(t *testing.T) {
	if got := runBash(t, context.Background(), t.TempDir(), `{"command":"true"}`); got.IsError || got.Text != "(no output)" {
		t.Fatalf("%+v", got)
	}
}

func TestBashRunsInRoot(t *testing.T) {
	root := t.TempDir()
	got := runBash(t, context.Background(), root, `{"command":"pwd"}`)
	pwd, err := filepath.EvalSymlinks(strings.TrimSpace(got.Text))
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if got.IsError || pwd != want {
		t.Fatalf("pwd %q, want %q (%+v)", pwd, want, got)
	}
}

func TestBashTimeout(t *testing.T) {
	got := bashWithin(t, context.Background(), 3*time.Second, `{"command":"sleep 30","timeout":1}`)
	if !got.IsError || !strings.HasSuffix(got.Text, "Command timed out after 1 seconds") {
		t.Fatalf("%+v", got)
	}
}

func TestBashAbortedText(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	time.AfterFunc(200*time.Millisecond, cancel)

	got := bashWithin(t, ctx, 2*time.Second, `{"command":"echo started; sleep 30"}`)
	// bash may report the killed sleep between the two, depending on which of them the signal reaches first.
	if !got.IsError || !strings.HasPrefix(got.Text, "started\n") || !strings.HasSuffix(got.Text, "\n\nCommand aborted") {
		t.Fatalf("%+v", got)
	}
}

func TestBashKeepsOnlyTheTailOfEndlessOutput(t *testing.T) {
	got := bashWithin(t, context.Background(), 3*time.Second, `{"command":"yes","timeout":1}`)
	if len(got.Text) > tools.MaxBytes+200 {
		t.Fatalf("returned %d bytes", len(got.Text))
	}
	if !strings.Contains(got.Text, "[Showing lines") || !strings.HasSuffix(got.Text, "Command timed out after 1 seconds") {
		t.Fatalf("tail of result: %q", got.Text[max(0, len(got.Text)-200):])
	}
}

func TestBashTruncationNotice(t *testing.T) {
	got := runBash(t, context.Background(), t.TempDir(), `{"command":"seq 1 3000"}`)
	if got.IsError || !strings.HasSuffix(got.Text, "[Showing lines 1001-3000 of 3000.]") ||
		!strings.HasPrefix(got.Text, "1001\n") {
		t.Fatalf("error=%v head %q tail %q", got.IsError, got.Text[:min(20, len(got.Text))], got.Text[max(0, len(got.Text)-60):])
	}
}

func TestBashFlagsACutLastLine(t *testing.T) {
	got := runBash(t, context.Background(), t.TempDir(), `{"command":"head -c 200000 /dev/zero | tr '\\0' a"}`)
	const note = "\n\n[The last line of the output is longer than 50KB; only its end is shown.]"
	if got.IsError || got.Text != strings.Repeat("a", tools.MaxBytes)+note {
		t.Fatalf("error=%v, %d bytes, tail %q", got.IsError, len(got.Text), got.Text[max(0, len(got.Text)-120):])
	}
}

func TestBashRejectsNegativeTimeout(t *testing.T) {
	if got := runBash(t, context.Background(), t.TempDir(), `{"command":"true","timeout":-1}`); !got.IsError || got.Text != "timeout must not be negative" {
		t.Fatalf("%+v", got)
	}
}

// unstoppableEnv is an env whose every command was aborted but could not be stopped.
type unstoppableEnv struct{ env.ExecutionEnv }

func (unstoppableEnv) Exec(ctx context.Context, command string, timeout time.Duration) (env.ExecResult, error) {
	return env.ExecResult{Output: "started\n", TotalLines: 1, ExitCode: -1, Aborted: true,
		StopError: "no pid file after 2 seconds; the command may still be running"}, nil
}

func TestBashShowsAStopFailureAfterTheOutput(t *testing.T) {
	got := agent.RunToolCall(context.Background(), []agent.Tool{tools.NewBash(unstoppableEnv{})},
		ai.ToolCall{ID: "c", Name: "bash", Arguments: []byte(`{"command":"sleep 300"}`)})
	want := "started\n\nCommand aborted\nno pid file after 2 seconds; the command may still be running"
	if !got.IsError || got.Text != want {
		t.Fatalf("result %+v, want the error %q", got, want)
	}
}
