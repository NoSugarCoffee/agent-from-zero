package main

import (
	"context"
	"encoding/json"
	"iter"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"afz/ai"
	"afz/harness"
	"afz/replay"
)

// testDeps stops the AGENTS.md search at the temp dir, so files above it on the test machine do not count.
func testDeps(t *testing.T, env map[string]string, faux *ai.Faux) (deps, *strings.Builder, *strings.Builder) {
	t.Helper()
	dir := t.TempDir()
	home := t.TempDir()
	// Every call is a second later, so each run without -c names a new session file.
	now := time.Date(2026, 12, 1, 3, 4, 5, 0, time.UTC)
	var stdout, stderr strings.Builder
	return deps{
		Getenv:      func(name string) string { return env[name] },
		Getwd:       func() (string, error) { return dir, nil },
		UserHomeDir: func() (string, error) { return home, nil },
		Now: func() time.Time {
			now = now.Add(time.Second)
			return now
		},
		Stdin:     strings.NewReader(""),
		Stdout:    &stdout,
		Stderr:    &stderr,
		Interrupt: nil,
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

func TestRunRejectsBadArguments(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"extra words after the prompt", []string{"-p", "修一下", "README"}},
		{"empty prompt", []string{"-p", ""}},
		{"mode without a prompt", []string{"--mode", "json"}},
		{"unknown flag", []string{"-x"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d, _, stderr := testDeps(t, fullEnv, ai.NewFaux())
			if code := run(context.Background(), c.args, d); code != 2 {
				t.Errorf("run returned %d, want 2", code)
			}
			if stderr.String() != usage+"\n" {
				t.Errorf("stderr is %q, want the usage line", stderr.String())
			}
		})
	}
}

func TestRunRejectsUnknownMode(t *testing.T) {
	d, _, stderr := testDeps(t, fullEnv, ai.NewFaux())
	if code := run(context.Background(), []string{"-p", "你好", "--mode", "yaml"}, d); code != 2 {
		t.Errorf("run returned %d, want 2", code)
	}
	if stderr.String() != usage+"\n" {
		t.Errorf("stderr is %q, want the usage line", stderr.String())
	}
}

func TestRunJSONMode(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "你好！"}))
	d, stdout, stderr := testDeps(t, fullEnv, faux)
	if code := run(context.Background(), []string{"-p", "你好", "--mode", "json"}, d); code != 0 {
		t.Fatalf("run returned %d, want 0; stderr: %s", code, stderr)
	}
	lines := strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n")
	if len(lines) < 2 || lines[0] != `{"type":"agent_start"}` {
		t.Fatalf("stdout does not start with agent_start:\n%s", stdout)
	}
	for i, line := range lines {
		if !json.Valid([]byte(line)) {
			t.Errorf("line %d is not JSON: %s", i+1, line)
		}
	}
}

func TestRunInteractiveFromStdin(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "你好！"}))
	d, stdout, stderr := testDeps(t, fullEnv, faux)
	d.Stdin = strings.NewReader("你好\n")
	if code := run(context.Background(), nil, d); code != 0 {
		t.Fatalf("run returned %d, want 0; stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout.String(), "你好！\n") {
		t.Errorf("stdout is %q, want it to contain the answer", stdout.String())
	}
	if calls := faux.Calls(); len(calls) != 1 || calls[0].Messages[0] != (ai.UserMessage{Text: "你好"}) {
		t.Errorf("model got %#v, want one request starting with the typed line", calls)
	}
}

// waitForAbort is a model that answers only by being aborted, so a test decides when the run ends.
func waitForAbort(ctx context.Context, req ai.Context) iter.Seq[ai.AssistantEvent] {
	return func(yield func(ai.AssistantEvent) bool) {
		<-ctx.Done()
		yield(ai.EventError{Message: ai.AssistantMessage{StopReason: ai.StopReasonAborted, ErrorMessage: "Request aborted"}})
	}
}

