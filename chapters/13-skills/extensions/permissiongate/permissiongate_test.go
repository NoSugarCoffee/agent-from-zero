package permissiongate_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
	"testing"
	"time"

	"afz/ai"
	"afz/env"
	"afz/extensions/permissiongate"
	"afz/harness"
	"afz/tools"
)

// gatedSession works in a fresh directory with the coding tools and the given gate.
func gatedSession(t *testing.T, faux *ai.Faux, gate harness.Extension) (*harness.AgentSession, string) {
	t.Helper()
	dir := t.TempDir()
	local, err := env.NewLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	s, err := harness.CreateAgentSession(harness.SessionOptions{
		Cwd: dir, Stream: faux.Stream, Tools: tools.Coding(local), ContextCeiling: dir,
		Session: harness.InMemorySession(), Extensions: []harness.Extension{gate}, Env: local,
	})
	if err != nil {
		t.Fatalf("CreateAgentSession returned %v", err)
	}
	return s, dir
}

func bashCall(id, command string) ai.ToolCall {
	return ai.ToolCall{ID: id, Name: "bash", Arguments: fmt.Appendf(nil, `{"command":%q}`, command)}
}

func done() ai.AssistantMessage { return ai.FauxMessage(ai.TextContent{Text: "好"}) }

// results returns the tool results that the request of call n (1-based) ends with, by tool call ID.
func results(faux *ai.Faux, n int) map[string]ai.ToolResultMessage {
	byID := map[string]ai.ToolResultMessage{}
	for _, m := range faux.Calls()[n-1].Messages {
		if r, ok := m.(ai.ToolResultMessage); ok {
			byID[r.ToolCallID] = r
		}
	}
	return byID
}

func exists(dir, path string) bool {
	_, err := os.Stat(filepath.Join(dir, path))
	return err == nil
}

// answeringUI answers every question with answer and records what it was asked.
// pause, when set, is how long each question takes; enter and leave record its timing.
type answeringUI struct {
	answer bool
	pause  time.Duration

	mu    sync.Mutex
	asked []string // the message of every question
	log   []string // "enter <message>" and "leave <message>" in order
	open  int      // questions being answered right now
	most  int      // the most that were open at once
}

func (u *answeringUI) Notify(string) {}

func (u *answeringUI) Confirm(ctx context.Context, title, message string) bool {
	u.mu.Lock()
	u.asked = append(u.asked, message)
	u.log = append(u.log, "enter "+message)
	u.open++
	u.most = max(u.most, u.open)
	u.mu.Unlock()
	time.Sleep(u.pause)
	u.mu.Lock()
	u.open--
	u.log = append(u.log, "leave "+message)
	u.mu.Unlock()
	if title != "允许执行这条命令吗？" {
		return false
	}
	return u.answer
}

func (u *answeringUI) questions() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return slices.Clone(u.asked)
}

