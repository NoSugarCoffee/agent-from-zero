package harness_test

import (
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
		{"newer version", `{"type":"session","version":2}` + "\n" + entry + "\n", []string{"version 2"}},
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
		"  2 assistant: 第一答\n" +
		"    3 user: 第二问\n" +
		"      4 assistant: 第二答\n" +
		"    5 user: 换一个问法 ←\n"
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
		"  2 assistant: [read] ←\n"
	if got := harness.RenderTree(other); got != want {
		t.Errorf("RenderTree() =\n%s\nwant\n%s", got, want)
	}
}