func TestRunInterruptAbortsPrintMode(t *testing.T) {
	d, stdout, stderr := testDeps(t, fullEnv, ai.NewFaux())
	d.NewStream = func(cfg ai.OpenAIConfig) ai.StreamFunc { return waitForAbort }
	interrupt := make(chan os.Signal, 1)
	interrupt <- os.Interrupt
	d.Interrupt = interrupt

	done := make(chan int, 1)
	go func() { done <- run(context.Background(), []string{"-p", "你好"}, d) }()
	select {
	case code := <-done:
		if code != 1 {
			t.Errorf("run returned %d, want 1", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("run did not return within 5 seconds of the interrupt")
	}
	if stderr.String() != "error: Request aborted\n" || stdout.Len() != 0 {
		t.Errorf("stdout %q, stderr %q; want nothing and the abort error", stdout.String(), stderr.String())
	}
}

func TestRunReportsSessionFailure(t *testing.T) {
	d, _, stderr := testDeps(t, fullEnv, ai.NewFaux())
	missing := filepath.Join(t.TempDir(), "missing")
	d.Getwd = func() (string, error) { return missing, nil }
	if code := run(context.Background(), []string{"-p", "你好"}, d); code != 1 {
		t.Errorf("run returned %d, want 1", code)
	}
	// The execution environment is built before the session, so it is the first to find the directory missing.
	if !strings.HasPrefix(stderr.String(), "error: ") || !strings.Contains(stderr.String(), missing) {
		t.Errorf("stderr is %q, want an error naming %s", stderr.String(), missing)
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

// sessionFiles returns every .jsonl file under home.
func sessionFiles(t *testing.T, home string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(home, func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && filepath.Ext(path) == ".jsonl" {
			files = append(files, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestContinueLegacySession(t *testing.T) {
	home := t.TempDir()
	d := deps{UserHomeDir: func() (string, error) { return home, nil }, Now: time.Now}
	for _, tc := range []struct {
		cwd, oldDir string
		safe        bool
	}{
		{"/work", "--work--", true},
		{"/work-", "--work---", true},
		{"/other", "--Other--", false},
		{"/work/a/b", "--work-a-b--", false},
		{"/work/a-b", "--work-a-b--", false},
	} {
		t.Run(tc.cwd, func(t *testing.T) {
			old := filepath.Join(home, ".afz", "sessions", tc.oldDir, "old.jsonl")
			if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(old, []byte(`{"type":"session","version":1}`+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			session, err := openSession(d, tc.cwd, sessionChoice{continueLast: true})
			if err != nil {
				t.Fatal(err)
			}
			if (session.Path() == old) != tc.safe {
				t.Errorf("continuing in %q opened %q; legacy file should be continued automatically: %t", tc.cwd, session.Path(), tc.safe)
			}
			session, err = openSession(d, tc.cwd, sessionChoice{path: old})
			if err != nil || session.Path() != old {
				t.Fatalf("opening an explicit legacy path failed: %v", err)
			}
		})
	}
}

func TestRunSavesAndContinuesASession(t *testing.T) {
	first := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "甲的回答"}))
	d, _, stderr := testDeps(t, fullEnv, first)
	home, _ := d.UserHomeDir()
	if code := run(context.Background(), []string{"-p", "甲"}, d); code != 0 {
		t.Fatalf("first run returned %d; stderr: %s", code, stderr)
	}
	if files := sessionFiles(t, home); len(files) != 1 {
		t.Fatalf("home holds session files %v, want one", files)
	}

	second := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "乙的回答"}))
	d.NewStream = func(cfg ai.OpenAIConfig) ai.StreamFunc { return second.Stream }
	if code := run(context.Background(), []string{"-c", "-p", "乙"}, d); code != 0 {
		t.Fatalf("second run returned %d; stderr: %s", code, stderr)
	}
	calls := second.Calls()
	if len(calls) != 1 {
		t.Fatalf("model was called %d times, want 1", len(calls))
	}
	sent := calls[0].Messages
	if len(sent) != 3 || sent[0] != (ai.UserMessage{Text: "甲"}) || sent[2] != (ai.UserMessage{Text: "乙"}) {
		t.Errorf("second request carried %#v, want 甲, its answer, 乙", sent)
	}
	if answer, ok := sent[1].(ai.AssistantMessage); !ok || answer.Text() != "甲的回答" {
		t.Errorf("second message of the request is %#v, want the answer to 甲", sent[1])
	}
	if files := sessionFiles(t, home); len(files) != 1 {
		t.Errorf("home holds session files %v after -c, want still one", files)
	}
}

func TestRunNoSession(t *testing.T) {
	d, _, stderr := testDeps(t, fullEnv, ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "你好！"})))
	home, _ := d.UserHomeDir()
	if code := run(context.Background(), []string{"--no-session", "-p", "你好"}, d); code != 0 {
		t.Fatalf("run returned %d; stderr: %s", code, stderr)
	}
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("home holds %v, want nothing", entries)
	}
}

