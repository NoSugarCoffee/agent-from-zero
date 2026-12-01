package harness_test

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"afz/agent"
	"afz/ai"
	"afz/harness"
)

func openSession(t *testing.T, path string) *harness.SessionManager {
	t.Helper()
	m, err := harness.OpenSession(path)
	if err != nil {
		t.Fatalf("OpenSession(%s) returned %v", path, err)
	}
	return m
}

func appendAll(t *testing.T, m *harness.SessionManager, messages ...agent.AgentMessage) {
	t.Helper()
	for _, message := range messages {
		if _, err := m.AppendMessage(message); err != nil {
			t.Fatalf("AppendMessage(%#v) returned %v", message, err)
		}
	}
}

func readText(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// skipIfRoot skips a test that relies on permissions: root ignores them.
func skipIfRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("running as root, which ignores file permissions")
	}
}

// makeReadOnly sets mode on path and restores writable permissions when the test ends,
// so t.TempDir can remove what is inside.
func makeReadOnly(t *testing.T, path string, mode, restore os.FileMode) {
	t.Helper()
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(path, restore) })
}

func answer(text string) ai.AssistantMessage { return ai.FauxMessage(ai.TextContent{Text: text}) }

// forkedTree is 1 user, 2 assistant, 3 user, 4 assistant, then a branch back to 2 and 5 user.
func forkedTree(t *testing.T, path string) *harness.SessionManager {
	t.Helper()
	m := openSession(t, path)
	appendAll(t, m, ai.UserMessage{Text: "第一问"}, answer("第一答"), ai.UserMessage{Text: "第二问"}, answer("第二答"))
	if err := m.Branch("2"); err != nil {
		t.Fatalf("Branch(2) returned %v", err)
	}
	return m
}

func TestSessionFileExactBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	m := openSession(t, path)
	reply := answer("…")
	reply.Usage = ai.Usage{Input: 7, Output: 8}
	appendAll(t, m, ai.UserMessage{Text: "package.json 里有什么？"}, reply)

	want := `{"type":"session","version":1}
{"type":"message","id":"1","parentId":null,"message":{"role":"user","text":"package.json 里有什么？"}}
{"type":"message","id":"2","parentId":"1","message":{"role":"assistant","content":[{"type":"text","text":"…"}],"stopReason":"stop","usage":{"input":7,"output":8}}}
`
	if got := readText(t, path); got != want {
		t.Errorf("file is\n%s\nwant\n%s", got, want)
	}
}

func TestSessionNoFileUntilFirstAppend(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sessions")
	path := filepath.Join(dir, "s.jsonl")
	m := openSession(t, path)
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("Stat(%s) returned %v, want it not to exist yet", dir, err)
	}
	appendAll(t, m, ai.UserMessage{Text: "你好"})
	if _, err := os.Stat(path); err != nil {
		t.Errorf("after AppendMessage, Stat(%s) returned %v", path, err)
	}
}

func TestSessionReopenRestoresContextAndLeaf(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	messages := []agent.AgentMessage{
		ai.UserMessage{Text: "a.txt 里有什么？"},
		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"a.txt"}`)}),
		ai.ToolResultMessage{ToolCallID: "call_1", ToolName: "read", Text: "第一行\n", IsError: false},
		answer("只有一行。"),
	}
	appendAll(t, openSession(t, path), messages...)

	m := openSession(t, path)
	if n := len(m.Entries()); n != 4 {
		t.Errorf("Entries has %d entries, want 4", n)
	}
	if m.LeafID() != "4" {
		t.Errorf("LeafID() = %q, want 4", m.LeafID())
	}
	if got := m.BuildContext(); !reflect.DeepEqual(got, messages) {
		t.Errorf("BuildContext() =\n%#v\nwant\n%#v", got, messages)
	}
}

func TestSessionBranchForksTheTree(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	m := forkedTree(t, path)
	entry, err := m.AppendMessage(ai.UserMessage{Text: "换一个问法"})
	if err != nil {
		t.Fatalf("AppendMessage returned %v", err)
	}
	if entry.ID != "5" || entry.ParentID != "2" {
		t.Errorf("new entry has id %q parent %q, want 5 under 2", entry.ID, entry.ParentID)
	}
	want := []agent.AgentMessage{ai.UserMessage{Text: "第一问"}, answer("第一答"), ai.UserMessage{Text: "换一个问法"}}
	if got := m.BuildContext(); !reflect.DeepEqual(got, want) {
		t.Errorf("BuildContext() = %#v, want %#v", got, want)
	}

	reopened := openSession(t, path)
	if reopened.LeafID() != "5" {
		t.Errorf("reopened LeafID() = %q, want 5", reopened.LeafID())
	}
	if got := reopened.BuildContext(); !reflect.DeepEqual(got, want) {
		t.Errorf("reopened BuildContext() = %#v, want %#v", got, want)
	}
}

func TestSessionBranchRejectsUnknownIDAndOpenToolCalls(t *testing.T) {
	m := openSession(t, filepath.Join(t.TempDir(), "s.jsonl"))
	appendAll(t, m,
		ai.UserMessage{Text: "a.txt 里有什么？"},
		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"a.txt"}`)}),
		ai.ToolResultMessage{ToolCallID: "call_1", ToolName: "read", Text: "第一行\n", IsError: false},
		answer("只有一行。"),
	)
	if err := m.Branch("9"); err == nil || !strings.Contains(err.Error(), "9") {
		t.Errorf("Branch(9) returned %v, want an error naming 9", err)
	}
	err := m.Branch("2")
	if err == nil || !strings.Contains(err.Error(), "2") || !strings.Contains(err.Error(), "3") {
		t.Errorf("Branch(2) returned %v, want an error naming 2 and suggesting 3", err)
	}
	if m.LeafID() != "4" {
		t.Errorf("after the failed branches LeafID() = %q, want 4", m.LeafID())
	}
	if err := m.Branch("3"); err != nil {
		t.Errorf("Branch(3) returned %v", err)
	}
	if m.LeafID() != "3" {
		t.Errorf("LeafID() = %q, want 3", m.LeafID())
	}
}

