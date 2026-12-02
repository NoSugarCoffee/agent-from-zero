package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"afz/agent"
)

type writeArgs struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// NewWrite returns the write tool. Relative paths resolve against root.
func NewWrite(root string) agent.Tool {
	return agent.NewTool("write",
		"Write content to a file. Creates the file and its parent directories if needed, and overwrites it if it exists.",
		[]byte(`{"type":"object","properties":{"path":{"type":"string"},"content":{"type":"string"}},"required":["path","content"]}`),
		func(ctx context.Context, args writeArgs) (string, error) {
			path := resolve(root, args.Path)
			defer lockFile(path)()
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return "", err
			}
			if err := os.WriteFile(path, []byte(args.Content), 0o644); err != nil {
				return "", err
			}
			unit := "bytes"
			if len(args.Content) == 1 {
				unit = "byte"
			}
			return fmt.Sprintf("Successfully wrote %d %s to %s", len(args.Content), unit, args.Path), nil
		})
}