func TestRunSessionFlagConflict(t *testing.T) {
	cases := [][]string{
		{"-c", "--no-session", "-p", "你好"},
		{"-c", "--session", "s.jsonl"},
		{"--session", "s.jsonl", "--no-session"},
	}
	for _, args := range cases {
		d, _, stderr := testDeps(t, fullEnv, ai.NewFaux())
		if code := run(context.Background(), args, d); code != 2 {
			t.Errorf("run(%q) returned %d, want 2", args, code)
		}
		if stderr.String() != usage+"\n" {
			t.Errorf("run(%q) wrote %q to stderr, want the usage line", args, stderr.String())
		}
	}
}

func TestRunContinueFalseStartsANewSession(t *testing.T) {
	d, _, stderr := testDeps(t, fullEnv, ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "甲的回答"})))
	home, _ := d.UserHomeDir()
	if code := run(context.Background(), []string{"-p", "甲"}, d); code != 0 {
		t.Fatalf("first run returned %d; stderr: %s", code, stderr)
	}
	second := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "乙的回答"}))
	d.NewStream = func(cfg ai.OpenAIConfig) ai.StreamFunc { return second.Stream }
	if code := run(context.Background(), []string{"-c=false", "-p", "乙"}, d); code != 0 {
		t.Fatalf("second run returned %d; stderr: %s", code, stderr)
	}
	if sent := second.Calls()[0].Messages; len(sent) != 1 {
		t.Errorf("request after -c=false carried %d messages, want only the new prompt", len(sent))
	}
	if files := sessionFiles(t, home); len(files) != 2 {
		t.Errorf("home holds session files %v, want two", files)
	}
}

func TestRunProtectsPaths(t *testing.T) {
	faux := ai.NewFaux(
		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "write", Arguments: []byte(`{"path":".env","content":"KEY=1"}`)}),
		ai.FauxMessage(ai.TextContent{Text: "写不了"}),
	)
	d, stdout, stderr := testDeps(t, fullEnv, faux)
	if code := run(context.Background(), []string{"--no-session", "-p", "把 KEY=1 写进 .env"}, d); code != 0 {
		t.Fatalf("run returned %d, want 0; stderr: %s", code, stderr)
	}
	if stdout.String() != "写不了\n" {
		t.Errorf("stdout is %q, want the answer", stdout.String())
	}
	dir, _ := d.Getwd()
	if _, err := os.Stat(filepath.Join(dir, ".env")); !os.IsNotExist(err) {
		t.Errorf("Stat(.env) returned %v, want the write blocked", err)
	}
	sent := faux.Calls()[1].Messages
	if got := sent[len(sent)-1]; got != (ai.ToolResultMessage{ToolCallID: "call_1", ToolName: "write", Text: `Path ".env" is protected`, IsError: true}) {
		t.Errorf("tool result is %#v, want the protected-path error", got)
	}
}