// Review Focus 4: a crash in the middle of a write leaves half a line at the end of the file.
func TestSessionTornLastLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	appendAll(t, openSession(t, path), ai.UserMessage{Text: "第一问"}, answer("第一答"))
	torn := `{"type":"message","id":"3","par`
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(torn); err != nil {
		t.Fatal(err)
	}
	f.Close()

	m := openSession(t, path)
	if n := len(m.Entries()); n != 2 {
		t.Fatalf("Entries has %d entries, want 2", n)
	}
	entry, err := m.AppendMessage(ai.UserMessage{Text: "第二问"})
	if err != nil {
		t.Fatalf("AppendMessage returned %v", err)
	}
	if entry.ID != "3" {
		t.Errorf("new entry has id %q, want 3", entry.ID)
	}
	lines := strings.Split(readText(t, path), "\n")
	if last := lines[len(lines)-2]; !strings.HasPrefix(last, `{"type":"message","id":"3","parentId":"2",`) {
		t.Errorf("the appended entry does not have a line of its own; file ends with %q", last)
	}
	if n := len(openSession(t, path).Entries()); n != 3 {
		t.Errorf("reopened session has %d entries, want 3", n)
	}
}

func TestSessionRejectsBadHeaderVersionAndParent(t *testing.T) {
	entry := `{"type":"message","id":"1","parentId":null,"message":{"role":"user","text":"你好"}}`
	cases := []struct {
		name    string
		content string
		want    []string
	}{
		{"no header", entry + "\n", []string{"session"}},
		{"newer version", `{"type":"session","version":2}` + "\n" + entry + "\n", []string{"line 1", "version 2"}},
		{
			"unknown entry type",
			`{"type":"session","version":1}` + "\n" + entry + "\n" + `{"type":"compaction","id":"2","parentId":"1"}` + "\n",
			[]string{"line 3", "compaction"},
		},
		{
			"unknown parent",
			`{"type":"session","version":1}` + "\n" + entry + "\n" +
				`{"type":"message","id":"2","parentId":"7","message":{"role":"user","text":"你好"}}` + "\n",
			[]string{"line 3", "7"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "s.jsonl")
			writeFile(t, path, c.content)
			_, err := harness.OpenSession(path)
			if err == nil {
				t.Fatal("OpenSession returned no error")
			}
			for _, want := range c.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not contain %q", err, want)
				}
			}
		})
	}
}

func TestSessionAppendFailureRollsBack(t *testing.T) {
	skipIfRoot(t)
	path := filepath.Join(t.TempDir(), "s.jsonl")
	m := openSession(t, path)
	appendAll(t, m, ai.UserMessage{Text: "第一问"}, answer("第一答"))
	makeReadOnly(t, path, 0o444, 0o644)

	if _, err := m.AppendMessage(ai.UserMessage{Text: "第二问"}); err == nil {
		t.Fatal("AppendMessage to a read-only file returned no error")
	}
	if n := len(m.Entries()); n != 2 {
		t.Errorf("Entries has %d entries, want 2", n)
	}
	if m.LeafID() != "2" {
		t.Errorf("LeafID() = %q, want 2", m.LeafID())
	}
}