func TestGateAsksOnlyForDangerousCommands(t *testing.T) {
	commands := []string{"ls -la", "rm -rf build", "sudo ls", "chmod -R 777 .", "RM -RF x"}
	var calls []ai.AssistantContent
	for i, command := range commands {
		calls = append(calls, bashCall(fmt.Sprintf("call_%d", i+1), command))
	}
	faux := ai.NewFaux(ai.FauxMessage(calls...), done())
	s, _ := gatedSession(t, faux, permissiongate.New(permissiongate.AskDangerous))
	ui := &answeringUI{answer: false}
	s.BindUI(ui)
	if err := s.Prompt(context.Background(), "跑几条命令"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if got, want := ui.questions(), commands[1:]; !slices.Equal(got, want) {
		t.Errorf("asked about %q, want %q", got, want)
	}
	if r := results(faux, 2)["call_1"]; r.IsError {
		t.Errorf("ls -la: result %#v, want it run without a question", r)
	}
}

func TestGateBlocksWhenUserSaysNo(t *testing.T) {
	command := "rm -rf build; touch ran.txt"
	t.Run("no", func(t *testing.T) {
		faux := ai.NewFaux(ai.FauxMessage(bashCall("call_1", command)), done())
		s, dir := gatedSession(t, faux, permissiongate.New(permissiongate.AskDangerous))
		s.BindUI(&answeringUI{answer: false})
		if err := s.Prompt(context.Background(), "清理一下"); err != nil {
			t.Fatalf("Prompt returned %v", err)
		}
		if r := results(faux, 2)["call_1"]; !r.IsError || r.Text != "Blocked by user" {
			t.Errorf("result %#v, want the error %q", r, "Blocked by user")
		}
		if exists(dir, "ran.txt") {
			t.Error("ran.txt exists: the refused command ran")
		}
	})
	t.Run("yes", func(t *testing.T) {
		faux := ai.NewFaux(ai.FauxMessage(bashCall("call_1", command)), done())
		s, dir := gatedSession(t, faux, permissiongate.New(permissiongate.AskDangerous))
		s.BindUI(&answeringUI{answer: true})
		if err := s.Prompt(context.Background(), "清理一下"); err != nil {
			t.Fatalf("Prompt returned %v", err)
		}
		if r := results(faux, 2)["call_1"]; r.IsError || !exists(dir, "ran.txt") {
			t.Errorf("result %#v, want the allowed command run", r)
		}
	})
}

func TestGateBlocksWithoutUI(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(bashCall("call_1", "rm -rf build"), bashCall("call_2", "ls")), done())
	s, _ := gatedSession(t, faux, permissiongate.New(permissiongate.AskDangerous))
	if err := s.Prompt(context.Background(), "清理一下"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	got := results(faux, 2)
	if r := got["call_1"]; !r.IsError || r.Text != "Command blocked (no UI for confirmation)" {
		t.Errorf("rm -rf build: result %#v, want it blocked for lack of a UI", r)
	}
	if r := got["call_2"]; r.IsError {
		t.Errorf("ls: result %#v, want it run", r)
	}
}

func TestGateAskAll(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(bashCall("call_1", "ls")), done())
	s, _ := gatedSession(t, faux, permissiongate.New(permissiongate.AskAll))
	ui := &answeringUI{answer: true}
	s.BindUI(ui)
	if err := s.Prompt(context.Background(), "看看目录"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if got := ui.questions(); !slices.Equal(got, []string{"ls"}) {
		t.Errorf("asked about %q, want [ls]", got)
	}
}

func TestGateCustomPatterns(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(bashCall("call_1", "curl x"), bashCall("call_2", "rm -rf x")), done())
	s, _ := gatedSession(t, faux, permissiongate.New(permissiongate.AskDangerous, regexp.MustCompile(`\bcurl\b`)))
	ui := &answeringUI{answer: false}
	s.BindUI(ui)
	if err := s.Prompt(context.Background(), "下载"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if got := ui.questions(); !slices.Equal(got, []string{"curl x"}) {
		t.Errorf("asked about %q, want only [curl x]: the given patterns replace the default ones", got)
	}
}

func TestGateIgnoresOtherTools(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(
		ai.ToolCall{ID: "call_1", Name: "write", Arguments: []byte(`{"path":"rm -rf x","content":"sudo"}`)},
		ai.ToolCall{ID: "call_2", Name: "read", Arguments: []byte(`{"path":"rm -rf x"}`)},
	), done())
	s, _ := gatedSession(t, faux, permissiongate.New(permissiongate.AskAll))
	ui := &answeringUI{answer: false}
	s.BindUI(ui)
	if err := s.Prompt(context.Background(), "写个文件"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if got := ui.questions(); len(got) != 0 {
		t.Errorf("asked about %q, want no questions for write and read", got)
	}
}

func TestGateQuestionsNeverOverlap(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(
		bashCall("call_1", "rm -rf a"), bashCall("call_2", "rm -rf b"), bashCall("call_3", "rm -rf c"),
	), done())
	s, _ := gatedSession(t, faux, permissiongate.New(permissiongate.AskDangerous))
	ui := &answeringUI{answer: true, pause: 20 * time.Millisecond}
	s.BindUI(ui)
	if err := s.Prompt(context.Background(), "清理"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	want := []string{"enter rm -rf a", "leave rm -rf a", "enter rm -rf b", "leave rm -rf b", "enter rm -rf c", "leave rm -rf c"}
	if !slices.Equal(ui.log, want) || ui.most != 1 {
		t.Errorf("questions went %q with at most %d open, want %q one at a time", ui.log, ui.most, want)
	}
}