func TestRunAskFlag(t *testing.T) {
	cases := [][]string{
		{"--ask", "bogus"},
		{"--docker-image", "debian:bookworm-slim"}, // only with --docker
		{"--no-network"},                           // only with --docker
	}
	for _, args := range cases {
		d, _, stderr := testDeps(t, fullEnv, ai.NewFaux())
		if code := run(context.Background(), args, d); code != 2 {
			t.Errorf("run(%q) returned %d, want 2", args, code)
		}
		if stderr.String() != usage+"\n" {
			t.Errorf("run(%q): stderr is %q, want the usage line", args, stderr.String())
		}
	}
}

func TestRunPrintModeBlocksDangerousCommands(t *testing.T) {
	faux := ai.NewFaux(
		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "bash", Arguments: []byte(`{"command":"rm -rf x"}`)}),
		ai.FauxMessage(ai.TextContent{Text: "没删"}),
	)
	d, _, stderr := testDeps(t, fullEnv, faux)
	dir, _ := d.Getwd()
	if err := os.Mkdir(filepath.Join(dir, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code := run(context.Background(), []string{"--no-session", "-p", "删掉 x"}, d); code != 0 {
		t.Fatalf("run returned %d, want 0; stderr: %s", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "x")); err != nil {
		t.Errorf("Stat(x) returned %v, want the directory still there", err)
	}
	sent := faux.Calls()[1].Messages
	want := ai.ToolResultMessage{ToolCallID: "call_1", ToolName: "bash", Text: "Command blocked (no UI for confirmation)", IsError: true}
	if got := sent[len(sent)-1]; got != want {
		t.Errorf("tool result is %#v, want %#v", got, want)
	}
}

func TestRunRejectsABadContextWindow(t *testing.T) {
	for _, value := range []string{"abc", "0", "-5"} {
		t.Run(value, func(t *testing.T) {
			env := map[string]string{"AFZ_CONTEXT_WINDOW": value}
			for k, v := range fullEnv {
				env[k] = v
			}
			faux := ai.NewFaux()
			d, _, stderr := testDeps(t, env, faux)
			if code := run(context.Background(), []string{"-p", "你好"}, d); code != 1 {
				t.Errorf("run returned %d, want 1", code)
			}
			if want := `error: AFZ_CONTEXT_WINDOW must be a positive integer, got "` + value + "\"\n"; stderr.String() != want {
				t.Errorf("stderr is %q, want %q", stderr.String(), want)
			}
			if n := len(faux.Calls()); n != 0 {
				t.Errorf("model was called %d times, want 0", n)
			}
		})
	}
}

func TestRunRejectsAWindowACompactionCannotGetUnder(t *testing.T) {
	for _, value := range []string{"8000", "30000", "36384"} {
		t.Run(value, func(t *testing.T) {
			env := map[string]string{"AFZ_CONTEXT_WINDOW": value}
			for k, v := range fullEnv {
				env[k] = v
			}
			faux := ai.NewFaux()
			d, _, stderr := testDeps(t, env, faux)
			if code := run(context.Background(), []string{"-p", "你好"}, d); code != 1 {
				t.Errorf("run returned %d, want 1", code)
			}
			want := `error: AFZ_CONTEXT_WINDOW must be larger than 36384 (16384 kept free for the answer plus 20000 kept verbatim), got "` + value + "\"\n"
			if stderr.String() != want {
				t.Errorf("stderr is %q, want %q", stderr.String(), want)
			}
			if n := len(faux.Calls()); n != 0 {
				t.Errorf("model was called %d times, want 0", n)
			}
		})
	}
}

func TestCompactionSettingsFromEnv(t *testing.T) {
	unset, err := compactionSettings(func(string) string { return "" })
	if err != nil || unset != harness.DefaultCompactionSettings {
		t.Errorf("unset: compactionSettings = %+v, %v; want the defaults", unset, err)
	}
	set, err := compactionSettings(func(name string) string {
		if name == "AFZ_CONTEXT_WINDOW" {
			return "64000"
		}
		return ""
	})
	want := harness.DefaultCompactionSettings
	want.ContextWindow = 64000
	if err != nil || set != want {
		t.Errorf("64000: compactionSettings = %+v, %v; want %+v", set, err, want)
	}
}

func TestRunRejectsABadMaxTokens(t *testing.T) {
	for _, value := range []string{"abc", "0", "-5"} {
		t.Run(value, func(t *testing.T) {
			env := map[string]string{"AFZ_MAX_TOKENS": value}
			for k, v := range fullEnv {
				env[k] = v
			}
			faux := ai.NewFaux()
			d, _, stderr := testDeps(t, env, faux)
			if code := run(context.Background(), []string{"-p", "你好"}, d); code != 1 {
				t.Errorf("run returned %d, want 1", code)
			}
			if want := `error: AFZ_MAX_TOKENS must be a positive integer, got "` + value + "\"\n"; stderr.String() != want {
				t.Errorf("stderr is %q, want %q", stderr.String(), want)
			}
			if n := len(faux.Calls()); n != 0 {
				t.Errorf("model was called %d times, want 0", n)
			}
		})
	}
}

func TestRunSendsMaxTokens(t *testing.T) {
	for _, c := range []struct {
		value string
		want  string // the raw max_tokens field; "" for absent
	}{{"", ""}, {"512", "512"}} {
		t.Run("AFZ_MAX_TOKENS="+c.value, func(t *testing.T) {
			var raw map[string]json.RawMessage
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				json.NewDecoder(r.Body).Decode(&raw)
				w.Write(replay.TextReply)
			}))
			defer srv.Close()
			env := map[string]string{"AFZ_BASE_URL": srv.URL, "AFZ_API_KEY": "test", "AFZ_MODEL": "test-model", "AFZ_MAX_TOKENS": c.value}
			d, stdout, stderr := testDeps(t, env, nil)
			d.NewStream = ai.NewOpenAI
			if code := run(context.Background(), []string{"-p", "你好", "--no-session"}, d); code != 0 {
				t.Fatalf("run returned %d; stderr: %s", code, stderr)
			}
			if stdout.String() != "你好，我是一个编程助手。\n" {
				t.Errorf("stdout is %q", stdout.String())
			}
			if got, ok := raw["max_tokens"]; string(got) != c.want || ok != (c.want != "") {
				t.Errorf("max_tokens = %q (present %v), want %q", got, ok, c.want)
			}
		})
	}
}