func TestInMemorySession(t *testing.T) {
	m := harness.InMemorySession()
	appendAll(t, m, ai.UserMessage{Text: "第一问"}, answer("第一答"), ai.UserMessage{Text: "第二问"})
	if err := m.Branch("2"); err != nil {
		t.Fatalf("Branch(2) returned %v", err)
	}
	appendAll(t, m, ai.UserMessage{Text: "换一个问法"})
	want := []agent.AgentMessage{ai.UserMessage{Text: "第一问"}, answer("第一答"), ai.UserMessage{Text: "换一个问法"}}
	if got := m.BuildContext(); !reflect.DeepEqual(got, want) {
		t.Errorf("BuildContext() = %#v, want %#v", got, want)
	}
	if m.Path() != "" {
		t.Errorf("Path() = %q, want empty", m.Path())
	}
}

func TestRenderTree(t *testing.T) {
	m := forkedTree(t, filepath.Join(t.TempDir(), "s.jsonl"))
	appendAll(t, m, ai.UserMessage{Text: "换一个问法"})
	want := "1 user: 第一问\n" +
		"2 assistant: 第一答\n" +
		"├─ 3 user: 第二问\n" +
		"│  4 assistant: 第二答\n" +
		"└─ 5 user: 换一个问法 ←\n"
	if got := harness.RenderTree(m); got != want {
		t.Errorf("RenderTree() =\n%s\nwant\n%s", got, want)
	}

	other := harness.InMemorySession()
	appendAll(t, other,
		// 40 characters; the newline is one of the 30 shown.
		ai.UserMessage{Text: "一二三四五六七八九\n" + strings.Repeat("甲乙丙丁戊己庚辛壬癸", 3)},
		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"a.txt"}`)}),
	)
	want = "1 user: 一二三四五六七八九 " + strings.Repeat("甲乙丙丁戊己庚辛壬癸", 2) + "…\n" +
		"2 assistant: [read] ←\n"
	if got := harness.RenderTree(other); got != want {
		t.Errorf("RenderTree() =\n%s\nwant\n%s", got, want)
	}
}

func TestRenderTreeNestedForks(t *testing.T) {
	m := harness.InMemorySession()
	appendAll(t, m, ai.UserMessage{Text: "第一问"}, answer("第一答"), ai.UserMessage{Text: "第二问"}, answer("第二答"))
	branchTo := func(id string) {
		t.Helper()
		if err := m.Branch(id); err != nil {
			t.Fatalf("Branch(%s) returned %v", id, err)
		}
	}
	branchTo("2")
	appendAll(t, m, ai.UserMessage{Text: "换一个问法"}, answer("换的回答"))
	branchTo("5")
	appendAll(t, m, answer("另一个回答"))
	branchTo("3")
	appendAll(t, m, answer("再答第二问"))
	branchTo("6")
	appendAll(t, m, ai.UserMessage{Text: "追问"})

	want := "1 user: 第一问\n" +
		"2 assistant: 第一答\n" +
		"├─ 3 user: 第二问\n" +
		"│  ├─ 4 assistant: 第二答\n" +
		"│  └─ 8 assistant: 再答第二问\n" +
		"└─ 5 user: 换一个问法\n" +
		"   ├─ 6 assistant: 换的回答\n" +
		"   │  9 user: 追问 ←\n" +
		"   └─ 7 assistant: 另一个回答\n"
	if got := harness.RenderTree(m); got != want {
		t.Errorf("RenderTree() =\n%s\nwant\n%s", got, want)
	}
}

func TestRenderTreeLinearSessionStaysInOneColumn(t *testing.T) {
	m := harness.InMemorySession()
	for i := range 25 {
		appendAll(t, m, ai.UserMessage{Text: fmt.Sprintf("问 %d", i)}, answer(fmt.Sprintf("答 %d", i)))
	}
	lines := strings.Split(strings.TrimSuffix(harness.RenderTree(m), "\n"), "\n")
	if len(lines) != 50 {
		t.Fatalf("RenderTree has %d lines, want 50", len(lines))
	}
	for i, line := range lines {
		if want := fmt.Sprintf("%d ", i+1); !strings.HasPrefix(line, want) {
			t.Errorf("line %d is %q, want it to start with %q at column 0", i+1, line, want)
		}
	}
}

func TestSessionBranchIgnoresCallsOfAbortedAnswers(t *testing.T) {
	m := harness.InMemorySession()
	aborted := ai.AssistantMessage{
		Content:      []ai.AssistantContent{ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"pa`)}},
		StopReason:   ai.StopReasonAborted,
		ErrorMessage: "Request aborted",
	}
	failed := aborted
	failed.StopReason, failed.ErrorMessage = ai.StopReasonError, "connection reset"
	appendAll(t, m, ai.UserMessage{Text: "a.txt 里有什么？"}, aborted, ai.UserMessage{Text: "再试一次"}, failed, ai.UserMessage{Text: "算了"}, answer("好的"))
	if err := m.Branch("6"); err != nil {
		t.Errorf("Branch(6) after an aborted and a failed tool call turn returned %v", err)
	}
	if err := m.Branch("2"); err != nil {
		t.Errorf("Branch(2), the aborted answer itself, returned %v", err)
	}
}

