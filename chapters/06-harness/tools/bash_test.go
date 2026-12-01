package tools_test

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"afz/agent"
	"afz/ai"
	"afz/tools"
)

func runBash(ctx context.Context, root, args string) ai.ToolResultMessage {
	return agent.RunToolCall(ctx, []agent.Tool{tools.NewBash(root)},
		ai.ToolCall{ID: "c", Name: "bash", Arguments: []byte(args)})
}

// bashWithin fails the test when the call takes longer than limit.
func bashWithin(t *testing.T, ctx context.Context, limit time.Duration, args string) ai.ToolResultMessage {
	t.Helper()
	start := time.Now()
	got := runBash(ctx, t.TempDir(), args)
	if elapsed := time.Since(start); elapsed > limit {
		t.Fatalf("%s took %v, want under %v", args, elapsed, limit)
	}
	return got
}

// firstPID reads the pid that the command printed on its first line and kills it when the test ends.
func firstPID(t *testing.T, text string) int {
	t.Helper()
	fields := strings.Fields(strings.SplitN(text, "\n", 2)[0])
	pid, err := strconv.Atoi(fields[len(fields)-1])
	if err != nil {
		t.Fatalf("no pid on the first line of %q", text)
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	return pid
}

func TestBashReturnsCombinedOutput(t *testing.T) {
	got := runBash(context.Background(), t.TempDir(), `{"command":"echo out; echo err >&2"}`)
	if got.IsError || !strings.Contains(got.Text, "out") || !strings.Contains(got.Text, "err") {
		t.Fatalf("%+v", got)
	}
}

func TestBashNonZeroExitIsAnErrorResult(t *testing.T) {
	got := runBash(context.Background(), t.TempDir(), `{"command":"echo boom; exit 2"}`)
	if !got.IsError || got.Text != "boom\n\nCommand exited with code 2" {
		t.Fatalf("%+v", got)
	}
}

func TestBashNoOutput(t *testing.T) {
	if got := runBash(context.Background(), t.TempDir(), `{"command":"true"}`); got.IsError || got.Text != "(no output)" {
		t.Fatalf("%+v", got)
	}
}

func TestBashRunsInRoot(t *testing.T) {
	root := t.TempDir()
	got := runBash(context.Background(), root, `{"command":"pwd"}`)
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

func TestBashAbortKillsTheProcessGroup(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	time.AfterFunc(200*time.Millisecond, cancel)

	got := bashWithin(t, ctx, 2*time.Second, `{"command":"sleep 30 & echo $!; wait"}`)
	if !got.IsError || !strings.HasSuffix(got.Text, "Command aborted") {
		t.Fatalf("%+v", got)
	}
	pid := firstPID(t, got.Text)
	deadline := time.Now().Add(time.Second)
	for !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
		if time.Now().After(deadline) {
			t.Fatalf("background sleep %d still alive after abort", pid)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestBashDoesNotWaitForBackgroundChildren(t *testing.T) {
	// $! is printed so that the test can kill the sleep it leaves behind.
	got := bashWithin(t, context.Background(), 3*time.Second, `{"command":"sleep 30 & echo started $!"}`)
	if got.IsError || !strings.Contains(got.Text, "started") {
		t.Fatalf("%+v", got)
	}
	firstPID(t, got.Text)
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
	got := runBash(context.Background(), t.TempDir(), `{"command":"seq 1 3000"}`)
	if got.IsError || !strings.HasSuffix(got.Text, "[Showing lines 1001-3000 of 3000.]") ||
		!strings.HasPrefix(got.Text, "1001\n") {
		t.Fatalf("error=%v head %q tail %q", got.IsError, got.Text[:min(20, len(got.Text))], got.Text[max(0, len(got.Text)-60):])
	}
}

func TestBashFlagsACutLastLine(t *testing.T) {
	got := runBash(context.Background(), t.TempDir(), `{"command":"head -c 200000 /dev/zero | tr '\\0' a"}`)
	const note = "\n\n[The last line of the output is longer than 50KB; only its end is shown.]"
	if got.IsError || got.Text != strings.Repeat("a", tools.MaxBytes)+note {
		t.Fatalf("error=%v, %d bytes, tail %q", got.IsError, len(got.Text), got.Text[max(0, len(got.Text)-120):])
	}
}

func TestBashRejectsNegativeTimeout(t *testing.T) {
	if got := runBash(context.Background(), t.TempDir(), `{"command":"true","timeout":-1}`); !got.IsError || got.Text != "timeout must not be negative" {
		t.Fatalf("%+v", got)
	}
}

func TestCodingToolOrder(t *testing.T) {
	var names []string
	for _, tool := range tools.Coding(t.TempDir()) {
		names = append(names, tool.Name)
	}
	if strings.Join(names, ",") != "read,bash,edit,write" {
		t.Fatalf("names %v", names)
	}
}