func TestRunLoadsSkillsAndTemplates(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "好"}))
	d, _, stderr := testDeps(t, fullEnv, faux)
	dir, _ := d.Getwd()
	files := map[string]string{
		".afz/skills/release-notes/SKILL.md": "---\ndescription: Write release notes from the git log.\n---\nSteps.\n",
		".afz/skills/broken/SKILL.md":        "---\nname: broken\n---\n",
		".afz/prompts/review.md":             "Review $1.",
		".afz/prompts/tree.md":               "Shadows /tree.",
	}
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if code := run(context.Background(), []string{"--no-session", "-p", "/review 第3章"}, d); code != 0 {
		t.Fatalf("run returned %d, want 0; stderr: %s", code, stderr)
	}
	wantStderr := "warning: .afz/skills/broken/SKILL.md: description is required; skipped\n" +
		"warning: .afz/prompts/tree.md: /tree is a built-in command; skipped\n"
	if stderr.String() != wantStderr {
		t.Errorf("stderr is %q, want %q", stderr.String(), wantStderr)
	}
	req := faux.Calls()[0]
	if !strings.Contains(req.SystemPrompt, "<location>.afz/skills/release-notes/SKILL.md</location>") {
		t.Errorf("system prompt lacks the skill:\n%s", req.SystemPrompt)
	}
	if got := req.Messages[0]; got != (ai.UserMessage{Text: "Review 第3章."}) {
		t.Errorf("model got %#v, want the expanded template", got)
	}
}