// failingFile writes the first n bytes of every write to the real file, then
// reports failure; closeErr makes Close fail after a write that went through.
type failingFile struct {
	f        *os.File
	n        int
	closeErr bool
}

func (w *failingFile) Write(p []byte) (int, error) {
	if w.n >= len(p) {
		return w.f.Write(p)
	}
	written, _ := w.f.Write(p[:w.n])
	return written, errors.New("disk full")
}

func (w *failingFile) Close() error {
	if err := w.f.Close(); err != nil {
		return err
	}
	if w.closeErr {
		return errors.New("close failed")
	}
	return nil
}

func TestSessionFailedWriteNeverReusesAnID(t *testing.T) {
	cases := []struct {
		name string
		// short is how many bytes of the line short of a full write; -1 writes all and fails Close.
		short int
	}{
		{"close fails after a full write", -1},
		{"short write misses only the newline", 1},
		{"short write stops mid-line", 10},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "s.jsonl")
			m := openSession(t, path)
			appendAll(t, m, ai.UserMessage{Text: "第一问"}, answer("第一答"))
			harness.SetOpenFile(m, func(name string, flag int, perm os.FileMode) (io.WriteCloser, error) {
				f, err := os.OpenFile(name, flag, perm)
				if err != nil {
					return nil, err
				}
				w := &failingFile{f: f, n: 1 << 20, closeErr: c.short < 0}
				if c.short >= 0 {
					// The line about to be written is known: the message below marshals to it.
					line := `{"type":"message","id":"3","parentId":"2","message":{"role":"user","text":"第二问"}}` + "\n"
					w.n = len(line) - c.short
				}
				return w, nil
			})
			if _, err := m.AppendMessage(ai.UserMessage{Text: "第二问"}); err == nil {
				t.Fatal("AppendMessage returned no error")
			}
			if n, leaf := len(m.Entries()), m.LeafID(); n != 2 || leaf != "2" {
				t.Errorf("after the failed append: %d entries, leaf %q; want 2 and 2", n, leaf)
			}
			harness.SetOpenFile(m, func(name string, flag int, perm os.FileMode) (io.WriteCloser, error) {
				return os.OpenFile(name, flag, perm)
			})
			entry, err := m.AppendMessage(ai.UserMessage{Text: "再问一次"})
			if err != nil {
				t.Fatalf("AppendMessage returned %v", err)
			}
			if entry.ID != "4" || entry.ParentID != "2" {
				t.Errorf("next entry has id %q parent %q, want 4 under 2", entry.ID, entry.ParentID)
			}
			reopened := openSession(t, path)
			want := []agent.AgentMessage{ai.UserMessage{Text: "第一问"}, answer("第一答"), ai.UserMessage{Text: "再问一次"}}
			if got := reopened.BuildContext(); !reflect.DeepEqual(got, want) {
				t.Errorf("reopened BuildContext() = %#v, want %#v", got, want)
			}
		})
	}
}

func TestSessionRetriesAWriteThatToreTheHeader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	m := openSession(t, path)
	first := true
	harness.SetOpenFile(m, func(name string, flag int, perm os.FileMode) (io.WriteCloser, error) {
		f, err := os.OpenFile(name, flag, perm)
		if err != nil {
			return nil, err
		}
		if first {
			first = false
			return &failingFile{f: f, n: 10}, nil
		}
		return f, nil
	})
	if _, err := m.AppendMessage(ai.UserMessage{Text: "第一问"}); err == nil {
		t.Fatal("first AppendMessage returned no error")
	}
	entry, err := m.AppendMessage(ai.UserMessage{Text: "重试"})
	if err != nil {
		t.Fatalf("retry AppendMessage returned %v", err)
	}
	if entry.ID != "1" {
		t.Errorf("retry entry ID = %q, want 1", entry.ID)
	}
	if got := openSession(t, path).BuildContext(); !reflect.DeepEqual(got, []agent.AgentMessage{ai.UserMessage{Text: "重试"}}) {
		t.Errorf("reopened BuildContext() = %#v, want the retried message", got)
	}
}

func TestSessionStoresBashExecution(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	messages := []agent.AgentMessage{
		harness.BashExecutionMessage{Command: "ls", Output: "a.txt\n", ExitCode: 0},
		ai.UserMessage{Text: "看到了吗？"},
	}
	appendAll(t, openSession(t, path), messages...)
	if got := openSession(t, path).BuildContext(); !reflect.DeepEqual(got, messages) {
		t.Errorf("reopened BuildContext() = %#v, want %#v", got, messages)
	}
}
