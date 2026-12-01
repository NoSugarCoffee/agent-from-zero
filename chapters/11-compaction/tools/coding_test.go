package tools_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"afz/agent"
	"afz/ai"
	"afz/env"
	"afz/tools"
)

func newEnv(t *testing.T, root string) env.ExecutionEnv {
	t.Helper()
	e, err := env.NewLocal(root)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestCodingToolOrder(t *testing.T) {
	var names []string
	for _, tool := range tools.Coding(newEnv(t, t.TempDir())) {
		names = append(names, tool.Name)
	}
	if strings.Join(names, ",") != "read,bash,edit,write" {
		t.Fatalf("names %v", names)
	}
}

func TestFileToolsReportOutsideRoot(t *testing.T) {
	coding := tools.Coding(newEnv(t, t.TempDir()))
	calls := []ai.ToolCall{
		{ID: "c1", Name: "read", Arguments: []byte(`{"path":"../x"}`)},
		{ID: "c2", Name: "write", Arguments: []byte(`{"path":"/etc/afz-test","content":"x"}`)},
		{ID: "c3", Name: "edit", Arguments: []byte(`{"path":"../x","oldText":"a","newText":"b"}`)},
	}
	for _, call := range calls {
		got := agent.RunToolCall(context.Background(), coding, call)
		if !got.IsError || !strings.Contains(got.Text, "outside the working directory") {
			t.Errorf("%s %s: %+v", call.Name, call.Arguments, got)
		}
	}
	if _, err := os.Lstat("/etc/afz-test"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Lstat(/etc/afz-test) returned %v, want the file not to exist", err)
	}
}

func TestEnvKeepsEnoughOutputForTheBashCut(t *testing.T) {
	if env.KeptOutputBytes < 2*tools.MaxBytes {
		t.Errorf("env.KeptOutputBytes is %d, want at least 2*tools.MaxBytes = %d", env.KeptOutputBytes, 2*tools.MaxBytes)
	}
}
