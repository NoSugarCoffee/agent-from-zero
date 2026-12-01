package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"afz/ai"
)

// testDeps stops the AGENTS.md search at the temp dir, so files above it on the test machine do not count.
func testDeps(t *testing.T, env map[string]string, faux *ai.Faux) (deps, *strings.Builder, *strings.Builder) {
	t.Helper()
	dir := t.TempDir()
	var stdout, stderr strings.Builder
	return deps{
		Getenv: func(name string) string { return env[name] },
		Getwd:  func() (string, error) { return dir, nil },
		Stdout: &stdout,
		Stderr: &stderr,
		NewStream: func(cfg ai.OpenAIConfig) ai.StreamFunc {
			return faux.Stream
		},
		ContextCeiling: dir,
	}, &stdout, &stderr
}

var fullEnv = map[string]string{
	"AFZ_BASE_URL": "http://127.0.0.1:1/v1",
	"AFZ_API_KEY":  "test",
	"AFZ_MODEL":    "test-model",
}

func TestRunPrintsTheAnswer(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "你好！"}))
	d, stdout, stderr := testDeps(t, fullEnv, faux)

	if code := run(context.Background(), []string{"-p", "你好"}, d); code != 0 {
		t.Fatalf("run returned %d, want 0; stderr: %s", code, stderr)
	}
	if stdout.String() != "你好！\n" {
		t.Errorf("stdout is %q, want %q", stdout.String(), "你好！\n")
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr is %q, want empty", stderr.String())
	}
	if calls := faux.Calls(); len(calls) != 1 || calls[0].Messages[0] != (ai.UserMessage{Text: "你好"}) {
		t.Errorf("model got %#v, want one request starting with the prompt", calls)
	}
}

func TestRunWithoutPromptPrintsUsage(t *testing.T) {
	d, _, stderr := testDeps(t, fullEnv, ai.NewFaux())
	if code := run(context.Background(), nil, d); code != 2 {
		t.Errorf("run returned %d, want 2", code)
	}
	if stderr.String() != "usage: afz -p \"prompt\"\n" {
		t.Errorf("stderr is %q, want the usage line", stderr.String())
	}
}

func TestRunRejectsExtraArguments(t *testing.T) {
	d, _, stderr := testDeps(t, fullEnv, ai.NewFaux())
	if code := run(context.Background(), []string{"-p", "修一下", "README"}, d); code != 2 {
		t.Errorf("run returned %d, want 2", code)
	}
	if stderr.String() != "usage: afz -p \"prompt\"\n" {
		t.Errorf("stderr is %q, want the usage line", stderr.String())
	}
}

func TestRunReportsSessionFailure(t *testing.T) {
	d, _, stderr := testDeps(t, fullEnv, ai.NewFaux())
	missing := filepath.Join(t.TempDir(), "missing")
	d.Getwd = func() (string, error) { return missing, nil }
	if code := run(context.Background(), []string{"-p", "你好"}, d); code != 1 {
		t.Errorf("run returned %d, want 1", code)
	}
	if !strings.HasPrefix(stderr.String(), "error: ") || !strings.Contains(stderr.String(), "Cwd") {
		t.Errorf("stderr is %q, want an error naming the Cwd", stderr.String())
	}
}

func TestRunReportsAbortedRun(t *testing.T) {
	d, stdout, stderr := testDeps(t, fullEnv, ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "你好！"})))
	// A cancelled ctx is what Ctrl+C produces; the run ends aborted and RunPrint reports it.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if code := run(ctx, []string{"-p", "你好"}, d); code != 1 {
		t.Errorf("run returned %d, want 1", code)
	}
	if stderr.String() != "error: Request aborted\n" {
		t.Errorf("stderr is %q, want %q", stderr.String(), "error: Request aborted\n")
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout is %q, want empty", stdout.String())
	}
}

func TestRunReportsMissingEnv(t *testing.T) {
	d, _, stderr := testDeps(t, map[string]string{}, ai.NewFaux())
	if code := run(context.Background(), []string{"-p", "你好"}, d); code != 1 {
		t.Errorf("run returned %d, want 1", code)
	}
	if !strings.HasPrefix(stderr.String(), "error: ") || !strings.Contains(stderr.String(), "AFZ_BASE_URL") {
		t.Errorf("stderr is %q, want an error naming AFZ_BASE_URL", stderr.String())
	}
}
